// Copyright 2024-2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io
// SPDX-License-Identifier: Apache-2.0

package printingpress

import (
	"bytes"
	"cmp"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	drV3 "github.com/pb33f/doctor/model/high/v3"
	"github.com/pb33f/libasyncapi"
	"github.com/pb33f/libopenapi"
	"github.com/pb33f/libopenapi/datamodel"
	"github.com/pb33f/libopenapi/index"
	"github.com/pb33f/testify/assert"
	"github.com/pb33f/testify/require"
)

// memoryOutput keeps files by their path under root.
type memoryOutput struct {
	mu    sync.Mutex
	root  string
	files fstest.MapFS
}

func newMemoryOutput(root string) *memoryOutput {
	return &memoryOutput{root: root, files: fstest.MapFS{}}
}

func (m *memoryOutput) name(name string) string {
	rel, err := filepath.Rel(m.root, name)
	if err != nil || !filepath.IsLocal(rel) {
		panic("outside the output directory: " + name)
	}
	return filepath.ToSlash(rel)
}

func (m *memoryOutput) MkdirAll(name string, _ fs.FileMode) error {
	m.name(name)
	return nil
}

func (m *memoryOutput) WriteFile(name string, data []byte, perm fs.FileMode) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.files[m.name(name)] = &fstest.MapFile{Data: bytes.Clone(data), Mode: perm, ModTime: time.Now()}
	return nil
}

type memoryFile struct {
	bytes.Buffer
	close func([]byte) error
}

func (f *memoryFile) Close() error { return f.close(f.Bytes()) }

func (m *memoryOutput) Create(name string) (io.WriteCloser, error) {
	return &memoryFile{close: func(data []byte) error { return m.WriteFile(name, data, 0o644) }}, nil
}

func (m *memoryOutput) Open(name string) (fs.File, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.files.Open(m.name(name))
}

func (m *memoryOutput) Stat(name string) (fs.FileInfo, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.files.Stat(m.name(name))
}

func (m *memoryOutput) ReadDir(name string) ([]fs.DirEntry, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.files.ReadDir(m.name(name))
}

func (m *memoryOutput) Rename(from, to string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	file, ok := m.files[m.name(from)]
	if !ok {
		return &fs.PathError{Op: "rename", Path: from, Err: fs.ErrNotExist}
	}
	delete(m.files, m.name(from))
	m.files[m.name(to)] = file
	return nil
}

func (m *memoryOutput) Remove(name string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.files[m.name(name)]; !ok {
		return &fs.PathError{Op: "remove", Path: name, Err: fs.ErrNotExist}
	}
	delete(m.files, m.name(name))
	return nil
}

func (m *memoryOutput) RemoveAll(name string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for file := range m.files {
		if file == m.name(name) || strings.HasPrefix(file, m.name(name)+"/") {
			delete(m.files, file)
		}
	}
	return nil
}

var manifestTime = regexp.MustCompile(`"modTimeUnix": \d+`)

func outputContents(t *testing.T, files fs.FS) map[string]string {
	t.Helper()
	contents := map[string]string{}
	require.NoError(t, fs.WalkDir(files, ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		data, err := fs.ReadFile(files, name)
		contents[name] = manifestTime.ReplaceAllString(string(data), "")
		return err
	}))
	return contents
}

func pressFromModel(t *testing.T, spec []byte, config *PrintingPressConfig) *PrintingPress {
	t.Helper()
	identity, err := DetectSpecIdentity(spec)
	require.NoError(t, err)
	if identity.Kind.IsAsyncAPI() {
		doc, err := libasyncapi.NewDocument(spec)
		require.NoError(t, err)
		pp, err := CreatePrintingPressFromAsyncAPIDocument(doc, config)
		require.NoError(t, err)
		return pp
	}
	doc, err := libopenapi.NewDocumentWithConfiguration(spec, &datamodel.DocumentConfiguration{ExcludeExtensionRefs: true})
	require.NoError(t, err)
	model, err := doc.BuildV3Model()
	require.NoError(t, err)
	pp, err := CreatePrintingPressFromV3Model(model, config)
	require.NoError(t, err)
	return pp
}

const outputTestAsyncAPI = `asyncapi: 3.0.0
info: {title: Events, version: '1'}
channels:
  pets:
    address: pets
    messages:
      pet: {$ref: '#/components/messages/pet'}
operations:
  onPet: {action: receive, channel: {$ref: '#/channels/pets'}}
components:
  messages:
    pet: {payload: {$ref: '#/components/schemas/Pet'}}
  schemas:
    Pet: {type: object, properties: {name: {type: string}, tags: {type: array, items: {type: string}}}}
`

// A build writes the same files wherever they go. This also fails for a new writer that goes to the disk by itself, as the
// output directory of the second build does not exist.
func TestOutputHasTheFilesOfTheDisk(t *testing.T) {
	openAPI, err := os.ReadFile("../test_specs/train-travel.yaml")
	require.NoError(t, err)
	guides := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(guides, "docs"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(guides, "docs", "start.md"), []byte("# Start\n\n![map](map.svg)\n"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(guides, "docs", "map.svg"), []byte("<svg xmlns='http://www.w3.org/2000/svg'/>"), 0o644))

	check := func(spec []byte, mode, basePath string, developer bool) func(*testing.T) {
		return func(t *testing.T) {
			t.Parallel()
			// Two builds: the second one removes the theme and the extra shards of the first.
			build := func(output Output, outputDir, basePath string) {
				for _, theme := range []string{"simple", ""} {
					config := &PrintingPressConfig{
						Output: output, OutputDir: outputDir, BasePath: basePath, EnableContentPages: true,
						AssetMode: mode, Theme: theme, DeveloperMode: developer, mockSeed: 1,
					}
					if theme != "" {
						config.LLMMaxAggregateFileBytes = 512
					}
					if mode == HTMLAssetModeServed {
						config.Artifact = &ArtifactManifestConfig{Enabled: true, DocumentID: "doc", GzipSidecars: true}
					}
					if developer {
						config.LintResults = []*drV3.RuleFunctionResult{{
							Message: "bad field", RuleId: "rule", RuleSeverity: "warn", Path: "$.info",
							Origin: &index.NodeOrigin{Line: 2, AbsoluteLocation: "/build/spec.yaml"},
						}}
					}
					pp := pressFromModel(t, spec, config)
					stats, err := pp.PrintHTML()
					require.NoError(t, err)
					assert.NotZero(t, stats.BytesWritten)
					if mode == HTMLAssetModePortable {
						_, err = pp.PrintLLM()
						require.NoError(t, err)
						require.NoError(t, PrintJSONArtifacts(pp.site, ""))
					}
				}
			}
			disk, empty := t.TempDir(), t.TempDir()
			build(nil, disk, cmp.Or(basePath, empty))
			nowhere := filepath.Join(t.TempDir(), "docs")
			memory := newMemoryOutput(nowhere)
			build(memory, nowhere, basePath)

			want, got := outputContents(t, os.DirFS(disk)), outputContents(t, memory.files)
			for file, content := range want {
				assert.True(t, content == got[file], "%s differs", file)
			}
			assert.Len(t, got, len(want))
			assert.Contains(t, got, "index.html")
			assert.NoDirExists(t, nowhere)
			if basePath != "" {
				assert.Contains(t, got, "assets/docs/start/map.svg")
			}
		}
	}
	for name, spec := range map[string][]byte{"openapi": openAPI, "asyncapi": []byte(outputTestAsyncAPI)} {
		for _, mode := range []string{HTMLAssetModeServed, HTMLAssetModePortable} {
			t.Run(name+" "+mode, check(spec, mode, "", false))
			t.Run(name+" "+mode+" developer", check(spec, mode, "", true))
			t.Run(name+" "+mode+" guides", check(spec, mode, guides, false))
		}
	}
}

// Without a base path the build runs where no file can be opened and the working directory is unknown.
func TestOutputWithoutBasePathOpensNoFile(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a working directory cannot be removed")
	}
	secret := filepath.Join(t.TempDir(), "secret.yaml")
	require.NoError(t, os.WriteFile(secret, []byte("# lines-of-secret\n# lines-of-secret\n"), 0o644))
	spec := []byte("openapi: 3.1.0\ninfo: {title: a, version: '1'}\npaths:\n  /a:\n    get:\n      x-codeSamples:\n" +
		"        - {lang: go, source: {$ref: './sample.go'}}\n        - {lang: go, source: {$ref: '" + secret + "'}}\n" +
		"      responses: {'200': {description: ok, content: {application/json: {schema: {type: string}}}}}\n")
	t.Chdir(t.TempDir())
	wd, err := os.Getwd()
	require.NoError(t, err)
	require.NoError(t, os.Remove(wd))

	config := func(output Output) *PrintingPressConfig {
		return &PrintingPressConfig{
			Output: output, SpecPath: secret, EnableContentPages: true, DeveloperMode: true,
			LintResults: []*drV3.RuleFunctionResult{{
				Message: "bad field", RuleId: "rule", RuleSeverity: "warn", Path: "$.info",
				Origin: &index.NodeOrigin{Line: 2, AbsoluteLocation: secret},
			}},
		}
	}
	for name, create := range map[string]func(*testing.T, *PrintingPressConfig) *PrintingPress{
		"model": func(t *testing.T, config *PrintingPressConfig) *PrintingPress { return pressFromModel(t, spec, config) },
		"bytes": func(t *testing.T, config *PrintingPressConfig) *PrintingPress {
			pp, err := CreatePrintingPressFromBytes(spec, config)
			require.NoError(t, err)
			return pp
		},
	} {
		t.Run(name, func(t *testing.T) {
			output := newMemoryOutput("/api-docs")
			pp := create(t, config(output))
			_, err := pp.PrintHTML()
			require.NoError(t, err)
			_, err = pp.PrintLLM()
			require.NoError(t, err)

			assert.Empty(t, pp.engineConfig.SpecRoot, "macOS still names a working directory that is gone")
			for file, content := range outputContents(t, output.files) {
				assert.NotContains(t, content, "lines-of-secret", file)
			}
			var warnings []string
			for _, warning := range pp.warnings {
				warnings = append(warnings, warning.Message)
			}
			assert.Subset(t, warnings, []string{
				"x-codeSamples source $ref could not be read; skipping code sample",
				"diagnostics source slice unavailable; source file could not be read",
			})

			included := config(newMemoryOutput("/api-docs"))
			included.IncludeSpec = true
			_, err = create(t, included).PrintHTML()
			if name == "model" {
				require.ErrorIs(t, err, ErrIncludedSpecUnavailable)
			} else {
				require.NoError(t, err)
			}
		})
	}
}
