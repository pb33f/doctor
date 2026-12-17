// Copyright 2024-2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io
// SPDX-License-Identifier: Apache-2.0

package render

import (
	"fmt"
	"html"
	"html/template"
	"strconv"
	"strings"
	"time"

	ppmodel "github.com/pb33f/doctor/printingpress/model"
)

// NavMarkupParams is what the navigation column of one API page shows.
type NavMarkupParams struct {
	BaseURL       string
	ActiveSlug    string
	DeveloperMode bool
	Tags          []*ppmodel.NavTag
	ModelGroups   []*ppmodel.NavModelGroup
	Webhooks      []*ppmodel.NavOperation
	Pages         []*ppmodel.ContentPage
	Header        *ppmodel.SiteHeaderContext
	// DocsExpiresAt and ArchiveExportURL are the hosted-docs controls.
	DocsExpiresAt    string
	ArchiveExportURL string
	// Now is the build time, for the docs expiry label.
	Now time.Time
}

// ssrAttrs marks a component whose rendered markup the server wrote, and
// names the component that rendered it, as the component's own render would.
func ssrAttrs(owner string) string {
	return ` data-pp-owner="` + owner + `" data-pp-ssr`
}

// writeNavMarkup writes the children pp-nav, pp-nav-tag and pp-nav-model-group
// render for this page: the same elements, classes and open groups. The page
// then looks the same before and after the components take over, so nothing
// moves. The shared nav data fills in offscreen rows on hydration.
func writeNavMarkup(w *strings.Builder, p NavMarkupParams) {
	local := func(w *strings.Builder) { writeLocalNav(w, p) }
	writeHostedArchiveControls(w, p.ArchiveExportURL)
	writeDocsExpiry(w, p.DocsExpiresAt, p.Now)
	if groups := multiContractGroups(p.Header); len(groups) > 0 {
		writeContractNavigation(w, p, groups, local)
		return
	}
	local(w)
}

func navClass(base string, flags ...string) string {
	parts := []string{base}
	for _, flag := range flags {
		if flag != "" {
			parts = append(parts, flag)
		}
	}
	return strings.Join(parts, " ")
}

// classList joins the flags that are set, for a class attribute with no base.
func classList(flags ...string) string {
	return strings.TrimSpace(navClass("", flags...))
}

func flag(on bool, name string) string {
	if on {
		return name
	}
	return ""
}

func currentPage(active bool) string {
	return flag(active, ` aria-current="page"`)
}

func writeLocalNav(w *strings.Builder, p NavMarkupParams) {
	overviewLabel := "API overview"
	overviewHref := DocHref(p.BaseURL, "index.html")
	if p.Header != nil {
		if label := strings.TrimSpace(p.Header.OverviewLabel); label != "" {
			overviewLabel = label
		}
		if p.Header.OverviewHref != "" {
			overviewHref = DocHref(p.BaseURL, p.Header.OverviewHref)
		}
	}
	fmt.Fprintf(w, `<a class="%s" href="%s"%s><wa-icon name="chevron-right" class="nav-home-chevron"></wa-icon>%s</a>`,
		navClass("nav-home", flag(p.ActiveSlug == "", "active")), html.EscapeString(overviewHref), currentPage(p.ActiveSlug == ""), html.EscapeString(overviewLabel))
	if p.DeveloperMode {
		fmt.Fprintf(w, `<a class="%s" href="%s"%s><wa-icon name="chevron-right" class="nav-home-chevron"></wa-icon>Diagnostics</a>`,
			navClass("nav-home diagnostics", flag(p.ActiveSlug == "diagnostics", "active")), html.EscapeString(DocHref(p.BaseURL, "diagnostics.html")), currentPage(p.ActiveSlug == "diagnostics"))
	}
	if len(p.Pages) > 0 {
		w.WriteString(`<div class="nav-section nav-pages-section"><h4>Guides</h4><ul class="nav-pages-list">`)
		for _, page := range p.Pages {
			label := page.Label
			if label == "" {
				label = page.Title
			}
			if label == "" {
				label = page.Slug
			}
			fmt.Fprintf(w, `<li><a class="%s" href="%s"%s><wa-icon name="chevron-right" class="nav-page-chevron"></wa-icon><span>%s</span></a></li>`,
				navClass("nav-page-link", flag(p.ActiveSlug == "content/"+page.Slug, "active")), html.EscapeString(DocHref(p.BaseURL, page.Href)), currentPage(p.ActiveSlug == "content/"+page.Slug), html.EscapeString(label))
		}
		w.WriteString(`</ul></div>`)
	}
	if len(p.Tags) > 0 || len(p.ModelGroups) > 0 || len(p.Webhooks) > 0 {
		// The filter box, as the component draws it, so it is in place
		// before the script runs; the component makes it work.
		w.WriteString(navFilterMarkup)
	}
	if len(p.Tags) > 0 {
		w.WriteString(`<div class="nav-section nav-operations-section"><h4>Operations</h4>`)
		for _, tag := range initialRows(p.Tags, p.ActiveSlug, navTagContainsSlug) {
			writeNavTag(w, p, tag, "pp-nav")
		}
		w.WriteString(`</div>`)
	}
	if len(p.ModelGroups) > 0 {
		w.WriteString(`<div class="nav-section nav-models-section"><h4>Models</h4>`)
		for _, group := range p.ModelGroups {
			writeNavModelGroup(w, p, group)
		}
		w.WriteString(`</div>`)
	}
	if len(p.Webhooks) > 0 {
		w.WriteString(`<div class="nav-section nav-webhooks-section"><h4>Webhooks</h4>`)
		writeNavTag(w, p, &ppmodel.NavTag{Name: "Webhooks", Summary: "Webhooks", Operations: p.Webhooks}, "pp-nav")
		w.WriteString(`</div>`)
	}
}

// The first 48 rows cover a tall desktop viewport. Keep the active branch
// even on very large APIs, without repeating the full index on every page.
const initialNavRows = 48

func initialRows[T any](rows []*T, slug string, active func(*T, string) bool) []*T {
	if len(rows) <= initialNavRows {
		return rows
	}
	first := rows[:initialNavRows:initialNavRows]
	if slug != "" {
		for _, row := range rows {
			if active(row, slug) {
				for _, shown := range first {
					if shown == row {
						return first
					}
				}
				return append(first, row)
			}
		}
	}
	return first
}

func activeOperation(op *ppmodel.NavOperation, slug string) bool { return op != nil && op.Slug == slug }
func activeModel(m *ppmodel.NavModel, slug string) bool {
	kind, name, ok := strings.Cut(slug, "/")
	return ok && m != nil && kind == m.TypeSlug && name == m.Slug
}

func navTagContainsSlug(tag *ppmodel.NavTag, slug string) bool {
	if tag == nil || slug == "" || strings.Contains(slug, "/") {
		return false
	}
	for _, op := range tag.Operations {
		if op != nil && op.Slug == slug {
			return true
		}
	}
	for _, child := range tag.Children {
		if navTagContainsSlug(child, slug) {
			return true
		}
	}
	return false
}

func writeNavTag(w *strings.Builder, p NavMarkupParams, tag *ppmodel.NavTag, owner string) {
	if tag == nil {
		return
	}
	open := navTagContainsSlug(tag, p.ActiveSlug)
	dev := flag(p.DeveloperMode, "developer")
	w.WriteString(`<pp-nav-tag` + ssrAttrs(owner) + `>`)
	fmt.Fprintf(w, `<button type="button" aria-expanded="%t" class="%s">`, open, navClass("tag-header", flag(open, "active"), flag(open, "open"), dev))
	writeChevron(w, open)
	// The operations icon. Hidden unless a theme shows it.
	w.WriteString(`<span class="tag-icon"><pp-model-icon icon="operations"></pp-model-icon></span>`)
	w.WriteString(`<span class="tag-name">`)
	if tag.Protocol != "" {
		writeAsyncAPIProtocol(w, tag.Protocol, "pp-nav-tag")
	} else {
		w.WriteString(`<span>` + html.EscapeString(tag.DisplayName()) + `</span>`)
		if len(tag.Protocols) > 0 {
			w.WriteString(`<span class="tag-protocols">`)
			for _, protocol := range tag.Protocols {
				writeAsyncAPIProtocol(w, protocol, "pp-nav-tag")
			}
			w.WriteString(`</span>`)
		}
	}
	w.WriteString(`</span>`)
	if p.DeveloperMode {
		writeViolationBadges(w, tag.Counts)
	}
	w.WriteString(`</button>`)
	if open {
		w.WriteString(`<div class="tag-body">`)
		if len(tag.Operations) > 0 {
			w.WriteString(`<ul>`)
			for _, op := range initialRows(tag.Operations, p.ActiveSlug, activeOperation) {
				if op == nil {
					continue
				}
				title := op.Summary
				if title == "" {
					title = op.Path
				}
				fmt.Fprintf(w, `<li><a href="%s" class="%s" title="%s"%s><span class="op-title">%s</span>`,
					html.EscapeString(DocHref(p.BaseURL, "operations/"+op.Slug+".html")),
					classList(flag(op.Deprecated, "deprecated"), flag(op.Slug == p.ActiveSlug, "active"), dev),
					html.EscapeString(navOperationTooltip(op.Summary, op.Method, op.Path)), currentPage(op.Slug == p.ActiveSlug),
					html.EscapeString(title))
				if op.SpecKind == ppmodel.SpecKindValueAsyncAPI {
					writeAsyncAPIAction(w, op.Method, "small", "pp-nav-tag")
				} else {
					writeNavMethod(w, op.Method, "pp-nav-tag")
				}
				if p.DeveloperMode {
					writeViolationBadges(w, op.Counts)
				}
				w.WriteString(`</a></li>`)
			}
			w.WriteString(`</ul>`)
		}
		if len(tag.Children) > 0 {
			w.WriteString(`<div class="children">`)
			for _, child := range initialRows(tag.Children, p.ActiveSlug, navTagContainsSlug) {
				writeNavTag(w, p, child, "pp-nav-tag")
			}
			w.WriteString(`</div>`)
		}
		w.WriteString(`</div>`)
	}
	w.WriteString(`</pp-nav-tag>`)
}

func navGroupContainsSlug(group *ppmodel.NavModelGroup, slug string) bool {
	kind, name, ok := strings.Cut(slug, "/")
	if group == nil || !ok || kind != group.TypeSlug {
		return false
	}
	for _, model := range group.Models {
		if model != nil && model.Slug == name {
			return true
		}
	}
	return false
}

func writeNavModelGroup(w *strings.Builder, p NavMarkupParams, group *ppmodel.NavModelGroup) {
	if group == nil {
		return
	}
	open := navGroupContainsSlug(group, p.ActiveSlug)
	dev := flag(p.DeveloperMode, "developer")
	w.WriteString(`<pp-nav-model-group` + ssrAttrs("pp-nav") + `>`)
	fmt.Fprintf(w, `<button type="button" aria-expanded="%t" class="%s">`, open, navClass("group-header", flag(open, "active"), flag(open, "open"), dev))
	writeChevron(w, open)
	// The group's kind icon. Hidden unless a theme shows it.
	w.WriteString(`<span class="group-icon"><pp-model-icon icon="` + html.EscapeString(navGroupIcon(group.TypeSlug)) + `"></pp-model-icon></span>`)
	w.WriteString(`<span>` + html.EscapeString(group.Name) + `</span>`)
	if p.DeveloperMode {
		writeViolationBadges(w, group.Counts)
	}
	w.WriteString(`</button>`)
	if open && len(group.Tags) > 0 {
		w.WriteString(`<div class="group-body group-tags">`)
		for _, tag := range initialRows(group.Tags, p.ActiveSlug, navModelTagContainsSlug) {
			writeNavModelTag(w, p, tag, "pp-nav-model-group")
		}
		w.WriteString(`</div>`)
	} else if open && len(group.Models) > 0 {
		w.WriteString(`<div class="group-body"><ul>`)
		for _, model := range initialRows(group.Models, p.ActiveSlug, activeModel) {
			writeNavModelRow(w, p, model, "pp-nav-model-group")
		}
		w.WriteString(`</ul></div>`)
	}
	w.WriteString(`</pp-nav-model-group>`)
}

// navModelTagContainsSlug reports whether the tag or a child tag holds the
// model with this slug.
func navModelTagContainsSlug(tag *ppmodel.NavModelTag, slug string) bool {
	if tag == nil || slug == "" {
		return false
	}
	for _, model := range tag.Models {
		if activeModel(model, slug) {
			return true
		}
	}
	for _, child := range tag.Children {
		if navModelTagContainsSlug(child, slug) {
			return true
		}
	}
	return false
}

// writeNavModelTag writes one tag of a model group's tag tree, as
// pp-nav-model-tag draws it: the tag row, then its models and child tags
// when it holds the page.
func writeNavModelTag(w *strings.Builder, p NavMarkupParams, tag *ppmodel.NavModelTag, owner string) {
	if tag == nil {
		return
	}
	open := navModelTagContainsSlug(tag, p.ActiveSlug)
	w.WriteString(`<pp-nav-model-tag` + ssrAttrs(owner) + `>`)
	fmt.Fprintf(w, `<button type="button" aria-expanded="%t" class="%s">`, open, navClass("tag-header", flag(open, "active"), flag(open, "open"), flag(p.DeveloperMode, "developer")))
	writeChevron(w, open)
	w.WriteString(`<span class="tag-name"><span>` + html.EscapeString(tag.DisplayName()) + `</span></span></button>`)
	if open {
		w.WriteString(`<div class="tag-body">`)
		if len(tag.Models) > 0 {
			w.WriteString(`<ul>`)
			for _, model := range initialRows(tag.Models, p.ActiveSlug, activeModel) {
				writeNavModelRow(w, p, model, "pp-nav-model-tag")
			}
			w.WriteString(`</ul>`)
		}
		if len(tag.Children) > 0 {
			w.WriteString(`<div class="children">`)
			for _, child := range initialRows(tag.Children, p.ActiveSlug, navModelTagContainsSlug) {
				writeNavModelTag(w, p, child, "pp-nav-model-tag")
			}
			w.WriteString(`</div>`)
		}
		w.WriteString(`</div>`)
	}
	w.WriteString(`</pp-nav-model-tag>`)
}

// writeNavModelRow writes one model link.
func writeNavModelRow(w *strings.Builder, p NavMarkupParams, model *ppmodel.NavModel, owner string) {
	if model == nil {
		return
	}
	dev := flag(p.DeveloperMode, "developer")
	slug := model.TypeSlug + "/" + model.Slug
	fmt.Fprintf(w, `<li><a href="%s" class="%s" title="%s"%s><span class="model-name">`,
		html.EscapeString(DocHref(p.BaseURL, "models/"+model.TypeSlug+"/"+model.Slug+".html")),
		classList(flag(slug == p.ActiveSlug, "active"), dev),
		html.EscapeString(model.Name), currentPage(slug == p.ActiveSlug))
	if model.Protocol != "" {
		writeAsyncAPIProtocol(w, model.Protocol, owner)
	} else {
		w.WriteString(`<span>` + html.EscapeString(model.Name) + `</span>`)
		if len(model.Protocols) > 0 {
			w.WriteString(`<span class="model-protocols">`)
			for _, protocol := range model.Protocols {
				writeAsyncAPIProtocol(w, protocol, owner)
			}
			w.WriteString(`</span>`)
		}
	}
	w.WriteString(`</span>`)
	if p.DeveloperMode {
		writeViolationBadges(w, model.Counts)
	}
	w.WriteString(`</a></li>`)
}

// navGroupIcon is the node type whose icon stands for a model group: the
// group's type slug in camel case (request-bodies is requestBodies).
func navGroupIcon(typeSlug string) string {
	parts := strings.Split(typeSlug, "-")
	for i := 1; i < len(parts); i++ {
		if parts[i] != "" {
			parts[i] = strings.ToUpper(parts[i][:1]) + parts[i][1:]
		}
	}
	return strings.Join(parts, "")
}

func writeChevron(w *strings.Builder, open bool) {
	name := "chevron-right"
	if open {
		name = "chevron-down"
	}
	w.WriteString(`<wa-icon name="` + name + `" class="chevron"></wa-icon>`)
}

// navMethodLabels are the short method labels pp-http-method draws in the nav.
var navMethodLabels = map[string]string{
	"GET": "GET", "POST": "POST", "PUT": "PUT", "DELETE": "DEL", "PATCH": "PAT",
	"OPTIONS": "OPT", "HEAD": "HEAD", "TRACE": "TRC", "QUERY": "QRY",
}

func writeNavMethod(w *strings.Builder, method, owner string) {
	upper := strings.ToUpper(method)
	label, ok := navMethodLabels[upper]
	if !ok {
		label = upper
	}
	fmt.Fprintf(w, `<pp-http-method mode="nav-naked" method="%s"%s><span class="pp-http-method__naked %s">%s</span></pp-http-method>`,
		html.EscapeString(method), ssrAttrs(owner), html.EscapeString(strings.ToLower(method)), html.EscapeString(label))
}

func writeAsyncAPIAction(w *strings.Builder, action, size, owner string) {
	normalized := strings.ToLower(strings.TrimSpace(action))
	code, icon, label := strings.ToUpper(strings.TrimSpace(action)), "arrow-right", strings.TrimSpace(action)
	switch normalized {
	case "receive":
		code, icon, label = "RCV", "arrow-left", "Receive"
	case "send":
		code, icon, label = "SND", "arrow-right", "Send"
	}
	fmt.Fprintf(w, `<pp-asyncapi-action action="%s" size="%s"%s><span class="action %s %s" aria-label="%s"><wa-icon name="%s"></wa-icon><span>%s</span></span></pp-asyncapi-action>`,
		html.EscapeString(action), size, ssrAttrs(owner), size, html.EscapeString(normalized), html.EscapeString(label), icon, html.EscapeString(code))
}

// asyncAPIProtocolPresentation is the label and mark pp-asyncapi-protocol
// draws for a protocol.
type asyncAPIProtocolPresentation struct {
	label, mark string
}

// asyncAPIProtocolPresentations are the presentations pp-asyncapi-protocol
// draws, by the normalized protocol name (asyncapi-protocol.ts).
var asyncAPIProtocolPresentations = map[string]asyncAPIProtocolPresentation{
	"amqp":         {"AMQP", "amqp"},
	"amqp1":        {"AMQP 1.0", "amqp"},
	"amqps":        {"AMQPS", "amqp"},
	"anypointmq":   {"Anypoint MQ", "anypointmq"},
	"gcppubsub":    {"Google Pub/Sub", "googlepubsub"},
	"googlepubsub": {"Google Pub/Sub", "googlepubsub"},
	"http":         {"HTTP", "globe"},
	"https":        {"HTTPS", "globe"},
	"ibmmq":        {"IBM MQ", "ibmmq"},
	"jms":          {"JMS", "queue"},
	"kafka":        {"Kafka", "kafka"},
	"kafkasecure":  {"Kafka", "kafka"},
	"mercure":      {"Mercure", "broadcast"},
	"mqtt":         {"MQTT", "mqtt"},
	"mqtt5":        {"MQTT 5", "mqtt"},
	"mqtts":        {"MQTTS", "mqtt"},
	"mqttsecure":   {"MQTT", "mqtt"},
	"securemqtt":   {"MQTT", "mqtt"},
	"nats":         {"NATS", "nats"},
	"pulsar":       {"Pulsar", "pulsar"},
	"redis":        {"Redis", "redis"},
	"sns":          {"SNS", "sns"},
	"solace":       {"Solace", "solace"},
	"sqs":          {"SQS", "sqs"},
	"stomp":        {"STOMP", "stomp"},
	"stomps":       {"STOMPS", "stomp"},
	"websocket":    {"WebSocket", "websocket"},
	"websockets":   {"WebSocket", "websocket"},
	"ws":           {"WebSocket", "websocket"},
	"wss":          {"WebSocket", "websocket"},
}

func writeAsyncAPIProtocol(w *strings.Builder, protocol, owner string) {
	writeAsyncAPIProtocolSized(w, protocol, "nav", false, owner)
}

// writeAsyncAPIProtocolSized writes pp-asyncapi-protocol as it renders, with
// its mark box empty: the client draws the SVG of the mark into the box,
// which keeps its size.
func writeAsyncAPIProtocolSized(w *strings.Builder, protocol, size string, heading bool, owner string) {
	key := strings.NewReplacer("-", "", "_", "", ".", "", " ", "", "\t", "").Replace(strings.ToLower(strings.TrimSpace(protocol)))
	presentation, ok := asyncAPIProtocolPresentations[key]
	if !ok {
		presentation = asyncAPIProtocolPresentation{label: strings.TrimSpace(protocol), mark: "topology"}
	}
	content := `<span class="mark ` + presentation.mark + `" aria-hidden="true"></span><span class="label">` + html.EscapeString(presentation.label) + `</span>`
	attrs := ""
	if heading {
		attrs = " heading"
		content = `<h1 class="` + size + `">` + content + `</h1>`
	} else {
		content = `<span class="protocol ` + size + `">` + content + `</span>`
	}
	fmt.Fprintf(w, `<pp-asyncapi-protocol protocol="%s" size="%s"%s%s>%s</pp-asyncapi-protocol>`,
		html.EscapeString(protocol), size, attrs, ssrAttrs(owner), content)
}

// AsyncAPIProtocolMarkup is pp-asyncapi-protocol in page content.
func AsyncAPIProtocolMarkup(protocol, size string, heading bool) template.HTML {
	var w strings.Builder
	writeAsyncAPIProtocolSized(&w, protocol, size, heading, "page")
	return template.HTML(w.String())
}

func writeViolationBadges(w *strings.Builder, counts *ppmodel.ViolationCounts) {
	if counts == nil || counts.Total() <= 0 {
		return
	}
	w.WriteString(`<span class="violation-badges">`)
	for _, badge := range []struct {
		severity, noun string
		count          int
	}{
		{"error", "error", counts.Errors},
		{"warn", "warning", counts.Warns},
		{"info", "info", counts.Infos},
	} {
		if badge.count <= 0 {
			continue
		}
		display := strconv.Itoa(badge.count)
		if badge.count > 99 {
			display = "99+"
		}
		plural := "s"
		if badge.count == 1 {
			plural = ""
		}
		fmt.Fprintf(w, `<wa-badge class="violation-badge %s">%s<span class="sr-only"> %d %s%s</span></wa-badge>`,
			badge.severity, display, badge.count, badge.noun, plural)
	}
	w.WriteString(`</span>`)
}

// multiContractGroups is the contract navigation the page shows: the groups,
// when there is more than one contract and one of them is this page's.
func multiContractGroups(header *ppmodel.SiteHeaderContext) []*ppmodel.SiteContractGroup {
	if !hasMultiContractFallback(header) {
		return nil
	}
	return header.ContractGroups
}

func writeContractNavigation(w *strings.Builder, p NavMarkupParams, groups []*ppmodel.SiteContractGroup, local func(*strings.Builder)) {
	w.WriteString(`<nav class="contract-navigation" aria-label="Service contracts">`)
	if name := strings.TrimSpace(p.Header.ServiceName); name != "" {
		w.WriteString(`<div class="contract-service-name">` + html.EscapeString(p.Header.ServiceName) + `</div>`)
	}
	for i, group := range groups {
		if group == nil {
			continue
		}
		id := "pp-contract-navigation-1-" + strconv.Itoa(i)
		fmt.Fprintf(w, `<section class="contract-group" aria-labelledby="%s"><h4 id="%s" class="contract-role-heading">%s</h4><ul class="contract-list" aria-labelledby="%s">`,
			id, id, html.EscapeString(group.Label), id)
		for _, contract := range group.Contracts {
			if contract == nil {
				continue
			}
			current := ""
			if contract.Active {
				current = ` aria-current="page"`
			}
			fmt.Fprintf(w, `<li class="%s"><div class="contract-row"><a class="%s" href="%s"%s>%s</a>`,
				navClass("contract-item", flag(contract.Active, "active")), navClass("contract-link", flag(contract.Active, "active")),
				html.EscapeString(DocHref(p.BaseURL, contract.Href)), current, html.EscapeString(contract.Label))
			writeContractVersionPicker(w, p.BaseURL, contract)
			w.WriteString(`</div>`)
			if contract.Active {
				w.WriteString(`<div class="contract-local-navigation">`)
				local(w)
				w.WriteString(`</div>`)
			}
			w.WriteString(`</li>`)
		}
		w.WriteString(`</ul></section>`)
	}
	w.WriteString(`</nav>`)
}

func writeContractVersionPicker(w *strings.Builder, baseURL string, contract *ppmodel.SiteContractLink) {
	if !contract.Active || len(contract.Versions) <= 1 {
		return
	}
	current := contract.CurrentVersion
	if current == "" {
		for _, version := range contract.Versions {
			if version != nil && version.Active {
				current = version.Label
				break
			}
		}
	}
	fmt.Fprintf(w, `<wa-dropdown class="contract-version-dropdown" skidding="0" distance="4"><wa-button slot="trigger" class="contract-version-trigger" size="small" with-caret aria-label="%s">%s</wa-button>`,
		html.EscapeString("Select version for "+contract.Label+", current version "+current), html.EscapeString(current))
	for _, version := range contract.Versions {
		if version == nil {
			continue
		}
		current := ""
		if version.Active {
			current = ` checked aria-current="page"`
		}
		fmt.Fprintf(w, `<wa-dropdown-item class="contract-version-item" value="%s" type="checkbox"%s>%s</wa-dropdown-item>`,
			html.EscapeString(DocHref(baseURL, version.Href)), current, html.EscapeString(version.Label))
	}
	w.WriteString(`</wa-dropdown>`)
}

// writeDocsExpiry writes the expiry notice of hosted docs, as of the build.
func writeDocsExpiry(w *strings.Builder, expiresAt string, now time.Time) {
	if expiresAt == "" {
		return
	}
	at, err := time.Parse(time.RFC3339, expiresAt)
	if err != nil {
		return
	}
	seconds := int(at.Sub(now).Seconds())
	classes, label := "docs-expiry", ""
	switch minutes := seconds / 60; {
	case seconds <= 0:
		classes, label = "docs-expiry expired", "docs expired!"
	case minutes >= 2:
		label = fmt.Sprintf("docs expire in <strong>%d</strong> minutes", minutes)
	case minutes == 1:
		label = "docs expire in <strong>under two minutes</strong>"
	default:
		plural := "s"
		if seconds == 1 {
			plural = ""
		}
		classes, label = "docs-expiry critical", fmt.Sprintf("docs expiring in <strong>%d second%s</strong>", seconds, plural)
	}
	fmt.Fprintf(w, `<div class="%s" aria-live="polite">%s</div>`, classes, label)
}

// writeHostedArchiveControls writes the archive export controls a direct
// export URL turns on. A host can also turn them on after load, by message.
func writeHostedArchiveControls(w *strings.Builder, exportURL string) {
	if strings.TrimSpace(exportURL) == "" {
		return
	}
	w.WriteString(`<div class="host-archive-controls" aria-label="Documentation archive export"><div class="host-archive-controls-title">export documentation</div><div class="host-archive-control-row">` +
		`<wa-checkbox id="pp-nav-archive-diagnostics" class="archive-option">diagnostics?</wa-checkbox><wa-tooltip class="archive-option-tooltip" for="pp-nav-archive-diagnostics" placement="top">INCLUDE QUALITY DIAGNOSTICS IN GENERATED DOCS</wa-tooltip>` +
		`<wa-checkbox id="pp-nav-archive-ai-docs" class="archive-option">AI docs?</wa-checkbox><wa-tooltip class="archive-option-tooltip" for="pp-nav-archive-ai-docs" placement="top">INCLUDE llms.txt &amp; AGENTIC READY VERSION OF DOCUMENTATION</wa-tooltip>` +
		`<wa-dropdown class="archive-format-dropdown" skidding="0" distance="4"><wa-button slot="trigger" class="archive-format-trigger" size="small" with-caret><wa-icon slot="start" name="download"></wa-icon>zip</wa-button>` +
		`<wa-dropdown-item value="zip" type="checkbox" checked>zip</wa-dropdown-item><wa-dropdown-item value="tar.gz" type="checkbox">tar.gz</wa-dropdown-item></wa-dropdown>` +
		`<wa-button class="archive-download-button" aria-busy="false" aria-label="Download documentation archive">export</wa-button></div></div>`)
}

// navFilterMarkup is the navigation filter box.
const navFilterMarkup = `<div class="nav-filter"><wa-icon name="search" class="nav-filter-icon"></wa-icon><input type="search" class="nav-filter-input" placeholder="Filter" aria-label="Filter operations and models" autocomplete="off" spellcheck="false"></div>`

// navOperationTooltip is an operation link's title: its summary, then its
// method and path, so a narrow navigation can cut the label and still show
// all of it on hover. The nav component writes the same text.
func navOperationTooltip(summary, method, path string) string {
	call := strings.ToUpper(method) + " " + path
	if summary == "" {
		return call
	}
	return summary + "\n" + call
}
