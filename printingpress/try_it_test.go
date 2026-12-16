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
		require.NoError(t, json.Unmarshal([]byte(tryItJSON(page, site.Root)), &op))
		require.Nil(t, op.Example)
		if page.Method == "POST" {
			require.Equal(t, "/east/v2", op.BasePath)
		} else {
			require.Equal(t, "/v3", op.BasePath)
		}
	}
}
