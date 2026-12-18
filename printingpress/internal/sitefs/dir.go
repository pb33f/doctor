// Copyright 2024-2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io
// SPDX-License-Identifier: Apache-2.0

// Package sitefs confines theme and site files to the selected source tree.
package sitefs

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// Dir opens input files relative to one root. A symlink can name another
// file within that root. OpenInRoot checks the path as it opens the file.
type Dir string

// Open implements fs.FS. As with page content, reject non-regular files and
// inputs larger than the largest supported media asset.
func (d Dir) Open(name string) (fs.File, error) {
	local, err := filepath.Localize(name)
	if err != nil {
		return nil, &fs.PathError{Op: "open", Path: name, Err: err}
	}
	f, err := os.OpenInRoot(string(d), local)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", d, err)
	}
	info, err := f.Stat()
	if err == nil && !info.IsDir() && (!info.Mode().IsRegular() || info.Size() > 100<<20) {
		err = fmt.Errorf("%s: expected a regular file of at most 100 MiB", f.Name())
	}
	if err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}

// Assets opens one site assets folder, keeping the site as the allowed root.
func Assets(dir string) (fs.FS, error) {
	root := filepath.Dir(filepath.Dir(dir))
	rel, err := filepath.Rel(root, dir)
	if err != nil {
		return nil, err
	}
	return fs.Sub(Dir(root), filepath.ToSlash(rel))
}
