package domain

import (
	"math"
	"strings"
	"testing"
	"time"

	"quotasim/internal/catalog"
)

func fixtureOffering(t *testing.T, in Input, id string) catalog.Offering {
	t.Helper()
	for _, offering := range in.Offerings.Offerings {
		if offering.ID == id {
			return offering
		}
	}
	t.Fatalf("fixture offering %q not found", id)
	return catalog.Offering{}
}

func fixtureTask(t *testing.T, in Input, name string) catalog.Task {
	t.Helper()
	for _, task := range in.Workload.Tasks {
		if task.Name == name {
			return task
		}
	}
	t.Fatalf("fixture task %q not found", name)
	return catalog.Task{}
}

func assertIntervals(t *testing.T, name string, got, want []WeekInterval) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s = %v, want %v", name, got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("%s[%d] = %v, want %v", name, i, got[i], want[i])
		}
	}
}

func TestProjectActiveHoursReferenceWeek(t *testing.T) {
	referenceMonday := ReferenceWeekMonday()

	t.Run("cross midnight and week wrap", func(t *testing.T) {
		profile := catalog.TimeProfile{
			Timezone: "UTC",
			ActiveHours: []catalog.ActiveHours{
				{Days: []string{"mon"}, Start: "22:00", End: "02:00"},
				{Days: []string{"sun"}, Start: "22:00", End: "02:00"},
			},
		}
		intervals, err := ProjectActiveHours(profile, referenceMonday)
		if err != nil {
			t.Fatalf("ProjectActiveHours: %v", err)
		}
		want := []WeekInterval{
			{Start: 0, End: 120},
			{Start: 1320, End: 1560},
			{Start: 9960, End: 10080},
		}
		assertIntervals(t, "projected intervals", intervals, want)
	})

	t.Run("timezone offset splits across UTC week boundary", func(t *testing.T) {
		profile := catalog.TimeProfile{
			Timezone: "Etc/GMT-8",
			ActiveHours: []catalog.ActiveHours{
				{Days: []string{"mon"}, Start: "06:00", End: "09:00"},
			},
		}
		intervals, err := ProjectActiveHours(profile, referenceMonday)
		if err != nil {
			t.Fatalf("ProjectActiveHours: %v", err)
		}
		// Monday 06:00-09:00 UTC+8 is Sunday 22:00 - Monday 01:00 UTC.
		want := []WeekInterval{
			{Start: 0, End: 60},
			{Start: 9960, End: 10080},
		}
		assertIntervals(t, "projected intervals", intervals, want)
	})

	t.Run("multiple active intervals", func(t *testing.T) {
		profile := catalog.TimeProfile{
			Timezone: "UTC",
			ActiveHours: []catalog.ActiveHours{
				{Days: []string{"mon"}, Start: "09:00", End: "12:00"},
				{Days: []string{"mon"}, Start: "13:00", End: "15:00"},
			},
		}
		intervals, err := ProjectActiveHours(profile, referenceMonday)
		if err != nil {
			t.Fatalf("ProjectActiveHours: %v", err)
		}
		want := []WeekInterval{
			{Start: 540, End: 720},
			{Start: 780, End: 900},
		}
		assertIntervals(t, "projected intervals", intervals, want)
	})
}

func TestPriceWindowSharesSynthetic(t *testing.T) {
	referenceMonday := ReferenceWeekMonday()
	profile := catalog.TimeProfile{
		Timezone: "UTC",
		ActiveHours: []catalog.ActiveHours{
			{Days: []string{"mon"}, Start: "09:00", End: "12:00"},
			{Days: []string{"mon"}, Start: "13:00", End: "15:00"},
		},
	}

	t.Run("partial overlap shares partition profile", func(t *testing.T) {
		offering := catalog.Offering{
			ID: "synthetic",
			PriceSchedule: catalog.PriceSchedule{
				Windows: []catalog.PriceWindow{
					{Days: []string{"mon"}, Start: "09:30", End: "10:30", Multiplier: 2},
					{Days: []string{"mon"}, Start: "14:00", End: "15:00", Multiplier: 3},
				},
			},
		}
		weighting, err := ComputeTimeWeighting(offering, profile, referenceMonday)
		if err != nil {
			t.Fatalf("ComputeTimeWeighting: %v", err)
		}
		if len(weighting.WindowShares) != 2 {
			t.Fatalf("window shares = %v, want 2 entries", weighting.WindowShares)
		}
		assertNear(t, "window 0 share", weighting.WindowShares[0], 0.2, 1e-12)
		assertNear(t, "window 1 share", weighting.WindowShares[1], 0.2, 1e-12)
		assertNear(t, "base share", weighting.BaseShare, 0.6, 1e-12)
		assertNear(t, "effective multiplier", weighting.Multiplier, 1.6, 1e-12)
	})

	t.Run("no windows gives multiplier 1", func(t *testing.T) {
		offering := catalog.Offering{ID: "no-windows"}
		weighting, err := ComputeTimeWeighting(offering, profile, referenceMonday)
		if err != nil {
			t.Fatalf("ComputeTimeWeighting: %v", err)
		}
		if len(weighting.WindowShares) != 0 {
			t.Errorf("window shares = %v, want none", weighting.WindowShares)
		}
		assertNear(t, "base share", weighting.BaseShare, 1, 1e-12)
		assertNear(t, "effective multiplier", weighting.Multiplier, 1, 1e-12)
	})

	t.Run("window crossing midnight wraps week", func(t *testing.T) {
		profile := catalog.TimeProfile{
			Timezone: "UTC",
			ActiveHours: []catalog.ActiveHours{
				{Days: []string{"mon"}, Start: "00:00", End: "03:00"},
			},
		}
		offering := catalog.Offering{
			ID: "cross-midnight",
			PriceSchedule: catalog.PriceSchedule{
				Windows: []catalog.PriceWindow{
					{Days: []string{"sun"}, Start: "22:00", End: "02:00", Multiplier: 2},
				},
			},
		}
		weighting, err := ComputeTimeWeighting(offering, profile, referenceMonday)
		if err != nil {
			t.Fatalf("ComputeTimeWeighting: %v", err)
		}
		assertNear(t, "window share", weighting.WindowShares[0], 2.0/3.0, 1e-12)
		assertNear(t, "base share", weighting.BaseShare, 1.0/3.0, 1e-12)
		assertNear(t, "effective multiplier", weighting.Multiplier, 5.0/3.0, 1e-12)
	})
}

func TestListCostMultiplierAppliesToAllTokenPrices(t *testing.T) {
	profile := catalog.TimeProfile{
		Timezone: "UTC",
		ActiveHours: []catalog.ActiveHours{
			{Days: []string{"mon"}, Start: "09:00", End: "10:00"},
		},
	}
	offering := catalog.Offering{
		ID: "weighted",
		PriceSchedule: catalog.PriceSchedule{
			Base: catalog.TokenPrices{
				Input:     1,
				CacheRead: floatPtr(10),
				Output:    5,
			},
			Windows: []catalog.PriceWindow{
				{Days: []string{"mon"}, Start: "09:00", End: "10:00", Multiplier: 2},
			},
		},
	}
	task := catalog.Task{
		Name:         "mixed",
		InputTokens:  1000,
		OutputTokens: 1000,
		CacheHitRate: 0.5,
	}
	cost, warnings, err := ListCost(offering, task, profile, ReferenceWeekMonday())
	if err != nil {
		t.Fatalf("ListCost: %v", err)
	}
	if len(warnings) != 0 {
		t.Errorf("warnings = %v, want none", warnings)
	}
	// Base cost = (500*1 + 500*10 + 1000*5) / 1e6 = 0.0105; doubled = 0.021.
	assertNear(t, "weighted list cost", cost, 0.021, 1e-12)
}

func TestGoldenTimeProfileFixedOffsets(t *testing.T) {
	referenceMonday := ReferenceWeekMonday()

	t.Run("Etc/GMT+7 weekday 09-18 is off-peak", func(t *testing.T) {
		in := loadFixtureInput(t)
		profile := in.Workload.TimeProfile
		goDeepSeek := fixtureOffering(t, in, "opencode-go/deepseek-v4.1-flash")

		weighting, err := ComputeTimeWeighting(goDeepSeek, profile, referenceMonday)
		if err != nil {
			t.Fatalf("ComputeTimeWeighting: %v", err)
		}
		if len(weighting.WindowShares) != 2 {
			t.Fatalf("window shares = %v, want 2 entries", weighting.WindowShares)
		}
		for _, share := range weighting.WindowShares {
			assertNear(t, "window share", share, 0, 1e-15)
		}
		assertNear(t, "base share", weighting.BaseShare, 1, 1e-15)
		assertNear(t, "effective multiplier", weighting.Multiplier, 1, 1e-15)

		result, err := Compute(in)
		if err != nil {
			t.Fatalf("Compute: %v", err)
		}
		goSetup := setupByPlan(t, result, "opencode-go")
		daily := assignmentByTask(t, goSetup, "daily")
		if daily.ModelID != "deepseek-v4.1-flash" {
			t.Errorf("daily model = %q, want deepseek-v4.1-flash", daily.ModelID)
		}
		assertNear(t, "daily list cost", daily.ListCostUSD, 0.005484, 1e-12)
		assertNear(t, "daily burn pct", daily.BurnPct, 0.005484, 1e-12)
		hard := assignmentByTask(t, goSetup, "hard")
		if hard.ModelID != "kimi-k3.1-pro" {
			t.Errorf("hard model = %q, want kimi-k3.1-pro", hard.ModelID)
		}
		assertNear(t, "hard list cost", hard.ListCostUSD, 0.332, 1e-12)
	})

	t.Run("Etc/GMT-8 weekday 09-18 hits both peak windows", func(t *testing.T) {
		in := loadFixtureInput(t)
		in.Workload.TimeProfile.Timezone = "Etc/GMT-8"
		profile := in.Workload.TimeProfile
		goDeepSeek := fixtureOffering(t, in, "opencode-go/deepseek-v4.1-flash")
		dailyTask := fixtureTask(t, in, "daily")

		weighting, err := ComputeTimeWeighting(goDeepSeek, profile, referenceMonday)
		if err != nil {
			t.Fatalf("ComputeTimeWeighting: %v", err)
		}
		if len(weighting.WindowShares) != 2 {
			t.Fatalf("window shares = %v, want 2 entries", weighting.WindowShares)
		}
		assertNear(t, "window 0 share", weighting.WindowShares[0], 1.0/3.0, 1e-12)
		assertNear(t, "window 1 share", weighting.WindowShares[1], 4.0/9.0, 1e-12)
		assertNear(t, "base share", weighting.BaseShare, 2.0/9.0, 1e-12)
		assertNear(t, "effective multiplier", weighting.Multiplier, 16.0/9.0, 1e-12)

		deepSeekCost, _, err := ListCost(goDeepSeek, dailyTask, profile, referenceMonday)
		if err != nil {
			t.Fatalf("ListCost: %v", err)
		}
		assertNear(t, "DeepSeek weighted daily list", deepSeekCost, 0.009749333333333333, 1e-12)

		result, err := Compute(in)
		if err != nil {
			t.Fatalf("Compute: %v", err)
		}
		goSetup := setupByPlan(t, result, "opencode-go")
		daily := assignmentByTask(t, goSetup, "daily")
		if daily.ModelID != "glm-5.3-flash" || daily.OfferingID != "opencode-go/glm-5.3-flash" {
			t.Errorf("Go daily assignment = %q (%q), want glm-5.3-flash",
				daily.ModelID, daily.OfferingID)
		}
		assertNear(t, "GLM-5.3-Flash daily list", daily.ListCostUSD, 0.00564, 1e-12)
		assertNear(t, "GLM-5.3-Flash daily burn pct", daily.BurnPct, 0.0094, 1e-12)
		deepSeekBurnPct := 100 * deepSeekCost / *goDeepSeek.AllowanceUSD
		if daily.BurnPct >= deepSeekBurnPct {
			t.Errorf("GLM daily burn pct %.12f >= DeepSeek %.12f, want GLM to win",
				daily.BurnPct, deepSeekBurnPct)
		}

		hard := assignmentByTask(t, goSetup, "hard")
		if hard.ModelID != "kimi-k3.1-pro" {
			t.Errorf("hard model = %q, want kimi-k3.1-pro", hard.ModelID)
		}
		assertNear(t, "hard list cost", hard.ListCostUSD, 0.332, 1e-12)

		// Only Go has the synthetic GLM-5.3-Flash offering in the fixture.
		plusDaily := assignmentByTask(t, setupByPlan(t, result, "opencode-go-plus"), "daily")
		if plusDaily.ModelID != "deepseek-v4.1-flash" {
			t.Errorf("Go Plus daily model = %q, want deepseek-v4.1-flash", plusDaily.ModelID)
		}
		assertNear(t, "Go Plus DeepSeek weighted daily list", plusDaily.ListCostUSD, 0.009749333333333333, 1e-12)
		paygDaily := assignmentByTask(t, setupByPlan(t, result, "opencode-console"), "daily")
		if paygDaily.ModelID != "deepseek-v4.1-flash" {
			t.Errorf("PAYG daily model = %q, want deepseek-v4.1-flash", paygDaily.ModelID)
		}
		assertNear(t, "PAYG DeepSeek daily list (no windows)", paygDaily.ListCostUSD, 0.005484, 1e-12)
	})
}

func TestGoldenVancouverDST(t *testing.T) {
	in := loadFixtureInput(t)
	in.Workload.TimeProfile.Timezone = "America/Vancouver"
	profile := in.Workload.TimeProfile
	goDeepSeek := fixtureOffering(t, in, "opencode-go/deepseek-v4.1-flash")
	dailyTask := fixtureTask(t, in, "daily")

	winterMonday := time.Date(2025, time.December, 15, 0, 0, 0, 0, time.UTC)
	winterWeighting, err := ComputeTimeWeighting(goDeepSeek, profile, winterMonday)
	if err != nil {
		t.Fatalf("ComputeTimeWeighting(winter): %v", err)
	}
	if len(winterWeighting.WindowShares) != 2 {
		t.Fatalf("winter window shares = %v, want 2 entries", winterWeighting.WindowShares)
	}
	assertNear(t, "winter window 0 share", winterWeighting.WindowShares[0], 4.0/45.0, 1e-12)
	assertNear(t, "winter window 1 share", winterWeighting.WindowShares[1], 0, 1e-12)
	assertNear(t, "winter base share", winterWeighting.BaseShare, 41.0/45.0, 1e-12)
	assertNear(t, "winter multiplier", winterWeighting.Multiplier, 49.0/45.0, 1e-12)

	winterCost, _, err := ListCost(goDeepSeek, dailyTask, profile, winterMonday)
	if err != nil {
		t.Fatalf("ListCost(winter): %v", err)
	}
	assertNear(t, "winter DeepSeek daily list", winterCost, 0.005971466666666666, 1e-12)

	summerMonday := time.Date(2025, time.July, 14, 0, 0, 0, 0, time.UTC)
	summerWeighting, err := ComputeTimeWeighting(goDeepSeek, profile, summerMonday)
	if err != nil {
		t.Fatalf("ComputeTimeWeighting(summer): %v", err)
	}
	if len(summerWeighting.WindowShares) != 2 {
		t.Fatalf("summer window shares = %v, want 2 entries", summerWeighting.WindowShares)
	}
	for _, share := range summerWeighting.WindowShares {
		assertNear(t, "summer window share", share, 0, 1e-15)
	}
	assertNear(t, "summer base share", summerWeighting.BaseShare, 1, 1e-15)
	assertNear(t, "summer multiplier", summerWeighting.Multiplier, 1, 1e-15)

	summerCost, _, err := ListCost(goDeepSeek, dailyTask, profile, summerMonday)
	if err != nil {
		t.Fatalf("ListCost(summer): %v", err)
	}
	assertNear(t, "summer DeepSeek daily list", summerCost, 0.005484, 1e-12)

	if math.Abs(winterWeighting.Multiplier-summerWeighting.Multiplier) < 1e-9 {
		t.Error("winter and summer multipliers are identical, want DST difference")
	}
	if math.Abs(winterCost-summerCost) < 1e-9 {
		t.Error("winter and summer list costs are identical, want DST difference")
	}
}

func TestInvalidTimezoneReturnsError(t *testing.T) {
	profile := catalog.TimeProfile{
		Timezone: "Mars/Olympus",
		ActiveHours: []catalog.ActiveHours{
			{Days: []string{"mon"}, Start: "09:00", End: "18:00"},
		},
	}
	if _, err := ProjectActiveHours(profile, ReferenceWeekMonday()); err == nil {
		t.Error("ProjectActiveHours with invalid timezone succeeded, want error")
	}

	in := loadFixtureInput(t)
	in.Workload.TimeProfile.Timezone = "Mars/Olympus"
	if _, err := Compute(in); err == nil || !strings.Contains(err.Error(), "timezone") {
		t.Errorf("Compute with invalid timezone error = %v, want timezone error", err)
	}

	empty := profile
	empty.Timezone = ""
	if _, err := ProjectActiveHours(empty, ReferenceWeekMonday()); err == nil {
		t.Error("ProjectActiveHours with empty timezone succeeded, want error")
	}
}
