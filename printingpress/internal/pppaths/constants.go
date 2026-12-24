// Copyright 2024-2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io
// SPDX-License-Identifier: Apache-2.0

package pppaths

import (
	"path"
	"path/filepath"
	"strings"
)

const (
	ExtHTML     = ".html"
	ExtJSON     = ".json"
	ExtMarkdown = ".md"

	// DirStatic is the renderer's embedded shared-asset tree. Files under
	// DirStatic are global to a build (JS bundle, CSS, fonts, icons) and are
	// served by the host at a single URL prefix; they are never written per
	// artifact.
	DirStatic = "static"
	DirFonts  = "fonts"
	DirAssets = "assets"
	DirIcons  = "icons"

	DirOperations = "operations"
	DirModels     = "models"
	DirTags       = "tags"
	DirContent    = "content"
	DirServices   = "services"
	DirVersions   = "versions"
	DirSpecs      = "specs"
	DirSpec       = "spec"

	// DirData is the per-artifact namespace for hydration JSON. Everything
	// under DirData contains rendered spec content for the document and is
	// classified protected for private artifacts.
	DirData  = "data"
	DirPages = "pages"
	DirViz   = "viz"

	FileIndexHTML               = "index.html"
	FileGuidesHTML              = "guides.html"
	FileDiagnosticsHTML         = "diagnostics.html"
	FileIndexJSON               = "index.json"
	FileBundleJSON              = "bundle.json"
	FileManifestJSON            = "manifest.json"
	FileNavJSON                 = "nav.json"
	FileLLMIndex                = "llms.txt"
	FileLLMFull                 = "llms-full.txt"
	FileLLMOperations           = "llms-operations.txt"
	FileLLMModels               = "llms-models.txt"
	FileAgentsGuide             = "AGENTS.md"
	FileStateSQLite             = ".printingpress-state.db"
	FileCatalogContentStateJSON = ".printingpress-catalog-content.json"
	// FileCatalogAgentContentStateJSON lists the page.md files a directory
	// build wrote, so the next build removes those it no longer has.
	FileCatalogAgentContentStateJSON = ".printingpress-catalog-agent-content.json"

	FilePrintingPressCSS          = "printing-press.css"
	FileChromaCSS                 = "chroma.css"
	FilePrintingPressIndexCSS     = "printing-press-index.css"
	FilePrintingPressCatalogCSS   = "printing-press-catalog.css"
	FilePrintingPressOperationCSS = "printing-press-operation.css"
	FilePrintingPressModelCSS     = "printing-press-model.css"
	FilePrintingPressJS           = "printing-press.js"
	FilePrintingPressLiteJS       = "printing-press-lite.js"
	// FilePrintingPressIconsCSS draws every icon of the site and the theme
	// by name. A build writes it from the icon files it finds.
	FilePrintingPressIconsCSS = "pp-icons.css"
	// FilePrintingPressSiteCSS is the site's own stylesheet: the CSS files
	// in the site's assets/css folder, in one file, after the theme's.
	FilePrintingPressSiteCSS = "pp-site.css"

	// NavCacheBaseName is the basename (no extension) of the per-artifact
	// navigation/registry hydration asset; writeHydrationAsset appends .json
	// or .js based on the asset mode.
	NavCacheBaseName = "nav"

	DiagnosticsSlug = "diagnostics"
	OrphansJSONPath = "diagnostics-orphans.json"
)

// StaticAsset returns the path of a shared asset relative to the renderer's
// embedded static tree (e.g. "static/printing-press.js"). Hosts that mount the
// embedded FS at a public URL strip DirStatic when serving.
func StaticAsset(name string) string {
	return path.Join(DirStatic, name)
}

func StaticFontsDir() string {
	return path.Join(DirStatic, DirFonts)
}

// StaticIconsDir holds the Bootstrap icon files the components load by name.
func StaticIconsDir() string {
	return path.Join(DirStatic, DirIcons)
}

func StaticDirs() []string {
	return []string{DirStatic, StaticFontsDir(), StaticIconsDir()}
}

// NavCacheBase is the per-artifact path (no extension) for the navigation and
// schema-registry hydration asset. writeHydrationAsset appends .json or .js.
func NavCacheBase() string {
	return path.Join(DirData, NavCacheBaseName)
}

// PageDataDir is the per-artifact directory for page hydration JSON.
func PageDataDir() string {
	return path.Join(DirData, DirPages)
}

// PageVizDir is the per-artifact directory for visualization hydration JSON.
func PageVizDir() string {
	return path.Join(DirData, DirViz)
}

func OperationHTML(slug string) string {
	return path.Join(DirOperations, slug+ExtHTML)
}

func OperationJSON(slug string) string {
	return path.Join(DirOperations, slug+ExtJSON)
}

func OperationMarkdown(slug string) string {
	return path.Join(DirOperations, slug+ExtMarkdown)
}

func ModelsIndexHTML() string {
	return path.Join(DirModels, FileIndexHTML)
}

func GuidesIndexHTML() string {
	return FileGuidesHTML
}

func ModelTypeIndexHTML(typeSlug string) string {
	return path.Join(DirModels, typeSlug, FileIndexHTML)
}

func ModelHTML(typeSlug, slug string) string {
	return path.Join(DirModels, typeSlug, slug+ExtHTML)
}

func ModelJSON(typeSlug, slug string) string {
	return path.Join(DirModels, typeSlug, slug+ExtJSON)
}

func ModelMarkdown(typeSlug, slug string) string {
	return path.Join(DirModels, typeSlug, slug+ExtMarkdown)
}

func TagHTML(slug string) string {
	return path.Join(DirTags, slug+ExtHTML)
}

func ContentPageHTML(slugPath string) string {
	return path.Clean(slugPath) + ExtHTML
}

func ContentPageDataBase(slugPath string) string {
	return path.Join(PageDataDir(), DirContent, path.Clean(slugPath))
}

func ContentAsset(pageSlug, assetName string) string {
	return path.Join(DirAssets, "docs", path.Clean(pageSlug), assetName)
}

// IncludedSpec returns the generated path for an included source specification.
func IncludedSpec(fileName string) string {
	cleaned := strings.TrimPrefix(path.Clean("/"+filepath.ToSlash(fileName)), "/")
	return path.Join(DirSpec, cleaned)
}

func OperationPageDataBase(slug string) string {
	return path.Join(PageDataDir(), DirOperations, slug)
}

func RootPageDataBase() string {
	return path.Join(PageDataDir(), "root")
}

func DiagnosticsHTMLPath() string {
	return FileDiagnosticsHTML
}

func DiagnosticsPageDataBase() string {
	return path.Join(PageDataDir(), DiagnosticsSlug)
}

func ModelPageDataBase(typeSlug, slug string) string {
	return path.Join(PageDataDir(), DirModels, typeSlug, slug)
}

func ModelDiagramVizBase(typeSlug, slug string) string {
	return path.Join(PageVizDir(), DirModels, typeSlug, slug+"-diagram")
}

func ModelGraphVizBase(typeSlug, slug string) string {
	return path.Join(PageVizDir(), DirModels, typeSlug, slug+"-graph")
}

func AggregateServiceDir(serviceSlug string) string {
	return path.Join(DirServices, serviceSlug)
}

func AggregateServiceIndexHTML(serviceSlug string) string {
	return path.Join(AggregateServiceDir(serviceSlug), FileIndexHTML)
}

func AggregateServiceIndexJSON(serviceSlug string) string {
	return path.Join(AggregateServiceDir(serviceSlug), FileIndexJSON)
}

func AggregateServiceLLM(serviceSlug string) string {
	return path.Join(AggregateServiceDir(serviceSlug), FileLLMIndex)
}

func AggregateServiceVersionsDir(serviceSlug string) string {
	return path.Join(AggregateServiceDir(serviceSlug), DirVersions)
}

func AggregateServiceVersionsIndexHTML(serviceSlug string) string {
	return path.Join(AggregateServiceVersionsDir(serviceSlug), FileIndexHTML)
}

func AggregateServiceVersionsIndexJSON(serviceSlug string) string {
	return path.Join(AggregateServiceVersionsDir(serviceSlug), FileIndexJSON)
}

func AggregateVersionDir(serviceSlug, versionSlug string) string {
	return path.Join(AggregateServiceVersionsDir(serviceSlug), versionSlug)
}

func AggregateVersionIndexHTML(serviceSlug, versionSlug string) string {
	return path.Join(AggregateVersionDir(serviceSlug, versionSlug), FileIndexHTML)
}

func AggregateVersionIndexJSON(serviceSlug, versionSlug string) string {
	return path.Join(AggregateVersionDir(serviceSlug, versionSlug), FileIndexJSON)
}

func AggregateVersionLLM(serviceSlug, versionSlug string) string {
	return path.Join(AggregateVersionDir(serviceSlug, versionSlug), FileLLMIndex)
}

func AggregateSpecDir(serviceSlug, versionSlug, entrySlug string) string {
	return path.Join(AggregateVersionDir(serviceSlug, versionSlug), DirSpecs, entrySlug)
}

func AggregateSpecIndexHTML(serviceSlug, versionSlug, entrySlug string) string {
	return path.Join(AggregateSpecDir(serviceSlug, versionSlug, entrySlug), FileIndexHTML)
}

func AggregateSpecLLM(serviceSlug, versionSlug, entrySlug string) string {
	return path.Join(AggregateSpecDir(serviceSlug, versionSlug, entrySlug), FileLLMIndex)
}

func AggregateSpecAgentsGuide(serviceSlug, versionSlug, entrySlug string) string {
	return path.Join(AggregateSpecDir(serviceSlug, versionSlug, entrySlug), FileAgentsGuide)
}

// ContentPageDirectoryIndex is the slug of a page written as the index of a
// folder of its own name: "guides/setup" is "guides/setup/index", so the page
// is guides/setup/index.html and is served at guides/setup/.
func ContentPageDirectoryIndex(slugPath string) string {
	return path.Join(path.Clean(slugPath), strings.TrimSuffix(FileIndexHTML, ExtHTML))
}

// IsDirectoryIndex reports whether a page path is the index of its folder.
func IsDirectoryIndex(href string) bool {
	return href == FileIndexHTML || strings.HasSuffix(href, "/"+FileIndexHTML)
}

// DirectoryLink spells a link to a folder's index the way a web server
// answers it: "guides/index.html" is "guides/", "../index.html" is "../" and
// a bare "index.html" is "./". Any other link is returned as it is.
func DirectoryLink(href string) string {
	if href == FileIndexHTML {
		return "./"
	}
	if strings.HasSuffix(href, "/"+FileIndexHTML) {
		return strings.TrimSuffix(href, FileIndexHTML)
	}
	return href
}
