package entity

// CapStatus classifies a team's payroll relative to common NBA salary cap thresholds.
type CapStatus string

const (
	CapStatusUnderCap        CapStatus = "under_cap"
	CapStatusOverCap         CapStatus = "over_cap"
	CapStatusOverLuxuryTax   CapStatus = "over_luxury_tax"
	CapStatusOverFirstApron  CapStatus = "over_first_apron"
	CapStatusOverSecondApron CapStatus = "over_second_apron"
)

// DraftPick represents a simplified future draft pick included in a trade proposal.
type DraftPick struct {
	Round      int    `json:"round"`                // 1 or 2
	Protection string `json:"protection,omitempty"` // e.g. "unprotected", "top-10 protected", "lottery protected"
	Count      int    `json:"count"`                // number of picks of this type
}

// TeamSalaryImpact holds deterministic payroll and salary-matching calculations for one side of a trade.
type TeamSalaryImpact struct {
	TeamID              int       `json:"team_id"`
	TeamAbbreviation    string    `json:"team_abbreviation"`
	CurrentPayrollUSD   int64     `json:"current_payroll_usd"`
	OutgoingSalaryUSD   int64     `json:"outgoing_salary_usd"`
	IncomingSalaryUSD   int64     `json:"incoming_salary_usd"`
	PostTradePayrollUSD int64     `json:"post_trade_payroll_usd"`
	NetSalaryChangeUSD  int64     `json:"net_salary_change_usd"`
	PreTradeCapStatus   CapStatus `json:"pre_trade_cap_status"`
	PostTradeCapStatus  CapStatus `json:"post_trade_cap_status"`
	SalaryMatchValid    bool      `json:"salary_match_valid"`
	MaxIncomingAllowed  int64     `json:"max_incoming_allowed_usd"`
	FillerNeededUSD     int64     `json:"filler_needed_usd"`
	Warnings            []string  `json:"warnings"`
}

// SalaryCheckResult aggregates deterministic salary math for 2-team or N-team trades.
type SalaryCheckResult struct {
	Thresholds      CapThresholds      `json:"thresholds"`
	TeamA           TeamSalaryImpact   `json:"team_a"`
	TeamB           TeamSalaryImpact   `json:"team_b"`
	Teams           []TeamSalaryImpact `json:"teams,omitempty"`
	OverallCapLegal bool               `json:"overall_cap_legal"`
	SummaryWarnings []string           `json:"summary_warnings"`
}

// CapThresholds exposes the configured NBA cap lines used in calculations.
type CapThresholds struct {
	SalaryCapUSD   int64 `json:"salary_cap_usd"`
	LuxuryTaxUSD   int64 `json:"luxury_tax_usd"`
	FirstApronUSD  int64 `json:"first_apron_usd"`
	SecondApronUSD int64 `json:"second_apron_usd"`
}
