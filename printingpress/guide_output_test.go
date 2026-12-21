// Copyright 2024-2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io
// SPDX-License-Identifier: Apache-2.0

package printingpress

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	ppmodel "github.com/pb33f/doctor/printingpress/model"
	"github.com/pb33f/testify/assert"
	"github.com/pb33f/testify/require"
)

const guideOutputSource = "---\ntitle: Guide\n---\nGuide body.\n"

// pressGuideOutputFixture builds the spec at root into outputDir, Markdown
// first so the HTML pass can link to it, and returns the site.
func pressGuideOutputFixture(t *testing.T, root, outputDir string, docsOnly, llm bool) *ppmodel.Site {
	t.Helper()
	specPath := filepath.Join(root, "openapi.yaml")
	specBytes, err := os.ReadFile(specPath)
	require.NoError(t, err)
	pp, err := CreatePrintingPressFromBytes(specBytes, &PrintingPressConfig{
		BasePath:           root,
		SpecPath:           specPath,
		OutputDir:          outputDir,
		EnableContentPages: true,
		GuidesFromDocsOnly: docsOnly,
	})
	require.NoError(t, err)
	if llm {
		_, err = pp.PrintLLM()
		require.NoError(t, err)
	}
	_, err = pp.PrintHTML()
	require.NoError(t, err)
	site, err := pp.PressModel()
	require.NoError(t, err)
	return site
}

// outputFilesNamed returns every file called name under dir.
func outputFilesNamed(t *testing.T, dir, name string) []string {
	t.Helper()
	var found []string
	require.NoError(t, filepath.WalkDir(dir, func(file string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !entry.IsDir() && entry.Name() == name {
			found = append(found, file)
		}
		return nil
	}))
	return found
}

func TestGuideDiscoverySkipsOutputInsideDocs(t *testing.T) {
	defer silenceDefaultLogger()()

	root := t.TempDir()
	writeFile(t, filepath.Join(root, "openapi.yaml"), minimalContentPageSpec())
	guide := filepath.Join(root, "docs", "guide.md")
	writeFile(t, guide, guideOutputSource)
	outputDir := filepath.Join(root, "docs", "site")

	for build := 1; build <= 2; build++ {
		site := pressGuideOutputFixture(t, root, outputDir, true, true)
		require.Len(t, site.ContentPages, 1, "build %d reads the guide, not the last build's Markdown", build)
		assert.Equal(t, "guide.md", site.ContentPages[0].MarkdownHref)
	}
	assert.Equal(t, guideOutputSource, readOutput(t, root, "docs/guide.md"))
	assert.FileExists(t, filepath.Join(outputDir, "guide.md"))
	assert.Len(t, outputFilesNamed(t, outputDir, "guide.html"), 1)
}

func TestGuideDiscoverySkipsDocsFolderUsedAsOutput(t *testing.T) {
	defer silenceDefaultLogger()()

	root := t.TempDir()
	writeFile(t, filepath.Join(root, "openapi.yaml"), minimalContentPageSpec())
	docs := filepath.Join(root, "docs")
	writeFile(t, filepath.Join(docs, "guide.md"), guideOutputSource)
	writeFile(t, filepath.Join(docs, "setup", "install.md"), guideOutputSource)

	for build := 1; build <= 2; build++ {
		site := pressGuideOutputFixture(t, root, docs, true, true)
		assert.Empty(t, site.ContentPages, "build %d", build)
	}
	assert.Equal(t, guideOutputSource, readOutput(t, docs, "guide.md"), "the build leaves the guide as it was written")
	assert.Equal(t, guideOutputSource, readOutput(t, docs, "setup/install.md"))
	assert.FileExists(t, filepath.Join(docs, "index.html"))
}

func TestGuideDiscoverySkipsSpecFolderUsedAsOutput(t *testing.T) {
	defer silenceDefaultLogger()()

	root := t.TempDir()
	writeFile(t, filepath.Join(root, "openapi.yaml"), minimalContentPageSpec())
	writeFile(t, filepath.Join(root, "about.md"), guideOutputSource)
	writeFile(t, filepath.Join(root, "docs", "guide.md"), guideOutputSource)

	for build := 1; build <= 2; build++ {
		site := pressGuideOutputFixture(t, root, root, false, true)
		require.Len(t, site.ContentPages, 1, "build %d reads docs/, and nothing beside the spec", build)
		assert.Equal(t, "guide.md", site.ContentPages[0].MarkdownHref)
	}
	assert.Equal(t, guideOutputSource, readOutput(t, root, "about.md"))
	assert.Equal(t, guideOutputSource, readOutput(t, root, "docs/guide.md"))
}

func TestGuideDiscoveryFollowsLinkToOutput(t *testing.T) {
	defer silenceDefaultLogger()()

	root := t.TempDir()
	writeFile(t, filepath.Join(root, "openapi.yaml"), minimalContentPageSpec())
	docs := filepath.Join(root, "docs")
	writeFile(t, filepath.Join(docs, "guide.md"), guideOutputSource)
	link := filepath.Join(t.TempDir(), "published")
	if err := os.Symlink(docs, link); err != nil {
		t.Skipf("symlinks are not available: %v", err)
	}

	site := pressGuideOutputFixture(t, root, link, true, true)
	assert.Empty(t, site.ContentPages)
	assert.Equal(t, guideOutputSource, readOutput(t, docs, "guide.md"))
}

func buildGuideOutputCatalog(t *testing.T, root, outputDir string) *ppmodel.CatalogSite {
	t.Helper()
	ap, err := CreateAggregatePrintingPressFromPath(root, &AggregatePrintingPressConfig{
		OutputDir:          outputDir,
		BuildMode:          AggregateBuildModeFull,
		StateStore:         NewMemorySpecStateStore(),
		GuidesFromDocsOnly: true,
	})
	require.NoError(t, err)
	_, err = ap.PrintSelectedOutputs(AggregateRenderOptions{HTML: true, LLM: true})
	require.NoError(t, err)
	catalog, err := ap.PressModel()
	require.NoError(t, err)
	return catalog
}

func TestDirectoryGuideDiscoverySkipsOutput(t *testing.T) {
	defer silenceDefaultLogger()()

	newRoot := func(t *testing.T) string {
		root := t.TempDir()
		writeAggregateSpecWithDetails(t, root, "services/users/specs/users.yaml", "Users API", "User endpoints.", "", "v1")
		writeFile(t, filepath.Join(root, "docs", "guide.md"), guideOutputSource)
		writeFile(t, filepath.Join(root, "services", "users", "specs", "docs", "runbook.md"), guideOutputSource)
		return root
	}
	sources := func(t *testing.T, root string) {
		t.Helper()
		assert.Equal(t, guideOutputSource, readOutput(t, root, "docs/guide.md"))
		assert.Equal(t, guideOutputSource, readOutput(t, root, "services/users/specs/docs/runbook.md"))
	}

	t.Run("inside the site docs folder", func(t *testing.T) {
		root := newRoot(t)
		outputDir := filepath.Join(root, "docs", "site")
		for build := 1; build <= 2; build++ {
			catalog := buildGuideOutputCatalog(t, root, outputDir)
			require.Len(t, catalog.ContentPages, 1, "build %d", build)
		}
		sources(t, root)
		assert.Len(t, outputFilesNamed(t, outputDir, "guide.html"), 1)
		assert.Len(t, outputFilesNamed(t, outputDir, "runbook.html"), 1)
	})

	t.Run("the site docs folder", func(t *testing.T) {
		root := newRoot(t)
		outputDir := filepath.Join(root, "docs")
		for build := 1; build <= 2; build++ {
			catalog := buildGuideOutputCatalog(t, root, outputDir)
			assert.Empty(t, catalog.ContentPages, "build %d", build)
		}
		sources(t, root)
		assert.Len(t, outputFilesNamed(t, outputDir, "runbook.html"), 1)
	})

	t.Run("inside an API docs folder", func(t *testing.T) {
		root := newRoot(t)
		outputDir := filepath.Join(root, "services", "users", "specs", "docs", "out")
		for build := 1; build <= 2; build++ {
			catalog := buildGuideOutputCatalog(t, root, outputDir)
			require.Len(t, catalog.ContentPages, 1, "build %d", build)
		}
		sources(t, root)
		assert.Len(t, outputFilesNamed(t, outputDir, "guide.html"), 1)
		assert.Len(t, outputFilesNamed(t, outputDir, "runbook.html"), 1, "the API reads its runbook, not the site's last build")
	})
}

func TestDirectoryBuildWithoutGuides(t *testing.T) {
	defer silenceDefaultLogger()()

	root := t.TempDir()
	writeAggregateSpecWithDetails(t, root, "services/users/specs/users.yaml", "Users API", "User endpoints.", "", "v1")
	writeFile(t, filepath.Join(root, "docs", "guide.md"), guideOutputSource)
	writeFile(t, filepath.Join(root, "docs", "_index.md"), "---\ntitle: Home\n---\nWelcome home.\n")
	writeFile(t, filepath.Join(root, "services", "users", "specs", "about.md"), guideOutputSource)
	writeFile(t, filepath.Join(root, "services", "users", "specs", "docs", "runbook.md"), guideOutputSource)

	build := func(noGuides bool) (*ppmodel.CatalogSite, string) {
		outputDir := t.TempDir()
		ap, err := CreateAggregatePrintingPressFromPath(root, &AggregatePrintingPressConfig{
			OutputDir:  outputDir,
			BuildMode:  AggregateBuildModeFull,
			StateStore: NewMemorySpecStateStore(),
			NoGuides:   noGuides,
		})
		require.NoError(t, err)
		_, err = ap.PrintSelectedOutputs(AggregateRenderOptions{HTML: true, LLM: true})
		require.NoError(t, err)
		catalog, err := ap.PressModel()
		require.NoError(t, err)
		return catalog, outputDir
	}

	catalog, outputDir := build(false)
	require.Len(t, catalog.ContentPages, 2)
	for _, name := range []string{"guide.html", "guide.md", "home.html", "about.html", "runbook.html", "runbook.md"} {
		assert.Len(t, outputFilesNamed(t, outputDir, name), 1, name)
	}

	catalog, outputDir = build(true)
	assert.Empty(t, catalog.ContentPages)
	for _, name := range []string{"guide.html", "guide.md", "home.html", "home.md", "about.html", "about.md", "runbook.html", "runbook.md", "guides.html"} {
		assert.Empty(t, outputFilesNamed(t, outputDir, name), name)
	}
	assert.FileExists(t, filepath.Join(outputDir, "index.html"))
	assert.NotContains(t, readOutput(t, outputDir, "llms.txt"), "guide.md")
	assert.Len(t, outputFilesNamed(t, outputDir, "llms.txt"), 4, "the site, the service, its version and its API are still built")

	assert.NotEqual(t,
		aggregateEntryConfigHash(&AggregatePrintingPressConfig{}),
		aggregateEntryConfigHash(&AggregatePrintingPressConfig{NoGuides: true}),
		"turning guides off rebuilds each API")
}

func TestStandaloneHTMLLinksOnlyCurrentGuideMarkdown(t *testing.T) {
	defer silenceDefaultLogger()()

	const link = `<link rel="alternate" type="text/markdown" href="guide.md">`
	root := t.TempDir()
	outputDir := t.TempDir()
	writeFile(t, filepath.Join(root, "openapi.yaml"), minimalContentPageSpec())
	guide := filepath.Join(root, "docs", "guide.md")
	writeFile(t, guide, guideOutputSource)

	pressGuideOutputFixture(t, root, outputDir, true, true)
	assert.Contains(t, readOutput(t, outputDir, "guide.html"), link)

	pressGuideOutputFixture(t, root, outputDir, true, false)
	assert.Contains(t, readOutput(t, outputDir, "guide.html"), link, "Markdown from a separate, unchanged build is still the guide")

	writeFile(t, guide, "---\ntitle: Guide\n---\nRewritten body.\n")
	pressGuideOutputFixture(t, root, outputDir, true, false)
	html := readOutput(t, outputDir, "guide.html")
	assert.Contains(t, html, "Rewritten body.")
	assert.NotContains(t, html, `type="text/markdown"`, "HTML alone does not link to Markdown an earlier build left")

	pressGuideOutputFixture(t, root, outputDir, true, true)
	assert.Contains(t, readOutput(t, outputDir, "guide.html"), link)
	assert.Contains(t, readOutput(t, outputDir, "guide.md"), "Rewritten body.")
}
