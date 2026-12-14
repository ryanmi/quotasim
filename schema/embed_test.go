package schema

import (
	"encoding/json"
	"slices"
	"testing"
)

func TestEmbeddedSchemas(t *testing.T) {
	names, err := Names()
	if err != nil {
		t.Fatalf("Names() error: %v", err)
	}
	want := []string{
		"models.schema.json",
		"offerings.schema.json",
		"plans.schema.json",
		"quality.schema.json",
		"workload.schema.json",
	}
	if !slices.Equal(names, want) {
		t.Fatalf("embedded schema names = %v, want %v", names, want)
	}
	for _, name := range want {
		data, err := Read(name)
		if err != nil {
			t.Fatalf("Read(%q) error: %v", name, err)
		}
		if !json.Valid(data) {
			t.Fatalf("%s is not valid JSON", name)
		}
		var doc map[string]any
		if err := json.Unmarshal(data, &doc); err != nil {
			t.Fatalf("%s: unmarshal error: %v", name, err)
		}
		if doc["$schema"] == nil {
			t.Errorf("%s missing $schema", name)
		}
	}
	if _, err := Read("missing.schema.json"); err == nil {
		t.Fatal("Read(missing.schema.json) unexpectedly succeeded")
	}
}
