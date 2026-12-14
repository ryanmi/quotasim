package catalog

import (
	"bytes"
	"fmt"
	"sync"

	"github.com/santhosh-tekuri/jsonschema/v6"

	"quotasim/schema"
)

// DocumentKind identifies one embedded schema-backed document type.
type DocumentKind string

const (
	DocumentPlans     DocumentKind = "plans"
	DocumentModels    DocumentKind = "models"
	DocumentOfferings DocumentKind = "offerings"
	DocumentQuality   DocumentKind = "quality"
	DocumentWorkload  DocumentKind = "workload"
)

// AllKinds lists every document kind that has an embedded JSON Schema.
var AllKinds = []DocumentKind{
	DocumentPlans,
	DocumentModels,
	DocumentOfferings,
	DocumentQuality,
	DocumentWorkload,
}

func (k DocumentKind) schemaFile() string {
	return string(k) + ".schema.json"
}

var (
	schemaOnce       sync.Once
	compiledSchema   map[DocumentKind]*jsonschema.Schema
	schemaCompileErr error
)

func schemaFor(kind DocumentKind) (*jsonschema.Schema, error) {
	schemaOnce.Do(func() {
		compiledSchema, schemaCompileErr = compileEmbeddedSchemas()
	})
	if schemaCompileErr != nil {
		return nil, schemaCompileErr
	}
	sch, ok := compiledSchema[kind]
	if !ok {
		return nil, fmt.Errorf("unknown document kind %q", kind)
	}
	return sch, nil
}

func compileEmbeddedSchemas() (map[DocumentKind]*jsonschema.Schema, error) {
	out := make(map[DocumentKind]*jsonschema.Schema, len(AllKinds))
	for _, kind := range AllKinds {
		name := kind.schemaFile()
		data, err := schema.Read(name)
		if err != nil {
			return nil, fmt.Errorf("read embedded schema %s: %w", name, err)
		}
		doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(data))
		if err != nil {
			return nil, fmt.Errorf("parse embedded schema %s: %w", name, err)
		}
		compiler := jsonschema.NewCompiler()
		if err := compiler.AddResource(name, doc); err != nil {
			return nil, fmt.Errorf("register schema %s: %w", name, err)
		}
		sch, err := compiler.Compile(name)
		if err != nil {
			return nil, fmt.Errorf("compile schema %s: %w", name, err)
		}
		out[kind] = sch
	}
	return out, nil
}

// ValidateJSON validates JSON bytes against the embedded schema for kind.
func ValidateJSON(kind DocumentKind, data []byte) error {
	sch, err := schemaFor(kind)
	if err != nil {
		return err
	}
	value, err := jsonschema.UnmarshalJSON(bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("%s: invalid JSON: %w", kind, err)
	}
	if err := sch.Validate(value); err != nil {
		return fmt.Errorf("%s: schema validation failed: %w", kind, err)
	}
	return nil
}

// ValidateYAML converts YAML to JSON and validates it against the embedded
// schema for kind.
func ValidateYAML(kind DocumentKind, data []byte) error {
	jsonData, err := YAMLToJSON(data)
	if err != nil {
		return fmt.Errorf("%s: %w", kind, err)
	}
	return ValidateJSON(kind, jsonData)
}
