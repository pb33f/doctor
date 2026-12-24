// Copyright 2024-2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io
// SPDX-License-Identifier: Apache-2.0

package printingpress

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html"
	"html/template"
	"path"
	"regexp"
	"strconv"
	"strings"

	"github.com/pb33f/doctor/printingpress/content"
	"github.com/pb33f/doctor/printingpress/internal/pppaths"
	ppmodel "github.com/pb33f/doctor/printingpress/model"
	"github.com/pb33f/doctor/printingpress/render"
	"github.com/pb33f/doctor/printingpress/theme"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
)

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
	// Operation is the API operation an operation shortcode names, with its
	// hrefs from this page. It is nil for other shortcodes, and when the site
	// has no such operation.
	Operation *ShortcodeOperation
	// OperationError says why an operation shortcode has no Operation.
	OperationError string

	expander   *shortcodeExpander
	blockNodes []content.Node
	blocks     []ShortcodeCodeBlock
	appURL     string
}

// ShortcodeCodeBlock is one code block inside a shortcode.
type ShortcodeCodeBlock struct {
	// Title is the fence's title= value, else its language.
	Title    string
	Language string
	// HTML is the block drawn as the page draws code.
	HTML template.HTML
}

// Blocks returns the inner code samples for an HTML template. Highlight
// them only when requested, once per shortcode. Markdown uses Inner.
func (d *ShortcodeData) Blocks() []ShortcodeCodeBlock {
	if d.blockNodes != nil {
		d.blocks = d.expander.codeBlocks(applyAudienceBlocks(d.blockNodes, false))
		d.blockNodes = nil
	}
	return d.blocks
}

// PositiveInt returns a positive integer parameter or zero if it is invalid.
func (d *ShortcodeData) PositiveInt(key string) int {
	value, err := strconv.Atoi(strings.TrimSpace(fmt.Sprint(d.Get(key))))
	if err != nil || value <= 0 {
		return 0
	}
	return value
}

// VideoID returns a YouTube or Vimeo identifier suitable for an embed path.
// A URL or a path is not a video identifier.
func (d *ShortcodeData) VideoID(provider string) string {
	if provider != "youtube" && provider != "vimeo" {
		return ""
	}
	var id string
	switch value := d.Get(provider).(type) {
	case string:
		id = strings.TrimSpace(value)
	case float64:
		// JSON video IDs may be numbers. Keep their decimal digits.
		id = strconv.FormatFloat(value, 'f', -1, 64)
	default:
		return ""
	}
	for _, c := range id {
		if c >= '0' && c <= '9' {
			continue
		}
		if provider == "youtube" && (c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '-' || c == '_') {
			continue
		}
		return ""
	}
	return id
}

// MarkdownDestination escapes a path or URL for use inside a Markdown link.
func (d *ShortcodeData) MarkdownDestination(value any) string {
	return markdownDestination.Replace(fmt.Sprint(value))
}

// MarkdownLabel escapes text for a Markdown link or image label.
func (d *ShortcodeData) MarkdownLabel(value any) string {
	return markdownLinkLabel(fmt.Sprint(value))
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
		return text != "" && (key != "open" || !strings.EqualFold(text, "false"))
	}
	if flag, ok := value.(bool); ok {
		return flag
	}
	return value != nil
}

// Asset copies a file the page refers to (an image, a video, a PDF) into the
// output and returns its href from the page. path is relative to the page's
// source file, as in Markdown. In name.md, use MarkdownDestination so
// the Markdown pass can resolve the original path.
func (d *ShortcodeData) Asset(path string) string {
	if d.expander == nil || strings.TrimSpace(path) == "" {
		return path
	}
	return d.expander.asset(path)
}

// ThemeAsset is the href, from the page, of one of the theme's own asset
// files, by its path in the theme's assets folder ("img/mark.svg"): what
// .Head.Asset is to a layout. The file comes from the theme or the nearest
// parent that has it. Nothing is copied: a build writes every theme asset.
func (d *ShortcodeData) ThemeAsset(name string) string {
	if d.expander == nil || strings.TrimSpace(name) == "" {
		return name
	}
	return d.expander.themeAsset(name)
}

// Link points a link written in a shortcode at its page, as a Markdown link
// in the page would be (other.md becomes other.html).
func (d *ShortcodeData) Link(target string) string {
	if d.expander == nil || strings.TrimSpace(target) == "" {
		return target
	}
	return d.expander.link(target)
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
	sources   []contentSourceSpan
	renderer  goldmark.Markdown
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
	return name == "agents" || name == "humans" || (name != "partial" && e.stack.HasShortcode(name))
}

// applyAudienceBlocks unwraps the matching blocks before Markdown rendering.
// An audience block can enclose any number of code fences and shortcodes.
func applyAudienceBlocks(nodes []content.Node, forAgents bool) []content.Node {
	var out []content.Node
	start := 0
	for i, node := range nodes {
		sc := node.Shortcode
		if sc == nil || (sc.Name != "agents" && sc.Name != "humans") {
			continue
		}
		out = append(out, nodes[start:i]...)
		start = i + 1
		if !sc.Paired {
			out = append(out, content.Node{Text: sc.Source})
		} else if (sc.Name == "agents") == forAgents {
			out = append(out, applyAudienceBlocks(sc.Inner, forAgents)...)
		} else if strings.Contains(sc.Indent, ">") && start < len(nodes) {
			// The removed tag occupied a quote line. A bare newline here
			// would split the surrounding quote into two separate blocks.
			if first, rest, ok := strings.Cut(nodes[start].Text, "\n"); ok && strings.TrimSpace(first) == "" {
				out = append(out, content.Node{Text: rest})
				start++
			}
		}
	}
	if start == 0 {
		return nodes
	}
	return append(out, nodes[start:]...)
}

// Goldmark generates IDs from source lines before it parses inline HTML.
type shortcodeIDs struct{ parser.IDs }

var shortcodeMarker = regexp.MustCompile("<pp-sc-[0-9]+/>")

func (ids shortcodeIDs) Generate(value []byte, kind ast.NodeKind) []byte {
	if bytes.Contains(value, []byte("<pp-sc-")) {
		value = shortcodeMarker.ReplaceAll(value, nil)
	}
	return ids.IDs.Generate(value, kind)
}

func (e *shortcodeExpander) markdownHTML(body string) string {
	if body == "" {
		return ""
	}
	if e.renderer == nil {
		e.renderer = newMarkdownRenderer(!e.pp.engineConfig.NoMermaid, e.extension)
	}
	body = rewriteMarkdownSource(body, nil, func(raw string) (string, bool) {
		return e.pp.rewriteContentPageAsset(e.ctx, e.page, raw)
	})
	ids := shortcodeIDs{parser.NewContext().IDs()}
	context := parser.NewContext(parser.WithIDs(ids))
	var out bytes.Buffer
	if err := e.renderer.Convert([]byte(body), &out, parser.WithContext(context)); err != nil {
		return body
	}
	return out.String()
}

// renderNodes produces both Inner and Children in one traversal. A block
// comment interrupts the paragraph without disturbing the list or quote it
// belongs to. Inline HTML markers are omitted from Markdown image alt text.
func (e *shortcodeExpander) renderNodes(nodes []content.Node, markdown bool) (string, []*ShortcodeData) {
	var source strings.Builder
	var children []*ShortcodeData
	var swaps []string
	for _, node := range applyAudienceBlocks(nodes, markdown) {
		sc := node.Shortcode
		if sc == nil {
			source.WriteString(node.Text)
			continue
		}
		data, ok := e.data(sc, markdown)
		if !ok {
			source.WriteString(sc.Source)
			continue
		}
		children = append(children, data)
		if markdown {
			text, found, err := e.stack.ShortcodeMarkdown(sc.Name, data)
			if err != nil {
				e.warn(sc, "shortcode Markdown template failed", err)
			}
			if err != nil || !found {
				text = string(data.Inner)
			}
			if sc.Block {
				text = strings.TrimSpace(text)
				if sc.Indent == "" {
					text = "\n\n" + text + "\n\n"
				} else {
					text = strings.ReplaceAll(text, "\n", "\n"+sc.Indent)
				}
			}
			source.WriteString(text)
			continue
		}
		out, found, err := e.stack.ShortcodeHTML(sc.Name, data)
		switch {
		case err != nil:
			e.warn(sc, "shortcode template failed", err)
			out = template.HTML("<pre class=\"pp-shortcode-error\">" + html.EscapeString(sc.Source) + "</pre>")
		case !found:
			out = data.Inner
		}
		token := fmt.Sprintf("<pp-sc-%d/>", e.ordinal)
		if sc.Block {
			token = fmt.Sprintf("<!--pp-sc-%d-->", e.ordinal)
		}
		swaps = append(swaps, token, string(out))
		source.WriteString(token)
	}
	if markdown {
		return source.String(), children
	}
	rendered := e.markdownHTML(source.String())
	if len(swaps) > 0 {
		rendered = strings.NewReplacer(swaps...).Replace(rendered)
	}
	return rendered, children
}

// data builds a shortcode's template data. ok is false when a fenced body
// does not decode: the fence then stays a code block, and the build warns.
func (e *shortcodeExpander) data(sc *content.Shortcode, markdown bool) (*ShortcodeData, bool) {
	e.ordinal++
	data := &ShortcodeData{
		Name:     sc.Name,
		Params:   sc.Params,
		ID:       fmt.Sprintf("pp-%s-%d", sc.Name, e.ordinal),
		expander: e,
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
	if len(sc.Inner) > 0 {
		inner, children := e.renderNodes(sc.Inner, markdown)
		if markdown {
			inner = strings.Trim(inner, "\r\n")
			if strings.HasPrefix(inner, "    ") || strings.HasPrefix(inner, "\t") {
				// A template may prepend a heading on the same line. Keep
				// indented code on its own, with its leading spaces intact.
				inner = "\n\n" + inner
			} else {
				inner = strings.TrimSpace(inner)
			}
		} else {
			if !sc.Block {
				inner = strings.TrimSpace(inner)
				if strings.HasPrefix(inner, "<p>") && strings.HasSuffix(inner, "</p>") && strings.Count(inner, "<p>") == 1 {
					inner = inner[3 : len(inner)-4]
				}
			}
			data.blockNodes = sc.Inner
		}
		data.Inner, data.Children = template.HTML(inner), children
	}
	return data, true
}

func (e *shortcodeExpander) asset(path string) string {
	if href, ok := e.pp.rewriteContentPageAsset(e.ctx, e.page, path); ok {
		return href
	}
	return path
}

// themeAsset is the href, from the page, of a file in the theme's assets
// folder. A build inside a site keeps no static folder of its own: its files
// are at the site's shared address.
func (e *shortcodeExpander) themeAsset(name string) string {
	if e.stack == nil {
		return name
	}
	file := path.Join(e.stack.AssetDir(), strings.TrimPrefix(path.Clean("/"+strings.TrimSpace(name)), "/"))
	if site := e.pp.site; site != nil {
		if shared := strings.TrimRight(strings.TrimSpace(site.SharedAssetBaseURL), "/"); shared != "" {
			file = strings.TrimPrefix(file, pppaths.DirStatic+"/")
			if isURLString(shared) || strings.HasPrefix(shared, "/") {
				return shared + "/" + file
			}
			return relativeContentHref(e.page.Href, shared+"/"+file)
		}
	}
	return relativeContentHref(e.page.Href, file)
}

func (e *shortcodeExpander) link(target string) string {
	if href, ok := e.pp.rewriteContentPageLink(e.ctx, e.page, target); ok {
		return href
	}
	return target
}

var codeBlockTitle = regexp.MustCompile(`title=(?:"([^"]*)"|(\S+))`)

func (e *shortcodeExpander) codeBlocks(nodes []content.Node) []ShortcodeCodeBlock {
	var blocks []ShortcodeCodeBlock
	for _, node := range nodes {
		if node.Shortcode != nil || !strings.Contains(node.Text, "```") && !strings.Contains(node.Text, "~~~") {
			continue
		}
		for _, block := range content.Fences(node.Text) {
			language, info := block.Language, block.Info
			title := language
			if found := codeBlockTitle.FindStringSubmatch(info); found != nil {
				title = found[1] + found[2]
			}
			fence := block.Marker + language + "\n" + block.Code + block.Marker + "\n"
			blocks = append(blocks, ShortcodeCodeBlock{Title: title, Language: language, HTML: template.HTML(e.markdownHTML(fence))})
		}
	}
	return blocks
}

func (e *shortcodeExpander) warn(sc *content.Shortcode, message string, err error) {
	offset := sc.Offset
	source, line := e.page.SourcePath, sc.Line+e.ctx.bodyLine[e.page.SourcePath]
	for i := len(e.sources) - 1; i >= 0; i-- {
		if span := e.sources[i]; span.offset <= sc.Offset {
			source, line = span.path, sc.Line+span.lineDelta
			offset += span.skipped
			break
		}
	}
	key := fmt.Sprintf("at:%d:%s", offset, message)
	if e.warned[key] {
		return
	}
	if e.warned == nil {
		e.warned = make(map[string]bool)
	}
	e.warned[key] = true
	e.pp.warnContentPage(message, fmt.Sprintf("%s:%d (%s)", source, line, sc.Name), err)
}
