package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"quotasim/internal/catalog"
	"quotasim/internal/config"
)

func fixtureRankDeps(f fixtureData) rankDeps {
	deps := defaultRankDeps()
	deps.loadSnapshot = func() (*catalog.Snapshot, error) {
		return f.snapshot, nil
	}
	return deps
}

func runRankForTest(t *testing.T, deps rankDeps, args ...string) (string, string, error) {
	t.Helper()
	cmd := newRankCmd(deps)
	var out, errBuf bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errBuf)
	cmd.SetArgs(args)
	err := cmd.Execute()
	return out.String(), errBuf.String(), err
}

func sectionParts(t *testing.T, stdout string) []string {
	t.Helper()
	parts := strings.Split(stdout, "\n\n")
	if len(parts) < 2 {
		t.Fatalf("output has fewer than 2 sections:\n%s", stdout)
	}
	return parts
}

func tableSection(t *testing.T, stdout string) string {
	t.Helper()
	return sectionParts(t, stdout)[1]
}

func afterTableSection(t *testing.T, stdout string) string {
	t.Helper()
	parts := sectionParts(t, stdout)
	if len(parts) < 3 {
		return ""
	}
	return strings.Join(parts[2:], "\n\n")
}

func tableLines(table string) []string {
	return strings.Split(strings.TrimRight(table, "\n"), "\n")
}

func lastField(line string) string {
	fields := strings.Fields(strings.TrimRight(line, " "))
	if len(fields) == 0 {
		return ""
	}
	return fields[len(fields)-1]
}

func findLineWithPrefix(text, prefix string) string {
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(line, prefix) {
			return line
		}
	}
	return ""
}

func lineContaining(text, substr string) string {
	for _, line := range strings.Split(text, "\n") {
		if strings.Contains(line, substr) {
			return line
		}
	}
	return ""
}

func ptrFloat64(value float64) *float64 {
	return &value
}

func syntheticStatusFixture(t *testing.T, f fixtureData) fixtureData {
	t.Helper()
	models := append([]catalog.Model(nil), f.snapshot.Models.Models...)
	for _, m := range []catalog.Model{
		{ID: "promo-model", Name: "Promo Model", Vendor: "Synthetic", Context: 128000, OpenWeights: true, Family: "synthetic", ReleaseDate: "2026-12-01"},
		{ID: "train-model", Name: "Train Model", Vendor: "Synthetic", Context: 128000, OpenWeights: true, Family: "synthetic", ReleaseDate: "2026-12-01"},
		{ID: "unmetered-model", Name: "Unmetered Model", Vendor: "Synthetic", Context: 128000, OpenWeights: true, Family: "synthetic", ReleaseDate: "2026-12-01"},
	} {
		models = append(models, m)
	}

	var base catalog.Offering
	for _, offering := range f.snapshot.Offerings.Offerings {
		if offering.ID == "opencode-go/deepseek-v4.1-flash" {
			base = offering
			break
		}
	}
	if base.ID == "" {
		t.Fatal("fixture missing opencode-go/deepseek-v4.1-flash")
	}
	makeOffering := func(id, model string, allowance *float64, promo, train bool) catalog.Offering {
		offering := base
		offering.ID = id
		offering.Model = model
		offering.ProviderModelID = model
		offering.Variant = model
		offering.AllowanceUSD = allowance
		offering.Promo = promo
		offering.TrainOnData = train
		offering.EffectiveUntil = nil
		offering.PriceSchedule = catalog.PriceSchedule{
			Base: catalog.TokenPrices{
				Input:     1,
				CacheRead: ptrFloat64(0.1),
				Output:    2,
			},
		}
		return offering
	}

	offerings := append([]catalog.Offering(nil), f.snapshot.Offerings.Offerings...)
	offerings = append(offerings,
		makeOffering("opencode-go/promo-model", "promo-model", ptrFloat64(100), true, false),
		makeOffering("opencode-go/train-model", "train-model", ptrFloat64(100), false, true),
		makeOffering("opencode-go/unmetered-model", "unmetered-model", nil, false, false),
	)

	return fixtureData{
		snapshot: &catalog.Snapshot{
			Plans:     f.snapshot.Plans,
			Models:    &catalog.Models{Models: models},
			Offerings: &catalog.Offerings{Offerings: offerings},
		},
		workload:    f.workload,
		quality:     f.quality,
		qualityJSON: append(json.RawMessage(nil), f.qualityJSON...),
	}
}

func fixtureQualityKeeping(t *testing.T, f fixtureData, keep ...string) []byte {
	t.Helper()
	var doc map[string]any
	if err := json.Unmarshal(f.qualityJSON, &doc); err != nil {
		t.Fatalf("unmarshal fixture quality: %v", err)
	}
	evidence, ok := doc["evidence"].(map[string]any)
	if !ok {
		t.Fatal("fixture quality evidence is not an object")
	}
	keepSet := make(map[string]bool, len(keep))
	for _, model := range keep {
		keepSet[model] = true
	}
	for model := range evidence {
		if !keepSet[model] {
			delete(evidence, model)
		}
	}
	data, err := yaml.Marshal(doc)
	if err != nil {
		t.Fatalf("marshal quality YAML: %v", err)
	}
	return data
}

func TestRankGoldenDefault(t *testing.T) {
	f := loadFixtureData(t)
	_, qualityPath := writeDefaultFixtureFiles(t, f, f.workload, f.qualityYAML(t, ""))
	stdout, stderr, err := runRankForTest(t, fixtureRankDeps(f), "--task", "hard")
	requireExitCode(t, err, 0)
	if stderr != "" {
		t.Fatalf("stderr = %q, want empty", stderr)
	}
	assertGolden(t, "rank_hard.txt", stdout)

	for _, want := range []string{
		"TASK hard — quality floor: strong (AA Coding Agent Index 2.1)",
		"MODEL",
		"PLAN",
		"LIST $/TASK",
		"BURN/TASK",
		"EFFECTIVE $/TASK",
		"QUALITY (harness)",
		"Kimi K3.1 Pro",
		"strong (kimi-code-cli)",
		"[Go] Below floor: GLM-5.3 (standard) — 0.1876 list, 0.094% burn; selected model costs 5.9× as much; hard requires strong.",
		"[Go] Next excluded: MiniMax-M3 (unrated) — 0.0456 list, 0.076% burn; selected model costs 7.3× as much.",
		"[Console PAYG] Below floor: DeepSeek V4.1 Flash (standard) — 0.0212 list, — burn; selected model costs 15.7× as much; hard requires strong.",
		"Warning: peaks: peak-window checks use a count-only, average-priced estimate",
		"Warning: score measured in deepseek-harness; may differ from OpenCode",
		"Warning: score measured in kimi-code-cli; may differ from OpenCode",
		"Warning: score measured in synthetic-harness; may differ from OpenCode",
	} {
		if !strings.Contains(stdout, want) {
			t.Errorf("default rank output missing %q\n%s", want, stdout)
		}
	}
	if strings.Contains(stdout, "cheaper") {
		t.Errorf("rank output used forbidden cheaper wording:\n%s", stdout)
	}
	if strings.Contains(stdout, "STATUS") {
		t.Errorf("default rank output should not include STATUS column:\n%s", stdout)
	}
	if strings.Contains(stdout, "\n\n\n") || strings.HasSuffix(stdout, "\n\n") {
		t.Errorf("rank output has duplicate/trailing blank lines:\n%q", stdout)
	}
	table := tableSection(t, stdout)
	if got := len(tableLines(table)); got != 4 {
		t.Errorf("default hard table lines = %d, want 1 header + 3 eligible rows\n%s", got, table)
	}
	if !strings.Contains(table, "Go Plus") || !strings.Contains(table, "Console PAYG") {
		t.Errorf("default hard table missing plan display names:\n%s", table)
	}
	sensitivityIndex := strings.Index(stdout, "[Go] Below floor:")
	warningIndex := strings.Index(stdout, "Warning: ")
	if !(sensitivityIndex >= 0 && warningIndex > sensitivityIndex) {
		t.Errorf("sensitivity lines must precede warnings: sensitivity=%d warning=%d\n%s",
			sensitivityIndex, warningIndex, stdout)
	}
	if _, err := os.Stat(qualityPath); err != nil {
		t.Errorf("default quality file disappeared/unreadable: %v", err)
	}
}

func TestRankPlanSubset(t *testing.T) {
	f := loadFixtureData(t)
	writeDefaultFixtureFiles(t, f, f.workload, f.qualityYAML(t, ""))
	deps := fixtureRankDeps(f)

	t.Run("go", func(t *testing.T) {
		stdout, stderr, err := runRankForTest(t, deps, "--task", "hard", "--plan", "go")
		requireExitCode(t, err, 0)
		if stderr != "" {
			t.Errorf("stderr = %q, want empty", stderr)
		}
		assertGolden(t, "rank_hard_plan_go.txt", stdout)
		table := tableSection(t, stdout)
		if strings.Contains(table, "Go Plus") || strings.Contains(table, "Console PAYG") {
			t.Errorf("--plan go kept other plan rows:\n%s", table)
		}
		if strings.Contains(stdout, "[Go Plus]") || strings.Contains(stdout, "[Console PAYG]") {
			t.Errorf("--plan go kept other plan sensitivity lines:\n%s", stdout)
		}
		if strings.Contains(stdout, "no fitting subscription") {
			t.Errorf("rank output must not print compare verdict fallback warning:\n%s", stdout)
		}
	})

	t.Run("go-plus", func(t *testing.T) {
		stdout, stderr, err := runRankForTest(t, deps, "--task", "hard", "--plan", "go-plus")
		requireExitCode(t, err, 0)
		if stderr != "" {
			t.Errorf("stderr = %q, want empty", stderr)
		}
		table := tableSection(t, stdout)
		if !strings.Contains(table, "Go Plus") {
			t.Errorf("--plan go-plus missing Go Plus row:\n%s", table)
		}
		if strings.Contains(table, "Console PAYG") {
			t.Errorf("--plan go-plus kept Console PAYG row:\n%s", table)
		}
		if !strings.Contains(stdout, "[Go Plus] Below floor: GLM-5.3") {
			t.Errorf("--plan go-plus missing Go Plus sensitivity line:\n%s", stdout)
		}
		if strings.Contains(stdout, "[Go] ") || strings.Contains(stdout, "[Console PAYG] ") {
			t.Errorf("--plan go-plus kept other plan sensitivity lines:\n%s", stdout)
		}
	})

	t.Run("payg", func(t *testing.T) {
		stdout, stderr, err := runRankForTest(t, deps, "--task", "hard", "--plan", "payg")
		requireExitCode(t, err, 0)
		if stderr != "" {
			t.Errorf("stderr = %q, want empty", stderr)
		}
		assertGolden(t, "rank_hard_plan_payg.txt", stdout)
		table := tableSection(t, stdout)
		if !strings.Contains(table, "Console PAYG") || !strings.Contains(table, "—") {
			t.Errorf("--plan payg missing PAYG display or burn dash:\n%s", table)
		}
		for _, line := range tableLines(table) {
			if strings.Contains(line, "Console PAYG") && !strings.Contains(line, "—") {
				t.Errorf("PAYG row missing burn dash: %s", line)
			}
		}
		if strings.Contains(table, "Go Plus") {
			t.Errorf("--plan payg kept Go Plus row:\n%s", table)
		}
	})

	t.Run("repeated plan uses last value", func(t *testing.T) {
		goOut, _, goErr := runRankForTest(t, deps, "--task", "hard", "--plan", "go")
		requireExitCode(t, goErr, 0)
		lastOut, stderr, err := runRankForTest(t, deps, "--task", "hard", "--plan", "payg", "--plan", "go")
		requireExitCode(t, err, 0)
		if stderr != "" {
			t.Errorf("stderr = %q, want empty", stderr)
		}
		if lastOut != goOut {
			t.Errorf("repeated --plan did not use last value\n--- repeated ---\n%s--- go ---\n%s", lastOut, goOut)
		}
	})
}

func TestRankAllGolden(t *testing.T) {
	f := loadFixtureData(t)
	writeDefaultFixtureFiles(t, f, f.workload, f.qualityYAML(t, ""))
	stdout, stderr, err := runRankForTest(t, fixtureRankDeps(f), "--task", "hard", "--all")
	requireExitCode(t, err, 0)
	if stderr != "" {
		t.Fatalf("stderr = %q, want empty", stderr)
	}
	assertGolden(t, "rank_hard_all.txt", stdout)
	table := tableSection(t, stdout)
	if !strings.Contains(table, "STATUS") {
		t.Errorf("--all missing STATUS column:\n%s", table)
	}
	statuses := map[string]bool{}
	for _, line := range tableLines(table)[1:] {
		statuses[lastField(line)] = true
	}
	for _, want := range []string{"—", "unrated", "below_floor"} {
		if !statuses[want] {
			t.Errorf("--all statuses %v missing %q\n%s", statuses, want, table)
		}
	}
	if line := lineContaining(table, "MiniMax-M3"); !strings.HasSuffix(strings.TrimRight(line, " "), "unrated") {
		t.Errorf("MiniMax-M3 status line = %q, want unrated", line)
	}
	if line := lineContaining(table, "GLM-5.3"); !strings.HasSuffix(strings.TrimRight(line, " "), "below_floor") {
		t.Errorf("GLM-5.3 status line = %q, want below_floor", line)
	}
}

func TestRankSyntheticStatusesAndVisibility(t *testing.T) {
	f := loadFixtureData(t)
	writeDefaultFixtureFiles(t, f, f.workload, f.qualityYAML(t, ""))
	deps := fixtureRankDeps(syntheticStatusFixture(t, f))

	baseline, stderr, err := runRankForTest(t, deps, "--task", "hard")
	requireExitCode(t, err, 0)
	if stderr != "" {
		t.Fatalf("baseline stderr = %q", stderr)
	}
	baselineTable := tableSection(t, baseline)
	baselineTail := afterTableSection(t, baseline)
	if strings.Contains(baselineTable, "STATUS") {
		t.Errorf("default table unexpectedly has STATUS:\n%s", baselineTable)
	}
	for _, hidden := range []string{"Promo Model", "Train Model", "Unmetered Model"} {
		if strings.Contains(baselineTable, hidden) {
			t.Errorf("default table includes excluded %q:\n%s", hidden, baselineTable)
		}
	}

	t.Run("all statuses", func(t *testing.T) {
		stdout, stderr, err := runRankForTest(t, deps, "--task", "hard", "--all")
		requireExitCode(t, err, 0)
		if stderr != "" {
			t.Errorf("stderr = %q, want empty", stderr)
		}
		table := tableSection(t, stdout)
		if !strings.Contains(table, "STATUS") {
			t.Errorf("--all missing STATUS column:\n%s", table)
		}
		statuses := map[string]bool{}
		for _, line := range tableLines(table)[1:] {
			statuses[lastField(line)] = true
		}
		for _, want := range []string{"—", "unrated", "promo", "train_on_data", "unmetered", "below_floor"} {
			if !statuses[want] {
				t.Errorf("--all statuses %v missing %q\n%s", statuses, want, table)
			}
		}
		wantStatus := map[string]string{
			"Promo Model":     "promo",
			"Train Model":     "train_on_data",
			"Unmetered Model": "unmetered",
		}
		for model, status := range wantStatus {
			line := lineContaining(table, model)
			if line == "" {
				t.Errorf("--all table missing %s:\n%s", model, table)
				continue
			}
			if got := lastField(line); got != status {
				t.Errorf("%s status = %q, want %q (line %q)", model, got, status, line)
			}
		}
		if line := lineContaining(table, "MiniMax-M3"); lastField(line) != "unrated" {
			t.Errorf("MiniMax-M3 status = %q, want unrated", lastField(line))
		}
		if line := lineContaining(table, "GLM-5.3"); lastField(line) != "below_floor" {
			t.Errorf("GLM-5.3 status = %q, want below_floor", lastField(line))
		}
	})

	t.Run("include-free shows only promo and unmetered extra rows", func(t *testing.T) {
		stdout, stderr, err := runRankForTest(t, deps, "--task", "hard", "--include-free")
		requireExitCode(t, err, 0)
		if stderr != "" {
			t.Errorf("stderr = %q, want empty", stderr)
		}
		table := tableSection(t, stdout)
		if !strings.Contains(table, "STATUS") {
			t.Errorf("--include-free with visible non-eligible rows missing STATUS:\n%s", table)
		}
		if lastField(lineContaining(table, "Promo Model")) != "promo" {
			t.Errorf("Promo Model not visible with promo status:\n%s", table)
		}
		if lastField(lineContaining(table, "Unmetered Model")) != "unmetered" {
			t.Errorf("Unmetered Model not visible with unmetered status:\n%s", table)
		}
		for _, hidden := range []string{"Train Model", "MiniMax-M3", "GLM-5.3"} {
			if strings.Contains(table, hidden) {
				t.Errorf("--include-free table included %q:\n%s", hidden, table)
			}
		}
		if got := afterTableSection(t, stdout); got != baselineTail {
			t.Errorf("--include-free changed sensitivity/warnings\n--- got ---\n%s--- baseline ---\n%s", got, baselineTail)
		}
	})

	t.Run("allow-training shows only train_on_data extra rows", func(t *testing.T) {
		stdout, stderr, err := runRankForTest(t, deps, "--task", "hard", "--allow-training")
		requireExitCode(t, err, 0)
		if stderr != "" {
			t.Errorf("stderr = %q, want empty", stderr)
		}
		table := tableSection(t, stdout)
		if !strings.Contains(table, "STATUS") {
			t.Errorf("--allow-training with visible non-eligible rows missing STATUS:\n%s", table)
		}
		if lastField(lineContaining(table, "Train Model")) != "train_on_data" {
			t.Errorf("Train Model not visible with train_on_data status:\n%s", table)
		}
		for _, hidden := range []string{"Promo Model", "Unmetered Model", "MiniMax-M3", "GLM-5.3"} {
			if strings.Contains(table, hidden) {
				t.Errorf("--allow-training table included %q:\n%s", hidden, table)
			}
		}
		if got := afterTableSection(t, stdout); got != baselineTail {
			t.Errorf("--allow-training changed sensitivity/warnings\n--- got ---\n%s--- baseline ---\n%s", got, baselineTail)
		}
	})

	t.Run("both visibility flags combine", func(t *testing.T) {
		stdout, stderr, err := runRankForTest(t, deps, "--task", "hard", "--include-free", "--allow-training")
		requireExitCode(t, err, 0)
		if stderr != "" {
			t.Errorf("stderr = %q, want empty", stderr)
		}
		table := tableSection(t, stdout)
		for model, status := range map[string]string{
			"Promo Model":     "promo",
			"Train Model":     "train_on_data",
			"Unmetered Model": "unmetered",
		} {
			if got := lastField(lineContaining(table, model)); got != status {
				t.Errorf("%s status = %q, want %q\n%s", model, got, status, table)
			}
		}
		for _, hidden := range []string{"MiniMax-M3", "GLM-5.3"} {
			if strings.Contains(table, hidden) {
				t.Errorf("visibility flags table included %q:\n%s", hidden, table)
			}
		}
		if got := afterTableSection(t, stdout); got != baselineTail {
			t.Errorf("visibility flags changed sensitivity/warnings\n--- got ---\n%s--- baseline ---\n%s", got, baselineTail)
		}
	})

	t.Run("allow-unrated does not admit promo training or unmetered", func(t *testing.T) {
		stdout, stderr, err := runRankForTest(t, deps, "--task", "hard", "--allow-unrated", "--include-free", "--allow-training")
		requireExitCode(t, err, 0)
		if stderr != "" {
			t.Errorf("stderr = %q, want empty", stderr)
		}
		table := tableSection(t, stdout)
		if !strings.Contains(table, "MiniMax-M3") || !strings.Contains(table, "unrated (—)") {
			t.Errorf("--allow-unrated did not admit MiniMax-M3 as unrated:\n%s", table)
		}
		for model, status := range map[string]string{
			"Promo Model":     "promo",
			"Train Model":     "train_on_data",
			"Unmetered Model": "unmetered",
		} {
			if got := lastField(lineContaining(table, model)); got != status {
				t.Errorf("%s status = %q, want %q\n%s", model, got, status, table)
			}
		}
		if !strings.Contains(stdout, "Warning: --allow-unrated: unrated offerings are allowed into assignments and marked unrated with score 0") {
			t.Errorf("missing --allow-unrated warning:\n%s", stdout)
		}
	})

	t.Run("sensitivity covers all exclusion reasons and sentinel", func(t *testing.T) {
		stdout, _, err := runRankForTest(t, deps, "--task", "hard", "--all")
		requireExitCode(t, err, 0)
		for _, want := range []string{
			"[Go] Next excluded: MiniMax-M3 (unrated) — 0.0456 list, 0.076% burn; selected model costs 7.3× as much.",
			"[Go] Below floor: GLM-5.3 (standard) — 0.1876 list, 0.094% burn; selected model costs 5.9× as much; hard requires strong.",
			"[Go] Promo: Promo Model (promo) — 0.106 list, 0.106% burn; selected model costs 5.2× as much.",
			"[Go] Training: Train Model (training) — 0.106 list, 0.106% burn; selected model costs 5.2× as much.",
			"[Go] Unmetered: Unmetered Model (unmetered) — 0.106 list, 0.000% burn.",
		} {
			if !strings.Contains(stdout, want) {
				t.Errorf("sensitivity output missing %q\n%s", want, stdout)
			}
		}
		if strings.Contains(stdout, "cheaper") {
			t.Errorf("sensitivity output used forbidden cheaper wording:\n%s", stdout)
		}
		unmeteredLine := findLineWithPrefix(stdout, "[Go] Unmetered:")
		if strings.Contains(unmeteredLine, "selected model costs") {
			t.Errorf("zero-ratio unmetered line kept selected-cost clause: %q", unmeteredLine)
		}
		promoIdx := strings.Index(stdout, "[Go] Promo:")
		trainIdx := strings.Index(stdout, "[Go] Training:")
		if !(promoIdx >= 0 && trainIdx > promoIdx) {
			t.Errorf("sensitivity lines not in domain order (promo before training): promo=%d train=%d", promoIdx, trainIdx)
		}
		unmeteredIdx := strings.Index(stdout, "[Go] Unmetered:")
		deepseekIdx := strings.Index(stdout, "[Go] Below floor: DeepSeek V4.1 Flash")
		if !(unmeteredIdx >= 0 && deepseekIdx > unmeteredIdx) {
			t.Errorf("sensitivity lines not in domain burn order (unmetered 0 burn first): unmetered=%d deepseek=%d", unmeteredIdx, deepseekIdx)
		}
	})
}

func TestRankVisibilityFlagsNoOpOnFixtureRows(t *testing.T) {
	f := loadFixtureData(t)
	writeDefaultFixtureFiles(t, f, f.workload, f.qualityYAML(t, ""))
	deps := fixtureRankDeps(f)

	baseline, stderr, err := runRankForTest(t, deps, "--task", "hard")
	requireExitCode(t, err, 0)
	if stderr != "" {
		t.Fatalf("baseline stderr = %q", stderr)
	}
	for _, flags := range [][]string{
		{"--include-free"},
		{"--allow-training"},
		{"--include-free", "--allow-training"},
	} {
		args := append([]string{"--task", "hard"}, flags...)
		stdout, stderr, err := runRankForTest(t, deps, args...)
		requireExitCode(t, err, 0)
		if stderr != "" {
			t.Errorf("%v stderr = %q, want empty", flags, stderr)
		}
		if stdout != baseline {
			t.Errorf("%v changed fixture output when no matching excluded rows exist\n--- flags ---\n%s--- baseline ---\n%s",
				flags, stdout, baseline)
		}
	}
}

func TestRankAllowUnrated(t *testing.T) {
	f := loadFixtureData(t)
	writeDefaultFixtureFiles(t, f, f.workload, f.qualityYAML(t, ""))
	stdout, stderr, err := runRankForTest(t, fixtureRankDeps(f), "--task", "hard", "--allow-unrated")
	requireExitCode(t, err, 0)
	if stderr != "" {
		t.Fatalf("stderr = %q, want empty", stderr)
	}
	table := tableSection(t, stdout)
	if strings.Contains(table, "STATUS") {
		t.Errorf("--allow-unrated alone should not add STATUS column:\n%s", table)
	}
	if !strings.Contains(table, "MiniMax-M3") || !strings.Contains(table, "unrated (—)") {
		t.Errorf("--allow-unrated table missing unrated MiniMax-M3:\n%s", table)
	}
	if got := len(tableLines(table)); got != 5 {
		t.Errorf("--allow-unrated hard table lines = %d, want 1 header + 4 eligible rows\n%s", got, table)
	}
	for _, line := range strings.Split(afterTableSection(t, stdout), "\n") {
		if strings.HasPrefix(line, "[") && strings.Contains(line, "MiniMax-M3") {
			t.Errorf("--allow-unrated kept MiniMax-M3 excluded line: %s", line)
		}
	}
	if !strings.Contains(stdout, "Warning: --allow-unrated: unrated offerings are allowed into assignments and marked unrated with score 0") {
		t.Errorf("missing --allow-unrated warning:\n%s", stdout)
	}
}

func TestRankTaskPlanAndFlagErrors(t *testing.T) {
	f := loadFixtureData(t)
	writeDefaultFixtureFiles(t, f, f.workload, f.qualityYAML(t, ""))
	deps := fixtureRankDeps(f)

	t.Run("missing task", func(t *testing.T) {
		stdout, stderr, err := runRankForTest(t, deps)
		requireExitCode(t, err, 1)
		if stdout != "" {
			t.Errorf("stdout = %q, want empty", stdout)
		}
		if !strings.Contains(stderr, "Error:") || !strings.Contains(stderr, "--task is required") ||
			!strings.Contains(stderr, "daily") || !strings.Contains(stderr, "hard") {
			t.Errorf("stderr = %q, want missing task with available names", stderr)
		}
	})

	t.Run("unknown task is case sensitive and lists available", func(t *testing.T) {
		stdout, stderr, err := runRankForTest(t, deps, "--task", "Hard")
		requireExitCode(t, err, 1)
		if stdout != "" {
			t.Errorf("stdout = %q, want empty", stdout)
		}
		if !strings.Contains(stderr, "Error:") || !strings.Contains(stderr, "unknown task") ||
			!strings.Contains(stderr, "daily|hard") {
			t.Errorf("stderr = %q, want unknown task and choices", stderr)
		}
	})

	t.Run("known daily task works with exact match", func(t *testing.T) {
		stdout, stderr, err := runRankForTest(t, deps, "--task", "daily")
		requireExitCode(t, err, 0)
		if stderr != "" {
			t.Errorf("stderr = %q, want empty", stderr)
		}
		if !strings.Contains(stdout, "TASK daily — quality floor: standard (AA Coding Agent Index 2.1)") {
			t.Errorf("daily header mismatch:\n%s", stdout)
		}
	})

	t.Run("unknown plan", func(t *testing.T) {
		stdout, stderr, err := runRankForTest(t, deps, "--task", "hard", "--plan", "team")
		requireExitCode(t, err, 1)
		if stdout != "" {
			t.Errorf("stdout = %q, want empty", stdout)
		}
		if !strings.Contains(stderr, "Error:") || !strings.Contains(stderr, "unknown plan") ||
			!strings.Contains(stderr, "go|go-plus|payg") {
			t.Errorf("stderr = %q, want unknown plan and choices", stderr)
		}
	})

	t.Run("unknown flag", func(t *testing.T) {
		stdout, stderr, err := runRankForTest(t, deps, "--task", "hard", "--bogus")
		requireExitCode(t, err, 1)
		if stdout != "" {
			t.Errorf("stdout = %q, want empty", stdout)
		}
		if !strings.HasPrefix(stderr, "Error:") {
			t.Errorf("stderr = %q, want Error prefix", stderr)
		}
	})

	t.Run("positional argument", func(t *testing.T) {
		stdout, stderr, err := runRankForTest(t, deps, "--task", "hard", "extra")
		requireExitCode(t, err, 1)
		if stdout != "" {
			t.Errorf("stdout = %q, want empty", stdout)
		}
		if !strings.Contains(stderr, "Error:") || !strings.Contains(stderr, "no positional arguments") {
			t.Errorf("stderr = %q, want positional argument error", stderr)
		}
	})
}

func TestRankQualityLoading(t *testing.T) {
	f := loadFixtureData(t)
	deps := fixtureRankDeps(f)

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

	t.Run("default missing warns and continues with empty table", func(t *testing.T) {
		_, qualityPath := writeDefaultFixtureFiles(t, f, f.workload, nil)
		stdout, stderr, err := runRankForTest(t, deps, "--task", "hard")
		requireExitCode(t, err, 0)
		if stderr != "" {
			t.Errorf("stderr = %q, want empty", stderr)
		}
		wantWarning := "local quality file not found at " + qualityPath
		if !strings.Contains(stdout, wantWarning) || !strings.Contains(stdout, "all models are treated as unrated") {
			t.Errorf("missing default quality warning with path %q:\n%s", qualityPath, stdout)
		}
		table := tableSection(t, stdout)
		if got := len(tableLines(table)); got != 1 {
			t.Errorf("missing quality table lines = %d, want header only\n%s", got, table)
		}
		// No selected offering exists, so every excluded candidate omits the ratio clause.
		tail := afterTableSection(t, stdout)
		if !strings.Contains(tail, "Next excluded: DeepSeek V4.1 Flash (unrated)") {
			t.Errorf("missing unrated sensitivity line:\n%s", tail)
		}
		for _, line := range strings.Split(tail, "\n") {
			if strings.HasPrefix(line, "[") && strings.Contains(line, "selected model costs") {
				t.Errorf("no-selected sensitivity line should omit ratio clause: %s", line)
			}
		}
		if _, statErr := os.Stat(qualityPath); !errors.Is(statErr, os.ErrNotExist) {
			t.Errorf("rank wrote default quality file: stat err = %v", statErr)
		}
	})

	t.Run("default missing with allow-unrated ranks all offerings", func(t *testing.T) {
		_, qualityPath := writeDefaultFixtureFiles(t, f, f.workload, nil)
		stdout, stderr, err := runRankForTest(t, deps, "--task", "hard", "--allow-unrated")
		requireExitCode(t, err, 0)
		if stderr != "" {
			t.Errorf("stderr = %q, want empty", stderr)
		}
		if !strings.Contains(stdout, qualityPath) ||
			!strings.Contains(stdout, "Warning: --allow-unrated") {
			t.Errorf("missing quality path or allow-unrated warning:\n%s", stdout)
		}
		table := tableSection(t, stdout)
		if !strings.Contains(table, "MiniMax-M3") || !strings.Contains(table, "unrated (—)") {
			t.Errorf("allow-unrated with missing quality did not rank unrated rows:\n%s", table)
		}
		if got := len(tableLines(table)); got != 12 {
			t.Errorf("allow-unrated missing quality table lines = %d, want 1 header + 11 rows\n%s", got, table)
		}
	})

	t.Run("default valid empty evidence warns", func(t *testing.T) {
		_, qualityPath := writeDefaultFixtureFiles(t, f, f.workload, []byte(validEmptyEvidence))
		stdout, stderr, err := runRankForTest(t, deps, "--task", "hard")
		requireExitCode(t, err, 0)
		if stderr != "" {
			t.Errorf("stderr = %q, want empty", stderr)
		}
		if !strings.Contains(stdout, "empty evidence") || !strings.Contains(stdout, qualityPath) {
			t.Errorf("missing empty evidence warning with path:\n%s", stdout)
		}
	})

	t.Run("explicit valid empty evidence warns", func(t *testing.T) {
		writeDefaultFixtureFiles(t, f, f.workload, nil)
		qualityPath := writeTestFile(t, "quality.yaml", validEmptyEvidence)
		stdout, stderr, err := runRankForTest(t, deps, "--task", "hard", "--quality", qualityPath)
		requireExitCode(t, err, 0)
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
				stdout, stderr, err := runRankForTest(t, deps, "--task", "hard", "--quality", tc.path)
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

	t.Run("explicit quality file is valid and never rewritten", func(t *testing.T) {
		writeDefaultFixtureFiles(t, f, f.workload, nil)
		content := string(f.qualityYAML(t, ""))
		qualityPath := writeTestFile(t, "quality.yaml", content)
		stdout, stderr, err := runRankForTest(t, deps, "--task", "hard", "--quality", qualityPath)
		requireExitCode(t, err, 0)
		if stderr != "" {
			t.Errorf("stderr = %q, want empty", stderr)
		}
		if !strings.Contains(stdout, "TASK hard") {
			t.Errorf("explicit valid quality failed:\n%s", stdout)
		}
		after, readErr := os.ReadFile(qualityPath)
		if readErr != nil {
			t.Fatalf("read quality after rank: %v", readErr)
		}
		if string(after) != content {
			t.Errorf("explicit quality file changed during rank")
		}
	})
}

func TestRankConfigAndWorkloadValidation(t *testing.T) {
	f := loadFixtureData(t)
	deps := fixtureRankDeps(f)

	t.Run("default workload missing exits 1", func(t *testing.T) {
		setupInitEnv(t)
		stdout, stderr, err := runRankForTest(t, deps, "--task", "hard")
		requireExitCode(t, err, 1)
		if stdout != "" {
			t.Errorf("stdout = %q, want empty", stdout)
		}
		if !strings.Contains(stderr, "Error:") || !strings.Contains(stderr, "load workload") {
			t.Errorf("stderr = %q, want workload error", stderr)
		}
	})

	t.Run("default workload invalid exits 1", func(t *testing.T) {
		writeDefaultFixtureFiles(t, f, f.workload, f.qualityYAML(t, ""))
		workloadPath, err := config.DefaultWorkloadPath()
		if err != nil {
			t.Fatalf("DefaultWorkloadPath: %v", err)
		}
		if err := os.MkdirAll(filepath.Dir(workloadPath), 0o755); err != nil {
			t.Fatalf("mkdir default workload dir: %v", err)
		}
		if err := os.WriteFile(workloadPath, []byte("version: 1\n"), 0o644); err != nil {
			t.Fatalf("write invalid default workload: %v", err)
		}
		stdout, stderr, runErr := runRankForTest(t, deps, "--task", "hard")
		requireExitCode(t, runErr, 1)
		if stdout != "" {
			t.Errorf("stdout = %q, want empty", stdout)
		}
		if !strings.Contains(stderr, "Error:") {
			t.Errorf("stderr = %q, want Error prefix", stderr)
		}
	})

	t.Run("config overrides default workload path", func(t *testing.T) {
		setupInitEnv(t)
		custom := workloadWithoutPeaks(f.workload)
		workloadPath := writeTestFile(t, "workload.yaml", string(mustRenderWorkload(t, custom)))
		qualityPath := writeTestFile(t, "quality.yaml", string(f.qualityYAML(t, "")))
		stdout, stderr, err := runRankForTest(t, deps,
			"--task", "hard", "--config", workloadPath, "--quality", qualityPath)
		requireExitCode(t, err, 0)
		if stderr != "" {
			t.Errorf("stderr = %q, want empty", stderr)
		}
		if !strings.Contains(stdout, "Warning: peaks not provided") {
			t.Errorf("--config workload without peaks did not take effect:\n%s", stdout)
		}
	})

	t.Run("explicit config missing or invalid exits 1", func(t *testing.T) {
		writeDefaultFixtureFiles(t, f, f.workload, f.qualityYAML(t, ""))
		missing := filepath.Join(t.TempDir(), "missing.yaml")
		stdout, stderr, err := runRankForTest(t, deps, "--task", "hard", "--config", missing)
		requireExitCode(t, err, 1)
		if stdout != "" {
			t.Errorf("stdout = %q, want empty", stdout)
		}
		if !strings.Contains(stderr, "Error:") || !strings.Contains(stderr, "load workload") {
			t.Errorf("stderr = %q, want workload error", stderr)
		}
		invalid := writeTestFile(t, "invalid.yaml", "version: 1\n")
		stdout, stderr, err = runRankForTest(t, deps, "--task", "hard", "--config", invalid)
		requireExitCode(t, err, 1)
		if stdout != "" || !strings.Contains(stderr, "Error:") {
			t.Errorf("invalid config stdout=%q stderr=%q", stdout, stderr)
		}
	})
}

func TestRankSensitivityNoSelectedSentinel(t *testing.T) {
	f := loadFixtureData(t)
	writeDefaultFixtureFiles(t, f, f.workload, nil)
	qualityPath := writeTestFile(t, "quality.yaml", string(fixtureQualityKeeping(t, f, "glm-5.3")))
	stdout, stderr, err := runRankForTest(t, fixtureRankDeps(f),
		"--task", "hard", "--quality", qualityPath)
	requireExitCode(t, err, 0)
	if stderr != "" {
		t.Fatalf("stderr = %q, want empty", stderr)
	}
	table := tableSection(t, stdout)
	if got := len(tableLines(table)); got != 1 {
		t.Errorf("table lines = %d, want header only when no eligible model\n%s", got, table)
	}
	want := "[Go] Below floor: GLM-5.3 (standard) — 0.1876 list, 0.094% burn; hard requires strong."
	if !strings.Contains(stdout, want) {
		t.Errorf("below-floor no-selected line missing %q\n%s", want, stdout)
	}
	for _, line := range strings.Split(stdout, "\n") {
		if strings.HasPrefix(line, "[") && strings.Contains(line, "selected model costs") {
			t.Errorf("no-selected sensitivity line should omit ratio clause: %s", line)
		}
	}
}

func TestRankWarningsContract(t *testing.T) {
	f := loadFixtureData(t)
	writeDefaultFixtureFiles(t, f, f.workload, f.qualityYAML(t, ""))
	stdout, stderr, err := runRankForTest(t, fixtureRankDeps(f), "--task", "hard")
	requireExitCode(t, err, 0)
	if stderr != "" {
		t.Errorf("stderr = %q, want empty", stderr)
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
			t.Errorf("warnings missing Warning line for %q\n%s", token, stdout)
		}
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
	for _, forbidden := range []string{
		"price data may be stale",
		"expiry not published",
		"same price, lower allowance",
		"dominated offering",
		"no fitting subscription",
	} {
		if strings.Contains(stdout, forbidden) {
			t.Errorf("rank fabricated or copied comparison warning %q:\n%s", forbidden, stdout)
		}
	}
}

func TestRankRootRegistersCommand(t *testing.T) {
	cmd := NewRootCmd()
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetArgs([]string{"--help"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("root --help: %v", err)
	}
	if !strings.Contains(out.String(), "rank") {
		t.Errorf("root help does not list rank:\n%s", out.String())
	}
}
