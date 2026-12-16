package service

import (
	"testing"

	"github.com/ferdicsantosa/bballtrade/backend/internal/domain/entity"
)

func newTestCapService() *SalaryCapService {
	return NewSalaryCapService(140_588_000, 170_814_000, 178_132_000)
}

func TestEvaluateTrade_UnderCapAbsorbsSalary(t *testing.T) {
	svc := newTestCapService()

	teamA := entity.TeamWithPayroll{
		Team:            entity.Team{ID: 1, Abbreviation: "DET"},
		TotalPayrollUSD: 110_000_000,
	}
	teamB := entity.TeamWithPayroll{
		Team:            entity.Team{ID: 2, Abbreviation: "LAL"},
		TotalPayrollUSD: 165_000_000,
	}

	res := svc.EvaluateTrade(
		teamA,
		[]entity.Player{{Name: "Guard A", SalaryUSD: 5_000_000}},
		teamB,
		[]entity.Player{{Name: "Forward B", SalaryUSD: 25_000_000}},
	)

	if !res.OverallCapLegal {
		t.Fatalf("expected trade to be legal since DET stays under cap and LAL sheds salary; warnings=%v", res.SummaryWarnings)
	}
	if res.TeamA.PostTradePayrollUSD != 130_000_000 {
		t.Errorf("expected DET post payroll 130M, got %d", res.TeamA.PostTradePayrollUSD)
	}
	if res.TeamA.PostTradeCapStatus != entity.CapStatusUnderCap {
		t.Errorf("expected DET under_cap, got %s", res.TeamA.PostTradeCapStatus)
	}
}

func TestEvaluateTrade_OverCapValidMatch(t *testing.T) {
	svc := newTestCapService()

	teamA := entity.TeamWithPayroll{
		Team:            entity.Team{ID: 1, Abbreviation: "BOS"},
		TotalPayrollUSD: 180_000_000,
	}
	teamB := entity.TeamWithPayroll{
		Team:            entity.Team{ID: 2, Abbreviation: "NYK"},
		TotalPayrollUSD: 175_000_000,
	}

	// Outgoing 30M -> max incoming = 37.5M + 250k = 37.75M. Incoming 35M is valid.
	res := svc.EvaluateTrade(
		teamA,
		[]entity.Player{{Name: "Player A", SalaryUSD: 30_000_000}},
		teamB,
		[]entity.Player{{Name: "Player B", SalaryUSD: 35_000_000}},
	)

	if !res.OverallCapLegal {
		t.Fatalf("expected legal match, got warnings=%v", res.SummaryWarnings)
	}
	if res.TeamA.PostTradeCapStatus != entity.CapStatusOverFirstApron {
		t.Errorf("expected BOS over_first_apron, got %s", res.TeamA.PostTradeCapStatus)
	}
	if len(res.TeamA.Warnings) == 0 {
		t.Errorf("expected first apron warning for BOS")
	}
}

func TestEvaluateTrade_OverCapInvalidMatchCalculatesFillerGap(t *testing.T) {
	svc := newTestCapService()

	teamA := entity.TeamWithPayroll{
		Team:            entity.Team{ID: 1, Abbreviation: "LAL"},
		TotalPayrollUSD: 155_000_000,
	}
	teamB := entity.TeamWithPayroll{
		Team:            entity.Team{ID: 2, Abbreviation: "WAS"},
		TotalPayrollUSD: 155_000_000,
	}

	// LAL sends $20M, receives $40M -> max allowed is $25.25M.
	// Needed total outgoing = ceil((40,000,000 - 250,000) / 1.25) = 31,800,000 -> filler needed = 11,800,000.
	res := svc.EvaluateTrade(
		teamA,
		[]entity.Player{{Name: "Filler A", SalaryUSD: 20_000_000}},
		teamB,
		[]entity.Player{{Name: "Star B", SalaryUSD: 40_000_000}},
	)

	if res.OverallCapLegal {
		t.Fatalf("expected illegal salary match")
	}
	if res.TeamA.SalaryMatchValid {
		t.Errorf("expected TeamA salary match invalid")
	}
	if !res.TeamB.SalaryMatchValid {
		t.Errorf("expected TeamB salary match valid (shedding salary)")
	}
	if res.TeamA.FillerNeededUSD != 11_800_000 {
		t.Errorf("expected filler needed 11,800,000, got %d", res.TeamA.FillerNeededUSD)
	}
}

func TestEvaluateTrade_SecondApron100PercentRule(t *testing.T) {
	svc := newTestCapService()

	teamA := entity.TeamWithPayroll{
		Team:            entity.Team{ID: 1, Abbreviation: "PHX"},
		TotalPayrollUSD: 205_000_000, // Over Second Apron ($188.93M)
	}
	teamB := entity.TeamWithPayroll{
		Team:            entity.Team{ID: 2, Abbreviation: "CHA"},
		TotalPayrollUSD: 130_000_000,
	}

	// PHX sends $20M, receives $21M -> would be legal under 125% rule, but ILLEGAL under Second Apron 100% rule.
	res := svc.EvaluateTrade(
		teamA,
		[]entity.Player{{Name: "Wing A", SalaryUSD: 20_000_000}},
		teamB,
		[]entity.Player{{Name: "Wing B", SalaryUSD: 21_000_000}},
	)
	if res.OverallCapLegal || res.TeamA.SalaryMatchValid {
		t.Fatalf("expected Second Apron 100%% violation for PHX")
	}
	if res.TeamA.FillerNeededUSD != 1_000_000 {
		t.Errorf("expected exact $1M filler needed under Second Apron, got %d", res.TeamA.FillerNeededUSD)
	}
	if res.TeamA.PostTradeCapStatus != entity.CapStatusOverSecondApron {
		t.Errorf("expected over_second_apron, got %s", res.TeamA.PostTradeCapStatus)
	}
}

func TestEvaluateTrade_SecondApronNoAggregationRule(t *testing.T) {
	svc := newTestCapService()

	teamA := entity.TeamWithPayroll{
		Team:            entity.Team{ID: 1, Abbreviation: "BOS"},
		TotalPayrollUSD: 200_000_000, // Over Second Apron
	}
	teamB := entity.TeamWithPayroll{
		Team:            entity.Team{ID: 2, Abbreviation: "UTA"},
		TotalPayrollUSD: 130_000_000,
	}

	// BOS sends two contracts ($18M + $12M = $30M) for one $28M player.
	// Total outgoing ($30M) >= incoming ($28M), but aggregating 2 contracts to acquire $28M (> $18M max single) is ILLEGAL.
	res := svc.EvaluateTrade(
		teamA,
		[]entity.Player{
			{Name: "Player 1", SalaryUSD: 18_000_000},
			{Name: "Player 2", SalaryUSD: 12_000_000},
		},
		teamB,
		[]entity.Player{{Name: "Star", SalaryUSD: 28_000_000}},
	)
	if res.OverallCapLegal || res.TeamA.SalaryMatchValid {
		t.Fatalf("expected Second Apron aggregation violation for BOS")
	}
}

func TestEvaluateMultiTeamTrade_FourTeams(t *testing.T) {
	svc := newTestCapService()

	res := svc.EvaluateMultiTeamTrade([]TeamTradeSide{
		{
			Team:     entity.TeamWithPayroll{Team: entity.Team{ID: 1, Abbreviation: "PHX"}, TotalPayrollUSD: 200_000_000},
			Outgoing: []entity.Player{{Name: "Star", SalaryUSD: 50_000_000}},
			Incoming: []entity.Player{{Name: "Guard", SalaryUSD: 32_000_000}, {Name: "Wing", SalaryUSD: 15_000_000}},
		},
		{
			Team:     entity.TeamWithPayroll{Team: entity.Team{ID: 2, Abbreviation: "HOU"}, TotalPayrollUSD: 155_000_000},
			Outgoing: []entity.Player{{Name: "Guard", SalaryUSD: 32_000_000}, {Name: "Wing", SalaryUSD: 15_000_000}},
			Incoming: []entity.Player{{Name: "Star", SalaryUSD: 50_000_000}},
		},
		{
			Team:     entity.TeamWithPayroll{Team: entity.Team{ID: 3, Abbreviation: "BKN"}, TotalPayrollUSD: 120_000_000},
			Outgoing: []entity.Player{{Name: "Vet", SalaryUSD: 6_000_000}},
			Incoming: []entity.Player{{Name: "Big", SalaryUSD: 12_000_000}},
		},
		{
			Team:     entity.TeamWithPayroll{Team: entity.Team{ID: 4, Abbreviation: "ATL"}, TotalPayrollUSD: 165_000_000},
			Outgoing: []entity.Player{{Name: "Big", SalaryUSD: 12_000_000}},
			Incoming: []entity.Player{{Name: "Vet", SalaryUSD: 6_000_000}},
		},
	})

	if len(res.Teams) != 4 {
		t.Fatalf("expected 4 team impacts, got %d", len(res.Teams))
	}
	if !res.OverallCapLegal {
		t.Fatalf("expected 4-team trade to be cap-legal, warnings=%v", res.SummaryWarnings)
	}
}
