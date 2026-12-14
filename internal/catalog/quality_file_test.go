package catalog

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const syntheticQualityYAML = `benchmark:
  id: aa-coding-agent
  version: "2.1"
  source_url: https://example.test/benchmark
  measured_at: 2026-12-12

bands:
  - { id: frontier, min: 55 }
  - { id: strong, min: 45 }
  - { id: standard, min: 30 }
  - { id: basic, min: 0 }

evidence:
  example-model:
    - variant: Example Variant
      benchmark_model_id: example-model
      harness: opencode
      score: 42.5
      source: independent
      source_url: https://example.test/benchmark
      measured_at: 2026-12-12
      match: exact
      selected: true
`

func writeTempFile(t *testing.T, name, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
	return path
}

func TestLoadQualityFileValidSynthetic(t *testing.T) {
	path := writeTempFile(t, "quality.yaml", syntheticQualityYAML)
	doc, err := LoadQualityFile(path)
	if err != nil {
		t.Fatalf("LoadQualityFile(valid) error: %v", err)
	}
	if doc.Benchmark.ID != "aa-coding-agent" || doc.Benchmark.Version != "2.1" {
		t.Errorf("benchmark = %s@%s, want aa-coding-agent@2.1", doc.Benchmark.ID, doc.Benchmark.Version)
	}
	if doc.Benchmark.SourceURL != "https://example.test/benchmark" || doc.Benchmark.MeasuredAt != "2026-12-12" {
		t.Errorf("benchmark metadata = %+v", doc.Benchmark)
	}
	wantBands := []Band{{"frontier", 55}, {"strong", 45}, {"standard", 30}, {"basic", 0}}
	if len(doc.Bands) != len(wantBands) {
		t.Fatalf("bands count = %d, want %d", len(doc.Bands), len(wantBands))
	}
	for i, want := range wantBands {
		if doc.Bands[i] != want {
			t.Errorf("band[%d] = %+v, want %+v", i, doc.Bands[i], want)
		}
	}
	records := doc.Evidence["example-model"]
	if len(records) != 1 {
		t.Fatalf("example-model evidence count = %d, want 1", len(records))
	}
	record := records[0]
	if record.Variant != "Example Variant" || record.Score != 42.5 || record.Harness != "opencode" ||
		record.Match != "exact" || !record.Selected {
		t.Errorf("example-model evidence = %+v", record)
	}
}

func TestLoadQualityFileRejectsInvalidDocuments(t *testing.T) {
	multipleSelected := strings.Replace(
		syntheticQualityYAML,
		"evidence:\n  example-model:\n",
		"evidence:\n  example-model:\n    - variant: Other Variant\n      benchmark_model_id: other-model\n      harness: opencode\n      score: 20\n      source: independent\n      source_url: https://example.test/benchmark\n      measured_at: 2026-12-12\n      match: exact\n      selected: true\n",
		1,
	)
	cases := []struct {
		name   string
		mutate func() string
	}{
		{
			name: "schema_invalid_harness_type",
			mutate: func() string {
				return strings.Replace(syntheticQualityYAML, "harness: opencode", "harness: 123", 1)
			},
		},
		{
			name: "schema_invalid_missing_evidence",
			mutate: func() string {
				idx := strings.Index(syntheticQualityYAML, "evidence:")
				return syntheticQualityYAML[:idx]
			},
		},
		{
			name: "business_bands_missing_zero",
			mutate: func() string {
				return strings.Replace(syntheticQualityYAML, "{ id: basic, min: 0 }", "{ id: basic, min: 10 }", 1)
			},
		},
		{
			name: "business_selected_zero",
			mutate: func() string {
				return strings.Replace(syntheticQualityYAML, "selected: true", "selected: false", 1)
			},
		},
		{
			name: "business_selected_multiple",
			mutate: func() string {
				return multipleSelected
			},
		},
		{
			name: "score_out_of_range",
			mutate: func() string {
				return strings.Replace(syntheticQualityYAML, "score: 42.5", "score: 101", 1)
			},
		},
		{
			name: "benchmark_version_mismatch",
			mutate: func() string {
				return strings.Replace(syntheticQualityYAML, `version: "2.1"`, `version: "2.0"`, 1)
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			doc := tc.mutate()
			if doc == syntheticQualityYAML {
				t.Fatal("mutation did not change synthetic quality YAML")
			}
			path := writeTempFile(t, "quality.yaml", doc)
			if _, err := LoadQualityFile(path); err == nil {
				t.Fatal("LoadQualityFile accepted invalid quality document")
			} else if errors.Is(err, fs.ErrNotExist) {
				t.Fatalf("validation error unexpectedly classified as not-exist: %v", err)
			}
		})
	}
}

func TestLoadQualityFileMissingPathIsDistinguishable(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing", "quality.yaml")
	_, err := LoadQualityFile(missing)
	if err == nil {
		t.Fatal("LoadQualityFile accepted missing explicit path")
	}
	if !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("errors.Is(err, fs.ErrNotExist) = false for %v", err)
	}
	if !os.IsNotExist(err) {
		t.Errorf("os.IsNotExist(err) = false for %v", err)
	}

	t.Run("unreadable_path_not_missing", func(t *testing.T) {
		// Reading a directory fails with an I/O error that is not fs.ErrNotExist.
		_, err := LoadQualityFile(t.TempDir())
		if err == nil {
			t.Fatal("LoadQualityFile accepted a directory path")
		}
		if errors.Is(err, fs.ErrNotExist) {
			t.Errorf("directory read error unexpectedly classified as not-exist: %v", err)
		}
	})
}
