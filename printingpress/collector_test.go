// Copyright 2024-2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io
// SPDX-License-Identifier: Apache-2.0

package printingpress

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pb33f/doctor/model"
	. "github.com/pb33f/doctor/printingpress/model"
	"github.com/pb33f/go-yaml"
	"github.com/pb33f/libopenapi"
	"github.com/pb33f/libopenapi/bundler"
	"github.com/pb33f/libopenapi/datamodel"
	highbase "github.com/pb33f/libopenapi/datamodel/high/base"
	highv3 "github.com/pb33f/libopenapi/datamodel/high/v3"
	"github.com/pb33f/libopenapi/orderedmap"
	"github.com/pb33f/testify/assert"
	"github.com/pb33f/testify/require"
)

type countingRenderable struct {
	renderCount int
	output      []byte
	err         error
}

func (c *countingRenderable) Render() ([]byte, error) {
	c.renderCount++
	return c.output, c.err
}

// helper to build a Site from an inline OpenAPI spec string.
func pressFromSpec(t *testing.T, spec string) *Site {
	return pressSiteFromSpecWithConfig(t, spec, nil)
}

func pressSiteFromSpecWithConfig(t *testing.T, spec string, configure func(*pressEngineConfig)) *Site {
	t.Helper()
	cfg := &pressEngineConfig{}
	if configure != nil {
		configure(cfg)
	}
	docConfig := datamodel.NewDocumentConfiguration()
	docConfig.ExcludeExtensionRefs = true
	if cfg.SpecRoot != "" {
		docConfig.AllowFileReferences = true
		docConfig.BasePath = cfg.SpecRoot
	}
	doc, err := libopenapi.NewDocumentWithConfiguration([]byte(spec), docConfig)
	require.NoError(t, err)
	v3, buildErr := doc.BuildV3Model()
	require.NoError(t, buildErr)
	cfg.DrDoc = model.NewDrDocument(v3)
	pp := newPressEngine(cfg)
	site, err := pp.pressSite()
	require.NoError(t, err)
	return site
}

func buildSyntheticFallbackSpec(operationCount int, usedTags []string, declaredTags []string) string {
	methods := []string{"get", "post", "put", "patch", "delete"}
	pathPrefixes := []string{"accounts", "institutions", "reports", "transactions", "users", "wallets"}
	type operationSpec struct {
		Method  string
		ID      string
		Summary string
		Tag     string
	}
	pathOperations := make(map[string][]operationSpec)
	pathOrder := make([]string, 0, len(pathPrefixes))

	var builder strings.Builder
	builder.WriteString("openapi: \"3.1.0\"\n")
	builder.WriteString("info:\n")
	builder.WriteString("  title: Synthetic Fallback Test\n")
	builder.WriteString("  version: \"1.0\"\n")
	if len(declaredTags) > 0 {
		builder.WriteString("tags:\n")
		for _, tag := range declaredTags {
			builder.WriteString(fmt.Sprintf("  - name: %s\n", tag))
		}
	}
	builder.WriteString("paths:\n")

	for i := 0; i < operationCount; i++ {
		pathPrefix := pathPrefixes[(i/len(methods))%len(pathPrefixes)]
		method := methods[i%len(methods)]
		path := "/" + pathPrefix
		if _, exists := pathOperations[path]; !exists {
			pathOrder = append(pathOrder, path)
		}
		op := operationSpec{
			Method:  method,
			ID:      fmt.Sprintf("op-%d", i),
			Summary: fmt.Sprintf("Operation %d", i),
		}
		if len(usedTags) > 0 {
			op.Tag = usedTags[i%len(usedTags)]
		}
		pathOperations[path] = append(pathOperations[path], op)
	}

	for _, path := range pathOrder {
		builder.WriteString(fmt.Sprintf("  %s:\n", path))
		for _, op := range pathOperations[path] {
			builder.WriteString(fmt.Sprintf("    %s:\n", op.Method))
			builder.WriteString(fmt.Sprintf("      operationId: %s\n", op.ID))
			builder.WriteString(fmt.Sprintf("      summary: %s\n", op.Summary))
			if op.Tag != "" {
				builder.WriteString("      tags:\n")
				builder.WriteString(fmt.Sprintf("        - %s\n", op.Tag))
			}
			builder.WriteString("      responses:\n")
			builder.WriteString("        '200':\n")
			builder.WriteString("          description: ok\n")
		}
	}

	return builder.String()
}

func buildSyntheticFallbackMultiTagSpec(operationCount int, firstTag string, secondaryTags []string) string {
	methods := []string{"get", "post", "put", "patch", "delete"}
	pathPrefixes := []string{"accounts", "institutions", "reports", "transactions", "users", "wallets"}
	type operationSpec struct {
		Method       string
		ID           string
		Summary      string
		SecondaryTag string
	}
	pathOperations := make(map[string][]operationSpec)
	pathOrder := make([]string, 0, len(pathPrefixes))

	var builder strings.Builder
	builder.WriteString("openapi: \"3.1.0\"\n")
	builder.WriteString("info:\n")
	builder.WriteString("  title: Synthetic Fallback Multi Tag Test\n")
	builder.WriteString("  version: \"1.0\"\n")
	builder.WriteString("tags:\n")
	builder.WriteString(fmt.Sprintf("  - name: %s\n", firstTag))
	for _, tag := range secondaryTags {
		builder.WriteString(fmt.Sprintf("  - name: %s\n", tag))
	}
	builder.WriteString("paths:\n")

	for i := 0; i < operationCount; i++ {
		pathPrefix := pathPrefixes[(i/len(methods))%len(pathPrefixes)]
		method := methods[i%len(methods)]
		path := "/" + pathPrefix
		if _, exists := pathOperations[path]; !exists {
			pathOrder = append(pathOrder, path)
		}
		pathOperations[path] = append(pathOperations[path], operationSpec{
			Method:       method,
			ID:           fmt.Sprintf("op-%d", i),
			Summary:      fmt.Sprintf("Operation %d", i),
			SecondaryTag: secondaryTags[i%len(secondaryTags)],
		})
	}

	for _, path := range pathOrder {
		builder.WriteString(fmt.Sprintf("  %s:\n", path))
		for _, op := range pathOperations[path] {
			builder.WriteString(fmt.Sprintf("    %s:\n", op.Method))
			builder.WriteString(fmt.Sprintf("      operationId: %s\n", op.ID))
			builder.WriteString(fmt.Sprintf("      summary: %s\n", op.Summary))
			builder.WriteString("      tags:\n")
			builder.WriteString(fmt.Sprintf("        - %s\n", firstTag))
			builder.WriteString(fmt.Sprintf("        - %s\n", op.SecondaryTag))
			builder.WriteString("      responses:\n")
			builder.WriteString("        '200':\n")
			builder.WriteString("          description: ok\n")
		}
	}

	return builder.String()
}

func navTagNames(tags []*NavTag) []string {
	names := make([]string, 0, len(tags))
	for _, tag := range tags {
		names = append(names, tag.Name)
	}
	return names
}

func findNavTag(tags []*NavTag, name string) *NavTag {
	for _, tag := range tags {
		if tag.Name == name {
			return tag
		}
		if child := findNavTag(tag.Children, name); child != nil {
			return child
		}
	}
	return nil
}

func TestSchemaRawData_Parameter_SimpleSchema(t *testing.T) {
	spec := `openapi: "3.1.0"
info:
  title: Test
  version: "1.0"
paths: {}
components:
  parameters:
    MyParam:
      name: myParam
      in: query
      required: true
      schema:
        type: string
        format: uuid
        maxLength: 36
`
	site := pressFromSpec(t, spec)

	params := site.Models["parameters"]
	require.Len(t, params, 1)
	p := params[0]

	// SchemaRawYAML must be set and contain only schema fields
	assert.NotEmpty(t, p.SchemaRawYAML, "SchemaRawYAML should be populated for parameters")
	assert.Contains(t, p.SchemaRawYAML, "type: string")
	assert.Contains(t, p.SchemaRawYAML, "format: uuid")
	assert.Contains(t, p.SchemaRawYAML, "maxLength: 36")
	// Must NOT contain parent-level parameter fields
	assert.NotContains(t, p.SchemaRawYAML, "name:")
	assert.NotContains(t, p.SchemaRawYAML, "in:")
	assert.NotContains(t, p.SchemaRawYAML, "required:")

	// No trailing newline
	assert.False(t, strings.HasSuffix(p.SchemaRawYAML, "\n"),
		"SchemaRawYAML should not end with a trailing newline")

	// SchemaRawJSON must be valid JSON containing schema fields
	assert.NotEmpty(t, p.SchemaRawJSON, "SchemaRawJSON should be populated for parameters")
	var schemaObj map[string]any
	require.NoError(t, json.Unmarshal([]byte(p.SchemaRawJSON), &schemaObj),
		"SchemaRawJSON must be valid JSON")
	assert.Equal(t, "string", schemaObj["type"])
	assert.Equal(t, "uuid", schemaObj["format"])
	assert.EqualValues(t, 36, schemaObj["maxLength"])
	// Must NOT contain parent-level parameter fields in the JSON
	assert.NotContains(t, p.SchemaRawJSON, `"name"`)
	assert.NotContains(t, p.SchemaRawJSON, `"in"`)

	// RawYAML (full parameter) must still contain all fields
	assert.Contains(t, p.RawYAML, "name:")
	assert.Contains(t, p.RawYAML, "in:")
	assert.False(t, strings.HasSuffix(p.RawYAML, "\n"),
		"RawYAML should not end with a trailing newline")

	// SchemaStartLine must point to the schema content line within the rendered YAML
	// "schema:" appears on some line in RawYAML, and content starts on the next line
	assert.Greater(t, p.SchemaStartLine, 1,
		"SchemaStartLine should be > 1 (schema is not the first line of the parent)")
	// Verify schema: is found in RawYAML by checking the line is reasonable
	schemaKeyLine := 0
	for i, line := range strings.Split(p.RawYAML, "\n") {
		if strings.TrimSpace(line) == "schema:" || strings.HasPrefix(strings.TrimSpace(line), "schema:") {
			schemaKeyLine = i + 1
			break
		}
	}
	assert.Greater(t, schemaKeyLine, 0, "RawYAML should contain schema:")
	// Without origin, SchemaStartLine = 1 + schemaKeyLine (origin defaults to 1)
	assert.Equal(t, schemaKeyLine+1, p.SchemaStartLine,
		"SchemaStartLine should be schema: line + 1 (content starts after the key)")
}

func TestGenerateMock_SchemaExamplesArray_DoesNotPanic(t *testing.T) {
	pp := newPressEngine(&pressEngineConfig{})

	firstExample := &yaml.Node{}
	require.NoError(t, firstExample.Encode(map[string]any{
		"id":   "chatcmpl-1",
		"type": "chat.completion",
	}))
	secondExample := &yaml.Node{}
	require.NoError(t, secondExample.Encode(map[string]any{
		"id":   "chatcmpl-2",
		"type": "chat.completion.chunk",
	}))

	schema := &highbase.Schema{
		Type:     []string{"object"},
		Examples: []*yaml.Node{firstExample, secondExample},
	}

	require.NotPanics(t, func() {
		mock := pp.generateMock(schema)
		assert.Contains(t, mock, "\"id\": \"chatcmpl-1\"")
		assert.Contains(t, mock, "\"type\": \"chat.completion\"")
	})
}

func TestComputeNavModelGroupCardMinWidth(t *testing.T) {
	t.Run("empty uses baseline", func(t *testing.T) {
		assert.Equal(t, 250, computeNavModelGroupCardMinWidth(nil))
	})

	t.Run("short names stay near baseline", func(t *testing.T) {
		pages := []*ModelPage{
			{Name: "User"},
			{Name: "Pet"},
			{Name: "Order"},
		}
		assert.Equal(t, 250, computeNavModelGroupCardMinWidth(pages))
	})

	t.Run("long names increase card width", func(t *testing.T) {
		pages := []*ModelPage{
			{Name: "account_business_profile"},
			{Name: "account_monthly_estimated_revenue"},
			{Name: "account_capability_requirements"},
		}
		assert.Greater(t, computeNavModelGroupCardMinWidth(pages), 250)
	})

	t.Run("very long names clamp to max width", func(t *testing.T) {
		pages := []*ModelPage{
			{Name: strings.Repeat("promotion_code_currency_option", 3)},
		}
		assert.Equal(t, 420, computeNavModelGroupCardMinWidth(pages))
	})
}

func TestBuildNavModelGroups_AssignsAdaptiveCardWidth(t *testing.T) {
	pp := newPressEngine(&pressEngineConfig{})
	pp.site.Models = map[string][]*ModelPage{
		"schemas": {
			{Name: "User", Slug: "user", TypeSlug: "schemas"},
			{Name: "account_monthly_estimated_revenue", Slug: "account-monthly-estimated-revenue", TypeSlug: "schemas"},
		},
	}

	pp.buildNavModelGroups()
	require.Len(t, pp.site.NavModelGroups, 1)

	group := pp.site.NavModelGroups[0]
	assert.Equal(t, "Schemas", group.Name)
	assert.GreaterOrEqual(t, group.CardMinWidth, 250)
	assert.NotEmpty(t, group.CardGridStyle())
	assert.Contains(t, group.CardGridStyle(), "--pp-model-card-min:")
}

func TestBuildNavModelGroups_CarriesAsyncAPIProtocol(t *testing.T) {
	pp := newPressEngine(&pressEngineConfig{})
	pp.site.Models = map[string][]*ModelPage{
		"operation-traits": {
			{
				Name:     "kafka",
				Slug:     "kafka",
				TypeSlug: "operation-traits",
				SpecKind: SpecKindAsyncAPI,
				AsyncAPI: &AsyncAPIModelInfo{Kind: "operationTrait", Protocol: "kafka", Bindings: []string{"kafka"}},
			},
		},
	}

	pp.buildNavModelGroups()
	require.Len(t, pp.site.NavModelGroups, 1)
	require.Len(t, pp.site.NavModelGroups[0].Models, 1)
	assert.Equal(t, "kafka", pp.site.NavModelGroups[0].Models[0].Protocol)
	assert.Equal(t, []string{"kafka"}, pp.site.NavModelGroups[0].Models[0].Protocols)
}

func TestCanonicalAsyncAPIProtocol(t *testing.T) {
	tests := []struct {
		name      string
		component string
		protocols []string
		want      string
	}{
		{name: "canonical kafka component", component: "kafka", protocols: []string{"kafka"}, want: "kafka"},
		{name: "case insensitive", component: "KAFKA", protocols: []string{"kafka"}, want: "kafka"},
		{name: "secure kafka alias", component: "kafka", protocols: []string{"kafka", "kafka-secure"}, want: "kafka"},
		{name: "websocket alias", component: "websocket", protocols: []string{"ws"}, want: "ws"},
		{name: "websocket plural alias", component: "websocket", protocols: []string{"websockets"}, want: "websockets"},
		{name: "google pubsub alias", component: "googlepubsub", protocols: []string{"gcp-pubsub"}, want: "gcp-pubsub"},
		{name: "amqp version alias", component: "amqp", protocols: []string{"amqp", "amqp1"}, want: "amqp"},
		{name: "secure mqtt alias", component: "mqtt", protocols: []string{"mqtt", "mqtts"}, want: "mqtt"},
		{name: "mqtt version alias", component: "mqtt", protocols: []string{"mqtt", "mqtt5"}, want: "mqtt"},
		{name: "named trait preserves identity", component: "kafkaProducer", protocols: []string{"kafka"}, want: ""},
		{name: "multi protocol preserves identity", component: "transport", protocols: []string{"kafka", "amqp"}, want: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, canonicalAsyncAPIProtocol(tt.component, tt.protocols))
		})
	}
}

func TestAssignAsyncAPINavTagProtocols(t *testing.T) {
	tags := []*NavTag{
		{
			Name: "kafka",
			Operations: []*NavOperation{
				{Protocols: []string{"kafka"}},
				{Protocols: []string{"kafka"}},
			},
		},
		{
			Name: "lighting",
			Operations: []*NavOperation{
				{Protocols: []string{"kafka"}},
			},
		},
		{
			Name: "transport",
			Operations: []*NavOperation{
				{Protocols: []string{"kafka"}},
				{Protocols: []string{"amqp"}},
			},
		},
		{
			Name: "kafka",
			Operations: []*NavOperation{
				{Protocols: []string{"amqp"}},
			},
		},
	}

	assignAsyncAPINavTagProtocols(tags)
	assert.Equal(t, "kafka", tags[0].Protocol)
	assert.Equal(t, []string{"kafka"}, tags[0].Protocols)
	assert.Empty(t, tags[1].Protocol)
	assert.Equal(t, []string{"kafka"}, tags[1].Protocols)
	assert.Empty(t, tags[2].Protocol)
	assert.ElementsMatch(t, []string{"kafka", "amqp"}, tags[2].Protocols)
	assert.Empty(t, tags[3].Protocol)
}

func TestCaptureRawData_UsesIdentityCacheAndLazyHighlight(t *testing.T) {
	pp := newPressEngine(&pressEngineConfig{})
	renderable := &countingRenderable{
		output: []byte("type: object\nproperties:\n  id:\n    type: string\n"),
	}

	var rawYAML string
	var schemaJSON string
	pp.captureRawData(renderable, "test", &rawYAML, &schemaJSON, nil)

	require.Equal(t, 1, renderable.renderCount)
	require.NotEmpty(t, rawYAML)
	require.NotEmpty(t, schemaJSON)

	var highlighted string
	pp.captureRawData(renderable, "test", &rawYAML, &schemaJSON, &highlighted)

	assert.Equal(t, 1, renderable.renderCount, "second capture should come from cache")
	assert.NotEmpty(t, highlighted, "highlight should be computed lazily from cached JSON")
	assert.Contains(t, highlighted, "<span")
}

func TestSchemaRawData_Parameter_ObjectSchema(t *testing.T) {
	spec := `openapi: "3.1.0"
info:
  title: Test
  version: "1.0"
paths: {}
components:
  parameters:
    FilterParam:
      name: filter
      in: query
      schema:
        type: object
        properties:
          status:
            type: string
          limit:
            type: integer
`
	site := pressFromSpec(t, spec)

	params := site.Models["parameters"]
	require.Len(t, params, 1)
	p := params[0]

	assert.NotEmpty(t, p.SchemaRawYAML)
	assert.Contains(t, p.SchemaRawYAML, "type: object")
	assert.Contains(t, p.SchemaRawYAML, "properties:")
	assert.NotContains(t, p.SchemaRawYAML, "name:")
	assert.NotContains(t, p.SchemaRawYAML, "in:")

	assert.NotEmpty(t, p.SchemaRawJSON)
	var schemaObj map[string]any
	require.NoError(t, json.Unmarshal([]byte(p.SchemaRawJSON), &schemaObj))
	assert.Equal(t, "object", schemaObj["type"])
	assert.NotNil(t, schemaObj["properties"])
}

func TestSchemaRawData_Header(t *testing.T) {
	spec := `openapi: "3.1.0"
info:
  title: Test
  version: "1.0"
paths: {}
components:
  headers:
    RateLimit:
      description: Rate limit remaining
      schema:
        type: integer
        format: int32
        minimum: 0
`
	site := pressFromSpec(t, spec)

	headers := site.Models["headers"]
	require.Len(t, headers, 1)
	h := headers[0]

	// SchemaRawYAML must contain only schema fields
	assert.NotEmpty(t, h.SchemaRawYAML, "SchemaRawYAML should be populated for headers")
	assert.Contains(t, h.SchemaRawYAML, "type: integer")
	assert.Contains(t, h.SchemaRawYAML, "minimum: 0")
	assert.NotContains(t, h.SchemaRawYAML, "description:")

	assert.False(t, strings.HasSuffix(h.SchemaRawYAML, "\n"),
		"SchemaRawYAML should not end with a trailing newline")

	// SchemaRawJSON must be valid JSON containing schema fields
	assert.NotEmpty(t, h.SchemaRawJSON, "SchemaRawJSON should be populated for headers")
	var schemaObj map[string]any
	require.NoError(t, json.Unmarshal([]byte(h.SchemaRawJSON), &schemaObj))
	assert.Equal(t, "integer", schemaObj["type"])
	assert.Equal(t, "int32", schemaObj["format"])
	assert.EqualValues(t, 0, schemaObj["minimum"])
	assert.NotContains(t, h.SchemaRawJSON, `"description"`)

	// Full RawYAML must contain the description
	assert.Contains(t, h.RawYAML, "description:")

	// SchemaStartLine must be > 1 for headers with fields before schema
	assert.Greater(t, h.SchemaStartLine, 1,
		"SchemaStartLine should be > 1 for header with description before schema")
}

func TestSchemaRawData_Schema_NoSchemaRawFields(t *testing.T) {
	spec := `openapi: "3.1.0"
info:
  title: Test
  version: "1.0"
paths: {}
components:
  schemas:
    User:
      type: object
      properties:
        name:
          type: string
`
	site := pressFromSpec(t, spec)

	schemas := site.Models["schemas"]
	require.Len(t, schemas, 1)
	s := schemas[0]

	// Schema components must NOT have SchemaRawYAML/JSON (they ARE the schema)
	assert.Empty(t, s.SchemaRawYAML, "schemas should not have SchemaRawYAML")
	assert.Empty(t, s.SchemaRawJSON, "schemas should not have SchemaRawJSON")

	// But must have RawYAML and SchemaJSON
	assert.NotEmpty(t, s.RawYAML)
	assert.NotEmpty(t, s.SchemaJSON)
	assert.False(t, strings.HasSuffix(s.RawYAML, "\n"),
		"RawYAML should not end with a trailing newline")
}

func TestSchemaRawData_ParameterWithoutSchema(t *testing.T) {
	spec := `openapi: "3.1.0"
info:
  title: Test
  version: "1.0"
paths: {}
components:
  parameters:
    NoSchemaParam:
      name: noSchema
      in: header
      content:
        application/json:
          schema:
            type: string
`
	site := pressFromSpec(t, spec)

	params := site.Models["parameters"]
	require.Len(t, params, 1)
	p := params[0]

	// Parameter without a direct schema field should have empty schema-specific fields
	assert.Empty(t, p.SchemaRawYAML, "parameter without schema should have no SchemaRawYAML")
	assert.Empty(t, p.SchemaRawJSON, "parameter without schema should have no SchemaRawJSON")
}

func TestAssignOperationsToTags_UnknownTagsFallBackToUntagged(t *testing.T) {
	spec := `openapi: "3.1.0"
info:
  title: Test
  version: "1.0"
paths:
  /pets:
    get:
      operationId: listPets
      tags:
        - Pets
      responses:
        '200':
          description: ok
`
	site := pressFromSpec(t, spec)

	require.Len(t, site.Operations, 1)
	assert.Empty(t, site.Root.UntaggedOperations)
	require.Len(t, site.NavTags, 1)
	require.Len(t, site.NavTags[0].Operations, 1)
	assert.Equal(t, site.Operations[0].Slug, site.NavTags[0].Operations[0].Slug)
}

func TestPruneEmptyNavTags_RemovesEmptyLeavesAndParents(t *testing.T) {
	tags := []*NavTag{
		{
			Name: "preview",
			Children: []*NavTag{
				{Name: "region"},
			},
		},
		{
			Name: "projects",
			Children: []*NavTag{
				{
					Name: "branches",
					Operations: []*NavOperation{
						{Slug: "list-branches", Path: "/projects/{id}/branches", Method: "GET"},
					},
				},
			},
		},
	}

	pruned := pruneEmptyNavTags(tags)

	require.Len(t, pruned, 1)
	assert.Equal(t, "projects", pruned[0].Name)
	require.Len(t, pruned[0].Children, 1)
	assert.Equal(t, "branches", pruned[0].Children[0].Name)
}

func TestAssignOperationsToTags_PrunesUnusedDeclaredTags(t *testing.T) {
	spec := `openapi: "3.1.0"
info:
  title: Neon-ish
  version: "1.0"
tags:
  - name: Preview
  - name: Region
  - name: Projects
paths:
  /projects:
    get:
      operationId: listProjects
      tags: [Projects]
      responses:
        '200':
          description: ok
`

	site := pressFromSpec(t, spec)

	require.Len(t, site.NavTags, 1)
	assert.Equal(t, []string{"Projects"}, navTagNames(site.NavTags))
	assert.Nil(t, findNavTag(site.NavTags, "Preview"))
	assert.Nil(t, findNavTag(site.NavTags, "Region"))
}

func TestAssignOperationsToTags_UsesFirstMatchingTagForNavPlacement(t *testing.T) {
	spec := `openapi: "3.1.0"
info:
  title: Multi Tag
  version: "1.0"
tags:
  - name: Primary
  - name: Secondary
paths:
  /items:
    get:
      operationId: listItems
      tags: [Primary, Secondary]
      responses:
        '200':
          description: ok
`

	site := pressFromSpec(t, spec)

	require.Len(t, site.Operations, 1)
	assert.Equal(t, []string{"Primary", "Secondary"}, site.Operations[0].Tags)
	require.Len(t, site.NavTags, 1)
	assert.Equal(t, []string{"Primary"}, navTagNames(site.NavTags))
	require.Len(t, site.NavTags[0].Operations, 1)
	assert.Equal(t, "list-items", site.NavTags[0].Operations[0].Slug)
	assert.Nil(t, findNavTag(site.NavTags, "Secondary"))
	assert.Empty(t, site.Root.UntaggedOperations)
}

func TestAssignOperationsToTags_UsesFirstDeclaredTagThatExists(t *testing.T) {
	spec := `openapi: "3.1.0"
info:
  title: Multi Tag Unknown First
  version: "1.0"
tags:
  - name: Primary
  - name: Secondary
paths:
  /items:
    get:
      operationId: listItems
      tags: [Unknown, Primary, Secondary]
      responses:
        '200':
          description: ok
`

	site := pressFromSpec(t, spec)

	require.Len(t, site.Operations, 1)
	assert.Equal(t, []string{"Unknown", "Primary", "Secondary"}, site.Operations[0].Tags)
	require.Len(t, site.NavTags, 1)
	assert.Equal(t, []string{"Primary"}, navTagNames(site.NavTags))
	require.Len(t, site.NavTags[0].Operations, 1)
	assert.Equal(t, "list-items", site.NavTags[0].Operations[0].Slug)
	assert.Nil(t, findNavTag(site.NavTags, "Secondary"))
	assert.Empty(t, site.Root.UntaggedOperations)
}

func TestAssignOperationsToTags_UsesSyntheticFallbackForLargeSingleTagSpecs(t *testing.T) {
	spec := buildSyntheticFallbackSpec(25, []string{"plaid"}, []string{"plaid"})

	site := pressFromSpec(t, spec)

	require.Len(t, site.Operations, 25)
	assert.Equal(t, []string{"accounts", "institutions", "reports", "transactions", "users"}, navTagNames(site.NavTags))
	assert.Empty(t, site.Root.UntaggedOperations)
	assert.Equal(t, []string{"accounts"}, site.Operations[0].Tags)
	assert.Equal(t, []string{"Accounts"}, site.Operations[0].TagPath)
}

func TestAssignOperationsToTags_DoesNotUseSyntheticFallbackBelowThreshold(t *testing.T) {
	spec := buildSyntheticFallbackSpec(24, []string{"plaid"}, []string{"plaid"})

	site := pressFromSpec(t, spec)

	require.Len(t, site.Operations, 24)
	assert.Equal(t, []string{"plaid"}, navTagNames(site.NavTags))
	require.Len(t, site.NavTags[0].Operations, 24)
	assert.Equal(t, []string{"plaid"}, site.Operations[0].Tags)
}

func TestAssignOperationsToTags_DoesNotUseSyntheticFallbackWhenUsedTagsExceedThreshold(t *testing.T) {
	spec := buildSyntheticFallbackSpec(25, []string{"plaid", "balances", "transfers"}, []string{"plaid", "balances", "transfers"})

	site := pressFromSpec(t, spec)

	require.Len(t, site.Operations, 25)
	assert.Equal(t, []string{"plaid", "balances", "transfers"}, navTagNames(site.NavTags))
	assert.Equal(t, "plaid", site.Operations[0].Tags[0])
}

func TestAssignOperationsToTags_SyntheticFallbackCountsOnlyUsedTags(t *testing.T) {
	spec := buildSyntheticFallbackSpec(25, []string{"plaid"}, []string{"plaid", "unused-a", "unused-b"})

	site := pressFromSpec(t, spec)

	require.Len(t, site.Operations, 25)
	assert.Equal(t, []string{"accounts", "institutions", "reports", "transactions", "users"}, navTagNames(site.NavTags))
}

func TestAssignOperationsToTags_SyntheticFallbackCountsFirstMatchingTagOnly(t *testing.T) {
	spec := buildSyntheticFallbackMultiTagSpec(25, "plaid", []string{"accounts", "institutions", "reports", "transactions", "users"})

	site := pressFromSpec(t, spec)

	require.Len(t, site.Operations, 25)
	assert.Equal(t, []string{"accounts", "institutions", "reports", "transactions", "users"}, navTagNames(site.NavTags))
	assert.Nil(t, findNavTag(site.NavTags, "plaid"))
	assert.Equal(t, []string{"accounts"}, site.Operations[0].Tags)
	assert.Equal(t, []string{"Accounts"}, site.Operations[0].TagPath)
}

func TestAssignOperationsToTags_SyntheticFallbackCanBeDisabled(t *testing.T) {
	spec := buildSyntheticFallbackSpec(25, []string{"plaid"}, []string{"plaid"})

	site := pressSiteFromSpecWithConfig(t, spec, func(cfg *pressEngineConfig) {
		cfg.SyntheticTagFallback = &SyntheticTagFallbackConfig{
			Enabled: false,
		}
	})

	require.Len(t, site.Operations, 25)
	assert.Equal(t, []string{"plaid"}, navTagNames(site.NavTags))
	require.Len(t, site.NavTags[0].Operations, 25)
}

func TestExtractPathGroups_SuppressesVerbOnlySecondSegment(t *testing.T) {
	tests := []struct {
		path     string
		expected [2]string
	}{
		{path: "/cashflow_report/get", expected: [2]string{"cashflow_report", ""}},
		{path: "/cashflow_report/update", expected: [2]string{"cashflow_report", ""}},
		{path: "/cashflow_report/delete", expected: [2]string{"cashflow_report", ""}},
		{path: "/cashflow_report/refresh", expected: [2]string{"cashflow_report", ""}},
		{path: "/cashflow_report/register", expected: [2]string{"cashflow_report", ""}},
		{path: "/cashflow_report/insights", expected: [2]string{"cashflow_report", "insights"}},
		{path: "/v1/cashflow_report/{client_id}/get", expected: [2]string{"cashflow_report", ""}},
	}

	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			l1, l2 := extractPathGroups(tt.path)
			assert.Equal(t, tt.expected[0], l1)
			assert.Equal(t, tt.expected[1], l2)
		})
	}
}

func TestAssignOperationsToTags_SyntheticFallbackSuppressesVerbOnlyChildTags(t *testing.T) {
	spec := `openapi: "3.1.0"
info:
  title: Plaid Style Test
  version: "1.0"
tags:
  - name: plaid
paths:
  /cashflow_report/get:
    post:
      operationId: cashflowReportGet
      tags: [plaid]
      responses:
        '200':
          description: ok
  /cashflow_report/refresh:
    post:
      operationId: cashflowReportRefresh
      tags: [plaid]
      responses:
        '200':
          description: ok
  /cashflow_report/insights:
    post:
      operationId: cashflowReportInsights
      tags: [plaid]
      responses:
        '200':
          description: ok
  /cashflow_report/transactions:
    post:
      operationId: cashflowReportTransactions
      tags: [plaid]
      responses:
        '200':
          description: ok
  /accounts/get:
    post:
      operationId: accountsGet
      tags: [plaid]
      responses:
        '200':
          description: ok
`

	site := pressSiteFromSpecWithConfig(t, spec, func(cfg *pressEngineConfig) {
		cfg.SyntheticTagFallback = &SyntheticTagFallbackConfig{
			Enabled:         true,
			MaxDistinctTags: 2,
			MinOperations:   1,
		}
	})

	require.Len(t, site.NavTags, 2)
	assert.Equal(t, []string{"accounts", "cashflow_report"}, navTagNames(site.NavTags))

	var cashflowTag *NavTag
	for _, tag := range site.NavTags {
		if tag.Name == "cashflow_report" {
			cashflowTag = tag
			break
		}
	}
	require.NotNil(t, cashflowTag)
	require.Len(t, cashflowTag.Children, 2)
	assert.Equal(t, []string{"cashflow_report/insights", "cashflow_report/transactions"}, navTagNames(cashflowTag.Children))
	require.Len(t, cashflowTag.Operations, 2)

	opByID := make(map[string]*OperationPage)
	for _, op := range site.Operations {
		opByID[op.OperationID] = op
	}
	assert.Equal(t, []string{"cashflow_report"}, opByID["cashflowReportGet"].Tags)
	assert.Equal(t, []string{"Cashflow Report"}, opByID["cashflowReportGet"].TagPath)
	assert.Equal(t, []string{"cashflow_report"}, opByID["cashflowReportRefresh"].Tags)
	assert.Equal(t, []string{"cashflow_report/insights"}, opByID["cashflowReportInsights"].Tags)
	assert.Equal(t, []string{"Cashflow Report", "Insights"}, opByID["cashflowReportInsights"].TagPath)
	assert.Equal(t, []string{"cashflow_report/transactions"}, opByID["cashflowReportTransactions"].Tags)
	assert.Equal(t, []string{"Cashflow Report", "Transactions"}, opByID["cashflowReportTransactions"].TagPath)
	assert.Equal(t, []string{"accounts"}, opByID["accountsGet"].Tags)
}

func TestCollectOperation_OperationParametersOverridePathParameters(t *testing.T) {
	spec := `openapi: "3.1.0"
info:
  title: Test
  version: "1.0"
paths:
  /pets/{id}:
    parameters:
      - name: id
        in: path
        required: true
        description: path-level
        schema:
          type: string
    get:
      operationId: getPet
      parameters:
        - name: id
          in: path
          required: true
          description: operation-level
          schema:
            type: integer
      responses:
        '200':
          description: ok
`
	site := pressFromSpec(t, spec)

	require.Len(t, site.Operations, 1)
	op := site.Operations[0]
	require.Len(t, op.Parameters, 1)
	assert.Equal(t, "operation-level", op.Parameters[0].Description)

	var schema map[string]any
	require.NoError(t, json.Unmarshal([]byte(op.Parameters[0].SchemaJSON), &schema))
	assert.Equal(t, "integer", schema["type"])

	assert.Empty(t, op.ParametersJSON)
	assert.Contains(t, (&contentRenderer{}).operationContent(op).Parameters, "operation-level")
}

func TestResolveComponentLink_DecodesJSONPointerEscapes(t *testing.T) {
	pp := &PrintingPress{
		modelIndex: map[string]*ModelPage{
			"schemas/Foo~/Bar": {Slug: "foo-bar"},
		},
	}

	ref := pp.resolveComponentLink("#/components/schemas/Foo~0~1Bar")
	require.NotNil(t, ref)
	assert.Equal(t, "Foo~/Bar", ref.Name)
	assert.Equal(t, "foo-bar", ref.Slug)
}

func TestSchemaRawData_OtherComponentTypes_NoSchemaRawFields(t *testing.T) {
	spec := `openapi: "3.1.0"
info:
  title: Test
  version: "1.0"
paths: {}
components:
  responses:
    NotFound:
      description: Not found
  examples:
    SampleExample:
      summary: A sample
      value: hello
  links:
    GetUser:
      operationId: getUser
      description: Get user by ID
`
	site := pressFromSpec(t, spec)

	for _, typeSlug := range []string{"responses", "examples", "links"} {
		pages := site.Models[typeSlug]
		for _, p := range pages {
			assert.Empty(t, p.SchemaRawYAML, "%s/%s should not have SchemaRawYAML", typeSlug, p.Name)
			assert.Empty(t, p.SchemaRawJSON, "%s/%s should not have SchemaRawJSON", typeSlug, p.Name)
		}
	}
}

func TestSchemaRawData_BurgerShop_Integration(t *testing.T) {
	spec, err := os.ReadFile("../test_specs/burgershop.openapi.yaml")
	require.NoError(t, err)
	site := pressFromSpec(t, string(spec))

	// Parameters
	params := site.Models["parameters"]
	require.NotEmpty(t, params, "burgershop should have component parameters")
	for _, p := range params {
		assert.NotEmpty(t, p.SchemaRawYAML, "param %s should have SchemaRawYAML", p.Name)
		assert.NotEmpty(t, p.SchemaRawJSON, "param %s should have SchemaRawJSON", p.Name)
		assert.NotContains(t, p.SchemaRawYAML, "name:", "param %s SchemaRawYAML should not contain name:", p.Name)
		assert.NotContains(t, p.SchemaRawYAML, "in:", "param %s SchemaRawYAML should not contain in:", p.Name)
		assert.False(t, strings.HasSuffix(p.SchemaRawYAML, "\n"),
			"param %s SchemaRawYAML should not end with trailing newline", p.Name)

		var obj map[string]any
		require.NoError(t, json.Unmarshal([]byte(p.SchemaRawJSON), &obj),
			"param %s SchemaRawJSON must be valid JSON", p.Name)
	}

	// Headers
	headers := site.Models["headers"]
	require.NotEmpty(t, headers, "burgershop should have component headers")
	for _, h := range headers {
		assert.NotEmpty(t, h.SchemaRawYAML, "header %s should have SchemaRawYAML", h.Name)
		assert.NotEmpty(t, h.SchemaRawJSON, "header %s should have SchemaRawJSON", h.Name)
		assert.False(t, strings.HasSuffix(h.SchemaRawYAML, "\n"),
			"header %s SchemaRawYAML should not end with trailing newline", h.Name)
	}

	// SchemaStartLine must be set and > 1 for params/headers with fields before schema
	for _, p := range params {
		assert.Greater(t, p.SchemaStartLine, 1,
			"param %s SchemaStartLine should be > 1", p.Name)
	}
	for _, h := range headers {
		assert.Greater(t, h.SchemaStartLine, 1,
			"header %s SchemaStartLine should be > 1", h.Name)
	}

	// Schemas must NOT have schema-specific fields
	schemas := site.Models["schemas"]
	require.NotEmpty(t, schemas)
	for _, s := range schemas {
		assert.Empty(t, s.SchemaRawYAML, "schema %s should not have SchemaRawYAML", s.Name)
		assert.Empty(t, s.SchemaRawJSON, "schema %s should not have SchemaRawJSON", s.Name)
		assert.Equal(t, 0, s.SchemaStartLine, "schema %s should have SchemaStartLine=0", s.Name)
	}
}

func TestComputeSchemaStartLine(t *testing.T) {
	tests := []struct {
		name     string
		rawYAML  string
		origin   *bundler.ComponentOrigin
		expected int
	}{
		{
			name:     "schema on line 4, origin line 1",
			rawYAML:  "name: foo\nin: query\nrequired: true\nschema:\n    type: string",
			origin:   &bundler.ComponentOrigin{Line: 1},
			expected: 5, // origin(1) + schemaKeyLine(3, 0-based) + 1
		},
		{
			name:     "schema on line 2, origin line 10",
			rawYAML:  "description: a header\nschema:\n    type: integer",
			origin:   &bundler.ComponentOrigin{Line: 10},
			expected: 12, // origin(10) + schemaKeyLine(1, 0-based) + 1
		},
		{
			name:     "schema on first line, nil origin",
			rawYAML:  "schema:\n    type: string",
			origin:   nil,
			expected: 2, // default origin(1) + schemaKeyLine(0, 0-based) + 1
		},
		{
			name:     "no schema key",
			rawYAML:  "name: foo\nin: query",
			origin:   &bundler.ComponentOrigin{Line: 1},
			expected: 1, // fallback
		},
		{
			name:     "schema with value on same line",
			rawYAML:  "description: test\nschema: {type: string}",
			origin:   &bundler.ComponentOrigin{Line: 5},
			expected: 7, // origin(5) + schemaKeyLine(1, 0-based) + 1
		},
		{
			name:     "schemaVersion key should not match",
			rawYAML:  "schemaVersion: 2\nschema:\n    type: string",
			origin:   &bundler.ComponentOrigin{Line: 1},
			expected: 3, // origin(1) + schemaKeyLine(1, 0-based for "schema:") + 1
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := computeSchemaStartLine(tt.rawYAML, tt.origin)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestComputeCommonHeaders_SharedHeaders(t *testing.T) {
	responses := []*ResponseInfo{
		{
			StatusCode: "200",
			Headers: []*HeaderInfo{
				{Name: "RateLimit-Limit", SchemaType: "integer (int32)", Description: "Max requests"},
				{Name: "RateLimit-Remaining", SchemaType: "integer (int32)", Description: "Remaining"},
				{Name: "RateLimit-Reset", SchemaType: "integer (int32)", Description: "Reset time"},
			},
		},
		{
			StatusCode: "404",
			Headers: []*HeaderInfo{
				{Name: "RateLimit-Limit", SchemaType: "integer (int32)", Description: "Max requests"},
				{Name: "RateLimit-Remaining", SchemaType: "integer (int32)", Description: "Remaining"},
				{Name: "RateLimit-Reset", SchemaType: "integer (int32)", Description: "Reset time"},
			},
		},
		{
			StatusCode: "429",
			Headers: []*HeaderInfo{
				{Name: "RateLimit-Limit", SchemaType: "integer (int32)", Description: "Max requests"},
				{Name: "RateLimit-Remaining", SchemaType: "integer (int32)", Description: "Remaining"},
				{Name: "RateLimit-Reset", SchemaType: "integer (int32)", Description: "Reset time"},
				{Name: "Retry-After", SchemaType: "integer", Description: "Seconds to wait"},
			},
		},
	}

	common := computeCommonHeaders(responses)

	// All 4 headers appear in 2+ responses (RateLimit-* in 3, Retry-After only in 1)
	assert.Len(t, common, 3)
	assert.Equal(t, "RateLimit-Limit", common[0].Name)
	assert.Equal(t, "RateLimit-Remaining", common[1].Name)
	assert.Equal(t, "RateLimit-Reset", common[2].Name)
}

func TestComputeCommonHeaders_NoCommon(t *testing.T) {
	responses := []*ResponseInfo{
		{
			StatusCode: "200",
			Headers: []*HeaderInfo{
				{Name: "X-Request-Id", SchemaType: "string"},
			},
		},
		{
			StatusCode: "404",
			Headers: []*HeaderInfo{
				{Name: "X-Error-Code", SchemaType: "string"},
			},
		},
	}

	common := computeCommonHeaders(responses)
	assert.Empty(t, common)
}

func TestComputeCommonHeaders_SingleResponse(t *testing.T) {
	responses := []*ResponseInfo{
		{
			StatusCode: "200",
			Headers: []*HeaderInfo{
				{Name: "RateLimit-Limit", SchemaType: "integer"},
			},
		},
	}

	common := computeCommonHeaders(responses)
	assert.Empty(t, common)
}

func TestComputeCommonHeaders_NoHeaders(t *testing.T) {
	responses := []*ResponseInfo{
		{StatusCode: "200"},
		{StatusCode: "404"},
	}

	common := computeCommonHeaders(responses)
	assert.Empty(t, common)
}

func TestComputeCommonHeaders_MixedCommonAndUnique(t *testing.T) {
	responses := []*ResponseInfo{
		{
			StatusCode: "200",
			Headers: []*HeaderInfo{
				{Name: "X-Common", SchemaType: "string"},
				{Name: "X-Only-200", SchemaType: "string"},
			},
		},
		{
			StatusCode: "500",
			Headers: []*HeaderInfo{
				{Name: "X-Common", SchemaType: "string"},
				{Name: "X-Only-500", SchemaType: "string"},
			},
		},
	}

	common := computeCommonHeaders(responses)
	assert.Len(t, common, 1)
	assert.Equal(t, "X-Common", common[0].Name)
}

func TestComputeCommonHeaders_PreservesFirstOccurrenceData(t *testing.T) {
	ref := &ComponentLink{Name: "RateLimit", TypeSlug: "headers", Slug: "rate-limit"}
	responses := []*ResponseInfo{
		{
			StatusCode: "200",
			Headers: []*HeaderInfo{
				{Name: "RateLimit-Limit", SchemaType: "integer (int32)", Description: "First desc", Ref: ref},
			},
		},
		{
			StatusCode: "404",
			Headers: []*HeaderInfo{
				{Name: "RateLimit-Limit", SchemaType: "integer", Description: "Second desc"},
			},
		},
	}

	common := computeCommonHeaders(responses)
	assert.Len(t, common, 1)
	assert.Equal(t, "integer (int32)", common[0].SchemaType)
	assert.Equal(t, "First desc", common[0].Description)
	assert.Equal(t, ref, common[0].Ref)
}

func TestCollectExtensions_PreservesOrder(t *testing.T) {
	spec := `openapi: "3.1.0"
info:
  title: Test
  version: "1.0"
paths:
  /test:
    get:
      operationId: testOp
      summary: Test
      x-beta: true
      x-sunset-date: "2026-06-01"
      x-rate-limit:
        requests: 120
        window: 60s
      responses:
        '200':
          description: OK
`
	site := pressFromSpec(t, spec)
	require.Len(t, site.Operations, 1)
	op := site.Operations[0]

	require.Len(t, op.Extensions, 3)
	assert.Equal(t, "beta", op.Extensions[0].Key)
	assert.Equal(t, true, op.Extensions[0].Value)
	assert.Equal(t, "sunset-date", op.Extensions[1].Key)
	assert.Equal(t, "2026-06-01", op.Extensions[1].Value)
	assert.Equal(t, "rate-limit", op.Extensions[2].Key)
	// Object value decoded as map
	rateLimit, ok := op.Extensions[2].Value.(map[string]any)
	require.True(t, ok)
	assert.EqualValues(t, 120, rateLimit["requests"])

	// ExtensionsJSON should be non-empty
	assert.NotEmpty(t, op.ExtensionsJSON)
	assert.Contains(t, op.ExtensionsJSON, "beta")
}

func TestCollectExtensions_NoExtensions(t *testing.T) {
	spec := `openapi: "3.1.0"
info:
  title: Test
  version: "1.0"
paths:
  /test:
    get:
      operationId: testOp
      summary: Test
      responses:
        '200':
          description: OK
`
	site := pressFromSpec(t, spec)
	require.Len(t, site.Operations, 1)
	assert.Nil(t, site.Operations[0].Extensions)
	assert.Empty(t, site.Operations[0].ExtensionsJSON)
}

func TestCollectExtensions_NilMap(t *testing.T) {
	result := collectExtensions(nil)
	assert.Nil(t, result)
}

func TestCollectCodeSamples_FirstClassAndFiltersOperationExtensions(t *testing.T) {
	spec := `openapi: "3.1.0"
info:
  title: Test
  version: "1.0"
paths:
  /bookings:
    post:
      operationId: createBooking
      summary: Create booking
      x-beta: true
      x-codeSamples:
        - lang: typescript
          label: create-booking_json
          source: |
            const client = new TrainTravelSDK();
            await client.bookings.create({ tripId: "abc" });
        - label: python-sdk
          source: |
            client.bookings.create({"tripId": "abc"})
      responses:
        '201':
          description: Created
`
	site := pressFromSpec(t, spec)
	require.Len(t, site.Operations, 1)
	op := site.Operations[0]

	require.Len(t, op.CodeSamples, 2)
	assert.Equal(t, "typescript", op.CodeSamples[0].Lang)
	assert.Equal(t, "create-booking_json", op.CodeSamples[0].Label)
	assert.Contains(t, op.CodeSamples[0].Source, "TrainTravelSDK")
	assert.Empty(t, op.CodeSamples[0].HighlightedHTML)
	assert.Empty(t, op.CodeSamples[1].Lang)
	assert.Equal(t, "python-sdk", op.CodeSamples[1].Label)

	require.Len(t, op.Extensions, 1)
	assert.Equal(t, "beta", op.Extensions[0].Key)
	assert.NotContains(t, op.ExtensionsJSON, "codeSamples")

	jsonBytes, err := json.Marshal(op)
	require.NoError(t, err)
	jsonDoc := string(jsonBytes)
	assert.Contains(t, jsonDoc, `"codeSamples"`)
	assert.Contains(t, jsonDoc, `"source":"const client = new TrainTravelSDK()`)
	assert.NotContains(t, jsonDoc, "HighlightedHTML")
}

func TestCollectCodeSamples_AcceptsScalarBlockEntries(t *testing.T) {
	spec := `openapi: "3.1.0"
info:
  title: Test
  version: "1.0"
paths:
  /bookings:
    post:
      operationId: createBooking
      x-codeSamples:
        - |
          const client = createClient();
          await client.bookings.create({ tripId: "abc" });
        - |
          package main

          func main() {
            client.Bookings.Create("abc")
          }
      responses:
        '201':
          description: Created
`
	site := pressFromSpec(t, spec)
	require.Len(t, site.Operations, 1)
	op := site.Operations[0]
	require.Len(t, op.CodeSamples, 2)
	assert.Empty(t, op.CodeSamples[0].Lang)
	assert.Empty(t, op.CodeSamples[0].Label)
	assert.Empty(t, op.CodeSamples[0].SourceRef)
	assert.Contains(t, op.CodeSamples[0].Source, "createClient")
	assert.Contains(t, op.CodeSamples[1].Source, "package main")
	assert.Empty(t, site.Warnings)
}

func TestCollectCodeSamples_ResolvesSourceRefRelativeToSpecPath(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "code_samples"), 0o755))
	require.NoError(t, os.WriteFile(
		filepath.Join(dir, "code_samples", "python.py"),
		[]byte("client.bookings.create({'tripId': 'abc'})\n"),
		0o644,
	))
	spec := `openapi: "3.1.0"
info:
  title: Test
  version: "1.0"
paths:
  /bookings:
    post:
      operationId: createBooking
      x-codeSamples:
        - lang: Python
          source:
            $ref: code_samples/python.py
      responses:
        '201':
          description: Created
`
	site := pressSiteFromSpecWithConfig(t, spec, func(cfg *pressEngineConfig) {
		cfg.SpecRoot = dir
		cfg.SpecPath = filepath.Join(dir, "openapi.yaml")
		cfg.SpecLocation = "openapi.yaml"
	})
	require.Len(t, site.Operations, 1)
	op := site.Operations[0]
	require.Len(t, op.CodeSamples, 1)
	assert.Equal(t, "Python", op.CodeSamples[0].Lang)
	assert.Equal(t, "code_samples/python.py", op.CodeSamples[0].SourceRef)
	assert.Contains(t, op.CodeSamples[0].Source, "client.bookings.create")
	assert.Empty(t, site.Warnings)
}

func TestCollectCodeSamples_MissingSourceRefWarnsAndSkips(t *testing.T) {
	dir := t.TempDir()
	spec := `openapi: "3.1.0"
info:
  title: Test
  version: "1.0"
paths:
  /bookings:
    post:
      operationId: createBooking
      x-codeSamples:
        - lang: Python
          source:
            $ref: code_samples/missing.py
      responses:
        '201':
          description: Created
`
	site := pressSiteFromSpecWithConfig(t, spec, func(cfg *pressEngineConfig) {
		cfg.SpecRoot = dir
		cfg.SpecPath = filepath.Join(dir, "openapi.yaml")
		cfg.SpecLocation = "openapi.yaml"
	})
	require.Len(t, site.Operations, 1)
	assert.Nil(t, site.Operations[0].CodeSamples)
	require.NotEmpty(t, site.Warnings)
	assert.Equal(t, "x-codeSamples source $ref could not be read; skipping code sample", site.Warnings[0].Message)
	assert.Equal(t, "code_samples/missing.py", site.Warnings[0].Context)
	assert.NoError(t, site.Warnings[0].Err)
}

func TestCollectCodeSamples_SourceRefOutsideSpecRootWarnsAndSkips(t *testing.T) {
	baseDir := t.TempDir()
	specRoot := filepath.Join(baseDir, "spec")
	outsideDir := filepath.Join(baseDir, "outside")
	require.NoError(t, os.MkdirAll(specRoot, 0o755))
	require.NoError(t, os.MkdirAll(outsideDir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(outsideDir, "secret.py"), []byte("print('secret')\n"), 0o644))

	spec := `openapi: "3.1.0"
info:
  title: Test
  version: "1.0"
paths:
  /bookings:
    post:
      operationId: createBooking
      x-codeSamples:
        - lang: Python
          source:
            $ref: ../outside/secret.py
      responses:
        '201':
          description: Created
`
	site := pressSiteFromSpecWithConfig(t, spec, func(cfg *pressEngineConfig) {
		cfg.SpecRoot = specRoot
		cfg.SpecPath = filepath.Join(specRoot, "openapi.yaml")
		cfg.SpecLocation = "openapi.yaml"
	})
	require.Len(t, site.Operations, 1)
	assert.Nil(t, site.Operations[0].CodeSamples)
	require.NotEmpty(t, site.Warnings)
	assert.Equal(t, "x-codeSamples source $ref resolves outside the spec root; skipping code sample", site.Warnings[0].Message)
	assert.Equal(t, "../outside/secret.py", site.Warnings[0].Context)
	assert.NoError(t, site.Warnings[0].Err)
}

func TestCollectCodeSamples_SourceRefOverLimitWarnsAndSkips(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "code_samples"), 0o755))
	require.NoError(t, os.WriteFile(
		filepath.Join(dir, "code_samples", "large.py"),
		[]byte(strings.Repeat("a", maxCodeSampleSourceBytes+1)),
		0o644,
	))

	spec := `openapi: "3.1.0"
info:
  title: Test
  version: "1.0"
paths:
  /bookings:
    post:
      operationId: createBooking
      x-codeSamples:
        - lang: Python
          source:
            $ref: code_samples/large.py
      responses:
        '201':
          description: Created
`
	site := pressSiteFromSpecWithConfig(t, spec, func(cfg *pressEngineConfig) {
		cfg.SpecRoot = dir
		cfg.SpecPath = filepath.Join(dir, "openapi.yaml")
		cfg.SpecLocation = "openapi.yaml"
	})
	require.Len(t, site.Operations, 1)
	assert.Nil(t, site.Operations[0].CodeSamples)
	require.NotEmpty(t, site.Warnings)
	assert.Equal(t, "x-codeSamples source $ref exceeds "+codeSampleSourceLimitLabel+"; skipping code sample", site.Warnings[0].Message)
	assert.Equal(t, "code_samples/large.py", site.Warnings[0].Context)
	assert.NoError(t, site.Warnings[0].Err)
}

func TestCollectCodeSamples_ResolvesSourceRefRelativeToOperationOrigin(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "paths", "code_samples"), 0o755))
	require.NoError(t, os.WriteFile(
		filepath.Join(dir, "paths", "code_samples", "go.go"),
		[]byte("client.Bookings.Create(\"abc\")\n"),
		0o644,
	))

	pp := &PrintingPress{engineConfig: &pressEngineConfig{
		SpecRoot: dir,
		SpecPath: filepath.Join(dir, "openapi.yaml"),
	}}
	baseFile := pp.operationSourceFile(&bundler.ComponentOrigin{
		OriginalFile: filepath.Join(dir, "paths", "bookings.yaml"),
	})
	samples := pp.collectCodeSamples(codeSampleExtensionsFromYAML(t, `x-codeSamples:
  - lang: go
    source:
      $ref: code_samples/go.go
`), baseFile, "POST /bookings")

	require.Len(t, samples, 1)
	assert.Equal(t, "go", samples[0].Lang)
	assert.Equal(t, "code_samples/go.go", samples[0].SourceRef)
	assert.Contains(t, samples[0].Source, "client.Bookings.Create")
	assert.Empty(t, pp.warnings)
}

func codeSampleExtensionsFromYAML(t *testing.T, source string) *orderedmap.Map[string, *yaml.Node] {
	t.Helper()
	var root yaml.Node
	require.NoError(t, yaml.Unmarshal([]byte(source), &root))
	require.NotEmpty(t, root.Content)
	mapping := root.Content[0]
	require.Equal(t, yaml.MappingNode, mapping.Kind)
	extensions := orderedmap.New[string, *yaml.Node]()
	for i := 0; i+1 < len(mapping.Content); i += 2 {
		key := mapping.Content[i]
		value := mapping.Content[i+1]
		if key != nil {
			extensions.Set(key.Value, value)
		}
	}
	return extensions
}

func TestModelExtensions(t *testing.T) {
	spec := `openapi: "3.1.0"
info:
  title: ext-test
  version: "1.0"
paths:
  /test:
    get:
      parameters:
        - $ref: '#/components/parameters/WithExt'
      responses:
        '200':
          description: ok
components:
  schemas:
    WithScalarExt:
      type: string
      x-stability: stable
      x-since-version: "1.0.0"
    WithObjectExt:
      type: object
      x-metadata:
        team: platform
        priority: high
    NoExt:
      type: integer
  parameters:
    WithExt:
      name: token
      in: header
      schema:
        type: string
      x-custom: param-ext-value
`
	site := pressFromSpec(t, spec)

	findModel := func(typeSlug, name string) *ModelPage {
		for _, m := range site.Models[typeSlug] {
			if m.Name == name {
				return m
			}
		}
		return nil
	}

	t.Run("schema with scalar extensions", func(t *testing.T) {
		m := findModel("schemas", "WithScalarExt")
		require.NotNil(t, m)
		require.Len(t, m.Extensions, 2)
		assert.NotEmpty(t, m.ExtensionsJSON)

		extMap := make(map[string]any)
		for _, e := range m.Extensions {
			extMap[e.Key] = e.Value
		}
		assert.Equal(t, "stable", extMap["stability"])
		assert.Equal(t, "1.0.0", extMap["since-version"])
	})

	t.Run("schema with object-valued extension", func(t *testing.T) {
		m := findModel("schemas", "WithObjectExt")
		require.NotNil(t, m)
		require.Len(t, m.Extensions, 1)
		assert.Equal(t, "metadata", m.Extensions[0].Key)

		obj, ok := m.Extensions[0].Value.(map[string]any)
		require.True(t, ok, "object extension value should be a map")
		assert.Equal(t, "platform", obj["team"])
		assert.Equal(t, "high", obj["priority"])
	})

	t.Run("schema with no extensions", func(t *testing.T) {
		m := findModel("schemas", "NoExt")
		require.NotNil(t, m)
		assert.Nil(t, m.Extensions)
		assert.Empty(t, m.ExtensionsJSON)
	})

	t.Run("parameter with extensions via collectRenderable", func(t *testing.T) {
		m := findModel("parameters", "WithExt")
		require.NotNil(t, m)
		require.Len(t, m.Extensions, 1)
		assert.NotEmpty(t, m.ExtensionsJSON)
		assert.Equal(t, "custom", m.Extensions[0].Key)
		assert.Equal(t, "param-ext-value", m.Extensions[0].Value)
	})
}

func TestCollectMockJSON_DeclaredExamplesKeepNumericText(t *testing.T) {
	const spec = `openapi: 3.1.0
info: {title: Measurements, version: '1'}
paths:
  /samples:
    post:
      parameters:
        - in: query
          name: readings
          schema: {type: array, items: {type: number}}
          example: [2.50]
      requestBody:
        content:
          application/json:
            schema: {$ref: '#/components/schemas/Readings'}
      responses:
        '200':
          description: ok
          content:
            application/json:
              schema: {type: array, items: {type: number}}
              examples:
                sample: {value: [1.0e+3]}
components:
  schemas:
    Readings:
      type: array
      items: {type: number}
      example: [0.1234567890123456789012345]
`
	site := pressFromSpec(t, spec)
	op := site.Operations[0]
	assert.Contains(t, op.Parameters[0].MockJSON, "2.50")
	assert.Contains(t, op.RequestBody.Content[0].MockJSON, "0.1234567890123456789012345")
	assert.Contains(t, op.Responses[0].Content[0].MockJSON, "1.0e+3")
	assert.Contains(t, requireModelPage(t, site, "schemas", "Readings").MockJSON, "0.1234567890123456789012345")

	limited := pressSiteFromSpecWithConfig(t, spec, func(cfg *pressEngineConfig) { cfg.MaxGeneratedMockBytes = 8 })
	assert.Empty(t, limited.Operations[0].RequestBody.Content[0].MockJSON)
	require.NotEmpty(t, limited.Warnings)
	assert.Contains(t, limited.Warnings[0].Message, "generated mock exceeded byte limit")
}

func TestAsyncAPINullableArrayPayload(t *testing.T) {
	spec := append(minimalAsyncAPISpec(), []byte(`components:
  messages:
    alerts:
      payload:
        type: ["null", array]
        items:
          $ref: '#/components/schemas/Alert'
  schemas:
    Alert:
      type: object
      properties:
        title: {type: string}
`)...)
	pp, err := CreatePrintingPressFromBytes(spec, &PrintingPressConfig{})
	require.NoError(t, err)
	site, err := pp.PressModel()
	require.NoError(t, err)
	msg := findModelByName(site.Models["messages"], "alerts")
	require.NotNil(t, msg)
	require.NotNil(t, msg.AsyncAPI)
	require.Len(t, msg.AsyncAPI.Content, 1)
	mt := msg.AsyncAPI.Content[0]
	assert.True(t, mt.IsArray)
	require.NotNil(t, mt.ItemsRef)
	assert.Equal(t, "Alert", mt.ItemsRef.Name)
	assert.Contains(t, mt.ItemsSchemaJSON, "title")
}

func TestCollectJSONMockSkipsUnavailableExamples(t *testing.T) {
	pp := newPressEngine(&pressEngineConfig{})
	schema := &highbase.Schema{Example: &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "fallback"}, Examples: []*yaml.Node{nil}}
	named := orderedmap.New[string, *highbase.Example]()
	named.Set("nil", nil)
	named.Set("empty", &highbase.Example{})
	media := &highv3.MediaType{Examples: named}
	assert.Equal(t, `"fallback"`, pp.collectJSONMock(media, schema, ""))
	schema.Examples = append(schema.Examples, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "sample"})
	assert.Equal(t, `"sample"`, pp.collectJSONMock(media, schema, ""))
	named.Set("first", &highbase.Example{Value: &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!float", Value: "1.20"}})
	named.Set("second", &highbase.Example{Value: schema.Example})
	assert.Equal(t, "1.20", pp.collectJSONMock(media, schema, ""))
}

func TestSortCrossRefIndexUsesSlugForMatchingRoutes(t *testing.T) {
	idx := &CrossRefIndex{ComponentToOps: map[string][]*OperationRef{"schemas/Note": {
		{Method: "POST", Path: "/notes", Slug: "z"},
		{Method: "POST", Path: "/notes", Slug: "a"},
		{Method: "GET", Path: "/notes", Slug: "g"},
		{Method: "POST", Path: "/authors", Slug: "p"},
	}}}
	sortCrossRefIndex(idx)
	var slugs []string
	for _, op := range idx.ComponentToOps["schemas/Note"] {
		slugs = append(slugs, op.Slug)
	}
	assert.Equal(t, []string{"g", "p", "a", "z"}, slugs)
}
