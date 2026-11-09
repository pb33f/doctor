// Copyright 2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io
// SPDX-License-Identifier: Apache-2.0

package printingpress

import (
	"encoding/json"

	"github.com/pb33f/doctor/diagramatron"
	ppmodel "github.com/pb33f/doctor/printingpress/model"
)

// classRelationKind names a Mermaid arrow as a UML relation. An arrow it does
// not know reads as an association, the plainest line.
func classRelationKind(t diagramatron.RelationType) ppmodel.ClassRelationKind {
	switch t {
	case diagramatron.RelationInheritance:
		return ppmodel.ClassRelationInheritance
	case diagramatron.RelationRealization:
		return ppmodel.ClassRelationRealization
	case diagramatron.RelationComposition:
		return ppmodel.ClassRelationComposition
	case diagramatron.RelationAggregation:
		return ppmodel.ClassRelationAggregation
	case diagramatron.RelationDependency:
		return ppmodel.ClassRelationDependency
	case diagramatron.RelationNegation:
		return ppmodel.ClassRelationNegation
	default:
		return ppmodel.ClassRelationAssociation
	}
}

// renderClassDiagram gives a diagram twice: as Mermaid text, and as data for
// the card renderer. Both hold the same classes, members and relations.
func renderClassDiagram(diagram *diagramatron.MermaidDiagram) (string, *ppmodel.ClassDiagram) {
	return diagram.Render(), classDiagramData(diagram)
}

// classDiagramDataClass is the class of the script that carries the diagram
// as data, beside the pp-mermaid-data script that carries its text.
const classDiagramDataClass = "pp-class-data"

// classDiagramJSON writes the diagram as JSON for a data script, or "" when
// there is none. The encoder escapes <, > and &, so the JSON is safe inside a
// script element.
func classDiagramJSON(diagram *ppmodel.ClassDiagram) string {
	if diagram == nil {
		return ""
	}
	data, err := json.Marshal(diagram)
	if err != nil {
		return ""
	}
	return string(data)
}

// classDiagramData follows the rules Render follows: the property limit, no
// private members unless asked for, and methods only when asked for.
func classDiagramData(diagram *diagramatron.MermaidDiagram) *ppmodel.ClassDiagram {
	cfg := diagram.Config
	if cfg == nil {
		cfg = diagramatron.DefaultMermaidConfig()
	}
	out := &ppmodel.ClassDiagram{
		Classes:   []ppmodel.ClassDiagramClass{},
		Relations: []ppmodel.ClassDiagramRelation{},
	}
	for _, class := range diagram.OrderedClasses() {
		out.Classes = append(out.Classes, classDiagramClass(diagram, class, cfg))
	}
	for _, rel := range diagram.Relationships {
		out.Relations = append(out.Relations, ppmodel.ClassDiagramRelation{
			Source:      rel.SourceID(),
			Target:      rel.TargetID(),
			Kind:        classRelationKind(rel.Type),
			Label:       rel.Label,
			Cardinality: rel.Cardinality,
		})
	}
	return out
}

func classDiagramClass(diagram *diagramatron.MermaidDiagram, class *diagramatron.MermaidClass, cfg *diagramatron.MermaidConfig) ppmodel.ClassDiagramClass {
	name := class.DisplayName
	if name == "" {
		name = class.ID
	}
	out := ppmodel.ClassDiagramClass{
		ID:          class.ID,
		Name:        name,
		Kind:        class.Type,
		Annotations: class.Annotations,
		Namespace:   class.Namespace,
	}
	props := class.Properties
	if cfg.MaxProperties > 0 && len(props) > cfg.MaxProperties {
		out.MoreProperties = len(props) - cfg.MaxProperties
		props = props[:cfg.MaxProperties]
	}
	out.Properties = classDiagramMembers(diagram, props, cfg.IncludePrivate)
	if cfg.IncludeOperations {
		out.Methods = classDiagramMembers(diagram, class.Methods, cfg.IncludePrivate)
	}
	return out
}

func classDiagramMembers(diagram *diagramatron.MermaidDiagram, members []*diagramatron.MermaidMember, includePrivate bool) []ppmodel.ClassDiagramMember {
	var out []ppmodel.ClassDiagramMember
	for _, m := range members {
		if m == nil || (!includePrivate && m.Visibility == "-") {
			continue
		}
		out = append(out, classDiagramMember(diagram, m))
	}
	return out
}

// classDiagramMember gives a schema property its plain name and type, with
// the facts as fields. Any other row keeps the strings Mermaid writes. A ref
// counts only when its class is in the diagram, so a renderer can link it.
func classDiagramMember(diagram *diagramatron.MermaidDiagram, m *diagramatron.MermaidMember) ppmodel.ClassDiagramMember {
	out := ppmodel.ClassDiagramMember{
		Name:       m.Name,
		Type:       m.Type,
		Visibility: m.Visibility,
		Static:     m.Static,
		Abstract:   m.Abstract,
		Parameters: m.Parameters,
	}
	if m.Presence == "" {
		return out
	}
	out.Name = m.BaseName
	out.Type = m.BaseType
	out.Presence = ppmodel.ClassMemberPresence(m.Presence)
	out.Nullable = m.Nullable
	out.Format = m.Format
	out.Enum = m.Enum
	out.ReadOnly = m.ReadOnly
	out.WriteOnly = m.WriteOnly
	out.Deprecated = m.Deprecated
	out.Discriminator = m.Discriminator
	out.Array = m.Array
	out.Ref = diagramClassRef(diagram, m.RefClass)
	for _, v := range m.Variants {
		out.Variants = append(out.Variants, ppmodel.ClassDiagramTypeRef{Type: v.Type, Ref: diagramClassRef(diagram, v.RefClass)})
	}
	return out
}

// diagramClassRef keeps a class ID only when the diagram draws that class.
func diagramClassRef(diagram *diagramatron.MermaidDiagram, id string) string {
	if id == "" || !diagram.HasClass(id) {
		return ""
	}
	return id
}
