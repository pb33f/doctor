// Copyright 2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// SPDX-License-Identifier: Apache-2.0

package changerator

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pb33f/doctor/model"
	"github.com/pb33f/libopenapi"
	"github.com/pb33f/libopenapi/datamodel"
	"github.com/pb33f/testify/require"
)

func TestPlaceExternalReferenceSiblings(t *testing.T) {
	const spec = `openapi: 3.1.0
info: {title: Checkout, version: '1'}
paths:
  /orders:
    post:
      requestBody:
        content:
          application/json:
            schema: %s
      responses: {'204': {description: saved}}
components:
  schemas:
    Amount: %s
`
	for _, component := range []bool{false, true} {
		build := func(target, limit int, note string) *model.DrDocument {
			cfg := datamodel.NewDocumentConfiguration()
			cfg.BasePath = t.TempDir()
			cfg.SpecFilePath = filepath.Join(cfg.BasePath, "api.yaml")
			cfg.AllowFileReferences = true
			require.NoError(t, os.WriteFile(filepath.Join(cfg.BasePath, "amount.yaml"), []byte(fmt.Sprintf("type: integer\nmaximum: %d\n", target)), 0600))
			ref := fmt.Sprintf("{$ref: amount.yaml, maximum: %d, description: %s}", limit, note)
			place, decl := ref, "{type: string}"
			if component {
				place, decl = "{$ref: '#/components/schemas/Amount'}", ref
			}
			d, err := libopenapi.NewDocumentWithConfiguration([]byte(fmt.Sprintf(spec, place, decl)), cfg)
			require.NoError(t, err)
			t.Cleanup(d.Release)
			m, err := d.BuildV3Model()
			require.NoError(t, err)
			doc := model.NewDrDocumentAndGraph(m)
			t.Cleanup(doc.Release)
			return doc
		}
		l, r := build(10, 8, "previous"), build(9, 9, "updated")
		engine := NewChangerator(&ChangeratorConfig{LeftDrDoc: l.V3Document, RightDrDoc: r.V3Document, Doctor: r})
		report := engine.Changerate()
		require.NotNil(t, report)
		edits := report.GetAllChanges()
		require.Len(t, edits, 3)
		want := "$.paths['/orders'].post.requestBody.content['application/json'].schema"
		if component {
			want = "$.components.schemas['Amount']"
		}
		for _, ch := range edits {
			require.False(t, ch.Breaking)
			require.Equal(t, "schema", ch.Type, ch.Property)
			if ch.SchemaResource != "" {
				require.Equal(t, "amount.yaml", ch.SchemaResource)
				require.Equal(t, "$", ch.Path)
			} else {
				require.Equal(t, want, ch.Path, ch.Property)
			}
		}
		require.Equal(t, 3, engine.Calculatoratron().Modifications)
	}
}

func TestAuthorAllOfBesideReference(t *testing.T) {
	const spec = `openapi: 3.1.0
info: {title: Stock, version: '1'}
paths:
  /orders:
    post:
      requestBody:
        content:
          application/json:
            schema:
              $ref: '#/components/schemas/Order'
              %s
      responses: {'204': {description: saved}}
components:
  schemas:
    Order: {}
`
	for _, tc := range []struct{ body, path string }{
		{"allOf: [{maximum: %d}]", ".allOf[0]"},
		{"properties: {balance: {maximum: %d}}", ".properties['balance']"},
	} {
		build := func(n int) *model.DrDocument {
			source := fmt.Sprintf(spec, fmt.Sprintf(tc.body, n))
			doc, err := libopenapi.NewDocument([]byte(source))
			require.NoError(t, err)
			t.Cleanup(doc.Release)
			m, err := doc.BuildV3Model()
			require.NoError(t, err)
			dr := model.NewDrDocumentAndGraph(m)
			t.Cleanup(dr.Release)
			return dr
		}
		l, r := build(8), build(9)
		engine := NewChangerator(&ChangeratorConfig{LeftDrDoc: l.V3Document, RightDrDoc: r.V3Document, Doctor: r})
		edits := engine.Changerate().GetAllChanges()
		require.Len(t, edits, 1)
		require.Equal(t, "$.paths['/orders'].post.requestBody.content['application/json'].schema"+tc.path, edits[0].Path)
		require.Equal(t, "schema", edits[0].Type)
		require.False(t, edits[0].Breaking)
		require.Len(t, edits[0].GetUses(), 1)
		require.Equal(t, "widened", edits[0].GetUses()[0].Effect)
	}
}

func TestRetargetedSchemaOwnsSyntheticReference(t *testing.T) {
	for _, sibling := range []string{"", " , description: note", ", allOf: [{multipleOf: 2}, {minimum: 1}]"} {
		src := fmt.Sprintf(`openapi: 3.1.0
info: {title: Items, version: '1'}
paths:
  /orders:
    post:
      requestBody:
        content:
          application/json:
            schema: {$ref: '#/components/schemas/A'%s}
      responses: {'204': {description: saved}}
components:
  schemas:
    A: {type: integer, maximum: 10}
    B: {type: integer, maximum: 9}`, sibling)
		_, changes := buildComparisonGraph(t, src, strings.Replace(src, "schemas/A", "schemas/B", 1))
		require.Len(t, changes.GetAllChanges(), 2)
		for _, ch := range changes.GetAllChanges() {
			require.Equal(t, "$.paths['/orders'].post.requestBody.content['application/json'].schema", ch.Path, sibling)
		}
	}
}

func TestExternalEditsShareTheirDefinitionOwner(t *testing.T) {
	const api = `openapi: 3.1.0
info: {title: Ledger, version: '1'}
paths:
  /orders:
    post:
      requestBody:
        content:
          application/json:
            schema: {$ref: '#/components/schemas/Order'}
      responses: {'204': {description: saved}}
components:
  schemas:
    Order:
      type: object
      properties:
        item: {$ref: './item.yaml#/components/schemas/Thing'}
`
	build := func(content string) *model.DrDocument {
		cfg := datamodel.NewDocumentConfiguration()
		cfg.BasePath = t.TempDir()
		cfg.SpecFilePath = filepath.Join(cfg.BasePath, "api.yaml")
		cfg.AllowFileReferences = true
		src := "openapi: 3.1.0\ninfo: {title: Item, version: '1'}\npaths: {}\ncomponents:\n  schemas:\n    Thing: " + content
		require.NoError(t, os.WriteFile(filepath.Join(cfg.BasePath, "item.yaml"), []byte(src), 0600))
		d, err := libopenapi.NewDocumentWithConfiguration([]byte(api), cfg)
		require.NoError(t, err)
		t.Cleanup(d.Release)
		v, err := d.BuildV3Model()
		require.NoError(t, err)
		dr := model.NewDrDocumentAndGraph(v)
		t.Cleanup(dr.Release)
		return dr
	}
	left := build("{type: object, maxProperties: 10, required: [x], properties: {y: {type: string, enum: [a,b]}}}")
	right := build("{type: object, maxProperties: 9, required: [x,y], properties: {y: {type: string, enum: [a]}}}")
	c := NewChangerator(&ChangeratorConfig{LeftDrDoc: left.V3Document, RightDrDoc: right.V3Document, Doctor: right})
	report := c.Changerate()
	require.Equal(t, 3, report.TotalChanges())
	require.Len(t, c.Changes, 3)
	var owners []string
	for _, node := range right.Nodes {
		for _, group := range node.GetChanges() {
			for _, edit := range group.GetPropertyChanges() {
				require.Contains(t, edit.SchemaResource, "item.yaml")
				owners = append(owners, node.Id)
			}
		}
	}
	require.Len(t, owners, 3)
	require.NotEqual(t, "$", owners[0])
	require.Equal(t, owners[0], owners[1])
	require.Equal(t, owners[0], owners[2])
}

func TestCallbackExtensionBesideSharedExample(t *testing.T) {
	const before = `openapi: 3.1.0
info: {title: Ledger, version: '1'}
paths:
  /subscribe:
    post:
      callbacks:
        refresh:
          '{$request.body#/url}':
            post:
              requestBody:
                content:
                  application/json:
                    examples: {sample: {$ref: '#/components/examples/Box'}}
              responses: {'204': {description: done}}
          x-color: green
      responses: {'204': {description: accepted}}
components:
  examples:
    Box: {value: 1}
`
	after := strings.NewReplacer("green", "blue", "value: 1", "value: 2").Replace(before)
	_, changes := buildComparisonGraph(t, before, after)
	require.Len(t, changes.GetAllChanges(), 2)
	owners := map[string]string{}
	for _, ch := range changes.GetAllChanges() {
		owners[ch.Property] = ch.Path
	}
	require.Equal(t, map[string]string{
		"x-color": "$.paths['/subscribe'].post.callbacks['refresh']",
		"value":   "$.components.examples['Box']",
	}, owners)
}
