package service

import (
	"fmt"
	"math"

	"github.com/ferdicsantosa/bballtrade/backend/internal/domain/entity"
)

const (
	// Standard over-cap NBA salary matching: incoming <= 125% of outgoing + $250,000.
	salaryMatchMultiplier = 1.25
	salaryMatchBufferUSD  = int64(250_000)

	// Default NBA Second Apron threshold when omitted by legacy callers.
	defaultSecondApronUSD = int64(188_931_000)
)

// TeamTradeSide describes one participating team's outgoing and incoming players in an N-team trade.
type TeamTradeSide struct {
	Team     entity.TeamWithPayroll
	Outgoing []entity.Player
	Incoming []entity.Player
}

// SalaryCapService performs deterministic NBA payroll, cap-threshold, Second Apron, and salary-matching calculations.
type SalaryCapService struct {
	thresholds entity.CapThresholds
}

func NewSalaryCapService(salaryCapUSD, luxuryTaxUSD, firstApronUSD int64, secondApronUSD ...int64) *SalaryCapService {
	secondApron := defaultSecondApronUSD
	if len(secondApronUSD) > 0 && secondApronUSD[0] > 0 {
		secondApron = secondApronUSD[0]
	}
	return &SalaryCapService{
		thresholds: entity.CapThresholds{
			SalaryCapUSD:   salaryCapUSD,
			LuxuryTaxUSD:   luxuryTaxUSD,
			FirstApronUSD:  firstApronUSD,
			SecondApronUSD: secondApron,
		},
	}
}

func (s *SalaryCapService) Thresholds() entity.CapThresholds {
	return s.thresholds
}

// ClassifyPayroll returns the team's CapStatus relative to NBA salary cap and apron thresholds.
func (s *SalaryCapService) ClassifyPayroll(payrollUSD int64) entity.CapStatus {
	switch {
	case s.thresholds.SecondApronUSD > 0 && payrollUSD >= s.thresholds.SecondApronUSD:
		return entity.CapStatusOverSecondApron
	case payrollUSD >= s.thresholds.FirstApronUSD:
		return entity.CapStatusOverFirstApron
	case payrollUSD >= s.thresholds.LuxuryTaxUSD:
		return entity.CapStatusOverLuxuryTax
	case payrollUSD >= s.thresholds.SalaryCapUSD:
		return entity.CapStatusOverCap
	default:
		return entity.CapStatusUnderCap
	}
}

// TeamCapWarnings returns human-readable cap warnings for a single team's payroll.
func (s *SalaryCapService) TeamCapWarnings(teamAbbr string, payrollUSD int64) []string {
	var warnings []string
	switch s.ClassifyPayroll(payrollUSD) {
	case entity.CapStatusOverSecondApron:
		warnings = append(warnings, fmt.Sprintf(
			"%s payroll (%s) is over the Second Apron (%s) — 100%% salary matching and no salary aggregation apply.",
			teamAbbr, formatMillions(payrollUSD), formatMillions(s.thresholds.SecondApronUSD),
		))
	case entity.CapStatusOverFirstApron:
		warnings = append(warnings, fmt.Sprintf(
			"%s payroll (%s) is over the First Apron (%s) — stricter trade rules apply in the real NBA CBA.",
			teamAbbr, formatMillions(payrollUSD), formatMillions(s.thresholds.FirstApronUSD),
		))
	case entity.CapStatusOverLuxuryTax:
		warnings = append(warnings, fmt.Sprintf(
			"%s payroll (%s) exceeds the Luxury Tax threshold (%s).",
			teamAbbr, formatMillions(payrollUSD), formatMillions(s.thresholds.LuxuryTaxUSD),
		))
	case entity.CapStatusOverCap:
		warnings = append(warnings, fmt.Sprintf(
			"%s payroll (%s) is over the Salary Cap (%s) — incoming salary must match within 125%% + $250K.",
			teamAbbr, formatMillions(payrollUSD), formatMillions(s.thresholds.SalaryCapUSD),
		))
	}
	return warnings
}

// EvaluateTrade computes exact payroll impact and salary-matching legality for a 2-team trade.
func (s *SalaryCapService) EvaluateTrade(
	teamA entity.TeamWithPayroll,
	teamAOutgoing []entity.Player,
	teamB entity.TeamWithPayroll,
	teamBOutgoing []entity.Player,
) entity.SalaryCheckResult {
	return s.EvaluateMultiTeamTrade([]TeamTradeSide{
		{Team: teamA, Outgoing: teamAOutgoing, Incoming: teamBOutgoing},
		{Team: teamB, Outgoing: teamBOutgoing, Incoming: teamAOutgoing},
	})
}

// EvaluateMultiTeamTrade computes deterministic salary matching and CBA apron checks for 2 to 30 teams.
func (s *SalaryCapService) EvaluateMultiTeamTrade(sides []TeamTradeSide) entity.SalaryCheckResult {
	impacts := make([]entity.TeamSalaryImpact, 0, len(sides))
	overallLegal := true
	var summary []string

	for _, side := range sides {
		impact := s.evaluateTeamSide(side.Team, side.Outgoing, side.Incoming)
		if !impact.SalaryMatchValid {
			overallLegal = false
		}
		impacts = append(impacts, impact)
		summary = append(summary, impact.Warnings...)
	}

	res := entity.SalaryCheckResult{
		Thresholds:      s.thresholds,
		Teams:           impacts,
		OverallCapLegal: overallLegal,
		SummaryWarnings: summary,
	}
	if len(impacts) >= 1 {
		res.TeamA = impacts[0]
	}
	if len(impacts) >= 2 {
		res.TeamB = impacts[1]
	}
	return res
}

func (s *SalaryCapService) evaluateTeamSide(
	team entity.TeamWithPayroll,
	outgoingPlayers []entity.Player,
	incomingPlayers []entity.Player,
) entity.TeamSalaryImpact {
	outgoingUSD := sumSalaries(outgoingPlayers)
	incomingUSD := sumSalaries(incomingPlayers)
	postPayroll := team.TotalPayrollUSD - outgoingUSD + incomingUSD
	preStatus := s.ClassifyPayroll(team.TotalPayrollUSD)
	postStatus := s.ClassifyPayroll(postPayroll)

	isSecondApron := s.thresholds.SecondApronUSD > 0 &&
		(team.TotalPayrollUSD >= s.thresholds.SecondApronUSD || postPayroll >= s.thresholds.SecondApronUSD)

	var maxIncoming int64
	var matchValid bool
	var fillerNeeded int64
	var warnings []string

	if postPayroll <= s.thresholds.SalaryCapUSD {
		// Teams finishing at or under the salary cap can absorb incoming salary with cap space.
		maxIncoming = s.thresholds.SalaryCapUSD - (team.TotalPayrollUSD - outgoingUSD)
		matchValid = true
	} else if isSecondApron {
		// Second Apron CBA rules:
		// 1) 100% outgoing matching (cannot take back even $1 more than outgoing salary).
		// 2) No salary aggregation (cannot combine 2+ outgoing salaries to acquire a higher-salaried player).
		maxIncoming = outgoingUSD
		matchValid = true
		if incomingUSD > outgoingUSD {
			matchValid = false
			fillerNeeded = incomingUSD - outgoingUSD
			warnings = append(warnings, fmt.Sprintf(
				"Second Apron violation: %s cannot take back more salary (%s) than it sends out (%s). Cut or add at least %s in outgoing salary (100%% matching).",
				team.Abbreviation,
				formatMillions(incomingUSD),
				formatMillions(outgoingUSD),
				formatMillions(fillerNeeded),
			))
		}
		if len(outgoingPlayers) >= 2 && len(incomingPlayers) >= 1 {
			maxOutSingle := maxPlayerSalary(outgoingPlayers)
			maxInSingle := maxPlayerSalary(incomingPlayers)
			if maxInSingle > maxOutSingle {
				matchValid = false
				warnings = append(warnings, fmt.Sprintf(
					"Second Apron aggregation violation: %s cannot combine %d outgoing contracts to acquire a %s player (largest single outgoing contract is %s).",
					team.Abbreviation,
					len(outgoingPlayers),
					formatMillions(maxInSingle),
					formatMillions(maxOutSingle),
				))
			}
		}
	} else {
		// Standard over-the-cap teams must stay within 125% + $250K of outgoing salary.
		maxIncoming = int64(math.Floor(float64(outgoingUSD)*salaryMatchMultiplier)) + salaryMatchBufferUSD
		if incomingUSD <= maxIncoming {
			matchValid = true
		} else {
			matchValid = false
			// Minimum additional outgoing salary X needed so that:
			// (outgoing + X)*1.25 + 250,000 >= incoming  =>  X >= (incoming - 250,000)/1.25 - outgoing
			neededTotalOutgoing := int64(math.Ceil(float64(incomingUSD-salaryMatchBufferUSD) / salaryMatchMultiplier))
			if neededTotalOutgoing > outgoingUSD {
				fillerNeeded = neededTotalOutgoing - outgoingUSD
			}
			warnings = append(warnings, fmt.Sprintf(
				"%s incoming salary (%s) exceeds 125%% + $250K of outgoing salary (%s; max allowed %s). Add at least %s in outgoing filler salary.",
				team.Abbreviation,
				formatMillions(incomingUSD),
				formatMillions(outgoingUSD),
				formatMillions(maxIncoming),
				formatMillions(fillerNeeded),
			))
		}
	}

	switch postStatus {
	case entity.CapStatusOverSecondApron:
		warnings = append(warnings, fmt.Sprintf(
			"Warning: %s post-trade payroll (%s) exceeds the Second Apron (%s) — 100%% matching & no aggregation enforced.",
			team.Abbreviation, formatMillions(postPayroll), formatMillions(s.thresholds.SecondApronUSD),
		))
	case entity.CapStatusOverFirstApron:
		warnings = append(warnings, fmt.Sprintf(
			"Warning: %s post-trade payroll (%s) exceeds the First Apron (%s).",
			team.Abbreviation, formatMillions(postPayroll), formatMillions(s.thresholds.FirstApronUSD),
		))
	case entity.CapStatusOverLuxuryTax:
		warnings = append(warnings, fmt.Sprintf(
			"Warning: %s post-trade payroll (%s) exceeds the Luxury Tax line (%s).",
			team.Abbreviation, formatMillions(postPayroll), formatMillions(s.thresholds.LuxuryTaxUSD),
		))
	case entity.CapStatusOverCap:
		if preStatus == entity.CapStatusUnderCap {
			warnings = append(warnings, fmt.Sprintf(
				"Note: This trade pushes %s over the Salary Cap (%s -> %s).",
				team.Abbreviation, formatMillions(team.TotalPayrollUSD), formatMillions(postPayroll),
			))
		}
	}

	return entity.TeamSalaryImpact{
		TeamID:              team.ID,
		TeamAbbreviation:    team.Abbreviation,
		CurrentPayrollUSD:   team.TotalPayrollUSD,
		OutgoingSalaryUSD:   outgoingUSD,
		IncomingSalaryUSD:   incomingUSD,
		PostTradePayrollUSD: postPayroll,
		NetSalaryChangeUSD:  incomingUSD - outgoingUSD,
		PreTradeCapStatus:   preStatus,
		PostTradeCapStatus:  postStatus,
		SalaryMatchValid:    matchValid,
		MaxIncomingAllowed:  maxIncoming,
		FillerNeededUSD:     fillerNeeded,
		Warnings:            warnings,
	}
}

func sumSalaries(players []entity.Player) int64 {
	var total int64
	for _, p := range players {
		total += p.SalaryUSD
	}
	return total
}

func maxPlayerSalary(players []entity.Player) int64 {
	var best int64
	for _, p := range players {
		if p.SalaryUSD > best {
			best = p.SalaryUSD
		}
	}
	return best
}

func formatMillions(usd int64) string {
	return fmt.Sprintf("$%.2fM", float64(usd)/1_000_000.0)
}
