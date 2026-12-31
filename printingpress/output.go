// Copyright 2024-2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io
// SPDX-License-Identifier: Apache-2.0

package printingpress

import (
	"io"
	"io/fs"
	"os"
	"path/filepath"

	ppmodel "github.com/pb33f/doctor/printingpress/model"
)

// Output holds the files of one build, for a host that does not want them on the disk.
type Output = ppmodel.SiteOutput

// diskOutput is the Output of every build that does not name one.
type diskOutput struct{}

func (diskOutput) MkdirAll(name string, perm fs.FileMode) error { return os.MkdirAll(name, perm) }
func (diskOutput) WriteFile(name string, data []byte, perm fs.FileMode) error {
	return os.WriteFile(name, data, perm)
}
func (diskOutput) Create(name string) (io.WriteCloser, error) {
	return os.OpenFile(name, os.O_RDWR|os.O_CREATE|os.O_TRUNC, 0o644)
}
func (diskOutput) Open(name string) (fs.File, error)          { return os.Open(name) }
func (diskOutput) Stat(name string) (fs.FileInfo, error)      { return os.Stat(name) }
func (diskOutput) ReadDir(name string) ([]fs.DirEntry, error) { return os.ReadDir(name) }
func (diskOutput) Rename(from, to string) error               { return os.Rename(from, to) }
func (diskOutput) Remove(name string) error                   { return os.Remove(name) }
func (diskOutput) RemoveAll(name string) error                { return os.RemoveAll(name) }

// outputFiles has the writers. Every file of a build goes through one.
type outputFiles struct{ Output }

// onDisk writes the files that directory builds share between their entries.
var onDisk = outputFiles{diskOutput{}}

func outputTo(output Output) outputFiles {
	if output == nil {
		return onDisk
	}
	return outputFiles{output}
}

func (o outputFiles) onDisk() bool {
	_, ok := o.Output.(diskOutput)
	return ok
}

func (o outputFiles) readFile(name string) ([]byte, error) {
	file, err := o.Open(name)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return io.ReadAll(file)
}

// writeFileAtomic needs a second file on the disk only. WriteFile of a host's Output is atomic.
func (o outputFiles) writeFileAtomic(name string, body []byte, perm fs.FileMode) error {
	if o.onDisk() {
		return writeFileAtomic(name, body, perm)
	}
	return o.WriteFile(name, body, perm)
}

// outputRoot removes files of an earlier build, and none outside its directory.
type outputRoot interface {
	ReadFile(name string) ([]byte, error)
	Stat(name string) (fs.FileInfo, error)
	Remove(name string) error
	Close() error
}

// openRoot follows no link out of dir on the disk. A host's Output is not asked whether dir exists.
func (o outputFiles) openRoot(dir string) (outputRoot, error) {
	if !o.onDisk() {
		return outputDir{o, dir}, nil
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	return root, nil
}

type outputDir struct {
	files outputFiles
	dir   string
}

func (d outputDir) ReadFile(name string) ([]byte, error) {
	return d.files.readFile(filepath.Join(d.dir, name))
}
func (d outputDir) Stat(name string) (fs.FileInfo, error) {
	return d.files.Stat(filepath.Join(d.dir, name))
}
func (d outputDir) Remove(name string) error { return d.files.Remove(filepath.Join(d.dir, name)) }
func (outputDir) Close() error               { return nil }
