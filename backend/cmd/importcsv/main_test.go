package main

import (
	"strings"
	"testing"
)

func TestMergeBasketballReferenceCSVs(t *testing.T) {
	statsCSV := `Rk,Player,Age,Team,Pos,G,PTS,TRB,AST
1,Nikola Jokic*,30,DEN,C,70,29.6,12.7,10.2
2,Cam Thomas,23,BRK,SG,50,24.0,3.3,3.8
3,Luka Doncic,26,2TM,PG,50,28.2,8.2,7.7
3,Luka Doncic,26,DAL,PG,22,28.1,8.3,7.8
3,Luka Doncic,26,LAL,PG,28,28.3,8.1,7.6
`

	contractsCSV := `,,Salary,,,,
Rk,Player,Tm,2024-25,2025-26,2026-27,2027-28
1,Nikola Jokic,DEN,"$51,415,938","$55,224,526","$59,033,114","$62,841,702"
2,Cam Thomas,BRK,"$4,041,249","","",""
3,Luka Doncic,LAL,"$43,031,940","$45,999,660","$48,967,380",""
`

	players, err := MergeBasketballReferenceCSVs(strings.NewReader(statsCSV), strings.NewReader(contractsCSV))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(players) != 3 {
		t.Fatalf("expected 3 players, got %d", len(players))
	}

	byName := make(map[string]ImportedPlayer, len(players))
	for _, p := range players {
		byName[p.Name] = p
	}

	jokic := byName["Nikola Jokic"]
	if jokic.Team != "DEN" || jokic.SalaryUSD != 51415938 || jokic.ContractYearsLeft != 4 {
		t.Errorf("unexpected jokic: %+v", jokic)
	}
	if jokic.PotentialTier != "superstar" {
		t.Errorf("expected jokic superstar tier, got %s", jokic.PotentialTier)
	}

	cam := byName["Cam Thomas"]
	if cam.Team != "BKN" {
		t.Errorf("expected BRK normalized to BKN, got %s", cam.Team)
	}
	if cam.SalaryUSD != 4041249 || cam.ContractYearsLeft != 1 {
		t.Errorf("unexpected cam contract: %+v", cam)
	}

	luka := byName["Luka Doncic"]
	if luka.Team != "LAL" || luka.ContractYearsLeft != 3 {
		t.Errorf("expected luka on LAL with 3 years left, got %+v", luka)
	}
}

func TestParseCurrency(t *testing.T) {
	if got := parseCurrency("$48,787,676"); got != 48787676 {
		t.Errorf("expected 48787676, got %d", got)
	}
	if got := parseCurrency(""); got != 0 {
		t.Errorf("expected 0, got %d", got)
	}
}
