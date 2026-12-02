package main

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"math"
	"os"
	"sort"
	"strconv"
	"strings"

	"github.com/ferdicsantosa/bballtrade/backend/internal/infrastructure/config"
	"github.com/ferdicsantosa/bballtrade/backend/internal/infrastructure/persistence/postgres"
)

type ImportedPlayer struct {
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

type statsRow struct {
	Name     string
	Team     string
	Position string
	Age      int
	PPG      float64
	RPG      float64
	APG      float64
}

type contractRow struct {
	Name      string
	Team      string
	SalaryUSD int64
	YearsLeft int
}

// Basketball-Reference uses BRK/CHO/PHO while standard NBA abbreviations are BKN/CHA/PHX.
var teamAliasMap = map[string]string{
	"BRK": "BKN",
	"CHO": "CHA",
	"PHO": "PHX",
}

func main() {
	statsPath := flag.String("stats", "", "Path to Basketball-Reference Per-Game Stats CSV")
	contractsPath := flag.String("contracts", "", "Path to Basketball-Reference Player Contracts CSV")
	outJSON := flag.String("out", "", "Optional output path to write merged players JSON (e.g. data/players.json)")
	writeDB := flag.Bool("db", true, "Upsert merged players directly into PostgreSQL")
	flag.Parse()

	if *statsPath == "" || *contractsPath == "" {
		fmt.Fprintln(os.Stderr, "Usage: go run ./cmd/importcsv --stats=per_game.csv --contracts=contracts.csv [--out=data/players.json] [--db=true]")
		os.Exit(1)
	}

	statsFile, err := os.Open(*statsPath)
	if err != nil {
		slog.Error("open stats csv", "error", err)
		os.Exit(1)
	}
	defer statsFile.Close()

	contractsFile, err := os.Open(*contractsPath)
	if err != nil {
		slog.Error("open contracts csv", "error", err)
		os.Exit(1)
	}
	defer contractsFile.Close()

	players, err := MergeBasketballReferenceCSVs(statsFile, contractsFile)
	if err != nil {
		slog.Error("merge csvs failed", "error", err)
		os.Exit(1)
	}
	slog.Info("merged players from CSV", "count", len(players))

	if *outJSON != "" {
		b, err := json.MarshalIndent(players, "", "  ")
		if err != nil {
			slog.Error("marshal json", "error", err)
			os.Exit(1)
		}
		if err := os.WriteFile(*outJSON, b, 0o644); err != nil {
			slog.Error("write json", "error", err)
			os.Exit(1)
		}
		slog.Info("wrote merged players JSON", "path", *outJSON)
	}

	if *writeDB {
		config.LoadEnv()
		cfg := config.Load()
		ctx := context.Background()

		db, err := postgres.NewConnection(ctx, cfg.Database)
		if err != nil {
			slog.Error("connect postgres", "error", err)
			os.Exit(1)
		}
		defer db.Close()

		rows, err := db.Query(ctx, `SELECT id, abbreviation FROM teams`)
		if err != nil {
			slog.Error("query teams", "error", err)
			os.Exit(1)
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

		upserted := 0
		for _, p := range players {
			teamID, ok := teamIDs[p.Team]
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
			`, teamID, p.Name, p.Position, p.Age, p.SalaryUSD, p.ContractYearsLeft,
				p.PPG, p.RPG, p.APG, p.MarketValue, p.PotentialTier)
			if err != nil {
				slog.Warn("failed to upsert player", "player", p.Name, "error", err)
				continue
			}
			upserted++
		}
		slog.Info("upserted players into PostgreSQL", "count", upserted)
	}
}

// MergeBasketballReferenceCSVs parses and joins Basketball-Reference per-game stats and contracts CSVs.
func MergeBasketballReferenceCSVs(statsReader, contractsReader io.Reader) ([]ImportedPlayer, error) {
	statsByName, err := parseStatsCSV(statsReader)
	if err != nil {
		return nil, fmt.Errorf("parse stats csv: %w", err)
	}

	contractsByName, err := parseContractsCSV(contractsReader)
	if err != nil {
		return nil, fmt.Errorf("parse contracts csv: %w", err)
	}

	var merged []ImportedPlayer
	for key, st := range statsByName {
		ct, hasContract := contractsByName[key]
		team := st.Team
		var salary int64 = 2_500_000
		yearsLeft := 1

		if hasContract {
			if ct.Team != "" {
				team = ct.Team
			}
			if ct.SalaryUSD > 0 {
				salary = ct.SalaryUSD
			}
			if ct.YearsLeft > 0 {
				yearsLeft = ct.YearsLeft
			}
		}

		if team == "" {
			continue
		}

		mv, tier := estimateValueAndTier(st.PPG, st.RPG, st.APG, st.Age, salary)
		merged = append(merged, ImportedPlayer{
			Team:              team,
			Name:              st.Name,
			Position:          normalizePosition(st.Position),
			Age:               clampInt(st.Age, 18, 50),
			SalaryUSD:         salary,
			ContractYearsLeft: clampInt(yearsLeft, 1, 6),
			PPG:               round1(st.PPG),
			RPG:               round1(st.RPG),
			APG:               round1(st.APG),
			MarketValue:       mv,
			PotentialTier:     tier,
		})
	}

	sort.Slice(merged, func(i, j int) bool {
		if merged[i].Team != merged[j].Team {
			return merged[i].Team < merged[j].Team
		}
		return merged[i].MarketValue > merged[j].MarketValue
	})

	return merged, nil
}

func parseStatsCSV(r io.Reader) (map[string]statsRow, error) {
	cr := csv.NewReader(r)
	cr.FieldsPerRecord = -1

	records, err := cr.ReadAll()
	if err != nil {
		return nil, err
	}

	headerIdx := -1
	col := map[string]int{}
	for i, row := range records {
		for j, cell := range row {
			if strings.EqualFold(strings.TrimSpace(cell), "Player") {
				headerIdx = i
				for k, h := range row {
					col[strings.ToLower(strings.TrimSpace(h))] = k
				}
				_ = j
				break
			}
		}
		if headerIdx >= 0 {
			break
		}
	}
	if headerIdx < 0 {
		return nil, fmt.Errorf("could not find 'Player' header row in stats CSV")
	}

	out := make(map[string]statsRow)
	for _, row := range records[headerIdx+1:] {
		name := cleanPlayerName(getCol(row, col, "player"))
		if name == "" || strings.EqualFold(name, "Player") || strings.EqualFold(name, "League Average") {
			continue
		}

		teamRaw := getCol(row, col, "team")
		if teamRaw == "" {
			teamRaw = getCol(row, col, "tm")
		}
		team := normalizeTeam(teamRaw)
		// Skip multi-team aggregate rows (e.g. TOT, 2TM, 3TM) so we keep the player's actual team row.
		if isMultiTeamSummary(team) {
			continue
		}

		age, _ := strconv.Atoi(getCol(row, col, "age"))
		ppg, _ := strconv.ParseFloat(getCol(row, col, "pts"), 64)
		rpg, _ := strconv.ParseFloat(getCol(row, col, "trb"), 64)
		apg, _ := strconv.ParseFloat(getCol(row, col, "ast"), 64)
		pos := getCol(row, col, "pos")

		key := normalizeNameKey(name)
		// Overwriting with later rows naturally retains the team the player finished the season on.
		out[key] = statsRow{
			Name:     name,
			Team:     team,
			Position: pos,
			Age:      age,
			PPG:      ppg,
			RPG:      rpg,
			APG:      apg,
		}
	}

	return out, nil
}

func parseContractsCSV(r io.Reader) (map[string]contractRow, error) {
	cr := csv.NewReader(r)
	cr.FieldsPerRecord = -1

	records, err := cr.ReadAll()
	if err != nil {
		return nil, err
	}

	headerIdx := -1
	var headers []string
	col := map[string]int{}
	for i, row := range records {
		for _, cell := range row {
			if strings.EqualFold(strings.TrimSpace(cell), "Player") {
				headerIdx = i
				headers = row
				for k, h := range row {
					col[strings.ToLower(strings.TrimSpace(h))] = k
				}
				break
			}
		}
		if headerIdx >= 0 {
			break
		}
	}
	if headerIdx < 0 {
		return nil, fmt.Errorf("could not find 'Player' header row in contracts CSV")
	}

	// Identify season salary columns (e.g. "2024-25", "2025-26", "2026-27")
	var salaryCols []int
	for idx, h := range headers {
		trimmed := strings.TrimSpace(h)
		if len(trimmed) == 7 && trimmed[4] == '-' && strings.HasPrefix(trimmed, "20") {
			salaryCols = append(salaryCols, idx)
		}
	}

	out := make(map[string]contractRow)
	for _, row := range records[headerIdx+1:] {
		name := cleanPlayerName(getCol(row, col, "player"))
		if name == "" || strings.EqualFold(name, "Player") {
			continue
		}

		teamRaw := getCol(row, col, "tm")
		if teamRaw == "" {
			teamRaw = getCol(row, col, "team")
		}
		team := normalizeTeam(teamRaw)

		var currentSalary int64
		yearsLeft := 0
		for _, sc := range salaryCols {
			if sc < len(row) {
				amt := parseCurrency(row[sc])
				if amt > 0 {
					if currentSalary == 0 {
						currentSalary = amt
					}
					yearsLeft++
				}
			}
		}

		if currentSalary == 0 {
			continue
		}

		key := normalizeNameKey(name)
		// Keep first (highest/primary) contract row if player appears twice (e.g. dead cap).
		if existing, exists := out[key]; !exists || currentSalary > existing.SalaryUSD {
			out[key] = contractRow{
				Name:      name,
				Team:      team,
				SalaryUSD: currentSalary,
				YearsLeft: yearsLeft,
			}
		}
	}

	return out, nil
}

func estimateValueAndTier(ppg, rpg, apg float64, age int, salaryUSD int64) (int, string) {
	// Simple production composite score.
	prod := ppg*1.8 + rpg*1.1 + apg*1.5

	// Age factor: young players get upside bump, older veterans get slight discount.
	ageAdj := 0.0
	switch {
	case age <= 22:
		ageAdj = 10
	case age <= 25:
		ageAdj = 6
	case age <= 29:
		ageAdj = 2
	case age >= 34:
		ageAdj = -8
	case age >= 31:
		ageAdj = -3
	}

	// Contract efficiency tweak.
	contractAdj := 0.0
	if salaryUSD > 40_000_000 && prod < 52 {
		contractAdj = -8
	} else if salaryUSD < 15_000_000 && prod >= 32 {
		contractAdj = 5
	}

	score := int(math.Round(30 + prod*0.95 + ageAdj + contractAdj))
	score = clampInt(score, 20, 99)

	var tier string
	switch {
	case score >= 90:
		tier = "superstar"
	case score >= 80:
		tier = "all_star"
	case age <= 23 && score >= 65:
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

func normalizeTeam(raw string) string {
	t := strings.ToUpper(strings.TrimSpace(raw))
	if mapped, ok := teamAliasMap[t]; ok {
		return mapped
	}
	return t
}

func isMultiTeamSummary(team string) bool {
	return team == "TOT" || strings.HasSuffix(team, "TM")
}

func normalizePosition(raw string) string {
	p := strings.ToUpper(strings.TrimSpace(raw))
	if idx := strings.Index(p, "-"); idx > 0 {
		p = p[:idx]
	}
	switch p {
	case "PG", "SG", "SF", "PF", "C":
		return p
	default:
		return "SF"
	}
}

func cleanPlayerName(raw string) string {
	name := strings.TrimSpace(raw)
	name = strings.TrimSuffix(name, "*")
	return strings.TrimSpace(name)
}

func normalizeNameKey(name string) string {
	return strings.ToLower(strings.TrimSpace(name))
}

func parseCurrency(raw string) int64 {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "$")
	s = strings.ReplaceAll(s, ",", "")
	if s == "" {
		return 0
	}
	v, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return 0
	}
	return v
}

func getCol(row []string, col map[string]int, name string) string {
	idx, ok := col[name]
	if !ok || idx >= len(row) {
		return ""
	}
	return strings.TrimSpace(row[idx])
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
