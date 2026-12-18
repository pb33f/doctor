// Copyright 2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io

package renderer

import (
	"strings"
	"testing"

	v3 "github.com/pb33f/doctor/model/high/v3"
	wcModel "github.com/pb33f/libopenapi/what-changed/model"
	"github.com/pb33f/testify/assert"
	"github.com/pb33f/testify/require"
)

func TestBuildSemanticRenderModel_GroupsCollectionPropertyChanges(t *testing.T) {
	root := &v3.Node{Id: "root", Label: "Document", Type: "document"}
	schema := &v3.Node{
		Id:       "$.components.schemas['Pet']",
		ParentId: "root",
		Label:    "Pet",
		Type:     "schema",
	}

	added := &wcModel.Change{
		Path:       "$.components.schemas['Pet']",
		Property:   "properties",
		ChangeType: wcModel.ObjectAdded,
		New:        "jazz",
	}
	removed := &wcModel.Change{
		Path:       "$.components.schemas['Pet']",
		Property:   "properties",
		ChangeType: wcModel.ObjectRemoved,
		Original:   "name",
	}

	schema.AppendChange(&mockChanged{changes: []*wcModel.Change{added, removed}})
	root.Children = []*v3.Node{schema}

	model := buildSemanticRenderModel(root, []*wcModel.Change{added, removed})
	require.NotNil(t, model)

	leaf := model.leavesByKey["$.components.schemas['Pet']:properties"]
	require.NotNil(t, leaf)
	assert.Equal(t, "properties", leaf.label)
	assert.Equal(t, "properties: name -> jazz", leaf.text)
	assert.Equal(t, wcModel.Modified, leaf.changeType)
}

func TestBuildSemanticRenderModel_GroupsBreakingStatusAcrossSortedChanges(t *testing.T) {
	root := &v3.Node{Id: "root", Label: "Document", Type: "document"}
	schema := &v3.Node{
		Id:       "$.components.schemas['Pet']",
		ParentId: "root",
		Label:    "Pet",
		Type:     "schema",
	}

	added := &wcModel.Change{
		Path:       "$.components.schemas['Pet']",
		Property:   "required",
		ChangeType: wcModel.PropertyAdded,
		New:        "age",
		Breaking:   false,
	}
	removed := &wcModel.Change{
		Path:       "$.components.schemas['Pet']",
		Property:   "required",
		ChangeType: wcModel.PropertyRemoved,
		Original:   "name",
		Breaking:   true,
	}

	schema.AppendChange(&mockChanged{changes: []*wcModel.Change{added, removed}})
	root.Children = []*v3.Node{schema}

	model := buildSemanticRenderModel(root, []*wcModel.Change{removed, added})
	require.NotNil(t, model)

	leaf := model.leavesByKey["$.components.schemas['Pet']:required"]
	require.NotNil(t, leaf)
	require.False(t, leaf.change.Breaking, "sorted representative should be the non-breaking change")
	require.True(t, leaf.breaking)
	assert.Equal(t, semanticNodeStats{total: 2, breaking: 1}, model.statsByNode[schema])
	assert.Equal(t, semanticNodeStats{total: 2, breaking: 1}, model.statsByNode[root])

	tree := NewSemanticTreeRenderer(root, []*wcModel.Change{removed, added}, &TreeConfig{
		UseEmojis:       false,
		ShowLineNumbers: false,
		ShowStatistics:  true,
	})
	output := tree.Render()
	assert.Contains(t, output, "{X}")

	highlights := tree.Highlights(10)
	require.NotEmpty(t, highlights)
	assert.Contains(t, strings.Join(highlights, "\n"), "required")
}

func TestSemanticTreeRenderer_GroupsComponentSchemaAdditionsDeterministically(t *testing.T) {
	zeta := &wcModel.Change{
		Path:       "$.components",
		Property:   "schemas",
		ChangeType: wcModel.ObjectAdded,
		New:        "ZetaSchema",
		Type:       "components",
	}
	alpha := &wcModel.Change{
		Path:       "$.components",
		Property:   "schemas",
		ChangeType: wcModel.ObjectAdded,
		New:        "AlphaSchema",
		Type:       "components",
	}
	middle := &wcModel.Change{
		Path:       "$.components",
		Property:   "schemas",
		ChangeType: wcModel.ObjectAdded,
		New:        "MiddleSchema",
		Type:       "components",
	}

	render := func(changes []*wcModel.Change) string {
		root := &v3.Node{Id: "root", Label: "Document", Type: "document"}
		components := &v3.Node{
			Id:       "$.components",
			ParentId: "root",
			Label:    "Components",
			Type:     "components",
		}
		components.AppendChange(&mockChanged{changes: changes})
		root.Children = []*v3.Node{components}

		tree := NewSemanticTreeRenderer(root, changes, &TreeConfig{
			UseEmojis:       false,
			ShowLineNumbers: false,
			ShowStatistics:  true,
		})
		return tree.Render()
	}

	first := render([]*wcModel.Change{zeta, alpha, middle})
	second := render([]*wcModel.Change{middle, zeta, alpha})

	require.Equal(t, first, second)
	assert.Contains(t, first, "[+] schemas: [AlphaSchema, MiddleSchema, ZetaSchema]")
	assert.False(t, strings.Contains(first, "schemas/"), "schemas is a document collection, not a security scope")
}

func TestIsSecurityScopeChange_UsesPositiveSecurityContext(t *testing.T) {
	scopeAdded := &wcModel.Change{
		Path:       "$.components.securitySchemes['oauth'].flows.implicit.scopes",
		Property:   "scopes",
		ChangeType: wcModel.ObjectAdded,
		NewObject:  "read:users",
		New:        "Read users",
	}
	require.True(t, isSecurityScopeChange(scopeAdded))
	assert.Equal(t, "scopes/read:users (Read users)", formatSecurityScopeTitle(scopeAdded))

	requirementScopeAdded := &wcModel.Change{
		Path:       "$.paths['/burgers'].get.security[0]['oauth']",
		Property:   "oauth",
		ChangeType: wcModel.ObjectAdded,
		New:        "admin",
	}
	require.True(t, isSecurityScopeChange(requirementScopeAdded))
	assert.Equal(t, "oauth/admin", formatSecurityScopeTitle(requirementScopeAdded))

	assert.False(t, isSecurityScopeChange(&wcModel.Change{
		Path:       "$.components.schemas['Pet']",
		Property:   "scopes",
		ChangeType: wcModel.ObjectAdded,
		NewObject:  "public",
		New:        "Public",
	}))

	for _, property := range []string{"schema", "schemas", "allOf", "anyOf", "oneOf", "items", "additionalProperties"} {
		t.Run(property, func(t *testing.T) {
			change := &wcModel.Change{
				Path:       "$.components.schemas['Pet']",
				Property:   property,
				ChangeType: wcModel.ObjectAdded,
				New:        "Pet",
			}
			assert.False(t, isSecurityScopeChange(change))
		})
	}
}

func TestSemanticEnumChangesRetainTypesAndLocations(t *testing.T) {
	root := &v3.Node{Id: "root", Label: "Document", Type: "document"}
	s := &v3.Node{Id: "$.components.schemas['State']", ParentId: root.Id, Label: "State", Type: "schema"}
	root.Children = []*v3.Node{s}
	old := &wcModel.Change{Path: s.Id, Property: "enum", ChangeType: wcModel.PropertyRemoved, Original: "true", OriginalEncoded: `"true"`, Breaking: true, Context: &wcModel.ChangeContext{OriginalLine: new(8), OriginalColumn: new(9)}}
	add := &wcModel.Change{Path: s.Id, Property: "enum", ChangeType: wcModel.PropertyAdded, New: "true", NewEncoded: "true", Context: &wcModel.ChangeContext{NewLine: new(10), NewColumn: new(5)}}
	rows := []*wcModel.Change{old, add}
	s.AppendChange(&mockChanged{changes: rows})
	m := buildSemanticRenderModel(root, rows)
	require.Len(t, m.leavesByKey, 2)
	before, after := m.leavesByKey[semanticChangeKey(old)], m.leavesByKey[semanticChangeKey(add)]
	require.Equal(t, `enum: "true"`, before.text)
	require.Equal(t, "enum: true", after.text)
	require.Equal(t, []int{8, 9, 10, 5}, []int{before.line, before.column, after.line, after.column})
	require.True(t, before.breaking)
	require.False(t, after.breaking)
}

func TestSemanticTreeRendererIncludesRootChanges(t *testing.T) {
	root := &v3.Node{Id: "root", Label: "Document", Type: "document"}
	version := &wcModel.Change{
		Path: "$", Property: "openapi", ChangeType: wcModel.Modified, Breaking: true,
		Original: "3.0.3", New: "3.1.0",
		Context: &wcModel.ChangeContext{NewLine: new(2), NewColumn: new(14)},
	}
	rows := []*wcModel.Change{version}
	root.AppendChange(&mockChanged{changes: rows})
	output := NewSemanticTreeRenderer(root, rows, &TreeConfig{ShowLineNumbers: true}).Render()
	require.Contains(t, output, "openapi: 3.0.3 -> 3.1.0 (2:14)")
	require.NotContains(t, output, "Document")

	info := &v3.Node{Id: "$.info", ParentId: root.Id, Label: "Info", Type: "info"}
	title := &wcModel.Change{Path: info.Id, Property: "title", ChangeType: wcModel.Modified, Original: "Booking", New: "Rail"}
	info.AppendChange(&mockChanged{changes: []*wcModel.Change{title}})
	root.Children = []*v3.Node{info}
	output = NewSemanticTreeRenderer(root, append(rows, title), &TreeConfig{}).Render()
	require.Equal(t, 1, strings.Count(output, "openapi:"))
	require.Contains(t, output, "title: Booking -> Rail")
	require.NotContains(t, output, "(2:14)")
}

func TestCompositionBranchCounts(t *testing.T) {
	line, first, second := 1, 40, 80
	change := &wcModel.Change{Path: "$.components.schemas['Choice']", Property: "anyOf", ChangeType: wcModel.ObjectRemoved, Breaking: true, Context: &wcModel.ChangeContext{OriginalLine: &line, OriginalColumn: &first}}
	other, repeat := *change, *change
	other.Context = &wcModel.ChangeContext{OriginalLine: &line, OriginalColumn: &second}
	changes := []*wcModel.Change{change, &other, &repeat}
	require.Len(t, DeduplicateChanges(changes), 2)
	root := &v3.Node{Id: "root", Label: "Document", Type: "document"}
	root.AppendChange(&mockChanged{changes: changes})
	tree := buildSemanticRenderModel(root, changes)
	require.Len(t, tree.leavesByKey, 2)
	require.Equal(t, 2, tree.statsByNode[root].total)
	require.Equal(t, 2, tree.statsByNode[root].breaking)
}

func TestGroupedStatisticsCountEdits(t *testing.T) {
	root := &v3.Node{Id: "root", Label: "Document", Type: "document"}
	changes := []*wcModel.Change{
		{Path: "$.components", Property: "schemas", ChangeType: wcModel.ObjectAdded, New: "A"},
		{Path: "$.components", Property: "schemas", ChangeType: wcModel.ObjectRemoved, Original: "B", Breaking: true},
	}
	root.AppendChange(&mockChanged{changes: changes})
	tree := buildSemanticRenderModel(root, changes)
	require.Len(t, tree.leavesByKey, 1)
	require.Equal(t, 2, tree.statsByNode[root].total)
	require.Equal(t, 1, tree.statsByNode[root].breaking)
}

func TestExternalLeavesIdentifySourcesAtEqualPositions(t *testing.T) {
	root := &v3.Node{Id: "$", Label: "Document", Type: "document"}
	one := &wcModel.Change{Path: "$", SchemaResource: "first.yaml", Breaking: true, Property: "maximum", ChangeType: wcModel.Modified, Original: "10", New: "9", Context: &wcModel.ChangeContext{NewLine: new(5), NewColumn: new(10)}}
	two := *one
	two.SchemaResource = "other.yaml"
	rows := []*wcModel.Change{one, &two}
	root.AppendChange(&mockChanged{changes: rows})
	for _, lines := range []bool{true, false} {
		renderer := NewSemanticTreeRenderer(root, rows, &TreeConfig{ShowLineNumbers: lines})
		view := renderer.Render()
		highlights := strings.Join(renderer.Highlights(8), " ")
		require.Contains(t, highlights, "first.yaml")
		require.Contains(t, highlights, "other.yaml")
		require.Contains(t, view, "first.yaml")
		require.Contains(t, view, "other.yaml")
		require.Equal(t, 2, strings.Count(view, "maximum"))
	}
}
