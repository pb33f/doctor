// Copyright 2024-2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io
// SPDX-License-Identifier: Apache-2.0

package model

// SiteKind says what a directory build is: an API catalog, or a docs site
// where API references are one kind of content among others.
type SiteKind string

const (
	// SiteKindCatalog is a directory of API specifications, with optional
	// guides beside them. It is what a directory build has always been.
	SiteKindCatalog SiteKind = "catalog"
	// SiteKindDocs is a documentation site. It may hold zero, one or many API
	// references. Its pages and labels never call it a catalog.
	SiteKindDocs SiteKind = "docs"
)

// IsDocs reports whether the site is a docs site.
func (k SiteKind) IsDocs() bool {
	return k == SiteKindDocs
}

// SiteNavItemKind names what a navigation item points at.
type SiteNavItemKind string

const (
	// SiteNavItemPage is a Markdown content page.
	SiteNavItemPage SiteNavItemKind = "page"
	// SiteNavItemService is an API reference: one catalog service.
	SiteNavItemService SiteNavItemKind = "service"
	// SiteNavItemLink is a link that leaves the site.
	SiteNavItemLink SiteNavItemKind = "link"
	// SiteNavItemGroup is a titled group of items: a nested folder, or a group
	// in nav.yaml. Its Href, when set, is its landing page.
	SiteNavItemGroup SiteNavItemKind = "group"
)

// SiteNav is the typed navigation tree of a directory build: tabs, sections
// in each tab, and items in each section. Templates, agent artifacts and
// hosts read the same tree.
type SiteNav struct {
	Tabs []*SiteNavTab `json:"tabs"`
	// DirectoryLinks spells a link to a folder's index page as the folder
	// ("guides/"), for a site that is served and not opened from disk.
	DirectoryLinks bool `json:"-"`
}

// SiteNavTab is one top-level tab.
type SiteNavTab struct {
	// GeneratedAPIs marks the API tab added by folder navigation.
	GeneratedAPIs bool   `json:"generatedAPIs,omitempty"`
	Title         string `json:"title"`
	Slug          string `json:"slug"`
	Href          string `json:"href"`
	// Icon is the tab's icon name: its first folder's _index.md icon, or the
	// landing page's in nav.yaml. Empty when none names one.
	Icon     string            `json:"icon,omitempty"`
	Sections []*SiteNavSection `json:"sections,omitempty"`
	// HasLandingPage distinguishes an authored HTML page from a shortcut
	// to the first visible child.
	HasLandingPage bool `json:"hasLandingPage,omitempty"`
	// MarkdownHref keeps the authored landing page when Href falls back to a public page.
	MarkdownHref string `json:"markdownHref,omitempty"`
}

// SiteNavSection is one titled group of items inside a tab.
type SiteNavSection struct {
	Title string         `json:"title"`
	Slug  string         `json:"slug"`
	Href  string         `json:"href,omitempty"`
	Items []*SiteNavItem `json:"items,omitempty"`
	// MarkdownHref is the section's landing page for agents.
	MarkdownHref string `json:"markdownHref,omitempty"`
}

// SiteNavItem is one entry in a section. Children hold nested items.
type SiteNavItem struct {
	Kind        SiteNavItemKind `json:"kind"`
	Title       string          `json:"title"`
	Href        string          `json:"href"`
	Description string          `json:"description,omitempty"`
	// Icon is the icon name the page or folder index sets in front matter.
	// Themes choose how to draw it.
	Icon     string         `json:"icon,omitempty"`
	Children []*SiteNavItem `json:"children,omitempty"`
	// MarkdownHref is the page or group landing page for agents.
	MarkdownHref string `json:"markdownHref,omitempty"`
	// Audience is the page item audience. Human surfaces skip agents-only
	// items; agent files skip humans-only items.
	Audience ContentAudience `json:"audience,omitempty"`
}

// SiteBrand is the brand content a directory build shows. Templates render
// it; it never comes from a theme.
type SiteBrand struct {
	Logo        string            `json:"logo,omitempty"`
	Favicon     string            `json:"favicon,omitempty"`
	HeaderLinks []*SiteHeaderLink `json:"headerLinks,omitempty"`
}

// SiteDocsContext carries the host site's branding and, for docs sites,
// its title and navigation to each API reference page.
type SiteDocsContext struct {
	Kind      SiteKind
	Title     string
	HomeLabel string
	Brand     *SiteBrand
	Nav       *SiteNav
	// SpecPath is the reference's folder from the site root.
	SpecPath string
}

// SiteHeaderLink is one link in the site header.
type SiteHeaderLink struct {
	Label string `json:"label"`
	Href  string `json:"href"`
}
