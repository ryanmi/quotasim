package catalog

import (
	"encoding/json"
	"fmt"
	"os"
)

// LoadPlans parses and validates a plans YAML document.
func LoadPlans(data []byte) (*Plans, error) {
	var doc Plans
	if err := load(data, DocumentPlans, &doc); err != nil {
		return nil, err
	}
	if err := doc.Validate(); err != nil {
		return nil, fmt.Errorf("plans: business validation failed: %w", err)
	}
	return &doc, nil
}

// LoadModels parses and validates a models YAML document.
func LoadModels(data []byte) (*Models, error) {
	var doc Models
	if err := load(data, DocumentModels, &doc); err != nil {
		return nil, err
	}
	if err := doc.Validate(); err != nil {
		return nil, fmt.Errorf("models: business validation failed: %w", err)
	}
	return &doc, nil
}

// LoadOfferings parses and validates an offerings YAML document.
func LoadOfferings(data []byte) (*Offerings, error) {
	var doc Offerings
	if err := load(data, DocumentOfferings, &doc); err != nil {
		return nil, err
	}
	if err := doc.Validate(); err != nil {
		return nil, fmt.Errorf("offerings: business validation failed: %w", err)
	}
	return &doc, nil
}

// LoadQuality parses and validates a quality YAML document.
func LoadQuality(data []byte) (*Quality, error) {
	var doc Quality
	if err := load(data, DocumentQuality, &doc); err != nil {
		return nil, err
	}
	if err := doc.Validate(); err != nil {
		return nil, fmt.Errorf("quality: business validation failed: %w", err)
	}
	return &doc, nil
}

// LoadQualityFile reads and validates a local quality YAML file. Filesystem
// errors are returned unwrapped so both errors.Is(err, fs.ErrNotExist) and
// os.IsNotExist(err) preserve missing-path semantics; schema and business
// validation reuse LoadQuality and wrap failures with the file path.
func LoadQualityFile(path string) (*Quality, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	doc, err := LoadQuality(data)
	if err != nil {
		return nil, fmt.Errorf("quality file %q: %w", path, err)
	}
	return doc, nil
}

// LoadWorkload parses and validates a workload YAML document.
func LoadWorkload(data []byte) (*Workload, error) {
	var doc Workload
	if err := load(data, DocumentWorkload, &doc); err != nil {
		return nil, err
	}
	if err := doc.Validate(); err != nil {
		return nil, fmt.Errorf("workload: business validation failed: %w", err)
	}
	return &doc, nil
}

func load(data []byte, kind DocumentKind, out any) error {
	jsonData, err := YAMLToJSON(data)
	if err != nil {
		return fmt.Errorf("%s: %w", kind, err)
	}
	if err := ValidateJSON(kind, jsonData); err != nil {
		return err
	}
	if err := json.Unmarshal(jsonData, out); err != nil {
		return fmt.Errorf("%s: decode typed document: %w", kind, err)
	}
	return nil
}
