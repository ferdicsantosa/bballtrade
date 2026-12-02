package entity

// Team represents an NBA franchise stored in PostgreSQL.
type Team struct {
	ID             int    `json:"id"`
	Abbreviation   string `json:"abbreviation"`
	Name           string `json:"name"`
	Conference     string `json:"conference"`
	Division       string `json:"division"`
	PrimaryColor   string `json:"primary_color"`
	SecondaryColor string `json:"secondary_color"`
	TeamDirection  string `json:"team_direction"`
}

// TeamWithPayroll enriches a Team with computed roster payroll and cap status.
type TeamWithPayroll struct {
	Team
	TotalPayrollUSD int64     `json:"total_payroll_usd"`
	PlayerCount     int       `json:"player_count"`
	CapStatus       CapStatus `json:"cap_status"`
	CapWarnings     []string  `json:"cap_warnings,omitempty"`
}
