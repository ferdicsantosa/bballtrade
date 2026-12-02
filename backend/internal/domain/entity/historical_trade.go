package entity

// HistoricalTrade is a real-world NBA trade benchmark used to ground AI valuations.
type HistoricalTrade struct {
	ID              int    `json:"id"`
	Season          string `json:"season"`
	Title           string `json:"title"`
	Tier            string `json:"tier"`
	Summary         string `json:"summary"`
	ValuationLesson string `json:"valuation_lesson"`
}
