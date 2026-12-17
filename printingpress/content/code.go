// Copyright 2024-2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io
// SPDX-License-Identifier: Apache-2.0

package content

import (
	"bytes"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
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

// The opening and closing fence lines are not in FencedCodeBlock.Lines.
// Record them while Goldmark still knows the active list or blockquote.
type fenceParser struct{ parser.BlockParser }

type fencedBlock struct {
	*ast.FencedCodeBlock
	start, closeEnd int
}

func (p fenceParser) Open(parent ast.Node, reader text.Reader, pc parser.Context) (ast.Node, parser.State) {
	node, state := p.BlockParser.Open(parent, reader, pc)
	if node == nil {
		return nil, state
	}
	_, line := reader.Position()
	return &fencedBlock{
		FencedCodeBlock: node.(*ast.FencedCodeBlock),
		start:           line.Start - line.Padding + pc.BlockOffset(),
	}, state
}

func (p fenceParser) Continue(node ast.Node, reader text.Reader, pc parser.Context) parser.State {
	block := node.(*fencedBlock)
	_, line := reader.Position()
	state := p.BlockParser.Continue(block.FencedCodeBlock, reader, pc)
	if state == parser.Close {
		block.closeEnd = line.Stop
		if block.closeEnd > 0 && reader.Source()[block.closeEnd-1] == '\n' {
			block.closeEnd--
		}
	}
	return state
}

func (p fenceParser) Close(node ast.Node, reader text.Reader, pc parser.Context) {
	p.BlockParser.Close(node.(*fencedBlock).FencedCodeBlock, reader, pc)
}

// The first line inside a block shortcode starts a fresh Markdown document.
// Let Goldmark recognize its indented code even in the partials-only pass.
type innerCodeParser struct{ parser.BlockParser }

func (innerCodeParser) CanInterruptParagraph() bool { return true }

func (p innerCodeParser) Open(parent ast.Node, reader text.Reader, pc parser.Context) (ast.Node, parser.State) {
	prev, ok := pc.LastOpenedBlock().Node.(*ast.Paragraph)
	if !ok || pc.BlockIndent() < 4 || prev.Lines().Len() == 0 {
		return nil, parser.NoChildren
	}
	lines := prev.Lines()
	paragraph := bytes.TrimRight(reader.Source()[lines.At(0).Start:lines.At(lines.Len()-1).Stop], whitespace)
	if !bytes.HasSuffix(paragraph, []byte(">}}")) {
		return nil, parser.NoChildren
	}
	// A tag can span several lines at the end of this paragraph.
	start := bytes.LastIndex(paragraph, []byte("{{<"))
	if start < 0 {
		return nil, parser.NoChildren
	}
	lineStart := bytes.LastIndexByte(paragraph[:start], '\n') + 1
	if len(bytes.Trim(paragraph[lineStart:start], " \t>")) != 0 {
		return nil, parser.NoChildren
	}
	tag, ok := readTag(string(paragraph[start:]), 0)
	if !ok || tag.end != len(paragraph)-start || tag.closing || tag.self {
		return nil, parser.NoChildren
	}
	return p.BlockParser.Open(parent, reader, pc)
}

var blockParser = goldmark.New(goldmark.WithParserOptions(parser.WithBlockParsers(
	util.Prioritized(innerCodeParser{parser.NewCodeBlockParser()}, 499),
	util.Prioritized(fenceParser{parser.NewFencedCodeBlockParser()}, 699),
))).Parser()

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
				regions = append(regions, codeRegion{start: n.Lines().At(0).Start, end: n.Lines().At(n.Lines().Len() - 1).Stop})
			}
		case *fencedBlock:
			start = n.start
			open, _, _ := strings.Cut(body[start:], "\n")
			region := codeRegion{start: start, end: n.closeEnd}
			if n.closeEnd == 0 {
				region.end = min(len(body), start+len(open)+1)
				if n.Lines().Len() > 0 {
					region.end = n.Lines().At(n.Lines().Len() - 1).Stop
				}
			} else {
				marker := open[:len(open)-len(strings.TrimLeft(open, open[:1]))]
				info := strings.TrimSpace(open[len(marker):])
				name := ""
				for word := range strings.FieldsSeq(info) {
					name = word
					break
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
