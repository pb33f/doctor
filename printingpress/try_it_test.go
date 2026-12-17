// Copyright 2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io
// SPDX-License-Identifier: Apache-2.0

package printingpress

import (
	"encoding/json"
	"html"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pb33f/doctor/printingpress/model"
	"github.com/pb33f/testify/require"
)

func TestTryItOperation(t *testing.T) {
	const spec = `openapi: 3.1.0
info: {title: Parcel desk, version: '1'}
servers:
  - url: https://api.example.org/v1
paths:
  /parcels/{code}:
    parameters:
      - name: code
        in: path
        required: true
        schema: {type: string}
    post:
      operationId: shipParcel
      summary: Ship a parcel
      parameters:
        - name: tags
          in: query
          explode: false
          schema: {type: array, items: {type: string}}
          example: [one, two]
      requestBody:
        required: true
        content:
          application/json:
            schema: {type: object}
            example: {memo: '"><img src=x>'}
      responses:
        "200": {description: ok, content: {application/json: {schema: {type: object}, example: {tracking: "Z12"}}}}
        "201": {description: created, content: {application/json: {schema: {type: object}, example: {tracking: "X03"}}}}
webhooks:
  delivery:
    post:
      operationId: delivery
      responses:
        "202": {description: ok}
`
	for _, enabled := range []bool{false, true} {
		dir := t.TempDir()
		press, err := CreatePrintingPressFromBytes([]byte(spec), &PrintingPressConfig{OutputDir: dir, TryIt: enabled})
		require.NoError(t, err)
		_, err = press.PrintHTML()
		require.NoError(t, err)
		site, err := press.PressModel()
		require.NoError(t, err)
		require.Len(t, site.Operations, 1)
		require.Len(t, site.Webhooks, 1)
		readPage := func(slug string) string {
			page, err := os.ReadFile(filepath.Join(dir, "operations", slug+".html"))
			require.NoError(t, err)
			return string(page)
		}
		require.NotContains(t, readPage(site.Webhooks[0].Slug), "<pp-try-it")
		page := readPage(site.Operations[0].Slug)
		// Paths must wrap within the space left by the method and optional action.
		require.Contains(t, page, `<pp-render-operation-path path="/parcels/{code}" data-pp-owner="page" data-pp-ssr>`)
		_, after, found := strings.Cut(page, `<pp-try-it data-operation="`)
		require.Equal(t, enabled, found)
		if !enabled {
			continue
		}
		raw, _, ok := strings.Cut(after, `"`)
		require.True(t, ok)
		require.NotContains(t, raw, "<img")
		var op tryOperation
		require.NoError(t, json.Unmarshal([]byte(html.UnescapeString(raw)), &op))
		require.Equal(t, "/v1", op.BasePath)
		require.Equal(t, "shipParcel", op.ID)
		require.Equal(t, "Ship a parcel", op.Summary)
		require.NotNil(t, op.Example)
		require.Equal(t, "200", op.Example.Status)
		require.JSONEq(t, `{"tracking":"Z12"}`, op.Example.JSON)
		require.Equal(t, "POST", op.Method)
		require.Equal(t, "/parcels/{code}", op.Path)
		require.Equal(t, "application/json", op.Accept)
		require.True(t, op.BodyRequired)
		require.Len(t, op.Bodies, 1)
		require.JSONEq(t, `{"memo":"\"><img src=x>"}`, op.Bodies[0].Examples["Example"])
		require.Len(t, op.Parameters, 2)
		for _, p := range op.Parameters {
			if p.In == "query" {
				require.NotNil(t, p.Explode)
				require.False(t, *p.Explode)
				require.JSONEq(t, `["one","two"]`, p.Example)
			} else {
				require.Equal(t, "code", p.Name)
				require.True(t, p.Required)
			}
		}
	}
}

func TestTryItCarriesSchemaLinksAfterSuccess(t *testing.T) {
	const spec = `openapi: 3.1.0
info: {title: Dispatch, version: '1'}
paths:
  /parcels:
    post:
      operationId: postParcels
      parameters: [{$ref: '#/components/parameters/Depot'}]
      requestBody: {$ref: '#/components/requestBodies/Shipment'}
      responses:
        '200':
          description: accepted
          content:
            application/json:
              schema: {$ref: '#/components/schemas/Parcel'}
        '204': {description: no content}
        '400': {$ref: '#/components/responses/Invalid'}
        default:
          description: other failure
          content:
            application/json:
              schema: {type: object, properties: {message: {type: string}}}
components:
  requestBodies:
    Shipment:
      content:
        application/json:
          schema: {type: array, items: {$ref: '#/components/schemas/Parcel'}}
        application/xml:
          schema: {$ref: '#/components/schemas/Parcel'}
  parameters:
    Depot: {name: depot, in: query, schema: {type: string}}
  schemas:
    Parcel: {type: object, properties: {code: {type: string}}}
    Problem: {type: object, properties: {detail: {type: string}}}
  responses:
    Invalid:
      description: invalid input
      content:
        application/problem+json:
          schema: {$ref: '#/components/schemas/Problem'}
`
	press, err := CreatePrintingPressFromBytes([]byte(spec), &PrintingPressConfig{TryIt: true})
	require.NoError(t, err)
	site, err := press.PressModel()
	require.NoError(t, err)
	require.Len(t, site.Operations, 1)
	var op tryOperation
	require.NoError(t, json.Unmarshal([]byte(tryItJSON(site.Operations[0], site.Root, contentRefIndex(site))), &op))
	require.Len(t, op.Parameters, 1)
	require.NotNil(t, op.Parameters[0].Ref)
	require.Equal(t, "Depot", op.Parameters[0].Ref.Name)
	require.Len(t, op.Bodies, 2)
	require.NotNil(t, op.Bodies[0].ItemsRef)
	require.Equal(t, "Parcel", op.Bodies[0].ItemsRef.Name)
	require.NotNil(t, op.Bodies[1].SchemaRef)
	require.Equal(t, "parcel", op.Bodies[1].SchemaRef.Slug)
	require.Len(t, op.Responses, 4)
	require.Len(t, op.Responses[0].Content, 1)
	require.NotNil(t, op.Responses[0].Content[0].SchemaRef)
	require.Equal(t, "Parcel", op.Responses[0].Content[0].SchemaRef.Name)
	require.Empty(t, op.Responses[0].Content[0].SchemaJSON)
	require.Equal(t, "204", op.Responses[1].Status)
	require.Empty(t, op.Responses[1].Content)
	require.Equal(t, "400", op.Responses[2].Status)
	require.Len(t, op.Responses[2].Content, 1)
	problem := op.Responses[2].Content[0]
	require.Equal(t, "application/problem+json", problem.MediaType)
	require.NotNil(t, problem.SchemaRef)
	require.Equal(t, "Problem", problem.SchemaRef.Name)
	require.Empty(t, problem.SchemaJSON)
	require.Len(t, op.Responses[3].Content, 1)
	require.JSONEq(t, `{"type":"object","properties":{"message":{"type":"string"}}}`, op.Responses[3].Content[0].SchemaJSON)
}

func TestTryItRebuildsCachedOperations(t *testing.T) {
	cfg := &AggregatePrintingPressConfig{}
	before := aggregateEntryConfigHash(cfg)
	cfg.TryIt = true
	require.NotEqual(t, before, aggregateEntryConfigHash(cfg))
}

func TestTryItServerPathPrecedence(t *testing.T) {
	const spec = `openapi: 3.1.0
info: {title: Parcel desk, version: '1'}
servers: [{url: /v1}]
paths:
  /orders:
    servers:
      - url: https://api.example.org/{region}/v2
        variables:
          region: {default: east}
    post:
      operationId: createOrder
      responses:
        '201': {description: created}
    get:
      operationId: listOrders
      servers: [{url: /v3}]
      responses:
        '200': {description: ok}
`
	press, err := CreatePrintingPressFromBytes([]byte(spec), &PrintingPressConfig{OutputDir: t.TempDir(), TryIt: true})
	require.NoError(t, err)
	site, err := press.PressModel()
	require.NoError(t, err)
	require.Len(t, site.Operations, 2)
	for _, page := range site.Operations {
		var op tryOperation
		require.NoError(t, json.Unmarshal([]byte(tryItJSON(page, site.Root, contentRefIndex(site))), &op))
		require.Nil(t, op.Example)
		if page.Method == "POST" {
			require.Equal(t, "/east/v2", op.BasePath)
		} else {
			require.Equal(t, "/v3", op.BasePath)
		}
	}
}

func TestTryItPrefersDocumentedSuccessExamples(t *testing.T) {
	for _, media := range []string{"application/json", "application/json; charset=utf-8", "application/vnd.example+json; charset=utf-8"} {
		t.Run(media, func(t *testing.T) {
			site := pressFromSpec(t, `openapi: 3.1.0
info: {title: Parcels, version: '1'}
paths:
  /parcels:
    post:
      responses:
        '200':
          description: empty
          content:
            text/plain: {example: plain}
        '201':
          description: created
          content:
            '`+media+`': {example: {number: 42}}
        '400':
          description: invalid
          content:
            application/json: {example: {message: invalid}}
`)
			var op tryOperation
			require.NoError(t, json.Unmarshal([]byte(tryItJSON(site.Operations[0], site.Root, contentRefIndex(site))), &op))
			require.Equal(t, media, op.Accept)
			require.NotNil(t, op.Example)
			require.Equal(t, "201", op.Example.Status)
			require.JSONEq(t, `{"number":42}`, op.Example.JSON)
			require.Len(t, op.Responses, 3)
		})
	}
}

func TestTryItKeepsNumberLexemesFromSource(t *testing.T) {
	const values = `[2.50,1.0,1.0e+3,0.1234567890123456789012345,18446744073709551616,-0,"2.50"]`
	for _, tc := range []struct{ name, spec string }{
		{"yaml", `openapi: 3.1.0
info: {title: Numbers, version: '1'}
paths:
  /items:
    post:
      parameters:
        - name: value
          in: query
          schema: {type: number, minimum: 0.1234567890123456789012345, default: 2.50, enum: ` + values + `}
          example: 1.0e+3
      requestBody:
        content:
          application/json:
            schema: {type: array, items: {type: number, example: 0.1234567890123456789012345}}
            examples:
              sample: {value: ` + values + `}
      responses:
        '201':
          description: created
          content:
            application/json:
              example: ` + values + `
`},
		{"json", `{"openapi":"3.1.0","info":{"title":"Numbers","version":"1"},"paths":{"/items":{"post":{
		"parameters":[{"name":"value","in":"query","schema":{"type":"number","minimum":0.1234567890123456789012345,"default":2.50,"enum":` + values + `},"example":1.0e+3}],
		"requestBody":{"content":{"application/json":{"schema":{"type":"array","items":{"type":"number","example":0.1234567890123456789012345}},"examples":{"sample":{"value":` + values + `}}}}},
		"responses":{"201":{"description":"created","content":{"application/json":{"example":` + values + `}}}}
		}}}}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			site := pressFromSpec(t, tc.spec)
			page := site.Operations[0]
			var op tryOperation
			require.NoError(t, json.Unmarshal([]byte(tryItJSON(page, site.Root, contentRefIndex(site))), &op))
			require.Len(t, op.Parameters, 1)
			require.Contains(t, op.Parameters[0].Schema, `"default":2.50`)
			require.Contains(t, op.Parameters[0].Schema, `"minimum":0.1234567890123456789012345`)
			require.Contains(t, op.Parameters[0].Schema, `"enum":`+values)
			require.Equal(t, "1.0e+3", op.Parameters[0].Example)
			require.Len(t, op.Bodies, 1)
			require.Contains(t, op.Bodies[0].SchemaJSON, `"example":0.1234567890123456789012345`)
			require.Equal(t, values, jsStringify([]byte(op.Bodies[0].Examples["sample"])))
			require.NotNil(t, op.Example)
			require.Equal(t, values, jsStringify([]byte(op.Example.JSON)))
			require.Contains(t, page.SchemaJSON, `"enum":`+values)
			require.Contains(t, page.CurlJSON, "?value=1.0e%2B3")
		})
	}
}

func TestTryItOmitsReservedHeadersAndRecognizesFormMediaTypes(t *testing.T) {
	site := pressFromSpec(t, `openapi: 3.1.0
info: {title: Notes, version: '1'}
paths:
  /notes:
    post:
      parameters:
        - {in: header, name: ACCEPT, schema: {type: string}}
        - {in: header, name: content-Type, schema: {type: string}}
        - {in: header, name: Authorization, schema: {type: string}}
        - {in: header, name: X-Label, schema: {type: string}}
        - {in: query, name: accept, schema: {type: string}}
      requestBody:
        content:
          'Multipart/Form-Data; charset=utf-8':
            schema: {type: object, properties: {name: {type: string}}}
      responses:
        '201': {description: created}
`)
	var op tryOperation
	require.NoError(t, json.Unmarshal([]byte(tryItJSON(site.Operations[0], site.Root, contentRefIndex(site))), &op))
	require.Len(t, op.Parameters, 2)
	require.Equal(t, "X-Label", op.Parameters[0].Name)
	require.Equal(t, "query", op.Parameters[1].In)
	require.Len(t, op.Bodies, 1)
	require.Contains(t, op.Bodies[0].FormSchema, `"name"`)
	require.Empty(t, op.Bodies[0].SchemaJSON)
}

func TestTryItFileAndObjectControlsFollowReferences(t *testing.T) {
	site := pressFromSpec(t, `openapi: 3.1.0
info: {title: Attachments, version: '1'}
paths:
  /attachments:
    post:
      requestBody:
        content:
          text/plain:
            schema: {$ref: '#/components/schemas/File'}
          multipart/form-data:
            schema:
              type: object
              required: [meta]
              properties:
                meta: {$ref: '#/components/schemas/Metadata', description: 'Caption'}
                file: {$ref: '#/components/schemas/File'}
      responses:
        '201': {description: uploaded}
components:
  schemas:
    File: {type: string, format: binary}
    Metadata: {type: object, description: 'Notes', properties: {title: {type: string}}}
`)
	var op tryOperation
	require.NoError(t, json.Unmarshal([]byte(tryItJSON(site.Operations[0], site.Root, contentRefIndex(site))), &op))
	require.Len(t, op.Bodies, 2)
	for _, body := range op.Bodies {
		switch body.MediaType {
		case "text/plain":
			require.NotNil(t, body.SchemaRef)
			require.Contains(t, body.SchemaJSON, "binary")
		case "multipart/form-data":
			s := parseContentSchema([]byte(body.FormSchema))
			require.NotNil(t, s)
			require.Len(t, s.Properties, 2)
			for _, field := range s.Properties {
				switch field.Name {
				case "meta":
					require.Equal(t, "object", field.Schema.Type[0])
					require.Equal(t, "Caption", field.Schema.Description)
				case "file":
					require.Equal(t, "binary", field.Schema.Format)
					require.Equal(t, "#/components/schemas/File", field.Schema.Ref)
				default:
					t.Fatalf("unexpected field %q", field.Name)
				}
			}
		default:
			t.Fatalf("unexpected representation %q", body.MediaType)
		}
	}
}

func TestTryItMultipartFileListsAndConstraints(t *testing.T) {
	site := pressFromSpec(t, `openapi: 3.1.0
info: {title: Attachments, version: '1'}
paths:
  /attachments:
    post:
      requestBody:
        content:
          multipart/form-data:
            schema:
              allOf:
                - $ref: '#/components/schemas/Batch'
                - type: object
                  required: [files, caption]
                  properties:
                    files: {description: Attach the source files.}
                    caption: {$ref: '#/components/schemas/Caption', maxLength: 40}
                    count: {$ref: '#/components/schemas/Count'}
      responses:
        '201': {description: Uploaded}
components:
  schemas:
    Batch:
      type: object
      required: [files]
      properties:
        files: {$ref: '#/components/schemas/FileList'}
        receipts: {type: array, items: {$ref: '#/components/schemas/File'}}
    FileList: {type: array, items: {type: string, format: binary}}
    File: {type: string, format: binary}
    Caption: {type: string, minLength: 2, maxLength: 80}
    Count: {type: integer, minimum: 0, maximum: 5}
`)
	var op tryOperation
	require.NoError(t, json.Unmarshal([]byte(tryItJSON(site.Operations[0], site.Root, contentRefIndex(site))), &op))
	require.Len(t, op.Bodies, 1)
	form := parseContentSchema([]byte(op.Bodies[0].FormSchema))
	require.Len(t, form.Properties, 4)
	require.Equal(t, map[string]bool{"files": true, "caption": true}, form.RequiredNames())
	for i, name := range []string{"files", "receipts", "caption", "count"} {
		require.Equal(t, name, form.Properties[i].Name)
	}
	require.Equal(t, "Attach the source files.", form.Properties[0].Schema.Description)
	require.Equal(t, "#/components/schemas/FileList", form.Properties[0].Schema.Ref)
	for _, field := range form.Properties[:2] {
		require.True(t, field.Schema.Type.Is("array"))
		require.NotNil(t, field.Schema.Items())
		require.Equal(t, "binary", field.Schema.Items().Format)
	}
	require.Equal(t, "2", string(form.Properties[2].Schema.MinLength))
	require.Equal(t, "40", string(form.Properties[2].Schema.MaxLength))
	require.Equal(t, "0", string(form.Properties[3].Schema.Minimum))
	require.Equal(t, "5", string(form.Properties[3].Schema.Maximum))
}

func TestTryItFormReferenceChainsEscapesAndCycles(t *testing.T) {
	refs := contentRefIndex(&model.Site{Models: map[string][]*model.ModelPage{"schemas": {
		{ComponentType: "schemas", Name: "File / entry", TypeSlug: "schemas", Slug: "file-entry", SchemaJSON: `{"$ref":"#/components/schemas/Binary"}`},
		{ComponentType: "schemas", Name: "Binary", SchemaJSON: `{"type":"string","format":"binary"}`},
		{ComponentType: "schemas", Name: "Cycle", SchemaJSON: `{"$ref":"#/components/schemas/Cycle"}`},
	}}})
	const ref = "#/components/schemas/File%20~1%20entry"
	renderer := &contentRenderer{refs: refs}
	_, href, ok := renderer.refLink(ref)
	require.True(t, ok)
	require.Contains(t, href, "models/schemas/file-entry.html")
	form := parseContentSchema([]byte(tryFormSchema(`{"properties":{"file":{"$ref":"#/components/schemas/File%20~1%20entry"},"loop":{"$ref":"#/components/schemas/Cycle"}}}`, refs)))
	require.Len(t, form.Properties, 2)
	require.Equal(t, ref, form.Properties[0].Schema.Ref)
	require.Equal(t, "binary", form.Properties[0].Schema.Format)
	require.Equal(t, "#/components/schemas/Cycle", form.Properties[1].Schema.Ref)
}

func TestTryFormFieldWithTwoComponentReferences(t *testing.T) {
	const source = `{"allOf":[{"properties":{"files":{"$ref":"#/components/schemas/Hint"}}},{"properties":{"files":{"$ref":"#/components/schemas/Files"}}}]}`
	form := tryFormSchema(source, map[string]*model.ModelPage{
		"#/components/schemas/Hint":  {SchemaJSON: `{"description":"Attach documents."}`},
		"#/components/schemas/Files": {SchemaJSON: `{"type":"array","items":{"type":"string","format":"binary"}}`},
	})
	props := parseContentSchema([]byte(form)).Properties
	require.Len(t, props, 1)
	files := props[0].Schema
	require.Equal(t, "Attach documents.", files.Description)
	require.True(t, files.Type.Is("array"))
	require.NotNil(t, files.Items())
	require.Equal(t, "binary", files.Items().Format)
}
