// Copyright 2024-2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io
// SPDX-License-Identifier: Apache-2.0

package printingpress

import (
	"html/template"
	"path"
	"path/filepath"
	"strings"

	"github.com/pb33f/doctor/printingpress/internal/pppaths"
	ppmodel "github.com/pb33f/doctor/printingpress/model"
	"github.com/pb33f/doctor/printingpress/render"
)

// siteNavItemActive reports whether a nav item is the page at relPath. A
// service item is active on every page under its folder, so the API's
// operations and models keep it marked.
func siteNavItemActive(item *ppmodel.SiteNavItem, relPath string) bool {
	if item == nil || item.Href == "" || item.Kind == ppmodel.SiteNavItemLink {
		return false
	}
	if item.Href == relPath {
		return true
	}
	return item.Kind == ppmodel.SiteNavItemService && strings.HasPrefix(relPath, path.Dir(item.Href)+"/")
}

// siteNavActiveItem is the item of the tree that is the page, and its tab.
func siteNavActiveItem(nav *ppmodel.SiteNav, relPath string) (*ppmodel.SiteNavTab, *ppmodel.SiteNavItem) {
	if nav == nil {
		return nil, nil
	}
	var find func([]*ppmodel.SiteNavItem) *ppmodel.SiteNavItem
	find = func(items []*ppmodel.SiteNavItem) *ppmodel.SiteNavItem {
		for _, item := range items {
			if siteNavItemActive(item, relPath) {
				return item
			}
			if found := find(item.Children); found != nil {
				return found
			}
		}
		return nil
	}
	for _, tab := range nav.Tabs {
		for _, section := range tab.Sections {
			if found := find(section.Items); found != nil {
				return tab, found
			}
		}
	}
	return nil, nil
}

// docsChromeForAPIPage is what an API page shows of its docs site. sitePath
// is the page from the site root; linkDir is the folder its links resolve
// from (the page's folder, or the API root when the page has a base href).
func docsChromeForAPIPage(docs *ppmodel.SiteDocsContext, sitePath, linkDir string) *render.DocsChrome {
	if docs == nil {
		return nil
	}
	return &render.DocsChrome{
		Kind:     docs.Kind,
		Title:    docs.Title,
		HomeHref: navLinkHref(docs.Nav, linkDir, pppaths.FileIndexHTML),
		Brand:    docs.Brand,
		Nav:      siteNavView(docs.Nav, sitePath, linkDir),
		NavHTML:  template.HTML(docsAPINavHTML(docs, sitePath, linkDir)),
	}
}

// docsAPINavHTML is the docs navigation above an API page's own navigation:
// the home link, a row for each tab, and the sections of the tab the API is
// in. It is a held pp-nav, as on the docs pages, so it keeps this markup.
func docsAPINavHTML(docs *ppmodel.SiteDocsContext, sitePath, linkDir string) string {
	if docs == nil || docs.Nav == nil {
		return ""
	}
	activeTab, _ := siteNavActiveItem(docs.Nav, sitePath)
	var w strings.Builder
	w.WriteString(`<div class="pp-nav-preview">`)
	w.WriteString(catalogNavHomeHTML(docs.HomeLabel, navLinkHref(docs.Nav, linkDir, pppaths.FileIndexHTML), false))
	for _, tab := range docs.Nav.Tabs {
		if !isHomeTab(tab) && tab.Href != "" {
			w.WriteString(catalogNavHomeHTML(tab.Title, navLinkHref(docs.Nav, linkDir, tab.Href), false))
		}
		if tab != activeTab {
			continue
		}
		for _, section := range tab.Sections {
			w.WriteString(`<div class="nav-section nav-pages-section"><h4>` + template.HTMLEscapeString(section.Title) + `</h4>`)
			w.WriteString(docsAPINavItemsHTML(docs.Nav.DirectoryLinks, section.Items, sitePath, linkDir))
			w.WriteString(`</div>`)
		}
	}
	w.WriteString(`</div>`)
	return heldNavHTML("pp-site-nav", "pp-site-nav", "", w.String())
}

func docsAPINavItemsHTML(directoryLinks bool, items []*ppmodel.SiteNavItem, sitePath, linkDir string) string {
	if len(items) == 0 {
		return ""
	}
	var w strings.Builder
	w.WriteString(`<ul class="nav-pages-list">`)
	for _, item := range items {
		if !item.Audience.ForHumans() {
			continue
		}
		w.WriteString(`<li>`)
		switch {
		case item.Kind == ppmodel.SiteNavItemLink:
			w.WriteString(catalogNavPageLinkHTML(item.Title, item.Href, false))
		case item.Href != "":
			w.WriteString(catalogNavPageLinkHTML(item.Title, siteLinkHref(directoryLinks, linkDir, item.Href), siteNavItemActive(item, sitePath)))
		default:
			w.WriteString(`<span class="nav-page-link">` + template.HTMLEscapeString(item.Title) + `</span>`)
		}
		w.WriteString(docsAPINavItemsHTML(directoryLinks, item.Children, sitePath, linkDir))
		w.WriteString(`</li>`)
	}
	w.WriteString(`</ul>`)
	return w.String()
}

// docsAPIBreadcrumb leads from the docs home to the API: the home, then the
// tab the API is in; these crumbs take the theme's text case, as the API's own structural crumbs do. Hrefs are relative to the API root, as the API's own
// breadcrumb hrefs are. apiLabel names the API's own home crumb.
func docsAPIBreadcrumb(docs *ppmodel.SiteDocsContext, sitePath string) (prefix []render.BreadcrumbItem, apiLabel string) {
	if docs == nil {
		return nil, ""
	}
	up := strings.Repeat("../", strings.Count(strings.Trim(docs.SpecPath, "/"), "/")+1)
	prefix = append(prefix, render.BreadcrumbItem{Label: docs.HomeLabel, Href: navLinkHref(docs.Nav, "", up+pppaths.FileIndexHTML), Caps: true})
	tab, item := siteNavActiveItem(docs.Nav, sitePath)
	if tab != nil && !isHomeTab(tab) && tab.Href != "" {
		prefix = append(prefix, render.BreadcrumbItem{Label: tab.Title, Href: navLinkHref(docs.Nav, "", up+tab.Href), Caps: true})
	}
	if item != nil {
		apiLabel = item.Title
	}
	return prefix, apiLabel
}

// docsSitePagePath is an API page's path from the docs site root.
func docsSitePagePath(docs *ppmodel.SiteDocsContext, outputDir, filePath string) string {
	rel, err := filepath.Rel(outputDir, filePath)
	if err != nil {
		rel = filepath.Base(filePath)
	}
	return path.Join(strings.Trim(docs.SpecPath, "/"), filepath.ToSlash(rel))
}

// heldNavHTML is a pp-nav that keeps the navigation the server wrote: written
// as the component leaves it once its script runs (the markup in a
// page-owned pp-slot), and marked as server markup, so it looks the same
// before and after and never moves.
func heldNavHTML(id, class, active, inner string) string {
	attrs := ` id="` + template.HTMLEscapeString(id) + `"`
	if class != "" {
		attrs += ` class="` + template.HTMLEscapeString(class) + `"`
	}
	if active != "" {
		attrs += ` data-active="` + template.HTMLEscapeString(active) + `"`
	}
	return `<pp-nav` + attrs + ` data-pp-preview-hold="true" data-pp-owner="page" data-pp-ssr><pp-slot name="default" data-pp-owner="page">` + inner + `</pp-slot></pp-nav>`
}
