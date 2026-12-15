// Package domain contains quotasim's cost, burn, assignment, and verdict
// calculations. It uses only the Go standard library and catalog data types.
package domain

import (
	"errors"
	"fmt"
	"math"
	"time"
	"unicode/utf8"

	"quotasim/internal/catalog"
)

const tokensPerMillion = 1_000_000.0

const compareEpsilon = 1e-12

// Input is the parsed catalog and workload used for a simulation.
type Input struct {
	Plans     *catalog.Plans
	Models    *catalog.Models
	Offerings *catalog.Offerings
	Quality   *catalog.Quality
	Workload  *catalog.Workload
}

// Result is the monthly cost, burn, assignment, and verdict for all plans.
type Result struct {
	Setups   []Setup
	Verdict  Verdict
	Warnings []string
}

// Verdict holds the rule A dual recommendation.
type Verdict struct {
	RecommendedSubscription        *string
	RecommendedSubscriptionCostUSD *float64
	CheapestOverall                *string
	CheapestOverallCostUSD         *float64
	Warnings                       []string
}

// Setup is one plan plus the optimal assignment for every task type.
type Setup struct {
	PlanID          string
	PlanName        string
	Metered         bool
	Feasible        bool
	NoEligible      bool
	NoEligibleTasks []string
	ActualCostUSD   float64
	MonthlyBurnPct  float64
	MonthlyFit      bool
	Fit             string
	FitScope        string
	WindowFit       *bool
	LimitChecks     []LimitCheck
	Bottleneck      *Bottleneck
	WindowCapacity  []TaskCapacity
	Assignment      []TaskAssignment
}

// TaskAssignment is the chosen offering and cost breakdown for one task type.
type TaskAssignment struct {
	Task             string
	OfferingID       string
	ModelID          string
	ModelName        string
	QualityBand      string
	QualityScore     float64
	ListCostUSD      float64
	BurnFraction     float64
	BurnPct          float64
	EffectiveCostUSD float64
	PerMonth         int
}

// ListCost computes the time-weighted list cost for one task on one offering
// over the reference week anchored at referenceMonday. The offering's
// effective multiplier applies to all token prices (input, cache_read, output).
// A null cache_read price falls back to the input price and emits a warning.
func ListCost(
	offering catalog.Offering,
	task catalog.Task,
	profile catalog.TimeProfile,
	referenceMonday time.Time,
) (float64, []string, error) {
	multiplier, err := EffectiveMultiplier(offering, profile, referenceMonday)
	if err != nil {
		return 0, nil, err
	}
	cost, warnings := baseListCost(offering, task)
	return cost * multiplier, warnings, nil
}

func baseListCost(offering catalog.Offering, task catalog.Task) (float64, []string) {
	base := offering.PriceSchedule.Base
	cacheReadPrice := base.Input
	var warnings []string
	if base.CacheRead != nil {
		cacheReadPrice = *base.CacheRead
	} else {
		warnings = append(warnings, fmt.Sprintf(
			"offering %q: cache_read price is null; using input price", offering.ID))
	}
	uncachedInput := float64(task.InputTokens) * (1 - task.CacheHitRate)
	cachedInput := float64(task.InputTokens) * task.CacheHitRate
	cost := (uncachedInput*base.Input +
		cachedInput*cacheReadPrice +
		float64(task.OutputTokens)*base.Output) / tokensPerMillion
	return cost, warnings
}

func listCostWithMultiplier(offering catalog.Offering, task catalog.Task, multiplier float64) (float64, []string) {
	cost, warnings := baseListCost(offering, task)
	return cost * multiplier, warnings
}

type candidate struct {
	offering     *catalog.Offering
	model        *catalog.Model
	qualityBand  string
	qualityScore float64
	bandIndex    int
	listCost     float64
	burnFraction float64
	burnPct      float64
}

// Compute calculates all setup rows, their burn/fit diagnostics, and the
// rule A verdict. Metered plans evaluate the 30d monthly limit always and
// the 5h/7d window limits when workload.peaks is provided: fit is "yes" when
// every checked limit passes with peaks, "no" (blocked) when any checked
// limit fails, and "unknown" (monthly_only) when monthly passes without
// peaks. PAYG is fit=yes/no_limits when feasible; a task with no eligible
// offering yields fit=no/no_eligible and is excluded from recommendations.
func Compute(in Input) (*Result, error) {
	if in.Plans == nil || in.Models == nil || in.Offerings == nil || in.Quality == nil || in.Workload == nil {
		return nil, errors.New("domain: plans, models, offerings, quality, and workload are required")
	}

	modelsByID := make(map[string]*catalog.Model, len(in.Models.Models))
	for i := range in.Models.Models {
		m := &in.Models.Models[i]
		modelsByID[m.ID] = m
	}

	floorIndex := make(map[string]int, len(in.Quality.Bands))
	for i, band := range in.Quality.Bands {
		floorIndex[band.ID] = i
	}
	for _, task := range in.Workload.Tasks {
		if _, ok := floorIndex[task.QualityFloor]; !ok {
			return nil, fmt.Errorf("task %q: unknown quality_floor %q", task.Name, task.QualityFloor)
		}
	}

	referenceMonday := ReferenceWeekMonday()
	projection, err := projectTimeProfile(in.Workload.TimeProfile, referenceMonday)
	if err != nil {
		return nil, err
	}
	multipliers := make(map[string]float64, len(in.Offerings.Offerings))
	for i := range in.Offerings.Offerings {
		offering := &in.Offerings.Offerings[i]
		_, _, multiplier, err := projection.priceShares(offering.PriceSchedule.Windows)
		if err != nil {
			return nil, fmt.Errorf("offering %q: %w", offering.ID, err)
		}
		multipliers[offering.ID] = multiplier
	}

	result := &Result{Warnings: []string{}}
	warningSeen := make(map[string]bool)
	addWarning := func(w string) {
		if !warningSeen[w] {
			warningSeen[w] = true
			result.Warnings = append(result.Warnings, w)
		}
	}

	if in.Workload.Peaks != nil {
		addWarning("peaks: peak-window checks use a count-only, average-priced estimate")
	} else {
		addWarning("peaks not provided: metered plans have fit=unknown (monthly only); window capacity is reported per task type")
	}

	offeringsByID := make(map[string]*catalog.Offering, len(in.Offerings.Offerings))
	for i := range in.Offerings.Offerings {
		offering := &in.Offerings.Offerings[i]
		offeringsByID[offering.ID] = offering
	}

	for i := range in.Plans.Plans {
		plan := &in.Plans.Plans[i]
		setup, err := computeSetup(plan, in, modelsByID, offeringsByID, floorIndex, multipliers, addWarning)
		if err != nil {
			return nil, err
		}
		result.Setups = append(result.Setups, setup)
	}

	result.Verdict = computeVerdict(result.Setups, result.Warnings)
	for _, warning := range result.Verdict.Warnings {
		addWarning(warning)
	}
	return result, nil
}

func computeSetup(
	plan *catalog.Plan,
	in Input,
	modelsByID map[string]*catalog.Model,
	offeringsByID map[string]*catalog.Offering,
	floorIndex map[string]int,
	multipliers map[string]float64,
	addWarning func(string),
) (Setup, error) {
	payg := plan.Meter == nil
	setup := Setup{
		PlanID:          plan.ID,
		PlanName:        plan.Name,
		Metered:         !payg,
		NoEligibleTasks: []string{},
		Assignment:      make([]TaskAssignment, 0, len(in.Workload.Tasks)),
	}

	for _, task := range in.Workload.Tasks {
		winner, ok, err := selectCandidate(plan, payg, task, in, modelsByID, floorIndex, multipliers, addWarning)
		if err != nil {
			return Setup{}, err
		}
		if !ok {
			setup.NoEligibleTasks = append(setup.NoEligibleTasks, task.Name)
			continue
		}

		assignment := TaskAssignment{
			Task:         task.Name,
			OfferingID:   winner.offering.ID,
			ModelID:      winner.model.ID,
			ModelName:    winner.model.Name,
			QualityBand:  winner.qualityBand,
			QualityScore: winner.qualityScore,
			ListCostUSD:  winner.listCost,
			PerMonth:     task.PerMonth,
		}
		if payg {
			// PAYG has no allowance or meter; effective cost equals list cost.
			assignment.BurnFraction = 0
			assignment.BurnPct = 0
			assignment.EffectiveCostUSD = winner.listCost
			setup.ActualCostUSD += float64(task.PerMonth) * winner.listCost
		} else {
			assignment.BurnFraction = winner.burnFraction
			assignment.BurnPct = winner.burnPct
			assignment.EffectiveCostUSD = plan.PriceUSDMonth * winner.burnFraction
			setup.MonthlyBurnPct += float64(task.PerMonth) * winner.burnPct
		}
		setup.Assignment = append(setup.Assignment, assignment)
	}

	if len(setup.NoEligibleTasks) > 0 {
		setup.Feasible = false
		setup.NoEligible = true
		setup.MonthlyFit = false
		setup.Fit = FitNo
		setup.FitScope = FitScopeNoEligible
		if !payg {
			applyMeteredFit(plan, &setup, in.Workload.Peaks, offeringsByID)
			// A setup with no eligible task has no meaningful bottleneck.
			setup.Bottleneck = nil
		}
		return setup, nil
	}

	setup.Feasible = true
	if payg {
		// PAYG has no meter: feasible PAYG is fit=yes with no limits to check.
		setup.MonthlyFit = true
		setup.Fit = FitYes
		setup.FitScope = FitScopeNoLimits
		setup.WindowFit = nil
		return setup, nil
	}

	setup.ActualCostUSD = plan.PriceUSDMonth
	setup.MonthlyFit = setup.MonthlyBurnPct <= 100+compareEpsilon
	applyMeteredFit(plan, &setup, in.Workload.Peaks, offeringsByID)

	failed := !setup.MonthlyFit
	for _, check := range setup.LimitChecks {
		if check.Checked && !check.Passed {
			failed = true
			break
		}
	}
	switch {
	case failed:
		setup.Fit = FitNo
		setup.FitScope = FitScopeBlocked
	case in.Workload.Peaks != nil:
		setup.Fit = FitYes
		setup.FitScope = FitScopeAllCheckedLimits
	default:
		setup.Fit = FitUnknown
		setup.FitScope = FitScopeMonthlyOnly
	}
	return setup, nil
}

func selectCandidate(
	plan *catalog.Plan,
	payg bool,
	task catalog.Task,
	in Input,
	modelsByID map[string]*catalog.Model,
	floorIndex map[string]int,
	multipliers map[string]float64,
	addWarning func(string),
) (*candidate, bool, error) {
	var best *candidate
	for i := range in.Offerings.Offerings {
		offering := &in.Offerings.Offerings[i]
		if offering.Plan != plan.ID {
			continue
		}
		if offering.Promo || offering.TrainOnData {
			continue
		}
		if !payg && offering.AllowanceUSD == nil {
			// Unmetered offering on a metered plan cannot enter burn ranking.
			continue
		}
		model, ok := modelsByID[offering.Model]
		if !ok {
			return nil, false, fmt.Errorf("offering %q: unknown model %q", offering.ID, offering.Model)
		}
		score, bandID, bandIdx, eligible := baseEligibility(model.ID, task, in.Quality, floorIndex)
		if !eligible {
			continue
		}
		listCost, warnings := listCostWithMultiplier(*offering, task, multipliers[offering.ID])
		for _, warning := range warnings {
			addWarning(warning)
		}

		cand := &candidate{
			offering:     offering,
			model:        model,
			qualityBand:  bandID,
			qualityScore: score,
			bandIndex:    bandIdx,
			listCost:     listCost,
		}
		if !payg {
			allowance := *offering.AllowanceUSD
			cand.burnFraction = listCost / allowance
			cand.burnPct = 100 * cand.burnFraction
		}

		if best == nil || betterCandidate(cand, best, payg) {
			best = cand
		}
	}
	return best, best != nil, nil
}

// baseEligibility applies only the T03 quality gate: consume the selected
// evidence record for the model, require match=exact, and require the score's
// band to be at least the task's quality floor. Multi-evidence selection,
// harness annotations, unrated warnings, and sensitivity belong to T08.
func baseEligibility(
	modelID string,
	task catalog.Task,
	quality *catalog.Quality,
	floorIndex map[string]int,
) (score float64, bandID string, bandIdx int, eligible bool) {
	records := quality.Evidence[modelID]
	var selected *catalog.Evidence
	for i := range records {
		if records[i].Selected {
			selected = &records[i]
			break
		}
	}
	if selected == nil || selected.Match != "exact" {
		return 0, "", 0, false
	}
	bandIdx = -1
	for i, band := range quality.Bands {
		if selected.Score >= band.Min {
			bandID = band.ID
			bandIdx = i
			break
		}
	}
	if bandIdx == -1 {
		return 0, "", 0, false
	}
	floor := floorIndex[task.QualityFloor]
	if bandIdx > floor {
		return selected.Score, bandID, bandIdx, false
	}
	return selected.Score, bandID, bandIdx, true
}

func betterCandidate(a, b *candidate, payg bool) bool {
	if payg {
		if !floatEqual(a.listCost, b.listCost) {
			return a.listCost < b.listCost
		}
		if a.model.Name != b.model.Name {
			return a.model.Name < b.model.Name
		}
		return a.offering.ID < b.offering.ID
	}

	if !floatEqual(a.burnFraction, b.burnFraction) {
		return a.burnFraction < b.burnFraction
	}
	if a.bandIndex != b.bandIndex {
		// Bands are ordered from highest to lowest.
		return a.bandIndex < b.bandIndex
	}
	if !floatEqual(a.listCost, b.listCost) {
		return a.listCost < b.listCost
	}
	aLen := utf8.RuneCountInString(a.model.Name)
	bLen := utf8.RuneCountInString(b.model.Name)
	if aLen != bLen {
		return aLen < bLen
	}
	return a.offering.ID < b.offering.ID
}

func computeVerdict(setups []Setup, baseWarnings []string) Verdict {
	verdict := Verdict{Warnings: append([]string{}, baseWarnings...)}

	var bestFit, bestUnknown *Setup
	for i := range setups {
		s := &setups[i]
		if !s.Feasible || !s.Metered {
			continue
		}
		switch s.Fit {
		case FitYes:
			if bestFit == nil || betterSubscription(s, bestFit) {
				bestFit = s
			}
		case FitUnknown:
			if bestUnknown == nil || betterSubscription(s, bestUnknown) {
				bestUnknown = s
			}
		}
	}

	chosen := bestFit
	if chosen == nil && bestUnknown != nil {
		chosen = bestUnknown
		verdict.Warnings = append(verdict.Warnings, fmt.Sprintf(
			"no fit=yes subscription; recommending fit=unknown subscription %q", bestUnknown.PlanID))
	}
	if chosen != nil {
		id := chosen.PlanID
		cost := chosen.ActualCostUSD
		verdict.RecommendedSubscription = &id
		verdict.RecommendedSubscriptionCostUSD = &cost
	}

	var bestOverall *Setup
	for i := range setups {
		s := &setups[i]
		if !s.Feasible || s.Fit != FitYes {
			continue
		}
		if bestOverall == nil || betterOverall(s, bestOverall) {
			bestOverall = s
		}
	}
	if bestOverall != nil {
		id := bestOverall.PlanID
		cost := bestOverall.ActualCostUSD
		verdict.CheapestOverall = &id
		verdict.CheapestOverallCostUSD = &cost
	}
	return verdict
}

func betterSubscription(a, b *Setup) bool {
	if !floatEqual(a.ActualCostUSD, b.ActualCostUSD) {
		return a.ActualCostUSD < b.ActualCostUSD
	}
	if !floatEqual(a.MonthlyBurnPct, b.MonthlyBurnPct) {
		return a.MonthlyBurnPct < b.MonthlyBurnPct
	}
	return a.PlanID < b.PlanID
}

func betterOverall(a, b *Setup) bool {
	if !floatEqual(a.ActualCostUSD, b.ActualCostUSD) {
		return a.ActualCostUSD < b.ActualCostUSD
	}
	// Tie: subscription wins over PAYG, then plan id ascending.
	if a.Metered != b.Metered {
		return a.Metered
	}
	return a.PlanID < b.PlanID
}

func floatEqual(a, b float64) bool {
	scale := math.Max(1, math.Max(math.Abs(a), math.Abs(b)))
	return math.Abs(a-b) <= compareEpsilon*scale
}
