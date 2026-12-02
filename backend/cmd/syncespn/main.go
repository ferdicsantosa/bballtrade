package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ferdicsantosa/bballtrade/backend/internal/infrastructure/config"
	"github.com/ferdicsantosa/bballtrade/backend/internal/infrastructure/persistence/postgres"
)

type SyncedPlayer struct {
	Team              string  `json:"team"`
	Name              string  `json:"name"`
	Position          string  `json:"position"`
	Age               int     `json:"age"`
	SalaryUSD         int64   `json:"salary_usd"`
	ContractYearsLeft int     `json:"contract_years_left"`
	PPG               float64 `json:"ppg"`
	RPG               float64 `json:"rpg"`
	APG               float64 `json:"apg"`
	MarketValue       int     `json:"market_value"`
	PotentialTier     string  `json:"potential_tier"`
}

var espnTeamMap = map[string]string{
	"GS":   "GSW",
	"NO":   "NOP",
	"NY":   "NYK",
	"SA":   "SAS",
	"UTAH": "UTA",
	"WSH":  "WAS",
}

type espnTeamsResp struct {
	Sports []struct {
		Leagues []struct {
			Teams []struct {
				Team struct {
					ID           string `json:"id"`
					Abbreviation string `json:"abbreviation"`
					DisplayName  string `json:"displayName"`
				} `json:"team"`
			} `json:"teams"`
		} `json:"leagues"`
	} `json:"sports"`
}

type espnRosterResp struct {
	Athletes []struct {
		ID       string `json:"id"`
		FullName string `json:"fullName"`
		Age      int    `json:"age"`
		Position struct {
			Abbreviation string `json:"abbreviation"`
		} `json:"position"`
		Contract *struct {
			Salary         int64 `json:"salary"`
			YearsRemaining int   `json:"yearsRemaining"`
		} `json:"contract"`
	} `json:"athletes"`
}

type espnOverviewResp struct {
	Statistics struct {
		Names  []string `json:"names"`
		Splits []struct {
			DisplayName string   `json:"displayName"`
			Stats       []string `json:"stats"`
		} `json:"splits"`
	} `json:"statistics"`
}

type rawAthlete struct {
	ID                string
	Team              string
	Name              string
	Position          string
	Age               int
	SalaryUSD         int64
	ContractYearsLeft int
}

func main() {
	outPath := flag.String("out", "data/players.json", "Path to write synced players JSON")
	writeDB := flag.Bool("db", false, "Also upsert synced players directly into PostgreSQL")
	workers := flag.Int("workers", 16, "Concurrent HTTP workers for athlete stats")
	flag.Parse()

	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	client := &http.Client{Timeout: 20 * time.Second}

	teams, err := fetchTeams(client)
	if err != nil {
		slog.Error("failed to fetch ESPN teams", "error", err)
		os.Exit(1)
	}
	slog.Info("fetched NBA teams from ESPN", "count", len(teams))

	var allRaw []rawAthlete
	seenNames := make(map[string]bool)

	for _, t := range teams {
		athletes, err := fetchTeamRoster(client, t.ID, t.Abbr)
		if err != nil {
			slog.Warn("failed to fetch roster", "team", t.Abbr, "error", err)
			continue
		}
		for _, a := range athletes {
			key := strings.ToLower(strings.TrimSpace(a.Name))
			if seenNames[key] {
				continue
			}
			seenNames[key] = true
			allRaw = append(allRaw, a)
		}
	}
	slog.Info("fetched active rostered players", "count", len(allRaw))

	// Fetch per-game stats concurrently using a bounded worker pool.
	type job struct {
		idx int
		a   rawAthlete
	}
	jobs := make(chan job, len(allRaw))
	results := make([]SyncedPlayer, len(allRaw))

	var wg sync.WaitGroup
	for w := 0; w < *workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range jobs {
				ppg, rpg, apg := fetchAthleteStats(client, j.a.ID)
				mv, tier := estimateValueAndTier(ppg, rpg, apg, j.a.Age, j.a.SalaryUSD)
				results[j.idx] = SyncedPlayer{
					Team:              j.a.Team,
					Name:              j.a.Name,
					Position:          normalizePos(j.a.Position),
					Age:               clampInt(j.a.Age, 18, 50),
					SalaryUSD:         j.a.SalaryUSD,
					ContractYearsLeft: clampInt(j.a.ContractYearsLeft, 1, 6),
					PPG:               round1(ppg),
					RPG:               round1(rpg),
					APG:               round1(apg),
					MarketValue:       mv,
					PotentialTier:     tier,
				}
			}
		}()
	}

	for i, a := range allRaw {
		jobs <- job{idx: i, a: a}
	}
	close(jobs)
	wg.Wait()

	sort.Slice(results, func(i, j int) bool {
		if results[i].Team != results[j].Team {
			return results[i].Team < results[j].Team
		}
		if results[i].SalaryUSD != results[j].SalaryUSD {
			return results[i].SalaryUSD > results[j].SalaryUSD
		}
		return results[i].Name < results[j].Name
	})

	if *outPath != "" {
		b, err := json.MarshalIndent(results, "", "  ")
		if err != nil {
			slog.Error("marshal json", "error", err)
			os.Exit(1)
		}
		b = append(b, '\n')
		if err := os.WriteFile(*outPath, b, 0o644); err != nil {
			slog.Error("write players json", "error", err)
			os.Exit(1)
		}
		slog.Info("wrote live NBA players JSON", "path", *outPath, "count", len(results))
	}

	if *writeDB {
		if err := upsertToPostgres(results); err != nil {
			slog.Error("postgres upsert failed", "error", err)
			os.Exit(1)
		}
	}
}

type teamInfo struct {
	ID   string
	Abbr string
}

func fetchTeams(client *http.Client) ([]teamInfo, error) {
	resp, err := client.Get("https://site.api.espn.com/apis/site/v2/sports/basketball/nba/teams?limit=30")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var parsed espnTeamsResp
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return nil, err
	}

	var teams []teamInfo
	for _, s := range parsed.Sports {
		for _, l := range s.Leagues {
			for _, tw := range l.Teams {
				abbr := strings.ToUpper(strings.TrimSpace(tw.Team.Abbreviation))
				if mapped, ok := espnTeamMap[abbr]; ok {
					abbr = mapped
				}
				teams = append(teams, teamInfo{ID: tw.Team.ID, Abbr: abbr})
			}
		}
	}
	return teams, nil
}

func fetchTeamRoster(client *http.Client, teamID, abbr string) ([]rawAthlete, error) {
	url := fmt.Sprintf("https://site.api.espn.com/apis/site/v2/sports/basketball/nba/teams/%s/roster", teamID)
	resp, err := client.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var parsed espnRosterResp
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return nil, err
	}

	var out []rawAthlete
	for _, a := range parsed.Athletes {
		var salary int64 = 2_100_000
		years := 1
		if a.Contract != nil && a.Contract.Salary > 0 {
			salary = a.Contract.Salary
			if a.Contract.YearsRemaining > 0 {
				years = a.Contract.YearsRemaining
			}
		}
		age := a.Age
		if age == 0 {
			age = 24
		}
		out = append(out, rawAthlete{
			ID:                a.ID,
			Team:              abbr,
			Name:              strings.TrimSpace(a.FullName),
			Position:          a.Position.Abbreviation,
			Age:               age,
			SalaryUSD:         salary,
			ContractYearsLeft: years,
		})
	}
	return out, nil
}

func fetchAthleteStats(client *http.Client, athleteID string) (ppg, rpg, apg float64) {
	url := fmt.Sprintf("https://site.web.api.espn.com/apis/common/v3/sports/basketball/nba/athletes/%s/overview", athleteID)
	resp, err := client.Get(url)
	if err != nil || resp.StatusCode != http.StatusOK {
		if resp != nil {
			resp.Body.Close()
		}
		return 0, 0, 0
	}
	defer resp.Body.Close()

	var parsed espnOverviewResp
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return 0, 0, 0
	}

	idxMap := make(map[string]int, len(parsed.Statistics.Names))
	for i, name := range parsed.Statistics.Names {
		idxMap[name] = i
	}

	extract := func(stats []string) (gp int, pts, reb, ast float64) {
		if i, ok := idxMap["gamesPlayed"]; ok && i < len(stats) {
			gp, _ = strconv.Atoi(stats[i])
		}
		if i, ok := idxMap["avgPoints"]; ok && i < len(stats) {
			pts, _ = strconv.ParseFloat(stats[i], 64)
		}
		if i, ok := idxMap["avgRebounds"]; ok && i < len(stats) {
			reb, _ = strconv.ParseFloat(stats[i], 64)
		}
		if i, ok := idxMap["avgAssists"]; ok && i < len(stats) {
			ast, _ = strconv.ParseFloat(stats[i], 64)
		}
		return
	}

	// Prefer Regular Season if >= 3 games played, otherwise fall back to Career (e.g. injured players).
	var careerStats []string
	for _, sp := range parsed.Statistics.Splits {
		if strings.EqualFold(sp.DisplayName, "Regular Season") {
			gp, pts, reb, ast := extract(sp.Stats)
			if gp >= 3 {
				return pts, reb, ast
			}
		}
		if strings.EqualFold(sp.DisplayName, "Career") {
			careerStats = sp.Stats
		}
	}
	if len(careerStats) > 0 {
		_, pts, reb, ast := extract(careerStats)
		return pts, reb, ast
	}
	return 0, 0, 0
}

func estimateValueAndTier(ppg, rpg, apg float64, age int, salaryUSD int64) (int, string) {
	prod := ppg*1.85 + rpg*1.1 + apg*1.5

	ageAdj := 0.0
	switch {
	case age <= 22:
		ageAdj = 10
	case age <= 25:
		ageAdj = 6
	case age <= 29:
		ageAdj = 2
	case age >= 35:
		ageAdj = -9
	case age >= 32:
		ageAdj = -4
	}

	contractAdj := 0.0
	if salaryUSD >= 45_000_000 && prod < 52 {
		contractAdj = -8
	} else if salaryUSD <= 15_000_000 && prod >= 32 {
		contractAdj = 5
	}

	score := int(math.Round(28 + prod*0.92 + ageAdj + contractAdj))
	score = clampInt(score, 25, 99)

	var tier string
	switch {
	case score >= 90:
		tier = "superstar"
	case score >= 80:
		tier = "all_star"
	case age <= 23 && score >= 63:
		tier = "high_upside"
	case score >= 66:
		tier = "starter"
	case age >= 31:
		tier = "veteran"
	default:
		tier = "role_player"
	}
	return score, tier
}

func normalizePos(raw string) string {
	switch strings.ToUpper(strings.TrimSpace(raw)) {
	case "PG", "SG", "SF", "PF", "C":
		return strings.ToUpper(strings.TrimSpace(raw))
	case "G":
		return "SG"
	case "F":
		return "SF"
	default:
		return "SF"
	}
}

func upsertToPostgres(players []SyncedPlayer) error {
	config.LoadEnv()
	cfg := config.Load()
	ctx := context.Background()

	db, err := postgres.NewConnection(ctx, cfg.Database)
	if err != nil {
		return err
	}
	defer db.Close()

	rows, err := db.Query(ctx, `SELECT id, abbreviation FROM teams`)
	if err != nil {
		return err
	}
	teamIDs := make(map[string]int)
	for rows.Next() {
		var id int
		var abbr string
		if err := rows.Scan(&id, &abbr); err == nil {
			teamIDs[abbr] = id
		}
	}
	rows.Close()

	count := 0
	for _, p := range players {
		tid, ok := teamIDs[p.Team]
		if !ok {
			continue
		}
		_, err := db.Exec(ctx, `
			INSERT INTO players (
				team_id, name, position, age, salary_usd, contract_years_left,
				ppg, rpg, apg, market_value, potential_tier, is_custom
			)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, FALSE)
			ON CONFLICT (name) DO UPDATE SET
				team_id = EXCLUDED.team_id,
				position = EXCLUDED.position,
				age = EXCLUDED.age,
				salary_usd = EXCLUDED.salary_usd,
				contract_years_left = EXCLUDED.contract_years_left,
				ppg = EXCLUDED.ppg,
				rpg = EXCLUDED.rpg,
				apg = EXCLUDED.apg,
				market_value = EXCLUDED.market_value,
				potential_tier = EXCLUDED.potential_tier,
				updated_at = NOW()
		`, tid, p.Name, p.Position, p.Age, p.SalaryUSD, p.ContractYearsLeft,
			p.PPG, p.RPG, p.APG, p.MarketValue, p.PotentialTier)
		if err == nil {
			count++
		}
	}
	slog.Info("upserted live players into PostgreSQL", "count", count)
	return nil
}

func clampInt(v, minVal, maxVal int) int {
	if v < minVal {
		return minVal
	}
	if v > maxVal {
		return maxVal
	}
	return v
}

func round1(v float64) float64 {
	return math.Round(v*10) / 10
}
