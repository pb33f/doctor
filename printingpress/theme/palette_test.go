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

func loadPaletteTheme(t *testing.T, manifest string) (*theme.Stack, error) {
	t.Helper()
	root := t.TempDir()
	writeFile(t, root, "custom/theme.yaml", "name: custom\nextends: simple\n"+manifest)
	return render.LoadTheme(filepath.Join(root, "custom"), "")
}

func TestPalettes_NamesAndMappings(t *testing.T) {
	stack, err := loadPaletteTheme(t, "defaultPalette: paper\npalettes:\n  - name: paper\n    scheme: light\n    label: Paper\n  - dark\n  - name: night\n    scheme: dark\n    icon: moon-stars\n")
	require.NoError(t, err)
	assert.Equal(t, []theme.Palette{
		{Name: "paper", Scheme: theme.SchemeLight, Label: "Paper"},
		{Name: "dark", Scheme: theme.SchemeDark},
		{Name: "night", Scheme: theme.SchemeDark, Icon: "moon-stars"},
	}, stack.Palettes())
	assert.Equal(t, "paper", stack.DefaultPalette())
}

func TestPalettes_AThemeWithNoneUsesItsParents(t *testing.T) {
	stack, err := loadPaletteTheme(t, "")
	require.NoError(t, err)
	assert.Equal(t, []theme.Palette{{Name: "light", Scheme: theme.SchemeLight}, {Name: "dark", Scheme: theme.SchemeDark}}, stack.Palettes())
	assert.Empty(t, stack.DefaultPalette(), "simple follows the system")
}

func TestPalettes_Errors(t *testing.T) {
	for name, manifest := range map[string]string{
		"a bare name other than light or dark":  "palettes: [paper]\n",
		"no scheme":                             "palettes:\n  - name: paper\n",
		"a scheme that is not light or dark":    "palettes:\n  - name: paper\n    scheme: sepia\n",
		"an unknown field":                      "palettes:\n  - name: paper\n    scheme: light\n    colour: red\n",
		"a name that is not an attribute value": "palettes:\n  - name: Paper Mode\n    scheme: light\n",
		"a name listed twice":                   "palettes: [dark, dark]\n",
		"a default that is not a palette":       "palettes: [light, dark]\ndefaultPalette: paper\n",
	} {
		_, err := loadPaletteTheme(t, manifest)
		assert.Error(t, err, name)
	}
}

func TestPalettes_SwitchViews(t *testing.T) {
	view := theme.ThemeView{Palettes: []theme.Palette{
		{Name: "dark", Scheme: theme.SchemeDark},
		{Name: "light", Scheme: theme.SchemeLight},
		{Name: "tektronix", Scheme: theme.SchemeDark},
	}}
	assert.Equal(t, "dark:dark light:light tektronix:dark", view.PaletteSpec())
	require.NotNil(t, view.SchemeSwitch())
	assert.Equal(t, "light", view.SchemeSwitch().Light.Name)
	assert.Equal(t, "dark", view.SchemeSwitch().Dark.Name)
	assert.Equal(t, []theme.Palette{view.Palettes[2]}, view.ExtraPalettes())

	assert.Nil(t, theme.ThemeView{Palettes: []theme.Palette{{Name: "dark", Scheme: theme.SchemeDark}}}.SchemeSwitch(),
		"a theme with one scheme has no light/dark switch")
}

// Every built-in theme loads the palette script once, after every
// stylesheet, so the page's first paint has the reader's palette.
func TestPalettes_ScriptInEveryThemeAndShape(t *testing.T) {
	want := map[string]string{
		"pb33f":     `data-pp-palettes="dark:dark light:light tektronix:dark" data-pp-default="dark"`,
		"simple":    `data-pp-palettes="light:light dark:dark"></script>`,
		"corporate": `data-pp-palettes="light:light dark:dark"></script>`,
	}
	for _, name := range theme.BuiltinNames() {
		stack, err := render.LoadTheme(name, "")
		require.NoError(t, err)
		for _, shape := range []theme.Shape{theme.ShapeAPI, theme.ShapeSiteNav, theme.ShapeSite} {
			view := siteView()
			view.Shape = shape
			html, err := stack.RenderString(view)
			require.NoError(t, err)
			label := name + ", " + string(shape)
			assert.Equal(t, 1, strings.Count(html, `pp-palette.js"`), label)
			assert.Contains(t, html, want[name], label)
			assert.Less(t, strings.LastIndex(html, `rel="stylesheet"`), strings.Index(html, `pp-palette.js"`), "%s: the palette script comes after every stylesheet", label)
			assert.NotContains(t, html, `setAttribute('theme'`, "%s: no theme sets its palette another way", label)
		}
	}
}

func TestPalettes_Pb33fSwitchComesFromItsPalettes(t *testing.T) {
	stack, err := render.LoadTheme("pb33f", "")
	require.NoError(t, err)
	view := siteView()
	view.Shape = theme.ShapeSiteNav
	html, err := stack.RenderString(view)
	require.NoError(t, err)
	assert.Contains(t, html, `data-pp-label-dark="Switch to Roger Mode (light)" data-pp-label-light="Switch to PB33F Mode (dark)"`)
	assert.Contains(t, html, `class="theme-icon-button theme-palette-toggle theme-tektronix-toggle" data-pp-palette-toggle="tektronix"`)
	assert.Contains(t, html, `data-pp-label-off="Enable Tektronix 4010 Mode"`)
	assert.Contains(t, html, `<wa-icon name="display" aria-hidden="true">`)
}
