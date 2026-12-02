package postgres

import (
	"context"
	"fmt"

	"github.com/ferdicsantosa/bballtrade/backend/internal/domain/entity"
	"github.com/jackc/pgx/v5/pgxpool"
)

type TeamRepo struct {
	pool *pgxpool.Pool
}

func NewTeamRepository(pool *pgxpool.Pool) *TeamRepo {
	return &TeamRepo{pool: pool}
}

func (r *TeamRepo) ListAll(ctx context.Context) ([]entity.TeamWithPayroll, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT
			t.id, t.abbreviation, t.name, t.conference, t.division,
			t.primary_color, t.secondary_color, t.team_direction,
			COALESCE(SUM(p.salary_usd), 0) AS total_payroll_usd,
			COUNT(p.id) AS player_count
		FROM teams t
		LEFT JOIN players p ON p.team_id = t.id
		GROUP BY t.id
		ORDER BY t.name ASC
	`)
	if err != nil {
		return nil, fmt.Errorf("list teams: %w", err)
	}
	defer rows.Close()

	var teams []entity.TeamWithPayroll
	for rows.Next() {
		var t entity.TeamWithPayroll
		if err := rows.Scan(
			&t.ID, &t.Abbreviation, &t.Name, &t.Conference, &t.Division,
			&t.PrimaryColor, &t.SecondaryColor, &t.TeamDirection,
			&t.TotalPayrollUSD, &t.PlayerCount,
		); err != nil {
			return nil, fmt.Errorf("scan team: %w", err)
		}
		teams = append(teams, t)
	}
	return teams, rows.Err()
}

func (r *TeamRepo) FindByID(ctx context.Context, id int) (*entity.TeamWithPayroll, error) {
	var t entity.TeamWithPayroll
	err := r.pool.QueryRow(ctx, `
		SELECT
			t.id, t.abbreviation, t.name, t.conference, t.division,
			t.primary_color, t.secondary_color, t.team_direction,
			COALESCE(SUM(p.salary_usd), 0) AS total_payroll_usd,
			COUNT(p.id) AS player_count
		FROM teams t
		LEFT JOIN players p ON p.team_id = t.id
		WHERE t.id = $1
		GROUP BY t.id
	`, id).Scan(
		&t.ID, &t.Abbreviation, &t.Name, &t.Conference, &t.Division,
		&t.PrimaryColor, &t.SecondaryColor, &t.TeamDirection,
		&t.TotalPayrollUSD, &t.PlayerCount,
	)
	if err != nil {
		return nil, fmt.Errorf("find team by id %d: %w", id, err)
	}
	return &t, nil
}

func (r *TeamRepo) FindByAbbreviation(ctx context.Context, abbr string) (*entity.TeamWithPayroll, error) {
	var t entity.TeamWithPayroll
	err := r.pool.QueryRow(ctx, `
		SELECT
			t.id, t.abbreviation, t.name, t.conference, t.division,
			t.primary_color, t.secondary_color, t.team_direction,
			COALESCE(SUM(p.salary_usd), 0) AS total_payroll_usd,
			COUNT(p.id) AS player_count
		FROM teams t
		LEFT JOIN players p ON p.team_id = t.id
		WHERE UPPER(t.abbreviation) = UPPER($1)
		GROUP BY t.id
	`, abbr).Scan(
		&t.ID, &t.Abbreviation, &t.Name, &t.Conference, &t.Division,
		&t.PrimaryColor, &t.SecondaryColor, &t.TeamDirection,
		&t.TotalPayrollUSD, &t.PlayerCount,
	)
	if err != nil {
		return nil, fmt.Errorf("find team by abbr %s: %w", abbr, err)
	}
	return &t, nil
}
