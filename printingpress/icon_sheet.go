// Copyright 2024-2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io
// SPDX-License-Identifier: Apache-2.0

package printingpress

import (
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/pb33f/doctor/printingpress/internal/pppaths"
	"github.com/pb33f/doctor/printingpress/internal/sitefs"
	"github.com/pb33f/doctor/printingpress/theme"
)

const (
	// siteAssetsDir is a site's own assets folder, beside its docs folder.
	siteAssetsDir = "assets"
	// siteIconsOutputDir is where a site's own icons are written, under static.
	siteIconsOutputDir = "site-icons"
)

// iconSheetBase draws an icon as a shape in the colour of the text around it.
// An icon with no file draws nothing and keeps its space. The address sits in
// a custom property set in this same sheet, so it is read from this file.
//
// The rules sit in the engine's lowest cascade layer. A theme that keeps its
// page styles in a layer (pb33f) and a theme that uses none (simple) can then
// both size and colour an icon: an unlayered sheet would beat every layered
// rule, whatever its selector.
const iconSheetBase = `/* Written by Printing Press: one rule for each icon file of the site and the theme. */
@layer pp-base {
.pp-icon {
  --pp-icon: linear-gradient(transparent, transparent);
  display: inline-block;
  flex: none;
  width: 1em;
  height: 1em;
  vertical-align: -0.125em;
  background-color: currentColor;
  -webkit-mask: var(--pp-icon) center / contain no-repeat;
  mask: var(--pp-icon) center / contain no-repeat;
}
`

// siteIconsDir is the site's own icons folder: assets/icons under its root.
// Empty when the build has no site root.
func siteIconsDir(siteRoot string) string {
	if siteRoot = strings.TrimSpace(siteRoot); siteRoot == "" {
		return ""
	}
	return filepath.Join(siteRoot, siteAssetsDir, theme.IconsDir)
}

// iconSource is one icon and its address from the icon sheet.
type iconSource struct {
	icon theme.Icon
	href string
}

// writeIconSheet copies the site's own icons into the output and writes the
// stylesheet that draws each icon by name: the theme's icons, then the
// site's, so a site's icon replaces a theme's icon of the same name. It
// returns the files written.
func (o outputFiles) writeIconSheet(outputDir string, stack *theme.Stack, siteIcons string) ([]string, error) {
	byName := map[string]iconSource{}
	if stack != nil {
		icons, err := stack.Icons()
		if err != nil {
			return nil, fmt.Errorf("listing theme icons: %w", err)
		}
		themeDir := strings.TrimPrefix(stack.AssetDir(), pppaths.DirStatic+"/")
		for _, icon := range icons {
			byName[icon.Key()] = iconSource{icon: icon, href: path.Join(themeDir, theme.IconsDir, icon.File)}
		}
	}
	written, err := o.copySiteIcons(outputDir, siteIcons, byName)
	if err != nil {
		return nil, err
	}
	sources := make([]iconSource, 0, len(byName))
	for _, source := range byName {
		sources = append(sources, source)
	}
	// By name, and the dark file last, so a dark rule follows the rule it replaces.
	sort.Slice(sources, func(i, j int) bool {
		a, b := sources[i].icon, sources[j].icon
		if a.Name != b.Name {
			return a.Name < b.Name
		}
		if a.Mode == theme.IconModeAny || b.Mode == theme.IconModeAny {
			return a.Mode < b.Mode
		}
		return a.Mode == theme.IconModeLight && b.Mode == theme.IconModeDark
	})
	var sheet strings.Builder
	sheet.WriteString(iconSheetBase)
	for i, source := range sources {
		selector := ".pp-icon[data-icon=" + cssString(source.icon.Name) + "]"
		href := (&url.URL{Path: source.href}).EscapedPath()
		if source.icon.Mode == theme.IconModeDark {
			// pp-palette.js puts the active palette's scheme on the root, in
			// every theme, so every dark palette takes the dark file.
			selector = `:root[data-pp-scheme="dark"] ` + selector
		}
		if source.icon.Color {
			// An icon that keeps its own colours is a picture, not a shape.
			fmt.Fprintf(&sheet, "%s { background: url(\"%s\") center / contain no-repeat; -webkit-mask: none; mask: none; }\n", selector, href)
			continue
		}
		fmt.Fprintf(&sheet, `%s { --pp-icon: url("%s");`, selector, href)
		// A coloured variant disabled the base mask and painted a background.
		if i > 0 && sources[i-1].icon.Name == source.icon.Name && sources[i-1].icon.Color {
			sheet.WriteString(" background: currentColor; -webkit-mask: var(--pp-icon) center / contain no-repeat; mask: var(--pp-icon) center / contain no-repeat;")
		}
		sheet.WriteString(" }\n")
	}
	sheet.WriteString("}\n")
	// Outside the layer, and marked important: a frame with no icon never draws.
	sheet.WriteString(unknownIconRule(sources))
	out := filepath.Join(outputDir, pppaths.DirStatic, pppaths.FilePrintingPressIconsCSS)
	if err := o.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return nil, err
	}
	if err := o.WriteFile(out, []byte(sheet.String()), 0o644); err != nil {
		return nil, err
	}
	return append(written, out), nil
}

// CSS strings use a hexadecimal escape followed by a space for control characters.
func cssString(name string) string {
	var s strings.Builder
	s.WriteByte('"')
	for _, r := range name {
		switch {
		case r == '"' || r == '\\':
			s.WriteByte('\\')
			s.WriteRune(r)
		case r < 0x20 || r == 0x7f:
			fmt.Fprintf(&s, `\%x `, r)
		default:
			s.WriteRune(r)
		}
	}
	s.WriteByte('"')
	return s.String()
}

// iconFrameSelector names the frames a theme draws round an icon: a card's
// icon tile and a section page's tile.
const iconFrameSelector = ":is(.pp-card-icon, .pp-page-tile)"

// unknownIconRule hides the frame round an icon that has no file. A page
// written for one theme can name an icon another theme does not have; that
// icon draws nothing, so its frame would be an empty box.
func unknownIconRule(sources []iconSource) string {
	seen := map[string]bool{}
	var known []string
	for _, source := range sources {
		if !seen[source.icon.Name] {
			seen[source.icon.Name] = true
			known = append(known, "[data-icon="+cssString(source.icon.Name)+"]")
		}
	}
	if len(known) == 0 {
		return iconFrameSelector + " { display: none !important; }\n"
	}
	return fmt.Sprintf("%s:not(:has(.pp-icon:is(%s))) { display: none !important; }\n", iconFrameSelector, strings.Join(known, ", "))
}

// copySiteIcons writes the site's own icon files under static and records
// each one in byName, over a theme icon of the same name.
func (o outputFiles) copySiteIcons(outputDir, siteIcons string, byName map[string]iconSource) ([]string, error) {
	if siteIcons == "" {
		return nil, nil
	}
	icons, err := sitefs.Assets(siteIcons)
	if err != nil {
		return nil, err
	}
	entries, err := fs.ReadDir(icons, ".")
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("reading site icons: %w", err)
	}
	target := filepath.Join(outputDir, pppaths.DirStatic, siteIconsOutputDir)
	var written []string
	overridden := make(map[string]bool)
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		icon, ok := theme.IconFromFile(entry.Name())
		if !ok {
			continue
		}
		data, err := fs.ReadFile(icons, entry.Name())
		if err != nil {
			return nil, fmt.Errorf("reading site icon %s: %w", entry.Name(), err)
		}
		if err := o.MkdirAll(target, 0o755); err != nil {
			return nil, err
		}
		out := filepath.Join(target, entry.Name())
		if err := o.WriteFile(out, data, 0o644); err != nil {
			return nil, err
		}
		written = append(written, out)
		if !overridden[icon.Name] {
			theme.ClearIcon(byName, icon.Name)
			overridden[icon.Name] = true
		}
		byName[icon.Key()] = iconSource{icon: icon, href: path.Join(siteIconsOutputDir, icon.File)}
	}
	return written, nil
}
