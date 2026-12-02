package entity

import "time"

// Player represents an NBA player with contract, production stats, and valuation metadata.
type Player struct {
	ID                string    `json:"id"`
	TeamID            int       `json:"team_id"`
	TeamAbbreviation  string    `json:"team_abbreviation,omitempty"`
	Name              string    `json:"name"`
	Position          string    `json:"position"`
	Age               int       `json:"age"`
	SalaryUSD         int64     `json:"salary_usd"`
	ContractYearsLeft int       `json:"contract_years_left"`
	PPG               float64   `json:"ppg"`
	RPG               float64   `json:"rpg"`
	APG               float64   `json:"apg"`
	MarketValue       int       `json:"market_value"`
	PotentialTier     string    `json:"potential_tier"`
	IsCustom          bool      `json:"is_custom"`
	CreatedAt         time.Time `json:"created_at"`
	UpdatedAt         time.Time `json:"updated_at"`
}
