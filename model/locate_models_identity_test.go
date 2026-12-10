// Copyright 2026 Princess B33f Heavy Industries / Dave Shanley
// SPDX-License-Identifier: Apache-2.0

package model

import (
	"os"
	"path/filepath"
	"testing"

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
