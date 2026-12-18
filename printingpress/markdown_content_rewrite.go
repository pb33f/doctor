// Copyright 2024-2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io
// SPDX-License-Identifier: Apache-2.0

package printingpress

import (
	"cmp"
	"net/url"
	"slices"
	"strings"

	"golang.org/x/net/html"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

type contentRewriteExtension struct {
	rewriteLink  func(string) (string, bool)
	rewriteImage func(string) (string, bool)
}

func (e *contentRewriteExtension) Extend(m goldmark.Markdown) {
	m.Parser().AddOptions(parser.WithASTTransformers(
		util.Prioritized(&contentRewriteTransformer{
			rewriteLink:  e.rewriteLink,
			rewriteImage: e.rewriteImage,
		}, 90),
	))
}

type contentRewriteTransformer struct {
	rewriteLink  func(string) (string, bool)
	rewriteImage func(string) (string, bool)
}

func (t *contentRewriteTransformer) Transform(doc *ast.Document, reader text.Reader, pc parser.Context) {
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch node := n.(type) {
		case *ast.Image:
			if t.rewriteImage != nil {
				if replacement, ok := t.rewriteImage(string(node.Destination)); ok {
					node.Destination = []byte(replacement)
				}
			}
			return ast.WalkContinue, nil
		case *ast.Link:
			if t.rewriteLink != nil {
				if replacement, ok := t.rewriteLink(string(node.Destination)); ok {
					node.Destination = []byte(replacement)
				}
			}
			return ast.WalkContinue, nil
		default:
			return ast.WalkContinue, nil
		}
	})
}

// splitMarkdownHref decodes the local filename while keeping the query and
// fragment verbatim for the output URL.
func splitMarkdownHref(raw string) (target, suffix string) {
	target = strings.TrimSpace(raw)
	if i := strings.IndexAny(target, "?#"); i >= 0 {
		target, suffix = target[:i], target[i:]
	}
	if decoded, err := url.PathUnescape(target); err == nil && !shouldSkipContentHref(decoded) {
		target = decoded
	}
	return target, suffix
}

// Keep existing URL escapes and query strings when putting a destination
// between parentheses in Markdown.
var markdownDestination = strings.NewReplacer(
	" ", "%20", "\t", "%09", "\r", "%0D", "\n", "%0A",
	"(", "%28", ")", "%29", "<", "%3C", ">", "%3E", "\\", "%5C",
)

var markdownLabelEscapes = strings.NewReplacer("\\", "\\\\", "[", "\\[", "]", "\\]")

func markdownLinkLabel(value string) string {
	return markdownLabelEscapes.Replace(singleLine(value))
}

type markdownEdit struct {
	start, end int
	text       string
}

// rewriteMarkdownSource edits destinations in place, preserving the author's
// link syntax, titles, reference labels and code examples. HTML rendering
// already rewrites Markdown links in its AST, so only raw images need this
// pass when rewriteLink is nil.
func rewriteMarkdownSource(body string, rewriteLink, rewriteImage func(string) (string, bool)) string {
	rawImages := rewriteImage != nil && strings.Contains(body, "<") && strings.Contains(strings.ToLower(body), "<img")
	if !rawImages && (rewriteLink == nil || !strings.ContainsAny(body, "[\n")) {
		return body
	}
	src := []byte(body)
	doc := mdRendererPlain.Parser().Parse(text.NewReader(src))
	var edits []markdownEdit
	// Goldmark retains the destination slice from the source. Match its
	// actual position even if identical text appeared in the link label.
	link := func(dest []byte) {
		if rewriteLink == nil || len(dest) == 0 {
			return
		}
		pos := cap(src) - cap(dest)
		if pos < 0 || pos >= len(src) || &src[pos] != &dest[0] {
			return
		}
		if replacement, ok := rewriteLink(string(dest)); ok {
			edits = append(edits, markdownEdit{pos, pos + len(dest), replacement})
		}
	}
	raw := func(lines *text.Segments) {
		if !rawImages || lines.Len() == 0 {
			return
		}
		start, end := lines.At(0).Start, lines.At(lines.Len()-1).Stop
		value := body[start:end]
		if changed := rewriteRawImages(value, rewriteImage); changed != value {
			edits = append(edits, markdownEdit{start, end, changed})
		}
	}
	_ = ast.Walk(doc, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch n := node.(type) {
		case *ast.Image:
			if n.Reference == nil {
				link(n.Destination)
			}
		case *ast.Link:
			if n.Reference == nil {
				link(n.Destination)
			}
		case *ast.LinkReferenceDefinition:
			link(n.Destination)
		case *ast.RawHTML:
			raw(n.Segments)
		case *ast.HTMLBlock:
			raw(n.Lines())
		case *ast.CodeBlock, *ast.FencedCodeBlock:
			if rewriteLink != nil && n.Lines().Len() > 0 {
				// Preserve blank lines inside examples.
				start, end := n.Lines().At(0).Start, n.Lines().At(n.Lines().Len()-1).Stop
				edits = append(edits, markdownEdit{start, end, body[start:end]})
			}
		}
		return ast.WalkContinue, nil
	})
	slices.SortFunc(edits, func(a, b markdownEdit) int { return cmp.Compare(a.start, b.start) })
	var out strings.Builder
	emit := func(value string) {
		if rewriteLink != nil {
			value = extraBlankLinesPattern.ReplaceAllString(value, "\n\n")
		}
		out.WriteString(value)
	}
	pos := 0
	for _, edit := range edits {
		if edit.start < pos {
			continue
		}
		emit(body[pos:edit.start])
		out.WriteString(edit.text)
		pos = edit.end
	}
	emit(body[pos:])
	return out.String()
}

// Re-serialize only <img> tags whose src changed. All surrounding raw HTML
// stays byte-for-byte as the author wrote it.
func rewriteRawImages(value string, rewrite func(string) (string, bool)) string {
	z := html.NewTokenizer(strings.NewReader(value))
	var out strings.Builder
	pos, last := 0, 0
	for {
		kind := z.Next()
		if kind == html.ErrorToken {
			break
		}
		start := pos
		pos += len(z.Raw())
		if kind != html.StartTagToken && kind != html.SelfClosingTagToken {
			continue
		}
		tag := z.Token()
		if tag.Data != "img" {
			continue
		}
		for i, attr := range tag.Attr {
			if attr.Key == "src" {
				if href, ok := rewrite(attr.Val); ok {
					tag.Attr[i].Val = href
					out.WriteString(value[last:start])
					out.WriteString(tag.String())
					last = pos
				}
				break
			}
		}
	}
	if last == 0 {
		return value
	}
	out.WriteString(value[last:])
	return out.String()
}
