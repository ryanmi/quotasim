package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"quotasim/internal/catalog"
	"quotasim/internal/domain"
)

// writeCatalogDir renders a catalog snapshot into the four catalog YAML files
// in a temporary directory.
func writeCatalogDir(t *testing.T, snapshot *catalog.Snapshot) string {
	t.Helper()
	dir := t.TempDir()
	writeCatalogDirTo(t, dir, snapshot)
	return dir
}

// writeCatalogDirTo renders a catalog snapshot into the four catalog YAML files
// in dir. Plans with a nil meter (PAYG) go to the Console offerings file;
// metered plans go to the Go offerings file.
func writeCatalogDirTo(t *testing.T, dir string, snapshot *catalog.Snapshot) {
	t.Helper()

	writeDoc := func(name string, value any) {
		t.Helper()
		jsonData, err := json.Marshal(value)
		if err != nil {
			t.Fatalf("marshal %s: %v", name, err)
		}
		var node yaml.Node
		if err := yaml.Unmarshal(jsonData, &node); err != nil {
			t.Fatalf("parse %s JSON as YAML node: %v", name, err)
		}
		yamlData, err := yaml.Marshal(&node)
		if err != nil {
			t.Fatalf("marshal %s to YAML: %v", name, err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), yamlData, 0o644); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}

	writeDoc(catalog.PlansFile, snapshot.Plans)
	writeDoc(catalog.ModelsFile, snapshot.Models)

	paygPlans := make(map[string]bool)
	for _, plan := range snapshot.Plans.Plans {
		if plan.Meter == nil {
			paygPlans[plan.ID] = true
		}
	}
	goOfferings := make([]catalog.Offering, 0)
	consoleOfferings := make([]catalog.Offering, 0)
	for _, offering := range snapshot.Offerings.Offerings {
		if offering.PriceSchedule.Windows == nil {
			offering.PriceSchedule.Windows = []catalog.PriceWindow{}
		}
		if paygPlans[offering.Plan] {
			consoleOfferings = append(consoleOfferings, offering)
		} else {
			goOfferings = append(goOfferings, offering)
		}
	}
	writeDoc(catalog.GoOfferingsFile, &catalog.Offerings{Offerings: goOfferings})
	writeDoc(catalog.ConsoleOfferingsFile, &catalog.Offerings{Offerings: consoleOfferings})
}

func TestWriteJSONRendererContract(t *testing.T) {
	type renderView struct {
		Text   string         `json:"text"`
		Values map[string]int `json:"values"`
	}
	var buf bytes.Buffer
	if err := writeJSON(&buf, renderView{
		Text:   `<a href="x">&</a>`,
		Values: map[string]int{"zeta": 1, "alpha": 2, "mid": 3},
	}); err != nil {
		t.Fatalf("writeJSON: %v", err)
	}
	got := buf.String()
	want := "{\n" +
		"  \"text\": \"<a href=\\\"x\\\">&</a>\",\n" +
		"  \"values\": {\n" +
		"    \"alpha\": 2,\n" +
		"    \"mid\": 3,\n" +
		"    \"zeta\": 1\n" +
		"  }\n" +
		"}\n"
	if got != want {
		t.Errorf("writeJSON output:\n%q\nwant:\n%q", got, want)
	}
	if strings.Contains(got, `\u003c`) || strings.Contains(got, `\u0026`) || strings.Contains(got, `\u003e`) {
		t.Errorf("writeJSON escaped HTML: %q", got)
	}
	if !strings.HasSuffix(got, "}\n") || strings.HasSuffix(got, "\n\n") {
		t.Errorf("writeJSON must end with exactly one newline: %q", got)
	}
}

func rawJSONObject(t *testing.T, data []byte) map[string]json.RawMessage {
	t.Helper()
	var object map[string]json.RawMessage
	if err := json.Unmarshal(data, &object); err != nil {
		t.Fatalf("decode JSON object: %v\n%s", err, data)
	}
	return object
}

func rawJSONArray(t *testing.T, data []byte) []json.RawMessage {
	t.Helper()
	var array []json.RawMessage
	if err := json.Unmarshal(data, &array); err != nil {
		t.Fatalf("decode JSON array: %v\n%s", err, data)
	}
	return array
}

func jsonObjectKeysInOrder(t *testing.T, data []byte) []string {
	t.Helper()
	decoder := json.NewDecoder(bytes.NewReader(data))
	token, err := decoder.Token()
	if err != nil {
		t.Fatalf("decode object start: %v\n%s", err, data)
	}
	if delim, ok := token.(json.Delim); !ok || delim != '{' {
		t.Fatalf("JSON value is not an object: %s", data)
	}
	keys := make([]string, 0)
	for decoder.More() {
		token, err := decoder.Token()
		if err != nil {
			t.Fatalf("decode object key: %v\n%s", err, data)
		}
		key, ok := token.(string)
		if !ok {
			t.Fatalf("object key is not string: %v", token)
		}
		keys = append(keys, key)
		var discard json.RawMessage
		if err := decoder.Decode(&discard); err != nil {
			t.Fatalf("skip field %q: %v", key, err)
		}
	}
	if _, err := decoder.Token(); err != nil {
		t.Fatalf("decode object end: %v", err)
	}
	return keys
}

func requireJSONKeyOrder(t *testing.T, label string, data []byte, want []string) {
	t.Helper()
	got := jsonObjectKeysInOrder(t, data)
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s keys = %#v, want %#v", label, got, want)
	}
}

func rawString(t *testing.T, data []byte) string {
	t.Helper()
	var value string
	if err := json.Unmarshal(data, &value); err != nil {
		t.Fatalf("decode JSON string: %v (%s)", err, data)
	}
	return value
}

func rawFloat(t *testing.T, data []byte) float64 {
	t.Helper()
	var value float64
	if err := json.Unmarshal(data, &value); err != nil {
		t.Fatalf("decode JSON number: %v (%s)", err, data)
	}
	return value
}

func requireNull(t *testing.T, label string, data []byte) {
	t.Helper()
	if strings.TrimSpace(string(data)) != "null" {
		t.Errorf("%s = %s, want null", label, data)
	}
}

func requireNonNull(t *testing.T, label string, data []byte) {
	t.Helper()
	if strings.TrimSpace(string(data)) == "null" {
		t.Errorf("%s = null, want non-null", label)
	}
}

func fixtureDomainResult(t *testing.T, f fixtureData, opts domain.ComputeOptions) *domain.Result {
	t.Helper()
	input := domain.Input{
		Plans:     f.snapshot.Plans,
		Models:    f.snapshot.Models,
		Offerings: f.snapshot.Offerings,
		Quality:   f.quality,
		Workload:  f.workload,
	}
	result, err := domain.ComputeWithOptions(input, opts)
	if err != nil {
		t.Fatalf("domain.ComputeWithOptions: %v", err)
	}
	return result
}

func TestT13CompareJSONSchemaAndNullRules(t *testing.T) {
	f := t13SyntheticFixture(t)
	writeDefaultFixtureFiles(t, f, f.workload, f.qualityYAML(t, ""))
	deps := fixtureDeps(f)

	human, stderr, err := runCompareForTest(t, deps)
	requireExitCode(t, err, 0)
	if stderr != "" {
		t.Fatalf("human stderr = %q", stderr)
	}
	jsonOut, jsonStderr, jsonErr := runCompareForTest(t, deps, "--json")
	requireExitCode(t, jsonErr, 0)
	if jsonStderr != "" {
		t.Fatalf("json stderr = %q", jsonStderr)
	}

	if !json.Valid([]byte(jsonOut)) {
		t.Fatalf("compare --json output is invalid JSON:\n%s", jsonOut)
	}
	if !strings.HasSuffix(jsonOut, "\n") || strings.HasSuffix(jsonOut, "\n\n") {
		t.Errorf("JSON must end with exactly one newline")
	}
	if !strings.HasPrefix(jsonOut, "{\n  \"schema_version\": 1,\n  \"generated_at\": \"2026-12-14T00:00:00Z\",\n") {
		t.Errorf("JSON is not 2-space indented with fixed generated_at:\n%s", jsonOut[:min(len(jsonOut), 300)])
	}
	for _, forbidden := range []string{
		"Verdict:", "PLAN ", "Warning:", "Explain:", "\x1b[", `"term"`,
	} {
		if strings.Contains(jsonOut, forbidden) {
			t.Errorf("compare --json contains forbidden human output %q:\n%s", forbidden, jsonOut)
		}
	}

	top := rawJSONObject(t, []byte(jsonOut))
	requireJSONKeyOrder(t, "compare top", []byte(jsonOut), []string{
		"schema_version", "generated_at", "workload", "verdict", "setups", "warnings",
	})
	if got := rawFloat(t, top["schema_version"]); got != 1 {
		t.Errorf("schema_version = %v, want 1", got)
	}
	if got := rawString(t, top["generated_at"]); got != "2026-12-14T00:00:00Z" {
		t.Errorf("generated_at = %q", got)
	}

	// Workload is passed through with catalog.Workload's JSON tags.
	workloadRaw := top["workload"]
	requireJSONKeyOrder(t, "workload", workloadRaw, []string{
		"version", "time_profile", "tasks", "quality", "peaks",
	})
	workloadObj := rawJSONObject(t, workloadRaw)
	var gotWorkload, wantWorkload any
	if err := json.Unmarshal(workloadRaw, &gotWorkload); err != nil {
		t.Fatal(err)
	}
	wantWorkloadBytes, err := json.Marshal(f.workload)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(wantWorkloadBytes, &wantWorkload); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(gotWorkload, wantWorkload) {
		t.Errorf("workload JSON = %#v, want %#v", gotWorkload, wantWorkload)
	}
	timeProfile := rawJSONObject(t, workloadObj["time_profile"])
	if rawString(t, timeProfile["timezone"]) != "Etc/GMT+7" {
		t.Errorf("workload timezone changed")
	}

	domainResult := fixtureDomainResult(t, f, domain.ComputeOptions{})
	verdictRaw := top["verdict"]
	requireJSONKeyOrder(t, "verdict", verdictRaw, []string{
		"recommended_subscription", "recommended_subscription_cost_usd",
		"cheapest_overall", "cheapest_overall_cost_usd", "reason", "warnings",
	})
	verdict := rawJSONObject(t, verdictRaw)
	if got := rawString(t, verdict["recommended_subscription"]); got != "opencode-go" {
		t.Errorf("recommended_subscription = %q", got)
	}
	if got := rawFloat(t, verdict["recommended_subscription_cost_usd"]); got != 10 {
		t.Errorf("recommended_subscription_cost_usd = %v", got)
	}
	if got := rawString(t, verdict["cheapest_overall"]); got != "opencode-console" {
		t.Errorf("cheapest_overall = %q", got)
	}
	if got := rawFloat(t, verdict["cheapest_overall_cost_usd"]); got != 9.9452 {
		t.Errorf("cheapest_overall_cost_usd = %v", got)
	}
	if got := rawString(t, verdict["reason"]); got != "cheapest fitting subscription" {
		t.Errorf("reason = %q", got)
	}
	// verdict.warnings is exactly Result.Verdict.Warnings from the domain.
	var verdictWarnings []string
	if err := json.Unmarshal(verdict["warnings"], &verdictWarnings); err != nil {
		t.Fatalf("decode verdict.warnings: %v", err)
	}
	if !reflect.DeepEqual(verdictWarnings, domainResult.Verdict.Warnings) {
		t.Errorf("verdict.warnings = %#v, want domain Result.Verdict.Warnings %#v",
			verdictWarnings, domainResult.Verdict.Warnings)
	}
	var topWarnings []string
	if err := json.Unmarshal(top["warnings"], &topWarnings); err != nil {
		t.Fatalf("decode top warnings: %v", err)
	}
	if !equalStrings(topWarnings, warningLines(human)) {
		t.Errorf("top-level warnings != human Warning lines\njson: %#v\nhuman: %#v",
			topWarnings, warningLines(human))
	}
	if len(topWarnings) == 0 || len(topWarnings) < len(verdictWarnings) {
		t.Errorf("unexpected warnings count top=%d verdict=%d", len(topWarnings), len(verdictWarnings))
	}

	setupsRaw := rawJSONArray(t, top["setups"])
	if len(setupsRaw) != 3 {
		t.Fatalf("setups = %d, want 3", len(setupsRaw))
	}
	wantPlans := []string{"opencode-go", "opencode-go-plus", "opencode-console"}
	for i, setupRaw := range setupsRaw {
		setupObj := rawJSONObject(t, setupRaw)
		requireJSONKeyOrder(t, "setup", setupRaw, []string{
			"plan", "actual_cost_usd", "fit", "fit_scope",
			"monthly_fit", "window_fit", "bottleneck", "assignment",
		})
		if got := rawString(t, setupObj["plan"]); got != wantPlans[i] {
			t.Errorf("setup[%d].plan = %q, want %q", i, got, wantPlans[i])
		}
		assignmentsRaw := rawJSONArray(t, setupObj["assignment"])
		for _, assignmentRaw := range assignmentsRaw {
			requireJSONKeyOrder(t, "assignment", assignmentRaw, []string{
				"task", "model", "offering", "list_cost_usd", "burn_pct", "effective_cost_usd",
			})
		}
	}

	// Go metered setup: booleans, bottleneck object, full-precision numbers.
	goSetupRaw := rawJSONObject(t, setupsRaw[0])
	if rawString(t, goSetupRaw["fit"]) != "yes" ||
		rawString(t, goSetupRaw["fit_scope"]) != "all_checked_limits" {
		t.Errorf("Go fit = %s/%s", goSetupRaw["fit"], goSetupRaw["fit_scope"])
	}
	if strings.TrimSpace(string(goSetupRaw["monthly_fit"])) != "true" ||
		strings.TrimSpace(string(goSetupRaw["window_fit"])) != "true" {
		t.Errorf("Go monthly_fit/window_fit = %s/%s, want true/true",
			goSetupRaw["monthly_fit"], goSetupRaw["window_fit"])
	}
	if got := strings.TrimSpace(string(goSetupRaw["actual_cost_usd"])); got != "10" {
		t.Errorf("Go actual_cost_usd raw = %q, want 10", got)
	}
	bottleneckRaw := goSetupRaw["bottleneck"]
	requireNonNull(t, "Go bottleneck", bottleneckRaw)
	requireJSONKeyOrder(t, "bottleneck", bottleneckRaw, []string{"window", "burn_pct", "limit_pct", "ratio"})
	bottleneck := rawJSONObject(t, bottleneckRaw)
	if rawString(t, bottleneck["window"]) != "30d" {
		t.Errorf("Go bottleneck window = %q", bottleneck["window"])
	}
	var goDomainSetup domain.Setup
	for _, setup := range domainResult.Setups {
		if setup.PlanID == "opencode-go" {
			goDomainSetup = setup
			break
		}
	}
	if goDomainSetup.Bottleneck == nil {
		t.Fatalf("domain Go bottleneck is nil")
	}
	wantBurnRaw := strconv.FormatFloat(goDomainSetup.Bottleneck.BurnPct, 'f', -1, 64)
	if got := strings.TrimSpace(string(bottleneck["burn_pct"])); got != wantBurnRaw {
		t.Errorf("Go bottleneck burn_pct raw = %q, want full-precision %q", got, wantBurnRaw)
	}
	if got := strings.TrimSpace(string(bottleneck["burn_pct"])); !strings.Contains(got, ".") || len(got) < 10 {
		t.Errorf("Go bottleneck burn_pct not full precision: %q", got)
	}
	if got := strings.TrimSpace(string(bottleneck["limit_pct"])); got != "100" {
		t.Errorf("Go bottleneck limit_pct raw = %q, want 100", got)
	}
	goAssignments := rawJSONArray(t, goSetupRaw["assignment"])
	if len(goAssignments) != 2 {
		t.Fatalf("Go assignments = %d, want 2", len(goAssignments))
	}
	goDaily := rawJSONObject(t, goAssignments[0])
	if rawString(t, goDaily["task"]) != "daily" ||
		rawString(t, goDaily["model"]) != "deepseek-v4.1-flash" ||
		rawString(t, goDaily["offering"]) != "opencode-go/deepseek-v4.1-flash" {
		t.Errorf("Go daily assignment = %v", goDaily)
	}
	for field, wantRaw := range map[string]string{
		"list_cost_usd":      "0.005484",
		"burn_pct":           "0.005484",
		"effective_cost_usd": "0.0005484",
	} {
		if got := strings.TrimSpace(string(goDaily[field])); got != wantRaw {
			t.Errorf("Go daily %s raw = %q, want %q", field, got, wantRaw)
		}
	}

	// PAYG setup: null rules for monthly_fit, window_fit, bottleneck, burn_pct.
	paygSetupRaw := rawJSONObject(t, setupsRaw[2])
	if rawString(t, paygSetupRaw["fit"]) != "yes" ||
		rawString(t, paygSetupRaw["fit_scope"]) != "no_limits" {
		t.Errorf("PAYG fit = %s/%s, want yes/no_limits", paygSetupRaw["fit"], paygSetupRaw["fit_scope"])
	}
	if got := strings.TrimSpace(string(paygSetupRaw["actual_cost_usd"])); got != "9.9452" {
		t.Errorf("PAYG actual_cost_usd raw = %q, want 9.9452", got)
	}
	requireNull(t, "PAYG monthly_fit", paygSetupRaw["monthly_fit"])
	requireNull(t, "PAYG window_fit", paygSetupRaw["window_fit"])
	requireNull(t, "PAYG bottleneck", paygSetupRaw["bottleneck"])
	paygAssignments := rawJSONArray(t, paygSetupRaw["assignment"])
	for _, assignmentRaw := range paygAssignments {
		assignment := rawJSONObject(t, assignmentRaw)
		requireNull(t, "PAYG assignment burn_pct", assignment["burn_pct"])
	}

	t.Run("no peaks null and bottleneck rules", func(t *testing.T) {
		noPeaks := workloadWithoutPeaks(f.workload)
		writeDefaultFixtureFiles(t, f, noPeaks, f.qualityYAML(t, ""))
		out, stderr, err := runCompareForTest(t, deps, "--json")
		requireExitCode(t, err, 0)
		if stderr != "" {
			t.Fatalf("no-peaks stderr = %q", stderr)
		}
		top := rawJSONObject(t, []byte(out))
		workloadKeys := jsonObjectKeysInOrder(t, top["workload"])
		if _, ok := rawJSONObject(t, top["workload"])["peaks"]; ok {
			t.Errorf("no-peaks workload JSON includes peaks key")
		}
		wantKeys := []string{"version", "time_profile", "tasks", "quality"}
		if !reflect.DeepEqual(workloadKeys, wantKeys) {
			t.Errorf("no-peaks workload keys = %#v, want %#v", workloadKeys, wantKeys)
		}
		setups := rawJSONArray(t, top["setups"])
		goSetup := rawJSONObject(t, setups[0])
		if rawString(t, goSetup["fit"]) != "unknown" ||
			rawString(t, goSetup["fit_scope"]) != "monthly_only" {
			t.Errorf("no-peaks Go fit = %s/%s, want unknown/monthly_only", goSetup["fit"], goSetup["fit_scope"])
		}
		if strings.TrimSpace(string(goSetup["monthly_fit"])) != "true" {
			t.Errorf("no-peaks Go monthly_fit = %s, want true", goSetup["monthly_fit"])
		}
		requireNull(t, "no-peaks Go window_fit", goSetup["window_fit"])
		bottleneckRaw := goSetup["bottleneck"]
		requireNonNull(t, "no-peaks Go bottleneck", bottleneckRaw)
		bottleneck := rawJSONObject(t, bottleneckRaw)
		if rawString(t, bottleneck["window"]) != "30d" {
			t.Errorf("no-peaks Go bottleneck window = %q, want 30d", bottleneck["window"])
		}
		paygSetup := rawJSONObject(t, setups[2])
		requireNull(t, "no-peaks PAYG monthly_fit", paygSetup["monthly_fit"])
		requireNull(t, "no-peaks PAYG window_fit", paygSetup["window_fit"])
		requireNull(t, "no-peaks PAYG bottleneck", paygSetup["bottleneck"])
		warnings := jsonTopWarnings(t, []byte(out))
		foundPeaks := false
		for _, warning := range warnings {
			if strings.Contains(warning, "peaks not provided") {
				foundPeaks = true
			}
		}
		if !foundPeaks {
			t.Errorf("no-peaks JSON warnings missing peaks not provided: %#v", warnings)
		}
		verdict := rawJSONObject(t, top["verdict"])
		var verdictWarnings []string
		if err := json.Unmarshal(verdict["warnings"], &verdictWarnings); err != nil {
			t.Fatal(err)
		}
		foundNoFit := false
		for _, warning := range verdictWarnings {
			if strings.Contains(warning, "no fit=yes subscription") {
				foundNoFit = true
			}
		}
		if !foundNoFit {
			t.Errorf("no-peaks verdict.warnings missing no fit=yes warning: %#v", verdictWarnings)
		}
		// Restore peaked workload for later tests in this function.
		writeDefaultFixtureFiles(t, f, f.workload, f.qualityYAML(t, ""))
	})

	t.Run("plan subset keeps only retained setup", func(t *testing.T) {
		out, stderr, err := runCompareForTest(t, deps, "--json", "--plan", "go")
		requireExitCode(t, err, 0)
		if stderr != "" {
			t.Fatalf("plan go stderr = %q", stderr)
		}
		view := decodeCompareJSON(t, []byte(out))
		if len(view.Setups) != 1 || view.Setups[0].Plan != "opencode-go" {
			t.Errorf("--plan go setups = %+v", view.Setups)
		}
	})
}

func TestT13RankJSONSchemaRowsAndSensitivity(t *testing.T) {
	f := t13SyntheticFixture(t)
	writeDefaultFixtureFiles(t, f, f.workload, f.qualityYAML(t, ""))
	deps := fixtureRankDeps(f)

	human, stderr, err := runRankForTest(t, deps, "--task", "hard")
	requireExitCode(t, err, 0)
	if stderr != "" {
		t.Fatalf("human stderr = %q", stderr)
	}
	jsonOut, jsonStderr, jsonErr := runRankForTest(t, deps, "--task", "hard", "--json")
	requireExitCode(t, jsonErr, 0)
	if jsonStderr != "" {
		t.Fatalf("json stderr = %q", jsonStderr)
	}
	if !json.Valid([]byte(jsonOut)) {
		t.Fatalf("rank --json invalid:\n%s", jsonOut)
	}
	if !strings.HasSuffix(jsonOut, "\n") || strings.HasSuffix(jsonOut, "\n\n") {
		t.Errorf("rank JSON must end with exactly one newline")
	}
	for _, forbidden := range []string{
		"TASK ", "MODEL ", "Warning:", "Explain:", "\x1b[", `"verdict"`, `"setups"`, `"term"`,
	} {
		if strings.Contains(jsonOut, forbidden) {
			t.Errorf("rank --json contains forbidden %q:\n%s", forbidden, jsonOut)
		}
	}
	top := rawJSONObject(t, []byte(jsonOut))
	requireJSONKeyOrder(t, "rank top", []byte(jsonOut), []string{
		"schema_version", "generated_at", "workload", "task", "quality_floor",
		"rows", "sensitivity", "warnings",
	})
	if got := rawFloat(t, top["schema_version"]); got != 1 {
		t.Errorf("schema_version = %v", got)
	}
	if got := rawString(t, top["generated_at"]); got != "2026-12-14T00:00:00Z" {
		t.Errorf("generated_at = %q", got)
	}
	if rawString(t, top["task"]) != "hard" || rawString(t, top["quality_floor"]) != "strong" {
		t.Errorf("task/quality_floor = %s/%s", top["task"], top["quality_floor"])
	}
	requireJSONKeyOrder(t, "rank workload", top["workload"], []string{
		"version", "time_profile", "tasks", "quality", "peaks",
	})
	var topWarnings []string
	if err := json.Unmarshal(top["warnings"], &topWarnings); err != nil {
		t.Fatal(err)
	}
	if !equalStrings(topWarnings, warningLines(human)) {
		t.Errorf("rank JSON warnings != human warnings\njson: %#v\nhuman: %#v",
			topWarnings, warningLines(human))
	}

	assertRankRowsMatchDomain(t, "default", top["rows"], fixtureDomainResult(t, f, domain.ComputeOptions{}).RankRows("hard"))
	assertRankSensitivityMatchesDomain(t, top["sensitivity"], fixtureDomainResult(t, f, domain.ComputeOptions{}), "hard", map[string]bool{
		"opencode-go": true, "opencode-go-plus": true, "opencode-console": true,
	})

	// Check row keys/values for the known fixture rows.
	rowsRaw := rawJSONArray(t, top["rows"])
	if len(rowsRaw) != 3 {
		t.Fatalf("default rank rows = %d, want 3", len(rowsRaw))
	}
	for _, rowRaw := range rowsRaw {
		requireJSONKeyOrder(t, "rank row", rowRaw, []string{
			"model", "model_name", "plan", "offering", "list_cost_usd",
			"burn_pct", "effective_cost_usd", "quality_band", "quality_score",
			"quality_harness", "status",
		})
	}
	firstRow := rawJSONObject(t, rowsRaw[0])
	if rawString(t, firstRow["model"]) != "kimi-k3.1-pro" ||
		rawString(t, firstRow["model_name"]) != "Kimi K3.1 Pro" ||
		rawString(t, firstRow["plan"]) != "opencode-go" ||
		rawString(t, firstRow["offering"]) != "opencode-go/kimi-k3.1-pro" ||
		rawString(t, firstRow["quality_band"]) != "strong" ||
		rawString(t, firstRow["quality_harness"]) != "synthetic-kimi" ||
		rawString(t, firstRow["status"]) != "eligible" {
		t.Errorf("first rank row unexpected: %s", rowsRaw[0])
	}
	if got := rawFloat(t, firstRow["quality_score"]); got != 51.25 {
		t.Errorf("first row quality_score = %v, want 51.25", got)
	}
	if got := strings.TrimSpace(string(firstRow["list_cost_usd"])); got != "0.332" {
		t.Errorf("first row list_cost_usd raw = %q", got)
	}
	requireNonNull(t, "Go row burn_pct", firstRow["burn_pct"])
	paygRow := rawJSONObject(t, rowsRaw[2])
	if rawString(t, paygRow["plan"]) != "opencode-console" {
		t.Errorf("third row plan = %q", paygRow["plan"])
	}
	requireNull(t, "PAYG row burn_pct", paygRow["burn_pct"])

	// Sensitivity object keys and PAYG candidate null rules.
	sensRaw := rawJSONArray(t, top["sensitivity"])
	if len(sensRaw) != 3 {
		t.Fatalf("sensitivity entries = %d, want 3", len(sensRaw))
	}
	for _, entryRaw := range sensRaw {
		entry := rawJSONObject(t, entryRaw)
		requireJSONKeyOrder(t, "sensitivity entry", entryRaw, []string{"task", "plan", "excluded"})
		if rawString(t, entry["task"]) != "hard" {
			t.Errorf("sensitivity task = %q, want hard", entry["task"])
		}
		excludedRaw := rawJSONArray(t, entry["excluded"])
		for _, candidateRaw := range excludedRaw {
			requireJSONKeyOrder(t, "excluded candidate", candidateRaw, []string{
				"task", "plan", "offering", "model", "model_name", "reason",
				"list_cost_usd", "burn_pct", "effective_cost_usd",
				"selected_offering", "cost_ratio", "cost_basis",
			})
			candidate := rawJSONObject(t, candidateRaw)
			if rawString(t, candidate["cost_basis"]) == domain.CostBasisListCost {
				requireNull(t, "PAYG candidate burn_pct", candidate["burn_pct"])
			} else {
				requireNonNull(t, "burn candidate burn_pct", candidate["burn_pct"])
			}
		}
	}

	t.Run("all rows statuses and unrated fields", func(t *testing.T) {
		allOut, stderr, err := runRankForTest(t, deps, "--task", "hard", "--all", "--json")
		requireExitCode(t, err, 0)
		if stderr != "" {
			t.Fatalf("stderr = %q", stderr)
		}
		top := rawJSONObject(t, []byte(allOut))
		domainResult := fixtureDomainResult(t, f, domain.ComputeOptions{})
		assertRankRowsMatchDomain(t, "--all", top["rows"], domainResult.RankRowsAll("hard"))
		foundUnrated := false
		foundBelow := false
		for _, rowRaw := range rawJSONArray(t, top["rows"]) {
			row := rawJSONObject(t, rowRaw)
			status := rawString(t, row["status"])
			switch status {
			case "eligible", "unrated", "promo", "train_on_data", "unmetered", "below_floor":
			default:
				t.Errorf("unexpected status %q", status)
			}
			if rawString(t, row["offering"]) == "opencode-go/minimax-m3" {
				foundUnrated = true
				if status != "unrated" || rawString(t, row["quality_band"]) != "unrated" ||
					rawString(t, row["quality_harness"]) != "" {
					t.Errorf("MiniMax row = %s", rowRaw)
				}
				if got := rawFloat(t, row["quality_score"]); got != 0 {
					t.Errorf("MiniMax quality_score = %v, want 0", got)
				}
			}
			if rawString(t, row["offering"]) == "opencode-go/deepseek-v4.1-flash" && rawString(t, row["plan"]) == "opencode-go" {
				foundBelow = true
				if status != "below_floor" {
					t.Errorf("Go deepseek status = %q, want below_floor", status)
				}
			}
		}
		if !foundUnrated || !foundBelow {
			t.Errorf("--all missing expected statuses: unrated=%v below=%v", foundUnrated, foundBelow)
		}
	})

	t.Run("plan payg rows and sensitivity", func(t *testing.T) {
		out, stderr, err := runRankForTest(t, deps, "--task", "hard", "--plan", "payg", "--json")
		requireExitCode(t, err, 0)
		if stderr != "" {
			t.Fatalf("stderr = %q", stderr)
		}
		top := rawJSONObject(t, []byte(out))
		for _, rowRaw := range rawJSONArray(t, top["rows"]) {
			row := rawJSONObject(t, rowRaw)
			if rawString(t, row["plan"]) != "opencode-console" {
				t.Errorf("--plan payg row plan = %q", row["plan"])
			}
			requireNull(t, "PAYG row burn_pct", row["burn_pct"])
		}
		sens := rawJSONArray(t, top["sensitivity"])
		if len(sens) != 1 {
			t.Fatalf("--plan payg sensitivity entries = %d, want 1", len(sens))
		}
		entry := rawJSONObject(t, sens[0])
		if rawString(t, entry["plan"]) != "opencode-console" {
			t.Errorf("--plan payg sensitivity plan = %q", entry["plan"])
		}
		excluded := rawJSONArray(t, entry["excluded"])
		if len(excluded) == 0 {
			t.Errorf("--plan payg sensitivity excluded empty, want candidates")
		}
		for _, candidateRaw := range excluded {
			candidate := rawJSONObject(t, candidateRaw)
			if rawString(t, candidate["cost_basis"]) != domain.CostBasisListCost {
				t.Errorf("PAYG candidate cost_basis = %q", candidate["cost_basis"])
			}
			requireNull(t, "PAYG candidate burn_pct", candidate["burn_pct"])
		}
	})

	t.Run("allow unrated row status and fields", func(t *testing.T) {
		opts := domain.ComputeOptions{AllowUnrated: true, PlanIDs: []string{"opencode-go"}}
		out, stderr, err := runRankForTest(t, deps, "--task", "hard", "--plan", "go", "--allow-unrated", "--json")
		requireExitCode(t, err, 0)
		if stderr != "" {
			t.Fatalf("stderr = %q", stderr)
		}
		top := rawJSONObject(t, []byte(out))
		domainResult := fixtureDomainResult(t, f, opts)
		assertRankRowsMatchDomain(t, "--allow-unrated", top["rows"], domainResult.RankRows("hard"))
		found := false
		for _, rowRaw := range rawJSONArray(t, top["rows"]) {
			row := rawJSONObject(t, rowRaw)
			if rawString(t, row["offering"]) != "opencode-go/minimax-m3" {
				continue
			}
			found = true
			if rawString(t, row["status"]) != "eligible" ||
				rawString(t, row["quality_band"]) != "unrated" ||
				rawString(t, row["quality_harness"]) != "" {
				t.Errorf("allow-unrated MiniMax row = %s", rowRaw)
			}
			if got := rawFloat(t, row["quality_score"]); got != 0 {
				t.Errorf("allow-unrated MiniMax score = %v, want 0", got)
			}
		}
		if !found {
			t.Errorf("--allow-unrated missing MiniMax row: %s", top["rows"])
		}
		var warnings []string
		if err := json.Unmarshal(top["warnings"], &warnings); err != nil {
			t.Fatal(err)
		}
		foundWarn := false
		for _, warning := range warnings {
			if strings.Contains(warning, "--allow-unrated") {
				foundWarn = true
			}
		}
		if !foundWarn {
			t.Errorf("--allow-unrated JSON missing allow-unrated warning: %#v", warnings)
		}
	})

	t.Run("visibility flags status filtering", func(t *testing.T) {
		statusFixture := syntheticStatusFixture(t, f)
		writeDefaultFixtureFiles(t, statusFixture, statusFixture.workload, statusFixture.qualityYAML(t, ""))
		statusDeps := fixtureRankDeps(statusFixture)

		allOut, stderr, err := runRankForTest(t, statusDeps, "--task", "hard", "--all", "--json")
		requireExitCode(t, err, 0)
		if stderr != "" {
			t.Fatalf("status --all stderr = %q", stderr)
		}
		allView := decodeRankJSON(t, []byte(allOut))
		seen := map[string]bool{}
		for _, row := range allView.Rows {
			seen[row.Status] = true
		}
		for _, status := range []string{"eligible", "promo", "train_on_data", "unmetered", "unrated", "below_floor"} {
			if !seen[status] {
				t.Errorf("--all status fixture missing status %q in %+v", status, allView.Rows)
			}
		}

		check := func(name string, args []string, allowed map[string]bool, required []string) {
			t.Helper()
			out, stderr, err := runRankForTest(t, statusDeps, append([]string{"--task", "hard", "--json"}, args...)...)
			requireExitCode(t, err, 0)
			if stderr != "" {
				t.Fatalf("%s stderr = %q", name, stderr)
			}
			view := decodeRankJSON(t, []byte(out))
			gotStatuses := map[string]bool{}
			for _, row := range view.Rows {
				if !allowed[row.Status] {
					t.Errorf("%s unexpected status %q", name, row.Status)
				}
				gotStatuses[row.Status] = true
			}
			for _, status := range required {
				if !gotStatuses[status] {
					t.Errorf("%s missing required status %q in %+v", name, status, view.Rows)
				}
			}
		}
		check("include-free", []string{"--include-free"},
			map[string]bool{"eligible": true, "promo": true, "unmetered": true},
			[]string{"promo", "unmetered"})
		check("allow-training", []string{"--allow-training"},
			map[string]bool{"eligible": true, "train_on_data": true},
			[]string{"train_on_data"})
		check("include-free allow-training", []string{"--include-free", "--allow-training"},
			map[string]bool{"eligible": true, "promo": true, "unmetered": true, "train_on_data": true},
			[]string{"promo", "train_on_data", "unmetered"})
	})

	t.Run("empty excluded arrays and task filtering", func(t *testing.T) {
		minimal := t13CloneFixture(f)
		kept := []catalog.Offering{*t13Offering(t, minimal.snapshot, "opencode-go/kimi-k3.1-pro")}
		minimal.snapshot.Offerings = &catalog.Offerings{Offerings: kept}
		writeDefaultFixtureFiles(t, minimal, minimal.workload, minimal.qualityYAML(t, ""))
		out, stderr, err := runRankForTest(t, fixtureRankDeps(minimal), "--task", "hard", "--json")
		requireExitCode(t, err, 0)
		if stderr != "" {
			t.Fatalf("stderr = %q", stderr)
		}
		top := rawJSONObject(t, []byte(out))
		requireNonNull(t, "rows", top["rows"])
		sens := rawJSONArray(t, top["sensitivity"])
		if len(sens) == 0 {
			t.Fatalf("minimal fixture sensitivity empty")
		}
		for _, entryRaw := range sens {
			entry := rawJSONObject(t, entryRaw)
			if rawString(t, entry["task"]) != "hard" {
				t.Errorf("sensitivity task = %q, want hard", entry["task"])
			}
			excludedRaw := entry["excluded"]
			if strings.TrimSpace(string(excludedRaw)) != "[]" {
				t.Errorf("sensitivity excluded = %s, want []", excludedRaw)
			}
		}
		filteredEntries := rawJSONArray(t, top["sensitivity"])
		for _, entryRaw := range filteredEntries {
			entry := rawJSONObject(t, entryRaw)
			for _, candidateRaw := range rawJSONArray(t, entry["excluded"]) {
				candidate := rawJSONObject(t, candidateRaw)
				if rawString(t, candidate["task"]) != "hard" {
					t.Errorf("candidate task = %q, want hard", candidate["task"])
				}
			}
		}
	})
}

func assertRankRowsMatchDomain(t *testing.T, label string, rowsRaw json.RawMessage, want []domain.RankRow) {
	t.Helper()
	rows := rawJSONArray(t, rowsRaw)
	if len(rows) != len(want) {
		t.Fatalf("%s rows = %d, want %d", label, len(rows), len(want))
	}
	for i, rowRaw := range rows {
		obj := rawJSONObject(t, rowRaw)
		domainRow := want[i]
		gotBand := rawString(t, obj["quality_band"])
		wantBand := domainRow.QualityBand
		if wantBand == "" {
			wantBand = "unrated"
		}
		wantStatus := domainRow.Status
		if wantStatus == domain.StatusEligible {
			wantStatus = "eligible"
		}
		checks := []struct {
			field string
			got   string
			want  string
		}{
			{"model", rawString(t, obj["model"]), domainRow.ModelID},
			{"model_name", rawString(t, obj["model_name"]), domainRow.ModelName},
			{"plan", rawString(t, obj["plan"]), domainRow.PlanID},
			{"offering", rawString(t, obj["offering"]), domainRow.OfferingID},
			{"quality_band", gotBand, wantBand},
			{"quality_harness", rawString(t, obj["quality_harness"]), domainRow.QualityHarness},
			{"status", rawString(t, obj["status"]), wantStatus},
		}
		for _, check := range checks {
			if check.got != check.want {
				t.Errorf("%s row[%d].%s = %q, want %q", label, i, check.field, check.got, check.want)
			}
		}
		if got := rawFloat(t, obj["list_cost_usd"]); got != domainRow.ListCostUSD {
			t.Errorf("%s row[%d].list_cost_usd = %v, want %v", label, i, got, domainRow.ListCostUSD)
		}
		if got := rawFloat(t, obj["effective_cost_usd"]); got != domainRow.EffectiveCostUSD {
			t.Errorf("%s row[%d].effective_cost_usd = %v, want %v", label, i, got, domainRow.EffectiveCostUSD)
		}
		if got := rawFloat(t, obj["quality_score"]); got != domainRow.QualityScore {
			t.Errorf("%s row[%d].quality_score = %v, want %v", label, i, got, domainRow.QualityScore)
		}
		burnRaw := strings.TrimSpace(string(obj["burn_pct"]))
		if domainRow.PlanID == "opencode-console" {
			if burnRaw != "null" {
				t.Errorf("%s row[%d].burn_pct = %s, want null for PAYG", label, i, burnRaw)
			}
		} else {
			if burnRaw == "null" {
				t.Errorf("%s row[%d].burn_pct = null, want number", label, i)
			} else if got := rawFloat(t, obj["burn_pct"]); got != domainRow.BurnPct {
				t.Errorf("%s row[%d].burn_pct = %v, want %v", label, i, got, domainRow.BurnPct)
			}
		}
	}
}

func assertRankSensitivityMatchesDomain(
	t *testing.T,
	sensitivityRaw json.RawMessage,
	result *domain.Result,
	task string,
	retained map[string]bool,
) {
	t.Helper()
	entries := rawJSONArray(t, sensitivityRaw)
	expected := make([]domain.Sensitivity, 0)
	for _, entry := range result.Sensitivity {
		if entry.Task == task && retained[entry.PlanID] {
			expected = append(expected, entry)
		}
	}
	if len(entries) != len(expected) {
		t.Fatalf("sensitivity entries = %d, want %d", len(entries), len(expected))
	}
	for i, entryRaw := range entries {
		entry := rawJSONObject(t, entryRaw)
		want := expected[i]
		if rawString(t, entry["task"]) != want.Task || rawString(t, entry["plan"]) != want.PlanID {
			t.Errorf("sensitivity[%d] task/plan = %s/%s, want %s/%s",
				i, entry["task"], entry["plan"], want.Task, want.PlanID)
		}
		excluded := rawJSONArray(t, entry["excluded"])
		if len(excluded) != len(want.Excluded) {
			t.Fatalf("sensitivity[%d] excluded = %d, want %d", i, len(excluded), len(want.Excluded))
		}
		for j, candidateRaw := range excluded {
			candidate := rawJSONObject(t, candidateRaw)
			domainCandidate := want.Excluded[j]
			if rawString(t, candidate["task"]) != domainCandidate.Task ||
				rawString(t, candidate["plan"]) != domainCandidate.PlanID ||
				rawString(t, candidate["offering"]) != domainCandidate.OfferingID ||
				rawString(t, candidate["model"]) != domainCandidate.ModelID ||
				rawString(t, candidate["model_name"]) != domainCandidate.ModelName ||
				rawString(t, candidate["reason"]) != domainCandidate.Reason ||
				rawString(t, candidate["selected_offering"]) != domainCandidate.SelectedOfferingID ||
				rawString(t, candidate["cost_basis"]) != domainCandidate.CostBasis {
				t.Errorf("sensitivity[%d].excluded[%d] mismatch: %s", i, j, candidateRaw)
			}
			if got := rawFloat(t, candidate["list_cost_usd"]); got != domainCandidate.ListCostUSD {
				t.Errorf("candidate list_cost = %v, want %v", got, domainCandidate.ListCostUSD)
			}
			if got := rawFloat(t, candidate["effective_cost_usd"]); got != domainCandidate.EffectiveCostUSD {
				t.Errorf("candidate effective_cost = %v, want %v", got, domainCandidate.EffectiveCostUSD)
			}
			if got := rawFloat(t, candidate["cost_ratio"]); got != domainCandidate.CostRatio {
				t.Errorf("candidate cost_ratio = %v, want %v", got, domainCandidate.CostRatio)
			}
			burnRaw := strings.TrimSpace(string(candidate["burn_pct"]))
			if domainCandidate.CostBasis == domain.CostBasisListCost {
				if burnRaw != "null" {
					t.Errorf("list_cost candidate burn_pct = %s, want null", burnRaw)
				}
			} else if burnRaw == "null" {
				t.Errorf("burn candidate burn_pct = null, want number")
			} else if got := rawFloat(t, candidate["burn_pct"]); got != domainCandidate.BurnPct {
				t.Errorf("candidate burn_pct = %v, want %v", got, domainCandidate.BurnPct)
			}
		}
	}
}
