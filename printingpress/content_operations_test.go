// Copyright 2024-2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io
// SPDX-License-Identifier: Apache-2.0

package printingpress

import (
	"bytes"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	ppmodel "github.com/pb33f/doctor/printingpress/model"
	"github.com/pb33f/testify/assert"
	"github.com/pb33f/testify/require"
)

const embedBurgerSpec = `openapi: 3.1.0
info:
  title: Burgers
  version: "1.0"
paths:
  /burgers/{burgerId}:
    parameters:
      - $ref: '#/components/parameters/BurgerId'
    get:
      operationId: getBurger
      summary: Get one burger
      responses:
        "200":
          description: The burger.
  /burgers:
    post:
      operationId: createBurger
      summary: Create a burger
      parameters:
        - name: dryRun
          in: query
          description: Check the burger without saving it.
          schema:
            type: boolean
      requestBody:
        $ref: '#/components/requestBodies/NewBurger'
      responses:
        "201":
          description: The burger was made.
        "400":
          $ref: '#/components/responses/Problem'
    get:
      operationId: listBurgers
      summary: List burgers
      responses:
        "200":
          description: The burgers.
components:
  parameters:
    BurgerId:
      name: burgerId
      in: path
      required: true
      schema:
        type: [string, "null"]
  requestBodies:
    NewBurger:
      required: true
      content:
        application/json:
          schema:
            type: object
  responses:
    Problem:
      description: The request was not valid.
`

const embedDrinkSpec = `openapi: 3.1.0
info:
  title: Drinks
  version: "1.0"
paths:
  /drinks:
    get:
      operationId: listBurgers
      summary: List drinks that go with burgers
      responses:
        "200":
          description: The drinks.
`

const embedPage = "---\ntitle: Embeds\n---\n# Embeds\n\n" +
	"{{< operation \"createBurger\" >}}\n\n" +
	"{{< operation service=\"drinks\" id=\"listBurgers\" >}}\n\n" +
	"{{< operation id=\"getBurger\" >}}\n\n" +
	"{{< operation id=\"listBurgers\" >}}\n\n" +
	"{{< operation id=\"noSuchThing\" >}}\n\n" +
	"{{< operation service=\"teas\" id=\"getBurger\" >}}\n"

func TestOperationEmbed_DocsSite(t *testing.T) {
	root := t.TempDir()
	writeAggregateSpecDocument(t, root, "services/burgers/openapi.yaml", embedBurgerSpec)
	writeAggregateSpecDocument(t, root, "services/drinks/openapi.yaml", embedDrinkSpec)
	writeFile(t, filepath.Join(root, "docs", "guides", "embeds.md"), embedPage)

	var logs bytes.Buffer
	_, outputDir := buildDocsSiteFixture(t, root, &AggregatePrintingPressConfig{
		SiteKind: ppmodel.SiteKindDocs,
		Logger:   slog.New(slog.NewTextHandler(&logs, nil)),
	})

	const pagePath = "guides/embeds.html"
	page := readOutput(t, outputDir, pagePath)
	assert.Contains(t, page, `<pp-http-method method="POST" data-pp-owner="page" data-pp-ssr>`, "the method is drawn as the operation page draws it")
	assert.Contains(t, page, `<pp-render-operation-path path="/burgers"`)
	assert.Contains(t, page, `<p class="pp-operation-embed-summary">Create a burger</p>`)
	assert.Contains(t, page, `<code>dryRun</code>`)
	assert.Contains(t, page, `<td>query</td><td>boolean</td><td>Check the burger without saving it.</td>`)
	assert.Contains(t, page, `<code>application/json</code>`, "a request body $ref is followed")
	assert.Contains(t, page, `>400</code> The request was not valid.`, "a response $ref is followed")
	assert.Contains(t, page, `<code>burgerId</code> <span class="pp-operation-embed-required">required</span></td><td>path</td><td>string</td>`, "path-level parameters are merged in")
	assert.Contains(t, page, `List drinks that go with burgers`, "service= picks the API")
	assert.NotContains(t, page, "PPSHORTCODE")

	// Every embed links to a page that exists, from this page.
	links := regexp.MustCompile(`<a class="pp-operation-embed-path" href="([^"]+)"`).FindAllStringSubmatch(page, -1)
	require.Len(t, links, 3)
	for _, link := range links {
		assert.Regexp(t, `^\.\./services/`, link[1], "the link is relative to the page")
		_, err := os.Stat(filepath.Join(outputDir, filepath.FromSlash(resolvePageHref(page, pagePath, link[1]))))
		assert.NoError(t, err, "the operation page %s exists", link[1])
	}
	assert.Contains(t, links[0][1], "/operations/create-burger.html")

	// A missing or ambiguous operation shows a short error, and the page builds.
	assert.Contains(t, page, `<div class="pp-shortcode-error pp-operation-embed-missing" role="note">operation &#34;listBurgers&#34; is in more than one API`)
	assert.Contains(t, page, `operation &#34;noSuchThing&#34; not found in this site&#39;s API reference`)
	assert.Contains(t, page, `this site has no API named &#34;teas&#34;`)
	warnings := logs.String()
	assert.Contains(t, warnings, "embeds.md:")
	assert.Contains(t, warnings, `operation embed: operation \"noSuchThing\" not found`)
	// The combined HTML and LLM output and the model each collect the pages
	// once. Within one collection the Markdown and HTML passes warn once.
	assert.Equal(t, 2, bytes.Count(logs.Bytes(), []byte(`noSuchThing`)), "each reference warns once per collection")

	md := readOutput(t, outputDir, "guides/embeds.md")
	assert.Contains(t, md, "**Operation `createBurger`:** `POST /burgers`. Create a burger")
	assert.Contains(t, md, "- API: Burgers")
	assert.Contains(t, md, "- Parameters: `dryRun` (query, boolean)")
	assert.Contains(t, md, "- Request body: `application/json` (required)")
	assert.Contains(t, md, "- Responses: `201`, `400`")
	assert.Regexp(t, `- Reference: \[POST /burgers\]\(\.\./services/[^)]+/operations/create-burger\.md\)`, md)
	assert.Contains(t, md, "`GET /drinks`. List drinks that go with burgers")
	assert.Contains(t, md, `> operation "noSuchThing" not found`)
	assert.NotContains(t, md, "{{<")
	reference := regexp.MustCompile(`\[POST /burgers\]\(([^)]+)\)`).FindStringSubmatch(md)
	require.NotNil(t, reference)
	_, err := os.Stat(filepath.Join(outputDir, "guides", filepath.FromSlash(reference[1])))
	assert.NoError(t, err, "the page.md link points at the operation's page.md")
	assert.NotContains(t, warnings, "link target was not rendered", "the page.md pass leaves embed links alone")
}

func TestIndexOpenAPIOperations_SlugsMatchTheModel(t *testing.T) {
	ops, err := indexOpenAPIOperations([]byte(`openapi: 3.0.3
info: {title: T, version: "1"}
paths:
  /a:
    post: {responses: {}}
    get: {operationId: same, responses: {}}
  /b:
    get: {operationId: same, responses: {}}
webhooks:
  ping:
    post: {operationId: pingHook, responses: {}}
`), "")
	require.NoError(t, err)
	require.Len(t, ops, 4)
	assert.Equal(t, "post-a", ops[0].Href)
	assert.Equal(t, "same", ops[1].Href)
	assert.Equal(t, "same-2", ops[2].Href, "a repeated slug gets a suffix, as the model gives it")
	assert.True(t, ops[3].Webhook)

	none, err := indexOpenAPIOperations([]byte("asyncapi: 3.0.0\n"), "")
	require.NoError(t, err)
	assert.Empty(t, none, "a document that is not OpenAPI has no operations")
}

func TestOperationEmbed_SingleSpecUsesItsModel(t *testing.T) {
	root := t.TempDir()
	specPath := filepath.Join(root, "openapi.yaml")
	writeFile(t, specPath, embedBurgerSpec)
	writeFile(t, filepath.Join(root, "docs", "guide.md"), "---\ntitle: Guide\n---\n{{< operation service=\"anything\" id=\"getBurger\" >}}\n")

	specBytes, err := os.ReadFile(specPath)
	require.NoError(t, err)
	pp, err := CreatePrintingPressFromBytes(specBytes, &PrintingPressConfig{
		BasePath:           root,
		SpecPath:           specPath,
		OutputDir:          t.TempDir(),
		EnableContentPages: true,
	})
	require.NoError(t, err)
	site, err := pp.PressModel()
	require.NoError(t, err)
	require.Len(t, site.ContentPages, 1)
	page := site.ContentPages[0]
	assert.Contains(t, page.BodyHTML, `<p class="pp-operation-embed-summary">Get one burger</p>`, "one API needs no service")
	assert.Contains(t, page.BodyHTML, `<td>path</td><td>string</td>`)
	assert.Contains(t, page.BodyHTML, `href="`+relativeContentHref(page.Href, "operations/get-burger.html")+`"`)
	assert.Contains(t, page.Markdown, "- Reference: [GET /burgers/{burgerId}]("+relativeContentHref(page.Href, "operations/get-burger.md")+")")
	assert.NotContains(t, page.Markdown, "- API:", "a site with one API does not name it")
}

func TestOperationEmbed_FollowsExternalPathAndParameterRefs(t *testing.T) {
	root := t.TempDir()
	writeAggregateSpecDocument(t, root, "services/notes/openapi.yaml", `openapi: 3.1.0
info: {title: Notes, version: '1'}
paths:
  /notes:
    $ref: './paths/notes.yaml'
  /notes/recent:
    get:
      operationId: recentNotes
      parameters:
        - $ref: './parameters.yaml#/Limit'
      responses:
        '200': {description: recent}
`)
	writeFile(t, filepath.Join(root, "services", "notes", "paths", "notes.yaml"), `get:
  operationId: listNotes
  summary: List all notes
  responses:
    '200': {description: all}
`)
	writeFile(t, filepath.Join(root, "services", "notes", "parameters.yaml"), `Limit:
  in: query
  name: limit
  description: Maximum notes
  schema: {type: integer}
`)
	writeFile(t, filepath.Join(root, "docs", "notes.md"), `---
title: Notes
---
{{< operation "listNotes" >}}

{{< operation "recentNotes" >}}
`)
	cfg := &AggregatePrintingPressConfig{SiteKind: ppmodel.SiteKindDocs, BuildMode: AggregateBuildModeFast, StateStore: NewMemorySpecStateStore()}
	_, out := buildDocsSiteFixture(t, root, cfg)
	page := readOutput(t, out, "notes.html")
	assert.Contains(t, page, `<p class="pp-operation-embed-summary">List all notes</p>`)
	assert.Contains(t, page, `<td>query</td><td>integer</td><td>Maximum notes</td>`)
	assert.NotContains(t, page, "pp-operation-embed-missing")
	links := regexp.MustCompile(`<a class="pp-operation-embed-path" href="([^"]+)"`).FindAllStringSubmatch(page, -1)
	require.Len(t, links, 2)
	for _, link := range links {
		assert.FileExists(t, filepath.Join(out, filepath.FromSlash(resolvePageHref(page, "notes.html", link[1]))))
	}
	md := readOutput(t, out, "notes.md")
	assert.Contains(t, md, "List all notes")
	assert.Contains(t, md, "(query, integer)")
	for _, name := range []string{"docs/notes.md", "services/notes/paths/notes.yaml"} {
		writeGoldenFile(t, root, name, strings.ReplaceAll(readOutput(t, root, name), "listNotes", "getNotes"))
	}
	ap, err := CreateAggregatePrintingPressFromPath(root, cfg)
	require.NoError(t, err)
	_, err = ap.PrintHTML()
	require.NoError(t, err)
	newPage := readOutput(t, out, "notes.html")
	href := hrefOf(t, newPage, `<a class="pp-operation-embed-path" href="([^"]+)"`)
	require.NotEqual(t, links[0][1], href)
	assert.FileExists(t, filepath.Join(out, filepath.FromSlash(resolvePageHref(newPage, "notes.html", href))))
}

func TestIndexOpenAPIOperations_ReportsUnresolvedExternalRefs(t *testing.T) {
	ops, err := indexOpenAPIOperations([]byte(`openapi: 3.1.0
info: {title: Notes, version: '1'}
paths:
  /notes:
    get:
      operationId: listNotes
      parameters: [{$ref: './missing.yaml#/Limit'}]
      responses:
        '200': {description: ok}
`), t.TempDir())
	require.ErrorContains(t, err, "external $ref")
	require.Len(t, ops, 1)
	assert.Equal(t, "listNotes", ops[0].ID)
}

func TestIndexOpenAPIOperationsFollowsAliasesAndEscapedReferences(t *testing.T) {
	ops, ref, err := readOpenAPIOperations([]byte(`openapi: 3.1.0
x-name: &name listNotes
x-title: &title {type: string}
x-response: &response {description: A list of notes.}
x-list: &list
  operationId: *name
  parameters:
    - name: title
      in: query
      schema: {$ref: '#/components/schemas/Note%20~1%20title'}
  responses:
    '200': *response
paths:
  /notes:
    get: *list
components:
  schemas:
    Note / title: *title
`))
	require.NoError(t, err)
	assert.Empty(t, ref)
	require.Len(t, ops, 1)
	assert.Equal(t, "listNotes", ops[0].ID)
	require.Len(t, ops[0].Parameters, 1)
	assert.Equal(t, "string", ops[0].Parameters[0].Type)
	require.Len(t, ops[0].Responses, 1)
	assert.Equal(t, "A list of notes.", ops[0].Responses[0].Description)
}

func TestCatalogOperationIndexWithoutHashCollection(t *testing.T) {
	root := t.TempDir()
	writeAggregateSpecDocument(t, root, "openapi.yaml", `openapi: 3.1.0
info: {title: Notes, version: '1'}
paths:
  /notes:
    $ref: './notes.yaml'
`)
	writeFile(t, filepath.Join(root, "notes.yaml"), "get:\n  operationId: listNotes\n  responses:\n    '200': {description: OK}\n")
	version := &ppmodel.CatalogVersion{Entries: []*ppmodel.CatalogSpecEntry{{RelativePath: "openapi.yaml"}}}
	catalog := &ppmodel.CatalogSite{Services: []*ppmodel.CatalogService{{Versions: []*ppmodel.CatalogVersion{version}}}}
	idx := newCatalogOperationIndex(root, catalog, func(message, source string, err error) { t.Errorf("%s %s: %v", message, source, err) }, nil)
	op, err := idx.lookup("", "listNotes")
	require.NoError(t, err)
	assert.Equal(t, "/notes", op.op.Path)
}

func TestFastNestedGuideTracksExternalOperationDetails(t *testing.T) {
	root := t.TempDir()
	writeGoldenFile(t, root, "services/notes/openapi.yaml", `openapi: 3.1.0
info: {title: Notes, version: '1'}
paths:
  /notes:
    $ref: './paths/notes.yaml'
`)
	writeGoldenFile(t, root, "services/notes/docs/guide.md", "---\ntitle: Notes\n---\n{{< operation \"listNotes\" >}}\n")
	cfg := aggregateNavigationTestConfig(root, NewMemorySpecStateStore(), nil)
	cfg.SiteKind = ppmodel.SiteKindDocs
	ap, err := CreateAggregatePrintingPressFromPath(root, cfg)
	require.NoError(t, err)
	for _, detail := range []string{"Initial detail", "Revised detail"} {
		writeGoldenFile(t, root, "services/notes/paths/notes.yaml", `get:
  operationId: listNotes
  summary: List notes
  description: `+detail+`
  responses:
    '200': {description: Listed}
`)
		_, err = ap.PrintHTML()
		require.NoError(t, err)
		dir := ap.plan.discovered[0].OutputSubdir
		guide := readOutput(t, cfg.OutputDir, filepath.Join(dir, "guide.html"))
		href := hrefOf(t, guide, `<a class="pp-operation-embed-path" href="([^"]+)"`)
		assert.NotContains(t, guide, detail)
		assert.Contains(t, readOutput(t, cfg.OutputDir, filepath.Join(dir, href)), detail)
	}
}
