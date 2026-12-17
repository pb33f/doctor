// Copyright 2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io
// SPDX-License-Identifier: Apache-2.0

package printingpress

import (
	"os"
	"path"
	"path/filepath"
	"testing"

	ppmodel "github.com/pb33f/doctor/printingpress/model"
	"github.com/pb33f/doctor/printingpress/render"
	"github.com/pb33f/testify/assert"
	"github.com/pb33f/testify/require"
)

func TestThemeAssetCaseChange(t *testing.T) {
	out := t.TempDir()
	for _, name := range []string{"Studio", "studio"} {
		src := t.TempDir()
		writeGoldenFile(t, src, "theme.yaml", "name: "+name+"\ncss: ["+name+".css]\n")
		writeGoldenFile(t, src, "assets/"+name+".css", name)
		stack, err := render.LoadTheme(src, "")
		require.NoError(t, err)
		_, err = writeThemeAssets(out, stack)
		require.NoError(t, err)
		assert.Equal(t, name, readOutput(t, out, "static/themes/"+name+"/"+name+".css"))
		require.FileExists(t, filepath.Join(out, "static", "themes", name, "icons", "book.svg"))
	}
	before, err := os.Stat(filepath.Join(out, "static/themes/Studio/Studio.css"))
	if err == nil {
		after, err := os.Stat(filepath.Join(out, "static/themes/studio/studio.css"))
		require.NoError(t, err)
		assert.True(t, os.SameFile(before, after))
	} else {
		require.ErrorIs(t, err, os.ErrNotExist)
	}
}

func TestRebuildPrunesOnlyGeneratedAssets(t *testing.T) {
	root := t.TempDir()
	writeGoldenFile(t, root, "openapi.yaml", minimalContentPageSpec())
	for _, name := range []string{"assets/css/one.css", "assets/icons/one.svg", "mark.svg"} {
		writeGoldenFile(t, root, name, "original")
	}
	cfg := aggregateNavigationTestConfig(root, NewMemorySpecStateStore(), nil)
	cfg.SiteKind = ppmodel.SiteKindDocs
	cfg.Brand = &ppmodel.SiteBrand{Logo: "mark.svg"}
	ap, err := CreateAggregatePrintingPressFromPath(root, cfg)
	require.NoError(t, err)
	_, err = ap.PrintHTML()
	require.NoError(t, err)
	out := cfg.OutputDir
	for _, name := range []string{"static/site-css/one.css", "static/site-icons/one.svg", "mark.svg"} {
		assert.Equal(t, "original", readOutput(t, out, name))
	}
	writeGoldenFile(t, out, "static/site-css/user.css", "keep")
	require.NoError(t, os.Remove(filepath.Join(root, "assets/css/one.css")))
	require.NoError(t, os.Remove(filepath.Join(root, "assets/icons/one.svg")))
	ap.config.Brand.Logo = "https://example.org/brand.svg"
	_, err = ap.PrintHTML()
	require.NoError(t, err)
	for _, name := range []string{"static/site-css/one.css", "static/site-icons/one.svg", "mark.svg"} {
		assert.NoFileExists(t, filepath.Join(out, name))
	}
	assert.Equal(t, "keep", readOutput(t, out, "static/site-css/user.css"))
	for _, invalid := range []string{"file:///images/mark.svg", "custom:mark.svg", `C:\mark.svg`} {
		_, err := ap.copyBrandAssets(&ppmodel.SiteBrand{Logo: invalid})
		assert.ErrorContains(t, err, "brand image")
	}
}

func TestSharedRuntimePreservesLocalFiles(t *testing.T) {
	out := t.TempDir()
	writeGoldenFile(t, out, "static/fonts/local.woff", "keep")
	for _, shared := range []string{"", "/shared"} {
		pp, err := CreatePrintingPressFromBytes([]byte(minimalContentPageSpec()), &PrintingPressConfig{OutputDir: out, SharedAssetBaseURL: shared})
		require.NoError(t, err)
		_, err = pp.PrintHTML()
		require.NoError(t, err)
		assert.Equal(t, "keep", readOutput(t, out, "static/fonts/local.woff"))
		js := filepath.Join(out, "static/printing-press.js")
		if shared == "" {
			require.FileExists(t, js)
		} else {
			assert.NoFileExists(t, js)
		}
	}
}

func TestAgentGuideMediaFollowsMarkdown(t *testing.T) {
	for _, combined := range []bool{false, true} {
		t.Run(map[bool]string{false: "markdown", true: "combined"}[combined], func(t *testing.T) {
			root := t.TempDir()
			writeGoldenFile(t, root, "services/notes/openapi.yaml", minimalContentPageSpec())
			for _, dir := range []string{"docs", "services/notes/docs"} {
				writeGoldenFile(t, root, dir+"/start.md", "---\naudience: agents\n---\n# Start\n\n![diagram](diag.svg)")
				writeGoldenFile(t, root, dir+"/diag.svg", "<svg/>")
			}
			cfg := aggregateNavigationTestConfig(root, NewMemorySpecStateStore(), nil)
			cfg.SiteKind = ppmodel.SiteKindDocs
			ap, err := CreateAggregatePrintingPressFromPath(root, cfg)
			require.NoError(t, err)
			_, err = ap.PrintSelectedOutputs(AggregateRenderOptions{HTML: combined, LLM: true})
			require.NoError(t, err)
			var images []string
			for _, dir := range []string{"", ap.plan.discovered[0].OutputSubdir} {
				md := readOutput(t, cfg.OutputDir, path.Join(dir, "start.md"))
				image := hrefOf(t, md, `!\[diagram\]\(([^)]+)\)`)
				images = append(images, path.Join(dir, image))
				assert.Equal(t, "<svg/>", readOutput(t, cfg.OutputDir, path.Join(dir, image)))
			}
			if !combined {
				_, err = ap.PrintHTML()
				require.NoError(t, err)
				for _, name := range images {
					assert.FileExists(t, filepath.Join(cfg.OutputDir, name))
				}
			}
			assert.NoFileExists(t, filepath.Join(cfg.OutputDir, "guides.html"))
			for _, dir := range []string{"docs", "services/notes/docs"} {
				writeGoldenFile(t, root, dir+"/start.md", "---\naudience: agents\n---\n# Start\n\nUpdated.")
			}
			_, err = ap.PrintLLM()
			require.NoError(t, err)
			for _, name := range images {
				assert.NoFileExists(t, filepath.Join(cfg.OutputDir, name))
			}
		})
	}
}

func TestCatalogPageLinkUsesURLPolicy(t *testing.T) {
	assert.Contains(t, catalogNavPageLinkHTML("News", "https://example.org/news?a=1&b=2", false), `href="https://example.org/news?a=1&amp;b=2"`)
	assert.Contains(t, catalogNavPageLinkHTML("News", "invalid\nlink", false), `href="#"`)
}
