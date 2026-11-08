// Copyright 2024-2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io
// SPDX-License-Identifier: Apache-2.0

package content

import (
	"encoding/json"
	"regexp"
	"strings"
)

// Node is one piece of a page body: Markdown text, or a shortcode.
type Node struct {
	Text      string
	Shortcode *Shortcode
}

// Shortcode is one shortcode in a page body, in either form:
//
//	{{< name key="value" >}}inner Markdown{{< /name >}}
//	{{< name key="value" >}}            (no inner content)
//	```name
//	{"key": "value"}                    (fenced: a JSON body)
//	```
type Shortcode struct {
	Name   string
	Params Params
	// Body is the JSON a fenced shortcode holds.
	Body json.RawMessage
	// Fenced is true for the fenced form.
	Fenced bool
	// Inner is the content between the opening and closing tags.
	Inner []Node
	// Paired is true when the shortcode has a closing tag.
	Paired bool
	// Block is true when the shortcode stands on its own lines, so it
	// renders as a block rather than inside a paragraph.
	Block bool
	// Line is the 1-based line the shortcode starts on.
	Line int
	// Source is the shortcode as written, for writing it back unchanged.
	Source string
}

// Param is one shortcode parameter. A positional parameter has no key.
type Param struct {
	Key   string
	Value string
}

// Params are a shortcode's parameters, in the order they were written.
type Params []Param

// Get is the value of the named parameter, or empty.
func (p Params) Get(key string) string {
	for _, param := range p {
		if param.Key == key {
			return param.Value
		}
	}
	return ""
}

// Positional is the nth parameter written without a key, or empty.
func (p Params) Positional(n int) string {
	for _, param := range p {
		if param.Key == "" {
			if n == 0 {
				return param.Value
			}
			n--
		}
	}
	return ""
}

// Children are the shortcodes directly inside this one, such as the tabs of
// a tab group. Text between them is left out.
func (s *Shortcode) Children() []*Shortcode {
	var children []*Shortcode
	for _, node := range s.Inner {
		if node.Shortcode != nil {
			children = append(children, node.Shortcode)
		}
	}
	return children
}

var (
	tagPattern   = regexp.MustCompile(`\{\{<\s*(/)?\s*([A-Za-z][\w-]*)((?:[^>]|>[^}]|>}[^}])*?)\s*(/)?\s*>\}\}`)
	paramPattern = regexp.MustCompile(`([A-Za-z][\w-]*)\s*=\s*(?:"((?:[^"\\]|\\.)*)"|'([^']*)'|([^\s"']+))|"((?:[^"\\]|\\.)*)"|(\S+)`)
	fencePattern = regexp.MustCompile("^[ \t]*(```+|~~~+)[ \t]*([^\\s`]*)")
)

// token kinds of the flat pass, before the tree is built.
type tokenKind int

const (
	tokenText tokenKind = iota
	tokenOpen
	tokenClose
	tokenSelf
	tokenFenced
)

type token struct {
	kind     tokenKind
	text     string
	name     string
	params   Params
	body     string
	line     int
	lineHead bool // only whitespace before the tag on its line
	lineTail bool // only whitespace after the tag on its line
}

// Parse splits a page body into text and shortcodes. isShortcode reports
// whether a name is a shortcode: a tag or a fence language that is not one
// stays text, as do shortcodes written inside code fences. A tag with no
// matching close is a shortcode with no inner content.
func Parse(body string, isShortcode func(name string) bool) []Node {
	return buildTree(tokenize(body, isShortcode))
}

func tokenize(body string, isShortcode func(string) bool) []token {
	var tokens []token
	var text strings.Builder
	flushText := func() {
		if text.Len() > 0 {
			tokens = append(tokens, token{kind: tokenText, text: text.String()})
			text.Reset()
		}
	}
	lines := strings.SplitAfter(body, "\n")
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		if match := fencePattern.FindStringSubmatch(line); match != nil {
			marker, lang := match[1], match[2]
			end := closingFence(lines, i+1, marker)
			if isShortcode(lang) && end > i {
				flushText()
				inner := strings.Join(lines[i+1:end], "")
				source := strings.Join(lines[i:min(end+1, len(lines))], "")
				tokens = append(tokens, token{kind: tokenFenced, name: lang, body: inner, text: source, line: i + 1})
				i = end
				continue
			}
			// An ordinary code block stays as written, shortcodes and all.
			last := end
			if last < 0 {
				last = len(lines) - 1
			}
			for j := i; j <= last; j++ {
				text.WriteString(lines[j])
			}
			i = last
			continue
		}
		scanLine(line, i+1, isShortcode, &text, &tokens, flushText)
	}
	flushText()
	return tokens
}

// closingFence is the line index that closes a fence opened with marker, or
// -1 when the fence runs to the end.
func closingFence(lines []string, from int, marker string) int {
	for j := from; j < len(lines); j++ {
		trimmed := strings.TrimSpace(lines[j])
		if strings.HasPrefix(trimmed, marker[:1]) && strings.TrimLeft(trimmed, marker[:1]) == "" && len(trimmed) >= len(marker) {
			return j
		}
	}
	return -1
}

func scanLine(line string, lineNo int, isShortcode func(string) bool, text *strings.Builder, tokens *[]token, flushText func()) {
	rest := line
	for {
		loc := tagPattern.FindStringSubmatchIndex(rest)
		if loc == nil {
			text.WriteString(rest)
			return
		}
		name := rest[loc[4]:loc[5]]
		if !isShortcode(name) {
			text.WriteString(rest[:loc[1]])
			rest = rest[loc[1]:]
			continue
		}
		before, tag := rest[:loc[0]], rest[loc[0]:loc[1]]
		text.WriteString(before)
		flushText()
		t := token{
			name:     name,
			text:     tag,
			line:     lineNo,
			lineHead: strings.TrimSpace(before) == "" && len(line)-len(rest) == 0,
			lineTail: strings.TrimSpace(rest[loc[1]:]) == "",
		}
		switch {
		case loc[2] >= 0:
			t.kind = tokenClose
		case loc[8] >= 0:
			t.kind = tokenSelf
		default:
			t.kind = tokenOpen
		}
		if loc[6] >= 0 {
			t.params = parseParams(rest[loc[6]:loc[7]])
		}
		*tokens = append(*tokens, t)
		rest = rest[loc[1]:]
		if t.lineTail {
			// The rest of the line is whitespace and its newline: drop the
			// whitespace, keep the newline so line structure survives.
			if strings.HasSuffix(rest, "\n") {
				text.WriteString("\n")
			}
			return
		}
	}
}

func parseParams(raw string) Params {
	var params Params
	for _, match := range paramPattern.FindAllStringSubmatch(raw, -1) {
		switch {
		case match[1] != "":
			value := match[4]
			if match[2] != "" || strings.Contains(match[0], `""`) {
				value = unescape(match[2])
			} else if match[3] != "" || strings.HasSuffix(match[0], "''") {
				value = match[3]
			}
			params = append(params, Param{Key: match[1], Value: value})
		case match[5] != "" || match[0] == `""`:
			params = append(params, Param{Value: unescape(match[5])})
		default:
			params = append(params, Param{Value: match[6]})
		}
	}
	return params
}

func unescape(value string) string {
	return strings.NewReplacer(`\"`, `"`, `\\`, `\`).Replace(value)
}

// frame is an open tag waiting for its close while the tree is built.
type frame struct {
	open     token
	children []Node
}

func buildTree(tokens []token) []Node {
	root := &frame{}
	stack := []*frame{root}
	top := func() *frame { return stack[len(stack)-1] }
	appendNode := func(node Node) {
		f := top()
		if node.Text != "" && len(f.children) > 0 && f.children[len(f.children)-1].Shortcode == nil {
			f.children[len(f.children)-1].Text += node.Text
			return
		}
		f.children = append(f.children, node)
	}
	for _, t := range tokens {
		switch t.kind {
		case tokenText:
			appendNode(Node{Text: t.text})
		case tokenFenced:
			appendNode(Node{Shortcode: &Shortcode{
				Name: t.name, Body: json.RawMessage(strings.TrimSpace(t.body)), Fenced: true,
				Block: true, Line: t.line, Source: t.text,
			}})
		case tokenSelf:
			appendNode(Node{Shortcode: &Shortcode{
				Name: t.name, Params: t.params, Block: t.lineHead && t.lineTail, Line: t.line, Source: t.text,
			}})
		case tokenOpen:
			stack = append(stack, &frame{open: t})
		case tokenClose:
			depth := -1
			for i := len(stack) - 1; i > 0; i-- {
				if stack[i].open.name == t.name {
					depth = i
					break
				}
			}
			if depth < 0 {
				appendNode(Node{Text: t.text})
				continue
			}
			// Tags opened inside this one and never closed have no inner
			// content: their contents become the closing shortcode's.
			for len(stack)-1 > depth {
				unclosed := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				for _, node := range unclosedNodes(unclosed) {
					appendNode(node)
				}
			}
			closed := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			appendNode(Node{Shortcode: &Shortcode{
				Name: closed.open.name, Params: closed.open.params, Inner: trimInner(closed.children),
				Paired: true, Block: closed.open.lineHead && t.lineTail, Line: closed.open.line,
				Source: closed.open.text,
			}})
		}
	}
	for len(stack) > 1 {
		unclosed := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		for _, node := range unclosedNodes(unclosed) {
			appendNode(node)
		}
	}
	return root.children
}

// unclosedNodes are an open tag with no close: a shortcode with no inner
// content, followed by what came after it.
func unclosedNodes(f *frame) []Node {
	nodes := []Node{{Shortcode: &Shortcode{
		Name: f.open.name, Params: f.open.params, Block: f.open.lineHead && f.open.lineTail,
		Line: f.open.line, Source: f.open.text,
	}}}
	return append(nodes, f.children...)
}

// trimInner drops the newline right after an opening tag and right before
// a closing tag, which belong to the tags' own lines.
func trimInner(nodes []Node) []Node {
	if len(nodes) == 0 {
		return nodes
	}
	if first := &nodes[0]; first.Shortcode == nil {
		first.Text = strings.TrimPrefix(first.Text, "\n")
	}
	if last := &nodes[len(nodes)-1]; last.Shortcode == nil {
		last.Text = strings.TrimRight(last.Text, " \t")
		last.Text = strings.TrimSuffix(last.Text, "\n")
	}
	return nodes
}
