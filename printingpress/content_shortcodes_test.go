// Copyright 2024-2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io
// SPDX-License-Identifier: Apache-2.0

package printingpress

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/pb33f/testify/assert"
	"github.com/pb33f/testify/require"
)

const shortcodePage = "---\ntitle: Tour\n---\n" +
	"Intro.\n\n" +
	"{{< callout type=\"warning\" title=\"Careful\" >}}\nMind the **gap**.\n\nSecond paragraph.\n{{< /callout >}}\n\n" +
	"{{< tabs >}}\n{{< tab title=\"Go\" >}}\nRun it with Go.\n{{< /tab >}}\n{{< tab title=\"Node\" >}}\nRun it with Node.\n{{< /tab >}}\n{{< /tabs >}}\n\n" +
	"{{< steps >}}\n{{< step title=\"Install\" >}}\nGet the CLI.\n{{< /step >}}\n{{< step title=\"Sign in\" >}}\nRun the login.\n{{< /step >}}\n{{< /steps >}}\n\n" +
	"{{< cards >}}\n{{< card title=\"Next\" href=\"next.md\" >}}\nRead on.\n{{< /card >}}\n{{< /cards >}}\n\n" +
	"{{< accordion >}}\n{{< item title=\"Why?\" >}}\nBecause.\n{{< /item >}}\n{{< /accordion >}}\n\n" +
	"{{< figure src=\"images/shot.png\" alt=\"A shot\" caption=\"The shot.\" >}}\n\n" +
	"{{< video src=\"images/tour.webm\" title=\"The tour\" >}}\n\n" +
	"{{< code-group >}}\n```go title=main.go\nfmt.Println(1)\n```\n```js\nconsole.log(1)\n```\n{{< /code-group >}}\n\n" +
	"```shot\n{\"image\": \"images/home\"}\n```\n\n" +
	"```md\n{{< callout >}}literal{{< /callout >}}\n```\n"

func TestContentPageShortcodes_DrawEveryBuiltIn(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "docs", "tour.md"), shortcodePage)
	writeFile(t, filepath.Join(root, "docs", "next.md"), "---\ntitle: Next\n---\nNext.\n")
	writeFile(t, filepath.Join(root, "docs", "images", "shot.png"), "png")
	writeFile(t, filepath.Join(root, "docs", "images", "tour.webm"), "webm")

	_, outputDir := buildDocsSiteFixture(t, root, nil)
	page := readOutput(t, outputDir, "tour.html")

	assert.Regexp(t, `<aside class="pp-callout pp-callout-warning" role="note">\s*<p class="pp-callout-title">Careful</p>\s*<div class="pp-callout-body"><p>Mind the <strong>gap</strong>\.</p>`, page)
	assert.Contains(t, page, `<p>Second paragraph.</p>`, "a blank line inside a shortcode does not end it")
	assert.Contains(t, page, `<label class="pp-tabs-label" for="pp-tabs-`)
	assert.Contains(t, page, `>Go</label><div class="pp-tabs-panel"><p>Run it with Go.</p>`)
	assert.Contains(t, page, `checked>`, "the first tab is chosen")
	assert.Regexp(t, `<li class="pp-step">\s*<p class="pp-step-title">Install</p>`, page)
	assert.Contains(t, page, `<a class="pp-card" href="next.html">`, "a card link to a page points at its HTML")
	assert.Contains(t, page, `<details class="pp-accordion-item"><summary>Why?</summary>`)
	assert.Contains(t, page, `<figure class="pp-figure"><img src="assets/`)
	assert.Contains(t, page, `<video controls preload="metadata" src="assets/`, "a local video is copied like an image")
	assert.Contains(t, page, `>main.go</label>`, "a code block's title names its tab")
	assert.Contains(t, page, `>js</label>`)
	assert.Contains(t, page, `language-shot`, "a fence whose language is no shortcode stays a code block")
	assert.Contains(t, page, `{{&lt; callout &gt;}}literal`, "shortcodes inside code fences stay literal")
	assert.NotContains(t, page, "PPSHORTCODE")

	md := readOutput(t, outputDir, "tour.md")
	assert.Contains(t, md, "> **Careful:** Mind the **gap**.\n>\n> Second paragraph.")
	assert.Contains(t, md, "**Go**\n\nRun it with Go.")
	assert.Contains(t, md, "1. **Install**\n\n   Get the CLI.")
	assert.Contains(t, md, "- [Next](next.md): Read on.")
	assert.Contains(t, md, "**Why?**\n\nBecause.")
	assert.Contains(t, md, "*The shot.*")
	assert.Contains(t, md, "[Video: The tour](assets/docs/tour/tour.webm)", "a linked video in page.md points at its copy")
	assert.Contains(t, md, "```go title=main.go\nfmt.Println(1)\n```", "a code group's agent text is its code blocks")
	assert.False(t, strings.Contains(md, "{{< tabs"), "no shortcode tag reaches page.md")
}

func TestContentPageShortcodes_SiteShortcodesAndBadJSON(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "shortcodes", "shot.html"), `<figure class="site-shot">{{.Get "caption"}}</figure>`)
	writeFile(t, filepath.Join(root, "shortcodes", "shot.md"), `Screenshot: {{.Get "caption"}}`)
	writeFile(t, filepath.Join(root, "docs", "home.md"), "---\ntitle: Home\n---\n```shot\n{\"caption\": \"Home at 11\"}\n```\n\n```shot\n{not json\n```\n")

	_, outputDir := buildDocsSiteFixture(t, root, nil)
	page := readOutput(t, outputDir, "home.html")
	assert.Contains(t, page, `<figure class="site-shot">Home at 11</figure>`, "a fence whose language is a site shortcode draws it")
	assert.Contains(t, page, `{not json`, "a body that does not decode stays a code block")
	require.Contains(t, readOutput(t, outputDir, "home.md"), "Screenshot: Home at 11")
}
