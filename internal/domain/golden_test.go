package domain

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"testing"

	"quotasim/internal/catalog"
)

func loadFixtureInput(t *testing.T) Input {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "testdata", "golden", "fixture.yaml"))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	jsonData, err := catalog.YAMLToJSON(data)
	if err != nil {
		t.Fatalf("YAMLToJSON(fixture): %v", err)
	}
	var sections map[string]json.RawMessage
	if err := json.Unmarshal(jsonData, &sections); err != nil {
		t.Fatalf("unmarshal fixture sections: %v", err)
	}

	wrap := func(key string) []byte {
		return []byte(`{"` + key + `":` + string(sections[key]) + `}`)
	}

	plans, err := catalog.LoadPlans(wrap("plans"))
	if err != nil {
		t.Fatalf("LoadPlans(fixture): %v", err)
	}
	models, err := catalog.LoadModels(wrap("models"))
	if err != nil {
		t.Fatalf("LoadModels(fixture): %v", err)
	}
	offerings, err := catalog.LoadOfferings(wrap("offerings"))
	if err != nil {
		t.Fatalf("LoadOfferings(fixture): %v", err)
	}
	quality, err := catalog.LoadQuality(sections["quality"])
	if err != nil {
		t.Fatalf("LoadQuality(fixture): %v", err)
	}
	workload, err := catalog.LoadWorkload(sections["workload"])
	if err != nil {
		t.Fatalf("LoadWorkload(fixture): %v", err)
	}
	return Input{
		Plans:     plans,
		Models:    models,
		Offerings: offerings,
		Quality:   quality,
		Workload:  workload,
	}
}

func setupByPlan(t *testing.T, result *Result, planID string) Setup {
	t.Helper()
	for _, setup := range result.Setups {
		if setup.PlanID == planID {
			return setup
		}
	}
	t.Fatalf("setup for plan %q not found", planID)
	return Setup{}
}

func assignmentByTask(t *testing.T, setup Setup, task string) TaskAssignment {
	t.Helper()
	for _, assignment := range setup.Assignment {
		if assignment.Task == task {
			return assignment
		}
	}
	t.Fatalf("assignment for task %q not found in plan %q", task, setup.PlanID)
	return TaskAssignment{}
}

func assertNear(t *testing.T, name string, got, want, tolerance float64) {
	t.Helper()
	if math.Abs(got-want) > tolerance {
		t.Errorf("%s = %.12f, want %.12f (tolerance %g)", name, got, want, tolerance)
	}
}

func TestGoldenFixtureT03(t *testing.T) {
	in := loadFixtureInput(t)
	result, err := Compute(in)
	if err != nil {
		t.Fatalf("Compute: %v", err)
	}
	if len(result.Setups) != 3 {
		t.Fatalf("setups = %d, want 3", len(result.Setups))
	}

	// List costs and assignments are the same for all three plans on this fixture.
	for _, planID := range []string{"opencode-go", "opencode-go-plus", "opencode-console"} {
		setup := setupByPlan(t, result, planID)
		if !setup.Feasible {
			t.Errorf("plan %q feasible = false, want true", planID)
		}
		daily := assignmentByTask(t, setup, "daily")
		if daily.ModelID != "deepseek-v4.1-flash" || daily.ModelName != "DeepSeek V4.1 Flash" {
			t.Errorf("plan %q daily model = %q (%q), want DeepSeek V4.1 Flash",
				planID, daily.ModelID, daily.ModelName)
		}
		assertNear(t, planID+" daily list cost", daily.ListCostUSD, 0.005484, 1e-12)

		hard := assignmentByTask(t, setup, "hard")
		if hard.ModelID != "kimi-k3.1-pro" || hard.ModelName != "Kimi K3.1 Pro" {
			t.Errorf("plan %q hard model = %q (%q), want Kimi K3.1 Pro",
				planID, hard.ModelID, hard.ModelName)
		}
		assertNear(t, planID+" hard list cost", hard.ListCostUSD, 0.332, 1e-12)
	}

	goSetup := setupByPlan(t, result, "opencode-go")
	assertNear(t, "Go monthly burn pct", goSetup.MonthlyBurnPct, 15.478533333333333, 1e-9)
	if got := fmt.Sprintf("%.4f", goSetup.MonthlyBurnPct); got != "15.4785" {
		t.Errorf("Go monthly burn pct %.4f = %s, want 15.4785", goSetup.MonthlyBurnPct, got)
	}
	if !goSetup.MonthlyFit {
		t.Error("Go monthly fit = false, want true")
	}
	assertNear(t, "Go monthly actual cost", goSetup.ActualCostUSD, 10, 1e-12)

	// burn_fraction vs burn_pct must stay distinct.
	goDaily := assignmentByTask(t, goSetup, "daily")
	assertNear(t, "Go daily burn_fraction", goDaily.BurnFraction, 0.00005484, 1e-15)
	assertNear(t, "Go daily burn_pct", goDaily.BurnPct, 0.005484, 1e-12)
	assertNear(t, "Go daily effective cost", goDaily.EffectiveCostUSD, 0.0005484, 1e-15)

	plusSetup := setupByPlan(t, result, "opencode-go-plus")
	assertNear(t, "Go Plus monthly burn pct", plusSetup.MonthlyBurnPct, 7.739266666666666, 1e-9)
	if got := fmt.Sprintf("%.4f", plusSetup.MonthlyBurnPct); got != "7.7393" {
		t.Errorf("Go Plus monthly burn pct %.4f = %s, want 7.7393", plusSetup.MonthlyBurnPct, got)
	}
	if !plusSetup.MonthlyFit {
		t.Error("Go Plus monthly fit = false, want true")
	}
	assertNear(t, "Go Plus monthly actual cost", plusSetup.ActualCostUSD, 40, 1e-12)

	paygSetup := setupByPlan(t, result, "opencode-console")
	if paygSetup.Metered {
		t.Error("Console PAYG metered = true, want false")
	}
	assertNear(t, "PAYG actual cost", paygSetup.ActualCostUSD, 9.9452, 1e-12)
	if !paygSetup.MonthlyFit {
		t.Error("PAYG fit = false, want treated as fit=yes")
	}
	paygDaily := assignmentByTask(t, paygSetup, "daily")
	paygHard := assignmentByTask(t, paygSetup, "hard")
	wantPaygActual := float64(300)*paygDaily.ListCostUSD + float64(25)*paygHard.ListCostUSD
	assertNear(t, "PAYG sum per_month*list_cost", paygSetup.ActualCostUSD, wantPaygActual, 1e-15)
	assertNear(t, "PAYG daily effective cost", paygDaily.EffectiveCostUSD, 0.005484, 1e-12)

	if result.Verdict.RecommendedSubscription == nil ||
		*result.Verdict.RecommendedSubscription != "opencode-go" {
		t.Errorf("recommended_subscription = %v, want opencode-go",
			result.Verdict.RecommendedSubscription)
	}
	if result.Verdict.CheapestOverall == nil ||
		*result.Verdict.CheapestOverall != "opencode-console" {
		t.Errorf("cheapest_overall = %v, want opencode-console",
			result.Verdict.CheapestOverall)
	}
}
