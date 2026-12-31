// Copyright 2024-2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io
// SPDX-License-Identifier: Apache-2.0

package model

import (
	"io"
	"io/fs"
)

// SiteOutput holds the files of one build, for a host that does not want them on the disk.
//
// Names are absolute paths under the output directory, which does not have to exist. An error for a file that is
// missing has to match fs.ErrNotExist. Several goroutines use it at once.
type SiteOutput interface {
	MkdirAll(name string, perm fs.FileMode) error
	// WriteFile replaces a file that is there. No one may see half of it.
	WriteFile(name string, data []byte, perm fs.FileMode) error
	// Create opens a file for writing, and empties one that is there.
	Create(name string) (io.WriteCloser, error)
	Open(name string) (fs.File, error)
	Stat(name string) (fs.FileInfo, error)
	ReadDir(name string) ([]fs.DirEntry, error)
	// Rename replaces a file that is there.
	Rename(from, to string) error
	// Remove removes a file or an empty directory.
	Remove(name string) error
	// RemoveAll does nothing if the name is missing.
	RemoveAll(name string) error
}
