// Copyright 2024-2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io
// SPDX-License-Identifier: Apache-2.0

package printingpress

import (
	"encoding/json"
	"fmt"
	"html"
	"html/template"
	"regexp"
	"strings"

	"github.com/pb33f/doctor/printingpress/content"
	ppmodel "github.com/pb33f/doctor/printingpress/model"
	"github.com/pb33f/doctor/printingpress/render"
	"github.com/pb33f/doctor/printingpress/theme"
	"github.com/yuin/goldmark"
)

// reservedShortcodes are handled before shortcodes expand: partials are
// included, and audience blocks are kept or dropped.
var reservedShortcodes = map[string]bool{"partial": true, "agents": true, "humans": true}

// ShortcodeData is what a shortcode template gets.
type ShortcodeData struct {
	Name string
	// Params are the tag's parameters.
	Params content.Params
	// Data is a fenced shortcode's JSON body.
	Data map[string]any
	// Inner is the content between the tags: HTML in name.html, Markdown in
	// name.md.
	Inner template.HTML
	// Children are the shortcodes directly inside this one, such as the tabs
	// of a tab group, ready for the parent to lay out.
	Children []*ShortcodeData
	// ID is unique on the page, for element ids.
	ID string
	// Blocks are the code blocks written inside the shortcode, for a code
	// group to lay out. Empty in name.md.
	Blocks []ShortcodeCodeBlock
	// Operation is the API operation an operation shortcode names, with its
	// hrefs from this page. It is nil for other shortcodes, and when the site
	// has no such operation.
	Operation *ShortcodeOperation
	// OperationError says why an operation shortcode has no Operation.
	OperationError string

	asset  func(string) string
	link   func(string) string
	appURL string
}

// ShortcodeCodeBlock is one code block inside a shortcode.
type ShortcodeCodeBlock struct {
	// Title is the fence's title= value, else its language.
	Title    string
	Language string
	// HTML is the block drawn as the page draws code.
	HTML template.HTML
}

// Get is a parameter, or a field of the JSON body, by name.
func (d *ShortcodeData) Get(key string) any {
	if value := d.Params.Get(key); value != "" {
		return value
	}
	if d.Data != nil {
		if value, ok := d.Data[key]; ok {
			return value
		}
	}
	return ""
}

// Has reports whether the parameter or JSON field is set.
func (d *ShortcodeData) Has(key string) bool {
	value := d.Get(key)
	if text, ok := value.(string); ok {
		return text != ""
	}
	return value != nil
}

// Asset copies a file the page refers to (an image, a video, a PDF) into the
// output and returns its href from the page. path is relative to the page's
// source file, as in Markdown. In name.md, write paths as given: the page's
// Markdown pass rewrites them.
func (d *ShortcodeData) Asset(path string) string {
	if d.asset == nil || strings.TrimSpace(path) == "" {
		return path
	}
	return d.asset(path)
}

// Link points a link written in a shortcode at its page, as a Markdown link
// in the page would be (other.md becomes other.html).
func (d *ShortcodeData) Link(target string) string {
	if d.link == nil || strings.TrimSpace(target) == "" {
		return target
	}
	return d.link(target)
}

// AppLink is a link into the product the docs describe (the site's appURL):
// an app route such as "#agent" or "/settings" joins the address; an
// absolute URL stays as it is. It is empty when the site sets no appURL, so
// a template can draw a link only when there is one.
func (d *ShortcodeData) AppLink(target string) string {
	return appLink(d.appURL, target)
}

// appLink joins a route of the product the docs describe to the product's
// address. An absolute URL stays as it is. It is empty when there is no
// address to join a route to.
func appLink(appURL, target string) string {
	target = strings.TrimSpace(target)
	base := strings.TrimRight(strings.TrimSpace(appURL), "/")
	switch {
	case strings.HasPrefix(target, "http://") || strings.HasPrefix(target, "https://"):
		return target
	case base == "":
		return ""
	case target == "":
		return base + "/"
	case strings.HasPrefix(target, "/"):
		return base + target
	default:
		return base + "/" + target
	}
}

// shortcodeExpander renders one content page's shortcodes.
type shortcodeExpander struct {
	pp        *PrintingPress
	ctx       *contentPageContext
	page      *ppmodel.ContentPage
	stack     *theme.Stack
	extension goldmark.Extender
	ordinal   int
	// warned holds the operation references already warned about, so the
	// HTML and Markdown passes warn once.
	warned map[string]bool
}

func (pp *PrintingPress) newShortcodeExpander(ctx *contentPageContext, page *ppmodel.ContentPage, extension goldmark.Extender) *shortcodeExpander {
	return &shortcodeExpander{pp: pp, ctx: ctx, page: page, stack: pp.shortcodeTheme(), extension: extension}
}

// shortcodeTheme is the theme whose shortcodes content pages use, loaded once.
func (pp *PrintingPress) shortcodeTheme() *theme.Stack {
	if pp.contentTheme != nil {
		return pp.contentTheme
	}
	selection, layouts := "", ""
	if pp.site != nil {
		selection, layouts = pp.site.Theme, pp.site.SiteLayouts
	}
	stack, err := render.LoadTheme(selection, layouts)
	if err != nil {
		pp.warnContentPage("theme could not be loaded; shortcodes stay as written", selection, err)
		return nil
	}
	pp.contentTheme = stack
	return stack
}

func (e *shortcodeExpander) isShortcode(name string) bool {
	return !reservedShortcodes[name] && e.stack.HasShortcode(name)
}

func (e *shortcodeExpander) parse(body string) ([]content.Node, bool) {
	if e.stack == nil || (!strings.Contains(body, "{{<") && !strings.Contains(body, "```") && !strings.Contains(body, "~~~")) {
		return nil, false
	}
	nodes := content.Parse(body, e.isShortcode)
	for _, node := range nodes {
		if node.Shortcode != nil {
			return nodes, true
		}
	}
	return nil, false
}

// HTML renders a page body with its shortcodes drawn.
func (e *shortcodeExpander) HTML(body string) string {
	nodes, ok := e.parse(body)
	if !ok {
		return e.markdownHTML(body)
	}
	return e.nodesHTML(nodes)
}

func (e *shortcodeExpander) markdownHTML(body string) string {
	if e.extension != nil {
		return renderMarkdownWithExtensions(body, e.pp.engineConfig.NoMermaid, e.extension)
	}
	return renderMarkdown(body, e.pp.engineConfig.NoMermaid)
}

// nodesHTML renders the Markdown around the shortcodes with a placeholder
// for each one, then puts each shortcode's HTML in its placeholder. A block
// shortcode's placeholder sits in a paragraph of its own, which the swap
// replaces whole, so blank lines inside a shortcode never end it early.
func (e *shortcodeExpander) nodesHTML(nodes []content.Node) string {
	var source strings.Builder
	type swap struct{ token, html string }
	var swaps []swap
	for _, node := range nodes {
		sc := node.Shortcode
		if sc == nil {
			source.WriteString(node.Text)
			continue
		}
		data, ok := e.data(sc, false)
		if !ok {
			source.WriteString(sc.Source)
			continue
		}
		out, found, err := e.stack.ShortcodeHTML(sc.Name, data)
		switch {
		case err != nil:
			e.warn(sc, "shortcode template failed", err)
			out = template.HTML(`<pre class="pp-shortcode-error">` + html.EscapeString(sc.Source) + `</pre>`)
		case !found:
			out = data.Inner
		}
		e.ordinal++
		token := fmt.Sprintf("PPSHORTCODE%06dZ", e.ordinal)
		swaps = append(swaps, swap{token, string(out)})
		if sc.Block {
			source.WriteString("\n\n" + token + "\n\n")
		} else {
			source.WriteString(token)
		}
	}
	rendered := e.markdownHTML(source.String())
	for _, s := range swaps {
		rendered = strings.Replace(rendered, "<p>"+s.token+"</p>", s.html, 1)
		rendered = strings.Replace(rendered, s.token, s.html, 1)
	}
	return rendered
}

// Markdown writes a page body for page.md: each shortcode becomes its name.md
// output, or its inner Markdown when it has no name.md.
func (e *shortcodeExpander) Markdown(body string) string {
	nodes, ok := e.parse(body)
	if !ok {
		return body
	}
	return e.nodesMarkdown(nodes)
}

func (e *shortcodeExpander) nodesMarkdown(nodes []content.Node) string {
	var out strings.Builder
	for _, node := range nodes {
		sc := node.Shortcode
		if sc == nil {
			out.WriteString(node.Text)
			continue
		}
		data, ok := e.data(sc, true)
		if !ok {
			out.WriteString(sc.Source)
			continue
		}
		text, found, err := e.stack.ShortcodeMarkdown(sc.Name, data)
		switch {
		case err != nil:
			e.warn(sc, "shortcode Markdown template failed", err)
			text = string(data.Inner)
		case !found:
			text = string(data.Inner)
		}
		if sc.Block {
			out.WriteString("\n\n" + strings.TrimSpace(text) + "\n\n")
		} else {
			out.WriteString(text)
		}
	}
	return out.String()
}

// data builds a shortcode's template data. ok is false when a fenced body
// does not decode: the fence then stays a code block, and the build warns.
func (e *shortcodeExpander) data(sc *content.Shortcode, markdown bool) (*ShortcodeData, bool) {
	e.ordinal++
	data := &ShortcodeData{
		Name:   sc.Name,
		Params: sc.Params,
		ID:     fmt.Sprintf("pp-%s-%d", sc.Name, e.ordinal),
		asset:  e.asset,
		link:   e.link,
	}
	if e.pp.site != nil {
		data.appURL = e.pp.site.AppURL
	}
	if sc.Fenced {
		if err := json.Unmarshal(sc.Body, &data.Data); err != nil || data.Data == nil {
			if err == nil {
				err = fmt.Errorf("the body is not a JSON object")
			}
			e.warn(sc, "shortcode body is not valid JSON; leaving the fence as code", err)
			return nil, false
		}
	}
	if sc.Name == operationShortcode {
		e.operation(sc, data)
	}
	if markdown {
		data.Inner = template.HTML(strings.TrimSpace(e.nodesMarkdown(sc.Inner)))
	} else if len(sc.Inner) > 0 {
		data.Inner = template.HTML(e.nodesHTML(sc.Inner))
		data.Blocks = e.codeBlocks(sc.Inner)
	}
	for _, child := range sc.Children() {
		if childData, ok := e.data(child, markdown); ok {
			data.Children = append(data.Children, childData)
		}
	}
	return data, true
}

func (e *shortcodeExpander) asset(path string) string {
	if href, ok := e.pp.rewriteContentPageAsset(e.ctx, e.page, path); ok {
		return href
	}
	return path
}

func (e *shortcodeExpander) link(target string) string {
	if href, ok := e.pp.rewriteContentPageLink(e.ctx, e.page, target); ok {
		return href
	}
	return target
}

// codeBlockFence finds the backtick code blocks in a shortcode's inner
// text: the language, the rest of the info string, then the code.
var codeBlockFence = regexp.MustCompile(`(?ms)^[ \t]*` + "```" + `+[ \t]*([^\s` + "`" + `]*)([^\n]*)\n(.*?)^[ \t]*` + "```" + `+[ \t]*$`)

var codeBlockTitle = regexp.MustCompile(`title=(?:"([^"]*)"|(\S+))`)

func (e *shortcodeExpander) codeBlocks(nodes []content.Node) []ShortcodeCodeBlock {
	var blocks []ShortcodeCodeBlock
	for _, node := range nodes {
		if node.Shortcode != nil || !strings.Contains(node.Text, "```") && !strings.Contains(node.Text, "~~~") {
			continue
		}
		for _, match := range codeBlockFence.FindAllStringSubmatch(node.Text, -1) {
			language, info := match[1], match[2]
			title := language
			if found := codeBlockTitle.FindStringSubmatch(info); found != nil {
				title = found[1] + found[2]
			}
			fence := "```" + language + "\n" + match[3] + "```\n"
			blocks = append(blocks, ShortcodeCodeBlock{Title: title, Language: language, HTML: template.HTML(e.markdownHTML(fence))})
		}
	}
	return blocks
}

func (e *shortcodeExpander) warn(sc *content.Shortcode, message string, err error) {
	e.pp.warnContentPage(message, fmt.Sprintf("%s:%d (%s)", e.page.SourcePath, sc.Line, sc.Name), err)
}
