// Copyright 2024-2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io
// SPDX-License-Identifier: Apache-2.0

package printingpress

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io/fs"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	texttemplate "text/template"
	"time"

	"github.com/pb33f/doctor/printingpress/internal/pppaths"
	ppmodel "github.com/pb33f/doctor/printingpress/model"
	"github.com/pb33f/doctor/printingpress/render"
	"github.com/pb33f/doctor/printingpress/theme"
	"golang.org/x/sync/errgroup"
)

//go:embed static/*
//go:embed static/fonts/*
//go:embed static/icons/*
var staticFS embed.FS

type htmlWriteJob struct {
	path       string
	pageTitle  string
	activeSlug string
	params     pageParams
	content    render.Body
	prepare    func() render.Body
}

type htmlHydrationJob struct {
	dataBase string
	context  string
	payload  *htmlHydrationPayload
}

type writeProgressFunc func(task string, completed, total int)

type htmlProgressTracker struct {
	progress  writeProgressFunc
	total     int
	completed int64
	mu        sync.Mutex
}

func newHTMLProgressTracker(site *ppmodel.Site, progress writeProgressFunc) *htmlProgressTracker {
	total := estimateHTMLProgressWork(site)
	if total < 1 {
		total = 1
	}
	return &htmlProgressTracker{
		progress: progress,
		total:    total,
	}
}

func (t *htmlProgressTracker) report(task string) {
	if t == nil || t.progress == nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.progress(task, int(t.completed), t.total)
}

func (t *htmlProgressTracker) advance(task string) {
	if t == nil || t.progress == nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.completed++
	completed := int(t.completed)
	if completed > t.total {
		completed = t.total
	}
	t.progress(task, completed, t.total)
}

func estimateHTMLProgressWork(site *ppmodel.Site) int {
	if site == nil {
		return 1
	}
	total := 2 + estimateHTMLPageJobs(site) // cleanup + shared hydration
	if site.SharedAssetBaseURL == "" {
		total++
	}
	if len(site.IncludedSpecs) > 0 {
		total++
	}
	if site.DeveloperMode && site.Diagnostics != nil && len(site.OrphanResults) > 0 {
		total++
	}
	total += estimateHTMLPageJobs(site) // final page writes
	return total
}

func estimateHTMLPageJobs(site *ppmodel.Site) int {
	if site == nil {
		return 0
	}
	total := 0
	if site.Root != nil {
		total++
	}
	total += len(site.ContentPages)
	if len(site.ContentPages) > 0 {
		total++
	}
	total += len(site.Operations)
	for typeSlug, pages := range site.Models {
		if typeSlug == typeSlugPathItems {
			continue
		}
		total += len(pages)
	}
	total++ // models index
	total += len(site.NavModelGroups)
	if site.DeveloperMode && site.Diagnostics != nil {
		total++
	}
	total += countRenderableTagPages(site.NavTags)
	total += len(site.Webhooks)
	return total
}

func countRenderableTagPages(tags []*ppmodel.NavTag) int {
	total := 0
	for _, tag := range tags {
		if tag == nil {
			continue
		}
		if render.TagHasPage(tag) {
			total++
		}
		total += countRenderableTagPages(tag.Children)
	}
	return total
}

func appendHydratedHTMLJob(
	outputDir string,
	staticPaths []string,
	jobs []htmlWriteJob,
	assetMode string,
	params pageParams,
	hydration htmlHydrationJob,
	job htmlWriteJob,
) ([]string, []htmlWriteJob, error) {
	if hydration.dataBase != "" {
		params.PageDataBase = hydration.dataBase
		assetPaths, err := writeHydrationAsset(outputDir, params.PageDataBase, pageHydrationGlobal, assetMode, hydration.payload)
		if err != nil {
			return nil, nil, fmt.Errorf("writing %s hydration assets: %w", hydration.context, err)
		}
		staticPaths = append(staticPaths, assetPaths...)
	}
	job.params = params
	jobs = append(jobs, job)
	return staticPaths, jobs, nil
}

// WriteHTMLSite writes the full static HTML site to disk.
//
// The site output directory and base URL are taken from the arguments when set,
// and otherwise fall back to values already stored on the Site.
//
// A nil site returns ErrNilSite.
func WriteHTMLSite(site *ppmodel.Site, outputDir, baseURL string) error {
	if site == nil {
		return ErrNilSite
	}
	_, err := writeHTMLSiteDetailed(site, outputDir, baseURL, nil)
	return err
}

func writeHTMLSiteDetailed(site *ppmodel.Site, outputDir, baseURL string, progress writeProgressFunc) ([]string, error) {
	return writeSiteHTML(site, outputDir, baseURL, progress, nil, false, printingPressParallelism())
}

// A directory build owns one set of theme files at the catalog root. A
// standalone artifact owns its theme even if the host serves the runtime.
func writeSiteHTML(site *ppmodel.Site, outputDir, baseURL string, progress writeProgressFunc, catalogTheme *theme.Stack, markdown bool, workers int) ([]string, error) {
	if site == nil {
		return nil, ErrNilSite
	}
	sourceCache := newYAMLSliceHydrationCache()
	defer sourceCache.Close()

	progressTracker := newHTMLProgressTracker(site, progress)
	progressTracker.report("preparing html output")

	resolvedOutputDir, err := resolveWriterOutputDir(site, outputDir)
	if err != nil {
		return nil, err
	}
	resolvedBaseURL, err := resolveWriterBaseURL(site, baseURL)
	if err != nil {
		return nil, err
	}

	if err := os.MkdirAll(resolvedOutputDir, 0o755); err != nil {
		return nil, fmt.Errorf("creating output directory: %w", err)
	}
	if err := os.RemoveAll(filepath.Join(resolvedOutputDir, pppaths.DirSpec)); err != nil {
		return nil, fmt.Errorf("cleaning included specification: %w", err)
	}
	if err := cleanGeneratedHydrationAssets(resolvedOutputDir, site.SharedAssetBaseURL != ""); err != nil {
		return nil, fmt.Errorf("cleaning generated hydration assets: %w", err)
	}
	progressTracker.advance("cleaning old html artifacts")

	themeStack := catalogTheme
	if themeStack == nil {
		themeStack, err = render.LoadTheme(site.Theme, site.SiteLayouts)
		if err != nil {
			return nil, err
		}
	}

	// only materialize the embedded static asset tree when the host has not
	// taken responsibility for serving it. when SharedAssetBaseURL is set the
	// renderer emits absolute references at that prefix and never writes the
	// shared bundle into the artifact.
	var staticPaths []string
	if len(site.IncludedSpecs) > 0 {
		for _, includedSpec := range site.IncludedSpecs {
			if includedSpec == nil || len(includedSpec.Data) == 0 {
				continue
			}
			includedPath := pppaths.IncludedSpec(includedSpec.Path)
			absolutePath := filepath.Join(resolvedOutputDir, filepath.FromSlash(includedPath))
			if err := os.MkdirAll(filepath.Dir(absolutePath), 0o755); err != nil {
				return nil, fmt.Errorf("creating included specification directory: %w", err)
			}
			if err := os.WriteFile(absolutePath, includedSpec.Data, 0o644); err != nil {
				return nil, fmt.Errorf("writing included specification: %w", err)
			}
			staticPaths = append(staticPaths, absolutePath)
		}
		progressTracker.advance("including source specification")
	}
	if site.SharedAssetBaseURL == "" {
		for _, dir := range pppaths.StaticDirs() {
			if err := os.MkdirAll(filepath.Join(resolvedOutputDir, dir), 0o755); err != nil {
				return nil, fmt.Errorf("creating directory %s: %w", dir, err)
			}
		}
		copied, copyErr := copyEmbeddedStatic(resolvedOutputDir)
		if copyErr != nil {
			return nil, fmt.Errorf("copying static assets: %w", copyErr)
		}
		staticPaths = append(staticPaths, copied...)
		progressTracker.advance("copying static assets")
	}
	if catalogTheme == nil {
		themeAssets, copyErr := writeThemeAssets(resolvedOutputDir, themeStack)
		if copyErr != nil {
			return nil, fmt.Errorf("copying theme assets: %w", copyErr)
		}
		staticPaths = append(staticPaths, themeAssets...)
		iconFiles, copyErr := writeIconSheet(resolvedOutputDir, themeStack, "")
		if copyErr != nil {
			return nil, fmt.Errorf("writing the icon sheet: %w", copyErr)
		}
		staticPaths = append(staticPaths, iconFiles...)
		styleFiles, copyErr := writeSiteStyles(resolvedOutputDir, "")
		if copyErr != nil {
			return nil, copyErr
		}
		staticPaths = append(staticPaths, styleFiles...)
	}
	assetMode := resolveHTMLAssetMode(site)
	sharedPayload := buildSharedHydrationPayload(site)
	sharedDataHash, err := hashHydrationPayload(sharedPayload)
	if err != nil {
		return nil, fmt.Errorf("hashing shared hydration assets: %w", err)
	}
	sharedAssetPaths, err := writeHydrationAsset(resolvedOutputDir, htmlNavCacheBase, sharedHydrationGlobal, assetMode, sharedPayload)
	if err != nil {
		return nil, fmt.Errorf("writing shared hydration assets: %w", err)
	}
	staticPaths = append(staticPaths, sharedAssetPaths...)
	progressTracker.advance("preparing shared navigation data")

	title := ""
	if site.Root != nil {
		title = site.Root.Title
	}

	params := &pageParams{
		SiteTitle:          title,
		AssetBaseURL:       resolvedBaseURL,
		SpecFormat:         site.SpecFormat,
		AssetMode:          assetMode,
		SharedDataBase:     htmlNavCacheBase,
		SharedDataHash:     sharedDataHash,
		Lite:               site.Lite,
		NoMermaid:          site.NoMermaid,
		HeaderContext:      site.HeaderContext,
		Embedded:           site.Embedded,
		DeveloperMode:      site.DeveloperMode,
		DocumentID:         site.HostedDocumentID,
		DocsExpiresAt:      site.DocsExpiresAt,
		ArchiveExportURL:   site.ArchiveExportURL,
		Footer:             site.Footer,
		SharedAssetBaseURL: site.SharedAssetBaseURL,
		CatalogAssets:      catalogTheme != nil,
		HasContentPages:    hasContentPagesForNav(site.ContentPages),
		Theme:              themeStack,
		DocsSite:           site.DocsSite,
		OutputDir:          resolvedOutputDir,
		Nav: render.NavMarkupParams{
			Tags:        site.NavTags,
			ModelGroups: site.NavModelGroups,
			Webhooks:    site.NavWebhooks,
			Pages:       contentPagesForNav(site.ContentPages),
			Now:         time.Now(),
		},
	}

	var jobs []htmlWriteJob

	// Write root page
	if site.Root != nil {
		p := *params
		p.BaseURL = resolvedBaseURL
		p.IsEntryOverview = true
		p.ExtraCSS = []string{pppaths.StaticAsset(pppaths.FilePrintingPressIndexCSS)}
		hydration := htmlHydrationJob{}
		if site.DeveloperMode {
			hydration = htmlHydrationJob{
				dataBase: pppaths.RootPageDataBase(),
				context:  "root",
				payload:  buildRootHydrationPayload(site.Root, sourceCache),
			}
		}
		rootContent := render.RootBody(site.Root, templateDocBaseURL(p.AssetMode, p.BaseURL))
		staticPaths, jobs, err = appendHydratedHTMLJob(resolvedOutputDir, staticPaths, jobs, assetMode, p, hydration, htmlWriteJob{
			path:      filepath.Join(resolvedOutputDir, pppaths.FileIndexHTML),
			pageTitle: title,
			content:   rootContent,
		})
		if err != nil {
			return nil, err
		}
		progressTracker.advance("preparing overview page")
	}

	// Write convention-discovered content pages.
	var guidePaths []string
	for _, page := range site.ContentPages {
		if page == nil || !page.Audience.ForHumans() {
			continue
		}
		assetPaths, err := writeContentPageAssets(resolvedOutputDir, page, aggregateOutputSelection{html: true, llm: markdown})
		if err != nil {
			return nil, err
		}
		staticPaths = append(staticPaths, assetPaths...)
		guidePaths = append(guidePaths, page.Href)
		for _, asset := range page.Assets {
			if asset != nil && asset.Audience.ForHumans() {
				guidePaths = append(guidePaths, asset.Href)
			}
		}
		p := *params
		p.BaseURL = resolveBase(resolvedBaseURL, contentPageDepth(page.Href))
		p.ExtraCSS = []string{pppaths.StaticAsset(pppaths.FilePrintingPressIndexCSS)}
		p.Description = page.Description
		// Guide Markdown already contains page-relative image and link URLs.
		// A document base would resolve those paths a second time.
		p.pageRelative = true
		p.AssetBaseURL = p.BaseURL
		if page.Audience.ForAgents() && page.MarkdownHref != "" {
			// A standalone PrintHTML may follow a separate PrintLLM. Link only
			// companions selected in this directory build, or present and
			// current: a file an earlier build left behind is not this guide.
			if markdown || (catalogTheme == nil && guideMarkdownIsCurrent(resolvedOutputDir, page)) {
				p.MarkdownHref = path.Base(page.MarkdownHref)
			}
		}
		content := render.ContentPageBody(page, p.BaseURL)
		jobs = append(jobs, htmlWriteJob{
			path:       filepath.Join(resolvedOutputDir, filepath.FromSlash(page.Href)),
			pageTitle:  fmt.Sprintf("%s - %s", page.Title, title),
			activeSlug: "content/" + page.Slug,
			params:     p,
			content:    content,
		})
		progressTracker.advance("preparing content pages")
	}

	// Write generated guides index page.
	if hasContentPagesForNav(site.ContentPages) {
		guidePaths = append(guidePaths, pppaths.GuidesIndexHTML())
		p := *params
		p.BaseURL = resolvedBaseURL
		p.ExtraCSS = []string{pppaths.StaticAsset(pppaths.FilePrintingPressIndexCSS)}
		content := render.ContentIndexBody(contentPagesForNav(site.ContentPages), render.GuidesIndexBreadcrumb(), templateDocBaseURL(p.AssetMode, p.BaseURL))
		jobs = append(jobs, htmlWriteJob{
			path:       filepath.Join(resolvedOutputDir, filepath.FromSlash(pppaths.GuidesIndexHTML())),
			pageTitle:  "Guides - " + title,
			activeSlug: "guides",
			params:     p,
			content:    content,
		})
		progressTracker.advance("preparing guides index")
	}

	contentRefs := contentRefIndex(site)
	// Pages can outlive a print in a server. Build the rendered fields only
	// while a worker owns the page, leaving the shared site reusable.
	operationJob := func(source *ppmodel.OperationPage, base string, tryIt bool) func() render.Body {
		return func() render.Body {
			op := *source
			highlightCodeSamplesForHTML(&op)
			c := &contentRenderer{noMermaid: site.NoMermaid, base: base, refs: contentRefs}
			op.Content = c.operationContent(&op)
			if tryIt && !op.SpecKind.IsAsyncAPI() && op.AsyncAPI == nil {
				op.Content.TryItJSON = tryItJSON(&op, site.Root, contentRefs)
			}
			return render.OperationBody(&op, base)
		}
	}

	// Write operation pages (1 level deep: operations/)
	for _, op := range site.Operations {
		p := *params
		p.BaseURL = resolveBase(resolvedBaseURL, 1)
		p.ExtraCSS = []string{pppaths.StaticAsset(pppaths.FilePrintingPressOperationCSS)}
		opBase := templateDocBaseURL(p.AssetMode, p.BaseURL)
		pageTitle := fmt.Sprintf("%s %s - %s", op.Method, op.Path, title)
		path := filepath.Join(resolvedOutputDir, filepath.FromSlash(pppaths.OperationHTML(op.Slug)))
		staticPaths, jobs, err = appendHydratedHTMLJob(resolvedOutputDir, staticPaths, jobs, assetMode, p, htmlHydrationJob{
			dataBase: pppaths.OperationPageDataBase(op.Slug),
			context:  fmt.Sprintf("operation %s", op.Slug),
			payload:  buildOperationHydrationPayload(op, sourceCache),
		}, htmlWriteJob{
			path:       path,
			pageTitle:  pageTitle,
			activeSlug: op.Slug,
			content:    render.Body{Template: render.TemplateOperation},
			prepare:    operationJob(op, opBase, site.TryIt),
		})
		if err != nil {
			return nil, err
		}
		progressTracker.advance("preparing operation pages")
	}

	// Write model pages (2 levels deep: models/{type}/)
	// Skip path-items — after bundling they duplicate operation pages with no added value.
	// They remain in site.Models for JSON/manifest/agent-writer output.
	for typeSlug, pages := range site.Models {
		if typeSlug == typeSlugPathItems {
			continue
		}
		for _, page := range pages {
			p := *params
			p.BaseURL = resolveBase(resolvedBaseURL, 2)
			p.ExtraCSS = []string{pppaths.StaticAsset(pppaths.FilePrintingPressModelCSS)}
			modelDataBase := pppaths.ModelPageDataBase(typeSlug, page.Slug)
			if diagramPayload := buildModelDiagramVisualizationPayload(page); diagramPayload != nil {
				p.VizDiagramDataBase = pppaths.ModelDiagramVizBase(typeSlug, page.Slug)
				diagramAssetPaths, err := writeHydrationAsset(
					resolvedOutputDir, p.VizDiagramDataBase, diagramHydrationGlobal, assetMode, diagramPayload,
				)
				if err != nil {
					return nil, fmt.Errorf("writing model diagram assets for %s/%s: %w", typeSlug, page.Slug, err)
				}
				staticPaths = append(staticPaths, diagramAssetPaths...)
			}
			if graphPayload := buildModelGraphVisualizationPayload(page); graphPayload != nil {
				p.VizGraphDataBase = pppaths.ModelGraphVizBase(typeSlug, page.Slug)
				graphAssetPaths, err := writeHydrationAsset(
					resolvedOutputDir, p.VizGraphDataBase, graphHydrationGlobal, assetMode, graphPayload,
				)
				if err != nil {
					return nil, fmt.Errorf("writing model graph assets for %s/%s: %w", typeSlug, page.Slug, err)
				}
				staticPaths = append(staticPaths, graphAssetPaths...)
			}
			linkBase := templateDocBaseURL(p.AssetMode, p.BaseURL)
			pageTitle := fmt.Sprintf("%s - %s", page.Name, title)
			path := filepath.Join(resolvedOutputDir, filepath.FromSlash(pppaths.ModelHTML(typeSlug, page.Slug)))
			activeModelSlug := page.TypeSlug + "/" + page.Slug
			staticPaths, jobs, err = appendHydratedHTMLJob(resolvedOutputDir, staticPaths, jobs, assetMode, p, htmlHydrationJob{
				dataBase: modelDataBase,
				context:  fmt.Sprintf("model %s/%s", typeSlug, page.Slug),
				payload:  buildModelHydrationPayload(page, sourceCache),
			}, htmlWriteJob{
				path:       path,
				pageTitle:  pageTitle,
				activeSlug: activeModelSlug,
				content:    render.Body{Template: render.TemplateModel},
				prepare: func() render.Body {
					c := &contentRenderer{noMermaid: site.NoMermaid, base: linkBase, refs: contentRefs}
					return c.modelBody(*page)
				},
			})
			if err != nil {
				return nil, err
			}
			progressTracker.advance("preparing model pages")
		}
	}

	// Write models index page (1 level deep: models/)
	{
		p := *params
		p.BaseURL = resolveBase(resolvedBaseURL, 1)
		p.ExtraCSS = []string{pppaths.StaticAsset(pppaths.FilePrintingPressIndexCSS)}
		indexContent := render.ModelsIndexBody(site.NavModelGroups, render.ModelsIndexBreadcrumb(), templateDocBaseURL(p.AssetMode, p.BaseURL))
		jobs = append(jobs, htmlWriteJob{
			path:       filepath.Join(resolvedOutputDir, filepath.FromSlash(pppaths.ModelsIndexHTML())),
			pageTitle:  "Models - " + title,
			activeSlug: "index:models",
			params:     p,
			content:    indexContent,
		})
		progressTracker.advance("preparing models index")
	}

	// Write model type index pages (2 levels deep: models/{typeSlug}/)
	for _, group := range site.NavModelGroups {
		p := *params
		p.BaseURL = resolveBase(resolvedBaseURL, 2)
		p.ExtraCSS = []string{pppaths.StaticAsset(pppaths.FilePrintingPressIndexCSS)}
		bc := render.ModelTypeIndexBreadcrumb(group.Name)
		content := render.ModelTypeIndexBody(group, bc, templateDocBaseURL(p.AssetMode, p.BaseURL))
		pageTitle := fmt.Sprintf("%s - %s", group.Name, title)
		path := filepath.Join(resolvedOutputDir, filepath.FromSlash(pppaths.ModelTypeIndexHTML(group.TypeSlug)))
		jobs = append(jobs, htmlWriteJob{
			path:       path,
			pageTitle:  pageTitle,
			activeSlug: "index:models/" + group.TypeSlug,
			params:     p,
			content:    content,
		})
		progressTracker.advance("preparing model type indexes")
	}

	// Write developer diagnostics page.
	if site.DeveloperMode && site.Diagnostics != nil {
		p := *params
		p.BaseURL = resolvedBaseURL
		p.ExtraCSS = []string{pppaths.StaticAsset(pppaths.FilePrintingPressIndexCSS)}
		staticPaths, jobs, err = appendHydratedHTMLJob(resolvedOutputDir, staticPaths, jobs, assetMode, p, htmlHydrationJob{
			dataBase: pppaths.DiagnosticsPageDataBase(),
			context:  "diagnostics",
			payload:  buildDiagnosticsHydrationPayload(site.Diagnostics, sourceCache),
		}, htmlWriteJob{
			path:       filepath.Join(resolvedOutputDir, filepath.FromSlash(pppaths.DiagnosticsHTMLPath())),
			pageTitle:  "Diagnostics - " + title,
			activeSlug: pppaths.DiagnosticsSlug,
			content:    render.DiagnosticsBody(site.Diagnostics),
		})
		if err != nil {
			return nil, err
		}
		progressTracker.advance("preparing diagnostics page")
		if len(site.OrphanResults) > 0 {
			orphansPath := filepath.Join(resolvedOutputDir, filepath.FromSlash(pppaths.OrphansJSONPath))
			encoded, err := json.MarshalIndent(site.OrphanResults, "", "  ")
			if err != nil {
				return nil, fmt.Errorf("marshalling diagnostics orphans: %w", err)
			}
			if err := os.WriteFile(orphansPath, encoded, 0o644); err != nil {
				return nil, fmt.Errorf("writing diagnostics orphans: %w", err)
			}
			staticPaths = append(staticPaths, orphansPath)
			progressTracker.advance("writing diagnostics orphan results")
		}
	}

	// Write tag index pages (1 level deep: tags/)
	tagParentMap := render.BuildTagParentMap(site.NavTags)
	var collectTagJobs func([]*ppmodel.NavTag)
	collectTagJobs = func(tags []*ppmodel.NavTag) {
		for _, tag := range tags {
			if !render.TagHasPage(tag) {
				continue
			}
			p := *params
			p.BaseURL = resolveBase(resolvedBaseURL, 1)
			p.ExtraCSS = []string{pppaths.StaticAsset(pppaths.FilePrintingPressIndexCSS)}
			bc := render.TagIndexBreadcrumb(tag, tagParentMap)
			content := render.TagIndexBody(tag, bc, templateDocBaseURL(p.AssetMode, p.BaseURL))
			pageTitle := fmt.Sprintf("%s - %s", tag.DisplayName(), title)
			path := filepath.Join(resolvedOutputDir, filepath.FromSlash(pppaths.TagHTML(tag.Slug)))
			jobs = append(jobs, htmlWriteJob{
				path:       path,
				pageTitle:  pageTitle,
				activeSlug: "index:tags/" + tag.Slug,
				params:     p,
				content:    content,
			})
			progressTracker.advance("preparing tag pages")
			collectTagJobs(tag.Children)
		}
	}
	collectTagJobs(site.NavTags)

	// Write webhook pages (1 level deep: operations/)
	for _, wh := range site.Webhooks {
		p := *params
		p.BaseURL = resolveBase(resolvedBaseURL, 1)
		p.ExtraCSS = []string{pppaths.StaticAsset(pppaths.FilePrintingPressOperationCSS)}
		whBase := templateDocBaseURL(p.AssetMode, p.BaseURL)
		pageTitle := fmt.Sprintf("Webhook: %s %s - %s", wh.Method, wh.Path, title)
		path := filepath.Join(resolvedOutputDir, filepath.FromSlash(pppaths.OperationHTML(wh.Slug)))
		staticPaths, jobs, err = appendHydratedHTMLJob(resolvedOutputDir, staticPaths, jobs, assetMode, p, htmlHydrationJob{
			dataBase: pppaths.OperationPageDataBase(wh.Slug),
			context:  fmt.Sprintf("webhook %s", wh.Slug),
			payload:  buildOperationHydrationPayload(wh, sourceCache),
		}, htmlWriteJob{
			path:       path,
			pageTitle:  pageTitle,
			activeSlug: wh.Slug,
			content:    render.Body{Template: render.TemplateOperation},
			prepare:    operationJob(wh, whBase, false),
		})
		if err != nil {
			return nil, err
		}
		progressTracker.advance("preparing webhook pages")
	}

	// Hydration is now serialized. Release the source and line index before
	// rendering operation and model bodies in parallel.
	sourceCache.Close()
	if err := writeHTMLJobs(jobs, workers, progressTracker); err != nil {
		var failure *pageRenderError
		if errors.As(err, &failure) {
			// Only the pages using the failed body are invalid. A failure
			// in the outer layout affects every page in the entry.
			for _, job := range jobs {
				if failure.body != "" && job.content.Template != failure.body {
					continue
				}
				failure.affected = append(failure.affected, job.path)
			}
			if catalogTheme == nil {
				failure.invalidate(resolvedOutputDir, resolvedOutputDir)
			}
		}
		return nil, err
	}
	if len(jobs) == 0 {
		progressTracker.advance("writing html pages")
	}

	if err := updateContentState(resolvedOutputDir, pppaths.FileCatalogContentStateJSON, guidePaths); err != nil {
		return nil, err
	}
	written := make([]string, 0, len(staticPaths)+len(jobs))
	written = append(written, staticPaths...)
	for _, job := range jobs {
		written = append(written, job.path)
	}
	return written, nil
}

func writeHTMLJobs(jobs []htmlWriteJob, workers int, progressTracker *htmlProgressTracker) error {
	g, ctx := errgroup.WithContext(context.Background())
	g.SetLimit(max(1, min(workers, printingPressParallelism(), len(jobs))))
	for _, job := range jobs {
		if ctx.Err() != nil {
			break
		}
		g.Go(func() error {
			// A blocked submit can resume after another worker failed.
			if ctx.Err() != nil {
				return nil
			}
			if job.prepare != nil {
				job.content = job.prepare()
			}
			if err := writeAPIPage(job.path, job.pageTitle, job.activeSlug, &job.params, job.content); err != nil {
				return fmt.Errorf("writing %s: %w", job.path, err)
			}
			progressTracker.advance("writing html pages")
			return nil
		})
	}
	return g.Wait()
}

func cleanGeneratedHydrationAssets(outputDir string, removeSharedStatic bool) error {
	cleanupDirs := []string{
		filepath.Join(outputDir, filepath.FromSlash(htmlPageDataAssetDir)),
		filepath.Join(outputDir, filepath.FromSlash(htmlVizDataAssetDir)),
		filepath.Join(outputDir, filepath.FromSlash(pppaths.StaticAsset("page-data"))),
		filepath.Join(outputDir, filepath.FromSlash(pppaths.StaticAsset("page-viz"))),
	}
	if removeSharedStatic {
		if err := removeEmbeddedStatic(outputDir); err != nil {
			return err
		}
	}
	for _, target := range cleanupDirs {
		if err := os.RemoveAll(target); err != nil {
			return err
		}
	}

	cleanupFiles := []string{
		filepath.Join(outputDir, filepath.FromSlash(htmlNavCacheBase+".json")),
		filepath.Join(outputDir, filepath.FromSlash(htmlNavCacheBase+".js")),
		filepath.Join(outputDir, filepath.FromSlash(pppaths.StaticAsset("printing-press-shared.json"))),
		filepath.Join(outputDir, filepath.FromSlash(pppaths.StaticAsset("printing-press-shared.js"))),
		filepath.Join(outputDir, filepath.FromSlash(pppaths.DiagnosticsHTMLPath())),
		filepath.Join(outputDir, filepath.FromSlash(pppaths.OrphansJSONPath)),
	}
	for _, target := range cleanupFiles {
		if err := os.RemoveAll(target); err != nil {
			return err
		}
		if err := os.RemoveAll(target + ".gz"); err != nil {
			return err
		}
	}
	return nil
}

func resolveWriterBaseURL(site *ppmodel.Site, baseURL string) (string, error) {
	raw := ""
	if baseURL != "" {
		raw = baseURL
	} else if site != nil {
		raw = site.BaseURL
	}
	return resolveExplicitBaseURL(raw)
}

func normalizeBaseURL(baseURL string) string {
	if baseURL == "" || baseURL == "/" {
		return baseURL
	}

	parsed, err := url.Parse(baseURL)
	if err != nil {
		return normalizeBaseURLFallback(baseURL)
	}

	if parsed.Path == "" {
		if parsed.Scheme != "" || parsed.Host != "" {
			parsed.Path = "/"
		}
		return parsed.String()
	}

	if strings.HasSuffix(parsed.Path, "/") {
		return parsed.String()
	}

	parsed.Path += "/"
	return parsed.String()
}

func normalizeBaseURLFallback(baseURL string) string {
	suffixIdx := strings.IndexAny(baseURL, "?#")
	pathPart := baseURL
	suffix := ""
	if suffixIdx >= 0 {
		pathPart = baseURL[:suffixIdx]
		suffix = baseURL[suffixIdx:]
	}

	if pathPart == "" || pathPart == "/" || strings.HasSuffix(pathPart, "/") {
		return pathPart + suffix
	}
	return pathPart + "/" + suffix
}

const explicitBaseURLRequirements = "must be an absolute path starting with '/' or an absolute URL with scheme and host"

func resolveExplicitBaseURL(baseURL string) (string, error) {
	if baseURL == "" {
		return "", nil
	}
	normalized := normalizeBaseURL(baseURL)
	if err := validateExplicitBaseURL(normalized); err != nil {
		return "", err
	}
	return normalized, nil
}

func validateExplicitBaseURL(baseURL string) error {
	if baseURL == "" {
		return nil
	}

	parsed, err := url.Parse(baseURL)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidBaseURL, err)
	}

	if parsed.Scheme != "" || parsed.Host != "" {
		if parsed.Scheme != "" && parsed.Host != "" {
			return nil
		}
		return fmt.Errorf("%w: %s", ErrInvalidBaseURL, explicitBaseURLRequirements)
	}

	if strings.HasPrefix(parsed.Path, "/") {
		return nil
	}

	return fmt.Errorf("%w: %s", ErrInvalidBaseURL, explicitBaseURLRequirements)
}

// pageParams holds the shared parameters for writing an API page.
type pageParams struct {
	pageRelative       bool
	SiteTitle          string
	BaseURL            string
	AssetBaseURL       string
	SpecFormat         string
	AssetMode          string
	SharedDataBase     string
	SharedDataHash     string
	PageDataBase       string
	VizGraphDataBase   string
	VizDiagramDataBase string
	ExtraCSS           []string
	Lite               bool
	NoMermaid          bool
	HeaderContext      *ppmodel.SiteHeaderContext
	IsEntryOverview    bool
	Embedded           bool
	DeveloperMode      bool
	DocumentID         string
	DocsExpiresAt      string
	ArchiveExportURL   string
	Footer             *ppmodel.FooterConfig
	SharedAssetBaseURL string
	CatalogAssets      bool
	HasContentPages    bool
	Description        string
	MarkdownHref       string
	// Nav is the site's navigation; each page writes the part it shows.
	Nav render.NavMarkupParams
	// Theme draws the page.
	Theme *theme.Stack
	// DocsSite is the docs site the reference is part of, or nil.
	DocsSite *ppmodel.SiteDocsContext
	// OutputDir is the reference's output folder, for the page paths the docs
	// chrome needs.
	OutputDir string
}

// guideMarkdownIsCurrent reports whether the output folder holds the guide's
// Markdown as this build renders it.
func guideMarkdownIsCurrent(outputDir string, page *ppmodel.ContentPage) bool {
	target := filepath.Join(outputDir, filepath.FromSlash(page.MarkdownHref))
	info, err := os.Lstat(target)
	if err != nil || !info.Mode().IsRegular() || info.Size() != int64(len(page.Markdown)) {
		return false
	}
	current, err := os.ReadFile(target)
	return err == nil && string(current) == page.Markdown
}

func regularFile(file string) bool {
	info, err := os.Stat(file)
	return err == nil && info.Mode().IsRegular()
}

type pageRenderError struct {
	page, theme string
	cause       error
	body        string
	affected    []string
}

func (e *pageRenderError) Error() string {
	return fmt.Sprintf("rendering %s with theme %q: %v", e.page, e.theme, e.cause)
}
func (e *pageRenderError) Unwrap() error { return e.cause }

// invalidate maps failed jobs back to the published entry. Never promote a
// partial stage or remove unrelated files beside a generated page.
func (e *pageRenderError) invalidate(stage, live string) {
	if len(e.affected) == 0 {
		e.affected = []string{e.page}
	}
	root, err := os.OpenRoot(live)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		e.cause = errors.Join(e.cause, err)
	}
	if root != nil {
		defer root.Close()
	}
	for _, name := range e.affected {
		rel, err := filepath.Rel(stage, name)
		if err != nil || !filepath.IsLocal(rel) {
			continue
		}
		if name == e.page {
			e.page = filepath.Join(live, rel)
		}
		if root != nil {
			if err := root.Remove(rel); err != nil && !errors.Is(err, os.ErrNotExist) {
				e.cause = errors.Join(e.cause, err)
			}
		}
	}
}

func failedPage(filePath string, stack *theme.Stack, cause error) *pageRenderError {
	if err := os.Remove(filePath); err != nil && !errors.Is(err, os.ErrNotExist) {
		cause = errors.Join(cause, err)
	}
	return &pageRenderError{page: filePath, theme: stack.Name(), cause: cause}
}

// Render into a buffer so a template failure cannot publish a partial page.
func writeThemePage(filePath string, stack *theme.Stack, view *theme.PageView) error {
	var html bytes.Buffer
	if err := stack.Render(&html, view); err != nil {
		return failedPage(filePath, stack, err)
	}
	if err := os.MkdirAll(filepath.Dir(filePath), 0o755); err != nil {
		return err
	}
	return os.WriteFile(filePath, html.Bytes(), 0o644)
}

// writeAPIPage draws one API page through the theme.
func writeAPIPage(filePath, pageTitle, activeSlug string, p *pageParams, body render.Body) error {
	stack := p.Theme
	if stack == nil {
		stack = render.MustLoadDefaultTheme()
	}
	emitBase := !p.pageRelative && shouldEmitBaseHref(p.AssetMode, p.BaseURL)
	var docs *render.DocsChrome
	if p.DocsSite != nil {
		sitePath := docsSitePagePath(p.DocsSite, p.OutputDir, filePath)
		linkDir := path.Dir(sitePath)
		if emitBase {
			linkDir = strings.Trim(p.DocsSite.SpecPath, "/")
		}
		docs = docsChromeForAPIPage(p.DocsSite, sitePath, linkDir)
		if docs.Kind != ppmodel.SiteKindCatalog {
			if title := strings.TrimSpace(p.DocsSite.Title); title != "" && !strings.HasSuffix(pageTitle, " - "+title) {
				pageTitle += " - " + title
			}
			body = body.WithBreadcrumbPrefix(docsAPIBreadcrumb(p.DocsSite, sitePath))
		}
	}
	content, err := stack.RenderTemplate(body.Template, body.Data)
	if err != nil {
		failure := failedPage(filePath, stack, err)
		// A nested partial can be shared by several types of page.
		var execution texttemplate.ExecError
		if errors.As(err, &execution) && execution.Name == body.Template {
			failure.body = body.Template
		}
		return failure
	}
	var breadcrumb template.HTML
	if crumbs, ok := body.Breadcrumb(); ok {
		breadcrumb, err = stack.RenderTemplate("api/partials/breadcrumb.html", crumbs)
		if err != nil {
			return failedPage(filePath, stack, err)
		}
	}
	view, err := render.APIPageView(render.LayoutPageParams{
		PageTitle:          pageTitle,
		SiteTitle:          p.SiteTitle,
		BaseURL:            p.BaseURL,
		AssetBaseURL:       p.AssetBaseURL,
		StaticAssetBaseURL: staticAssetBaseURLForPage(p.AssetMode, p.BaseURL, p.AssetBaseURL),
		ActiveSlug:         activeSlug,
		SpecFormat:         p.SpecFormat,
		AssetMode:          p.AssetMode,
		EmitBaseHref:       emitBase,
		SharedDataBase:     p.SharedDataBase,
		SharedDataHash:     p.SharedDataHash,
		PageDataBase:       p.PageDataBase,
		VizGraphDataBase:   p.VizGraphDataBase,
		VizDiagramDataBase: p.VizDiagramDataBase,
		ExtraCSS:           p.ExtraCSS,
		Lite:               p.Lite,
		NoMermaid:          p.NoMermaid,
		HeaderContext:      p.HeaderContext,
		IsEntryOverview:    p.IsEntryOverview,
		Embedded:           p.Embedded,
		DeveloperMode:      p.DeveloperMode,
		DocumentID:         p.DocumentID,
		DocsExpiresAt:      p.DocsExpiresAt,
		ArchiveExportURL:   p.ArchiveExportURL,
		Footer:             p.Footer,
		SharedAssetBaseURL: p.SharedAssetBaseURL,
		CatalogAssets:      p.CatalogAssets,
		HasContentPages:    p.HasContentPages,
		Description:        p.Description,
		MarkdownHref:       p.MarkdownHref,
		Nav:                p.Nav,
		Docs:               docs,
		Breadcrumb:         breadcrumb,
	}, content, stack.AssetDir())
	if err != nil {
		return err
	}
	return writeThemePage(filePath, stack, view)
}

func resolveHTMLAssetMode(site *ppmodel.Site) string {
	if site == nil || site.AssetMode == "" {
		return HTMLAssetModePortable
	}
	return site.AssetMode
}

func shouldEmitBaseHref(assetMode string, baseURL string) bool {
	if strings.TrimSpace(baseURL) == "" || assetMode != HTMLAssetModePortable {
		return false
	}
	parsed, err := url.Parse(baseURL)
	if err != nil {
		return false
	}
	return parsed.Scheme == "" && parsed.Host == "" && !strings.HasPrefix(parsed.Path, "/")
}

func templateDocBaseURL(assetMode string, baseURL string) string {
	if shouldEmitBaseHref(assetMode, baseURL) {
		return ""
	}
	return baseURL
}

func staticAssetBaseURLForPage(assetMode string, baseURL string, assetBaseURL string) string {
	if strings.TrimSpace(assetBaseURL) != "" || shouldEmitBaseHref(assetMode, baseURL) {
		return assetBaseURL
	}
	return strings.TrimSpace(baseURL)
}

func (c *contentRenderer) modelBody(page ppmodel.ModelPage) render.Body {
	page.ContentHTML, page.ContentWritten = c.modelPageContent(&page)
	if page.AsyncAPI != nil && len(page.AsyncAPI.Content) > 0 {
		message := *page.AsyncAPI
		message.ContentHTML = c.mediaTypeSelector(message.Content, mediaTypeOptions{Owner: "page", ID: "pp-message-content"})
		page.AsyncAPI = &message
	}
	page.ExtensionsHTML = c.extensions(page.Extensions, "page")
	page.CrossRefsHTML = c.crossRefs(page.CrossRefs, page.CrossRefsJSON, crossRefsMinHeight(&page))
	if page.ComponentType == "securitySchemes" && page.SchemaJSON != "" {
		page.SecuritySchemeHTML = securityScheme(page.SchemaJSON)
	}
	return render.ModelBody(&page, c.base)
}

func highlightCodeSamplesForHTML(op *ppmodel.OperationPage) {
	if op == nil {
		return
	}
	op.CodeSamples = slices.Clone(op.CodeSamples)
	for i, sample := range op.CodeSamples {
		if sample == nil || sample.Source == "" || sample.HighlightedHTML != "" {
			continue
		}
		local := *sample
		local.HighlightedHTML, _ = highlightCode(sample.Source, codeSampleHighlightLanguage(sample))
		op.CodeSamples[i] = &local
	}
}

// resolveBase returns the base href for a page at the given directory depth.
// If a baseURL is explicitly set, it is used as-is. Otherwise, for file://
// compatibility, it computes the relative prefix (e.g. "../" for depth 1).
func resolveBase(baseURL string, depth int) string {
	if baseURL != "" {
		return baseURL
	}
	if depth <= 0 {
		return ""
	}
	return strings.Repeat("../", depth)
}

func writeContentPageAssets(outputDir string, page *ppmodel.ContentPage, selected aggregateOutputSelection) ([]string, error) {
	if page == nil {
		return nil, nil
	}
	var written []string
	for _, asset := range page.Assets {
		if asset == nil || asset.Href == "" || !(selected.html && asset.Audience.ForHumans() || selected.llm && asset.Audience.ForAgents()) {
			continue
		}
		assetPath := filepath.Join(outputDir, filepath.FromSlash(asset.Href))
		if err := os.MkdirAll(filepath.Dir(assetPath), 0o755); err != nil {
			return nil, fmt.Errorf("creating content asset directory: %w", err)
		}
		if err := writeContentAsset(assetPath, asset); err != nil {
			return nil, fmt.Errorf("writing content asset %s: %w", asset.Href, err)
		}
		written = append(written, assetPath)
	}
	return written, nil
}

// Earlier portable builds have no runtime manifest. Only the files in
// the shared bundle and their gzip copies belong to the runtime.
func removeEmbeddedStatic(outputDir string) error {
	root, err := os.OpenRoot(filepath.Join(outputDir, pppaths.DirStatic))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer root.Close()
	return fs.WalkDir(SharedAssets, ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		local := filepath.FromSlash(name)
		for _, file := range []string{local, local + ".gz"} {
			if err := root.Remove(file); err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
		}
		return nil
	})
}

func copyEmbeddedStatic(outputDir string) ([]string, error) {
	return copyEmbeddedDir(pppaths.DirStatic, filepath.Join(outputDir, pppaths.DirStatic))
}

func copyEmbeddedDir(embedPath, destDir string) ([]string, error) {
	entries, err := staticFS.ReadDir(embedPath)
	if err != nil {
		return nil, err
	}
	var written []string
	for _, entry := range entries {
		srcPath := embedPath + "/" + entry.Name()
		dstPath := filepath.Join(destDir, entry.Name())
		if entry.IsDir() {
			if err := os.MkdirAll(dstPath, 0o755); err != nil {
				return nil, err
			}
			childWritten, err := copyEmbeddedDir(srcPath, dstPath)
			if err != nil {
				return nil, err
			}
			written = append(written, childWritten...)
			continue
		}
		data, err := staticFS.ReadFile(srcPath)
		if err != nil {
			return nil, err
		}
		if err := os.WriteFile(dstPath, data, 0o644); err != nil {
			return nil, err
		}
		written = append(written, dstPath)
	}
	return written, nil
}
