// Copyright 2023-2025 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io

package diagramatron

import (
	"fmt"
	"slices"

	"github.com/pb33f/libopenapi/datamodel/high/base"
)

type PropertyAnalyzer struct{}

func NewPropertyAnalyzer() *PropertyAnalyzer {
	return &PropertyAnalyzer{}
}

func (pa *PropertyAnalyzer) ExtractConstraints(schema *base.Schema) *PropertyConstraints {
	if schema == nil {
		return nil
	}

	constraints := &PropertyConstraints{}
	hasConstraints := false

	if schema.Format != "" {
		constraints.Format = schema.Format
		hasConstraints = true
	}

	if schema.Pattern != "" {
		constraints.Pattern = schema.Pattern
		hasConstraints = true
	}

	if schema.MinLength != nil {
		ml := int(*schema.MinLength)
		constraints.MinLength = &ml
		hasConstraints = true
	}

	if schema.MaxLength != nil {
		ml := int(*schema.MaxLength)
		constraints.MaxLength = &ml
		hasConstraints = true
	}

	if schema.Minimum != nil {
		constraints.Minimum = schema.Minimum
		hasConstraints = true
	}

	if schema.Maximum != nil {
		constraints.Maximum = schema.Maximum
		hasConstraints = true
	}

	if schema.MinItems != nil {
		mi := int(*schema.MinItems)
		constraints.MinItems = &mi
		hasConstraints = true
	}

	if schema.MaxItems != nil {
		mi := int(*schema.MaxItems)
		constraints.MaxItems = &mi
		hasConstraints = true
	}

	if schema.UniqueItems != nil && *schema.UniqueItems {
		constraints.UniqueItems = true
		hasConstraints = true
	}

	if schema.Enum != nil && len(schema.Enum) > 0 {
		constraints.Enum = make([]string, 0, len(schema.Enum))
		for _, e := range schema.Enum {
			if e != nil {
				constraints.Enum = append(constraints.Enum, e.Value)
			}
		}
		hasConstraints = true
	}

	if !hasConstraints {
		return nil
	}

	return constraints
}

// DetermineVisibility maps OpenAPI properties to UML visibility symbols based on required/writeOnly status
func (pa *PropertyAnalyzer) DetermineVisibility(propertyName string, schema *base.Schema, requiredMap map[string]bool) Visibility {
	if requiredMap[propertyName] {
		return VisibilityProtected
	}

	if schema != nil && schema.WriteOnly != nil && *schema.WriteOnly {
		return VisibilityPackage
	}

	return VisibilityPublic
}

// GenerateTypeString creates a type string with cardinality and optionality markers
func (pa *PropertyAnalyzer) GenerateTypeString(schema *base.Schema, propertyName string, requiredMap map[string]bool) string {
	baseType := pa.BaseTypeString(schema)
	if pa.marksOptional(schema, requiredMap[propertyName]) {
		baseType += "?"
	}
	return baseType
}

// primaryType selects the first non-null type in an OpenAPI 3.1 type list.
// A null-only schema still describes null. Nullability is recorded separately.
func primaryType(types []string) string {
	for _, typ := range types {
		if typ != "null" {
			return typ
		}
	}
	if len(types) > 0 {
		return "null"
	}
	return ""
}

// BaseTypeString is the type GenerateTypeString writes, with no "?" mark.
func (pa *PropertyAnalyzer) BaseTypeString(schema *base.Schema) string {
	if schema == nil {
		return "any"
	}
	if primaryType(schema.Type) == "array" {
		itemType := pa.extractItemType(schema)
		cardinality := pa.extractArrayCardinality(schema)
		return fmt.Sprintf("%s%s[]", itemType, cardinality)
	}
	if len(schema.Type) > 0 {
		return primaryType(schema.Type)
	}
	return "any"
}

// marksOptional says if GenerateTypeString adds "?". It does for an optional
// scalar, but not for an array, and not when nullable: true is set. So "?"
// is not a full record of optional. MermaidMember.Presence is.
func (pa *PropertyAnalyzer) marksOptional(schema *base.Schema, required bool) bool {
	if schema == nil || required {
		return false
	}
	if primaryType(schema.Type) == "array" {
		return false
	}
	return schema.Nullable == nil || !*schema.Nullable
}

// schemaNullable recognizes nullable: true (OpenAPI 3.0) and explicit
// null types in a type list or an inline union branch (OpenAPI 3.1).
func schemaNullable(schema *base.Schema) bool {
	if schema == nil {
		return false
	}
	if schema.Nullable != nil && *schema.Nullable {
		return true
	}
	if len(schema.Type) > 0 {
		return slices.Contains(schema.Type, "null")
	}
	for _, variants := range [][]*base.SchemaProxy{schema.AnyOf, schema.OneOf} {
		for _, variant := range variants {
			if variant == nil || variant.IsReference() {
				continue
			}
			if branch := variant.Schema(); branch != nil && slices.Contains(branch.Type, "null") {
				return true
			}
		}
	}
	return false
}

func (pa *PropertyAnalyzer) extractItemType(schema *base.Schema) string {
	if schema.Items == nil {
		return "any"
	}

	if schema.Items.IsA() {
		itemSchema := schema.Items.A
		if itemSchema != nil && itemSchema.Schema() != nil {
			itemSchemaObj := itemSchema.Schema()
			if len(itemSchemaObj.Type) > 0 {
				return primaryType(itemSchemaObj.Type)
			}
			if itemSchema.IsReference() {
				ref := itemSchema.GetReference()
				return ExtractSchemaNameFromReference(ref)
			}
		}
	}

	return "any"
}

func (pa *PropertyAnalyzer) extractArrayCardinality(schema *base.Schema) string {
	if schema.MinItems == nil && schema.MaxItems == nil {
		return ""
	}

	min := "0"
	max := "*"

	if schema.MinItems != nil {
		min = fmt.Sprintf("%d", *schema.MinItems)
	}

	if schema.MaxItems != nil {
		max = fmt.Sprintf("%d", *schema.MaxItems)
	}

	return fmt.Sprintf("[%s..%s]", min, max)
}

// ValidateConstraints checks for invalid constraint combinations and returns errors
func (pa *PropertyAnalyzer) ValidateConstraints(constraints *PropertyConstraints) []string {
	var errors []string

	if constraints == nil {
		return errors
	}

	if err := validateMinMaxGeneric(constraints.MinLength, constraints.MaxLength, "Length"); err != "" {
		errors = append(errors, err)
	}

	if err := validateMinMaxGeneric(constraints.Minimum, constraints.Maximum, ""); err != "" {
		errors = append(errors, err)
	}

	if err := validateMinMaxGeneric(constraints.MinItems, constraints.MaxItems, "Items"); err != "" {
		errors = append(errors, err)
	}

	return errors
}

type Numeric interface {
	~int | ~float64
}

func validateMinMaxGeneric[T Numeric](min, max *T, fieldSuffix string) string {
	if min != nil && max != nil && *min > *max {
		if fieldSuffix == "" {
			return "minimum cannot be greater than maximum"
		}
		return fmt.Sprintf("min%s cannot be greater than max%s", fieldSuffix, fieldSuffix)
	}
	return ""
}

// CreateRequiredMap converts a required fields array to a map for O(1) lookups
func CreateRequiredMap(required []string) map[string]bool {
	m := make(map[string]bool, len(required))
	for _, r := range required {
		m[r] = true
	}
	return m
}
