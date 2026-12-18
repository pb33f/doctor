// Copyright 2024-2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io
// SPDX-License-Identifier: Apache-2.0

package theme

import (
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/pb33f/go-yaml"
)

// Scheme is the colour scheme a palette belongs to. Web Awesome, the
// browser's own controls and the reader's system setting all speak in
// schemes, so every palette names one.
type Scheme string

const (
	SchemeLight Scheme = "light"
	SchemeDark  Scheme = "dark"
)

// Palette is one colour palette of a theme. Pages carry the active one as
// data-pp-palette on <html>, and its scheme as data-pp-scheme.
//
// In theme.yaml a palette is a mapping, or just a name: "light" and "dark"
// need nothing more.
//
//	palettes:
//	  - dark
//	  - light
//	  - name: tektronix
//	    scheme: dark
//	    label: Tektronix 4010 Mode
//	    icon: display
type Palette struct {
	// Name is what the page carries in data-pp-palette: lower-case letters,
	// digits and dashes.
	Name string `yaml:"name"`
	// Scheme is light or dark.
	Scheme Scheme `yaml:"scheme"`
	// Label names the palette on its switch. Default: the name.
	Label string `yaml:"label"`
	// Icon is the icon on the palette's own switch, for a palette that is
	// not the first of its scheme.
	Icon string `yaml:"icon"`
}

// Title is the palette's label, or its name.
func (p Palette) Title() string {
	if p.Label != "" {
		return p.Label
	}
	return p.Name
}

var paletteFields = map[string]bool{"name": true, "scheme": true, "label": true, "icon": true}

// UnmarshalYAML reads a palette written as a name or as a mapping.
func (p *Palette) UnmarshalYAML(node *yaml.Node) error {
	if node.Kind == yaml.ScalarNode {
		name := strings.TrimSpace(node.Value)
		switch Scheme(name) {
		case SchemeLight, SchemeDark:
			*p = Palette{Name: name, Scheme: Scheme(name)}
			return nil
		}
		return fmt.Errorf("palette %q needs a scheme: write it as {name: %s, scheme: light or dark}", name, name)
	}
	if node.Kind != yaml.MappingNode {
		return errors.New("a palette is a name or a mapping")
	}
	for i := 0; i+1 < len(node.Content); i += 2 {
		if key := node.Content[i].Value; !paletteFields[key] {
			return fmt.Errorf("palette field %q is not one of name, scheme, label, icon", key)
		}
	}
	type plain Palette
	var decoded plain
	if err := node.Decode(&decoded); err != nil {
		return err
	}
	*p = Palette(decoded)
	return nil
}

var paletteName = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

// checkPalettes reports a palette list a page could not use.
func checkPalettes(config Config) error {
	seen := map[string]bool{}
	for _, palette := range config.Palettes {
		if !paletteName.MatchString(palette.Name) {
			return fmt.Errorf("palette name %q must be lower-case letters, digits and dashes", palette.Name)
		}
		if seen[palette.Name] {
			return fmt.Errorf("palette %q is listed twice", palette.Name)
		}
		seen[palette.Name] = true
		if palette.Scheme != SchemeLight && palette.Scheme != SchemeDark {
			return fmt.Errorf("palette %q: scheme must be light or dark", palette.Name)
		}
	}
	if config.DefaultPalette != "" && !seen[config.DefaultPalette] {
		return fmt.Errorf("defaultPalette %q is not one of the theme's palettes", config.DefaultPalette)
	}
	return nil
}

// PaletteSpec is the palettes as pp-palette.js reads them: name:scheme
// pairs, separated by spaces, in theme order.
func (t ThemeView) PaletteSpec() string {
	pairs := make([]string, len(t.Palettes))
	for i, palette := range t.Palettes {
		pairs[i] = palette.Name + ":" + string(palette.Scheme)
	}
	return strings.Join(pairs, " ")
}

// SchemeSwitch is the light and dark palettes a light/dark switch moves
// between: the first palette of each scheme. It is nil when the theme does
// not have both.
func (t ThemeView) SchemeSwitch() *SchemeSwitchView {
	var view SchemeSwitchView
	for _, palette := range t.Palettes {
		switch {
		case palette.Scheme == SchemeLight && view.Light.Name == "":
			view.Light = palette
		case palette.Scheme == SchemeDark && view.Dark.Name == "":
			view.Dark = palette
		}
	}
	if view.Light.Name == "" || view.Dark.Name == "" {
		return nil
	}
	return &view
}

// SchemeSwitchView is the two palettes of a light/dark switch.
type SchemeSwitchView struct {
	Light Palette
	Dark  Palette
}

// ExtraPalettes are the palettes beyond the first of each scheme. Each gets
// its own switch, which turns it on and back off.
func (t ThemeView) ExtraPalettes() []Palette {
	first := map[Scheme]bool{}
	var extra []Palette
	for _, palette := range t.Palettes {
		if !first[palette.Scheme] {
			first[palette.Scheme] = true
			continue
		}
		extra = append(extra, palette)
	}
	return extra
}
