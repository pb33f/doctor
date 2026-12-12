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

func TestLocateModelsByKeyAndValue_CachedItemsKeepEveryOccurrence(t *testing.T) {
	data, err := os.ReadFile("../test_specs/train-travel.yaml")
	require.NoError(t, err)
	document, err := libopenapi.NewDocument(data)
	require.NoError(t, err)
	v3Doc, err := document.BuildV3Model()
	require.NoError(t, err)
	paths := func(w *DrDocument) []string {
		t.Helper()
		wrapper := w.V3Document.Components.Schemas.GetOrZero("Wrapper-Collection").Schema
		items := wrapper.PropertiesForRead().GetOrZero("data").Schema.Value.GoLow().Items
		models, err := w.LocateModelsByKeyAndValue(items.KeyNode, items.ValueNode)
		require.NoError(t, err)
		var paths []string
		for _, model := range models {
			assert.Same(t, items.KeyNode, model.GetKeyNode())
			assert.Same(t, items.ValueNode, model.GetValueNode())
			paths = append(paths, model.GenerateJSONPath())
		}
		return paths
	}
	// The definition and the JSON and XML response schemas for each of three routes.
	want := paths(NewDrDocumentWithConfig(v3Doc, &DrConfig{SyncWalk: true}))
	require.Len(t, want, 7)
	assert.ElementsMatch(t, want, paths(NewDrDocument(v3Doc)))
	canonical := paths(NewDrDocumentWithConfig(v3Doc, &DrConfig{UseSchemaCache: true, DeterministicPaths: true}))
	assert.Equal(t, []string{"$.components.schemas['Wrapper-Collection'].properties['data'].items"}, canonical)
}

func TestLocateModelsByKeyAndValue_CachedSchemaFields(t *testing.T) {
	document, err := libopenapi.NewDocument([]byte(`openapi: 3.1.0
info: {title: Validation, version: 1.0.0}
components:
  schemas:
    Shared: {type: string}
    Envelope:
      properties:
        payload:
          items: {$ref: '#/components/schemas/Shared'}
          contains: {type: string}
          not: {type: boolean}
          if: {type: object}
          then: {type: object}
          else: {type: array}
          propertyNames: {type: string}
          additionalProperties: {type: integer}
          unevaluatedItems: {type: number}
          unevaluatedProperties: {type: string}
    Copy:
      $ref: '#/components/schemas/Envelope'
`))
	require.NoError(t, err)
	doc, err := document.BuildV3Model()
	require.NoError(t, err)
	w := NewDrDocumentWithConfig(doc, &DrConfig{UseSchemaCache: true, SyncWalk: true})
	schema := w.V3Document.Components.Schemas.GetOrZero("Envelope").Schema
	fields := schema.PropertiesForRead().GetOrZero("payload").Schema.Value.GoLow().RootNode.Content
	for i := 0; i < len(fields); i += 2 {
		key, value := fields[i], fields[i+1]
		t.Run(key.Value, func(t *testing.T) {
			models, err := w.LocateModelsByKeyAndValue(key, value)
			require.NoError(t, err)
			var paths []string
			for _, model := range models {
				require.Same(t, key, model.GetKeyNode())
				require.Same(t, value, model.GetValueNode())
				paths = append(paths, model.GenerateJSONPath())
			}
			assert.ElementsMatch(t, []string{
				"$.components.schemas['Envelope'].properties['payload']." + key.Value,
				"$.components.schemas['Copy'].properties['payload']." + key.Value,
			}, paths)
		})
	}
}

func TestLocateModelsByKeyAndValue_NestedAliasedItems(t *testing.T) {
	document, err := libopenapi.NewDocument([]byte(`openapi: 3.1.0
info: {title: Lists, version: 1.0.0}
components:
  schemas:
    Name: &name {type: string}
    List:
      properties:
        payload:
          properties:
            detail:
              properties:
                names:
                  items: *name
    Copy: {$ref: '#/components/schemas/List'}
    Copy2: {$ref: '#/components/schemas/List'}
`))
	require.NoError(t, err)
	doc, err := document.BuildV3Model()
	require.NoError(t, err)
	for _, cached := range []bool{false, true} {
		w := NewDrDocumentWithConfig(doc, &DrConfig{UseSchemaCache: cached, SyncWalk: true})
		s := w.V3Document.Components.Schemas.GetOrZero("List").Schema
		for _, field := range []string{"payload", "detail", "names"} {
			s = s.PropertiesForRead().GetOrZero(field).Schema
		}
		items := s.Value.GoLow().Items
		owners, err := w.LocateModelsByKeyAndValue(items.KeyNode, items.ValueNode)
		require.NoError(t, err)
		require.Len(t, owners, 3, "cache %v", cached)
		for _, owner := range owners {
			require.Same(t, items.KeyNode, owner.GetKeyNode())
			require.Same(t, items.ValueNode, owner.GetValueNode())
		}
	}
}

func TestLocateModelsByKeyAndValue_MixedCachedPaths(t *testing.T) {
	for _, step := range []string{"items", "additionalProperties", "not", "oneOf", "allOf", "anyOf", "prefixItems", "patternProperties", "dependentSchemas"} {
		t.Run(step, func(t *testing.T) {
			field := "{items: {type: string}}"
			switch step {
			case "oneOf", "allOf", "anyOf", "prefixItems":
				field = "[{type: number}, " + field + "]"
			case "patternProperties", "dependentSchemas":
				field = "{x: " + field + "}"
			}
			doc, err := libopenapi.NewDocument([]byte(`openapi: 3.1.0
info: {title: Nested lists, version: 1.0.0}
components:
  schemas:
    Envelope:
      properties:
        payload:
          properties:
            container:
              ` + step + ": " + field + `
    Copy: {$ref: '#/components/schemas/Envelope'}
    Copy2: {$ref: '#/components/schemas/Envelope'}
`))
			require.NoError(t, err)
			v3Doc, err := doc.BuildV3Model()
			require.NoError(t, err)
			var want []string
			for _, cached := range []bool{false, true} {
				w := NewDrDocumentWithConfig(v3Doc, &DrConfig{UseSchemaCache: cached, SyncWalk: true})
				// Select the innermost items definition, including when its parent is also items.
				var key, value *yaml.Node
				for _, s := range w.Schemas {
					if items := s.Value.GoLow().Items; items.ValueNode != nil && (key == nil || items.KeyNode.Column > key.Column) {
						key, value = items.KeyNode, items.ValueNode
					}
				}
				require.NotNil(t, key)
				owners, err := w.LocateModelsByKeyAndValue(key, value)
				require.NoError(t, err)
				var paths []string
				for _, owner := range owners {
					paths = append(paths, owner.GenerateJSONPath())
				}
				if !cached {
					require.Len(t, paths, 3)
					want = paths
				} else {
					require.ElementsMatch(t, want, paths)
				}
			}
		})
	}
}

func TestLocateModelsByKeyAndValue_UnbuiltChildKeepsHolder(t *testing.T) {
	document, err := libopenapi.NewDocument([]byte(`openapi: 3.1.0
components:
  schemas:
    Names:
      items: {type: string}
`))
	require.NoError(t, err)
	doc, err := document.BuildV3Model()
	require.NoError(t, err)
	// A depth-limited walk can leave the high-level value without its child models.
	holder := &drV3.Schema{Value: doc.Model.Components.Schemas.GetOrZero("Names").Schema()}
	proxy := &drV3.SchemaProxy{Foundation: drV3.Foundation{PathSegment: "properties", NodeParent: &drV3.Schema{}}}
	require.Nil(t, matchingSchemaProxy(holder, proxy))
	items := holder.Value.GoLow().Items
	w := &DrDocument{lineObjects: map[int][]any{items.KeyNode.Line: {holder}}}
	for _, parent := range []any{nil, proxy} {
		holder.Parent = parent
		owners, err := w.LocateModelsByKeyAndValue(items.KeyNode, items.ValueNode)
		require.NoError(t, err)
		require.Len(t, owners, 1)
		require.Same(t, holder, owners[0])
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
