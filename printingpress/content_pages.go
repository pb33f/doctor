// Copyright 2024-2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io
// SPDX-License-Identifier: Apache-2.0

package printingpress

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/pb33f/doctor/printingpress/content"
	"github.com/pb33f/doctor/printingpress/internal/pppaths"
	"github.com/pb33f/doctor/printingpress/internal/textlimit"
	ppmodel "github.com/pb33f/doctor/printingpress/model"
	slugpkg "github.com/pb33f/doctor/printingpress/slug"
	"golang.org/x/text/unicode/norm"
)

const (
	contentPageReadLimit        int64 = 2 * 1024 * 1024
	contentPartialReadLimit     int64 = 512 * 1024
	contentPartialExpandLimit   int   = 2 * 1024 * 1024
	contentPartialMaxDepth            = 8
	contentPartialMaxExpansions       = 128
	contentImageAssetReadLimit  int64 = 5 * 1024 * 1024
	contentPageDefaultOrder           = 1000
)

type conventionalContentPage struct {
	key          string
	filename     string
	title        string
	slug         string
	order        int
	specialGuide bool
}

var conventionalContentPages = []conventionalContentPage{
	{key: "about", filename: "about.md", title: "About", slug: "about", order: 10},
	{key: "quickstart", filename: "quickstart.md", title: "Quickstart", slug: "quickstart", order: 20},
	{key: "guide", filename: "guide.md", title: "Guide", slug: "guide", order: 30},
	{key: "auth", filename: "auth.md", title: "Auth", slug: "auth", order: 40},
	{key: "security", filename: "security.md", title: "Security", slug: "security", order: 50},
	{key: "errors", filename: "errors.md", title: "Errors", slug: "errors", order: 60},
	{key: "webhooks", filename: "webhooks.md", title: "Webhooks Guide", slug: "webhooks-guide", order: 70, specialGuide: true},
	{key: "sdks", filename: "sdks.md", title: "SDKs", slug: "sdks", order: 80},
	{key: "faq", filename: "faq.md", title: "FAQ", slug: "faq", order: 90},
	{key: "changelog", filename: "changelog.md", title: "Changelog", slug: "changelog", order: 100},
}

var reservedContentRoutes = map[string]struct{}{
	strings.TrimSuffix(pppaths.FileIndexHTML, pppaths.ExtHTML):    {},
	strings.TrimSuffix(pppaths.FileBundleJSON, pppaths.ExtJSON):   {},
	strings.TrimSuffix(pppaths.FileManifestJSON, pppaths.ExtJSON): {},
	strings.TrimSuffix(pppaths.FileNavJSON, pppaths.ExtJSON):      {},
	pppaths.DiagnosticsSlug: {},
	pppaths.DirOperations:   {},
	pppaths.DirModels:       {},
	pppaths.DirTags:         {},
	pppaths.DirContent:      {},
	pppaths.DirServices:     {},
	pppaths.DirVersions:     {},
	pppaths.DirSpecs:        {},
	pppaths.DirStatic:       {},
	pppaths.DirAssets:       {},
	pppaths.DirData:         {},
	"webhooks":              {},
}

var reservedContentExactRoutes = map[string]struct{}{
	"overview": {},
	"agents":   {},
	strings.TrimSuffix(pppaths.FileGuidesHTML, pppaths.ExtHTML): {},
}

var supportedContentImageExtensions = map[string]struct{}{
	".png":  {},
	".jpg":  {},
	".jpeg": {},
	".gif":  {},
	".webp": {},
	".svg":  {},
}

// supportedContentMediaExtensions are video and audio files a page can link
// or embed. They are copied like images, with a larger limit.
var supportedContentMediaExtensions = map[string]struct{}{
	".mp4": {}, ".webm": {}, ".mov": {}, ".m4v": {},
	".mp3": {}, ".m4a": {}, ".ogg": {}, ".oga": {}, ".wav": {},
}

// supportedContentDownloadExtensions are documents and downloads a page can
// link. They are copied like images.
var supportedContentDownloadExtensions = map[string]struct{}{
	".pdf": {}, ".zip": {},
}

const (
	contentMediaAssetReadLimit    int64 = 100 * 1024 * 1024
	contentDownloadAssetReadLimit int64 = 20 * 1024 * 1024
)

// contentAssetReadLimit is the size limit for a file a page links or embeds,
// by its extension. ok is false for a file the engine does not copy.
func contentAssetReadLimit(ext string) (limit int64, ok bool) {
	ext = strings.ToLower(ext)
	if _, found := supportedContentImageExtensions[ext]; found {
		return contentImageAssetReadLimit, true
	}
	if _, found := supportedContentMediaExtensions[ext]; found {
		return contentMediaAssetReadLimit, true
	}
	if _, found := supportedContentDownloadExtensions[ext]; found {
		return contentDownloadAssetReadLimit, true
	}
	return 0, false
}

type contentPageDraft struct {
	convention    conventionalContentPage
	hasConvention bool
	sourcePath    string
	sourceRelPath string
	sourceDir     string
	aliases       []string
	body          string
	meta          contentPageFrontMatter
	// section is the folder the page sits in, relative to the docs folder;
	// empty for a top-level page.
	section string
	// sectionIndex marks an _index.md file: the landing page and metadata of
	// its folder.
	sectionIndex bool
}

type contentPageSource struct {
	filename string
	relPath  string
	path     string
	fromDocs bool
}

// contentPageFrontMatter is the shared front matter type (package content).
type contentPageFrontMatter = content.FrontMatter

type contentPageContext struct {
	assetAudience ppmodel.ContentAudience
	root          string
	docsRoot      string
	docsOnly      bool
	// docsSite marks the pages of a docs site, where a README beside the
	// docs folder describes the project and is not a page.
	docsSite   bool
	loader     *contentLoader
	bodyLine   map[string]int
	linkByPath map[string]string
	// markdownByPath maps a page's source to its page.md href.
	markdownByPath        map[string]string
	unresolvedAssetByPath map[string]struct{}
	// embedLinks are the links operation embeds wrote into page.md, by page.
	// They already point at API pages, so the page.md pass leaves them.
	embedLinks map[string]struct{}
}

// markEmbedLink records a link an operation embed wrote into a page.
func (ctx *contentPageContext) markEmbedLink(page *ppmodel.ContentPage, href string) {
	if ctx == nil || page == nil {
		return
	}
	if ctx.embedLinks == nil {
		ctx.embedLinks = make(map[string]struct{})
	}
	ctx.embedLinks[contentOutputPath(page)+"\x00"+href] = struct{}{}
}

// isEmbedLink reports whether an operation embed wrote this link on the page.
func (ctx *contentPageContext) isEmbedLink(page *ppmodel.ContentPage, href string) bool {
	if ctx == nil || page == nil || ctx.embedLinks == nil {
		return false
	}
	_, ok := ctx.embedLinks[contentOutputPath(page)+"\x00"+href]
	return ok
}

func (pp *PrintingPress) collectContentPages() {
	pp.site.ContentPages, _ = pp.resolveContentPagesOnly()
}

// splitContentHome takes the top-level _index.md page out of the page list.
// It is the home content of a docs site, drawn on index.html, not a page of
// its own.
func splitContentHome(pages []*ppmodel.ContentPage) ([]*ppmodel.ContentPage, *ppmodel.ContentPage) {
	var home *ppmodel.ContentPage
	kept := pages[:0]
	for _, page := range pages {
		if page != nil && page.SectionIndex && page.Section == "" {
			home = page
			continue
		}
		kept = append(kept, page)
	}
	return kept, home
}

func (pp *PrintingPress) resolveContentPagesOnly() ([]*ppmodel.ContentPage, *contentPageContext) {
	return pp.resolveContentPagesForSite(false)
}

func (pp *PrintingPress) resolveContentPagesForSite(docsSite bool) ([]*ppmodel.ContentPage, *contentPageContext) {
	ctx := pp.newContentPageContext()
	if ctx == nil {
		return nil, nil
	}
	ctx.docsSite = docsSite
	drafts := pp.discoverContentPageDrafts(ctx)
	if len(drafts) == 0 {
		return nil, ctx
	}
	pages := pp.resolveContentPages(drafts, docsSite)
	if len(pages) == 0 {
		return nil, ctx
	}
	ctx.linkByPath = make(map[string]string, len(pages))
	ctx.markdownByPath = make(map[string]string, len(pages))
	for _, page := range pages {
		if page == nil {
			continue
		}
		register := func(source string) {
			key := canonicalContentPath(ctx.loader, source)
			if page.Href != "" {
				ctx.linkByPath[key] = page.Href
			}
			if page.MarkdownHref != "" {
				ctx.markdownByPath[key] = page.MarkdownHref
			}
		}
		register(page.SourcePath)
		for _, alias := range page.SourceAlias {
			register(alias)
		}
	}
	for _, page := range pages {
		pp.renderContentPage(ctx, page)
	}
	return pages, ctx
}

func (pp *PrintingPress) newContentPageContext() *contentPageContext {
	if pp == nil || pp.engineConfig == nil || !pp.engineConfig.ContentDiscoveryEnabled {
		return nil
	}
	root := strings.TrimSpace(pp.engineConfig.ContentBasePath)
	if root == "" {
		return nil
	}
	if pp.engineConfig.ContentSpecPath != "" {
		if isURLString(pp.engineConfig.ContentSpecPath) {
			if isURLString(root) {
				root = strings.TrimRight(root, "/")
			}
		} else {
			root = filepath.Dir(pp.engineConfig.ContentSpecPath)
		}
	}
	docsRoot := ""
	if isURLString(root) {
		if resolved, err := resolveURLReference(ensureURLDirectory(root), "docs"); err == nil {
			docsRoot = resolved
		}
	} else {
		docsRoot = filepath.Join(root, "docs")
	}
	if pp.engineConfig.GuidesFromDocsOnly {
		info, err := os.Lstat(docsRoot)
		if err != nil || !info.IsDir() {
			if err != nil && !errors.Is(err, fs.ErrNotExist) {
				pp.warnContentPage("custom page directory could not be read; skipping", docsRoot, err)
			}
			return nil
		}
		return &contentPageContext{
			root:     docsRoot,
			docsRoot: docsRoot,
			docsOnly: true,
			loader:   newContentLoader(docsRoot),
			bodyLine: make(map[string]int),
		}
	}
	loader := newContentLoader(root, docsRoot)
	if resolved, err := loader.Resolve(root, "docs"); err == nil {
		docsRoot = resolved
	} else {
		docsRoot = ""
	}
	return &contentPageContext{
		root:     root,
		docsRoot: docsRoot,
		loader:   loader,
		bodyLine: make(map[string]int),
	}
}

func (pp *PrintingPress) discoverContentPageDrafts(ctx *contentPageContext) []*contentPageDraft {
	sourcesByName := make(map[string]contentPageSource)
	aliasesByName := make(map[string][]string)
	if !ctx.docsOnly {
		for _, source := range pp.discoverContentPageSources(ctx, ctx.root, false, false) {
			if ctx.docsSite && isReadmeFile(source.path) {
				continue
			}
			sourcesByName[contentPageSourceKey(source.relPath)] = source
		}
	}
	if ctx.docsRoot != "" {
		for _, source := range pp.discoverContentPageSources(ctx, ctx.docsRoot, true, true) {
			key := contentPageSourceKey(source.relPath)
			if rootSource, exists := sourcesByName[key]; exists && !rootSource.fromDocs {
				pp.warnContentPage("custom page in docs ignored because root page takes precedence", source.path, nil)
				aliasesByName[key] = append(aliasesByName[key], source.path)
				continue
			}
			sourcesByName[key] = source
		}
	}
	keys := make([]string, 0, len(sourcesByName))
	for key := range sourcesByName {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	drafts := make([]*contentPageDraft, 0, len(keys))
	for _, key := range keys {
		source := sourcesByName[key]
		data, result, err := ctx.loader.Read(source.path, contentPageReadLimit)
		if err != nil {
			if !isContentNotFound(err, result) {
				pp.warnContentPage("custom page could not be read; skipping", source.path, err)
			}
			continue
		}
		convention, hasConvention := conventionalContentPageForSource(source)
		draft := pp.newContentPageDraft(ctx, convention, hasConvention, result.Path, source.relPath, data, source.fromDocs)
		if draft != nil {
			draft.aliases = aliasesByName[key]
			drafts = append(drafts, draft)
		}
	}
	return drafts
}

func (pp *PrintingPress) discoverContentPageSources(ctx *contentPageContext, root string, fromDocs bool, recursive bool) []contentPageSource {
	if ctx == nil || ctx.loader == nil || isURLString(root) {
		return nil
	}
	resolvedRoot, err := ctx.loader.resolveLocalPath(root)
	if err != nil {
		if !errors.Is(err, errContentNotFound) {
			pp.warnContentPage("custom page directory could not be read; skipping", root, err)
		}
		return nil
	}
	if recursive {
		var sources []contentPageSource
		err = filepath.WalkDir(resolvedRoot, func(walkPath string, entry os.DirEntry, walkErr error) error {
			if walkErr != nil {
				pp.warnContentPage("custom page path could not be read; skipping", walkPath, walkErr)
				if entry != nil && entry.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			if entry == nil {
				return nil
			}
			if entry.IsDir() {
				if walkPath != resolvedRoot && isContentPageSkipDir(entry.Name()) {
					return filepath.SkipDir
				}
				return nil
			}
			if !isContentMarkdownFile(entry) {
				return nil
			}
			relPath, err := filepath.Rel(resolvedRoot, walkPath)
			if err != nil {
				pp.warnContentPage("custom page path could not be resolved; skipping", walkPath, err)
				return nil
			}
			relPath = filepath.ToSlash(relPath)
			resolved, err := ctx.loader.Resolve(resolvedRoot, filepath.FromSlash(relPath))
			if err != nil {
				pp.warnContentPage("custom page path could not be resolved; skipping", relPath, err)
				return nil
			}
			sources = append(sources, contentPageSource{
				filename: entry.Name(),
				relPath:  relPath,
				path:     resolved,
				fromDocs: fromDocs,
			})
			return nil
		})
		if err != nil {
			pp.warnContentPage("custom page directory could not be read; skipping", resolvedRoot, err)
			return nil
		}
		return sources
	}
	entries, err := os.ReadDir(resolvedRoot)
	if err != nil {
		if !os.IsNotExist(err) {
			pp.warnContentPage("custom page directory could not be read; skipping", resolvedRoot, err)
		}
		return nil
	}
	sources := make([]contentPageSource, 0, len(entries))
	for _, entry := range entries {
		if !isContentMarkdownFile(entry) {
			continue
		}
		filename := entry.Name()
		if strings.EqualFold(filename, pppaths.FileAgentsGuide) {
			// Repository instructions are never a guide.
			continue
		}
		resolved, err := ctx.loader.Resolve(resolvedRoot, filename)
		if err != nil {
			pp.warnContentPage("custom page path could not be resolved; skipping", filename, err)
			continue
		}
		sources = append(sources, contentPageSource{
			filename: filename,
			relPath:  filename,
			path:     resolved,
			fromDocs: fromDocs,
		})
	}
	return sources
}

func (pp *PrintingPress) newContentPageDraft(ctx *contentPageContext, convention conventionalContentPage, hasConvention bool, sourcePath string, sourceRelPath string, data []byte, fromDocs bool) *contentPageDraft {
	raw := string(data)
	body, meta, hasMeta, err := parseContentFrontMatter(raw)
	if !hasMeta {
		pp.warnContentPage("custom page has no front matter; using filename defaults", sourcePath, nil)
	}
	if err != nil {
		if !errors.Is(err, content.ErrFrontMatterUnrecognized) {
			pp.warnContentPage("custom page front matter could not be parsed; skipping page", sourcePath, err)
			return nil
		}
		pp.warnContentPage("custom page front matter has no recognized fields; using filename defaults", sourcePath, err)
	}
	if hasMeta {
		ctx.bodyLine[sourcePath] = strings.Count(raw, "\n") - strings.Count(body, "\n")
	}
	sourceDir := contentDir(sourcePath)
	return &contentPageDraft{
		convention:    convention,
		hasConvention: hasConvention,
		sourcePath:    sourcePath,
		sourceRelPath: sourceRelPath,
		sourceDir:     sourceDir,
		body:          body,
		meta:          meta,
		section:       contentSectionPath(sourceRelPath, fromDocs),
		sectionIndex:  isSectionIndexFile(sourceRelPath),
	}
}

func (pp *PrintingPress) resolveContentPages(drafts []*contentPageDraft, docsSite bool) []*ppmodel.ContentPage {
	pages := make([]*ppmodel.ContentPage, 0, len(drafts))
	for _, draft := range drafts {
		if page := pp.resolveContentPage(draft, docsSite); page != nil {
			pages = append(pages, page)
		}
	}
	sort.Slice(pages, func(i, j int) bool {
		left, right := pages[i], pages[j]
		return cmp.Or(cmp.Compare(left.Order, right.Order),
			cmp.Compare(left.Title, right.Title), cmp.Compare(left.SourceRelPath, right.SourceRelPath)) < 0
	})
	// A folder's own index page (a section's _index.md) keeps its address
	// whatever the order of the pages.
	ownIndexes := make(map[string]struct{})
	for _, page := range pages {
		if isDirectoryIndexSlug(page.Slug) {
			ownIndexes[page.Slug] = struct{}{}
		}
	}
	used := slugpkg.NewSlugRegistry()
	for _, page := range pages {
		if page.Slug == "" {
			continue // docs site home
		}
		dir, base := path.Split(page.Slug)
		unique := used.Register(dir, base)
		if unique != base {
			pp.warnContentPage("custom page slug conflicts with an earlier page; adding a suffix", page.SourcePath, nil)
			page.Slug = dir + unique
		}
		if page.DirectoryIndex && !isDirectoryIndexSlug(page.Slug) {
			// The page becomes the index of a folder of its own name, unless
			// that folder already has an index page.
			indexDir, indexBase := path.Split(pppaths.ContentPageDirectoryIndex(page.Slug))
			if _, taken := ownIndexes[indexDir+indexBase]; !taken && used.Register(indexDir, indexBase) == indexBase {
				page.Slug = indexDir + indexBase
			} else {
				pp.warnContentPage("custom page folder already has an index page; writing the page as a file", page.SourcePath, nil)
				page.DirectoryIndex = false
			}
		}
		href := pppaths.ContentPageHTML(page.Slug)
		if page.Audience.ForHumans() {
			page.Href = href
		}
		page.MarkdownHref = contentMarkdownHrefFor(href, page.Audience)
	}
	return pages
}

func (pp *PrintingPress) resolveContentPage(draft *contentPageDraft, docsSite bool) *ppmodel.ContentPage {
	if draft == nil || draft.meta.Draft {
		return nil
	}
	audience, ok := parseContentAudience(draft.meta.Audience)
	if !ok {
		pp.warnContentPage("custom page audience must be all, agents or humans; skipping page", draft.sourcePath, nil)
		return nil
	}
	defaultTitle := contentDraftDefaultTitle(draft)
	defaultSlug := contentDraftDefaultSlug(draft)
	isHome := draft.sectionIndex && draft.section == "" && docsSite
	if draft.sectionIndex {
		if draft.section == "" {
			defaultTitle, defaultSlug = "Home", "home"
		} else {
			defaultSlug = draft.section + "/index"
			defaultTitle = contentTitleFromFilename(draft.section)
		}
	}
	title := strings.TrimSpace(draft.meta.Title)
	if title == "" {
		title = defaultTitle
	}
	label := strings.TrimSpace(draft.meta.Label)
	if label == "" {
		label = title
	}
	rawSlug, slugForm := splitContentSlugForm(draft.meta.Slug)
	if rawSlug == "" {
		rawSlug = defaultSlug
	}
	directoryIndex := !isHome && (slugForm == contentSlugDirectory || slugForm == contentSlugDefault && pp.engineConfig.DirectoryURLs)
	slugPath, ok := sanitizeContentSlugPath(rawSlug)
	if !ok || isReservedContentSlug(slugPath) {
		pp.warnContentPage("custom page slug is reserved or invalid; using filename default", rawSlug, nil)
		slugPath, ok = sanitizeContentSlugPath(defaultSlug)
		if !ok || isReservedContentSlug(slugPath) {
			pp.warnContentPage("custom page default slug is reserved or invalid; dropping page", draft.sourcePath, nil)
			return nil
		}
	}
	page := &ppmodel.ContentPage{
		Title:          title,
		Label:          label,
		Slug:           slugPath,
		DirectoryIndex: directoryIndex,
		Description:    strings.TrimSpace(draft.meta.Description),
		SourcePath:     draft.sourcePath,
		SourceDir:      draft.sourceDir,
		SourceAlias:    append([]string(nil), draft.aliases...),
		Body:           draft.body,
		Order:          contentDraftOrder(draft),
		Hidden:         draft.meta.Hidden,
		Section:        draft.section,
		SectionIndex:   draft.sectionIndex && (isHome || draft.section != ""),
		Tab:            strings.TrimSpace(draft.meta.Tab),
		Icon:           strings.TrimSpace(draft.meta.Icon),
		SourceRelPath:  filepath.ToSlash(draft.sourceRelPath),
		Audience:       audience,
		Action:         contentPageAction(draft.meta.Action),
		Params:         draft.meta.Params,
		Layout:         strings.TrimSpace(draft.meta.Layout),
	}
	if isHome {
		page.Slug = ""
		if audience.ForHumans() {
			page.Href = pppaths.FileIndexHTML
		}
		page.MarkdownHref = contentMarkdownHrefFor(pppaths.FileIndexHTML, audience)
	}
	return page
}

// contentPageAction is a page's front matter action, or nil when it has no
// label or no link.
func contentPageAction(action content.FrontMatterAction) *ppmodel.ContentPageAction {
	label, href := strings.TrimSpace(action.Label), strings.TrimSpace(action.Href)
	if label == "" || href == "" {
		return nil
	}
	return &ppmodel.ContentPageAction{Label: label, Href: href, Icon: strings.TrimSpace(action.Icon)}
}

// contentMarkdownHrefFor is the page.md href of a page agents read, or empty.
func contentMarkdownHrefFor(htmlHref string, audience ppmodel.ContentAudience) string {
	if !audience.ForAgents() {
		return ""
	}
	return contentMarkdownHref(htmlHref)
}

// contentSectionPath is the folder of a docs page relative to the docs
// folder, or empty for a top-level page.
func contentSectionPath(sourceRelPath string, fromDocs bool) string {
	if !fromDocs {
		return ""
	}
	dir := path.Dir(filepath.ToSlash(strings.TrimSpace(sourceRelPath)))
	if dir == "." || dir == "/" {
		return ""
	}
	return strings.Trim(dir, "/")
}

// isSectionIndexFile reports whether a content file is a folder's _index.md.
func isSectionIndexFile(sourceRelPath string) bool {
	return strings.EqualFold(path.Base(filepath.ToSlash(sourceRelPath)), "_index.md")
}

func (pp *PrintingPress) renderContentPage(ctx *contentPageContext, page *ppmodel.ContentPage) {
	if ctx == nil || page == nil {
		return
	}
	extension := &contentRewriteExtension{
		rewriteLink: func(raw string) (string, bool) {
			return pp.rewriteContentPageLink(ctx, page, raw)
		},
		rewriteImage: func(raw string) (string, bool) {
			return pp.rewriteContentPageAsset(ctx, page, raw)
		},
	}
	expander := pp.newShortcodeExpander(ctx, page, extension)
	var state *contentPartialExpansionState
	if strings.Contains(page.Body, "{{<") && strings.Contains(page.Body, "partial") {
		state = &contentPartialExpansionState{stack: make(map[string]bool), audience: page.Audience}
		pp.expandContentPartials(ctx, state, page.SourcePath, page.Body, ctx.bodyLine[page.SourcePath]+1)
		if state.truncated {
			pp.warnContentPage("custom page partial expansion exceeded max size", page.SourcePath, nil)
		}
	}
	parse := func(forAgents bool) []content.Node {
		body := page.Body
		if state != nil {
			body, expander.sources = state.body(forAgents)
		}
		if strings.Contains(body, "{{<") || strings.Contains(body, "```") || strings.Contains(body, "~~~") {
			return content.Parse(body, expander.isShortcode)
		}
		return []content.Node{{Text: body}}
	}
	nodes := parse(page.Audience.ForAgents())
	if page.Audience.ForAgents() {
		ctx.assetAudience = ppmodel.ContentAudienceAgents
		markdown, _ := expander.renderNodes(nodes, true)
		page.Markdown = pp.renderContentPageMarkdown(ctx, page, markdown)
	}
	if page.Audience.ForHumans() {
		if state != nil && state.separate && page.Audience.ForAgents() {
			nodes = parse(false)
		}
		ctx.assetAudience = ppmodel.ContentAudienceHumans
		page.BodyHTML, _ = expander.renderNodes(nodes, false)
	}
	ctx.assetAudience = ppmodel.ContentAudienceAll
}

// A source span relates a run of the expanded page to its file and line.
// Include boundaries can occur in the middle of a line.
type contentSourceSpan struct {
	offset, lineDelta, skipped int
	path                       string
}

type contentPartialPiece struct {
	source, value string
	line          int
	audience      ppmodel.ContentAudience
}

type contentPartialExpansionState struct {
	pieces              []contentPartialPiece
	stack               map[string]bool
	audience            ppmodel.ContentAudience
	expansions, size    int
	truncated, separate bool
}

func (s *contentPartialExpansionState) append(source string, line int, value string) {
	if value == "" || s.truncated {
		return
	}
	remaining := contentPartialExpandLimit - s.size
	if len(value) > remaining {
		value = textlimit.Bytes(value, remaining)
		s.truncated = true
	}
	s.pieces = append(s.pieces, contentPartialPiece{source: source, value: value, line: line, audience: s.audience})
	s.size += len(value)
}

// Filter includes before parsing Markdown so a partial's fences and tags
// cannot affect the other audience. Keep original offsets for diagnostics.
func (s *contentPartialExpansionState) body(forAgents bool) (string, []contentSourceSpan) {
	var builder strings.Builder
	builder.Grow(s.size)
	spans := make([]contentSourceSpan, 0, len(s.pieces))
	newlines, skipped := 0, 0
	for _, piece := range s.pieces {
		if piece.audience != ppmodel.ContentAudienceAll && (piece.audience == ppmodel.ContentAudienceAgents) != forAgents {
			skipped += len(piece.value)
			continue
		}
		spans = append(spans, contentSourceSpan{
			offset: builder.Len(), lineDelta: piece.line - 1 - newlines, skipped: skipped, path: piece.source,
		})
		newlines += strings.Count(piece.value, "\n")
		builder.WriteString(piece.value)
	}
	return builder.String(), spans
}

func (pp *PrintingPress) expandContentPartials(ctx *contentPageContext, state *contentPartialExpansionState, source, body string, line int) {
	if !strings.Contains(body, "partial") {
		state.append(source, line, body)
		return
	}
	nodes := content.Parse(body, func(name string) bool { return name == "partial" })
	for _, node := range nodes {
		if state.truncated {
			return
		}
		sc := node.Shortcode
		if sc == nil {
			state.append(source, line, node.Text)
			line += strings.Count(node.Text, "\n")
			continue
		}
		if sc.Fenced {
			state.append(source, line, sc.Source)
			line += strings.Count(sc.Source, "\n")
			continue
		}
		name := strings.TrimSpace(sc.Params.Positional(0))
		pp.includePartial(ctx, state, name, source, line)
		line += strings.Count(sc.Source, "\n")
	}
}

func (pp *PrintingPress) includePartial(ctx *contentPageContext, state *contentPartialExpansionState, name, source string, line int) {
	fail := func(message string, err error) {
		pp.warnContentPage(message, fmt.Sprintf("%s:%d (%s)", source, line, name), err)
		state.append(source, line, visibleContentPlaceholder("partial "+strconv.Quote(name)+" could not be loaded"))
	}
	switch {
	case name == "" || strings.Contains(name, "\x00"):
		fail("custom page partial path is invalid", nil)
		return
	case state.expansions >= contentPartialMaxExpansions:
		fail("custom page partial expansion exceeded max include count", nil)
		return
	case len(state.stack) >= contentPartialMaxDepth:
		fail("custom page partial expansion exceeded max depth", nil)
		return
	}
	state.expansions++
	data, file, err := pp.readContentPartial(ctx, name)
	if err != nil {
		fail("custom page partial could not be loaded", err)
		return
	}
	if state.stack[file] {
		fail("custom page partial include cycle detected", nil)
		return
	}
	raw := string(data)
	body, meta, _, err := parseContentFrontMatter(raw)
	if err != nil && !errors.Is(err, content.ErrFrontMatterUnrecognized) {
		fail("custom page partial front matter could not be parsed", err)
		return
	}
	if meta.Draft {
		return
	}
	audience, ok := parseContentAudience(meta.Audience)
	if !ok {
		fail("custom page partial audience must be all, agents or humans", nil)
		return
	}
	parent := state.audience
	if audience != ppmodel.ContentAudienceAll && audience != parent {
		if parent != ppmodel.ContentAudienceAll {
			return
		}
		state.separate = true
		state.audience = audience
	}
	state.stack[file] = true
	pp.expandContentPartials(ctx, state, file, body, 1+strings.Count(raw, "\n")-strings.Count(body, "\n"))
	delete(state.stack, file)
	state.audience = parent
}

// Partials are local files. Use a separate root for each _partials directory
// so a relative symlink cannot escape into the rest of the source tree.
func (pp *PrintingPress) readContentPartial(ctx *contentPageContext, name string) ([]byte, string, error) {
	name = strings.TrimPrefix(name, "./")
	if !fs.ValidPath(name) || name == "." || strings.ContainsAny(name, "\\:\x00") || !filepath.IsLocal(name) || isURLString(ctx.root) {
		return nil, "", errContentOutsideRoot
	}
	root, err := os.OpenRoot(ctx.root)
	if err != nil {
		return nil, "", err
	}
	defer root.Close()
	name = filepath.FromSlash(name)
	var data []byte
	var source string
	dirs := []string{"_partials"}
	if !ctx.docsOnly && ctx.docsRoot != "" {
		dirs = append(dirs, filepath.Join("docs", "_partials"))
	}
	for _, dir := range dirs {
		file, err := openContentPartial(root, dir, name)
		if source != "" {
			if err == nil {
				file.Close()
				pp.warnContentPage("custom page partial in docs ignored because root partial takes precedence", filepath.Join(ctx.root, dir, name), nil)
			}
			break
		}
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, "", err
		}
		data, err = readLimited(file, contentPartialReadLimit)
		file.Close()
		if err != nil {
			return nil, "", err
		}
		source = filepath.Join(ctx.root, dir, name)
	}
	if source == "" {
		return nil, "", errContentNotFound
	}
	return data, source, nil
}

func openContentPartial(root *os.Root, dir, name string) (*os.File, error) {
	partials, err := root.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer partials.Close()
	// OpenRoot follows links. The directory itself must be the one named
	// here, not a link to another directory under the project root.
	entry, err := root.Lstat(dir)
	if err != nil {
		return nil, err
	}
	opened, err := partials.Stat(".")
	if err != nil {
		return nil, err
	}
	if !entry.IsDir() || !os.SameFile(entry, opened) {
		return nil, errContentOutsideRoot
	}
	info, err := partials.Stat(name)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, os.ErrNotExist
	}
	if info.Size() > contentPartialReadLimit {
		return nil, errContentSizeLimit
	}
	return partials.Open(name)
}

func (pp *PrintingPress) rewriteContentPageLink(ctx *contentPageContext, page *ppmodel.ContentPage, raw string) (string, bool) {
	if shouldSkipContentHref(raw) {
		return "", false
	}
	target, fragment := splitMarkdownHref(raw)
	if strings.TrimSpace(target) == "" {
		return "", false
	}
	if ext := strings.ToLower(path.Ext(target)); ext != pppaths.ExtMarkdown {
		// A linked video, audio file or download is copied like an image.
		if _, ok := contentAssetReadLimit(ext); ok {
			return pp.rewriteContentPageAsset(ctx, page, raw)
		}
		return "", false
	}
	resolved, err := ctx.loader.Resolve(page.SourceDir, target)
	if err != nil {
		pp.warnContentPage("custom page link could not be resolved", raw, err)
		return "", false
	}
	key := canonicalContentPath(ctx.loader, resolved)
	href, ok := ctx.linkByPath[key]
	if !ok {
		if isGeneratedAgentIndex(target) && ctx.markdownByPath[key] == "" {
			return relativeContentHref(contentOutputPath(page), pppaths.FileAgentsGuide) + fragment, true
		}
		if ctx.markdownByPath[key] != "" {
			pp.warnContentPage("custom page links to an agents-only page; omitting the HTML destination", raw, nil)
			return "#", true
		}
		pp.warnContentPage("custom page link target was not rendered; leaving original link", raw, nil)
		return "", false
	}
	link := relativeContentHref(contentOutputPath(page), href)
	if pp.engineConfig.DirectoryLinks {
		link = pppaths.DirectoryLink(link)
	}
	return link + fragment, true
}

// rewriteContentPageAsset copies a file a page links or embeds (an image, a
// video, an audio file, a download) into the output, and returns its href
// from the page.
func (pp *PrintingPress) rewriteContentPageAsset(ctx *contentPageContext, page *ppmodel.ContentPage, raw string) (string, bool) {
	if shouldSkipContentHref(raw) {
		return "", false
	}
	target, fragment := splitMarkdownHref(raw)
	limit, ok := contentAssetReadLimit(path.Ext(target))
	if !ok {
		return "", false
	}
	resolved, err := ctx.loader.Resolve(page.SourceDir, target)
	if err != nil {
		pp.warnContentPage("custom page image could not be resolved", raw, err)
		return "", false
	}
	for _, asset := range page.Assets {
		if asset.SourcePath == resolved {
			if asset.Audience != ctx.assetAudience {
				asset.Audience = ppmodel.ContentAudienceAll
			}
			return relativeContentHref(contentOutputPath(page), asset.Href) + fragment, true
		}
	}
	var data []byte
	var result pageLoadResult
	if isURLString(resolved) {
		data, result, err = ctx.loader.Read(resolved, limit)
	} else {
		result, err = ctx.loader.statLocal(resolved, limit)
	}
	if err != nil {
		if isContentNotFound(err, result) || errors.Is(err, errContentSizeLimit) {
			ctx.recordUnresolvedContentAsset(contentLoadResultPath(resolved, result))
		}
		if errors.Is(err, errContentSizeLimit) {
			pp.warnContentPage(fmt.Sprintf("custom page file exceeds %d MB; leaving original link", limit/(1024*1024)), raw, err)
		} else {
			pp.warnContentPage("custom page image could not be copied; leaving original link", raw, err)
		}
		return "", false
	}
	name := safeContentAssetName(target)
	sourceKey := result.Path
	href := pppaths.ContentAsset(page.Slug, name)
	for attempt := 0; ; attempt++ {
		conflict := false
		for _, existing := range page.Assets {
			if existing.SourcePath == sourceKey {
				if existing.Audience != ctx.assetAudience {
					existing.Audience = ppmodel.ContentAudienceAll
				}
				return relativeContentHref(contentOutputPath(page), existing.Href) + fragment, true
			}
			if existing.Href == href {
				conflict = true
			}
		}
		if !conflict {
			break
		}
		href = pppaths.ContentAsset(page.Slug, disambiguateContentAssetName(name, attempt+2))
	}
	page.Assets = append(page.Assets, &ppmodel.ContentPageAsset{Href: href, SourcePath: sourceKey, Data: data, Audience: ctx.assetAudience})
	return relativeContentHref(contentOutputPath(page), href) + fragment, true
}

func (ctx *contentPageContext) recordUnresolvedContentAsset(rawPath string) {
	if ctx == nil || strings.TrimSpace(rawPath) == "" || isURLString(rawPath) {
		return
	}
	clean := filepath.Clean(rawPath)
	if ctx.loader != nil && !ctx.loader.allowsLocalPath(clean) {
		return
	}
	if ctx.unresolvedAssetByPath == nil {
		ctx.unresolvedAssetByPath = make(map[string]struct{})
	}
	ctx.unresolvedAssetByPath[clean] = struct{}{}
}

func (ctx *contentPageContext) unresolvedContentAssets() []string {
	if ctx == nil || len(ctx.unresolvedAssetByPath) == 0 {
		return nil
	}
	paths := make([]string, 0, len(ctx.unresolvedAssetByPath))
	for path := range ctx.unresolvedAssetByPath {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	return paths
}

func parseContentFrontMatter(raw string) (body string, meta contentPageFrontMatter, hasMeta bool, err error) {
	return content.ParseFrontMatter(raw)
}

func contentDraftOrder(draft *contentPageDraft) int {
	if draft != nil && draft.meta.Order != nil {
		return *draft.meta.Order
	}
	if draft == nil {
		return 0
	}
	return contentDraftPresetOrder(draft)
}

func contentDraftPresetOrder(draft *contentPageDraft) int {
	if draft == nil {
		return 0
	}
	if !draft.hasConvention {
		return contentPageDefaultOrder
	}
	return draft.convention.order
}

func contentDraftDefaultTitle(draft *contentPageDraft) string {
	if draft == nil {
		return ""
	}
	if draft.hasConvention && strings.TrimSpace(draft.convention.title) != "" {
		return draft.convention.title
	}
	return contentTitleFromFilename(draft.sourcePath)
}

func contentDraftDefaultSlug(draft *contentPageDraft) string {
	if draft == nil {
		return ""
	}
	if draft.hasConvention && strings.TrimSpace(draft.convention.slug) != "" {
		return draft.convention.slug
	}
	if strings.TrimSpace(draft.sourceRelPath) != "" {
		return contentSlugFromContentPath(draft.sourceRelPath)
	}
	return contentSlugFromFilename(draft.sourcePath)
}

func conventionalContentPageForSource(source contentPageSource) (conventionalContentPage, bool) {
	relPath := strings.TrimSpace(filepath.ToSlash(source.relPath))
	if relPath != "" && relPath != strings.TrimSpace(source.filename) {
		return conventionalContentPage{}, false
	}
	key := contentPageSourceKey(source.filename)
	for _, convention := range conventionalContentPages {
		if contentPageSourceKey(convention.filename) == key {
			return convention, true
		}
	}
	return conventionalContentPage{}, false
}

func contentPageSourceKey(filename string) string {
	return strings.ToLower(strings.TrimSpace(filename))
}

func isContentMarkdownFile(entry os.DirEntry) bool {
	if entry == nil || entry.IsDir() {
		return false
	}
	name := strings.TrimSpace(entry.Name())
	if name == "" || strings.HasPrefix(name, ".") {
		return false
	}
	return strings.EqualFold(filepath.Ext(name), pppaths.ExtMarkdown)
}

func isContentPageSkipDir(name string) bool {
	name = strings.TrimSpace(name)
	return name == "" || strings.HasPrefix(name, ".") || name == "_partials"
}

func contentTitleFromFilename(rawPath string) string {
	stem := contentFilenameStem(rawPath)
	if stem == "" {
		return "Page"
	}
	normalized := strings.NewReplacer("-", " ", "_", " ", ".", " ").Replace(stem)
	words := strings.Fields(normalized)
	if len(words) == 0 {
		return "Page"
	}
	for i, word := range words {
		words[i] = contentTitleWord(word)
	}
	return strings.Join(words, " ")
}

func contentSlugFromContentPath(rawPath string) string {
	stemPath := strings.TrimSuffix(filepath.ToSlash(strings.TrimSpace(rawPath)), path.Ext(filepath.ToSlash(strings.TrimSpace(rawPath))))
	parts := strings.Split(stemPath, "/")
	slugs := make([]string, 0, len(parts))
	for _, part := range parts {
		slug := sanitizeContentSegment(part)
		if slug == "" {
			continue
		}
		slugs = append(slugs, slug)
	}
	if len(slugs) == 0 {
		return "page"
	}
	return strings.Join(slugs, "/")
}

func contentSlugFromFilename(rawPath string) string {
	stem := contentFilenameStem(rawPath)
	slug := sanitizeContentSegment(stem)
	if slug == "" {
		return "page"
	}
	return slug
}

func contentFilenameStem(rawPath string) string {
	base := rawPath
	if isURLString(rawPath) {
		parsed, err := url.Parse(rawPath)
		if err == nil {
			base = path.Base(parsed.Path)
		}
	} else {
		base = filepath.Base(rawPath)
	}
	ext := filepath.Ext(base)
	if isURLString(rawPath) {
		ext = path.Ext(base)
	}
	return strings.TrimSuffix(base, ext)
}

func contentTitleWord(word string) string {
	lower := strings.ToLower(strings.TrimSpace(word))
	switch lower {
	case "":
		return ""
	case "api":
		return "API"
	case "apis":
		return "APIs"
	case "faq":
		return "FAQ"
	case "sdk":
		return "SDK"
	case "sdks":
		return "SDKs"
	case "http":
		return "HTTP"
	case "https":
		return "HTTPS"
	case "id":
		return "ID"
	case "json":
		return "JSON"
	case "oas":
		return "OAS"
	case "yaml":
		return "YAML"
	}
	runes := []rune(lower)
	runes[0] = unicode.ToUpper(runes[0])
	return string(runes)
}

func sanitizeContentSegment(value string) string {
	if strings.IndexFunc(value, func(r rune) bool { return r > unicode.MaxASCII }) < 0 {
		return slugpkg.Sanitize(value)
	}
	// Normalize composed and decomposed filenames to the same public URL.
	var out strings.Builder
	var prev rune
	for _, r := range norm.NFC.String(value) {
		switch {
		case unicode.IsLetter(r), unicode.IsDigit(r), unicode.IsMark(r):
			if unicode.IsUpper(r) && (unicode.IsLower(prev) || unicode.IsDigit(prev)) {
				out.WriteByte('-')
			}
			out.WriteRune(unicode.ToLower(r))
		case r == '-' || r == '_' || r == '.' || unicode.IsSpace(r):
			if prev != '-' && out.Len() > 0 {
				out.WriteByte('-')
			}
			r = '-'
		default:
			continue
		}
		prev = r
	}
	return slugpkg.Bound(out.String())
}

func sanitizeContentSlugPath(raw string) (string, bool) {
	raw = strings.TrimSpace(strings.ReplaceAll(raw, "\\", "/"))
	raw = strings.Trim(raw, "/")
	if raw == "" || raw == "." {
		return "", false
	}
	segments := strings.Split(raw, "/")
	sanitized := make([]string, 0, len(segments))
	for _, segment := range segments {
		if segment == "" || segment == "." || segment == ".." {
			return "", false
		}
		clean := sanitizeContentSegment(segment)
		if clean == "" || clean == "." || clean == ".." {
			return "", false
		}
		sanitized = append(sanitized, clean)
	}
	return path.Join(sanitized...), true
}

// contentSlugForm is how a page's front matter slug asks to be written.
type contentSlugForm int

const (
	// contentSlugDefault leaves the choice to the site.
	contentSlugDefault contentSlugForm = iota
	// contentSlugDirectory is a slug that ends in a slash: the page is the
	// index of a folder of that name.
	contentSlugDirectory
	// contentSlugFile is a slug that ends in .html: the page is a file of
	// that name.
	contentSlugFile
)

// splitContentSlugForm takes the form off a front matter slug: "guides/setup/"
// is the slug guides/setup as a folder index, and "guides/setup.html" is the
// same slug as a file.
func splitContentSlugForm(raw string) (string, contentSlugForm) {
	raw = strings.TrimSpace(strings.ReplaceAll(raw, "\\", "/"))
	switch {
	case strings.HasSuffix(raw, "/"):
		return strings.TrimRight(raw, "/"), contentSlugDirectory
	case len(raw) > len(pppaths.ExtHTML) && strings.EqualFold(raw[len(raw)-len(pppaths.ExtHTML):], pppaths.ExtHTML):
		return raw[:len(raw)-len(pppaths.ExtHTML)], contentSlugFile
	}
	return raw, contentSlugDefault
}

// isDirectoryIndexSlug reports whether a slug already names a folder's index.
func isDirectoryIndexSlug(slugPath string) bool {
	return pppaths.IsDirectoryIndex(pppaths.ContentPageHTML(slugPath))
}

// isReadmeFile reports whether a path is a README.md, in any letter case.
func isReadmeFile(sourcePath string) bool {
	return strings.EqualFold(filepath.Base(sourcePath), "readme.md")
}

func isReservedContentSlug(slugPath string) bool {
	slugPath = strings.ToLower(slugPath)
	if _, ok := reservedContentExactRoutes[slugPath]; ok {
		return true
	}
	first := slugPath
	if before, _, ok := strings.Cut(slugPath, "/"); ok {
		first = before
	}
	_, ok := reservedContentRoutes[first]
	return ok
}

func contentDir(rawPath string) string {
	if isURLString(rawPath) {
		parsed, err := url.Parse(rawPath)
		if err != nil {
			return rawPath
		}
		parsed.Path = path.Dir(parsed.Path)
		return strings.TrimRight(parsed.String(), "/")
	}
	return filepath.Dir(rawPath)
}

func canonicalContentPath(loader *contentLoader, rawPath string) string {
	if isURLString(rawPath) {
		parsed, err := url.Parse(rawPath)
		if err != nil {
			return rawPath
		}
		parsed.Fragment = ""
		parsed.RawQuery = ""
		parsed.Path = path.Clean(parsed.Path)
		return parsed.String()
	}
	if loader != nil {
		if resolved, err := loader.resolveLocalPath(rawPath); err == nil {
			return resolved
		}
	}
	abs, err := filepath.Abs(rawPath)
	if err != nil {
		return filepath.Clean(rawPath)
	}
	return filepath.Clean(abs)
}

func shouldSkipContentHref(raw string) bool {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || strings.HasPrefix(trimmed, "#") || strings.HasPrefix(trimmed, "/") {
		return true
	}
	if strings.HasPrefix(strings.ToLower(trimmed), "mailto:") || strings.HasPrefix(strings.ToLower(trimmed), "data:") {
		return true
	}
	parsed, err := url.Parse(trimmed)
	return err == nil && parsed.Scheme != ""
}

func safeContentAssetName(raw string) string {
	base := path.Base(strings.TrimSpace(raw))
	if before, _, ok := strings.Cut(base, "?"); ok {
		base = before
	}
	if before, _, ok := strings.Cut(base, "#"); ok {
		base = before
	}
	ext := path.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	stem = strings.Map(func(r rune) rune {
		switch {
		case unicode.IsLetter(r), unicode.IsDigit(r):
			return unicode.ToLower(r)
		case r == '-', r == '_':
			return r
		default:
			return '-'
		}
	}, stem)
	stem = strings.Trim(stem, "-_")
	if stem == "" {
		stem = "asset"
	}
	return slugpkg.Bound(stem) + strings.ToLower(ext)
}

func disambiguateContentAssetName(name string, index int) string {
	if index < 2 {
		return name
	}
	ext := path.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	if stem == "" {
		stem = "asset"
	}
	return stem + "-" + strconv.Itoa(index) + ext
}

func visibleContentPlaceholder(message string) string {
	return "\n\n> " + message + "\n\n"
}

// contentOutputPath gives link resolution a source path even on Markdown-only pages.
func contentOutputPath(page *ppmodel.ContentPage) string {
	if page.Href != "" {
		return page.Href
	}
	return page.MarkdownHref
}

func escapeContentPath(href string) string {
	if shouldSkipContentHref(href) {
		return href
	}
	return (&url.URL{Path: href}).EscapedPath()
}

func relativeContentHref(fromPageHref, targetHref string) string {
	depth := contentPageDepth(fromPageHref)
	if depth <= 0 {
		return escapeContentPath(targetHref)
	}
	return escapeContentPath(path.Clean(strings.Repeat("../", depth) + targetHref))
}

func isContentNotFound(err error, result pageLoadResult) bool {
	return result.NotFound || errors.Is(err, errContentNotFound)
}

func contentLoadResultPath(fallback string, result pageLoadResult) string {
	if strings.TrimSpace(result.Path) != "" {
		return result.Path
	}
	return fallback
}

func (pp *PrintingPress) warnContentPage(message, context string, err error) {
	if pp == nil || pp.engineConfig == nil || pp.engineConfig.Logger == nil {
		return
	}
	args := []any{"context", context}
	if err != nil {
		args = append(args, "error", err)
	}
	pp.engineConfig.Logger.Warn("printingpress: "+message, args...)
}

func contentPagesForNav(pages []*ppmodel.ContentPage) []*ppmodel.ContentPage {
	if len(pages) == 0 {
		return nil
	}
	result := make([]*ppmodel.ContentPage, 0, len(pages))
	for _, page := range pages {
		if page == nil || page.Hidden || !page.Audience.ForHumans() {
			continue
		}
		result = append(result, &ppmodel.ContentPage{
			Title:       page.Title,
			Label:       page.Label,
			Slug:        page.Slug,
			Href:        page.Href,
			Description: page.Description,
			Order:       page.Order,
		})
	}
	return result
}

func hasContentPagesForNav(pages []*ppmodel.ContentPage) bool {
	for _, page := range pages {
		if page != nil && !page.Hidden && page.Audience.ForHumans() {
			return true
		}
	}
	return false
}

func contentPageDepth(href string) int {
	dir := path.Dir(href)
	if dir == "." || dir == "/" {
		return 0
	}
	return strings.Count(strings.Trim(dir, "/"), "/") + 1
}
