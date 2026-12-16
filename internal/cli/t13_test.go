package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"quotasim/internal/catalog"
	"quotasim/internal/domain"
)

func t13StringPtr(value string) *string {
	return &value
}

func t13SyntheticEvidence(variant, harness string, score float64) catalog.Evidence {
	return catalog.Evidence{
		Variant:          variant,
		BenchmarkModelID: variant,
		Harness:          harness,
		Score:            score,
		Source:           "independent",
		SourceURL:        "https://example.test/quotasim/synthetic-quality",
		MeasuredAt:       "2026-12-12",
		Match:            "exact",
		Selected:         true,
	}
}

// t13SyntheticQuality returns deterministic synthetic quality evidence that
// does not contain real third-party scores.
func t13SyntheticQuality() *catalog.Quality {
	return &catalog.Quality{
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
			"deepseek-v4.1-flash": {
				t13SyntheticEvidence("DeepSeek V4.1 Flash 1017", "synthetic-ds", 33.5),
			},
			"kimi-k3.1-pro": {
				t13SyntheticEvidence("Kimi K3.1 Pro", "synthetic-kimi", 51.25),
			},
			"glm-5.3": {
				t13SyntheticEvidence("GLM-5.3", "synthetic-glm", 40.75),
			},
			"glm-5.3-flash": {
				t13SyntheticEvidence("GLM-5.3-Flash", "synthetic-glm-flash", 32.0),
			},
		},
	}
}

// t13SyntheticFixture loads the shared frozen math/workload/catalog fixture
// and replaces its quality evidence with synthetic evidence. Mutations in T13
// tests are made on clones so the shared fixture is never written.
func t13SyntheticFixture(t *testing.T) fixtureData {
	t.Helper()
	f := loadFixtureData(t)
	quality := t13SyntheticQuality()
	qualityJSON, err := json.Marshal(quality)
	if err != nil {
		t.Fatalf("marshal synthetic quality: %v", err)
	}
	f.quality = quality
	f.qualityJSON = qualityJSON
	return f
}

func t13CloneFixture(f fixtureData) fixtureData {
	plans := append([]catalog.Plan(nil), f.snapshot.Plans.Plans...)
	models := append([]catalog.Model(nil), f.snapshot.Models.Models...)
	offerings := append([]catalog.Offering(nil), f.snapshot.Offerings.Offerings...)
	workload := *f.workload
	workload.Tasks = append([]catalog.Task(nil), f.workload.Tasks...)
	return fixtureData{
		snapshot: &catalog.Snapshot{
			Plans:     &catalog.Plans{Plans: plans},
			Models:    &catalog.Models{Models: models},
			Offerings: &catalog.Offerings{Offerings: offerings},
		},
		workload:    &workload,
		quality:     f.quality,
		qualityJSON: append(json.RawMessage(nil), f.qualityJSON...),
	}
}

func t13Plan(t *testing.T, snapshot *catalog.Snapshot, id string) *catalog.Plan {
	t.Helper()
	for i := range snapshot.Plans.Plans {
		if snapshot.Plans.Plans[i].ID == id {
			return &snapshot.Plans.Plans[i]
		}
	}
	t.Fatalf("plan %q not found", id)
	return nil
}

func t13Offering(t *testing.T, snapshot *catalog.Snapshot, id string) *catalog.Offering {
	t.Helper()
	for i := range snapshot.Offerings.Offerings {
		if snapshot.Offerings.Offerings[i].ID == id {
			return &snapshot.Offerings.Offerings[i]
		}
	}
	t.Fatalf("offering %q not found", id)
	return nil
}

func t13HugeFixture(t *testing.T) fixtureData {
	t.Helper()
	f := t13CloneFixture(t13SyntheticFixture(t))
	for i := range f.workload.Tasks {
		f.workload.Tasks[i].PerMonth *= 100
	}
	return f
}

func t13NoFeasibleFixture(t *testing.T) fixtureData {
	t.Helper()
	f := t13HugeFixture(t)
	kept := make([]catalog.Offering, 0, len(f.snapshot.Offerings.Offerings))
	for _, offering := range f.snapshot.Offerings.Offerings {
		if offering.Plan != "opencode-console" {
			kept = append(kept, offering)
		}
	}
	f.snapshot.Offerings = &catalog.Offerings{Offerings: kept}
	return f
}

func t13Golden10Fixture(t *testing.T) fixtureData {
	t.Helper()
	f := t13CloneFixture(t13SyntheticFixture(t))
	t13Plan(t, f.snapshot, "opencode-go").VerifiedAt = "2026-11-13"      // 31 days stale
	t13Plan(t, f.snapshot, "opencode-go-plus").VerifiedAt = "2026-11-14" // 30 days: not stale
	t13Plan(t, f.snapshot, "opencode-console").VerifiedAt = "2026-11-14" // 30 days: not stale

	goDeepSeek := t13Offering(t, f.snapshot, "opencode-go/deepseek-v4.1-flash")
	goDeepSeek.VerifiedAt = "2026-11-13"
	goDeepSeek.Variant = "deepseek-v4.1-flash-preview" // variant mismatch -> unrated
	plusDeepSeek := t13Offering(t, f.snapshot, "opencode-go-plus/deepseek-v4.1-flash")
	plusDeepSeek.VerifiedAt = "2026-11-13"
	return f
}

func TestT13FreshnessCLI(t *testing.T) {
	if got := fixtureNow(); !got.Equal(domain.ReferenceWeekMonday()) {
		t.Fatalf("fixtureNow = %v, want ReferenceWeekMonday %v", got, domain.ReferenceWeekMonday())
	}
	base := t13SyntheticFixture(t)
	if base.workload.TimeProfile.Timezone != "Etc/GMT+7" {
		t.Fatalf("fixture timezone = %q, want Etc/GMT+7", base.workload.TimeProfile.Timezone)
	}

	t.Run("stale expiry same day filtering and effective offerings", func(t *testing.T) {
		f := t13CloneFixture(base)
		t13Plan(t, f.snapshot, "opencode-go").VerifiedAt = "2026-11-13"
		t13Plan(t, f.snapshot, "opencode-go-plus").VerifiedAt = "2026-11-14"
		t13Plan(t, f.snapshot, "opencode-console").VerifiedAt = "2026-11-13"

		goDeepSeek := t13Offering(t, f.snapshot, "opencode-go/deepseek-v4.1-flash")
		goDeepSeek.VerifiedAt = "2026-11-13"
		goDeepSeek.EffectiveUntil = t13StringPtr("2026-12-14") // same UTC date: not expired

		goKimi := t13Offering(t, f.snapshot, "opencode-go/kimi-k3.1-pro")
		goKimi.VerifiedAt = "2026-11-14" // 30 days: not stale
		goKimi.EffectiveUntil = t13StringPtr("2026-12-13")

		plusDeepSeek := t13Offering(t, f.snapshot, "opencode-go-plus/deepseek-v4.1-flash")
		plusDeepSeek.VerifiedAt = "2026-11-13"

		plusKimi := t13Offering(t, f.snapshot, "opencode-go-plus/kimi-k3.1-pro")
		plusKimi.EffectiveUntil = t13StringPtr("2026-12-13")

		consoleDeepSeek := t13Offering(t, f.snapshot, "opencode-console/deepseek-v4.1-flash")
		consoleDeepSeek.Promo = true
		consoleDeepSeek.EffectiveUntil = nil

		writeDefaultFixtureFiles(t, f, f.workload, f.qualityYAML(t, ""))
		deps := fixtureDeps(f)

		human, stderr, err := runCompareForTest(t, deps)
		requireExitCode(t, err, 0)
		if stderr != "" {
			t.Fatalf("stderr = %q, want empty", stderr)
		}
		jsonOut, jsonStderr, err := runCompareForTest(t, deps, "--json")
		requireExitCode(t, err, 0)
		if jsonStderr != "" {
			t.Fatalf("json stderr = %q, want empty", jsonStderr)
		}

		humanWarnings := warningLines(human)
		jsonWarnings := jsonTopWarnings(t, []byte(jsonOut))
		if !equalStrings(humanWarnings, jsonWarnings) {
			t.Errorf("JSON warnings != human warnings\nhuman: %#v\njson:  %#v",
				humanWarnings, jsonWarnings)
		}
		wantFresh := []string{
			"price data may be stale: plan opencode-go verified_at 2026-11-13",
			"price data may be stale: plan opencode-console verified_at 2026-11-13",
			"price data may be stale: offering opencode-go/deepseek-v4.1-flash verified_at 2026-11-13",
			"price data may be stale: offering opencode-go-plus/deepseek-v4.1-flash verified_at 2026-11-13",
			"offering opencode-go/kimi-k3.1-pro expired on 2026-12-13; excluded",
			"offering opencode-go-plus/kimi-k3.1-pro expired on 2026-12-13; excluded",
			"offering opencode-console/deepseek-v4.1-flash is promo; expiry not published",
		}
		gotFresh := freshnessWarnings(humanWarnings)
		if !equalStrings(gotFresh, wantFresh) {
			t.Errorf("freshness warnings = %#v, want %#v", gotFresh, wantFresh)
		}
		requireIncreasingWarningIndices(t, humanWarnings, wantFresh)

		// Expired offerings are removed from setups/assignments and traps; the
		// same-day effective_until offering remains usable.
		view := decodeCompareJSON(t, []byte(jsonOut))
		goSetup := findJSONSetup(t, view, "opencode-go")
		gotGoOfferingIDs := assignmentOfferingIDs(t, goSetup)
		for _, id := range gotGoOfferingIDs {
			if id == "opencode-go/kimi-k3.1-pro" {
				t.Errorf("expired offering entered Go assignment: %v", gotGoOfferingIDs)
			}
		}
		if len(gotGoOfferingIDs) != 1 || gotGoOfferingIDs[0] != "opencode-go/deepseek-v4.1-flash" {
			t.Errorf("Go assignment offerings = %v, want only same-day deepseek", gotGoOfferingIDs)
		}
		plusSetup := findJSONSetup(t, view, "opencode-go-plus")
		for _, id := range assignmentOfferingIDs(t, plusSetup) {
			if id == "opencode-go-plus/kimi-k3.1-pro" {
				t.Errorf("expired offering entered Go Plus assignment")
			}
		}

		// Rank JSON with --all and sensitivity also excludes expired offerings.
		rankJSON, rankStderr, rankErr := runRankForTest(t, fixtureRankDeps(f), "--task", "hard", "--plan", "go", "--all", "--json")
		requireExitCode(t, rankErr, 0)
		if rankStderr != "" {
			t.Fatalf("rank json stderr = %q, want empty", rankStderr)
		}
		rankView := decodeRankJSON(t, []byte(rankJSON))
		rankPlanWarning := jsonTopWarnings(t, []byte(rankJSON))
		wantGoFresh := []string{
			"price data may be stale: plan opencode-go verified_at 2026-11-13",
			"price data may be stale: offering opencode-go/deepseek-v4.1-flash verified_at 2026-11-13",
			"offering opencode-go/kimi-k3.1-pro expired on 2026-12-13; excluded",
		}
		if got := freshnessWarnings(rankPlanWarning); !equalStrings(got, wantGoFresh) {
			t.Errorf("rank --plan go freshness warnings = %#v, want %#v", got, wantGoFresh)
		}
		for _, row := range rankView.Rows {
			if row.Offering == "opencode-go/kimi-k3.1-pro" {
				t.Errorf("expired offering appears in rank --all rows: %+v", row)
			}
		}
		if len(rankView.Sensitivity) != 1 || rankView.Sensitivity[0].Plan != "opencode-go" {
			t.Fatalf("rank sensitivity = %+v, want one opencode-go entry", rankView.Sensitivity)
		}
		for _, candidate := range rankView.Sensitivity[0].Excluded {
			if candidate.Offering == "opencode-go/kimi-k3.1-pro" {
				t.Errorf("expired offering appears in sensitivity: %+v", candidate)
			}
		}

		humanRank, humanRankStderr, humanRankErr := runRankForTest(t, fixtureRankDeps(f), "--task", "hard", "--plan", "go", "--all")
		requireExitCode(t, humanRankErr, 0)
		if humanRankStderr != "" {
			t.Fatalf("rank human stderr = %q", humanRankStderr)
		}
		if strings.Contains(humanRank, "Kimi K3.1 Pro") {
			t.Errorf("rank --plan go --all output contains expired Kimi:\n%s", humanRank)
		}

		// --plan payg filters freshness warnings to the retained plan.
		paygHuman, paygStderr, paygErr := runCompareForTest(t, deps, "--plan", "payg")
		requireExitCode(t, paygErr, 0)
		if paygStderr != "" {
			t.Fatalf("payg human stderr = %q", paygStderr)
		}
		paygFresh := freshnessWarnings(warningLines(paygHuman))
		wantPaygFresh := []string{
			"price data may be stale: plan opencode-console verified_at 2026-11-13",
			"offering opencode-console/deepseek-v4.1-flash is promo; expiry not published",
		}
		if !equalStrings(paygFresh, wantPaygFresh) {
			t.Errorf("--plan payg freshness warnings = %#v, want %#v", paygFresh, wantPaygFresh)
		}
		paygJSON, paygJSONStderr, paygJSONErr := runCompareForTest(t, deps, "--plan", "payg", "--json")
		requireExitCode(t, paygJSONErr, 0)
		if paygJSONStderr != "" {
			t.Fatalf("payg json stderr = %q", paygJSONStderr)
		}
		if got := freshnessWarnings(jsonTopWarnings(t, []byte(paygJSON))); !equalStrings(got, wantPaygFresh) {
			t.Errorf("--plan payg JSON freshness warnings = %#v, want %#v", got, wantPaygFresh)
		}
	})

	t.Run("expired offering removed before trap detection", func(t *testing.T) {
		f := syntheticTrapFixture(t)
		t13Offering(t, f.snapshot, "opencode-go/sticker-low").EffectiveUntil = t13StringPtr("2026-12-13")
		writeDefaultFixtureFiles(t, f, f.workload, f.qualityYAML(t, ""))
		deps := fixtureDeps(f)

		stdout, stderr, err := runCompareForTest(t, deps, "--plan", "go")
		requireExitCode(t, err, 0)
		if stderr != "" {
			t.Fatalf("stderr = %q, want empty", stderr)
		}
		if !strings.Contains(stdout, "Warning: offering opencode-go/sticker-low expired on 2026-12-13; excluded") {
			t.Errorf("missing expiry warning:\n%s", stdout)
		}
		if strings.Contains(stdout, "Warning: sticker vs burn:") {
			t.Errorf("expired offering still participated in trap detection:\n%s", stdout)
		}
		if !strings.Contains(stdout, "Warning: same price, lower allowance:") {
			t.Errorf("unrelated trap warning disappeared:\n%s", stdout)
		}

		rankOut, rankStderr, rankErr := runRankForTest(t, fixtureRankDeps(f), "--task", "hard", "--plan", "go", "--all", "--json")
		requireExitCode(t, rankErr, 0)
		if rankStderr != "" {
			t.Fatalf("rank stderr = %q, want empty", rankStderr)
		}
		view := decodeRankJSON(t, []byte(rankOut))
		for _, row := range view.Rows {
			if row.Offering == "opencode-go/sticker-low" {
				t.Errorf("expired sticker-low in rank rows: %+v", row)
			}
		}
		for _, sens := range view.Sensitivity {
			for _, candidate := range sens.Excluded {
				if candidate.Offering == "opencode-go/sticker-low" {
					t.Errorf("expired sticker-low in sensitivity: %+v", candidate)
				}
			}
		}
	})

	t.Run("promo no expiry coexists with T12 offering flag", func(t *testing.T) {
		f := syntheticTrapFixture(t)
		t13Offering(t, f.snapshot, "opencode-console/promo-offering").EffectiveUntil = nil
		writeDefaultFixtureFiles(t, f, f.workload, f.qualityYAML(t, ""))
		deps := fixtureDeps(f)

		stdout, stderr, err := runCompareForTest(t, deps)
		requireExitCode(t, err, 0)
		if stderr != "" {
			t.Fatalf("stderr = %q, want empty", stderr)
		}
		freshMsg := "offering opencode-console/promo-offering is promo; expiry not published"
		flagMsg := "offering flag: opencode-console/promo-offering (Promo Model) is promo; excluded from automatic assignment"
		warnings := warningLines(stdout)
		if countString(warnings, freshMsg) != 1 || countString(warnings, flagMsg) != 1 {
			t.Errorf("expected one of each promo warning; warnings=%#v", warnings)
		}
		freshIdx := indexString(warnings, freshMsg)
		flagIdx := indexString(warnings, flagMsg)
		v01Idx := indexString(warnings, v01NotAnsweredWarnings()[0])
		if !(flagIdx >= 0 && freshIdx > flagIdx && v01Idx > freshIdx) {
			t.Errorf("warning order flag=%d fresh=%d v01=%d, want flag < freshness < v01\n%#v",
				flagIdx, freshIdx, v01Idx, warnings)
		}

		jsonOut, jsonStderr, jsonErr := runCompareForTest(t, deps, "--json")
		requireExitCode(t, jsonErr, 0)
		if jsonStderr != "" {
			t.Fatalf("json stderr = %q", jsonStderr)
		}
		if got := jsonTopWarnings(t, []byte(jsonOut)); !equalStrings(got, warnings) {
			t.Errorf("JSON warnings != human warnings\n%#v\n%#v", got, warnings)
		}

		// --plan go filters out the console promo warning.
		goOut, _, goErr := runCompareForTest(t, deps, "--plan", "go")
		requireExitCode(t, goErr, 0)
		if strings.Contains(goOut, freshMsg) {
			t.Errorf("--plan go leaked console promo warning:\n%s", goOut)
		}
	})

	t.Run("invalid freshness date exits 1 with empty stdout", func(t *testing.T) {
		f := t13CloneFixture(base)
		t13Offering(t, f.snapshot, "opencode-go/deepseek-v4.1-flash").EffectiveUntil = t13StringPtr("not-a-date")
		writeDefaultFixtureFiles(t, f, f.workload, f.qualityYAML(t, ""))
		for _, tc := range []struct {
			name string
			run  func() (string, string, error)
		}{
			{"compare", func() (string, string, error) {
				return runCompareForTest(t, fixtureDeps(f), "--json")
			}},
			{"rank", func() (string, string, error) {
				return runRankForTest(t, fixtureRankDeps(f), "--task", "hard", "--json")
			}},
		} {
			stdout, stderr, err := tc.run()
			requireExitCode(t, err, 1)
			if stdout != "" {
				t.Errorf("%s stdout = %q, want empty", tc.name, stdout)
			}
			if !strings.Contains(stderr, "Error:") || !strings.Contains(stderr, "evaluate catalog freshness") {
				t.Errorf("%s stderr = %q, want freshness error", tc.name, stderr)
			}
		}
	})
}

func TestT13InjectedClockUTCFreshnessAndGeneratedAt(t *testing.T) {
	f := t13CloneFixture(t13SyntheticFixture(t))
	t13Plan(t, f.snapshot, "opencode-go").VerifiedAt = "2026-11-14"
	t13Offering(t, f.snapshot, "opencode-go/deepseek-v4.1-flash").EffectiveUntil = t13StringPtr("2026-12-14")
	writeDefaultFixtureFiles(t, f, f.workload, f.qualityYAML(t, ""))

	// 2026-12-14 20:00 UTC-7 is 2026-12-15 03:00 UTC: 31 days stale and
	// effective_until 2026-12-14 is expired relative to the UTC date.
	now := time.Date(2026, time.December, 14, 20, 0, 0, 0, time.FixedZone("UTC-7", -7*60*60))
	deps := fixtureDeps(f)
	deps.now = func() time.Time { return now }
	stdout, stderr, err := runCompareForTest(t, deps, "--json")
	requireExitCode(t, err, 0)
	if stderr != "" {
		t.Fatalf("stderr = %q", stderr)
	}
	view := decodeCompareJSON(t, []byte(stdout))
	if view.GeneratedAt != "2026-12-15T03:00:00Z" {
		t.Errorf("generated_at = %q, want 2026-12-15T03:00:00Z", view.GeneratedAt)
	}
	warnings := jsonTopWarnings(t, []byte(stdout))
	for _, want := range []string{
		"price data may be stale: plan opencode-go verified_at 2026-11-14",
		"offering opencode-go/deepseek-v4.1-flash expired on 2026-12-14; excluded",
	} {
		if indexString(warnings, want) < 0 {
			t.Errorf("missing UTC freshness warning %q in %#v", want, warnings)
		}
	}
	goSetup := findJSONSetup(t, view, "opencode-go")
	for _, a := range goSetup.Assignment {
		if a.Offering == "opencode-go/deepseek-v4.1-flash" {
			t.Errorf("expired deepseek remained assigned: %+v", goSetup.Assignment)
		}
	}

	rankDeps := fixtureRankDeps(f)
	rankDeps.now = func() time.Time { return now }
	rankOut, rankStderr, rankErr := runRankForTest(t, rankDeps, "--task", "hard", "--json")
	requireExitCode(t, rankErr, 0)
	if rankStderr != "" {
		t.Fatalf("rank stderr = %q", rankStderr)
	}
	rankView := decodeRankJSON(t, []byte(rankOut))
	if rankView.GeneratedAt != "2026-12-15T03:00:00Z" {
		t.Errorf("rank generated_at = %q, want 2026-12-15T03:00:00Z", rankView.GeneratedAt)
	}
	rankWarnings := jsonTopWarnings(t, []byte(rankOut))
	for _, want := range []string{
		"price data may be stale: plan opencode-go verified_at 2026-11-14",
		"offering opencode-go/deepseek-v4.1-flash expired on 2026-12-14; excluded",
	} {
		if indexString(rankWarnings, want) < 0 {
			t.Errorf("rank missing UTC freshness warning %q", want)
		}
	}
}

func TestT13CatalogFlagOverride(t *testing.T) {
	f := t13SyntheticFixture(t)
	writeDefaultFixtureFiles(t, f, f.workload, f.qualityYAML(t, ""))
	dir := writeCatalogDir(t, f.snapshot)

	t.Run("compare and rank use catalog directory", func(t *testing.T) {
		deps := fixtureDeps(f)
		embedded := func() (string, string, error) {
			return runCompareForTest(t, deps)
		}
		embeddedOut, _, err := embedded()
		requireExitCode(t, err, 0)

		overrideOut, stderr, err := runCompareForTest(t, deps, "--catalog", dir)
		requireExitCode(t, err, 0)
		if stderr != "" || overrideOut != embeddedOut {
			t.Errorf("--catalog compare mismatch: stderr=%q\noverride:\n%s\nembedded:\n%s",
				stderr, overrideOut, embeddedOut)
		}
		overrideJSON, stderr, err := runCompareForTest(t, deps, "--catalog", dir, "--json")
		requireExitCode(t, err, 0)
		if stderr != "" || !json.Valid([]byte(overrideJSON)) {
			t.Errorf("--catalog compare --json invalid: stderr=%q\n%s", stderr, overrideJSON)
		}

		rankDeps := fixtureRankDeps(f)
		embeddedRank, _, err := runRankForTest(t, rankDeps, "--task", "hard")
		requireExitCode(t, err, 0)
		overrideRank, stderr, err := runRankForTest(t, rankDeps, "--task", "hard", "--catalog", dir)
		requireExitCode(t, err, 0)
		if stderr != "" || overrideRank != embeddedRank {
			t.Errorf("--catalog rank mismatch: stderr=%q\noverride:\n%s\nembedded:\n%s",
				stderr, overrideRank, embeddedRank)
		}

		// Relative and absolute paths are both passed directly to os.DirFS.
		cwd, err := os.Getwd()
		if err != nil {
			t.Fatalf("Getwd: %v", err)
		}
		rel, err := filepath.Rel(cwd, dir)
		if err != nil {
			t.Fatalf("Rel: %v", err)
		}
		relOut, stderr, err := runRankForTest(t, rankDeps, "--task", "hard", "--catalog", rel)
		requireExitCode(t, err, 0)
		if stderr != "" || relOut != embeddedRank {
			t.Errorf("relative --catalog rank mismatch: stderr=%q\n%s", stderr, relOut)
		}
		abs, err := filepath.Abs(rel)
		if err != nil {
			t.Fatalf("Abs: %v", err)
		}
		absOut, stderr, err := runRankForTest(t, rankDeps, "--task", "hard", "--catalog", abs)
		requireExitCode(t, err, 0)
		if stderr != "" || absOut != embeddedRank {
			t.Errorf("absolute --catalog rank mismatch: stderr=%q\n%s", stderr, absOut)
		}
	})

	t.Run("empty catalog value uses embedded loader and extra files are ignored", func(t *testing.T) {
		calls := 0
		deps := fixtureDeps(f)
		deps.loadCatalogDir = func(string) (*catalog.Snapshot, error) {
			calls++
			return nil, os.ErrInvalid
		}
		stdout, stderr, err := runCompareForTest(t, deps, "--catalog", "")
		requireExitCode(t, err, 0)
		if stderr != "" || stdout == "" {
			t.Errorf("--catalog empty failed: stderr=%q", stderr)
		}
		if calls != 0 {
			t.Errorf("empty --catalog called loadCatalogDir %d times", calls)
		}

		withExtra := t.TempDir()
		names := []string{catalog.PlansFile, catalog.ModelsFile, catalog.GoOfferingsFile, catalog.ConsoleOfferingsFile}
		for _, name := range names {
			data, err := os.ReadFile(filepath.Join(dir, name))
			if err != nil {
				t.Fatalf("read %s: %v", name, err)
			}
			if err := os.WriteFile(filepath.Join(withExtra, name), data, 0o644); err != nil {
				t.Fatalf("write %s: %v", name, err)
			}
		}
		if err := os.WriteFile(filepath.Join(withExtra, "ignored-extra.yaml"), []byte("not: [valid"), 0o644); err != nil {
			t.Fatalf("write extra: %v", err)
		}
		if _, _, err := runCompareForTest(t, fixtureDeps(f), "--catalog", withExtra); err != nil {
			t.Errorf("--catalog with extra file failed: %v", err)
		}
	})

	t.Run("catalog directory combines independently with plan config quality json", func(t *testing.T) {
		custom := t13CloneFixture(f)
		for i := range custom.snapshot.Models.Models {
			if custom.snapshot.Models.Models[i].ID == "deepseek-v4.1-flash" {
				custom.snapshot.Models.Models[i].Name = "DeepSeek Catalog Override"
			}
		}
		customDir := writeCatalogDir(t, custom.snapshot)
		configPath := writeTestFile(t, "workload.yaml", string(mustRenderWorkload(t, f.workload)))
		qualityPath := writeTestFile(t, "quality.yaml", string(f.qualityYAML(t, "")))
		rankOut, stderr, err := runRankForTest(t, fixtureRankDeps(f),
			"--task", "daily", "--plan", "go", "--json",
			"--catalog", customDir, "--config", configPath, "--quality", qualityPath)
		requireExitCode(t, err, 0)
		if stderr != "" {
			t.Fatalf("stderr = %q", stderr)
		}
		view := decodeRankJSON(t, []byte(rankOut))
		found := false
		for _, row := range view.Rows {
			if row.Model == "deepseek-v4.1-flash" {
				found = true
				if row.ModelName != "DeepSeek Catalog Override" {
					t.Errorf("model_name = %q, want catalog override", row.ModelName)
				}
			}
			if row.Plan != "opencode-go" {
				t.Errorf("--plan go kept plan %q", row.Plan)
			}
		}
		if !found {
			t.Errorf("custom catalog rows missing deepseek: %+v", view.Rows)
		}
	})

	t.Run("catalog errors exit 1 include source and empty stdout for compare and rank", func(t *testing.T) {
		type catalogCase struct {
			name   string
			mutate func(t *testing.T, dir string)
			want   []string
		}
		missingCases := make([]catalogCase, 0, 4)
		for _, name := range []string{
			catalog.PlansFile, catalog.ModelsFile, catalog.GoOfferingsFile, catalog.ConsoleOfferingsFile,
		} {
			missing := name
			missingCases = append(missingCases, catalogCase{
				name: "missing " + missing,
				mutate: func(t *testing.T, dir string) {
					if err := os.Remove(filepath.Join(dir, missing)); err != nil {
						t.Fatalf("remove %s: %v", missing, err)
					}
				},
				want: []string{missing},
			})
		}
		cases := append(missingCases,
			catalogCase{
				name: "schema invalid",
				mutate: func(t *testing.T, dir string) {
					path := filepath.Join(dir, catalog.ModelsFile)
					if err := os.WriteFile(path, []byte("models:\n  - id: incomplete\n"), 0o644); err != nil {
						t.Fatal(err)
					}
				},
				want: []string{"models"},
			},
			catalogCase{
				name: "business invalid",
				mutate: func(t *testing.T, dir string) {
					invalid := t13CloneFixture(f)
					five := 5.0
					t13Offering(t, invalid.snapshot, "opencode-console/deepseek-v4.1-flash").AllowanceUSD = &five
					writeCatalogDirTo(t, dir, invalid.snapshot)
				},
				want: []string{"PAYG", "allowance_usd"},
			},
			catalogCase{
				name: "read failure",
				mutate: func(t *testing.T, dir string) {
					path := filepath.Join(dir, catalog.PlansFile)
					if err := os.Remove(path); err != nil {
						t.Fatal(err)
					}
					if err := os.Mkdir(path, 0o755); err != nil {
						t.Fatal(err)
					}
				},
				want: []string{catalog.PlansFile},
			},
			catalogCase{
				name: "unknown plan reference",
				mutate: func(t *testing.T, dir string) {
					invalid := t13CloneFixture(f)
					t13Offering(t, invalid.snapshot, "opencode-go/deepseek-v4.1-flash").Plan = "missing-plan"
					writeCatalogDirTo(t, dir, invalid.snapshot)
				},
				want: []string{"unknown plan", "available plans:"},
			},
			catalogCase{
				name: "unknown model reference",
				mutate: func(t *testing.T, dir string) {
					invalid := t13CloneFixture(f)
					t13Offering(t, invalid.snapshot, "opencode-go/deepseek-v4.1-flash").Model = "missing-model"
					writeCatalogDirTo(t, dir, invalid.snapshot)
				},
				want: []string{"unknown model", "available models:"},
			},
		)

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				badDir := t.TempDir()
				names := []string{catalog.PlansFile, catalog.ModelsFile, catalog.GoOfferingsFile, catalog.ConsoleOfferingsFile}
				for _, name := range names {
					data, err := os.ReadFile(filepath.Join(dir, name))
					if err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(filepath.Join(badDir, name), data, 0o644); err != nil {
						t.Fatal(err)
					}
				}
				tc.mutate(t, badDir)

				runs := []struct {
					name string
					run  func() (string, string, error)
				}{
					{"compare", func() (string, string, error) {
						return runCompareForTest(t, fixtureDeps(f), "--catalog", badDir, "--json")
					}},
					{"rank", func() (string, string, error) {
						return runRankForTest(t, fixtureRankDeps(f), "--task", "hard", "--catalog", badDir, "--json")
					}},
				}
				for _, run := range runs {
					stdout, stderr, err := run.run()
					requireExitCode(t, err, 1)
					if stdout != "" {
						t.Errorf("%s/%s stdout = %q, want empty", tc.name, run.name, stdout)
					}
					if !strings.Contains(stderr, "Error:") || !strings.Contains(stderr, badDir) {
						t.Errorf("%s/%s stderr = %q, want Error and source dir", tc.name, run.name, stderr)
					}
					for _, want := range tc.want {
						if !strings.Contains(stderr, want) {
							t.Errorf("%s/%s stderr = %q, want %q", tc.name, run.name, stderr, want)
						}
					}
				}
			})
		}

		t.Run("permission error", func(t *testing.T) {
			if os.Geteuid() == 0 {
				t.Skip("running as root; chmod 000 still readable")
			}
			badDir := t.TempDir()
			names := []string{catalog.PlansFile, catalog.ModelsFile, catalog.GoOfferingsFile, catalog.ConsoleOfferingsFile}
			for _, name := range names {
				data, err := os.ReadFile(filepath.Join(dir, name))
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(badDir, name), data, 0o644); err != nil {
					t.Fatal(err)
				}
			}
			path := filepath.Join(badDir, catalog.ModelsFile)
			if err := os.Chmod(path, 0); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.Chmod(path, 0o644) })
			stdout, stderr, err := runCompareForTest(t, fixtureDeps(f), "--catalog", badDir)
			requireExitCode(t, err, 1)
			if stdout != "" || !strings.Contains(stderr, "Error:") ||
				!strings.Contains(stderr, badDir) || !strings.Contains(stderr, catalog.ModelsFile) {
				t.Errorf("permission error: stdout=%q stderr=%q", stdout, stderr)
			}
		})
	})
}

func TestT13UnknownReferenceErrorsCLI(t *testing.T) {
	f := t13SyntheticFixture(t)
	writeDefaultFixtureFiles(t, f, f.workload, f.qualityYAML(t, ""))

	t.Run("unknown peak task lists sorted available tasks", func(t *testing.T) {
		rendered := string(mustRenderWorkload(t, f.workload))
		bad := strings.Replace(rendered, "    hard: 8", "    bogus-task: 8", 1)
		if bad == rendered {
			t.Fatal("failed to mutate rendered workload peaks")
		}
		configPath := writeTestFile(t, "bad-peaks.yaml", bad)
		want := `peaks.week: unknown task "bogus-task"; available tasks: daily, hard`
		for _, tc := range []struct {
			name string
			run  func() (string, string, error)
		}{
			{"compare", func() (string, string, error) {
				return runCompareForTest(t, fixtureDeps(f), "--config", configPath, "--json")
			}},
			{"rank", func() (string, string, error) {
				return runRankForTest(t, fixtureRankDeps(f), "--task", "hard", "--config", configPath, "--json")
			}},
		} {
			stdout, stderr, err := tc.run()
			requireExitCode(t, err, 1)
			if stdout != "" {
				t.Errorf("%s stdout = %q, want empty", tc.name, stdout)
			}
			if !strings.Contains(stderr, "Error:") || !strings.Contains(stderr, want) {
				t.Errorf("%s stderr = %q, want %q", tc.name, stderr, want)
			}
		}
	})

	t.Run("unknown quality_floor lists sorted available bands", func(t *testing.T) {
		quality := `benchmark:
  id: aa-coding-agent
  version: "2.1"
  source_url: https://example.test/quotasim/benchmark
  measured_at: 2026-12-12
bands:
  - { id: standard, min: 30 }
  - { id: basic, min: 0 }
evidence: {}
`
		qualityPath := writeTestFile(t, "limited-bands.yaml", quality)
		want := `task "hard": unknown quality_floor "strong"; available bands: basic, standard`
		for _, tc := range []struct {
			name string
			run  func() (string, string, error)
		}{
			{"compare", func() (string, string, error) {
				return runCompareForTest(t, fixtureDeps(f), "--quality", qualityPath, "--json")
			}},
			{"rank", func() (string, string, error) {
				return runRankForTest(t, fixtureRankDeps(f), "--task", "hard", "--quality", qualityPath, "--json")
			}},
		} {
			stdout, stderr, err := tc.run()
			requireExitCode(t, err, 1)
			if stdout != "" {
				t.Errorf("%s stdout = %q, want empty", tc.name, stdout)
			}
			if !strings.Contains(stderr, "Error:") || !strings.Contains(stderr, want) {
				t.Errorf("%s stderr = %q, want %q", tc.name, stderr, want)
			}
		}
	})
}

func TestT13Golden9HugeWorkloadAndNoFeasible(t *testing.T) {
	t.Run("huge workload PAYG feasible", func(t *testing.T) {
		f := t13HugeFixture(t)
		writeDefaultFixtureFiles(t, f, f.workload, f.qualityYAML(t, ""))
		deps := fixtureDeps(f)

		human, stderr, err := runCompareForTest(t, deps)
		requireExitCode(t, err, 0)
		if stderr != "" {
			t.Fatalf("human stderr = %q", stderr)
		}
		assertGolden(t, "t13_golden9_huge_compare.txt", human)

		jsonOut, jsonStderr, jsonErr := runCompareForTest(t, deps, "--json")
		requireExitCode(t, jsonErr, 0)
		if jsonStderr != "" {
			t.Fatalf("json stderr = %q", jsonStderr)
		}
		assertGolden(t, "t13_golden9_huge_compare.json", jsonOut)

		view := decodeCompareJSON(t, []byte(jsonOut))
		if view.Verdict.RecommendedSubscription != nil || view.Verdict.RecommendedSubscriptionCostUSD != nil {
			t.Errorf("recommended subscription = %v/%v, want both nil",
				view.Verdict.RecommendedSubscription, view.Verdict.RecommendedSubscriptionCostUSD)
		}
		if view.Verdict.CheapestOverall == nil || *view.Verdict.CheapestOverall != "opencode-console" {
			t.Errorf("cheapest_overall = %v, want opencode-console", view.Verdict.CheapestOverall)
		}
		if view.Verdict.CheapestOverallCostUSD == nil {
			t.Errorf("cheapest_overall_cost_usd = nil, want number")
		}
		if view.Verdict.Reason != "no fitting subscription; cheapest overall fallback" {
			t.Errorf("verdict reason = %q", view.Verdict.Reason)
		}
		if !strings.Contains(human, "Warning: no fitting subscription; primary recommendation falls back to cheapest overall: Console PAYG") {
			t.Errorf("human fallback warning missing:\n%s", human)
		}
	})
	t.Run("no feasible setup exits 2 with complete output", func(t *testing.T) {
		f := t13NoFeasibleFixture(t)
		writeDefaultFixtureFiles(t, f, f.workload, f.qualityYAML(t, ""))
		deps := fixtureDeps(f)

		human, stderr, err := runCompareForTest(t, deps)
		requireExitCode(t, err, 2)
		if stderr != "" {
			t.Fatalf("human stderr = %q, want empty", stderr)
		}
		assertGolden(t, "t13_golden9_no_feasible_compare.txt", human)
		if !strings.Contains(human, "PLAN") || !strings.Contains(human, "Warning:") {
			t.Errorf("exit 2 human output incomplete:\n%s", human)
		}

		jsonOut, jsonStderr, jsonErr := runCompareForTest(t, deps, "--json")
		requireExitCode(t, jsonErr, 2)
		if jsonStderr != "" {
			t.Fatalf("json stderr = %q, want empty", jsonStderr)
		}
		assertGolden(t, "t13_golden9_no_feasible_compare.json", jsonOut)
		if !json.Valid([]byte(jsonOut)) {
			t.Fatalf("exit 2 stdout is not valid JSON:\n%s", jsonOut)
		}
		view := decodeCompareJSON(t, []byte(jsonOut))
		if view.Verdict.RecommendedSubscription != nil || view.Verdict.RecommendedSubscriptionCostUSD != nil ||
			view.Verdict.CheapestOverall != nil || view.Verdict.CheapestOverallCostUSD != nil {
			t.Errorf("no feasible verdict fields not all nil: %+v", view.Verdict)
		}
		if view.Verdict.Reason != "no feasible setup" {
			t.Errorf("no feasible reason = %q", view.Verdict.Reason)
		}
		if len(view.Setups) != 3 {
			t.Errorf("exit 2 JSON setups = %d, want 3", len(view.Setups))
		}
	})
}

func TestT13Golden10StaleAndVariantMismatch(t *testing.T) {
	f := t13Golden10Fixture(t)
	writeDefaultFixtureFiles(t, f, f.workload, f.qualityYAML(t, ""))
	deps := fixtureDeps(f)

	human, stderr, err := runCompareForTest(t, deps)
	requireExitCode(t, err, 0)
	if stderr != "" {
		t.Fatalf("human stderr = %q", stderr)
	}
	assertGolden(t, "t13_golden10_compare.txt", human)
	jsonOut, jsonStderr, jsonErr := runCompareForTest(t, deps, "--json")
	requireExitCode(t, jsonErr, 0)
	if jsonStderr != "" {
		t.Fatalf("json stderr = %q", jsonStderr)
	}
	assertGolden(t, "t13_golden10_compare.json", jsonOut)

	view := decodeCompareJSON(t, []byte(jsonOut))
	if view.GeneratedAt != "2026-12-14T00:00:00Z" {
		t.Errorf("generated_at = %q", view.GeneratedAt)
	}
	if view.SchemaVersion != 1 {
		t.Errorf("schema_version = %d", view.SchemaVersion)
	}
	if strings.Contains(jsonOut, `"term"`) || strings.Contains(jsonOut, "\x1b[") {
		t.Errorf("JSON contains forbidden term/color output")
	}
	if !strings.Contains(jsonOut, `"fit": "yes"`) {
		t.Errorf("JSON missing fit enum values")
	}
	for _, want := range []string{
		`"burn_pct": 16.653333333333332`,
		`"burn_pct": 0.009399999999999999`,
	} {
		if !strings.Contains(jsonOut, want) {
			t.Errorf("JSON missing full-precision number %q", want)
		}
	}
	warnings := jsonTopWarnings(t, []byte(jsonOut))
	for _, want := range []string{
		"price data may be stale: plan opencode-go verified_at 2026-11-13",
		"price data may be stale: offering opencode-go/deepseek-v4.1-flash verified_at 2026-11-13",
		"price data may be stale: offering opencode-go-plus/deepseek-v4.1-flash verified_at 2026-11-13",
		`offering "opencode-go/deepseek-v4.1-flash" (model "deepseek-v4.1-flash"): quality evidence variant "DeepSeek V4.1 Flash 1017" does not match offering variant "deepseek-v4.1-flash-preview"; treating as unrated`,
	} {
		if indexString(warnings, want) < 0 {
			t.Errorf("missing warning %q in %#v", want, warnings)
		}
	}
	for _, forbidden := range []string{
		"price data may be stale: plan opencode-go-plus",
		"price data may be stale: plan opencode-console",
		"price data may be stale: offering opencode-console/",
	} {
		for _, warning := range warnings {
			if strings.HasPrefix(warning, forbidden) {
				t.Errorf("unexpected stale warning %q", warning)
			}
		}
	}
	if !equalStrings(jsonTopWarnings(t, []byte(jsonOut)), warningLines(human)) {
		t.Errorf("golden #10 JSON warnings != human warnings")
	}
	// verdict.warnings only contains domain verdict warnings, not freshness.
	variantFound := false
	for _, warning := range view.Verdict.Warnings {
		if strings.HasPrefix(warning, "price data may be stale:") {
			t.Errorf("verdict.warnings contained freshness warning: %q", warning)
		}
		if strings.Contains(warning, "does not match offering variant") {
			variantFound = true
		}
	}
	if !variantFound {
		t.Errorf("verdict.warnings missing domain variant mismatch warning: %#v", view.Verdict.Warnings)
	}
	// PAYG null rules and metered bottleneck object.
	payg := findJSONSetup(t, view, "opencode-console")
	if payg.MonthlyFit != nil || payg.WindowFit != nil || payg.Bottleneck != nil {
		t.Errorf("PAYG null rules violated: %+v", payg)
	}
	if payg.Fit != domain.FitYes || payg.FitScope != domain.FitScopeNoLimits {
		t.Errorf("PAYG fit = %s/%s, want yes/no_limits", payg.Fit, payg.FitScope)
	}
	for _, assignment := range payg.Assignment {
		if assignment.BurnPct != nil {
			t.Errorf("PAYG assignment burn_pct = %v, want nil", *assignment.BurnPct)
		}
	}
	goSetup := findJSONSetup(t, view, "opencode-go")
	if goSetup.MonthlyFit == nil || goSetup.WindowFit == nil || goSetup.Bottleneck == nil {
		t.Errorf("metered setup null rules violated: %+v", goSetup)
	} else if goSetup.Bottleneck.Window != "30d" {
		t.Errorf("Go bottleneck window = %q, want 30d", goSetup.Bottleneck.Window)
	}
	for _, assignment := range goSetup.Assignment {
		if assignment.BurnPct == nil {
			t.Errorf("metered assignment burn_pct = nil for %s", assignment.Offering)
		}
	}
	for _, setup := range view.Setups {
		switch setup.Fit {
		case domain.FitYes, domain.FitNo, domain.FitUnknown:
		default:
			t.Errorf("unexpected fit enum %q", setup.Fit)
		}
	}

	// Rank JSON snapshot with variant mismatch row and stale warnings.
	rankJSON, rankStderr, rankErr := runRankForTest(t, fixtureRankDeps(f), "--task", "hard", "--all", "--json")
	requireExitCode(t, rankErr, 0)
	if rankStderr != "" {
		t.Fatalf("rank stderr = %q", rankStderr)
	}
	assertGolden(t, "t13_golden10_rank_all.json", rankJSON)
	repeatCompare, _, repeatCompareErr := runCompareForTest(t, deps, "--json")
	requireExitCode(t, repeatCompareErr, 0)
	if repeatCompare != jsonOut {
		t.Errorf("compare JSON output is not deterministic across runs")
	}
	repeatRank, _, repeatRankErr := runRankForTest(t, fixtureRankDeps(f), "--task", "hard", "--all", "--json")
	requireExitCode(t, repeatRankErr, 0)
	if repeatRank != rankJSON {
		t.Errorf("rank JSON output is not deterministic across runs")
	}
	rankView := decodeRankJSON(t, []byte(rankJSON))
	if strings.Contains(rankJSON, `"verdict"`) || strings.Contains(rankJSON, `"setups"`) {
		t.Errorf("rank JSON contains compare-only fields")
	}
	foundUnrated := false
	for _, row := range rankView.Rows {
		if row.Offering == "opencode-go/deepseek-v4.1-flash" {
			foundUnrated = true
			if row.Status != "unrated" || row.QualityBand != "unrated" ||
				row.QualityScore != 0 || row.QualityHarness != "synthetic-ds" {
				t.Errorf("variant mismatch row = %+v, want unrated/0/synthetic-ds harness", row)
			}
		}
	}
	if !foundUnrated {
		t.Errorf("rank --all missing variant mismatch row: %+v", rankView.Rows)
	}
	humanRank, humanRankStderr, humanRankErr := runRankForTest(t, fixtureRankDeps(f), "--task", "hard", "--all")
	requireExitCode(t, humanRankErr, 0)
	if humanRankStderr != "" {
		t.Fatalf("rank human stderr = %q", humanRankStderr)
	}
	if !equalStrings(jsonTopWarnings(t, []byte(rankJSON)), warningLines(humanRank)) {
		t.Errorf("rank JSON warnings != human warnings")
	}
}

func TestT13CacheReadNullAndExtraQualityModelKey(t *testing.T) {
	f := t13CloneFixture(t13SyntheticFixture(t))
	t13Offering(t, f.snapshot, "opencode-go/deepseek-v4.1-flash").PriceSchedule.Base.CacheRead = nil
	// Add a quality evidence entry for a model absent from the catalog. The
	// quality loader and CLI must accept it without adding cross-reference
	// validation.
	extra := t13SyntheticEvidence("Ghost Variant", "synthetic-ghost", 30.5)
	f.quality.Evidence["ghost-model"] = []catalog.Evidence{extra}
	f.qualityJSON, _ = json.Marshal(f.quality)
	writeDefaultFixtureFiles(t, f, f.workload, f.qualityYAML(t, ""))
	wantWarning := `offering "opencode-go/deepseek-v4.1-flash": cache_read price is null; using input price`

	for _, tc := range []struct {
		name  string
		human func() (string, string, error)
		json  func() (string, string, error)
	}{
		{
			name: "compare",
			human: func() (string, string, error) {
				return runCompareForTest(t, fixtureDeps(f))
			},
			json: func() (string, string, error) {
				return runCompareForTest(t, fixtureDeps(f), "--json")
			},
		},
		{
			name: "rank",
			human: func() (string, string, error) {
				return runRankForTest(t, fixtureRankDeps(f), "--task", "daily")
			},
			json: func() (string, string, error) {
				return runRankForTest(t, fixtureRankDeps(f), "--task", "daily", "--json")
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			human, stderr, err := tc.human()
			requireExitCode(t, err, 0)
			if stderr != "" {
				t.Fatalf("human stderr = %q", stderr)
			}
			warnings := warningLines(human)
			if indexString(warnings, wantWarning) < 0 {
				t.Errorf("human output missing cache_read warning %q in %#v", wantWarning, warnings)
			}
			jsonOut, jsonStderr, jsonErr := tc.json()
			requireExitCode(t, jsonErr, 0)
			if jsonStderr != "" {
				t.Fatalf("json stderr = %q", jsonStderr)
			}
			if !equalStrings(warningLines(human), jsonTopWarnings(t, []byte(jsonOut))) {
				t.Errorf("JSON warnings != human warnings")
			}
		})
	}
}

func TestT13CompareJSONRendererAndErrorPaths(t *testing.T) {
	f := t13SyntheticFixture(t)
	writeDefaultFixtureFiles(t, f, f.workload, f.qualityYAML(t, ""))
	deps := fixtureDeps(f)

	t.Run("json explain outputs JSON only", func(t *testing.T) {
		jsonOut, stderr, err := runCompareForTest(t, deps, "--json")
		requireExitCode(t, err, 0)
		if stderr != "" {
			t.Fatalf("stderr = %q", stderr)
		}
		explainOut, explainStderr, explainErr := runCompareForTest(t, deps, "--json", "--explain")
		requireExitCode(t, explainErr, 0)
		if explainStderr != "" {
			t.Fatalf("explain stderr = %q", explainStderr)
		}
		if explainOut != jsonOut {
			t.Errorf("--json --explain differs from --json\n--- json ---\n%s--- explain ---\n%s",
				jsonOut, explainOut)
		}
		if strings.Contains(explainOut, "Explain:") || !json.Valid([]byte(explainOut)) {
			t.Errorf("--json --explain did not emit pure JSON:\n%s", explainOut)
		}
	})

	t.Run("json errors exit 1 with empty stdout", func(t *testing.T) {
		badQuality := writeTestFile(t, "bad-quality.yaml", "not: [valid\n")
		for _, tc := range []struct {
			name string
			run  func() (string, string, error)
		}{
			{"compare quality error", func() (string, string, error) {
				return runCompareForTest(t, deps, "--json", "--quality", badQuality)
			}},
			{"rank quality error", func() (string, string, error) {
				return runRankForTest(t, fixtureRankDeps(f), "--task", "hard", "--json", "--quality", badQuality)
			}},
			{"compare unknown plan", func() (string, string, error) {
				return runCompareForTest(t, deps, "--json", "--plan", "unknown")
			}},
			{"rank unknown flag", func() (string, string, error) {
				return runRankForTest(t, fixtureRankDeps(f), "--task", "hard", "--json", "--bogus")
			}},
		} {
			stdout, stderr, err := tc.run()
			requireExitCode(t, err, 1)
			if stdout != "" {
				t.Errorf("%s stdout = %q, want empty", tc.name, stdout)
			}
			if !strings.Contains(stderr, "Error:") {
				t.Errorf("%s stderr = %q, want Error prefix", tc.name, stderr)
			}
		}
	})

	t.Run("default missing quality JSON exits 2 with complete JSON", func(t *testing.T) {
		writeDefaultFixtureFiles(t, f, f.workload, nil)
		stdout, stderr, err := runCompareForTest(t, deps, "--json")
		requireExitCode(t, err, 2)
		if stderr != "" {
			t.Fatalf("stderr = %q, want empty", stderr)
		}
		if !json.Valid([]byte(stdout)) {
			t.Fatalf("stdout is not pure JSON:\n%s", stdout)
		}
		warnings := jsonTopWarnings(t, []byte(stdout))
		found := false
		for _, warning := range warnings {
			if strings.Contains(warning, "local quality file not found") {
				found = true
			}
		}
		if !found {
			t.Errorf("missing default quality warning in %#v", warnings)
		}
		// Restore valid quality for any subsequent subtests.
		writeDefaultFixtureFiles(t, f, f.workload, f.qualityYAML(t, ""))
	})
}

// --- small JSON decoding/assertion helpers used by T13 tests ---

type compareJSONForTest struct {
	SchemaVersion int    `json:"schema_version"`
	GeneratedAt   string `json:"generated_at"`
	Verdict       struct {
		RecommendedSubscription        *string  `json:"recommended_subscription"`
		RecommendedSubscriptionCostUSD *float64 `json:"recommended_subscription_cost_usd"`
		CheapestOverall                *string  `json:"cheapest_overall"`
		CheapestOverallCostUSD         *float64 `json:"cheapest_overall_cost_usd"`
		Reason                         string   `json:"reason"`
		Warnings                       []string `json:"warnings"`
	} `json:"verdict"`
	Setups []compareSetupForTest `json:"setups"`
}

type compareSetupForTest struct {
	Plan          string                     `json:"plan"`
	ActualCostUSD float64                    `json:"actual_cost_usd"`
	Fit           string                     `json:"fit"`
	FitScope      string                     `json:"fit_scope"`
	MonthlyFit    *bool                      `json:"monthly_fit"`
	WindowFit     *bool                      `json:"window_fit"`
	Bottleneck    *compareBottleneckForTest  `json:"bottleneck"`
	Assignment    []compareAssignmentForTest `json:"assignment"`
}

type compareBottleneckForTest struct {
	Window   string  `json:"window"`
	BurnPct  float64 `json:"burn_pct"`
	LimitPct float64 `json:"limit_pct"`
	Ratio    float64 `json:"ratio"`
}

type compareAssignmentForTest struct {
	Task             string   `json:"task"`
	Model            string   `json:"model"`
	Offering         string   `json:"offering"`
	ListCostUSD      float64  `json:"list_cost_usd"`
	BurnPct          *float64 `json:"burn_pct"`
	EffectiveCostUSD float64  `json:"effective_cost_usd"`
}

type rankJSONForTest struct {
	SchemaVersion int                      `json:"schema_version"`
	GeneratedAt   string                   `json:"generated_at"`
	Task          string                   `json:"task"`
	QualityFloor  string                   `json:"quality_floor"`
	Rows          []rankRowForTest         `json:"rows"`
	Sensitivity   []rankSensitivityForTest `json:"sensitivity"`
	Warnings      []string                 `json:"warnings"`
}

type rankRowForTest struct {
	Model            string   `json:"model"`
	ModelName        string   `json:"model_name"`
	Plan             string   `json:"plan"`
	Offering         string   `json:"offering"`
	ListCostUSD      float64  `json:"list_cost_usd"`
	BurnPct          *float64 `json:"burn_pct"`
	EffectiveCostUSD float64  `json:"effective_cost_usd"`
	QualityBand      string   `json:"quality_band"`
	QualityScore     float64  `json:"quality_score"`
	QualityHarness   string   `json:"quality_harness"`
	Status           string   `json:"status"`
}

type rankSensitivityForTest struct {
	Task     string                `json:"task"`
	Plan     string                `json:"plan"`
	Excluded []rankExcludedForTest `json:"excluded"`
}

type rankExcludedForTest struct {
	Task             string   `json:"task"`
	Plan             string   `json:"plan"`
	Offering         string   `json:"offering"`
	Model            string   `json:"model"`
	ModelName        string   `json:"model_name"`
	Reason           string   `json:"reason"`
	ListCostUSD      float64  `json:"list_cost_usd"`
	BurnPct          *float64 `json:"burn_pct"`
	EffectiveCostUSD float64  `json:"effective_cost_usd"`
	SelectedOffering string   `json:"selected_offering"`
	CostRatio        float64  `json:"cost_ratio"`
	CostBasis        string   `json:"cost_basis"`
}

func decodeCompareJSON(t *testing.T, data []byte) compareJSONForTest {
	t.Helper()
	var view compareJSONForTest
	if err := json.Unmarshal(data, &view); err != nil {
		t.Fatalf("decode compare JSON: %v\n%s", err, data)
	}
	return view
}

func decodeRankJSON(t *testing.T, data []byte) rankJSONForTest {
	t.Helper()
	var view rankJSONForTest
	if err := json.Unmarshal(data, &view); err != nil {
		t.Fatalf("decode rank JSON: %v\n%s", err, data)
	}
	return view
}

func jsonTopWarnings(t *testing.T, data []byte) []string {
	t.Helper()
	var doc struct {
		Warnings []string `json:"warnings"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatalf("decode JSON warnings: %v\n%s", err, data)
	}
	return doc.Warnings
}

func findJSONSetup(t *testing.T, view compareJSONForTest, planID string) compareSetupForTest {
	t.Helper()
	for _, setup := range view.Setups {
		if setup.Plan == planID {
			return setup
		}
	}
	t.Fatalf("setup for plan %q not found", planID)
	return compareSetupForTest{}
}

func assignmentOfferingIDs(t *testing.T, setup compareSetupForTest) []string {
	t.Helper()
	ids := make([]string, 0, len(setup.Assignment))
	for _, assignment := range setup.Assignment {
		ids = append(ids, assignment.Offering)
	}
	return ids
}

func freshnessWarnings(warnings []string) []string {
	result := make([]string, 0)
	for _, warning := range warnings {
		if strings.HasPrefix(warning, "price data may be stale:") ||
			strings.Contains(warning, " expired on ") &&
				strings.HasSuffix(warning, "; excluded") ||
			strings.HasSuffix(warning, " is promo; expiry not published") {
			result = append(result, warning)
		}
	}
	return result
}

func requireIncreasingWarningIndices(t *testing.T, warnings, wanted []string) {
	t.Helper()
	last := -1
	for _, want := range wanted {
		idx := indexString(warnings, want)
		if idx < 0 {
			t.Errorf("missing warning %q", want)
			continue
		}
		if idx <= last {
			t.Errorf("warning %q at index %d, want > %d (order %#v)", want, idx, last, warnings)
		}
		last = idx
	}
}

func indexString(values []string, want string) int {
	for i, value := range values {
		if value == want {
			return i
		}
	}
	return -1
}

func countString(values []string, want string) int {
	count := 0
	for _, value := range values {
		if value == want {
			count++
		}
	}
	return count
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
