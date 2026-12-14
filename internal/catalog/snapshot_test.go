package catalog

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	embeddedcatalog "quotasim/catalog"
)

const (
	goSourceURL      = "https://opencode.ai/inference/go/v1/models"
	consoleSourceURL = "https://opencode.ai/docs/console/models/"
	snapshotDate     = "2026-12-14"
)

var expectedModelIDs = []string{
	"glm-5.3",
	"deepseek-v4.1-flash",
	"hy4-flash",
	"glm-5.3-flash",
	"hy4",
	"kimi-k3.1-pro",
	"longcat-2.5",
	"mimo-v2.6-flash",
	"minimax-m3",
	"muse-spark-1.2-contributor",
	"muse-spark-1.3-contributor",
	"qwen3.7-plus",
	"step-5",
	"qwen3.8-flash",
	"minimax-m3.1-flash",
	"claude-haiku-5-5",
	"deepseek-v4-pro",
	"gemini-4-argon",
	"glm-5.4",
	"gpt-6-luna",
	"grok-4.7",
	"kimi-k3",
	"mimo-v2.6-pro",
	"minimax-m4",
	"qwen3.8-max",
	"qwen4-max",
	"beam-contributor",
	"iceman-contributor-free",
	"muse-ember-1.1-free",
	"subq-savant-1.4-free",
	"gpt-5.6-luna",
}

var expectedConsoleModels = []string{
	"deepseek-v4.1-flash",
	"deepseek-v4-pro",
	"glm-5.3",
	"grok-4.7",
	"glm-5.3-flash",
	"gpt-5.6-luna",
	"gpt-6-luna",
	"claude-haiku-5-5",
	"kimi-k3",
	"minimax-m3",
	"qwen3.8-max",
	"qwen3.8-flash",
	"kimi-k3.1-pro",
	"gemini-4-argon",
	"subq-savant-1.4-free",
	"muse-ember-1.1-free",
}

type expectedFlags struct {
	promo       bool
	trainOnData bool
	contributor bool
}

func modelFlags(modelID string) expectedFlags {
	switch modelID {
	case "beam-contributor", "iceman-contributor-free":
		return expectedFlags{promo: true, trainOnData: true, contributor: true}
	case "muse-spark-1.2-contributor", "muse-spark-1.3-contributor":
		return expectedFlags{trainOnData: true, contributor: true}
	case "muse-ember-1.1-free", "subq-savant-1.4-free":
		return expectedFlags{promo: true}
	default:
		return expectedFlags{}
	}
}

func loadEmbedded(t *testing.T) *Snapshot {
	t.Helper()
	snapshot, err := LoadEmbeddedSnapshot()
	if err != nil {
		t.Fatalf("LoadEmbeddedSnapshot() error: %v", err)
	}
	return snapshot
}

func TestEmbeddedSnapshotDocumentCounts(t *testing.T) {
	snapshot := loadEmbedded(t)

	if len(snapshot.Plans.Plans) != 3 {
		t.Fatalf("plans count = %d, want 3", len(snapshot.Plans.Plans))
	}
	plans := make(map[string]Plan)
	for _, plan := range snapshot.Plans.Plans {
		plans[plan.ID] = plan
		if plan.VerifiedAt != snapshotDate {
			t.Errorf("plan %q verified_at = %q, want %s", plan.ID, plan.VerifiedAt, snapshotDate)
		}
	}
	for _, id := range []string{"opencode-go", "opencode-go-plus", "opencode-console"} {
		if _, ok := plans[id]; !ok {
			t.Errorf("missing plan %q", id)
		}
	}
	if plans["opencode-go"].PriceUSDMonth != 10 || plans["opencode-go-plus"].PriceUSDMonth != 40 {
		t.Errorf("unexpected subscription prices: go=%v plus=%v",
			plans["opencode-go"].PriceUSDMonth, plans["opencode-go-plus"].PriceUSDMonth)
	}
	if plans["opencode-console"].Meter != nil || plans["opencode-console"].Overage != "payg" {
		t.Errorf("Console plan must have null meter and payg overage")
	}
	for _, id := range []string{"opencode-go", "opencode-go-plus"} {
		meter := plans[id].Meter
		if meter == nil || len(meter.Limits) != 3 {
			t.Fatalf("plan %q meter limits = %+v, want 3 limits", id, meter)
		}
		wantSpans := []string{"5h", "7d", "30d"}
		wantPcts := []float64{20, 50, 100}
		for i, limit := range meter.Limits {
			if limit.Span != wantSpans[i] || limit.LimitPct != wantPcts[i] {
				t.Errorf("plan %q limit %d = %+v, want {%s %v}", id, i, limit, wantSpans[i], wantPcts[i])
			}
		}
	}

	if len(snapshot.Models.Models) != 31 {
		t.Fatalf("models count = %d, want 31", len(snapshot.Models.Models))
	}
	modelIDs := make(map[string]bool, len(snapshot.Models.Models))
	for _, model := range snapshot.Models.Models {
		modelIDs[model.ID] = true
		if model.Name == "" || model.Vendor == "" || model.Context <= 0 || model.Family == "" {
			t.Errorf("model %q has incomplete metadata: %+v", model.ID, model)
		}
		if _, err := time.Parse("2006-01-02", model.ReleaseDate); err != nil {
			t.Errorf("model %q release_date %q is not YYYY-MM-DD", model.ID, model.ReleaseDate)
		}
	}
	for _, id := range expectedModelIDs {
		if !modelIDs[id] {
			t.Errorf("missing model %q", id)
		}
	}
	for _, excluded := range []string{
		"jev-1.14", "gemini-decision-1", "gpt-6-luna-decision",
		"text-embedding-3-small", "qwen3-embedding-8b", "gemini-embedding-2",
	} {
		if modelIDs[excluded] {
			t.Errorf("excluded decision/embedding model %q present in models.yaml", excluded)
		}
	}
	deepseek := findModel(t, snapshot, "deepseek-v4.1-flash")
	if deepseek.Vendor != "DeepSeek" || deepseek.Context != 1000000 || !deepseek.OpenWeights ||
		deepseek.Family != "deepseek-flash" || deepseek.ReleaseDate != "2026-12-14" {
		t.Errorf("deepseek-v4.1-flash metadata = %+v; want values from 2026-12-14 Go models API snapshot", deepseek)
	}
}

func findModel(t *testing.T, snapshot *Snapshot, id string) Model {
	t.Helper()
	for _, model := range snapshot.Models.Models {
		if model.ID == id {
			return model
		}
	}
	t.Fatalf("model %q not found", id)
	return Model{}
}

func findOfferingByID(t *testing.T, offerings []Offering, id string) *Offering {
	t.Helper()
	for i := range offerings {
		if offerings[i].ID == id {
			return &offerings[i]
		}
	}
	t.Fatalf("offering %q not found", id)
	return nil
}

func TestEmbeddedSnapshotGoAndPlusOfferings(t *testing.T) {
	snapshot := loadEmbedded(t)
	byModelPlan := make(map[string]*Offering, len(snapshot.Offerings.Offerings))
	for i := range snapshot.Offerings.Offerings {
		o := &snapshot.Offerings.Offerings[i]
		byModelPlan[o.Plan+"/"+o.Model] = o
	}

	peakWindows := []PriceWindow{
		{Days: []string{"mon", "tue", "wed", "thu", "fri"}, Start: "01:00", End: "04:00", Multiplier: 2},
		{Days: []string{"mon", "tue", "wed", "thu", "fri"}, Start: "06:00", End: "10:00", Multiplier: 2},
	}
	for _, modelID := range expectedModelIDs {
		wantFlags := modelFlags(modelID)
		for _, planID := range []string{"opencode-go", "opencode-go-plus"} {
			key := planID + "/" + modelID
			o := byModelPlan[key]
			if o == nil {
				t.Errorf("missing offering %q", key)
				continue
			}
			if o.Provider != "opencode" || o.ProviderModelID != modelID || o.Variant == "" {
				t.Errorf("offering %q provider fields = {%q %q %q}", o.ID, o.Provider, o.ProviderModelID, o.Variant)
			}
			if o.SourceURL != goSourceURL || o.VerifiedAt != snapshotDate {
				t.Errorf("offering %q source = %q verified_at=%q", o.ID, o.SourceURL, o.VerifiedAt)
			}
			if o.Promo != wantFlags.promo || o.TrainOnData != wantFlags.trainOnData || o.Contributor != wantFlags.contributor {
				t.Errorf("offering %q flags = {promo:%v train:%v contrib:%v}, want %+v",
					o.ID, o.Promo, o.TrainOnData, o.Contributor, wantFlags)
			}
			if wantFlags.promo {
				if o.AllowanceUSD != nil {
					t.Errorf("free offering %q allowance_usd = %v, want null", o.ID, *o.AllowanceUSD)
				}
				if o.PriceSchedule.Base.Input != 0 || o.PriceSchedule.Base.Output != 0 ||
					o.PriceSchedule.Base.CacheRead == nil || *o.PriceSchedule.Base.CacheRead != 0 {
					t.Errorf("free offering %q must have zero token prices", o.ID)
				}
				if o.EffectiveUntil != nil {
					t.Errorf("free offering %q effective_until = %v, want null", o.ID, *o.EffectiveUntil)
				}
				if !strings.Contains(o.Notes, "limited-time free; expiry not published") {
					t.Errorf("free offering %q notes missing expiry phrase: %q", o.ID, o.Notes)
				}
			} else {
				if o.AllowanceUSD == nil || *o.AllowanceUSD <= 0 {
					t.Errorf("metered offering %q allowance_usd = %v, want positive", o.ID, o.AllowanceUSD)
				}
				if o.EffectiveUntil != nil {
					t.Errorf("offering %q effective_until = %v, want null", o.ID, *o.EffectiveUntil)
				}
			}
			wantWindows := []PriceWindow{}
			if modelID == "deepseek-v4.1-flash" || modelID == "deepseek-v4-pro" {
				wantWindows = peakWindows
			}
			if !reflect.DeepEqual(o.PriceSchedule.Windows, wantWindows) {
				t.Errorf("offering %q windows = %+v, want %+v", o.ID, o.PriceSchedule.Windows, wantWindows)
			}
			if o.Model == "muse-spark-1.2-contributor" || o.Model == "muse-spark-1.3-contributor" {
				if o.TrainOnData != true || o.Contributor != true || o.Promo {
					t.Errorf("contributor offering %q has wrong flags", o.ID)
				}
			}
		}
	}

	// Spot-check Appendix A allowances.
	for key, want := range map[string]float64{
		"opencode-go/glm-5.3":              200,
		"opencode-go-plus/glm-5.3":         400,
		"opencode-go/deepseek-v4.1-flash":  100,
		"opencode-go-plus/deepseek-v4-pro": 60,
		"opencode-go/kimi-k3.1-pro":        60,
		"opencode-go-plus/kimi-k3.1-pro":   120,
		"opencode-go/glm-5.4":              15,
		"opencode-go-plus/glm-5.4":         60,
		"opencode-go/hy4":                  60,
		"opencode-go-plus/hy4":             240,
	} {
		o := byModelPlan[key]
		if o == nil || o.AllowanceUSD == nil || *o.AllowanceUSD != want {
			t.Errorf("%s allowance = %v, want %v", key, o.AllowanceUSD, want)
		}
	}

	// Go/Plus should have exactly 31 offerings each.
	counts := map[string]int{}
	for _, o := range snapshot.Offerings.Offerings {
		counts[o.Plan]++
	}
	if counts["opencode-go"] != 31 || counts["opencode-go-plus"] != 31 || counts["opencode-console"] != len(expectedConsoleModels) {
		t.Errorf("offering counts by plan = %v", counts)
	}
}

func TestEmbeddedSnapshotConsoleOfferings(t *testing.T) {
	snapshot := loadEmbedded(t)
	consoleByModel := make(map[string]*Offering)
	for i := range snapshot.Offerings.Offerings {
		o := &snapshot.Offerings.Offerings[i]
		if o.Plan != "opencode-console" {
			continue
		}
		consoleByModel[o.Model] = o
		if o.AllowanceUSD != nil {
			t.Errorf("Console offering %q allowance_usd = %v, want null", o.ID, *o.AllowanceUSD)
		}
		if o.SourceURL != consoleSourceURL || o.VerifiedAt != snapshotDate {
			t.Errorf("Console offering %q source = %q verified_at=%q", o.ID, o.SourceURL, o.VerifiedAt)
		}
		if o.SourceURL == goSourceURL {
			t.Errorf("Console offering %q copied Go source_url", o.ID)
		}
		if len(o.PriceSchedule.Windows) != 0 {
			t.Errorf("Console offering %q windows = %+v, want empty (no UTC windows in source)", o.ID, o.PriceSchedule.Windows)
		}
		if o.EffectiveUntil != nil {
			t.Errorf("Console offering %q effective_until = %v, want null", o.ID, *o.EffectiveUntil)
		}
		wantFlags := modelFlags(o.Model)
		if o.Promo != wantFlags.promo || o.TrainOnData != wantFlags.trainOnData || o.Contributor != wantFlags.contributor {
			t.Errorf("Console offering %q flags = {promo:%v train:%v contrib:%v}, want %+v",
				o.ID, o.Promo, o.TrainOnData, o.Contributor, wantFlags)
		}
		if o.Promo && !strings.Contains(o.Notes, "limited-time free; expiry not published") {
			t.Errorf("Console promo offering %q notes missing expiry phrase: %q", o.ID, o.Notes)
		}
	}
	if len(consoleByModel) != len(expectedConsoleModels) {
		t.Fatalf("Console offering count = %d, want %d", len(consoleByModel), len(expectedConsoleModels))
	}
	for _, id := range expectedConsoleModels {
		if consoleByModel[id] == nil {
			t.Errorf("missing Console offering for %q", id)
		}
	}

	// Console prices must come from the 2026-12-14 Console list, not Go prices.
	wantBase := map[string]struct{ in, cache, out float64 }{
		"deepseek-v4.1-flash":  {0.12, 0.0024, 0.48},
		"deepseek-v4-pro":      {1.74, 0.145, 3.48},
		"glm-5.3":              {0.56, 0.104, 1.76},
		"grok-4.7":             {2, 0.5, 6},
		"glm-5.3-flash":        {0.15, 0.03, 0.5},
		"gpt-5.6-luna":         {0.2, 0.02, 1.2},
		"gpt-6-luna":           {0.1, 0.01, 0.5},
		"claude-haiku-5-5":     {0.1, 0.01, 0.5},
		"kimi-k3":              {3, 0.3, 15},
		"minimax-m3":           {0.3, 0.06, 1.2},
		"qwen3.8-max":          {2, 0.25, 6},
		"qwen3.8-flash":        {0.15, 0.016, 0.47},
		"kimi-k3.1-pro":        {2, 0.2, 10},
		"gemini-4-argon":       {4, 0.2, 20},
		"subq-savant-1.4-free": {0, 0, 0},
		"muse-ember-1.1-free":  {0, 0, 0},
	}
	for modelID, want := range wantBase {
		o := consoleByModel[modelID]
		if o == nil {
			continue
		}
		base := o.PriceSchedule.Base
		if base.Input != want.in || base.Output != want.out || base.CacheRead == nil || *base.CacheRead != want.cache {
			t.Errorf("Console offering %q base = {in:%v cache:%v out:%v}, want {in:%v cache:%v out:%v}",
				o.ID, base.Input, base.CacheRead, base.Output, want.in, want.cache, want.out)
		}
	}

	// DeepSeek Console prices differ from Go/Plus prices and do not copy Go peak windows.
	goFlash := findOfferingByID(t, snapshot.Offerings.Offerings, "opencode-go/deepseek-v4.1-flash")
	consoleFlash := consoleByModel["deepseek-v4.1-flash"]
	if goFlash.PriceSchedule.Base.Input == consoleFlash.PriceSchedule.Base.Input {
		t.Errorf("Console deepseek-v4.1-flash input price unexpectedly equals Go price")
	}
	if goFlash.Variant == consoleFlash.Variant {
		t.Errorf("Go and Console deepseek-v4.1-flash variants unexpectedly equal: %q", goFlash.Variant)
	}
}

func TestLoadSnapshotDirOverrideAndValidation(t *testing.T) {
	dir := t.TempDir()
	copyEmbeddedCatalog(t, dir)

	// Explicit directory override takes precedence over the embedded snapshot.
	modelsPath := filepath.Join(dir, ModelsFile)
	data, err := os.ReadFile(modelsPath)
	if err != nil {
		t.Fatal(err)
	}
	replaced := strings.Replace(string(data), `name: "GLM-5.3"`, `name: "GLM-5.3 Override"`, 1)
	if replaced == string(data) {
		t.Fatal("failed to mutate models.yaml override test")
	}
	if err := os.WriteFile(modelsPath, []byte(replaced), 0o600); err != nil {
		t.Fatal(err)
	}
	snapshot, err := LoadSnapshotDir(dir)
	if err != nil {
		t.Fatalf("LoadSnapshotDir(valid override) error: %v", err)
	}
	if got := findModel(t, snapshot, "glm-5.3").Name; got != "GLM-5.3 Override" {
		t.Fatalf("override model name = %q, want GLM-5.3 Override", got)
	}
	embedded := loadEmbedded(t)
	if got := findModel(t, embedded, "glm-5.3").Name; got != "GLM-5.3" {
		t.Fatalf("embedded snapshot mutated: %q", got)
	}

	t.Run("schema_invalid", func(t *testing.T) {
		badDir := t.TempDir()
		copyEmbeddedCatalog(t, badDir)
		path := filepath.Join(badDir, ModelsFile)
		data, _ := os.ReadFile(path)
		bad := strings.Replace(string(data), "context: 1000000", `context: "many"`, 1)
		if bad == string(data) {
			t.Fatal("failed to mutate models.yaml")
		}
		if err := os.WriteFile(path, []byte(bad), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadSnapshotDir(badDir); err == nil {
			t.Fatal("LoadSnapshotDir accepted schema-invalid models.yaml")
		}
	})

	t.Run("business_invalid_payg_allowance", func(t *testing.T) {
		badDir := t.TempDir()
		copyEmbeddedCatalog(t, badDir)
		path := filepath.Join(badDir, ConsoleOfferingsFile)
		data, _ := os.ReadFile(path)
		bad := strings.Replace(string(data), "allowance_usd: null", "allowance_usd: 5", 1)
		if bad == string(data) {
			t.Fatal("failed to mutate offerings.console.yaml")
		}
		if err := os.WriteFile(path, []byte(bad), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadSnapshotDir(badDir); err == nil {
			t.Fatal("LoadSnapshotDir accepted PAYG offering with non-null allowance")
		}
	})

	t.Run("missing_file", func(t *testing.T) {
		badDir := t.TempDir()
		copyEmbeddedCatalog(t, badDir)
		if err := os.Remove(filepath.Join(badDir, ConsoleOfferingsFile)); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadSnapshotDir(badDir); err == nil {
			t.Fatal("LoadSnapshotDir accepted directory missing offerings.console.yaml")
		}
	})

	t.Run("empty_or_missing_dir", func(t *testing.T) {
		if _, err := LoadSnapshotDir(""); err == nil {
			t.Fatal("LoadSnapshotDir accepted empty directory path")
		}
		if _, err := LoadSnapshotDir(filepath.Join(t.TempDir(), "does-not-exist")); err == nil {
			t.Fatal("LoadSnapshotDir accepted nonexistent directory")
		}
	})
}

func copyEmbeddedCatalog(t *testing.T, dir string) {
	t.Helper()
	names, err := embeddedcatalog.Names()
	if err != nil {
		t.Fatalf("embeddedcatalog.Names() error: %v", err)
	}
	for _, name := range names {
		data, err := embeddedcatalog.Read(name)
		if err != nil {
			t.Fatalf("embeddedcatalog.Read(%q) error: %v", name, err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o600); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
}
