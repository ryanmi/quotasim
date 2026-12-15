package domain

import (
	"fmt"
	"strings"
	"testing"

	"quotasim/internal/catalog"
)

func format3(value float64) string {
	return fmt.Sprintf("%.3f", value)
}

func hasWarning(warnings []string, substr string) bool {
	for _, warning := range warnings {
		if strings.Contains(warning, substr) {
			return true
		}
	}
	return false
}

func checkBySpan(t *testing.T, checks []LimitCheck, span string) LimitCheck {
	t.Helper()
	for _, check := range checks {
		if check.Span == span {
			return check
		}
	}
	t.Fatalf("limit check for span %q not found in %+v", span, checks)
	return LimitCheck{}
}

func capacityBySpan(t *testing.T, rows []TaskCapacity, task, span string) TaskCapacity {
	t.Helper()
	for _, row := range rows {
		if row.Task == task && row.Span == span {
			return row
		}
	}
	t.Fatalf("capacity for task %q span %q not found in %+v", task, span, rows)
	return TaskCapacity{}
}

func assertCapacity(t *testing.T, name string, row TaskCapacity, wantKind string, wantCount int64) {
	t.Helper()
	if row.Kind != wantKind {
		t.Fatalf("%s kind = %q, want %q", name, row.Kind, wantKind)
	}
	if wantKind != CapacityFinite {
		if row.Count != nil {
			t.Errorf("%s count = %d, want nil for kind %q", name, *row.Count, wantKind)
		}
		return
	}
	if row.Count == nil {
		t.Fatalf("%s count = nil, want %d", name, wantCount)
	}
	if *row.Count != wantCount {
		t.Errorf("%s count = %d, want %d", name, *row.Count, wantCount)
	}
}

func hardOnlyWorkload(t *testing.T, in Input, perMonth int, peaks *catalog.Peaks) *catalog.Workload {
	t.Helper()
	hard := fixtureTask(t, in, "hard")
	hard.PerMonth = perMonth
	workload := *in.Workload
	workload.Tasks = []catalog.Task{hard}
	workload.Peaks = peaks
	return &workload
}

func TestGoldenPeakWindowScenario(t *testing.T) {
	in := loadFixtureInput(t)
	in.Workload = hardOnlyWorkload(t, in, 100, &catalog.Peaks{
		FiveHours: map[string]int{"hard": 40},
		Week:      map[string]int{"hard": 40},
	})

	result, err := Compute(in)
	if err != nil {
		t.Fatalf("Compute: %v", err)
	}
	goSetup := setupByPlan(t, result, "opencode-go")

	assertNear(t, "Go monthly burn pct", goSetup.MonthlyBurnPct, 55.33333333333333, 1e-9)
	if got := format3(goSetup.MonthlyBurnPct); got != "55.333" {
		t.Errorf("Go monthly burn pct = %s, want 55.333", got)
	}
	if !goSetup.MonthlyFit {
		t.Error("Go monthly fit = false, want true")
	}
	if goSetup.Fit != FitNo {
		t.Errorf("Go fit = %q, want no", goSetup.Fit)
	}
	if goSetup.FitScope != FitScopeBlocked {
		t.Errorf("Go fit scope = %q, want blocked", goSetup.FitScope)
	}
	if goSetup.WindowFit == nil {
		t.Fatal("Go window fit = nil, want false")
	}
	if *goSetup.WindowFit {
		t.Error("Go window fit = true, want false (5h peak exceeds 20%)")
	}

	fiveHour := checkBySpan(t, goSetup.LimitChecks, "5h")
	if !fiveHour.Checked || fiveHour.Passed {
		t.Errorf("5h check checked=%v passed=%v, want true/false", fiveHour.Checked, fiveHour.Passed)
	}
	if fiveHour.LimitPct != 20 {
		t.Errorf("5h limit pct = %v, want 20", fiveHour.LimitPct)
	}
	assertNear(t, "5h peak burn pct", fiveHour.BurnPct, 22.133333333333333, 1e-9)
	if got := format3(fiveHour.BurnPct); got != "22.133" {
		t.Errorf("5h peak burn pct = %s, want 22.133", got)
	}
	// Full precision: 22.133333... / 20 = 1.106666..., while the ticket's
	// 1.10665 is the 22.133-rounded display value divided by 20.
	assertNear(t, "5h bottleneck ratio (full precision)",
		fiveHour.Ratio, 1.1066666666666667, 1e-12)
	assertNear(t, "5h bottleneck ratio (golden literal)",
		fiveHour.Ratio, 1.10665, 1e-4)

	week := checkBySpan(t, goSetup.LimitChecks, "7d")
	if !week.Checked || !week.Passed {
		t.Errorf("7d check checked=%v passed=%v, want true/true", week.Checked, week.Passed)
	}
	if week.LimitPct != 50 {
		t.Errorf("7d limit pct = %v, want 50", week.LimitPct)
	}
	assertNear(t, "7d peak burn pct", week.BurnPct, 22.133333333333333, 1e-9)

	month := checkBySpan(t, goSetup.LimitChecks, "30d")
	if !month.Checked || !month.Passed {
		t.Errorf("30d check checked=%v passed=%v, want true/true", month.Checked, month.Passed)
	}
	if month.LimitPct != 100 {
		t.Errorf("30d limit pct = %v, want 100", month.LimitPct)
	}

	if goSetup.Bottleneck == nil {
		t.Fatal("Go bottleneck = nil, want 5h")
	}
	if goSetup.Bottleneck.Window != "5h" {
		t.Errorf("Go bottleneck window = %q, want 5h", goSetup.Bottleneck.Window)
	}
	if goSetup.Bottleneck.LimitPct != 20 {
		t.Errorf("Go bottleneck limit pct = %v, want 20", goSetup.Bottleneck.LimitPct)
	}
	assertNear(t, "Go bottleneck burn pct", goSetup.Bottleneck.BurnPct, 22.133333333333333, 1e-9)
	assertNear(t, "Go bottleneck ratio", goSetup.Bottleneck.Ratio, 1.1066666666666667, 1e-12)

	if len(goSetup.WindowCapacity) != 3 {
		t.Fatalf("Go window capacity rows = %d, want 3", len(goSetup.WindowCapacity))
	}
	assertCapacity(t, "Kimi 5h capacity",
		capacityBySpan(t, goSetup.WindowCapacity, "hard", "5h"), CapacityFinite, 36)
	assertCapacity(t, "Kimi 7d capacity",
		capacityBySpan(t, goSetup.WindowCapacity, "hard", "7d"), CapacityFinite, 90)
	assertCapacity(t, "Kimi 30d capacity",
		capacityBySpan(t, goSetup.WindowCapacity, "hard", "30d"), CapacityFinite, 180)

	if !hasWarning(result.Warnings, "count-only, average-priced estimate") {
		t.Errorf("result warnings = %v, want count-only, average-priced estimate", result.Warnings)
	}
	if !hasWarning(result.Verdict.Warnings, "count-only, average-priced estimate") {
		t.Errorf("verdict warnings = %v, want count-only, average-priced estimate", result.Verdict.Warnings)
	}

	// Go is blocked; Go Plus passes all checked limits and is the fitting
	// subscription; Console PAYG is still the cheapest point estimate.
	if result.Verdict.RecommendedSubscription == nil ||
		*result.Verdict.RecommendedSubscription != "opencode-go-plus" {
		t.Errorf("recommended_subscription = %v, want opencode-go-plus",
			result.Verdict.RecommendedSubscription)
	}
	if result.Verdict.CheapestOverall == nil ||
		*result.Verdict.CheapestOverall != "opencode-console" {
		t.Errorf("cheapest_overall = %v, want opencode-console",
			result.Verdict.CheapestOverall)
	}
	if result.Verdict.CheapestOverallCostUSD == nil {
		t.Fatal("cheapest_overall_cost_usd = nil, want 33.2")
	}
	assertNear(t, "PAYG actual cost", *result.Verdict.CheapestOverallCostUSD, 33.2, 1e-9)
}

func TestGoldenPeakNoPeaksVariant(t *testing.T) {
	in := loadFixtureInput(t)
	in.Workload = hardOnlyWorkload(t, in, 100, nil)

	result, err := Compute(in)
	if err != nil {
		t.Fatalf("Compute: %v", err)
	}
	goSetup := setupByPlan(t, result, "opencode-go")

	assertNear(t, "Go monthly burn pct", goSetup.MonthlyBurnPct, 55.33333333333333, 1e-9)
	if !goSetup.MonthlyFit {
		t.Error("Go monthly fit = false, want true")
	}
	if goSetup.Fit != FitUnknown {
		t.Errorf("Go fit = %q, want unknown", goSetup.Fit)
	}
	if goSetup.FitScope != FitScopeMonthlyOnly {
		t.Errorf("Go fit scope = %q, want monthly_only", goSetup.FitScope)
	}
	if goSetup.WindowFit != nil {
		t.Errorf("Go window fit = %v, want nil without peaks", *goSetup.WindowFit)
	}

	if len(goSetup.LimitChecks) != 3 {
		t.Fatalf("Go limit checks = %d, want 3", len(goSetup.LimitChecks))
	}
	month := checkBySpan(t, goSetup.LimitChecks, "30d")
	if !month.Checked || !month.Passed {
		t.Errorf("30d check checked=%v passed=%v, want true/true", month.Checked, month.Passed)
	}
	for _, span := range []string{"5h", "7d"} {
		check := checkBySpan(t, goSetup.LimitChecks, span)
		if check.Checked {
			t.Errorf("%s check checked = true without peaks, want false", span)
		}
	}
	if goSetup.Bottleneck == nil || goSetup.Bottleneck.Window != "30d" {
		t.Fatalf("Go bottleneck = %+v, want 30d (monthly only)", goSetup.Bottleneck)
	}
	assertNear(t, "Go bottleneck ratio", goSetup.Bottleneck.Ratio, 55.33333333333333/100, 1e-12)

	assertCapacity(t, "Kimi 5h capacity",
		capacityBySpan(t, goSetup.WindowCapacity, "hard", "5h"), CapacityFinite, 36)
	assertCapacity(t, "Kimi 7d capacity",
		capacityBySpan(t, goSetup.WindowCapacity, "hard", "7d"), CapacityFinite, 90)
	assertCapacity(t, "Kimi 30d capacity",
		capacityBySpan(t, goSetup.WindowCapacity, "hard", "30d"), CapacityFinite, 180)

	for _, key := range []string{"peaks not provided", "fit=unknown (monthly only)"} {
		if !hasWarning(result.Warnings, key) {
			t.Errorf("result warnings = %v, want substring %q", result.Warnings, key)
		}
		if !hasWarning(result.Verdict.Warnings, key) {
			t.Errorf("verdict warnings = %v, want substring %q", result.Verdict.Warnings, key)
		}
	}
	if hasWarning(result.Warnings, "count-only, average-priced estimate") {
		t.Errorf("result warnings = %v, should not claim peak estimate without peaks", result.Warnings)
	}
	if !hasWarning(result.Verdict.Warnings, "no fit=yes subscription") {
		t.Errorf("verdict warnings = %v, want fit=unknown fallback warning", result.Verdict.Warnings)
	}

	// fit=unknown subscription fallback: Go ($10) beats Go Plus ($40) among
	// unknown subscriptions; cheapest_overall only considers fit=yes setups,
	// so it is the feasible Console PAYG baseline.
	if result.Verdict.RecommendedSubscription == nil ||
		*result.Verdict.RecommendedSubscription != "opencode-go" {
		t.Errorf("recommended_subscription = %v, want opencode-go (unknown fallback)",
			result.Verdict.RecommendedSubscription)
	}
	if result.Verdict.CheapestOverall == nil ||
		*result.Verdict.CheapestOverall != "opencode-console" {
		t.Errorf("cheapest_overall = %v, want opencode-console",
			result.Verdict.CheapestOverall)
	}
}

func TestCapacityKinds(t *testing.T) {
	allowance := 60.0
	limit := catalog.Limit{Span: "5h", LimitPct: 20}

	finite := taskCapacity("hard", limit, &allowance, 0.332)
	assertCapacity(t, "finite capacity", finite, CapacityFinite, 36)

	infinite := taskCapacity("hard", limit, &allowance, 0)
	assertCapacity(t, "infinite capacity", infinite, CapacityInfinite, 0)

	unmetered := taskCapacity("hard", limit, nil, 0)
	assertCapacity(t, "unmetered capacity", unmetered, CapacityUnmetered, 0)

	// Zero list cost with positive allowance on a metered plan yields
	// infinite capacity through Compute as well.
	task := catalog.Task{
		Name:         "t",
		PerMonth:     1,
		InputTokens:  1_000_000,
		OutputTokens: 0,
		CacheHitRate: 0,
		QualityFloor: "standard",
	}
	plan := catalog.Plan{
		ID:            "p",
		Name:          "Plan P",
		PriceUSDMonth: 10,
		Meter: &catalog.Meter{Limits: []catalog.Limit{
			{Span: "5h", LimitPct: 20},
			{Span: "7d", LimitPct: 50},
			{Span: "30d", LimitPct: 100},
		}},
		Overage: "block",
	}
	models := []catalog.Model{{ID: "m", Name: "M"}}
	offerings := []catalog.Offering{baseOffering("p/m", "m", "p", 0, 0, floatPtr(100))}
	evidence := map[string][]catalog.Evidence{"m": selectedEvidence(40, "exact")}
	result, err := Compute(buildInput(
		[]catalog.Plan{plan}, models, offerings, evidence, singleTaskWorkload(task)))
	if err != nil {
		t.Fatalf("Compute: %v", err)
	}
	setup := result.Setups[0]
	if len(setup.WindowCapacity) != 3 {
		t.Fatalf("capacity rows = %d, want 3", len(setup.WindowCapacity))
	}
	for _, span := range []string{"5h", "7d", "30d"} {
		assertCapacity(t, "zero-price "+span+" capacity",
			capacityBySpan(t, setup.WindowCapacity, "t", span), CapacityInfinite, 0)
	}
}

func TestFitScopesPaygAndNoEligible(t *testing.T) {
	t.Run("PAYG feasible has no limits", func(t *testing.T) {
		in := loadFixtureInput(t)
		result, err := Compute(in)
		if err != nil {
			t.Fatalf("Compute: %v", err)
		}
		payg := setupByPlan(t, result, "opencode-console")
		if !payg.Feasible || !payg.MonthlyFit {
			t.Errorf("PAYG feasible=%v monthlyFit=%v, want true/true", payg.Feasible, payg.MonthlyFit)
		}
		if payg.Fit != FitYes || payg.FitScope != FitScopeNoLimits {
			t.Errorf("PAYG fit=%q fitScope=%q, want yes/no_limits", payg.Fit, payg.FitScope)
		}
		if payg.WindowFit != nil {
			t.Errorf("PAYG window fit = %v, want nil", *payg.WindowFit)
		}
		if payg.Bottleneck != nil {
			t.Errorf("PAYG bottleneck = %+v, want nil", payg.Bottleneck)
		}
		if len(payg.LimitChecks) != 0 || len(payg.WindowCapacity) != 0 {
			t.Errorf("PAYG checks/capacity = %d/%d, want 0/0",
				len(payg.LimitChecks), len(payg.WindowCapacity))
		}
	})

	t.Run("no eligible task on metered and PAYG", func(t *testing.T) {
		task := catalog.Task{
			Name:         "hard",
			PerMonth:     1,
			InputTokens:  1_000_000,
			OutputTokens: 0,
			CacheHitRate: 0,
			QualityFloor: "strong",
		}
		workload := singleTaskWorkload(task)
		models := []catalog.Model{{ID: "m", Name: "M"}}
		evidence := map[string][]catalog.Evidence{"m": selectedEvidence(40, "exact")}
		metered := catalog.Plan{
			ID:            "sub",
			Name:          "Sub",
			PriceUSDMonth: 10,
			Meter: &catalog.Meter{Limits: []catalog.Limit{
				{Span: "5h", LimitPct: 20},
				{Span: "7d", LimitPct: 50},
				{Span: "30d", LimitPct: 100},
			}},
			Overage: "block",
		}
		payg := catalog.Plan{ID: "payg", Name: "PAYG", PriceUSDMonth: 0, Meter: nil, Overage: "payg"}
		offerings := []catalog.Offering{
			baseOffering("sub/m", "m", "sub", 1, 0, floatPtr(100)),
			baseOffering("payg/m", "m", "payg", 1, 0, nil),
		}
		result, err := Compute(buildInput(
			[]catalog.Plan{metered, payg}, models, offerings, evidence, workload))
		if err != nil {
			t.Fatalf("Compute: %v", err)
		}
		for _, setup := range result.Setups {
			if setup.Feasible || !setup.NoEligible {
				t.Errorf("%s feasible=%v noEligible=%v, want false/true",
					setup.PlanID, setup.Feasible, setup.NoEligible)
			}
			if setup.Fit != FitNo || setup.FitScope != FitScopeNoEligible {
				t.Errorf("%s fit=%q fitScope=%q, want no/no_eligible",
					setup.PlanID, setup.Fit, setup.FitScope)
			}
			if setup.Bottleneck != nil {
				t.Errorf("%s bottleneck = %+v, want nil", setup.PlanID, setup.Bottleneck)
			}
			if len(setup.WindowCapacity) != 0 {
				t.Errorf("%s capacity rows = %d, want 0", setup.PlanID, len(setup.WindowCapacity))
			}
		}
		if result.Verdict.RecommendedSubscription != nil || result.Verdict.CheapestOverall != nil {
			t.Errorf("verdict recommendations = %v/%v, want nil/nil",
				result.Verdict.RecommendedSubscription, result.Verdict.CheapestOverall)
		}
		// All plan meter limits are retained on the metered setup.
		if got := len(setupByPlan(t, result, "sub").LimitChecks); got != 3 {
			t.Errorf("metered no-eligible limit checks = %d, want 3", got)
		}
		if got := len(setupByPlan(t, result, "payg").LimitChecks); got != 0 {
			t.Errorf("PAYG no-eligible limit checks = %d, want 0", got)
		}
	})
}

func TestLimitChecksUsePlanLimits(t *testing.T) {
	task := catalog.Task{
		Name:         "t",
		PerMonth:     50,
		InputTokens:  1_000_000,
		OutputTokens: 0,
		CacheHitRate: 0,
		QualityFloor: "standard",
	}
	workload := singleTaskWorkload(task)
	workload.Peaks = &catalog.Peaks{
		FiveHours: map[string]int{"t": 21},
		Week:      map[string]int{"t": 40},
	}
	plan := catalog.Plan{
		ID:            "p",
		Name:          "Plan P",
		PriceUSDMonth: 10,
		Meter: &catalog.Meter{Limits: []catalog.Limit{
			{Span: "5h", LimitPct: 25},
			{Span: "7d", LimitPct: 60},
			{Span: "30d", LimitPct: 100},
		}},
		Overage: "block",
	}
	models := []catalog.Model{{ID: "m", Name: "M"}}
	offerings := []catalog.Offering{baseOffering("p/m", "m", "p", 1, 0, floatPtr(100))}
	evidence := map[string][]catalog.Evidence{"m": selectedEvidence(40, "exact")}
	result, err := Compute(buildInput(
		[]catalog.Plan{plan}, models, offerings, evidence, workload))
	if err != nil {
		t.Fatalf("Compute: %v", err)
	}
	setup := result.Setups[0]
	if setup.Fit != FitYes || setup.FitScope != FitScopeAllCheckedLimits {
		t.Errorf("fit=%q fitScope=%q, want yes/all_checked_limits", setup.Fit, setup.FitScope)
	}
	if setup.WindowFit == nil || !*setup.WindowFit {
		t.Errorf("window fit = %v, want true", setup.WindowFit)
	}
	wantLimits := map[string]float64{"5h": 25, "7d": 60, "30d": 100}
	for span, want := range wantLimits {
		check := checkBySpan(t, setup.LimitChecks, span)
		if !check.Checked {
			t.Errorf("%s check checked = false, want true", span)
		}
		if check.LimitPct != want {
			t.Errorf("%s limit pct = %v, want %v", span, check.LimitPct, want)
		}
	}
	if setup.Bottleneck == nil || setup.Bottleneck.Window != "5h" {
		t.Fatalf("bottleneck = %+v, want 5h", setup.Bottleneck)
	}
	assertNear(t, "bottleneck ratio", setup.Bottleneck.Ratio, 21.0/25.0, 1e-12)

	assertCapacity(t, "5h capacity",
		capacityBySpan(t, setup.WindowCapacity, "t", "5h"), CapacityFinite, 25)
	assertCapacity(t, "7d capacity",
		capacityBySpan(t, setup.WindowCapacity, "t", "7d"), CapacityFinite, 60)
	assertCapacity(t, "30d capacity",
		capacityBySpan(t, setup.WindowCapacity, "t", "30d"), CapacityFinite, 100)
}

func TestMixedTasksUseDeclaredPeaksAndPerTaskCapacity(t *testing.T) {
	in := loadFixtureInput(t)
	result, err := Compute(in)
	if err != nil {
		t.Fatalf("Compute: %v", err)
	}
	goSetup := setupByPlan(t, result, "opencode-go")
	if goSetup.Fit != FitYes || goSetup.FitScope != FitScopeAllCheckedLimits {
		t.Errorf("Go fit=%q fitScope=%q, want yes/all_checked_limits",
			goSetup.Fit, goSetup.FitScope)
	}
	if goSetup.WindowFit == nil || !*goSetup.WindowFit {
		t.Errorf("Go window fit = %v, want true", goSetup.WindowFit)
	}
	fiveHour := checkBySpan(t, goSetup.LimitChecks, "5h")
	wantFiveHour := 12*0.005484 + 2*(100*0.332/60)
	assertNear(t, "Go mixed 5h peak burn pct", fiveHour.BurnPct, wantFiveHour, 1e-9)
	week := checkBySpan(t, goSetup.LimitChecks, "7d")
	wantWeek := 90*0.005484 + 8*(100*0.332/60)
	assertNear(t, "Go mixed 7d peak burn pct", week.BurnPct, wantWeek, 1e-9)
	if goSetup.Bottleneck == nil || goSetup.Bottleneck.Window != "30d" {
		t.Fatalf("Go bottleneck = %+v, want 30d", goSetup.Bottleneck)
	}
	assertNear(t, "Go bottleneck ratio", goSetup.Bottleneck.Ratio, 15.478533333333333/100, 1e-12)

	// Two tasks x three spans, computed independently per task.
	if len(goSetup.WindowCapacity) != 6 {
		t.Fatalf("Go capacity rows = %d, want 6", len(goSetup.WindowCapacity))
	}
	assertCapacity(t, "daily 5h capacity",
		capacityBySpan(t, goSetup.WindowCapacity, "daily", "5h"), CapacityFinite, 3646)
	assertCapacity(t, "hard 5h capacity",
		capacityBySpan(t, goSetup.WindowCapacity, "hard", "5h"), CapacityFinite, 36)
	assertCapacity(t, "hard 7d capacity",
		capacityBySpan(t, goSetup.WindowCapacity, "hard", "7d"), CapacityFinite, 90)
	assertCapacity(t, "hard 30d capacity",
		capacityBySpan(t, goSetup.WindowCapacity, "hard", "30d"), CapacityFinite, 180)

	// Without peaks, the two tasks still get separate capacity rows and no
	// mixed peak ratio is invented.
	inNoPeaks := loadFixtureInput(t)
	inNoPeaks.Workload.Peaks = nil
	noPeaksResult, err := Compute(inNoPeaks)
	if err != nil {
		t.Fatalf("Compute(no peaks): %v", err)
	}
	noPeaksGo := setupByPlan(t, noPeaksResult, "opencode-go")
	if noPeaksGo.Fit != FitUnknown || noPeaksGo.FitScope != FitScopeMonthlyOnly {
		t.Errorf("Go fit=%q fitScope=%q, want unknown/monthly_only",
			noPeaksGo.Fit, noPeaksGo.FitScope)
	}
	if noPeaksGo.WindowFit != nil {
		t.Errorf("Go window fit = %v, want nil", *noPeaksGo.WindowFit)
	}
	if noPeaksGo.Bottleneck == nil || noPeaksGo.Bottleneck.Window != "30d" {
		t.Fatalf("Go bottleneck = %+v, want 30d", noPeaksGo.Bottleneck)
	}
	if len(noPeaksGo.WindowCapacity) != 6 {
		t.Fatalf("Go no-peaks capacity rows = %d, want 6", len(noPeaksGo.WindowCapacity))
	}
	assertCapacity(t, "daily no-peaks 5h capacity",
		capacityBySpan(t, noPeaksGo.WindowCapacity, "daily", "5h"), CapacityFinite, 3646)
	assertCapacity(t, "hard no-peaks 30d capacity",
		capacityBySpan(t, noPeaksGo.WindowCapacity, "hard", "30d"), CapacityFinite, 180)
}

func TestLoadWorkloadRejectsImpossiblePeaks(t *testing.T) {
	const base = `version: 1
time_profile:
  timezone: Etc/GMT+7
  active_hours:
    - { days: [mon], start: "09:00", end: "18:00" }
tasks:
  - name: hard
    per_month: 25
    input_tokens: 120000
    output_tokens: 20000
    cache_hit_rate: 0.5
    quality_floor: strong
quality:
  benchmark: aa-coding-agent@2.1
  accept_sources: [independent]
peaks:
  five_hours: { hard: 2 }
  week: { hard: 2 }
`
	if _, err := catalog.LoadWorkload([]byte(base)); err != nil {
		t.Fatalf("LoadWorkload(valid base): %v", err)
	}

	cases := []struct {
		name string
		from string
		to   string
	}{
		{name: "5h hard exceeds monthly hard", from: "hard: 2", to: "hard: 40"},
		{name: "negative peak count", from: "hard: 2", to: "hard: -1"},
		{name: "unknown peak task", from: "hard: 2", to: "unknown: 1"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mutated := strings.Replace(base, tc.from, tc.to, 1)
			if _, err := catalog.LoadWorkload([]byte(mutated)); err == nil {
				t.Fatal("LoadWorkload accepted invalid peaks scenario")
			}
		})
	}
}
