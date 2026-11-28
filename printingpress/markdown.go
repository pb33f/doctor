// Copyright 2024-2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io
// SPDX-License-Identifier: Apache-2.0

package printingpress

import (
	"bytes"
	"strings"

	chromahtml "github.com/alecthomas/chroma/v2/formatters/html"
	"github.com/yuin/goldmark"
	highlighting "github.com/yuin/goldmark-highlighting/v2"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer/html"
	"github.com/yuin/goldmark/util"
)

var (
	mdRenderer      goldmark.Markdown
	mdRendererPlain goldmark.Markdown
)

func init() {
	mdRenderer = newMarkdownRenderer(true)
	mdRendererPlain = newMarkdownRenderer(false)
}

func newMarkdownRenderer(includeMermaid bool, extraExtensions ...goldmark.Extender) goldmark.Markdown {
	extensions := []goldmark.Extender{extension.GFM}
	if includeMermaid {
		extensions = append(extensions, &mermaidExtension{})
	}
	extensions = append(extensions, extraExtensions...)
	extensions = append(extensions, highlighting.NewHighlighting(
		highlighting.WithStyle("dracula"),
		highlighting.WithFormatOptions(
			chromahtml.WithClasses(true),
		),
		highlighting.WithWrapperRenderer(codeBlockWrapper),
	))

	return goldmark.New(
		goldmark.WithExtensions(
			extensions...,
		),
		goldmark.WithParserOptions(
			parser.WithAutoHeadingID(),
			parser.WithAttribute(),
		),
		goldmark.WithRendererOptions(
			html.WithUnsafe(),
		),
	)
}

// consoleLanguages are the fence languages of a command typed at a prompt.
// A theme draws these blocks as a console, apart from other code.
var consoleLanguages = map[string]bool{
	"bash": true, "sh": true, "shell": true, "zsh": true, "fish": true,
	"console": true, "shell-session": true, "shellsession": true,
	"powershell": true, "ps1": true, "bat": true, "cmd": true,
}

// codeBlockWrapper marks a code block of commands, so a theme can draw it as
// a console: the highlighter's own block sits inside a pp-console element.
// Every other highlighted block is written as it was. A block with no
// highlighter for its language keeps the plain pre and code the renderer
// writes by default.
func codeBlockWrapper(w util.BufWriter, ctx highlighting.CodeBlockContext, entering bool) {
	language, hasLanguage := ctx.Language()
	if !ctx.Highlighted() {
		switch {
		case !entering:
			_, _ = w.WriteString("</code></pre>\n")
		case hasLanguage:
			_, _ = w.WriteString(`<pre><code class="language-`)
			_, _ = w.Write(util.EscapeHTML(language))
			_, _ = w.WriteString(`">`)
		default:
			_, _ = w.WriteString("<pre><code>")
		}
		return
	}
	if !hasLanguage || !consoleLanguages[strings.ToLower(string(language))] {
		return
	}
	if entering {
		_, _ = w.WriteString(`<div class="pp-console">`)
	} else {
		_, _ = w.WriteString("</div>")
	}
}

// renderMarkdown converts a markdown string to HTML.
func renderMarkdown(md string, noMermaid bool) string {
	if md == "" {
		return ""
	}
	renderer := mdRenderer
	if noMermaid {
		renderer = mdRendererPlain
	}
	var buf bytes.Buffer
	if err := renderer.Convert([]byte(md), &buf); err != nil {
		return md // fallback to raw text
	}
	return buf.String()
}

func renderMarkdownWithExtensions(md string, noMermaid bool, extraExtensions ...goldmark.Extender) string {
	if md == "" {
		return ""
	}
	renderer := newMarkdownRenderer(!noMermaid, extraExtensions...)
	var buf bytes.Buffer
	if err := renderer.Convert([]byte(md), &buf); err != nil {
		return md
	}
	return buf.String()
}

func (pp *PrintingPress) renderMarkdown(md string) string {
	return renderMarkdown(md, pp.engineConfig.NoMermaid)
}
