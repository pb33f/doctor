// Copyright 2024-2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io
// SPDX-License-Identifier: Apache-2.0

package printingpress

import (
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	ppmodel "github.com/pb33f/doctor/printingpress/model"
	"github.com/pb33f/testify/assert"
	"github.com/pb33f/testify/require"
)

// buildDocsSiteWithAPI builds a docs site with one guide and one API, and
// returns the API's overview and one operation page, from the site root.
func buildDocsSiteWithAPI(t *testing.T, themeName string) (outputDir, overview, operation string) {
	t.Helper()
	root := t.TempDir()
	writeGoldenFile(t, root, "services/trains/openapi.yaml", readGoldenSource(t, "../test_specs/train-travel.yaml"))
	writeGoldenFile(t, root, "docs/guide.md", "---\ntitle: Guide\n---\n# Guide\n")
	catalog, outputDir := buildDocsSiteFixture(t, root, &AggregatePrintingPressConfig{
		SiteKind: ppmodel.SiteKindDocs,
		Title:    "Example Docs",
		Theme:    themeName,
		Brand:    &ppmodel.SiteBrand{HeaderLinks: []*ppmodel.SiteHeaderLink{{Label: "Status", Href: "https://status.example.com"}}},
	})
	overview = catalog.Nav.Tabs[1].Sections[0].Items[0].Href
	entries, err := os.ReadDir(filepath.Join(outputDir, filepath.FromSlash(path.Dir(overview)), "operations"))
	require.NoError(t, err)
	require.NotEmpty(t, entries)
	return outputDir, overview, path.Join(path.Dir(overview), "operations", entries[0].Name())
}

// resolvePageHref resolves a link on a page, as a browser does: from the
// page's <base href> when it has one, else from the page's folder. The result
// is a path from the site root.
func resolvePageHref(page, pagePath, href string) string {
	dir := path.Dir(pagePath)
	if match := regexp.MustCompile(`<base href="([^"]*)"`).FindStringSubmatch(page); match != nil {
		dir = path.Join(dir, match[1])
	}
	return path.Join(dir, href)
}

func hrefOf(t *testing.T, page, pattern string) string {
	t.Helper()
	match := regexp.MustCompile(pattern).FindStringSubmatch(page)
	require.NotNil(t, match, pattern)
	return match[1]
}

func TestDocsSiteAPIPagesCarryTheDocsChrome(t *testing.T) {
	outputDir, overview, operation := buildDocsSiteWithAPI(t, "")

	page := readOutput(t, outputDir, operation)
	home := hrefOf(t, page, `<a class="doc-logo-link" href="([^"]*)">Example Docs</a>`)
	assert.Equal(t, "index.html", resolvePageHref(page, operation, home), "the header is the docs site's, linking to its home")
	assert.Contains(t, page, `<nav class="pp-header-links" aria-label="Links"><a href="https://status.example.com">Status</a></nav>`)
	assert.Contains(t, page, `<pp-nav id="pp-site-nav" class="pp-site-nav" data-pp-preview-hold="true" data-pp-owner="page" data-pp-ssr><pp-slot name="default" data-pp-owner="page">`, "the docs nav sits above the API nav, written as it stays")
	api := hrefOf(t, page, `<a class="nav-page-link active" href="([^"]*)"`)
	assert.Equal(t, overview, resolvePageHref(page, operation, api), "the API is marked in the docs nav on its operation pages")
	assert.Contains(t, page, `pp-caps" href="../../../../../../index.html">Example Docs</a>`, "the breadcrumb starts at the docs home")
	assert.Contains(t, page, `>APIs</a>`)
	assert.Contains(t, page, ` - Example Docs</title>`)
	assert.Contains(t, page, `<button type="button" class="pp-nav-toggle" data-pp-nav-toggle aria-label="Show navigation" aria-expanded="false">`, "narrow screens open the navigation from the header")
	assert.Less(t, strings.Index(page, `id="pp-site-nav"`), strings.Index(page, `id="pp-nav"`))

	root := readOutput(t, outputDir, overview)
	assert.Contains(t, root, `class="pp-breadcrumb"`, "the API overview has the breadcrumb from the docs home")
	assert.Contains(t, root, `pp-caps" href="../../../../../../index.html">Example Docs</a>`)
}

func TestDocsSiteAPIPagesUseTheSimpleLayout(t *testing.T) {
	outputDir, _, operation := buildDocsSiteWithAPI(t, "simple")

	page := readOutput(t, outputDir, operation)
	assert.Contains(t, page, `<body class="simple simple-api"`)
	assert.Contains(t, page, `<nav class="simple-tabs" aria-label="Sections">`)
	assert.Contains(t, page, `class="active" aria-current="true">APIs</a>`, "the APIs tab is the current tab")
	assert.Contains(t, page, `<div class="simple-api-nav"><pp-nav id="pp-nav"`)
	assert.NotContains(t, page, `class="pp-split"`, "simple draws the page, not the engine layout")
	assert.NotContains(t, page, `id="pp-site-nav"`, "simple draws the docs nav itself")
	assert.Contains(t, page, `<input type="checkbox" id="simple-nav-toggle" class="simple-nav-toggle" aria-label="Show pages">`, "narrow screens open the pages from the header, without script")
	assert.Contains(t, page, `<label class="simple-menu-button" for="simple-nav-toggle"`)
}

func TestDocsSiteAPIPagesPutTheBreadcrumbInTheCorporatePageBar(t *testing.T) {
	outputDir, _, operation := buildDocsSiteWithAPI(t, "corporate")
	page := readAggregateFile(t, filepath.Join(outputDir, filepath.FromSlash(operation)))
	bar := page[strings.Index(page, `<header class="corporate-pagebar">`):]
	bar = bar[:strings.Index(bar, "</header>")]
	assert.Contains(t, bar, `<div class="corporate-crumbs corporate-crumbs-engine"><nav class="pp-breadcrumb" aria-label="Breadcrumb">`, "the API breadcrumb is drawn in the page bar")
	assert.Contains(t, bar, `pp-caps" href=`, "with its structural crumbs")
	assert.NotContains(t, bar, `<nav class="corporate-crumbs"`, "in place of the site trail")
}

func TestSiteNavItemActiveMarksAnAPIForItsPages(t *testing.T) {
	service := &ppmodel.SiteNavItem{Kind: ppmodel.SiteNavItemService, Href: "services/x/versions/1/specs/x/index.html"}
	page := &ppmodel.SiteNavItem{Kind: ppmodel.SiteNavItemPage, Href: "guides/a.html"}
	assert.True(t, siteNavItemActive(service, "services/x/versions/1/specs/x/operations/get.html"))
	assert.True(t, siteNavItemActive(service, "services/x/versions/1/specs/x/index.html"))
	assert.False(t, siteNavItemActive(service, "services/y/index.html"))
	assert.True(t, siteNavItemActive(page, "guides/a.html"))
	assert.False(t, siteNavItemActive(page, "guides/a/b.html"))
}

func TestDocsChromeFingerprintFollowsTheNav(t *testing.T) {
	nav := func(title string) *ppmodel.SiteNav {
		return &ppmodel.SiteNav{Tabs: []*ppmodel.SiteNavTab{{Title: title}}}
	}
	docs := &ppmodel.CatalogSite{Kind: ppmodel.SiteKindDocs, Title: "Docs", Nav: nav("Guides")}
	first := docsChromeFingerprint(docs)
	assert.NotEmpty(t, first)
	docs.Nav = nav("Tutorials")
	assert.NotEqual(t, first, docsChromeFingerprint(docs), "a nav change rebuilds the API pages")
	assert.Empty(t, docsChromeFingerprint(&ppmodel.CatalogSite{Kind: ppmodel.SiteKindCatalog, Nav: nav("Guides")}))
}
