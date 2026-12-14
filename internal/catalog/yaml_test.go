package catalog

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestYAMLToJSONPreservesScalars(t *testing.T) {
	input := `
date_only: 2026-12-14
timestamp: 2026-12-14T00:00:00Z
timezone: Etc/GMT+7
count: 300
price: 0.15
nothing: null
enabled: true
list: [mon, tue]
`
	got, err := YAMLToJSON([]byte(input))
	if err != nil {
		t.Fatalf("YAMLToJSON error: %v", err)
	}
	decoder := json.NewDecoder(bytes.NewReader(got))
	decoder.UseNumber()
	var doc map[string]any
	if err := decoder.Decode(&doc); err != nil {
		t.Fatalf("decode JSON: %v", err)
	}
	if doc["date_only"] != "2026-12-14" {
		t.Errorf("date_only = %#v, want string 2026-12-14", doc["date_only"])
	}
	if doc["timestamp"] != "2026-12-14T00:00:00Z" {
		t.Errorf("timestamp = %#v, want string 2026-12-14T00:00:00Z", doc["timestamp"])
	}
	if doc["timezone"] != "Etc/GMT+7" {
		t.Errorf("timezone = %#v, want Etc/GMT+7", doc["timezone"])
	}
	if doc["count"] != json.Number("300") {
		t.Errorf("count = %#v, want json.Number(300)", doc["count"])
	}
	if doc["price"] != json.Number("0.15") {
		t.Errorf("price = %#v, want json.Number(0.15)", doc["price"])
	}
	if doc["nothing"] != nil {
		t.Errorf("nothing = %#v, want nil", doc["nothing"])
	}
	if doc["enabled"] != true {
		t.Errorf("enabled = %#v, want true", doc["enabled"])
	}
}

func TestYAMLToJSONRejectsInvalidYAML(t *testing.T) {
	cases := map[string]string{
		"empty":          "",
		"multiple_docs":  "a: 1\n---\nb: 2\n",
		"duplicate_keys": "a: 1\na: 2\n",
		"non_string_key": "1: value\n",
	}
	for name, input := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := YAMLToJSON([]byte(input)); err == nil {
				t.Fatalf("YAMLToJSON(%q) unexpectedly succeeded", input)
			}
		})
	}
}

func TestYAMLToJSONSchemaValidationPath(t *testing.T) {
	workload := fixtureJSONSections(t)["workload"]
	if err := ValidateYAML(DocumentWorkload, workload); err != nil {
		t.Fatalf("ValidateYAML(fixture workload) error: %v", err)
	}
	if err := ValidateJSON(DocumentWorkload, workload); err != nil {
		t.Fatalf("ValidateJSON(fixture workload) error: %v", err)
	}

	err := ValidateYAML(DocumentWorkload, []byte("version: 1\n"))
	if err == nil {
		t.Fatal("ValidateYAML accepted invalid workload")
	}
	if !strings.Contains(err.Error(), "schema validation failed") {
		t.Errorf("error = %v, want schema validation failure", err)
	}
}
