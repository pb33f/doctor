// Copyright 2024-2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io
// SPDX-License-Identifier: Apache-2.0

package printingpress

import (
	"strings"
	"testing"

	ppmodel "github.com/pb33f/doctor/printingpress/model"
	"github.com/pb33f/testify/assert"
)

func TestPrismJSON_WritesPrismTokenClasses(t *testing.T) {
	out := prismJSON(`{"name": "<b>", "count": -1.5, "ok": true, "none": null}`)
	assert.Contains(t, out, `<span class="token property">&#34;name&#34;</span>`)
	assert.Contains(t, out, `<span class="token string">&#34;&lt;b&gt;&#34;</span>`)
	assert.Contains(t, out, `<span class="token number">-1.5</span>`)
	assert.Contains(t, out, `<span class="token boolean">true</span>`)
	assert.Contains(t, out, `<span class="token null keyword">null</span>`)
	assert.Contains(t, out, `<span class="token operator">:</span>`)
	assert.NotContains(t, out, "<b>")
}

func TestCodeViewer_HighlightsJSONAndLeavesOtherLanguagesForTheClient(t *testing.T) {
	c := &contentRenderer{}
	jsonOut := c.codeViewer(`{"a": 1}`, "json", "page")
	assert.Contains(t, jsonOut, `<pp-code-viewer language="json" pretty data-pp-owner="page" data-pp-ssr>`)
	assert.Contains(t, jsonOut, `class="token property"`)

	yamlOut := c.codeViewer("a: <1>", "yaml", "page")
	assert.Contains(t, yamlOut, `language="yaml" data-pp-highlight`)
	assert.Contains(t, yamlOut, `<code>a: &lt;1&gt;</code>`)
}

func TestExampleSelector_SharesActionsAndOmitsOnlyDuplicateMocks(t *testing.T) {
	c := &contentRenderer{}
	opts := exampleOptions{HideLabel: true, ShowExpand: true, ShowVisibilityToggle: true}
	out := c.exampleSelector([]exampleEntry{
		{Key: "Order", JSON: `{"id":1}`},
		{JSON: `{ "id": 1 }`},
	}, opts)
	assert.NotContains(t, out, "<select")
	assert.Equal(t, 1, strings.Count(out, "<pp-code-viewer"))
	assert.Contains(t, out, `<span class="example-language">JSON</span>`)

	out = c.exampleSelector([]exampleEntry{
		{Key: "Names in another order", JSON: `{"a":[{"x":1,"y":2}],"id":1}`},
		{JSON: `{"id":1,"a":[{"y":2,"x":1}]}`},
	}, opts)
	assert.NotContains(t, out, "<select")

	out = c.exampleSelector([]exampleEntry{
		{Key: "Lists keep their order", JSON: `[1,2]`},
		{Key: "Number", JSON: `[2.0,1]`},
		{JSON: `[2,1]`},
	}, opts)
	assert.Equal(t, 3, strings.Count(out, "<pp-code-viewer"))

	out = c.exampleSelector([]exampleEntry{
		{Key: "First & last", JSON: `{"value":"a b"}`},
		{Key: "Same value", JSON: `{"value":"a b"}`, Description: "Another use"},
		{JSON: `{"value":"ab"}`},
	}, opts)
	assert.Equal(t, 3, strings.Count(out, "<pp-code-viewer"))
	assert.Equal(t, 1, strings.Count(out, `data-pp-example-action="copy"`))
	assert.Less(t, strings.Index(out, `class="example-toolbar"`), strings.Index(out, "<pp-code-viewer"))
	assert.Contains(t, out, `<option value="0">First &amp; last Example</option>`)
	assert.Contains(t, out, `<option value="1">Same value Example</option>`)
	assert.Contains(t, out, `<option value="2">Generated example</option>`)
	assert.Contains(t, out, `class="pp-example-desc" data-index="1" hidden`)
}

func TestNameColumnWidth_CountsInlineNamesOnly(t *testing.T) {
	c := &contentRenderer{}
	short := parseContentSchema([]byte(`{"properties":{"id":{"type":"string"},"items":{"type":"array","items":{"$ref":"#/components/schemas/LongNames"}}}}`))
	assert.Equal(t, minCompactNameWidthPx, c.nameColumnWidth(short))

	long := parseContentSchema([]byte(`{"properties":{"id":{"type":"object","properties":{"averyveryverylongname":{"type":"string"}}}}}`))
	assert.Greater(t, c.nameColumnWidth(long), minCompactNameWidthPx)
}

func TestInlineMarkdown_DropsTheParagraph(t *testing.T) {
	c := &contentRenderer{}
	assert.Equal(t, "a <strong>bold</strong> line", c.inlineMarkdown("a **bold** line"))
	assert.Contains(t, c.inlineMarkdown("one\n\ntwo"), "<p>")
}

func TestMediaTypeSelector_WritesEveryBlockAndShowsJSON(t *testing.T) {
	c := &contentRenderer{}
	out := c.mediaTypeSelector([]*ppmodel.MediaTypeInfo{
		{MediaType: "application/xml", SchemaJSON: `{"type":"string"}`, MockXML: "<a/>"},
		{MediaType: "application/json; charset=utf-8", SchemaJSON: `{"type":"string"}`, MockJSON: `"a"`},
	}, mediaTypeOptions{ID: "pp-request-body-content"})

	assert.Contains(t, out, `<pp-media-type-selector id="pp-request-body-content" data-pp-owner="page" data-pp-ssr>`)
	assert.Contains(t, out, `<div class="pp-media-type-block" data-index="0" hidden>`)
	assert.Contains(t, out, `<div class="pp-media-type-block" data-index="1">`)
	assert.Equal(t, 2, strings.Count(out, `<select class="pp-media-type-select"`))
	assert.Contains(t, out, `<option value="0" selected>application/xml</option>`)
	assert.Contains(t, out, `<option value="1" selected>application/json; charset=utf-8</option>`)
}

func TestOperationResponses_GroupsResponsesAndSharesErrors(t *testing.T) {
	c := &contentRenderer{}
	errorRef := &ppmodel.ComponentLink{Name: "Error", ComponentType: "responses", TypeSlug: "responses", Slug: "error"}
	out := c.operationResponses([]*ppmodel.ResponseInfo{
		{StatusCode: "500", Description: "Broken", Ref: errorRef},
		{StatusCode: "200", Description: "Fine", RawJSON: `{"description":"Fine"}`},
		{StatusCode: "404", Description: "Missing", Ref: errorRef},
		{StatusCode: "301", Description: "Moved"},
	}, []*ppmodel.HeaderInfo{{Name: "X-Rate", SchemaType: "integer"}})

	assert.True(t, strings.HasPrefix(out, `<pp-operation-responses id="section-responses" data-nav-label="Responses" data-pp-owner="page" data-pp-ssr>`))
	ok := strings.Index(out, `id="response-200"`)
	moved := strings.Index(out, `id="response-301"`)
	missing := strings.Index(out, `id="response-404"`)
	broken := strings.Index(out, `id="response-500"`)
	assert.True(t, ok < moved && moved < missing && missing < broken, "responses are written in status order")
	assert.Contains(t, out, `data-nav-label="404 Not Found"`)
	assert.Contains(t, out, `<h3>Redirect Responses</h3>`)
	assert.Contains(t, out, `<div id="header-X-Rate">`)
	assert.Contains(t, out, `id="common-error-ref:error"`)
	assert.Contains(t, out, `href="#common-error-ref:error" data-pp-reveal`)
	assert.Contains(t, out, `<pp-raw-viewer-btn id="pp-response-raw-200"`)
}

func TestOperationParameters_WritesRowsAndDrawerExamples(t *testing.T) {
	c := &contentRenderer{}
	out := c.operationParameters([]*ppmodel.ParameterInfo{{
		Name:       "burgerId",
		In:         "path",
		Required:   true,
		SchemaJSON: `{"type":"string","maxLength":10}`,
		MockJSON:   `"big-mac"`,
		Examples:   map[string]string{"zeta": `"z"`, "alpha": `"</template>"`},
		RawJSON:    `{"name":"burgerId"}`,
	}})

	assert.Contains(t, out, `<pp-operation-parameters id="pp-operation-parameters" data-pp-owner="page" data-pp-ssr>`)
	assert.Contains(t, out, `<span class="required-badge">req</span>`)
	assert.Contains(t, out, `<span class="param-type">string</span>`)
	assert.Contains(t, out, `<span class="constraint-label">maxLength:</span>`)
	assert.Contains(t, out, `<wa-icon class="param-in-icon" name="signpost">`)
	assert.Contains(t, out, `title="burgerId (path)"`)
	assert.Contains(t, out, `<option value="0">alpha</option><option value="1">zeta</option><option value="2">Example</option>`)
	assert.Contains(t, out, `data-key="alpha">&#34;&lt;/template&gt;&#34;</template>`)
}

func TestCurlCommand_WritesEveryVariant(t *testing.T) {
	out := curlCommand(`[{"label":"Prod","command":"curl https://a"},{"label":"","command":"curl https://b"}]`)
	assert.Contains(t, out, `<select class="pp-curl-select" aria-label="cURL variant"><option value="0">Prod</option><option value="1">Variant 2</option></select>`)
	assert.Contains(t, out, `data-index="0" data-pp-owner="pp-curl-command" data-pp-ssr><button type="button" class="pp-terminal-example__copy">copy</button><pre>curl https://a</pre>`)
	assert.Contains(t, out, `data-index="1" hidden data-pp-owner="pp-curl-command"`)

	single := curlCommand(`[{"label":"Prod","command":"curl https://a"}]`)
	assert.NotContains(t, single, "pp-curl-select")
	assert.Empty(t, curlCommand("not json"))
}

func TestOperationCallbacks_WritesOperationsAndResponses(t *testing.T) {
	c := &contentRenderer{}
	out := c.operationCallbacks([]*ppmodel.CallbackInfo{{
		Name: "onDone",
		Operations: []*ppmodel.CallbackOperationInfo{{
			Expression: "{$request.body#/url}",
			Method:     "post",
			Responses:  []*ppmodel.ResponseInfo{{StatusCode: "204", Description: "Got **it**"}},
		}},
	}})

	assert.Contains(t, out, `<pp-operation-callbacks id="pp-operation-callbacks" data-pp-owner="page" data-pp-ssr>`)
	assert.Contains(t, out, `<pp-http-method method="post" data-pp-owner="pp-operation-callbacks" data-pp-ssr>`)
	assert.Contains(t, out, `<span class="callback-expression">{$request.body#/url}</span>`)
	assert.Contains(t, out, `<span class="callback-response-code">No Content</span>`)
	assert.Contains(t, out, `<span class="callback-response-desc pp-markdown-inline">Got <strong>it</strong></span>`)
}

func TestOperationContent_LeavesEmptySectionsEmpty(t *testing.T) {
	c := &contentRenderer{}
	content := c.operationContent(&ppmodel.OperationPage{})
	assert.Equal(t, ppmodel.OperationContent{}, *content)
}

func TestCrossRefs_WritesListsAsRefListDrawsThem(t *testing.T) {
	c := &contentRenderer{}
	ops := make([]*ppmodel.OperationRef, 0, 21)
	for i := 0; i < 21; i++ {
		ops = append(ops, &ppmodel.OperationRef{Method: []string{"post", "get"}[i%2], Path: "/a/{id}", Slug: "op"})
	}
	ops[0].OperationID = "makeThing"
	out := c.crossRefs(&ppmodel.ModelCrossRefs{
		UsedByOperations: ops,
		UsesModels:       []*ppmodel.ComponentRef{{Name: "Pet", ComponentType: "schemas", TypeSlug: "schemas", Slug: "pet"}},
	}, `{"a":1}`, 240)

	assert.Contains(t, out, `<pp-cross-refs refs-json="{&#34;a&#34;:1}" style="display:block;min-height:240px;" data-pp-owner="page" data-pp-ssr>`)
	assert.Contains(t, out, `<pp-ref-list type="operations" heading="Consumed By" data-pp-owner="pp-cross-refs" data-pp-ssr><h2>Consumed By</h2>`)
	assert.Contains(t, out, `<option value="">All methods</option><option value="GET">GET</option><option value="POST">POST</option>`)
	assert.Contains(t, out, `<div class="pp-paginator__bar"><div>`)
	assert.Contains(t, out, `Page <strong class="current-page">1</strong> of <strong class="total-pages">2</strong>`)
	assert.Contains(t, out, `Consumed By 1 - 20 of <strong class="total"><wa-format-number value="21">`)
	assert.Equal(t, 20, strings.Count(out, `class="operation-ref-row"`))
	assert.Contains(t, out, `<span class="operation-ref-title"`)
	assert.Contains(t, out, `<pp-http-method method="get" tiny data-pp-owner="pp-ref-list" data-pp-ssr>`)
	assert.Contains(t, out, `<h2>References</h2>`)
	assert.Contains(t, out, `<div class="pp-paginator__bar hide">`)
	assert.Contains(t, out, `href="models/schemas/pet.html"><span aria-hidden="true">➜</span> Pet</a>`)
	assert.Empty(t, c.crossRefs(&ppmodel.ModelCrossRefs{}, "", 240))
}

func TestSecurityScheme_WritesPropertiesAndFlowsInOrder(t *testing.T) {
	out := securityScheme(`{"type":"oauth2","flows":{"password":{"tokenUrl":"https://t.example.com","scopes":{"write":"Write","read":"Read"}},"implicit":{"authorizationUrl":"https://a.example.com","scopes":{}}}}`)
	assert.Contains(t, out, `<pp-security-scheme id="pp-model-security-scheme" data-pp-owner="page" data-pp-ssr>`)
	assert.Contains(t, out, `<wa-icon name="key" class="type-icon"></wa-icon><span class="prop-type pp-caps">oauth2</span>`)
	password := strings.Index(out, `<div class="flow-heading">Password</div>`)
	implicit := strings.Index(out, `<div class="flow-heading">Implicit</div>`)
	assert.True(t, password >= 0 && password < implicit, "flows keep the order the spec has")
	assert.Less(t, strings.Index(out, `>write<`), strings.Index(out, `>read<`))
	assert.Equal(t, 1, strings.Count(out, `class="scopes-section"`))

	apiKey := securityScheme(`{"type":"apiKey","name":"X-Key","in":"header"}`)
	assert.Contains(t, apiKey, `name="envelope"`)
	assert.Contains(t, apiKey, `<span class="prop-name">in</span></div><div class="prop-type-col"><span class="prop-type">header</span>`)
}

func TestHeaderEntry_UsesTheStoredJSONValues(t *testing.T) {
	c := &contentRenderer{}
	// The collector stores header examples, defaults and enum values as JSON.
	out := c.headerEntry(&ppmodel.HeaderInfo{Name: "Cache-Control", SchemaType: "string", Example: `"no-store"`, Enum: []string{`"no-store"`}, Default: "plain"}, "page")
	assert.Contains(t, out, `<span class="constraint-value">&#34;no-store&#34;</span>`)
	assert.Contains(t, out, `<span class="enum-value">&#34;no-store&#34;</span>`)
	assert.Contains(t, out, `&#34;plain&#34;`, "a value that is not JSON is a string")
	assert.NotContains(t, out, `\&#34;`, "no value is encoded twice")
}

func TestOperationResponses_RangesAndDefault(t *testing.T) {
	c := &contentRenderer{}
	shared := []*ppmodel.MediaTypeInfo{{MediaType: "application/json", SchemaRef: &ppmodel.ComponentLink{Name: "Problem", Slug: "problem"}}}
	out := c.operationResponses([]*ppmodel.ResponseInfo{
		{StatusCode: "default", Content: shared},
		{StatusCode: "4XX", Content: shared},
		{StatusCode: "3xx"},
		{StatusCode: "5xX"},
		{StatusCode: "2XX"},
		{StatusCode: "404", Content: shared},
		{StatusCode: "200"},
	}, nil)
	for _, s := range []string{`id="response-200"`, `id="response-2XX"`, "Redirect Responses", `id="response-3xx"`, "Error Responses", `id="common-error-schema:problem"`, `id="response-404"`, `id="response-4XX"`, `id="response-5xX"`, `id="response-default"`} {
		_, rest, found := strings.Cut(out, s)
		if !assert.True(t, found, "missing or out of order: %s", s) {
			return
		}
		out = rest
	}
}

func TestOperationResponses_RangeColors(t *testing.T) {
	assert.Equal(t, "status-ok", statusColorClass("2xx"))
	assert.Equal(t, "status-warn", statusColorClass("4XX"))
	assert.Equal(t, "status-error", statusColorClass("5xx"))
	assert.Equal(t, "status-error", statusColorClass("default"))
}

func TestMediaTypeExamples_KeepLanguageAndUnicodeWithoutAMock(t *testing.T) {
	c := &contentRenderer{}
	site := pressFromSpec(t, `openapi: 3.1.0
info: {title: Notes, version: '1'}
paths:
  /notes:
    post:
      requestBody:
        content:
          application/xml:
            schema: {type: string}
            example: '<note>café 日本</note>'
          application/x-yaml:
            schema: {type: string}
            examples:
              sample:
                value: 'note: café 日本'
      responses:
        "204": {description: done}
`)
	out := c.operationContent(site.Operations[0]).RequestBody
	assert.Contains(t, out, `<pre class="language-xml"><code>&lt;note&gt;café 日本&lt;/note&gt;</code>`)
	assert.Contains(t, out, `<pre class="language-yaml"><code>note: café 日本</code>`)
	assert.Contains(t, c.codeViewer("<note>café 日本 12</note>", "json", "page"), `<code>&lt;note&gt;café 日本 12&lt;/note&gt;</code>`)
}

func TestSpecLinks_UseTheTemplateURLPolicy(t *testing.T) {
	c := &contentRenderer{}
	for _, tc := range []struct{ raw, href string }{
		{"javascript:example", "#"},
		{" \tVBscript:example", "#"},
		{"data:text/plain,example", "#"},
		{"https://example.org/?a=1&b=2", "https://example.org/?a=1&amp;b=2"},
	} {
		for _, out := range []string{securityURLProperty("token", tc.raw), c.modelExample(&contentSchema{ExternalValue: tc.raw}, "page")} {
			assert.Contains(t, out, `href="`+tc.href+`"`)
		}
	}
}

func TestExtensionValue_UsesJSONDecimalFormat(t *testing.T) {
	assert.Contains(t, (&contentRenderer{}).extensionValue(1250000.5), ">1250000.5<")
}

func TestMediaTypeSelectorSplitsOnlyForVisibleExamples(t *testing.T) {
	c := &contentRenderer{}
	for _, name := range []string{"application/xml", "application/yaml"} {
		mt := &ppmodel.MediaTypeInfo{MediaType: name, SchemaJSON: `{"type":"object","properties":{"id":{"type":"string"}}}`, MockJSON: `{"id":"A"}`}
		for _, examples := range []map[string]string{nil, {"unavailable": ""}} {
			mt.Examples = examples
			out := c.mediaTypeSelector([]*ppmodel.MediaTypeInfo{mt}, mediaTypeOptions{})
			assert.NotContains(t, out, "schema-example-pane")
			assert.Contains(t, out, "id")
		}
		mt.Examples = map[string]string{"sample": "A"}
		assert.Contains(t, c.mediaTypeSelector([]*ppmodel.MediaTypeInfo{mt}, mediaTypeOptions{}), "schema-example-pane")
	}
}

func TestNullableArrayRendersItemLinkAndInlineProperties(t *testing.T) {
	c := &contentRenderer{refs: map[string]*ppmodel.ModelPage{"#/components/schemas/Item": {Name: "Item", Slug: "item", TypeSlug: "schemas"}}}
	items := parseContentSchema([]byte(`{"type":["null","array"],"items":{"$ref":"#/components/schemas/Item"}}`))
	assert.Equal(t, "Array<Item>", deriveSchemaType(items))
	out := c.schemaType(items, "page")
	assert.Contains(t, out, "Array&lt;")
	assert.Contains(t, out, "models/schemas/item.html")
	inline := parseContentSchema([]byte(`{"type":["array","null"],"items":{"type":"object","properties":{"bar":{"type":"string"}}}}`))
	assert.Contains(t, c.schemaPropertiesBody(inline), "bar")
	assert.False(t, contentSchemaType{"string", "array", "null"}.Is("array"))
}
