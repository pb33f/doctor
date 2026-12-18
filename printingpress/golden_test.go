// Copyright 2024-2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io
// SPDX-License-Identifier: Apache-2.0

package printingpress

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	drV3 "github.com/pb33f/doctor/model/high/v3"
	"github.com/pb33f/testify/require"
)

// The golden tests pin the complete output of today's builds, byte for byte,
// so the docs-sites work can prove where it changes them and where it does
// not. Run `go test -run TestGolden -update` to rewrite the manifests after an
// intended output change, and review the diff.
var updateGoldens = flag.Bool("update", false, "rewrite golden output manifests")

// goldenDump, when set, copies each golden build's output under it, so two
// builds can be compared file by file.
var goldenDump = flag.String("golden-dump", "", "copy golden output trees into this folder")

const (
	goldenMockSeed = 20261105
	goldenRootMark = "<golden-root>"
)

func TestGoldenSingleSpecOutput(t *testing.T) {
	specBytes, err := os.ReadFile("../test_specs/train-travel.yaml")
	require.NoError(t, err)

	outputDir := t.TempDir()
	pp, err := CreatePrintingPressFromBytes(specBytes, &PrintingPressConfig{
		Title:     "Train Travel",
		OutputDir: outputDir,
		mockSeed:  goldenMockSeed,
	})
	require.NoError(t, err)
	_, err = pp.PrintHTML()
	require.NoError(t, err)
	_, err = pp.PrintLLM()
	require.NoError(t, err)
	site, err := pp.PressModel()
	require.NoError(t, err)
	require.NoError(t, PrintJSONArtifacts(site, ""))

	// Schema examples are a list of values. Only examples authored on
	// the header itself belong in the map of named examples.
	for _, tc := range []struct {
		name          string
		values, named int
	}{{"cache-control", 5, 0}, {"rate-limit", 1, 0}, {"retry-after", 0, 2}} {
		data, err := os.ReadFile(filepath.Join(outputDir, "models", "headers", tc.name+".schema.json"))
		require.NoError(t, err)
		var header struct {
			Examples map[string]json.RawMessage
			Schema   struct{ Examples []string }
		}
		require.NoError(t, json.Unmarshal(data, &header))
		require.Len(t, header.Schema.Examples, tc.values, tc.name)
		require.Len(t, header.Examples, tc.named, tc.name)
		if tc.named == 0 {
			require.Nil(t, header.Examples, tc.name)
		}
	}
	assertGoldenTree(t, "single-spec-train-travel", outputDir, outputDir)
}

func TestGoldenCatalogWithGuidesOutput(t *testing.T) {
	scanRoot := t.TempDir()
	writeGoldenFile(t, scanRoot, "services/trains/openapi.yaml", readGoldenSource(t, "../test_specs/train-travel.yaml"))
	writeGoldenFile(t, scanRoot, "services/burgers/openapi.yaml", readGoldenSource(t, "../test_specs/burgershop.openapi.yaml"))
	writeGoldenFile(t, scanRoot, "docs/guide.md", "---\ntitle: Getting Started\norder: 10\ndescription: How the catalog fits together.\n---\n# Getting Started\n\nRead the [FAQ](faq.md) next.\n")
	writeGoldenFile(t, scanRoot, "docs/faq.md", "---\ntitle: FAQ\norder: 20\n---\n# FAQ\n\n## Is this a test?\n\nYes.\n")

	outputDir := t.TempDir()
	ap, err := CreateAggregatePrintingPressFromPath(scanRoot, &AggregatePrintingPressConfig{
		Title:           "Golden Catalog",
		OutputDir:       outputDir,
		StateSQLitePath: filepath.Join(t.TempDir(), "state.db"),
		mockSeed:        goldenMockSeed,
	})
	require.NoError(t, err)
	_, err = ap.PrintHTML()
	require.NoError(t, err)
	_, err = ap.PrintLLM()
	require.NoError(t, err)
	_, err = ap.PrintJSONArtifacts()
	require.NoError(t, err)

	assertGoldenTree(t, "catalog-with-guides", outputDir, scanRoot, outputDir)
}

func TestGoldenOutputIsStableAcrossBuilds(t *testing.T) {
	specBytes, err := os.ReadFile("../test_specs/train-travel.yaml")
	require.NoError(t, err)
	manifests := make([]string, 0, 2)
	for range 2 {
		outputDir := t.TempDir()
		pp, err := CreatePrintingPressFromBytes(specBytes, &PrintingPressConfig{
			Title:     "Train Travel",
			OutputDir: outputDir,
			mockSeed:  goldenMockSeed,
		})
		require.NoError(t, err)
		_, err = pp.PrintHTML()
		require.NoError(t, err)
		_, err = pp.PrintLLM()
		require.NoError(t, err)
		manifests = append(manifests, goldenManifest(t, outputDir, outputDir))
	}
	require.Equal(t, manifests[0], manifests[1], "two seeded builds must produce identical output")
}

// assertGoldenTree compares the output tree's manifest with the committed one.
// Every root in roots is replaced by a fixed mark before hashing, so temporary
// directories do not leak into the manifest.
func assertGoldenTree(t *testing.T, name, outputDir string, roots ...string) {
	t.Helper()
	if *goldenDump != "" {
		require.NoError(t, os.CopyFS(filepath.Join(*goldenDump, name), os.DirFS(outputDir)))
	}
	got := goldenManifest(t, outputDir, roots...)
	assertGolden(t, name+".txt", got)
}

func assertGolden(t *testing.T, name, got string) {
	t.Helper()
	path := filepath.Join("fixtures", "testdata", "golden", name)
	if *updateGoldens {
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
		require.NoError(t, os.WriteFile(path, []byte(got), 0o644))
		return
	}
	want, err := os.ReadFile(path)
	require.NoError(t, err, "missing golden manifest; run go test -run TestGolden -update")
	require.Equal(t, string(want), got, "output changed; if intended, run go test -run TestGolden -update and review the diff")
}

// Source paths appear in Markdown and in JSON, where Windows separators are escaped.
var goldenWindowsPath = regexp.MustCompile(goldenRootMark + `(?:(?:\\{4}[\w.-]+)+|(?:\\{2}[\w.-]+)+|(?:\\[\w.-]+)+)`)
var goldenWindowsSeparator = regexp.MustCompile(`\\+`)

func goldenRootReplacer(roots ...string) *strings.Replacer {
	// The graph's synthetic root is embedded as a JSON string inside a page script.
	replacements := []string{`\"origin\":\"\\\\root.yaml\"`, `\"origin\":\"/root.yaml\"`}
	for _, root := range roots {
		replacements = append(replacements, root, goldenRootMark)
		if strings.Contains(root, "\\") {
			// Page scripts can contain JSON encoded inside another JSON string.
			for _, separator := range []string{"/", `\\`, `\\\\`} {
				replacements = append(replacements, strings.ReplaceAll(root, "\\", separator), goldenRootMark)
			}
		}
	}
	return strings.NewReplacer(replacements...)
}

func normalizeGoldenPaths(text string, roots *strings.Replacer) string {
	text = roots.Replace(text)
	if !strings.Contains(text, goldenRootMark+"\\") {
		return text
	}
	return goldenWindowsPath.ReplaceAllStringFunc(text, func(path string) string {
		return goldenWindowsSeparator.ReplaceAllString(path, "/")
	})
}

func TestGoldenSourcePaths(t *testing.T) {
	roots := goldenRootReplacer(`D:\a\doctor`, "/tmp/doctor")
	for _, source := range []string{`D:\a\doctor\services\trains\openapi.yaml`, `D:\\a\\doctor\\services\\trains\\openapi.yaml`,
		`D:\\\\a\\\\doctor\\\\services\\\\trains\\\\openapi.yaml`, "D:/a/doctor/services/trains/openapi.yaml", "/tmp/doctor/services/trains/openapi.yaml"} {
		require.Equal(t, goldenRootMark+"/services/trains/openapi.yaml", normalizeGoldenPaths(source, roots))
	}
	require.Equal(t, `<golden-root> "example\ntext"`, normalizeGoldenPaths(`/tmp/doctor "example\ntext"`, roots))
	require.Equal(t, `<golden-root>/api.yaml\nIntro`, normalizeGoldenPaths(`D:\\a\\doctor\\api.yaml\nIntro`, roots))
	require.Equal(t, `\"origin\":\"/root.yaml\"`, normalizeGoldenPaths(`\"origin\":\"\\\\root.yaml\"`, roots))
}

func goldenManifest(t *testing.T, outputDir string, roots ...string) string {
	t.Helper()
	// Byte-backed specs resolve their source files against the package directory.
	wd, err := os.Getwd()
	require.NoError(t, err)
	normalizeRoots := goldenRootReplacer(append(roots, wd)...)
	var lines []string
	err = filepath.WalkDir(outputDir, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil || entry.IsDir() {
			return walkErr
		}
		rel, err := filepath.Rel(outputDir, path)
		if err != nil {
			return err
		}
		// Shared runtime bytes are pinned once, outside the site fixtures.
		if asset, ok := strings.CutPrefix(filepath.ToSlash(rel), "static/"); ok {
			if _, err := fs.Stat(SharedAssets, asset); err == nil {
				return nil
			}
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		sum := sha256.Sum256([]byte(normalizeGoldenPaths(string(data), normalizeRoots)))
		lines = append(lines, hex.EncodeToString(sum[:])+"  "+filepath.ToSlash(rel))
		return nil
	})
	require.NoError(t, err)
	slices.SortFunc(lines, func(a, b string) int { return strings.Compare(a[sha256.Size*2+2:], b[sha256.Size*2+2:]) })
	return strings.Join(lines, "\n") + "\n"
}

func TestGoldenSharedAssets(t *testing.T) {
	var manifest strings.Builder
	err := fs.WalkDir(SharedAssets, ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		data, err := fs.ReadFile(SharedAssets, name)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(data)
		manifest.WriteString(hex.EncodeToString(sum[:]) + "  " + name + "\n")
		return nil
	})
	require.NoError(t, err)
	assertGolden(t, "shared-assets.txt", manifest.String())
}

// Keep representative pages readable in reviews, including whitespace,
// tab and audience choices, theme overrides and the Markdown mirrors.
func TestGoldenDocsSite(t *testing.T) {
	root, out := t.TempDir(), t.TempDir()
	writeGoldenFile(t, root, "docs/_index.md", "---\ntitle: Field notes\n---\nStart with the [guide](guide/start.md).\n")
	writeGoldenFile(t, root, "docs/guide/start.md", "---\ntitle: Start\n---\n## Read a signal\n\n    signal  read\n\n{{< agents >}}\nUse the structured output.\n{{< /agents >}}\n\n{{< humans >}}\nSelect **Read**.\n{{< /humans >}}\n")
	writeGoldenFile(t, root, "docs/nav.yaml", "tabs:\n  - title: Guides\n    sections:\n      - title: Basics\n        items:\n          - page: guide/start.md\n")
	writeGoldenFile(t, root, "layouts/partials/simple-footer.html", "<footer>Guide edition</footer>\n")
	ap, err := CreateAggregatePrintingPressFromPath(root, &AggregatePrintingPressConfig{Title: "Field notes", Theme: "simple", OutputDir: out, StateSQLitePath: filepath.Join(t.TempDir(), "state.db")})
	require.NoError(t, err)
	_, err = ap.PrintSelectedOutputs(AggregateRenderOptions{HTML: true, LLM: true, JSON: true})
	require.NoError(t, err)
	for _, file := range []string{"index.html", "guide/start.html", "guide/start.md", "llms.txt", "AGENTS.md"} {
		assertGolden(t, "docs/"+file, readOutput(t, out, file))
	}
	nav, err := json.MarshalIndent(ap.catalog.Nav, "", "  ")
	require.NoError(t, err)
	assertGolden(t, "docs/nav.json", string(nav)+"\n")
}

func readGoldenSource(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	return string(data)
}

func writeGoldenFile(t *testing.T, root, rel, content string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(rel))
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte(content), 0o644))
}

// goldenLint is a small, fixed set of lint results, so the golden fixtures
// cover the diagnostics page, violation stats and problem lists.
func goldenLint() []*drV3.RuleFunctionResult {
	return []*drV3.RuleFunctionResult{
		{Message: "operation should have a description", Path: "$.paths['/burgers'].post", RuleId: "operation-description", RuleSeverity: "warn", Rule: &drV3.Rule{Id: "operation-description", Severity: "warn"}},
		{Message: "schema is missing an example", Path: "$.components.schemas['Burger']", RuleId: "oas-schema-check", RuleSeverity: "error", Rule: &drV3.Rule{Id: "oas-schema-check", Severity: "error"}},
		{Message: "tag should have a description", Path: "$.tags[0]", RuleId: "tag-description", RuleSeverity: "info", Rule: &drV3.Rule{Id: "tag-description", Severity: "info"}},
	}
}

func TestGoldenDeveloperModeOpenAPIOutput(t *testing.T) {
	specBytes, err := os.ReadFile("../test_specs/burgershop.openapi.yaml")
	require.NoError(t, err)
	outputDir := t.TempDir()
	pp, err := CreatePrintingPressFromBytes(specBytes, &PrintingPressConfig{
		Title:         "Burger Shop",
		OutputDir:     outputDir,
		DeveloperMode: true,
		LintResults:   goldenLint(),
		mockSeed:      goldenMockSeed,
	})
	require.NoError(t, err)
	_, err = pp.PrintHTML()
	require.NoError(t, err)
	assertGoldenTree(t, "developer-burgershop", outputDir, outputDir)
}

func TestGoldenAsyncAPIOutput(t *testing.T) {
	outputDir := t.TempDir()
	pp, err := CreatePrintingPressFromBytes(streetlightsAsyncAPISpec(), &PrintingPressConfig{
		OutputDir:     outputDir,
		DeveloperMode: true,
		LintResults: []*drV3.RuleFunctionResult{
			{Message: "message should define examples", Path: "$.operations.turnOn.messages[0]", RuleId: "asyncapi-message-examples", RuleSeverity: "warn", Rule: &drV3.Rule{Id: "asyncapi-message-examples", Severity: "warn"}},
		},
		mockSeed: goldenMockSeed,
	})
	require.NoError(t, err)
	_, err = pp.PrintHTML()
	require.NoError(t, err)
	assertGoldenTree(t, "asyncapi-streetlights", outputDir, outputDir)
}

func TestGoldenPolymorphicOutput(t *testing.T) {
	specBytes, err := os.ReadFile("../test_specs/polymorphic-ecommerce.yaml")
	require.NoError(t, err)
	outputDir := t.TempDir()
	pp, err := CreatePrintingPressFromBytes(specBytes, &PrintingPressConfig{
		OutputDir: outputDir,
		mockSeed:  goldenMockSeed,
	})
	require.NoError(t, err)
	_, err = pp.PrintHTML()
	require.NoError(t, err)
	assertGoldenTree(t, "polymorphic-ecommerce", outputDir, outputDir)
}
