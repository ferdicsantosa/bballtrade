package postgres

import (
	"context"
	"fmt"
	"strings"

	"github.com/ferdicsantosa/bballtrade/backend/internal/domain/entity"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PlayerRepo struct {
	pool *pgxpool.Pool
}

func NewPlayerRepository(pool *pgxpool.Pool) *PlayerRepo {
	return &PlayerRepo{pool: pool}
}

func (r *PlayerRepo) ListByTeamID(ctx context.Context, teamID int) ([]entity.Player, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT
			p.id::text, p.team_id, t.abbreviation, p.name, p.position, p.age,
			p.salary_usd, p.contract_years_left, p.ppg, p.rpg, p.apg,
			p.market_value, p.potential_tier, p.is_custom, p.created_at, p.updated_at
		FROM players p
		JOIN teams t ON t.id = p.team_id
		WHERE p.team_id = $1
		ORDER BY p.salary_usd DESC, p.market_value DESC, p.name ASC
	`, teamID)
	if err != nil {
		return nil, fmt.Errorf("list players by team %d: %w", teamID, err)
	}
	defer rows.Close()

	return scanPlayers(rows)
}

func (r *PlayerRepo) FindByID(ctx context.Context, id string) (*entity.Player, error) {
	var p entity.Player
	err := r.pool.QueryRow(ctx, `
		SELECT
			p.id::text, p.team_id, t.abbreviation, p.name, p.position, p.age,
			p.salary_usd, p.contract_years_left, p.ppg, p.rpg, p.apg,
			p.market_value, p.potential_tier, p.is_custom, p.created_at, p.updated_at
		FROM players p
		JOIN teams t ON t.id = p.team_id
		WHERE p.id = $1::uuid
	`, id).Scan(
		&p.ID, &p.TeamID, &p.TeamAbbreviation, &p.Name, &p.Position, &p.Age,
		&p.SalaryUSD, &p.ContractYearsLeft, &p.PPG, &p.RPG, &p.APG,
		&p.MarketValue, &p.PotentialTier, &p.IsCustom, &p.CreatedAt, &p.UpdatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("find player %s: %w", id, err)
	}
	return &p, nil
}

func (r *PlayerRepo) FindByIDs(ctx context.Context, ids []string) ([]entity.Player, error) {
	if len(ids) == 0 {
		return []entity.Player{}, nil
	}
	rows, err := r.pool.Query(ctx, `
		SELECT
			p.id::text, p.team_id, t.abbreviation, p.name, p.position, p.age,
			p.salary_usd, p.contract_years_left, p.ppg, p.rpg, p.apg,
			p.market_value, p.potential_tier, p.is_custom, p.created_at, p.updated_at
		FROM players p
		JOIN teams t ON t.id = p.team_id
		WHERE p.id = ANY($1::uuid[])
		ORDER BY p.salary_usd DESC
	`, ids)
	if err != nil {
		return nil, fmt.Errorf("find players by ids: %w", err)
	}
	defer rows.Close()

	return scanPlayers(rows)
}

func (r *PlayerRepo) Search(ctx context.Context, query string, teamID *int, limit int) ([]entity.Player, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}

	q := strings.TrimSpace(query)
	var args []any
	var clauses []string
	argIdx := 1

	if q != "" {
		clauses = append(clauses, fmt.Sprintf("LOWER(p.name) LIKE LOWER($%d)", argIdx))
		args = append(args, "%"+q+"%")
		argIdx++
	}
	if teamID != nil && *teamID > 0 {
		clauses = append(clauses, fmt.Sprintf("p.team_id = $%d", argIdx))
		args = append(args, *teamID)
		argIdx++
	}

	where := ""
	if len(clauses) > 0 {
		where = "WHERE " + strings.Join(clauses, " AND ")
	}

	sqlQuery := fmt.Sprintf(`
		SELECT
			p.id::text, p.team_id, t.abbreviation, p.name, p.position, p.age,
			p.salary_usd, p.contract_years_left, p.ppg, p.rpg, p.apg,
			p.market_value, p.potential_tier, p.is_custom, p.created_at, p.updated_at
		FROM players p
		JOIN teams t ON t.id = p.team_id
		%s
		ORDER BY p.market_value DESC, p.salary_usd DESC, p.name ASC
		LIMIT $%d
	`, where, argIdx)
	args = append(args, limit)

	rows, err := r.pool.Query(ctx, sqlQuery, args...)
	if err != nil {
		return nil, fmt.Errorf("search players: %w", err)
	}
	defer rows.Close()

	return scanPlayers(rows)
}

type rowScanner interface {
	Next() bool
	Scan(dest ...any) error
	Err() error
}

func scanPlayers(rows rowScanner) ([]entity.Player, error) {
	players := make([]entity.Player, 0)
	for rows.Next() {
		var p entity.Player
		if err := rows.Scan(
			&p.ID, &p.TeamID, &p.TeamAbbreviation, &p.Name, &p.Position, &p.Age,
			&p.SalaryUSD, &p.ContractYearsLeft, &p.PPG, &p.RPG, &p.APG,
			&p.MarketValue, &p.PotentialTier, &p.IsCustom, &p.CreatedAt, &p.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan player: %w", err)
		}
		players = append(players, p)
	}
	return players, rows.Err()
}
