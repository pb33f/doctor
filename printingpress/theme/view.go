// Copyright 2024-2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io
// SPDX-License-Identifier: Apache-2.0

package theme

import (
	"html/template"
	"net/url"
	"strings"

	ppmodel "github.com/pb33f/doctor/printingpress/model"
)

// Shape is the kind of page a layout draws.
type Shape string

const (
	// ShapeAPI is a page of one API reference: the hydrated pp-layout shell.
	ShapeAPI Shape = "api"
	// ShapeSiteNav is a directory-build page with a navigation column.
	ShapeSiteNav Shape = "site-nav"
	// ShapeSite is a directory-build page with a header and no navigation
	// column, such as a version overview.
	ShapeSite Shape = "site"
)

// PageView is everything layout.html can draw for one page. Engine holds the
// pieces the engine owns (hydration wiring, the pp-nav element, scripts);
// everything else is plain data a theme arranges as it likes.
type PageView struct {
	Shape    Shape
	Embedded bool
	Page     PageInfo
	Site     SiteInfo
	Head     HeadView
	Hero     HeroView
	Footer   FooterView
	Header   HeaderView
	Engine   EngineView
	// Theme is the theme drawing the page. The engine fills it in.
	Theme ThemeView
	// Content is the page body, already rendered.
	Content template.HTML
}

// HeaderView is what the header of a page with a navigation column shows
// beside the site title.
type HeaderView struct {
	// TitleHref is where the site title links: the catalog when the API is
	// part of one, else the API overview. It is relative to the page.
	TitleHref string
	// Versions switches between the versions of the API. It is nil when there
	// is one version, or when the navigation column switches contracts.
	Versions *VersionPickerView
}

// VersionPickerView is a menu of versions; each option opens that version.
type VersionPickerView struct {
	WrapperClass string
	SelectClass  string
	// ShowLabel puts a "Version" label before the menu.
	ShowLabel bool
	// Trigger is the text on the menu button.
	Trigger string
	Options []VersionOptionView
}

// VersionOptionView is one version in a VersionPickerView.
type VersionOptionView struct {
	Label   string
	Href    string
	Checked bool
}

// IsAPI reports whether the page is an API reference page.
func (v *PageView) IsAPI() bool { return v.Shape == ShapeAPI }

// HasNav reports whether the page has a navigation column.
func (v *PageView) HasNav() bool { return v.Shape == ShapeAPI || v.Shape == ShapeSiteNav }

// PageInfo describes the page itself.
type PageInfo struct {
	// Title is the browser title.
	Title string
	// Heading is the page title without the site title, for a page bar.
	// Empty on API pages, which draw their own breadcrumb.
	Heading     string
	Description string
	// MarkdownHref is the page.md beside the page, relative to it.
	MarkdownHref string
	// RelPath is the page's file from the site root ("guides/setup/index.html").
	RelPath string
	// URL is the page's address from the site root, as a visitor types it:
	// "guides/setup/" for a folder index, and empty for the home page.
	URL string
	// Canonical is the page's public address, for a canonical link. Empty
	// when the site has no address (site.url).
	Canonical string
	// Source is a docs page's source file from the docs folder
	// ("guides/setup.md"). Empty on other pages.
	Source string
	// HomeHref is the site home, relative to the page.
	HomeHref string
	// Root is the path from the page back to the site root ("" or "../").
	Root string
	// Headings are the page's second and third level headings, for a
	// table of contents.
	Headings []HeadingView
	// Kind says which kind of docs page this is, so a layout can give each
	// its own shape. Empty for a page that is not a page of a docs site.
	Kind PageKind
	// Icon is the page's icon name from front matter, or empty.
	Icon string
	// Action is the page's action from front matter, with its link ready to
	// place. Nil when the page names none.
	Action *ActionView
	// Params are the page's values for the theme, from front matter: its
	// own, over its section's. The engine reads none of them.
	Params map[string]string
	// Layout is the layout the page names in front matter, or empty. The
	// page is drawn by that template in place of layout.html.
	Layout string
	// Body is a docs page's own content, drawn, with nothing around it: no
	// breadcrumb, title block or page lists. A layout that draws its own
	// frame places it where Content would go. Empty on other pages.
	Body template.HTML
}

// Param is one of the page's values for the theme, or fallback when the
// page and its section set none.
func (p PageInfo) Param(name, fallback string) string {
	if value := p.Params[name]; value != "" {
		return value
	}
	return fallback
}

// PageKind is the kind of a docs page.
type PageKind string

const (
	// PageKindHome is the site's home page.
	PageKindHome PageKind = "home"
	// PageKindSection is a section's landing page (its _index.md).
	PageKindSection PageKind = "section"
	// PageKindPage is every other docs page.
	PageKindPage PageKind = "page"
)

// ActionView is the one thing to do after reading a page, such as opening
// the screen it describes.
type ActionView struct {
	Label string
	Href  string
	// Icon is an icon name, or empty.
	Icon string
	// External reports a link that leaves the docs site.
	External bool
}

// HeadingView is one heading of the page body.
type HeadingView struct {
	Level int
	ID    string
	Text  string
}

// SiteInfo describes the site the page belongs to.
type SiteInfo struct {
	Title string
	// Kind is "docs" or "catalog" for a directory build, empty for a single
	// API reference.
	Kind  ppmodel.SiteKind
	Brand *ppmodel.SiteBrand
	// Nav is the navigation tree, for themes that draw it themselves.
	Nav *NavView
	// URL is the site's public address with a trailing slash, or empty.
	URL string

	link func(source string) string
}

// SetLinker gives the site the function behind Link.
func (s *SiteInfo) SetLinker(link func(source string) string) {
	s.link = link
}

// Link is the href, from this page, of a docs page named by its source file
// from the docs folder: {{.Site.Link "guides/setup.md"}}. It follows the
// page's slug and the site's URL form, so a layout never writes a page's
// file name itself. It is empty for a file that is not a page of the site.
func (s SiteInfo) Link(source string) string {
	if s.link == nil {
		return ""
	}
	return s.link(source)
}

// NavView is the navigation tree with hrefs already relative to the page.
type NavView struct {
	Tabs []*NavTabView
}

// NavTabView is one tab.
type NavTabView struct {
	Title  string
	Href   string
	Active bool
	IsHome bool
	// Icon is the tab's icon name from front matter, or empty.
	Icon     string
	Sections []*NavSectionView
}

// NavSectionView is one section of a tab.
type NavSectionView struct {
	Title  string
	Href   string
	Active bool
	Items  []*NavItemView
}

// NavItemView is one item; Children hold nested items.
type NavItemView struct {
	Kind  ppmodel.SiteNavItemKind
	Title string
	// Icon is the icon name from front matter, or empty.
	Icon     string
	Href     string
	External bool
	Active   bool
	Children []*NavItemView
}

// ThemeView names the theme that draws a page, and its files.
type ThemeView struct {
	Name string
	// Palettes are the theme's palettes, in theme order.
	Palettes []Palette
	// DefaultPalette is the palette a reader sees first; empty follows the
	// system.
	DefaultPalette string
	// CSS and JS are asset names in load order, the furthest parent first.
	// Pass each one to Head.Asset for its href.
	CSS []string
	JS  []string
}

// HeadView holds what the page head needs.
type HeadView struct {
	// BaseHref, when set, is written as <base href>.
	BaseHref string
	// Extra lists page-specific stylesheet hrefs, already resolved.
	Extra []string
	// Script is the engine's JS bundle href, already resolved.
	Script string
	// staticHref resolves an engine static asset name to an href.
	staticHref func(name string) string
	// themeHref resolves a theme asset name to an href.
	themeHref func(name string) string
}

// Static returns the href of an engine static asset, such as
// "printing-press.css".
func (h HeadView) Static(name string) string {
	if h.staticHref == nil {
		return "static/" + name
	}
	return h.staticHref(name)
}

// Asset returns the href of one of the theme's own assets.
func (h HeadView) Asset(name string) string {
	if h.themeHref == nil {
		return name
	}
	return h.themeHref(name)
}

// HeroView is the title block some directory-build pages show.
type HeroView struct {
	ShowTitle bool
	Title     string
	Subtitle  string
}

// Show reports whether the hero block has anything to draw.
func (h HeroView) Show() bool { return h.ShowTitle || h.Subtitle != "" }

// FooterView is the footer configuration. Themes supply their own defaults.
type FooterView struct {
	Enabled   bool
	URL       string
	LinkTitle string
	Build     string
}

// EngineView holds engine-rendered fragments. Themes place them; they never
// need to know what is inside.
type EngineView struct {
	// HTMLAttrs are attributes for the <html> element.
	HTMLAttrs template.HTMLAttr
	// BodyAttrs are attributes for the <body> element.
	BodyAttrs template.HTMLAttr
	// Nav is the complete pp-nav element.
	Nav template.HTML
	// SiteNav is the docs navigation an API page in a docs site shows above
	// its own navigation. Themes that draw the docs navigation themselves
	// leave it out.
	SiteNav template.HTML
	// HeaderTools are controls for the site header, such as a version picker.
	HeaderTools template.HTML
	// Breadcrumb is the page's breadcrumb, drawn as the page body draws it.
	// A theme that shows it in its own header draws this and hides the
	// body's copy (.pp-breadcrumb inside the content). Empty when the page
	// has none.
	Breadcrumb template.HTML
	// BeforeContent goes at the top of the main area.
	BeforeContent template.HTML
	// AfterBody goes at the end of <body>: hydration and helper scripts.
	AfterBody template.HTML
}

// NewHeadView builds a HeadView with the engine's asset resolvers.
func NewHeadView(baseHref string, extra []string, script string, staticHref, themeHref func(string) string) HeadView {
	return HeadView{BaseHref: baseHref, Extra: extra, Script: script, staticHref: staticHref, themeHref: themeHref}
}

// Current is the tab the page belongs to, or the first tab.
func (n *NavView) Current() *NavTabView {
	if n == nil || len(n.Tabs) == 0 {
		return nil
	}
	for _, tab := range n.Tabs {
		if tab.Active {
			return tab
		}
	}
	return n.Tabs[0]
}

// SiteAsset resolves a relative brand image from the site root.
// Root-relative and external addresses are already complete.
func (p PageInfo) SiteAsset(href string) string {
	u, err := url.Parse(href)
	if err != nil || u.IsAbs() || u.Path == "" || strings.HasPrefix(href, "/") {
		return href
	}
	return p.Root + href
}
