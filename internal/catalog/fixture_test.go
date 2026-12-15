package catalog

import (
	"encoding/json"
	"testing"
)

func TestFrozenFixtureValid(t *testing.T) {
	sections := fixtureJSONSections(t)

	var clock string
	if err := json.Unmarshal(sections["clock"], &clock); err != nil {
		t.Fatalf("unmarshal fixture clock: %v", err)
	}
	if clock != "2026-12-14T00:00:00Z" {
		t.Errorf("fixture clock = %q, want 2026-12-14T00:00:00Z", clock)
	}

	plans := loadFixturePlans(t)
	models := loadFixtureModels(t)
	offerings := loadFixtureOfferings(t)
	quality := loadFixtureQuality(t)
	workload := loadFixtureWorkload(t)

	// Three plans from SPEC §5.2.
	if len(plans.Plans) != 3 {
		t.Fatalf("fixture plans count = %d, want 3", len(plans.Plans))
	}
	wantPlans := map[string]float64{
		"opencode-go":      10,
		"opencode-go-plus": 40,
		"opencode-console": 0,
	}
	for _, plan := range plans.Plans {
		wantPrice, ok := wantPlans[plan.ID]
		if !ok {
			t.Errorf("unexpected plan id %q", plan.ID)
			continue
		}
		if plan.PriceUSDMonth != wantPrice {
			t.Errorf("plan %q price = %v, want %v", plan.ID, plan.PriceUSDMonth, wantPrice)
		}
		delete(wantPlans, plan.ID)
	}
	if len(wantPlans) != 0 {
		t.Errorf("fixture missing plans: %v", wantPlans)
	}

	// Models needed by SPEC §5.4/§5.5 evidence plus golden #6 GLM-5.3-Flash
	// and golden #5 MiniMax M3 (unrated).
	if len(models.Models) != 5 {
		t.Fatalf("fixture models count = %d, want 5", len(models.Models))
	}

	// Offerings: both golden tasks have an offering under every plan, plus the
	// golden #6 GLM-5.3-Flash Go offering and golden #5 MiniMax M3 Go offering.
	if len(offerings.Offerings) != 11 {
		t.Fatalf("fixture offerings count = %d, want 11", len(offerings.Offerings))
	}
	for _, planID := range []string{"opencode-go", "opencode-go-plus", "opencode-console"} {
		for _, modelID := range []string{"deepseek-v4.1-flash", "kimi-k3.1-pro"} {
			id := planID + "/" + modelID
			offering := findOffering(t, offerings, id)
			if offering.Plan != planID || offering.Model != modelID {
				t.Errorf("offering %q has plan=%q model=%q", id, offering.Plan, offering.Model)
			}
		}
	}

	goDeepSeek := findOffering(t, offerings, "opencode-go/deepseek-v4.1-flash")
	if goDeepSeek.AllowanceUSD == nil || *goDeepSeek.AllowanceUSD != 100 {
		t.Errorf("Go DeepSeek allowance = %v, want 100", goDeepSeek.AllowanceUSD)
	}
	if goDeepSeek.PriceSchedule.Base.Input != 0.15 ||
		goDeepSeek.PriceSchedule.Base.Output != 0.60 ||
		goDeepSeek.PriceSchedule.Base.CacheRead == nil ||
		*goDeepSeek.PriceSchedule.Base.CacheRead != 0.003 {
		t.Errorf("Go DeepSeek base prices = %+v, want SPEC §5.4 values", goDeepSeek.PriceSchedule.Base)
	}
	if len(goDeepSeek.PriceSchedule.Windows) != 2 {
		t.Errorf("Go DeepSeek price windows = %d, want 2", len(goDeepSeek.PriceSchedule.Windows))
	}
	plusDeepSeek := findOffering(t, offerings, "opencode-go-plus/deepseek-v4.1-flash")
	if plusDeepSeek.AllowanceUSD == nil || *plusDeepSeek.AllowanceUSD != 200 {
		t.Errorf("Go Plus DeepSeek allowance = %v, want 200", plusDeepSeek.AllowanceUSD)
	}
	consoleDeepSeek := findOffering(t, offerings, "opencode-console/deepseek-v4.1-flash")
	if consoleDeepSeek.AllowanceUSD != nil {
		t.Errorf("Console DeepSeek allowance = %v, want null", *consoleDeepSeek.AllowanceUSD)
	}
	consoleBase := consoleDeepSeek.PriceSchedule.Base
	goBase := goDeepSeek.PriceSchedule.Base
	if consoleBase.Input != goBase.Input ||
		consoleBase.Output != goBase.Output ||
		consoleBase.CacheRead == nil || goBase.CacheRead == nil ||
		*consoleBase.CacheRead != *goBase.CacheRead {
		t.Errorf("Console DeepSeek base prices = %+v, want Go base prices %+v",
			consoleBase, goBase)
	}
	if len(consoleDeepSeek.PriceSchedule.Windows) != 0 {
		t.Errorf("Console DeepSeek price windows = %d, want 0", len(consoleDeepSeek.PriceSchedule.Windows))
	}

	goKimi := findOffering(t, offerings, "opencode-go/kimi-k3.1-pro")
	if goKimi.AllowanceUSD == nil || *goKimi.AllowanceUSD != 60 {
		t.Errorf("Go Kimi allowance = %v, want 60", goKimi.AllowanceUSD)
	}
	plusKimi := findOffering(t, offerings, "opencode-go-plus/kimi-k3.1-pro")
	if plusKimi.AllowanceUSD == nil || *plusKimi.AllowanceUSD != 120 {
		t.Errorf("Go Plus Kimi allowance = %v, want 120", plusKimi.AllowanceUSD)
	}

	goMiniMax := findOffering(t, offerings, "opencode-go/minimax-m3")
	if goMiniMax.Model != "minimax-m3" || goMiniMax.Plan != "opencode-go" {
		t.Errorf("Go MiniMax M3 offering plan/model = %q/%q, want opencode-go/minimax-m3",
			goMiniMax.Plan, goMiniMax.Model)
	}
	if goMiniMax.AllowanceUSD == nil || *goMiniMax.AllowanceUSD != 60 {
		t.Errorf("Go MiniMax M3 allowance = %v, want 60", goMiniMax.AllowanceUSD)
	}
	miniBase := goMiniMax.PriceSchedule.Base
	if miniBase.Input != 0.3 || miniBase.Output != 1.2 || miniBase.CacheRead == nil ||
		*miniBase.CacheRead != 0.06 {
		t.Errorf("Go MiniMax M3 base prices = %+v, want input=0.3 cache_read=0.06 output=1.2", miniBase)
	}
	if len(goMiniMax.PriceSchedule.Windows) != 0 {
		t.Errorf("Go MiniMax M3 price windows = %d, want 0", len(goMiniMax.PriceSchedule.Windows))
	}
	if goMiniMax.Promo || goMiniMax.TrainOnData || goMiniMax.Contributor {
		t.Errorf("Go MiniMax M3 flags = promo:%v train:%v contrib:%v, want all false",
			goMiniMax.Promo, goMiniMax.TrainOnData, goMiniMax.Contributor)
	}

	// Quality evidence from SPEC §5.5.
	if quality.Benchmark.ID != "aa-coding-agent" || quality.Benchmark.Version != "2.1" {
		t.Errorf("benchmark = %s@%s, want aa-coding-agent@2.1", quality.Benchmark.ID, quality.Benchmark.Version)
	}
	wantBands := []Band{{"frontier", 55}, {"strong", 45}, {"standard", 30}, {"basic", 0}}
	if len(quality.Bands) != len(wantBands) {
		t.Fatalf("bands count = %d, want %d", len(quality.Bands), len(wantBands))
	}
	for i, want := range wantBands {
		if quality.Bands[i] != want {
			t.Errorf("band[%d] = %+v, want %+v", i, quality.Bands[i], want)
		}
	}
	wantScores := map[string]float64{
		"deepseek-v4.1-flash": 36.8,
		"kimi-k3.1-pro":       48.6,
		"glm-5.3":             40.1,
		"glm-5.3-flash":       35.0,
	}
	for modelID, wantScore := range wantScores {
		records := quality.Evidence[modelID]
		wantRecords := 1
		if modelID == "glm-5.3" {
			wantRecords = 2
		}
		if len(records) != wantRecords {
			t.Fatalf("quality evidence %q records = %d, want %d", modelID, len(records), wantRecords)
		}
		var selected *Evidence
		for i := range records {
			if records[i].Selected {
				if selected != nil {
					t.Fatalf("quality evidence %q has multiple selected records", modelID)
				}
				selected = &records[i]
			}
		}
		if selected == nil {
			t.Fatalf("quality evidence %q has no selected record", modelID)
		}
		if selected.Score != wantScore || selected.Match != "exact" {
			t.Errorf("quality evidence %q selected = %+v, want score %v exact", modelID, *selected, wantScore)
		}
		if modelID == "glm-5.3" {
			if selected.Harness != "opencode" {
				t.Errorf("glm-5.3 selected harness = %q, want opencode", selected.Harness)
			}
			var alternate *Evidence
			for i := range records {
				if !records[i].Selected {
					alternate = &records[i]
				}
			}
			if alternate == nil || alternate.Harness == "opencode" || alternate.Score != 46 ||
				alternate.Match != "exact" {
				t.Errorf("glm-5.3 alternate evidence = %+v, want non-opencode exact score 46 unselected", alternate)
			}
		}
	}
	if records, ok := quality.Evidence["minimax-m3"]; ok {
		t.Errorf("quality evidence minimax-m3 = %d records, want none (unrated)", len(records))
	}

	// Workload from SPEC §5.6.
	if workload.Version != 1 {
		t.Errorf("workload version = %d, want 1", workload.Version)
	}
	if workload.TimeProfile.Timezone != "Etc/GMT+7" {
		t.Errorf("timezone = %q, want Etc/GMT+7", workload.TimeProfile.Timezone)
	}
	if len(workload.TimeProfile.ActiveHours) != 1 {
		t.Fatalf("active_hours count = %d, want 1", len(workload.TimeProfile.ActiveHours))
	}
	active := workload.TimeProfile.ActiveHours[0]
	if active.Start != "09:00" || active.End != "18:00" {
		t.Errorf("active hours = %s-%s, want 09:00-18:00", active.Start, active.End)
	}
	daily := findTask(t, workload, "daily")
	if daily.PerMonth != 300 || daily.InputTokens != 40000 || daily.OutputTokens != 6000 ||
		daily.CacheHitRate != 0.7 || daily.QualityFloor != "standard" {
		t.Errorf("daily task = %+v, want SPEC §5.6 values", *daily)
	}
	hard := findTask(t, workload, "hard")
	if hard.PerMonth != 25 || hard.InputTokens != 120000 || hard.OutputTokens != 20000 ||
		hard.CacheHitRate != 0.5 || hard.QualityFloor != "strong" {
		t.Errorf("hard task = %+v, want SPEC §5.6 values", *hard)
	}
	if workload.Peaks == nil {
		t.Fatal("fixture peaks missing")
	}
	if workload.Peaks.FiveHours["daily"] != 12 || workload.Peaks.FiveHours["hard"] != 2 {
		t.Errorf("five_hours peaks = %v, want daily=12 hard=2", workload.Peaks.FiveHours)
	}
	if workload.Peaks.Week["daily"] != 90 || workload.Peaks.Week["hard"] != 8 {
		t.Errorf("week peaks = %v, want daily=90 hard=8", workload.Peaks.Week)
	}
	if workload.Quality.Benchmark != "aa-coding-agent@2.1" {
		t.Errorf("workload quality benchmark = %q, want aa-coding-agent@2.1", workload.Quality.Benchmark)
	}
}
