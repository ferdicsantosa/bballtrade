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

func TestEvaluateTrade_BalancedValueStillSuggestsCapFillersWhenIllegal(t *testing.T) {
	teamRepo := &mockTeamRepo{teams: map[int]entity.TeamWithPayroll{
		1: {Team: entity.Team{ID: 1, Abbreviation: "GSW", Name: "Golden State Warriors", TeamDirection: "contender"}, TotalPayrollUSD: 199_000_000},
		2: {Team: entity.Team{ID: 2, Abbreviation: "CHA", Name: "Charlotte Hornets", TeamDirection: "rebuilding"}, TotalPayrollUSD: 138_000_000},
	}}
	playerRepo := &mockPlayerRepo{players: []entity.Player{
		{ID: "p1", TeamID: 1, TeamAbbreviation: "GSW", Name: "Kristaps Porzingis", SalaryUSD: 2_100_000, MarketValue: 70, PotentialTier: "starter"},
		{ID: "p3", TeamID: 1, TeamAbbreviation: "GSW", Name: "Buddy Hield", SalaryUSD: 9_200_000, MarketValue: 55, PotentialTier: "veteran"},
		{ID: "p4", TeamID: 1, TeamAbbreviation: "GSW", Name: "Moses Moody", SalaryUSD: 11_500_000, MarketValue: 62, PotentialTier: "role_player"},
		{ID: "p2", TeamID: 2, TeamAbbreviation: "CHA", Name: "Naz Reid", SalaryUSD: 23_280_000, MarketValue: 74, PotentialTier: "starter"},
	}}
	capSvc := service.NewSalaryCapService(140_588_000, 170_814_000, 178_132_000)

	// LLM says balanced deal and leaves recommended_fillers empty
	llm := &mockLLM{responseJSON: `{
		"fairness_score": 48,
		"verdict": "equal",
		"summary": "Balanced value swap.",
		"balancing": {
			"team_that_needs_to_add": "none",
			"recommended_picks": [],
			"recommended_fillers": [],
			"explanation": "Player values are closely aligned."
		},
		"player_breakdowns": []
	}`}

	uc := NewUseCase(teamRepo, playerRepo, &mockHistoryRepo{}, capSvc, llm, "gemini-3.5-flash-lite")
	res, err := uc.EvaluateTrade(context.Background(), dto.EvaluateTradeRequest{
		TeamAID:        1,
		TeamAPlayerIDs: []string{"p1"},
		TeamBID:        2,
		TeamBPlayerIDs: []string{"p2"},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Verdict != "equal" {
		t.Errorf("expected equal verdict, got %s", res.Verdict)
	}
	if len(res.Balancing.RecommendedFillers) == 0 {
		t.Fatalf("expected deterministic cap fillers to be populated for GSW")
	}
	if res.Balancing.TeamThatNeedsToAdd != "GSW" {
		t.Errorf("expected GSW to add fillers, got %s", res.Balancing.TeamThatNeedsToAdd)
	}
}

func TestComputeScoreFromVerdict(t *testing.T) {
	cases := []struct {
		name      string
		favored   string
		margin    int
		fallback  int
		wantScore int
	}{
		{name: "team A wins by 22", favored: "GSW", margin: 22, fallback: 45, wantScore: 72},
		{name: "team B wins by 20", favored: "CHA", margin: 20, fallback: 55, wantScore: 30},
		{name: "even trade", favored: "EVEN", margin: 10, fallback: 45, wantScore: 50},
		{name: "team_a alias", favored: "team_a", margin: 15, fallback: 40, wantScore: 65},
		{name: "team_b alias", favored: "team_b", margin: 35, fallback: 80, wantScore: 15},
		{name: "clamps margin over 50", favored: "GSW", margin: 90, fallback: 50, wantScore: 100},
		{name: "fallback when empty", favored: "", margin: 0, fallback: 62, wantScore: 62},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := computeScoreFromVerdict(tc.favored, tc.margin, tc.fallback, "GSW", "CHA")
			if got != tc.wantScore {
				t.Errorf("got %d, want %d", got, tc.wantScore)
			}
		})
	}
}

func TestEvaluateTrade_MultiTeamThreeTeams(t *testing.T) {
	teamRepo := &mockTeamRepo{teams: map[int]entity.TeamWithPayroll{
		1: {Team: entity.Team{ID: 1, Abbreviation: "PHX", Name: "Phoenix Suns", TeamDirection: "contender"}, TotalPayrollUSD: 195_000_000},
		2: {Team: entity.Team{ID: 2, Abbreviation: "HOU", Name: "Houston Rockets", TeamDirection: "playoff"}, TotalPayrollUSD: 150_000_000},
		3: {Team: entity.Team{ID: 3, Abbreviation: "BKN", Name: "Brooklyn Nets", TeamDirection: "rebuilding"}, TotalPayrollUSD: 120_000_000},
	}}
	playerRepo := &mockPlayerRepo{players: []entity.Player{
		{ID: "p1", TeamID: 1, TeamAbbreviation: "PHX", Name: "Kevin Durant", SalaryUSD: 51_000_000, MarketValue: 90, PotentialTier: "superstar"},
		{ID: "p2", TeamID: 2, TeamAbbreviation: "HOU", Name: "Jalen Green", SalaryUSD: 33_000_000, MarketValue: 74, PotentialTier: "starter"},
		{ID: "p3", TeamID: 2, TeamAbbreviation: "HOU", Name: "Dillon Brooks", SalaryUSD: 18_000_000, MarketValue: 62, PotentialTier: "role_player"},
		{ID: "p4", TeamID: 3, TeamAbbreviation: "BKN", Name: "Cam Johnson", SalaryUSD: 20_000_000, MarketValue: 70, PotentialTier: "starter"},
	}}
	capSvc := service.NewSalaryCapService(140_588_000, 170_814_000, 178_132_000, 188_931_000)

	llm := &mockLLM{responseJSON: `{
		"summary": "Houston lands a superstar while Phoenix and Brooklyn retool.",
		"team_grades": [
			{"team_abbr": "PHX", "grade": "B+", "verdict_label": "Solid Value", "rationale": "PHX gets younger wings and cap relief."},
			{"team_abbr": "HOU", "grade": "A", "verdict_label": "Big Winner", "rationale": "HOU adds an elite scorer for a title push."},
			{"team_abbr": "BKN", "grade": "B", "verdict_label": "Balanced", "rationale": "BKN collects veteran salary and a pick."}
		],
		"balancing": {"team_that_needs_to_add": "none", "recommended_picks": [], "recommended_fillers": [], "explanation": "Clean 3-team balance."},
		"player_breakdowns": []
	}`}

	uc := NewUseCase(teamRepo, playerRepo, &mockHistoryRepo{}, capSvc, llm, "gemini-3.5-flash-lite")
	res, err := uc.EvaluateTrade(context.Background(), dto.EvaluateTradeRequest{
		Teams: []dto.MultiTeamEntry{
			{TeamID: 1, Goal: "rebuild_picks", OutgoingPlayers: []dto.MultiTeamOutgoingPlayer{{PlayerID: "p1", ToTeamID: 2}}},
			{TeamID: 2, Goal: "win_now", OutgoingPlayers: []dto.MultiTeamOutgoingPlayer{{PlayerID: "p2", ToTeamID: 1}, {PlayerID: "p3", ToTeamID: 3}}, OutgoingPicks: []dto.MultiTeamOutgoingPick{{Round: 1, Count: 1, ToTeamID: 1}}},
			{TeamID: 3, Goal: "clear_cap", OutgoingPlayers: []dto.MultiTeamOutgoingPlayer{{PlayerID: "p4", ToTeamID: 1}}},
		},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !res.IsMultiTeam || res.Verdict != "multi_team" {
		t.Fatalf("expected multi_team verdict, got isMulti=%v verdict=%s", res.IsMultiTeam, res.Verdict)
	}
	if len(res.TeamGrades) != 3 {
		t.Fatalf("expected 3 team grades, got %d", len(res.TeamGrades))
	}
	if len(res.SalaryCheck.Teams) != 3 {
		t.Fatalf("expected 3 team salary impacts, got %d", len(res.SalaryCheck.Teams))
	}
	// Verify deterministic receives mapping for PHX (Jalen Green + Cam Johnson)
	if len(res.TeamGrades[0].ReceivesPlayers) != 2 {
		t.Errorf("expected PHX to receive 2 players, got %v", res.TeamGrades[0].ReceivesPlayers)
	}
}
