// Copyright 2024-2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io
// SPDX-License-Identifier: Apache-2.0

package printingpress

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/pb33f/doctor/printingpress/theme"
)

// Keep the names of emitted files so switching themes removes only files
// from the previous build, even when an output directory is shared.
func writeThemeAssets(outputDir string, stack *theme.Stack) ([]string, error) {
	files, err := stack.CopyAssets(outputDir)
	if err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(filepath.Join(outputDir, "static", "themes"))
	if err != nil {
		return nil, err
	}
	defer root.Close()
	const state = ".printingpress-assets.json"
	current := make([]string, 0, len(files))
	live := make(map[string]bool, len(files))
	for _, file := range files {
		name, err := filepath.Rel(root.Name(), file)
		if err != nil {
			return nil, err
		}
		name = filepath.ToSlash(name)
		current = append(current, name)
		live[name] = true
	}
	prior, err := root.ReadFile(state)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if len(prior) > 0 {
		var names []string
		if err := json.Unmarshal(prior, &names); err != nil {
			return nil, fmt.Errorf("reading generated theme file list: %w", err)
		}
		for _, name := range names {
			if live[name] || !strings.Contains(name, "/") || !filepath.IsLocal(name) {
				continue
			}
			local := filepath.FromSlash(name)
			if err := root.Remove(local); err != nil && !errors.Is(err, os.ErrNotExist) {
				return nil, err
			}
			// Stop at the first non-empty directory, including user-owned files.
			for dir := filepath.Dir(local); dir != "."; dir = filepath.Dir(dir) {
				if err := root.Remove(dir); err != nil {
					break
				}
			}
		}
	}
	data, err := json.Marshal(current)
	if err != nil {
		return nil, err
	}
	if err := root.WriteFile(state, data, 0o644); err != nil {
		return nil, err
	}
	return files, nil
}
