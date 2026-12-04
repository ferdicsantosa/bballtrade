package trade

import (
	"context"
	"testing"

	"github.com/ferdicsantosa/bballtrade/backend/internal/application/dto"
	"github.com/ferdicsantosa/bballtrade/backend/internal/application/port"
	"github.com/ferdicsantosa/bballtrade/backend/internal/domain/entity"
	"github.com/ferdicsantosa/bballtrade/backend/internal/domain/service"
)

type mockTeamRepo struct {
	teams map[int]entity.TeamWithPayroll
}

func (m *mockTeamRepo) ListAll(ctx context.Context) ([]entity.TeamWithPayroll, error) {
	out := make([]entity.TeamWithPayroll, 0, len(m.teams))
	for _, t := range m.teams {
		out = append(out, t)
	}
	return out, nil
}
func (m *mockTeamRepo) FindByID(ctx context.Context, id int) (*entity.TeamWithPayroll, error) {
	t := m.teams[id]
	return &t, nil
}
func (m *mockTeamRepo) FindByAbbreviation(ctx context.Context, abbr string) (*entity.TeamWithPayroll, error) {
	for _, t := range m.teams {
		if t.Abbreviation == abbr {
			cp := t
			return &cp, nil
		}
	}
	return nil, nil
}

type mockPlayerRepo struct {
	players []entity.Player
}

func (m *mockPlayerRepo) ListByTeamID(ctx context.Context, teamID int) ([]entity.Player, error) {
	var out []entity.Player
	for _, p := range m.players {
		if p.TeamID == teamID {
			out = append(out, p)
		}
	}
	return out, nil
}
func (m *mockPlayerRepo) FindByID(ctx context.Context, id string) (*entity.Player, error) {
	for _, p := range m.players {
		if p.ID == id {
			cp := p
			return &cp, nil
		}
	}
	return nil, nil
}
func (m *mockPlayerRepo) FindByIDs(ctx context.Context, ids []string) ([]entity.Player, error) {
	set := map[string]bool{}
	for _, id := range ids {
		set[id] = true
	}
	var out []entity.Player
	for _, p := range m.players {
		if set[p.ID] {
			out = append(out, p)
		}
	}
	return out, nil
}
func (m *mockPlayerRepo) Search(ctx context.Context, q string, teamID *int, limit int) ([]entity.Player, error) {
	return m.players, nil
}

type mockHistoryRepo struct{}

func (m *mockHistoryRepo) ListAll(ctx context.Context) ([]entity.HistoricalTrade, error) {
	return []entity.HistoricalTrade{{Season: "2024-25", Title: "Sample Comp", Tier: "superstar"}}, nil
}
func (m *mockHistoryRepo) ListByTiers(ctx context.Context, tiers []string, limit int) ([]entity.HistoricalTrade, error) {
	return m.ListAll(ctx)
}

type mockLLM struct {
	responseJSON string
	calls        int
}

func (m *mockLLM) Chat(ctx context.Context, req port.ChatRequest) (*port.ChatResponse, error) {
	m.calls++
	return &port.ChatResponse{
		Choices: []port.Choice{{Message: port.ChatMessage{Role: "assistant", Content: m.responseJSON}}},
	}, nil
}

func TestEvaluateTrade_CombinesSalaryMathAndAIResponse(t *testing.T) {
	teamRepo := &mockTeamRepo{teams: map[int]entity.TeamWithPayroll{
		1: {Team: entity.Team{ID: 1, Abbreviation: "LAL", Name: "Los Angeles Lakers", TeamDirection: "contender"}, TotalPayrollUSD: 175_000_000},
		2: {Team: entity.Team{ID: 2, Abbreviation: "WAS", Name: "Washington Wizards", TeamDirection: "rebuilding"}, TotalPayrollUSD: 150_000_000},
	}}
	playerRepo := &mockPlayerRepo{players: []entity.Player{
		{ID: "p1", TeamID: 1, TeamAbbreviation: "LAL", Name: "Austin Reaves", SalaryUSD: 14_000_000, MarketValue: 80, PotentialTier: "starter"},
		{ID: "p2", TeamID: 2, TeamAbbreviation: "WAS", Name: "Anthony Davis", SalaryUSD: 58_456_566, MarketValue: 85, PotentialTier: "all_star"},
	}}
	capSvc := service.NewSalaryCapService(140_588_000, 170_814_000, 178_132_000)

	llm := &mockLLM{responseJSON: `{
		"fairness_score": 78,
		"verdict": "favors_team_a",
		"summary": "LAL gets the far stronger player and must add salary filler plus draft capital.",
		"balancing": {
			"team_that_needs_to_add": "LAL",
			"recommended_picks": ["2 Unprotected 1st Round Picks"],
			"recommended_fillers": ["Rui Hachimura"],
			"explanation": "Needed to match AD's $58.4M salary and All-Star value."
		},
		"player_breakdowns": [
			{"player_name": "Anthony Davis", "team_abbr": "WAS", "contract_grade": "B", "value_summary": "Elite two-way big."}
		]
	}`}

	uc := NewUseCase(teamRepo, playerRepo, &mockHistoryRepo{}, capSvc, llm, "gemini-2.5-flash")
	res, err := uc.EvaluateTrade(context.Background(), dto.EvaluateTradeRequest{
		TeamAID:        1,
		TeamAPlayerIDs: []string{"p1"},
		TeamBID:        2,
		TeamBPlayerIDs: []string{"p2"},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.SalaryCheck.OverallCapLegal {
		t.Errorf("expected illegal salary match for $14M vs $58.4M over cap")
	}
	if res.Verdict != "favors_team_a" || res.FairnessScore != 78 {
		t.Errorf("unexpected AI verdict: %s (%d)", res.Verdict, res.FairnessScore)
	}
	if res.Balancing.TeamThatNeedsToAdd != "LAL" {
		t.Errorf("expected LAL to add value, got %s", res.Balancing.TeamThatNeedsToAdd)
	}

	// Second identical call should hit in-memory result cache (0 additional LLM calls).
	_, err = uc.EvaluateTrade(context.Background(), dto.EvaluateTradeRequest{
		TeamAID:        1,
		TeamAPlayerIDs: []string{"p1"},
		TeamBID:        2,
		TeamBPlayerIDs: []string{"p2"},
	})
	if err != nil {
		t.Fatalf("unexpected error on cached call: %v", err)
	}
	if llm.calls != 1 {
		t.Errorf("expected 1 LLM call due to caching, got %d", llm.calls)
	}
}
