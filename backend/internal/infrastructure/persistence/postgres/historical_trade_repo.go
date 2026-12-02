package postgres

import (
	"context"
	"fmt"

	"github.com/ferdicsantosa/bballtrade/backend/internal/domain/entity"
	"github.com/jackc/pgx/v5/pgxpool"
)

type HistoricalTradeRepo struct {
	pool *pgxpool.Pool
}

func NewHistoricalTradeRepository(pool *pgxpool.Pool) *HistoricalTradeRepo {
	return &HistoricalTradeRepo{pool: pool}
}

func (r *HistoricalTradeRepo) ListAll(ctx context.Context) ([]entity.HistoricalTrade, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, season, title, tier, summary, valuation_lesson
		FROM historical_trades
		ORDER BY id ASC
	`)
	if err != nil {
		return nil, fmt.Errorf("list historical trades: %w", err)
	}
	defer rows.Close()

	var trades []entity.HistoricalTrade
	for rows.Next() {
		var t entity.HistoricalTrade
		if err := rows.Scan(&t.ID, &t.Season, &t.Title, &t.Tier, &t.Summary, &t.ValuationLesson); err != nil {
			return nil, fmt.Errorf("scan historical trade: %w", err)
		}
		trades = append(trades, t)
	}
	return trades, rows.Err()
}

func (r *HistoricalTradeRepo) ListByTiers(ctx context.Context, tiers []string, limit int) ([]entity.HistoricalTrade, error) {
	if limit <= 0 {
		limit = 6
	}
	if len(tiers) == 0 {
		return r.ListAll(ctx)
	}

	rows, err := r.pool.Query(ctx, `
		SELECT id, season, title, tier, summary, valuation_lesson
		FROM historical_trades
		WHERE tier = ANY($1::text[])
		ORDER BY season DESC, id ASC
		LIMIT $2
	`, tiers, limit)
	if err != nil {
		return nil, fmt.Errorf("list historical trades by tiers: %w", err)
	}
	defer rows.Close()

	var trades []entity.HistoricalTrade
	for rows.Next() {
		var t entity.HistoricalTrade
		if err := rows.Scan(&t.ID, &t.Season, &t.Title, &t.Tier, &t.Summary, &t.ValuationLesson); err != nil {
			return nil, fmt.Errorf("scan historical trade: %w", err)
		}
		trades = append(trades, t)
	}
	return trades, rows.Err()
}
