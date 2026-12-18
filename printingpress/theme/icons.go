// Copyright 2024-2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io
// SPDX-License-Identifier: Apache-2.0

package theme

import (
	"errors"
	"io/fs"
	"path"
	"sort"
	"strings"
)

// IconsDir is the folder of a theme's assets, and of a site's assets, that
// holds its icons: one SVG file per icon, named for the icon.
const IconsDir = "icons"

// colorIconSuffix marks an icon that keeps its own colours (name.color.svg).
// Every other icon is a shape that takes the colour of the text around it.
const colorIconSuffix = ".color"

// IconMode says which palette an icon file is for.
type IconMode string

const (
	// IconModeAny is an icon for both palettes.
	IconModeAny IconMode = ""
	// IconModeLight and IconModeDark are a pair: name.light.svg is drawn on
	// the light palette and name.dark.svg on the dark one.
	IconModeLight IconMode = "light"
	IconModeDark  IconMode = "dark"
)

// Icon is one icon file a page can draw by name.
type Icon struct {
	// Name is what a page writes: the file name without its suffixes.
	Name string
	// File is the file name inside the icons folder.
	File string
	// Color reports an icon that keeps its own colours.
	Color bool
	// Mode is the palette the file is for.
	Mode IconMode
}

// Key is the icon's name and palette: two files with one key are the same
// icon, and the later one replaces the earlier.
func (i Icon) Key() string { return i.Name + "\x00" + string(i.Mode) }

// IconFromFile names the icon an icons-folder file holds: name.svg,
// name.color.svg, and either with .light or .dark before it
// (name.dark.svg, name.light.color.svg). ok is false for a file that is not
// an SVG.
func IconFromFile(file string) (icon Icon, ok bool) {
	if !strings.EqualFold(path.Ext(file), ".svg") {
		return Icon{}, false
	}
	name := strings.TrimSuffix(file, path.Ext(file))
	color := strings.HasSuffix(name, colorIconSuffix)
	name = strings.TrimSuffix(name, colorIconSuffix)
	mode := IconModeAny
	for _, candidate := range []IconMode{IconModeLight, IconModeDark} {
		if strings.HasSuffix(name, "."+string(candidate)) {
			mode = candidate
			name = strings.TrimSuffix(name, "."+string(candidate))
			break
		}
	}
	if name == "" {
		return Icon{}, false
	}
	return Icon{Name: name, File: file, Color: color, Mode: mode}, true
}

// ClearIcon removes the inherited variants when a new layer defines name.
func ClearIcon[T any](icons map[string]T, name string) {
	for _, mode := range []IconMode{IconModeAny, IconModeLight, IconModeDark} {
		delete(icons, Icon{Name: name, Mode: mode}.Key())
	}
}

// Icons lists the icons of the theme and its parents, by name. A theme's
// icon replaces every variant of its parent's icon of the same name.
func (s *Stack) Icons() ([]Icon, error) {
	byName := map[string]Icon{}
	for _, assets := range s.assets {
		entries, err := fs.ReadDir(assets, IconsDir)
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			return nil, err
		}
		overridden := make(map[string]bool)
		for _, entry := range entries {
			if entry.IsDir() {
				continue
			}
			if icon, ok := IconFromFile(entry.Name()); ok {
				if !overridden[icon.Name] {
					ClearIcon(byName, icon.Name)
					overridden[icon.Name] = true
				}
				byName[icon.Key()] = icon
			}
		}
	}
	icons := make([]Icon, 0, len(byName))
	for _, icon := range byName {
		icons = append(icons, icon)
	}
	sort.Slice(icons, func(i, j int) bool { return icons[i].Key() < icons[j].Key() })
	return icons, nil
}
