// Copyright 2023-2025 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io

package diagramatron

import (
	"context"
	"fmt"
	"strings"

	"github.com/pb33f/libopenapi/datamodel/high/base"
)

// PropertyTypeResult holds the result of property type determination.
// This struct captures all information needed to create properties and relationships.
type PropertyTypeResult struct {
	Type          string // the resolved type string (e.g., "string?", "Card", "oneOf")
	BaseType      string // Type with no "?" mark
	RefClass      string // the class ID the type names, if it names one
	Variants      []MemberVariant
	IsRef         bool     // true if this property is a direct $ref
	IsArray       bool     // true if this property is an array type
	IsAllOf       bool     // true if this property has allOf composition
	RefPath       string   // reference path if IsRef is true
	ItemRefPath   string   // array item reference path if IsArray and items are $ref
	AllOfRefPaths []string // reference paths for allOf members
}

// buildPropertyDisplayName adds annotations to a property name including enum, readOnly/writeOnly/deprecated, and format.
// This is the single source of truth for property display name enhancement.
func (mt *MermaidTardis) buildPropertyDisplayName(baseName string, propSchema *base.Schema) string {
	displayName := baseName

	// add enum annotation if applicable
	if enumInfo := mt.enumAnalyzer.AnalyzeEnum(propSchema, baseName); enumInfo != nil {
		enumDisplay := mt.enumAnalyzer.FormatEnumForInline(enumInfo)
		if enumDisplay != "" {
			displayName += fmt.Sprintf(" (enum:%s)", enumDisplay)
		}
	}

	// add readOnly/writeOnly/deprecated markers
	if propSchema != nil {
		if propSchema.ReadOnly != nil && *propSchema.ReadOnly {
			displayName += " (readOnly)"
		}
		if propSchema.WriteOnly != nil && *propSchema.WriteOnly {
			displayName += " (writeOnly)"
		}
		if propSchema.Deprecated != nil && *propSchema.Deprecated {
			displayName += " (deprecated)"
		}
	}

	// add format constraint
	if constraints := mt.propertyAnalyzer.ExtractConstraints(propSchema); constraints != nil {
		if constraints.Format != "" {
			displayName += fmt.Sprintf(" (format:%s)", constraints.Format)
		}
	}

	return displayName
}

// propertyMember builds the row for one schema property: the Mermaid strings,
// and the same facts as data. A discriminator property says so in its name.
func (mt *MermaidTardis) propertyMember(
	propName string,
	propSchema *base.Schema,
	typeResult *PropertyTypeResult,
	requiredMap map[string]bool,
	discriminator bool,
) *MermaidMember {
	displayName := propName
	if discriminator {
		displayName += " (discriminator)"
	}
	member := &MermaidMember{
		Name:       mt.buildPropertyDisplayName(displayName, propSchema),
		Type:       typeResult.Type,
		Visibility: string(mt.propertyAnalyzer.DetermineVisibility(propName, propSchema, requiredMap)),
		BaseType:   typeResult.BaseType,
		RefClass:   typeResult.RefClass,
		Variants:   typeResult.Variants,
		Array:      typeResult.IsArray,
	}
	setPropertyFacts(member, propName, propSchema, requiredMap[propName], mt.enumAnalyzer.AnalyzeEnum(propSchema, propName))
	member.Discriminator = discriminator
	return member
}

// setPropertyFacts sets the facts both engines read from the schema alone.
func setPropertyFacts(member *MermaidMember, propName string, propSchema *base.Schema, required bool, enum *EnumInfo) {
	member.BaseName = propName
	member.Presence = PresenceOptional
	if required {
		member.Presence = PresenceRequired
	}
	if enum != nil && len(enum.Values) > 0 {
		member.Enum = enum.Values
	}
	if propSchema == nil {
		return
	}
	member.Nullable = schemaNullable(propSchema)
	member.Format = propSchema.Format
	member.ReadOnly = propSchema.ReadOnly != nil && *propSchema.ReadOnly
	member.WriteOnly = propSchema.WriteOnly != nil && *propSchema.WriteOnly
	member.Deprecated = propSchema.Deprecated != nil && *propSchema.Deprecated
}

// determinePropertyType analyzes a property schema and returns comprehensive type information.
// This is the single source of truth for property type determination, handling $refs, arrays, and polymorphism.
// Each branch sets BaseType and says if it marks the type optional; Type is
// BaseType plus that mark.
func (mt *MermaidTardis) determinePropertyType(
	propSchemaProxy *base.SchemaProxy,
	propSchema *base.Schema,
	propName string,
	requiredMap map[string]bool,
) *PropertyTypeResult {
	result := &PropertyTypeResult{}
	mark := mt.classifyPropertyType(result, propSchemaProxy, propSchema, propName, requiredMap)
	result.Type = result.BaseType
	if mark {
		result.Type += "?"
	}
	return result
}

// classifyPropertyType fills result and says if the type gets a "?" mark.
func (mt *MermaidTardis) classifyPropertyType(
	result *PropertyTypeResult,
	propSchemaProxy *base.SchemaProxy,
	propSchema *base.Schema,
	propName string,
	requiredMap map[string]bool,
) bool {
	optional := !requiredMap[propName]

	// check for direct $ref first
	if propSchemaProxy.IsReference() {
		result.IsRef = true
		result.RefPath = propSchemaProxy.GetReference()
		// sanitize the type name to match the class ID (e.g., Links-Self -> Links_Self)
		result.BaseType = sanitizeID(ExtractSchemaNameFromReference(result.RefPath))
		result.RefClass = result.BaseType
		return optional
	}

	// check for array type
	if propSchema != nil && primaryType(propSchema.Type) == "array" {
		result.IsArray = true
		if propSchema.Items != nil && propSchema.Items.IsA() {
			if itemProxy := propSchema.Items.A; itemProxy != nil && itemProxy.IsReference() {
				// array of referenced type
				result.ItemRefPath = itemProxy.GetReference()
				// sanitize the type name to match the class ID
				itemType := sanitizeID(ExtractSchemaNameFromReference(result.ItemRefPath))
				result.BaseType = fmt.Sprintf("%s[]", itemType)
				result.RefClass = itemType
			} else {
				// array of inline type
				result.BaseType = mt.propertyAnalyzer.BaseTypeString(propSchema)
			}
		} else {
			// array without items definition
			result.BaseType = mt.propertyAnalyzer.BaseTypeString(propSchema)
		}
		// add optionality for arrays
		return optional
	}

	// check for oneOf polymorphism (multiple options)
	if propSchema != nil && propSchema.OneOf != nil && len(propSchema.OneOf) > 1 {
		result.Variants = mt.buildUnionVariants(propSchema.OneOf)
		result.BaseType = unionTypeString(result.Variants)
		return optional
	}

	// check for anyOf polymorphism (multiple options)
	if propSchema != nil && propSchema.AnyOf != nil && len(propSchema.AnyOf) > 1 {
		result.Variants = mt.buildUnionVariants(propSchema.AnyOf)
		result.BaseType = unionTypeString(result.Variants)
		return optional
	}

	// check for single-option oneOf (nullable reference pattern in OAS 3.0)
	// e.g., anyOf: [{$ref: '#/components/schemas/Foo'}] with nullable: true
	if propSchema != nil && propSchema.OneOf != nil && len(propSchema.OneOf) == 1 {
		singleOption := propSchema.OneOf[0]
		if singleOption != nil && singleOption.IsReference() {
			result.IsRef = true
			result.RefPath = singleOption.GetReference()
			result.BaseType = sanitizeID(ExtractSchemaNameFromReference(result.RefPath))
			result.RefClass = result.BaseType
			// single-option oneOf is typically nullable, so always add ?
			return true
		}
	}

	// check for single-option anyOf (nullable reference pattern in OAS 3.0)
	if propSchema != nil && propSchema.AnyOf != nil && len(propSchema.AnyOf) == 1 {
		singleOption := propSchema.AnyOf[0]
		if singleOption != nil && singleOption.IsReference() {
			result.IsRef = true
			result.RefPath = singleOption.GetReference()
			result.BaseType = sanitizeID(ExtractSchemaNameFromReference(result.RefPath))
			result.RefClass = result.BaseType
			// single-option anyOf is typically nullable, so always add ?
			return true
		}
	}

	// check for allOf composition
	if propSchema != nil && len(propSchema.AllOf) > 0 {
		result.IsAllOf = true
		result.BaseType = "allOf"

		// collect reference paths for allOf members
		for _, allOfProxy := range propSchema.AllOf {
			if allOfProxy != nil && allOfProxy.IsReference() {
				result.AllOfRefPaths = append(result.AllOfRefPaths, allOfProxy.GetReference())
			}
		}
		return optional
	}

	// fallback to property analyzer for simple types
	result.BaseType = mt.propertyAnalyzer.BaseTypeString(propSchema)
	return mt.propertyAnalyzer.marksOptional(propSchema, !optional)
}

// createPropertyRelationships creates diagram relationships for a property based on its type.
// This handles polymorphism (oneOf/anyOf), direct $refs, and array item $refs.
func (mt *MermaidTardis) createPropertyRelationships(
	ctx context.Context,
	parentID string,
	propName string,
	propSchemaProxy *base.SchemaProxy,
	propSchema *base.Schema,
	typeResult *PropertyTypeResult,
) {
	// check if property has oneOf/anyOf (property-level polymorphism)
	if propSchema != nil && ((len(propSchema.OneOf) > 1) || (len(propSchema.AnyOf) > 1)) {
		// property-level polymorphism: show direct relationships to ALL variants (no placeholder)
		mt.handlePropertyPolymorphism(ctx, parentID, propName, propSchema)
		return
	}

	// check if property has allOf composition
	if propSchema != nil && len(propSchema.AllOf) > 0 {
		// property-level composition: show relationships to ALL allOf members
		mt.handlePropertyAllOf(ctx, parentID, propName, propSchema)
		return
	}

	// check for direct $ref
	if typeResult.IsRef && typeResult.RefPath != "" {
		// visit the component schema (not the property proxy) to avoid duplicate classes
		mt.visitComponentSchemaByRef(ctx, typeResult.RefPath)

		mt.diagram.AddRelationship(&MermaidRelationship{
			Source: parentID,
			Target: ExtractSchemaNameFromReference(typeResult.RefPath),
			Type:   RelationComposition,
			Label:  propName,
		})
		return
	}

	// check for array with $ref items
	if typeResult.IsArray && typeResult.ItemRefPath != "" {
		// visit the component schema
		mt.visitComponentSchemaByRef(ctx, typeResult.ItemRefPath)

		// use cardinality if config enabled
		cardinality := ""
		if mt.diagram.Config.ShowCardinality {
			cardinality = "0..*"
		}

		mt.diagram.AddRelationship(&MermaidRelationship{
			Source:      parentID,
			Target:      ExtractSchemaNameFromReference(typeResult.ItemRefPath),
			Type:        RelationComposition,
			Label:       propName,
			Cardinality: cardinality,
		})
	}
}

// buildUnionVariants lists the variants of a oneOf/anyOf union, the way the
// UML-style type writes them: "string | file" or "Card | BankAccount".
// Primitives are shown as type names, $refs as schema names.
func (mt *MermaidTardis) buildUnionVariants(variants []*base.SchemaProxy) []MemberVariant {
	out := make([]MemberVariant, 0, len(variants))
	for _, variant := range variants {
		if variant == nil {
			continue
		}
		typeName := mt.getVariantTypeName(variant)
		if typeName == "" {
			continue
		}
		v := MemberVariant{Type: typeName}
		// a $ref or a titled inline schema can be a class; a bare type is not
		if variant.IsReference() || (variant.Schema() != nil && variant.Schema().Title != "") {
			v.RefClass = typeName
		}
		out = append(out, v)
	}
	return out
}

// unionTypeString joins variants with " | ", or gives "any" when there are none.
func unionTypeString(variants []MemberVariant) string {
	if len(variants) == 0 {
		return "any"
	}
	names := make([]string, len(variants))
	for i, v := range variants {
		names[i] = v.Type
	}
	return strings.Join(names, " | ")
}

// getVariantTypeName returns the type name for a polymorphic variant.
// For $refs: returns the schema name (sanitized)
// For inline schemas: returns the type (e.g., "string", "integer") or title if available
func (mt *MermaidTardis) getVariantTypeName(variant *base.SchemaProxy) string {
	if variant == nil {
		return ""
	}

	// check for $ref
	if variant.IsReference() {
		return sanitizeID(ExtractSchemaNameFromReference(variant.GetReference()))
	}

	// inline schema - get the type
	schema := variant.Schema()
	if schema == nil {
		return ""
	}

	// prefer title if available (for titled inline schemas)
	if schema.Title != "" {
		return sanitizeID(schema.Title)
	}

	// use the type
	if len(schema.Type) > 0 {
		return primaryType(schema.Type)
	}

	return "object"
}

// isSimpleScalarVariant checks if a variant is a simple scalar type (string, number, integer, boolean)
// that should NOT have a class created for it in UML.
func (mt *MermaidTardis) isSimpleScalarVariant(variant *base.SchemaProxy) bool {
	if variant == nil {
		return true
	}

	// $refs are never simple scalars - they reference defined schemas
	if variant.IsReference() {
		return false
	}

	// check inline schema
	schema := variant.Schema()
	if schema == nil {
		return true
	}

	// if it has a title, treat as a named type (not a simple scalar)
	if schema.Title != "" {
		return false
	}

	// if it has properties, it's an object
	if schema.Properties != nil && schema.Properties.Len() > 0 {
		return false
	}

	// check for scalar types
	if len(schema.Type) > 0 {
		t := primaryType(schema.Type)
		switch t {
		case "string", "number", "integer", "boolean", "null":
			return true
		}
	}

	return false
}
