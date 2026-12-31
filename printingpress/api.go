// Copyright 2024-2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io
// SPDX-License-Identifier: Apache-2.0

package printingpress

import (
	"cmp"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	doctormodel "github.com/pb33f/doctor/model"
	v3 "github.com/pb33f/doctor/model/high/v3"
	ppmodel "github.com/pb33f/doctor/printingpress/model"
	"github.com/pb33f/libasyncapi"
	"github.com/pb33f/libopenapi"
	"github.com/pb33f/libopenapi/bundler"
	"github.com/pb33f/libopenapi/datamodel"
	highv3 "github.com/pb33f/libopenapi/datamodel/high/v3"
)

// PrintingPressConfig configures how a printing press builds and writes docs.
//
// A nil config is treated as an empty config and uses the default options.
type PrintingPressConfig struct {
	Title            string
	BaseURL          string
	BasePath         string
	SpecPath         string
	SpecURL          string
	OutputDir        string
	AssetMode        string
	Embedded         bool
	DeveloperMode    bool
	ExpiresAt        *time.Time
	ArchiveExportURL string
	// IncludeSpec copies the input OpenAPI or AsyncAPI document into the HTML
	// artifact and links rendered source locations to that copy. It is disabled
	// by default because specifications may contain sensitive information.
	IncludeSpec bool
	LintResults []*v3.RuleFunctionResult
	Footer      *ppmodel.FooterConfig
	Artifact    *ArtifactManifestConfig
	// EnableContentPages discovers Markdown files next to the local spec or under
	// docs/ and renders them as guide pages. Conventional names such as about.md
	// and docs/guide.md keep built-in defaults, and front matter can override
	// title, label, slug, order, description, and hidden.
	EnableContentPages bool
	// GuidesFromDocsOnly limits enabled guide discovery to the docs/ directory.
	GuidesFromDocsOnly bool

	// MaxPatternRepeatBudget limits regex repeat work for generated mock strings.
	// A zero or negative value uses DefaultMaxPatternRepeatBudget.
	MaxPatternRepeatBudget int
	// MaxGeneratedStringBytes limits each generated mock string value.
	// A zero or negative value uses DefaultMaxGeneratedStringBytes.
	MaxGeneratedStringBytes int
	// MaxGeneratedMockBytes limits each serialized generated mock payload.
	// Generated mocks over this cap are omitted with a warning. A zero or negative
	// value uses DefaultMaxGeneratedMockBytes.
	MaxGeneratedMockBytes int
	// MaxMockDepth limits recursive schema depth while building generated mocks.
	// A zero or negative value uses DefaultMaxMockDepth.
	MaxMockDepth int
	// MaxMockNodes limits schema nodes visited while building generated mocks.
	// A zero or negative value uses DefaultMaxMockNodes.
	MaxMockNodes int
	// MaxMockProperties limits object properties rendered while building generated mocks.
	// A zero or negative value uses DefaultMaxMockProperties.
	MaxMockProperties int
	// MaxMockRefExpansions limits $ref schema expansions while building generated mocks.
	// A zero or negative value uses DefaultMaxMockRefExpansions.
	MaxMockRefExpansions int
	// MaxMockBytes limits approximate generated mock structure size before serialization.
	// The default matches MaxGeneratedMockBytes to avoid generating work that the
	// serialized mock cap will discard. A zero or negative value uses DefaultMaxMockBytes.
	MaxMockBytes int
	// LLMAggregateSpecSizeThresholdBytes controls when monolithic LLM aggregate
	// files are skipped in auto mode. A zero or negative value uses
	// DefaultLLMAggregateSpecSizeThresholdBytes.
	LLMAggregateSpecSizeThresholdBytes int64
	// LLMMaxAggregateFileBytes controls the target maximum size of sharded LLM
	// aggregate files. A zero or negative value uses DefaultLLMMaxAggregateFileBytes.
	LLMMaxAggregateFileBytes int64
	// LLMGenerateMonoliths controls whether llms-full.txt, llms-operations.txt,
	// and llms-models.txt are generated. Supported values are auto, always, and never.
	LLMGenerateMonoliths string

	// SharedAssetBaseURL, when set, instructs the renderer to:
	//   1. skip writing embedded shared assets (JS bundle, CSS, fonts, icons)
	//      into OutputDir
	//   2. emit references to those assets at this URL prefix in generated HTML
	//
	// Each output still contains its theme, icon and site stylesheets, HTML
	// and data files. Pages resolve these files against BaseURL.
	//
	// Use case: a host application mounts the renderer's SharedAssets FS at a
	// known URL (e.g. /ppress/static/{contentVersion}) and wants every artifact
	// to share that one copy instead of duplicating the bundle per generation.
	SharedAssetBaseURL string

	contentDiscoveryEnabled bool
	contentBasePath         string
	contentSpecPath         string

	// Theme is the theme selection: a built-in theme name or a theme folder.
	// Empty selects the default theme.
	Theme string
	// SiteLayouts is the site's own layouts folder, which wins over the theme.
	SiteLayouts string
	// AppURL is the address of the product the docs describe. Shortcodes link
	// into it with AppLink (a Try it card's "open" action, for example).
	// Empty leaves those actions without a link.
	AppURL string
	// TryIt adds an interactive request editor to hosted OpenAPI operations. The default is off.
	TryIt bool

	// Output takes the files of PrintHTML, PrintLLM and PrintJSONArtifacts in place of the disk. OutputDir is then only
	// the start of their names. With an Output and no BasePath the build opens none of the files that a document names:
	// it treats them as missing. A theme folder is still read. A host that closes the process first calls
	// renderer.NewMockGenerator of libopenapi before that, or the words in generated examples are random letters.
	// Nil is the disk.
	Output Output

	// mockSeed fixes the mock generators' random source. Package tests set it
	// so golden output is byte-stable between builds; zero keeps random mocks.
	mockSeed int64
}

// readsNoFiles is for a host that builds where no file can be opened, not even the working directory.
func (c *PrintingPressConfig) readsNoFiles() bool {
	return c != nil && c.Output != nil && c.BasePath == ""
}

const (
	HTMLAssetModePortable = "portable"
	HTMLAssetModeServed   = "served"
)

/*
Future design note, intentionally not part of the compiled API yet:

type OpenapiChangesConfig struct {
	ComparisonSpecPath      string
	ComparisonDirectoryPath string
	BreakingChanges         *BreakingChangeConfig
}

type BreakingChangeConfig struct {
	Enabled bool
}
*/

// PressStatistics reports the outcome of a single print run, including any
// non-fatal build warnings carried into the rendered site.
type PressStatistics struct {
	JobID              string
	JobType            string
	Pages              int
	Models             int
	Operations         int
	ClassDiagrams      int
	DependencyGraphs   int
	FilesWritten       int
	BytesWritten       int64
	FileSizes          map[string]int64
	Warnings           []*ppmodel.BuildWarning
	ModelBuildDuration time.Duration
	GenerationDuration time.Duration
	TotalDuration      time.Duration
}

type pressSource struct {
	specBytes   []byte
	v3Model     *libopenapi.DocumentModel[highv3.Document]
	drModel     *doctormodel.DrDocument
	asyncDoc    libasyncapi.Document
	specKind    SpecKind
	specVersion string
}

var bundleBytesWithOrigins = bundler.BundleBytesComposedWithOrigins

func createPrintingPress(config *PrintingPressConfig, source pressSource) (*PrintingPress, error) {
	normalized, err := validateAndNormalizeConfig(config, source)
	if err != nil {
		return nil, err
	}
	return &PrintingPress{
		config:   normalized,
		source:   source,
		activity: newActivityManager(),
	}, nil
}

// CreatePrintingPressFromBytes creates a printing press from raw OpenAPI or AsyncAPI bytes.
//
// BasePath is used to resolve file references when the source spans multiple files.
// A nil config uses the default options.
func CreatePrintingPressFromBytes(specBytes []byte, config *PrintingPressConfig) (*PrintingPress, error) {
	return createPrintingPress(clonePrintingPressConfig(config), pressSource{specBytes: specBytes})
}

// CreatePrintingPressFromV3Model creates a printing press from an existing libopenapi v3 model.
// A nil config uses the default options.
func CreatePrintingPressFromV3Model(v3Model *libopenapi.DocumentModel[highv3.Document], config *PrintingPressConfig) (*PrintingPress, error) {
	return createPrintingPress(clonePrintingPressConfig(config), pressSource{v3Model: v3Model, specKind: SpecKindOpenAPI})
}

// CreatePrintingPressFromDrModel creates a printing press from an existing doctor model.
// A nil config uses the default options.
func CreatePrintingPressFromDrModel(drModel *doctormodel.DrDocument, config *PrintingPressConfig) (*PrintingPress, error) {
	return createPrintingPress(clonePrintingPressConfig(config), pressSource{drModel: drModel, specKind: SpecKindOpenAPI})
}

// CreatePrintingPressFromAsyncAPIDocument creates a printing press from an existing AsyncAPI document.
// A nil config uses the default options.
func CreatePrintingPressFromAsyncAPIDocument(asyncDoc libasyncapi.Document, config *PrintingPressConfig) (*PrintingPress, error) {
	source := pressSource{asyncDoc: asyncDoc, specKind: SpecKindAsyncAPI}
	if asyncDoc != nil {
		source.specVersion = asyncDoc.GetVersion()
	}
	return createPrintingPress(clonePrintingPressConfig(config), source)
}

// ActivityStream returns a best-effort live stream of activity snapshots for the
// current job.
//
// If a job is already running, the latest known snapshot for that job is made
// available immediately. Subscribers attached to that job are closed
// automatically after its terminal update is delivered.
//
// The stream is intended for live terminal progress and does not provide
// durable buffering or replay guarantees. Slow consumers may miss intermediate
// updates and only receive the most recent live state.
//
// A subscription created after a job has already finished stays idle until the
// next job starts.
func (pp *PrintingPress) ActivityStream() *ActivitySubscription {
	if pp.activity == nil {
		pp.activity = newActivityManager()
	}
	return pp.activity.subscribe()
}

// PressModel builds the in-memory site graph, caches it for later print
// operations, and returns it without writing any output files.
//
// The returned Site is a cached site instance owned by the PrintingPress.
// Later calls to PressModel, PrintHTML, and PrintLLM reuse that same value.
// Mutating the returned Site may leave derived fields out of sync and can
// produce invalid or incomplete output, so it should be treated as read-only.
func (pp *PrintingPress) PressModel() (*ppmodel.Site, error) {
	pp.mu.Lock()
	defer pp.mu.Unlock()

	job := pp.startActivityJob(jobTypeModel)
	defer func() {
		pp.currentJob = nil
		job.finish()
	}()

	if pp.modelBuilt {
		job.complete("model already built")
		return pp.site, nil
	}

	buildStart := time.Now()
	if err := pp.buildModel(job); err != nil {
		job.fail(err)
		return nil, err
	}
	pp.modelBuildDuration = time.Since(buildStart)
	pp.modelBuilt = true
	job.complete("model build complete")
	return pp.site, nil
}

// PrintHTML writes the HTML site to disk and returns statistics for the run.
//
// It builds the in-memory model first if needed.
func (pp *PrintingPress) PrintHTML() (*PressStatistics, error) {
	pp.mu.Lock()
	defer pp.mu.Unlock()

	job := pp.startActivityJob(jobTypeHTML)
	defer func() {
		pp.currentJob = nil
		job.finish()
	}()

	start := time.Now()
	buildDuration, err := pp.ensureModelBuilt(job)
	if err != nil {
		job.fail(err)
		return nil, err
	}
	if pp.site != nil && pp.config.Artifact != nil {
		pp.site.HostedDocumentID = pp.config.Artifact.DocumentID
	}

	job.snapshot("writing html output", 0, 0, 0)
	generationStart := time.Now()
	written, err := writeHTMLSiteDetailed(pp.site, "", "", func(task string, completed, total int) {
		job.snapshot(task, int64(completed), int64(total), 0)
	})
	if err != nil {
		job.fail(err)
		return nil, err
	}
	artifactWritten, err := pp.writeArtifactContract(written)
	if err != nil {
		job.fail(err)
		return nil, err
	}
	written = append(written, artifactWritten...)
	generationDuration := time.Since(generationStart)

	stats, err := pp.buildStatistics(job.job, written, buildDuration, generationDuration, time.Since(start))
	if err != nil {
		job.fail(err)
		return nil, err
	}
	job.complete("html render complete")
	return stats, nil
}

// PrintLLM writes LLM-oriented documentation files in the llms.txt format to
// disk and returns statistics for the run.
//
// It builds the in-memory model first if needed.
func (pp *PrintingPress) PrintLLM() (*PressStatistics, error) {
	pp.mu.Lock()
	defer pp.mu.Unlock()

	job := pp.startActivityJob(jobTypeLLM)
	defer func() {
		pp.currentJob = nil
		job.finish()
	}()

	start := time.Now()
	buildDuration, err := pp.ensureModelBuilt(job)
	if err != nil {
		job.fail(err)
		return nil, err
	}

	job.snapshot("writing llm output", 0, 0, 0)
	generationStart := time.Now()
	written, err := writeLLMSiteDetailed(pp.site, "", func(task string, completed, total int) {
		job.snapshot(task, int64(completed), int64(total), 0)
	})
	if err != nil {
		job.fail(err)
		return nil, err
	}
	generationDuration := time.Since(generationStart)

	stats, err := pp.buildStatistics(job.job, written, buildDuration, generationDuration, time.Since(start))
	if err != nil {
		job.fail(err)
		return nil, err
	}
	job.complete("llm render complete")
	return stats, nil
}

func (pp *PrintingPress) startActivityJob(jobType string) *activityJob {
	if pp.activity == nil {
		pp.activity = newActivityManager()
	}
	job := pp.activity.startJob(jobType, pp.describeTitle(), pp.resolveConfiguredOutputDir(), pp.sourceKind())
	pp.currentJob = job
	return job
}

func (pp *PrintingPress) ensureModelBuilt(job *activityJob) (time.Duration, error) {
	if pp.modelBuilt {
		job.snapshot("using cached model", 1, 1, 0)
		return 0, nil
	}
	job.snapshot("building model", 0, 1, 0)
	buildStart := time.Now()
	if err := pp.buildModel(job); err != nil {
		return 0, err
	}
	pp.modelBuildDuration = time.Since(buildStart)
	pp.modelBuilt = true
	return pp.modelBuildDuration, nil
}

func (pp *PrintingPress) buildModel(job *activityJob) error {
	engineConfig, err := pp.prepareEngineConfig(job)
	if err != nil {
		return err
	}

	pp.initEngine(engineConfig)
	pp.currentJob = job
	site, err := pp.pressSite()
	if err != nil {
		return err
	}
	pp.site = site
	return nil
}

func (pp *PrintingPress) prepareEngineConfig(job *activityJob) (*pressEngineConfig, error) {
	if pp.config == nil {
		pp.config = &PrintingPressConfig{}
	}

	outputDir, err := pp.resolveOutputDir()
	if err != nil {
		return nil, err
	}

	cfg := &pressEngineConfig{
		SpecKind:                           pp.source.specKind,
		SpecVersion:                        pp.source.specVersion,
		Output:                             pp.config.Output,
		NoFiles:                            pp.config.readsNoFiles(),
		OutputDir:                          outputDir,
		BaseURL:                            pp.config.BaseURL,
		AssetMode:                          pp.config.AssetMode,
		Embedded:                           pp.config.Embedded,
		SharedAssetBaseURL:                 pp.config.SharedAssetBaseURL,
		Title:                              pp.config.Title,
		SpecURL:                            pp.config.SpecURL,
		ContentDiscoveryEnabled:            pp.config.contentDiscoveryEnabled,
		GuidesFromDocsOnly:                 pp.config.GuidesFromDocsOnly,
		ContentBasePath:                    pp.config.contentBasePath,
		ContentSpecPath:                    pp.config.contentSpecPath,
		Logger:                             slog.Default(),
		DeveloperMode:                      pp.config.DeveloperMode,
		DocsExpiresAt:                      printingPressExpiryString(pp.config.ExpiresAt),
		ArchiveExportURL:                   pp.config.ArchiveExportURL,
		IncludeSpec:                        pp.config.IncludeSpec,
		LintResults:                        pp.config.LintResults,
		Footer:                             cloneFooterConfig(pp.config.Footer),
		MaxPatternRepeatBudget:             pp.config.MaxPatternRepeatBudget,
		MaxGeneratedStringBytes:            pp.config.MaxGeneratedStringBytes,
		MaxGeneratedMockBytes:              pp.config.MaxGeneratedMockBytes,
		MaxMockDepth:                       pp.config.MaxMockDepth,
		MaxMockNodes:                       pp.config.MaxMockNodes,
		MaxMockProperties:                  pp.config.MaxMockProperties,
		MaxMockRefExpansions:               pp.config.MaxMockRefExpansions,
		MaxMockBytes:                       pp.config.MaxMockBytes,
		LLMAggregateSpecSizeThresholdBytes: pp.config.LLMAggregateSpecSizeThresholdBytes,
		LLMMaxAggregateFileBytes:           pp.config.LLMMaxAggregateFileBytes,
		LLMGenerateMonoliths:               pp.config.LLMGenerateMonoliths,
		mockSeed:                           pp.config.mockSeed,
		Theme:                              pp.config.Theme,
		SiteLayouts:                        pp.config.SiteLayouts,
		AppURL:                             pp.config.AppURL,
		TryIt:                              pp.config.TryIt,
		SyntheticTagFallback: &SyntheticTagFallbackConfig{
			Enabled:         true,
			MaxDistinctTags: 2,
			MinOperations:   25,
		},
	}
	switch {
	case pp.source.drModel != nil:
		job.snapshot("using existing doctor model", 1, 1, 0)
		cfg.SpecKind = SpecKindOpenAPI
		cfg.DrDoc = pp.source.drModel
		cfg.SpecVersion = openAPIDocumentVersion(cfg.DrDoc)
	case pp.source.v3Model != nil:
		job.snapshot("building doctor model", 0, 1, 0)
		cfg.SpecKind = SpecKindOpenAPI
		cfg.DrDoc = buildDrDocument(pp.source.v3Model)
		cfg.SpecVersion = openAPIDocumentVersion(cfg.DrDoc)
		job.snapshot("doctor model built", 1, 1, 0)
	case pp.source.asyncDoc != nil:
		job.snapshot("using existing AsyncAPI document", 1, 1, 0)
		cfg.SpecKind = SpecKindAsyncAPI
		cfg.SpecVersion = pp.source.asyncDoc.GetVersion()
		cfg.AsyncDoc = pp.source.asyncDoc
		if pp.source.asyncDoc.IsPartial() {
			for _, parseErr := range pp.source.asyncDoc.Errors() {
				cfg.BuildWarnings = append(cfg.BuildWarnings, &ppmodel.BuildWarning{
					Message: "AsyncAPI document parse issue",
					Err:     parseErr,
				})
			}
		}
	case len(pp.source.specBytes) > 0:
		specBytes := pp.source.specBytes
		cfg.SourceSizeBytes = int64(len(specBytes))
		cfg.SpecFormat = DetectSpecFormat(specBytes)
		identity, err := DetectSpecIdentity(specBytes)
		if err != nil {
			return nil, err
		}
		cfg.SpecKind = identity.Kind
		cfg.SpecVersion = identity.Version
		basePath, err := pp.resolveBasePath()
		if err != nil {
			return nil, err
		}
		cfg.SpecRoot = basePath
		cfg.SpecLocation = formatSpecLocation(pp.config.SpecPath, basePath)
		cfg.SpecPath = pp.config.SpecPath

		if identity.Kind.IsAsyncAPI() {
			asyncConfig := newPrintingPressAsyncAPIDocumentConfiguration(basePath, cfg.Logger)
			job.snapshot("building libasyncapi document", 0, 1, 0)
			asyncDoc, err := libasyncapi.NewDocumentWithConfiguration(specBytes, asyncConfig)
			if err != nil {
				return nil, fmt.Errorf("building AsyncAPI document from source bytes: %w", err)
			}
			cfg.AsyncDoc = asyncDoc
			if asyncDoc.IsPartial() {
				for _, parseErr := range asyncDoc.Errors() {
					cfg.BuildWarnings = append(cfg.BuildWarnings, &ppmodel.BuildWarning{
						Message: "AsyncAPI document parse issue",
						Context: basePath,
						Err:     parseErr,
					})
				}
			}
			job.snapshot("libasyncapi document built", 1, 1, 0)
			break
		}

		docConfig := newPrintingPressDocumentConfiguration(basePath, cfg.Logger)
		job.snapshot("building libopenapi document", 0, 4, 0)
		doc, err := libopenapi.NewDocumentWithConfiguration(specBytes, docConfig)
		if err != nil {
			return nil, fmt.Errorf("building document from source bytes: %w", err)
		}

		job.snapshot("building v3 model", 1, 4, 0)
		v3Model, initialBuildErr := doc.BuildV3Model()
		if v3Model == nil {
			if initialBuildErr != nil {
				cfg.BuildErrors = append(cfg.BuildErrors, initialBuildErr)
			}
			return nil, ErrNoV3Document
		}

		if shouldBundleModel(v3Model) {
			job.snapshot("bundling source bytes", 2, 4, 0)
			result, bundleErr := bundleBytesWithOrigins(specBytes, newPrintingPressDocumentConfiguration(basePath, cfg.Logger), nil)
			if bundleErr == nil && result != nil {
				cfg.Origins = result.Origins
				job.snapshot("building bundled v3 model", 3, 4, 0)
				bundledDoc, err := libopenapi.NewDocumentWithConfiguration(result.Bytes, docConfig)
				if err != nil {
					return nil, fmt.Errorf("building bundled document from source bytes: %w", err)
				}
				bundledV3Model, buildErr := bundledDoc.BuildV3Model()
				if buildErr != nil {
					cfg.BuildErrors = append(cfg.BuildErrors, buildErr)
				}
				if bundledV3Model == nil {
					return nil, ErrNoV3Document
				}
				v3Model = bundledV3Model
			} else {
				cfg.BuildWarnings = append(cfg.BuildWarnings, &ppmodel.BuildWarning{
					Message: "source bundling failed; falling back to single-file parse, multi-file output may be incomplete",
					Context: basePath,
					Err:     bundleErr,
				})
				if initialBuildErr != nil {
					cfg.BuildErrors = append(cfg.BuildErrors, initialBuildErr)
				}
			}
		} else if initialBuildErr != nil {
			cfg.BuildErrors = append(cfg.BuildErrors, initialBuildErr)
		}

		cfg.DrDoc = buildDrDocument(v3Model)
		cfg.SpecVersion = openAPIDocumentVersion(cfg.DrDoc)
		job.snapshot("doctor model built", 4, 4, 0)
	}
	if len(pp.source.specBytes) == 0 {
		if err := pp.prepareModelSourceConfig(cfg); err != nil {
			return nil, err
		}
	}
	if err := pp.prepareIncludedSpec(cfg); err != nil {
		return nil, err
	}

	if cfg.SpecKind.IsAsyncAPI() {
		if cfg.AsyncDoc == nil {
			return nil, ErrNoAsyncAPIDocument
		}
		return cfg, nil
	}
	if cfg.DrDoc == nil {
		return nil, ErrNoDrDocument
	}
	if cfg.DeveloperMode && len(cfg.LintResults) > 0 {
		cfg.OrphanResults = cfg.DrDoc.AbsorbLintResults(cfg.LintResults, cfg.Logger)
	}
	return cfg, nil
}

func (pp *PrintingPress) prepareModelSourceConfig(config *pressEngineConfig) error {
	if pp == nil || pp.config == nil || config == nil {
		return nil
	}
	basePath, err := pp.resolveBasePath()
	if err != nil {
		return err
	}
	config.SpecRoot = basePath
	specPath := strings.TrimSpace(pp.config.SpecPath)
	if specPath != "" && !isURLString(specPath) && !filepath.IsAbs(specPath) {
		specPath = filepath.Join(basePath, specPath)
	}
	config.SpecPath = specPath
	config.SpecLocation = formatSpecLocation(specPath, basePath)
	return nil
}

func printingPressExpiryString(expiresAt *time.Time) string {
	if expiresAt == nil || expiresAt.IsZero() {
		return ""
	}
	return expiresAt.UTC().Format(time.RFC3339Nano)
}

// newPrintingPressDocumentConfiguration returns the libopenapi settings the
// renderer needs for hosted and archived documentation builds.
func newPrintingPressDocumentConfiguration(basePath string, logger *slog.Logger) *datamodel.DocumentConfiguration {
	docConfig := datamodel.NewDocumentConfiguration()
	docConfig.AllowFileReferences = basePath != ""
	docConfig.BasePath = basePath
	docConfig.ExcludeExtensionRefs = true
	docConfig.Logger = logger
	return docConfig
}

// newPrintingPressAsyncAPIDocumentConfiguration returns the libasyncapi settings
// used for local Printing Press source builds.
func newPrintingPressAsyncAPIDocumentConfiguration(basePath string, logger *slog.Logger) *libasyncapi.DocumentConfiguration {
	docConfig := libasyncapi.NewDocumentConfiguration()
	docConfig.AllowFileReferences = basePath != ""
	docConfig.BasePath = basePath
	docConfig.Logger = logger
	return docConfig
}

func shouldBundleModel(v3Model *libopenapi.DocumentModel[highv3.Document]) bool {
	if v3Model == nil || v3Model.Index == nil {
		return false
	}
	rolodex := v3Model.Index.GetRolodex()
	if rolodex == nil {
		return false
	}
	return len(rolodex.GetIndexes()) > 0
}

func buildDrDocument(v3Model *libopenapi.DocumentModel[highv3.Document]) *doctormodel.DrDocument {
	return doctormodel.NewDrDocumentWithConfig(v3Model, &doctormodel.DrConfig{
		BuildGraph:     true,
		UseSchemaCache: true,
	})
}

func openAPIDocumentVersion(doc *doctormodel.DrDocument) string {
	if doc == nil || doc.V3Document == nil || doc.V3Document.Document == nil {
		return ""
	}
	return doc.V3Document.Document.Version
}

func clonePrintingPressConfig(config *PrintingPressConfig) *PrintingPressConfig {
	if config == nil {
		return nil
	}
	cloned := *config
	cloned.ExpiresAt = cloneTime(config.ExpiresAt)
	cloned.Footer = cloneFooterConfig(config.Footer)
	cloned.Artifact = cloneArtifactManifestConfig(config.Artifact)
	return &cloned
}

func cloneTime(value *time.Time) *time.Time {
	if value == nil {
		return nil
	}
	cloned := *value
	return &cloned
}

func cloneFooterConfig(config *ppmodel.FooterConfig) *ppmodel.FooterConfig {
	if config == nil {
		return nil
	}
	cloned := *config
	return &cloned
}

func validateSource(source pressSource) error {
	count := 0
	if len(source.specBytes) > 0 {
		count++
	}
	if source.v3Model != nil {
		count++
	}
	if source.drModel != nil {
		count++
	}
	if source.asyncDoc != nil {
		count++
	}
	switch count {
	case 0:
		return ErrNoSourceInput
	case 1:
		return nil
	default:
		return ErrMultipleSourceInputs
	}
}

func validateAndNormalizeConfig(config *PrintingPressConfig, source pressSource) (*PrintingPressConfig, error) {
	if config == nil {
		config = &PrintingPressConfig{}
	}

	normalized := *config
	normalized.ExpiresAt = cloneTime(config.ExpiresAt)
	normalized.Footer = cloneFooterConfig(config.Footer)
	normalized.Artifact = cloneArtifactManifestConfig(config.Artifact)
	limits := resolveMockGenerationLimits(
		normalized.MaxPatternRepeatBudget,
		normalized.MaxGeneratedStringBytes,
		normalized.MaxGeneratedMockBytes,
		normalized.MaxMockDepth,
		normalized.MaxMockNodes,
		normalized.MaxMockProperties,
		normalized.MaxMockRefExpansions,
		normalized.MaxMockBytes,
	)
	normalized.MaxPatternRepeatBudget = limits.MaxPatternRepeatBudget
	normalized.MaxGeneratedStringBytes = limits.MaxGeneratedStringBytes
	normalized.MaxGeneratedMockBytes = limits.MaxGeneratedMockBytes
	normalized.MaxMockDepth = limits.MaxMockDepth
	normalized.MaxMockNodes = limits.MaxMockNodes
	normalized.MaxMockProperties = limits.MaxMockProperties
	normalized.MaxMockRefExpansions = limits.MaxMockRefExpansions
	normalized.MaxMockBytes = limits.MaxMockBytes
	var issues []ValidationIssue
	if llmOptions, err := resolveLLMOutputOptions(
		normalized.LLMAggregateSpecSizeThresholdBytes,
		normalized.LLMMaxAggregateFileBytes,
		normalized.LLMGenerateMonoliths,
	); err != nil {
		issues = append(issues, ValidationIssue{
			Field:   "llmGenerateMonoliths",
			Err:     err,
			Message: err.Error(),
		})
	} else {
		normalized.LLMAggregateSpecSizeThresholdBytes = llmOptions.AggregateSpecSizeThresholdBytes
		normalized.LLMMaxAggregateFileBytes = llmOptions.MaxAggregateFileBytes
		normalized.LLMGenerateMonoliths = llmOptions.GenerateMonoliths
	}

	switch normalized.AssetMode {
	case "", HTMLAssetModePortable:
		normalized.AssetMode = HTMLAssetModePortable
	case HTMLAssetModeServed:
	default:
		issues = append(issues, ValidationIssue{
			Field:   "assetMode",
			Err:     fmt.Errorf("invalid asset mode"),
			Message: fmt.Sprintf("invalid asset mode %q: expected %q or %q", normalized.AssetMode, HTMLAssetModePortable, HTMLAssetModeServed),
		})
	}

	switch err := validateSource(source); err {
	case nil:
	default:
		issues = append(issues, ValidationIssue{
			Field:   "source",
			Err:     err,
			Message: err.Error(),
		})
	}

	if normalized.Output != nil && !filepath.IsAbs(normalized.OutputDir) {
		normalized.OutputDir = filepath.Join(string(filepath.Separator), cmp.Or(normalized.OutputDir, "api-docs"))
	}
	if normalized.OutputDir != "" {
		abs, err := filepath.Abs(normalized.OutputDir)
		if err != nil {
			issues = append(issues, ValidationIssue{
				Field:   "outputDir",
				Err:     ErrInvalidOutputDir,
				Message: fmt.Sprintf("%s: %v", ErrInvalidOutputDir.Error(), err),
			})
		} else {
			normalized.OutputDir = abs
		}
	} else {
		wd, err := os.Getwd()
		if err != nil {
			issues = append(issues, ValidationIssue{
				Field:   "outputDir",
				Err:     ErrInvalidOutputDir,
				Message: fmt.Sprintf("%s: %v", ErrInvalidOutputDir.Error(), err),
			})
		} else {
			normalized.OutputDir = filepath.Join(wd, "api-docs")
		}
	}

	if normalized.BaseURL != "" {
		resolvedBaseURL, err := resolveExplicitBaseURL(normalized.BaseURL)
		if err != nil {
			issues = append(issues, ValidationIssue{
				Field:   "baseURL",
				Err:     ErrInvalidBaseURL,
				Message: err.Error(),
			})
		} else {
			normalized.BaseURL = resolvedBaseURL
		}
	}

	explicitSpecPath := strings.TrimSpace(config.SpecPath) != ""
	if normalized.BasePath != "" {
		if isURLString(normalized.BasePath) {
			issues = append(issues, ValidationIssue{
				Field:   "basePath",
				Err:     ErrInvalidBasePath,
				Message: fmt.Sprintf("%s: must be a local directory", ErrInvalidBasePath.Error()),
			})
		} else {
			abs, err := filepath.Abs(normalized.BasePath)
			if err != nil {
				issues = append(issues, ValidationIssue{
					Field:   "basePath",
					Err:     ErrInvalidBasePath,
					Message: fmt.Sprintf("%s: %v", ErrInvalidBasePath.Error(), err),
				})
			} else if info, err := os.Stat(abs); err != nil || !info.IsDir() {
				if err == nil {
					err = fmt.Errorf("not a directory")
				}
				issues = append(issues, ValidationIssue{
					Field:   "basePath",
					Err:     ErrInvalidBasePath,
					Message: fmt.Sprintf("%s: %v", ErrInvalidBasePath.Error(), err),
				})
			} else {
				normalized.BasePath = abs
			}
		}
	} else if len(source.specBytes) > 0 && !normalized.readsNoFiles() {
		wd, err := os.Getwd()
		if err != nil {
			issues = append(issues, ValidationIssue{
				Field:   "basePath",
				Err:     ErrInvalidBasePath,
				Message: fmt.Sprintf("%s: %v", ErrInvalidBasePath.Error(), err),
			})
		} else {
			normalized.BasePath = wd
		}
	}

	if len(source.specBytes) > 0 {
		if normalized.SpecPath != "" {
			if normalized.readsNoFiles() {
				// A name to show, and no file.
			} else if isURLString(normalized.SpecPath) {
				// Remote source metadata is allowed, but libopenapi's BasePath is a
				// local filesystem root. Leave BasePath unset so resolution uses the
				// current working directory instead of treating a URL as a path.
			} else {
				abs, err := filepath.Abs(normalized.SpecPath)
				if err != nil {
					issues = append(issues, ValidationIssue{
						Field:   "specPath",
						Err:     ErrInvalidBasePath,
						Message: fmt.Sprintf("%s: %v", ErrInvalidBasePath.Error(), err),
					})
				} else {
					normalized.SpecPath = abs
					if normalized.BasePath == "" {
						normalized.BasePath = filepath.Dir(abs)
					}
				}
			}
		} else {
			filename := defaultSpecFilename(defaultSpecKindForBytes(source.specBytes), DetectSpecFormat(source.specBytes))
			base := normalized.BasePath
			if base == "" && !normalized.readsNoFiles() {
				if wd, err := os.Getwd(); err == nil {
					base = wd
				}
			}
			if isURLString(base) {
				normalized.SpecPath = strings.TrimRight(base, "/") + "/" + filename
			} else if base != "" {
				normalized.SpecPath = filepath.Join(base, filename)
			} else {
				normalized.SpecPath = filename
			}
		}
	}

	normalized.contentDiscoveryEnabled = normalized.EnableContentPages && normalized.BasePath != "" && !isURLString(normalized.BasePath)
	if normalized.contentDiscoveryEnabled {
		normalized.contentBasePath = normalized.BasePath
		normalized.contentSpecPath = ""
		if explicitSpecPath {
			normalized.contentSpecPath = normalized.SpecPath
		}
	}

	if source.drModel != nil && source.drModel.V3Document == nil {
		issues = append(issues, ValidationIssue{
			Field:   "drModel",
			Err:     ErrNoV3Document,
			Message: ErrNoV3Document.Error(),
		})
	}
	if source.asyncDoc != nil && source.asyncDoc.Model() == nil {
		issues = append(issues, ValidationIssue{
			Field:   "asyncDoc",
			Err:     ErrNoAsyncAPIDocument,
			Message: ErrNoAsyncAPIDocument.Error(),
		})
	}

	if len(issues) > 0 {
		return nil, &ValidationError{Issues: issues}
	}
	return &normalized, nil
}

func defaultSpecKindForBytes(specBytes []byte) SpecKind {
	identity, err := DetectSpecIdentity(specBytes)
	if err != nil {
		return SpecKindOpenAPI
	}
	return identity.Kind
}

func defaultSpecFilename(specKind SpecKind, specFormat string) string {
	prefix := "openapi"
	if specKind.IsAsyncAPI() {
		prefix = "asyncapi"
	}
	if specFormat == "json" {
		return prefix + ".json"
	}
	return prefix + ".yaml"
}

func formatSpecLocation(specPath, specRoot string) string {
	if specPath == "" {
		return ""
	}
	loc := specPath
	if specRoot != "" && strings.HasPrefix(loc, specRoot) {
		loc = strings.TrimPrefix(loc, specRoot)
		loc = strings.TrimPrefix(loc, string(filepath.Separator))
	}
	return filepath.ToSlash(loc)
}

func (pp *PrintingPress) resolveOutputDir() (string, error) {
	if pp.resolvedOutputDir != "" {
		return pp.resolvedOutputDir, nil
	}
	if pp.config != nil && pp.config.OutputDir != "" {
		pp.resolvedOutputDir = pp.config.OutputDir
		return pp.resolvedOutputDir, nil
	}
	wd, err := os.Getwd()
	if err != nil {
		return "", fmt.Errorf("resolving working directory: %w", err)
	}
	pp.resolvedOutputDir = filepath.Join(wd, "api-docs")
	return pp.resolvedOutputDir, nil
}

func (pp *PrintingPress) resolveBasePath() (string, error) {
	if pp != nil && pp.config != nil && pp.config.BasePath != "" {
		return pp.config.BasePath, nil
	}
	if pp != nil && pp.config.readsNoFiles() {
		return "", nil
	}
	wd, err := os.Getwd()
	if err != nil {
		return "", fmt.Errorf("resolving working directory: %w", err)
	}
	return wd, nil
}

func (pp *PrintingPress) resolveConfiguredOutputDir() string {
	outputDir, err := pp.resolveOutputDir()
	if err != nil {
		return ""
	}
	return outputDir
}

func (pp *PrintingPress) sourceKind() string {
	if pp == nil {
		return ""
	}
	switch {
	case pp.source.drModel != nil:
		return sourceKindDrModel
	case pp.source.v3Model != nil:
		return sourceKindV3Model
	case pp.source.asyncDoc != nil:
		return sourceKindAsyncAPIDocument
	case len(pp.source.specBytes) > 0:
		identity, err := DetectSpecIdentity(pp.source.specBytes)
		if err == nil {
			switch {
			case identity.Kind.IsAsyncAPI():
				return sourceKindAsyncAPIBytes
			case identity.Kind.IsOpenAPI():
				return sourceKindOpenAPIBytes
			}
		}
		return sourceKindBytes
	default:
		return ""
	}
}

func (pp *PrintingPress) describeTitle() string {
	if pp == nil || pp.config == nil || pp.config.Title == "" {
		return ""
	}
	return pp.config.Title
}

func (pp *PrintingPress) buildStatistics(job *jobState, written []string, buildDuration, generationDuration, totalDuration time.Duration) (*PressStatistics, error) {
	stats := &PressStatistics{
		ModelBuildDuration: buildDuration,
		GenerationDuration: generationDuration,
		TotalDuration:      totalDuration,
		FileSizes:          make(map[string]int64),
	}
	if job != nil {
		stats.JobID = job.ID
		stats.JobType = job.Type
	}
	if pp.site != nil {
		stats.Models = countSiteModels(pp.site)
		stats.Operations = len(pp.site.Operations) + len(pp.site.Webhooks)
		stats.ClassDiagrams = countClassDiagrams(pp.site)
		stats.DependencyGraphs = countDependencyGraphs(pp.site)
		stats.Warnings = append(stats.Warnings, pp.site.Warnings...)
	}

	outputDir := ""
	if pp.site != nil {
		outputDir = pp.site.OutputDir
	}
	files := outputTo(pp.config.Output)
	for _, path := range written {
		info, err := files.Stat(path)
		if err != nil {
			return nil, fmt.Errorf("stat written file %s: %w", path, err)
		}
		rel := path
		if outputDir != "" {
			if rp, err := filepath.Rel(outputDir, path); err == nil {
				rel = rp
			}
		}
		stats.FileSizes[rel] = info.Size()
		stats.BytesWritten += info.Size()
		stats.FilesWritten++
		switch filepath.Ext(path) {
		case ".html", ".md", ".txt":
			stats.Pages++
		}
	}
	return stats, nil
}

func countSiteModels(site *ppmodel.Site) int {
	total := 0
	for _, pages := range site.Models {
		total += len(pages)
	}
	return total
}

func countClassDiagrams(site *ppmodel.Site) int {
	total := 0
	for _, pages := range site.Models {
		for _, page := range pages {
			if page.MermaidDiagram != "" {
				total++
			}
			if page.AsyncAPI != nil {
				total += countMediaTypeDiagrams(page.AsyncAPI.Content)
			}
		}
	}
	for _, page := range site.Operations {
		if page == nil || page.RequestBody == nil {
			continue
		}
		total += countMediaTypeDiagrams(page.RequestBody.Content)
	}
	return total
}

func countMediaTypeDiagrams(content []*ppmodel.MediaTypeInfo) int {
	total := 0
	for _, mediaType := range content {
		if mediaType != nil && mediaType.MermaidDiagram != "" {
			total++
		}
	}
	return total
}

func countDependencyGraphs(site *ppmodel.Site) int {
	total := 0
	for _, pages := range site.Models {
		for _, page := range pages {
			if page.GraphJSON != "" {
				total++
			}
		}
	}
	return total
}
