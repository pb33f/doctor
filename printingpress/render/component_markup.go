// Copyright 2024-2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io
// SPDX-License-Identifier: Apache-2.0

package render

import (
	"fmt"
	"html"
	"html/template"
	"regexp"
	"strconv"
	"strings"

	ppmodel "github.com/pb33f/doctor/printingpress/model"
)

// The writers in this file write a component together with the markup it
// renders, marked data-pp-ssr, so the page is drawn complete before any script
// runs and nothing moves when the component takes over. Each one mirrors a
// component's template; keep them in step.

// nodeIcons maps a node type to the Bootstrap icon pp-model-icon draws for it.
var nodeIcons = map[string]string{
	"document": "stars", "schema": "box", "schemas": "box", "types": "diagram-3",
	"mediaType": "code-slash", "xml": "code-slash", "header": "envelope", "headers": "envelope",
	"example": "chat-left-quote", "examples": "chat-left-quote", "encoding": "box-seam",
	"requestBody": "box-arrow-in-right", "requestBodies": "box-arrow-in-right",
	"parameter": "braces-asterisk", "parameters": "braces-asterisk", "serverVariable": "braces-asterisk",
	"query": "question-lg", "cookie": "cookie", "link": "link", "links": "link",
	"response": "box-arrow-left", "responses": "box-arrow-left",
	"operation": "gear-wide-connected", "operations": "gear-wide-connected",
	"securityScheme": "shield-lock", "securitySchemes": "shield-lock", "security": "shield-lock",
	"callback": "telephone-outbound", "callbacks": "telephone-outbound", "pathItem": "geo", "pathItems": "geo",
	"server": "hdd-network", "servers": "hdd-network", "paths": "compass", "components": "boxes",
	"contact": "person-circle", "license": "patch-check", "upload": "upload", "info": "info-square",
	"tag": "tag", "tags": "tags", "version": "award", "extensions": "plug", "extension": "plug",
	"webhook": "arrow-clockwise", "webhooks": "arrow-clockwise", "noExample": "exclamation-circle",
	"polymorphic": "diagram-3", "error": "x-square", "warning": "exclamation-triangle",
	"rolodex-dir": "folder", "rolodex-file": "journal-code", "js": "filetype-js", "php": "filetype-php",
	"py": "filetype-py", "html": "filetype-html", "md": "markdown", "java": "filetype-java",
	"externalDocs": "journals", "rb": "filetype-rb", "expand-node": "node-plus", "pov-mode": "binoculars",
}

func iconForNodeType(nodeType string) string {
	if icon, ok := nodeIcons[nodeType]; ok {
		return icon
	}
	return "box"
}

// modelIconMarkup is pp-model-icon as it renders.
func modelIconMarkup(icon, size, color, owner string) string {
	size = html.EscapeString(size)
	color = html.EscapeString(color)
	return fmt.Sprintf(`<pp-model-icon icon="%s" size="%s" color="%s"%s><wa-icon name="%s" data-fresh="%s" class="pp-model-icon__icon %s %s"></wa-icon></pp-model-icon>`,
		html.EscapeString(icon), size, color, ssrAttrs(owner), iconForNodeType(icon), html.EscapeString(icon), size, color)
}

// IconMarkup is an icon of the site or the theme, by name: a shape the icon
// sheet (pp-icons.css) draws in the colour of the text around it. A name with
// no file draws nothing and keeps its space. An empty name writes nothing.
func IconMarkup(name string) template.HTML {
	if name = strings.TrimSpace(name); name == "" {
		return ""
	}
	return template.HTML(`<span class="pp-icon" data-icon="` + html.EscapeString(name) + `" aria-hidden="true"></span>`)
}

// copyButtonIcons are the two faces of a copy button: the idle one, and the
// tick it shows after a copy. They are drawn inline so the button is complete
// in the page as written. static/pp-copy.js holds the same markup.
const copyButtonIcons = `<svg class="pp-copy-idle" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect x="5.5" y="5.5" width="8" height="8" rx="1.6"/><path d="M10.5 5.5v-1.4A1.6 1.6 0 0 0 8.9 2.5H4.1a1.6 1.6 0 0 0-1.6 1.6v4.8a1.6 1.6 0 0 0 1.6 1.6h1.4"/></svg>` +
	`<svg class="pp-copy-done" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="m3.5 8.5 3 3 6-7"/></svg>`

// CopyButtonMarkup is a button that copies text when pressed
// (static/pp-copy.js). Empty text writes nothing.
func CopyButtonMarkup(text string) template.HTML {
	if text == "" {
		return ""
	}
	return template.HTML(`<button type="button" class="pp-copy" data-pp-copy="` + html.EscapeString(text) + `" aria-label="Copy" title="Copy">` + copyButtonIcons + `</button>`)
}

// IconTitleMarkup is a page title with its icon: pp-icon-title as it renders.
func IconTitleMarkup(icon, heading string) template.HTML {
	if heading == "" {
		return template.HTML(fmt.Sprintf(`<pp-icon-title icon="%s"></pp-icon-title>`, html.EscapeString(icon)))
	}
	return template.HTML(fmt.Sprintf(`<pp-icon-title icon="%s" heading="%s"%s>%s<h1>%s</h1></pp-icon-title>`,
		html.EscapeString(icon), html.EscapeString(heading), ssrAttrs("page"),
		modelIconMarkup(icon, "huge", "primary", "pp-icon-title"), html.EscapeString(heading)))
}

// HTTPMethodMarkup is the method tag of an operation header: pp-http-method
// as it renders, at its default size.
func HTTPMethodMarkup(method string) template.HTML {
	return HTTPMethodMarkupOwned(method, "page")
}

// HTTPMethodMarkupOwned is HTTPMethodMarkup inside the component named by
// owner.
func HTTPMethodMarkupOwned(method, owner string) template.HTML {
	lower := strings.ToLower(method)
	return template.HTML(fmt.Sprintf(`<pp-http-method method="%s"%s><span class="pp-http-method__tag medium %s"><span class="pp-http-method__label">%s</span></span></pp-http-method>`,
		html.EscapeString(method), ssrAttrs(owner), html.EscapeString(lower), html.EscapeString(strings.ToUpper(method))))
}

// HTTPMethodTinyMarkup is pp-http-method with tiny set, inside the component
// named by owner.
func HTTPMethodTinyMarkup(method, owner string) template.HTML {
	lower := strings.ToLower(method)
	return template.HTML(fmt.Sprintf(`<pp-http-method method="%s" tiny%s><span class="pp-http-method__tag small %s"><span class="pp-http-method__label">%s</span></span></pp-http-method>`,
		html.EscapeString(method), ssrAttrs(owner), html.EscapeString(lower), html.EscapeString(strings.ToUpper(method))))
}

// AsyncAPIActionMarkup is pp-asyncapi-action as it renders, inside the
// component named by owner.
func AsyncAPIActionMarkup(action, size, owner string) template.HTML {
	var w strings.Builder
	writeAsyncAPIAction(&w, action, size, owner)
	return template.HTML(w.String())
}

// ModelIconMarkup is pp-model-icon as it renders, inside the component named
// by owner.
func ModelIconMarkup(icon, size, color, owner string) template.HTML {
	return template.HTML(modelIconMarkup(icon, size, color, owner))
}

var operationPathParameter = regexp.MustCompile(`\{([^}]+)\}`)

// OperationPathMarkup is a path with its slashes and parameters marked:
// pp-render-operation-path as it renders.
func OperationPathMarkup(path string, nowrap bool) template.HTML {
	return OperationPathMarkupOwned(path, nowrap, "page")
}

// OperationPathMarkupOwned is OperationPathMarkup inside the component named
// by owner.
func OperationPathMarkupOwned(path string, nowrap bool, owner string) template.HTML {
	var w strings.Builder
	slashes := func(text string) {
		for i, piece := range strings.Split(text, "/") {
			if i > 0 {
				w.WriteString(`<span class="slash">/</span>`)
			}
			w.WriteString(html.EscapeString(piece))
		}
	}
	last := 0
	for _, match := range operationPathParameter.FindAllStringSubmatchIndex(path, -1) {
		slashes(path[last:match[0]])
		w.WriteString(`<span class="bracket">{</span><span class="param">` + html.EscapeString(path[match[2]:match[3]]) + `</span><span class="bracket">}</span>`)
		last = match[1]
	}
	slashes(path[last:])
	parts := w.String()
	attrs := ` path="` + html.EscapeString(path) + `"`
	if nowrap {
		attrs += ` nowrap`
		parts = `<div class="pp-render-operation-path__nowrap">` + parts + `</div>`
	}
	return template.HTML(`<pp-render-operation-path` + attrs + ssrAttrs(owner) + `>` + parts + `</pp-render-operation-path>`)
}

// RawViewerButtonMarkup is what pp-raw-viewer-btn renders: a button that
// opens the raw object, and its tooltip. id is the component's id.
func RawViewerButtonMarkup(id string) template.HTML {
	return template.HTML(fmt.Sprintf(`<span class="raw-viewer-box"><button type="button" id="%s-button" class="raw-viewer-button" aria-label="View raw object"><wa-icon name="braces" aria-hidden="true"></wa-icon></button></span><wa-tooltip for="%s-button">View raw object</wa-tooltip>`,
		html.EscapeString(id), html.EscapeString(id)))
}

// ViolationStatsMarkup is a page's lint summary: pp-violation-stats with
// its counts, as it renders in developer mode. With no problems, the element
// draws nothing, as the component does.
func ViolationStatsMarkup(scopeLabel string, counts ppmodel.ViolationCounts) template.HTML {
	attrs := ""
	if scopeLabel != "" {
		attrs = ` data-scope-label="` + html.EscapeString(scopeLabel) + `"`
	}
	if counts.Total() <= 0 {
		return template.HTML(`<pp-violation-stats` + attrs + `></pp-violation-stats>`)
	}
	var w strings.Builder
	w.WriteString(`<pp-violation-stats` + attrs + ssrAttrs("page") + `><div class="stats" role="group" aria-label="Diagnostics">`)
	stat := func(count int, severity, icon, singular, plural string) {
		if count <= 0 {
			return
		}
		label := singular
		if count != 1 {
			label = plural
		}
		fmt.Fprintf(&w, `<div class="stat %s"><wa-icon name="%s" aria-hidden="true"></wa-icon><span class="label">%s</span><span class="violation">%s</span></div>`,
			severity, icon, strconv.Itoa(count), label)
	}
	stat(counts.Errors, "err", "exclamation-square", "error", "errors")
	stat(counts.Warns, "warn", "exclamation-triangle", "warning", "warnings")
	stat(counts.Infos, "info", "info-square", "info", "infos")
	w.WriteString(`<button type="button" class="details-button">OPEN PROBLEMS</button></div></pp-violation-stats>`)
	return template.HTML(w.String())
}
