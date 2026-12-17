// Copyright 2024-2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io
// SPDX-License-Identifier: Apache-2.0

package printingpress

import (
	"bytes"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	ppmodel "github.com/pb33f/doctor/printingpress/model"
	"github.com/pb33f/testify/assert"
	"github.com/pb33f/testify/require"
)

// Collect the same page model as a docs build without writing the theme's
// static assets or collecting the guides a second time.
func guideModel(t *testing.T, root string) ([]*ppmodel.ContentPage, string) {
	t.Helper()
	var logs bytes.Buffer
	pp := &PrintingPress{
		engineConfig: &pressEngineConfig{
			ContentDiscoveryEnabled: true,
			ContentBasePath:         root,
			Logger:                  slog.New(slog.NewTextHandler(&logs, nil)),
		},
		site: &ppmodel.Site{SiteLayouts: filepath.Join(root, "layouts")},
	}
	pages, _ := pp.resolveContentPagesForSite(true)
	return pages, logs.String()
}

func TestGuideAudienceAndLiteralExamples(t *testing.T) {
	root := t.TempDir()
	writeGoldenFile(t, root, "docs/_partials/note.md", "Reusable note.\n")
	sample := "````md\n```\n{{< partial \"note.md\" >}}\n{{< agents >}}SAMPLE{{< /agents >}}\n[Next](next.md)\n\n\n````"
	body := "---\ntitle: Guide\n---\n" +
		"{{< agents >}}\nAgent instructions\n\n```sh\nexample status\n```\n{{< /agents >}}\n" +
		"{{< humans >}}\nReader instructions\n\n~~~text\nExample screen\n~~~\n{{< /humans >}}\n\n" +
		"`{{< partial 'note.md' >}}` and `{{< agents >}}literal{{< /agents >}}` and `{{< callout >}}`\n\n" +
		"    {{< partial note.md >}}\n    {{< callout >}}\n\n" +
		sample + "\n\n{{< partial 'note.md' >}}\n{{< partial note.md >}}\n{{< partial \"note.md\" />}}\n"
	writeGoldenFile(t, root, "docs/guide.md", body)
	pages, logs := guideModel(t, root)
	require.Empty(t, logs)
	page := requireContentPage(t, pages, "guide")
	assert.Contains(t, page.Markdown, "Agent instructions")
	assert.Contains(t, page.Markdown, "example status")
	assert.NotContains(t, page.Markdown, "Reader instructions")
	assert.NotContains(t, page.Markdown, "Example screen")
	assert.Contains(t, page.Markdown, sample)
	assert.NotContains(t, page.BodyHTML, "Agent instructions")
	assert.NotContains(t, page.BodyHTML, "example")
	assert.Contains(t, page.BodyHTML, "Reader instructions")
	assert.Contains(t, page.BodyHTML, "Example screen")
	assert.NotContains(t, page.BodyHTML, "<aside")
	for _, text := range []string{page.Markdown, page.BodyHTML} {
		assert.Equal(t, 3, strings.Count(text, "Reusable note."), text)
		assert.Contains(t, text, "literal")
		assert.Contains(t, text, "SAMPLE")
	}
}

func TestGuideInvalidFrontMatterIsSkipped(t *testing.T) {
	root := t.TempDir()
	for name, meta := range map[string]string{
		"invalid":          "title: Two: parts\ndraft: true",
		"mistyped":         "draft: true\naudience: agents\norder: early",
		"bom":              "draft: true",
		"unknown-audience": "audience: machines",
	} {
		writeGoldenFile(t, root, "docs/"+name+".md", "\ufeff--- \n"+meta+"\n---\nExcluded.\n")
	}
	writeGoldenFile(t, root, "docs/incomplete.md", "---\ndraft: true\nExcluded.")
	writeGoldenFile(t, root, "docs/visible.md", "---\nhidden: false\n---\nVisible.")
	writeGoldenFile(t, root, "docs/new-fields.md", "---\nfuture: value\n---\nVisible.")
	pages, logs := guideModel(t, root)
	require.Len(t, pages, 2)
	for _, page := range pages {
		assert.Contains(t, page.BodyHTML, "Visible.")
		assert.NotContains(t, page.BodyHTML, "hidden:")
		assert.NotContains(t, page.Markdown, "future:")
	}
	assert.Contains(t, logs, "skipping page")
}

func TestGuideShortcodesRespectMarkdownStructure(t *testing.T) {
	root := t.TempDir()
	writeGoldenFile(t, root, "shortcodes/kbd.html", `<kbd>{{.Inner}}</kbd>`)
	writeGoldenFile(t, root, "docs/a.png", "image")
	writeGoldenFile(t, root, "docs/intro.md", "---\ntitle: Intro\n---\n"+
		"1. First\n\n   {{< callout >}}\n   Note.\n   {{< /callout >}}\n\n2. Second\n\n"+
		"- Parent\n  - Child\n\n    {{< callout >}}\n    Deep note.\n    {{< /callout >}}\n\n"+
		"> Quote\n> {{< callout >}}\n> Quoted note.\n> {{< /callout >}}\n\n"+
		"## {{< icon 'rocket' >}} Getting started\n\n"+
		"Press {{< kbd >}}**Ctrl**{{< /kbd >}} now.\n\n"+
		"![{{< icon 'rocket' >}}](a.png)\n\n"+
		"{{< code-group >}}\n~~~txt title=Demo\nhello\n~~~\n````txt\n```\nmore\n````\n{{< /code-group >}}")
	pages, logs := guideModel(t, root)
	require.Empty(t, logs)
	page := requireContentPage(t, pages, "intro")
	html := page.BodyHTML
	assert.Equal(t, 1, strings.Count(html, "<ol"), html)
	assert.Regexp(t, `(?s)<li>\s*<p>First</p>\s*<aside[^>]*>.*?<p>Note\.</p>.*?</aside>\s*</li>`, html)
	assert.Regexp(t, `(?s)<li>\s*<p>Child</p>\s*<aside[^>]*>.*?<p>Deep note\.</p>.*?</aside>\s*</li>`, html)
	assert.Regexp(t, `(?s)<blockquote>\s*<p>Quote</p>\s*<aside[^>]*>.*?<p>Quoted note\.</p>.*?</aside>\s*</blockquote>`, html)
	assert.Contains(t, html, `id="getting-started"`)
	assert.Contains(t, html, "<p>Press <kbd><strong>Ctrl</strong></kbd> now.</p>")
	assert.Contains(t, html, `alt=""`)
	assert.NotContains(t, html, "pp-sc-")
	assert.Equal(t, 2, strings.Count(html, `class="pp-tabs-label"`))
	assert.Contains(t, html, ">Demo</label>")
	assert.Contains(t, html, "more")
	assert.Contains(t, page.Markdown, "   > **Note:** Deep note.")
}

func TestGuideStandaloneChildrenAndLinks(t *testing.T) {
	root := t.TempDir()
	writeGoldenFile(t, root, "docs/setup/a.md", `---
title: Article
---
{{< card title="Solo" href=b.md >}}
{{< item title="Question" open >}}Answer{{< /item >}}
{{< item title="Closed" open=false >}}Quiet{{< /item >}}
{{< step title="First" >}}Do this.{{< /step >}}
{{< tab title="Config" >}}Options.{{< /tab >}}
{{< card-plain title="Plain" href="b.md?x=1#anchor" >}}

[See][ref] ![An image][img]

[ref]: b.md "title"
[img]: my%20pic.png?v=2

[Other](b.md?x=1#anchor)

<img alt='Raw' src='my%20pic.png?t=1'>

`+"\n`[code](b.md)`\n\n    [indented](b.md)\n")
	writeGoldenFile(t, root, "docs/setup/b.md", "---\ntitle: Other\nslug: getting-started\n---\nThere.")
	writeGoldenFile(t, root, "docs/setup/my pic.png", "image")
	pages, logs := guideModel(t, root)
	require.Empty(t, logs)
	page := requireContentPage(t, pages, "setup/a")
	require.Len(t, page.Assets, 1)
	for _, fragment := range []string{"[Solo](../getting-started.md)", "**Question**", "Answer", "**Closed**", "**First**", "**Config**", "[Plain](../getting-started.md?x=1#anchor)",
		`[ref]: ../getting-started.md "title"`, "[img]: ../assets/docs/setup/a/my-pic.png?v=2", "[Other](../getting-started.md?x=1#anchor)", "`[code](b.md)`", "    [indented](b.md)"} {
		assert.Contains(t, page.Markdown, fragment)
	}
	for _, output := range []string{page.BodyHTML, page.Markdown} {
		assert.Contains(t, output, `src="../assets/docs/setup/a/my-pic.png?t=1"`)
	}
	assert.Contains(t, page.BodyHTML, `href="../getting-started.html?x=1#anchor"`)
	assert.Contains(t, page.BodyHTML, `src="../assets/docs/setup/a/my-pic.png?v=2"`)
	assert.Contains(t, page.BodyHTML, `class="pp-accordion-item" open><summary>Question`)
	assert.Contains(t, page.BodyHTML, `class="pp-accordion-item"><summary>Closed`)
}

func TestGuideShortcodeWarningsUseFileLinesOnce(t *testing.T) {
	root := t.TempDir()
	writeGoldenFile(t, root, "docs/_partials/note.md", "---\naudience: agents\n---\nOne\nTwo\n")
	writeGoldenFile(t, root, "docs/_partials/a.md", "---\ntitle: Piece\n---\nFirst\n\n~~~figure\nbad\n~~~\nEnd\n")
	writeGoldenFile(t, root, "docs/guide.md", "---\ntitle: Guide\n---\n{{< partial note.md >}}\n{{< partial a.md >}}\n\n{{< agents >}}\nCLI\n{{< /agents >}}\n\n{{< callout >}}\n{{< callout >}}\n```figure\nbad\n```\n{{< /callout >}}\n{{< /callout >}}")
	_, logs := guideModel(t, root)
	assert.Equal(t, 2, strings.Count(logs, "shortcode body is not valid JSON"), logs)
	assert.Contains(t, logs, "a.md:6 (figure)")
	assert.Contains(t, logs, "guide.md:13 (figure)")
}

func TestGuideMediaStreamsOncePerPage(t *testing.T) {
	root := t.TempDir()
	writeGoldenFile(t, root, "docs/demo.mp4", "sample video")
	writeGoldenFile(t, root, "docs/guide.md", "---\ntitle: Guide\n---\n{{< video src=demo.mp4 >}}\n\n[Video](demo.mp4?v=1)")
	pages, _ := guideModel(t, root)
	page := requireContentPage(t, pages, "guide")
	require.Len(t, page.Assets, 1)
	asset := page.Assets[0]
	assert.Nil(t, asset.Data, "local media must not be retained by the model")
	require.NotEmpty(t, asset.SourcePath)
	h1 := aggregateContentAssetFingerprint(asset)
	out := t.TempDir()
	files, err := writeContentPageAssets(out, page)
	require.NoError(t, err)
	require.Len(t, files, 1)
	assert.Equal(t, "sample video", readOutput(t, out, asset.Href))
	require.NoError(t, os.WriteFile(asset.SourcePath, []byte("edited video"), 0o644))
	assert.NotEqual(t, h1, aggregateContentAssetFingerprint(asset))
	require.NoError(t, os.Remove(asset.SourcePath))
	_, err = writeContentPageAssets(out, page)
	require.Error(t, err)
	assert.Equal(t, "sample video", readOutput(t, out, asset.Href), "a failed copy must not truncate the previous complete file")
}

func TestGuideRoutesPreserveUnicodeAndDisambiguateCollisions(t *testing.T) {
	root := t.TempDir()
	writeGoldenFile(t, root, "docs/日本語/導入.md", "---\ntitle: 入門\n---\n[More](概要.md)")
	writeGoldenFile(t, root, "docs/日本語/概要.md", "---\ntitle: 概要\n---\nOverview.")
	writeGoldenFile(t, root, "docs/über uns.md", "---\ntitle: Über uns\n---\nHello.")
	writeGoldenFile(t, root, "docs/one.md", "---\ntitle: Second\nslug: same\n---\nSecond.")
	writeGoldenFile(t, root, "docs/two.md", "---\ntitle: First\nslug: same\n---\nFirst.")
	pages, _ := guideModel(t, root)
	require.Len(t, pages, 5)
	intro := requireContentPage(t, pages, "日本語/導入")
	requireContentPage(t, pages, "日本語/概要")
	requireContentPage(t, pages, "über-uns")
	assert.Equal(t, "First", requireContentPage(t, pages, "same").Title)
	assert.Equal(t, "Second", requireContentPage(t, pages, "same-2").Title)
	href := "../" + url.PathEscape("日本語") + "/" + url.PathEscape("概要")
	assert.Contains(t, intro.BodyHTML, `href="`+href+".html\"")
	assert.Contains(t, intro.Markdown, "[More]("+href+".md)")
}

func TestGuideSingleSpecHomeAndReservedNames(t *testing.T) {
	root := t.TempDir()
	writeGoldenFile(t, root, "AGENTS.md", "Repository instructions")
	writeGoldenFile(t, root, "docs/_index.md", "---\ntitle: Guide home\n---\nGuide landing.")
	writeGoldenFile(t, root, "docs/start.md", "[From the beginning](_index.md)")
	writeGoldenFile(t, root, "docs/agents.md", "Must not replace agent instructions.")
	writeGoldenFile(t, root, "docs/overview.md", "Must not replace overview.")
	pp, err := CreatePrintingPressFromBytes([]byte(minimalContentPageSpec()), &PrintingPressConfig{
		BasePath: root, SpecPath: filepath.Join(root, "openapi.yaml"), OutputDir: t.TempDir(), EnableContentPages: true,
	})
	require.NoError(t, err)
	site, err := pp.PressModel()
	require.NoError(t, err)
	require.Len(t, site.ContentPages, 2)
	start := requireContentPage(t, site.ContentPages, "start")
	assert.Contains(t, start.BodyHTML, `href="home.html"`)
	assert.Contains(t, start.Markdown, "(home.md)")
	_, err = pp.PrintLLM()
	require.NoError(t, err)
	_, err = pp.PrintHTML()
	require.NoError(t, err)
	assert.Contains(t, readOutput(t, site.OutputDir, "home.md"), "Guide landing.")
	assert.Contains(t, readOutput(t, site.OutputDir, "home.html"), "Guide landing.")
	for _, file := range []string{"overview.md", "AGENTS.md", "llms.txt", "llms-full.txt"} {
		text := readOutput(t, site.OutputDir, file)
		assert.NotContains(t, text, "Must not replace")
		assert.NotContains(t, text, "Repository instructions")
	}
	assert.True(t, isReservedContentSlug("AGENTS"))
	assert.True(t, isReservedContentSlug("Overview"))
	assert.False(t, isReservedContentSlug("topics/overview"))
}

func TestGuideHomeAudienceAndAgentLinks(t *testing.T) {
	root := t.TempDir()
	writeGoldenFile(t, root, "docs/_index.md", "---\ntitle: Machine home\naudience: agents\ndescription: For scripts.\n---\nAgent home text.")
	writeGoldenFile(t, root, "docs/start.md", "---\ntitle: Public\n---\nStart.")
	catalog, out := buildDocsSiteFixture(t, root, nil)
	require.NotNil(t, catalog.HomePage)
	assert.Empty(t, catalog.HomePage.Href)
	assert.Empty(t, catalog.HomePage.BodyHTML)
	assert.Contains(t, readOutput(t, out, "index.md"), "Agent home text.")
	for _, marker := range []string{"Machine home", "For scripts.", "Agent home text.", "index.md"} {
		assert.NotContains(t, readOutput(t, out, "index.html"), marker)
	}
	for _, file := range []string{"llms.txt", "AGENTS.md"} {
		assert.Contains(t, readOutput(t, out, file), "[Machine home](index.md)")
	}
	writeGoldenFile(t, root, "docs/_index.md", "---\ntitle: Guide home\naudience: humans\nhidden: true\n---\nReader home.")
	pages, _ := guideModel(t, root)
	home := requireContentPage(t, pages, "")
	assert.True(t, home.Hidden)
	assert.Empty(t, home.Markdown)
	assert.Empty(t, home.MarkdownHref)
	assert.Contains(t, home.BodyHTML, "Reader home.")
}

func TestGuideHomeAssetsAndAgentsOnlySections(t *testing.T) {
	root := t.TempDir()
	writeGoldenFile(t, root, "docs/_index.md", "---\ntitle: Welcome\n---\n![Logo](logo.png)\n\n{{< figure src=hero.png >}}\n[Deck](deck.pdf)")
	for _, file := range []string{"logo.png", "hero.png", "deck.pdf"} {
		writeGoldenFile(t, root, "docs/"+file, file)
	}
	writeGoldenFile(t, root, "docs/guide/intro.md", "---\ntitle: Introduction\n---\n[Machine notes](bots/rules.md)")
	writeGoldenFile(t, root, "docs/guide/bots/rules.md", "---\ntitle: Machine rules\naudience: agents\n---\nRules.")
	writeGoldenFile(t, root, "docs/robots/only.md", "---\ntitle: Scripts\naudience: agents\n---\nRun.")
	writeGoldenFile(t, root, "docs/guide/details/public.md", "---\ntitle: More\n---\nMore.")
	writeGoldenFile(t, root, "docs/guide/details/private/script.md", "---\ntitle: Extra scripts\naudience: agents\n---\nRun more.")
	writeGoldenFile(t, root, "docs/apis/intro.md", "---\ntitle: APIs guide\n---\nAbout.")
	var logs bytes.Buffer
	catalog, out := buildDocsSiteFixture(t, root, &AggregatePrintingPressConfig{Logger: slog.New(slog.NewTextHandler(&logs, nil))})
	for _, file := range []string{"logo.png", "hero.png", "deck.pdf"} {
		assert.Equal(t, file, readOutput(t, out, "assets/docs/"+file))
	}
	assert.Contains(t, logs.String(), "links to an agents-only page")
	assert.Empty(t, requireContentPage(t, catalog.ContentPages, "robots/only").Href)
	for _, name := range []string{"index.html", "guide/intro.html"} {
		html := readOutput(t, out, name)
		for _, value := range []string{"Bots", "Robots", "Private", "rules.html", "only.html", "<ul class=\"nav-pages-list\"></ul>"} {
			assert.NotContains(t, html, value)
		}
	}
	assert.Contains(t, readOutput(t, out, "index.html"), `href="apis/intro.html"`)
	assert.Contains(t, readOutput(t, out, "guide/intro.md"), "bots/rules.md")
	nav := siteNavView(catalog.Nav, "index.html", ".")
	require.Len(t, nav.Tabs, 3)
	require.Len(t, nav.Tabs[2].Sections, 2)
	require.Len(t, nav.Tabs[2].Sections[1].Items, 1)
	for _, name := range []string{"llms.txt", "AGENTS.md"} {
		index := readOutput(t, out, name)
		assert.Contains(t, index, "[Welcome](index.md)")
		assert.Contains(t, index, "[APIs guide](apis/intro.md)")
		assert.Contains(t, index, "[Scripts](robots/only.md)")
		assert.Contains(t, index, "[Machine rules](guide/bots/rules.md)")
		assert.NotContains(t, index, "## More pages")
	}
}

func TestGuideFolderTabsAndNavOmissions(t *testing.T) {
	root := t.TempDir()
	for _, dir := range []string{"a", "b"} {
		writeGoldenFile(t, root, "docs/"+dir+"/_index.md", "---\ntitle: Same\n---\nFolder.")
	}
	writeGoldenFile(t, root, "docs/hidden.md", "---\nhidden: true\n---\nHidden.")
	pages, _ := guideModel(t, root)
	catalog := &ppmodel.CatalogSite{Kind: ppmodel.SiteKindDocs, ContentPages: pages}
	nav := buildDocsFolderNav(catalog)
	require.Len(t, nav.Tabs, 3)
	assert.Equal(t, "a", nav.Tabs[1].Slug)
	assert.Equal(t, "b", nav.Tabs[2].Slug)
	writeGoldenFile(t, root, "docs/nav.yaml", "tabs:\n  - title: Custom\n    sections:\n      - title: Start\n        page: a/_index.md\n")
	var logs bytes.Buffer
	ap := &AggregatePrintingPress{config: &AggregatePrintingPressConfig{ScanRoot: root, Logger: slog.New(slog.NewTextHandler(&logs, nil))}}
	_, err := ap.buildNav(catalog)
	require.NoError(t, err)
	assert.Equal(t, 1, strings.Count(logs.String(), "missing from nav.yaml"))
	assert.Contains(t, logs.String(), filepath.Join("b", "_index.md"))
	assert.NotContains(t, logs.String(), "hidden.md")
}

func TestGuideGeneratedAgentIndexAndMarkdownOnlyMedia(t *testing.T) {
	root := t.TempDir()
	writeGoldenFile(t, root, "AGENTS.md", "Local instructions")
	writeGoldenFile(t, root, "docs/_index.md", "---\ntitle: Welcome\n---\n[Instructions](AGENTS.md)\n\n![Logo](logo.png)")
	writeGoldenFile(t, root, "docs/guide/cli.md", "---\ntitle: CLI\naudience: agents\n---\n[Instructions](../AGENTS.md#start)\n\n[Manual](manual.pdf)")
	writeGoldenFile(t, root, "docs/guide/manual.pdf", "Manual")
	writeGoldenFile(t, root, "docs/logo.png", "Logo")
	var logs bytes.Buffer
	out := t.TempDir()
	cfg := &AggregatePrintingPressConfig{OutputDir: out, StateStore: NewMemorySpecStateStore(), Logger: slog.New(slog.NewTextHandler(&logs, nil))}
	ap, err := CreateAggregatePrintingPressFromPath(root, cfg)
	require.NoError(t, err)
	_, err = ap.PrintLLM()
	require.NoError(t, err)
	assert.NotContains(t, logs.String(), "link target was not rendered")
	assert.Contains(t, readOutput(t, out, "index.md"), "[Instructions](AGENTS.md)")
	assert.Contains(t, readOutput(t, out, "guide/cli.md"), "[Instructions](../AGENTS.md#start)")
	assert.NotContains(t, readOutput(t, out, "AGENTS.md"), "Local instructions")
	assert.Equal(t, "Logo", readOutput(t, out, "assets/docs/logo.png"))
	assert.Equal(t, "Manual", readOutput(t, out, "assets/docs/guide/cli/manual.pdf"))
	writeGoldenFile(t, root, "docs/_index.md", "---\ntitle: Welcome\n---\nHello.")
	ap, err = CreateAggregatePrintingPressFromPath(root, cfg)
	require.NoError(t, err)
	_, err = ap.PrintLLM()
	require.NoError(t, err)
	assert.NoFileExists(t, filepath.Join(out, "assets/docs/logo.png"))

	standalone := t.TempDir()
	pp, err := CreatePrintingPressFromBytes([]byte(minimalContentPageSpec()), &PrintingPressConfig{BasePath: root, SpecPath: filepath.Join(root, "openapi.yaml"), OutputDir: standalone, EnableContentPages: true})
	require.NoError(t, err)
	_, err = pp.PrintLLM()
	require.NoError(t, err)
	assert.Equal(t, "Manual", readOutput(t, standalone, "assets/docs/guide/cli/manual.pdf"))
}

func TestGuideFrontMatterReadsCompleteBlock(t *testing.T) {
	root := t.TempDir()
	writeGoldenFile(t, root, "docs/draft.md", "---\ndescription: |\n  Intro\n  ---\n  More\ndraft: true\n---\nDRAFT-PAGE")
	writeGoldenFile(t, root, "docs/trailing.md", "---\ntitle: Hello\n...\norder: first\ndraft: true\n---\nDRAFT-PAGE")
	writeGoldenFile(t, root, "docs/public.md", "---\ndescription: |\n  Intro\n  ---\n  More\n...\n---\nVisible.")
	pages, logs := guideModel(t, root)
	require.Len(t, pages, 1)
	page := requireContentPage(t, pages, "public")
	assert.Equal(t, "Intro\n---\nMore", page.Description)
	assert.Contains(t, page.BodyHTML, "Visible.")
	assert.Contains(t, logs, "trailing.md")
}

func TestGuideAudiencePreservesContainers(t *testing.T) {
	root := t.TempDir()
	for _, audience := range []string{"humans", "agents"} {
		body := "---\ntitle: Guide\n---\n" +
			"- A\n\n  {{< humans >}}\n  Paragraph 1.\n\n  Paragraph 2.\n  {{< /humans >}}\n\n- B\n\n" +
			"> {{< humans >}}\n> ~~~sh\n> echo ok\n> ~~~\n> {{< /humans >}}\n\nNew paragraph."
		writeGoldenFile(t, root, "docs/"+audience+"-guide.md", strings.ReplaceAll(body, "humans", audience))
	}
	pages, logs := guideModel(t, root)
	require.Empty(t, logs)
	humans := requireContentPage(t, pages, "humans-guide")
	agents := requireContentPage(t, pages, "agents-guide")
	for _, output := range []string{humans.BodyHTML, renderMarkdown(agents.Markdown, true)} {
		assert.Equal(t, 1, strings.Count(output, "<ul>"), output)
		assert.Regexp(t, `(?s)<li>\s*<p>A</p>\s*<p>Paragraph 1\.</p>\s*<p>Paragraph 2\.</p>\s*</li>`, output)
		assert.Regexp(t, `(?s)<blockquote>\s*<div class="pp-console">.*?echo.*?ok.*?</div>\s*</blockquote>\s*<p>New paragraph\.</p>`, output)
	}
	for _, output := range []string{agents.BodyHTML, renderMarkdown(humans.Markdown, true)} {
		assert.NotContains(t, output, "<blockquote>")
		assert.NotContains(t, output, "Paragraph 1.")
		assert.NotContains(t, output, "echo")
		assert.Contains(t, output, "<p>New paragraph.</p>")
	}
}

func TestGuidePartialAudience(t *testing.T) {
	root := t.TempDir()
	writeGoldenFile(t, root, "docs/guide.md", "---\ntitle: Guide\n---\n{{< partial a.md >}}\n\n{{< partial b.md >}}\n\nAll {{< partial inline.md >}} done.")
	writeGoldenFile(t, root, "docs/_partials/a.md", "---\naudience: agents\n---\nCLI info.\n\n~~~sh\necho ok\n~~~\n\n{{< partial both.md >}}\n\n{{< partial neither.md >}}")
	writeGoldenFile(t, root, "docs/_partials/b.md", "---\naudience: humans\n---\nClick here.")
	writeGoldenFile(t, root, "docs/_partials/both.md", "More CLI details.")
	writeGoldenFile(t, root, "docs/_partials/neither.md", "---\naudience: humans\n---\nConflicting audiences.")
	writeGoldenFile(t, root, "docs/_partials/inline.md", "---\naudience: agents\n---\nsteps")
	pages, logs := guideModel(t, root)
	require.Empty(t, logs)
	page := requireContentPage(t, pages, "guide")
	assert.Contains(t, page.Markdown, "CLI info.")
	assert.Contains(t, page.Markdown, "More CLI details.")
	assert.Contains(t, page.Markdown, "~~~sh\necho ok\n~~~")
	assert.Contains(t, page.Markdown, "All steps done.")
	assert.NotContains(t, page.Markdown, "Click here.")
	assert.NotContains(t, page.Markdown, "Conflicting audiences.")
	assert.Contains(t, page.BodyHTML, "Click here.")
	assert.NotContains(t, page.BodyHTML, "steps")
	assert.NotContains(t, page.BodyHTML, "CLI")
	assert.NotContains(t, page.BodyHTML, "echo")
	assert.NotContains(t, page.BodyHTML, "Conflicting audiences.")
}

func TestGuideInvalidPartialAudience(t *testing.T) {
	root := t.TempDir()
	writeGoldenFile(t, root, "docs/guide.md", "---\ntitle: Guide\n---\n{{< partial bad.md >}}")
	writeGoldenFile(t, root, "docs/_partials/bad.md", "---\naudience: unknown\n---\nSkipped text.")
	pages, logs := guideModel(t, root)
	assert.Contains(t, logs, "partial audience")
	page := requireContentPage(t, pages, "guide")
	for _, body := range []string{page.Markdown, page.BodyHTML} {
		assert.NotContains(t, body, "Skipped text.")
		assert.Contains(t, body, "could not be loaded")
	}
}
