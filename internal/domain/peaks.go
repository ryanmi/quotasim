package domain

import (
	"math"

	"quotasim/internal/catalog"
)

// Fit values reported by Setup.Fit.
const (
	FitYes     = "yes"
	FitNo      = "no"
	FitUnknown = "unknown"
)

// FitScope values reported by Setup.FitScope.
const (
	FitScopeAllCheckedLimits = "all_checked_limits"
	FitScopeMonthlyOnly      = "monthly_only"
	FitScopeNoLimits         = "no_limits"
	FitScopeBlocked          = "blocked"
	FitScopeNoEligible       = "no_eligible"
)

// WindowCapacity Kind values.
const (
	CapacityFinite    = "finite"
	CapacityInfinite  = "infinite"
	CapacityUnmetered = "unmetered"
)

// LimitCheck is one meter limit evaluated against the setup's burn.
type LimitCheck struct {
	Span     string
	BurnPct  float64
	LimitPct float64
	Ratio    float64
	Checked  bool
	Passed   bool
}

// Bottleneck is the tightest checked limit (highest burn/limit ratio).
type Bottleneck struct {
	Window   string
	BurnPct  float64
	LimitPct float64
	Ratio    float64
}

// TaskCapacity is the number of tasks of one type that fit in one limit window.
// Count is non-nil only when Kind is finite.
type TaskCapacity struct {
	Task  string
	Span  string
	Kind  string
	Count *int64
}

// applyMeteredFit fills LimitChecks, WindowFit, Bottleneck, and WindowCapacity
// for a metered setup. Peak checks use the workload's declared peak counts and
// the same average time-weighted burn as the monthly check; no peak
// frequencies are invented.
func applyMeteredFit(
	plan *catalog.Plan,
	setup *Setup,
	peaks *catalog.Peaks,
	offeringsByID map[string]*catalog.Offering,
) {
	if plan.Meter == nil {
		return
	}
	peaksProvided := peaks != nil
	fiveHourBurn := 0.0
	weekBurn := 0.0
	if peaksProvided {
		fiveHourBurn = peakBurnPct(setup.Assignment, peaks.FiveHours)
		weekBurn = peakBurnPct(setup.Assignment, peaks.Week)
	}

	checks := make([]LimitCheck, 0, len(plan.Meter.Limits))
	for _, limit := range plan.Meter.Limits {
		check := LimitCheck{Span: limit.Span, LimitPct: limit.LimitPct}
		switch limit.Span {
		case "30d":
			check.Checked = true
			check.BurnPct = setup.MonthlyBurnPct
		case "5h":
			if peaksProvided {
				check.Checked = true
				check.BurnPct = fiveHourBurn
			}
		case "7d":
			if peaksProvided {
				check.Checked = true
				check.BurnPct = weekBurn
			}
		}
		if check.Checked && check.LimitPct > 0 {
			check.Ratio = check.BurnPct / check.LimitPct
			check.Passed = check.BurnPct <= check.LimitPct+compareEpsilon
		}
		checks = append(checks, check)
	}
	setup.LimitChecks = checks

	var bottleneck *Bottleneck
	for _, check := range checks {
		if !check.Checked {
			continue
		}
		if bottleneck == nil || check.Ratio > bottleneck.Ratio {
			bottleneck = &Bottleneck{
				Window:   check.Span,
				BurnPct:  check.BurnPct,
				LimitPct: check.LimitPct,
				Ratio:    check.Ratio,
			}
		}
	}
	setup.Bottleneck = bottleneck

	if peaksProvided {
		windowFit := true
		for _, check := range checks {
			if check.Checked && (check.Span == "5h" || check.Span == "7d") && !check.Passed {
				windowFit = false
				break
			}
		}
		setup.WindowFit = &windowFit
	}

	capacity := make([]TaskCapacity, 0, len(setup.Assignment)*len(plan.Meter.Limits))
	for _, assignment := range setup.Assignment {
		var allowance *float64
		if offering, ok := offeringsByID[assignment.OfferingID]; ok {
			allowance = offering.AllowanceUSD
		}
		for _, limit := range plan.Meter.Limits {
			capacity = append(capacity, taskCapacity(
				assignment.Task, limit, allowance, assignment.ListCostUSD))
		}
	}
	setup.WindowCapacity = capacity
}

func peakBurnPct(assignments []TaskAssignment, counts map[string]int) float64 {
	total := 0.0
	for _, assignment := range assignments {
		count := counts[assignment.Task]
		total += float64(count) * assignment.BurnPct
	}
	return total
}

// taskCapacity computes floor(limit_pct/100 * allowance / list_cost) at full
// precision. A nil allowance is unmetered; zero list cost with positive
// allowance is infinite.
func taskCapacity(task string, limit catalog.Limit, allowance *float64, listCost float64) TaskCapacity {
	row := TaskCapacity{Task: task, Span: limit.Span}
	if allowance == nil || *allowance <= 0 {
		row.Kind = CapacityUnmetered
		return row
	}
	if listCost <= 0 {
		row.Kind = CapacityInfinite
		return row
	}
	raw := (limit.LimitPct / 100) * (*allowance) / listCost
	floored := math.Floor(raw + compareEpsilon*math.Max(1, math.Abs(raw)))
	count := int64(floored)
	row.Kind = CapacityFinite
	row.Count = &count
	return row
}
