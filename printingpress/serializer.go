// Copyright 2024-2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io
// SPDX-License-Identifier: Apache-2.0

package printingpress

import (
	"bytes"
	"encoding/json"
	"strings"

	"github.com/pb33f/go-yaml"
	highbase "github.com/pb33f/libopenapi/datamodel/high/base"
)

// DetectSpecFormat returns "json" or "yaml" from the first non-whitespace byte.
func DetectSpecFormat(data []byte) string {
	trimmed := bytes.TrimLeft(data, " \t\r\n")
	if len(trimmed) > 0 && (trimmed[0] == '{' || trimmed[0] == '[') {
		return "json"
	}
	return "yaml"
}

// yamlToJSON converts raw YAML bytes to a JSON string.
func yamlToJSON(yamlBytes []byte) (string, error) {
	var node yaml.Node
	if err := yaml.Unmarshal(yamlBytes, &node); err != nil {
		return "", err
	}
	return marshalYAMLJSON(&node, false)
}

// yamlNodeToJSON writes an example with the indentation used by the drawers.
func yamlNodeToJSON(node *yaml.Node) string {
	if node == nil {
		return ""
	}
	value, _ := marshalYAMLJSON(node, true)
	return value
}

func marshalYAMLJSON(node *yaml.Node, pretty bool) (string, error) {
	var value any
	if err := node.Decode(&value); err != nil {
		return "", err
	}
	value = restoreJSONNumbers(node, value)
	var raw []byte
	var err error
	if pretty {
		raw, err = json.MarshalIndent(value, "", "  ")
	} else {
		raw, err = json.Marshal(value)
	}
	return string(raw), err
}

// restoreJSONNumbers keeps YAML decoding for tags, aliases and YAML-specific
// numbers like 0x10. Where a scalar was a JSON number, use its source digits
// instead of rounding it through float64. Never mutate the shared YAML nodes.
func restoreJSONNumbers(node *yaml.Node, value any) any {
	if node == nil || value == nil {
		return value
	}
	switch node.Kind {
	case yaml.DocumentNode:
		if len(node.Content) > 0 {
			return restoreJSONNumbers(node.Content[0], value)
		}
	case yaml.AliasNode:
		return restoreJSONNumbers(node.Alias, value)
	case yaml.MappingNode:
		if obj, ok := value.(map[string]any); ok {
			for i := 0; i+1 < len(node.Content); i += 2 {
				key := node.Content[i].Value
				if child, exists := obj[key]; exists {
					obj[key] = restoreJSONNumbers(node.Content[i+1], child)
				}
			}
		}
	case yaml.SequenceNode:
		if items, ok := value.([]any); ok && len(items) == len(node.Content) {
			for i, child := range items {
				items[i] = restoreJSONNumbers(node.Content[i], child)
			}
		}
	case yaml.ScalarNode:
		// libopenapi also produces untagged numeric nodes for constraints.
		// Integers already keep their digits when marshaled.
		_, number := value.(float64)
		// YAML resolves a plain exponent outside float64 range to a string.
		// A quoted string or an explicit !!str must stay text.
		if _, text := value.(string); text && node.Style == 0 && len(node.Value) > 0 {
			first := node.Value[0]
			number = first == '-' || first >= '0' && first <= '9'
		}
		if number && json.Valid([]byte(node.Value)) {
			return json.Number(node.Value)
		}
	}
	return value
}

// isComplexSchemaJSON returns true if the schema JSON represents a complex type
// (object, array, or composition) worth generating a mock for.
// Returns false for scalar types like string, integer, number, boolean.
func isComplexSchemaJSON(schemaJSON string) bool {
	if schemaJSON == "" {
		return false
	}
	var m map[string]any
	if json.Unmarshal([]byte(schemaJSON), &m) != nil {
		return false
	}
	if t, ok := m["type"]; ok {
		switch v := t.(type) {
		case string:
			return v == "object" || v == "array"
		case []any:
			for _, item := range v {
				if s, ok := item.(string); ok && (s == "object" || s == "array") {
					return true
				}
			}
			return false
		}
	}
	for _, key := range []string{"properties", "allOf", "anyOf", "oneOf", "items"} {
		if _, ok := m[key]; ok {
			return true
		}
	}
	return false
}

// isComplexSchema returns true if the schema represents a complex type worth
// generating a mock for, operating directly on the schema object without JSON round-trip.
func isComplexSchema(sch *highbase.Schema) bool {
	if sch == nil {
		return false
	}
	for _, t := range sch.Type {
		if t == "object" || t == "array" {
			return true
		}
	}
	return sch.Properties != nil || sch.AllOf != nil || sch.AnyOf != nil || sch.OneOf != nil || sch.Items != nil
}

// mediaTypeName omits parameters when comparing media types.
func mediaTypeName(mediaType string) string {
	kind, _, _ := strings.Cut(mediaType, ";")
	return strings.ToLower(strings.TrimSpace(kind))
}

// mockLanguageForMediaType returns the mock language ("json", "yaml", or "xml")
// based on the media type string.
func mockLanguageForMediaType(mediaType string) string {
	mt := mediaTypeName(mediaType)
	switch {
	case strings.Contains(mt, "yaml"):
		return "yaml"
	case strings.Contains(mt, "xml"):
		return "xml"
	default:
		return "json"
	}
}
