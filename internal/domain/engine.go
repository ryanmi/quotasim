// Package domain contains quotasim's cost, burn, assignment, and verdict
// calculations. It uses only the Go standard library and catalog data types.
package domain

import (
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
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

// ComputeOptions configures optional behavior for ComputeWithOptions. The zero
// value preserves the default Compute behavior and golden results.
type ComputeOptions struct {
	// AllowUnrated lets unrated offerings enter the eligible set for tasks.
	// Such assignments are marked QualityBand="unrated" and QualityScore=0 and
	// lose quality tie-breaks to every scored band. Promo, train_on_data, and
	// unmetered offerings remain excluded.
	AllowUnrated bool
	// PlanIDs, when non-empty, restricts evaluation to the listed plan ids and
	// recomputes the rule A verdict on that subset.
	PlanIDs []string
}

// Result is the monthly cost, burn, assignment, and verdict for all plans.
type Result struct {
	Setups      []Setup
	Verdict     Verdict
	Warnings    []string
	Sensitivity []Sensitivity

	rankRowsByTask map[string][]RankRow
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
	Task              string
	OfferingID        string
	ModelID           string
	ModelName         string
	QualityBand       string
	QualityScore      float64
	QualityHarness    string
	QualityVariant    string
	QualityMatch      string
	QualitySource     string
	QualitySourceURL  string
	QualityMeasuredAt string
	ListCostUSD       float64
	BurnFraction      float64
	BurnPct           float64
	EffectiveCostUSD  float64
	PerMonth          int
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

type candidateEval struct {
	offering      *catalog.Offering
	model         *catalog.Model
	quality       offeringQuality
	status        string
	reason        string
	listCost      float64
	burnFraction  float64
	burnPct       float64
	effectiveCost float64
}

// Compute calculates all setup rows, their burn/fit diagnostics, quality
// sensitivity, rank rows, and the rule A verdict. Metered plans evaluate the
// 30d monthly limit always and the 5h/7d window limits when workload.peaks is
// provided: fit is "yes" when every checked limit passes with peaks, "no"
// (blocked) when any checked limit fails, and "unknown" (monthly_only) when
// monthly passes without peaks. PAYG is fit=yes/no_limits when feasible; a task
// with no eligible offering yields fit=no/no_eligible and is excluded from
// recommendations.
func Compute(in Input) (*Result, error) {
	return ComputeWithOptions(in, ComputeOptions{})
}

// ComputeWithOptions is Compute with optional unrated-offering support and
// plan filtering. With the zero ComputeOptions it is identical to Compute.
func ComputeWithOptions(in Input, opts ComputeOptions) (*Result, error) {
	if in.Plans == nil || in.Models == nil || in.Offerings == nil || in.Quality == nil || in.Workload == nil {
		return nil, errors.New("domain: plans, models, offerings, quality, and workload are required")
	}

	var planFilter map[string]bool
	if len(opts.PlanIDs) > 0 {
		planFilter = make(map[string]bool, len(opts.PlanIDs))
		for _, id := range opts.PlanIDs {
			planFilter[id] = true
		}
	}
	planSelected := func(planID string) bool {
		return planFilter == nil || planFilter[planID]
	}

	modelsByID := make(map[string]*catalog.Model, len(in.Models.Models))
	for i := range in.Models.Models {
		m := &in.Models.Models[i]
		modelsByID[m.ID] = m
	}

	floorIndex := make(map[string]int, len(in.Quality.Bands))
	bandIDs := make([]string, 0, len(in.Quality.Bands))
	for i, band := range in.Quality.Bands {
		floorIndex[band.ID] = i
		bandIDs = append(bandIDs, band.ID)
	}
	sort.Strings(bandIDs)
	availableBands := strings.Join(bandIDs, ", ")
	for _, task := range in.Workload.Tasks {
		if _, ok := floorIndex[task.QualityFloor]; !ok {
			return nil, fmt.Errorf("task %q: unknown quality_floor %q; available bands: %s",
				task.Name, task.QualityFloor, availableBands)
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
		if !planSelected(offering.Plan) {
			continue
		}
		_, _, multiplier, err := projection.priceShares(offering.PriceSchedule.Windows)
		if err != nil {
			return nil, fmt.Errorf("offering %q: %w", offering.ID, err)
		}
		multipliers[offering.ID] = multiplier
	}

	result := &Result{Warnings: []string{}}
	result.rankRowsByTask = make(map[string][]RankRow, len(in.Workload.Tasks))
	for _, task := range in.Workload.Tasks {
		result.rankRowsByTask[task.Name] = []RankRow{}
	}
	result.Sensitivity = make([]Sensitivity, 0, len(in.Plans.Plans)*len(in.Workload.Tasks))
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
	if opts.AllowUnrated {
		addWarning("--allow-unrated: unrated offerings are allowed into assignments and marked unrated with score 0")
	}

	offeringsByID := make(map[string]*catalog.Offering, len(in.Offerings.Offerings))
	for i := range in.Offerings.Offerings {
		offering := &in.Offerings.Offerings[i]
		offeringsByID[offering.ID] = offering
	}

	qualityByOffering := make(map[string]offeringQuality, len(in.Offerings.Offerings))
	for i := range in.Offerings.Offerings {
		offering := &in.Offerings.Offerings[i]
		if !planSelected(offering.Plan) {
			continue
		}
		model, ok := modelsByID[offering.Model]
		if !ok {
			return nil, fmt.Errorf("offering %q: unknown model %q", offering.ID, offering.Model)
		}
		qualityByOffering[offering.ID] = evaluateOfferingQuality(offering, model.ID, in.Quality, addWarning)
	}

	bandCount := len(in.Quality.Bands)
	for i := range in.Plans.Plans {
		plan := &in.Plans.Plans[i]
		if !planSelected(plan.ID) {
			continue
		}
		setup, err := computeSetup(
			plan, in, modelsByID, offeringsByID, floorIndex, multipliers, qualityByOffering,
			opts, bandCount, addWarning, result)
		if err != nil {
			return nil, err
		}
		result.Setups = append(result.Setups, setup)
	}

	for _, task := range in.Workload.Tasks {
		sortRankRows(result.rankRowsByTask[task.Name])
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
	qualityByOffering map[string]offeringQuality,
	opts ComputeOptions,
	bandCount int,
	addWarning func(string),
	result *Result,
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
		evals, winner, err := evaluatePlanTask(
			plan, payg, task, in, modelsByID, floorIndex, multipliers, qualityByOffering,
			opts, bandCount, addWarning)
		if err != nil {
			return Setup{}, err
		}
		for _, ev := range evals {
			result.rankRowsByTask[task.Name] = append(
				result.rankRowsByTask[task.Name], rankRowFromEval(task.Name, plan.ID, ev))
		}
		result.Sensitivity = append(
			result.Sensitivity, buildSensitivity(task.Name, plan, payg, evals, winner))
		if winner == nil {
			setup.NoEligibleTasks = append(setup.NoEligibleTasks, task.Name)
			continue
		}

		assignment := TaskAssignment{
			Task:              task.Name,
			OfferingID:        winner.offering.ID,
			ModelID:           winner.model.ID,
			ModelName:         winner.model.Name,
			QualityBand:       winner.quality.bandID,
			QualityScore:      winner.quality.score,
			QualityHarness:    winner.quality.harness,
			QualityVariant:    winner.quality.variant,
			QualityMatch:      winner.quality.match,
			QualitySource:     winner.quality.source,
			QualitySourceURL:  winner.quality.sourceURL,
			QualityMeasuredAt: winner.quality.measuredAt,
			ListCostUSD:       winner.listCost,
			PerMonth:          task.PerMonth,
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

func evaluatePlanTask(
	plan *catalog.Plan,
	payg bool,
	task catalog.Task,
	in Input,
	modelsByID map[string]*catalog.Model,
	floorIndex map[string]int,
	multipliers map[string]float64,
	qualityByOffering map[string]offeringQuality,
	opts ComputeOptions,
	bandCount int,
	addWarning func(string),
) ([]candidateEval, *candidateEval, error) {
	floorIdx := floorIndex[task.QualityFloor]
	evals := make([]candidateEval, 0)
	bestIdx := -1
	for i := range in.Offerings.Offerings {
		offering := &in.Offerings.Offerings[i]
		if offering.Plan != plan.ID {
			continue
		}
		model, ok := modelsByID[offering.Model]
		if !ok {
			return nil, nil, fmt.Errorf("offering %q: unknown model %q", offering.ID, offering.Model)
		}
		quality := qualityByOffering[offering.ID]
		status, reason := classifyOffering(offering, payg, quality, floorIdx)
		if status == StatusUnrated && opts.AllowUnrated {
			status = StatusEligible
			reason = ""
			quality = forceUnratedQuality(quality, bandCount)
		}
		listCost, warnings := listCostWithMultiplier(*offering, task, multipliers[offering.ID])
		for _, warning := range warnings {
			addWarning(warning)
		}
		ev := candidateEval{
			offering: offering,
			model:    model,
			quality:  quality,
			status:   status,
			reason:   reason,
			listCost: listCost,
		}
		if payg {
			ev.effectiveCost = listCost
		} else if offering.AllowanceUSD != nil && *offering.AllowanceUSD > 0 {
			ev.burnFraction = listCost / *offering.AllowanceUSD
			ev.burnPct = 100 * ev.burnFraction
			ev.effectiveCost = plan.PriceUSDMonth * ev.burnFraction
		}
		evals = append(evals, ev)
		if ev.status == StatusEligible {
			idx := len(evals) - 1
			if bestIdx == -1 || betterCandidate(&evals[idx], &evals[bestIdx], payg) {
				bestIdx = idx
			}
		}
	}
	var best *candidateEval
	if bestIdx >= 0 {
		best = &evals[bestIdx]
	}
	return evals, best, nil
}

func betterCandidate(a, b *candidateEval, payg bool) bool {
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
	if a.quality.bandIdx != b.quality.bandIdx {
		// Bands are ordered from highest to lowest.
		return a.quality.bandIdx < b.quality.bandIdx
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
