// Copyright 2024-2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io
// SPDX-License-Identifier: Apache-2.0

package printingpress

import (
	"encoding/xml"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/pb33f/doctor/printingpress/internal/pppaths"
	ppmodel "github.com/pb33f/doctor/printingpress/model"
)

const (
	// SiteURLsDirectory writes a page as the index of a folder of its own
	// name: guides/setup.md is guides/setup/index.html, served at
	// guides/setup/. It is the default for a docs site.
	SiteURLsDirectory = "directory"
	// SiteURLsFile writes a page as a file of its own name: guides/setup.md
	// is guides/setup.html. It is the default for a catalog.
	SiteURLsFile = "file"

	fileSitemapXML = "sitemap.xml"
)

// normalizeSiteURLs checks the URLs setting. Empty lets the site kind decide.
func normalizeSiteURLs(raw string) (string, error) {
	switch value := strings.ToLower(strings.TrimSpace(raw)); value {
	case "", SiteURLsDirectory, SiteURLsFile:
		return value, nil
	default:
		return "", fmt.Errorf("printingpress: invalid site urls %q: expected %q or %q", raw, SiteURLsDirectory, SiteURLsFile)
	}
}

// normalizeSiteURL checks the site's public address and returns it with one
// trailing slash. It must be absolute: the sitemap and canonical links are
// read away from the site.
func normalizeSiteURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.User != nil || parsed.RawQuery != "" || parsed.ForceQuery || parsed.Fragment != "" {
		return "", fmt.Errorf("printingpress: invalid site url %q: expected an absolute http or https address", raw)
	}
	return strings.TrimRight(parsed.String(), "/") + "/", nil
}

// directoryURLs reports whether the site's own pages are written as folder
// indexes.
func (ap *AggregatePrintingPress) directoryURLs(kind ppmodel.SiteKind) bool {
	switch ap.config.URLs {
	case SiteURLsDirectory:
		return true
	case SiteURLsFile:
		return false
	}
	return kind.IsDocs()
}

// directoryLinks reports whether links to a folder's index are written as
// the folder ("guides/"). A portable build is opened from disk, where a
// folder address shows no page, so its links name index.html.
func (ap *AggregatePrintingPress) directoryLinks(kind ppmodel.SiteKind) bool {
	return ap.directoryURLs(kind) && ap.config.AssetMode == HTMLAssetModeServed
}

// siteLinkHref is the link from a page in fromDir to a page of the site.
func siteLinkHref(directoryLinks bool, fromDir, target string) string {
	href := relativeCatalogHref(fromDir, target)
	if directoryLinks {
		return pppaths.DirectoryLink(href)
	}
	return href
}

// navLinkHref is siteLinkHref with the navigation tree's link spelling.
func navLinkHref(nav *ppmodel.SiteNav, fromDir, target string) string {
	return siteLinkHref(nav != nil && nav.DirectoryLinks, fromDir, target)
}

// sitePageSourceKey is a docs page's source file as .Site.Link compares it.
func sitePageSourceKey(source string) string {
	return strings.TrimPrefix(filepath.ToSlash(strings.TrimSpace(source)), "/")
}

// sitePageHrefs maps each page of the site a person can open to its file,
// by source file from the docs folder. The home page is _index.md.
func sitePageHrefs(catalog *ppmodel.CatalogSite) map[string]string {
	hrefs := make(map[string]string, len(catalog.ContentPages)+1)
	for _, page := range append([]*ppmodel.ContentPage{catalog.HomePage}, catalog.ContentPages...) {
		if page == nil || page.Href == "" || page.SourceRelPath == "" {
			continue
		}
		hrefs[sitePageSourceKey(page.SourceRelPath)] = page.Href
	}
	return hrefs
}

// sitePagePath is a page's address from the site root, as a visitor types
// it: "guides/setup/" for guides/setup/index.html, and empty for the home
// page. A page that is not a folder index keeps its file name.
func sitePagePath(relPath string) string {
	relPath = strings.TrimPrefix(filepath.ToSlash(relPath), "/")
	if pppaths.IsDirectoryIndex(relPath) {
		return strings.TrimSuffix(relPath, pppaths.FileIndexHTML)
	}
	return relPath
}

// canonicalPageURL is a page's public address, or empty when the site has
// no address.
func canonicalPageURL(siteURL, relPath string) string {
	if siteURL == "" {
		return ""
	}
	return siteURL + escapeContentPath(sitePagePath(relPath))
}

type sitemapURL struct {
	Loc string `xml:"loc"`
}

type sitemapURLSet struct {
	XMLName xml.Name     `xml:"urlset"`
	XMLNS   string       `xml:"xmlns,attr"`
	URLs    []sitemapURL `xml:"url"`
}

// writeSitemap writes sitemap.xml at the site root: the home page, then every
// page of the site a person can open, in the order they were written. It
// writes nothing when the site has no address.
func (ap *AggregatePrintingPress) writeSitemap(relPaths []string) (string, error) {
	siteURL := ap.config.SiteURL
	if siteURL == "" {
		return "", nil
	}
	set := sitemapURLSet{XMLNS: "http://www.sitemaps.org/schemas/sitemap/0.9"}
	seen := make(map[string]struct{}, len(relPaths))
	for _, relPath := range relPaths {
		loc := canonicalPageURL(siteURL, relPath)
		if _, ok := seen[loc]; ok {
			continue
		}
		seen[loc] = struct{}{}
		set.URLs = append(set.URLs, sitemapURL{Loc: loc})
	}
	body, err := xml.MarshalIndent(set, "", "  ")
	if err != nil {
		return "", err
	}
	target := filepath.Join(ap.config.OutputDir, fileSitemapXML)
	if err := os.WriteFile(target, append([]byte(xml.Header), append(body, '\n')...), 0o644); err != nil {
		return "", fmt.Errorf("printingpress: writing %s: %w", fileSitemapXML, err)
	}
	return target, nil
}
