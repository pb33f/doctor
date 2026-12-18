// Copyright 2024-2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io
// SPDX-License-Identifier: Apache-2.0

package serve

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	v3 "github.com/pb33f/doctor/model/high/v3"
	"github.com/pb33f/testify/assert"
	"github.com/pb33f/testify/require"
)

func TestArchiveGuidesMatchSelectedOutputs(t *testing.T) {
	root := t.TempDir()
	writeArchiveTestFile(t, root, "docs/setup.md", "# Setup\n\n{{< diagram >}}\n\n{{< goapp >}}\n")
	writeArchiveTestFile(t, root, "docs/map.svg", "<svg/>")
	writeArchiveTestFile(t, root, "loose.md", "# Notes\n")
	writeArchiveTestFile(t, root, "shortcodes/diagram.html", `<img alt="Map" src="{{.Asset "map.svg"}}">`)
	writeArchiveTestFile(t, root, "theme/theme.yaml", "name: notes\nextends: pb33f\n")
	writeArchiveTestFile(t, root, "theme/shortcodes/goapp.html", `<a href="{{.AppLink "/settings"}}">Settings</a>`)
	opts := ArchiveRenderOptions{
		SpecBytes:  []byte("openapi: 3.1.0\ninfo: {title: Notes, version: 1.0.0}\npaths: {}\n"),
		BasePath:   root,
		SpecPath:   filepath.Join(root, "openapi.yaml"),
		IncludeLLM: true,
		LintResults: []*v3.RuleFunctionResult{{
			Path: "$.info", Message: "Add a description", RuleId: "info-description",
			RuleSeverity: "warn", Rule: &v3.Rule{Id: "info-description", Severity: "warn"},
		}},
	}
	off, err := RenderArchiveVariants(opts)
	require.NoError(t, err)
	defer off.Cleanup()
	assert.NoFileExists(t, filepath.Join(off.Plain, "setup.html"))
	assert.NoFileExists(t, filepath.Join(off.LLM, "setup.md"))

	opts.EnableContentPages = true
	opts.GuidesFromDocsOnly = true
	opts.Theme = filepath.Join(root, "theme")
	opts.SiteLayouts = filepath.Join(root, "layouts")
	opts.AppURL = "https://app.example.org"
	dirs, err := RenderArchiveVariants(opts)
	require.NoError(t, err)
	defer dirs.Cleanup()
	for _, dir := range []string{dirs.Plain, dirs.LLM, dirs.Diagnostics, dirs.DiagnosticsLLM} {
		require.NotEmpty(t, dir)
		page, err := os.ReadFile(filepath.Join(dir, "setup.html"))
		require.NoError(t, err)
		assert.NoFileExists(t, filepath.Join(dir, "loose.html"))
		assert.NoFileExists(t, filepath.Join(dir, "loose.md"))
		assert.True(t, strings.Contains(string(page), `href="https://app.example.org/settings"`), "theme application link in %s", dir)
		assert.True(t, strings.Contains(string(page), `src="assets/docs/setup/map.svg"`), "site diagram in %s", dir)
		assert.FileExists(t, filepath.Join(dir, "assets/docs/setup/map.svg"))
		md := filepath.Join(dir, "setup.md")
		if dir == dirs.LLM || dir == dirs.DiagnosticsLLM {
			assert.FileExists(t, md)
			assert.Contains(t, string(page), `href="setup.md"`)
		} else {
			assert.NoFileExists(t, md)
			assert.NotContains(t, string(page), `href="setup.md"`)
		}
	}
}

func TestRenderArchiveVariantsIncludesSpec(t *testing.T) {
	specBytes := []byte(`openapi: 3.1.0
info:
  title: Archive
  version: 1.0.0
paths: {}
`)
	dirs, err := RenderArchiveVariants(ArchiveRenderOptions{
		BasePath:    t.TempDir(),
		SpecPath:    "openapi.yaml",
		SpecBytes:   specBytes,
		IncludeSpec: true,
	})
	require.NoError(t, err)
	require.NotNil(t, dirs)
	defer dirs.Cleanup()

	included, err := os.ReadFile(filepath.Join(dirs.Plain, "spec", "openapi.yaml"))
	require.NoError(t, err)
	assert.Equal(t, specBytes, included)
}
