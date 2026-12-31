// Copyright 2024-2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io
// SPDX-License-Identifier: Apache-2.0

package printingpress

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/pb33f/doctor/printingpress/theme"
)

// Keep the names of emitted files so switching themes removes only files
// from the previous build, even when an output directory is shared.
func (o outputFiles) writeThemeAssets(outputDir string, stack *theme.Stack) ([]string, error) {
	files, err := stack.CopyAssetsTo(o, outputDir)
	if err != nil {
		return nil, err
	}
	return files, o.updateAssetState(filepath.Join(outputDir, "static", "themes"), ".printingpress-assets.json", files)
}

// updateAssetState limits cleanup to files written by the preceding build.
// Theme and site assets have separate owners and lifetimes.
func (o outputFiles) updateAssetState(dir, state string, files []string) error {
	root, err := o.openRoot(dir)
	if err != nil {
		if len(files) == 0 && errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return err
	}
	defer root.Close()
	current := make([]string, 0, len(files))
	for _, file := range files {
		name, err := filepath.Rel(dir, file)
		if err != nil {
			return err
		}
		if !filepath.IsLocal(name) {
			return fmt.Errorf("unexpected asset path %q", name)
		}
		current = append(current, filepath.ToSlash(name))
	}
	prior, err := root.ReadFile(state)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if len(prior) > 0 {
		var names []string
		if err := json.Unmarshal(prior, &names); err != nil {
			return fmt.Errorf("reading %s: %w", state, err)
		}
		if err := pruneGeneratedFiles(root, names, current); err != nil {
			return err
		}
	}
	if len(current) == 0 {
		if len(prior) == 0 {
			return nil
		}
		return root.Remove(state)
	}
	data, err := json.Marshal(current)
	if err != nil {
		return err
	}
	return o.writeFileAtomic(filepath.Join(dir, state), data, 0o644)
}

// A case-only rename can leave two files on a case-sensitive volume and
// one on a case-insensitive volume. Only remove the old one if it is distinct.
func pruneGeneratedFiles(root outputRoot, previous, current []string) error {
	live := make(map[string]bool, len(current))
	for _, name := range current {
		live[name] = true
	}
	var folded map[string]string
	for _, name := range previous {
		if live[name] {
			continue
		}
		local, err := filepath.Localize(name)
		if err != nil || local == "." {
			continue
		}
		if folded == nil {
			folded = make(map[string]string, len(current))
			for _, file := range current {
				folded[strings.ToLower(file)] = file
			}
		}
		if match, ok := folded[strings.ToLower(name)]; ok {
			old, err1 := root.Stat(local)
			fresh, err2 := root.Stat(filepath.FromSlash(match))
			if err1 == nil && err2 == nil && os.SameFile(old, fresh) {
				continue
			}
		}
		if err := root.Remove(local); err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			return err
		}
		// Stop at the first non-empty directory, including user-owned files.
		for dir := filepath.Dir(local); dir != "."; dir = filepath.Dir(dir) {
			if err := root.Remove(dir); err != nil {
				break
			}
		}
	}
	return nil
}
