// Copyright 2024-2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io
// SPDX-License-Identifier: Apache-2.0

package content

import (
	"encoding/json"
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
	// Offset is the byte position of the opening tag in the source.
	Offset int
	// Indent is the surrounding list or blockquote prefix for a block.
	Indent string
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

// Parse splits Markdown into text and shortcodes. Unknown names and tags
// written as examples (in code or escaped with a backslash) remain text.
func Parse(body string, isShortcode func(name string) bool) []Node {
	tokens := tokenize(body, isShortcode)
	return buildNodes(body, tokens, 0, len(body), "")
}

type token struct {
	start, end, line int
	name             string
	params           Params
	self, closing    bool
	match            int // number of tokens to the paired closing tag
	fence            *Fence
}

func tokenize(body string, isShortcode func(string) bool) []token {
	var tokens []token
	var opens []int
	line, counted := 1, 0
	add := func(t token) {
		if t.closing {
			for i := len(opens) - 1; i >= 0; i-- {
				open := &tokens[opens[i]]
				if open.name == t.name {
					open.match = len(tokens) - opens[i]
					opens = opens[:i]
					tokens = append(tokens, t)
					break
				}
			}
			return
		}
		line += strings.Count(body[counted:t.start], "\n")
		counted, t.line = t.start, line
		if !t.self && t.name != "partial" {
			opens = append(opens, len(tokens))
		}
		tokens = append(tokens, t)
	}
	regions := codeRegions(body, isShortcode)
	offset := 0
	for offset < len(body) {
		next := strings.Index(body[offset:], "{{<")
		if next < 0 {
			next = len(body)
		} else {
			next += offset
		}
		for len(regions) > 0 && regions[0].start <= next {
			r := regions[0]
			regions = regions[1:]
			if r.start < offset {
				continue
			}
			if r.fence != nil {
				add(token{start: r.start, end: r.end, name: r.fence.Language, fence: r.fence, self: true})
			}
			offset = r.end
		}
		if next < offset {
			continue
		}
		if next == len(body) {
			break
		}
		offset = next + 3
		slashes := 0
		for i := next - 1; i >= 0 && body[i] == '\\'; i-- {
			slashes++
		}
		if slashes%2 != 0 {
			continue
		}
		t, ok := readTag(body, next)
		if !ok {
			continue
		}
		offset = t.end
		if isShortcode(t.name) {
			add(t)
		}
	}
	return tokens
}

const whitespace = " \t\r\n"

func nameLen(s string) int {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' ||
			i > 0 && (c >= '0' && c <= '9' || c == '_' || c == '-') {
			continue
		}
		return i
	}
	return len(s)
}

func selfClosingSlash(rest string) bool {
	return strings.HasPrefix(rest, "/") && strings.HasPrefix(strings.TrimLeft(rest[1:], whitespace), ">}}")
}

func namedParam(rest string) (key, value string, ok bool) {
	n := nameLen(rest)
	if n == 0 {
		return "", rest, false
	}
	value, ok = strings.CutPrefix(strings.TrimLeft(rest[n:], whitespace), "=")
	return rest[:n], value, ok
}

// readTag consumes one parameter at a time. A delimiter inside a quoted
// value is text, and a trailing slash on a bare URL belongs to the URL.
func readTag(body string, start int) (token, bool) {
	t := token{start: start}
	rest := strings.TrimLeft(body[start+3:], whitespace)
	rest, t.closing = strings.CutPrefix(rest, "/")
	rest = strings.TrimLeft(rest, whitespace)
	n := nameLen(rest)
	if n == 0 {
		return t, false
	}
	t.name, rest = rest[:n], rest[n:]
	for {
		rest = strings.TrimLeft(rest, whitespace)
		if selfClosingSlash(rest) {
			t.self = true
			rest = strings.TrimLeft(rest[1:], whitespace)
		}
		if strings.HasPrefix(rest, ">}}") {
			t.end = len(body) - len(rest) + 3
			return t, true
		}
		if rest == "" || t.closing || strings.HasPrefix(rest, "{{<") {
			return t, false
		}
		var param Param
		if key, value, ok := namedParam(rest); ok {
			param.Key, rest = key, strings.TrimLeft(value, whitespace)
			// A slash attached to "=" is a root URL. With a space it
			// closes the tag, leaving the preceding parameter empty.
			empty := strings.HasPrefix(rest, ">}}")
			if len(rest) < len(value) && !empty {
				_, _, nextKey := namedParam(rest)
				empty = nextKey || selfClosingSlash(rest)
			}
			if empty {
				t.params = append(t.params, param)
				continue
			}
		}
		var ok bool
		quoted := len(rest) > 0 && (rest[0] == '"' || rest[0] == '\'')
		param.Value, rest, ok = readValue(rest)
		if !ok {
			return t, false
		}
		if !quoted && param.Key == "" && param.Value == "open" && t.name == "item" {
			param.Key, param.Value = "open", "true"
		}
		t.params = append(t.params, param)
	}
}

func readValue(rest string) (string, string, bool) {
	if rest == "" {
		return "", rest, false
	}
	quote := rest[0]
	if quote != '"' && quote != '\'' {
		i := 0
		for i < len(rest) && !strings.ContainsRune(whitespace, rune(rest[i])) && !strings.HasPrefix(rest[i:], ">}}") {
			i++
		}
		return rest[:i], rest[i:], i > 0
	}
	var out strings.Builder
	sawDelimiter := false
	start := 1
	for i := 1; i < len(rest); i++ {
		switch {
		case strings.HasPrefix(rest[i:], "{{<"), sawDelimiter && (rest[i] == '\n' || rest[i] == '\r'):
			return "", rest, false
		case strings.HasPrefix(rest[i:], ">}}"):
			sawDelimiter = true
		case rest[i] == quote:
			value := rest[start:i]
			if out.Len() != 0 {
				out.WriteString(value)
				value = out.String()
			}
			return value, rest[i+1:], true
		case rest[i] == '\\' && i+1 < len(rest) && (rest[i+1] == quote || rest[i+1] == '\\'):
			out.WriteString(rest[start:i])
			i++
			out.WriteByte(rest[i])
			start = i + 1
		}
	}
	return "", rest, false
}

// buildNodes consumes the matched tags in order. Text between them stays a
// slice of the source except when removing a list or quote prefix.
func buildNodes(body string, tokens []token, start, end int, prefix string) []Node {
	var nodes []Node
	appendText := func(from, to int) {
		value := body[from:to]
		if prefix != "" {
			if from == start {
				value = strings.TrimPrefix(value, prefix)
			}
			value = strings.ReplaceAll(value, "\n"+prefix, "\n")
		}
		if value != "" {
			nodes = append(nodes, Node{Text: value})
		}
	}
	pos := start
	for i := 0; i < len(tokens); i++ {
		t := tokens[i]
		textStart, textEnd := pos, t.start
		sc := &Shortcode{Name: t.name, Params: t.params, Source: body[t.start:t.end], Line: t.line, Offset: t.start}
		if t.fence != nil {
			sc.Fenced = true
			sc.Body = json.RawMessage(strings.TrimSpace(t.fence.Code))
		}
		pos = t.end
		indent := body[strings.LastIndexByte(body[:t.start], '\n')+1 : t.start]
		block := strings.Trim(indent, " \t>") == ""
		if t.match > 0 {
			sc.Paired = true
			first := i + 1
			i += t.match
			close := tokens[i]
			pos = close.end
			innerStart, innerEnd := t.end, close.start
			innerPrefix := indent
			if !block {
				indent, innerPrefix = "", ""
			} else {
				if line, _, ok := strings.Cut(body[innerStart:innerEnd], "\n"); ok && strings.TrimSpace(line) == "" {
					innerStart += len(line) + 1
					// Audience blocks splice Markdown back into the parent. Keep
					// each line's original list or quote prefix inside the block,
					// including the first, and drop the opening tag's prefix.
					if (t.name == "agents" || t.name == "humans") && t.start-len(indent) >= textStart {
						textEnd -= len(indent)
						innerPrefix = prefix
					}
				}
				if idx := strings.LastIndexByte(body[innerStart:innerEnd], '\n'); idx >= 0 && strings.Trim(body[innerStart+idx+1:innerEnd], " \t>") == "" {
					innerEnd = innerStart + idx
				}
			}
			sc.Inner = buildNodes(body, tokens[first:i], innerStart, innerEnd, innerPrefix)
		}
		tail, _, _ := strings.Cut(body[pos:], "\n")
		sc.Block = block && strings.TrimSpace(tail) == ""
		if sc.Block {
			sc.Indent = strings.TrimPrefix(indent, prefix)
		}
		appendText(textStart, textEnd)
		nodes = append(nodes, Node{Shortcode: sc})
	}
	appendText(pos, end)
	return nodes
}
