package catalog

import "testing"

func TestPlansBusinessValidation(t *testing.T) {
	base := loadFixturePlans(t)
	if err := base.Validate(); err != nil {
		t.Fatalf("fixture plans Validate() error: %v", err)
	}
	t.Run("negative_plan_price", func(t *testing.T) {
		doc := loadFixturePlans(t)
		doc.Plans[0].PriceUSDMonth = -1
		if err := doc.Validate(); err == nil {
			t.Fatal("Validate accepted negative plan price")
		}
	})
	t.Run("zero_meter_limit_pct", func(t *testing.T) {
		doc := loadFixturePlans(t)
		doc.Plans[0].Meter.Limits[0].LimitPct = 0
		if err := doc.Validate(); err == nil {
			t.Fatal("Validate accepted non-positive meter limit")
		}
	})
}

func TestModelsBusinessValidation(t *testing.T) {
	base := loadFixtureModels(t)
	if err := base.Validate(); err != nil {
		t.Fatalf("fixture models Validate() error: %v", err)
	}
	doc := loadFixtureModels(t)
	doc.Models[0].Context = -1
	if err := doc.Validate(); err == nil {
		t.Fatal("Validate accepted negative model context")
	}
}

func TestWorkloadBusinessValidation(t *testing.T) {
	base := loadFixtureWorkload(t)
	if err := base.Validate(); err != nil {
		t.Fatalf("fixture workload Validate() error: %v", err)
	}

	cases := []struct {
		name   string
		mutate func(t *testing.T, w *Workload)
	}{
		{
			name: "negative_input_tokens",
			mutate: func(t *testing.T, w *Workload) {
				findTask(t, w, "daily").InputTokens = -1
			},
		},
		{
			name: "negative_output_tokens",
			mutate: func(t *testing.T, w *Workload) {
				findTask(t, w, "daily").OutputTokens = -1
			},
		},
		{
			name: "negative_per_month",
			mutate: func(t *testing.T, w *Workload) {
				findTask(t, w, "daily").PerMonth = -1
			},
		},
		{
			name: "cache_hit_rate_below_zero",
			mutate: func(t *testing.T, w *Workload) {
				findTask(t, w, "daily").CacheHitRate = -0.01
			},
		},
		{
			name: "cache_hit_rate_above_one",
			mutate: func(t *testing.T, w *Workload) {
				findTask(t, w, "daily").CacheHitRate = 1.01
			},
		},
		{
			name: "peak_five_hours_negative",
			mutate: func(t *testing.T, w *Workload) {
				w.Peaks.FiveHours["daily"] = -1
			},
		},
		{
			name: "peak_week_negative",
			mutate: func(t *testing.T, w *Workload) {
				w.Peaks.Week["hard"] = -1
			},
		},
		{
			name: "peak_five_hours_exceeds_per_month",
			mutate: func(t *testing.T, w *Workload) {
				w.Peaks.FiveHours["hard"] = 40
			},
		},
		{
			name: "peak_week_exceeds_per_month",
			mutate: func(t *testing.T, w *Workload) {
				w.Peaks.Week["daily"] = 301
			},
		},
		{
			name: "active_intervals_empty",
			mutate: func(t *testing.T, w *Workload) {
				w.TimeProfile.ActiveHours = nil
			},
		},
		{
			name: "active_duration_zero",
			mutate: func(t *testing.T, w *Workload) {
				w.TimeProfile.ActiveHours[0].End = w.TimeProfile.ActiveHours[0].Start
			},
		},
		{
			name: "unknown_peak_task",
			mutate: func(t *testing.T, w *Workload) {
				w.Peaks.Week["unknown"] = 1
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			doc := loadFixtureWorkload(t)
			tc.mutate(t, doc)
			if err := doc.Validate(); err == nil {
				t.Fatal("Validate accepted invalid workload")
			}
		})
	}
}

func TestOfferingsBusinessValidation(t *testing.T) {
	base := loadFixtureOfferings(t)
	if err := base.Validate(); err != nil {
		t.Fatalf("fixture offerings Validate() error: %v", err)
	}

	const goDeepSeekID = "opencode-go/deepseek-v4.1-flash"
	cases := []struct {
		name   string
		mutate func(t *testing.T, o *Offerings)
	}{
		{
			name: "negative_input_price",
			mutate: func(t *testing.T, o *Offerings) {
				findOffering(t, o, goDeepSeekID).PriceSchedule.Base.Input = -0.01
			},
		},
		{
			name: "negative_cache_read_price",
			mutate: func(t *testing.T, o *Offerings) {
				value := -0.01
				findOffering(t, o, goDeepSeekID).PriceSchedule.Base.CacheRead = &value
			},
		},
		{
			name: "negative_output_price",
			mutate: func(t *testing.T, o *Offerings) {
				findOffering(t, o, goDeepSeekID).PriceSchedule.Base.Output = -0.01
			},
		},
		{
			name: "zero_metered_allowance",
			mutate: func(t *testing.T, o *Offerings) {
				value := 0.0
				findOffering(t, o, goDeepSeekID).AllowanceUSD = &value
			},
		},
		{
			name: "negative_metered_allowance",
			mutate: func(t *testing.T, o *Offerings) {
				value := -1.0
				findOffering(t, o, goDeepSeekID).AllowanceUSD = &value
			},
		},
		{
			name: "zero_multiplier",
			mutate: func(t *testing.T, o *Offerings) {
				findOffering(t, o, goDeepSeekID).PriceSchedule.Windows[0].Multiplier = 0
			},
		},
		{
			name: "negative_multiplier",
			mutate: func(t *testing.T, o *Offerings) {
				findOffering(t, o, goDeepSeekID).PriceSchedule.Windows[0].Multiplier = -1
			},
		},
		{
			name: "overlapping_price_windows",
			mutate: func(t *testing.T, o *Offerings) {
				offering := findOffering(t, o, goDeepSeekID)
				offering.PriceSchedule.Windows = append(offering.PriceSchedule.Windows, PriceWindow{
					Days:       []string{"mon"},
					Start:      "02:00",
					End:        "03:00",
					Multiplier: 2,
				})
			},
		},
		{
			name: "overlapping_cross_midnight_windows",
			mutate: func(t *testing.T, o *Offerings) {
				offering := findOffering(t, o, "opencode-go/kimi-k3.1-pro")
				offering.PriceSchedule.Windows = []PriceWindow{
					{Days: []string{"sun"}, Start: "22:00", End: "02:00", Multiplier: 2},
					{Days: []string{"mon"}, Start: "01:00", End: "03:00", Multiplier: 2},
				}
			},
		},
		{
			name: "zero_duration_price_window",
			mutate: func(t *testing.T, o *Offerings) {
				offering := findOffering(t, o, "opencode-go/kimi-k3.1-pro")
				offering.PriceSchedule.Windows = []PriceWindow{
					{Days: []string{"mon"}, Start: "12:00", End: "12:00", Multiplier: 2},
				}
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			doc := loadFixtureOfferings(t)
			tc.mutate(t, doc)
			if err := doc.Validate(); err == nil {
				t.Fatal("Validate accepted invalid offerings")
			}
		})
	}
}

func TestOfferingAllowsNonOverlappingCrossMidnightWindows(t *testing.T) {
	doc := loadFixtureOfferings(t)
	offering := findOffering(t, doc, "opencode-go/kimi-k3.1-pro")
	offering.PriceSchedule.Windows = []PriceWindow{
		{Days: []string{"mon"}, Start: "22:00", End: "02:00", Multiplier: 2},
		{Days: []string{"wed"}, Start: "01:00", End: "03:00", Multiplier: 2},
	}
	if err := doc.Validate(); err != nil {
		t.Fatalf("Validate rejected non-overlapping cross-midnight windows: %v", err)
	}
}

func TestOfferingAllowsNullCacheRead(t *testing.T) {
	doc := loadFixtureOfferings(t)
	findOffering(t, doc, "opencode-go/deepseek-v4.1-flash").PriceSchedule.Base.CacheRead = nil
	if err := doc.Validate(); err != nil {
		t.Fatalf("Validate rejected null cache_read: %v", err)
	}
}

func TestQualityBusinessValidation(t *testing.T) {
	base := loadFixtureQuality(t)
	if err := base.Validate(); err != nil {
		t.Fatalf("fixture quality Validate() error: %v", err)
	}

	cases := []struct {
		name   string
		mutate func(t *testing.T, q *Quality)
	}{
		{
			name: "score_below_zero",
			mutate: func(t *testing.T, q *Quality) {
				q.Evidence["glm-5.3"][0].Score = -0.1
			},
		},
		{
			name: "score_above_one_hundred",
			mutate: func(t *testing.T, q *Quality) {
				q.Evidence["glm-5.3"][0].Score = 100.1
			},
		},
		{
			name: "bands_unordered",
			mutate: func(t *testing.T, q *Quality) {
				q.Bands = []Band{
					{ID: "frontier", Min: 45},
					{ID: "strong", Min: 55},
					{ID: "standard", Min: 30},
					{ID: "basic", Min: 0},
				}
			},
		},
		{
			name: "bands_gapless_missing_zero",
			mutate: func(t *testing.T, q *Quality) {
				q.Bands[len(q.Bands)-1].Min = 10
			},
		},
		{
			name: "bands_duplicate_threshold",
			mutate: func(t *testing.T, q *Quality) {
				q.Bands[1].Min = 55
			},
		},
		{
			name: "bands_duplicate_id",
			mutate: func(t *testing.T, q *Quality) {
				q.Bands[1].ID = "frontier"
			},
		},
		{
			name: "evidence_zero_selected",
			mutate: func(t *testing.T, q *Quality) {
				q.Evidence["glm-5.3"][0].Selected = false
			},
		},
		{
			name: "evidence_multiple_selected",
			mutate: func(t *testing.T, q *Quality) {
				records := q.Evidence["glm-5.3"]
				extra := records[0]
				extra.Selected = true
				q.Evidence["glm-5.3"] = append(records, extra)
			},
		},
		{
			name: "unsupported_benchmark_version",
			mutate: func(t *testing.T, q *Quality) {
				q.Benchmark.Version = "2.0"
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			doc := loadFixtureQuality(t)
			tc.mutate(t, doc)
			if err := doc.Validate(); err == nil {
				t.Fatal("Validate accepted invalid quality")
			}
		})
	}
}
