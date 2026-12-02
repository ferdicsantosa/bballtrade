package service

import (
	"fmt"
	"math"

	"github.com/ferdicsantosa/bballtrade/backend/internal/domain/entity"
)

const (
	// Simplified NBA salary matching: incoming <= 125% of outgoing + $250,000 when over the salary cap.
	salaryMatchMultiplier = 1.25
	salaryMatchBufferUSD  = int64(250_000)
)

// SalaryCapService performs deterministic NBA payroll, cap-threshold, and salary-matching calculations.
type SalaryCapService struct {
	thresholds entity.CapThresholds
}

func NewSalaryCapService(salaryCapUSD, luxuryTaxUSD, firstApronUSD int64) *SalaryCapService {
	return &SalaryCapService{
		thresholds: entity.CapThresholds{
			SalaryCapUSD:  salaryCapUSD,
			LuxuryTaxUSD:  luxuryTaxUSD,
			FirstApronUSD: firstApronUSD,
		},
	}
}

func (s *SalaryCapService) Thresholds() entity.CapThresholds {
	return s.thresholds
}

// ClassifyPayroll returns the team's CapStatus relative to common NBA thresholds.
func (s *SalaryCapService) ClassifyPayroll(payrollUSD int64) entity.CapStatus {
	switch {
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
	case entity.CapStatusOverFirstApron:
		warnings = append(warnings, fmt.Sprintf(
			"%s payroll (%s) is over the First Apron (%s) — stricter trade aggregation rules apply in the real NBA CBA.",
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

// EvaluateTrade computes exact payroll impact and simplified salary-matching legality for a 2-team trade.
func (s *SalaryCapService) EvaluateTrade(
	teamA entity.TeamWithPayroll,
	teamAOutgoing []entity.Player,
	teamB entity.TeamWithPayroll,
	teamBOutgoing []entity.Player,
) entity.SalaryCheckResult {
	outA := sumSalaries(teamAOutgoing)
	outB := sumSalaries(teamBOutgoing)

	impactA := s.evaluateTeamSide(teamA, outA, outB)
	impactB := s.evaluateTeamSide(teamB, outB, outA)

	summary := make([]string, 0, len(impactA.Warnings)+len(impactB.Warnings))
	summary = append(summary, impactA.Warnings...)
	summary = append(summary, impactB.Warnings...)

	return entity.SalaryCheckResult{
		Thresholds:      s.thresholds,
		TeamA:           impactA,
		TeamB:           impactB,
		OverallCapLegal: impactA.SalaryMatchValid && impactB.SalaryMatchValid,
		SummaryWarnings: summary,
	}
}

func (s *SalaryCapService) evaluateTeamSide(
	team entity.TeamWithPayroll,
	outgoingUSD int64,
	incomingUSD int64,
) entity.TeamSalaryImpact {
	postPayroll := team.TotalPayrollUSD - outgoingUSD + incomingUSD
	preStatus := s.ClassifyPayroll(team.TotalPayrollUSD)
	postStatus := s.ClassifyPayroll(postPayroll)

	var maxIncoming int64
	var matchValid bool
	var fillerNeeded int64
	var warnings []string

	if postPayroll <= s.thresholds.SalaryCapUSD {
		// Teams finishing at or under the salary cap can absorb incoming salary with cap space.
		maxIncoming = s.thresholds.SalaryCapUSD - (team.TotalPayrollUSD - outgoingUSD)
		matchValid = true
	} else {
		// Over-the-cap teams must stay within 125% + $250K of outgoing salary.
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

func formatMillions(usd int64) string {
	return fmt.Sprintf("$%.2fM", float64(usd)/1_000_000.0)
}
