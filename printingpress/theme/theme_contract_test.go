// Copyright 2024-2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io
// SPDX-License-Identifier: Apache-2.0

package theme_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/pb33f/doctor/printingpress/render"
	"github.com/pb33f/doctor/printingpress/theme"
	"github.com/pb33f/testify/assert"
	"github.com/pb33f/testify/require"
)

// A theme's own css: and js: files load on every page, whichever theme it
// extends and whatever shape the page has. The site stylesheet loads after
// them. THEMES.md promises this to theme authors.
func TestContract_ThemeFilesLoadInEveryParentAndShape(t *testing.T) {
	parents := append([]string{""}, theme.BuiltinNames()...)
	shapes := []theme.Shape{theme.ShapeAPI, theme.ShapeSiteNav, theme.ShapeSite}
	for _, parent := range parents {
		root := t.TempDir()
		manifest := "name: child\ncss: [child.css]\njs: [child.js]\n"
		if parent != "" {
			manifest += "extends: " + parent + "\n"
		}
		writeFile(t, root, "child/theme.yaml", manifest)
		writeFile(t, root, "child/assets/child.css", "")
		writeFile(t, root, "child/assets/child.js", "")

		stack, err := render.LoadTheme(filepath.Join(root, "child"), "")
		require.NoError(t, err, "extends %q", parent)
		for _, shape := range shapes {
			view := siteView()
			view.Shape = shape
			html, err := stack.RenderString(view)
			require.NoError(t, err, "extends %q, shape %s", parent, shape)

			name := "extends " + parent + ", shape " + string(shape)
			assert.Equal(t, 1, strings.Count(html, `<link rel="stylesheet" href="child.css">`), name)
			assert.Equal(t, 1, strings.Count(html, `<script type="module" src="child.js"></script>`), name)
			site := strings.Index(html, `pp-site.css"`)
			require.GreaterOrEqual(t, site, 0, "%s: the site stylesheet loads", name)
			assert.Equal(t, 1, strings.Count(html, `pp-site.css"`), name)
			assert.Less(t, strings.Index(html, `href="child.css"`), site, "%s: the site stylesheet comes after the theme's", name)
		}
	}
}
