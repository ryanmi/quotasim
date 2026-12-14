package catalog

import (
	"strings"
	"testing"
)

func TestEmbeddedCatalogFiles(t *testing.T) {
	names, err := Names()
	if err != nil {
		t.Fatalf("Names() error: %v", err)
	}

	embedded := make(map[string]bool, len(names))
	for _, name := range names {
		embedded[name] = true
		if !strings.HasSuffix(name, ".yaml") {
			t.Errorf("unexpected non-YAML embedded catalog file %q", name)
		}
	}

	// Require the T04 snapshot files while allowing later catalog files such as
	// quality.yaml (T05) that //go:embed *.yaml will automatically include.
	required := []string{
		"plans.yaml",
		"models.yaml",
		"offerings.go.yaml",
		"offerings.console.yaml",
	}
	for _, name := range required {
		if !embedded[name] {
			t.Errorf("embedded catalog files %v missing required file %q", names, name)
			continue
		}
		data, err := Read(name)
		if err != nil {
			t.Fatalf("Read(%q) error: %v", name, err)
		}
		if len(data) == 0 {
			t.Fatalf("Read(%q) returned empty content", name)
		}
	}
}
