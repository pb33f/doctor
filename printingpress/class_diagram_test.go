// Copyright 2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io
// SPDX-License-Identifier: Apache-2.0

package printingpress

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pb33f/doctor/diagramatron"
	ppmodel "github.com/pb33f/doctor/printingpress/model"
	"github.com/pb33f/testify/assert"
	"github.com/pb33f/testify/require"
)

const classDiagramSpec = `openapi: "3.1.0"
info:
  title: Test
  version: "1.0"
paths: {}
components:
  schemas:
    Address:
      type: object
      properties:
        street:
          type: string
    Base:
      type: object
      properties:
        id:
          type: string
    Customer:
      allOf:
        - $ref: '#/components/schemas/Base'
        - type: object
          properties:
            name:
              type: string
            address:
              $ref: '#/components/schemas/Address'
`

// classByID finds a class in the diagram data.
func classByID(d *ppmodel.ClassDiagram, id string) *ppmodel.ClassDiagramClass {
	for i := range d.Classes {
		if d.Classes[i].ID == id {
			return &d.Classes[i]
		}
	}
	return nil
}

// The data holds what the Mermaid text shows: every class it writes, in
// its order, and every relation, by class ID.
func TestClassDiagram_DataMatchesMermaidText(t *testing.T) {
	site := pressFromSpec(t, classDiagramSpec)
	customer := findSchema(site, "Customer")
	require.NotNil(t, customer)
	require.NotEmpty(t, customer.MermaidDiagram)
	data := customer.ClassDiagram
	require.NotNil(t, data)
	require.NotEmpty(t, data.Classes)
	require.NotEmpty(t, data.Relations)

	last := -1
	for _, class := range data.Classes {
		at := strings.Index(customer.MermaidDiagram, "class "+class.ID)
		assert.Greater(t, at, last, "class %s is in the Mermaid text, in the same order", class.ID)
		last = at
	}
	for _, rel := range data.Relations {
		assert.NotNil(t, classByID(data, rel.Source), "relation source %s is a class", rel.Source)
		assert.NotNil(t, classByID(data, rel.Target), "relation target %s is a class", rel.Target)
		assert.NotEmpty(t, rel.Kind)
	}

	kinds := map[ppmodel.ClassRelationKind]bool{}
	for _, rel := range data.Relations {
		kinds[rel.Kind] = true
	}
	assert.True(t, kinds[ppmodel.ClassRelationInheritance], "allOf draws inheritance: %s", customer.MermaidDiagram)

	// a property row holds the plain name and type; the Mermaid row is the
	// same, with the "?" mark and annotations added
	for _, class := range data.Classes {
		for _, prop := range class.Properties {
			plain := prop.Visibility + prop.Type + " " + prop.Name
			marked := prop.Visibility + prop.Type + "? " + prop.Name
			assert.True(t, strings.Contains(customer.MermaidDiagram, plain) || strings.Contains(customer.MermaidDiagram, marked),
				"property row %s.%s in %s", class.ID, prop.Name, customer.MermaidDiagram)
		}
	}
	address := classByID(data, "Customer")
	require.NotNil(t, address)
	var link *ppmodel.ClassDiagramMember
	for i := range address.Properties {
		if address.Properties[i].Name == "address" {
			link = &address.Properties[i]
		}
	}
	require.NotNil(t, link, "Customer has an address row")
	assert.Equal(t, "Address", link.Type)
	assert.Equal(t, "Address", link.Ref, "the ref names a class in the diagram")
	assert.Equal(t, ppmodel.ClassMemberOptional, link.Presence)
}

// The JSON is typed and stable: the same names every time, and nothing the
// encoder would leave raw inside a script element.
func TestClassDiagram_JSONShape(t *testing.T) {
	d := diagramatron.NewMermaidDiagram(&diagramatron.MermaidConfig{MaxProperties: 2})
	pet := diagramatron.NewMermaidClass("Pet", "Pet")
	pet.Annotations = []string{"object"}
	for _, name := range []string{"id", "name", "tag"} {
		pet.AddProperty(&diagramatron.MermaidMember{Name: name, Type: "string", Visibility: "+"})
	}
	pet.AddProperty(&diagramatron.MermaidMember{Name: "secret", Type: "string", Visibility: "-"})
	d.AddClass(pet)
	d.AddClass(diagramatron.NewMermaidClass("Owner-Info", "Owner-Info"))
	d.AddRelationship(&diagramatron.MermaidRelationship{Source: "Pet", Target: "Owner-Info", Type: diagramatron.RelationAggregation, Label: "</script>", Cardinality: "0..*"})

	out := classDiagramJSON(classDiagramData(d))
	assert.Equal(t, `{"classes":[`+
		`{"id":"Pet","name":"Pet","kind":"class","annotations":["object"],"properties":[{"name":"id","type":"string","visibility":"+"},{"name":"name","type":"string","visibility":"+"}],"moreProperties":2},`+
		`{"id":"Owner_Info","name":"Owner_Info","kind":"class"}],`+
		`"relations":[{"source":"Pet","target":"Owner_Info","kind":"aggregation","label":"\u003c/script\u003e","cardinality":"0..*"}]}`, out)

	var back ppmodel.ClassDiagram
	require.NoError(t, json.Unmarshal([]byte(out), &back))
	assert.Equal(t, "</script>", back.Relations[0].Label)
	assert.Empty(t, classDiagramJSON(nil))
}

// A schema property carries its facts as typed fields. A ref to a class the
// diagram does not draw is left out, so a renderer never links to nothing.
func TestClassDiagram_StructuredMemberJSON(t *testing.T) {
	d := diagramatron.NewMermaidDiagram(nil)
	account := diagramatron.NewMermaidClass("Account", "Account")
	account.AddProperty(&diagramatron.MermaidMember{
		Name: "status (enum:active,archived) (readOnly) (format:slug)", Type: "string", Visibility: "#",
		BaseName: "status", BaseType: "string", Presence: diagramatron.PresenceRequired,
		Enum: []string{"active", "archived"}, ReadOnly: true, Format: "slug",
	})
	account.AddProperty(&diagramatron.MermaidMember{
		Name: "identities", Type: "Identity[]?", Visibility: "+",
		BaseName: "identities", BaseType: "Identity[]", Presence: diagramatron.PresenceOptional,
		Array: true, RefClass: "Identity", Nullable: true,
	})
	account.AddProperty(&diagramatron.MermaidMember{
		Name: "source", Type: "Identity | Gone?", Visibility: "+",
		BaseName: "source", BaseType: "Identity | Gone", Presence: diagramatron.PresenceOptional,
		Variants: []diagramatron.MemberVariant{{Type: "Identity", RefClass: "Identity"}, {Type: "Gone", RefClass: "Gone"}},
	})
	account.AddProperty(&diagramatron.MermaidMember{Name: "... +3 more", Visibility: "+"})
	d.AddClass(account)
	d.AddClass(diagramatron.NewMermaidClass("Identity", "Identity"))

	out := classDiagramJSON(classDiagramData(d))
	assert.Equal(t, `{"classes":[{"id":"Account","name":"Account","kind":"class","properties":[`+
		`{"name":"status","type":"string","visibility":"#","presence":"required","format":"slug","enum":["active","archived"],"readOnly":true},`+
		`{"name":"identities","type":"Identity[]","visibility":"+","presence":"optional","nullable":true,"array":true,"ref":"Identity"},`+
		`{"name":"source","type":"Identity | Gone","visibility":"+","presence":"optional","variants":[{"type":"Identity","ref":"Identity"},{"type":"Gone"}]},`+
		`{"name":"... +3 more","visibility":"+"}]},`+
		`{"id":"Identity","name":"Identity","kind":"class"}],"relations":[]}`, out)
}

// A model page carries the data in the diagram payload, as a second script
// beside the Mermaid text.
func TestClassDiagram_ModelPagePayload(t *testing.T) {
	site := pressFromSpec(t, classDiagramSpec)
	outDir := t.TempDir()
	require.NoError(t, WriteHTMLSite(site, outDir, ""))

	asset, err := os.ReadFile(filepath.Join(outDir, "data", "viz", "models", "schemas", "customer-diagram.js"))
	require.NoError(t, err)
	assert.Contains(t, string(asset), "pp-mermaid-data")
	assert.Contains(t, string(asset), classDiagramDataClass)

	payload := buildModelDiagramVisualizationPayload(findSchema(site, "Customer"))
	require.NotNil(t, payload)
	children := payload.Children["pp-model-diagram"]
	require.Len(t, children, 2)
	assert.Equal(t, "pp-mermaid-data", children[0].Class)
	assert.Equal(t, classDiagramDataClass, children[1].Class)
	assert.Equal(t, "application/json", children[1].Type)
	var back ppmodel.ClassDiagram
	require.NoError(t, json.Unmarshal([]byte(children[1].Text), &back))
	assert.NotEmpty(t, back.Classes)
}
