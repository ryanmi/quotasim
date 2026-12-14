package catalog

import (
	"encoding/json"
	"testing"
)

func TestAllEmbeddedSchemasCompile(t *testing.T) {
	for _, kind := range AllKinds {
		if _, err := schemaFor(kind); err != nil {
			t.Errorf("schemaFor(%q) error: %v", kind, err)
		}
	}
	if _, err := schemaFor("unknown"); err == nil {
		t.Fatal("schemaFor(unknown) unexpectedly succeeded")
	}
}

func TestLoadersRejectSchemaInvalidYAML(t *testing.T) {
	cases := []struct {
		name string
		load func([]byte) error
		yaml string
	}{
		{
			name: "plans",
			load: func(b []byte) error { _, err := LoadPlans(b); return err },
			yaml: "plans:\n  - id: opencode-go\n",
		},
		{
			name: "models",
			load: func(b []byte) error { _, err := LoadModels(b); return err },
			yaml: "models:\n  - id: deepseek-v4.1-flash\n",
		},
		{
			name: "offerings",
			load: func(b []byte) error { _, err := LoadOfferings(b); return err },
			yaml: "offerings:\n  - id: opencode-go/deepseek-v4.1-flash\n",
		},
		{
			name: "quality",
			load: func(b []byte) error { _, err := LoadQuality(b); return err },
			yaml: "benchmark: {}\nbands: []\nevidence: {}\n",
		},
		{
			name: "workload",
			load: func(b []byte) error { _, err := LoadWorkload(b); return err },
			yaml: "version: 1\n",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.load([]byte(tc.yaml)); err == nil {
				t.Fatal("loader accepted schema-invalid YAML")
			}
		})
	}
}

func TestLoadersRejectBusinessViolations(t *testing.T) {
	sections := fixtureJSONSections(t)

	t.Run("workload_peak_exceeds_per_month", func(t *testing.T) {
		var doc map[string]any
		if err := json.Unmarshal(sections["workload"], &doc); err != nil {
			t.Fatal(err)
		}
		peaks := doc["peaks"].(map[string]any)
		fiveHours := peaks["five_hours"].(map[string]any)
		fiveHours["hard"] = 40
		mutated, err := json.Marshal(doc)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := LoadWorkload(mutated); err == nil {
			t.Fatal("LoadWorkload accepted peak count exceeding per_month")
		}
	})

	t.Run("offerings_overlapping_windows", func(t *testing.T) {
		var doc map[string]any
		if err := json.Unmarshal(wrapTopLevel("offerings", sections["offerings"]), &doc); err != nil {
			t.Fatal(err)
		}
		offerings := doc["offerings"].([]any)
		first := offerings[0].(map[string]any)
		schedule := first["price_schedule"].(map[string]any)
		windows := schedule["windows"].([]any)
		schedule["windows"] = append(windows, map[string]any{
			"days":       []any{"mon"},
			"start":      "02:00",
			"end":        "03:00",
			"multiplier": 2.0,
		})
		mutated, err := json.Marshal(doc)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := LoadOfferings(mutated); err == nil {
			t.Fatal("LoadOfferings accepted overlapping price windows")
		}
	})

	t.Run("quality_bands_missing_zero", func(t *testing.T) {
		var doc map[string]any
		if err := json.Unmarshal(sections["quality"], &doc); err != nil {
			t.Fatal(err)
		}
		bands := doc["bands"].([]any)
		last := bands[len(bands)-1].(map[string]any)
		last["min"] = 10.0
		mutated, err := json.Marshal(doc)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := LoadQuality(mutated); err == nil {
			t.Fatal("LoadQuality accepted quality bands that do not cover 0")
		}
	})
}
