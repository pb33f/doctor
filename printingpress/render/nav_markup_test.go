// Copyright 2024-2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io
// SPDX-License-Identifier: Apache-2.0

package render

import (
	"fmt"
	"strings"
	"testing"
	"time"

	ppmodel "github.com/pb33f/doctor/printingpress/model"
)

func navMarkupForTest(p NavMarkupParams) string {
	var w strings.Builder
	writeNavMarkup(&w, p)
	return w.String()
}

func TestNavMarkupOpensTheGroupHoldingTheActivePage(t *testing.T) {
	html := navMarkupForTest(NavMarkupParams{
		ActiveSlug:    "create-burger",
		DeveloperMode: true,
		Tags: []*ppmodel.NavTag{
			{Name: "burgers", Summary: "Burgers", Counts: &ppmodel.ViolationCounts{Warns: 1}, Operations: []*ppmodel.NavOperation{
				{Method: "POST", Path: "/burgers", Summary: "Create a new burger", Slug: "create-burger", Counts: &ppmodel.ViolationCounts{Warns: 1}},
				{Method: "DELETE", Path: "/burgers/{id}", Slug: "delete-burger", Deprecated: true},
			}},
			{Name: "dressing", Operations: []*ppmodel.NavOperation{{Method: "GET", Path: "/dressings", Slug: "get-dressings"}}},
		},
		ModelGroups: []*ppmodel.NavModelGroup{{Name: "Schemas", TypeSlug: "schemas", Models: []*ppmodel.NavModel{{Name: "Burger", Slug: "burger", TypeSlug: "schemas"}}}},
	})
	for _, expected := range []string{
		`<pp-nav-tag data-pp-owner="pp-nav" data-pp-ssr><button type="button" aria-expanded="true" class="tag-header active open developer"><wa-icon name="chevron-down" class="chevron"></wa-icon><span class="tag-icon"><pp-model-icon icon="operations"></pp-model-icon></span><span class="tag-name"><span>Burgers</span></span>`,
		`<wa-badge class="violation-badge warn">1<span class="sr-only"> 1 warning</span></wa-badge>`,
		`<a href="operations/create-burger.html" class="active developer" title="Create a new burger` + "\n" + `POST /burgers" aria-current="page"><span class="op-title">Create a new burger</span>`,
		`<pp-http-method mode="nav-naked" method="POST" data-pp-owner="pp-nav-tag" data-pp-ssr><span class="pp-http-method__naked post">POST</span></pp-http-method>`,
		`<a href="operations/delete-burger.html" class="deprecated developer" title="DELETE /burgers/{id}"><span class="op-title">/burgers/{id}</span>`,
		`<span class="pp-http-method__naked delete">DEL</span>`,
		// A closed group is its header only, as the component draws it.
		`<button type="button" aria-expanded="false" class="tag-header developer"><wa-icon name="chevron-right" class="chevron"></wa-icon><span class="tag-icon"><pp-model-icon icon="operations"></pp-model-icon></span><span class="tag-name"><span>dressing</span></span></button></pp-nav-tag>`,
		`<pp-nav-model-group data-pp-owner="pp-nav" data-pp-ssr><button type="button" aria-expanded="false" class="group-header developer"><wa-icon name="chevron-right" class="chevron"></wa-icon><span class="group-icon"><pp-model-icon icon="schemas"></pp-model-icon></span><span>Schemas</span></button></pp-nav-model-group>`,
	} {
		if !strings.Contains(html, expected) {
			t.Fatalf("expected nav markup to contain %q\n%s", expected, html)
		}
	}
	if strings.Contains(html, `get-dressings`) {
		t.Fatalf("a closed group must not write its rows")
	}
}

func TestNavMarkupKeepsActiveModelBeyondInitialRows(t *testing.T) {
	models := make([]*ppmodel.NavModel, 0, 300)
	for i := 0; i < 300; i++ {
		slug := "model-" + string(rune('a'+i%26)) + strings.Repeat("x", i/26)
		models = append(models, &ppmodel.NavModel{Name: slug, Slug: slug, TypeSlug: "schemas"})
	}
	active := models[250]
	html := navMarkupForTest(NavMarkupParams{
		ActiveSlug:  "schemas/" + active.Slug,
		ModelGroups: []*ppmodel.NavModelGroup{{Name: "Schemas", TypeSlug: "schemas", Models: models}},
	})
	if got := strings.Count(html, `<li><a href="models/schemas/`); got != initialNavRows+1 {
		t.Fatalf("expected first viewport and active row, got %d of %d", got, len(models))
	}
	if !strings.Contains(html, `<a href="models/schemas/`+active.Slug+`.html" class="active" title="`+active.Name+`" aria-current="page">`) {
		t.Fatalf("expected the active model marked")
	}
}

func TestNavMarkupAsyncAPIRows(t *testing.T) {
	html := navMarkupForTest(NavMarkupParams{
		ActiveSlug: "on-order",
		Tags: []*ppmodel.NavTag{{Name: "orders", Protocol: "kafka", Operations: []*ppmodel.NavOperation{
			{SpecKind: ppmodel.SpecKindValueAsyncAPI, Method: "receive", Summary: "On order", Slug: "on-order"},
		}}},
	})
	for _, expected := range []string{
		`<pp-asyncapi-protocol protocol="kafka" size="nav" data-pp-owner="pp-nav-tag" data-pp-ssr><span class="protocol nav"><span class="mark kafka" aria-hidden="true"></span><span class="label">Kafka</span></span></pp-asyncapi-protocol>`,
		`<pp-asyncapi-action action="receive" size="small" data-pp-owner="pp-nav-tag" data-pp-ssr><span class="action small receive" aria-label="Receive"><wa-icon name="arrow-left"></wa-icon><span>RCV</span></span></pp-asyncapi-action>`,
	} {
		if !strings.Contains(html, expected) {
			t.Fatalf("expected nav markup to contain %q\n%s", expected, html)
		}
	}
}

func TestNavMarkupEscapesNames(t *testing.T) {
	html := navMarkupForTest(NavMarkupParams{
		Tags: []*ppmodel.NavTag{{Name: `<script>alert(1)</script>`}},
	})
	if strings.Contains(html, `<script>alert(1)`) {
		t.Fatalf("tag name was not escaped: %s", html)
	}
}

func TestNavMarkupDocsExpiry(t *testing.T) {
	now := time.Date(2026, 11, 7, 12, 0, 0, 0, time.UTC)
	for _, test := range []struct {
		expires, expected string
	}{
		{"2026-11-07T12:10:00Z", `<div class="docs-expiry" aria-live="polite">docs expire in <strong>10</strong> minutes</div>`},
		{"2026-11-07T12:01:30Z", `<div class="docs-expiry" aria-live="polite">docs expire in <strong>under two minutes</strong></div>`},
		{"2026-11-07T12:00:30Z", `<div class="docs-expiry critical" aria-live="polite">docs expiring in <strong>30 seconds</strong></div>`},
		{"2026-11-07T11:00:00Z", `<div class="docs-expiry expired" aria-live="polite">docs expired!</div>`},
	} {
		html := navMarkupForTest(NavMarkupParams{DocsExpiresAt: test.expires, Now: now})
		if !strings.Contains(html, test.expected) {
			t.Fatalf("expires %s: expected %q in %s", test.expires, test.expected, html)
		}
	}
}

func TestComponentMarkupWritesWhatTheComponentsRender(t *testing.T) {
	for _, test := range []struct {
		got, expected string
	}{
		{string(IconTitleMarkup("operation", "Create <burger>")),
			`<pp-icon-title icon="operation" heading="Create &lt;burger&gt;" data-pp-owner="page" data-pp-ssr><pp-model-icon icon="operation" size="huge" color="primary" data-pp-owner="pp-icon-title" data-pp-ssr><wa-icon name="gear-wide-connected" data-fresh="operation" class="pp-model-icon__icon huge primary"></wa-icon></pp-model-icon><h1>Create &lt;burger&gt;</h1></pp-icon-title>`},
		{string(HTTPMethodMarkup("post")),
			`<pp-http-method method="post" data-pp-owner="page" data-pp-ssr><span class="pp-http-method__tag medium post"><span class="pp-http-method__label">POST</span></span></pp-http-method>`},
		{string(OperationPathMarkup("/burgers/{burgerId}", true)),
			`<pp-render-operation-path path="/burgers/{burgerId}" nowrap data-pp-owner="page" data-pp-ssr><div class="pp-render-operation-path__nowrap"><span class="slash">/</span>burgers<span class="slash">/</span><span class="bracket">{</span><span class="param">burgerId</span><span class="bracket">}</span></div></pp-render-operation-path>`},
		{string(ViolationStatsMarkup("Burger", ppmodel.ViolationCounts{Errors: 2, Infos: 1})),
			`<pp-violation-stats data-scope-label="Burger" data-pp-owner="page" data-pp-ssr><div class="stats" role="group" aria-label="Diagnostics"><div class="stat err"><wa-icon name="exclamation-square" aria-hidden="true"></wa-icon><span class="label">2</span><span class="violation">errors</span></div><div class="stat info"><wa-icon name="info-square" aria-hidden="true"></wa-icon><span class="label">1</span><span class="violation">info</span></div><button type="button" class="details-button">OPEN PROBLEMS</button></div></pp-violation-stats>`},
		{string(ViolationStatsMarkup("Burger", ppmodel.ViolationCounts{})),
			`<pp-violation-stats data-scope-label="Burger"></pp-violation-stats>`},
	} {
		if test.got != test.expected {
			t.Fatalf("got\n%s\nwant\n%s", test.got, test.expected)
		}
	}
}

func TestNavMarkupWritesTheFilterBoxOnlyWhenThereAreRowsToFilter(t *testing.T) {
	withRows := navMarkupForTest(NavMarkupParams{
		Tags: []*ppmodel.NavTag{{Name: "burgers", Operations: []*ppmodel.NavOperation{{Method: "GET", Path: "/burgers", Slug: "list-burgers"}}}},
	})
	filter := strings.Index(withRows, navFilterMarkup)
	operations := strings.Index(withRows, `<div class="nav-section nav-operations-section">`)
	if filter < 0 || operations < 0 || filter > operations {
		t.Fatalf("expected the filter box before the operations\n%s", withRows)
	}
	if empty := navMarkupForTest(NavMarkupParams{}); strings.Contains(empty, `nav-filter`) {
		t.Fatalf("a navigation with no rows needs no filter box\n%s", empty)
	}
}

func TestNavMarkupWritesAModelGroupAsItsTagTree(t *testing.T) {
	model := func(name string) *ppmodel.NavModel {
		return &ppmodel.NavModel{Name: name, Slug: name, TypeSlug: "schemas"}
	}
	html := navMarkupForTest(NavMarkupParams{
		ActiveSlug: "schemas/claim",
		ModelGroups: []*ppmodel.NavModelGroup{{
			Name: "Schemas", TypeSlug: "schemas",
			Models: []*ppmodel.NavModel{model("finding"), model("claim"), model("api-key")},
			Tags: []*ppmodel.NavModelTag{
				{Name: "Work", Slug: "work", Models: []*ppmodel.NavModel{model("finding")}, Children: []*ppmodel.NavModelTag{
					{Name: "Accounts", Slug: "accounts", Models: []*ppmodel.NavModel{model("claim")}},
				}},
				{Name: "Admin", Summary: "Administration", Slug: "admin", Models: []*ppmodel.NavModel{model("api-key")}},
			},
		}},
	})
	for _, expected := range []string{
		`<div class="group-body group-tags"><pp-nav-model-tag data-pp-owner="pp-nav-model-group" data-pp-ssr><button type="button" aria-expanded="true" class="tag-header active open"><wa-icon name="chevron-down" class="chevron"></wa-icon><span class="tag-name"><span>Work</span></span></button><div class="tag-body"><ul><li><a href="models/schemas/finding.html"`,
		`<div class="children"><pp-nav-model-tag data-pp-owner="pp-nav-model-tag" data-pp-ssr><button type="button" aria-expanded="true" class="tag-header active open">`,
		`<a href="models/schemas/claim.html" class="active" title="claim" aria-current="page">`,
		// A tag that does not hold the page is its header only.
		`<pp-nav-model-tag data-pp-owner="pp-nav-model-group" data-pp-ssr><button type="button" aria-expanded="false" class="tag-header"><wa-icon name="chevron-right" class="chevron"></wa-icon><span class="tag-name"><span>Administration</span></span></button></pp-nav-model-tag>`,
	} {
		if !strings.Contains(html, expected) {
			t.Fatalf("expected nav markup to contain %q\n%s", expected, html)
		}
	}
	if strings.Contains(html, `api-key.html`) {
		t.Fatalf("a closed tag must not write its rows")
	}
}

func TestNavGroupIconNamesTheKindInCamelCase(t *testing.T) {
	for slug, want := range map[string]string{"schemas": "schemas", "request-bodies": "requestBodies", "security": "security", "reply-addresses": "replyAddresses"} {
		if got := navGroupIcon(slug); got != want {
			t.Fatalf("navGroupIcon(%q) = %q, want %q", slug, got, want)
		}
	}
	if iconForNodeType(navGroupIcon("request-bodies")) != "box-arrow-in-right" {
		t.Fatalf("request bodies should draw the request body icon")
	}
}

func TestFirstPaintNavigationIsBounded(t *testing.T) {
	var ops []*ppmodel.NavOperation
	var models []*ppmodel.NavModel
	var tags []*ppmodel.NavTag
	for i := range 1000 {
		slug := fmt.Sprintf("item-%d", i)
		op := &ppmodel.NavOperation{Method: "GET", Slug: slug, Path: "/" + slug}
		ops = append(ops, op)
		tags = append(tags, &ppmodel.NavTag{Name: slug, Operations: []*ppmodel.NavOperation{op}})
		models = append(models, &ppmodel.NavModel{Slug: slug, TypeSlug: "schemas", Name: slug})
	}
	for _, params := range []NavMarkupParams{
		{ActiveSlug: "item-999", Tags: tags},
		{ActiveSlug: "item-999", Tags: []*ppmodel.NavTag{{Name: "Items", Operations: ops}}},
		{ActiveSlug: "schemas/item-999", ModelGroups: []*ppmodel.NavModelGroup{{Name: "Schemas", TypeSlug: "schemas", Models: models}}},
	} {
		markup := navMarkupForTest(params)
		if !strings.Contains(markup, "item-999.html") || !strings.Contains(markup, "item-0") || strings.Contains(markup, "item-500") || len(markup) > 32<<10 {
			t.Fatalf("expected first viewport and active branch only, got %d bytes", len(markup))
		}
	}
}

func TestBreadcrumbPrefixOmitsMissingLabel(t *testing.T) {
	crumbs := RootBody(&ppmodel.RootPage{}, "").WithBreadcrumbPrefix([]BreadcrumbItem{{Label: "Docs", Href: "../index.html"}}, "")
	items, ok := crumbs.Breadcrumb()
	if !ok || len(items.Items) != 1 || items.Items[0].Label != "Docs" {
		t.Fatalf("unexpected prefix: %#v", items)
	}
}

func TestCurrentPageIsMarkedBeforeHydration(t *testing.T) {
	p := NavMarkupParams{
		DeveloperMode: true,
		Pages:         []*ppmodel.ContentPage{{Title: "Manual", Href: "manual.html", Slug: "manual"}},
		Tags:          []*ppmodel.NavTag{{Name: "Orders", Operations: []*ppmodel.NavOperation{{Slug: "orders"}}}},
		Webhooks:      []*ppmodel.NavOperation{{Slug: "order-created"}},
		ModelGroups:   []*ppmodel.NavModelGroup{{Name: "Schemas", TypeSlug: "schemas", Models: []*ppmodel.NavModel{{Name: "Order", Slug: "order", TypeSlug: "schemas"}}}},
	}
	for _, slug := range []string{"", "diagnostics", "content/manual", "orders", "order-created", "schemas/order"} {
		p.ActiveSlug = slug
		if got := strings.Count(navMarkupForTest(p), `aria-current="page"`); got != 1 {
			t.Errorf("active %q marks %d links", slug, got)
		}
	}
}
