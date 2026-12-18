// Copyright 2024-2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io
// SPDX-License-Identifier: Apache-2.0

package printingpress

import (
	"path"
	"regexp"
	"strings"

	"github.com/pb33f/doctor/printingpress/internal/pppaths"
	ppmodel "github.com/pb33f/doctor/printingpress/model"
	"github.com/pb33f/doctor/printingpress/render"
)

// parseContentAudience reads the audience front matter value.
func parseContentAudience(raw string) (ppmodel.ContentAudience, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "all":
		return ppmodel.ContentAudienceAll, true
	case string(ppmodel.ContentAudienceAgents):
		return ppmodel.ContentAudienceAgents, true
	case string(ppmodel.ContentAudienceHumans):
		return ppmodel.ContentAudienceHumans, true
	default:
		return ppmodel.ContentAudienceAll, false
	}
}

// contentMarkdownHref is the page.md file beside a page's HTML file.
func contentMarkdownHref(htmlHref string) string {
	return strings.TrimSuffix(htmlHref, pppaths.ExtHTML) + pppaths.ExtMarkdown
}

// renderContentPageMarkdown builds page.md: the title, the description, then
// the body with its links pointing at other page.md files and its images at
// the copied assets.
func (pp *PrintingPress) renderContentPageMarkdown(ctx *contentPageContext, page *ppmodel.ContentPage, body string) string {
	quiet := page.Audience.ForHumans()
	body = rewriteMarkdownSource(body, func(raw string) (string, bool) {
		return pp.rewriteContentPageMarkdownLink(ctx, page, raw, quiet)
	}, func(raw string) (string, bool) {
		return pp.rewriteContentPageAsset(ctx, page, raw)
	})
	body = strings.Trim(body, "\r\n")
	var out strings.Builder
	title := "# " + singleLine(page.Title)
	if body == title || strings.HasPrefix(body, title+"\n") {
		// The page opens with its own title heading: keep it first.
		body = strings.Trim(strings.TrimPrefix(body, title), "\r\n")
	}
	out.WriteString(title)
	out.WriteString("\n\n")
	if page.Description != "" {
		out.WriteString(render.QuoteMarkdown(page.Description))
		out.WriteString("\n\n")
	}
	out.WriteString(body)
	out.WriteString("\n")
	return out.String()
}

// extraBlankLinesPattern finds runs of blank lines, such as those a removed
// audience block leaves.
var extraBlankLinesPattern = regexp.MustCompile(`\n[ \t]*\n(?:[ \t]*\n)+`)

// rewriteContentPageMarkdownLink points a link to another content page at
// that page's page.md, or at its HTML when it has no page.md. The HTML pass
// already warned about broken links, so this one stays quiet unless the page
// has no HTML.
func (pp *PrintingPress) rewriteContentPageMarkdownLink(ctx *contentPageContext, page *ppmodel.ContentPage, raw string, quiet bool) (string, bool) {
	if shouldSkipContentHref(raw) || ctx.isEmbedLink(page, raw) {
		return "", false
	}
	target, fragment := splitMarkdownHref(raw)
	if strings.TrimSpace(target) == "" {
		return "", false
	}
	if ext := strings.ToLower(path.Ext(target)); ext != pppaths.ExtMarkdown {
		// A linked video, audio file or download points at its copy.
		if _, ok := contentAssetReadLimit(ext); ok {
			return pp.rewriteContentPageAsset(ctx, page, raw)
		}
		return "", false
	}
	resolved, err := ctx.loader.Resolve(page.SourceDir, target)
	if err != nil {
		if !quiet {
			pp.warnContentPage("custom page link could not be resolved", raw, err)
		}
		return "", false
	}
	key := canonicalContentPath(ctx.loader, resolved)
	if href, ok := ctx.markdownByPath[key]; ok {
		return relativeContentHref(contentOutputPath(page), href) + fragment, true
	}
	if href, ok := ctx.linkByPath[key]; ok {
		return relativeContentHref(contentOutputPath(page), href) + fragment, true
	}
	if isGeneratedAgentIndex(target) {
		return relativeContentHref(contentOutputPath(page), pppaths.FileAgentsGuide) + fragment, true
	}
	if !quiet {
		pp.warnContentPage("custom page link target was not rendered; leaving original link", raw, nil)
	}
	return "", false
}

// isGeneratedAgentIndex recognizes a link to the generated root guide from
// a page or one of its ancestors. A real nested page takes precedence.
func isGeneratedAgentIndex(target string) bool {
	if !strings.EqualFold(path.Base(target), pppaths.FileAgentsGuide) {
		return false
	}
	dir := path.Dir(target)
	for _, part := range strings.Split(dir, "/") {
		if part != "." && part != ".." {
			return false
		}
	}
	return true
}
