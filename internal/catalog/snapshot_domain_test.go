package catalog_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"quotasim/internal/catalog"
	"quotasim/internal/domain"
)

// TestEmbeddedSnapshotComputesWithDomainEngine verifies that the stored
// production catalog snapshot can be consumed by the existing T03 engine API.
func TestEmbeddedSnapshotComputesWithDomainEngine(t *testing.T) {
	snapshot, err := catalog.LoadEmbeddedSnapshot()
	if err != nil {
		t.Fatalf("LoadEmbeddedSnapshot() error: %v", err)
	}

	rawFixture, err := os.ReadFile(filepath.Join("..", "..", "testdata", "golden", "fixture.yaml"))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	jsonData, err := catalog.YAMLToJSON(rawFixture)
	if err != nil {
		t.Fatalf("YAMLToJSON(fixture): %v", err)
	}
	var sections map[string]json.RawMessage
	if err := json.Unmarshal(jsonData, &sections); err != nil {
		t.Fatalf("unmarshal fixture sections: %v", err)
	}
	quality, err := catalog.LoadQuality(sections["quality"])
	if err != nil {
		t.Fatalf("LoadQuality(fixture): %v", err)
	}
	workload, err := catalog.LoadWorkload(sections["workload"])
	if err != nil {
		t.Fatalf("LoadWorkload(fixture): %v", err)
	}

	result, err := domain.Compute(domain.Input{
		Plans:     snapshot.Plans,
		Models:    snapshot.Models,
		Offerings: snapshot.Offerings,
		Quality:   quality,
		Workload:  workload,
	})
	if err != nil {
		t.Fatalf("domain.Compute(embedded snapshot) error: %v", err)
	}
	if len(result.Setups) != 3 {
		t.Fatalf("setups = %d, want 3", len(result.Setups))
	}
	for _, setup := range result.Setups {
		if !setup.Feasible {
			t.Errorf("setup %q is not feasible with embedded snapshot: %+v", setup.PlanID, setup)
			continue
		}
		if len(setup.Assignment) != len(workload.Tasks) {
			t.Errorf("setup %q assignments = %d, want %d", setup.PlanID, len(setup.Assignment), len(workload.Tasks))
		}
	}
	goSetup := result.Setups[0]
	for _, assignment := range goSetup.Assignment {
		switch assignment.Task {
		case "daily":
			if assignment.ModelID != "deepseek-v4.1-flash" {
				t.Errorf("Go daily assignment model = %q, want deepseek-v4.1-flash", assignment.ModelID)
			}
		case "hard":
			if assignment.ModelID != "kimi-k3.1-pro" {
				t.Errorf("Go hard assignment model = %q, want kimi-k3.1-pro", assignment.ModelID)
			}
		}
	}
}
