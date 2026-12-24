// Copyright 2024-2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io
// SPDX-License-Identifier: Apache-2.0

package printingpress

import (
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	v3 "github.com/pb33f/doctor/model/high/v3"
	"github.com/pb33f/doctor/printingpress/internal/pppaths"
	ppmodel "github.com/pb33f/doctor/printingpress/model"
	"github.com/pb33f/doctor/printingpress/theme"
)

const (
	AggregateBuildModeFull  = "full"
	AggregateBuildModeFast  = "fast"
	AggregateBuildModeWatch = "watch"
)

// AggregatePathOverride maps a relative spec path or glob to an explicit value.
type AggregatePathOverride struct {
	Pattern string
	Value   string
}

// AggregateServiceIdentityConfig configures generic metadata-based service discovery.
type AggregateServiceIdentityConfig struct {
	MetadataPointers           []string
	StripPrefixes              []string
	StripSuffixes              []string
	PreferOpenAPISlug          bool
	MetadataOptionalForOpenAPI bool
}

// AggregateContractRoleRule assigns a contract role to matching specification paths.
type AggregateContractRoleRule struct {
	Pattern    string
	Role       string
	ContractID string
	Default    bool
}

// AggregatePrintingPressConfig configures repo-tree discovery and multi-spec output.
type AggregatePrintingPressConfig struct {
	Title                   string
	Description             string
	ScanRoot                string
	OutputDir               string
	BaseURL                 string
	AssetMode               string
	BuildMode               string
	DisableSkippedRendering bool
	IncludeSpec             bool
	Include                 []string
	IgnoreRules             []string
	NoiseSegments           []string
	ServiceOverrides        []AggregatePathOverride
	DisplayNameOverrides    []AggregatePathOverride
	VersionOverrides        []AggregatePathOverride
	ServiceIdentity         AggregateServiceIdentityConfig
	ContractRoles           []AggregateContractRoleRule
	StateNamespace          string
	StateSQLitePath         string
	StateStore              SpecStateStore
	EntryConfigFingerprint  string
	Logger                  *slog.Logger
	MaxPools                int
	WorkersPerPool          int
	Footer                  *ppmodel.FooterConfig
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
	// files are generated for each entry. A zero or negative value uses
	// DefaultLLMAggregateSpecSizeThresholdBytes.
	LLMAggregateSpecSizeThresholdBytes int64
	// LLMMaxAggregateFileBytes controls the target maximum size of sharded LLM
	// aggregate files for each entry. A zero or negative value uses
	// DefaultLLMMaxAggregateFileBytes.
	LLMMaxAggregateFileBytes int64
	// LLMGenerateMonoliths controls whether llms-full.txt, llms-operations.txt,
	// and llms-models.txt are generated for each entry. Supported values are
	// "auto", "always", and "never".
	LLMGenerateMonoliths string

	// SiteKind forces the directory build to be a docs site or a catalog. Empty
	// lets the build decide: a directory with no specs is a docs site.
	SiteKind ppmodel.SiteKind
	// URLs is how the site's own pages are written: SiteURLsDirectory
	// (guides/setup/index.html, served at guides/setup/) or SiteURLsFile
	// (guides/setup.html). Empty is directory for a docs site and file for a
	// catalog. API reference pages are not affected.
	URLs string
	// SiteURL is the site's public address, such as https://docs.example.com/.
	// With it, a build writes sitemap.xml and a canonical link on each of
	// the site's own pages. Empty writes neither.
	SiteURL string
	// GuidesFromDocsOnly limits the catalog and each API to guides under its docs/ directory.
	GuidesFromDocsOnly bool
	// Brand is the site's brand content (logo, favicon, header links).
	Brand *ppmodel.SiteBrand
	// Theme is the site theme: a built-in theme name or a theme folder.
	// Empty selects the default theme.
	Theme string
	// SiteLayouts is the site's own layouts folder, which wins over the
	// theme. Empty uses layouts/ under the scan root.
	SiteLayouts string
	// AppURL is the address of the product the docs describe. Shortcodes link
	// into it with AppLink (a Try it card's "open" action, for example).
	// Empty leaves those actions without a link.
	AppURL string
	// TryIt adds an interactive request editor to hosted OpenAPI operations. The default is off.
	TryIt bool
	// NavPath is the docs site's nav.yaml. Empty looks for docs/nav.yaml,
	// then nav.yaml, under the scan root.
	NavPath string

	// mockSeed is passed to every entry's mock generators (tests only).
	mockSeed int64
}

// AggregatePressStatistics reports the outcome of an aggregate print run.
type AggregatePressStatistics struct {
	BuildMode          string
	Services           int
	Versions           int
	Specs              int
	ChangedSpecs       int
	PoolsUsed          int
	WorkersPerPool     int
	AvailableCores     int
	FilesWritten       int
	BytesWritten       int64
	FileSizes          map[string]int64
	Warnings           []*ppmodel.BuildWarning
	DiscoveryDuration  time.Duration
	GenerationDuration time.Duration
	TotalDuration      time.Duration
}

// SpecStateStore persists lightweight discovery/build state between runs.
type SpecStateStore interface {
	Load(namespace string) (map[string]*SpecStateRecord, error)
	Upsert(namespace string, records []*SpecStateRecord) error
	Delete(namespace string, paths []string) error
	Close() error
}

// SpecStateRecord stores one discovered root spec fingerprint and metadata.
type SpecStateRecord struct {
	RelativePath             string
	Hash                     string
	ConfigHash               string
	HTMLCompletionHash       string
	JSONCompletionHash       string
	LLMCompletionHash        string
	HTMLOutputSubdir         string
	JSONOutputSubdir         string
	LLMOutputSubdir          string
	MetadataConfigHash       string
	MetadataVersion          int
	SpecKind                 SpecKind
	Title                    string
	Summary                  string
	ContactName              string
	ContactEmail             string
	ServiceIdentityCandidate string
	ExternalRefs             []string
	MessageHrefs             map[string]string
	ServiceKey               string
	DisplayName              string
	Version                  string
	Format                   string
	OutputSubdir             string
	UpdatedAt                time.Time
}

// AggregatePrintingPress discovers and renders a multi-spec documentation catalog.
type AggregatePrintingPress struct {
	mu                      sync.Mutex
	config                  *AggregatePrintingPressConfig
	stateStore              SpecStateStore
	plan                    *aggregateBuildPlan
	catalog                 *ppmodel.CatalogSite
	developerMode           bool
	specLintResults         map[string][]*v3.RuleFunctionResult
	preflightBuildEntrySite func(*aggregateDiscoveredSpec, *ppmodel.CatalogSpecEntry) (*ppmodel.Site, error)
	beforeStageEntryOutput  func(string, aggregateOutputSelection) error
	beginEntryPromotion     func(string, string) (*aggregateEntryPromotion, error, error)
	cleanupPromotionBackup  func(string) error
	removeStagedOutput      func(string) error
	// theme is the loaded site theme.
	theme *theme.Stack
	// siteRoot owns implicit layouts and assets only for a docs site.
	siteRoot string
	// pageHrefs are the site's own pages by source file, set before the
	// site's pages are written. A layout's .Site.Link reads them.
	pageHrefs map[string]string
	// embedHashes captures the resolved multi-file specs consulted by guide embeds.
	embedHashes map[string]string
}

// CreateAggregatePrintingPressFromPath creates a multi-spec printing press rooted at scanRoot.
func CreateAggregatePrintingPressFromPath(scanRoot string, config *AggregatePrintingPressConfig) (*AggregatePrintingPress, error) {
	normalized, store, err := validateAndNormalizeAggregateConfig(scanRoot, config)
	if err != nil {
		return nil, err
	}
	return &AggregatePrintingPress{
		config:     normalized,
		stateStore: store,
	}, nil
}

// PressModel discovers specs, groups them into services and versions, and caches the catalog.
func (ap *AggregatePrintingPress) PressModel() (*ppmodel.CatalogSite, error) {
	ap.mu.Lock()
	defer ap.mu.Unlock()

	plan, err := ap.refreshPlanLocked(aggregatePlanIntent{})
	if err != nil {
		return nil, err
	}
	return plan.catalog, nil
}

func cloneAggregateConfig(config *AggregatePrintingPressConfig) *AggregatePrintingPressConfig {
	if config == nil {
		return nil
	}
	cloned := *config
	cloned.Include = append([]string(nil), config.Include...)
	cloned.IgnoreRules = append([]string(nil), config.IgnoreRules...)
	cloned.NoiseSegments = append([]string(nil), config.NoiseSegments...)
	cloned.ServiceOverrides = append([]AggregatePathOverride(nil), config.ServiceOverrides...)
	cloned.DisplayNameOverrides = append([]AggregatePathOverride(nil), config.DisplayNameOverrides...)
	cloned.VersionOverrides = append([]AggregatePathOverride(nil), config.VersionOverrides...)
	cloned.ServiceIdentity.MetadataPointers = append([]string(nil), config.ServiceIdentity.MetadataPointers...)
	cloned.ServiceIdentity.StripPrefixes = append([]string(nil), config.ServiceIdentity.StripPrefixes...)
	cloned.ServiceIdentity.StripSuffixes = append([]string(nil), config.ServiceIdentity.StripSuffixes...)
	cloned.ContractRoles = append([]AggregateContractRoleRule(nil), config.ContractRoles...)
	cloned.Footer = cloneFooterConfig(config.Footer)
	cloned.Brand = cloneSiteBrand(config.Brand)
	return &cloned
}

func validateAndNormalizeAggregateConfig(scanRoot string, config *AggregatePrintingPressConfig) (*AggregatePrintingPressConfig, SpecStateStore, error) {
	if config == nil {
		config = &AggregatePrintingPressConfig{}
	}
	normalized := cloneAggregateConfig(config)
	if normalized == nil {
		normalized = &AggregatePrintingPressConfig{}
	}
	if normalized.Logger == nil {
		normalized.Logger = slog.Default()
	}
	for _, pointer := range normalized.ServiceIdentity.MetadataPointers {
		if err := validateRFC6901JSONPointer(pointer); err != nil {
			return nil, nil, fmt.Errorf("printingpress: invalid service identity metadata pointer %q: %w", pointer, err)
		}
	}
	for idx := range normalized.ContractRoles {
		role := ppmodel.ContractRole(normalized.ContractRoles[idx].Role)
		if !role.IsKnown() {
			return nil, nil, fmt.Errorf("printingpress: invalid aggregate contract role %q", normalized.ContractRoles[idx].Role)
		}
	}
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
	llmOptions, err := resolveLLMOutputOptions(
		normalized.LLMAggregateSpecSizeThresholdBytes,
		normalized.LLMMaxAggregateFileBytes,
		normalized.LLMGenerateMonoliths,
	)
	if err != nil {
		return nil, nil, err
	}
	normalized.LLMAggregateSpecSizeThresholdBytes = llmOptions.AggregateSpecSizeThresholdBytes
	normalized.LLMMaxAggregateFileBytes = llmOptions.MaxAggregateFileBytes
	normalized.LLMGenerateMonoliths = llmOptions.GenerateMonoliths
	if normalized.MaxPools <= 0 {
		normalized.MaxPools = 3
	}
	availableCores := runtime.GOMAXPROCS(0)
	if availableCores < 1 {
		availableCores = 1
	}
	if normalized.MaxPools > availableCores {
		normalized.MaxPools = availableCores
	}
	if normalized.WorkersPerPool <= 0 {
		normalized.WorkersPerPool = max(1, availableCores/3)
	}
	if normalized.WorkersPerPool > availableCores {
		normalized.WorkersPerPool = availableCores
	}
	if normalized.BuildMode == "" {
		normalized.BuildMode = AggregateBuildModeFull
	}
	switch normalized.BuildMode {
	case AggregateBuildModeFull, AggregateBuildModeFast, AggregateBuildModeWatch:
	default:
		return nil, nil, fmt.Errorf("printingpress: invalid aggregate build mode %q", normalized.BuildMode)
	}
	switch normalized.AssetMode {
	case "", HTMLAssetModePortable:
		normalized.AssetMode = HTMLAssetModePortable
	case HTMLAssetModeServed:
	default:
		return nil, nil, fmt.Errorf("printingpress: invalid aggregate asset mode %q", normalized.AssetMode)
	}
	if normalized.URLs, err = normalizeSiteURLs(normalized.URLs); err != nil {
		return nil, nil, err
	}
	if normalized.SiteURL, err = normalizeSiteURL(normalized.SiteURL); err != nil {
		return nil, nil, err
	}

	root := scanRoot
	if root == "" {
		root = normalized.ScanRoot
	}
	if root == "" {
		wd, err := os.Getwd()
		if err != nil {
			return nil, nil, fmt.Errorf("printingpress: resolving scan root: %w", err)
		}
		root = wd
	}
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return nil, nil, fmt.Errorf("printingpress: resolving scan root: %w", err)
	}
	info, err := os.Stat(absRoot)
	if err != nil || !info.IsDir() {
		if err == nil {
			err = fmt.Errorf("not a directory")
		}
		return nil, nil, fmt.Errorf("printingpress: invalid scan root: %w", err)
	}
	normalized.ScanRoot = absRoot

	if normalized.OutputDir == "" {
		normalized.OutputDir = filepath.Join(absRoot, "api-docs")
	}
	normalized.OutputDir, err = filepath.Abs(normalized.OutputDir)
	if err != nil {
		return nil, nil, fmt.Errorf("printingpress: resolving output dir: %w", err)
	}
	if normalized.BaseURL != "" {
		normalized.BaseURL, err = resolveExplicitBaseURL(normalized.BaseURL)
		if err != nil {
			return nil, nil, err
		}
	}
	if len(normalized.NoiseSegments) == 0 {
		normalized.NoiseSegments = defaultAggregateNoiseSegments()
	}
	if normalized.StateNamespace == "" {
		normalized.StateNamespace = normalized.ScanRoot
	}

	store := normalized.StateStore
	if store == nil {
		sqlitePath := normalized.StateSQLitePath
		if sqlitePath == "" {
			sqlitePath = filepath.Join(normalized.OutputDir, pppaths.FileStateSQLite)
		}
		absSQLite, absErr := filepath.Abs(sqlitePath)
		if absErr != nil {
			return nil, nil, fmt.Errorf("printingpress: resolving sqlite state path: %w", absErr)
		}
		normalized.StateSQLitePath = absSQLite
		store, err = NewSQLiteSpecStateStore(absSQLite)
		if err != nil {
			return nil, nil, err
		}
	}
	return normalized, store, nil
}

func validateRFC6901JSONPointer(pointer string) error {
	if pointer == "" {
		return nil
	}
	if !strings.HasPrefix(pointer, "/") {
		return fmt.Errorf("must be empty or begin with /")
	}
	for _, token := range strings.Split(pointer[1:], "/") {
		for idx := 0; idx < len(token); idx++ {
			if token[idx] != '~' {
				continue
			}
			if idx+1 >= len(token) || (token[idx+1] != '0' && token[idx+1] != '1') {
				return fmt.Errorf("contains invalid ~ escape")
			}
			idx++
		}
	}
	return nil
}

func defaultAggregateNoiseSegments() []string {
	return []string{"spec", "specs", "src", "files", "file", "openapi", "api", "docs"}
}
