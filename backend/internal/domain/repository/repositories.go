package repository

import (
	"context"

	"github.com/ferdicsantosa/bballtrade/backend/internal/domain/entity"
)

type TeamRepository interface {
	ListAll(ctx context.Context) ([]entity.TeamWithPayroll, error)
	FindByID(ctx context.Context, id int) (*entity.TeamWithPayroll, error)
	FindByAbbreviation(ctx context.Context, abbr string) (*entity.TeamWithPayroll, error)
}

type PlayerRepository interface {
	ListByTeamID(ctx context.Context, teamID int) ([]entity.Player, error)
	FindByID(ctx context.Context, id string) (*entity.Player, error)
	FindByIDs(ctx context.Context, ids []string) ([]entity.Player, error)
	Search(ctx context.Context, query string, teamID *int, limit int) ([]entity.Player, error)
}

type HistoricalTradeRepository interface {
	ListAll(ctx context.Context) ([]entity.HistoricalTrade, error)
	ListByTiers(ctx context.Context, tiers []string, limit int) ([]entity.HistoricalTrade, error)
}
