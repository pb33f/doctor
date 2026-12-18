// Copyright 2024-2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io
// SPDX-License-Identifier: Apache-2.0

package content

import (
	"strings"
	"testing"

	"github.com/pb33f/testify/assert"
	"github.com/pb33f/testify/require"
)

func known(names ...string) func(string) bool {
	set := map[string]bool{}
	for _, name := range names {
		set[name] = true
	}
	return func(name string) bool { return set[name] }
}

func shortcodes(nodes []Node) []*Shortcode {
	var out []*Shortcode
	for _, node := range nodes {
		if node.Shortcode != nil {
			out = append(out, node.Shortcode)
		}
	}
	return out
}

func TestParse_PairedShortcodeWithParamsAndInner(t *testing.T) {
	nodes := Parse("Intro\n\n{{< callout type=\"warning\" title='Careful' >}}\nMind the **gap**.\n{{< /callout >}}\n\nAfter\n", known("callout"))
	found := shortcodes(nodes)
	require.Len(t, found, 1)
	sc := found[0]
	assert.Equal(t, "callout", sc.Name)
	assert.True(t, sc.Paired)
	assert.True(t, sc.Block)
	assert.Equal(t, 3, sc.Line)
	assert.Equal(t, "warning", sc.Params.Get("type"))
	assert.Equal(t, "Careful", sc.Params.Get("title"))
	require.Len(t, sc.Inner, 1)
	assert.Equal(t, "Mind the **gap**.", sc.Inner[0].Text)
	assert.Equal(t, "Intro\n\n", nodes[0].Text)
	assert.Equal(t, "\n\nAfter\n", nodes[2].Text)
}

func TestParse_NestedChildren(t *testing.T) {
	body := "{{< tabs >}}\n{{< tab title=\"Go\" >}}\ngo run .\n{{< /tab >}}\n{{< tab title=\"Node\" >}}\nnode .\n{{< /tab >}}\n{{< /tabs >}}\n"
	found := shortcodes(Parse(body, known("tabs", "tab")))
	require.Len(t, found, 1)
	children := found[0].Children()
	require.Len(t, children, 2)
	assert.Equal(t, "Go", children[0].Params.Get("title"))
	assert.Equal(t, "go run .", children[0].Inner[0].Text)
	assert.Equal(t, "Node", children[1].Params.Get("title"))
}

func TestParse_FencedShortcodeAndPlainFences(t *testing.T) {
	body := "```shot\n{\"image\": \"images/home\", \"pins\": [{\"x\": 1}]}\n```\n\n```go\nfmt.Println(\"{{< callout >}}\")\n```\n"
	nodes := Parse(body, known("shot", "callout"))
	found := shortcodes(nodes)
	require.Len(t, found, 1, "a fence in another language stays a code block, shortcodes in it included")
	assert.True(t, found[0].Fenced)
	assert.Equal(t, "shot", found[0].Name)
	assert.JSONEq(t, `{"image": "images/home", "pins": [{"x": 1}]}`, string(found[0].Body))
	assert.Contains(t, nodes[len(nodes)-1].Text, "{{< callout >}}")
}

func TestParse_UnknownAndUnclosedTags(t *testing.T) {
	nodes := Parse("See {{< agents >}}x{{< /agents >}} and {{< badge text=\"new\" >}} here.\n", known("badge"))
	found := shortcodes(nodes)
	require.Len(t, found, 1)
	assert.Equal(t, "badge", found[0].Name)
	assert.False(t, found[0].Paired, "a tag with no close has no inner content")
	assert.False(t, found[0].Block, "a tag inside a line is inline")
	assert.Contains(t, nodes[0].Text, "{{< agents >}}x{{< /agents >}}", "unknown tags stay text")
	assert.Equal(t, " here.\n", nodes[2].Text)
}

func TestParse_SelfClosingAndPositional(t *testing.T) {
	found := shortcodes(Parse("{{< operation \"listAccounts\" service=accounts />}}\n", known("operation")))
	require.Len(t, found, 1)
	assert.Equal(t, "listAccounts", found[0].Params.Positional(0))
	assert.Equal(t, "accounts", found[0].Params.Get("service"))
	assert.True(t, found[0].Block)
}

func TestParseFrontMatter(t *testing.T) {
	body, meta, hasMeta, err := ParseFrontMatter("---\ntitle: Hello\norder: 2\n---\nBody\n")
	require.NoError(t, err)
	assert.True(t, hasMeta)
	assert.Equal(t, "Hello", meta.Title)
	require.NotNil(t, meta.Order)
	assert.Equal(t, 2, *meta.Order)
	assert.Equal(t, "Body\n", body)

	_, _, _, err = ParseFrontMatter("---\nnope: 1\n---\nBody\n")
	assert.ErrorIs(t, err, ErrFrontMatterUnrecognized)
}

func TestParseCodeAndContainers(t *testing.T) {
	is := known("callout", "tip")
	literal := []string{
		"`{{< callout >}}`", "``{{< callout >}} with ` tick``",
		"    {{< callout >}}\n", "\\{{< callout >}}",
		"~~~~md\n~~~\n{{< callout >}}\n~~~~\n",
		"````md\n```\n{{< callout >}}\n````\n",
		"```md\n~~~\n{{< callout >}}\n",
	}
	for _, example := range literal {
		assert.Equal(t, []Node{{Text: example}}, Parse(example, is), example)
	}
	for _, body := range []string{
		"1. First\n\n   {{< callout >}}\n   Note.\n   {{< /callout >}}",
		"- Parent\n  - Child\n\n    {{< callout >}}\n    Note.\n    {{< /callout >}}",
		"> {{< callout >}}\n> Note.\n> {{< /callout >}}",
	} {
		found := shortcodes(Parse(body, is))
		require.Len(t, found, 1, body)
		assert.True(t, found[0].Block)
		assert.NotEmpty(t, found[0].Indent)
		assert.Equal(t, []Node{{Text: "Note."}}, found[0].Inner)
	}
	fences := Fences("~~~~md title=Example\n~~~\n~~~go\n~~~~\n\n````js\n```\n````\n")
	require.Len(t, fences, 2)
	assert.Equal(t, "~~~\n~~~go\n", fences[0].Code)
	assert.Equal(t, "```\n", fences[1].Code)
	assert.Equal(t, "js", fences[1].Language)
	assert.Equal(t, "md title=Example", fences[0].Info)
}

func TestParseTagArguments(t *testing.T) {
	nodes := Parse(`{{< card
 href=/docs/ title="a >}} b"
 command='git commit -m ""' >}}Body{{< /card >}}
{{< icon 'rocket' />}}
{{< item title="Q" open >}}A{{< /item >}}
{{< item title='Open?' open=false >}}B{{< /item >}}
{{< card title="say \"hello\"" >}}`, known("item", "card", "icon"))
	items := shortcodes(nodes)
	require.Len(t, items, 5)
	assert.True(t, items[0].Paired)
	assert.Equal(t, "/docs/", items[0].Params.Get("href"))
	assert.Equal(t, "a >}} b", items[0].Params.Get("title"))
	assert.Equal(t, `git commit -m ""`, items[0].Params.Get("command"))
	assert.Equal(t, "rocket", items[1].Params.Positional(0))
	assert.Equal(t, "true", items[2].Params.Get("open"))
	assert.Equal(t, "false", items[3].Params.Get("open"))
	assert.Equal(t, `say "hello"`, items[4].Params.Get("title"))
	assert.Equal(t, 4, items[1].Line)
}

func TestFrontMatterDelimitersAndKeyPresence(t *testing.T) {
	for _, field := range []string{"hidden: false", "draft: false", "title: ''", "params: {}"} {
		body, meta, present, err := ParseFrontMatter("\ufeff--- \r\n" + field + "\r\n---  \r\nArticle")
		require.NoError(t, err)
		assert.True(t, present)
		assert.True(t, meta.HasRecognizedKey())
		assert.Equal(t, "Article", body)
	}
	for _, broken := range []string{"title: Bad: colon\ndraft: true", "order: bad\naudience: agents", "unknown: field"} {
		body, _, present, err := ParseFrontMatter("---\n" + broken + "\n---\nBody")
		require.Error(t, err)
		assert.True(t, present)
		assert.Equal(t, "Body", body)
	}
}

func TestFrontMatterIndentedDelimiters(t *testing.T) {
	body, meta, present, err := ParseFrontMatter("  --- \r\n  title: Example\r\n  ---\r\nPage")
	require.NoError(t, err)
	assert.True(t, present)
	assert.Equal(t, "Example", meta.Title)
	assert.Equal(t, "Page", body)

	body, _, present, err = ParseFrontMatter("  ---\ntitle: Example\n---\nPage")
	require.ErrorIs(t, err, ErrFrontMatterUnclosed)
	assert.True(t, present)
	assert.Empty(t, body)
}

func TestParseMalformedQuotedParameter(t *testing.T) {
	for _, separator := range []string{"\nImportant paragraph.\n", " More text "} {
		first := "{{< callout title=\"oops >}}" + separator
		nodes := Parse(first+"{{< icon name=\"check\" >}}", known("callout", "icon"))
		require.Len(t, nodes, 2)
		assert.Equal(t, first, nodes[0].Text)
		require.NotNil(t, nodes[1].Shortcode)
		assert.Equal(t, "check", nodes[1].Shortcode.Params.Get("name"))
	}
	self, ok := readTag("{{< card href= />}}", 0)
	require.True(t, ok)
	assert.True(t, self.self)
	assert.Empty(t, self.params.Get("href"))
	row, ok := readTag("{{< card href= title=\"X\" >}}", 0)
	require.True(t, ok)
	assert.Empty(t, row.params.Get("href"))
	assert.Equal(t, "X", row.params.Get("title"))
	root, ok := readTag("{{< card href=/ >}}", 0)
	require.True(t, ok)
	assert.Equal(t, "/", root.params.Get("href"))
}

func TestParseEscapedTagParity(t *testing.T) {
	for i := 0; i < 5; i++ {
		body := strings.Repeat("\\", i) + "{{< icon name=check >}}"
		found := shortcodes(Parse(body, known("icon")))
		assert.Len(t, found, 1-i%2, body)
	}
}

func TestParseFenceBoundaries(t *testing.T) {
	body := "> ~~~go\n> line 1\n~~~\n{{< callout >}}\ninside fence\n{{< /callout >}}\n~~~\n"
	assert.Empty(t, shortcodes(Parse(body, known("callout", "go"))))
	fences := Fences(body)
	require.Len(t, fences, 1)
	assert.Equal(t, "{{< callout >}}\ninside fence\n{{< /callout >}}\n", fences[0].Code)

	fences = Fences("~~~\x60\ncode\n~~~\n\n\x60\x60\x60~\ncode\n\x60\x60\x60\n")
	require.Len(t, fences, 2)
	assert.Equal(t, "~~~", fences[0].Marker)
	assert.Equal(t, "\x60", fences[0].Language)
	assert.Equal(t, "\x60\x60\x60", fences[1].Marker)
	assert.Equal(t, "~", fences[1].Language)
	for _, body := range []string{
		">\t~~~figure\n>\t{}\n>\t~~~\n",
		"- Item\n\n\t~~~figure\n\t{}\n\t~~~\n",
	} {
		found := shortcodes(Parse(body, known("figure")))
		require.Len(t, found, 1, body)
		assert.Equal(t, "figure", found[0].Name)
		assert.Equal(t, strings.Index(body, "~~~"), found[0].Offset)
		assert.Equal(t, "{}", string(found[0].Body))
	}
}

func TestParseIndentedRunAfterShortcode(t *testing.T) {
	for _, prefix := range []string{"", "> "} {
		body := prefix + "{{< callout >}}\n" + prefix + "    {{< icon >}}\n" + prefix + "    {{< partial note.md >}}\n" + prefix + "{{< /callout >}}"
		found := shortcodes(Parse(body, known("callout", "icon", "partial")))
		require.Len(t, found, 1, body)
		assert.Empty(t, found[0].Children())
		assert.Empty(t, shortcodes(Parse(body, known("partial"))))
	}
}

func TestParseIndentedRunAfterMultilineTag(t *testing.T) {
	body := "Text.\n{{< callout\n  title=\"Example\" >}}\n    {{< icon >}}\n{{< /callout >}}"
	found := shortcodes(Parse(body, known("callout", "icon")))
	require.Len(t, found, 1)
	assert.Empty(t, found[0].Children())
}
