// Copyright 2024-2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io
// SPDX-License-Identifier: Apache-2.0

package model

import (
	"fmt"
	"strings"

	v3 "github.com/pb33f/doctor/model/high/v3"
	"github.com/pb33f/libopenapi/bundler"
)

// Site is the fully rendered mutable output from the PrintingPress.
//
// A Site returned by PressModel is the cached instance later reused by
// PrintHTML and PrintLLM, so caller mutations affect subsequent print output.
type Site struct {
	Root               *RootPage
	SpecKind           SpecKindValue `json:"specKind,omitempty"`
	SpecVersion        string        `json:"specVersion,omitempty"`
	Operations         []*OperationPage
	ContentPages       []*ContentPage
	Models             map[string][]*ModelPage // keyed by component type slug (e.g. "schemas")
	Webhooks           []*OperationPage
	Diagnostics        *DiagnosticsPage
	OrphanResults      []*v3.RuleFunctionResult `json:"-"`
	Embedded           bool                     `json:"embedded,omitempty"`
	DeveloperMode      bool                     `json:"developerMode,omitempty"`
	HostedDocumentID   string                   `json:"hostedDocumentId,omitempty"`
	DocsExpiresAt      string                   `json:"docsExpiresAt,omitempty"`
	ArchiveExportURL   string                   `json:"-"`
	NavTags            []*NavTag
	NavModelGroups     []*NavModelGroup
	NavWebhooks        []*NavOperation `json:"-"` // webhook nav entries
	Warnings           []*BuildWarning
	SpecFormat         string                          // "yaml" or "json" — the input spec format
	SchemaRegistry     map[string]*SchemaRegistryEntry `json:"-"` // keyed by "componentType/name"
	Lite               bool                            // when true, use lite JS bundle (no mermaid/explorer)
	NoMermaid          bool                            // when true, suppress inline mermaid rendering
	OutputDir          string                          `json:"-"` // default writer output directory from config
	BaseURL            string                          `json:"-"` // default HTML base URL from config
	AssetMode          string                          `json:"-"` // html hydration asset mode: portable or served
	SharedAssetBaseURL string                          `json:"-"` // when set, shared assets are referenced at this URL prefix and not copied into the artifact
	SourceSizeBytes    int64                           `json:"-"` // root source size used for large-spec LLM aggregate policy
	LLM                LLMOutputConfig                 `json:"-"` // resolved LLM writer policy
	Footer             *FooterConfig                   `json:"footer,omitempty"`
	Source             *SourceRef                      `json:"source,omitempty"`
	IncludedSpecs      []*IncludedSpecAsset            `json:"-"`
	HeaderContext      *SiteHeaderContext              `json:"headerContext,omitempty"`
	// DocsSite is the docs site the reference is part of, in a docs build.
	DocsSite *SiteDocsContext `json:"-"`
	// Theme is the theme selection: a built-in theme name or a theme folder.
	// Empty selects the default theme.
	Theme string `json:"-"`
	// SiteLayouts is the site's own layouts folder, which wins over the theme.
	SiteLayouts string `json:"-"`
	// AppURL is the address of the product the docs describe, for
	// shortcodes that link into it.
	AppURL string `json:"-"`
	// TryIt enables the live editor only on generated operation pages.
	TryIt bool `json:"-"`
}

// IncludedSpecAsset is a source specification file emitted with HTML docs.
type IncludedSpecAsset struct {
	Path string
	Data []byte
}

// ContentPage is a convention-discovered Markdown page rendered alongside the
// generated API reference.
type ContentPage struct {
	Title       string              `json:"title"`
	Label       string              `json:"label,omitempty"`
	Slug        string              `json:"slug"`
	Href        string              `json:"href"`
	Description string              `json:"description,omitempty"`
	SourcePath  string              `json:"-"`
	SourceDir   string              `json:"-"`
	SourceAlias []string            `json:"-"`
	Body        string              `json:"-"`
	BodyHTML    string              `json:"bodyHtml,omitempty"`
	Order       int                 `json:"order,omitempty"`
	Hidden      bool                `json:"hidden,omitempty"`
	Assets      []*ContentPageAsset `json:"-"`
	// Section is the folder the page sits in, relative to the docs folder.
	// Empty for a top-level page.
	Section string `json:"section,omitempty"`
	// DirectoryIndex marks a page written as the index of a folder of its
	// own name (guides/setup/index.html), so it is served at guides/setup/.
	DirectoryIndex bool `json:"-"`
	// SectionIndex marks a folder's _index.md: the landing page of Section.
	SectionIndex bool `json:"sectionIndex,omitempty"`
	// Tab names the top-level tab a section joins (from _index.md).
	Tab string `json:"tab,omitempty"`
	// Icon is a short icon name a theme may draw.
	Icon string `json:"icon,omitempty"`
	// SourceRelPath is the source file relative to its content folder.
	SourceRelPath string `json:"-"`
	// Audience says who the page is for: everyone, agents only or humans only.
	Audience ContentAudience `json:"audience,omitempty"`
	// MarkdownHref is the page.md file agents read. Empty for a humans-only page.
	MarkdownHref string `json:"markdownHref,omitempty"`
	// Markdown is the page.md text: the page as clean Markdown for agents.
	Markdown string `json:"-"`
	// Action is the one thing to do after reading the page, from front
	// matter. Nil when the page names none.
	Action *ContentPageAction `json:"action,omitempty"`
	// Params are the page's values for the theme, from front matter. The
	// engine reads none of them.
	Params map[string]string `json:"-"`
	// Layout names the page shell that draws the page, from front matter.
	// Empty for the theme's layout.html.
	Layout string `json:"-"`
}

// ContentPageAction is a page's action: a label and a link, as written. Href
// is a URL, or a route of the product the docs describe.
type ContentPageAction struct {
	Label string `json:"label"`
	Href  string `json:"href"`
	Icon  string `json:"icon,omitempty"`
}

// ContentAudience says who a content page or block is for. Audience controls
// presentation, not secrecy: every output is public.
type ContentAudience string

const (
	// ContentAudienceAll is the default: HTML for humans and page.md for agents.
	ContentAudienceAll ContentAudience = ""
	// ContentAudienceAgents writes only page.md and llms entries. No HTML.
	ContentAudienceAgents ContentAudience = "agents"
	// ContentAudienceHumans writes only HTML. No page.md.
	ContentAudienceHumans ContentAudience = "humans"
)

// ForAgents reports whether agents read it.
func (a ContentAudience) ForAgents() bool {
	return a != ContentAudienceHumans
}

// ForHumans reports whether humans read it.
func (a ContentAudience) ForHumans() bool {
	return a != ContentAudienceAgents
}

// ContentPageAsset is a local or remote image copied into the generated docs.
type ContentPageAsset struct {
	// Audience records which rendered variants actually use the file.
	Audience   ContentAudience `json:"-"`
	Href       string          `json:"href"`
	SourcePath string          `json:"-"`
	Data       []byte          `json:"-"`
}

// LLMOutputConfig controls LLM-oriented aggregate text artifacts for a site.
type LLMOutputConfig struct {
	AggregateSpecSizeThresholdBytes int64
	MaxAggregateFileBytes           int64
	GenerateMonoliths               string
}

// FooterConfig controls the optional pb33f footer rendered at the bottom of
// each generated HTML content page.
type FooterConfig struct {
	Disabled  bool   `json:"disabled,omitempty"`
	URL       string `json:"url,omitempty"`
	LinkTitle string `json:"linkTitle,omitempty"`
	Build     string `json:"build,omitempty"`
}

// ViolationCounts groups lint results by the severities rendered by developer mode.
type ViolationCounts struct {
	Errors int `json:"errors"`
	Warns  int `json:"warns"`
	Infos  int `json:"infos"`
}

// Total returns the sum of all visible violation severities.
func (c ViolationCounts) Total() int {
	return c.Errors + c.Warns + c.Infos
}

// PageProblem matches cowboy-components' Problem wire shape. PageHref,
// PageTitle, and SliceKey are printing-press metadata copied into hydration
// side-channel maps because Problem.reconstruct preserves only known fields.
type PageProblem struct {
	Category        string `json:"category"`
	JSONPath        string `json:"jsonPath"`
	EndColumn       int    `json:"endColumn"`
	EndLineNumber   int    `json:"endLineNumber"`
	Message         string `json:"message"`
	Severity        int    `json:"severity"`
	StartColumn     int    `json:"startColumn"`
	StartLineNumber int    `json:"startLineNumber"`
	Source          string `json:"source"`
	ID              string `json:"id"`
	SourceLocation  string `json:"sourceLocation"`
	PageHref        string `json:"pageHref,omitempty"`
	PageTitle       string `json:"pageTitle,omitempty"`
	PageKind        string `json:"pageKind,omitempty"`
	PageMethod      string `json:"pageMethod,omitempty"`
	PagePath        string `json:"pagePath,omitempty"`
	PageOperationID string `json:"pageOperationId,omitempty"`
	PageComponent   string `json:"pageComponent,omitempty"`
	SliceKey        string `json:"sliceKey,omitempty"`
}

// DiagnosticsPage is the top-level developer-mode problem index.
type DiagnosticsPage struct {
	Title       string          `json:"title"`
	Slug        string          `json:"slug"`
	SpecKind    SpecKindValue   `json:"specKind,omitempty"`
	SpecLabel   string          `json:"specLabel,omitempty"`
	SiteCounts  ViolationCounts `json:"siteCounts"`
	Problems    []*PageProblem  `json:"problems"`
	OrphanCount int             `json:"orphanCount"`
}

// YamlSlice contains a bounded source excerpt for a problem drawer.
type YamlSlice struct {
	Key          string `json:"key"`
	File         string `json:"file"`
	FirstLine    int    `json:"firstLine"`
	Source       string `json:"source,omitempty"`
	LastLine     int    `json:"-"`
	ResolvedFile string `json:"-"`
}

// SchemaRegistryEntry holds the data needed for hover popovers on $ref links.
type SchemaRegistryEntry struct {
	Name          string `json:"name"`
	ComponentType string `json:"componentType"`
	Description   string `json:"description,omitempty"`
	SchemaJSON    string `json:"schemaJson"`
	MockJSON      string `json:"mockJson,omitempty"`
}

// RootPage is the landing page data for the generated documentation.
type RootPage struct {
	SpecKind           SpecKindValue `json:"specKind,omitempty"`
	SpecVersion        string        `json:"specVersion,omitempty"`
	Title              string
	Description        string
	DescHTML           string
	Version            string
	Contact            *ContactInfo
	License            *LicenseInfo
	Servers            []*ServerInfo
	Security           []*SecurityRequirement
	SecurityGroups     []*SecurityRequirementGroup `json:"securityGroups,omitempty"`
	ExternalDoc        *ExternalDocInfo
	TagTree            []*NavTag
	UntaggedOperations []*NavOperation
	Webhooks           []*NavOperation
	Warnings           []*BuildWarning
	Source             *SourceRef `json:"source,omitempty"`
	Counts             ViolationCounts
	Problems           []*PageProblem
	Slices             map[string]*YamlSlice
}

// SourceRef points back to the originating specification file for a rendered page or object.
type SourceRef struct {
	Path        string `json:"path,omitempty"`
	Line        int    `json:"line,omitempty"`
	Href        string `json:"href,omitempty"`
	LinkEnabled bool   `json:"-"`
}

// ContactInfo holds API contact metadata.
type ContactInfo struct {
	Name  string `json:"name,omitempty"`
	URL   string `json:"url,omitempty"`
	Email string `json:"email,omitempty"`
}

// LicenseInfo holds API license metadata.
type LicenseInfo struct {
	Name string
	URL  string
}

// ServerInfo holds server endpoint data.
type ServerInfo struct {
	URL         string
	Description string
	Variables   []*ServerVariableInfo `json:"variables,omitempty"`
}

// ServerVariableInfo holds a single server variable definition.
type ServerVariableInfo struct {
	Name        string   `json:"name"`
	Default     string   `json:"default,omitempty"`
	Enum        []string `json:"enum,omitempty"`
	Description string   `json:"description,omitempty"`
}

// ExternalDocInfo holds external documentation reference.
type ExternalDocInfo struct {
	URL         string
	Description string
}

// NavTag represents a tag node in the hierarchical navigation tree.
type NavTag struct {
	Name        string           `json:"name"`
	Protocol    string           `json:"protocol,omitempty"`
	Protocols   []string         `json:"protocols,omitempty"`
	Summary     string           `json:"summary"`
	Slug        string           `json:"slug"`
	Description string           `json:"description,omitempty"`
	DescHTML    string           `json:"-"`
	Children    []*NavTag        `json:"children"`
	Operations  []*NavOperation  `json:"operations"`
	IsNavOnly   bool             `json:"isNavOnly"` // kind: nav (grouping node with no direct operations)
	Counts      *ViolationCounts `json:"counts,omitempty"`
}

// DisplayName returns Summary if set, otherwise Name.
func (t *NavTag) DisplayName() string {
	if t.Summary != "" {
		return t.Summary
	}
	return t.Name
}

// NavOperation is a lightweight reference to an operation for navigation.
type NavOperation struct {
	SpecKind    SpecKindValue    `json:"specKind,omitempty"`
	Method      string           `json:"method"`
	Path        string           `json:"path"`
	OperationID string           `json:"operationId"`
	Summary     string           `json:"summary"`
	Slug        string           `json:"slug"`
	Deprecated  bool             `json:"deprecated"`
	Protocols   []string         `json:"protocols,omitempty"`
	Counts      *ViolationCounts `json:"counts,omitempty"`
}

// NavModelGroup is a group of models of the same component type for navigation.
type NavModelGroup struct {
	Name     string      `json:"name"`
	TypeSlug string      `json:"typeSlug"`
	Models   []*NavModel `json:"models"`
	// Tags groups Models by the tags of the operations that use them, in the
	// operation tag tree's order. It is empty when the API has no tags.
	Tags         []*NavModelTag   `json:"tags,omitempty"`
	CardMinWidth int              `json:"cardMinWidth,omitempty"`
	Counts       *ViolationCounts `json:"counts,omitempty"`
}

func (g *NavModelGroup) CardGridStyle() string {
	if g == nil || g.CardMinWidth <= 0 {
		return ""
	}
	return fmt.Sprintf("--pp-model-card-min: %dpx;", g.CardMinWidth)
}

// NavModelTag is one tag in a model group's tag tree: the models that sit
// under that tag, and the child tags that hold models.
type NavModelTag struct {
	Name     string         `json:"name"`
	Summary  string         `json:"summary,omitempty"`
	Slug     string         `json:"slug"`
	Children []*NavModelTag `json:"children,omitempty"`
	Models   []*NavModel    `json:"models,omitempty"`
}

// DisplayName returns Summary if set, otherwise Name.
func (t *NavModelTag) DisplayName() string {
	if t.Summary != "" {
		return t.Summary
	}
	return t.Name
}

// NavModel is a lightweight reference to a model for navigation.
type NavModel struct {
	SpecKind    SpecKindValue    `json:"specKind,omitempty"`
	Name        string           `json:"name"`
	Slug        string           `json:"slug"`
	TypeSlug    string           `json:"typeSlug"`
	Description string           `json:"description,omitempty"`
	Protocol    string           `json:"protocol,omitempty"`
	Protocols   []string         `json:"protocols,omitempty"`
	Counts      *ViolationCounts `json:"counts,omitempty"`
}

// OperationPage is the full data for rendering an operation detail page.
type OperationPage struct {
	SpecKind              SpecKindValue `json:"specKind,omitempty"`
	SpecVersion           string        `json:"specVersion,omitempty"`
	Method                string
	Path                  string
	OperationID           string
	Summary               string
	Description           string
	DescHTML              string
	Tags                  []string
	TagPath               []string // hierarchical tag path from root to leaf (summaries)
	TagSlugs              []string // parallel to TagPath: slug for each tag's index page
	Deprecated            bool
	Slug                  string
	Parameters            []*ParameterInfo
	ParametersJSON        string `json:"-"` // Deprecated: Use Parameters directly. This field is no longer populated.
	RequestBody           *RequestBodyInfo
	Responses             []*ResponseInfo
	ResponsesJSON         string `json:"-"` // Deprecated: Use Responses directly. This field is no longer populated.
	CommonHeaders         []*HeaderInfo
	CommonHeadersJSON     string `json:"-"` // Deprecated: Use CommonHeaders directly. This field is no longer populated.
	Security              []*SecurityRequirement
	SecurityGroups        []*SecurityRequirementGroup `json:"securityGroups,omitempty"`
	HasSecurityOverride   bool                        `json:"-"`
	Servers               []*ServerInfo
	ExternalDoc           *ExternalDocInfo
	CurlJSON              string            `json:"curlJson,omitempty"`
	CodeSamples           []*CodeSample     `json:"codeSamples,omitempty"`
	Extensions            []*ExtensionEntry `json:"extensions,omitempty"`
	ExtensionsJSON        string            `json:"-"` // pre-serialized for Lit component
	PathExtensions        []*ExtensionEntry `json:"pathExtensions,omitempty"`
	PathExtensionsJSON    string            `json:"-"`
	Callbacks             []*CallbackInfo   `json:"callbacks,omitempty"`
	CallbacksJSON         string            `json:"-"` // Deprecated: Use Callbacks directly. This field is no longer populated.
	SchemaJSON            string            // full operation rendered as JSON for cowboy-components
	SchemaHighlightedHTML string            `json:"-"` // chroma output, for the page template
	RawYAML               string            `json:"-"` // re-rendered YAML from Render(), for raw viewer
	SourceLine            int               `json:"-"` // 1-based YAML line number of the operation
	Location              string            `json:"-"` // source file path for multi-file specs
	Source                *SourceRef        `json:"source,omitempty"`
	CrossRefs             *OperationCrossRefs
	Counts                ViolationCounts
	Problems              []*PageProblem
	Slices                map[string]*YamlSlice
	AsyncAPI              *AsyncAPIOperationInfo `json:"asyncapi,omitempty"`
	Content               *OperationContent      `json:"-"` // server-written content sections, for the page template
}

// OperationContent is the markup the server writes for the content sections
// of an operation page. An empty field means the section draws nothing.
type OperationContent struct {
	// TryItJSON contains request inputs for the opt-in editor.
	TryItJSON             string
	RequestBody           string
	RequestBodyExtensions string
	Responses             string
	Parameters            string
	Curl                  string
	Callbacks             string
	Extensions            string
	PathExtensions        string
}

// OperationCrossRefs holds cross-reference information for an operation.
type OperationCrossRefs struct {
	ReferencesModels []*ComponentRef `json:"referencesModels,omitempty"` // components this operation uses
}

// AsyncAPIOperationInfo holds AsyncAPI-specific operation context.
type AsyncAPIOperationInfo struct {
	Action     string                `json:"action,omitempty"`
	Channel    *AsyncAPIChannelRef   `json:"channel,omitempty"`
	Messages   []*AsyncAPIMessageRef `json:"messages,omitempty"`
	Reply      *AsyncAPIReplyInfo    `json:"reply,omitempty"`
	Bindings   []string              `json:"bindings,omitempty"`
	Traits     []string              `json:"traits,omitempty"`
	Extensions []*ExtensionEntry     `json:"extensions,omitempty"`
}

// AsyncAPIChannelRef identifies an AsyncAPI channel rendered or referenced by a page.
type AsyncAPIChannelRef struct {
	Name    string `json:"name,omitempty"`
	Address string `json:"address,omitempty"`
	Slug    string `json:"slug,omitempty"`
	Href    string `json:"href,omitempty"`
}

// AsyncAPIMessageRef identifies an AsyncAPI message rendered or referenced by a page.
type AsyncAPIMessageRef struct {
	Name        string `json:"name,omitempty"`
	Title       string `json:"title,omitempty"`
	Summary     string `json:"summary,omitempty"`
	Slug        string `json:"slug,omitempty"`
	Href        string `json:"href,omitempty"`
	ContentType string `json:"contentType,omitempty"`
	Reference   string `json:"-"`
}

// AsyncAPIReplyInfo holds AsyncAPI operation reply context.
type AsyncAPIReplyInfo struct {
	Ref      *ComponentLink        `json:"ref,omitempty"`
	Channel  *AsyncAPIChannelRef   `json:"channel,omitempty"`
	Messages []*AsyncAPIMessageRef `json:"messages,omitempty"`
	Address  string                `json:"address,omitempty"`
}

// AsyncAPIModelInfo holds AsyncAPI-specific metadata for model pages.
type AsyncAPIModelInfo struct {
	Kind        string                    `json:"kind,omitempty"`
	Address     string                    `json:"address,omitempty"`
	Protocol    string                    `json:"protocol,omitempty"`
	ContentType string                    `json:"contentType,omitempty"`
	Messages    []*AsyncAPIMessageRef     `json:"messages,omitempty"`
	Channel     *AsyncAPIChannelRef       `json:"channel,omitempty"`
	Content     []*MediaTypeInfo          `json:"content,omitempty"`
	ContentHTML string                    `json:"-"` // the server-written pp-media-type-selector of a message
	Schemas     []*AsyncAPISchemaSurface  `json:"schemas,omitempty"`
	Bindings    []string                  `json:"bindings,omitempty"`
	Examples    []*AsyncAPIMessageExample `json:"examples,omitempty"`
}

// AsyncAPISchemaSurface describes a payload or headers schema rendered on an AsyncAPI page.
type AsyncAPISchemaSurface struct {
	Name       string         `json:"name,omitempty"`
	Role       string         `json:"role,omitempty"`
	SchemaJSON string         `json:"schemaJson,omitempty"`
	MockJSON   string         `json:"mockJson,omitempty"`
	Ref        *ComponentLink `json:"ref,omitempty"`
}

// AsyncAPIMessageExample holds AsyncAPI message-example payload/header data.
type AsyncAPIMessageExample struct {
	Name    string `json:"name,omitempty"`
	Summary string `json:"summary,omitempty"`
	Payload string `json:"payload,omitempty"`
	Headers string `json:"headers,omitempty"`
}

// ParameterInfo holds operation parameter data.
type ParameterInfo struct {
	// Style and Explode retain the resolved OpenAPI serialization settings.
	Style            string            `json:"-"`
	Explode          *bool             `json:"-"`
	Name             string            `json:"name"`
	In               string            `json:"in"`
	Description      string            `json:"description"`
	Required         bool              `json:"required"`
	Deprecated       bool              `json:"deprecated"`
	SchemaJSON       string            `json:"schemaJson"`
	MockJSON         string            `json:"mockJson,omitempty"`
	Examples         map[string]string `json:"examples,omitempty"`
	ExternalExamples map[string]string `json:"externalExamples,omitempty"` // URLs only; never request payloads.
	Ref              *ComponentLink    `json:"ref,omitempty"`
	RawJSON          string            `json:"rawJson,omitempty"`
	RawYAML          string            `json:"rawYaml,omitempty"`
	SourceLine       int               `json:"sourceLine,omitempty"`
	Location         string            `json:"location,omitempty"`
	Source           *SourceRef        `json:"source,omitempty"`
	Extensions       []*ExtensionEntry `json:"extensions,omitempty"`
}

// RequestBodyInfo holds request body data.
type RequestBodyInfo struct {
	Description    string            `json:"description,omitempty"`
	DescHTML       string            `json:"descHtml,omitempty"`
	Required       bool              `json:"required,omitempty"`
	Content        []*MediaTypeInfo  `json:"content,omitempty"`
	Ref            *ComponentLink    `json:"ref,omitempty"`
	Refs           []*ComponentLink  `json:"refs,omitempty"`
	RawJSON        string            `json:"rawJson,omitempty"`
	RawYAML        string            `json:"rawYaml,omitempty"`
	SourceLine     int               `json:"sourceLine,omitempty"`
	Location       string            `json:"location,omitempty"`
	Source         *SourceRef        `json:"source,omitempty"`
	Extensions     []*ExtensionEntry `json:"extensions,omitempty"`
	ExtensionsJSON string            `json:"-"`
}

// MediaTypeName returns the lowercase media type without parameters for
// comparison. Keep the original spelling and parameters in HTTP headers.
func MediaTypeName(mediaType string) string {
	kind, _, _ := strings.Cut(mediaType, ";")
	return strings.ToLower(strings.TrimSpace(kind))
}

// MediaTypeInfo holds a single media type entry.
type MediaTypeInfo struct {
	MediaType             string            `json:"mediaType"`
	SchemaJSON            string            `json:"schemaJson"`
	SchemaHighlightedHTML string            `json:"-"` // chroma output, for the page template
	MermaidDiagram        string            `json:"mermaidDiagram,omitempty"`
	ClassDiagram          *ClassDiagram     `json:"classDiagram,omitempty"` // the same diagram as data, for the card renderer
	SchemaFormat          string            `json:"schemaFormat,omitempty"`
	RawSchemaJSON         string            `json:"rawSchemaJson,omitempty"`
	RawSchemaYAML         string            `json:"rawSchemaYaml,omitempty"`
	MockJSON              string            `json:"mockJson,omitempty"`
	MockYAML              string            `json:"mockYaml,omitempty"`
	MockXML               string            `json:"mockXml,omitempty"`
	Examples              map[string]string `json:"examples,omitempty"`
	ExternalExamples      map[string]string `json:"externalExamples,omitempty"` // URLs only; never request payloads.
	SchemaRef             *ComponentLink    `json:"schemaRef,omitempty"`
	IsArray               bool              `json:"isArray,omitempty"`
	ItemsRef              *ComponentLink    `json:"itemsRef,omitempty"`
	ItemsSchemaJSON       string            `json:"itemsSchemaJson,omitempty"`
	Extensions            []*ExtensionEntry `json:"extensions,omitempty"`
}

// ResponseInfo holds a single response entry.
type ResponseInfo struct {
	StatusCode  string            `json:"statusCode"`
	Description string            `json:"description"`
	DescHTML    string            `json:"descHtml,omitempty"`
	Content     []*MediaTypeInfo  `json:"content,omitempty"`
	Headers     []*HeaderInfo     `json:"headers,omitempty"`
	Links       []*LinkInfo       `json:"links,omitempty"`
	Ref         *ComponentLink    `json:"ref,omitempty"`
	RawJSON     string            `json:"rawJson,omitempty"`
	RawYAML     string            `json:"rawYaml,omitempty"`
	SourceLine  int               `json:"sourceLine,omitempty"`
	Location    string            `json:"location,omitempty"`
	Source      *SourceRef        `json:"source,omitempty"`
	Extensions  []*ExtensionEntry `json:"extensions,omitempty"`
}

// LinkInfo holds a single response link entry.
type LinkInfo struct {
	Name          string         `json:"name"`
	OperationId   string         `json:"operationId,omitempty"`
	OperationSlug string         `json:"operationSlug,omitempty"`
	OperationRef  string         `json:"operationRef,omitempty"`
	Description   string         `json:"description,omitempty"`
	Ref           *ComponentLink `json:"ref,omitempty"`
}

// CallbackInfo holds a single named callback with its expression operations.
type CallbackInfo struct {
	Name       string                   `json:"name"`
	Ref        *ComponentLink           `json:"ref,omitempty"`
	Operations []*CallbackOperationInfo `json:"operations"`
}

// CallbackOperationInfo holds one operation within a callback expression.
type CallbackOperationInfo struct {
	Expression  string           `json:"expression"`
	Method      string           `json:"method"`
	Description string           `json:"description,omitempty"`
	DescHTML    string           `json:"descHtml,omitempty"`
	RequestBody *RequestBodyInfo `json:"requestBody,omitempty"`
	Responses   []*ResponseInfo  `json:"responses,omitempty"`
}

// HeaderInfo holds a single response header entry.
type HeaderInfo struct {
	Name        string            `json:"name"`
	Description string            `json:"description,omitempty"`
	SchemaType  string            `json:"schemaType,omitempty"`
	Ref         *ComponentLink    `json:"ref,omitempty"`
	Example     string            `json:"example,omitempty"`
	Minimum     *float64          `json:"minimum,omitempty"`
	Maximum     *float64          `json:"maximum,omitempty"`
	Default     string            `json:"default,omitempty"`
	Enum        []string          `json:"enum,omitempty"`
	Pattern     string            `json:"pattern,omitempty"`
	Extensions  []*ExtensionEntry `json:"extensions,omitempty"`
}

// ModelPage is the full data for rendering a component detail page.
type ModelPage struct {
	SpecKind                 SpecKindValue `json:"specKind,omitempty"`
	SpecVersion              string        `json:"specVersion,omitempty"`
	Reference                string        `json:"-"`
	Name                     string
	ComponentType            string // "schemas", "responses", "parameters", etc.
	TypeSlug                 string // URL path segment for the component type
	Slug                     string
	Description              string
	DescHTML                 string
	SchemaJSON               string // JSON representation for cowboy-components rendering
	SchemaHighlightedHTML    string `json:"-"` // chroma output, for the page template
	ContentHTML              string `json:"-"` // the server-written content of pp-model-page, when it writes this shape
	ContentWritten           bool   `json:"-"` // the server wrote the content (it may draw nothing)
	SecuritySchemeHTML       string `json:"-"` // the server-written pp-security-scheme, for a security scheme page
	ExtensionsHTML           string `json:"-"` // the server-written pp-extensions of the model
	CrossRefsHTML            string `json:"-"` // the server-written pp-cross-refs
	RawYAML                  string `json:"-"` // re-rendered YAML from Render(), for raw viewer
	SchemaRawYAML            string `json:"-"` // schema-only YAML for inline viewer (parameters, headers)
	SchemaRawJSON            string `json:"-"` // schema-only JSON for inline viewer (parameters, headers)
	SchemaStartLine          int    `json:"-"` // 1-based source line where schema content begins (parameters, headers)
	MockJSON                 string
	Examples                 map[string]string
	ExamplesJSON             string // pre-serialized for Lit component
	Origin                   *bundler.ComponentOrigin
	Source                   *SourceRef `json:"source,omitempty"`
	Extensions               []*ExtensionEntry
	ExtensionsJSON           string `json:"-"`
	CrossRefs                *ModelCrossRefs
	CrossRefsJSON            string        `json:"-"`
	MermaidDiagram           string        `json:"-"` // mermaid class diagram DSL; empty if no relationships
	ClassDiagram             *ClassDiagram `json:"-"` // the same diagram as data, for the card renderer
	GraphJSON                string        `json:"-"` // pre-filtered dependency subgraph for explorer
	GraphNodeID              string        `json:"-"` // exact JSONPath node ID for POV focus
	LayoutMode               string        `json:"-"` // simple, stacked, or split
	EstimatedBodyHeight      int           `json:"-"`
	EstimatedSplitHeight     int           `json:"-"`
	EstimatedCrossRefsHeight int           `json:"-"`
	PropertyCount            int           `json:"-"`
	RequiredCount            int           `json:"-"`
	HasExamplePayload        bool          `json:"-"`
	Counts                   ViolationCounts
	Problems                 []*PageProblem
	Slices                   map[string]*YamlSlice
	AsyncAPI                 *AsyncAPIModelInfo `json:"asyncapi,omitempty"`
}

// ModelCrossRefs holds cross-reference information for a model.
type ModelCrossRefs struct {
	UsedByOperations []*OperationRef `json:"usedByOperations,omitempty"`
	UsedByModels     []*ComponentRef `json:"usedByModels,omitempty"`
	UsesModels       []*ComponentRef `json:"usesModels,omitempty"`
}

// OperationRef is a lightweight reference to an operation from a cross-ref.
type OperationRef struct {
	Method      string `json:"method"`
	Path        string `json:"path"`
	Slug        string `json:"slug"`
	OperationID string `json:"operationId,omitempty"`
}

// ComponentRef is a lightweight reference to a component from a cross-ref.
type ComponentRef struct {
	Name          string `json:"name"`
	ComponentType string `json:"componentType"`
	TypeSlug      string `json:"typeSlug"` // URL path segment: "request-bodies", "path-items", etc.
	Slug          string `json:"slug"`
}

// ComponentLink represents a resolved $ref to a component model page.
type ComponentLink struct {
	Name          string `json:"name"`           // original component name
	ComponentType string `json:"componentType"`  // ref segment e.g. "responses"
	TypeSlug      string `json:"typeSlug"`       // URL segment e.g. "responses", "request-bodies"
	Slug          string `json:"slug"`           // URL-safe slug for the model page
	Href          string `json:"href,omitempty"` // optional direct page href for aggregate cross-contract links
	Reference     string `json:"-"`
}

// CurlVariant holds a single generated cURL command plus selection metadata.
type CurlVariant struct {
	Label             string `json:"label"`
	ServerURL         string `json:"serverUrl"`
	ServerDescription string `json:"serverDescription,omitempty"`
	SecurityLabel     string `json:"securityLabel,omitempty"`
	Command           string `json:"command"`
}

// CodeSample holds a first-class operation code sample from x-codeSamples.
type CodeSample struct {
	Lang            string `json:"lang,omitempty"`
	Label           string `json:"label,omitempty"`
	Source          string `json:"source"`
	SourceRef       string `json:"sourceRef,omitempty"`
	HighlightedHTML string `json:"-"`
}

// DisplayLabel returns the primary user-facing sample name, preferring lang over label.
func (c *CodeSample) DisplayLabel(index int) string {
	if c != nil {
		if lang := codeSampleInlineText(c.Lang); lang != "" {
			return lang
		}
		if label := codeSampleInlineText(c.Label); label != "" {
			return label
		}
	}
	return fmt.Sprintf("Sample %d", index+1)
}

func codeSampleInlineText(value string) string {
	value = strings.ReplaceAll(value, "\r\n", " ")
	value = strings.ReplaceAll(value, "\n", " ")
	return strings.TrimSpace(value)
}

// SecurityRequirement holds a resolved security scheme with type info and model link.
type SecurityRequirement struct {
	Name          string         `json:"name"`
	Scopes        []string       `json:"scopes,omitempty"`
	SchemeType    string         `json:"schemeType,omitempty"`    // apiKey, http, oauth2, openIdConnect
	In            string         `json:"in,omitempty"`            // query, header, cookie (for apiKey)
	Scheme        string         `json:"scheme,omitempty"`        // bearer, basic (for http)
	ParameterName string         `json:"parameterName,omitempty"` // actual apiKey parameter/header/cookie name
	Ref           *ComponentLink `json:"ref,omitempty"`           // link to model page
}

// SecurityRequirementGroup preserves OpenAPI's grouped security requirement semantics.
type SecurityRequirementGroup struct {
	Requirements []*SecurityRequirement `json:"requirements,omitempty"`
}

// ExtensionEntry holds a single x-* extension key-value pair, preserving spec order.
type ExtensionEntry struct {
	Key   string `json:"key"`
	Value any    `json:"value"`
}

// BuildWarning records a non-fatal issue encountered during documentation generation.
type BuildWarning struct {
	Message string
	Context string // e.g. path, component name
	Err     error
}
