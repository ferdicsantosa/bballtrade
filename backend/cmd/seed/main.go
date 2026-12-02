package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"

	"github.com/ferdicsantosa/bballtrade/backend/internal/infrastructure/config"
	"github.com/ferdicsantosa/bballtrade/backend/internal/infrastructure/persistence/postgres"
)

type teamSeed struct {
	Abbreviation   string `json:"abbreviation"`
	Name           string `json:"name"`
	Conference     string `json:"conference"`
	Division       string `json:"division"`
	PrimaryColor   string `json:"primary_color"`
	SecondaryColor string `json:"secondary_color"`
	TeamDirection  string `json:"team_direction"`
}

type playerSeed struct {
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

type historicalTradeSeed struct {
	Season          string `json:"season"`
	Title           string `json:"title"`
	Tier            string `json:"tier"`
	Summary         string `json:"summary"`
	ValuationLesson string `json:"valuation_lesson"`
}

func main() {
	dataDir := flag.String("data-dir", "data", "Path to directory containing teams.json, players.json, and historical_trades.json")
	flag.Parse()

	config.LoadEnv()
	cfg := config.Load()

	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	ctx := context.Background()

	db, err := postgres.NewConnection(ctx, cfg.Database)
	if err != nil {
		slog.Error("failed to connect to postgres", "error", err)
		os.Exit(1)
	}
	defer db.Close()

	if err := postgres.RunMigrations(ctx, db); err != nil {
		slog.Error("failed to run migrations", "error", err)
		os.Exit(1)
	}

	teams, err := readJSON[[]teamSeed](filepath.Join(*dataDir, "teams.json"))
	if err != nil {
		slog.Error("failed to load teams.json", "error", err)
		os.Exit(1)
	}

	teamIDByAbbr := make(map[string]int, len(teams))
	for _, t := range teams {
		var id int
		err := db.QueryRow(ctx, `
			INSERT INTO teams (abbreviation, name, conference, division, primary_color, secondary_color, team_direction)
			VALUES ($1, $2, $3, $4, $5, $6, $7)
			ON CONFLICT (abbreviation) DO UPDATE SET
				name = EXCLUDED.name,
				conference = EXCLUDED.conference,
				division = EXCLUDED.division,
				primary_color = EXCLUDED.primary_color,
				secondary_color = EXCLUDED.secondary_color,
				team_direction = EXCLUDED.team_direction
			RETURNING id
		`, t.Abbreviation, t.Name, t.Conference, t.Division, t.PrimaryColor, t.SecondaryColor, t.TeamDirection).Scan(&id)
		if err != nil {
			slog.Error("failed to upsert team", "team", t.Abbreviation, "error", err)
			os.Exit(1)
		}
		teamIDByAbbr[t.Abbreviation] = id
	}
	slog.Info("seeded teams", "count", len(teamIDByAbbr))

	players, err := readJSON[[]playerSeed](filepath.Join(*dataDir, "players.json"))
	if err != nil {
		slog.Error("failed to load players.json", "error", err)
		os.Exit(1)
	}

	seededPlayers := 0
	for _, p := range players {
		teamID, ok := teamIDByAbbr[p.Team]
		if !ok {
			slog.Warn("skipping player with unknown team", "player", p.Name, "team", p.Team)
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
			slog.Error("failed to upsert player", "player", p.Name, "error", err)
			os.Exit(1)
		}
		seededPlayers++
	}
	slog.Info("seeded players", "count", seededPlayers)

	trades, err := readJSON[[]historicalTradeSeed](filepath.Join(*dataDir, "historical_trades.json"))
	if err != nil {
		slog.Error("failed to load historical_trades.json", "error", err)
		os.Exit(1)
	}

	for _, tr := range trades {
		_, err := db.Exec(ctx, `
			INSERT INTO historical_trades (season, title, tier, summary, valuation_lesson)
			VALUES ($1, $2, $3, $4, $5)
			ON CONFLICT (title) DO UPDATE SET
				season = EXCLUDED.season,
				tier = EXCLUDED.tier,
				summary = EXCLUDED.summary,
				valuation_lesson = EXCLUDED.valuation_lesson
		`, tr.Season, tr.Title, tr.Tier, tr.Summary, tr.ValuationLesson)
		if err != nil {
			slog.Error("failed to upsert historical trade", "title", tr.Title, "error", err)
			os.Exit(1)
		}
	}
	slog.Info("seeded historical trades", "count", len(trades))
}

func readJSON[T any](path string) (T, error) {
	var zero T
	b, err := os.ReadFile(path)
	if err != nil {
		return zero, fmt.Errorf("read %s: %w", path, err)
	}
	var out T
	if err := json.Unmarshal(b, &out); err != nil {
		return zero, fmt.Errorf("unmarshal %s: %w", path, err)
	}
	return out, nil
}
