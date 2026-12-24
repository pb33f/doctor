// Copyright 2024-2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io
// SPDX-License-Identifier: Apache-2.0

package printingpress

import (
	"bytes"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/pb33f/doctor/printingpress/internal/pppaths"
	ppmodel "github.com/pb33f/doctor/printingpress/model"
	"github.com/pb33f/testify/assert"
	"github.com/pb33f/testify/require"
)

// writeURLSite writes a small docs site: a home page, a top-level page, and a
// section with a landing page and one page that links to the others.
func writeURLSite(t *testing.T, root string) {
	t.Helper()
	writeGoldenFile(t, root, "docs/_index.md", "---\ntitle: Home\n---\nStart with [install](install.md).\n")
	writeGoldenFile(t, root, "docs/install.md", "---\ntitle: Install\norder: 1\n---\nSteps.\n")
	writeGoldenFile(t, root, "docs/guides/_index.md", "---\ntitle: Guides\n---\nThe guides.\n")
	writeGoldenFile(t, root, "docs/guides/setup.md", "---\ntitle: Setup\n---\nBack to [install](../install.md#steps), the [guides](_index.md) or [home](../_index.md).\n")
}

func outputExists(outputDir, rel string) bool {
	_, err := os.Stat(filepath.Join(outputDir, filepath.FromSlash(rel)))
	return err == nil
}

// A docs site writes each page as the index of a folder of its own name, with
// its Markdown beside it. Opened from disk, its links name index.html.
func TestDocsSiteWritesDirectoryURLsByDefault(t *testing.T) {
	root := t.TempDir()
	writeURLSite(t, root)

	catalog, outputDir := buildDocsSiteFixture(t, root, &AggregatePrintingPressConfig{URLs: SiteURLsDirectory})

	for _, file := range []string{"index.html", "install/index.html", "install/index.md", "guides/index.html", "guides/setup/index.html", "guides/setup/index.md"} {
		assert.True(t, outputExists(outputDir, file), file)
	}
	for _, file := range []string{"install.html", "install.md", "guides/setup.html"} {
		assert.False(t, outputExists(outputDir, file), file)
	}
	var setup *ppmodel.ContentPage
	for _, page := range catalog.ContentPages {
		if page.Title == "Setup" {
			setup = page
		}
	}
	require.NotNil(t, setup)
	assert.True(t, setup.DirectoryIndex)
	assert.Equal(t, "guides/setup/index.html", setup.Href)

	html := readOutput(t, outputDir, "guides/setup/index.html")
	assert.Contains(t, html, `href="../../install/index.html#steps"`)
	assert.Contains(t, html, `href="../../guides/index.html"`)
	assert.Contains(t, html, `href="../../index.html"`)
	assert.NotContains(t, html, `rel="canonical"`)
	assert.Contains(t, readOutput(t, outputDir, "llms.txt"), "(guides/setup/index.md)")
	assert.False(t, outputExists(outputDir, "sitemap.xml"), "no sitemap without a site address")
}

// The default needs no setting: a docs site with no URLs value is the same.
func TestDocsSiteDirectoryURLsNeedNoSetting(t *testing.T) {
	root, out := t.TempDir(), t.TempDir()
	writeURLSite(t, root)
	ap, err := CreateAggregatePrintingPressFromPath(root, &AggregatePrintingPressConfig{OutputDir: out, StateStore: NewMemorySpecStateStore()})
	require.NoError(t, err)
	_, err = ap.PrintSelectedOutputs(AggregateRenderOptions{HTML: true, LLM: true})
	require.NoError(t, err)
	assert.True(t, outputExists(out, "guides/setup/index.html"))
	assert.False(t, outputExists(out, "guides/setup.html"))
}

// A served site links a folder's index as the folder: in page content, the
// navigation, the breadcrumb and the home link.
func TestDocsSiteServedLinksNameTheFolder(t *testing.T) {
	root := t.TempDir()
	writeURLSite(t, root)

	_, outputDir := buildDocsSiteFixture(t, root, &AggregatePrintingPressConfig{URLs: SiteURLsDirectory, AssetMode: HTMLAssetModeServed})

	setup := readOutput(t, outputDir, "guides/setup/index.html")
	assert.Contains(t, setup, `href="../../install/#steps"`)
	assert.Contains(t, setup, `href="../../guides/"`)
	assert.Contains(t, setup, `href="../../"`)
	assert.NotContains(t, setup, `index.html"`, "no link names index.html")

	home := readOutput(t, outputDir, "index.html")
	assert.Contains(t, home, `href="install/"`)
	assert.Contains(t, home, `href="./"`, "the home link from the home page")
	assert.NotContains(t, home, `index.html"`)
}

// A slug that ends in a slash is a folder index on a site that writes files,
// and a slug that ends in .html is a file on a site that writes folders. A
// slug that already names an index is left as it is.
func TestContentSlugNamesItsOwnForm(t *testing.T) {
	root := t.TempDir()
	writeGoldenFile(t, root, "docs/_index.md", "---\ntitle: Home\n---\nHome.\n")
	writeGoldenFile(t, root, "docs/features/governance-rules.md", "---\ntitle: Governance\nslug: features/governance/\n---\nRules. See [owasp](owasp.md).\n")
	writeGoldenFile(t, root, "docs/features/owasp.md", "---\ntitle: OWASP\nslug: features/governance/owasp\n---\nSub page.\n")
	writeGoldenFile(t, root, "docs/features/plain.md", "---\ntitle: Plain\n---\nPlain.\n")

	_, files := buildDocsSiteFixture(t, root, &AggregatePrintingPressConfig{URLs: SiteURLsFile})
	assert.True(t, outputExists(files, "features/governance/index.html"))
	assert.True(t, outputExists(files, "features/governance/owasp.html"))
	assert.True(t, outputExists(files, "features/plain.html"))
	assert.Contains(t, readOutput(t, files, "features/governance/index.html"), `href="../../features/governance/owasp.html"`)

	writeGoldenFile(t, root, "docs/features/plain.md", "---\ntitle: Plain\nslug: features/plain.html\n---\nPlain.\n")
	writeGoldenFile(t, root, "docs/features/quality.md", "---\ntitle: Quality\nslug: features/quality/index\n---\nQuality.\n")
	_, folders := buildDocsSiteFixture(t, root, &AggregatePrintingPressConfig{URLs: SiteURLsDirectory})
	assert.True(t, outputExists(folders, "features/governance/index.html"))
	assert.True(t, outputExists(folders, "features/governance/owasp/index.html"))
	assert.True(t, outputExists(folders, "features/plain.html"))
	assert.False(t, outputExists(folders, "features/plain/index.html"))
	assert.True(t, outputExists(folders, "features/quality/index.html"))
	assert.False(t, outputExists(folders, "features/quality/index/index.html"))
}

// A page cannot take the index of a folder that already has one. It is
// written as a file, with a warning.
func TestDirectoryURLKeepsAFoldersOwnIndex(t *testing.T) {
	root := t.TempDir()
	writeGoldenFile(t, root, "docs/_index.md", "---\ntitle: Home\n---\nHome.\n")
	writeGoldenFile(t, root, "docs/topics/_index.md", "---\ntitle: A topics landing\norder: 1\n---\nLanding.\n")
	writeGoldenFile(t, root, "docs/other.md", "---\ntitle: Other\nslug: topics\norder: 2\n---\nOther.\n")

	var logs bytes.Buffer
	config := &AggregatePrintingPressConfig{URLs: SiteURLsDirectory, Logger: slog.New(slog.NewTextHandler(&logs, nil))}
	_, outputDir := buildDocsSiteFixture(t, root, config)

	assert.Contains(t, readOutput(t, outputDir, "topics/index.html"), "Landing.")
	assert.Contains(t, readOutput(t, outputDir, "topics.html"), "Other.")
	assert.Contains(t, logs.String(), "folder already has an index page")
}

// The landing page keeps the folder even when the other page sorts first.
func TestDirectoryURLLeavesASectionItsLandingPage(t *testing.T) {
	root := t.TempDir()
	writeGoldenFile(t, root, "docs/_index.md", "---\ntitle: Home\n---\nHome.\n")
	writeGoldenFile(t, root, "docs/setup.md", "---\ntitle: Setup\n---\nThe page.\n")
	writeGoldenFile(t, root, "docs/setup/_index.md", "---\ntitle: Setup\n---\nThe landing.\n")

	_, outputDir := buildDocsSiteFixture(t, root, &AggregatePrintingPressConfig{URLs: SiteURLsDirectory})

	assert.Contains(t, readOutput(t, outputDir, "setup/index.html"), "The landing.")
	assert.Contains(t, readOutput(t, outputDir, "setup.html"), "The page.")
	assert.False(t, outputExists(outputDir, "setup/index-2/index.html"))
}

// A site that drops its address drops its sitemap on the next build.
func TestDocsSiteRemovesAStaleSitemap(t *testing.T) {
	root, out, state := t.TempDir(), t.TempDir(), filepath.Join(t.TempDir(), "state.db")
	writeURLSite(t, root)
	for _, siteURL := range []string{"https://docs.example.com", ""} {
		ap, err := CreateAggregatePrintingPressFromPath(root, &AggregatePrintingPressConfig{OutputDir: out, StateSQLitePath: state, SiteURL: siteURL})
		require.NoError(t, err)
		_, err = ap.PrintSelectedOutputs(AggregateRenderOptions{HTML: true, LLM: true})
		require.NoError(t, err)
		assert.Equal(t, siteURL != "", outputExists(out, "sitemap.xml"), siteURL)
	}
}

// A README beside a docs site is not a page of it. One in the docs folder is.
func TestDocsSiteLeavesTheProjectReadmeOut(t *testing.T) {
	root := t.TempDir()
	writeGoldenFile(t, root, "docs/_index.md", "---\ntitle: Home\n---\nHome.\n")
	writeGoldenFile(t, root, "README.md", "# Project notes\n\nNot for readers.\n")
	writeGoldenFile(t, root, "docs/readme.md", "---\ntitle: Read me first\n---\nFor readers.\n")

	_, outputDir := buildDocsSiteFixture(t, root, &AggregatePrintingPressConfig{URLs: SiteURLsDirectory})

	assert.True(t, outputExists(outputDir, "readme/index.html"))
	assert.Contains(t, readOutput(t, outputDir, "readme/index.html"), "For readers.")
	assert.NotContains(t, readOutput(t, outputDir, "llms-full.txt"), "Not for readers.")
}

// With a site address, a build writes sitemap.xml and a canonical link on
// each page, both with the address a visitor types.
func TestDocsSiteAddressWritesSitemapAndCanonicalLinks(t *testing.T) {
	root := t.TempDir()
	writeURLSite(t, root)

	_, outputDir := buildDocsSiteFixture(t, root, &AggregatePrintingPressConfig{URLs: SiteURLsDirectory, SiteURL: "https://docs.example.com"})

	sitemap := readOutput(t, outputDir, "sitemap.xml")
	assert.Contains(t, sitemap, `<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">`)
	for _, loc := range []string{"https://docs.example.com/", "https://docs.example.com/install/", "https://docs.example.com/guides/", "https://docs.example.com/guides/setup/"} {
		assert.Contains(t, sitemap, "<loc>"+loc+"</loc>")
	}
	assert.NotContains(t, sitemap, "index.html")
	assert.Contains(t, readOutput(t, outputDir, "guides/setup/index.html"), `<link rel="canonical" href="https://docs.example.com/guides/setup/">`)
	assert.Contains(t, readOutput(t, outputDir, "index.html"), `<link rel="canonical" href="https://docs.example.com/">`)

	_, files := buildDocsSiteFixture(t, root, &AggregatePrintingPressConfig{URLs: SiteURLsFile, SiteURL: "https://docs.example.com/"})
	assert.Contains(t, readOutput(t, files, "sitemap.xml"), "<loc>https://docs.example.com/guides/setup.html</loc>")
}

// A layout reaches a page by its source file with .Site.Link, and knows its
// own address and source.
func TestLayoutLinksPagesBySourceFile(t *testing.T) {
	root := t.TempDir()
	writeURLSite(t, root)
	writeGoldenFile(t, root, "docs/install.md", "---\ntitle: Install\nlayout: plain\n---\nSteps.\n")
	writeGoldenFile(t, root, "docs/guides/setup.md", "---\ntitle: Setup\nlayout: plain\n---\nSetup.\n")
	writeGoldenFile(t, root, "layouts/plain.html", `<html><body data-url="{{.Page.URL}}" data-source="{{.Page.Source}}"><a class="home" href="{{.Page.HomeHref}}">home</a><a class="install" href="{{.Site.Link "install.md"}}">install</a><a class="guides" href="{{.Site.Link "guides/_index.md"}}">guides</a><i class="missing">{{.Site.Link "nowhere.md"}}</i>{{.Page.Body}}</body></html>`)

	_, served := buildDocsSiteFixture(t, root, &AggregatePrintingPressConfig{URLs: SiteURLsDirectory, AssetMode: HTMLAssetModeServed})
	setup := readOutput(t, served, "guides/setup/index.html")
	assert.Contains(t, setup, `data-url="guides/setup/" data-source="guides/setup.md"`)
	assert.Contains(t, setup, `<a class="home" href="../../">`)
	assert.Contains(t, setup, `<a class="install" href="../../install/">`)
	assert.Contains(t, setup, `<a class="guides" href="../">`)
	assert.Contains(t, setup, `<i class="missing"></i>`)
	assert.Contains(t, readOutput(t, served, "install/index.html"), `<a class="install" href="./">`)

	_, portable := buildDocsSiteFixture(t, root, &AggregatePrintingPressConfig{URLs: SiteURLsDirectory})
	assert.Contains(t, readOutput(t, portable, "guides/setup/index.html"), `<a class="install" href="../../install/index.html">`)
}

func TestSiteURLSettingsAreChecked(t *testing.T) {
	root := t.TempDir()
	writeURLSite(t, root)
	for name, config := range map[string]*AggregatePrintingPressConfig{
		"urls":        {URLs: "pretty"},
		"relative":    {SiteURL: "/docs"},
		"scheme":      {SiteURL: "ftp://docs.example.com"},
		"query":       {SiteURL: "https://docs.example.com/?a=b"},
		"empty query": {SiteURL: "https://docs.example.com?"},
		"user":        {SiteURL: "https://me@docs.example.com"},
	} {
		config.OutputDir = t.TempDir()
		config.StateStore = NewMemorySpecStateStore()
		_, err := CreateAggregatePrintingPressFromPath(root, config)
		assert.Error(t, err, name)
	}
}

func TestDirectoryLink(t *testing.T) {
	for href, want := range map[string]string{
		"index.html":              "./",
		"../index.html":           "../",
		"guides/index.html":       "guides/",
		"../../guides/index.html": "../../guides/",
		"guides/setup.html":       "guides/setup.html",
		"guides/myindex.html":     "guides/myindex.html",
		"":                        "",
	} {
		assert.Equal(t, want, pppaths.DirectoryLink(href), href)
	}
}
