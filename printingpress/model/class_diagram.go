// Copyright 2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io
// SPDX-License-Identifier: Apache-2.0

package model

// ClassDiagram is a class diagram as data. It holds what the Mermaid text of
// the same diagram shows, so a renderer can draw it without Mermaid. The
// Mermaid text stays the export format.
type ClassDiagram struct {
	// Classes are in the order the Mermaid text writes them.
	Classes   []ClassDiagramClass    `json:"classes"`
	Relations []ClassDiagramRelation `json:"relations"`
}

// ClassDiagramClass is one class box.
type ClassDiagramClass struct {
	// ID is the class ID the Mermaid text uses. Relations name classes by it.
	ID string `json:"id"`
	// Name is the label Mermaid shows: the display name, or the ID.
	Name string `json:"name"`
	// Kind is class, interface or abstract.
	Kind        string               `json:"kind,omitempty"`
	Annotations []string             `json:"annotations,omitempty"`
	Properties  []ClassDiagramMember `json:"properties,omitempty"`
	// MoreProperties counts the properties left out by the property limit.
	MoreProperties int                  `json:"moreProperties,omitempty"`
	Methods        []ClassDiagramMember `json:"methods,omitempty"`
	Namespace      string               `json:"namespace,omitempty"`
}

// ClassDiagramMember is one property or method row.
//
// For a schema property, Name and Type are the plain name and type, and the
// facts the Mermaid text packs into them are fields of their own: Presence,
// Nullable, Format, Enum and the flags. For any other row, such as
// "... +3 more", Presence is empty and Name and Type are as Mermaid writes
// them.
type ClassDiagramMember struct {
	Name string `json:"name"`
	Type string `json:"type,omitempty"`
	// Visibility is the UML mark: + public, - private, # protected, ~ package.
	Visibility string `json:"visibility,omitempty"`
	Static     bool   `json:"static,omitempty"`
	Abstract   bool   `json:"abstract,omitempty"`
	// Parameters are a method's parameters, as one string.
	Parameters string `json:"parameters,omitempty"`

	// Presence says if the schema requires the property.
	Presence ClassMemberPresence `json:"presence,omitempty"`
	// Nullable is true when the schema allows null.
	Nullable bool `json:"nullable,omitempty"`
	// Format is the schema format, such as date-time.
	Format string `json:"format,omitempty"`
	// Enum holds every enum value, in schema order.
	Enum          []string `json:"enum,omitempty"`
	ReadOnly      bool     `json:"readOnly,omitempty"`
	WriteOnly     bool     `json:"writeOnly,omitempty"`
	Deprecated    bool     `json:"deprecated,omitempty"`
	Discriminator bool     `json:"discriminator,omitempty"`
	// Array is true when the property is an array.
	Array bool `json:"array,omitempty"`
	// Ref is the ID of the class in this diagram that Type names.
	Ref string `json:"ref,omitempty"`
	// Variants are the members of a union type, in the order Type writes them.
	Variants []ClassDiagramTypeRef `json:"variants,omitempty"`
}

// ClassMemberPresence says if a schema requires a property.
type ClassMemberPresence string

const (
	ClassMemberRequired ClassMemberPresence = "required"
	ClassMemberOptional ClassMemberPresence = "optional"
)

// ClassDiagramTypeRef is one member of a union type.
type ClassDiagramTypeRef struct {
	Type string `json:"type"`
	// Ref is the ID of the class in this diagram the variant names.
	Ref string `json:"ref,omitempty"`
}

// ClassDiagramRelation is one line between two classes.
type ClassDiagramRelation struct {
	Source      string            `json:"source"`
	Target      string            `json:"target"`
	Kind        ClassRelationKind `json:"kind"`
	Label       string            `json:"label,omitempty"`
	Cardinality string            `json:"cardinality,omitempty"`
}

// ClassRelationKind names a UML relation. The marker sits where the Mermaid
// arrow puts it: at the source for inheritance, composition and aggregation,
// at the target for the others.
type ClassRelationKind string

const (
	ClassRelationInheritance ClassRelationKind = "inheritance"
	ClassRelationRealization ClassRelationKind = "realization"
	ClassRelationComposition ClassRelationKind = "composition"
	ClassRelationAggregation ClassRelationKind = "aggregation"
	ClassRelationAssociation ClassRelationKind = "association"
	ClassRelationDependency  ClassRelationKind = "dependency"
	ClassRelationNegation    ClassRelationKind = "negation"
)
