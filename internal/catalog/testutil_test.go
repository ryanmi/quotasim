package catalog

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func readFixtureBytes(t *testing.T) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "testdata", "golden", "fixture.yaml"))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	return data
}

func fixtureJSONSections(t *testing.T) map[string]json.RawMessage {
	t.Helper()
	jsonData, err := YAMLToJSON(readFixtureBytes(t))
	if err != nil {
		t.Fatalf("YAMLToJSON(fixture): %v", err)
	}
	var sections map[string]json.RawMessage
	if err := json.Unmarshal(jsonData, &sections); err != nil {
		t.Fatalf("unmarshal fixture sections: %v", err)
	}
	return sections
}

func wrapTopLevel(key string, raw json.RawMessage) []byte {
	return []byte(`{"` + key + `":` + string(raw) + `}`)
}

func loadFixturePlans(t *testing.T) *Plans {
	t.Helper()
	doc, err := LoadPlans(wrapTopLevel("plans", fixtureJSONSections(t)["plans"]))
	if err != nil {
		t.Fatalf("LoadPlans(fixture): %v", err)
	}
	return doc
}

func loadFixtureModels(t *testing.T) *Models {
	t.Helper()
	doc, err := LoadModels(wrapTopLevel("models", fixtureJSONSections(t)["models"]))
	if err != nil {
		t.Fatalf("LoadModels(fixture): %v", err)
	}
	return doc
}

func loadFixtureOfferings(t *testing.T) *Offerings {
	t.Helper()
	doc, err := LoadOfferings(wrapTopLevel("offerings", fixtureJSONSections(t)["offerings"]))
	if err != nil {
		t.Fatalf("LoadOfferings(fixture): %v", err)
	}
	return doc
}

func loadFixtureQuality(t *testing.T) *Quality {
	t.Helper()
	doc, err := LoadQuality(fixtureJSONSections(t)["quality"])
	if err != nil {
		t.Fatalf("LoadQuality(fixture): %v", err)
	}
	return doc
}

func loadFixtureWorkload(t *testing.T) *Workload {
	t.Helper()
	doc, err := LoadWorkload(fixtureJSONSections(t)["workload"])
	if err != nil {
		t.Fatalf("LoadWorkload(fixture): %v", err)
	}
	return doc
}

func findOffering(t *testing.T, doc *Offerings, id string) *Offering {
	t.Helper()
	for i := range doc.Offerings {
		if doc.Offerings[i].ID == id {
			return &doc.Offerings[i]
		}
	}
	t.Fatalf("offering %q not found", id)
	return nil
}

func findTask(t *testing.T, doc *Workload, name string) *Task {
	t.Helper()
	for i := range doc.Tasks {
		if doc.Tasks[i].Name == name {
			return &doc.Tasks[i]
		}
	}
	t.Fatalf("task %q not found", name)
	return nil
}
