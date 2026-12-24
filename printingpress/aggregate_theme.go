// Copyright 2024-2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io
// SPDX-License-Identifier: Apache-2.0

package printingpress

import (
	"fmt"
	htmlstd "html"
	"html/template"
	"io/fs"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/pb33f/doctor/printingpress/internal/pppaths"
	"github.com/pb33f/doctor/printingpress/internal/sitefs"
	ppmodel "github.com/pb33f/doctor/printingpress/model"
	"github.com/pb33f/doctor/printingpress/render"
	"github.com/pb33f/doctor/printingpress/theme"
)

// pageHeading is the page title without the site title the browser title
// ends with, for a breadcrumb or a page bar.
func pageHeading(title, siteTitle string) string {
	if siteTitle = strings.TrimSpace(siteTitle); siteTitle != "" {
		title = strings.TrimSuffix(title, " - "+siteTitle)
	}
	return title
}

// themeStack loads the directory build's theme once.
func (ap *AggregatePrintingPress) themeStack() (*theme.Stack, error) {
	if ap.theme != nil {
		return ap.theme, nil
	}
	stack, err := render.LoadTheme(ap.config.Theme, ap.siteLayoutsDir())
	if err != nil {
		return nil, err
	}
	ap.theme = stack
	return stack, nil
}

// siteLayoutsDir is the site's own layouts folder: the configured one, or
// layouts/ under the scan root.
func (ap *AggregatePrintingPress) siteLayoutsDir() string {
	if dir := strings.TrimSpace(ap.config.SiteLayouts); dir != "" {
		return dir
	}
	if root := ap.siteRoot; root != "" {
		return filepath.Join(root, "layouts")
	}
	return ""
}

// writeCatalogPage draws one directory-build page through the theme.
func (ap *AggregatePrintingPress) writeCatalogPage(filePath string, page catalogPageData) error {
	stack, err := ap.themeStack()
	if err != nil {
		return err
	}
	if layout := page.PageLayout; layout != "" && ap.config.Logger != nil {
		if _, ok := stack.PageLayout(layout); !ok {
			ap.config.Logger.Warn("printingpress: page names a layout that no layouts folder has; using layout.html", "page", filePath, "layout", layout, "theme", stack.Name())
		}
	}
	view, err := ap.catalogPageView(page, stack)
	if err != nil {
		return failedPage(filePath, stack, err)
	}
	return writeThemePage(filePath, stack, view)
}

// catalogPageView builds the theme view of a directory-build page, drawing
// its body and header tools through the theme.
func (ap *AggregatePrintingPress) catalogPageView(page catalogPageData, stack *theme.Stack) (*theme.PageView, error) {
	var body template.HTML
	if page.Content.Template != "" {
		var err error
		if body, err = stack.RenderTemplate(page.Content.Template, page.Content.Data); err != nil {
			return nil, err
		}
	}
	fromDir := path.Dir(page.RelPath)
	resolve := func(href string) string { return catalogAssetHref(page.AssetBase, href) }
	extra := []string{
		resolve(pppaths.StaticAsset(pppaths.FilePrintingPressIndexCSS)),
		resolve(pppaths.StaticAsset(pppaths.FilePrintingPressCatalogCSS)),
	}
	markdownHref := ""
	if page.MarkdownHref != "" {
		markdownHref = path.Base(page.MarkdownHref)
	}
	subtitle := page.Subtitle
	if strings.TrimSpace(subtitle) == "" {
		subtitle = ""
	}
	view := &theme.PageView{
		Shape: theme.ShapeSite,
		Page: theme.PageInfo{
			Title:        page.Title,
			Heading:      pageHeading(page.Title, page.HeaderTitle),
			Description:  page.MetaDescription,
			MarkdownHref: markdownHref,
			RelPath:      page.RelPath,
			URL:          sitePagePath(page.RelPath),
			Canonical:    canonicalPageURL(ap.config.SiteURL, page.RelPath),
			Source:       page.PageSource,
			HomeHref:     relativeCatalogHref(fromDir, pppaths.FileIndexHTML),
			Root:         strings.TrimSuffix(relativeCatalogHref(fromDir, pppaths.FileIndexHTML), pppaths.FileIndexHTML),
			Headings:     pageHeadings(string(body)),
			Kind:         page.PageKind,
			Icon:         page.PageIcon,
			Action:       page.PageAction,
			Params:       page.PageParams,
			Layout:       page.PageLayout,
			Body:         page.PageBody,
		},
		Site: theme.SiteInfo{Title: page.HeaderTitle, URL: ap.config.SiteURL},
		Head: theme.NewHeadView("", extra, resolve(pppaths.StaticAsset(pppaths.FilePrintingPressJS)),
			func(name string) string { return resolve(pppaths.StaticAsset(name)) },
			func(name string) string { return resolve(path.Join(stack.AssetDir(), name)) },
		),
		Hero:    theme.HeroView{ShowTitle: page.ShowHeroTitle, Title: page.Title, Subtitle: subtitle},
		Footer:  render.FooterView(page.Footer),
		Content: body,
	}
	if catalog := ap.catalog; catalog != nil {
		view.Site.Kind = catalog.Kind
		view.Site.Brand = catalog.Brand
		view.Site.Nav = siteNavView(catalog.Nav, page.RelPath, path.Dir(page.RelPath))
		view.Page.HomeHref = navLinkHref(catalog.Nav, fromDir, pppaths.FileIndexHTML)
		view.Site.SetLinker(func(source string) string {
			target, ok := ap.pageHrefs[sitePageSourceKey(source)]
			if !ok {
				return ""
			}
			return navLinkHref(catalog.Nav, fromDir, target)
		})
	}
	if catalogPageHasNav(page) {
		view.Shape = theme.ShapeSiteNav
		view.Header.TitleHref = view.Page.HomeHref
		var attrs strings.Builder
		if strings.TrimSpace(page.AssetBase) != "" {
			if err := writeCatalogOptionalAttr(&attrs, "data-pp-base-url", page.AssetBase); err != nil {
				return nil, err
			}
		}
		view.Engine.BodyAttrs = template.HTMLAttr(attrs.String())
		view.Engine.Nav = template.HTML(heldNavHTML("pp-nav", "", page.ActiveNavSlug, catalogNavHTML(page)))
		return view, nil
	}
	if picker := catalogHeaderVersionPicker(fromDir, page.RelPath, page.Service); picker != nil {
		tools, err := stack.RenderTemplate(templateCatalogVersionPicker, picker)
		if err != nil {
			return nil, err
		}
		view.Engine.HeaderTools = tools
	}
	return view, nil
}

// siteNavView is the navigation tree for themes that draw their own
// navigation. relPath is the page from the site root, and hrefs are relative
// to fromDir. Agents-only items are left out.
func siteNavView(siteNav *ppmodel.SiteNav, relPath, fromDir string) *theme.NavView {
	siteNav = humanSiteNav(siteNav)
	if siteNav == nil {
		return nil
	}
	href := func(target string) string {
		if target == "" {
			return ""
		}
		return siteLinkHref(siteNav.DirectoryLinks, fromDir, target)
	}
	var items func([]*ppmodel.SiteNavItem) []*theme.NavItemView
	items = func(source []*ppmodel.SiteNavItem) []*theme.NavItemView {
		out := make([]*theme.NavItemView, 0, len(source))
		for _, item := range source {
			if !item.Audience.ForHumans() {
				continue
			}
			view := &theme.NavItemView{Kind: item.Kind, Title: item.Title, Icon: item.Icon, Active: siteNavItemActive(item, relPath)}
			if item.Kind == ppmodel.SiteNavItemLink {
				view.Href, view.External = item.Href, true
			} else {
				view.Href = href(item.Href)
			}
			view.Children = items(item.Children)
			out = append(out, view)
		}
		return out
	}
	nav := &theme.NavView{}
	for _, tab := range siteNav.Tabs {
		tabView := &theme.NavTabView{Title: tab.Title, Href: href(tab.Href), IsHome: isHomeTab(tab), Icon: tab.Icon}
		for _, section := range tab.Sections {
			sectionView := &theme.NavSectionView{Title: section.Title, Href: href(section.Href), Active: section.Href != "" && section.Href == relPath}
			sectionView.Items = items(section.Items)
			if sectionView.Active || navItemsActive(sectionView.Items) {
				tabView.Active = true
			}
			tabView.Sections = append(tabView.Sections, sectionView)
		}
		if tab.Href == relPath {
			tabView.Active = true
		}
		nav.Tabs = append(nav.Tabs, tabView)
	}
	return nav
}

func navItemsActive(items []*theme.NavItemView) bool {
	for _, item := range items {
		if item.Active || navItemsActive(item.Children) {
			return true
		}
	}
	return false
}

// headingPattern finds second and third level headings that carry an id, as
// the Markdown renderer writes them.
var headingPattern = regexp.MustCompile(`<h([23]) id="([^"]+)"[^>]*>(.*?)</h[23]>`)

var tagPattern = regexp.MustCompile(`<[^>]+>`)

// pageHeadings lists a body's headings for a table of contents.
func pageHeadings(body string) []theme.HeadingView {
	matches := headingPattern.FindAllStringSubmatch(body, -1)
	headings := make([]theme.HeadingView, 0, len(matches))
	for _, match := range matches {
		text := strings.TrimSpace(htmlstd.UnescapeString(tagPattern.ReplaceAllString(match[3], "")))
		if text == "" {
			continue
		}
		level := 2
		if match[1] == "3" {
			level = 3
		}
		headings = append(headings, theme.HeadingView{Level: level, ID: htmlstd.UnescapeString(match[2]), Text: text})
	}
	return headings
}

// Local brand images keep their root-relative path. Hosted images and URLs
// beginning with / already belong to the host.
func (ap *AggregatePrintingPress) copyBrandAssets(brand *ppmodel.SiteBrand) ([]string, error) {
	if brand == nil {
		return nil, nil
	}
	var written []string
	for _, src := range []string{brand.Logo, brand.Favicon} {
		if src == "" || strings.HasPrefix(src, "/") {
			continue
		}
		u, err := url.Parse(src)
		if err != nil {
			return nil, fmt.Errorf("reading brand image %q: %w", src, err)
		}
		if u.IsAbs() {
			if (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
				return nil, fmt.Errorf("unsupported brand image URL %q", src)
			}
			continue
		}
		name := path.Clean(u.Path)
		if !fs.ValidPath(name) || !filepath.IsLocal(name) {
			return nil, fmt.Errorf("invalid brand image path %q", src)
		}
		switch strings.ToLower(path.Ext(name)) {
		case ".svg", ".ico", ".png", ".jpg", ".jpeg", ".gif", ".webp", ".avif":
		default:
			return nil, fmt.Errorf("unsupported brand image %q", src)
		}
		image, err := fs.ReadFile(sitefs.Dir(ap.config.ScanRoot), name)
		if err != nil {
			return nil, fmt.Errorf("reading brand image %q: %w", src, err)
		}
		out := filepath.Join(ap.config.OutputDir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return nil, err
		}
		if err := os.WriteFile(out, image, 0o644); err != nil {
			return nil, err
		}
		written = append(written, out)
	}
	return written, nil
}
