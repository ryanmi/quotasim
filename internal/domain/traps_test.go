package domain

import (
	"math"
	"reflect"
	"strings"
	"testing"

	"quotasim/internal/catalog"
)

func trapTask(name string, inputTokens, outputTokens int64, cacheHit float64, floor string) catalog.Task {
	return catalog.Task{
		Name:         name,
		PerMonth:     1,
		InputTokens:  inputTokens,
		OutputTokens: outputTokens,
		CacheHitRate: cacheHit,
		QualityFloor: floor,
	}
}

func trapWorkload(tasks ...catalog.Task) catalog.Workload {
	w := singleTaskWorkload(catalog.Task{})
	w.Tasks = tasks
	return w
}

func trapEvidence(score float64) []catalog.Evidence {
	return []catalog.Evidence{qualityEvidence("", "opencode", score, "exact", true)}
}

func trapNamedOffering(id, modelID, modelName, planID string, input, output float64, allowance *float64) catalog.Offering {
	return baseOffering(id, modelID, planID, input, output, allowance)
}

func filterTrapWarnings(warnings []TrapWarning, rule string) []TrapWarning {
	filtered := make([]TrapWarning, 0)
	for _, warning := range warnings {
		if warning.Rule == rule {
			filtered = append(filtered, warning)
		}
	}
	return filtered
}

func TestTrapFormattingHelpers(t *testing.T) {
	usdCases := map[float64]string{
		0:      "$0",
		0.12:   "$0.12",
		0.1876: "$0.1876",
		15:     "$15",
		200:    "$200",
		1.5:    "$1.5",
	}
	for value, want := range usdCases {
		if got := formatTrapUSD(value); got != want {
			t.Errorf("formatTrapUSD(%v) = %q, want %q", value, got, want)
		}
	}
	burnCases := map[float64]string{
		0.0938:               "0.0938%",
		0.2:                  "0.2000%",
		1.2506666666666667:   "1.250667%",
		12.3456789:           "12.345679%",
		0:                    "0.0000%",
		math.Nextafter(1, 0): "1.0000%",
	}
	for value, want := range burnCases {
		if got := formatTrapBurnPct(value); got != want {
			t.Errorf("formatTrapBurnPct(%v) = %q, want %q", value, got, want)
		}
	}
	ratioCases := map[float64]string{
		13.333333333333334: "13.333",
		2.1321961620469085: "2.1322",
		0.5:                "0.5",
		0.75:               "0.75",
		1:                  "1",
		4:                  "4",
		10:                 "10.000",
	}
	for value, want := range ratioCases {
		if got := formatTrapRatio(value); got != want {
			t.Errorf("formatTrapRatio(%v) = %q, want %q", value, got, want)
		}
	}
}

func TestSamePriceLowerAllowanceGolden2(t *testing.T) {
	plan := catalog.Plan{
		ID:            "opencode-go",
		Name:          "OpenCode Go",
		PriceUSDMonth: 10,
		Meter:         &catalog.Meter{Limits: []catalog.Limit{{Span: "30d", LimitPct: 100}}},
		Overage:       "block",
	}
	task := trapTask("hard", 120000, 20000, 0.5, "strong")
	workload := trapWorkload(task)

	glmSchedule := catalog.PriceSchedule{
		Base: catalog.TokenPrices{
			Input:     1.4,
			CacheRead: floatPtr(0.26),
			Output:    4.4,
		},
	}
	glm53 := trapNamedOffering("opencode-go/glm-5.3", "glm-5.3", "GLM-5.3", "opencode-go", 1.4, 4.4, floatPtr(200))
	glm53.PriceSchedule = glmSchedule
	glm54 := trapNamedOffering("opencode-go/glm-5.4", "glm-5.4", "GLM-5.4", "opencode-go", 1.4, 4.4, floatPtr(15))
	glm54.PriceSchedule = glmSchedule
	anchor := trapNamedOffering("opencode-go/anchor", "anchor", "Anchor", "opencode-go", 1, 0, floatPtr(10))
	anchor.PriceSchedule = catalog.PriceSchedule{
		Base: catalog.TokenPrices{Input: 1, CacheRead: floatPtr(1), Output: 0},
	}

	in := buildInput(
		[]catalog.Plan{plan},
		[]catalog.Model{
			{ID: "glm-5.3", Name: "GLM-5.3"},
			{ID: "glm-5.4", Name: "GLM-5.4"},
			{ID: "anchor", Name: "Anchor"},
		},
		[]catalog.Offering{glm53, glm54, anchor},
		map[string][]catalog.Evidence{
			"glm-5.3": trapEvidence(40.1),
			"anchor":  trapEvidence(50),
		},
		workload,
	)

	warnings := filterTrapWarnings(DetectTraps(in), TrapRuleSamePriceLowerAllowance)
	if len(warnings) != 1 {
		t.Fatalf("same_price warnings = %d (%+v), want 1", len(warnings), warnings)
	}
	w := warnings[0]
	if w.PlanID != "opencode-go" || w.OfferingID != "opencode-go/glm-5.4" ||
		w.OtherOfferingID != "opencode-go/glm-5.3" || w.ModelID != "glm-5.4" ||
		w.ModelName != "GLM-5.4" || w.OtherModelID != "glm-5.3" ||
		w.OtherModelName != "GLM-5.3" || w.Task != "hard" || w.OtherPlanID != "" || w.Reason != "" {
		t.Errorf("same_price fields = %+v", w)
	}
	assertNear(t, "same_price ratio", w.Ratio, 200.0/15.0, 1e-12)
	assertNear(t, "same_price allowance", w.AllowanceUSD, 15, 1e-12)
	assertNear(t, "same_price other allowance", w.OtherAllowanceUSD, 200, 1e-12)
	assertNear(t, "same_price burn pct", w.BurnPct, 100*0.1876/15, 1e-9)
	assertNear(t, "same_price other burn pct", w.OtherBurnPct, 100*0.1876/200, 1e-9)
	if w.ListCostUSD != 0 || w.OtherListCostUSD != 0 {
		t.Errorf("same_price list cost fields = %v/%v, want 0/0", w.ListCostUSD, w.OtherListCostUSD)
	}
	const wantMessage = "same price, lower allowance: GLM-5.4 (opencode-go, hard) burn 1.250667% vs GLM-5.3 0.0938%; allowance $15 vs $200 (13.333×)"
	if w.Message != wantMessage {
		t.Errorf("same_price message = %q, want %q", w.Message, wantMessage)
	}

	result, err := Compute(in)
	if err != nil {
		t.Fatalf("Compute: %v", err)
	}
	for _, row := range result.RankRows("hard") {
		if row.ModelID == "glm-5.4" {
			t.Errorf("unrated GLM-5.4 entered default eligible rank rows: %+v", row)
		}
	}
	if got := len(result.RankRowsAll("hard")); got != 3 {
		t.Fatalf("RankRowsAll = %d, want 3 offerings", got)
	}
	row := findRankRow(t, result.RankRowsAll("hard"), "opencode-go", "opencode-go/glm-5.4")
	if row.Status != StatusUnrated || row.QualityBand != "" || row.QualityScore != 0 {
		t.Errorf("GLM-5.4 rank row = %+v, want unrated with no score", row)
	}
	setup := setupByPlan(t, result, "opencode-go")
	if len(setup.Assignment) != 1 || setup.Assignment[0].ModelID != "anchor" {
		t.Errorf("Go hard assignment = %+v, want anchor only (GLM-5.4 unrated)", setup.Assignment)
	}
}

func TestSamePriceLowerAllowanceBoundaries(t *testing.T) {
	plan := catalog.Plan{
		ID:            "p",
		Name:          "Plan P",
		PriceUSDMonth: 10,
		Meter:         &catalog.Meter{Limits: []catalog.Limit{{Span: "30d", LimitPct: 100}}},
	}
	paygPlan := catalog.Plan{ID: "p", Name: "PAYG", PriceUSDMonth: 0, Meter: nil, Overage: "payg"}
	task := trapTask("hard", 1_000_000, 0, 0, "standard")
	workload := trapWorkload(task)

	makeOffering := func(id, model string, input, output float64, cacheRead *float64, allowance *float64, windows []catalog.PriceWindow) catalog.Offering {
		return catalog.Offering{
			ID:    id,
			Model: model,
			Plan:  "p",
			PriceSchedule: catalog.PriceSchedule{
				Base:    catalog.TokenPrices{Input: input, CacheRead: cacheRead, Output: output},
				Windows: windows,
			},
			AllowanceUSD: allowance,
		}
	}
	windowsA := []catalog.PriceWindow{
		{Days: []string{"mon", "tue"}, Start: "01:00", End: "04:00", Multiplier: 2},
		{Days: []string{"wed"}, Start: "05:00", End: "06:00", Multiplier: 1.5},
	}
	windowsReordered := []catalog.PriceWindow{
		{Days: []string{"wed"}, Start: "05:00", End: "06:00", Multiplier: 1.5},
		{Days: []string{"mon", "tue"}, Start: "01:00", End: "04:00", Multiplier: 2},
	}
	windowsDaysChanged := []catalog.PriceWindow{
		{Days: []string{"tue", "mon"}, Start: "01:00", End: "04:00", Multiplier: 2},
		{Days: []string{"wed"}, Start: "05:00", End: "06:00", Multiplier: 1.5},
	}
	windowsStartChanged := []catalog.PriceWindow{
		{Days: []string{"mon", "tue"}, Start: "02:00", End: "04:00", Multiplier: 2},
		{Days: []string{"wed"}, Start: "05:00", End: "06:00", Multiplier: 1.5},
	}
	windowsMultiplierChanged := []catalog.PriceWindow{
		{Days: []string{"mon", "tue"}, Start: "01:00", End: "04:00", Multiplier: 2.5},
		{Days: []string{"wed"}, Start: "05:00", End: "06:00", Multiplier: 1.5},
	}

	run := func(t *testing.T, plans []catalog.Plan, a, b catalog.Offering) int {
		t.Helper()
		in := buildInput(plans,
			[]catalog.Model{{ID: "m-a", Name: "A"}, {ID: "m-b", Name: "B"}},
			[]catalog.Offering{a, b}, nil, workload)
		return len(filterTrapWarnings(DetectTraps(in), TrapRuleSamePriceLowerAllowance))
	}

	t.Run("cache_read nil equals explicit input", func(t *testing.T) {
		a := makeOffering("p/a", "m-a", 1, 2, nil, floatPtr(10), nil)
		b := makeOffering("p/b", "m-b", 1, 2, floatPtr(1), floatPtr(100), []catalog.PriceWindow{})
		if got := run(t, []catalog.Plan{plan}, a, b); got != 1 {
			t.Errorf("warnings = %d, want 1", got)
		}
	})
	t.Run("ratio exactly 0.5 warns", func(t *testing.T) {
		a := makeOffering("p/a", "m-a", 1, 2, floatPtr(1), floatPtr(50), nil)
		b := makeOffering("p/b", "m-b", 1, 2, floatPtr(1), floatPtr(100), nil)
		if got := run(t, []catalog.Plan{plan}, a, b); got != 1 {
			t.Errorf("warnings = %d, want 1", got)
		}
	})
	noWarnCases := []struct {
		name string
		a, b catalog.Offering
	}{
		{
			name: "equal allowance",
			a:    makeOffering("p/a", "m-a", 1, 2, floatPtr(1), floatPtr(100), nil),
			b:    makeOffering("p/b", "m-b", 1, 2, floatPtr(1), floatPtr(100), nil),
		},
		{
			name: "ratio above 0.5",
			a:    makeOffering("p/a", "m-a", 1, 2, floatPtr(1), floatPtr(60), nil),
			b:    makeOffering("p/b", "m-b", 1, 2, floatPtr(1), floatPtr(100), nil),
		},
		{
			name: "input differs",
			a:    makeOffering("p/a", "m-a", 1, 2, floatPtr(1), floatPtr(10), nil),
			b:    makeOffering("p/b", "m-b", 1.1, 2, floatPtr(1.1), floatPtr(100), nil),
		},
		{
			name: "output differs",
			a:    makeOffering("p/a", "m-a", 1, 2, floatPtr(1), floatPtr(10), nil),
			b:    makeOffering("p/b", "m-b", 1, 2.1, floatPtr(1), floatPtr(100), nil),
		},
		{
			name: "effective cache_read differs",
			a:    makeOffering("p/a", "m-a", 1, 2, nil, floatPtr(10), nil),
			b:    makeOffering("p/b", "m-b", 1, 2, floatPtr(0.5), floatPtr(100), nil),
		},
		{
			name: "window count differs",
			a:    makeOffering("p/a", "m-a", 1, 2, floatPtr(1), floatPtr(10), nil),
			b:    makeOffering("p/b", "m-b", 1, 2, floatPtr(1), floatPtr(100), windowsA[:1]),
		},
		{
			name: "window order differs",
			a:    makeOffering("p/a", "m-a", 1, 2, floatPtr(1), floatPtr(10), windowsA),
			b:    makeOffering("p/b", "m-b", 1, 2, floatPtr(1), floatPtr(100), windowsReordered),
		},
		{
			name: "window days order differs",
			a:    makeOffering("p/a", "m-a", 1, 2, floatPtr(1), floatPtr(10), windowsA),
			b:    makeOffering("p/b", "m-b", 1, 2, floatPtr(1), floatPtr(100), windowsDaysChanged),
		},
		{
			name: "window start differs",
			a:    makeOffering("p/a", "m-a", 1, 2, floatPtr(1), floatPtr(10), windowsA),
			b:    makeOffering("p/b", "m-b", 1, 2, floatPtr(1), floatPtr(100), windowsStartChanged),
		},
		{
			name: "window multiplier differs",
			a:    makeOffering("p/a", "m-a", 1, 2, floatPtr(1), floatPtr(10), windowsA),
			b:    makeOffering("p/b", "m-b", 1, 2, floatPtr(1), floatPtr(100), windowsMultiplierChanged),
		},
		{
			name: "allowance nil",
			a:    makeOffering("p/a", "m-a", 1, 2, floatPtr(1), nil, nil),
			b:    makeOffering("p/b", "m-b", 1, 2, floatPtr(1), floatPtr(100), nil),
		},
		{
			name: "allowance zero",
			a:    makeOffering("p/a", "m-a", 1, 2, floatPtr(1), floatPtr(0), nil),
			b:    makeOffering("p/b", "m-b", 1, 2, floatPtr(1), floatPtr(100), nil),
		},
	}
	for _, tc := range noWarnCases {
		t.Run(tc.name, func(t *testing.T) {
			if got := run(t, []catalog.Plan{plan}, tc.a, tc.b); got != 0 {
				t.Errorf("warnings = %d, want 0", got)
			}
		})
	}

	t.Run("same offering alone", func(t *testing.T) {
		only := makeOffering("p/a", "m-a", 1, 2, floatPtr(1), floatPtr(10), nil)
		in := buildInput([]catalog.Plan{plan}, []catalog.Model{{ID: "m-a", Name: "A"}},
			[]catalog.Offering{only}, nil, workload)
		if got := len(filterTrapWarnings(DetectTraps(in), TrapRuleSamePriceLowerAllowance)); got != 0 {
			t.Errorf("warnings = %d, want 0", got)
		}
	})
	t.Run("different plans", func(t *testing.T) {
		otherPlan := plan
		otherPlan.ID = "p2"
		a := makeOffering("p/a", "m-a", 1, 2, floatPtr(1), floatPtr(10), nil)
		b := makeOffering("p2/b", "m-b", 1, 2, floatPtr(1), floatPtr(100), nil)
		b.Plan = "p2"
		if got := run(t, []catalog.Plan{plan, otherPlan}, a, b); got != 0 {
			t.Errorf("warnings = %d, want 0", got)
		}
	})
	t.Run("PAYG plan", func(t *testing.T) {
		a := makeOffering("p/a", "m-a", 1, 2, floatPtr(1), floatPtr(10), nil)
		b := makeOffering("p/b", "m-b", 1, 2, floatPtr(1), floatPtr(100), nil)
		if got := run(t, []catalog.Plan{paygPlan}, a, b); got != 0 {
			t.Errorf("warnings = %d, want 0", got)
		}
	})
}

func TestStickerVsBurnGolden3(t *testing.T) {
	plan := catalog.Plan{
		ID:            "opencode-go",
		Name:          "OpenCode Go",
		PriceUSDMonth: 10,
		Meter:         &catalog.Meter{Limits: []catalog.Limit{{Span: "30d", LimitPct: 100}}},
	}
	task := trapTask("hard", 120000, 20000, 0.5, "strong")
	workload := trapWorkload(task)

	step5 := trapNamedOffering("opencode-go/step-5", "step-5", "Step 5", "opencode-go", 0.5, 3, floatPtr(60))
	step5.PriceSchedule = catalog.PriceSchedule{
		Base: catalog.TokenPrices{Input: 0.5, CacheRead: floatPtr(0.5), Output: 3},
	}
	step5.Variant = "step-5"
	step5.ProviderModelID = "step-5"
	glm53 := trapNamedOffering("opencode-go/glm-5.3", "glm-5.3", "GLM-5.3", "opencode-go", 1.4, 4.4, floatPtr(200))
	glm53.PriceSchedule = catalog.PriceSchedule{
		Base: catalog.TokenPrices{Input: 1.4, CacheRead: floatPtr(0.26), Output: 4.4},
	}

	in := buildInput(
		[]catalog.Plan{plan},
		[]catalog.Model{
			{ID: "step-5", Name: "Step 5"},
			{ID: "glm-5.3", Name: "GLM-5.3"},
		},
		[]catalog.Offering{step5, glm53},
		map[string][]catalog.Evidence{
			"step-5":  {qualityEvidence("Step 5 Preview", "opencode", 35.8, "exact", true)},
			"glm-5.3": trapEvidence(40.1),
		},
		workload,
	)

	warnings := filterTrapWarnings(DetectTraps(in), TrapRuleStickerVsBurn)
	if len(warnings) != 1 {
		t.Fatalf("sticker warnings = %d (%+v), want 1", len(warnings), warnings)
	}
	w := warnings[0]
	if w.PlanID != "opencode-go" || w.OfferingID != "opencode-go/step-5" ||
		w.OtherOfferingID != "opencode-go/glm-5.3" || w.ModelID != "step-5" ||
		w.ModelName != "Step 5" || w.OtherModelID != "glm-5.3" ||
		w.OtherModelName != "GLM-5.3" || w.Task != "hard" || w.OtherPlanID != "" {
		t.Errorf("sticker fields = %+v", w)
	}
	assertNear(t, "sticker list", w.ListCostUSD, 0.12, 1e-12)
	assertNear(t, "sticker other list", w.OtherListCostUSD, 0.1876, 1e-12)
	assertNear(t, "sticker burn pct", w.BurnPct, 0.2, 1e-9)
	assertNear(t, "sticker other burn pct", w.OtherBurnPct, 0.0938, 1e-9)
	assertNear(t, "sticker ratio", w.Ratio, (0.12/60)/(0.1876/200), 1e-12)
	const wantMessage = "sticker vs burn: Step 5 (opencode-go, hard) has lower list $0.12 than GLM-5.3 $0.1876 but higher burn/effective unit cost: 0.2000% vs 0.0938%, 2.1322× higher"
	if w.Message != wantMessage {
		t.Errorf("sticker message = %q, want %q", w.Message, wantMessage)
	}
	if !strings.Contains(w.Message, "burn/effective unit cost") || strings.Contains(w.Message, "cheaper") {
		t.Errorf("sticker message wording = %q", w.Message)
	}
	allMessages := make([]string, 0, len(DetectTraps(in)))
	for _, tw := range DetectTraps(in) {
		allMessages = append(allMessages, tw.Message)
	}
	if strings.Contains(strings.Join(allMessages, "\n"), "cheaper") {
		t.Errorf("trap warnings used forbidden cheaper wording: %v", allMessages)
	}

	result, err := Compute(in)
	if err != nil {
		t.Fatalf("Compute: %v", err)
	}
	if rows := result.RankRows("hard"); len(rows) != 0 {
		t.Errorf("hard eligible rows = %+v, want none (Step 5 unrated, GLM below floor)", rows)
	}
	row := findRankRow(t, result.RankRowsAll("hard"), "opencode-go", "opencode-go/step-5")
	if row.Status != StatusUnrated || row.QualityBand != "" || row.QualityScore != 0 {
		t.Errorf("Step 5 row = %+v, want unrated with no inherited Preview score", row)
	}
	if !hasWarning(result.Warnings, `offering "opencode-go/step-5"`) ||
		!hasWarning(result.Warnings, "Step 5 Preview") ||
		!hasWarning(result.Warnings, "unrated") {
		t.Errorf("Compute warnings = %v, want Step 5 variant mismatch unrated warning", result.Warnings)
	}
}

func TestStickerVsBurnBoundaries(t *testing.T) {
	plan := catalog.Plan{
		ID:            "p",
		Name:          "Plan P",
		PriceUSDMonth: 10,
		Meter:         &catalog.Meter{Limits: []catalog.Limit{{Span: "30d", LimitPct: 100}}},
	}
	payg := catalog.Plan{ID: "p", Name: "PAYG", PriceUSDMonth: 0, Meter: nil, Overage: "payg"}
	task := trapTask("hard", 1_000_000, 0, 0, "standard")
	workload := trapWorkload(task)
	makeOffering := func(id, model string, input float64, allowance *float64) catalog.Offering {
		return trapNamedOffering(id, model, strings.ToUpper(id), "p", input, 0, allowance)
	}
	run := func(t *testing.T, plan catalog.Plan, a, b catalog.Offering) []TrapWarning {
		t.Helper()
		in := buildInput([]catalog.Plan{plan},
			[]catalog.Model{{ID: a.Model, Name: a.ID}, {ID: b.Model, Name: b.ID}},
			[]catalog.Offering{a, b}, nil, workload)
		return filterTrapWarnings(DetectTraps(in), TrapRuleStickerVsBurn)
	}

	t.Run("lower list higher burn on second offering", func(t *testing.T) {
		a := makeOffering("p/a", "m-a", 2, floatPtr(30)) // list 2, burn .0667%
		b := makeOffering("p/b", "m-b", 1, floatPtr(10)) // list 1, burn .1%
		warnings := run(t, plan, a, b)
		if len(warnings) != 1 || warnings[0].OfferingID != "p/b" {
			t.Fatalf("warnings = %+v, want one warning with p/b as main", warnings)
		}
	})
	noWarn := []struct {
		name string
		a, b catalog.Offering
	}{
		{
			name: "equal list",
			a:    makeOffering("p/a", "m-a", 1, floatPtr(10)),
			b:    makeOffering("p/b", "m-b", 1, floatPtr(100)),
		},
		{
			name: "equal burn",
			a:    makeOffering("p/a", "m-a", 1, floatPtr(10)),
			b:    makeOffering("p/b", "m-b", 2, floatPtr(20)),
		},
		{
			name: "lower list also lower burn",
			a:    makeOffering("p/a", "m-a", 1, floatPtr(10)),
			b:    makeOffering("p/b", "m-b", 2, floatPtr(10)),
		},
		{
			name: "unmetered allowance nil",
			a:    makeOffering("p/a", "m-a", 2, floatPtr(30)),
			b:    makeOffering("p/b", "m-b", 1, nil),
		},
		{
			name: "unmetered allowance zero",
			a:    makeOffering("p/a", "m-a", 2, floatPtr(30)),
			b:    makeOffering("p/b", "m-b", 1, floatPtr(0)),
		},
	}
	for _, tc := range noWarn {
		t.Run(tc.name, func(t *testing.T) {
			if warnings := run(t, plan, tc.a, tc.b); len(warnings) != 0 {
				t.Errorf("warnings = %+v, want none", warnings)
			}
		})
	}
	t.Run("PAYG skipped", func(t *testing.T) {
		a := makeOffering("p/a", "m-a", 2, floatPtr(30))
		b := makeOffering("p/b", "m-b", 1, floatPtr(10))
		if warnings := run(t, payg, a, b); len(warnings) != 0 {
			t.Errorf("warnings = %+v, want none", warnings)
		}
	})
}

func TestDominatedOfferingMatrix(t *testing.T) {
	plan := catalog.Plan{
		ID:            "p",
		Name:          "Plan P",
		PriceUSDMonth: 10,
		Meter:         &catalog.Meter{Limits: []catalog.Limit{{Span: "30d", LimitPct: 100}}},
	}
	payg := catalog.Plan{ID: "p", Name: "PAYG", PriceUSDMonth: 0, Meter: nil, Overage: "payg"}
	task := trapTask("hard", 1_000_000, 0, 0, "standard")
	workload := trapWorkload(task)

	offering := func(id, model string, input float64, allowance float64) catalog.Offering {
		o := trapNamedOffering(id, model, model, "p", input, 0, floatPtr(allowance))
		return o
	}
	models := func(ids ...string) []catalog.Model {
		out := make([]catalog.Model, 0, len(ids))
		for _, id := range ids {
			out = append(out, catalog.Model{ID: id, Name: id})
		}
		return out
	}
	run := func(t *testing.T, p catalog.Plan, offerings []catalog.Offering, evidence map[string][]catalog.Evidence, w catalog.Workload) []TrapWarning {
		t.Helper()
		ids := make([]string, 0, len(offerings))
		for _, o := range offerings {
			ids = append(ids, o.Model)
		}
		in := buildInput([]catalog.Plan{p}, models(ids...), offerings, evidence, w)
		return filterTrapWarnings(DetectTraps(in), TrapRuleDominatedOffering)
	}

	t.Run("strict list dominance", func(t *testing.T) {
		a := offering("p/a", "ma", 2, 100)
		b := offering("p/b", "mb", 1, 100)
		warnings := run(t, plan, []catalog.Offering{a, b}, map[string][]catalog.Evidence{
			"ma": trapEvidence(40), "mb": trapEvidence(40),
		}, workload)
		if len(warnings) != 1 {
			t.Fatalf("warnings = %d (%+v), want 1", len(warnings), warnings)
		}
		w := warnings[0]
		if w.PlanID != "p" || w.OfferingID != "p/a" || w.OtherOfferingID != "p/b" ||
			w.ModelID != "ma" || w.ModelName != "ma" || w.OtherModelID != "mb" ||
			w.OtherModelName != "mb" || w.Task != "" || w.Reason != "" || w.OtherPlanID != "" {
			t.Errorf("dominated fields = %+v", w)
		}
		const wantMessage = "dominated offering: ma (p) is dominated by mb by time-weighted list cost, allowance, and quality band across all task profiles; kept in catalog"
		if w.Message != wantMessage {
			t.Errorf("dominated message = %q, want %q", w.Message, wantMessage)
		}
	})

	t.Run("identical offerings do not dominate each other", func(t *testing.T) {
		a := offering("p/a", "ma", 1, 100)
		b := offering("p/b", "mb", 1, 100)
		warnings := run(t, plan, []catalog.Offering{a, b}, map[string][]catalog.Evidence{
			"ma": trapEvidence(40), "mb": trapEvidence(40),
		}, workload)
		if len(warnings) != 0 {
			t.Errorf("warnings = %+v, want none", warnings)
		}
	})

	t.Run("single task failure blocks dominance", func(t *testing.T) {
		taskOutput := trapTask("output", 0, 1_000_000, 0, "standard")
		taskInput := trapTask("input", 1_000_000, 0, 0, "standard")
		a := trapNamedOffering("p/a", "ma", "ma", "p", 1, 2, floatPtr(100))
		b := trapNamedOffering("p/b", "mb", "mb", "p", 2, 1, floatPtr(100))
		warnings := run(t, plan, []catalog.Offering{a, b}, map[string][]catalog.Evidence{
			"ma": trapEvidence(40), "mb": trapEvidence(40),
		}, trapWorkload(taskOutput, taskInput))
		if len(warnings) != 0 {
			t.Errorf("warnings = %+v, want none when one task fails", warnings)
		}
	})

	t.Run("allowance failure blocks dominance", func(t *testing.T) {
		a := offering("p/a", "ma", 2, 100)
		b := offering("p/b", "mb", 1, 50)
		warnings := run(t, plan, []catalog.Offering{a, b}, map[string][]catalog.Evidence{
			"ma": trapEvidence(40), "mb": trapEvidence(40),
		}, workload)
		if len(warnings) != 0 {
			t.Errorf("warnings = %+v, want none when allowance is lower", warnings)
		}
	})

	t.Run("both unrated can be dominated via strict list", func(t *testing.T) {
		a := offering("p/a", "ma", 2, 100)
		b := offering("p/b", "mb", 1, 100)
		warnings := run(t, plan, []catalog.Offering{a, b}, nil, workload)
		if len(warnings) != 1 || warnings[0].OfferingID != "p/a" || warnings[0].OtherOfferingID != "p/b" {
			t.Errorf("warnings = %+v, want p/a dominated by p/b", warnings)
		}
	})

	t.Run("both unrated equal no strict band improvement", func(t *testing.T) {
		a := offering("p/a", "ma", 1, 100)
		b := offering("p/b", "mb", 1, 100)
		warnings := run(t, plan, []catalog.Offering{a, b}, nil, workload)
		if len(warnings) != 0 {
			t.Errorf("warnings = %+v, want none (both unrated uses no strict band)", warnings)
		}
	})

	t.Run("unrated dominated by matched via strict band", func(t *testing.T) {
		a := offering("p/a", "ma", 1, 100)
		b := offering("p/b", "mb", 1, 100)
		warnings := run(t, plan, []catalog.Offering{a, b}, map[string][]catalog.Evidence{
			"mb": trapEvidence(40),
		}, workload)
		if len(warnings) != 1 || warnings[0].OfferingID != "p/a" || warnings[0].OtherOfferingID != "p/b" {
			t.Errorf("warnings = %+v, want unrated p/a dominated by matched p/b", warnings)
		}
	})

	t.Run("matched not dominated by unrated", func(t *testing.T) {
		a := offering("p/a", "ma", 2, 100)
		b := offering("p/b", "mb", 1, 100)
		warnings := run(t, plan, []catalog.Offering{a, b}, map[string][]catalog.Evidence{
			"ma": trapEvidence(40),
		}, workload)
		if len(warnings) != 0 {
			t.Errorf("warnings = %+v, want none (unrated B cannot dominate matched A)", warnings)
		}
	})

	t.Run("matched band ordering", func(t *testing.T) {
		standard := offering("p/standard", "ms", 1, 100)
		strong := offering("p/strong", "mt", 1, 100)
		higher := run(t, plan, []catalog.Offering{standard, strong}, map[string][]catalog.Evidence{
			"ms": trapEvidence(40), "mt": trapEvidence(50),
		}, workload)
		if len(higher) != 1 || higher[0].OfferingID != "p/standard" || higher[0].OtherOfferingID != "p/strong" {
			t.Errorf("warnings = %+v, want standard dominated by strong via band", higher)
		}
		stronger := offering("p/stronger", "ms2", 2, 50)
		weaker := offering("p/weaker", "mw2", 1, 100)
		lower := run(t, plan, []catalog.Offering{stronger, weaker}, map[string][]catalog.Evidence{
			"ms2": trapEvidence(50), "mw2": trapEvidence(40),
		}, workload)
		if len(lower) != 0 {
			t.Errorf("warnings = %+v, want none when B band is worse", lower)
		}
		sameBandA := offering("p/sa", "msa", 1, 100)
		sameBandB := offering("p/sb", "msb", 1, 100)
		sameBand := run(t, plan, []catalog.Offering{sameBandA, sameBandB}, map[string][]catalog.Evidence{
			"msa": trapEvidence(40), "msb": trapEvidence(41),
		}, workload)
		if len(sameBand) != 0 {
			t.Errorf("warnings = %+v, want none for same band index without other strict improvement", sameBand)
		}
	})

	t.Run("multiple dominators pick lexicographically smallest offering id", func(t *testing.T) {
		dominated := offering("p/zzz", "mdom", 3, 50)
		bz := offering("p/z", "mz", 2, 100)
		ba := offering("p/aa", "mba", 2, 100)
		warnings := run(t, plan, []catalog.Offering{dominated, bz, ba}, map[string][]catalog.Evidence{
			"mdom": trapEvidence(40), "mz": trapEvidence(50), "mba": trapEvidence(50),
		}, workload)
		if len(warnings) != 1 {
			t.Fatalf("warnings = %d (%+v), want 1", len(warnings), warnings)
		}
		if warnings[0].OfferingID != "p/zzz" || warnings[0].OtherOfferingID != "p/aa" {
			t.Errorf("dominator = %q for %q, want p/aa", warnings[0].OtherOfferingID, warnings[0].OfferingID)
		}
	})

	t.Run("metered requirement and allowance requirement", func(t *testing.T) {
		a := offering("p/a", "ma", 2, 100)
		b := offering("p/b", "mb", 1, 100)
		if warnings := run(t, payg, []catalog.Offering{a, b}, map[string][]catalog.Evidence{
			"ma": trapEvidence(40), "mb": trapEvidence(40),
		}, workload); len(warnings) != 0 {
			t.Errorf("PAYG warnings = %+v, want none", warnings)
		}
		unmetered := trapNamedOffering("p/c", "mc", "mc", "p", 1, 0, nil)
		if warnings := run(t, plan, []catalog.Offering{a, unmetered}, map[string][]catalog.Evidence{
			"ma": trapEvidence(40),
		}, workload); len(warnings) != 0 {
			t.Errorf("nil allowance warnings = %+v, want none", warnings)
		}
	})
}

func TestGoPlusUnitValueGolden4(t *testing.T) {
	goPlan := catalog.Plan{
		ID:            "opencode-go",
		Name:          "OpenCode Go",
		PriceUSDMonth: 10,
		Meter:         &catalog.Meter{Limits: []catalog.Limit{{Span: "30d", LimitPct: 100}}},
	}
	plusPlan := catalog.Plan{
		ID:            "opencode-go-plus",
		Name:          "Go Plus",
		PriceUSDMonth: 40,
		Meter:         &catalog.Meter{Limits: []catalog.Limit{{Span: "30d", LimitPct: 100}}},
	}
	task := trapTask("hard", 1_000_000, 0, 0, "standard")
	workload := trapWorkload(task)

	o := func(id, model, plan string, allowance *float64) catalog.Offering {
		off := trapNamedOffering(id, model, model, plan, 1, 0, allowance)
		off.Variant = model
		return off
	}
	models := []catalog.Model{
		{ID: "m-half", Name: "Half Model"},
		{ID: "m-threequarter", Name: "Three Quarter"},
		{ID: "m-equal", Name: "Equal Model"},
		{ID: "m-plus-missing", Name: "Plus Missing"},
		{ID: "m-go-missing", Name: "Go Missing"},
		{ID: "m-nil-plus", Name: "Nil Plus"},
		{ID: "m-zero-plus", Name: "Zero Plus"},
		{ID: "m-promo", Name: "Promo Pair"},
		{ID: "m-multi", Name: "Multi Offering"},
	}
	offerings := []catalog.Offering{
		o("opencode-go/m-half", "m-half", "opencode-go", floatPtr(100)),
		o("opencode-go-plus/m-half", "m-half", "opencode-go-plus", floatPtr(200)),
		o("opencode-go/m-threequarter", "m-threequarter", "opencode-go", floatPtr(100)),
		o("opencode-go-plus/m-threequarter", "m-threequarter", "opencode-go-plus", floatPtr(300)),
		o("opencode-go/m-equal", "m-equal", "opencode-go", floatPtr(100)),
		o("opencode-go-plus/m-equal", "m-equal", "opencode-go-plus", floatPtr(400)),
		o("opencode-go/m-plus-missing", "m-plus-missing", "opencode-go", floatPtr(100)),
		o("opencode-go-plus/m-go-missing", "m-go-missing", "opencode-go-plus", floatPtr(100)),
		o("opencode-go/m-nil-plus", "m-nil-plus", "opencode-go", floatPtr(100)),
		o("opencode-go-plus/m-nil-plus", "m-nil-plus", "opencode-go-plus", nil),
		o("opencode-go/m-zero-plus", "m-zero-plus", "opencode-go", floatPtr(100)),
		o("opencode-go-plus/m-zero-plus", "m-zero-plus", "opencode-go-plus", floatPtr(0)),
		o("opencode-go/m-promo", "m-promo", "opencode-go", floatPtr(100)),
		o("opencode-go-plus/m-promo", "m-promo", "opencode-go-plus", floatPtr(200)),
		o("opencode-go/z-multi", "m-multi", "opencode-go", floatPtr(100)),
		o("opencode-go/a-multi", "m-multi", "opencode-go", floatPtr(200)),
		o("opencode-go-plus/z-multi", "m-multi", "opencode-go-plus", floatPtr(300)),
		o("opencode-go-plus/a-multi", "m-multi", "opencode-go-plus", floatPtr(250)),
	}
	for i := range offerings {
		if offerings[i].Model == "m-promo" {
			if offerings[i].Plan == "opencode-go" {
				offerings[i].Promo = true
			} else {
				offerings[i].TrainOnData = true
			}
		}
	}
	in := buildInput([]catalog.Plan{goPlan, plusPlan}, models, offerings, nil, workload)
	warnings := filterTrapWarnings(DetectTraps(in), TrapRuleGoPlusUnitValue)
	byModel := make(map[string]TrapWarning)
	for _, w := range warnings {
		byModel[w.ModelID] = w
	}
	if len(warnings) != 4 {
		t.Fatalf("go_plus warnings = %d (%+v), want 4", len(warnings), warnings)
	}
	if _, ok := byModel["m-equal"]; ok {
		t.Error("1.0× Go Plus pair must not warn")
	}
	if _, ok := byModel["m-plus-missing"]; ok {
		t.Error("missing Go Plus offering must not warn")
	}
	if _, ok := byModel["m-go-missing"]; ok {
		t.Error("missing Go offering must not warn")
	}
	if _, ok := byModel["m-nil-plus"]; ok {
		t.Error("nil Plus allowance must not warn")
	}
	if _, ok := byModel["m-zero-plus"]; ok {
		t.Error("zero Plus allowance must not warn")
	}
	if _, ok := byModel["m-promo"]; !ok {
		t.Error("promo/train_on_data pair with positive allowances must still participate")
	}

	half, ok := byModel["m-half"]
	if !ok {
		t.Fatal("missing 0.5× warning")
	}
	if half.PlanID != "opencode-go-plus" || half.OtherPlanID != "opencode-go" ||
		half.OfferingID != "opencode-go-plus/m-half" || half.OtherOfferingID != "opencode-go/m-half" ||
		half.ModelID != "m-half" || half.ModelName != "Half Model" ||
		half.OtherModelID != "m-half" || half.OtherModelName != "Half Model" ||
		half.Task != "" || half.Reason != "" {
		t.Errorf("half warning fields = %+v", half)
	}
	assertNear(t, "half ratio", half.Ratio, 0.5, 1e-12)
	assertNear(t, "half plus unit", half.UnitAllowanceUSD, 5, 1e-12)
	assertNear(t, "half go unit", half.OtherUnitAllowanceUSD, 10, 1e-12)
	assertNear(t, "half plus allowance", half.AllowanceUSD, 200, 1e-12)
	assertNear(t, "half go allowance", half.OtherAllowanceUSD, 100, 1e-12)
	const halfMessage = "Go Plus unit value: Half Model Go Plus unit allowance is 0.5× Go ($5 vs $10 per plan dollar; allowance $200 vs $100)"
	if half.Message != halfMessage {
		t.Errorf("half message = %q, want %q", half.Message, halfMessage)
	}

	three, ok := byModel["m-threequarter"]
	if !ok {
		t.Fatal("missing 0.75× warning")
	}
	assertNear(t, "threequarter ratio", three.Ratio, 0.75, 1e-12)
	const threeMessage = "Go Plus unit value: Three Quarter Go Plus unit allowance is 0.75× Go ($7.5 vs $10 per plan dollar; allowance $300 vs $100)"
	if three.Message != threeMessage {
		t.Errorf("threequarter message = %q, want %q", three.Message, threeMessage)
	}

	multi, ok := byModel["m-multi"]
	if !ok {
		t.Fatal("missing multi-offering warning")
	}
	if multi.OtherOfferingID != "opencode-go/a-multi" || multi.OfferingID != "opencode-go-plus/a-multi" {
		t.Errorf("multi-offering pair = %s -> %s, want lexicographically first a-multi pair",
			multi.OtherOfferingID, multi.OfferingID)
	}
	assertNear(t, "multi ratio", multi.Ratio, 6.25/20, 1e-12)

	all := DetectTraps(in)
	flagReasons := map[string]string{}
	for _, w := range filterTrapWarnings(all, TrapRuleOfferingFlag) {
		flagReasons[w.OfferingID] = w.Reason
	}
	if flagReasons["opencode-go/m-promo"] != "promo" {
		t.Errorf("promo offering flag = %q, want promo", flagReasons["opencode-go/m-promo"])
	}
	if flagReasons["opencode-go-plus/m-promo"] != "training" {
		t.Errorf("training offering flag = %q, want training", flagReasons["opencode-go-plus/m-promo"])
	}

	t.Run("plan prices must be positive", func(t *testing.T) {
		zeroGo := goPlan
		zeroGo.PriceUSDMonth = 0
		zeroPlus := plusPlan
		zeroPlus.PriceUSDMonth = 0
		small := []catalog.Offering{
			o("opencode-go/m-half", "m-half", "opencode-go", floatPtr(100)),
			o("opencode-go-plus/m-half", "m-half", "opencode-go-plus", floatPtr(200)),
		}
		for _, plans := range [][]catalog.Plan{{zeroGo, plusPlan}, {goPlan, zeroPlus}} {
			zi := buildInput(plans, []catalog.Model{{ID: "m-half", Name: "Half Model"}},
				small, nil, workload)
			if got := filterTrapWarnings(DetectTraps(zi), TrapRuleGoPlusUnitValue); len(got) != 0 {
				t.Errorf("non-positive plan price warnings = %+v, want none", got)
			}
		}
	})
}

func TestOfferingFlagPriorityAndSingleWarning(t *testing.T) {
	metered := catalog.Plan{
		ID:            "p",
		Name:          "Plan P",
		PriceUSDMonth: 10,
		Meter:         &catalog.Meter{Limits: []catalog.Limit{{Span: "30d", LimitPct: 100}}},
	}
	payg := catalog.Plan{ID: "payg", Name: "PAYG", PriceUSDMonth: 0, Meter: nil, Overage: "payg"}
	makeOffering := func(id, model, plan string, allowance *float64, promo, train bool) catalog.Offering {
		off := trapNamedOffering(id, model, model, plan, 1, 0, allowance)
		off.Promo = promo
		off.TrainOnData = train
		return off
	}
	offerings := []catalog.Offering{
		makeOffering("p/promo-both", "m-promo", "p", nil, true, true),
		makeOffering("p/train", "m-train", "p", nil, false, true),
		makeOffering("p/unmetered-nil", "m-unmetered-nil", "p", nil, false, false),
		makeOffering("p/unmetered-zero", "m-unmetered-zero", "p", floatPtr(0), false, false),
		makeOffering("p/normal", "m-normal", "p", floatPtr(100), false, false),
		makeOffering("payg/nil", "m-payg-nil", "payg", nil, false, false),
		makeOffering("payg/promo", "m-payg-promo", "payg", nil, true, true),
	}
	models := []catalog.Model{}
	for _, off := range offerings {
		models = append(models, catalog.Model{ID: off.Model, Name: off.Model})
	}
	workload := trapWorkload(
		trapTask("daily", 1_000_000, 0, 0, "standard"),
		trapTask("hard", 1_000_000, 0, 0, "standard"),
	)
	in := buildInput([]catalog.Plan{metered, payg}, models, offerings, nil, workload)
	warnings := filterTrapWarnings(DetectTraps(in), TrapRuleOfferingFlag)
	if len(warnings) != 5 {
		t.Fatalf("offering flag warnings = %d (%+v), want 5", len(warnings), warnings)
	}
	want := map[string]string{
		"p/promo-both":     "promo",
		"p/train":          "training",
		"p/unmetered-nil":  "unmetered",
		"p/unmetered-zero": "unmetered",
		"payg/promo":       "promo",
	}
	seen := map[string]int{}
	for _, w := range warnings {
		seen[w.OfferingID]++
		if wantReason, ok := want[w.OfferingID]; !ok || w.Reason != wantReason {
			t.Errorf("offering flag %s reason = %q, want %q", w.OfferingID, w.Reason, wantReason)
		}
		if w.Task != "" || w.OtherOfferingID != "" || w.OtherPlanID != "" ||
			w.OtherModelID != "" || w.OtherModelName != "" {
			t.Errorf("offering flag fields must be empty for non-primary fields: %+v", w)
		}
		wantMessage := "offering flag: " + w.OfferingID + " (" + w.ModelName + ") is " + w.Reason + "; excluded from automatic assignment"
		if w.Message != wantMessage {
			t.Errorf("offering flag message = %q, want %q", w.Message, wantMessage)
		}
	}
	for offeringID, count := range seen {
		if count != 1 {
			t.Errorf("offering flag %s emitted %d times across two tasks, want 1", offeringID, count)
		}
	}
	for _, hidden := range []string{"p/normal", "payg/nil"} {
		if seen[hidden] != 0 {
			t.Errorf("offering %s unexpectedly flagged", hidden)
		}
	}
}

func TestSharedFixtureTrapWarningsOrderAndStability(t *testing.T) {
	in := loadFixtureInput(t)
	fresh := loadFixtureInput(t)
	warnings := DetectTraps(in)
	if !reflect.DeepEqual(in, fresh) {
		t.Fatalf("DetectTraps mutated input")
	}
	if !reflect.DeepEqual(warnings, DetectTraps(in)) {
		t.Fatalf("DetectTraps is not deterministic")
	}
	wantMessages := []string{
		"sticker vs burn: GLM-5.3-Flash (opencode-go, hard) has lower list $0.0208 than DeepSeek V4.1 Flash $0.0212 but higher burn/effective unit cost: 0.0347% vs 0.0212%, 1.6368× higher",
		"dominated offering: MiniMax-M3 (opencode-go) is dominated by DeepSeek V4.1 Flash by time-weighted list cost, allowance, and quality band across all task profiles; kept in catalog",
		"Go Plus unit value: DeepSeek V4.1 Flash Go Plus unit allowance is 0.5× Go ($5 vs $10 per plan dollar; allowance $200 vs $100)",
		"Go Plus unit value: GLM-5.3 Go Plus unit allowance is 0.5× Go ($10 vs $20 per plan dollar; allowance $400 vs $200)",
		"Go Plus unit value: Kimi K3.1 Pro Go Plus unit allowance is 0.5× Go ($3 vs $6 per plan dollar; allowance $120 vs $60)",
	}
	if len(warnings) != len(wantMessages) {
		t.Fatalf("warnings = %d (%+v), want %d", len(warnings), warnings, len(wantMessages))
	}
	wantRules := []string{
		TrapRuleStickerVsBurn,
		TrapRuleDominatedOffering,
		TrapRuleGoPlusUnitValue,
		TrapRuleGoPlusUnitValue,
		TrapRuleGoPlusUnitValue,
	}
	for i, w := range warnings {
		if w.Rule != wantRules[i] {
			t.Errorf("warnings[%d].Rule = %q, want %q", i, w.Rule, wantRules[i])
		}
		if w.Message != wantMessages[i] {
			t.Errorf("warnings[%d].Message = %q, want %q", i, w.Message, wantMessages[i])
		}
	}
	if strings.Contains(strings.Join(wantMessages, "\n"), "cheaper") {
		t.Error("shared fixture trap messages must not contain cheaper")
	}

	resultBefore, err := Compute(in)
	if err != nil {
		t.Fatalf("Compute(fixture): %v", err)
	}
	resultAfter, err := Compute(fresh)
	if err != nil {
		t.Fatalf("Compute(fresh fixture): %v", err)
	}
	if !reflect.DeepEqual(resultBefore, resultAfter) {
		t.Errorf("Compute result differs after DetectTraps")
	}
	rows := resultBefore.RankRowsAll("hard")
	findRankRow(t, rows, "opencode-go", "opencode-go/minimax-m3")
	hardSensitivity := findSensitivity(t, resultBefore, "opencode-go", "hard")
	if len(hardSensitivity.Excluded) == 0 {
		t.Errorf("sensitivity excluded candidates disappeared")
	}
}

func TestSamePriceLowerAllowancePerTaskAndOrdering(t *testing.T) {
	plan := catalog.Plan{
		ID:            "p",
		Name:          "Plan P",
		PriceUSDMonth: 10,
		Meter:         &catalog.Meter{Limits: []catalog.Limit{{Span: "30d", LimitPct: 100}}},
	}
	workload := trapWorkload(
		trapTask("hard", 1_000_000, 0, 0, "standard"),
		trapTask("daily", 1_000_000, 0, 0, "standard"),
	)
	a := trapNamedOffering("p/a", "ma", "Model A", "p", 1, 0, floatPtr(10))
	b := trapNamedOffering("p/b", "mb", "Model B", "p", 1, 0, floatPtr(100))
	in := buildInput([]catalog.Plan{plan},
		[]catalog.Model{{ID: "ma", Name: "Model A"}, {ID: "mb", Name: "Model B"}},
		[]catalog.Offering{a, b}, nil, workload)
	warnings := filterTrapWarnings(DetectTraps(in), TrapRuleSamePriceLowerAllowance)
	if len(warnings) != 2 {
		t.Fatalf("same_price warnings = %d (%+v), want 2", len(warnings), warnings)
	}
	if warnings[0].Task != "daily" || warnings[1].Task != "hard" {
		t.Errorf("task order = %q, %q, want daily then hard", warnings[0].Task, warnings[1].Task)
	}
	for _, w := range warnings {
		wantMessage := "same price, lower allowance: Model A (p, " + w.Task + ") burn 10.000000% vs Model B 1.000000%; allowance $10 vs $100 (10.000×)"
		if w.Message != wantMessage {
			t.Errorf("message = %q, want %q", w.Message, wantMessage)
		}
	}
}
