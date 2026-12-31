// Copyright 2024-2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io
// SPDX-License-Identifier: Apache-2.0

package printingpress

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"path/filepath"
	"strings"

	"github.com/pb33f/doctor/printingpress/internal/pppaths"
	"github.com/pb33f/doctor/printingpress/internal/sitefs"
)

// siteStylesDir is the site's own stylesheets folder: assets/css under its root.
func siteStylesDir(siteRoot string) string {
	if siteRoot = strings.TrimSpace(siteRoot); siteRoot == "" {
		return ""
	}
	return filepath.Join(siteRoot, siteAssetsDir, "css")
}

// writeSiteStyles keeps each source stylesheet independent. A small import
// sheet loads them in filename order, preserving their own imports and URLs.
func (o outputFiles) writeSiteStyles(outputDir, stylesDir string) ([]string, error) {
	var out bytes.Buffer
	var written []string
	if stylesDir != "" {
		styles, err := sitefs.Assets(stylesDir)
		if err != nil {
			return nil, err
		}
		entries, err := fs.ReadDir(styles, ".")
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("reading site styles: %w", err)
		}
		for _, entry := range entries {
			name := entry.Name()
			if entry.IsDir() || !strings.EqualFold(filepath.Ext(name), ".css") {
				continue
			}
			data, err := fs.ReadFile(styles, name)
			if err != nil {
				return nil, fmt.Errorf("reading site style %s: %w", name, err)
			}
			file := filepath.Join(outputDir, pppaths.DirStatic, "site-css", name)
			if err := o.MkdirAll(filepath.Dir(file), 0o755); err != nil {
				return nil, err
			}
			if err := o.WriteFile(file, data, 0o644); err != nil {
				return nil, err
			}
			written = append(written, file)
			fmt.Fprintf(&out, "@import url(\"site-css/%s\");\n", url.PathEscape(name))
		}
	}
	target := filepath.Join(outputDir, pppaths.DirStatic, pppaths.FilePrintingPressSiteCSS)
	if err := o.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return nil, err
	}
	if err := o.WriteFile(target, out.Bytes(), 0o644); err != nil {
		return nil, fmt.Errorf("writing site styles: %w", err)
	}
	return append(written, target), nil
}
