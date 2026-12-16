package domain

import (
	"reflect"
	"testing"

	"quotasim/internal/catalog"
)

func TestComputeWithOptionsZeroValueMatchesCompute(t *testing.T) {
	in := loadFixtureInput(t)
	base, err := Compute(in)
	if err != nil {
		t.Fatalf("Compute: %v", err)
	}
	withOpts, err := ComputeWithOptions(in, ComputeOptions{})
	if err != nil {
		t.Fatalf("ComputeWithOptions(zero): %v", err)
	}
	if !reflect.DeepEqual(base, withOpts) {
		t.Errorf("ComputeWithOptions(zero) differs from Compute")
	}
}

func TestComputeWithOptionsPlanIDsSubset(t *testing.T) {
	in := loadFixtureInput(t)

	t.Run("single subscription plan recomputes verdict", func(t *testing.T) {
		result, err := ComputeWithOptions(in, ComputeOptions{PlanIDs: []string{"opencode-go"}})
		if err != nil {
			t.Fatalf("ComputeWithOptions: %v", err)
		}
		if len(result.Setups) != 1 || result.Setups[0].PlanID != "opencode-go" {
			t.Fatalf("setups = %+v, want only opencode-go", result.Setups)
		}
		if len(result.Sensitivity) != len(in.Workload.Tasks) {
			t.Errorf("sensitivity entries = %d, want %d", len(result.Sensitivity), len(in.Workload.Tasks))
		}
		for _, sensitivity := range result.Sensitivity {
			if sensitivity.PlanID != "opencode-go" {
				t.Errorf("unexpected sensitivity plan %q", sensitivity.PlanID)
			}
		}
		if result.Verdict.RecommendedSubscription == nil ||
			*result.Verdict.RecommendedSubscription != "opencode-go" {
			t.Errorf("recommended = %v, want opencode-go", result.Verdict.RecommendedSubscription)
		}
		if result.Verdict.CheapestOverall == nil ||
			*result.Verdict.CheapestOverall != "opencode-go" {
			t.Errorf("cheapest overall = %v, want opencode-go", result.Verdict.CheapestOverall)
		}
	})

	t.Run("payg only recomputes verdict", func(t *testing.T) {
		result, err := ComputeWithOptions(in, ComputeOptions{PlanIDs: []string{"opencode-console"}})
		if err != nil {
			t.Fatalf("ComputeWithOptions: %v", err)
		}
		if len(result.Setups) != 1 || result.Setups[0].PlanID != "opencode-console" {
			t.Fatalf("setups = %+v, want only opencode-console", result.Setups)
		}
		if result.Verdict.RecommendedSubscription != nil {
			t.Errorf("recommended = %v, want nil for PAYG-only subset", *result.Verdict.RecommendedSubscription)
		}
		if result.Verdict.CheapestOverall == nil ||
			*result.Verdict.CheapestOverall != "opencode-console" {
			t.Errorf("cheapest overall = %v, want opencode-console", result.Verdict.CheapestOverall)
		}
	})

	t.Run("two plan subset keeps catalog order", func(t *testing.T) {
		result, err := ComputeWithOptions(in, ComputeOptions{
			PlanIDs: []string{"opencode-console", "opencode-go"},
		})
		if err != nil {
			t.Fatalf("ComputeWithOptions: %v", err)
		}
		if len(result.Setups) != 2 ||
			result.Setups[0].PlanID != "opencode-go" ||
			result.Setups[1].PlanID != "opencode-console" {
			t.Fatalf("setup plan ids = %+v", result.Setups)
		}
		if result.Verdict.RecommendedSubscription == nil ||
			*result.Verdict.RecommendedSubscription != "opencode-go" {
			t.Errorf("recommended = %v, want opencode-go", result.Verdict.RecommendedSubscription)
		}
		if result.Verdict.CheapestOverall == nil ||
			*result.Verdict.CheapestOverall != "opencode-console" {
			t.Errorf("cheapest overall = %v, want opencode-console", result.Verdict.CheapestOverall)
		}
	})
}

func TestComputeWithOptionsAllowUnratedFixture(t *testing.T) {
	in := loadFixtureInput(t)
	result, err := ComputeWithOptions(in, ComputeOptions{AllowUnrated: true})
	if err != nil {
		t.Fatalf("ComputeWithOptions: %v", err)
	}
	goSetup := setupByPlan(t, result, "opencode-go")
	daily := assignmentByTask(t, goSetup, "daily")
	if daily.ModelID != "deepseek-v4.1-flash" || daily.QualityBand != "standard" {
		t.Errorf("Go daily = %+v, want rated DeepSeek standard", daily)
	}
	hard := assignmentByTask(t, goSetup, "hard")
	if hard.ModelID != "minimax-m3" || hard.QualityBand != "unrated" || hard.QualityScore != 0 {
		t.Errorf("Go hard = %+v, want forced unrated MiniMax-M3 with score 0", hard)
	}
	if !hasWarning(result.Warnings, "--allow-unrated") {
		t.Errorf("result warnings = %v, want --allow-unrated warning", result.Warnings)
	}
	if !hasWarning(result.Verdict.Warnings, "--allow-unrated") {
		t.Errorf("verdict warnings = %v, want --allow-unrated warning", result.Verdict.Warnings)
	}
	if result.Verdict.RecommendedSubscription == nil ||
		*result.Verdict.RecommendedSubscription != "opencode-go" {
		t.Errorf("recommended = %v, want opencode-go", result.Verdict.RecommendedSubscription)
	}

	allRows := result.RankRowsAll("hard")
	for _, row := range allRows {
		if row.OfferingID == "opencode-go/minimax-m3" {
			if row.Status != StatusEligible || row.QualityBand != "unrated" || row.QualityScore != 0 {
				t.Errorf("forced unrated rank row = %+v, want eligible unrated score 0", row)
			}
		}
	}
	eligibleHard := result.RankRows("hard")
	foundMini := false
	for _, row := range eligibleHard {
		if row.PlanID == "opencode-go" && row.OfferingID == "opencode-go/minimax-m3" {
			foundMini = true
		}
	}
	if !foundMini {
		t.Errorf("RankRows(hard) = %+v, want forced unrated MiniMax-M3", eligibleHard)
	}
}

func TestAllowUnratedLosesTieBreakToScoredBand(t *testing.T) {
	task := catalog.Task{
		Name:         "daily",
		PerMonth:     1,
		InputTokens:  1_000_000,
		OutputTokens: 0,
		CacheHitRate: 0,
		QualityFloor: "standard",
	}
	plan := meteredPlan(10)
	rated := baseOffering("p/rated", "m-rated", "p", 1, 0, floatPtr(100))
	rated.Variant = "m-rated"
	unrated := baseOffering("p/unrated", "m-unrated", "p", 1, 0, floatPtr(100))
	unrated.Variant = "m-unrated"
	models := []catalog.Model{
		{ID: "m-rated", Name: "ZZZ Rated"},
		{ID: "m-unrated", Name: "A Unrated"},
	}
	evidence := map[string][]catalog.Evidence{
		"m-rated": {qualityEvidence("m-rated", "opencode", 40, "exact", true)},
	}
	result, err := ComputeWithOptions(
		buildInput([]catalog.Plan{plan}, models, []catalog.Offering{unrated, rated}, evidence, singleTaskWorkload(task)),
		ComputeOptions{AllowUnrated: true},
	)
	if err != nil {
		t.Fatalf("ComputeWithOptions: %v", err)
	}
	assignment := result.Setups[0].Assignment[0]
	if assignment.ModelID != "m-rated" || assignment.QualityBand != "standard" {
		t.Errorf("assignment = %+v, want rated model to win tie over shorter unrated name", assignment)
	}
	rows := result.RankRows("daily")
	if len(rows) != 2 {
		t.Fatalf("eligible rank rows = %d, want 2", len(rows))
	}
	for _, row := range rows {
		if row.ModelID == "m-unrated" && (row.QualityBand != "unrated" || row.QualityScore != 0) {
			t.Errorf("unrated row = %+v, want band unrated score 0", row)
		}
	}
}

func TestAllowUnratedStillExcludesPromoTrainingAndUnmetered(t *testing.T) {
	task := catalog.Task{
		Name:         "hard",
		PerMonth:     1,
		InputTokens:  1_000_000,
		OutputTokens: 1_000_000,
		CacheHitRate: 0,
		QualityFloor: "strong",
	}
	plan := meteredPlan(10)
	models := []catalog.Model{
		{ID: "m-promo", Name: "Promo"},
		{ID: "m-train", Name: "Train"},
		{ID: "m-unmetered", Name: "Unmetered"},
		{ID: "m-unrated", Name: "Unrated"},
	}
	promo := baseOffering("p/promo", "m-promo", "p", 0, 0, floatPtr(100))
	promo.Promo = true
	train := baseOffering("p/train", "m-train", "p", 0, 0, floatPtr(100))
	train.TrainOnData = true
	unmetered := baseOffering("p/unmetered", "m-unmetered", "p", 0, 0, nil)
	unrated := baseOffering("p/unrated", "m-unrated", "p", 1, 1, floatPtr(100))
	offerings := []catalog.Offering{promo, train, unmetered, unrated}
	evidence := map[string][]catalog.Evidence{
		"m-promo":     {qualityEvidence("m-promo", "opencode", 60, "exact", true)},
		"m-train":     {qualityEvidence("m-train", "opencode", 60, "exact", true)},
		"m-unmetered": {qualityEvidence("m-unmetered", "opencode", 60, "exact", true)},
	}
	result, err := ComputeWithOptions(
		buildInput([]catalog.Plan{plan}, models, offerings, evidence, singleTaskWorkload(task)),
		ComputeOptions{AllowUnrated: true},
	)
	if err != nil {
		t.Fatalf("ComputeWithOptions: %v", err)
	}
	setup := result.Setups[0]
	if len(setup.Assignment) != 1 || setup.Assignment[0].ModelID != "m-unrated" ||
		setup.Assignment[0].QualityBand != "unrated" || setup.Assignment[0].QualityScore != 0 {
		t.Fatalf("assignment = %+v, want only forced unrated m-unrated", setup.Assignment)
	}
	sensitivity := result.Sensitivity[0]
	wantReasons := map[string]string{
		"m-promo":     ReasonPromo,
		"m-train":     ReasonTraining,
		"m-unmetered": ReasonUnmetered,
	}
	for modelID, wantReason := range wantReasons {
		candidate := findExcluded(t, sensitivity, modelID)
		if candidate.Reason != wantReason {
			t.Errorf("model %q reason = %q, want %q", modelID, candidate.Reason, wantReason)
		}
		if candidate.BurnPct != 0 {
			t.Errorf("unmetered/promo model %q burn_pct = %v, want no burn ranking", modelID, candidate.BurnPct)
		}
	}
	if !hasWarning(result.Warnings, "--allow-unrated") {
		t.Errorf("warnings = %v, want --allow-unrated warning", result.Warnings)
	}
}

func TestAllowUnratedPaygNullAllowanceIsNotUnmetered(t *testing.T) {
	task := catalog.Task{
		Name:         "daily",
		PerMonth:     1,
		InputTokens:  1_000_000,
		OutputTokens: 0,
		CacheHitRate: 0,
		QualityFloor: "standard",
	}
	payg := catalog.Plan{ID: "payg", Name: "PAYG", PriceUSDMonth: 0, Meter: nil, Overage: "payg"}
	offering := baseOffering("payg/unrated", "m-unrated", "payg", 1, 0, nil)
	offering.Variant = "m-unrated"
	result, err := ComputeWithOptions(
		buildInput(
			[]catalog.Plan{payg},
			[]catalog.Model{{ID: "m-unrated", Name: "Unrated"}},
			[]catalog.Offering{offering},
			map[string][]catalog.Evidence{},
			singleTaskWorkload(task),
		),
		ComputeOptions{AllowUnrated: true},
	)
	if err != nil {
		t.Fatalf("ComputeWithOptions: %v", err)
	}
	setup := result.Setups[0]
	if !setup.Feasible || len(setup.Assignment) != 1 {
		t.Fatalf("PAYG setup = %+v, want feasible with forced unrated assignment", setup)
	}
	assignment := setup.Assignment[0]
	if assignment.ModelID != "m-unrated" || assignment.QualityBand != "unrated" ||
		assignment.QualityScore != 0 || assignment.ListCostUSD != 1 {
		t.Errorf("assignment = %+v, want forced unrated list cost 1", assignment)
	}
}
