// Copyright 2024-2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io
// SPDX-License-Identifier: Apache-2.0

package printingpress

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/pb33f/doctor/printingpress/internal/pppaths"
)

// siteStylesDir is the site's own stylesheets folder: assets/css under its root.
func siteStylesDir(siteRoot string) string {
	if siteRoot = strings.TrimSpace(siteRoot); siteRoot == "" {
		return ""
	}
	return filepath.Join(siteRoot, siteAssetsDir, "css")
}

// writeSiteStyles writes static/pp-site.css: the site's CSS files, in name
// order, in one file. Every theme links it after its own stylesheets, so a
// site can style its own shortcodes once for every theme. A site with no
// styles gets an empty file, so the link never fails. A url() in a site
// stylesheet resolves against static/.
func writeSiteStyles(outputDir, stylesDir string) ([]string, error) {
	var out bytes.Buffer
	out.WriteString("/* The site's own styles, from its assets/css folder. */\n")
	if stylesDir != "" {
		entries, err := os.ReadDir(stylesDir)
		if err != nil && !os.IsNotExist(err) {
			return nil, fmt.Errorf("reading site styles: %w", err)
		}
		names := make([]string, 0, len(entries))
		for _, entry := range entries {
			if !entry.IsDir() && strings.EqualFold(filepath.Ext(entry.Name()), ".css") {
				names = append(names, entry.Name())
			}
		}
		sort.Strings(names)
		for _, name := range names {
			data, err := os.ReadFile(filepath.Join(stylesDir, name))
			if err != nil {
				return nil, fmt.Errorf("reading site style %s: %w", name, err)
			}
			fmt.Fprintf(&out, "\n/* %s */\n", name)
			out.Write(data)
			if len(data) > 0 && data[len(data)-1] != '\n' {
				out.WriteByte('\n')
			}
		}
	}
	target := filepath.Join(outputDir, pppaths.DirStatic, pppaths.FilePrintingPressSiteCSS)
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return nil, err
	}
	if err := os.WriteFile(target, out.Bytes(), 0o644); err != nil {
		return nil, fmt.Errorf("writing site styles: %w", err)
	}
	return []string{target}, nil
}
