package trade

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/ferdicsantosa/bballtrade/backend/internal/application/dto"
	"github.com/ferdicsantosa/bballtrade/backend/internal/application/port"
	"github.com/ferdicsantosa/bballtrade/backend/internal/domain/entity"
	"github.com/ferdicsantosa/bballtrade/backend/internal/domain/repository"
	"github.com/ferdicsantosa/bballtrade/backend/internal/domain/service"
)

const gmSystemPrompt = `You are an elite NBA Front Office General Manager and Salary Cap Analyst.
Evaluate NBA trades realistically using:
1. Contract value & years remaining (team-friendly rookie/prime deals add value; aging supermax contracts reduce trade value).
2. Current production (PPG, RPG, APG) and two-way impact.
3. Age & potential upside curve (young high-upside players carry premium value).
4. Team direction & strategic goals:
   - Win-now / contender teams prioritize immediate star impact, playoff fit, and two-way starters.
   - Rebuilding / retooling teams value young high-upside talent, 1st-round picks, AND future cap-space flexibility.
   - Cap-Space Relief & Expiring Contracts: Shedding multi-year salary in exchange for 1-year expiring contracts is a real asset for teams looking to clear cap space and reset their roster. Distinguish negative/heavy contracts (where cap relief alone can make a deal fair) from positive-value prime contracts (where a rebuilding team appreciates cap relief but still expects draft picks or young talent on top).
5. Draft pick valuation benchmarks:
   - Unprotected 1st-round pick (especially from an aging/rebuilding team) = high asset.
   - Protected 1st-round pick (top-10 / lottery protected) = medium-high asset.
   - 2nd-round picks = sweetener/role-player asset.
   We do NOT track real-world team pick inventory; estimate how many 1st or 2nd-round picks are needed to make value equal.
6. Ground your valuations in the provided Historical NBA Trade Comps.
7. ALWAYS respond with strictly valid JSON matching the requested schema. Do NOT wrap output in markdown code fences.`

const (
	tradeCacheTTL     = 2 * time.Hour
	tradeCacheMaxSize = 200
)

type cachedResult struct {
	value     any
	expiresAt time.Time
}

type UseCase struct {
	teams        repository.TeamRepository
	players      repository.PlayerRepository
	history      repository.HistoricalTradeRepository
	capSvc       *service.SalaryCapService
	llm          port.LLMProvider
	defaultModel string

	// In-memory cache for static historical benchmark trades (loaded once from Postgres).
	historyMu    sync.RWMutex
	historyCache []entity.HistoricalTrade

	// In-memory TTL cache for AI trade results (0 Gemini tokens on repeated queries).
	resultMu    sync.RWMutex
	resultCache map[string]cachedResult
}

func NewUseCase(
	teams repository.TeamRepository,
	players repository.PlayerRepository,
	history repository.HistoricalTradeRepository,
	capSvc *service.SalaryCapService,
	llm port.LLMProvider,
	defaultModel string,
) *UseCase {
	if defaultModel == "" {
		defaultModel = "gemini-3.5-flash-lite"
	}
	return &UseCase{
		teams:        teams,
		players:      players,
		history:      history,
		capSvc:       capSvc,
		llm:          llm,
		defaultModel: defaultModel,
		resultCache:  make(map[string]cachedResult),
	}
}

// FindByTarget implements Mode 1a: user picks My Team + a Target Player on another team.
func (uc *UseCase) FindByTarget(ctx context.Context, req dto.FindByTargetRequest) (*dto.FindTradesResponse, error) {
	if req.MyTeamID <= 0 || req.TargetTeamID <= 0 || req.TargetPlayerID == "" {
		return nil, fmt.Errorf("my_team_id, target_team_id, and target_player_id are required")
	}
	if req.MyTeamID == req.TargetTeamID {
		return nil, fmt.Errorf("my_team_id and target_team_id must be different teams")
	}

	cacheKey := fmt.Sprintf("target:%d:%d:%s", req.MyTeamID, req.TargetTeamID, req.TargetPlayerID)
	if cached, ok := uc.getCached(cacheKey); ok {
		if res, ok := cached.(*dto.FindTradesResponse); ok {
			return res, nil
		}
	}

	myTeam, err := uc.teams.FindByID(ctx, req.MyTeamID)
	if err != nil {
		return nil, fmt.Errorf("load my team: %w", err)
	}
	uc.enrichTeamCap(myTeam)

	targetTeam, err := uc.teams.FindByID(ctx, req.TargetTeamID)
	if err != nil {
		return nil, fmt.Errorf("load target team: %w", err)
	}
	uc.enrichTeamCap(targetTeam)

	targetPlayer, err := uc.players.FindByID(ctx, req.TargetPlayerID)
	if err != nil {
		return nil, fmt.Errorf("load target player: %w", err)
	}
	if targetPlayer.TeamID != targetTeam.ID {
		return nil, fmt.Errorf("target player %s does not belong to %s", targetPlayer.Name, targetTeam.Abbreviation)
	}

	myRoster, err := uc.players.ListByTeamID(ctx, myTeam.ID)
	if err != nil {
		return nil, fmt.Errorf("load my roster: %w", err)
	}
	comps := uc.getCachedComps(ctx, tiersForPlayer(targetPlayer.PotentialTier), []entity.Player{*targetPlayer}, 4)

	prompt := fmt.Sprintf(`MODE 1A — TARGET-FIRST TRADE FINDER
My Team: %s (%s, direction=%s, payroll=$%.2fM, cap_status=%s)
Target Team: %s (%s, direction=%s, payroll=$%.2fM, cap_status=%s)
Target Player I Want To Acquire: %s

My Team's Available Roster (ONLY propose players from this exact list):
%s

Historical Benchmark NBA Trades:
%s

Task:
Propose 3 realistic trade packages from My Team (%s) to acquire %s from %s.
- Try to get outgoing salary close to %s's salary ($%.2fM) so it satisfies NBA 125%% + $250K salary matching.
- If My Team's players alone are worth less than %s, specify how many 1st-round or 2nd-round draft picks My Team should attach (e.g. "2 Unprotected 1st Round Picks").
- If My Team's package is worth more, specify picks %s should include.

Return JSON with this exact schema:
{
  "headline_summary": "1-2 sentence GM overview of what it takes to land this player",
  "packages": [
    {
      "title": "Short package name (e.g. Win-Now Swap / Youth + Picks Package)",
      "partner_team_abbr": "%s",
      "partner_team_name": "%s",
      "my_team_sends_players": ["Exact Player Name from My Team"],
      "my_team_sends_picks": ["e.g. 1 Unprotected 1st Round Pick"],
      "my_team_receives_players": ["%s"],
      "my_team_receives_picks": [],
      "fairness_score": 50,
      "verdict": "equal",
      "gm_reasoning": "2-3 sentences explaining contract, market value, potential, and why both teams consider it."
    }
  ]
}`,
		myTeam.Name, myTeam.Abbreviation, myTeam.TeamDirection, millions(myTeam.TotalPayrollUSD), myTeam.CapStatus,
		targetTeam.Name, targetTeam.Abbreviation, targetTeam.TeamDirection, millions(targetTeam.TotalPayrollUSD), targetTeam.CapStatus,
		formatPlayerLine(*targetPlayer),
		formatRosterLines(myRoster, 10),
		formatHistoricalLines(comps),
		myTeam.Abbreviation, targetPlayer.Name, targetTeam.Abbreviation,
		targetPlayer.Name, millions(targetPlayer.SalaryUSD),
		targetPlayer.Name, targetTeam.Abbreviation,
		targetTeam.Abbreviation, targetTeam.Name, targetPlayer.Name,
	)

	var aiOut struct {
		HeadlineSummary string                      `json:"headline_summary"`
		Packages        []dto.SuggestedTradePackage `json:"packages"`
	}
	if err := uc.callLLMJSON(ctx, prompt, &aiOut); err != nil {
		return nil, err
	}

	// Attach deterministic Go salary checks for each suggested package
	myPlayerMap := indexPlayersByName(myRoster)
	for i := range aiOut.Packages {
		var outgoing []entity.Player
		for _, name := range aiOut.Packages[i].MyTeamSendsPlayers {
			if p, ok := myPlayerMap[strings.ToLower(strings.TrimSpace(name))]; ok {
				outgoing = append(outgoing, p)
			}
		}
		if len(outgoing) > 0 {
			check := uc.capSvc.EvaluateTrade(*myTeam, outgoing, *targetTeam, []entity.Player{*targetPlayer})
			aiOut.Packages[i].SalaryCheck = &check
		}
	}

	res := &dto.FindTradesResponse{
		Mode:            "find_by_target",
		MyTeam:          *myTeam,
		FocusPlayer:     *targetPlayer,
		HeadlineSummary: aiOut.HeadlineSummary,
		Packages:        aiOut.Packages,
		HistoricalComps: comps,
	}
	uc.setCached(cacheKey, res)
	return res, nil
}

// FindByOffer implements Mode 1b: user picks a player on My Team to shop (+ optional Target Team, or AI picks best partner teams).
func (uc *UseCase) FindByOffer(ctx context.Context, req dto.FindByOfferRequest) (*dto.FindTradesResponse, error) {
	if req.MyTeamID <= 0 || req.OfferedPlayerID == "" {
		return nil, fmt.Errorf("my_team_id and offered_player_id are required")
	}

	targetIDVal := 0
	if req.TargetTeamID != nil {
		targetIDVal = *req.TargetTeamID
	}
	cacheKey := fmt.Sprintf("offer:%d:%s:%d", req.MyTeamID, req.OfferedPlayerID, targetIDVal)
	if cached, ok := uc.getCached(cacheKey); ok {
		if res, ok := cached.(*dto.FindTradesResponse); ok {
			return res, nil
		}
	}

	myTeam, err := uc.teams.FindByID(ctx, req.MyTeamID)
	if err != nil {
		return nil, fmt.Errorf("load my team: %w", err)
	}
	uc.enrichTeamCap(myTeam)

	offeredPlayer, err := uc.players.FindByID(ctx, req.OfferedPlayerID)
	if err != nil {
		return nil, fmt.Errorf("load offered player: %w", err)
	}
	if offeredPlayer.TeamID != myTeam.ID {
		return nil, fmt.Errorf("offered player %s does not belong to %s", offeredPlayer.Name, myTeam.Abbreviation)
	}

	comps := uc.getCachedComps(ctx, tiersForPlayer(offeredPlayer.PotentialTier), []entity.Player{*offeredPlayer}, 4)

	var partnerContext string
	var targetTeam *entity.TeamWithPayroll
	var targetRoster []entity.Player

	if req.TargetTeamID != nil && *req.TargetTeamID > 0 {
		if *req.TargetTeamID == req.MyTeamID {
			return nil, fmt.Errorf("target_team_id must differ from my_team_id")
		}
		targetTeam, err = uc.teams.FindByID(ctx, *req.TargetTeamID)
		if err != nil {
			return nil, fmt.Errorf("load target team: %w", err)
		}
		uc.enrichTeamCap(targetTeam)

		targetRoster, err = uc.players.ListByTeamID(ctx, targetTeam.ID)
		if err != nil {
			return nil, fmt.Errorf("load target roster: %w", err)
		}
		partnerContext = fmt.Sprintf(
			"Selected Partner Team: %s (%s, direction=%s, payroll=$%.2fM, cap_status=%s)\nPartner Roster (ONLY propose incoming players from this exact list):\n%s",
			targetTeam.Name, targetTeam.Abbreviation, targetTeam.TeamDirection, millions(targetTeam.TotalPayrollUSD), targetTeam.CapStatus,
			formatRosterLines(targetRoster, 10),
		)
	} else {
		// AI Suggest Best Fits across the league: pass compact summary of teams & top salary-matching trade pieces
		allTeams, err := uc.teams.ListAll(ctx)
		if err != nil {
			return nil, fmt.Errorf("list teams: %w", err)
		}
		var sb strings.Builder
		sb.WriteString("Target Team: AI SUGGEST BEST FITS (pick 3 different realistic NBA partner teams from this list):\n")
		for _, t := range allTeams {
			if t.ID == myTeam.ID {
				continue
			}
			sb.WriteString(fmt.Sprintf("- %s (%s): direction=%s, payroll=$%.1fM\n", t.Name, t.Abbreviation, t.TeamDirection, millions(t.TotalPayrollUSD)))
		}
		partnerContext = sb.String()
	}

	prompt := fmt.Sprintf(`MODE 1B — OFFER-FIRST TRADE FINDER
My Team: %s (%s, direction=%s, payroll=$%.2fM, cap_status=%s)
Player I Am Shopping: %s

%s

Historical Benchmark NBA Trades:
%s

Task:
Propose 3 realistic return trade packages when %s trades away %s ($%.2fM).
- Ensure returned salaries reasonably match $%.2fM under 125%% + $250K rules.
- Balance value with 1st-round or 2nd-round draft picks on whichever side needs to equalize value.

Return JSON with this exact schema:
{
  "headline_summary": "1-2 sentence market overview for shopping this player",
  "packages": [
    {
      "title": "Short package title",
      "partner_team_abbr": "3-letter NBA team abbr",
      "partner_team_name": "Full NBA team name",
      "my_team_sends_players": ["%s"],
      "my_team_sends_picks": [],
      "my_team_receives_players": ["Player Name(s) from Partner Team"],
      "my_team_receives_picks": ["e.g. 1 Protected 1st Round Pick"],
      "fairness_score": 50,
      "verdict": "equal",
      "gm_reasoning": "2-3 sentences explaining fit, contract value, potential, and draft pick balance."
    }
  ]
}`,
		myTeam.Name, myTeam.Abbreviation, myTeam.TeamDirection, millions(myTeam.TotalPayrollUSD), myTeam.CapStatus,
		formatPlayerLine(*offeredPlayer),
		partnerContext,
		formatHistoricalLines(comps),
		myTeam.Abbreviation, offeredPlayer.Name, millions(offeredPlayer.SalaryUSD),
		millions(offeredPlayer.SalaryUSD),
		offeredPlayer.Name,
	)

	var aiOut struct {
		HeadlineSummary string                      `json:"headline_summary"`
		Packages        []dto.SuggestedTradePackage `json:"packages"`
	}
	if err := uc.callLLMJSON(ctx, prompt, &aiOut); err != nil {
		return nil, err
	}

	// If a specific target team was selected, attach deterministic salary checks
	if targetTeam != nil && len(targetRoster) > 0 {
		targetMap := indexPlayersByName(targetRoster)
		for i := range aiOut.Packages {
			var incoming []entity.Player
			for _, name := range aiOut.Packages[i].MyTeamReceives {
				if p, ok := targetMap[strings.ToLower(strings.TrimSpace(name))]; ok {
					incoming = append(incoming, p)
				}
			}
			if len(incoming) > 0 {
				check := uc.capSvc.EvaluateTrade(*myTeam, []entity.Player{*offeredPlayer}, *targetTeam, incoming)
				aiOut.Packages[i].SalaryCheck = &check
			}
		}
	}

	res := &dto.FindTradesResponse{
		Mode:            "find_by_offer",
		MyTeam:          *myTeam,
		FocusPlayer:     *offeredPlayer,
		HeadlineSummary: aiOut.HeadlineSummary,
		Packages:        aiOut.Packages,
		HistoricalComps: comps,
	}
	uc.setCached(cacheKey, res)
	return res, nil
}

// EvaluateTrade implements Mode 2: 2-Team & Unlimited Multi-Team Trade Evaluator with deterministic cap math + AI balancing.
func (uc *UseCase) EvaluateTrade(ctx context.Context, req dto.EvaluateTradeRequest) (*dto.EvaluateTradeResponse, error) {
	if len(req.Teams) >= 3 {
		return uc.evaluateMultiTeamTrade(ctx, req.Teams)
	}
	if len(req.Teams) == 2 {
		tA, tB := req.Teams[0], req.Teams[1]
		req.TeamAID = tA.TeamID
		req.TeamAGoal = tA.Goal
		req.TeamAPlayerIDs = make([]string, 0, len(tA.OutgoingPlayers))
		for _, op := range tA.OutgoingPlayers {
			req.TeamAPlayerIDs = append(req.TeamAPlayerIDs, op.PlayerID)
		}
		req.TeamAPicks = make([]entity.DraftPick, 0, len(tA.OutgoingPicks))
		for _, pk := range tA.OutgoingPicks {
			if pk.Count > 0 {
				req.TeamAPicks = append(req.TeamAPicks, entity.DraftPick{Round: pk.Round, Protection: pk.Protection, Count: pk.Count})
			}
		}

		req.TeamBID = tB.TeamID
		req.TeamBGoal = tB.Goal
		req.TeamBPlayerIDs = make([]string, 0, len(tB.OutgoingPlayers))
		for _, op := range tB.OutgoingPlayers {
			req.TeamBPlayerIDs = append(req.TeamBPlayerIDs, op.PlayerID)
		}
		req.TeamBPicks = make([]entity.DraftPick, 0, len(tB.OutgoingPicks))
		for _, pk := range tB.OutgoingPicks {
			if pk.Count > 0 {
				req.TeamBPicks = append(req.TeamBPicks, entity.DraftPick{Round: pk.Round, Protection: pk.Protection, Count: pk.Count})
			}
		}
	}

	if req.TeamAID <= 0 || req.TeamBID <= 0 || req.TeamAID == req.TeamBID {
		return nil, fmt.Errorf("two distinct team IDs are required")
	}
	if len(req.TeamAPlayerIDs) == 0 || len(req.TeamBPlayerIDs) == 0 {
		return nil, fmt.Errorf("both teams must include at least one player")
	}

	cacheKey := buildEvaluateCacheKey(req)
	if cached, ok := uc.getCached(cacheKey); ok {
		if res, ok := cached.(*dto.EvaluateTradeResponse); ok {
			return res, nil
		}
	}

	teamA, err := uc.teams.FindByID(ctx, req.TeamAID)
	if err != nil {
		return nil, fmt.Errorf("load team A: %w", err)
	}
	uc.enrichTeamCap(teamA)

	teamB, err := uc.teams.FindByID(ctx, req.TeamBID)
	if err != nil {
		return nil, fmt.Errorf("load team B: %w", err)
	}
	uc.enrichTeamCap(teamB)

	playersA, err := uc.players.FindByIDs(ctx, req.TeamAPlayerIDs)
	if err != nil || len(playersA) == 0 {
		return nil, fmt.Errorf("load team A players: %w", err)
	}
	playersB, err := uc.players.FindByIDs(ctx, req.TeamBPlayerIDs)
	if err != nil || len(playersB) == 0 {
		return nil, fmt.Errorf("load team B players: %w", err)
	}

	// Deterministic salary cap & 125% matching math
	salaryCheck := uc.capSvc.EvaluateTrade(*teamA, playersA, *teamB, playersB)

	// Load remaining rosters (for realistic filler suggestions if salary or value is unbalanced)
	rosterA, _ := uc.players.ListByTeamID(ctx, teamA.ID)
	rosterB, _ := uc.players.ListByTeamID(ctx, teamB.ID)

	// Determine headline tier for historical trade comps (served from in-memory cache, excluding conflicting player names).
	allTraded := append(append([]entity.Player{}, playersA...), playersB...)
	headlineTier := highestTier(allTraded)
	comps := uc.getCachedComps(ctx, tiersForPlayer(headlineTier), allTraded, 4)

	valA := sumMarketValue(playersA)
	valB := sumMarketValue(playersB)

	goalA := formatTeamGoal(req.TeamAGoal, teamA.TeamDirection)
	goalB := formatTeamGoal(req.TeamBGoal, teamB.TeamDirection)

	prompt := fmt.Sprintf(`MODE 2 — HEAD-TO-HEAD TRADE EVALUATOR

READ CAREFULLY — WHO ACQUIRES WHOM IN THIS HYPOTHETICAL TRADE:
1. %s (%s | Goal: %s) ACQUIRES / RECEIVES: %s (plus picks: %s)
   - %s is GIVING UP: %s (plus picks: %s)
   - Incoming player value for %s = %d vs Outgoing player value = %d (Net for %s: %+d)

2. %s (%s | Goal: %s) ACQUIRES / RECEIVES: %s (plus picks: %s)
   - %s is GIVING UP: %s (plus picks: %s)
   - Incoming player value for %s = %d vs Outgoing player value = %d (Net for %s: %+d)

Full Profiles of Players JOINING %s (coming from %s):
%s

Full Profiles of Players JOINING %s (coming from %s):
%s

Deterministic Salary Cap Report:
- %s: current $%.2fM -> post-trade $%.2fM (%s), filler needed: $%.2fM
- %s: current $%.2fM -> post-trade $%.2fM (%s), filler needed: $%.2fM
- Overall Cap Legal: %v
- Warnings: %s

%s Bench/Other Roster (available if %s needs to add filler):
%s

%s Bench/Other Roster (available if %s needs to add filler):
%s

Historical Benchmark NBA Trades (general market pricing reference):
%s

Task:
Evaluate this hypothetical trade using the EXACT acquisitions and each team's stated Goal above (including cap-space relief and roster rebuild considerations).
- Set "favored_team" to:
  * "%s" if %s gets the clearly better deal
  * "%s" if %s gets the clearly better deal
  * "equal" if the trade is balanced
- Set "advantage_margin" from 0 (dead even) to 50 (massive landslide) matching how strongly favored_team wins the deal.
- MANDATORY SALARY FILLER RULE: Even if the trade is balanced in value, if Overall Cap Legal is false (either team has filler needed > $0), you MUST populate balancing.recommended_fillers with specific player name(s) from that team's Bench/Other Roster whose salaries cover the exact filler gap, set team_that_needs_to_add to that team, and explain how adding them makes the deal cap-legal.

Return strictly valid JSON with this exact schema (fill team_a_receives, team_b_receives, favored_team, and advantage_margin FIRST):
{
  "team_a_receives": "%s",
  "team_b_receives": "%s",
  "favored_team": "equal or %s or %s",
  "advantage_margin": 0,
  "fairness_score": 50,
  "verdict": "equal",
  "summary": "2-3 sentence executive GM verdict stating who ACQUIRES whom, referencing age, contract, cap-space/rebuild goals, and historical comps.",
  "balancing": {
    "team_that_needs_to_add": "none or %s or %s",
    "recommended_picks": ["e.g. 1 Protected 1st Round Pick"],
    "recommended_fillers": ["Bench player name from the team that needs salary/value filler"],
    "explanation": "Why these picks/fillers balance value and/or satisfy salary matching."
  },
  "player_breakdowns": [
    {
      "player_name": "Player Name",
      "team_abbr": "Current Team Abbr",
      "contract_grade": "A / B+ / C / D",
      "value_summary": "1-2 sentences on contract efficiency, market value, and upside."
    }
  ]
}`,
		teamA.Name, teamA.Abbreviation, goalA, joinPlayerNames(playersB), formatPicks(req.TeamBPicks),
		teamA.Abbreviation, joinPlayerNames(playersA), formatPicks(req.TeamAPicks),
		teamA.Abbreviation, valB, valA, teamA.Abbreviation, valB-valA,
		teamB.Name, teamB.Abbreviation, goalB, joinPlayerNames(playersA), formatPicks(req.TeamAPicks),
		teamB.Abbreviation, joinPlayerNames(playersB), formatPicks(req.TeamBPicks),
		teamB.Abbreviation, valA, valB, teamB.Abbreviation, valA-valB,
		teamA.Abbreviation, teamB.Abbreviation, formatRosterLines(playersB, 10),
		teamB.Abbreviation, teamA.Abbreviation, formatRosterLines(playersA, 10),
		teamA.Abbreviation, millions(teamA.TotalPayrollUSD), millions(salaryCheck.TeamA.PostTradePayrollUSD), salaryCheck.TeamA.PostTradeCapStatus, millions(salaryCheck.TeamA.FillerNeededUSD),
		teamB.Abbreviation, millions(teamB.TotalPayrollUSD), millions(salaryCheck.TeamB.PostTradePayrollUSD), salaryCheck.TeamB.PostTradeCapStatus, millions(salaryCheck.TeamB.FillerNeededUSD),
		salaryCheck.OverallCapLegal,
		strings.Join(salaryCheck.SummaryWarnings, " | "),
		teamA.Abbreviation, teamA.Abbreviation, formatRosterLines(excludeIDs(rosterA, req.TeamAPlayerIDs), 6),
		teamB.Abbreviation, teamB.Abbreviation, formatRosterLines(excludeIDs(rosterB, req.TeamBPlayerIDs), 6),
		formatHistoricalLines(comps),
		teamA.Abbreviation, teamA.Abbreviation,
		teamB.Abbreviation, teamB.Abbreviation,
		joinPlayerNames(playersB), joinPlayerNames(playersA),
		teamA.Abbreviation, teamB.Abbreviation,
		teamA.Abbreviation, teamB.Abbreviation,
	)

	var aiOut struct {
		FavoredTeam      string                     `json:"favored_team"`
		AdvantageMargin  int                        `json:"advantage_margin"`
		FairnessScore    int                        `json:"fairness_score"`
		Verdict          string                     `json:"verdict"`
		Summary          string                     `json:"summary"`
		Balancing        dto.BalancingAdjustment    `json:"balancing"`
		PlayerBreakdowns []dto.PlayerValueBreakdown `json:"player_breakdowns"`
	}
	if err := uc.callLLMJSON(ctx, prompt, &aiOut); err != nil {
		return nil, err
	}

	// Derive 0..100 score deterministically from favored_team + advantage_margin when provided,
	// preventing lightweight models from inverting the bidirectional 0..50..100 scale.
	score := computeScoreFromVerdict(aiOut.FavoredTeam, aiOut.AdvantageMargin, aiOut.FairnessScore, teamA.Abbreviation, teamB.Abbreviation)
	verdict := verdictFromScore(score)

	// Deterministic safety net: if the trade is cap-illegal (filler salary needed) and the LLM
	// omitted concrete filler players (common when value is balanced), suggest real bench contracts.
	if len(aiOut.Balancing.RecommendedFillers) == 0 {
		if salaryCheck.TeamA.FillerNeededUSD > 0 {
			fillers := suggestCapFillers(excludeIDs(rosterA, req.TeamAPlayerIDs), salaryCheck.TeamA.FillerNeededUSD)
			if len(fillers) > 0 {
				aiOut.Balancing.RecommendedFillers = fillers
				if aiOut.Balancing.TeamThatNeedsToAdd == "" || strings.EqualFold(aiOut.Balancing.TeamThatNeedsToAdd, "none") {
					aiOut.Balancing.TeamThatNeedsToAdd = teamA.Abbreviation
				}
				aiOut.Balancing.Explanation = strings.TrimSpace(aiOut.Balancing.Explanation) +
					fmt.Sprintf(" To satisfy 125%% + $250K salary matching, %s must add at least $%.2fM in outgoing salary.", teamA.Abbreviation, millions(salaryCheck.TeamA.FillerNeededUSD))
			}
		} else if salaryCheck.TeamB.FillerNeededUSD > 0 {
			fillers := suggestCapFillers(excludeIDs(rosterB, req.TeamBPlayerIDs), salaryCheck.TeamB.FillerNeededUSD)
			if len(fillers) > 0 {
				aiOut.Balancing.RecommendedFillers = fillers
				if aiOut.Balancing.TeamThatNeedsToAdd == "" || strings.EqualFold(aiOut.Balancing.TeamThatNeedsToAdd, "none") {
					aiOut.Balancing.TeamThatNeedsToAdd = teamB.Abbreviation
				}
				aiOut.Balancing.Explanation = strings.TrimSpace(aiOut.Balancing.Explanation) +
					fmt.Sprintf(" To satisfy 125%% + $250K salary matching, %s must add at least $%.2fM in outgoing salary.", teamB.Abbreviation, millions(salaryCheck.TeamB.FillerNeededUSD))
			}
		}
	}

	res := &dto.EvaluateTradeResponse{
		TeamA:            *teamA,
		TeamB:            *teamB,
		TeamAPlayers:     playersA,
		TeamBPlayers:     playersB,
		SalaryCheck:      salaryCheck,
		FairnessScore:    score,
		Verdict:          verdict,
		Summary:          aiOut.Summary,
		Balancing:        aiOut.Balancing,
		PlayerBreakdowns: aiOut.PlayerBreakdowns,
		HistoricalComps:  comps,
	}
	uc.setCached(cacheKey, res)
	return res, nil
}

// getCachedComps loads historical_trades once into memory and filters by tier + non-conflicting player names.
func (uc *UseCase) getCachedComps(ctx context.Context, tiers []string, traded []entity.Player, limit int) []entity.HistoricalTrade {
	uc.historyMu.RLock()
	all := uc.historyCache
	uc.historyMu.RUnlock()

	if len(all) == 0 {
		loaded, err := uc.history.ListAll(ctx)
		if err == nil && len(loaded) > 0 {
			uc.historyMu.Lock()
			uc.historyCache = loaded
			uc.historyMu.Unlock()
			all = loaded
		}
	}

	tierSet := make(map[string]bool, len(tiers))
	for _, t := range tiers {
		tierSet[t] = true
	}

	var matched []entity.HistoricalTrade
	for _, c := range all {
		if len(tierSet) == 0 || tierSet[c.Tier] {
			matched = append(matched, c)
		}
	}
	return filterConflictingComps(matched, traded, limit)
}

func (uc *UseCase) getCached(key string) (any, bool) {
	uc.resultMu.RLock()
	entry, ok := uc.resultCache[key]
	uc.resultMu.RUnlock()
	if !ok || time.Now().After(entry.expiresAt) {
		return nil, false
	}
	return entry.value, true
}

func (uc *UseCase) setCached(key string, val any) {
	uc.resultMu.Lock()
	defer uc.resultMu.Unlock()
	if len(uc.resultCache) >= tradeCacheMaxSize {
		now := time.Now()
		for k, v := range uc.resultCache {
			if now.After(v.expiresAt) {
				delete(uc.resultCache, k)
			}
		}
		if len(uc.resultCache) >= tradeCacheMaxSize {
			// Evict an arbitrary entry to stay bounded in memory
			for k := range uc.resultCache {
				delete(uc.resultCache, k)
				break
			}
		}
	}
	uc.resultCache[key] = cachedResult{
		value:     val,
		expiresAt: time.Now().Add(tradeCacheTTL),
	}
}

func buildEvaluateCacheKey(req dto.EvaluateTradeRequest) string {
	aIDs := append([]string(nil), req.TeamAPlayerIDs...)
	bIDs := append([]string(nil), req.TeamBPlayerIDs...)
	sort.Strings(aIDs)
	sort.Strings(bIDs)
	return fmt.Sprintf("eval:%d:[%s]:%s:%s|%d:[%s]:%s:%s",
		req.TeamAID, strings.Join(aIDs, ","), formatPicks(req.TeamAPicks), req.TeamAGoal,
		req.TeamBID, strings.Join(bIDs, ","), formatPicks(req.TeamBPicks), req.TeamBGoal,
	)
}

func formatTeamGoal(goal, defaultDirection string) string {
	switch strings.ToLower(strings.TrimSpace(goal)) {
	case "win_now":
		return "Win now (prioritize immediate championship/playoff talent)"
	case "rebuild_picks":
		return "Rebuild roster for the future (prioritize draft picks, young upside, and long-term flexibility)"
	case "clear_cap":
		return "Clear cap space & reset roster (strongly value expiring contracts and shedding multi-year salary)"
	default:
		return fmt.Sprintf("Default franchise direction (%s)", defaultDirection)
	}
}

func computeScoreFromVerdict(favoredTeam string, margin, fallbackScore int, teamAAbbr, teamBAbbr string) int {
	fav := strings.ToUpper(strings.TrimSpace(favoredTeam))
	if margin < 0 {
		margin = -margin
	}
	if margin > 50 {
		margin = 50
	}
	switch {
	case fav == strings.ToUpper(teamAAbbr) || fav == "TEAM_A" || fav == "TEAM A":
		if margin < 8 {
			margin = 12
		}
		return clampScore(50 + margin)
	case fav == strings.ToUpper(teamBAbbr) || fav == "TEAM_B" || fav == "TEAM B":
		if margin < 8 {
			margin = 12
		}
		return clampScore(50 - margin)
	case fav == "EQUAL" || fav == "EVEN" || fav == "NONE":
		return 50
	default:
		return clampScore(fallbackScore)
	}
}

func (uc *UseCase) callLLMJSON(ctx context.Context, userPrompt string, dest any) error {
	resp, err := uc.llm.Chat(ctx, port.ChatRequest{
		Model: uc.defaultModel,
		Messages: []port.ChatMessage{
			{Role: "system", Content: gmSystemPrompt},
			{Role: "user", Content: userPrompt},
		},
		Temperature: 0.4,
		ResponseFormat: &port.ResponseFormat{
			Type: "json_object",
		},
	})
	if err != nil {
		return fmt.Errorf("llm chat failed: %w", err)
	}

	raw := stripMarkdownFences(resp.Choices[0].Message.Content)
	if err := json.Unmarshal([]byte(raw), dest); err != nil {
		return fmt.Errorf("parse llm json response: %w", err)
	}
	return nil
}

func (uc *UseCase) enrichTeamCap(t *entity.TeamWithPayroll) {
	t.CapStatus = uc.capSvc.ClassifyPayroll(t.TotalPayrollUSD)
	t.CapWarnings = uc.capSvc.TeamCapWarnings(t.Abbreviation, t.TotalPayrollUSD)
}

func stripMarkdownFences(s string) string {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "```") {
		if idx := strings.Index(s, "\n"); idx != -1 {
			s = s[idx+1:]
		}
		s = strings.TrimSuffix(s, "```")
	}
	return strings.TrimSpace(s)
}

func formatPlayerLine(p entity.Player) string {
	return fmt.Sprintf(
		"%s (%s, age %d) — $%.2fM (%dyr left) | %.1f PPG / %.1f RPG / %.1f APG | value=%d/100 (%s)",
		p.Name, p.Position, p.Age, millions(p.SalaryUSD), p.ContractYearsLeft,
		p.PPG, p.RPG, p.APG, p.MarketValue, p.PotentialTier,
	)
}

func formatRosterLines(players []entity.Player, limit int) string {
	var sb strings.Builder
	for i, p := range players {
		if i >= limit {
			break
		}
		sb.WriteString("- ")
		sb.WriteString(formatPlayerLine(p))
		sb.WriteByte('\n')
	}
	return sb.String()
}

func formatHistoricalLines(comps []entity.HistoricalTrade) string {
	if len(comps) == 0 {
		return "- None\n"
	}
	var sb strings.Builder
	for _, c := range comps {
		sb.WriteString(fmt.Sprintf("- [%s | %s] %s: %s (Lesson: %s)\n", c.Season, c.Tier, c.Title, c.Summary, c.ValuationLesson))
	}
	return sb.String()
}

func formatPicks(picks []entity.DraftPick) string {
	if len(picks) == 0 {
		return "None"
	}
	parts := make([]string, 0, len(picks))
	for _, p := range picks {
		count := p.Count
		if count <= 0 {
			count = 1
		}
		prot := p.Protection
		if prot == "" {
			prot = "unprotected"
		}
		roundStr := "1st"
		if p.Round == 2 {
			roundStr = "2nd"
		}
		parts = append(parts, fmt.Sprintf("%dx %s %s-round pick", count, prot, roundStr))
	}
	return strings.Join(parts, ", ")
}

func tiersForPlayer(tier string) []string {
	switch tier {
	case "superstar":
		return []string{"superstar", "all_star"}
	case "all_star":
		return []string{"all_star", "superstar", "starter"}
	case "high_upside", "starter":
		return []string{"starter", "all_star", "role_player"}
	default:
		return []string{"role_player", "salary_dump", "starter"}
	}
}

func highestTier(players []entity.Player) string {
	rank := map[string]int{
		"superstar":   5,
		"all_star":    4,
		"high_upside": 3,
		"starter":     3,
		"role_player": 2,
		"veteran":     1,
	}
	best := "starter"
	bestRank := 0
	for _, p := range players {
		if r := rank[p.PotentialTier]; r > bestRank {
			bestRank = r
			best = p.PotentialTier
		}
	}
	return best
}

func indexPlayersByName(players []entity.Player) map[string]entity.Player {
	m := make(map[string]entity.Player, len(players))
	for _, p := range players {
		m[strings.ToLower(strings.TrimSpace(p.Name))] = p
	}
	return m
}

func excludeIDs(players []entity.Player, exclude []string) []entity.Player {
	ex := make(map[string]bool, len(exclude))
	for _, id := range exclude {
		ex[id] = true
	}
	out := make([]entity.Player, 0, len(players))
	for _, p := range players {
		if !ex[p.ID] {
			out = append(out, p)
		}
	}
	return out
}

func millions(usd int64) float64 {
	return float64(usd) / 1_000_000.0
}

func sumMarketValue(players []entity.Player) int {
	total := 0
	for _, p := range players {
		total += p.MarketValue
	}
	return total
}

func joinPlayerNames(players []entity.Player) string {
	names := make([]string, 0, len(players))
	for _, p := range players {
		names = append(names, p.Name)
	}
	return strings.Join(names, ", ")
}

func clampScore(score int) int {
	if score < 0 {
		return 0
	}
	if score > 100 {
		return 100
	}
	return score
}

func verdictFromScore(score int) string {
	switch {
	case score >= 57:
		return "favors_team_a"
	case score <= 43:
		return "favors_team_b"
	default:
		return "equal"
	}
}

func filterConflictingComps(comps []entity.HistoricalTrade, traded []entity.Player, limit int) []entity.HistoricalTrade {
	out := make([]entity.HistoricalTrade, 0, limit)
	for _, c := range comps {
		text := strings.ToLower(c.Title + " " + c.Summary)
		conflict := false
		for _, p := range traded {
			if p.Name != "" && strings.Contains(text, strings.ToLower(p.Name)) {
				conflict = true
				break
			}
		}
		if !conflict {
			out = append(out, c)
			if len(out) >= limit {
				break
			}
		}
	}
	return out
}

// suggestCapFillers picks 1-3 realistic non-superstar bench/rotation contracts from a team's remaining roster
// whose combined salaries cover neededUSD so the user always sees concrete cap-matching options.
func suggestCapFillers(available []entity.Player, neededUSD int64) []string {
	if neededUSD <= 0 || len(available) == 0 {
		return nil
	}
	// Prefer non-superstar/non-all-star contracts first, sorted by closest salary descending.
	candidates := make([]entity.Player, 0, len(available))
	for _, p := range available {
		if p.PotentialTier == "superstar" {
			continue
		}
		candidates = append(candidates, p)
	}
	if len(candidates) == 0 {
		candidates = append(candidates, available...)
	}

	sort.Slice(candidates, func(i, j int) bool {
		// Prefer role_player/veteran/starter over all_star, then higher salary to minimize player count.
		iStar := candidates[i].PotentialTier == "all_star"
		jStar := candidates[j].PotentialTier == "all_star"
		if iStar != jStar {
			return !iStar
		}
		return candidates[i].SalaryUSD > candidates[j].SalaryUSD
	})

	// Try to find a single contract that cleanly covers neededUSD without huge overkill.
	var bestSingle *entity.Player
	for i := range candidates {
		p := candidates[i]
		if p.SalaryUSD >= neededUSD {
			if bestSingle == nil || p.SalaryUSD < bestSingle.SalaryUSD {
				cp := p
				bestSingle = &cp
			}
		}
	}
	if bestSingle != nil && bestSingle.SalaryUSD <= neededUSD*2 {
		return []string{fmt.Sprintf("%s ($%.2fM)", bestSingle.Name, millions(bestSingle.SalaryUSD))}
	}

	// Otherwise combine up to 3 contracts greedily until neededUSD is met.
	var picked []string
	var sum int64
	for _, p := range candidates {
		if len(picked) >= 3 || sum >= neededUSD {
			break
		}
		if p.SalaryUSD <= 0 {
			continue
		}
		picked = append(picked, fmt.Sprintf("%s ($%.2fM)", p.Name, millions(p.SalaryUSD)))
		sum += p.SalaryUSD
	}
	return picked
}
