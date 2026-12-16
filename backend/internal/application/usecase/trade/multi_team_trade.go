package trade

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/ferdicsantosa/bballtrade/backend/internal/application/dto"
	"github.com/ferdicsantosa/bballtrade/backend/internal/domain/entity"
	"github.com/ferdicsantosa/bballtrade/backend/internal/domain/service"
)

func (uc *UseCase) evaluateMultiTeamTrade(ctx context.Context, entries []dto.MultiTeamEntry) (*dto.EvaluateTradeResponse, error) {
	if len(entries) < 2 || len(entries) > 30 {
		return nil, fmt.Errorf("multi-team trade requires between 2 and 30 teams")
	}

	cacheKey := buildMultiTeamCacheKey(entries)
	if cached, ok := uc.getCached(cacheKey); ok {
		if res, ok := cached.(*dto.EvaluateTradeResponse); ok {
			return res, nil
		}
	}

	// 1. Validate unique teams & load team info + payroll
	teamMap := make(map[int]*entity.TeamWithPayroll, len(entries))
	orderedTeams := make([]entity.TeamWithPayroll, 0, len(entries))
	for _, entry := range entries {
		if entry.TeamID <= 0 {
			return nil, fmt.Errorf("invalid team_id in multi-team trade")
		}
		if _, dup := teamMap[entry.TeamID]; dup {
			return nil, fmt.Errorf("duplicate team_id %d in multi-team trade", entry.TeamID)
		}
		t, err := uc.teams.FindByID(ctx, entry.TeamID)
		if err != nil {
			return nil, fmt.Errorf("load team %d: %w", entry.TeamID, err)
		}
		uc.enrichTeamCap(t)
		teamMap[entry.TeamID] = t
		orderedTeams = append(orderedTeams, *t)
	}

	// 2. Collect and validate all outgoing player IDs & destinations
	var allPlayerIDs []string
	seenPlayers := make(map[string]bool)
	for _, entry := range entries {
		for _, op := range entry.OutgoingPlayers {
			if op.PlayerID == "" {
				continue
			}
			if op.ToTeamID == entry.TeamID {
				return nil, fmt.Errorf("player %s cannot be traded to their own team", op.PlayerID)
			}
			if _, ok := teamMap[op.ToTeamID]; !ok {
				return nil, fmt.Errorf("destination team %d for player %s is not in this trade", op.ToTeamID, op.PlayerID)
			}
			if seenPlayers[op.PlayerID] {
				return nil, fmt.Errorf("player %s is listed more than once", op.PlayerID)
			}
			seenPlayers[op.PlayerID] = true
			allPlayerIDs = append(allPlayerIDs, op.PlayerID)
		}
		for _, pk := range entry.OutgoingPicks {
			if pk.Count <= 0 {
				continue
			}
			if pk.ToTeamID == entry.TeamID {
				return nil, fmt.Errorf("draft pick cannot be traded to the same team")
			}
			if _, ok := teamMap[pk.ToTeamID]; !ok {
				return nil, fmt.Errorf("destination team %d for draft pick is not in this trade", pk.ToTeamID)
			}
		}
	}

	if len(allPlayerIDs) < 2 {
		return nil, fmt.Errorf("multi-team trade must include at least 2 players")
	}

	loadedPlayers, err := uc.players.FindByIDs(ctx, allPlayerIDs)
	if err != nil {
		return nil, fmt.Errorf("load trade players: %w", err)
	}
	playerByID := make(map[string]entity.Player, len(loadedPlayers))
	for _, p := range loadedPlayers {
		playerByID[p.ID] = p
	}

	// 3. Build per-team outgoing & incoming player/pick ledgers
	outgoingPlayersByTeam := make(map[int][]entity.Player, len(entries))
	incomingPlayersByTeam := make(map[int][]entity.Player, len(entries))
	outgoingPicksByTeam := make(map[int][]string, len(entries))
	incomingPicksByTeam := make(map[int][]string, len(entries))
	outgoingIDsByTeam := make(map[int][]string, len(entries))

	for _, entry := range entries {
		fromAbbr := teamMap[entry.TeamID].Abbreviation
		for _, op := range entry.OutgoingPlayers {
			p, ok := playerByID[op.PlayerID]
			if !ok {
				return nil, fmt.Errorf("player %s not found", op.PlayerID)
			}
			if p.TeamID != entry.TeamID {
				return nil, fmt.Errorf("player %s does not belong to %s", p.Name, fromAbbr)
			}
			outgoingPlayersByTeam[entry.TeamID] = append(outgoingPlayersByTeam[entry.TeamID], p)
			incomingPlayersByTeam[op.ToTeamID] = append(incomingPlayersByTeam[op.ToTeamID], p)
			outgoingIDsByTeam[entry.TeamID] = append(outgoingIDsByTeam[entry.TeamID], p.ID)
		}
		for _, pk := range entry.OutgoingPicks {
			if pk.Count <= 0 {
				continue
			}
			toAbbr := teamMap[pk.ToTeamID].Abbreviation
			label := formatSinglePick(pk.Round, pk.Count, pk.Protection)
			outgoingPicksByTeam[entry.TeamID] = append(outgoingPicksByTeam[entry.TeamID], fmt.Sprintf("%s (to %s)", label, toAbbr))
			incomingPicksByTeam[pk.ToTeamID] = append(incomingPicksByTeam[pk.ToTeamID], fmt.Sprintf("%s (from %s)", label, fromAbbr))
		}
	}

	// Ensure every participating team is involved (sends or receives at least 1 player or pick)
	for _, entry := range entries {
		hasAsset := len(outgoingPlayersByTeam[entry.TeamID]) > 0 ||
			len(incomingPlayersByTeam[entry.TeamID]) > 0 ||
			len(outgoingPicksByTeam[entry.TeamID]) > 0 ||
			len(incomingPicksByTeam[entry.TeamID]) > 0
		if !hasAsset {
			return nil, fmt.Errorf("team %s has no incoming or outgoing players or picks", teamMap[entry.TeamID].Abbreviation)
		}
	}

	// 4. Deterministic N-team salary cap & Second Apron evaluation
	sides := make([]service.TeamTradeSide, 0, len(entries))
	for _, entry := range entries {
		sides = append(sides, service.TeamTradeSide{
			Team:     *teamMap[entry.TeamID],
			Outgoing: outgoingPlayersByTeam[entry.TeamID],
			Incoming: incomingPlayersByTeam[entry.TeamID],
		})
	}
	salaryCheck := uc.capSvc.EvaluateMultiTeamTrade(sides)

	impactByTeam := make(map[int]entity.TeamSalaryImpact, len(salaryCheck.Teams))
	for _, imp := range salaryCheck.Teams {
		impactByTeam[imp.TeamID] = imp
	}

	// 5. Load bench fillers selectively (for 4+ teams, only load for cap-illegal teams to keep prompts lean)
	rostersByTeam := make(map[int][]entity.Player)
	var fillerSection strings.Builder
	maxFillersPerTeam := 5
	if len(entries) >= 4 {
		maxFillersPerTeam = 3
	}
	for _, entry := range entries {
		imp := impactByTeam[entry.TeamID]
		if len(entries) >= 4 && imp.FillerNeededUSD <= 0 {
			continue
		}
		roster, _ := uc.players.ListByTeamID(ctx, entry.TeamID)
		rostersByTeam[entry.TeamID] = roster
		remaining := excludeIDs(roster, outgoingIDsByTeam[entry.TeamID])
		if len(remaining) > 0 {
			fillerSection.WriteString(fmt.Sprintf("%s Bench Fillers:\n%s\n",
				teamMap[entry.TeamID].Abbreviation,
				formatRosterLines(remaining, maxFillersPerTeam),
			))
		}
	}

	headlineTier := highestTier(loadedPlayers)
	comps := uc.getCachedComps(ctx, tiersForPlayer(headlineTier), loadedPlayers, 3)

	// 6. Build compact N-team GM prompt
	var tradeFlow strings.Builder
	for i, entry := range entries {
		t := teamMap[entry.TeamID]
		imp := impactByTeam[entry.TeamID]
		goal := formatTeamGoal(entry.Goal, t.TeamDirection)
		inPlayers := incomingPlayersByTeam[entry.TeamID]
		outPlayers := outgoingPlayersByTeam[entry.TeamID]

		tradeFlow.WriteString(fmt.Sprintf(
			"%d. %s (%s | Goal: %s)\n   - RECEIVES: %s (picks: %s)\n   - SENDS: %s (picks: %s)\n   - Value Delta: Incoming %d vs Outgoing %d (Net %+d)\n   - Payroll: $%.2fM -> $%.2fM (%s, cap_legal=%v, filler_needed=$%.2fM)\n",
			i+1, t.Abbreviation, t.Name, goal,
			joinOrNone(joinPlayerNames(inPlayers)), joinSliceOrNone(incomingPicksByTeam[entry.TeamID]),
			joinOrNone(joinPlayerNames(outPlayers)), joinSliceOrNone(outgoingPicksByTeam[entry.TeamID]),
			sumMarketValue(inPlayers), sumMarketValue(outPlayers), sumMarketValue(inPlayers)-sumMarketValue(outPlayers),
			millions(imp.CurrentPayrollUSD), millions(imp.PostTradePayrollUSD), imp.PostTradeCapStatus,
			imp.SalaryMatchValid, millions(imp.FillerNeededUSD),
		))
	}

	playerDetails := formatRosterLines(loadedPlayers, len(loadedPlayers))

	prompt := fmt.Sprintf(`MODE 2 — %d-TEAM BLOCKBUSTER TRADE EVALUATOR

TEAM-BY-TEAM LEDGER (GROUND TRUTH — DO NOT SWAP WHO RECEIVES WHOM):
%s
Traded Players:
%s
Salary Cap & Apron Summary:
- Overall Cap Legal: %v
- Warnings: %s

%sHistorical Benchmark NBA Trades:
%s

Task:
Evaluate this %d-team NBA trade for EVERY participating team based on on-court value, contracts, cap-space relief, draft picks, team goals, and CBA apron rules.
- Grade EVERY participating team from "A+" to "F" (returning exactly %d entries in team_grades, one per team_abbr).
- If overall_cap_legal is false, you MUST populate balancing.recommended_fillers with real bench players from the team needing salary filler.

Return STRICT JSON matching this exact schema:
{
  "summary": "2-3 sentence executive overview of the %d-team deal and who won/lost",
  "team_grades": [
    {
      "team_abbr": "ABC",
      "grade": "A-",
      "verdict_label": "Big Winner|Solid Value|Balanced|Slight Overpay|Overpay",
      "rationale": "2 sentences referencing the exact players/picks this team receives and sends plus its goal"
    }
  ],
  "balancing": {
    "team_that_needs_to_add": "none or team abbr needing picks/cap filler",
    "recommended_picks": ["e.g. 1 Protected 1st Round Pick"],
    "recommended_fillers": ["Bench Player Name"],
    "explanation": "1-2 sentences explaining pick or salary-cap adjustments"
  },
  "player_breakdowns": [
    {
      "player_name": "Player Name",
      "team_abbr": "ORIGINAL_TEAM_ABBR",
      "contract_grade": "A|B+|B|C+|C|D",
      "value_summary": "1 sentence on contract & production"
    }
  ]
}`,
		len(entries),
		tradeFlow.String(),
		playerDetails,
		salaryCheck.OverallCapLegal,
		strings.Join(salaryCheck.SummaryWarnings, " | "),
		fillerSection.String(),
		formatHistoricalLines(comps),
		len(entries),
		len(entries),
		len(entries),
	)

	var aiOut struct {
		Summary    string `json:"summary"`
		TeamGrades []struct {
			TeamAbbr     string `json:"team_abbr"`
			Grade        string `json:"grade"`
			VerdictLabel string `json:"verdict_label"`
			Rationale    string `json:"rationale"`
		} `json:"team_grades"`
		Balancing        dto.BalancingAdjustment    `json:"balancing"`
		PlayerBreakdowns []dto.PlayerValueBreakdown `json:"player_breakdowns"`
	}
	if err := uc.callLLMJSON(ctx, prompt, &aiOut); err != nil {
		return nil, err
	}

	// Merge AI grades with deterministic sends/receives lists in exact team order
	aiGradeByAbbr := make(map[string]struct {
		Grade        string
		VerdictLabel string
		Rationale    string
	}, len(aiOut.TeamGrades))
	for _, g := range aiOut.TeamGrades {
		aiGradeByAbbr[strings.ToUpper(strings.TrimSpace(g.TeamAbbr))] = struct {
			Grade        string
			VerdictLabel string
			Rationale    string
		}{Grade: g.Grade, VerdictLabel: g.VerdictLabel, Rationale: g.Rationale}
	}

	grades := make([]dto.MultiTeamGrade, 0, len(entries))
	for _, entry := range entries {
		t := teamMap[entry.TeamID]
		g := aiGradeByAbbr[strings.ToUpper(t.Abbreviation)]
		if g.Grade == "" {
			g.Grade = "B"
		}
		if g.VerdictLabel == "" {
			g.VerdictLabel = "Balanced"
		}
		grades = append(grades, dto.MultiTeamGrade{
			TeamID:          t.ID,
			TeamAbbr:        t.Abbreviation,
			TeamName:        t.Name,
			Grade:           g.Grade,
			VerdictLabel:    g.VerdictLabel,
			ReceivesPlayers: playerNamesSlice(incomingPlayersByTeam[t.ID]),
			ReceivesPicks:   incomingPicksByTeam[t.ID],
			SendsPlayers:    playerNamesSlice(outgoingPlayersByTeam[t.ID]),
			SendsPicks:      outgoingPicksByTeam[t.ID],
			Rationale:       g.Rationale,
		})
	}

	// Deterministic cap filler safety net for any cap-illegal team
	if len(aiOut.Balancing.RecommendedFillers) == 0 {
		for _, imp := range salaryCheck.Teams {
			if imp.FillerNeededUSD > 0 {
				roster := rostersByTeam[imp.TeamID]
				if len(roster) == 0 {
					roster, _ = uc.players.ListByTeamID(ctx, imp.TeamID)
				}
				fillers := suggestCapFillers(excludeIDs(roster, outgoingIDsByTeam[imp.TeamID]), imp.FillerNeededUSD)
				if len(fillers) > 0 {
					aiOut.Balancing.RecommendedFillers = fillers
					if aiOut.Balancing.TeamThatNeedsToAdd == "" || strings.EqualFold(aiOut.Balancing.TeamThatNeedsToAdd, "none") {
						aiOut.Balancing.TeamThatNeedsToAdd = imp.TeamAbbreviation
					}
					aiOut.Balancing.Explanation = strings.TrimSpace(aiOut.Balancing.Explanation) +
						fmt.Sprintf(" To satisfy salary matching, %s must add at least $%.2fM in outgoing salary.", imp.TeamAbbreviation, millions(imp.FillerNeededUSD))
					break
				}
			}
		}
	}

	res := &dto.EvaluateTradeResponse{
		IsMultiTeam:      true,
		TeamA:            orderedTeams[0],
		TeamB:            orderedTeams[1],
		TeamAPlayers:     outgoingPlayersByTeam[orderedTeams[0].ID],
		TeamBPlayers:     outgoingPlayersByTeam[orderedTeams[1].ID],
		Teams:            orderedTeams,
		TeamGrades:       grades,
		SalaryCheck:      salaryCheck,
		FairnessScore:    50,
		Verdict:          "multi_team",
		Summary:          aiOut.Summary,
		Balancing:        aiOut.Balancing,
		PlayerBreakdowns: aiOut.PlayerBreakdowns,
		HistoricalComps:  comps,
	}
	uc.setCached(cacheKey, res)
	return res, nil
}

func buildMultiTeamCacheKey(entries []dto.MultiTeamEntry) string {
	parts := make([]string, 0, len(entries))
	for _, e := range entries {
		pParts := make([]string, 0, len(e.OutgoingPlayers))
		for _, op := range e.OutgoingPlayers {
			pParts = append(pParts, fmt.Sprintf("%s>%d", op.PlayerID, op.ToTeamID))
		}
		sort.Strings(pParts)
		pkParts := make([]string, 0, len(e.OutgoingPicks))
		for _, pk := range e.OutgoingPicks {
			if pk.Count > 0 {
				pkParts = append(pkParts, fmt.Sprintf("r%dx%d>%d", pk.Round, pk.Count, pk.ToTeamID))
			}
		}
		sort.Strings(pkParts)
		parts = append(parts, fmt.Sprintf("%d:%s:[%s]:[%s]", e.TeamID, e.Goal, strings.Join(pParts, ","), strings.Join(pkParts, ",")))
	}
	sort.Strings(parts)
	return "multi:" + strings.Join(parts, "|")
}

func formatSinglePick(round, count int, protection string) string {
	rLabel := "1st"
	if round == 2 {
		rLabel = "2nd"
	}
	if protection != "" {
		return fmt.Sprintf("%dx %s (%s)", count, rLabel, protection)
	}
	return fmt.Sprintf("%dx %s", count, rLabel)
}

func joinOrNone(s string) string {
	if strings.TrimSpace(s) == "" {
		return "None"
	}
	return s
}

func joinSliceOrNone(items []string) string {
	if len(items) == 0 {
		return "None"
	}
	return strings.Join(items, ", ")
}

func playerNamesSlice(players []entity.Player) []string {
	out := make([]string, 0, len(players))
	for _, p := range players {
		out = append(out, p.Name)
	}
	return out
}
