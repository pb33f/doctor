// Copyright 2024-2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io
// SPDX-License-Identifier: Apache-2.0

package content

import (
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
)

// Fence is one complete fenced block in Markdown, with the container's
// indentation and blockquote markers removed from its code.
type Fence struct {
	Marker, Language, Info, Code string
}

// Fences returns the outer code fences, in source order.
func Fences(body string) []Fence {
	var fences []Fence
	for _, region := range codeRegions(body, func(string) bool { return true }) {
		if region.fence != nil {
			fences = append(fences, *region.fence)
		}
	}
	return fences
}

type codeRegion struct {
	start, end int
	fence      *Fence
}

var blockParser = goldmark.New().Parser()

// Use the same Markdown parser as page rendering. In particular, four
// spaces may be an indented code block or a nested list's continuation.
func codeRegions(body string, keepFence func(string) bool) []codeRegion {
	src := []byte(body)
	doc := blockParser.Parse(text.NewReader(src))
	var regions []codeRegion
	_ = ast.Walk(doc, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		start := node.Pos()
		switch n := node.(type) {
		case *ast.CodeSpan:
			if last, ok := n.LastChild().(*ast.Text); ok {
				regions = append(regions, codeRegion{start: start, end: last.Segment.Stop})
			}
		case *ast.CodeBlock:
			if n.Lines().Len() > 0 {
				regions = append(regions, codeRegion{start: start, end: n.Lines().At(n.Lines().Len() - 1).Stop})
			}
		case *ast.FencedCodeBlock:
			open, _, _ := strings.Cut(body[start:], "\n")
			marker := open[:len(open)-len(strings.TrimLeft(open, "`~"))]
			end := min(len(body), start+len(open)+1)
			if n.Lines().Len() > 0 {
				end = n.Lines().At(n.Lines().Len() - 1).Stop
			}
			region := codeRegion{start: start, end: end}
			closeLine, _, _ := strings.Cut(body[end:], "\n")
			closing := strings.TrimSpace(strings.TrimLeft(closeLine, " \t>"))
			if len(marker) >= 3 && len(closing) >= len(marker) && strings.Trim(closing, marker[:1]) == "" {
				region.end += len(closeLine)
				info := strings.TrimSpace(open[len(marker):])
				lang := strings.Fields(info)
				name := ""
				if len(lang) > 0 {
					name = lang[0]
				}
				if keepFence(name) {
					region.fence = &Fence{Marker: marker, Language: name, Info: info, Code: string(n.Lines().Value(src))}
				}
			}
			regions = append(regions, region)
		default:
			return ast.WalkContinue, nil
		}
		return ast.WalkSkipChildren, nil
	})
	return regions
}
