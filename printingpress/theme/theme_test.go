// Copyright 2024-2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io
// SPDX-License-Identifier: Apache-2.0

package theme_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pb33f/doctor/printingpress/render"
	"github.com/pb33f/doctor/printingpress/theme"
	"github.com/pb33f/testify/assert"
	"github.com/pb33f/testify/require"
)

func writeFile(t *testing.T, root, rel, content string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(rel))
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte(content), 0o644))
}

func siteView() *theme.PageView {
	return &theme.PageView{
		Shape:   theme.ShapeSite,
		Page:    theme.PageInfo{Title: "Page", HomeHref: "index.html"},
		Site:    theme.SiteInfo{Title: "Site"},
		Footer:  theme.FooterView{Enabled: true},
		Content: "<p>BODY</p>",
	}
}

func TestThemeNameIsOneDirectory(t *testing.T) {
	for _, name := range []string{".", "..", "../other", "nested/theme", "nested\\theme", "C:theme", "/root", " .. ", "bad\x00name"} {
		root := t.TempDir()
		writeFile(t, root, "theme.yaml", fmt.Sprintf("name: %q\nextends: simple\n", name))
		_, err := render.LoadTheme(root, "")
		require.ErrorContains(t, err, "single directory name", name)
	}
}

func TestBuiltinThemesLoadAndRender(t *testing.T) {
	assert.Equal(t, []string{"corporate", "pb33f", "simple"}, theme.BuiltinNames())
	for _, name := range theme.BuiltinNames() {
		stack, err := render.LoadTheme(name, "")
		require.NoError(t, err, name)
		assert.Equal(t, name, stack.Name())
		html, err := stack.RenderString(siteView())
		require.NoError(t, err, name)
		assert.Contains(t, html, "<p>BODY</p>", name)
	}
	stack, err := render.LoadTheme("", "")
	require.NoError(t, err)
	assert.Equal(t, theme.DefaultName, stack.Name(), "empty selects the default theme")
	assert.Equal(t, []string{"dark", "light", "tektronix"}, paletteNames(stack))
}

func TestPb33fThemeHoldsThePb33fLook(t *testing.T) {
	pb33f, err := render.LoadTheme("pb33f", "")
	require.NoError(t, err)
	html, err := pb33f.RenderString(siteView())
	require.NoError(t, err)
	assert.Contains(t, html, "pb33f-theme")
	assert.Contains(t, html, `class="pb33f-header"`)
	assert.Contains(t, html, `<span class="caret">$</span>`)
	assert.Contains(t, html, `class="pb33f-footer`)

	simple, err := render.LoadTheme("simple", "")
	require.NoError(t, err)
	html, err = simple.RenderString(siteView())
	require.NoError(t, err)
	for _, value := range []string{"pb33f", "tektronix", "Berkeley", "pp-layout-fallback-caret"} {
		assert.NotContains(t, html, value)
	}
}

func TestUnknownThemeNamesTheBuiltins(t *testing.T) {
	_, err := render.LoadTheme("nope", "")
	assert.ErrorContains(t, err, "pb33f, simple")
}

func TestFolderThemeAndAssets(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "theme.yaml", "name: custom\npalettes: [light]\n")
	writeFile(t, root, "layouts/layout.html", "<main>{{.Content}}</main>")
	writeFile(t, root, "assets/custom.css", "body{}")

	stack, err := render.LoadTheme(root, "")
	require.NoError(t, err)
	assert.Equal(t, "custom", stack.Name())
	html, err := stack.RenderString(siteView())
	require.NoError(t, err)
	assert.Equal(t, "<main><p>BODY</p></main>", html)

	out := t.TempDir()
	written, err := stack.CopyAssets(out)
	require.NoError(t, err)
	require.Len(t, ownAssets(written), 1)
	assert.FileExists(t, filepath.Join(out, "static", "themes", "custom", "custom.css"))
	assert.FileExists(t, filepath.Join(out, "static", "themes", "custom", "icons", "home.svg"), "every theme gets the base icons")
}

// ownAssets leaves out the base icons every theme is given, so a test counts
// only the files of the themes it wrote.
func ownAssets(written []string) []string {
	var own []string
	for _, file := range written {
		if filepath.Base(filepath.Dir(file)) != "icons" {
			own = append(own, file)
		}
	}
	return own
}

func TestSiteLayoutsOverrideThemePartials(t *testing.T) {
	site := t.TempDir()
	writeFile(t, site, "partials/footer.html", `<footer class="site-own">MINE</footer>`)

	stack, err := render.LoadTheme("pb33f", site)
	require.NoError(t, err)
	html, err := stack.RenderString(siteView())
	require.NoError(t, err)
	assert.Contains(t, html, "MINE", "the site's partial wins")
	assert.NotContains(t, html, `class="pb33f-footer`)
	assert.Contains(t, html, `class="pb33f-header"`, "everything else still comes from the theme")
}

func TestThemeErrorsNameTheProblem(t *testing.T) {
	noConfig := t.TempDir()
	writeFile(t, noConfig, "layouts/layout.html", "x")
	_, err := render.LoadTheme(noConfig, "")
	assert.ErrorContains(t, err, "theme.yaml")

	broken := t.TempDir()
	writeFile(t, broken, "theme.yaml", "name: broken\n")
	writeFile(t, broken, "layouts/layout.html", "{{if}}")
	_, err = render.LoadTheme(broken, "")
	assert.ErrorContains(t, err, "layout.html")

	execution := t.TempDir()
	writeFile(t, execution, "theme.yaml", "name: execution\n")
	writeFile(t, execution, "layouts/layout.html", strings.Repeat("<p>text</p>\n", 9)+"{{.Missing}}")
	stack, err := render.LoadTheme(execution, "")
	require.NoError(t, err)
	_, err = stack.RenderString(siteView())
	assert.ErrorContains(t, err, "layout.html:10", "an execution error names the file and line")
}

func paletteNames(stack *theme.Stack) []string {
	var names []string
	for _, palette := range stack.Palettes() {
		names = append(names, palette.Name)
	}
	return names
}

func TestTemplateSourceSurvivesParsing(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "theme.yaml", "name: exact\n")
	const src = "<body class=\"site\n  {{if .}}embedded{{end}}\n  wide\">\n<input type=\"checkbox\"\n{{if .}}checked{{end}}><p>ȺȺ İ Read the\n  <a>guide</a>\n  for\n  {{.Page.Title}}\n  today.</p>\n<script>x()</script></body>"
	const want = "<body class=\"site\n  embedded\n  wide\">\n<input type=\"checkbox\"\nchecked><p>ȺȺ İ Read the\n  <a>guide</a>\n  for\n  Page\n  today.</p>\n<script>x()</script></body>"
	writeFile(t, root, "layouts/layout.html", src)
	writeFile(t, root, "shortcodes/prose.html", src)
	stack, err := render.LoadTheme(root, "")
	require.NoError(t, err)
	got, err := stack.RenderString(siteView())
	require.NoError(t, err)
	assert.Equal(t, want, got)
	html, found, err := stack.ShortcodeHTML("prose", siteView())
	require.NoError(t, err)
	require.True(t, found)
	assert.Equal(t, want, string(html))
	writeFile(t, root, "layouts/layout.html", "<p>\xa9 Soci\xe9t\xe9</p>\n<script>x()</script>")
	_, err = render.LoadTheme(root, "")
	require.NoError(t, err)
}

func TestSiteOverridesReachEveryPageShell(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "layouts/partials/head-extra.html", "<meta name=\"extra\">")
	writeFile(t, root, "layouts/partials/html-attrs.html", " data-shell=\"extra\"")
	for _, name := range theme.BuiltinNames() {
		stack, err := render.LoadTheme(name, filepath.Join(root, "layouts"))
		require.NoError(t, err)
		for _, shape := range []theme.Shape{theme.ShapeAPI, theme.ShapeSite, theme.ShapeSiteNav} {
			view := siteView()
			view.Shape = shape
			html, err := stack.RenderString(view)
			require.NoError(t, err)
			assert.Contains(t, html, "<meta name=\"extra\">", "%s %s", name, shape)
			assert.Contains(t, html, " data-shell=\"extra\"", "%s %s", name, shape)
		}
	}
}

func TestFolderThemeInputs(t *testing.T) {
	root := t.TempDir()
	for _, tt := range []struct{ config, message string }{
		{"name: 'a#b?c'", "single directory name"},
		{"name: mine\nassets: dist", "dist"},
		{"name: mine\ncss: [missing.css]", "missing.css"},
		{"name: mine\njs: [missing.js]", "missing.js"},
	} {
		writeFile(t, root, "theme.yaml", tt.config+"\n")
		_, err := render.LoadTheme(root, "")
		assert.ErrorContains(t, err, tt.message)
	}
	writeFile(t, root, "theme.yaml", "name: simple\nextends: simple\n")
	stack, err := render.LoadTheme(root, "")
	require.NoError(t, err)
	assert.Equal(t, []string{"simple"}, stack.Parents())
}

func TestThemeAndSiteFilesStayWithinRoot(t *testing.T) {
	other := t.TempDir()
	writeFile(t, other, "outside.txt", "outside")
	for _, rel := range []string{"assets/file.txt", "layouts/partials/footer.html", "shortcodes/intro.html"} {
		t.Run(rel, func(t *testing.T) {
			root := t.TempDir()
			writeFile(t, root, "theme.yaml", "name: mine\n")
			file := filepath.Join(root, rel)
			require.NoError(t, os.MkdirAll(filepath.Dir(file), 0o755))
			if err := os.Symlink(filepath.Join(other, "outside.txt"), file); err != nil {
				t.Skip(err)
			}
			stack, err := render.LoadTheme(root, "")
			if strings.HasPrefix(rel, "assets/") {
				require.NoError(t, err)
				_, err = stack.CopyAssets(t.TempDir())
			} else {
				require.Error(t, err)
				_, err = render.LoadTheme("simple", filepath.Join(root, "layouts"))
			}
			require.Error(t, err)
			assert.ErrorContains(t, err, filepath.Base(file))
		})
	}
}

func TestAssetNamesMatchEmittedLinks(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "theme.yaml", "name: studio\nassets: '  '\n")
	_, err := render.LoadTheme(root, "")
	require.NoError(t, err)
	writeFile(t, root, "theme.yaml", "name: studio\ncss: ['./site.css', ' /site.css ']\njs: [' ./app.js ']\n")
	writeFile(t, root, "assets/site.css", "body {}")
	writeFile(t, root, "assets/app.js", "export {}")
	stack, err := render.LoadTheme(root, "")
	require.NoError(t, err)
	assert.Equal(t, []string{"site.css"}, stack.Stylesheets())
	assert.Equal(t, []string{"app.js"}, stack.Scripts())
}

func TestThemeAssetDirectoryLinks(t *testing.T) {
	root, out := t.TempDir(), t.TempDir()
	writeFile(t, root, "theme.yaml", "name: studio\n")
	writeFile(t, root, "assets/marks/star.svg", "<svg/>")
	if err := os.Symlink("marks", filepath.Join(root, "assets", "images")); err != nil {
		t.Skip(err)
	}
	stack, err := render.LoadTheme(root, "")
	require.NoError(t, err)
	_, err = stack.CopyAssets(out)
	require.NoError(t, err)
	assert.FileExists(t, filepath.Join(out, "static", "themes", "studio", "images", "star.svg"))
	require.NoError(t, os.Symlink("..", filepath.Join(root, "assets", "marks", "again")))
	_, err = stack.CopyAssets(out)
	assert.ErrorContains(t, err, "cycle")
}

func TestExternalLayoutFilesStayInTheirSelectedFolder(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "shared.html", "Shared content")
	dir := filepath.Join(root, "layouts")
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "partials"), 0o755))
	if err := os.Symlink(filepath.Join(root, "shared.html"), filepath.Join(dir, "partials", "footer.html")); err != nil {
		t.Skip(err)
	}
	_, err := render.LoadTheme("simple", dir)
	assert.ErrorContains(t, err, "footer.html")
}

func TestCorporateDeepNavigation(t *testing.T) {
	stack, err := render.LoadTheme("corporate", "")
	require.NoError(t, err)
	view := siteView()
	node := &theme.NavItemView{Title: "Deep link", Href: "https://example.org/guide", External: true}
	for _, name := range []string{"Three", "Two", "One"} {
		node = &theme.NavItemView{Title: name, Children: []*theme.NavItemView{node}}
	}
	section := &theme.NavSectionView{Items: []*theme.NavItemView{node}}
	view.Site.Nav = &theme.NavView{Tabs: []*theme.NavTabView{{Title: "Guides", Active: true, Sections: []*theme.NavSectionView{section}}}}
	for _, heading := range []string{"Guides", "Setup"} {
		section.Title = heading
		html, err := stack.RenderString(view)
		require.NoError(t, err)
		assert.Contains(t, html, `href="https://example.org/guide" rel="noopener"`)
	}
}
