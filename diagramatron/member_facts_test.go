// Copyright 2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io

package diagramatron

import (
	"context"
	"testing"

	"github.com/pb33f/doctor/model"
	"github.com/pb33f/libopenapi"
	"github.com/pb33f/testify/assert"
	"github.com/pb33f/testify/require"
)

const memberFactsSpec = `openapi: 3.1.0
info: {title: Test, version: 1.0.0}
paths: {}
components:
  schemas:
    Account:
      type: object
      required: [id, status, identities]
      discriminator:
        propertyName: kind
      properties:
        id:
          type: string
          format: uuid
          readOnly: true
        kind:
          type: string
        status:
          type: string
          enum: [active, archived]
        website:
          type: [string, "null"]
          format: uri
        homepage:
          type: ["null", string]
          format: uri
        tags:
          type: ["null", array]
          items: {type: ["null", string]}
        empty:
          type: "null"
        secret:
          type: string
          writeOnly: true
        legacy:
          type: integer
          deprecated: true
        identities:
          type: array
          items:
            $ref: '#/components/schemas/Identity'
        owner:
          $ref: '#/components/schemas/Identity'
        reviewer:
          anyOf:
            - $ref: '#/components/schemas/Identity'
            - type: "null"
        approver:
          oneOf:
            - type: "null"
            - $ref: '#/components/schemas/Identity'
        source:
          oneOf:
            - $ref: '#/components/schemas/Identity'
            - type: string
    Identity:
      type: object
      properties:
        name:
          type: string
`

func memberByBaseName(t *testing.T, class *MermaidClass, name string) *MermaidMember {
	t.Helper()
	for _, m := range class.Properties {
		if m.BaseName == name {
			return m
		}
	}
	require.Failf(t, "no member", "%s has no property %s", class.ID, name)
	return nil
}

// Both engines carry the same facts as data that the row strings pack in.
func TestMemberFacts_BothEngines(t *testing.T) {
	doc, err := libopenapi.NewDocument([]byte(memberFactsSpec))
	require.NoError(t, err)
	v3Model, errs := doc.BuildV3Model()
	require.Empty(t, errs)
	dr := model.NewDrDocument(v3Model)
	sp := dr.V3Document.Components.Schemas.GetOrZero("Account")
	require.NotNil(t, sp)

	engines := map[string]*MermaidDiagram{
		"tardis": Mermaidify(context.Background(), sp, DefaultMermaidConfig()),
		"walker": MermaidifySchema(context.Background(), SchemaDiagramInput{
			Root:     sp.Value,
			Identity: SchemaIdentity{CanonicalPath: "#/components/schemas/Account", Name: "Account"},
		}, DefaultMermaidConfig()),
	}
	for engine, d := range engines {
		t.Run(engine, func(t *testing.T) {
			account := d.Classes["Account"]
			require.NotNil(t, account)

			id := memberByBaseName(t, account, "id")
			assert.Equal(t, PresenceRequired, id.Presence)
			assert.Equal(t, "uuid", id.Format)
			assert.True(t, id.ReadOnly)
			assert.Equal(t, "string", id.BaseType)
			assert.Equal(t, "string", id.Type)

			assert.True(t, memberByBaseName(t, account, "kind").Discriminator)

			status := memberByBaseName(t, account, "status")
			assert.Equal(t, []string{"active", "archived"}, status.Enum)

			// "?" marks optional; nullable is its own fact.
			website := memberByBaseName(t, account, "website")
			assert.Equal(t, PresenceOptional, website.Presence)
			assert.True(t, website.Nullable)
			assert.Equal(t, "uri", website.Format)
			assert.Equal(t, "string", website.BaseType)
			assert.Equal(t, "string?", website.Type)

			homepage := memberByBaseName(t, account, "homepage")
			assert.True(t, homepage.Nullable)
			assert.Equal(t, website.Type, homepage.Type)
			assert.Equal(t, website.BaseType, homepage.BaseType)
			tags := memberByBaseName(t, account, "tags")
			assert.True(t, tags.Nullable)
			assert.True(t, tags.Array)
			assert.Equal(t, "string[]", tags.BaseType)
			assert.Equal(t, "null", memberByBaseName(t, account, "empty").BaseType)

			assert.True(t, memberByBaseName(t, account, "secret").WriteOnly)
			assert.True(t, memberByBaseName(t, account, "legacy").Deprecated)

			identities := memberByBaseName(t, account, "identities")
			assert.True(t, identities.Array)
			assert.Equal(t, "Identity[]", identities.BaseType)
			assert.Equal(t, "Identity", identities.RefClass)
			require.NotNil(t, d.Classes[identities.RefClass], "the ref names a class in the diagram")

			owner := memberByBaseName(t, account, "owner")
			assert.Equal(t, "Identity", owner.RefClass)
			assert.Equal(t, "Identity?", owner.Type)
			assert.Equal(t, "Identity", owner.BaseType)

			assert.True(t, memberByBaseName(t, account, "reviewer").Nullable)
			assert.True(t, memberByBaseName(t, account, "approver").Nullable)
			source := memberByBaseName(t, account, "source")
			assert.False(t, source.Nullable)
			require.Len(t, source.Variants, 2)
			assert.Equal(t, MemberVariant{Type: "Identity", RefClass: "Identity"}, source.Variants[0])
			assert.Equal(t, MemberVariant{Type: "string"}, source.Variants[1])
			assert.Equal(t, "Identity | string", source.BaseType)

			// the strings Render writes are unchanged
			out := d.Render()
			assert.Contains(t, out, "#string id")
			assert.Contains(t, out, "+string? website")
			assert.Contains(t, out, "+string? homepage")
			assert.Contains(t, out, "+string[]")
		})
	}
}

// GenerateTypeString is BaseTypeString plus the "?" mark, as it always was.
func TestGenerateTypeString_IsBasePlusMark(t *testing.T) {
	doc, err := libopenapi.NewDocument([]byte(`openapi: 3.0.3
info: {title: Test, version: 1.0.0}
paths: {}
components:
  schemas:
    A:
      type: object
      properties:
        plain: {type: string}
        nullable: {type: string, nullable: true}
        list: {type: array, items: {type: integer}, minItems: 1}
        untyped: {}
`))
	require.NoError(t, err)
	v3Model, errs := doc.BuildV3Model()
	require.Empty(t, errs)
	pa := NewPropertyAnalyzer()
	props := v3Model.Model.Components.Schemas.GetOrZero("A").Schema().Properties
	cases := []struct{ name, base, optional string }{
		{"plain", "string", "string?"},
		{"nullable", "string", "string"},
		{"list", "integer[1..*][]", "integer[1..*][]"},
		{"untyped", "any", "any?"},
	}
	for _, c := range cases {
		s := props.GetOrZero(c.name).Schema()
		assert.Equal(t, c.base, pa.BaseTypeString(s), c.name)
		assert.Equal(t, c.optional, pa.GenerateTypeString(s, c.name, map[string]bool{}), c.name)
		assert.Equal(t, c.base, pa.GenerateTypeString(s, c.name, map[string]bool{c.name: true}), c.name)
	}
}

func TestNullUnionBranchHasNoClass(t *testing.T) {
	for _, kind := range []string{"anyOf", "oneOf"} {
		t.Run(kind, func(t *testing.T) {
			spec := `openapi: 3.1.0
info: {title: Test, version: 1.0.0}
paths: {}
components:
  schemas:
    Result:
      ` + kind + `:
        - $ref: '#/components/schemas/Record'
        - type: "null"
    Record:
      type: object
      properties:
        name: {type: string}
`
			doc, err := libopenapi.NewDocument([]byte(spec))
			require.NoError(t, err)
			vm, errs := doc.BuildV3Model()
			require.Empty(t, errs)
			dr := model.NewDrDocument(vm)
			result := dr.V3Document.Components.Schemas.GetOrZero("Result")
			require.NotNil(t, result)
			for _, diagram := range []*MermaidDiagram{
				Mermaidify(context.Background(), result, DefaultMermaidConfig()),
				MermaidifySchema(context.Background(), SchemaDiagramInput{Root: result.Value, Identity: SchemaIdentity{CanonicalPath: "#/components/schemas/Result", Name: "Result"}}, DefaultMermaidConfig()),
			} {
				assert.NotNil(t, diagram.Classes["Record"])
				assert.Len(t, diagram.Classes, 2)
				assert.Len(t, diagram.Relationships, 1)
				assert.NotContains(t, diagram.Render(), "<<null>>")
			}
		})
	}
}
