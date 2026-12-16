package cli

import (
	"encoding/json"
	"strings"
	"testing"

	"quotasim/internal/catalog"
	"quotasim/internal/config"
)

func syntheticTrapEvidence(variant string, score float64) catalog.Evidence {
	return catalog.Evidence{
		Variant:          variant,
		BenchmarkModelID: variant,
		Harness:          "opencode",
		Score:            score,
		Source:           "independent",
		SourceURL:        "https://example.test/quotasim/synthetic-quality",
		MeasuredAt:       "2026-12-12",
		Match:            "exact",
		Selected:         true,
	}
}

func syntheticTrapOffering(
	id, modelID, planID string,
	inputPrice float64,
	allowance *float64,
	promo, train bool,
) catalog.Offering {
	cacheRead := inputPrice
	return catalog.Offering{
		ID:              id,
		Model:           modelID,
		Plan:            planID,
		Provider:        "opencode",
		ProviderModelID: modelID,
		Variant:         modelID,
		PriceSchedule: catalog.PriceSchedule{
			Base: catalog.TokenPrices{
				Input:     inputPrice,
				CacheRead: &cacheRead,
				Output:    0,
			},
			Windows: []catalog.PriceWindow{},
		},
		AllowanceUSD: allowance,
		Promo:        promo,
		TrainOnData:  train,
		Contributor:  false,
		SourceURL:    "https://example.test/quotasim/synthetic-catalog",
		VerifiedAt:   "2026-12-14",
		Notes:        "synthetic CLI trap fixture",
	}
}

// syntheticTrapFixture builds a synthetic in-memory/temp fixture that triggers
// all five trap rules with deterministic values. It does not touch the shared
// fixture or production catalog data.
func syntheticTrapFixture(t *testing.T) fixtureData {
	t.Helper()
	meter := func() *catalog.Meter {
		return &catalog.Meter{Limits: []catalog.Limit{
			{Span: "5h", LimitPct: 20},
			{Span: "7d", LimitPct: 50},
			{Span: "30d", LimitPct: 100},
		}}
	}
	plans := &catalog.Plans{Plans: []catalog.Plan{
		{
			ID:            "opencode-go",
			Name:          "OpenCode Go",
			Vendor:        "OpenCode",
			PriceUSDMonth: 10,
			Meter:         meter(),
			Overage:       "block",
			SourceURL:     "https://example.test/quotasim/synthetic-go",
			VerifiedAt:    "2026-12-14",
		},
		{
			ID:            "opencode-go-plus",
			Name:          "OpenCode Go Plus",
			Vendor:        "OpenCode",
			PriceUSDMonth: 40,
			Meter:         meter(),
			Overage:       "block",
			SourceURL:     "https://example.test/quotasim/synthetic-go-plus",
			VerifiedAt:    "2026-12-14",
		},
		{
			ID:            "opencode-console",
			Name:          "OpenCode Console (PAYG)",
			Vendor:        "OpenCode",
			PriceUSDMonth: 0,
			Meter:         nil,
			Overage:       "payg",
			SourceURL:     "https://example.test/quotasim/synthetic-console",
			VerifiedAt:    "2026-12-14",
		},
	}}
	models := &catalog.Models{Models: []catalog.Model{
		{ID: "same-low", Name: "Same Low", Vendor: "Synthetic"},
		{ID: "same-high", Name: "Same High", Vendor: "Synthetic"},
		{ID: "dominator", Name: "Dominator Model", Vendor: "Synthetic"},
		{ID: "dominated", Name: "Dominated Model", Vendor: "Synthetic"},
		{ID: "sticker-low", Name: "Sticker LowList", Vendor: "Synthetic"},
		{ID: "sticker-high", Name: "Sticker HighList", Vendor: "Synthetic"},
		{ID: "console-normal", Name: "Console Normal", Vendor: "Synthetic"},
		{ID: "promo-model", Name: "Promo Model", Vendor: "Synthetic"},
		{ID: "train-model", Name: "Train Model", Vendor: "Synthetic"},
		{ID: "unmetered-model", Name: "Unmetered Model", Vendor: "Synthetic"},
	}}
	ptr := func(value float64) *float64 { return &value }
	promoUntil := "2026-12-31"
	promoOffering := syntheticTrapOffering("opencode-console/promo-offering", "promo-model", "opencode-console", 1, nil, true, true)
	promoOffering.EffectiveUntil = &promoUntil
	offerings := &catalog.Offerings{Offerings: []catalog.Offering{
		syntheticTrapOffering("opencode-go/same-low", "same-low", "opencode-go", 1, ptr(30), false, false),
		syntheticTrapOffering("opencode-go/same-high", "same-high", "opencode-go", 1, ptr(120), false, false),
		syntheticTrapOffering("opencode-go/dominator", "dominator", "opencode-go", 1.5, ptr(45), false, false),
		syntheticTrapOffering("opencode-go/dominated", "dominated", "opencode-go", 1.75, ptr(45), false, false),
		syntheticTrapOffering("opencode-go/sticker-low", "sticker-low", "opencode-go", 2, ptr(40), false, false),
		syntheticTrapOffering("opencode-go/sticker-high", "sticker-high", "opencode-go", 4, ptr(100), false, false),
		syntheticTrapOffering("opencode-go/unmetered-offering", "unmetered-model", "opencode-go", 1, nil, false, false),
		syntheticTrapOffering("opencode-go-plus/same-low", "same-low", "opencode-go-plus", 1, ptr(60), false, false),
		syntheticTrapOffering("opencode-console/console-normal", "console-normal", "opencode-console", 1, nil, false, false),
		promoOffering,
		syntheticTrapOffering("opencode-console/train-offering", "train-model", "opencode-console", 1, nil, false, true),
	}}
	quality := &catalog.Quality{
		Benchmark: catalog.Benchmark{
			ID:         "aa-coding-agent",
			Version:    "2.1",
			SourceURL:  "https://example.test/quotasim/benchmark",
			MeasuredAt: "2026-12-12",
		},
		Bands: []catalog.Band{
			{ID: "frontier", Min: 55},
			{ID: "strong", Min: 45},
			{ID: "standard", Min: 30},
			{ID: "basic", Min: 0},
		},
		Evidence: map[string][]catalog.Evidence{
			"same-low":       {syntheticTrapEvidence("same-low", 60)},
			"same-high":      {syntheticTrapEvidence("same-high", 40)},
			"dominator":      {syntheticTrapEvidence("dominator", 50)},
			"dominated":      {syntheticTrapEvidence("dominated", 40)},
			"sticker-low":    {syntheticTrapEvidence("sticker-low", 60)},
			"sticker-high":   {syntheticTrapEvidence("sticker-high", 60)},
			"console-normal": {syntheticTrapEvidence("console-normal", 50)},
		},
	}
	workload := &catalog.Workload{
		Version: 1,
		TimeProfile: catalog.TimeProfile{
			Timezone: "Etc/GMT+7",
			ActiveHours: []catalog.ActiveHours{
				{Days: []string{"mon", "tue", "wed", "thu", "fri"}, Start: "09:00", End: "18:00"},
			},
		},
		Tasks: []catalog.Task{
			{
				Name:         "hard",
				PerMonth:     25,
				InputTokens:  120000,
				OutputTokens: 20000,
				CacheHitRate: 0.5,
				QualityFloor: "strong",
			},
		},
		Quality: catalog.WorkloadQuality{Benchmark: "aa-coding-agent@2.1", AcceptSources: []string{"independent"}},
		Peaks: &catalog.Peaks{
			FiveHours: map[string]int{"hard": 2},
			Week:      map[string]int{"hard": 8},
		},
	}
	qualityJSON, err := json.Marshal(quality)
	if err != nil {
		t.Fatalf("marshal synthetic quality: %v", err)
	}
	return fixtureData{
		snapshot:    &catalog.Snapshot{Plans: plans, Models: models, Offerings: offerings},
		workload:    workload,
		quality:     quality,
		qualityJSON: qualityJSON,
	}
}

func syntheticTrapMessages() []string {
	return []string{
		"same price, lower allowance: Same Low (opencode-go, hard) burn 0.4000% vs Same High 0.1000%; allowance $30 vs $120 (4×)",
		"sticker vs burn: Sticker LowList (opencode-go, hard) has lower list $0.24 than Sticker HighList $0.48 but higher burn/effective unit cost: 0.6000% vs 0.4800%, 1.25× higher",
		"dominated offering: Dominated Model (opencode-go) is dominated by Dominator Model by time-weighted list cost, allowance, and quality band across all task profiles; kept in catalog",
		"Go Plus unit value: Same Low Go Plus unit allowance is 0.5× Go ($1.5 vs $3 per plan dollar; allowance $60 vs $30)",
		"offering flag: opencode-console/promo-offering (Promo Model) is promo; excluded from automatic assignment",
		"offering flag: opencode-console/train-offering (Train Model) is training; excluded from automatic assignment",
		"offering flag: opencode-go/unmetered-offering (Unmetered Model) is unmetered; excluded from automatic assignment",
	}
}

func warningLines(output string) []string {
	warnings := make([]string, 0)
	for _, line := range strings.Split(output, "\n") {
		if strings.HasPrefix(line, "Warning: ") {
			warnings = append(warnings, strings.TrimPrefix(line, "Warning: "))
		}
	}
	return warnings
}

func requireWarningSequence(t *testing.T, got []string, want []string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("warnings = %d (%q), want %d (%q)", len(got), got, len(want), want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("warning[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}

func syntheticDefaultWarnings() []string {
	warnings := []string{"peaks: peak-window checks use a count-only, average-priced estimate"}
	warnings = append(warnings, syntheticTrapMessages()...)
	warnings = append(warnings, v01NotAnsweredWarnings()...)
	return warnings
}

func TestTrapCLIGoldenCompare(t *testing.T) {
	f := syntheticTrapFixture(t)
	writeDefaultFixtureFiles(t, f, f.workload, f.qualityYAML(t, ""))
	stdout, stderr, err := runCompareForTest(t, fixtureDeps(f))
	requireExitCode(t, err, 0)
	if stderr != "" {
		t.Fatalf("stderr = %q, want empty", stderr)
	}
	assertGolden(t, "trap_compare.txt", stdout)
	requireWarningSequence(t, warningLines(stdout), syntheticDefaultWarnings())
	if strings.Contains(stdout, "cheaper") {
		t.Errorf("compare output contains forbidden cheaper wording:\n%s", stdout)
	}
	seen := map[string]bool{}
	for _, line := range strings.Split(stdout, "\n") {
		if !strings.HasPrefix(line, "Warning: ") {
			continue
		}
		if seen[line] {
			t.Errorf("duplicate warning line %q", line)
		}
		seen[line] = true
	}
	tableIdx := strings.Index(stdout, "PLAN")
	warningIdx := strings.Index(stdout, "Warning: ")
	if !(tableIdx >= 0 && warningIdx > tableIdx) {
		t.Errorf("warnings must appear after table: table=%d warning=%d\n%s", tableIdx, warningIdx, stdout)
	}
}

func TestTrapCLIGoldenRank(t *testing.T) {
	f := syntheticTrapFixture(t)
	writeDefaultFixtureFiles(t, f, f.workload, f.qualityYAML(t, ""))
	stdout, stderr, err := runRankForTest(t, fixtureRankDeps(f), "--task", "hard")
	requireExitCode(t, err, 0)
	if stderr != "" {
		t.Fatalf("stderr = %q, want empty", stderr)
	}
	assertGolden(t, "trap_rank.txt", stdout)
	requireWarningSequence(t, warningLines(stdout), syntheticDefaultWarnings())
	if strings.Contains(stdout, "cheaper") {
		t.Errorf("rank output contains forbidden cheaper wording:\n%s", stdout)
	}
	if strings.Contains(stdout, "no fitting subscription") {
		t.Errorf("rank output must not include compare fallback warning:\n%s", stdout)
	}
	sensitivityIdx := strings.Index(stdout, "[Go]")
	warningIdx := strings.Index(stdout, "Warning: ")
	if !(sensitivityIdx >= 0 && warningIdx > sensitivityIdx) {
		t.Errorf("rank warnings must appear after sensitivity lines: sensitivity=%d warning=%d\n%s",
			sensitivityIdx, warningIdx, stdout)
	}
}

func TestTrapCLIPlanFiltering(t *testing.T) {
	f := syntheticTrapFixture(t)
	writeDefaultFixtureFiles(t, f, f.workload, f.qualityYAML(t, ""))
	compareDeps := fixtureDeps(f)
	rankDeps := fixtureRankDeps(f)
	messages := syntheticTrapMessages()

	t.Run("go keeps go warnings and hides go-plus pair", func(t *testing.T) {
		wantTrap := []string{messages[0], messages[1], messages[2], messages[6]}
		expected := []string{"peaks: peak-window checks use a count-only, average-priced estimate"}
		expected = append(expected, wantTrap...)
		expected = append(expected, v01NotAnsweredWarnings()...)
		for _, run := range []func() (string, string, error){
			func() (string, string, error) { return runCompareForTest(t, compareDeps, "--plan", "go") },
			func() (string, string, error) { return runRankForTest(t, rankDeps, "--task", "hard", "--plan", "go") },
		} {
			stdout, stderr, err := run()
			requireExitCode(t, err, 0)
			if stderr != "" {
				t.Errorf("stderr = %q, want empty", stderr)
			}
			requireWarningSequence(t, warningLines(stdout), expected)
		}
	})

	t.Run("go-plus hides cross-plan go plus warning", func(t *testing.T) {
		stdout, stderr, err := runCompareForTest(t, compareDeps, "--plan", "go-plus")
		requireExitCode(t, err, 0)
		if stderr != "" {
			t.Errorf("stderr = %q, want empty", stderr)
		}
		requireWarningSequence(t, warningLines(stdout), append(
			[]string{"peaks: peak-window checks use a count-only, average-priced estimate"},
			v01NotAnsweredWarnings()...))
		for _, trap := range messages {
			if strings.Contains(stdout, trap) {
				t.Errorf("go-plus output kept trap warning %q:\n%s", trap, stdout)
			}
		}
	})

	t.Run("payg keeps only console flags and compare fallback order", func(t *testing.T) {
		stdout, stderr, err := runCompareForTest(t, compareDeps, "--plan", "payg")
		requireExitCode(t, err, 0)
		if stderr != "" {
			t.Errorf("stderr = %q, want empty", stderr)
		}
		expected := []string{"peaks: peak-window checks use a count-only, average-priced estimate"}
		expected = append(expected, messages[4], messages[5])
		expected = append(expected, "no fitting subscription; primary recommendation falls back to cheapest overall: Console PAYG")
		expected = append(expected, v01NotAnsweredWarnings()...)
		requireWarningSequence(t, warningLines(stdout), expected)

		rankOut, rankErr, err := runRankForTest(t, rankDeps, "--task", "hard", "--plan", "payg")
		requireExitCode(t, err, 0)
		if rankErr != "" {
			t.Errorf("rank stderr = %q, want empty", rankErr)
		}
		rankExpected := []string{"peaks: peak-window checks use a count-only, average-priced estimate"}
		rankExpected = append(rankExpected, messages[4], messages[5])
		rankExpected = append(rankExpected, v01NotAnsweredWarnings()...)
		requireWarningSequence(t, warningLines(rankOut), rankExpected)
		if strings.Contains(rankOut, "no fitting subscription") {
			t.Errorf("rank --plan payg printed compare fallback warning:\n%s", rankOut)
		}
	})
}

func TestTrapCLIMergeOrderWithQualityAndFallbackWarnings(t *testing.T) {
	f := syntheticTrapFixture(t)
	writeDefaultFixtureFiles(t, f, f.workload, nil)
	qualityPath, err := config.DefaultQualityPath()
	if err != nil {
		t.Fatalf("DefaultQualityPath: %v", err)
	}
	messages := syntheticTrapMessages()

	t.Run("compare order domain trap quality fallback v01", func(t *testing.T) {
		stdout, stderr, runErr := runCompareForTest(t, fixtureDeps(f), "--plan", "payg", "--allow-unrated")
		requireExitCode(t, runErr, 0)
		if stderr != "" {
			t.Errorf("stderr = %q, want empty", stderr)
		}
		expected := []string{
			"peaks: peak-window checks use a count-only, average-priced estimate",
			"--allow-unrated: unrated offerings are allowed into assignments and marked unrated with score 0",
			messages[4],
			messages[5],
			"local quality file not found at " + qualityPath + "; all models are treated as unrated (use --allow-unrated to include unrated offerings)",
			"no fitting subscription; primary recommendation falls back to cheapest overall: Console PAYG",
		}
		expected = append(expected, v01NotAnsweredWarnings()...)
		requireWarningSequence(t, warningLines(stdout), expected)
	})

	t.Run("rank order domain trap quality v01 without fallback", func(t *testing.T) {
		stdout, stderr, runErr := runRankForTest(t, fixtureRankDeps(f), "--task", "hard")
		requireExitCode(t, runErr, 0)
		if stderr != "" {
			t.Errorf("stderr = %q, want empty", stderr)
		}
		warnings := warningLines(stdout)
		index := func(match string) int {
			for i, warning := range warnings {
				if strings.Contains(warning, match) {
					return i
				}
			}
			return -1
		}
		peaks := index("peaks:")
		// These trap messages are independent of quality evidence; the
		// dominated warning set may differ when all models are unrated.
		qualityIndependentTraps := []string{messages[0], messages[1], messages[3], messages[4], messages[5], messages[6]}
		lastTrap := -1
		for _, trap := range qualityIndependentTraps {
			idx := index(trap)
			if idx < 0 {
				t.Errorf("rank missing quality-independent trap warning %q\n%q", trap, warnings)
				continue
			}
			if idx > lastTrap {
				lastTrap = idx
			}
		}
		qualityIdx := index("local quality file not found at " + qualityPath)
		v01Idx := index("Ollama is not answered")
		if !(peaks >= 0 && lastTrap > peaks && qualityIdx > lastTrap && v01Idx > qualityIdx) {
			t.Errorf("rank warning order wrong: peaks=%d lastTrap=%d quality=%d v01=%d\n%q",
				peaks, lastTrap, qualityIdx, v01Idx, warnings)
		}
		if strings.Contains(stdout, "no fitting subscription") {
			t.Errorf("rank printed compare fallback warning:\n%s", stdout)
		}
	})
}

func TestTrapCLIExitCodesAndUnimplementedChecks(t *testing.T) {
	f := syntheticTrapFixture(t)

	t.Run("warnings do not change exit 0", func(t *testing.T) {
		writeDefaultFixtureFiles(t, f, f.workload, f.qualityYAML(t, ""))
		stdout, stderr, err := runCompareForTest(t, fixtureDeps(f))
		requireExitCode(t, err, 0)
		if stderr != "" || !strings.Contains(stdout, "Warning: sticker vs burn:") {
			t.Errorf("compare exit0 output missing warnings: stderr=%q\n%s", stderr, stdout)
		}
	})

	t.Run("compare no feasible still exits 2 with warnings", func(t *testing.T) {
		writeDefaultFixtureFiles(t, f, f.workload, nil)
		stdout, stderr, err := runCompareForTest(t, fixtureDeps(f))
		requireExitCode(t, err, 2)
		if stderr != "" {
			t.Errorf("stderr = %q, want empty", stderr)
		}
		if !strings.Contains(stdout, "Warning: peaks:") ||
			!strings.Contains(stdout, "Warning: local quality file not found") {
			t.Errorf("exit2 output missing warnings:\n%s", stdout)
		}
	})

	t.Run("rank warnings still exit 0 and errors exit 1", func(t *testing.T) {
		writeDefaultFixtureFiles(t, f, f.workload, f.qualityYAML(t, ""))
		stdout, stderr, err := runRankForTest(t, fixtureRankDeps(f), "--task", "hard")
		requireExitCode(t, err, 0)
		if stderr != "" || !strings.Contains(stdout, "Warning: dominated offering:") {
			t.Errorf("rank exit0 output missing warnings: stderr=%q\n%s", stderr, stdout)
		}
		_, _, err = runRankForTest(t, fixtureRankDeps(f), "--task", "hard", "--bogus")
		requireExitCode(t, err, 1)
	})

	t.Run("json and catalog flags implemented", func(t *testing.T) {
		valid := loadFixtureData(t)
		writeDefaultFixtureFiles(t, valid, valid.workload, valid.qualityYAML(t, ""))
		dir := writeCatalogDir(t, valid.snapshot)
		cases := []struct {
			name string
			run  func() (string, string, error)
		}{
			{"compare json", func() (string, string, error) {
				return runCompareForTest(t, fixtureDeps(valid), "--json")
			}},
			{"rank json", func() (string, string, error) {
				return runRankForTest(t, fixtureRankDeps(valid), "--task", "hard", "--json")
			}},
			{"compare catalog", func() (string, string, error) {
				return runCompareForTest(t, fixtureDeps(valid), "--catalog", dir)
			}},
			{"rank catalog", func() (string, string, error) {
				return runRankForTest(t, fixtureRankDeps(valid), "--task", "hard", "--catalog", dir)
			}},
		}
		for _, tc := range cases {
			stdout, stderr, err := tc.run()
			requireExitCode(t, err, 0)
			if stderr != "" {
				t.Errorf("%s stderr = %q, want empty", tc.name, stderr)
			}
			if stdout == "" {
				t.Errorf("%s stdout is empty", tc.name)
			}
		}
		jsonOut, jsonErr, err := runCompareForTest(t, fixtureDeps(valid), "--json")
		requireExitCode(t, err, 0)
		if jsonErr != "" || !json.Valid([]byte(jsonOut)) {
			t.Errorf("compare --json invalid: stderr=%q\n%s", jsonErr, jsonOut)
		}
	})

	t.Run("freshness warnings coexist with trap warnings in human output", func(t *testing.T) {
		modified := f
		snapshot := *f.snapshot
		offerings := append([]catalog.Offering(nil), snapshot.Offerings.Offerings...)
		for i := range offerings {
			offerings[i].VerifiedAt = "2020-01-01"
			if offerings[i].Promo {
				offerings[i].EffectiveUntil = nil
			}
		}
		snapshot.Offerings = &catalog.Offerings{Offerings: offerings}
		modified.snapshot = &snapshot
		writeDefaultFixtureFiles(t, f, f.workload, f.qualityYAML(t, ""))
		stdout, stderr, err := runCompareForTest(t, fixtureDeps(modified))
		requireExitCode(t, err, 0)
		if stderr != "" {
			t.Errorf("stderr = %q, want empty", stderr)
		}
		for _, want := range []string{
			"Warning: price data may be stale: offering opencode-console/promo-offering verified_at 2020-01-01",
			"Warning: offering opencode-console/promo-offering is promo; expiry not published",
			"Warning: offering flag: opencode-console/promo-offering (Promo Model) is promo; excluded from automatic assignment",
		} {
			if !strings.Contains(stdout, want) {
				t.Errorf("human output missing %q\n%s", want, stdout)
			}
		}
		if strings.Contains(stdout, "\"schema_version\"") {
			t.Errorf("human output contains JSON schema_version:\n%s", stdout)
		}
	})
}

func TestTrapCLIFlagsDoNotChangeDetectionOrReasons(t *testing.T) {
	f := syntheticTrapFixture(t)
	writeDefaultFixtureFiles(t, f, f.workload, f.qualityYAML(t, ""))
	messages := syntheticTrapMessages()
	for _, flags := range [][]string{
		{"--include-free"},
		{"--allow-training"},
		{"--allow-unrated"},
		{"--include-free", "--allow-training", "--allow-unrated"},
	} {
		args := append([]string{"--task", "hard"}, flags...)
		stdout, stderr, err := runRankForTest(t, fixtureRankDeps(f), args...)
		requireExitCode(t, err, 0)
		if stderr != "" {
			t.Errorf("%v stderr = %q, want empty", flags, stderr)
		}
		warnings := warningLines(stdout)
		counts := map[string]int{}
		for _, warning := range warnings {
			counts[warning]++
		}
		for _, trap := range messages {
			if counts[trap] != 1 {
				t.Errorf("%v trap warning count for %q = %d, want 1\n%s",
					flags, trap, counts[trap], stdout)
			}
		}
	}
}
