package catalog

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// YAMLToJSON converts a single-document YAML value into JSON bytes.
// Scalars are converted without losing date-like strings or numeric precision.
func YAMLToJSON(data []byte) ([]byte, error) {
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	var doc yaml.Node
	if err := decoder.Decode(&doc); err != nil {
		if errors.Is(err, io.EOF) {
			return nil, errors.New("empty YAML document")
		}
		return nil, fmt.Errorf("decode YAML: %w", err)
	}
	var extra yaml.Node
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		if err == nil {
			return nil, errors.New("multiple YAML documents are not supported")
		}
		return nil, fmt.Errorf("decode YAML: %w", err)
	}

	value, err := yamlNodeToValue(&doc)
	if err != nil {
		return nil, err
	}
	out, err := json.Marshal(value)
	if err != nil {
		return nil, fmt.Errorf("encode JSON: %w", err)
	}
	return out, nil
}

func yamlNodeToValue(node *yaml.Node) (any, error) {
	switch node.Kind {
	case yaml.DocumentNode:
		if len(node.Content) != 1 {
			return nil, fmt.Errorf("expected one document root, got %d nodes", len(node.Content))
		}
		return yamlNodeToValue(node.Content[0])
	case yaml.AliasNode:
		if node.Alias == nil {
			return nil, errors.New("invalid YAML alias")
		}
		return yamlNodeToValue(node.Alias)
	case yaml.MappingNode:
		if len(node.Content)%2 != 0 {
			return nil, errors.New("invalid YAML mapping")
		}
		out := make(map[string]any, len(node.Content)/2)
		for i := 0; i < len(node.Content); i += 2 {
			keyNode := node.Content[i]
			if keyNode.Kind != yaml.ScalarNode || (keyNode.Tag != "!!str" && keyNode.Tag != "") {
				return nil, fmt.Errorf("mapping keys must be strings, got %s", keyNode.Tag)
			}
			key := keyNode.Value
			if _, exists := out[key]; exists {
				return nil, fmt.Errorf("duplicate mapping key %q", key)
			}
			value, err := yamlNodeToValue(node.Content[i+1])
			if err != nil {
				return nil, err
			}
			out[key] = value
		}
		return out, nil
	case yaml.SequenceNode:
		out := make([]any, 0, len(node.Content))
		for _, child := range node.Content {
			value, err := yamlNodeToValue(child)
			if err != nil {
				return nil, err
			}
			out = append(out, value)
		}
		return out, nil
	case yaml.ScalarNode:
		return yamlScalarToValue(node)
	default:
		return nil, fmt.Errorf("unsupported YAML node kind %d", node.Kind)
	}
}

func yamlScalarToValue(node *yaml.Node) (any, error) {
	switch node.Tag {
	case "!!null":
		return nil, nil
	case "!!bool":
		var b bool
		if err := node.Decode(&b); err != nil {
			return nil, fmt.Errorf("decode YAML bool %q: %w", node.Value, err)
		}
		return b, nil
	case "!!int":
		var i int64
		if err := node.Decode(&i); err == nil {
			return json.Number(strconv.FormatInt(i, 10)), nil
		}
		var u uint64
		if err := node.Decode(&u); err != nil {
			return nil, fmt.Errorf("decode YAML integer %q: %w", node.Value, err)
		}
		return json.Number(strconv.FormatUint(u, 10)), nil
	case "!!float":
		raw := strings.ReplaceAll(node.Value, "_", "")
		f, err := strconv.ParseFloat(raw, 64)
		if err != nil {
			return nil, fmt.Errorf("decode YAML float %q: %w", node.Value, err)
		}
		if json.Valid([]byte(raw)) {
			return json.Number(raw), nil
		}
		return json.Number(strconv.FormatFloat(f, 'g', -1, 64)), nil
	case "!!timestamp":
		// Keep YAML dates/timestamps as strings instead of time.Time values.
		return node.Value, nil
	default:
		// Includes !!str and plain scalars with unresolved tags.
		return node.Value, nil
	}
}
