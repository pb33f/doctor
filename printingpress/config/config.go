// Copyright 2024-2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io
// SPDX-License-Identifier: Apache-2.0

package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"

	ppmodel "github.com/pb33f/doctor/printingpress/model"
	"github.com/pb33f/doctor/printingpress/theme"
	"github.com/pb33f/go-yaml"
)

type File struct {
	configDir     string
	Title         string         `mapstructure:"title" yaml:"title"`
	Description   string         `mapstructure:"description" yaml:"description"`
	Output        string         `mapstructure:"output" yaml:"output"`
	BaseURL       string         `mapstructure:"baseURL" yaml:"baseURL"`
	BasePath      string         `mapstructure:"basePath" yaml:"basePath"`
	Theme         string         `mapstructure:"theme" yaml:"theme"`
	NoLogo        bool           `mapstructure:"noLogo" yaml:"noLogo"`
	DisableExport bool           `mapstructure:"disableExport" yaml:"disableExport"`
	IncludeSpec   bool           `mapstructure:"includeSpec" yaml:"includeSpec"`
	NoHTML        bool           `mapstructure:"noHTML" yaml:"noHTML"`
	NoLLM         bool           `mapstructure:"noLLM" yaml:"noLLM"`
	NoJSON        bool           `mapstructure:"noJSON" yaml:"noJSON"`
	Publish       bool           `mapstructure:"publish" yaml:"publish"`
	Serve         bool           `mapstructure:"serve" yaml:"serve"`
	Debug         bool           `mapstructure:"debug" yaml:"debug"`
	Metrics       bool           `mapstructure:"metrics" yaml:"metrics"`
	Port          int            `mapstructure:"port" yaml:"port"`
	Scan          ScanConfig     `mapstructure:"scan" yaml:"scan"`
	Grouping      GroupingConfig `mapstructure:"grouping" yaml:"grouping"`
	Build         BuildConfig    `mapstructure:"build" yaml:"build"`
	State         StateConfig    `mapstructure:"state" yaml:"state"`
	Footer        FooterConfig   `mapstructure:"footer" yaml:"footer"`
	// Logo, Favicon and HeaderLinks are the site's brand content. They live
	// at the top level beside title and footer, and nowhere else.
	Logo        string             `mapstructure:"logo" yaml:"logo"`
	Favicon     string             `mapstructure:"favicon" yaml:"favicon"`
	HeaderLinks []HeaderLinkConfig `mapstructure:"headerLinks" yaml:"headerLinks"`
	// Site holds docs-site behaviour. Brand content never goes here.
	Site SiteConfig `mapstructure:"site" yaml:"site"`
}

// HeaderLinkConfig is one link in the site header.
type HeaderLinkConfig struct {
	Label string `mapstructure:"label" yaml:"label"`
	Href  string `mapstructure:"href" yaml:"href"`
}

// SiteBrand returns the brand content for a directory build, or nil when the
// config sets none.
func (c *File) SiteBrand() *ppmodel.SiteBrand {
	if c == nil {
		return nil
	}
	brand := &ppmodel.SiteBrand{
		Logo:    strings.TrimSpace(c.Logo),
		Favicon: strings.TrimSpace(c.Favicon),
	}
	for _, link := range c.HeaderLinks {
		label, href := strings.TrimSpace(link.Label), strings.TrimSpace(link.Href)
		if label == "" || href == "" {
			continue
		}
		brand.HeaderLinks = append(brand.HeaderLinks, &ppmodel.SiteHeaderLink{Label: label, Href: href})
	}
	if brand.Logo == "" && brand.Favicon == "" && len(brand.HeaderLinks) == 0 {
		return nil
	}
	return brand
}

// SiteConfig is the site: block. Each docs-site step adds its own fields.
type SiteConfig struct {
	// TryIt enables live requests from hosted OpenAPI pages. It defaults to false.
	TryIt bool `mapstructure:"tryIt" yaml:"tryIt"`
	// Mode is api, catalog or docs. Empty lets the build decide from the
	// input. The --mode flag overrides it.
	Mode string `mapstructure:"mode" yaml:"mode"`
	// Nav is the docs site nav.yaml. Empty looks for docs/nav.yaml, then
	// nav.yaml, under the scan root. Relative paths are relative to this file.
	Nav string `mapstructure:"nav" yaml:"nav"`
	// Theme is the site theme: a built-in theme name (pb33f, simple) or the
	// path to a theme folder, relative to this file.
	Theme string `mapstructure:"theme" yaml:"theme"`
	// Layouts is the site's own layouts folder, which wins over the theme.
	// Empty uses layouts/ beside the content.
	Layouts string `mapstructure:"layouts" yaml:"layouts"`
	// AppURL is the address of the product the docs describe. Shortcodes link
	// into it with AppLink (a Try it card's "open" action, for example).
	// Empty leaves those actions without a link.
	AppURL string `mapstructure:"appURL" yaml:"appURL"`
	// URLs is how the site's own pages are written: directory
	// (guides/setup/index.html, served at guides/setup/) or file
	// (guides/setup.html). Empty is directory for a docs site and file for
	// a catalog.
	URLs string `mapstructure:"urls" yaml:"urls"`
	// URL is the site's public address. With it, a build writes sitemap.xml
	// and canonical links.
	URL string `mapstructure:"url" yaml:"url"`
}

type ScanConfig struct {
	Root        string   `mapstructure:"root" yaml:"root"`
	Include     []string `mapstructure:"include" yaml:"include"`
	IgnoreRules []string `mapstructure:"ignoreRules" yaml:"ignoreRules"`
}

type GroupingConfig struct {
	NoiseSegments        []string              `mapstructure:"noiseSegments" yaml:"noiseSegments"`
	ServiceOverrides     []PathOverride        `mapstructure:"serviceOverrides" yaml:"serviceOverrides"`
	DisplayNameOverrides []PathOverride        `mapstructure:"displayNameOverrides" yaml:"displayNameOverrides"`
	VersionOverrides     []PathOverride        `mapstructure:"versionOverrides" yaml:"versionOverrides"`
	ServiceIdentity      ServiceIdentityConfig `mapstructure:"serviceIdentity" yaml:"serviceIdentity"`
	ContractRoles        []ContractRoleRule    `mapstructure:"contractRoles" yaml:"contractRoles"`
}

type ServiceIdentityConfig struct {
	MetadataPointers           []string `mapstructure:"metadataPointers" yaml:"metadataPointers"`
	StripPrefixes              []string `mapstructure:"stripPrefixes" yaml:"stripPrefixes"`
	StripSuffixes              []string `mapstructure:"stripSuffixes" yaml:"stripSuffixes"`
	PreferOpenAPISlug          bool     `mapstructure:"preferOpenAPISlug" yaml:"preferOpenAPISlug"`
	MetadataOptionalForOpenAPI bool     `mapstructure:"metadataOptionalForOpenAPI" yaml:"metadataOptionalForOpenAPI"`
}

type ContractRoleRule struct {
	Pattern    string `mapstructure:"pattern" yaml:"pattern"`
	Role       string `mapstructure:"role" yaml:"role"`
	ContractID string `mapstructure:"contractID" yaml:"contractID"`
	Default    bool   `mapstructure:"default" yaml:"default"`
}

type PathOverride struct {
	Pattern string `mapstructure:"pattern" yaml:"pattern"`
	Value   string `mapstructure:"value" yaml:"value"`
}

type BuildConfig struct {
	Mode                               string `mapstructure:"mode" yaml:"mode"`
	MaxPools                           int    `mapstructure:"maxPools" yaml:"maxPools"`
	WorkersPerPool                     int    `mapstructure:"workersPerPool" yaml:"workersPerPool"`
	MaxPatternRepeatBudget             int    `mapstructure:"maxPatternRepeatBudget" yaml:"maxPatternRepeatBudget"`
	MaxGeneratedStringBytes            int    `mapstructure:"maxGeneratedStringBytes" yaml:"maxGeneratedStringBytes"`
	MaxGeneratedMockBytes              int    `mapstructure:"maxGeneratedMockBytes" yaml:"maxGeneratedMockBytes"`
	LLMAggregateSpecSizeThresholdBytes int64  `mapstructure:"llmAggregateSpecSizeThresholdBytes" yaml:"llmAggregateSpecSizeThresholdBytes"`
	LLMMaxAggregateFileBytes           int64  `mapstructure:"llmMaxAggregateFileBytes" yaml:"llmMaxAggregateFileBytes"`
	LLMGenerateMonoliths               string `mapstructure:"llmGenerateMonoliths" yaml:"llmGenerateMonoliths"`
	DisableSkippedRendering            bool   `mapstructure:"disableSkippedRendering" yaml:"disableSkippedRendering"`
}

type StateConfig struct {
	Namespace string          `mapstructure:"namespace" yaml:"namespace"`
	SQLite    SQLiteStateFile `mapstructure:"sqlite" yaml:"sqlite"`
}

type SQLiteStateFile struct {
	Path string `mapstructure:"path" yaml:"path"`
}

type FooterConfig struct {
	Enabled   *bool  `mapstructure:"enabled" yaml:"enabled"`
	URL       string `mapstructure:"url" yaml:"url"`
	LinkTitle string `mapstructure:"linkTitle" yaml:"linkTitle"`
	Content   string `mapstructure:"content" yaml:"content"`
}

func Load(configPath, inputArg string) (*File, error) {
	resolvedPath := strings.TrimSpace(configPath)
	var err error
	if resolvedPath != "" {
		resolvedPath, err = ResolvePath(resolvedPath)
		if err != nil {
			return nil, err
		}
	} else {
		var ok bool
		resolvedPath, ok = Discover(AutoSearchPaths(inputArg))
		if !ok {
			return nil, nil
		}
	}

	data, err := os.ReadFile(resolvedPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) && strings.TrimSpace(configPath) == "" {
			return nil, nil
		}
		return nil, err
	}

	var fileConfig File
	if err := yaml.Unmarshal(data, &fileConfig); err != nil {
		return nil, err
	}
	if absPath, absErr := filepath.Abs(resolvedPath); absErr == nil {
		fileConfig.configDir = filepath.Dir(absPath)
	} else {
		fileConfig.configDir = filepath.Dir(resolvedPath)
	}
	fileConfig.ResolveRelativePaths()
	return &fileConfig, nil
}

func (c *File) ConfigDir() string {
	if c == nil {
		return ""
	}
	return c.configDir
}

func AutoSearchPaths(inputArg string) []string {
	paths := make([]string, 0, 2)
	if strings.TrimSpace(inputArg) == "" || IsRemoteInput(inputArg) {
		return []string{"."}
	}
	absPath, err := filepath.Abs(inputArg)
	if err != nil {
		return []string{"."}
	}
	info, err := os.Stat(absPath)
	if err != nil {
		return []string{"."}
	}
	if info.IsDir() {
		paths = append(paths, absPath)
	} else {
		paths = append(paths, filepath.Dir(absPath))
	}
	paths = append(paths, ".")
	return DedupeStrings(paths)
}

func Discover(searchPaths []string) (string, bool) {
	candidates := []string{"printing-press.yaml", "printing-press.yml"}
	for _, searchPath := range searchPaths {
		if strings.TrimSpace(searchPath) == "" {
			continue
		}
		for _, candidate := range candidates {
			fullPath := filepath.Join(searchPath, candidate)
			if info, err := os.Stat(fullPath); err == nil && !info.IsDir() {
				return fullPath, true
			}
		}
	}
	return "", false
}

func (c *File) ResolveRelativePaths() {
	if c == nil || c.configDir == "" {
		return
	}
	c.Output = ResolveRelativePath(c.configDir, c.Output)
	c.BasePath = ResolveRelativePath(c.configDir, c.BasePath)
	c.Scan.Root = ResolveRelativePath(c.configDir, c.Scan.Root)
	c.State.SQLite.Path = ResolveRelativePath(c.configDir, c.State.SQLite.Path)
	c.Site.Nav = ResolveRelativePath(c.configDir, c.Site.Nav)
	c.Site.Layouts = ResolveRelativePath(c.configDir, c.Site.Layouts)
	if isThemePath(c.Site.Theme) {
		c.Site.Theme = ResolveRelativePath(c.configDir, c.Site.Theme)
	}
}

// isThemePath reports whether a theme value is a folder path rather than a
// built-in theme name.
func isThemePath(raw string) bool {
	raw = strings.TrimSpace(raw)
	return raw != "" && !slices.Contains(theme.BuiltinNames(), raw)
}

func ResolveRelativePath(baseDir, raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" || filepath.IsAbs(raw) || strings.Contains(raw, "://") {
		return raw
	}
	return filepath.Join(baseDir, raw)
}

func ResolvePath(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.Contains(raw, "://") {
		return raw, nil
	}

	expanded := os.ExpandEnv(raw)
	if strings.HasPrefix(expanded, "~") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("resolve home directory: %w", err)
		}
		if expanded == "~" {
			expanded = home
		} else if strings.HasPrefix(expanded, "~/") || strings.HasPrefix(expanded, "~\\") {
			expanded = filepath.Join(home, expanded[2:])
		}
	}
	if filepath.IsAbs(expanded) {
		return filepath.Clean(expanded), nil
	}
	abs, err := filepath.Abs(expanded)
	if err != nil {
		return "", fmt.Errorf("resolve path: %w", err)
	}
	return abs, nil
}

func IsRemoteInput(raw string) bool {
	parsed, err := url.Parse(raw)
	if err != nil {
		return false
	}
	return (parsed.Scheme == "http" || parsed.Scheme == "https") && parsed.Host != ""
}

func DedupeStrings(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	result := make([]string, 0, len(values))
	for _, value := range values {
		cleaned := strings.TrimSpace(value)
		if cleaned == "" {
			continue
		}
		if _, ok := seen[cleaned]; ok {
			continue
		}
		seen[cleaned] = struct{}{}
		result = append(result, cleaned)
	}
	return result
}
