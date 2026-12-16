package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gopkg.in/yaml.v3"

	"quotasim/internal/catalog"
	"quotasim/internal/config"
)

type fixtureData struct {
	snapshot    *catalog.Snapshot
	workload    *catalog.Workload
	quality     *catalog.Quality
	qualityJSON json.RawMessage
}

func loadFixtureData(t *testing.T) fixtureData {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "testdata", "golden", "fixture.yaml"))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	jsonData, err := catalog.YAMLToJSON(raw)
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
	return fixtureData{
		snapshot: &catalog.Snapshot{
			Plans:     plans,
			Models:    models,
			Offerings: offerings,
		},
		workload:    workload,
		quality:     quality,
		qualityJSON: append(json.RawMessage(nil), sections["quality"]...),
	}
}

func (f fixtureData) qualityYAML(t *testing.T, removeModel string) []byte {
	t.Helper()
	var doc map[string]any
	if err := json.Unmarshal(f.qualityJSON, &doc); err != nil {
		t.Fatalf("unmarshal fixture quality: %v", err)
	}
	if removeModel != "" {
		evidence, ok := doc["evidence"].(map[string]any)
		if !ok {
			t.Fatal("fixture quality evidence is not an object")
		}
		delete(evidence, removeModel)
	}
	data, err := yaml.Marshal(doc)
	if err != nil {
		t.Fatalf("marshal fixture quality to YAML: %v", err)
	}
	return data
}

func fixtureNow() time.Time {
	return time.Date(2026, time.December, 14, 0, 0, 0, 0, time.UTC)
}

func fixtureDeps(f fixtureData) compareDeps {
	deps := defaultCompareDeps()
	deps.loadSnapshot = func() (*catalog.Snapshot, error) {
		return f.snapshot, nil
	}
	deps.now = fixtureNow
	deps.loadCatalogDir = catalog.LoadSnapshotDir
	return deps
}

func runCompareForTest(t *testing.T, deps compareDeps, args ...string) (string, string, error) {
	t.Helper()
	cmd := newCompareCmd(deps)
	var out, errBuf bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errBuf)
	cmd.SetArgs(args)
	err := cmd.Execute()
	return out.String(), errBuf.String(), err
}

func writeDefaultFixtureFiles(
	t *testing.T,
	f fixtureData,
	workload *catalog.Workload,
	qualityYAML []byte,
) (string, string) {
	t.Helper()
	setupInitEnv(t)
	workloadPath, err := config.DefaultWorkloadPath()
	if err != nil {
		t.Fatalf("DefaultWorkloadPath: %v", err)
	}
	if err := config.SaveWorkload(workloadPath, workload, true); err != nil {
		t.Fatalf("SaveWorkload: %v", err)
	}
	qualityPath, err := config.DefaultQualityPath()
	if err != nil {
		t.Fatalf("DefaultQualityPath: %v", err)
	}
	if qualityYAML != nil {
		if err := os.WriteFile(qualityPath, qualityYAML, 0o644); err != nil {
			t.Fatalf("write default quality: %v", err)
		}
	}
	return workloadPath, qualityPath
}

func writeTestFile(t *testing.T, name, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
	return path
}

func requireExitCode(t *testing.T, err error, want int) {
	t.Helper()
	if err == nil {
		if want != 0 {
			t.Fatalf("error = nil, want ExitError code %d", want)
		}
		return
	}
	var exitErr *ExitError
	if !errors.As(err, &exitErr) {
		t.Fatalf("error %v is not *ExitError, want code %d", err, want)
	}
	if exitErr.Code != want {
		t.Fatalf("exit code = %d (%v), want %d", exitErr.Code, err, want)
	}
}

func readGolden(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "testdata", "golden", name))
	if err != nil {
		t.Fatalf("read golden %s: %v", name, err)
	}
	return string(data)
}

func assertGolden(t *testing.T, name, got string) {
	t.Helper()
	want := readGolden(t, name)
	if got != want {
		t.Errorf("%s mismatch\n--- got ---\n%s--- want ---\n%s", name, got, want)
	}
}

func TestCompareGoldenDefault(t *testing.T) {
	f := loadFixtureData(t)
	_, qualityPath := writeDefaultFixtureFiles(t, f, f.workload, f.qualityYAML(t, ""))
	stdout, stderr, err := runCompareForTest(t, fixtureDeps(f))
	requireExitCode(t, err, 0)
	if stderr != "" {
		t.Fatalf("stderr = %q, want empty", stderr)
	}
	assertGolden(t, "compare_default.txt", stdout)

	for _, want := range []string{
		"Verdict: Cheapest point estimate: Console PAYG $9.95. Cheapest fitting subscription: OpenCode Go $10 (monthly 15.5%, 5h 1.2%; monthly is the tightest checked limit).",
		"OpenCode Go",
		"Go Plus",
		"Console PAYG",
		"9.95",
		"daily=DeepSeek V4.1 Flash, hard=Kimi K3.1 Pro",
		"monthly 15.5%",
		"monthly 7.7%",
	} {
		if !strings.Contains(stdout, want) {
			t.Errorf("default output missing %q\n%s", want, stdout)
		}
	}
	for _, token := range []string{
		"Ollama", "annual terms", "payg overflow", "Go Teams", "multi-source quality", "catalog-sync",
	} {
		found := false
		for _, line := range strings.Split(stdout, "\n") {
			if strings.HasPrefix(line, "Warning: ") && strings.Contains(line, token) {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("default warnings missing Warning line for %q\n%s", token, stdout)
		}
	}
	seenWarnings := map[string]bool{}
	for _, line := range strings.Split(stdout, "\n") {
		if !strings.HasPrefix(line, "Warning: ") {
			continue
		}
		if seenWarnings[line] {
			t.Errorf("duplicate warning line %q", line)
		}
		seenWarnings[line] = true
	}
	if _, err := os.Stat(qualityPath); err != nil {
		t.Errorf("default quality file disappeared/unreadable: %v", err)
	}
}

func TestComparePlanSubset(t *testing.T) {
	f := loadFixtureData(t)
	writeDefaultFixtureFiles(t, f, f.workload, f.qualityYAML(t, ""))
	deps := fixtureDeps(f)

	t.Run("go", func(t *testing.T) {
		stdout, stderr, err := runCompareForTest(t, deps, "--plan", "go")
		requireExitCode(t, err, 0)
		if stderr != "" {
			t.Errorf("stderr = %q, want empty", stderr)
		}
		assertGolden(t, "compare_plan_go.txt", stdout)
		if strings.Contains(stdout, "Console PAYG  9.95") || strings.Contains(stdout, "Go Plus      40") {
			t.Errorf("--plan go kept other plan rows:\n%s", stdout)
		}
	})

	t.Run("go-plus", func(t *testing.T) {
		stdout, stderr, err := runCompareForTest(t, deps, "--plan", "go-plus")
		requireExitCode(t, err, 0)
		if stderr != "" {
			t.Errorf("stderr = %q, want empty", stderr)
		}
		if !strings.Contains(stdout, "Verdict: Cheapest point estimate: Go Plus $40. Cheapest fitting subscription: Go Plus $40 (monthly 7.7%, 5h 0.6%; monthly is the tightest checked limit).") {
			t.Errorf("unexpected go-plus verdict:\n%s", stdout)
		}
		if !strings.Contains(stdout, "PLAN") || !strings.Contains(stdout, "ACTUAL $/MO") {
			t.Errorf("go-plus output missing table header:\n%s", stdout)
		}
		if strings.Contains(stdout, "\nOpenCode Go ") || strings.Contains(stdout, "\nConsole PAYG ") {
			t.Errorf("--plan go-plus kept other plan rows:\n%s", stdout)
		}
	})

	t.Run("payg falls back to cheapest overall without exit 2", func(t *testing.T) {
		stdout, stderr, err := runCompareForTest(t, deps, "--plan", "payg")
		requireExitCode(t, err, 0)
		if stderr != "" {
			t.Errorf("stderr = %q, want empty", stderr)
		}
		if !strings.Contains(stdout, "Verdict: Cheapest point estimate: Console PAYG $9.95. Cheapest fitting subscription: none.") {
			t.Errorf("unexpected payg verdict:\n%s", stdout)
		}
		if !strings.Contains(stdout, "Warning: no fitting subscription; primary recommendation falls back to cheapest overall: Console PAYG") {
			t.Errorf("missing fallback warning:\n%s", stdout)
		}
		if !strings.Contains(stdout, "daily=DeepSeek V4.1 Flash, hard=Kimi K3.1 Pro") {
			t.Errorf("payg row missing assignment:\n%s", stdout)
		}
	})
}

func TestComparePlanAndFlagErrors(t *testing.T) {
	f := loadFixtureData(t)
	deps := fixtureDeps(f)

	t.Run("unknown plan", func(t *testing.T) {
		stdout, stderr, err := runCompareForTest(t, deps, "--plan", "team")
		requireExitCode(t, err, 1)
		if stdout != "" {
			t.Errorf("stdout = %q, want empty", stdout)
		}
		if !strings.Contains(stderr, "unknown plan") || !strings.Contains(stderr, "go|go-plus|payg") {
			t.Errorf("stderr = %q, want unknown plan and choices", stderr)
		}
	})

	t.Run("unknown flag", func(t *testing.T) {
		stdout, stderr, err := runCompareForTest(t, deps, "--bogus")
		requireExitCode(t, err, 1)
		if stdout != "" {
			t.Errorf("stdout = %q, want empty", stdout)
		}
		if !strings.Contains(stderr, "Error:") {
			t.Errorf("stderr = %q, want Error prefix", stderr)
		}
	})

	t.Run("positional argument", func(t *testing.T) {
		stdout, stderr, err := runCompareForTest(t, deps, "extra")
		requireExitCode(t, err, 1)
		if stdout != "" {
			t.Errorf("stdout = %q, want empty", stdout)
		}
		if !strings.Contains(stderr, "no positional arguments") {
			t.Errorf("stderr = %q, want positional argument error", stderr)
		}
	})
}

func workloadWithoutPeaks(w *catalog.Workload) *catalog.Workload {
	copy := *w
	copy.Peaks = nil
	return &copy
}

func TestCompareNoPeaks(t *testing.T) {
	f := loadFixtureData(t)
	noPeaks := workloadWithoutPeaks(f.workload)
	writeDefaultFixtureFiles(t, f, noPeaks, f.qualityYAML(t, ""))
	stdout, stderr, err := runCompareForTest(t, fixtureDeps(f))
	requireExitCode(t, err, 0)
	if stderr != "" {
		t.Fatalf("stderr = %q, want empty", stderr)
	}
	assertGolden(t, "compare_no_peaks.txt", stdout)
	if !strings.Contains(stdout, "unknown (monthly only)") || !strings.Contains(stdout, "monthly only") {
		t.Errorf("no-peaks output missing fit=unknown/monthly only:\n%s", stdout)
	}
	if !strings.Contains(stdout, "Verdict: Cheapest point estimate: Console PAYG $9.95. Cheapest fitting subscription: OpenCode Go $10 (monthly 15.5%; monthly is the tightest checked limit).") {
		t.Errorf("unexpected no-peaks verdict:\n%s", stdout)
	}
	if !strings.Contains(stdout, "Warning: peaks not provided") {
		t.Errorf("missing no-peaks warning:\n%s", stdout)
	}
	for _, line := range strings.Split(stdout, "\n") {
		if strings.Contains(line, "OpenCode Go ") && strings.Contains(line, " yes ") {
			t.Errorf("metered row claimed yes without peaks: %s", line)
		}
	}
}

func TestCompareExplain(t *testing.T) {
	f := loadFixtureData(t)
	writeDefaultFixtureFiles(t, f, f.workload, f.qualityYAML(t, ""))
	deps := fixtureDeps(f)

	t.Run("go tasks time weighting and selected evidence", func(t *testing.T) {
		stdout, stderr, err := runCompareForTest(t, deps, "--plan", "go", "--explain")
		requireExitCode(t, err, 0)
		if stderr != "" {
			t.Errorf("stderr = %q, want empty", stderr)
		}
		verdictIndex := strings.Index(stdout, "Verdict:")
		tableHeaderIndex := strings.Index(stdout, "PLAN")
		explainIndex := strings.Index(stdout, "Explain:")
		warningIndex := strings.Index(stdout, "Warning: ")
		if !(verdictIndex >= 0 && verdictIndex < tableHeaderIndex && tableHeaderIndex < explainIndex && explainIndex < warningIndex) {
			t.Errorf("section order wrong: verdict=%d table=%d explain=%d warnings=%d\n%s",
				verdictIndex, tableHeaderIndex, explainIndex, warningIndex, stdout)
		}
		for _, want := range []string{
			"Task: daily (DeepSeek V4.1 Flash, opencode-go/deepseek-v4.1-flash)",
			"list_cost_usd: 0.005484",
			"burn_pct: 0.005484%",
			"effective_cost_usd: 0.0005484",
			"per_month: 300",
			"timezone: Etc/GMT+7",
			"reference_week=2026-12-14",
			"active_hours: mon,tue,wed,thu,fri 09:00-18:00",
			"multiplier: 1",
			"share_base: 1",
			"share_w: [0, 0]",
			"band: standard",
			"score: 36.8",
			"harness: deepseek-harness",
			"variant: DeepSeek V4.1 Flash 1017",
			"match: exact",
			"source: independent",
			"source_url: https://artificialanalysis.ai/agents/coding-agents",
			"measured_at: 2026-12-12",
			"Task: hard (Kimi K3.1 Pro, opencode-go/kimi-k3.1-pro)",
			"list_cost_usd: 0.332",
			"band: strong",
			"score: 48.6",
			"harness: kimi-code-cli",
		} {
			if !strings.Contains(stdout, want) {
				t.Errorf("explain output missing %q\n%s", want, stdout)
			}
		}
	})

	t.Run("payg burn is dash", func(t *testing.T) {
		stdout, stderr, err := runCompareForTest(t, deps, "--plan", "payg", "--explain")
		requireExitCode(t, err, 0)
		if stderr != "" {
			t.Errorf("stderr = %q, want empty", stderr)
		}
		if !strings.Contains(stdout, "burn_pct: —") {
			t.Errorf("PAYG explain missing burn dash:\n%s", stdout)
		}
		if !strings.Contains(stdout, "effective_cost_usd: 0.005484") {
			t.Errorf("PAYG explain missing effective=list cost:\n%s", stdout)
		}
	})

	t.Run("time weighting shares from ComputeTimeWeighting", func(t *testing.T) {
		copy := *f.workload
		copy.TimeProfile = f.workload.TimeProfile
		copy.TimeProfile.Timezone = "Etc/GMT-8"
		qualityPath := writeTestFile(t, "quality.yaml", string(f.qualityYAML(t, "glm-5.3-flash")))
		workloadPath := writeTestFile(t, "workload.yaml", string(mustRenderWorkload(t, &copy)))
		stdout, stderr, err := runCompareForTest(t, deps,
			"--plan", "go", "--explain", "--config", workloadPath, "--quality", qualityPath)
		requireExitCode(t, err, 0)
		if stderr != "" {
			t.Errorf("stderr = %q, want empty", stderr)
		}
		for _, want := range []string{
			"Task: daily (DeepSeek V4.1 Flash, opencode-go/deepseek-v4.1-flash)",
			"timezone: Etc/GMT-8",
			"multiplier: 1.7777777777777777",
			"share_base: 0.22222222222222232",
			"share_w: [0.3333333333333333, 0.4444444444444444]",
		} {
			if !strings.Contains(stdout, want) {
				t.Errorf("UTC+8 explain missing %q\n%s", want, stdout)
			}
		}
	})
}

func mustRenderWorkload(t *testing.T, workload *catalog.Workload) []byte {
	t.Helper()
	data, err := config.RenderWorkload(workload)
	if err != nil {
		t.Fatalf("RenderWorkload: %v", err)
	}
	if _, err := catalog.LoadWorkload(data); err != nil {
		t.Fatalf("generated workload invalid: %v\n%s", err, data)
	}
	return data
}

func TestCompareAllowUnrated(t *testing.T) {
	f := loadFixtureData(t)
	writeDefaultFixtureFiles(t, f, f.workload, f.qualityYAML(t, ""))
	deps := fixtureDeps(f)

	t.Run("forced unrated assignment and warning", func(t *testing.T) {
		stdout, stderr, err := runCompareForTest(t, deps, "--allow-unrated")
		requireExitCode(t, err, 0)
		if stderr != "" {
			t.Errorf("stderr = %q, want empty", stderr)
		}
		if !strings.Contains(stdout, "hard=MiniMax-M3") {
			t.Errorf("allow-unrated did not force MiniMax-M3 for Go hard:\n%s", stdout)
		}
		if !strings.Contains(stdout, "Warning: --allow-unrated: unrated offerings are allowed into assignments and marked unrated with score 0") {
			t.Errorf("missing --allow-unrated warning:\n%s", stdout)
		}
	})

	t.Run("explain marks unrated with zero score and dashes", func(t *testing.T) {
		stdout, stderr, err := runCompareForTest(t, deps, "--plan", "go", "--allow-unrated", "--explain")
		requireExitCode(t, err, 0)
		if stderr != "" {
			t.Errorf("stderr = %q, want empty", stderr)
		}
		hardIndex := strings.Index(stdout, "Task: hard (MiniMax-M3, opencode-go/minimax-m3)")
		if hardIndex < 0 {
			t.Fatalf("explain missing forced MiniMax-M3 hard block:\n%s", stdout)
		}
		block := stdout[hardIndex:]
		for _, want := range []string{
			"band: unrated",
			"score: —",
			"harness: —",
			"variant: —",
			"match: —",
			"source: —",
			"source_url: —",
			"measured_at: —",
		} {
			if !strings.Contains(block, want) {
				t.Errorf("unrated explain block missing %q\n%s", want, block)
			}
		}
	})
}

func TestCompareQualityLoading(t *testing.T) {
	f := loadFixtureData(t)
	deps := fixtureDeps(f)

	const validEmptyEvidence = `benchmark:
  id: aa-coding-agent
  version: "2.1"
  source_url: https://example.test/benchmark
  measured_at: 2026-12-12
bands:
  - { id: frontier, min: 55 }
  - { id: strong, min: 45 }
  - { id: standard, min: 30 }
  - { id: basic, min: 0 }
evidence: {}
`

	t.Run("default missing warns and exits 2 when all unrated", func(t *testing.T) {
		_, qualityPath := writeDefaultFixtureFiles(t, f, f.workload, nil)
		stdout, stderr, err := runCompareForTest(t, deps)
		requireExitCode(t, err, 2)
		if stderr != "" {
			t.Errorf("stderr = %q, want empty", stderr)
		}
		if !strings.Contains(stdout, "Verdict: Cheapest point estimate: none. Cheapest fitting subscription: none.") {
			t.Errorf("missing none verdict:\n%s", stdout)
		}
		if !strings.Contains(stdout, "no (no eligible model)") || !strings.Contains(stdout, "daily=no eligible model, hard=no eligible model") {
			t.Errorf("missing no-eligible table rows:\n%s", stdout)
		}
		wantWarning := "local quality file not found at " + qualityPath
		if !strings.Contains(stdout, wantWarning) || !strings.Contains(stdout, "all models are treated as unrated") {
			t.Errorf("missing default quality warning with path %q:\n%s", qualityPath, stdout)
		}
		if _, statErr := os.Stat(qualityPath); !errors.Is(statErr, os.ErrNotExist) {
			t.Errorf("compare wrote default quality file: stat err = %v", statErr)
		}
	})

	t.Run("default missing with allow-unrated continues", func(t *testing.T) {
		_, qualityPath := writeDefaultFixtureFiles(t, f, f.workload, nil)
		stdout, stderr, err := runCompareForTest(t, deps, "--allow-unrated")
		requireExitCode(t, err, 0)
		if stderr != "" {
			t.Errorf("stderr = %q, want empty", stderr)
		}
		if !strings.Contains(stdout, qualityPath) || !strings.Contains(stdout, "Warning: --allow-unrated") {
			t.Errorf("missing quality path or allow-unrated warning:\n%s", stdout)
		}
	})

	t.Run("default valid empty evidence warns and exits 2", func(t *testing.T) {
		_, qualityPath := writeDefaultFixtureFiles(t, f, f.workload, []byte(validEmptyEvidence))
		stdout, stderr, err := runCompareForTest(t, deps)
		requireExitCode(t, err, 2)
		if stderr != "" {
			t.Errorf("stderr = %q, want empty", stderr)
		}
		if !strings.Contains(stdout, "empty evidence") || !strings.Contains(stdout, qualityPath) {
			t.Errorf("missing empty evidence warning with path:\n%s", stdout)
		}
	})

	t.Run("explicit valid empty evidence warns and exits 2", func(t *testing.T) {
		writeDefaultFixtureFiles(t, f, f.workload, nil)
		qualityPath := writeTestFile(t, "quality.yaml", validEmptyEvidence)
		stdout, stderr, err := runCompareForTest(t, deps, "--quality", qualityPath)
		requireExitCode(t, err, 2)
		if stderr != "" {
			t.Errorf("stderr = %q, want empty", stderr)
		}
		if !strings.Contains(stdout, "empty evidence") || !strings.Contains(stdout, "all models are treated as unrated") {
			t.Errorf("missing empty evidence warning:\n%s", stdout)
		}
	})

	t.Run("explicit missing unreadable and invalid exit 1", func(t *testing.T) {
		writeDefaultFixtureFiles(t, f, f.workload, nil)
		missing := filepath.Join(t.TempDir(), "missing.yaml")
		dir := t.TempDir()
		zero := writeTestFile(t, "zero.yaml", "")
		missingField := writeTestFile(t, "missing-field.yaml", "benchmark:\n  id: aa-coding-agent\n")
		badBenchmark := writeTestFile(t, "bad-benchmark.yaml", strings.Replace(validEmptyEvidence, `version: "2.1"`, `version: "2.0"`, 1))
		badSchema := writeTestFile(t, "bad-schema.yaml", "not: [valid\n")

		cases := []struct {
			name string
			path string
		}{
			{"missing", missing},
			{"directory", dir},
			{"zero bytes", zero},
			{"missing required fields", missingField},
			{"benchmark mismatch", badBenchmark},
			{"invalid schema", badSchema},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				stdout, stderr, err := runCompareForTest(t, deps, "--quality", tc.path)
				requireExitCode(t, err, 1)
				if stdout != "" {
					t.Errorf("stdout = %q, want empty", stdout)
				}
				if !strings.Contains(stderr, "Error:") {
					t.Errorf("stderr = %q, want Error prefix", stderr)
				}
			})
		}
	})

	t.Run("explicit quality file is never rewritten", func(t *testing.T) {
		writeDefaultFixtureFiles(t, f, f.workload, nil)
		content := string(f.qualityYAML(t, ""))
		qualityPath := writeTestFile(t, "quality.yaml", content)
		_, _, err := runCompareForTest(t, deps, "--quality", qualityPath)
		requireExitCode(t, err, 0)
		after, readErr := os.ReadFile(qualityPath)
		if readErr != nil {
			t.Fatalf("read quality after compare: %v", readErr)
		}
		if string(after) != content {
			t.Errorf("explicit quality file changed during compare")
		}
	})
}

func TestCompareConfigAndWorkloadValidation(t *testing.T) {
	f := loadFixtureData(t)
	deps := fixtureDeps(f)

	t.Run("default workload missing exits 1", func(t *testing.T) {
		setupInitEnv(t)
		stdout, stderr, err := runCompareForTest(t, deps)
		requireExitCode(t, err, 1)
		if stdout != "" {
			t.Errorf("stdout = %q, want empty", stdout)
		}
		if !strings.Contains(stderr, "load workload") {
			t.Errorf("stderr = %q, want workload error", stderr)
		}
	})

	t.Run("default workload invalid exits 1", func(t *testing.T) {
		writeDefaultFixtureFiles(t, f, f.workload, f.qualityYAML(t, ""))
		workloadPath, err := config.DefaultWorkloadPath()
		if err != nil {
			t.Fatalf("DefaultWorkloadPath: %v", err)
		}
		if err := os.WriteFile(workloadPath, []byte("version: 1\n"), 0o644); err != nil {
			t.Fatalf("write invalid default workload: %v", err)
		}
		stdout, stderr, runErr := runCompareForTest(t, deps)
		requireExitCode(t, runErr, 1)
		if stdout != "" {
			t.Errorf("stdout = %q, want empty", stdout)
		}
		if !strings.Contains(stderr, "Error:") {
			t.Errorf("stderr = %q, want Error prefix", stderr)
		}
	})

	t.Run("config overrides default workload path", func(t *testing.T) {
		setupInitEnv(t) // no default workload file
		custom := workloadWithoutPeaks(f.workload)
		workloadPath := writeTestFile(t, "workload.yaml", string(mustRenderWorkload(t, custom)))
		qualityPath := writeTestFile(t, "quality.yaml", string(f.qualityYAML(t, "")))
		stdout, stderr, err := runCompareForTest(t, deps,
			"--config", workloadPath, "--quality", qualityPath)
		requireExitCode(t, err, 0)
		if stderr != "" {
			t.Errorf("stderr = %q, want empty", stderr)
		}
		if !strings.Contains(stdout, "unknown (monthly only)") {
			t.Errorf("--config workload did not take effect:\n%s", stdout)
		}
	})

	t.Run("explicit config missing or invalid exits 1", func(t *testing.T) {
		writeDefaultFixtureFiles(t, f, f.workload, f.qualityYAML(t, ""))
		missing := filepath.Join(t.TempDir(), "missing.yaml")
		_, stderr, err := runCompareForTest(t, deps, "--config", missing)
		requireExitCode(t, err, 1)
		if !strings.Contains(stderr, "load workload") {
			t.Errorf("stderr = %q, want workload error", stderr)
		}
		invalid := writeTestFile(t, "invalid.yaml", "version: 1\n")
		stdout, stderr, err := runCompareForTest(t, deps, "--config", invalid)
		requireExitCode(t, err, 1)
		if stdout != "" || !strings.Contains(stderr, "Error:") {
			t.Errorf("invalid config stdout=%q stderr=%q", stdout, stderr)
		}
	})
}

func TestCompareNoOpVisibilityFlags(t *testing.T) {
	f := loadFixtureData(t)
	writeDefaultFixtureFiles(t, f, f.workload, f.qualityYAML(t, ""))
	deps := fixtureDeps(f)

	baseline, baseStderr, baseErr := runCompareForTest(t, deps)
	requireExitCode(t, baseErr, 0)
	if baseStderr != "" {
		t.Fatalf("baseline stderr = %q", baseStderr)
	}
	withFlags, stderr, err := runCompareForTest(t, deps, "--include-free", "--allow-training")
	requireExitCode(t, err, 0)
	if stderr != "" {
		t.Errorf("stderr = %q, want empty", stderr)
	}
	if withFlags != baseline {
		t.Errorf("--include-free/--allow-training changed compare output\n--- baseline ---\n%s--- flags ---\n%s", baseline, withFlags)
	}
}

func TestCompareRootRegistersCommand(t *testing.T) {
	cmd := NewRootCmd()
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetArgs([]string{"--help"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("root --help: %v", err)
	}
	if !strings.Contains(out.String(), "compare") {
		t.Errorf("root help does not list compare:\n%s", out.String())
	}
}
