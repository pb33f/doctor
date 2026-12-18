// Copyright 2024-2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io
// SPDX-License-Identifier: Apache-2.0

package printingpress

import (
	"path/filepath"
	"strings"
	"testing"

	ppmodel "github.com/pb33f/doctor/printingpress/model"
	"github.com/pb33f/testify/assert"
	"github.com/pb33f/testify/require"
)

// writeDocsTreeFixture lays out a docs site with a home _index.md, two
// top-level folders that share a tab, a nested folder and a draft page.
func writeDocsTreeFixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeGoldenFile(t, root, "docs/_index.md", "---\ntitle: Example Docs Home\ndescription: Everything about Example.\n---\nWelcome to the HOME-MARKER docs.\n")
	writeGoldenFile(t, root, "docs/welcome.md", "---\ntitle: Welcome\norder: 1\n---\n# Welcome\n")
	writeGoldenFile(t, root, "docs/getting-started/_index.md", "---\ntitle: Getting Started\norder: 10\ntab: Guides\ndescription: First steps.\n---\nSECTION-MARKER\n")
	writeGoldenFile(t, root, "docs/getting-started/install.md", "---\ntitle: Install\norder: 1\n---\n# Install\n")
	writeGoldenFile(t, root, "docs/getting-started/configure.md", "---\ntitle: Configure\norder: 2\n---\n# Configure\n")
	writeGoldenFile(t, root, "docs/getting-started/advanced/tuning.md", "---\ntitle: Tuning\n---\n# Tuning\n")
	writeGoldenFile(t, root, "docs/tutorials/_index.md", "---\ntitle: Tutorials\norder: 20\ntab: Guides\n---\n")
	writeGoldenFile(t, root, "docs/tutorials/first-app.md", "---\ntitle: First App\n---\n# First App\n")
	writeGoldenFile(t, root, "docs/reference/glossary.md", "---\ntitle: Glossary\n---\n# Glossary\n")
	writeGoldenFile(t, root, "docs/reference/unfinished.md", "---\ntitle: Unfinished\ndraft: true\n---\n# DRAFT-MARKER\n")
	return root
}

func TestDocsNavSkipsAgentOnlyLandingPages(t *testing.T) {
	root := t.TempDir()
	writeGoldenFile(t, root, "docs/public.md", "---\ntitle: Public\n---\n# Public\n")
	writeGoldenFile(t, root, "docs/machine.md", "---\ntitle: Machine\naudience: agents\n---\n# Machine\n")
	writeGoldenFile(t, root, "docs/entry.md", "---\ntitle: Entry\naudience: agents\n---\n# Entry\n")
	writeGoldenFile(t, root, "docs/nav.yaml", `tabs:
  - title: Guide
    page: entry.md
    sections:
      - title: Start
        page: machine.md
        items:
          - title: Learn
            page: machine.md
            items:
              - page: public.md
`)
	catalog, outputDir := buildDocsSiteFixture(t, root, nil)
	tab := catalog.Nav.Tabs[0]
	assert.Equal(t, "public.html", tab.Href)
	assert.Empty(t, tab.Sections[0].Href)
	assert.Empty(t, tab.Sections[0].Items[0].Href)
	for _, name := range []string{"index.html", "public.html"} {
		assert.NotContains(t, readOutput(t, outputDir, name), "machine.html")
		assert.NotContains(t, readOutput(t, outputDir, name), "entry.html")
	}
	assert.NoFileExists(t, filepath.Join(outputDir, "machine.html"))
	llms := readOutput(t, outputDir, "llms.txt")
	assert.Contains(t, llms, "## [Guide](entry.md)")
	assert.Contains(t, llms, "[Start](machine.md)")
	assert.Contains(t, llms, "[Learn](machine.md)")
	assert.NotContains(t, llms, "More pages")
	assert.Contains(t, readOutput(t, outputDir, "machine.md"), "Machine")
}

func TestDocsFolderNavSkipsAgentOnlyIndexes(t *testing.T) {
	root := t.TempDir()
	for _, dir := range []string{"guides", "guides/start", "guides/start/setup"} {
		writeGoldenFile(t, root, "docs/"+dir+"/_index.md", "---\ntitle: "+dir+"\naudience: agents\n---\n# Notes\n")
	}
	writeGoldenFile(t, root, "docs/guides/start/setup/install.md", "# Install\n")
	catalog, outputDir := buildDocsSiteFixture(t, root, nil)
	tab := catalog.Nav.Tabs[1]
	assert.Equal(t, "guides/start/setup/install.html", tab.Href)
	assert.Empty(t, tab.Sections[0].Href)
	assert.Empty(t, tab.Sections[1].Href)
	assert.Empty(t, tab.Sections[1].Items[0].Href)
	full := readOutput(t, outputDir, "llms-full.txt")
	first := strings.Index(full, "<!-- guides/index.md -->")
	require.GreaterOrEqual(t, first, 0)
	assert.Greater(t, strings.Index(full, "<!-- guides/start/setup/install.md -->"), first)
	index := readOutput(t, outputDir, "index.html")
	llms := readOutput(t, outputDir, "llms.txt")
	for _, dir := range []string{"guides", "guides/start", "guides/start/setup"} {
		assert.NotContains(t, index, dir+"/index.html")
		assert.Contains(t, llms, "]("+dir+"/index.md)")
	}
}

func TestDocsFolderNavTabsSectionsAndGroups(t *testing.T) {
	catalog, outputDir := buildDocsSiteFixture(t, writeDocsTreeFixture(t), nil)
	nav := catalog.Nav
	require.NotNil(t, nav)

	titles := make([]string, 0, len(nav.Tabs))
	for _, tab := range nav.Tabs {
		titles = append(titles, tab.Title)
	}
	assert.Equal(t, []string{"Documentation", "Guides", "Reference"}, titles, "folders naming the same tab share it; untitled folders take their name")

	guides := nav.Tabs[1]
	require.Len(t, guides.Sections, 3, "getting-started pages, its advanced sub-folder, then tutorials")
	assert.Equal(t, "Getting Started", guides.Sections[0].Title)
	assert.Equal(t, "getting-started/index.html", guides.Sections[0].Href, "_index.md is the section landing page")
	assert.Equal(t, "getting-started/index.html", guides.Href)
	require.Len(t, guides.Sections[0].Items, 2)
	assert.Equal(t, "Install", guides.Sections[0].Items[0].Title, "pages keep their front matter order")
	assert.Equal(t, "Configure", guides.Sections[0].Items[1].Title)
	assert.Equal(t, "Advanced", guides.Sections[1].Title)
	require.Len(t, guides.Sections[1].Items, 1)
	assert.Equal(t, "getting-started/advanced/tuning.html", guides.Sections[1].Items[0].Href)
	assert.Equal(t, "Tutorials", guides.Sections[2].Title)

	assert.Equal(t, "Example Docs Home", catalog.HomePage.Title)
	index := readOutput(t, outputDir, "index.html")
	assert.Contains(t, index, "HOME-MARKER", "the top-level _index.md is the home page content")
	assert.NoFileExists(t, filepath.Join(outputDir, "unfinished.html"))
	assert.NoFileExists(t, filepath.Join(outputDir, "reference", "unfinished.html"), "drafts are not built")
	for _, page := range catalog.ContentPages {
		assert.NotEqual(t, "Unfinished", page.Title)
	}
}

func TestDocsSectionLandingPageListsItsPages(t *testing.T) {
	_, outputDir := buildDocsSiteFixture(t, writeDocsTreeFixture(t), nil)
	section := readOutput(t, outputDir, "getting-started/index.html")
	assert.Contains(t, section, "SECTION-MARKER")
	assert.Contains(t, section, `href="install.html"`, "the landing page lists its pages, relative to itself")
	assert.Contains(t, section, `href="configure.html"`)
}

func TestDocsBreadcrumbsAndNeighboursFollowTheTree(t *testing.T) {
	_, outputDir := buildDocsSiteFixture(t, writeDocsTreeFixture(t), nil)
	configure := readOutput(t, outputDir, "getting-started/configure.html")
	assert.Contains(t, configure, "pp-caps\" href=\"../index.html\">Documentation<")
	assert.Contains(t, configure, ">Guides<", "the tab is in the trail")
	assert.Contains(t, configure, ">Getting Started<", "the section is in the trail")
	assert.Contains(t, configure, `rel="prev"`)
	assert.Contains(t, configure, `<a class="pp-neighbour" href="install.html" rel="prev"`, "previous is the page before it in reading order")
	assert.Contains(t, configure, `<a class="pp-neighbour" href="advanced/tuning.html" rel="next"`)

	tuning := readOutput(t, outputDir, "getting-started/advanced/tuning.html")
	assert.Contains(t, tuning, ">Advanced<")
	assert.Contains(t, tuning, `<a class="pp-neighbour" href="../../tutorials/index.html" rel="next"`, "reading order runs on into the next section")

	nav := readOutput(t, outputDir, "getting-started/install.html")
	assert.Contains(t, nav, "<h4>Advanced</h4>", "the nav draws the tree")
	assert.Contains(t, nav, `aria-current="page"`)
}

func TestDocsNavFileReplacesTheFolderNav(t *testing.T) {
	root := writeDocsTreeFixture(t)
	writeGoldenFile(t, root, "services/trains/openapi.yaml", readGoldenSource(t, "../test_specs/train-travel.yaml"))
	writeGoldenFile(t, root, "docs/nav.yaml", `tabs:
  - title: Learn
    sections:
      - title: Start
        page: getting-started/_index.md
        items:
          - page: welcome.md
            title: Hello
          - page: missing.md
          - title: Deeper
            items:
              - page: getting-started/advanced/tuning.md
  - title: Reference
    sections:
      - title: APIs
        items:
          - service: trains
          - service: nope
          - link: https://status.example.com
            title: Status
`)

	catalog, outputDir := buildDocsSiteFixture(t, root, &AggregatePrintingPressConfig{SiteKind: ppmodel.SiteKindDocs})
	nav := catalog.Nav
	require.Len(t, nav.Tabs, 2)
	learn := nav.Tabs[0]
	assert.Equal(t, "Learn", learn.Title)
	require.Len(t, learn.Sections, 1)
	start := learn.Sections[0]
	assert.Equal(t, "getting-started/index.html", start.Href)
	require.Len(t, start.Items, 2, "the missing page is skipped")
	assert.Equal(t, "Hello", start.Items[0].Title, "a nav.yaml title overrides the page label")
	assert.Equal(t, ppmodel.SiteNavItemGroup, start.Items[1].Kind)
	require.Len(t, start.Items[1].Children, 1)

	apis := nav.Tabs[1].Sections[0].Items
	require.Len(t, apis, 2, "the unknown service is skipped")
	assert.Equal(t, ppmodel.SiteNavItemService, apis[0].Kind)
	assert.Equal(t, ppmodel.SiteNavItemLink, apis[1].Kind)
	assert.Equal(t, "https://status.example.com", apis[1].Href)

	welcome := readOutput(t, outputDir, "welcome.html")
	assert.Contains(t, welcome, ">Learn<", "breadcrumbs follow nav.yaml")
	assert.Contains(t, welcome, ">Start<")
	assert.Contains(t, welcome, `href="https://status.example.com"`, "links leave the site as written")
}

func TestDocsNavFileErrorsStopTheBuild(t *testing.T) {
	root := writeDocsTreeFixture(t)
	writeGoldenFile(t, root, "docs/nav.yaml", "tabs:\n  - title: Broken\n    section: []\n")
	for _, configured := range []string{"", filepath.Join(root, "missing.yaml")} {
		ap, err := CreateAggregatePrintingPressFromPath(root, &AggregatePrintingPressConfig{
			OutputDir: t.TempDir(), StateSQLitePath: filepath.Join(t.TempDir(), "state.db"), NavPath: configured,
		})
		require.NoError(t, err)
		_, err = ap.PrintHTML()
		require.ErrorContains(t, err, "reading navigation")
		if configured != "" {
			assert.ErrorContains(t, err, configured)
		} else {
			assert.ErrorContains(t, err, "section")
		}
	}
}

func TestDocsNavFileFromConfiguredPath(t *testing.T) {
	root := writeDocsTreeFixture(t)
	navPath := filepath.Join(t.TempDir(), "site-nav.yaml")
	writeGoldenFile(t, filepath.Dir(navPath), filepath.Base(navPath), "tabs:\n  - title: Only\n    sections:\n      - title: One\n        items:\n          - page: "+filepath.ToSlash(filepath.Join(root, "docs", "welcome.md"))+"\n")

	catalog, _ := buildDocsSiteFixture(t, root, &AggregatePrintingPressConfig{NavPath: navPath})
	require.Len(t, catalog.Nav.Tabs, 1)
	assert.Equal(t, "Only", catalog.Nav.Tabs[0].Title)
	require.Len(t, catalog.Nav.Tabs[0].Sections[0].Items, 1)
	assert.Equal(t, "welcome.html", catalog.Nav.Tabs[0].Sections[0].Items[0].Href)
}

func TestDocsNavHumanTabLanding(t *testing.T) {
	root := t.TempDir()
	writeGoldenFile(t, root, "docs/before.md", "---\ntitle: Before\n---\nBefore.")
	writeGoldenFile(t, root, "docs/start.md", "---\ntitle: Welcome\naudience: humans\n---\nWelcome.")
	writeGoldenFile(t, root, "docs/after.md", "---\ntitle: After\n---\nAfter.")
	writeGoldenFile(t, root, "docs/nav.yaml", "tabs:\n"+
		"  - title: Intro\n    sections:\n      - title: Begin\n        items:\n          - page: before.md\n"+
		"  - title: Learn\n    page: start.md\n    sections:\n      - title: Next\n        items:\n          - page: after.md\n")
	catalog, out := buildDocsSiteFixture(t, root, nil)
	assert.Equal(t, []siteNavTrailStep{{"Before", "before.html"}, {"Learn", "start.html"}, {"After", "after.html"}}, siteNavReadingOrder(catalog.Nav))
	prev, next := siteNavNeighbours(catalog.Nav, "start.html")
	require.NotNil(t, prev)
	require.NotNil(t, next)
	assert.Equal(t, "before.html", prev.Href)
	assert.Equal(t, "after.html", next.Href)
	assert.NotContains(t, readOutput(t, out, "llms.txt"), "start.md")
}

func TestDocsNavRejectsUnsafeLinks(t *testing.T) {
	var warnings []string
	r := &siteNavFileResolver{warn: func(message, context string) { warnings = append(warnings, message) }}
	for _, href := range []string{"https://example.org", "http://example.org", "../help.html", "/support", "mailto:help@example.org", "#"} {
		got := r.items([]siteNavFileItem{{Link: href}})
		require.Len(t, got, 1, href)
		assert.Equal(t, href, got[0].Href)
	}
	require.Empty(t, warnings)
	for _, href := range []string{"javascript:ignored", "data:text/plain,ignored", "\x01http://example.org"} {
		assert.Empty(t, r.items([]siteNavFileItem{{Link: href}}))
	}
	assert.Len(t, warnings, 3)
}
