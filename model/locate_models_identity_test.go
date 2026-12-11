// Copyright 2026 Princess B33f Heavy Industries / Dave Shanley
// SPDX-License-Identifier: Apache-2.0

package model

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"

	drV3 "github.com/pb33f/doctor/model/high/v3"
	"github.com/pb33f/go-yaml"
	"github.com/pb33f/libopenapi"
	"github.com/pb33f/libopenapi/datamodel"
	"github.com/pb33f/testify/assert"
	"github.com/pb33f/testify/require"
)

// Two operation files hold byte-identical inline request bodies, so every node of one body has an equal node at the
// same line and column in the other file. A lookup by a property's own nodes must return that property's model, and
// never the twin from the other file. The Rolodex lists external files in load order, which changes between runs, so
// the walk is repeated.
func TestLocateModelsByKeyAndValue_IdenticalFilesStaySeparate(t *testing.T) {
	dir := t.TempDir()
	operation := func(id string) string {
		return "operationId: " + id + "\nrequestBody:\n  content:\n    application/json:\n      schema:\n" +
			"        properties:\n          rules:\n            type: array\n            items:\n" +
			"              type: object\nresponses:\n  '204':\n    description: ok\n"
	}
	require.NoError(t, os.WriteFile(filepath.Join(dir, "add.yaml"), []byte(operation("addRules")), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "remove.yaml"), []byte(operation("removeRules")), 0o644))
	spec := []byte("openapi: 3.0.3\ninfo:\n  title: twins\n  version: 1.0.0\npaths:\n  /rules:\n    post:\n" +
		"      $ref: add.yaml\n    delete:\n      $ref: remove.yaml\n")

	for i := 0; i < 20; i++ {
		document, err := libopenapi.NewDocumentWithConfiguration(spec, &datamodel.DocumentConfiguration{
			BasePath:            dir,
			AllowFileReferences: true,
		})
		require.NoError(t, err)
		v3Doc, err := document.BuildV3Model()
		require.NoError(t, err)
		walker := NewDrDocumentWithConfig(v3Doc, &DrConfig{UseSchemaCache: true, DeterministicPaths: true})
		require.NotNil(t, walker)

		require.Len(t, walker.MediaTypes, 2)
		for _, mediaType := range walker.MediaTypes {
			property := mediaType.SchemaProxy.Schema.Properties.GetOrZero("rules").Schema
			require.NotNil(t, property)
			want := mediaType.GenerateJSONPath() + ".schema.properties['rules']"

			// the property's own key and value
			models, err := walker.LocateModelsByKeyAndValue(property.KeyNode, property.ValueNode)
			require.NoError(t, err)
			if assert.Len(t, models, 1, "iteration %d", i) {
				assert.Equal(t, want, models[0].GenerateJSONPath(), "iteration %d", i)
			}

			// a field held by the property's mapping, by key and value, and by key alone
			lowType := property.Value.GoLow().Type
			for _, value := range []*yaml.Node{lowType.ValueNode, lowType.KeyNode} {
				models, err = walker.LocateModelsByKeyAndValue(lowType.KeyNode, value)
				require.NoError(t, err)
				if assert.Len(t, models, 1, "iteration %d", i) {
					assert.Equal(t, want, models[0].GenerateJSONPath(), "iteration %d", i)
				}
			}
		}
	}
}

// Members of an allOf list carry the list's key and value nodes as their own. A lookup by those nodes must return
// the schema that holds the list, at every place the schema is used, and never a member.
func TestLocateModelsByKeyAndValue_ListOwnerNotMember(t *testing.T) {
	spec := []byte(`openapi: 3.1.0
paths:
  /a:
    get:
      responses:
        '200':
          description: OK
          content:
            application/json:
              schema:
                $ref: '#/components/schemas/Combined'
components:
  schemas:
    Combined:
      allOf:
        - type: object
        - type: object
`)
	document, err := libopenapi.NewDocument(spec)
	require.NoError(t, err)
	v3Doc, err := document.BuildV3Model()
	require.NoError(t, err)
	for _, config := range []*DrConfig{{}, {UseSchemaCache: true, DeterministicPaths: true}} {
		walker := NewDrDocumentWithConfig(v3Doc, config)
		combined := walker.V3Document.Components.Schemas.GetOrZero("Combined").Schema
		require.NotNil(t, combined)
		allOf := combined.Value.GoLow().AllOf
		models, err := walker.LocateModelsByKeyAndValue(allOf.KeyNode, allOf.ValueNode)
		require.NoError(t, err)
		require.NotEmpty(t, models)
		for _, located := range models {
			assert.NotContains(t, located.GenerateJSONPath(), "allOf", "config %+v", *config)
			assert.Same(t, combined.Value.GoLow().RootNode, lowRootNode(located), "config %+v", *config)
		}
	}
}

// valueOnly has a value that is not a high-level model.
type valueOnly struct{ value any }

func (v valueOnly) GetValue() any { return v.value }

// lowOnly goes low to something that has no root node.
type lowOnly struct{}

func (lowOnly) GoLowUntyped() any { return 42 }

func TestLowRootNode_ObjectsWithoutARoot(t *testing.T) {
	assert.Nil(t, lowRootNode("not a model"))
	assert.Nil(t, lowRootNode(valueOnly{value: "not high level"}))
	assert.Nil(t, lowRootNode(valueOnly{value: lowOnly{}}))
}

func TestOwnershipHelpers_RejectMissingAndNonMappingNodes(t *testing.T) {
	key := &yaml.Node{Kind: yaml.ScalarNode, Value: "type"}
	value := &yaml.Node{Kind: yaml.ScalarNode, Value: "object"}
	mapping := &yaml.Node{Kind: yaml.MappingNode, Content: []*yaml.Node{key, value}}

	assert.False(t, mappingHasPair(nil, key, value))
	assert.False(t, mappingHasPair(value, key, value), "a scalar holds no pairs")
	assert.True(t, mappingHasPair(mapping, key, value))
	assert.True(t, mappingHasPair(mapping, key, key), "a key passed as its own value")
	assert.False(t, mappingHasPair(mapping, key, &yaml.Node{}))
	assert.False(t, mappingHasPair(mapping, &yaml.Node{}, value))
}

func TestIsListMember_UsesTheOwnOrParentListIndex(t *testing.T) {
	member := &yaml.Node{Kind: yaml.MappingNode}
	list := &yaml.Node{Kind: yaml.SequenceNode, Content: []*yaml.Node{member, {Kind: yaml.AliasNode, Alias: member}}}
	one, five, negative := 1, 5, -1

	assert.False(t, isListMember(&drV3.Foundation{Index: &one}, nil))
	assert.False(t, isListMember(&drV3.Foundation{Index: &one}, member), "a mapping is not a list")
	assert.False(t, isListMember(&drV3.Foundation{}, list), "no index anywhere")
	assert.True(t, isListMember(&drV3.Foundation{Index: &one}, list))
	assert.True(t, isListMember(&drV3.Foundation{Parent: &drV3.Foundation{Index: &one}}, list), "the parent proxy's index")
	assert.False(t, isListMember(&drV3.Foundation{Parent: &drV3.Foundation{}}, list))
	assert.False(t, isListMember(&drV3.Foundation{Index: &five}, list), "past the end of the list")
	assert.False(t, isListMember(&drV3.Foundation{Index: &negative}, list))
}

// Objects on a line that are not models are skipped.
func TestModelsOwningNodes_SkipsNonModels(t *testing.T) {
	spec, err := os.ReadFile("../test_specs/burgershop.openapi.yaml")
	require.NoError(t, err)
	document, err := libopenapi.NewDocument(spec)
	require.NoError(t, err)
	v3Doc, err := document.BuildV3Model()
	require.NoError(t, err)
	walker := NewDrDocumentWithConfig(v3Doc, &DrConfig{UseSchemaCache: true, DeterministicPaths: true})
	require.NotEmpty(t, walker.Schemas)

	schema := walker.Schemas[0]
	line := schema.GetKeyNode().Line
	walker.lineObjects[line] = append([]any{"not a model"}, walker.lineObjects[line]...)
	models := walker.modelsOwningNodes(schema.GetKeyNode(), schema.GetValueNode())
	require.NotEmpty(t, models)
	for _, model := range models {
		assert.Same(t, schema.GetKeyNode(), model.GetKeyNode())
	}
}

// allOf members that are YAML aliases hold the anchor target as their low root, while the list holds alias nodes.
// With the anchor and the list on one line, a lookup by the list's nodes must still return only the list's owner.
func TestLocateModelsByKeyAndValue_AliasedListMembers(t *testing.T) {
	spec := []byte(`openapi: 3.1.0
info:
  title: aliases
  version: 1.0.0
components:
  schemas: {Shared: &s {type: string}, Combined: {allOf: [*s, *s]}, Referenced: {allOf: [{$ref: '#/components/schemas/Shared'}, {type: object}]}}
`)
	document, err := libopenapi.NewDocument(spec)
	require.NoError(t, err)
	v3Doc, err := document.BuildV3Model()
	require.NoError(t, err)
	for _, config := range []*DrConfig{{}, {UseSchemaCache: true, DeterministicPaths: true}} {
		walker := NewDrDocumentWithConfig(v3Doc, config)
		for _, name := range []string{"Combined", "Referenced"} {
			owner := walker.V3Document.Components.Schemas.GetOrZero(name).Schema
			require.NotNil(t, owner)
			allOf := owner.Value.GoLow().AllOf
			models, err := walker.LocateModelsByKeyAndValue(allOf.KeyNode, allOf.ValueNode)
			require.NoError(t, err)
			require.NotEmpty(t, models, "%s config %+v", name, *config)
			for _, located := range models {
				assert.NotContains(t, located.GenerateJSONPath(), "allOf", "%s config %+v", name, *config)
				assert.Same(t, owner.Value.GoLow().RootNode, lowRootNode(located), "%s config %+v", name, *config)
			}
		}
	}
}

// A property whose key and value sit on different lines, in one of many external files with the same layout, so
// both line buckets hold a candidate from every file.
func BenchmarkLocateModelsByKeyAndValue_TwoLines(b *testing.B) {
	dir := b.TempDir()
	operation := "requestBody:\n  content:\n    application/json:\n      schema:\n        properties:\n" +
		"          rules:\n            type: array\nresponses:\n  '204':\n    description: ok\n"
	spec := "openapi: 3.0.3\ninfo:\n  title: many\n  version: 1.0.0\npaths:\n"
	for i := 0; i < 128; i++ {
		name := "op" + strconv.Itoa(i) + ".yaml"
		require.NoError(b, os.WriteFile(filepath.Join(dir, name), []byte(operation), 0o644))
		spec += "  /r" + strconv.Itoa(i) + ":\n    post:\n      $ref: " + name + "\n"
	}
	document, err := libopenapi.NewDocumentWithConfiguration([]byte(spec), &datamodel.DocumentConfiguration{
		BasePath:            dir,
		AllowFileReferences: true,
	})
	require.NoError(b, err)
	v3Doc, err := document.BuildV3Model()
	require.NoError(b, err)
	walker := NewDrDocumentWithConfig(v3Doc, &DrConfig{UseSchemaCache: true, DeterministicPaths: true})
	property := walker.MediaTypes[0].SchemaProxy.Schema.Properties.GetOrZero("rules").Schema
	require.NotNil(b, property)
	require.NotEqual(b, property.KeyNode.Line, property.ValueNode.Line)

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		models, _ := walker.LocateModelsByKeyAndValue(property.KeyNode, property.ValueNode)
		if len(models) != 1 {
			b.Fatalf("want one model, got %d", len(models))
		}
	}
}
