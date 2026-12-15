package domain

import (
	"strings"
	"testing"

	"quotasim/internal/catalog"
)

func floatPtr(v float64) *float64 {
	return &v
}

func defaultBands() []catalog.Band {
	return []catalog.Band{
		{ID: "frontier", Min: 55},
		{ID: "strong", Min: 45},
		{ID: "standard", Min: 30},
		{ID: "basic", Min: 0},
	}
}

func selectedEvidence(score float64, match string) []catalog.Evidence {
	return []catalog.Evidence{{
		Score:    score,
		Match:    match,
		Selected: true,
	}}
}

func meteredPlan(price float64) catalog.Plan {
	return catalog.Plan{
		ID:            "p",
		Name:          "Plan P",
		PriceUSDMonth: price,
		Meter: &catalog.Meter{Limits: []catalog.Limit{
			{Span: "30d", LimitPct: 100},
		}},
		Overage: "block",
	}
}

func baseOffering(id, modelID, planID string, input, output float64, allowance *float64) catalog.Offering {
	return catalog.Offering{
		ID:    id,
		Model: modelID,
		Plan:  planID,
		PriceSchedule: catalog.PriceSchedule{
			Base: catalog.TokenPrices{
				Input:     input,
				CacheRead: floatPtr(input),
				Output:    output,
			},
		},
		AllowanceUSD: allowance,
	}
}

func buildInput(
	plans []catalog.Plan,
	models []catalog.Model,
	offerings []catalog.Offering,
	evidence map[string][]catalog.Evidence,
	workload catalog.Workload,
) Input {
	return Input{
		Plans:     &catalog.Plans{Plans: plans},
		Models:    &catalog.Models{Models: models},
		Offerings: &catalog.Offerings{Offerings: offerings},
		Quality: &catalog.Quality{
			Bands:    defaultBands(),
			Evidence: evidence,
		},
		Workload: &workload,
	}
}

func singleTaskWorkload(task catalog.Task) catalog.Workload {
	return catalog.Workload{
		Version: 1,
		TimeProfile: catalog.TimeProfile{
			Timezone: "Etc/GMT+7",
			ActiveHours: []catalog.ActiveHours{
				{Days: []string{"mon"}, Start: "09:00", End: "18:00"},
			},
		},
		Tasks:   []catalog.Task{task},
		Quality: catalog.WorkloadQuality{Benchmark: "aa-coding-agent@2.1", AcceptSources: []string{"independent"}},
	}
}

func TestListCostUnitsAndNullCacheRead(t *testing.T) {
	task := catalog.Task{
		Name:         "unit",
		InputTokens:  1_000_000,
		OutputTokens: 1_000_000,
		CacheHitRate: 0,
	}
	offering := catalog.Offering{
		ID: "x",
		PriceSchedule: catalog.PriceSchedule{
			Base: catalog.TokenPrices{
				Input:     2,
				CacheRead: floatPtr(3),
				Output:    4,
			},
		},
	}
	profile := singleTaskWorkload(task).TimeProfile
	referenceMonday := ReferenceWeekMonday()
	cost, warnings, err := ListCost(offering, task, profile, referenceMonday)
	if err != nil {
		t.Fatalf("ListCost: %v", err)
	}
	assertNear(t, "list cost", cost, 6, 1e-12)
	if len(warnings) != 0 {
		t.Errorf("warnings = %v, want none", warnings)
	}

	nullCacheOffering := catalog.Offering{
		ID: "null-cache",
		PriceSchedule: catalog.PriceSchedule{
			Base: catalog.TokenPrices{
				Input:     1,
				CacheRead: nil,
				Output:    5,
			},
		},
	}
	cacheTask := catalog.Task{
		Name:         "cached",
		InputTokens:  1_000_000,
		OutputTokens: 0,
		CacheHitRate: 0.5,
	}
	cost, warnings, err = ListCost(nullCacheOffering, cacheTask, profile, referenceMonday)
	if err != nil {
		t.Fatalf("ListCost(null cache): %v", err)
	}
	assertNear(t, "null cache_read falls back to input price", cost, 1.0, 1e-12)
	if len(warnings) != 1 || !strings.Contains(warnings[0], "cache_read") {
		t.Errorf("warnings = %v, want one cache_read warning", warnings)
	}
}

func TestSubscriptionTieBreaks(t *testing.T) {
	task := catalog.Task{
		Name:         "t",
		PerMonth:     1,
		InputTokens:  1_000_000,
		OutputTokens: 0,
		CacheHitRate: 0,
		QualityFloor: "standard",
	}
	workload := singleTaskWorkload(task)
	plan := meteredPlan(10)

	t.Run("higher quality band", func(t *testing.T) {
		models := []catalog.Model{
			{ID: "m-standard", Name: "Alpha"},
			{ID: "m-frontier", Name: "Zed"},
		}
		offerings := []catalog.Offering{
			baseOffering("p/m-standard", "m-standard", "p", 1, 0, floatPtr(100)),
			baseOffering("p/m-frontier", "m-frontier", "p", 1, 0, floatPtr(100)),
		}
		evidence := map[string][]catalog.Evidence{
			"m-standard": selectedEvidence(40, "exact"),
			"m-frontier": selectedEvidence(55, "exact"),
		}
		result, err := Compute(buildInput([]catalog.Plan{plan}, models, offerings, evidence, workload))
		if err != nil {
			t.Fatalf("Compute: %v", err)
		}
		got := result.Setups[0].Assignment[0].ModelID
		if got != "m-frontier" {
			t.Errorf("selected model = %q, want m-frontier (higher quality band)", got)
		}
	})

	t.Run("lower list cost", func(t *testing.T) {
		models := []catalog.Model{
			{ID: "m-cheap-sticker", Name: "Z"},
			{ID: "m-expensive-sticker", Name: "Alpha"},
		}
		offerings := []catalog.Offering{
			baseOffering("p/m-cheap-sticker", "m-cheap-sticker", "p", 2, 0, floatPtr(200)),
			baseOffering("p/m-expensive-sticker", "m-expensive-sticker", "p", 1, 0, floatPtr(100)),
		}
		evidence := map[string][]catalog.Evidence{
			"m-cheap-sticker":     selectedEvidence(40, "exact"),
			"m-expensive-sticker": selectedEvidence(40, "exact"),
		}
		result, err := Compute(buildInput([]catalog.Plan{plan}, models, offerings, evidence, workload))
		if err != nil {
			t.Fatalf("Compute: %v", err)
		}
		got := result.Setups[0].Assignment[0].ModelID
		if got != "m-expensive-sticker" {
			t.Errorf("selected model = %q, want m-expensive-sticker (lower list cost)", got)
		}
	})

	t.Run("shorter model name", func(t *testing.T) {
		models := []catalog.Model{
			{ID: "m-long", Name: "Long Model"},
			{ID: "m-short", Name: "Zed"},
		}
		offerings := []catalog.Offering{
			baseOffering("p/m-long", "m-long", "p", 1, 0, floatPtr(100)),
			baseOffering("p/m-short", "m-short", "p", 1, 0, floatPtr(100)),
		}
		evidence := map[string][]catalog.Evidence{
			"m-long":  selectedEvidence(40, "exact"),
			"m-short": selectedEvidence(40, "exact"),
		}
		result, err := Compute(buildInput([]catalog.Plan{plan}, models, offerings, evidence, workload))
		if err != nil {
			t.Fatalf("Compute: %v", err)
		}
		got := result.Setups[0].Assignment[0].ModelID
		if got != "m-short" {
			t.Errorf("selected model = %q, want m-short (shorter model name)", got)
		}
	})

	t.Run("offering id ascending", func(t *testing.T) {
		models := []catalog.Model{
			{ID: "m-z", Name: "Same"},
			{ID: "m-a", Name: "Same"},
		}
		offerings := []catalog.Offering{
			baseOffering("p/z", "m-z", "p", 1, 0, floatPtr(100)),
			baseOffering("p/a", "m-a", "p", 1, 0, floatPtr(100)),
		}
		evidence := map[string][]catalog.Evidence{
			"m-z": selectedEvidence(40, "exact"),
			"m-a": selectedEvidence(40, "exact"),
		}
		result, err := Compute(buildInput([]catalog.Plan{plan}, models, offerings, evidence, workload))
		if err != nil {
			t.Fatalf("Compute: %v", err)
		}
		got := result.Setups[0].Assignment[0].OfferingID
		if got != "p/a" {
			t.Errorf("selected offering = %q, want p/a (offering id ascending)", got)
		}
	})
}

func TestPaygSelectionAndNoEligible(t *testing.T) {
	task := catalog.Task{
		Name:         "daily",
		PerMonth:     10,
		InputTokens:  1_000_000,
		OutputTokens: 0,
		CacheHitRate: 0,
		QualityFloor: "standard",
	}
	paygPlan := catalog.Plan{ID: "payg", Name: "PAYG", PriceUSDMonth: 0, Meter: nil, Overage: "payg"}
	workload := singleTaskWorkload(task)

	t.Run("tie by model name", func(t *testing.T) {
		models := []catalog.Model{
			{ID: "m-z", Name: "Zeta"},
			{ID: "m-a", Name: "Alpha"},
		}
		offerings := []catalog.Offering{
			baseOffering("payg/z", "m-z", "payg", 1, 0, nil),
			baseOffering("payg/a", "m-a", "payg", 1, 0, nil),
		}
		evidence := map[string][]catalog.Evidence{
			"m-z": selectedEvidence(40, "exact"),
			"m-a": selectedEvidence(40, "exact"),
		}
		result, err := Compute(buildInput([]catalog.Plan{paygPlan}, models, offerings, evidence, workload))
		if err != nil {
			t.Fatalf("Compute: %v", err)
		}
		got := result.Setups[0].Assignment[0].ModelID
		if got != "m-a" {
			t.Errorf("selected model = %q, want m-a (model name ascending)", got)
		}
	})

	t.Run("lowest list cost", func(t *testing.T) {
		models := []catalog.Model{
			{ID: "m-expensive", Name: "A"},
			{ID: "m-cheap", Name: "Z"},
		}
		offerings := []catalog.Offering{
			baseOffering("payg/expensive", "m-expensive", "payg", 2, 0, nil),
			baseOffering("payg/cheap", "m-cheap", "payg", 1, 0, nil),
		}
		evidence := map[string][]catalog.Evidence{
			"m-expensive": selectedEvidence(40, "exact"),
			"m-cheap":     selectedEvidence(40, "exact"),
		}
		result, err := Compute(buildInput([]catalog.Plan{paygPlan}, models, offerings, evidence, workload))
		if err != nil {
			t.Fatalf("Compute: %v", err)
		}
		got := result.Setups[0].Assignment[0].ModelID
		if got != "m-cheap" {
			t.Errorf("selected model = %q, want m-cheap (lowest list cost)", got)
		}
	})

	t.Run("no eligible console offering", func(t *testing.T) {
		models := []catalog.Model{{ID: "m-standard", Name: "Standard"}}
		offerings := []catalog.Offering{
			baseOffering("payg/standard", "m-standard", "payg", 1, 0, nil),
		}
		evidence := map[string][]catalog.Evidence{
			"m-standard": selectedEvidence(40, "exact"),
		}
		hardWorkload := singleTaskWorkload(catalog.Task{
			Name:         "hard",
			PerMonth:     1,
			InputTokens:  1_000_000,
			OutputTokens: 0,
			CacheHitRate: 0,
			QualityFloor: "strong",
		})
		result, err := Compute(buildInput([]catalog.Plan{paygPlan}, models, offerings, evidence, hardWorkload))
		if err != nil {
			t.Fatalf("Compute: %v", err)
		}
		setup := result.Setups[0]
		if setup.Feasible || !setup.NoEligible {
			t.Errorf("PAYG setup feasible=%v noEligible=%v, want false/true", setup.Feasible, setup.NoEligible)
		}
		if result.Verdict.RecommendedSubscription != nil {
			t.Errorf("recommended_subscription = %v, want nil", *result.Verdict.RecommendedSubscription)
		}
		if result.Verdict.CheapestOverall != nil {
			t.Errorf("cheapest_overall = %v, want nil", *result.Verdict.CheapestOverall)
		}
	})
}

func TestBasicQualityEligibilityAndFilters(t *testing.T) {
	task := catalog.Task{
		Name:         "hard",
		PerMonth:     1,
		InputTokens:  1_000_000,
		OutputTokens: 0,
		CacheHitRate: 0,
		QualityFloor: "strong",
	}
	workload := singleTaskWorkload(task)
	plan := meteredPlan(10)

	t.Run("only selected evidence is consumed", func(t *testing.T) {
		models := []catalog.Model{{ID: "m", Name: "M"}}
		offerings := []catalog.Offering{baseOffering("p/m", "m", "p", 1, 0, floatPtr(100))}
		evidence := map[string][]catalog.Evidence{
			"m": {
				{Score: 60, Match: "exact", Selected: false},
				{Score: 36.8, Match: "exact", Selected: true},
			},
		}
		result, err := Compute(buildInput([]catalog.Plan{plan}, models, offerings, evidence, workload))
		if err != nil {
			t.Fatalf("Compute: %v", err)
		}
		if !result.Setups[0].NoEligible {
			t.Errorf("setup noEligible = false, want true (selected score below floor; must not take max)")
		}
	})

	t.Run("match must be exact", func(t *testing.T) {
		models := []catalog.Model{{ID: "m", Name: "M"}}
		offerings := []catalog.Offering{baseOffering("p/m", "m", "p", 1, 0, floatPtr(100))}
		evidence := map[string][]catalog.Evidence{
			"m": selectedEvidence(60, "unknown"),
		}
		result, err := Compute(buildInput([]catalog.Plan{plan}, models, offerings, evidence, workload))
		if err != nil {
			t.Fatalf("Compute: %v", err)
		}
		if !result.Setups[0].NoEligible {
			t.Errorf("setup noEligible = false, want true (match unknown is ineligible)")
		}
	})

	t.Run("promo train_on_data and unmetered excluded", func(t *testing.T) {
		models := []catalog.Model{
			{ID: "m-promo", Name: "A Promo"},
			{ID: "m-train", Name: "A Train"},
			{ID: "m-unmetered", Name: "A Unmetered"},
			{ID: "m-normal", Name: "Z Normal"},
		}
		promo := baseOffering("p/promo", "m-promo", "p", 0.1, 0, floatPtr(100))
		promo.Promo = true
		train := baseOffering("p/train", "m-train", "p", 0.1, 0, floatPtr(100))
		train.TrainOnData = true
		unmetered := baseOffering("p/unmetered", "m-unmetered", "p", 0.1, 0, nil)
		normal := baseOffering("p/normal", "m-normal", "p", 10, 0, floatPtr(100))
		offerings := []catalog.Offering{promo, train, unmetered, normal}
		evidence := map[string][]catalog.Evidence{
			"m-promo":     selectedEvidence(60, "exact"),
			"m-train":     selectedEvidence(60, "exact"),
			"m-unmetered": selectedEvidence(60, "exact"),
			"m-normal":    selectedEvidence(60, "exact"),
		}
		result, err := Compute(buildInput([]catalog.Plan{plan}, models, offerings, evidence, workload))
		if err != nil {
			t.Fatalf("Compute: %v", err)
		}
		got := result.Setups[0].Assignment[0].ModelID
		if got != "m-normal" {
			t.Errorf("selected model = %q, want m-normal (filtered offerings excluded)", got)
		}
	})
}

func TestVerdictRules(t *testing.T) {
	task := catalog.Task{
		Name:         "t",
		PerMonth:     1,
		InputTokens:  1_000_000,
		OutputTokens: 0,
		CacheHitRate: 0,
		QualityFloor: "standard",
	}
	workload := singleTaskWorkload(task)
	workload.Peaks = &catalog.Peaks{
		FiveHours: map[string]int{"t": 1},
		Week:      map[string]int{"t": 1},
	}
	models := []catalog.Model{{ID: "m", Name: "M"}}
	evidence := map[string][]catalog.Evidence{"m": selectedEvidence(40, "exact")}

	t.Run("subscription tie prefers lower total burn before plan id", func(t *testing.T) {
		planA := meteredPlan(10)
		planA.ID = "a-plan"
		planB := meteredPlan(10)
		planB.ID = "b-plan"
		offerings := []catalog.Offering{
			baseOffering("a-plan/m", "m", "a-plan", 1, 0, floatPtr(50)),
			baseOffering("b-plan/m", "m", "b-plan", 1, 0, floatPtr(100)),
		}
		result, err := Compute(buildInput(
			[]catalog.Plan{planA, planB}, models, offerings, evidence, workload))
		if err != nil {
			t.Fatalf("Compute: %v", err)
		}
		if result.Verdict.RecommendedSubscription == nil ||
			*result.Verdict.RecommendedSubscription != "b-plan" {
			t.Errorf("recommended_subscription = %v, want b-plan (lower total burn)",
				result.Verdict.RecommendedSubscription)
		}
	})

	t.Run("subscription tie falls back to plan id ascending", func(t *testing.T) {
		planA := meteredPlan(10)
		planA.ID = "a-plan"
		planB := meteredPlan(10)
		planB.ID = "b-plan"
		offerings := []catalog.Offering{
			baseOffering("b-plan/m", "m", "b-plan", 1, 0, floatPtr(100)),
			baseOffering("a-plan/m", "m", "a-plan", 1, 0, floatPtr(100)),
		}
		result, err := Compute(buildInput(
			[]catalog.Plan{planB, planA}, models, offerings, evidence, workload))
		if err != nil {
			t.Fatalf("Compute: %v", err)
		}
		if result.Verdict.RecommendedSubscription == nil ||
			*result.Verdict.RecommendedSubscription != "a-plan" {
			t.Errorf("recommended_subscription = %v, want a-plan (plan id ascending)",
				result.Verdict.RecommendedSubscription)
		}
	})

	t.Run("monthly unfit subscription excluded and PAYG is cheapest overall", func(t *testing.T) {
		planSub := meteredPlan(10)
		planSub.ID = "sub"
		payg := catalog.Plan{ID: "payg", PriceUSDMonth: 0, Meter: nil, Overage: "payg"}
		heavyTask := task
		heavyTask.PerMonth = 100
		heavyWorkload := singleTaskWorkload(heavyTask)
		offerings := []catalog.Offering{
			baseOffering("sub/m", "m", "sub", 1, 0, floatPtr(10)),
			baseOffering("payg/m", "m", "payg", 1, 0, nil),
		}
		result, err := Compute(buildInput(
			[]catalog.Plan{planSub, payg}, models, offerings, evidence, heavyWorkload))
		if err != nil {
			t.Fatalf("Compute: %v", err)
		}
		if result.Setups[0].MonthlyFit {
			t.Error("subscription monthly fit = true, want false")
		}
		if result.Verdict.RecommendedSubscription != nil {
			t.Errorf("recommended_subscription = %v, want nil", *result.Verdict.RecommendedSubscription)
		}
		if result.Verdict.CheapestOverall == nil || *result.Verdict.CheapestOverall != "payg" {
			t.Errorf("cheapest_overall = %v, want payg", result.Verdict.CheapestOverall)
		}
	})

	t.Run("overall cost tie prefers subscription over PAYG", func(t *testing.T) {
		planSub := meteredPlan(10)
		planSub.ID = "z-sub"
		payg := catalog.Plan{ID: "a-payg", PriceUSDMonth: 0, Meter: nil, Overage: "payg"}
		offerings := []catalog.Offering{
			baseOffering("z-sub/m", "m", "z-sub", 10, 0, floatPtr(100)),
			baseOffering("a-payg/m", "m", "a-payg", 10, 0, nil),
		}
		result, err := Compute(buildInput(
			[]catalog.Plan{payg, planSub}, models, offerings, evidence, workload))
		if err != nil {
			t.Fatalf("Compute: %v", err)
		}
		assertNear(t, "PAYG actual", result.Setups[0].ActualCostUSD, 10, 1e-12)
		assertNear(t, "subscription actual", result.Setups[1].ActualCostUSD, 10, 1e-12)
		if result.Verdict.CheapestOverall == nil ||
			*result.Verdict.CheapestOverall != "z-sub" {
			t.Errorf("cheapest_overall = %v, want z-sub (subscription preferred on tie)",
				result.Verdict.CheapestOverall)
		}
	})
}

func TestComputePropagatesCacheReadWarning(t *testing.T) {
	task := catalog.Task{
		Name:         "t",
		PerMonth:     1,
		InputTokens:  1_000_000,
		OutputTokens: 0,
		CacheHitRate: 0.5,
		QualityFloor: "standard",
	}
	plan := meteredPlan(10)
	models := []catalog.Model{{ID: "m", Name: "M"}}
	offering := catalog.Offering{
		ID:    "p/m",
		Model: "m",
		Plan:  "p",
		PriceSchedule: catalog.PriceSchedule{
			Base: catalog.TokenPrices{Input: 1, CacheRead: nil, Output: 0},
		},
		AllowanceUSD: floatPtr(100),
	}
	evidence := map[string][]catalog.Evidence{"m": selectedEvidence(40, "exact")}
	result, err := Compute(buildInput(
		[]catalog.Plan{plan},
		models,
		[]catalog.Offering{offering},
		evidence,
		singleTaskWorkload(task),
	))
	if err != nil {
		t.Fatalf("Compute: %v", err)
	}
	if !hasWarning(result.Warnings, "cache_read") {
		t.Errorf("warnings = %v, want a cache_read warning", result.Warnings)
	}
	if !hasWarning(result.Warnings, "peaks not provided") {
		t.Errorf("warnings = %v, want a no-peaks warning", result.Warnings)
	}
	if !hasWarning(result.Verdict.Warnings, "cache_read") || !hasWarning(result.Verdict.Warnings, "peaks not provided") {
		t.Errorf("verdict warnings = %v, want cache_read and no-peaks warnings", result.Verdict.Warnings)
	}
	assertNear(t, "list cost with null cache_read", result.Setups[0].Assignment[0].ListCostUSD, 1, 1e-12)
}
