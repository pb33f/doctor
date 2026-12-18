// Copyright 2024-2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io
// SPDX-License-Identifier: Apache-2.0

package printingpress

import (
	"os"
	"path/filepath"
	"strings"

	"testing"

	"github.com/pb33f/doctor/printingpress/render"

	"github.com/pb33f/testify/assert"
	"github.com/pb33f/testify/require"
)

// Each stylesheet loads in its own context, in filename order.
// Other files in the folder are not.
func TestWriteSiteStyles(t *testing.T) {
	site := t.TempDir()
	out := t.TempDir()
	styles := siteStylesDir(site)
	require.NoError(t, os.MkdirAll(styles, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(styles, "b.css"), []byte("@import url('a.css');\n.b { color: red; }"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(styles, "a.css"), []byte(".a { color: blue; }\n"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(styles, "notes.txt"), []byte("not a stylesheet"), 0o644))

	written, err := writeSiteStyles(out, styles)
	require.NoError(t, err)
	require.Len(t, written, 3)

	css, err := os.ReadFile(filepath.Join(out, "static", "pp-site.css"))
	require.NoError(t, err)
	assert.Equal(t, "@import url(\"site-css/a.css\");\n@import url(\"site-css/b.css\");\n", string(css))
	assert.Equal(t, "@import url('a.css');\n.b { color: red; }", readOutput(t, out, "static/site-css/b.css"))
	assert.Equal(t, ".a { color: blue; }\n", readOutput(t, out, "static/site-css/a.css"))
}

// A site with no styles still gets the file, so every page's link resolves.
func TestWriteSiteStylesWithoutStyles(t *testing.T) {
	out := t.TempDir()
	for _, dir := range []string{"", filepath.Join(t.TempDir(), "missing")} {
		written, err := writeSiteStyles(out, dir)
		require.NoError(t, err)
		require.Len(t, written, 1)
		css, err := os.ReadFile(written[0])
		require.NoError(t, err)
		assert.NotContains(t, string(css), "{")
	}
}

// Every theme links the site stylesheet after its own.
func TestThemesLinkSiteStylesLast(t *testing.T) {
	// theme-assets.html ends with the site stylesheet; the pb33f head, which
	// writes its own head, includes it after its last stylesheet.
	for file, include := range map[string]string{
		"theme/themes/base/layouts/partials/theme-assets.html": `partials/site-assets.html`,
		"theme/themes/pb33f/layouts/partials/head.html":        `partials/theme-assets.html`,
	} {
		data, err := os.ReadFile(file)
		require.NoError(t, err)
		body := string(data)
		site := strings.Index(body, include)
		require.GreaterOrEqual(t, site, 0, "%s links no site stylesheet", file)
		assert.Greater(t, site, strings.LastIndex(body, `rel="stylesheet"`), "%s links the site stylesheet before a theme stylesheet", file)
	}
}

func TestSiteIconLayerWinsForAllPalettes(t *testing.T) {
	dir := siteIconsDir(t.TempDir())
	require.NoError(t, os.MkdirAll(dir, 0o755))
	stack, err := render.LoadTheme("simple", "")
	require.NoError(t, err)
	for _, name := range []string{"home.light.svg", "home.dark.svg", "info.svg", "info.light.svg", "info.dark.svg"} {
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte("<svg/>"), 0o644))
	}
	out := t.TempDir()
	var previous string
	for range 10 {
		_, err = writeIconSheet(out, stack, dir)
		require.NoError(t, err)
		sheet := readOutput(t, out, "static/pp-icons.css")
		assert.NotContains(t, sheet, "themes/simple/icons/home.svg")
		assert.Contains(t, sheet, "site-icons/home.light.svg")
		assert.Contains(t, sheet, "site-icons/home.dark.svg")
		assert.Less(t, strings.Index(sheet, "info.svg"), strings.Index(sheet, "info.light.svg"))
		assert.Less(t, strings.Index(sheet, "info.light.svg"), strings.Index(sheet, "info.dark.svg"))
		if previous != "" {
			require.Equal(t, previous, sheet)
		}
		previous = sheet
	}
}

func TestSiteStylesAndIconsStayWithinSite(t *testing.T) {
	root := t.TempDir()
	outside := filepath.Join(t.TempDir(), "file")
	require.NoError(t, os.WriteFile(outside, []byte("outside"), 0o644))
	for _, name := range []string{"assets/css/site.css", "assets/icons/home.svg"} {
		file := filepath.Join(root, name)
		require.NoError(t, os.MkdirAll(filepath.Dir(file), 0o755))
		if err := os.Symlink(outside, file); err != nil {
			t.Skip(err)
		}
	}
	_, err := writeSiteStyles(t.TempDir(), siteStylesDir(root))
	assert.ErrorContains(t, err, "site.css")
	_, err = writeIconSheet(t.TempDir(), nil, siteIconsDir(root))
	assert.ErrorContains(t, err, "home.svg")
}

func TestIconSheetSwitchesColorToMaskAndEscapesFileNames(t *testing.T) {
	assert.Equal(t, `"a\a b\"c\\d"`, cssString("a\nb\"c\\d"))
	root, out := t.TempDir(), t.TempDir()
	for _, name := range []string{"brand.light.color.svg", "brand.dark.svg", "c#.svg", "a b%.svg"} {
		writeGoldenFile(t, root, "assets/icons/"+name, "<svg/>")
	}
	_, err := writeIconSheet(out, nil, siteIconsDir(root))
	require.NoError(t, err)
	sheet := readOutput(t, out, "static/pp-icons.css")
	assert.Contains(t, sheet, `[data-icon="c#"] { --pp-icon: url("site-icons/c%23.svg")`)
	assert.Contains(t, sheet, `url("site-icons/a%20b%25.svg")`)
	_, dark, found := strings.Cut(sheet, `:root[data-pp-scheme="dark"] .pp-icon[data-icon="brand"] {`)
	require.True(t, found)
	rule, _, _ := strings.Cut(dark, "}")
	for _, want := range []string{`url("site-icons/brand.dark.svg")`, "background: currentColor", "-webkit-mask: var(--pp-icon)", " mask: var(--pp-icon)"} {
		assert.Contains(t, rule, want)
	}
}
