// Copyright 2024-2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io
// SPDX-License-Identifier: Apache-2.0

package printingpress

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/pb33f/doctor/printingpress/theme"
	"github.com/pb33f/testify/assert"
	"github.com/pb33f/testify/require"
)

const iconFile = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16"><path d="M1 1h14v14H1z"/></svg>`

func TestIconFromFile_NamesPaletteAndColour(t *testing.T) {
	cases := []struct {
		file string
		want theme.Icon
		ok   bool
	}{
		{"compass.svg", theme.Icon{Name: "compass", File: "compass.svg"}, true},
		{"logo.color.svg", theme.Icon{Name: "logo", File: "logo.color.svg", Color: true}, true},
		{"globe.dark.svg", theme.Icon{Name: "globe", File: "globe.dark.svg", Mode: theme.IconModeDark}, true},
		{"globe.light.color.svg", theme.Icon{Name: "globe", File: "globe.light.color.svg", Color: true, Mode: theme.IconModeLight}, true},
		{"notes.txt", theme.Icon{}, false},
		{".svg", theme.Icon{}, false},
	}
	for _, c := range cases {
		got, ok := theme.IconFromFile(c.file)
		assert.Equal(t, c.ok, ok, c.file)
		assert.Equal(t, c.want, got, c.file)
	}
}

func TestDocsSite_SiteIconsCardsAndCopy(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "assets", "icons", "compass.svg"), iconFile)
	writeFile(t, filepath.Join(root, "assets", "icons", "logo.color.svg"), iconFile)
	writeFile(t, filepath.Join(root, "assets", "icons", "globe.light.color.svg"), iconFile)
	writeFile(t, filepath.Join(root, "assets", "icons", "globe.dark.color.svg"), iconFile)
	writeFile(t, filepath.Join(root, "docs", "next.md"), "---\ntitle: Next\n---\nNext.\n")
	writeFile(t, filepath.Join(root, "docs", "tour.md"), "---\ntitle: Tour\n---\n"+
		"Look for the {{< icon compass >}} compass.\n\n"+
		"{{< cards layout=\"path\" columns=\"3\" >}}\n"+
		"{{< card title=\"Start\" href=\"next.md\" icon=\"compass\" >}}\nRead on.\n{{< /card >}}\n"+
		"{{< card title=\"Install\" href=\"next.md\" prompt=\"$\" command=\"tool install\" >}}\nGet it.\n{{< /card >}}\n"+
		"{{< /cards >}}\n")

	_, outputDir := buildDocsSiteFixture(t, root, nil)

	sheet := readOutput(t, outputDir, "static/pp-icons.css")
	assert.Contains(t, sheet, `.pp-icon[data-icon="compass"] { --pp-icon: url("site-icons/compass.svg"); }`, "a site icon is a shape, drawn from the site's folder")
	assert.Contains(t, sheet, `.pp-icon[data-icon="logo"] { background: url("site-icons/logo.color.svg")`, "a .color icon keeps its colours")
	light := strings.Index(sheet, `.pp-icon[data-icon="globe"] { background: url("site-icons/globe.light.color.svg")`)
	dark := strings.Index(sheet, `:root[theme="dark"] .pp-icon[data-icon="globe"] { background: url("site-icons/globe.dark.color.svg")`)
	require.GreaterOrEqual(t, light, 0, "the light file is the icon's rule")
	assert.Greater(t, dark, light, "the dark file follows it, for the dark palette")
	assert.Equal(t, iconFile, readOutput(t, outputDir, "static/site-icons/compass.svg"))

	page := readOutput(t, outputDir, "tour.html")
	assert.Contains(t, page, `static/pp-icons.css`, "every page loads the icon sheet")
	assert.Contains(t, page, `static/pp-copy.js`, "and the copy script")
	assert.Contains(t, page, `Look for the <span class="pp-icon" data-icon="compass" aria-hidden="true"></span> compass.`)
	assert.Contains(t, page, `<div class="pp-cards pp-cards-path" style="--pp-cards-columns:3">`)
	assert.Contains(t, page, `<a class="pp-card" href="next.html"><span class="pp-card-icon"><span class="pp-icon" data-icon="compass" aria-hidden="true"></span></span><p class="pp-card-title">Start</p>`)
	assert.Contains(t, page, `<div class="pp-card pp-card-with-command"><p class="pp-card-title"><a class="pp-card-link" href="next.html">Install</a></p>`, "a card with a command is not a link itself; its title is")
	assert.Contains(t, page, `<div class="pp-card-command"><span class="pp-card-prompt" aria-hidden="true">$</span><code>tool install</code><button type="button" class="pp-copy" data-pp-copy="tool install"`)

	md := readOutput(t, outputDir, "tour.md")
	assert.Contains(t, md, "Look for the  compass.", "an icon is left out of page.md")
	assert.Contains(t, md, "- [Install](next.md): Get it. `tool install`", "a card's command reaches page.md")
}

func TestDocsSite_CorporateDrawsEachPageKind(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "docs", "_index.md"), "---\ntitle: Home\ndescription: Welcome.\n---\nHello.\n")
	writeFile(t, filepath.Join(root, "docs", "guide", "_index.md"), "---\ntitle: Guide\nicon: book\nparams:\n  hues: \"50,28\"\n---\nThe guide.\n")
	writeFile(t, filepath.Join(root, "docs", "guide", "first.md"), "---\ntitle: First\ndescription: The first page.\naction:\n  label: Open it\n  href: \"#first\"\n  icon: home\n---\n## One\n\nText.\n")
	writeFile(t, filepath.Join(root, "docs", "guide", "second.md"), "---\ntitle: Second\nparams:\n  hues: \"1,2\"\n---\nText.\n")

	catalog, outputDir := buildDocsSiteFixture(t, root, &AggregatePrintingPressConfig{Theme: "corporate", AppURL: "https://app.example.com"})

	home := readOutput(t, outputDir, "index.html")
	assert.Contains(t, home, `corporate-kind-home`)
	assert.Contains(t, home, `<div class="corporate-band" aria-hidden="true"></div>`)
	assert.NotContains(t, home, `pp-guide-cards`, "a home page of its own is the whole home page")

	section := readOutput(t, outputDir, "guide/index.html")
	assert.Contains(t, section, `corporate-kind-section`)
	assert.Contains(t, section, `<header class="pp-content-page-header corporate-head-tiled"><span class="corporate-tile"><span class="pp-icon" data-icon="book" aria-hidden="true"></span></span><h1>Guide</h1>`)
	assert.Contains(t, section, `<ol class="corporate-reading-list"><li><a class="corporate-reading-row" href="first.html"><strong>First</strong><span>The first page.</span>`)
	assert.NotContains(t, section, `corporate-aside`, "a section page is wide")

	first := readOutput(t, outputDir, "guide/first.html")
	assert.Contains(t, first, `corporate-kind-page`)
	assert.Contains(t, first, `<h2 class="corporate-aside-title">On this page</h2><ul class="corporate-aside-list"><li class="level-2"><a href="#one">One</a></li></ul>`)
	assert.Contains(t, first, `corporate-aside-action" href="https://app.example.com/#first" target="_blank" rel="noopener"><span class="pp-icon corporate-icon" data-icon="home" aria-hidden="true"></span>Open it</a>`, "the page's action joins the app's address")
	assert.Contains(t, first, `<nav class="corporate-neighbours" aria-label="Previous and next pages">`)

	var firstPage, secondPage = -1, -1
	for i, page := range catalog.ContentPages {
		switch page.Href {
		case "guide/first.html":
			firstPage = i
		case "guide/second.html":
			secondPage = i
		}
	}
	require.GreaterOrEqual(t, firstPage, 0)
	require.GreaterOrEqual(t, secondPage, 0)
	assert.Equal(t, map[string]string{"hues": "50,28"}, docsPageParams(catalog, catalog.ContentPages[firstPage]), "a page takes its section's params")
	assert.Equal(t, map[string]string{"hues": "1,2"}, docsPageParams(catalog, catalog.ContentPages[secondPage]), "its own params win")
}
