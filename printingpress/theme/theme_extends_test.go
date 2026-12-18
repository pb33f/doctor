// Copyright 2024-2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io
// SPDX-License-Identifier: Apache-2.0

package theme_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pb33f/doctor/printingpress/render"
	"github.com/pb33f/testify/assert"
	"github.com/pb33f/testify/require"
)

// writeParentAndChild writes two theme folders: child extends parent.
func writeParentAndChild(t *testing.T) (root string) {
	root = t.TempDir()
	writeFile(t, root, "parent/theme.yaml", "name: parent\npalettes: [{name: day, scheme: light}, {name: night, scheme: dark}]\ncss: [parent.css]\njs: [parent.js]\n")
	writeFile(t, root, "parent/layouts/layout.html", `<html><head>{{template "partials/theme-assets.html" .}}</head><body>{{template "partials/header.html" .}}{{template "partials/footer.html" .}}{{.Content}}</body></html>`)
	writeFile(t, root, "parent/layouts/partials/header.html", `<header>PARENT HEADER</header>`)
	writeFile(t, root, "parent/layouts/partials/footer.html", `<footer>PARENT FOOTER</footer>`)
	writeFile(t, root, "parent/shortcodes/badge.html", `<b>parent badge</b>`)
	writeFile(t, root, "parent/assets/parent.css", "parent")
	writeFile(t, root, "parent/assets/parent.js", "")
	writeFile(t, root, "parent/assets/shared.txt", "parent")
	writeFile(t, root, "child/theme.yaml", "name: child\nextends: ../parent\ncss: [child.css, parent.css]\nassets: build\n")
	writeFile(t, root, "child/layouts/partials/header.html", `<header>CHILD HEADER</header>`)
	writeFile(t, root, "child/build/child.css", "child")
	writeFile(t, root, "child/build/shared.txt", "child")
	return root
}

func TestExtends_ChildReplacesOnlyItsOwnFiles(t *testing.T) {
	root := writeParentAndChild(t)
	stack, err := render.LoadTheme(filepath.Join(root, "child"), "")
	require.NoError(t, err)
	assert.Equal(t, "child", stack.Name())
	assert.Equal(t, []string{"parent"}, stack.Parents())
	assert.Equal(t, []string{"day", "night"}, paletteNames(stack), "a theme with no palettes uses its parent's")

	html, err := stack.RenderString(siteView())
	require.NoError(t, err)
	assert.Contains(t, html, "CHILD HEADER")
	assert.NotContains(t, html, "PARENT HEADER")
	assert.Contains(t, html, "PARENT FOOTER", "the parent's layout and partials fill what the child leaves out")

	parentCSS := strings.Index(html, `href="parent.css"`)
	childCSS := strings.Index(html, `href="child.css"`)
	require.GreaterOrEqual(t, parentCSS, 0)
	require.GreaterOrEqual(t, childCSS, 0)
	assert.Less(t, parentCSS, childCSS, "the parent's CSS loads first")
	assert.Equal(t, 1, strings.Count(html, `href="parent.css"`), "a file both themes list loads once")
	assert.Contains(t, html, `<script type="module" src="parent.js"></script>`)

	assert.True(t, stack.HasShortcode("badge"), "the parent's shortcodes are the child's")
	out, ok, err := stack.ShortcodeHTML("badge", nil)
	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, "<b>parent badge</b>", string(out))
}

func TestExtends_AssetsCopyParentFirst(t *testing.T) {
	root := writeParentAndChild(t)
	stack, err := render.LoadTheme(filepath.Join(root, "child"), "")
	require.NoError(t, err)
	out := t.TempDir()
	written, err := stack.CopyAssets(out)
	require.NoError(t, err)
	assert.Len(t, ownAssets(written), 4, "parent.css, parent.js, shared.txt, child.css")
	dir := filepath.Join(out, filepath.FromSlash(stack.AssetDir()))
	shared, err := os.ReadFile(filepath.Join(dir, "shared.txt"))
	require.NoError(t, err)
	assert.Equal(t, "child", string(shared), "the child's file replaces the parent's")
	_, err = os.Stat(filepath.Join(dir, "parent.css"))
	assert.NoError(t, err)
}

func TestExtends_BuiltinParent(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "mine/theme.yaml", "name: mine\nextends: simple\n")
	writeFile(t, root, "mine/layouts/partials/simple-footer.html", `<footer>MINE</footer>`)
	stack, err := render.LoadTheme(filepath.Join(root, "mine"), "")
	require.NoError(t, err)
	assert.Equal(t, []string{"simple"}, stack.Parents())
	html, err := stack.RenderString(siteView())
	require.NoError(t, err)
	assert.Contains(t, html, "<p>BODY</p>")
	assert.Contains(t, html, "<footer>MINE</footer>")
	assert.Contains(t, html, "simple.css", "the built-in parent still draws its head")
}

func TestExtends_CycleNamesTheThemes(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "one/theme.yaml", "name: one\nextends: ../two\n")
	writeFile(t, root, "two/theme.yaml", "name: two\nextends: ../one\n")
	_, err := render.LoadTheme(filepath.Join(root, "one"), "")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "one extends two extends one")
}

func TestExtends_MissingParent(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "lost/theme.yaml", "name: lost\nextends: nowhere\n")
	_, err := render.LoadTheme(filepath.Join(root, "lost"), "")
	require.Error(t, err)
	assert.Contains(t, err.Error(), `theme "lost" extends "nowhere"`)
}
