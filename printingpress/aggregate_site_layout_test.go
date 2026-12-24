// https://pb33f.io
// SPDX-License-Identifier: Apache-2.0

package printingpress

import (
	"bytes"
	"log/slog"
	"testing"

	"github.com/pb33f/testify/assert"
	"github.com/pb33f/testify/require"
)

const landingLayout = `<!doctype html><html>{{template "partials/head.html" .}}<body class="landing" data-layout="{{.Page.Layout}}"><main>{{.Page.Body}}</main>{{.Engine.AfterBody}}</body></html>`

// A page that names a layout is drawn by that template: here a landing home
// page with no navigation column, breadcrumb or title block. A page that
// names none is drawn as it always was.
func TestDocsSitePageLayout(t *testing.T) {
	root := t.TempDir()
	writeGoldenFile(t, root, "docs/_index.md", "---\ntitle: Home\nlayout: landing\n---\nWelcome home.\n")
	writeGoldenFile(t, root, "docs/install.md", "---\ntitle: Install\n---\nSteps.\n")
	writeGoldenFile(t, root, "docs/tour.md", "---\ntitle: Tour\nlayout: landing\n---\nTake the tour.\n")
	writeGoldenFile(t, root, "layouts/landing.html", landingLayout)

	_, outputDir := buildDocsSiteFixture(t, root, nil)

	for page, text := range map[string]string{"index.html": "Welcome home.", "tour.html": "Take the tour."} {
		html := readOutput(t, outputDir, page)
		assert.Contains(t, html, `<body class="landing" data-layout="landing">`, page)
		assert.Contains(t, html, "<main><p>"+text+"</p>", "%s: the layout gets the page's own content", page)
		assert.NotContains(t, html, "<pp-layout", "%s: no navigation column", page)
		assert.NotContains(t, html, "pp-breadcrumb", "%s: no breadcrumb", page)
		assert.NotContains(t, html, "pp-content-page-header", "%s: no title block", page)
		assert.Contains(t, html, "pp-site.css", "%s: the layout's head is the theme's head", page)
	}

	install := readOutput(t, outputDir, "install.html")
	assert.Contains(t, install, "<pp-layout", "a page that names no layout keeps the theme's shell")
	assert.Contains(t, install, "pp-content-page-header")
	assert.NotContains(t, install, `class="landing"`)
}

// A page with no layout builds to the same HTML whether or not the site has
// named layouts.
func TestDocsSitePageWithoutLayoutIsUnchanged(t *testing.T) {
	build := func(withLayouts bool) string {
		root := t.TempDir()
		writeGoldenFile(t, root, "docs/_index.md", "---\ntitle: Home\n---\nWelcome home.\n")
		writeGoldenFile(t, root, "docs/install.md", "---\ntitle: Install\n---\nSteps.\n")
		if withLayouts {
			writeGoldenFile(t, root, "layouts/landing.html", landingLayout)
		}
		_, outputDir := buildDocsSiteFixture(t, root, nil)
		return readOutput(t, outputDir, "index.html") + readOutput(t, outputDir, "install.html")
	}
	assert.Equal(t, build(false), build(true))
}

// A layout comes from the usual lookup order: the site's layouts folder wins
// over the theme's.
func TestDocsSitePageLayoutLookupOrder(t *testing.T) {
	root := t.TempDir()
	writeGoldenFile(t, root, "docs/_index.md", "---\ntitle: Home\nlayout: landing\n---\nWelcome home.\n")
	writeGoldenFile(t, root, "docs/wide.md", "---\ntitle: Wide\nlayout: wide\n---\nWide page.\n")
	writeGoldenFile(t, root, "skin/theme.yaml", "name: skin\nextends: simple\n")
	writeGoldenFile(t, root, "skin/layouts/landing.html", `<html><body>THEME LANDING {{.Page.Body}}</body></html>`)
	writeGoldenFile(t, root, "skin/layouts/wide.html", `<html><body>THEME WIDE {{.Page.Body}}</body></html>`)
	writeGoldenFile(t, root, "layouts/landing.html", `<html><body>SITE LANDING {{.Page.Body}}</body></html>`)

	_, outputDir := buildDocsSiteFixture(t, root, &AggregatePrintingPressConfig{Theme: root + "/skin"})

	assert.Contains(t, readOutput(t, outputDir, "index.html"), "SITE LANDING <p>Welcome home.</p>")
	assert.Contains(t, readOutput(t, outputDir, "wide.html"), "THEME WIDE <p>Wide page.</p>")
}

// A layout no layouts folder has is a warning, and the page is drawn by
// layout.html. A layout is a file at the top of a layouts folder, so a
// partial is never one.
func TestDocsSitePageLayoutUnknownFallsBack(t *testing.T) {
	root := t.TempDir()
	writeGoldenFile(t, root, "docs/_index.md", "---\ntitle: Home\n---\nWelcome home.\n")
	writeGoldenFile(t, root, "docs/missing.md", "---\ntitle: Missing\nlayout: nowhere\n---\nStill here.\n")
	writeGoldenFile(t, root, "docs/partial.md", "---\ntitle: Partial\nlayout: partials/head\n---\nStill here too.\n")

	var logs bytes.Buffer
	config := &AggregatePrintingPressConfig{Logger: slog.New(slog.NewTextHandler(&logs, nil))}
	_, outputDir := buildDocsSiteFixture(t, root, config)

	for _, page := range []string{"missing.html", "partial.html"} {
		html := readOutput(t, outputDir, page)
		assert.Contains(t, html, "<pp-layout", "%s is drawn by layout.html", page)
		assert.Contains(t, html, "Still here")
	}
	require.Contains(t, logs.String(), "page names a layout that no layouts folder has")
	assert.Contains(t, logs.String(), "layout=nowhere")
	assert.Contains(t, logs.String(), "layout=partials/head")
}

// A shortcode reaches a file in the theme's assets folder with .ThemeAsset,
// from a page at any depth.
func TestDocsSiteShortcodeThemeAsset(t *testing.T) {
	root := t.TempDir()
	writeGoldenFile(t, root, "docs/_index.md", "---\ntitle: Home\n---\n{{< mark >}}\n")
	writeGoldenFile(t, root, "docs/guides/deep.md", "---\ntitle: Deep\n---\n{{< mark >}}\n")
	writeGoldenFile(t, root, "skin/theme.yaml", "name: skin\nextends: simple\n")
	writeGoldenFile(t, root, "skin/assets/img/mark.svg", `<svg xmlns="http://www.w3.org/2000/svg"/>`)
	writeGoldenFile(t, root, "shortcodes/mark.html", `<img class="mark" src="{{.ThemeAsset "img/mark.svg"}}">`)

	_, outputDir := buildDocsSiteFixture(t, root, &AggregatePrintingPressConfig{Theme: root + "/skin"})

	assert.Contains(t, readOutput(t, outputDir, "index.html"), `<img class="mark" src="static/themes/skin/img/mark.svg">`)
	assert.Contains(t, readOutput(t, outputDir, "guides/deep.html"), `<img class="mark" src="../static/themes/skin/img/mark.svg">`)
	assert.FileExists(t, outputDir+"/static/themes/skin/img/mark.svg")
}
