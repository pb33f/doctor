// Copyright 2024-2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io
// SPDX-License-Identifier: Apache-2.0

package printingpress

import (
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/pb33f/doctor/model"
	. "github.com/pb33f/doctor/printingpress/model"
	"github.com/pb33f/libopenapi"
	"github.com/pb33f/testify/assert"
	"github.com/pb33f/testify/require"
)

func TestPrintingPress_BurgerShop(t *testing.T) {
	specBytes, err := os.ReadFile("../test_specs/burgershop.openapi.yaml")
	require.NoError(t, err)

	doc, err := libopenapi.NewDocument(specBytes)
	require.NoError(t, err)

	v3Model, buildErr := doc.BuildV3Model()
	require.NoError(t, buildErr)
	require.NotNil(t, v3Model)

	drDoc := model.NewDrDocument(v3Model)
	require.NotNil(t, drDoc)

	pp := newPressEngine(&pressEngineConfig{
		DrDoc: drDoc,
		Title: "Burger Shop API",
	})

	site, err := pp.pressSite()
	require.NoError(t, err)
	require.NotNil(t, site)

	// Root page
	assert.NotNil(t, site.Root)
	assert.Equal(t, "Burger Shop API", site.Root.Title)
	assert.NotEmpty(t, site.Root.Version)

	// Operations collected
	assert.NotEmpty(t, site.Operations, "should have collected operations")

	// Check slug uniqueness among operations
	slugs := make(map[string]bool)
	for _, op := range site.Operations {
		assert.NotEmpty(t, op.Slug)
		assert.False(t, slugs[op.Slug], "duplicate operation slug: %s", op.Slug)
		slugs[op.Slug] = true
		assert.NotEmpty(t, op.Method)
		assert.NotEmpty(t, op.Path)
	}

	// Models collected
	if len(site.Models) > 0 {
		for typeSlug, pages := range site.Models {
			modelSlugs := make(map[string]bool)
			for _, page := range pages {
				assert.NotEmpty(t, page.Slug)
				assert.NotEmpty(t, page.Name)
				assert.Equal(t, typeSlug, page.TypeSlug)
				assert.False(t, modelSlugs[page.Slug], "duplicate model slug in %s: %s", typeSlug, page.Slug)
				modelSlugs[page.Slug] = true
			}
		}
	}
}

func TestPrintingPress_PetStoreV3(t *testing.T) {
	specBytes, err := os.ReadFile("../test_specs/petstorev3.json")
	require.NoError(t, err)

	doc, err := libopenapi.NewDocument(specBytes)
	require.NoError(t, err)

	v3Model, buildErr := doc.BuildV3Model()
	require.NoError(t, buildErr)
	require.NotNil(t, v3Model)

	drDoc := model.NewDrDocument(v3Model)
	require.NotNil(t, drDoc)

	pp := newPressEngine(&pressEngineConfig{
		DrDoc: drDoc,
	})

	site, err := pp.pressSite()
	require.NoError(t, err)
	require.NotNil(t, site)

	assert.NotNil(t, site.Root)
	assert.NotEmpty(t, site.Operations)

	// Check schemas were collected
	schemas := site.Models["schemas"]
	assert.NotEmpty(t, schemas, "petstore should have schemas")

	// Each schema should have JSON representation and RawYAML
	for _, s := range schemas {
		assert.NotEmpty(t, s.SchemaJSON, "schema %s should have JSON", s.Name)
		assert.NotEmpty(t, s.RawYAML, "schema %s should have RawYAML", s.Name)
	}

	// Operations should have RawYAML, and sub-objects should too
	for _, op := range site.Operations {
		assert.NotEmpty(t, op.RawYAML, "operation %s %s should have RawYAML", op.Method, op.Path)
		assert.NotEmpty(t, op.SchemaJSON, "operation %s %s should have SchemaJSON", op.Method, op.Path)

		for _, p := range op.Parameters {
			assert.NotEmpty(t, p.RawYAML, "param %s should have RawYAML", p.Name)
			assert.NotEmpty(t, p.RawJSON, "param %s should have RawJSON", p.Name)
		}
		for _, r := range op.Responses {
			assert.NotEmpty(t, r.RawYAML, "response %s should have RawYAML", r.StatusCode)
			assert.NotEmpty(t, r.RawJSON, "response %s should have RawJSON", r.StatusCode)
		}
		if op.RequestBody != nil {
			assert.NotEmpty(t, op.RequestBody.RawYAML, "request body for %s %s should have RawYAML", op.Method, op.Path)
			assert.NotEmpty(t, op.RequestBody.RawJSON, "request body for %s %s should have RawJSON", op.Method, op.Path)
		}
	}
}

func TestPrintingPress_PrintJSONArtifacts(t *testing.T) {
	specBytes, err := os.ReadFile("../test_specs/burgershop.openapi.yaml")
	require.NoError(t, err)

	doc, err := libopenapi.NewDocument(specBytes)
	require.NoError(t, err)

	v3Model, buildErr := doc.BuildV3Model()
	require.NoError(t, buildErr)

	drDoc := model.NewDrDocument(v3Model)

	pp := newPressEngine(&pressEngineConfig{DrDoc: drDoc})
	site, err := pp.pressSite()
	require.NoError(t, err)

	outputDir := t.TempDir()
	err = PrintJSONArtifacts(site, outputDir)
	require.NoError(t, err)

	// Verify file structure
	assert.FileExists(t, outputDir+"/bundle.json")
	assert.FileExists(t, outputDir+"/index.json")
	assert.FileExists(t, outputDir+"/nav.json")
	assert.FileExists(t, outputDir+"/manifest.json")

	// Verify operation files exist
	for _, op := range site.Operations {
		assert.FileExists(t, outputDir+"/operations/"+op.Slug+".json")
	}

	// Verify model files exist
	for typeSlug, pages := range site.Models {
		for _, page := range pages {
			assert.FileExists(t, outputDir+"/models/"+typeSlug+"/"+page.Slug+".json")
		}
	}
}

func TestPrintingPress_WritersDoNotCreateEmptyModelTypeDirs(t *testing.T) {
	site := &Site{
		SpecFormat: "OpenAPI 3.1",
		Root: &RootPage{
			Title: "Synthetic Test",
		},
		Models: map[string][]*ModelPage{
			"schemas": {
				{
					Name:          "Widget",
					Slug:          "widget",
					TypeSlug:      "schemas",
					ComponentType: "schemas",
					SchemaJSON:    `{"type":"object"}`,
				},
			},
		},
		NavModelGroups: []*NavModelGroup{
			{
				Name:     "Schemas",
				TypeSlug: "schemas",
				Models: []*NavModel{
					{
						Name:     "Widget",
						Slug:     "widget",
						TypeSlug: "schemas",
					},
				},
			},
		},
	}
	unusedTypeSlug := "responses"

	htmlOutputDir := t.TempDir()
	err := WriteHTMLSite(site, htmlOutputDir, "")
	require.NoError(t, err)
	assertNoDirExists(t, filepath.Join(htmlOutputDir, "models", unusedTypeSlug))

	jsonOutputDir := t.TempDir()
	err = PrintJSONArtifacts(site, jsonOutputDir)
	require.NoError(t, err)
	assertNoDirExists(t, filepath.Join(jsonOutputDir, "models", unusedTypeSlug))

	llmOutputDir := t.TempDir()
	err = WriteLLMSite(site, llmOutputDir)
	require.NoError(t, err)
	assertNoDirExists(t, filepath.Join(llmOutputDir, "models", unusedTypeSlug))
}

func assertNoDirExists(t *testing.T, path string) {
	t.Helper()
	info, err := os.Stat(path)
	require.Error(t, err)
	assert.True(t, os.IsNotExist(err), "expected %s to not exist, got %v", path, err)
	assert.Nil(t, info)
}

func TestPrintingPressStylesheet_InsetsBlockquoteChildren(t *testing.T) {
	stylesheet, err := os.ReadFile(filepath.Join("static", "printing-press.css"))
	require.NoError(t, err)

	css := string(stylesheet)
	assert.Contains(t, css, `.pp-description blockquote`)
	assert.Contains(t, css, `padding: 0 0 0 var(--global-padding-double);`)
	assert.Contains(t, css, `.pp-description blockquote p`)
	assert.Contains(t, css, `padding-left: 0;`)
}

func TestPrintingPressStylesheet_UsesSharedSectionHeadingSize(t *testing.T) {
	stylesheet, err := os.ReadFile(filepath.Join("static", "printing-press.css"))
	require.NoError(t, err)

	css := string(stylesheet)
	assert.Contains(t, css, `--pp-section-heading-size: var(--h3-size);`)
	for _, selector := range []string{
		`.pp-asyncapi-operation > h3`,
		`.pp-dotted-section > h3`,
		`.pp-details-summary h2,`,
		`.pp-request-body > h3`,
		`.pp-operations-overview > h2,`,
		`.pp-operation > h2`,
		`.pp-common-headers h3`,
		`.pp-servers > h2,`,
	} {
		assert.Regexp(t,
			regexp.MustCompile(`(?s)`+regexp.QuoteMeta(selector)+`[^\{]*\{[^\}]*font-size:\s*var\(--pp-section-heading-size\);`),
			css,
		)
	}

	// The components' own styles are in printing-press-ui.css, not the bundles.
	asset, readErr := os.ReadFile(filepath.Join("static", "printing-press-ui.css"))
	require.NoError(t, readErr)
	assert.Contains(t, string(asset), `--pp-section-heading-size`)
}

func TestPrintingPressBrowserBundles_IncludeContractNavigation(t *testing.T) {
	for _, bundle := range []string{"printing-press.js", "printing-press-lite.js"} {
		asset, err := os.ReadFile(filepath.Join("static", bundle))
		require.NoError(t, err)
		for _, marker := range []string{"contract-navigation", "Service contracts", "pp-contract-navigation"} {
			assert.Contains(t, string(asset), marker, bundle)
		}
	}
}

func TestPrintingPressStylesheet_StylesContractNavigationPreview(t *testing.T) {
	stylesheet, err := os.ReadFile(filepath.Join("static", "printing-press.css"))
	require.NoError(t, err)

	css := string(stylesheet)
	for _, className := range []string{
		"contract-navigation",
		"contract-service-name",
		"contract-group",
		"contract-role-heading",
		"contract-list",
		"contract-item",
		"contract-row",
		"contract-link",
		"contract-local-navigation",
	} {
		assert.Contains(t, css, `:is(pp-nav, pp-nav > pp-slot) > .pp-nav-preview .`+className, className)
	}
}

func TestPrintingPress_PrintJSONArtifacts_BundleAndManifest(t *testing.T) {
	specBytes, err := os.ReadFile("../test_specs/burgershop.openapi.yaml")
	require.NoError(t, err)

	doc, err := libopenapi.NewDocument(specBytes)
	require.NoError(t, err)

	v3Model, buildErr := doc.BuildV3Model()
	require.NoError(t, buildErr)

	drDoc := model.NewDrDocument(v3Model)

	pp := newPressEngine(&pressEngineConfig{DrDoc: drDoc})
	site, err := pp.pressSite()
	require.NoError(t, err)

	outputDir := t.TempDir()
	err = PrintJSONArtifacts(site, outputDir)
	require.NoError(t, err)

	bundleBytes, err := os.ReadFile(filepath.Join(outputDir, "bundle.json"))
	require.NoError(t, err)

	var bundle JSONBundle
	require.NoError(t, json.Unmarshal(bundleBytes, &bundle))

	assert.Equal(t, jsonBundleFormat, bundle.Format)
	require.NotNil(t, bundle.Root)
	assert.Equal(t, site.Root.Title, bundle.Root.Title)
	assert.Equal(t, site.SpecFormat, bundle.SpecFormat)
	assert.Equal(t, site.Lite, bundle.Lite)
	require.NotEmpty(t, bundle.Nav)
	require.NotEmpty(t, bundle.ModelGroups)
	require.NotEmpty(t, bundle.Operations)
	require.NotEmpty(t, bundle.Models["schemas"])
	assert.Equal(t, "operations/"+site.Operations[0].Slug+".json", bundle.Operations[0].Path)
	assert.Equal(t, "model", bundle.Models["schemas"][0].Kind)

	manifestBytes, err := os.ReadFile(filepath.Join(outputDir, "manifest.json"))
	require.NoError(t, err)

	var manifest ArtifactManifest
	require.NoError(t, json.Unmarshal(manifestBytes, &manifest))

	assert.Equal(t, jsonManifestFormat, manifest.Format)
	modelCount := 0
	for _, pages := range site.Models {
		modelCount += len(pages)
	}
	expectedCount := 2 + len(site.Operations) + len(site.Webhooks) + modelCount
	if site.Root != nil {
		expectedCount++
	}
	if site.NavTags != nil {
		expectedCount++
	}
	assert.Len(t, manifest.Artifacts, expectedCount)

	artifactsByPath := make(map[string]JSONArtifactEntry, len(manifest.Artifacts))
	for _, artifact := range manifest.Artifacts {
		artifactsByPath[artifact.Path] = artifact
		assert.FileExists(t, filepath.Join(outputDir, artifact.Path))
	}

	assert.Equal(t, "bundle", artifactsByPath["bundle.json"].Kind)
	assert.Equal(t, "root", artifactsByPath["index.json"].Kind)
	assert.Equal(t, "nav", artifactsByPath["nav.json"].Kind)
	assert.Equal(t, "manifest", artifactsByPath["manifest.json"].Kind)
	assert.NotContains(t, artifactsByPath, "AGENTS.md")
	assert.Equal(t, "operation", artifactsByPath["operations/"+site.Operations[0].Slug+".json"].Kind)
	assert.Equal(t, "model", artifactsByPath["models/schemas/"+site.Models["schemas"][0].Slug+".json"].Kind)
}

func TestWriteJSONFileWritesCompactArtifacts(t *testing.T) {
	outputPath := filepath.Join(t.TempDir(), "nested", "artifact.json")

	err := writeJSONFile(outputPath, map[string]any{
		"alpha":  "beta",
		"nested": map[string]any{"count": 1},
	})
	require.NoError(t, err)

	body, err := os.ReadFile(outputPath)
	require.NoError(t, err)
	assert.Equal(t, `{"alpha":"beta","nested":{"count":1}}`, string(body))
}

func TestWriteJSONFileReportsMarshalAndDirectoryErrors(t *testing.T) {
	err := writeJSONFile(filepath.Join(t.TempDir(), "bad.json"), map[string]any{
		"bad": func() {},
	})
	require.Error(t, err)

	notDir := filepath.Join(t.TempDir(), "not-dir")
	require.NoError(t, os.WriteFile(notDir, []byte("file"), 0o644))

	err = writeJSONFile(filepath.Join(notDir, "artifact.json"), map[string]string{"ok": "yes"})
	require.Error(t, err)
}

func TestPrintingPress_WriteHTMLSite(t *testing.T) {
	specBytes, err := os.ReadFile("../test_specs/burgershop.openapi.yaml")
	require.NoError(t, err)

	doc, err := libopenapi.NewDocument(specBytes)
	require.NoError(t, err)

	v3Model, buildErr := doc.BuildV3Model()
	require.NoError(t, buildErr)

	drDoc := model.NewDrDocument(v3Model)

	pp := newPressEngine(&pressEngineConfig{DrDoc: drDoc, Title: "Burger Shop"})
	site, err := pp.pressSite()
	require.NoError(t, err)

	outputDir := t.TempDir()
	err = WriteHTMLSite(site, outputDir, "")
	require.NoError(t, err)

	// Verify HTML files exist
	assert.FileExists(t, outputDir+"/index.html")
	assert.FileExists(t, outputDir+"/models/index.html")
	assert.FileExists(t, outputDir+"/static/printing-press.css")
	assert.FileExists(t, outputDir+"/static/printing-press.js")
	assert.FileExists(t, outputDir+"/data/nav.js")
	assert.NoFileExists(t, outputDir+"/data/nav.json")

	// Verify HTML content
	indexHTML, err := os.ReadFile(outputDir + "/index.html")
	require.NoError(t, err)
	assert.Contains(t, string(indexHTML), "<!doctype html>")
	assert.Contains(t, string(indexHTML), "Burger Shop")
	assert.Contains(t, string(indexHTML), "pp-layout")
	assert.Contains(t, string(indexHTML), `data-pp-asset-mode="portable"`)
	assert.NotContains(t, string(indexHTML), `data-pp-base-url=`)
	assert.Contains(t, string(indexHTML), `data-pp-shared="data/nav"`)
	assert.Contains(t, string(indexHTML), `<script defer src="static/printing-press.js"></script>`)
	assert.Contains(t, string(indexHTML), `__PP_BOOTSTRAP__`)
	assert.Contains(t, string(indexHTML), `<header class="pp-doc-header">`)
	assert.Contains(t, string(indexHTML), `<pp-nav id="pp-nav" data-active="" data-pp-owner="page" data-pp-ssr>`)
	assert.NotContains(t, string(indexHTML), `pp-nav-fallback`)
	assert.Contains(t, string(indexHTML), `<footer class="pb33f-footer fluid"><a href="https://github.com/pb33f/printing-press" title="documentation generated by the printing press">documentation generated by the printing press</a></footer>`)
	mainStart := strings.Index(string(indexHTML), `<div class="content-panel"><main>`)
	footerStart := strings.Index(string(indexHTML), `<footer class="pb33f-footer`)
	mainEnd := strings.Index(string(indexHTML), `</main>`)
	require.NotEqual(t, -1, mainStart)
	require.NotEqual(t, -1, footerStart)
	require.NotEqual(t, -1, mainEnd)
	assert.Greater(t, footerStart, mainStart)
	assert.Less(t, footerStart, mainEnd)
	assert.NotContains(t, string(indexHTML), `nav-preview:rendered`)
	assert.Contains(t, string(indexHTML), `pp-palette.js" data-pp-theme="pb33f"`)
	assert.NotContains(t, string(indexHTML), "pp-schema-registry")
	assert.NotContains(t, string(indexHTML), "data-nav=")
	assert.NotContains(t, string(indexHTML), "data-models=")
	assert.NotContains(t, string(indexHTML), "data-webhooks=")

	require.NotEmpty(t, site.Operations)
	opSlug := site.Operations[0].Slug
	operationHTML, err := os.ReadFile(filepath.Join(outputDir, "operations", opSlug+".html"))
	require.NoError(t, err)
	assert.Contains(t, string(operationHTML), `<base href="../">`)
	assert.Contains(t, string(operationHTML), `data-pp-base-url="../"`)
	assert.Contains(t, string(operationHTML), `url("static/printing-press.css")`)
	assert.Contains(t, string(operationHTML), `url("static/printing-press-operation.css")`)
	assert.Contains(t, string(operationHTML), `src="static/printing-press.js"`)
	assert.Contains(t, string(operationHTML), `href="index.html"`)
	assert.NotContains(t, string(operationHTML), `href="../index.html"`)
	assert.Contains(t, string(operationHTML), `data-pp-shared="data/nav"`)
	assert.Contains(t, string(operationHTML), `data-pp-page="data/pages/operations/`+opSlug+`"`)
	assert.Contains(t, string(operationHTML), `const sharedBase = "data/nav";`)
	assert.Contains(t, string(operationHTML), `const pageBase = "data/pages/operations/`+opSlug+`";`)
	assert.Contains(t, string(operationHTML), `<footer class="pb33f-footer fluid"><a href="https://github.com/pb33f/printing-press" title="documentation generated by the printing press">documentation generated by the printing press</a></footer>`)

	sharedJSON, err := os.ReadFile(filepath.Join(outputDir, "data", "nav.js"))
	require.NoError(t, err)
	assert.NotContains(t, string(sharedJSON), `"schemaJson"`)
	assert.NotContains(t, string(sharedJSON), `"mockJson"`)
	assert.Contains(t, string(sharedJSON), `"pageDataBase"`)
	expectedSharedHash, err := hashHydrationPayload(buildSharedHydrationPayload(site))
	require.NoError(t, err)
	assert.Contains(t, string(indexHTML), `data-pp-shared-hash="`+expectedSharedHash+`"`)
	assert.Contains(t, string(operationHTML), `data-pp-shared-hash="`+expectedSharedHash+`"`)

	for _, op := range site.Operations {
		assert.FileExists(t, outputDir+"/operations/"+op.Slug+".html")
	}
	for typeSlug, pages := range site.Models {
		for _, page := range pages {
			assert.FileExists(t, outputDir+"/models/"+typeSlug+"/"+page.Slug+".html")
		}
	}

	require.NotEmpty(t, site.Operations)
	op := site.Operations[0]
	assert.FileExists(t, filepath.Join(outputDir, "data", "pages", "operations", op.Slug+".js"))
	assert.NoFileExists(t, filepath.Join(outputDir, "data", "pages", "operations", op.Slug+".json"))
	opHTML, err := os.ReadFile(filepath.Join(outputDir, "operations", op.Slug+".html"))
	require.NoError(t, err)
	assert.Contains(t, string(opHTML), `data-pp-page="data/pages/operations/`+op.Slug+`"`)
	if len(op.Parameters) > 0 {
		assert.Contains(t, string(opHTML), `id="section-parameters" data-nav-label="Parameters" style="display:block;min-height:64px;"`)
	}
	if op.CurlJSON != "" {
		assert.Contains(t, string(opHTML), `id="section-curl" data-nav-label="cURL" style="display:block;min-height:64px;"`)
		assert.Contains(t, string(opHTML), `<pp-curl-command id="pp-operation-curl" data-pp-owner="page" data-pp-ssr>`)
		assert.Contains(t, string(opHTML), `<pp-terminal-example class="pp-curl-variant" data-index="0"`)
	}
	assert.NotContains(t, string(opHTML), "responses-json=")
	assert.NotContains(t, string(opHTML), "parameters-json=")
	assert.NotContains(t, string(opHTML), "curl-json=")
	assert.NotContains(t, string(opHTML), "content-json=")

	var firstModel *ModelPage
	var visualModel *ModelPage
	for typeSlug, pages := range site.Models {
		if typeSlug == typeSlugPathItems {
			continue
		}
		if len(pages) > 0 {
			if firstModel == nil {
				firstModel = pages[0]
			}
			for _, page := range pages {
				if page.MermaidDiagram != "" || page.GraphJSON != "" {
					visualModel = page
					break
				}
			}
		}
		if firstModel != nil && visualModel != nil {
			break
		}
	}
	require.NotNil(t, firstModel)
	assert.FileExists(t, filepath.Join(outputDir, "data", "pages", "models", firstModel.TypeSlug, firstModel.Slug+".js"))
	assert.NoFileExists(t, filepath.Join(outputDir, "data", "pages", "models", firstModel.TypeSlug, firstModel.Slug+".json"))
	modelAssetJSON, err := os.ReadFile(filepath.Join(outputDir, "data", "pages", "models", firstModel.TypeSlug, firstModel.Slug+".js"))
	require.NoError(t, err)
	assert.Contains(t, string(modelAssetJSON), `"model":{"name":`)
	assert.Contains(t, string(modelAssetJSON), `"schemaJson"`)
	assert.NotContains(t, string(modelAssetJSON), `"pp-mermaid-data"`)
	assert.NotContains(t, string(modelAssetJSON), `"pp-graph-data"`)
	modelHTML, err := os.ReadFile(filepath.Join(outputDir, "models", firstModel.TypeSlug, firstModel.Slug+".html"))
	require.NoError(t, err)
	assert.Contains(t, string(modelHTML), `data-pp-page="data/pages/models/`+firstModel.TypeSlug+`/`+firstModel.Slug+`"`)
	if firstModel.TypeSlug == "schemas" {
		assert.Contains(t, string(modelHTML), `layout-mode="`)
		assert.Contains(t, string(modelHTML), `estimated-body-height="`)
	}
	assert.NotContains(t, string(modelHTML), "model-json=")
	assert.NotContains(t, string(modelHTML), "mock-json=")
	assert.NotContains(t, string(modelHTML), "schema-raw-json=")
	assert.NotContains(t, string(modelHTML), "schema-raw-yaml=")
	assert.NotContains(t, string(modelHTML), "scheme-json=")

	var modelWithCrossRefs *ModelPage
	for typeSlug, pages := range site.Models {
		if typeSlug == typeSlugPathItems {
			continue
		}
		for _, page := range pages {
			if page.CrossRefsJSON != "" {
				modelWithCrossRefs = page
				break
			}
		}
		if modelWithCrossRefs != nil {
			break
		}
	}
	if modelWithCrossRefs != nil {
		crossRefHTML, err := os.ReadFile(filepath.Join(outputDir, "models", modelWithCrossRefs.TypeSlug, modelWithCrossRefs.Slug+".html"))
		require.NoError(t, err)
		assert.Contains(t, string(crossRefHTML), `style="display:block;min-height:`)
	}

	require.NotNil(t, visualModel)
	visualHTML, err := os.ReadFile(filepath.Join(outputDir, "models", visualModel.TypeSlug, visualModel.Slug+".html"))
	require.NoError(t, err)
	if visualModel.MermaidDiagram != "" {
		assert.Contains(t, string(visualHTML), `data-pp-viz-diagram="data/viz/models/`+visualModel.TypeSlug+`/`+visualModel.Slug+`-diagram"`)
		assert.FileExists(t, filepath.Join(outputDir, "data", "viz", "models", visualModel.TypeSlug, visualModel.Slug+"-diagram.js"))
		assert.NoFileExists(t, filepath.Join(outputDir, "data", "viz", "models", visualModel.TypeSlug, visualModel.Slug+"-diagram.json"))
		diagramAssetJS, err := os.ReadFile(filepath.Join(outputDir, "data", "viz", "models", visualModel.TypeSlug, visualModel.Slug+"-diagram.js"))
		require.NoError(t, err)
		assert.Contains(t, string(diagramAssetJS), "pp-mermaid-data")
		assert.NotContains(t, string(diagramAssetJS), "pp-graph-data")
		assert.NotContains(t, string(diagramAssetJS), "pp-mermaid-highlighted")
	}
	if visualModel.GraphJSON != "" {
		assert.Contains(t, string(visualHTML), `data-pp-viz-graph="data/viz/models/`+visualModel.TypeSlug+`/`+visualModel.Slug+`-graph"`)
		assert.FileExists(t, filepath.Join(outputDir, "data", "viz", "models", visualModel.TypeSlug, visualModel.Slug+"-graph.js"))
		assert.NoFileExists(t, filepath.Join(outputDir, "data", "viz", "models", visualModel.TypeSlug, visualModel.Slug+"-graph.json"))
		graphAssetJS, err := os.ReadFile(filepath.Join(outputDir, "data", "viz", "models", visualModel.TypeSlug, visualModel.Slug+"-graph.js"))
		require.NoError(t, err)
		assert.Contains(t, string(graphAssetJS), "pp-graph-data")
		assert.NotContains(t, string(graphAssetJS), "pp-mermaid-data")
	}
}

func TestPrintingPress_WriteHTMLSite_RendersCodeSamplesSection(t *testing.T) {
	spec := `openapi: "3.1.0"
info:
  title: Code Samples
  version: "1.0"
paths:
  /bookings:
    post:
      operationId: createBooking
      summary: Create booking
      x-codeSamples:
        - lang: typescript
          label: create-booking_json
          source: |
            const client = new TrainTravelSDK();
            await client.bookings.create({ tripId: "abc" });
        - lang: Python
          source: |
            client.bookings.create({"tripId": "abc"})
        - |
          const raw = await fetch("/bookings", {
            method: "POST",
            body: JSON.stringify({ tripId: "abc" })
          });
      responses:
        '201':
          description: Created
`
	site := pressFromSpec(t, spec)
	require.Len(t, site.Operations, 1)

	outputDir := t.TempDir()
	require.NoError(t, WriteHTMLSite(site, outputDir, ""))

	op := site.Operations[0]
	operationHTML, err := os.ReadFile(filepath.Join(outputDir, "operations", op.Slug+".html"))
	require.NoError(t, err)
	html := string(operationHTML)
	assert.Contains(t, html, `id="section-code-samples" data-nav-label="Code Samples"`)
	assert.Contains(t, html, `<wa-tab-group class="pp-code-samples-tabs">`)
	assert.Contains(t, html, `<wa-tab slot="nav" panel="code-sample-0" active>typescript</wa-tab>`)
	assert.Contains(t, html, `<wa-tab slot="nav" panel="code-sample-1">Python</wa-tab>`)
	assert.Contains(t, html, `<wa-tab slot="nav" panel="code-sample-2">Sample 3</wa-tab>`)
	assert.Contains(t, html, `<wa-tab-panel name="code-sample-0" active>`)
	assert.Contains(t, html, `<wa-tab-panel name="code-sample-1">`)
	assert.Contains(t, html, `<wa-tab-panel name="code-sample-2">`)
	assert.Contains(t, html, `<h4 class="pp-code-sample-label">create-booking_json</h4>`)
	assert.Contains(t, html, `<pre class="chroma pp-code-sample-code"><code>`)
	assert.Contains(t, html, "TrainTravelSDK")
	assert.Contains(t, html, "bookings")
	assert.Contains(t, html, "create")
	assert.Contains(t, html, "fetch")
}

func TestPrintingPress_WriteHTMLSite_RendersCodeSamplesFromSourceRefs(t *testing.T) {
	fixtureRoot := filepath.Join("fixtures", "testdata", "ref-code-samples")
	specPath := filepath.Join(fixtureRoot, "openapi.yaml")
	specBytes, err := os.ReadFile(specPath)
	require.NoError(t, err)

	outputDir := t.TempDir()
	pp, err := CreatePrintingPressFromBytes(specBytes, &PrintingPressConfig{
		BasePath:  fixtureRoot,
		SpecPath:  specPath,
		OutputDir: outputDir,
	})
	require.NoError(t, err)

	site, err := pp.PressModel()
	require.NoError(t, err)
	require.Len(t, site.Operations, 1)
	op := site.Operations[0]
	require.Len(t, op.CodeSamples, 5)
	assert.Equal(t, "snippets/create-booking-json.ts", op.CodeSamples[0].SourceRef)
	assert.Equal(t, "snippets/create-booking-raw.ts", op.CodeSamples[1].SourceRef)
	assert.Equal(t, "snippets/create-booking.go", op.CodeSamples[2].SourceRef)
	assert.Equal(t, "snippets/create-booking.py", op.CodeSamples[3].SourceRef)
	assert.Equal(t, "snippets/create-booking.cpp", op.CodeSamples[4].SourceRef)
	assert.Contains(t, op.CodeSamples[0].Source, "createJson")
	assert.Contains(t, op.CodeSamples[1].Source, "bytesToStream")
	assert.Contains(t, op.CodeSamples[2].Source, "traintravel.NewClient")
	assert.Contains(t, op.CodeSamples[3].Source, "TrainTravelClient")
	assert.Contains(t, op.CodeSamples[4].Source, "train_travel::Client")
	assert.Empty(t, op.CodeSamples[0].HighlightedHTML)

	_, err = pp.PrintHTML()
	require.NoError(t, err)
	assert.Empty(t, op.CodeSamples[0].HighlightedHTML, "highlighting stays local to the printed page")
	assert.Nil(t, op.Content)

	operationHTML, err := os.ReadFile(filepath.Join(outputDir, "operations", op.Slug+".html"))
	require.NoError(t, err)
	html := string(operationHTML)
	assert.Contains(t, html, `<wa-tab slot="nav" panel="code-sample-0" active>typescript</wa-tab>`)
	assert.Contains(t, html, `<wa-tab slot="nav" panel="code-sample-1">typescript</wa-tab>`)
	assert.Contains(t, html, `<wa-tab slot="nav" panel="code-sample-2">go</wa-tab>`)
	assert.Contains(t, html, `<wa-tab slot="nav" panel="code-sample-3">python</wa-tab>`)
	// html/template writes + as &#43;; a browser shows c++.
	assert.Contains(t, html, `<wa-tab slot="nav" panel="code-sample-4">c&#43;&#43;</wa-tab>`)
	assert.Contains(t, html, `<h4 class="pp-code-sample-label">create-booking_go</h4>`)
	assert.Contains(t, html, `<h4 class="pp-code-sample-label">create-booking_python</h4>`)
	assert.Contains(t, html, `<h4 class="pp-code-sample-label">create-booking_cpp</h4>`)
	assert.Contains(t, html, "train-travel-go")
	assert.Contains(t, html, "TrainTravelClient")
	assert.Contains(t, html, "train_travel")
	assert.Contains(t, html, "TrainTravelSDK")
	assert.Contains(t, html, "bytesToStream")
}

func TestPrintingPress_WriteHTMLSiteProgressReportsPreparationAndWrites(t *testing.T) {
	specBytes, err := os.ReadFile("../test_specs/burgershop.openapi.yaml")
	require.NoError(t, err)

	doc, err := libopenapi.NewDocument(specBytes)
	require.NoError(t, err)

	v3Model, buildErr := doc.BuildV3Model()
	require.NoError(t, buildErr)

	drDoc := model.NewDrDocument(v3Model)
	pp := newPressEngine(&pressEngineConfig{DrDoc: drDoc, Title: "Burger Shop"})
	site, err := pp.pressSite()
	require.NoError(t, err)

	type progressUpdate struct {
		task      string
		completed int
		total     int
	}
	var (
		mu      sync.Mutex
		updates []progressUpdate
	)
	_, err = writeHTMLSiteDetailed(site, t.TempDir(), "", func(task string, completed, total int) {
		mu.Lock()
		defer mu.Unlock()
		updates = append(updates, progressUpdate{task: task, completed: completed, total: total})
	})
	require.NoError(t, err)

	mu.Lock()
	defer mu.Unlock()
	require.NotEmpty(t, updates)

	tasks := make([]string, 0, len(updates))
	for _, update := range updates {
		tasks = append(tasks, update.task)
	}
	last := updates[len(updates)-1]
	assert.Equal(t, last.total, last.completed)
	assert.Contains(t, tasks, "preparing shared navigation data")
	assert.Contains(t, tasks, "preparing model pages")
	assert.Contains(t, tasks, "writing html pages")
}

func TestPrintingPress_WriteHTMLSite_ConfiguresFooter(t *testing.T) {
	specBytes, err := os.ReadFile("../test_specs/burgershop.openapi.yaml")
	require.NoError(t, err)

	doc, err := libopenapi.NewDocument(specBytes)
	require.NoError(t, err)

	v3Model, buildErr := doc.BuildV3Model()
	require.NoError(t, buildErr)

	drDoc := model.NewDrDocument(v3Model)

	pp := newPressEngine(&pressEngineConfig{
		DrDoc: drDoc,
		Title: "Burger Shop",
		Footer: &FooterConfig{
			URL:       "https://example.com/docs",
			LinkTitle: "Docs made by the press",
			Build:     "Generated by API Docs",
		},
	})
	site, err := pp.pressSite()
	require.NoError(t, err)

	outputDir := t.TempDir()
	err = WriteHTMLSite(site, outputDir, "")
	require.NoError(t, err)

	indexHTML, err := os.ReadFile(filepath.Join(outputDir, "index.html"))
	require.NoError(t, err)
	assert.Contains(t, string(indexHTML), `<footer class="pb33f-footer fluid"><a href="https://example.com/docs" title="Docs made by the press">Docs made by the press</a><span class="generated-timestamp">Generated by API Docs</span></footer>`)
}

func TestPrintingPress_WriteHTMLSite_DisablesFooter(t *testing.T) {
	specBytes, err := os.ReadFile("../test_specs/burgershop.openapi.yaml")
	require.NoError(t, err)

	doc, err := libopenapi.NewDocument(specBytes)
	require.NoError(t, err)

	v3Model, buildErr := doc.BuildV3Model()
	require.NoError(t, buildErr)

	drDoc := model.NewDrDocument(v3Model)

	pp := newPressEngine(&pressEngineConfig{
		DrDoc:  drDoc,
		Title:  "Burger Shop",
		Footer: &FooterConfig{Disabled: true},
	})
	site, err := pp.pressSite()
	require.NoError(t, err)

	outputDir := t.TempDir()
	err = WriteHTMLSite(site, outputDir, "")
	require.NoError(t, err)

	indexHTML, err := os.ReadFile(filepath.Join(outputDir, "index.html"))
	require.NoError(t, err)
	assert.NotContains(t, string(indexHTML), `<pb33f-footer`)
}

func TestPrintingPress_WriteHTMLSite_UsesConfigOutputDirAndBaseURL(t *testing.T) {
	specBytes, err := os.ReadFile("../test_specs/burgershop.openapi.yaml")
	require.NoError(t, err)

	doc, err := libopenapi.NewDocument(specBytes)
	require.NoError(t, err)

	v3Model, buildErr := doc.BuildV3Model()
	require.NoError(t, buildErr)

	drDoc := model.NewDrDocument(v3Model)

	outputDir := t.TempDir()
	pp := newPressEngine(&pressEngineConfig{
		DrDoc:     drDoc,
		Title:     "Burger Shop",
		OutputDir: outputDir,
		BaseURL:   "/docs",
	})
	site, err := pp.pressSite()
	require.NoError(t, err)
	require.NotEmpty(t, site.Operations)

	err = WriteHTMLSite(site, "", "")
	require.NoError(t, err)

	require.NotEmpty(t, site.Operations)
	opSlug := site.Operations[0].Slug

	assert.FileExists(t, outputDir+"/index.html")
	indexHTML, err := os.ReadFile(outputDir + "/index.html")
	require.NoError(t, err)
	assert.NotContains(t, string(indexHTML), `<base href=`)
	assert.Contains(t, string(indexHTML), `data-pp-base-url="/docs/"`)
	assert.Contains(t, string(indexHTML), `url("/docs/static/printing-press.css")`)
	assert.Contains(t, string(indexHTML), `src="/docs/static/printing-press.js"`)
	assert.Contains(t, string(indexHTML), `data-pp-shared="/docs/data/nav"`)
	assert.Contains(t, string(indexHTML), `const sharedBase = "/docs/data/nav";`)
	// The overview links to each tag's page. A tag's page links to its operations.
	assert.Contains(t, string(indexHTML), `<a class="pp-card" href="/docs/tags/`)
	assert.Contains(t, readTagPages(t, outputDir), `href="/docs/operations/`+opSlug+`.html"`)

	operationHTML, err := os.ReadFile(filepath.Join(outputDir, "operations", opSlug+".html"))
	require.NoError(t, err)
	assert.NotContains(t, string(operationHTML), `<base href=`)
	assert.Contains(t, string(operationHTML), `data-pp-base-url="/docs/"`)
	assert.Contains(t, string(operationHTML), `url("/docs/static/printing-press.css")`)
	assert.Contains(t, string(operationHTML), `url("/docs/static/printing-press-operation.css")`)
	assert.Contains(t, string(operationHTML), `src="/docs/static/printing-press.js"`)
	assert.Contains(t, string(operationHTML), `data-pp-shared="/docs/data/nav"`)
	assert.Contains(t, string(operationHTML), `data-pp-page="/docs/data/pages/operations/`+opSlug+`"`)
	assert.Contains(t, string(operationHTML), `const sharedBase = "/docs/data/nav";`)
	assert.Contains(t, string(operationHTML), `const pageBase = "/docs/data/pages/operations/`+opSlug+`";`)
	assert.Contains(t, string(operationHTML), `href="/docs/index.html"`)
}

func TestPrintingPress_WriteHTMLSite_ServedModeWritesJSONAssets(t *testing.T) {
	specBytes, err := os.ReadFile("../test_specs/burgershop.openapi.yaml")
	require.NoError(t, err)

	doc, err := libopenapi.NewDocument(specBytes)
	require.NoError(t, err)

	v3Model, buildErr := doc.BuildV3Model()
	require.NoError(t, buildErr)

	drDoc := model.NewDrDocument(v3Model)

	pp := newPressEngine(&pressEngineConfig{DrDoc: drDoc, Title: "Burger Shop", AssetMode: HTMLAssetModeServed})
	site, err := pp.pressSite()
	require.NoError(t, err)

	outputDir := t.TempDir()
	err = WriteHTMLSite(site, outputDir, "")
	require.NoError(t, err)

	indexHTML, err := os.ReadFile(filepath.Join(outputDir, "index.html"))
	require.NoError(t, err)
	assert.Contains(t, string(indexHTML), `data-pp-asset-mode="served"`)
	assert.FileExists(t, filepath.Join(outputDir, "data", "nav.json"))
	assert.NoFileExists(t, filepath.Join(outputDir, "data", "nav.js"))

	require.NotEmpty(t, site.Operations)
	operationHTML, err := os.ReadFile(filepath.Join(outputDir, "operations", site.Operations[0].Slug+".html"))
	require.NoError(t, err)
	assert.NotContains(t, string(operationHTML), `<base href=`)
	assert.Contains(t, string(operationHTML), `data-pp-base-url="../"`)
	assert.Contains(t, string(operationHTML), `url("../static/printing-press.css")`)
	assert.Contains(t, string(operationHTML), `url("../static/printing-press-operation.css")`)
	assert.Contains(t, string(operationHTML), `src="../static/printing-press.js"`)
	assert.NotContains(t, string(operationHTML), `url("static/printing-press.css")`)
	assert.NotContains(t, string(operationHTML), `src="static/printing-press.js"`)
	assert.FileExists(t, filepath.Join(outputDir, "data", "pages", "operations", site.Operations[0].Slug+".json"))
	assert.NoFileExists(t, filepath.Join(outputDir, "data", "pages", "operations", site.Operations[0].Slug+".js"))

	var modelTypeSlug, modelSlug string
	for typeSlug, pages := range site.Models {
		if typeSlug == typeSlugPathItems || len(pages) == 0 {
			continue
		}
		modelTypeSlug = typeSlug
		modelSlug = pages[0].Slug
		break
	}
	require.NotEmpty(t, modelTypeSlug)
	require.NotEmpty(t, modelSlug)
	modelHTML, err := os.ReadFile(filepath.Join(outputDir, "models", modelTypeSlug, modelSlug+".html"))
	require.NoError(t, err)
	assert.NotContains(t, string(modelHTML), `<base href=`)
	assert.Contains(t, string(modelHTML), `data-pp-base-url="../../"`)
	assert.Contains(t, string(modelHTML), `url("../../static/printing-press.css")`)
	assert.Contains(t, string(modelHTML), `url("../../static/printing-press-model.css")`)
	assert.Contains(t, string(modelHTML), `src="../../static/printing-press.js"`)
	assert.NotContains(t, string(modelHTML), `url("static/printing-press.css")`)
	assert.NotContains(t, string(modelHTML), `src="static/printing-press.js"`)
}

func TestPrintingPress_WriteHTMLSite_CleansStaleHydrationAssetsBetweenModes(t *testing.T) {
	specBytes, err := os.ReadFile("../test_specs/burgershop.openapi.yaml")
	require.NoError(t, err)

	doc, err := libopenapi.NewDocument(specBytes)
	require.NoError(t, err)

	v3Model, buildErr := doc.BuildV3Model()
	require.NoError(t, buildErr)

	drDoc := model.NewDrDocument(v3Model)
	outputDir := t.TempDir()

	portable := newPressEngine(&pressEngineConfig{DrDoc: drDoc, Title: "Burger Shop", AssetMode: HTMLAssetModePortable})
	portableSite, err := portable.pressSite()
	require.NoError(t, err)
	err = WriteHTMLSite(portableSite, outputDir, "")
	require.NoError(t, err)

	require.NotEmpty(t, portableSite.Operations)
	opSlug := portableSite.Operations[0].Slug
	assert.FileExists(t, filepath.Join(outputDir, "data", "nav.js"))
	assert.FileExists(t, filepath.Join(outputDir, "data", "pages", "operations", opSlug+".js"))

	legacyAssets := []string{
		filepath.Join(outputDir, "static", "printing-press-shared.js"),
		filepath.Join(outputDir, "static", "printing-press-shared.json"),
		filepath.Join(outputDir, "static", "page-data", "operations", opSlug+".js"),
		filepath.Join(outputDir, "static", "page-viz", "models", "schemas", "legacy-diagram.js"),
	}
	for _, legacyAsset := range legacyAssets {
		require.NoError(t, os.MkdirAll(filepath.Dir(legacyAsset), 0o755))
		require.NoError(t, os.WriteFile(legacyAsset, []byte("stale"), 0o644))
		require.NoError(t, os.WriteFile(legacyAsset+".gz", []byte("stale gzip"), 0o644))
	}

	served := newPressEngine(&pressEngineConfig{DrDoc: drDoc, Title: "Burger Shop", AssetMode: HTMLAssetModeServed})
	servedSite, err := served.pressSite()
	require.NoError(t, err)
	err = WriteHTMLSite(servedSite, outputDir, "")
	require.NoError(t, err)

	assert.FileExists(t, filepath.Join(outputDir, "data", "nav.json"))
	assert.NoFileExists(t, filepath.Join(outputDir, "data", "nav.js"))
	assert.FileExists(t, filepath.Join(outputDir, "data", "pages", "operations", opSlug+".json"))
	assert.NoFileExists(t, filepath.Join(outputDir, "data", "pages", "operations", opSlug+".js"))
	for _, legacyAsset := range legacyAssets {
		assert.NoFileExists(t, legacyAsset)
		assert.NoFileExists(t, legacyAsset+".gz")
	}

	var visualModel *ModelPage
	for typeSlug, pages := range servedSite.Models {
		if typeSlug == typeSlugPathItems {
			continue
		}
		for _, page := range pages {
			if page.MermaidDiagram != "" || page.GraphJSON != "" {
				visualModel = page
				break
			}
		}
		if visualModel != nil {
			break
		}
	}
	require.NotNil(t, visualModel)
	if visualModel.MermaidDiagram != "" {
		assert.FileExists(t, filepath.Join(outputDir, "data", "viz", "models", visualModel.TypeSlug, visualModel.Slug+"-diagram.json"))
		assert.NoFileExists(t, filepath.Join(outputDir, "data", "viz", "models", visualModel.TypeSlug, visualModel.Slug+"-diagram.js"))
	}
	if visualModel.GraphJSON != "" {
		assert.FileExists(t, filepath.Join(outputDir, "data", "viz", "models", visualModel.TypeSlug, visualModel.Slug+"-graph.json"))
		assert.NoFileExists(t, filepath.Join(outputDir, "data", "viz", "models", visualModel.TypeSlug, visualModel.Slug+"-graph.js"))
	}
}

func TestPrintingPress_PrintJSONArtifacts_UsesConfigOutputDir(t *testing.T) {
	specBytes, err := os.ReadFile("../test_specs/burgershop.openapi.yaml")
	require.NoError(t, err)

	doc, err := libopenapi.NewDocument(specBytes)
	require.NoError(t, err)

	v3Model, buildErr := doc.BuildV3Model()
	require.NoError(t, buildErr)

	drDoc := model.NewDrDocument(v3Model)

	outputDir := t.TempDir()
	pp := newPressEngine(&pressEngineConfig{
		DrDoc:     drDoc,
		OutputDir: outputDir,
	})
	site, err := pp.pressSite()
	require.NoError(t, err)

	err = PrintJSONArtifacts(site, "")
	require.NoError(t, err)

	assert.FileExists(t, outputDir+"/index.json")
	assert.FileExists(t, outputDir+"/manifest.json")
}

func TestHTMLLinkReachability(t *testing.T) {
	t.Run("portable", func(t *testing.T) {
		assertHTMLLinkReachability(t, "")
	})
	t.Run("hosted", func(t *testing.T) {
		assertHTMLLinkReachability(t, "/docs")
	})
}

func assertHTMLLinkReachability(t *testing.T, baseURL string) {
	t.Helper()

	specBytes, err := os.ReadFile("../test_specs/burgershop.openapi.yaml")
	require.NoError(t, err)

	doc, err := libopenapi.NewDocument(specBytes)
	require.NoError(t, err)

	v3Model, buildErr := doc.BuildV3Model()
	require.NoError(t, buildErr)

	drDoc := model.NewDrDocument(v3Model)

	pp := newPressEngine(&pressEngineConfig{DrDoc: drDoc, Title: "Burger Shop", BaseURL: baseURL})
	site, err := pp.pressSite()
	require.NoError(t, err)

	outputDir := t.TempDir()
	err = WriteHTMLSite(site, outputDir, "")
	require.NoError(t, err)

	hrefRe := regexp.MustCompile(`href="([^"]+)"`)
	baseHrefRe := regexp.MustCompile(`<base\s+href="[^"]*"`)
	skipSchemes := []string{"mailto:", "http://", "https://", "javascript:"}
	hostedBasePath := func(baseHref string) string {
		if baseHref == "" {
			return ""
		}
		if strings.HasPrefix(baseHref, "http://") || strings.HasPrefix(baseHref, "https://") {
			parsed, parseErr := url.Parse(baseHref)
			if parseErr != nil {
				return ""
			}
			return strings.TrimSuffix(parsed.Path, "/")
		}
		if strings.HasPrefix(baseHref, "/") {
			return strings.TrimSuffix(baseHref, "/")
		}
		return ""
	}
	configuredBasePath := hostedBasePath(normalizeBaseURL(baseURL))

	var allBroken []string

	err = filepath.Walk(outputDir, func(path string, info os.FileInfo, walkErr error) error {
		if walkErr != nil || info.IsDir() || !strings.HasSuffix(path, ".html") {
			return walkErr
		}

		data, readErr := os.ReadFile(path)
		if readErr != nil {
			return readErr
		}

		content := string(data)

		pageBaseHref := ""
		pageBaseDir := filepath.Dir(path)
		// Collect base href values to exclude from link checks
		baseHrefs := make(map[string]bool)
		for _, bm := range baseHrefRe.FindAllStringSubmatch(content, -1) {
			if len(bm) > 0 {
				// Extract href value from the matched <base href="..."> string
				inner := hrefRe.FindStringSubmatch(bm[0])
				if len(inner) > 1 {
					baseHrefs[inner[1]] = true
					pageBaseHref = inner[1]
				}
			}
		}
		if pageBaseHref != "" && hostedBasePath(pageBaseHref) == "" {
			pageBaseDir = filepath.Clean(filepath.Join(filepath.Dir(path), filepath.FromSlash(pageBaseHref)))
		}

		matches := hrefRe.FindAllStringSubmatch(content, -1)
		for _, m := range matches {
			href := m[1]

			// Skip <base href> values
			if baseHrefs[href] {
				continue
			}

			// Skip anchors and external links
			if strings.HasPrefix(href, "#") {
				continue
			}
			skip := false
			for _, scheme := range skipSchemes {
				if strings.HasPrefix(href, scheme) {
					skip = true
					break
				}
			}
			if skip {
				continue
			}

			// Strip query and fragment
			clean := strings.SplitN(href, "?", 2)[0]
			clean = strings.SplitN(clean, "#", 2)[0]
			if strings.HasPrefix(clean, "static/") || strings.Contains(clean, "/static/") {
				continue
			}

			target := ""
			if strings.HasPrefix(clean, "/") {
				docRoot := hostedBasePath(pageBaseHref)
				if docRoot == "" {
					docRoot = configuredBasePath
				}
				trimmed := strings.TrimPrefix(clean, docRoot)
				trimmed = strings.TrimPrefix(trimmed, "/")
				target = filepath.Join(outputDir, filepath.FromSlash(trimmed))
			} else {
				target = filepath.Clean(filepath.Join(pageBaseDir, filepath.FromSlash(clean)))
			}
			if _, statErr := os.Stat(target); os.IsNotExist(statErr) {
				rel, _ := filepath.Rel(outputDir, path)
				allBroken = append(allBroken, rel+" -> "+href)
			}
		}
		return nil
	})
	require.NoError(t, err)

	assert.Empty(t, allBroken, "broken links found:\n%s",
		strings.Join(allBroken, "\n"))
}

func TestPrintingPress_ResponseLinks(t *testing.T) {
	specBytes, err := os.ReadFile("../test_specs/burgershop.openapi.yaml")
	require.NoError(t, err)

	doc, err := libopenapi.NewDocument(specBytes)
	require.NoError(t, err)

	v3Model, buildErr := doc.BuildV3Model()
	require.NoError(t, buildErr)

	drDoc := model.NewDrDocument(v3Model)

	pp := newPressEngine(&pressEngineConfig{DrDoc: drDoc})
	site, err := pp.pressSite()
	require.NoError(t, err)

	// Find the createBurger operation (POST /burgers) — its 200 response has links
	var createBurger *OperationPage
	for _, op := range site.Operations {
		if op.OperationID == "createBurger" {
			createBurger = op
			break
		}
	}
	require.NotNil(t, createBurger, "createBurger operation should exist")

	// Find the 200 response
	var resp200 *ResponseInfo
	for _, r := range createBurger.Responses {
		if r.StatusCode == "200" {
			resp200 = r
			break
		}
	}
	require.NotNil(t, resp200, "200 response should exist on createBurger")
	require.NotEmpty(t, resp200.Links, "200 response should have links")

	// Check $ref links (LocateBurger, AnotherLocateBurger)
	linksByName := make(map[string]*LinkInfo)
	for _, li := range resp200.Links {
		linksByName[li.Name] = li
	}

	locateBurger, ok := linksByName["LocateBurger"]
	require.True(t, ok, "LocateBurger link should exist")
	assert.Equal(t, "locateBurger", locateBurger.OperationId)
	assert.NotNil(t, locateBurger.Ref, "LocateBurger should have a $ref")
	assert.Equal(t, "links", locateBurger.Ref.TypeSlug)

	anotherLocate, ok := linksByName["AnotherLocateBurger"]
	require.True(t, ok, "AnotherLocateBurger link should exist")
	assert.NotNil(t, anotherLocate.Ref, "AnotherLocateBurger should have a $ref")

	// Check operationSlug resolution — locateBurger operationId should resolve to a slug
	assert.NotEmpty(t, locateBurger.OperationSlug, "LocateBurger should have resolved operationSlug")

	// Verify the slug points to an actual operation
	found := false
	for _, op := range site.Operations {
		if op.Slug == locateBurger.OperationSlug {
			found = true
			break
		}
	}
	assert.True(t, found, "operationSlug %q should match an existing operation", locateBurger.OperationSlug)

	// Find ListBurgerDressings link on the locateBurger 200 response (GET /burgers/{burgerId})
	var locateBurgerOp *OperationPage
	for _, op := range site.Operations {
		if op.OperationID == "locateBurger" {
			locateBurgerOp = op
			break
		}
	}
	require.NotNil(t, locateBurgerOp, "locateBurger operation should exist")

	var locateResp200 *ResponseInfo
	for _, r := range locateBurgerOp.Responses {
		if r.StatusCode == "200" {
			locateResp200 = r
			break
		}
	}
	require.NotNil(t, locateResp200, "200 response should exist on locateBurger")
	require.NotEmpty(t, locateResp200.Links, "locateBurger 200 should have links")

	var dressingsLink *LinkInfo
	for _, li := range locateResp200.Links {
		if li.Name == "ListBurgerDressings" {
			dressingsLink = li
			break
		}
	}
	require.NotNil(t, dressingsLink, "ListBurgerDressings link should exist")
	assert.Equal(t, "listBurgerDressings", dressingsLink.OperationId)
	assert.Equal(t, "Try the ketchup!", dressingsLink.Description)
	assert.Nil(t, dressingsLink.Ref, "inline link should not have a $ref")

	// The HTML renderer reads the resolved links directly.
	assert.Empty(t, createBurger.ResponsesJSON)
	assert.Contains(t, (&contentRenderer{}).operationContent(createBurger).Responses, "/"+locateBurger.OperationSlug+".html")
}

func TestPrintingPress_WebhookNav(t *testing.T) {
	specBytes, err := os.ReadFile("../test_specs/burgershop.openapi.yaml")
	require.NoError(t, err)

	doc, err := libopenapi.NewDocument(specBytes)
	require.NoError(t, err)

	v3Model, buildErr := doc.BuildV3Model()
	require.NoError(t, buildErr)

	drDoc := model.NewDrDocument(v3Model)

	pp := newPressEngine(&pressEngineConfig{DrDoc: drDoc})
	site, err := pp.pressSite()
	require.NoError(t, err)

	// Webhooks should be collected
	require.NotEmpty(t, site.Webhooks, "burgershop has webhooks")

	// NavWebhooks should be populated
	require.NotEmpty(t, site.NavWebhooks, "NavWebhooks should be populated")
	assert.Len(t, site.NavWebhooks, len(site.Webhooks),
		"NavWebhooks count should match Webhooks count")

	// Each NavWebhook should have method, path, and slug
	for _, nw := range site.NavWebhooks {
		assert.NotEmpty(t, nw.Method, "webhook nav should have method")
		assert.NotEmpty(t, nw.Path, "webhook nav should have path")
		assert.NotEmpty(t, nw.Slug, "webhook nav should have slug")
	}

	// Root page should include webhooks
	require.NotNil(t, site.Root)
	assert.NotEmpty(t, site.Root.Webhooks, "root page should include webhooks")
	assert.Len(t, site.Root.Webhooks, len(site.NavWebhooks))

	// HTML site should write webhook pages
	outputDir := t.TempDir()
	err = WriteHTMLSite(site, outputDir, "")
	require.NoError(t, err)

	for _, wh := range site.Webhooks {
		assert.FileExists(t, filepath.Join(outputDir, "operations", wh.Slug+".html"),
			"webhook page should exist: %s", wh.Slug)
	}
}

func TestPrintingPress_OperationCallbacks(t *testing.T) {
	specBytes, err := os.ReadFile("../test_specs/burgershop.openapi.yaml")
	require.NoError(t, err)

	doc, err := libopenapi.NewDocument(specBytes)
	require.NoError(t, err)

	v3Model, buildErr := doc.BuildV3Model()
	require.NoError(t, buildErr)

	drDoc := model.NewDrDocument(v3Model)

	pp := newPressEngine(&pressEngineConfig{DrDoc: drDoc})
	site, err := pp.pressSite()
	require.NoError(t, err)

	// Find locateBurger operation — has burgerCallback with $ref
	var locateBurger *OperationPage
	for _, op := range site.Operations {
		if op.OperationID == "locateBurger" {
			locateBurger = op
			break
		}
	}
	require.NotNil(t, locateBurger, "locateBurger operation should exist")

	// Callbacks should be populated
	require.NotEmpty(t, locateBurger.Callbacks, "locateBurger should have callbacks")

	cb := locateBurger.Callbacks[0]
	assert.Equal(t, "burgerCallback", cb.Name)

	// Should have $ref to components/callbacks/BurgerCallback
	require.NotNil(t, cb.Ref, "callback should have a $ref")
	assert.Equal(t, "callbacks", cb.Ref.TypeSlug)
	assert.Equal(t, "BurgerCallback", cb.Ref.Name)

	// Should have operations from the resolved callback
	require.NotEmpty(t, cb.Operations, "callback should have operations")

	cbOp := cb.Operations[0]
	assert.Equal(t, "POST", cbOp.Method)
	assert.Equal(t, "{$request.query.queryUrl}", cbOp.Expression)

	// Callback operation should have a request body
	require.NotNil(t, cbOp.RequestBody, "callback operation should have request body")
	require.NotEmpty(t, cbOp.RequestBody.Content, "request body should have content")

	// Callback operation should have a 200 response
	require.NotEmpty(t, cbOp.Responses, "callback operation should have responses")
	assert.Equal(t, "200", cbOp.Responses[0].StatusCode)

	assert.Empty(t, locateBurger.CallbacksJSON)
	assert.Contains(t, (&contentRenderer{}).operationContent(locateBurger).Callbacks, "burgerCallback")

	// Operations without callbacks should have empty Callbacks
	var createBurger *OperationPage
	for _, op := range site.Operations {
		if op.OperationID == "createBurger" {
			createBurger = op
			break
		}
	}
	require.NotNil(t, createBurger)
	assert.Empty(t, createBurger.Callbacks)
	assert.Empty(t, createBurger.CallbacksJSON)
}

func TestPrintingPress_NoV3Document(t *testing.T) {
	drDoc := &model.DrDocument{}
	pp := newPressEngine(&pressEngineConfig{DrDoc: drDoc})
	_, err := pp.pressSite()
	assert.ErrorIs(t, err, ErrNoV3Document)
}

// readTagPages returns the HTML of every tag page of a written site, as one string.
func readTagPages(t *testing.T, outputDir string) string {
	t.Helper()
	pages, err := filepath.Glob(filepath.Join(outputDir, "tags", "*.html"))
	require.NoError(t, err)
	require.NotEmpty(t, pages)
	var html strings.Builder
	for _, page := range pages {
		content, err := os.ReadFile(page)
		require.NoError(t, err)
		html.Write(content)
	}
	return html.String()
}
