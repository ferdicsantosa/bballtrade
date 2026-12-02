package roster

import (
	"context"

	"github.com/ferdicsantosa/bballtrade/backend/internal/domain/entity"
	"github.com/ferdicsantosa/bballtrade/backend/internal/domain/repository"
	"github.com/ferdicsantosa/bballtrade/backend/internal/domain/service"
)

type UseCase struct {
	teams   repository.TeamRepository
	players repository.PlayerRepository
	capSvc  *service.SalaryCapService
}

func NewUseCase(
	teams repository.TeamRepository,
	players repository.PlayerRepository,
	capSvc *service.SalaryCapService,
) *UseCase {
	return &UseCase{
		teams:   teams,
		players: players,
		capSvc:  capSvc,
	}
}

type TeamsResponse struct {
	Thresholds entity.CapThresholds     `json:"thresholds"`
	Teams      []entity.TeamWithPayroll `json:"teams"`
}

func (uc *UseCase) ListTeams(ctx context.Context) (*TeamsResponse, error) {
	teams, err := uc.teams.ListAll(ctx)
	if err != nil {
		return nil, err
	}
	for i := range teams {
		teams[i].CapStatus = uc.capSvc.ClassifyPayroll(teams[i].TotalPayrollUSD)
		teams[i].CapWarnings = uc.capSvc.TeamCapWarnings(teams[i].Abbreviation, teams[i].TotalPayrollUSD)
	}
	return &TeamsResponse{
		Thresholds: uc.capSvc.Thresholds(),
		Teams:      teams,
	}, nil
}

func (uc *UseCase) ListTeamPlayers(ctx context.Context, teamID int) ([]entity.Player, error) {
	return uc.players.ListByTeamID(ctx, teamID)
}

func (uc *UseCase) SearchPlayers(ctx context.Context, query string, teamID *int, limit int) ([]entity.Player, error) {
	return uc.players.Search(ctx, query, teamID, limit)
}
