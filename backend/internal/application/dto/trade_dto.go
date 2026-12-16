package dto

import "github.com/ferdicsantosa/bballtrade/backend/internal/domain/entity"

// --- Mode 1a: Target-First Trade Finder ---

type FindByTargetRequest struct {
	MyTeamID       int    `json:"my_team_id"`
	TargetTeamID   int    `json:"target_team_id"`
	TargetPlayerID string `json:"target_player_id"`
}

// --- Mode 1b: Offer-First Trade Finder ---

type FindByOfferRequest struct {
	MyTeamID        int    `json:"my_team_id"`
	OfferedPlayerID string `json:"offered_player_id"`
	TargetTeamID    *int   `json:"target_team_id,omitempty"` // nil => AI suggests best-fit partner teams
}

// --- Shared Discovery Response (Modes 1a & 1b) ---

type SuggestedTradePackage struct {
	Title                string                    `json:"title"`
	PartnerTeamAbbr      string                    `json:"partner_team_abbr"`
	PartnerTeamName      string                    `json:"partner_team_name"`
	MyTeamSendsPlayers   []string                  `json:"my_team_sends_players"`
	MyTeamSendsPicks     []string                  `json:"my_team_sends_picks"`
	MyTeamReceives       []string                  `json:"my_team_receives_players"`
	MyTeamReceivesPicks  []string                  `json:"my_team_receives_picks"`
	FairnessScore        int                       `json:"fairness_score"` // 0-100 (50 = dead even)
	Verdict              string                    `json:"verdict"`        // "equal", "slightly_favors_my_team", "slightly_favors_partner"
	GMReasoning          string                    `json:"gm_reasoning"`
	SalaryCheck          *entity.SalaryCheckResult `json:"salary_check,omitempty"`
}

type FindTradesResponse struct {
	Mode            string                  `json:"mode"`
	MyTeam          entity.TeamWithPayroll  `json:"my_team"`
	FocusPlayer     entity.Player           `json:"focus_player"`
	HeadlineSummary string                  `json:"headline_summary"`
	Packages        []SuggestedTradePackage `json:"packages"`
	HistoricalComps []entity.HistoricalTrade `json:"historical_comps"`
}

// --- Mode 2: Head-to-Head & Unlimited Multi-Team Trade Evaluator ---

type MultiTeamOutgoingPlayer struct {
	PlayerID string `json:"player_id"`
	ToTeamID int    `json:"to_team_id"`
}

type MultiTeamOutgoingPick struct {
	Round      int    `json:"round"`
	Protection string `json:"protection,omitempty"`
	Count      int    `json:"count"`
	ToTeamID   int    `json:"to_team_id"`
}

type MultiTeamEntry struct {
	TeamID          int                       `json:"team_id"`
	Goal            string                    `json:"goal,omitempty"` // "", "win_now", "rebuild_picks", "clear_cap"
	OutgoingPlayers []MultiTeamOutgoingPlayer `json:"outgoing_players"`
	OutgoingPicks   []MultiTeamOutgoingPick   `json:"outgoing_picks,omitempty"`
}

type EvaluateTradeRequest struct {
	TeamAID        int                `json:"team_a_id"`
	TeamAPlayerIDs []string           `json:"team_a_player_ids"`
	TeamAPicks     []entity.DraftPick `json:"team_a_picks,omitempty"`
	TeamAGoal      string             `json:"team_a_goal,omitempty"` // "", "win_now", "rebuild_picks", "clear_cap"
	TeamBID        int                `json:"team_b_id"`
	TeamBPlayerIDs []string           `json:"team_b_player_ids"`
	TeamBPicks     []entity.DraftPick `json:"team_b_picks,omitempty"`
	TeamBGoal      string             `json:"team_b_goal,omitempty"` // "", "win_now", "rebuild_picks", "clear_cap"
	Teams          []MultiTeamEntry   `json:"teams,omitempty"`       // Optional N-team trade payload (2 to 30 unique teams)
}

type MultiTeamGrade struct {
	TeamID          int      `json:"team_id"`
	TeamAbbr        string   `json:"team_abbr"`
	TeamName        string   `json:"team_name"`
	Grade           string   `json:"grade"`         // e.g. "A", "B+", "C-"
	VerdictLabel    string   `json:"verdict_label"` // e.g. "Big Winner", "Solid Value", "Overpay"
	ReceivesPlayers []string `json:"receives_players"`
	ReceivesPicks   []string `json:"receives_picks"`
	SendsPlayers    []string `json:"sends_players"`
	SendsPicks      []string `json:"sends_picks"`
	Rationale       string   `json:"rationale"`
}

type PlayerValueBreakdown struct {
	PlayerName    string `json:"player_name"`
	TeamAbbr      string `json:"team_abbr"`
	ContractGrade string `json:"contract_grade"` // e.g. "A", "B+", "C-"
	ValueSummary  string `json:"value_summary"`
}

type BalancingAdjustment struct {
	TeamThatNeedsToAdd   string   `json:"team_that_needs_to_add"` // "none", TeamA abbr, or TeamB abbr
	RecommendedPicks     []string `json:"recommended_picks"`      // e.g. ["1 Unprotected 1st Round Pick", "1 2nd Round Pick"]
	RecommendedFillers   []string `json:"recommended_fillers"`    // player names from that roster if needed
	Explanation          string   `json:"explanation"`
}

type EvaluateTradeResponse struct {
	IsMultiTeam      bool                     `json:"is_multi_team,omitempty"`
	TeamA            entity.TeamWithPayroll   `json:"team_a"`
	TeamB            entity.TeamWithPayroll   `json:"team_b"`
	TeamAPlayers     []entity.Player          `json:"team_a_players"`
	TeamBPlayers     []entity.Player          `json:"team_b_players"`
	Teams            []entity.TeamWithPayroll `json:"teams,omitempty"`
	TeamGrades       []MultiTeamGrade         `json:"team_grades,omitempty"`
	SalaryCheck      entity.SalaryCheckResult `json:"salary_check"`
	FairnessScore    int                      `json:"fairness_score"` // 0 (heavily favors B) -> 50 (equal) -> 100 (heavily favors A)
	Verdict          string                   `json:"verdict"`        // "equal", "favors_team_a", "favors_team_b", or "multi_team"
	Summary          string                   `json:"summary"`
	Balancing        BalancingAdjustment      `json:"balancing"`
	PlayerBreakdowns []PlayerValueBreakdown   `json:"player_breakdowns"`
	HistoricalComps  []entity.HistoricalTrade `json:"historical_comps"`
}
