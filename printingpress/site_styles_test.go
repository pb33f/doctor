// Copyright 2024-2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io
// SPDX-License-Identifier: Apache-2.0

package printingpress

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pb33f/testify/assert"
	"github.com/pb33f/testify/require"
)

// A site's CSS files are joined, in name order, into static/pp-site.css.
// Other files in the folder are not.
func TestWriteSiteStyles(t *testing.T) {
	site := t.TempDir()
	out := t.TempDir()
	styles := siteStylesDir(site)
	require.NoError(t, os.MkdirAll(styles, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(styles, "b.css"), []byte(".b { color: red; }"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(styles, "a.css"), []byte(".a { color: blue; }\n"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(styles, "notes.txt"), []byte("not a stylesheet"), 0o644))

	written, err := writeSiteStyles(out, styles)
	require.NoError(t, err)
	require.Len(t, written, 1)

	css, err := os.ReadFile(filepath.Join(out, "static", "pp-site.css"))
	require.NoError(t, err)
	body := string(css)
	assert.Contains(t, body, "/* a.css */\n.a { color: blue; }\n")
	assert.Contains(t, body, "/* b.css */\n.b { color: red; }\n")
	assert.Less(t, strings.Index(body, ".a {"), strings.Index(body, ".b {"))
	assert.NotContains(t, body, "not a stylesheet")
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
