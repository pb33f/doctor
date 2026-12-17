// Copyright 2024-2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io
// SPDX-License-Identifier: Apache-2.0

package printingpress

import (
	"bytes"
	"io/fs"
	"log/slog"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	ppmodel "github.com/pb33f/doctor/printingpress/model"
	"github.com/pb33f/doctor/printingpress/render"
	"github.com/pb33f/testify/assert"
	"github.com/pb33f/testify/require"
)

func TestStandaloneGuideRebuild(t *testing.T) {
	root, out := t.TempDir(), t.TempDir()
	writeGoldenFile(t, root, "docs/setup.svg", "<svg/>")
	writeGoldenFile(t, out, "manual.html", "Keep this file")
	source := "docs/getting-started/setup.md"
	writeGoldenFile(t, root, "docs/getting-started/next.md", "# Next")
	build := func(meta string) {
		t.Helper()
		writeGoldenFile(t, root, source, "---\ntitle: Setup\n"+meta+"\n---\n[Next](next.md)\n\n![Image](../setup.svg)")
		pp, err := CreatePrintingPressFromBytes([]byte(minimalContentPageSpec()), &PrintingPressConfig{
			BasePath: root, SpecPath: filepath.Join(root, "openapi.yaml"), OutputDir: out, EnableContentPages: true, SharedAssetBaseURL: "/shared",
		})
		require.NoError(t, err)
		_, err = pp.PrintLLM()
		require.NoError(t, err)
		_, err = pp.PrintHTML()
		require.NoError(t, err)
	}
	build("order: 1")
	const rel = "getting-started/setup.html"
	page := readOutput(t, out, rel)
	check := func(pattern string) string {
		t.Helper()
		target := resolvePageHref(page, rel, hrefOf(t, page, pattern))
		name := filepath.Join(out, filepath.FromSlash(target))
		require.FileExists(t, name)
		return name
	}
	markdown := check(`type="text/markdown" href="([^"]+)"`)
	image := check(`src="([^"]*setup.svg)"`)
	check(`href="([^"]*next.html)"`)
	file := filepath.Join(out, filepath.FromSlash(rel))
	build("audience: agents")
	assert.NoFileExists(t, file)
	assert.FileExists(t, markdown)
	assert.FileExists(t, image)
	build("audience: humans")
	assert.FileExists(t, file)
	assert.NoFileExists(t, markdown)
	assert.NotContains(t, readOutput(t, out, rel), `type="text/markdown"`)
	assert.FileExists(t, image)
	build("draft: true")
	assert.NoFileExists(t, file)
	assert.NoFileExists(t, markdown)
	assert.NoFileExists(t, image)
	assert.Equal(t, "Keep this file", readOutput(t, out, "manual.html"))
}

func TestHostedRuntimeAndPortableBrandLinks(t *testing.T) {
	spec := minimalContentPageSpec() + "\ncomponents:\n  schemas:\n    Receipt: {type: object, properties: {id: {type: integer}}}\n"
	for _, theme := range []string{"simple", "corporate", "pb33f"} {
		t.Run(theme, func(t *testing.T) {
			out := t.TempDir()
			pp, err := CreatePrintingPressFromBytes([]byte(spec), &PrintingPressConfig{OutputDir: out, Theme: theme, SharedAssetBaseURL: "/shared"})
			require.NoError(t, err)
			site, err := pp.PressModel()
			require.NoError(t, err)
			_, err = pp.PrintHTML()
			require.NoError(t, err)
			require.Len(t, site.Models["schemas"], 1)
			op, model := site.Operations[0], site.Models["schemas"][0]
			assert.Nil(t, op.Content)
			assert.Empty(t, model.ContentHTML)
			for _, rel := range []string{"operations/" + op.Slug + ".html", "models/schemas/" + model.Slug + ".html"} {
				page := readOutput(t, out, rel)
				if theme != "pb33f" {
					href := hrefOf(t, page, `class="`+theme+`-brand" href="([^"]+)"`)
					assert.Equal(t, "index.html", resolvePageHref(page, rel, href))
				}
				styles := regexp.MustCompile(`(?:href="|url\(")([^"]+\.css)"`).FindAllStringSubmatch(page, -1)
				require.NotEmpty(t, styles)
				var shared, local bool
				for _, style := range styles {
					href := style[1]
					if asset, ok := strings.CutPrefix(href, "/shared/"); ok {
						_, err := fs.Stat(SharedAssets, asset)
						require.NoError(t, err, rel)
						shared = true
					} else {
						require.FileExists(t, filepath.Join(out, filepath.FromSlash(resolvePageHref(page, rel, href))), href)
						local = true
					}
				}
				assert.True(t, shared && local, rel)
			}
		})
	}
}

func TestCatalogIgnoresUnrelatedLayoutsAndReportsDocsInputs(t *testing.T) {
	root := t.TempDir()
	writeGoldenFile(t, root, "openapi.yaml", minimalContentPageSpec())
	writeGoldenFile(t, root, "layouts/_default/baseof.html", "{{unknownHugoFunction .}}")
	writeGoldenFile(t, root, "assets/css/custom.css", "body{color:blue}")
	cfg := aggregateNavigationTestConfig(root, NewMemorySpecStateStore(), nil)
	ap, err := CreateAggregatePrintingPressFromPath(root, cfg)
	require.NoError(t, err)
	_, err = ap.PrintHTML()
	require.NoError(t, err)
	assert.NoFileExists(t, filepath.Join(cfg.OutputDir, "static", "site-css", "custom.css"))
	ap.config.SiteKind = ppmodel.SiteKindDocs
	_, err = ap.PrintHTML()
	require.ErrorContains(t, err, "baseof.html")
	require.ErrorContains(t, err, strconv.Quote(filepath.Join(root, "layouts")))
	require.NoError(t, os.Remove(filepath.Join(root, "layouts", "_default", "baseof.html")))
	writeGoldenFile(t, root, "nav.yaml", "tabs: [")
	ap.config.NavPath = filepath.Join(root, "nav.yaml")
	_, err = ap.PrintHTML()
	require.ErrorContains(t, err, "nav.yaml")
}

func TestFastDocsRepublishAndRepair(t *testing.T) {
	root := t.TempDir()
	writeGoldenFile(t, root, "services/notes/openapi.yaml", minimalContentPageSpec())
	writeGoldenFile(t, root, "services/notes/docs/start.md", "# Start\nRead this first.")
	writeGoldenFile(t, root, "docs/welcome.md", "# Welcome")
	writeGoldenFile(t, root, "img/mark.svg", "<svg/>")
	cfg := aggregateNavigationTestConfig(root, NewMemorySpecStateStore(), nil)
	cfg.SiteKind = ppmodel.SiteKindDocs
	cfg.Theme = "simple"
	cfg.Brand = &ppmodel.SiteBrand{Logo: "img/mark.svg", Favicon: "https://assets.example.org/favicon.ico"}
	ap, err := CreateAggregatePrintingPressFromPath(root, cfg)
	require.NoError(t, err)
	var builds int
	var entryDir string
	ap.preflightBuildEntrySite = func(spec *aggregateDiscoveredSpec, entry *ppmodel.CatalogSpecEntry) (*ppmodel.Site, error) {
		builds++
		entryDir = entry.OutputSubdir
		return ap.buildEntrySite(spec, entry)
	}
	opts := AggregateRenderOptions{HTML: true}
	build := func(rebuilt bool) {
		t.Helper()
		builds = 0
		_, err := ap.PrintSelectedOutputs(opts)
		require.NoError(t, err)
		assert.Equal(t, rebuilt, builds > 0, "preflight entry builds: %d", builds)
	}
	build(true)
	out := cfg.OutputDir
	matches, err := filepath.Glob(filepath.Join(out, filepath.FromSlash(entryDir), "operations", "*.html"))
	require.NoError(t, err)
	require.Len(t, matches, 1)
	rel := path.Join(entryDir, "operations", filepath.Base(matches[0]))
	page := readOutput(t, out, rel)
	logo := hrefOf(t, page, `class="simple-logo" src="([^"]+)"`)
	assert.Equal(t, "img/mark.svg", resolvePageHref(page, rel, logo))
	assert.Equal(t, "<svg/>", readOutput(t, out, "img/mark.svg"))
	assert.Contains(t, page, "https://assets.example.org/favicon.ico")
	guide := path.Join(entryDir, "start.html")
	assert.NotContains(t, readOutput(t, out, guide), `type="text/markdown"`)
	build(false)
	opts.LLM = true
	build(true)
	require.FileExists(t, filepath.Join(out, entryDir, "start.md"))
	assert.Contains(t, readOutput(t, out, guide), `type="text/markdown"`)
	build(false)
	writeGoldenFile(t, root, "services/notes/docs/start.md", "---\naudience: humans\n---\n# Start\nRead this first.")
	build(true)
	assert.NoFileExists(t, filepath.Join(out, entryDir, "start.md"))
	assert.NotContains(t, readOutput(t, out, guide), `type="text/markdown"`)
	writeGoldenFile(t, root, "shortcodes/info.html", "<aside>{{.Inner}}</aside>")
	build(true)
	build(false)
	ap.config.AppURL = "https://app.example.org"
	build(true)
	ap.config.Brand.Logo = "/company.svg"
	build(true)
	assert.Contains(t, readOutput(t, out, rel), `src="/company.svg"`)
	writeGoldenFile(t, root, "layouts/partials/simple-footer.html", "<footer>Updated footer</footer>")
	build(true)
	assert.Contains(t, readOutput(t, out, rel), "Updated footer")
	build(false)
	writeGoldenFile(t, root, "layouts/api/operation.html", "{{.Missing}}")
	_, err = ap.PrintSelectedOutputs(opts)
	require.ErrorContains(t, err, "operation.html")
	require.ErrorContains(t, err, filepath.Base(matches[0]))
	require.NoFileExists(t, matches[0])
	require.NoError(t, os.Remove(filepath.Join(root, "layouts", "api", "operation.html")))
	build(true)
	require.FileExists(t, matches[0])
	writeGoldenFile(t, out, "static/themes/simple/local.txt", "keep")
	ap.config.Theme = "corporate"
	build(true)
	assert.FileExists(t, filepath.Join(out, "static", "themes", "corporate", "corporate.css"))
	assert.NoFileExists(t, filepath.Join(out, "static", "themes", "simple", "simple.css"))
	assert.Equal(t, "keep", readOutput(t, out, "static/themes/simple/local.txt"))
	assert.Contains(t, readOutput(t, out, rel), "corporate-brand")
	ap.config.Brand.Logo = "missing.svg"
	_, err = ap.PrintSelectedOutputs(opts)
	require.ErrorContains(t, err, "missing.svg")
}

func TestSharedFontRulesResolveRelativeToSharedStylesheet(t *testing.T) {
	out := t.TempDir()
	pp, err := CreatePrintingPressFromBytes([]byte(minimalContentPageSpec()), &PrintingPressConfig{
		OutputDir: out, Theme: "pb33f", SharedAssetBaseURL: "/shared/pp",
	})
	require.NoError(t, err)
	_, err = pp.PrintHTML()
	require.NoError(t, err)
	page := readOutput(t, out, "index.html")
	const fonts = "fonts/berkeley-mono.css"
	require.Contains(t, page, "/shared/pp/"+fonts)
	assert.NotContains(t, readOutput(t, out, "static/themes/pb33f/pb33f.css"), "../../fonts/")
	rules, err := fs.ReadFile(SharedAssets, fonts)
	require.NoError(t, err)
	files := regexp.MustCompile(`url\('([^']+)'\)`).FindAllSubmatch(rules, -1)
	require.Len(t, files, 7)
	for _, file := range files {
		name := path.Join(path.Dir(fonts), string(file[1]))
		_, err := fs.Stat(SharedAssets, name)
		require.NoError(t, err)
		if string(file[1]) == "BerkeleyMono-Regular.woff2" || string(file[1]) == "BerkeleyMono-Bold.woff2" {
			assert.Contains(t, page, `rel="preload" href="/shared/pp/`+name+`"`)
		}
	}
}

func TestFastNestedGuideUsesSiteShortcodesAndOperations(t *testing.T) {
	root := t.TempDir()
	writeGoldenFile(t, root, "services/notes/openapi.yaml", minimalContentPageSpec())
	writeGoldenFile(t, root, "services/notes/docs/start.md", `---
title: Start
---
{{< diagram >}}

{{< operation "getPing" >}}
`)
	writeGoldenFile(t, root, "shortcodes/diagram.html", `<img alt="Map" src="{{.Asset "map.svg"}}">`)
	cfg := aggregateNavigationTestConfig(root, NewMemorySpecStateStore(), nil)
	cfg.SiteKind = ppmodel.SiteKindDocs
	var logs bytes.Buffer
	cfg.Logger = slog.New(slog.NewTextHandler(&logs, nil))
	ap, err := CreateAggregatePrintingPressFromPath(root, cfg)
	require.NoError(t, err)
	for _, version := range []string{"first", "second", "second"} {
		writeGoldenFile(t, root, "services/notes/docs/map.svg", `<svg id="`+version+`"/>`)
		_, err := ap.PrintHTML()
		require.NoError(t, err)
		dir := ap.plan.discovered[0].OutputSubdir
		html := readOutput(t, cfg.OutputDir, path.Join(dir, "start.html"))
		href := hrefOf(t, html, `src="([^"]*map.svg)"`)
		assert.Contains(t, readOutput(t, cfg.OutputDir, path.Join(dir, href)), version)
		assert.Contains(t, html, "/ping")
		assert.NotContains(t, logs.String(), "no API reference")
		assert.NotContains(t, logs.String(), "unknown shortcode")
	}
}

func TestFailedOperationLayoutInvalidatesItsPagesBeforePublishingAssets(t *testing.T) {
	root := t.TempDir()
	spec := minimalContentPageSpec() + `  /health:
    get:
      operationId: getHealth
      responses:
        "200":
          description: Healthy
`
	writeGoldenFile(t, root, "services/notes/openapi.yaml", spec)
	writeGoldenFile(t, root, "assets/css/site.css", "body { color: green }")
	cfg := aggregateNavigationTestConfig(root, NewMemorySpecStateStore(), nil)
	cfg.SiteKind = ppmodel.SiteKindDocs
	cfg.WorkersPerPool = 1
	ap, err := CreateAggregatePrintingPressFromPath(root, cfg)
	require.NoError(t, err)
	_, err = ap.PrintHTML()
	require.NoError(t, err)
	dir := filepath.Join(cfg.OutputDir, ap.plan.discovered[0].OutputSubdir)
	paths, err := filepath.Glob(filepath.Join(dir, "operations", "*.html"))
	require.NoError(t, err)
	require.Len(t, paths, 2)
	writeGoldenFile(t, root, "layouts/api/operation.html", "{{.Missing}}")
	writeGoldenFile(t, root, "assets/css/site.css", "body { color: red }")
	_, err = ap.PrintHTML()
	require.ErrorContains(t, err, "operation.html")
	for _, name := range paths {
		assert.NoFileExists(t, name)
	}
	assert.FileExists(t, filepath.Join(dir, "index.html"))
	assert.Contains(t, readOutput(t, cfg.OutputDir, "static/site-css/site.css"), "green")
	require.NoError(t, os.Remove(filepath.Join(root, "layouts/api/operation.html")))
	_, err = ap.PrintHTML()
	require.NoError(t, err)
	for _, name := range paths {
		assert.FileExists(t, name)
	}
	assert.Contains(t, readOutput(t, cfg.OutputDir, "static/site-css/site.css"), "red")
	writeGoldenFile(t, root, "layouts/api/partials/breadcrumb.html", "{{.Missing}}")
	_, err = ap.PrintHTML()
	require.ErrorContains(t, err, "breadcrumb.html")
	for _, name := range paths {
		assert.NoFileExists(t, name)
	}
	assert.NoFileExists(t, filepath.Join(dir, "index.html"))
}

func TestPageWorkerStopsPreparingAfterTemplateError(t *testing.T) {
	stack, err := render.LoadTheme("simple", "")
	require.NoError(t, err)
	count := 0
	jobs := make([]htmlWriteJob, 16)
	out := t.TempDir()
	for i := range jobs {
		jobs[i] = htmlWriteJob{
			path:    filepath.Join(out, strconv.Itoa(i)+".html"),
			params:  pageParams{Theme: stack},
			prepare: func() render.Body { count++; return render.Body{Template: "missing.html"} },
		}
	}
	require.ErrorContains(t, writeHTMLJobs(jobs, 1, nil), "missing.html")
	assert.Equal(t, 1, count)
}

func TestCatalogBrandOnEntryPages(t *testing.T) {
	for _, name := range []string{"pb33f", "simple", "corporate", "folder"} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			writeGoldenFile(t, root, "services/notes/openapi.yaml", minimalContentPageSpec())
			writeGoldenFile(t, root, "services/notes/docs/manual/start.md", "---\ntitle: Start\n---\nRead this first.")
			writeGoldenFile(t, root, "images/logo.svg", "<svg/>")
			writeGoldenFile(t, root, "images/icon.ico", "icon")
			cfg := aggregateNavigationTestConfig(root, NewMemorySpecStateStore(), nil)
			cfg.SiteKind = ppmodel.SiteKindCatalog
			cfg.Theme = name
			if name == "folder" {
				cfg.Theme = t.TempDir()
				writeGoldenFile(t, cfg.Theme, "theme.yaml", "name: base-child\n")
			}
			cfg.Brand = &ppmodel.SiteBrand{Logo: "images/logo.svg", Favicon: "images/icon.ico", HeaderLinks: []*ppmodel.SiteHeaderLink{{Label: "Support", Href: "https://example.org/help"}, {Label: "Company", Href: "company.html"}, {Label: "Top", Href: "#top"}}}
			ap, err := CreateAggregatePrintingPressFromPath(root, cfg)
			require.NoError(t, err)
			_, err = ap.PrintHTML()
			require.NoError(t, err)
			dir := ap.plan.discovered[0].OutputSubdir
			ops, err := filepath.Glob(filepath.Join(cfg.OutputDir, dir, "operations", "*.html"))
			require.NoError(t, err)
			require.Len(t, ops, 1)
			op := path.Join(dir, "operations", filepath.Base(ops[0]))
			for _, rel := range []string{"index.html", op, path.Join(dir, "manual/start.html")} {
				html := readOutput(t, cfg.OutputDir, rel)
				logo := hrefOf(t, html, `src="([^"]*images/logo.svg)"`)
				favicon := hrefOf(t, html, `rel="icon" href="([^"]+)"`)
				assert.Equal(t, "images/logo.svg", resolvePageHref(html, rel, logo))
				assert.Equal(t, "images/icon.ico", resolvePageHref(html, rel, favicon))
				assert.Contains(t, html, `href="https://example.org/help"`)
				company := hrefOf(t, html, `href="([^"]*company.html)"`)
				assert.Equal(t, "company.html", resolvePageHref(html, rel, company))
				assert.Contains(t, html, `href="#top"`)
				assert.NotContains(t, html, "<html lang=\"en\"\n>")
			}
			ap.config.Brand.HeaderLinks[0].Href = "https://example.org/support"
			_, err = ap.PrintHTML()
			require.NoError(t, err)
			assert.Contains(t, readOutput(t, cfg.OutputDir, op), `href="https://example.org/support"`)
		})
	}
}

func TestReferenceIndexesDoNotSelectTheOverview(t *testing.T) {
	spec := strings.Replace(minimalContentPageSpec(), "summary: Ping", "summary: Ping\n      tags: [Health]", 1) + `
components:
  schemas:
    Receipt: {type: object}
`
	out := t.TempDir()
	pp, err := CreatePrintingPressFromBytes([]byte(spec), &PrintingPressConfig{OutputDir: out})
	require.NoError(t, err)
	_, err = pp.PrintHTML()
	require.NoError(t, err)
	site, err := pp.PressModel()
	require.NoError(t, err)
	require.NotEmpty(t, site.NavTags)
	for _, name := range []string{"models/index.html", "models/schemas/index.html", "tags/" + site.NavTags[0].Slug + ".html"} {
		html := readOutput(t, out, name)
		assert.NotContains(t, html, `class="nav-home active"`)
		assert.Contains(t, html, `data-active="index:`)
	}
}
