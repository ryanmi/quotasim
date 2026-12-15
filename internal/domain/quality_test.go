package domain

import (
	"fmt"
	"math"
	"testing"

	"quotasim/internal/catalog"
)

func qualityEvidence(variant, harness string, score float64, match string, selected bool) catalog.Evidence {
	return catalog.Evidence{
		Variant:          variant,
		BenchmarkModelID: variant,
		Harness:          harness,
		Score:            score,
		Source:           "independent",
		SourceURL:        "https://example.test/quality",
		MeasuredAt:       "2026-12-12",
		Match:            match,
		Selected:         selected,
	}
}

func warningEquals(warnings []string, want string) bool {
	for _, warning := range warnings {
		if warning == want {
			return true
		}
	}
	return false
}

func findExcluded(t *testing.T, sensitivity Sensitivity, modelID string) ExcludedCandidate {
	t.Helper()
	for _, candidate := range sensitivity.Excluded {
		if candidate.ModelID == modelID {
			return candidate
		}
	}
	t.Fatalf("excluded candidate for model %q not found in %+v", modelID, sensitivity.Excluded)
	return ExcludedCandidate{}
}

func findSensitivity(t *testing.T, result *Result, planID, task string) Sensitivity {
	t.Helper()
	for _, sensitivity := range result.Sensitivity {
		if sensitivity.PlanID == planID && sensitivity.Task == task {
			return sensitivity
		}
	}
	t.Fatalf("sensitivity for plan %q task %q not found", planID, task)
	return Sensitivity{}
}

func findRankRow(t *testing.T, rows []RankRow, planID, offeringID string) RankRow {
	t.Helper()
	for _, row := range rows {
		if row.PlanID == planID && row.OfferingID == offeringID {
			return row
		}
	}
	t.Fatalf("rank row for plan %q offering %q not found in %+v", planID, offeringID, rows)
	return RankRow{}
}

func TestSelectedEvidencePriorityAndNoSilentMax(t *testing.T) {
	offering := &catalog.Offering{ID: "p/m", Variant: "model-x"}

	t.Run("variant exact match beats opencode harness", func(t *testing.T) {
		opencodeOtherVariant := qualityEvidence("Other Model", "opencode", 90, "exact", true)
		exactOtherHarness := qualityEvidence("Model-X", "other-harness", 40, "exact", true)
		got := selectEvidence([]catalog.Evidence{opencodeOtherVariant, exactOtherHarness}, offering)
		if got == nil || got.Score != 40 {
			t.Fatalf("selected evidence = %+v, want score 40 exact variant", got)
		}
	})

	t.Run("opencode harness beats another harness", func(t *testing.T) {
		otherHarness := qualityEvidence("Model-X", "other-harness", 60, "exact", true)
		opencode := qualityEvidence("Model-X", "opencode", 40, "exact", true)
		got := selectEvidence([]catalog.Evidence{otherHarness, opencode}, offering)
		if got == nil || got.Score != 40 || got.Harness != "opencode" {
			t.Fatalf("selected evidence = %+v, want opencode score 40", got)
		}
	})

	t.Run("independent reviewed record fallback", func(t *testing.T) {
		nonIndependent := qualityEvidence("Model-X", "other-harness", 80, "exact", true)
		nonIndependent.Source = "third-party"
		independent := qualityEvidence("Model-X", "other-harness", 30, "exact", true)
		got := selectEvidence([]catalog.Evidence{nonIndependent, independent}, offering)
		if got == nil || got.Score != 30 || got.Source != "independent" {
			t.Fatalf("selected evidence = %+v, want independent score 30", got)
		}
	})

	t.Run("alternates do not participate", func(t *testing.T) {
		alternate := qualityEvidence("Model-X", "opencode", 90, "exact", false)
		if got := selectEvidence([]catalog.Evidence{alternate}, offering); got != nil {
			t.Fatalf("selected evidence = %+v, want nil when only alternates exist", got)
		}
	})

	t.Run("never silently take max score", func(t *testing.T) {
		task := catalog.Task{
			Name:         "hard",
			PerMonth:     1,
			InputTokens:  1_000_000,
			OutputTokens: 0,
			CacheHitRate: 0,
			QualityFloor: "strong",
		}
		plan := meteredPlan(10)
		off := baseOffering("p/m", "m", "p", 1, 0, floatPtr(100))
		off.Variant = "model-x"
		evidence := map[string][]catalog.Evidence{
			"m": {
				qualityEvidence("Model-X", "opencode", 40.1, "exact", true),
				qualityEvidence("Model-X", "other-harness", 60, "exact", false),
			},
		}
		result, err := Compute(buildInput(
			[]catalog.Plan{plan},
			[]catalog.Model{{ID: "m", Name: "M"}},
			[]catalog.Offering{off},
			evidence,
			singleTaskWorkload(task),
		))
		if err != nil {
			t.Fatalf("Compute: %v", err)
		}
		if !result.Setups[0].NoEligible {
			t.Error("setup noEligible = false, want true (alternate 60 must not raise selected 40.1)")
		}
		rows := result.RankRowsAll("hard")
		if len(rows) != 1 {
			t.Fatalf("rank rows = %d, want 1", len(rows))
		}
		if rows[0].Status != StatusBelowFloor || rows[0].QualityBand != "standard" || rows[0].QualityScore != 40.1 {
			t.Errorf("rank row = %+v, want below_floor standard score 40.1", rows[0])
		}
		if warningEquals(result.Warnings, "score measured in other-harness; may differ from OpenCode") {
			t.Errorf("warnings = %v, unselected alternate harness must not warn", result.Warnings)
		}
	})
}

func TestQualityEvidenceMatchingAndWarnings(t *testing.T) {
	if !variantMatchesOffering("GLM-5.3-Flash", &catalog.Offering{Variant: "glm_5.3 flash"}) {
		t.Error("variant normalization should ignore case and space/hyphen/underscore separators")
	}
	if variantMatchesOffering("Step 5 Preview", &catalog.Offering{Variant: "step-5"}) {
		t.Error("variant matching must not alias Step 5 Preview to step-5")
	}
	if variantMatchesOffering("GLM-5.3", &catalog.Offering{Variant: "glm-5.3-preview"}) {
		t.Error("variant matching must not add fuzzy suffix aliases")
	}

	task := catalog.Task{
		Name:         "daily",
		PerMonth:     1,
		InputTokens:  1_000_000,
		OutputTokens: 0,
		CacheHitRate: 0,
		QualityFloor: "standard",
	}

	run := func(t *testing.T, offeringVariant string, ev catalog.Evidence) (*Result, Setup) {
		t.Helper()
		plan := meteredPlan(10)
		off := baseOffering("p/m", "m", "p", 1, 0, floatPtr(100))
		off.Variant = offeringVariant
		result, err := Compute(buildInput(
			[]catalog.Plan{plan},
			[]catalog.Model{{ID: "m", Name: "Model M"}},
			[]catalog.Offering{off},
			map[string][]catalog.Evidence{"m": {ev}},
			singleTaskWorkload(task),
		))
		if err != nil {
			t.Fatalf("Compute: %v", err)
		}
		return result, result.Setups[0]
	}

	for _, match := range []string{"unknown", "mismatch"} {
		t.Run("match "+match, func(t *testing.T) {
			result, setup := run(t, "model-m-1017",
				qualityEvidence("Model M 1017", "opencode", 60, match, true))
			if !setup.NoEligible {
				t.Error("setup noEligible = false, want true")
			}
			if !hasWarning(result.Warnings, `offering "p/m"`) ||
				!hasWarning(result.Warnings, `model "m"`) ||
				!hasWarning(result.Warnings, match) ||
				!hasWarning(result.Warnings, "unrated") {
				t.Errorf("warnings = %v, want offering/model, %s and unrated", result.Warnings, match)
			}
			row := result.RankRowsAll("daily")[0]
			if row.Status != StatusUnrated {
				t.Errorf("status = %q, want unrated", row.Status)
			}
		})
	}

	t.Run("variant mismatch with exact match", func(t *testing.T) {
		result, setup := run(t, "model-m-1214",
			qualityEvidence("Model M 1017", "opencode", 60, "exact", true))
		if !setup.NoEligible {
			t.Error("setup noEligible = false, want true")
		}
		if !hasWarning(result.Warnings, `offering "p/m"`) ||
			!hasWarning(result.Warnings, "does not match offering variant") ||
			!hasWarning(result.Warnings, "unrated") {
			t.Errorf("warnings = %v, want variant mismatch warning with offering and unrated", result.Warnings)
		}
		if row := result.RankRowsAll("daily")[0]; row.Status != StatusUnrated {
			t.Errorf("status = %q, want unrated", row.Status)
		}
	})

	t.Run("normalized variant matches and exposes selected evidence", func(t *testing.T) {
		result, setup := run(t, "model-m-1017",
			qualityEvidence("Model_M 1017", "opencode", 40, "exact", true))
		if setup.NoEligible || len(setup.Assignment) != 1 {
			t.Fatalf("setup noEligible=%v assignments=%d, want eligible with 1 assignment",
				setup.NoEligible, len(setup.Assignment))
		}
		assignment := setup.Assignment[0]
		if assignment.QualityHarness != "opencode" ||
			assignment.QualityVariant != "Model_M 1017" ||
			assignment.QualityMatch != "exact" ||
			assignment.QualitySource != "independent" ||
			assignment.QualitySourceURL != "https://example.test/quality" ||
			assignment.QualityMeasuredAt != "2026-12-12" {
			t.Errorf("assignment quality fields = %+v, want selected evidence fields", assignment)
		}
		if hasWarning(result.Warnings, "does not match offering variant") {
			t.Errorf("warnings = %v, normalized variant should match", result.Warnings)
		}
	})

	t.Run("non-opencode harness exact warning and assignment field", func(t *testing.T) {
		result, setup := run(t, "model-m-1017",
			qualityEvidence("Model M 1017", "other-harness", 40, "exact", true))
		if setup.NoEligible || len(setup.Assignment) != 1 {
			t.Fatalf("setup noEligible=%v assignments=%d, want eligible", setup.NoEligible, len(setup.Assignment))
		}
		if got := setup.Assignment[0].QualityHarness; got != "other-harness" {
			t.Errorf("assignment QualityHarness = %q, want other-harness", got)
		}
		const want = "score measured in other-harness; may differ from OpenCode"
		if !warningEquals(result.Warnings, want) {
			t.Errorf("result warnings = %v, want exact %q", result.Warnings, want)
		}
		if !warningEquals(result.Verdict.Warnings, want) {
			t.Errorf("verdict warnings = %v, want exact %q", result.Verdict.Warnings, want)
		}
	})
}

func TestGoldenQualitySensitivityAndRank(t *testing.T) {
	in := loadFixtureInput(t)
	result, err := Compute(in)
	if err != nil {
		t.Fatalf("Compute: %v", err)
	}

	goSetup := setupByPlan(t, result, "opencode-go")
	daily := assignmentByTask(t, goSetup, "daily")
	if daily.ModelID != "deepseek-v4.1-flash" || daily.QualityBand != "standard" ||
		daily.QualityScore != 36.8 || daily.QualityHarness != "deepseek-harness" {
		t.Errorf("Go daily assignment = %+v, want DeepSeek standard 36.8 deepseek-harness", daily)
	}
	assertNear(t, "Go daily list cost unchanged", daily.ListCostUSD, 0.005484, 1e-12)

	hard := assignmentByTask(t, goSetup, "hard")
	if hard.ModelID != "kimi-k3.1-pro" || hard.QualityBand != "strong" ||
		hard.QualityScore != 48.6 || hard.QualityHarness != "kimi-code-cli" ||
		hard.QualityVariant != "Kimi K3.1 Pro" || hard.QualityMatch != "exact" ||
		hard.QualitySource != "independent" || hard.QualitySourceURL == "" ||
		hard.QualityMeasuredAt != "2026-12-12" {
		t.Errorf("Go hard assignment = %+v, want Kimi strong 48.6 with selected evidence fields", hard)
	}
	assertNear(t, "Go hard list cost unchanged", hard.ListCostUSD, 0.332, 1e-12)

	for _, harness := range []string{"kimi-code-cli", "deepseek-harness", "synthetic-harness"} {
		want := fmt.Sprintf("score measured in %s; may differ from OpenCode", harness)
		if !warningEquals(result.Warnings, want) {
			t.Errorf("result warnings = %v, want exact %q", result.Warnings, want)
		}
		if !warningEquals(result.Verdict.Warnings, want) {
			t.Errorf("verdict warnings = %v, want exact %q", result.Verdict.Warnings, want)
		}
	}

	// Fixture GLM-5.3 has selected OpenCode 40.1 and unselected other-harness
	// 46; the selected record must keep it standard (below hard floor).
	hardAll := result.RankRowsAll("hard")
	glmRow := findRankRow(t, hardAll, "opencode-go", "opencode-go/glm-5.3")
	if glmRow.Status != StatusBelowFloor || glmRow.QualityBand != "standard" || glmRow.QualityScore != 40.1 {
		t.Errorf("GLM-5.3 hard row = %+v, want below_floor standard 40.1 (selected OpenCode record)", glmRow)
	}
	minimaxRow := findRankRow(t, hardAll, "opencode-go", "opencode-go/minimax-m3")
	if minimaxRow.Status != StatusUnrated || minimaxRow.BurnPct != 0.076 {
		t.Errorf("MiniMax M3 hard row = %+v, want unrated burn_pct 0.076", minimaxRow)
	}
	if got := fmt.Sprintf("%.3f", minimaxRow.BurnPct); got != "0.076" {
		t.Errorf("MiniMax M3 burn pct = %s, want 0.076", got)
	}

	hardSensitivity := findSensitivity(t, result, "opencode-go", "hard")
	glmExcluded := findExcluded(t, hardSensitivity, "glm-5.3")
	if glmExcluded.Reason != ReasonBelowFloor || glmExcluded.CostBasis != CostBasisBurn ||
		glmExcluded.SelectedOfferingID != "opencode-go/kimi-k3.1-pro" {
		t.Errorf("GLM-5.3 excluded candidate = %+v, want below_floor burn against Kimi", glmExcluded)
	}
	assertNear(t, "GLM-5.3 list cost", glmExcluded.ListCostUSD, 0.1876, 1e-12)
	assertNear(t, "GLM-5.3 burn pct", glmExcluded.BurnPct, 0.0938, 1e-12)
	if got := fmt.Sprintf("%.1f", glmExcluded.CostRatio); got != "5.9" {
		t.Errorf("GLM-5.3 cost ratio %.1f = %s, want 5.9", glmExcluded.CostRatio, got)
	}
	assertNear(t, "GLM-5.3 burn ratio", glmExcluded.CostRatio,
		(0.332/60)/(0.1876/200), 1e-12)

	miniExcluded := findExcluded(t, hardSensitivity, "minimax-m3")
	if miniExcluded.Reason != ReasonUnrated || miniExcluded.CostBasis != CostBasisBurn ||
		miniExcluded.SelectedOfferingID != "opencode-go/kimi-k3.1-pro" {
		t.Errorf("MiniMax M3 excluded candidate = %+v, want unrated burn against Kimi", miniExcluded)
	}
	assertNear(t, "MiniMax M3 list cost", miniExcluded.ListCostUSD, 0.0456, 1e-12)
	assertNear(t, "MiniMax M3 burn pct", miniExcluded.BurnPct, 0.076, 1e-12)
	if got := fmt.Sprintf("%.3f", miniExcluded.BurnPct); got != "0.076" {
		t.Errorf("MiniMax M3 excluded burn pct = %s, want 0.076", got)
	}
	if got := fmt.Sprintf("%.1f", miniExcluded.CostRatio); got != "7.3" {
		t.Errorf("MiniMax M3 cost ratio %.1f = %s, want 7.3", miniExcluded.CostRatio, got)
	}
	assertNear(t, "MiniMax M3 burn ratio", miniExcluded.CostRatio,
		(0.332/60)/(0.0456/60), 1e-12)

	reasons := map[string]bool{}
	for _, candidate := range hardSensitivity.Excluded {
		reasons[candidate.Reason] = true
	}
	if !reasons[ReasonBelowFloor] || !reasons[ReasonUnrated] {
		t.Errorf("hard Go sensitivity reasons = %v, want both below_floor and unrated", reasons)
	}

	// PAYG uses list-cost ratios.
	paygSensitivity := findSensitivity(t, result, "opencode-console", "hard")
	paygGLM := findExcluded(t, paygSensitivity, "glm-5.3")
	if paygGLM.CostBasis != CostBasisListCost || paygGLM.Reason != ReasonBelowFloor {
		t.Errorf("PAYG excluded candidate = %+v, want below_floor with list_cost basis", paygGLM)
	}
	assertNear(t, "PAYG GLM-5.3 list ratio", paygGLM.CostRatio, 0.332/0.1876, 1e-12)

	// Sensitivity covers every task x plan in plan-then-task order.
	if len(result.Sensitivity) != 6 {
		t.Fatalf("sensitivity entries = %d, want 6", len(result.Sensitivity))
	}
	wantOrder := []struct{ plan, task string }{
		{"opencode-go", "daily"}, {"opencode-go", "hard"},
		{"opencode-go-plus", "daily"}, {"opencode-go-plus", "hard"},
		{"opencode-console", "daily"}, {"opencode-console", "hard"},
	}
	for i, want := range wantOrder {
		got := result.Sensitivity[i]
		if got.PlanID != want.plan || got.Task != want.task {
			t.Errorf("sensitivity[%d] = %s/%s, want %s/%s",
				i, got.PlanID, got.Task, want.plan, want.task)
		}
	}

	// Default RankRows excludes non-eligible rows and is sorted by effective cost.
	hardRows := result.RankRows("hard")
	if len(hardRows) != 3 {
		t.Fatalf("hard eligible rank rows = %d, want 3", len(hardRows))
	}
	wantPlans := []string{"opencode-go", "opencode-go-plus", "opencode-console"}
	for i, wantPlan := range wantPlans {
		if hardRows[i].PlanID != wantPlan || hardRows[i].Status != StatusEligible ||
			hardRows[i].ModelID != "kimi-k3.1-pro" || hardRows[i].QualityBand != "strong" {
			t.Errorf("hard row[%d] = %+v, want eligible Kimi on %s", i, hardRows[i], wantPlan)
		}
	}
	for i := 1; i < len(hardRows); i++ {
		if rankRowLess(hardRows[i], hardRows[i-1]) {
			t.Errorf("hard rows not sorted: %+v before %+v", hardRows[i-1], hardRows[i])
		}
	}

	dailyRows := result.RankRows("daily")
	if len(dailyRows) != 10 {
		t.Fatalf("daily eligible rank rows = %d, want 10", len(dailyRows))
	}
	for _, row := range dailyRows {
		if row.Status != StatusEligible {
			t.Errorf("daily default rank row has status %q: %+v", row.Status, row)
		}
		if row.ModelID == "minimax-m3" {
			t.Errorf("unrated MiniMax M3 leaked into default rank rows: %+v", row)
		}
	}
	for i := 1; i < len(dailyRows); i++ {
		if rankRowLess(dailyRows[i], dailyRows[i-1]) {
			t.Errorf("daily rows not sorted: %+v before %+v", dailyRows[i-1], dailyRows[i])
		}
	}
	if got := len(result.RankRowsAll("hard")); got != 11 {
		t.Errorf("hard RankRowsAll = %d, want 11 offerings across three plans", got)
	}
}

func TestExclusionStatusPriorityAndCostBasis(t *testing.T) {
	task := catalog.Task{
		Name:         "hard",
		PerMonth:     1,
		InputTokens:  1_000_000,
		OutputTokens: 0,
		CacheHitRate: 0,
		QualityFloor: "strong",
	}
	plan := meteredPlan(10)
	models := []catalog.Model{
		{ID: "m-promo", Name: "Promo"},
		{ID: "m-train", Name: "Train"},
		{ID: "m-unmetered", Name: "Unmetered"},
		{ID: "m-unrated", Name: "Unrated"},
		{ID: "m-below", Name: "Below"},
		{ID: "m-eligible", Name: "Eligible"},
	}
	promo := baseOffering("p/promo", "m-promo", "p", 0, 0, nil)
	promo.Promo = true
	promo.TrainOnData = true
	promo.Variant = "m-promo"
	train := baseOffering("p/train", "m-train", "p", 1, 0, nil)
	train.TrainOnData = true
	train.Variant = "m-train"
	unmetered := baseOffering("p/unmetered", "m-unmetered", "p", 1, 0, nil)
	unmetered.Variant = "m-unmetered"
	unrated := baseOffering("p/unrated", "m-unrated", "p", 1, 0, floatPtr(100))
	unrated.Variant = "m-unrated"
	below := baseOffering("p/below", "m-below", "p", 1, 0, floatPtr(100))
	below.Variant = "m-below"
	eligible := baseOffering("p/eligible", "m-eligible", "p", 1, 0, floatPtr(100))
	eligible.Variant = "m-eligible"
	offerings := []catalog.Offering{promo, train, unmetered, unrated, below, eligible}
	evidence := map[string][]catalog.Evidence{
		"m-unmetered": {qualityEvidence("m-unmetered", "opencode", 50, "exact", true)},
		"m-below":     {qualityEvidence("m-below", "opencode", 35, "exact", true)},
		"m-eligible":  {qualityEvidence("m-eligible", "opencode", 50, "exact", true)},
	}
	result, err := Compute(buildInput(
		[]catalog.Plan{plan}, models, offerings, evidence, singleTaskWorkload(task)))
	if err != nil {
		t.Fatalf("Compute: %v", err)
	}
	setup := result.Setups[0]
	if len(setup.Assignment) != 1 || setup.Assignment[0].ModelID != "m-eligible" {
		t.Fatalf("assignment = %+v, want only m-eligible", setup.Assignment)
	}

	sensitivity := result.Sensitivity[0]
	if sensitivity.PlanID != "p" || sensitivity.Task != "hard" {
		t.Fatalf("sensitivity = %+v, want p/hard", sensitivity)
	}
	wantReasons := map[string]string{
		"m-promo":     ReasonPromo,
		"m-train":     ReasonTraining,
		"m-unmetered": ReasonUnmetered,
		"m-unrated":   ReasonUnrated,
		"m-below":     ReasonBelowFloor,
	}
	for modelID, wantReason := range wantReasons {
		candidate := findExcluded(t, sensitivity, modelID)
		if candidate.Reason != wantReason {
			t.Errorf("model %q reason = %q, want %q", modelID, candidate.Reason, wantReason)
		}
		if candidate.CostBasis != CostBasisBurn {
			t.Errorf("model %q cost basis = %q, want burn", modelID, candidate.CostBasis)
		}
		if math.IsNaN(candidate.CostRatio) || math.IsInf(candidate.CostRatio, 0) {
			t.Errorf("model %q cost ratio = %v, want finite", modelID, candidate.CostRatio)
		}
	}
	if got := findExcluded(t, sensitivity, "m-promo").CostRatio; got != 0 {
		t.Errorf("zero burn denominator CostRatio = %v, want 0 sentinel", got)
	}

	wantStatuses := map[string]string{
		"m-promo":     StatusPromo,
		"m-train":     StatusTrainOnData,
		"m-unmetered": StatusUnmetered,
		"m-unrated":   StatusUnrated,
		"m-below":     StatusBelowFloor,
		"m-eligible":  StatusEligible,
	}
	allRows := result.RankRowsAll("hard")
	if len(allRows) != len(wantStatuses) {
		t.Fatalf("RankRowsAll = %d, want %d", len(allRows), len(wantStatuses))
	}
	for _, row := range allRows {
		want, ok := wantStatuses[row.ModelID]
		if !ok {
			t.Errorf("unexpected rank row model %q", row.ModelID)
			continue
		}
		if row.Status != want {
			t.Errorf("model %q status = %q, want %q", row.ModelID, row.Status, want)
		}
	}
	if rows := result.RankRows("hard"); len(rows) != 1 || rows[0].ModelID != "m-eligible" {
		t.Errorf("default RankRows = %+v, want only m-eligible", rows)
	}

	t.Run("PAYG null allowance is not unmetered and uses list_cost", func(t *testing.T) {
		paygPlan := catalog.Plan{ID: "payg", Name: "PAYG", PriceUSDMonth: 0, Meter: nil, Overage: "payg"}
		paygTask := catalog.Task{
			Name: "hard", PerMonth: 1, InputTokens: 1_000_000, OutputTokens: 0,
			CacheHitRate: 0, QualityFloor: "strong",
		}
		cheap := baseOffering("payg/cheap", "m-cheap", "payg", 1, 0, nil)
		cheap.Variant = "m-cheap"
		belowPayg := baseOffering("payg/below", "m-below-payg", "payg", 2, 0, nil)
		belowPayg.Variant = "m-below-payg"
		zeroPromo := baseOffering("payg/zero", "m-zero", "payg", 0, 0, nil)
		zeroPromo.Promo = true
		zeroPromo.Variant = "m-zero"
		paygModels := []catalog.Model{
			{ID: "m-cheap", Name: "Cheap"},
			{ID: "m-below-payg", Name: "Below PAYG"},
			{ID: "m-zero", Name: "Zero Promo"},
		}
		paygEvidence := map[string][]catalog.Evidence{
			"m-cheap":      {qualityEvidence("m-cheap", "opencode", 50, "exact", true)},
			"m-below-payg": {qualityEvidence("m-below-payg", "opencode", 35, "exact", true)},
		}
		paygResult, err := Compute(buildInput(
			[]catalog.Plan{paygPlan}, paygModels,
			[]catalog.Offering{cheap, belowPayg, zeroPromo}, paygEvidence, singleTaskWorkload(paygTask)))
		if err != nil {
			t.Fatalf("Compute(PAYG): %v", err)
		}
		paygSetup := paygResult.Setups[0]
		if !paygSetup.Feasible || len(paygSetup.Assignment) != 1 ||
			paygSetup.Assignment[0].ModelID != "m-cheap" {
			t.Fatalf("PAYG setup = %+v, want feasible with m-cheap", paygSetup)
		}
		sens := paygResult.Sensitivity[0]
		belowCandidate := findExcluded(t, sens, "m-below-payg")
		if belowCandidate.Reason != ReasonBelowFloor || belowCandidate.CostBasis != CostBasisListCost {
			t.Errorf("PAYG below candidate = %+v, want below_floor list_cost", belowCandidate)
		}
		assertNear(t, "PAYG list ratio", belowCandidate.CostRatio, 0.5, 1e-12)
		zeroCandidate := findExcluded(t, sens, "m-zero")
		if zeroCandidate.Reason != ReasonPromo || zeroCandidate.CostBasis != CostBasisListCost ||
			zeroCandidate.CostRatio != 0 {
			t.Errorf("PAYG zero promo candidate = %+v, want promo list_cost ratio 0", zeroCandidate)
		}
		for _, row := range paygResult.RankRowsAll("hard") {
			if row.ModelID == "m-cheap" && row.Status != StatusEligible {
				t.Errorf("PAYG null allowance marked %q, want eligible", row.Status)
			}
		}
	})
}

func TestRankRowTieBreaks(t *testing.T) {
	base := RankRow{
		ModelName: "Same", PlanID: "p", OfferingID: "o",
		EffectiveCostUSD: 1, BurnFraction: 0.1, ListCostUSD: 1,
	}
	cases := []struct {
		name string
		a, b RankRow
		want string
	}{
		{
			name: "effective cost",
			a:    RankRow{ModelName: "Z", PlanID: "z", OfferingID: "z", EffectiveCostUSD: 0.9, BurnFraction: 9, ListCostUSD: 9},
			b:    base,
			want: "a",
		},
		{
			name: "burn fraction after effective cost",
			a:    RankRow{ModelName: "Z", PlanID: "z", OfferingID: "z", EffectiveCostUSD: 1, BurnFraction: 0.05, ListCostUSD: 9},
			b:    base,
			want: "a",
		},
		{
			name: "list cost after burn",
			a:    RankRow{ModelName: "Z", PlanID: "z", OfferingID: "z", EffectiveCostUSD: 1, BurnFraction: 0.1, ListCostUSD: 0.5},
			b:    base,
			want: "a",
		},
		{
			name: "model name",
			a:    RankRow{ModelName: "Alpha", PlanID: "z", OfferingID: "z", EffectiveCostUSD: 1, BurnFraction: 0.1, ListCostUSD: 1},
			b:    base,
			want: "a",
		},
		{
			name: "plan id",
			a:    RankRow{ModelName: "Same", PlanID: "p1", OfferingID: "z", EffectiveCostUSD: 1, BurnFraction: 0.1, ListCostUSD: 1},
			b:    RankRow{ModelName: "Same", PlanID: "p2", OfferingID: "a", EffectiveCostUSD: 1, BurnFraction: 0.1, ListCostUSD: 1},
			want: "a",
		},
		{
			name: "offering id",
			a:    RankRow{ModelName: "Same", PlanID: "p", OfferingID: "a", EffectiveCostUSD: 1, BurnFraction: 0.1, ListCostUSD: 1},
			b:    RankRow{ModelName: "Same", PlanID: "p", OfferingID: "b", EffectiveCostUSD: 1, BurnFraction: 0.1, ListCostUSD: 1},
			want: "a",
		},
		{
			name: "epsilon equality falls through to next key",
			a:    RankRow{ModelName: "Z", PlanID: "z", OfferingID: "z", EffectiveCostUSD: 1 + 1e-13, BurnFraction: 0.05, ListCostUSD: 9},
			b:    base,
			want: "a",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rows := []RankRow{tc.b, tc.a}
			sortRankRows(rows)
			got := "a"
			if rows[0].OfferingID == tc.b.OfferingID && rows[0].ModelName == tc.b.ModelName &&
				rows[0].PlanID == tc.b.PlanID && rows[0].EffectiveCostUSD == tc.b.EffectiveCostUSD &&
				rows[0].BurnFraction == tc.b.BurnFraction && rows[0].ListCostUSD == tc.b.ListCostUSD {
				got = "b"
			}
			if got != tc.want {
				t.Errorf("order first = %s, want %s", got, tc.want)
			}
		})
	}
}

func TestSensitivityExcludedTieBreaks(t *testing.T) {
	candidates := []ExcludedCandidate{
		{ModelName: "Beta", OfferingID: "z", BurnFraction: 0.1, Reason: ReasonUnrated},
		{ModelName: "Alpha", OfferingID: "b", BurnFraction: 0.1, Reason: ReasonUnrated},
		{ModelName: "Alpha", OfferingID: "a", BurnFraction: 0.1, Reason: ReasonBelowFloor},
	}
	sortExcluded(candidates, CostBasisBurn)
	if candidates[0].OfferingID != "a" || candidates[1].OfferingID != "b" ||
		candidates[2].OfferingID != "z" {
		t.Errorf("sorted excluded = %+v, want a, b, z", candidates)
	}
}

func TestCustomBandsAndQualityFloor(t *testing.T) {
	model := catalog.Model{ID: "m", Name: "M"}
	plan := meteredPlan(10)
	off := baseOffering("p/m", "m", "p", 1, 0, floatPtr(100))
	off.Variant = "m"
	daily := catalog.Task{
		Name: "daily", PerMonth: 1, InputTokens: 1_000_000, OutputTokens: 0,
		CacheHitRate: 0, QualityFloor: "standard",
	}
	hard := catalog.Task{
		Name: "hard", PerMonth: 1, InputTokens: 1_000_000, OutputTokens: 0,
		CacheHitRate: 0, QualityFloor: "strong",
	}
	workload := catalog.Workload{
		Version: 1,
		TimeProfile: catalog.TimeProfile{
			Timezone: "Etc/GMT+7",
			ActiveHours: []catalog.ActiveHours{
				{Days: []string{"mon"}, Start: "09:00", End: "18:00"},
			},
		},
		Tasks:   []catalog.Task{daily, hard},
		Quality: catalog.WorkloadQuality{Benchmark: "aa-coding-agent@2.1", AcceptSources: []string{"independent"}},
	}
	input := Input{
		Plans:     &catalog.Plans{Plans: []catalog.Plan{plan}},
		Models:    &catalog.Models{Models: []catalog.Model{model}},
		Offerings: &catalog.Offerings{Offerings: []catalog.Offering{off}},
		Quality: &catalog.Quality{
			Benchmark: catalog.Benchmark{ID: "aa-coding-agent", Version: "2.1"},
			Bands: []catalog.Band{
				{ID: "frontier", Min: 60},
				{ID: "strong", Min: 50},
				{ID: "standard", Min: 25},
				{ID: "basic", Min: 0},
			},
			Evidence: map[string][]catalog.Evidence{
				"m": {qualityEvidence("m", "opencode", 28, "exact", true)},
			},
		},
		Workload: &workload,
	}
	result, err := Compute(input)
	if err != nil {
		t.Fatalf("Compute: %v", err)
	}
	setup := result.Setups[0]
	if len(setup.Assignment) != 1 || setup.Assignment[0].Task != "daily" ||
		setup.Assignment[0].QualityBand != "standard" || setup.Assignment[0].QualityScore != 28 {
		t.Fatalf("assignment = %+v, want daily standard score 28 from custom bands", setup.Assignment)
	}
	if len(setup.NoEligibleTasks) != 1 || setup.NoEligibleTasks[0] != "hard" {
		t.Errorf("no eligible tasks = %v, want [hard]", setup.NoEligibleTasks)
	}
	hardRow := findRankRow(t, result.RankRowsAll("hard"), "p", "p/m")
	if hardRow.Status != StatusBelowFloor || hardRow.QualityBand != "standard" {
		t.Errorf("hard row = %+v, want below_floor standard", hardRow)
	}
}

func TestProductionSnapshotVariantMismatchAndStep5(t *testing.T) {
	snapshot, err := catalog.LoadEmbeddedSnapshot()
	if err != nil {
		t.Fatalf("LoadEmbeddedSnapshot: %v", err)
	}

	t.Run("Go deepseek 1214 vs 1017 evidence is unrated while Console matches", func(t *testing.T) {
		fixture := loadFixtureInput(t)
		workload := *fixture.Workload
		workload.Tasks = []catalog.Task{fixtureTask(t, fixture, "daily")}
		workload.Peaks = nil
		quality := &catalog.Quality{
			Benchmark: catalog.Benchmark{ID: "aa-coding-agent", Version: "2.1"},
			Bands:     defaultBands(),
			Evidence: map[string][]catalog.Evidence{
				"deepseek-v4.1-flash": {
					qualityEvidence("DeepSeek V4.1 Flash 1017", "opencode", 36.8, "exact", true),
				},
			},
		}
		result, err := Compute(Input{
			Plans:     snapshot.Plans,
			Models:    snapshot.Models,
			Offerings: snapshot.Offerings,
			Quality:   quality,
			Workload:  &workload,
		})
		if err != nil {
			t.Fatalf("Compute(snapshot): %v", err)
		}
		goSetup := setupByPlan(t, result, "opencode-go")
		if !goSetup.NoEligible {
			t.Errorf("Go setup noEligible = false, want true (1214 variant mismatch)")
		}
		consoleSetup := setupByPlan(t, result, "opencode-console")
		if !consoleSetup.Feasible || len(consoleSetup.Assignment) != 1 ||
			consoleSetup.Assignment[0].ModelID != "deepseek-v4.1-flash" {
			t.Errorf("Console setup = %+v, want feasible DeepSeek assignment", consoleSetup)
		}
		rows := result.RankRowsAll("daily")
		goRow := findRankRow(t, rows, "opencode-go", "opencode-go/deepseek-v4.1-flash")
		if goRow.Status != StatusUnrated {
			t.Errorf("Go deepseek row status = %q, want unrated", goRow.Status)
		}
		consoleRow := findRankRow(t, rows, "opencode-console", "opencode-console/deepseek-v4.1-flash")
		if consoleRow.Status != StatusEligible {
			t.Errorf("Console deepseek row status = %q, want eligible", consoleRow.Status)
		}
		if !hasWarning(result.Warnings, `offering "opencode-go/deepseek-v4.1-flash"`) ||
			!hasWarning(result.Warnings, "does not match offering variant") ||
			!hasWarning(result.Warnings, "unrated") {
			t.Errorf("warnings = %v, want Go deepseek variant mismatch unrated warning", result.Warnings)
		}
	})

	t.Run("Step 5 Preview evidence does not transfer to step-5", func(t *testing.T) {
		fixture := loadFixtureInput(t)
		workload := *fixture.Workload
		workload.Tasks = []catalog.Task{fixtureTask(t, fixture, "hard")}
		workload.Peaks = nil
		quality := &catalog.Quality{
			Benchmark: catalog.Benchmark{ID: "aa-coding-agent", Version: "2.1"},
			Bands:     defaultBands(),
			Evidence: map[string][]catalog.Evidence{
				"step-5": {
					qualityEvidence("Step 5 Preview", "opencode", 78, "exact", true),
				},
			},
		}
		result, err := Compute(Input{
			Plans:     snapshot.Plans,
			Models:    snapshot.Models,
			Offerings: snapshot.Offerings,
			Quality:   quality,
			Workload:  &workload,
		})
		if err != nil {
			t.Fatalf("Compute(snapshot): %v", err)
		}
		for _, setup := range result.Setups {
			if setup.Feasible || len(setup.Assignment) != 0 {
				t.Errorf("setup %q feasible=%v assignments=%+v, want no eligible",
					setup.PlanID, setup.Feasible, setup.Assignment)
			}
		}
		goRow := findRankRow(t, result.RankRowsAll("hard"), "opencode-go", "opencode-go/step-5")
		if goRow.Status != StatusUnrated || goRow.QualityBand != "" || goRow.QualityScore != 0 {
			t.Errorf("Go step-5 row = %+v, want unrated without inherited Preview score", goRow)
		}
		if !hasWarning(result.Warnings, `offering "opencode-go/step-5"`) ||
			!hasWarning(result.Warnings, "Step 5 Preview") ||
			!hasWarning(result.Warnings, "unrated") {
			t.Errorf("warnings = %v, want step-5 Preview variant mismatch warning", result.Warnings)
		}
	})
}
