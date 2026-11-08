// Copyright 2024-2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io
// SPDX-License-Identifier: Apache-2.0

package render

import (
	"encoding/json"
	"fmt"
	"html"
	"net/url"
	"strings"
	"unicode"

	"github.com/pb33f/doctor/printingpress/internal/pppaths"
	ppmodel "github.com/pb33f/doctor/printingpress/model"
)

// BreadcrumbItem represents a single breadcrumb navigation entry.
type BreadcrumbItem struct {
	Label string
	Href  string
	// Caps marks a structural crumb (Home, Models, Operations, a section):
	// it takes the theme's text case (--pp-text-case), so a terminal theme
	// shows it in capitals and a product theme as written. Crumbs that name
	// content (a tag, a page) keep their own case.
	Caps bool
}

func modelBreadcrumb(page *ppmodel.ModelPage) []BreadcrumbItem {
	return []BreadcrumbItem{
		{Label: "Home", Href: pppaths.FileIndexHTML, Caps: true},
		{Label: "Models", Href: pppaths.ModelsIndexHTML(), Caps: true},
		{Label: slugToTitle(page.TypeSlug), Href: pppaths.ModelTypeIndexHTML(page.TypeSlug), Caps: true},
	}
}

func modelExtensionsSummary(page *ppmodel.ModelPage) string {
	if len(page.Extensions) <= 1 {
		return "Extensions"
	}
	return fmt.Sprintf("Extensions (%d)", len(page.Extensions))
}

func sourceDisplayPath(source *ppmodel.SourceRef, fallback string) string {
	if source != nil && strings.TrimSpace(source.Path) != "" {
		return source.Path
	}
	return fallback
}

func sourceDisplayLine(source *ppmodel.SourceRef, fallback int) int {
	if source != nil && source.Line > 0 {
		return source.Line
	}
	return fallback
}

func isAsyncAPIMessagePage(page *ppmodel.ModelPage) bool {
	return page != nil && page.AsyncAPI != nil && page.AsyncAPI.Kind == "message"
}

func isAsyncAPIReplyPage(page *ppmodel.ModelPage) bool {
	return page != nil && page.AsyncAPI != nil && page.AsyncAPI.Kind == "reply"
}

func isAsyncAPIChannelPage(page *ppmodel.ModelPage) bool {
	return page != nil && page.AsyncAPI != nil && page.AsyncAPI.Kind == "channel"
}

func shouldRenderAsyncAPIModelSection(page *ppmodel.ModelPage) bool {
	if page == nil || page.AsyncAPI == nil || page.ComponentType == "securitySchemes" {
		return false
	}
	switch page.AsyncAPI.Kind {
	case "schema", "parameter", "operationTrait", "messageTrait":
		return false
	default:
		return true
	}
}

func asyncAPIModelProtocol(page *ppmodel.ModelPage) string {
	if page == nil || page.AsyncAPI == nil {
		return ""
	}
	if page.AsyncAPI.Kind != "operationTrait" && page.AsyncAPI.Kind != "messageTrait" {
		return ""
	}
	return page.AsyncAPI.Protocol
}

func shouldRenderAsyncAPITraitProtocols(page *ppmodel.ModelPage) bool {
	return asyncAPIModelProtocol(page) == "" && page != nil && page.AsyncAPI != nil &&
		(page.AsyncAPI.Kind == "operationTrait" || page.AsyncAPI.Kind == "messageTrait") && len(page.AsyncAPI.Bindings) > 0
}

func operationBreadcrumb(page *ppmodel.OperationPage) []BreadcrumbItem {
	items := []BreadcrumbItem{
		{Label: "Home", Href: pppaths.FileIndexHTML, Caps: true},
		{Label: "Operations", Href: pppaths.FileIndexHTML, Caps: true},
	}
	for i, tag := range page.TagPath {
		item := BreadcrumbItem{Label: tag}
		if i < len(page.TagSlugs) {
			item.Href = "tags/" + page.TagSlugs[i] + ".html"
		}
		items = append(items, item)
	}
	return items
}

func operationPageTitle(page *ppmodel.OperationPage) string {
	if page == nil {
		return ""
	}
	if page.SpecKind.IsAsyncAPI() {
		if page.Summary != "" {
			return page.Summary
		}
		if page.OperationID != "" {
			return page.OperationID
		}
		if page.AsyncAPI != nil && page.AsyncAPI.Channel != nil {
			return firstNonEmpty(page.AsyncAPI.Channel.Address, page.AsyncAPI.Channel.Name)
		}
	}
	if page.Summary != "" {
		return page.Summary
	}
	return page.Path
}

func operationRawTitle(page *ppmodel.OperationPage) string {
	if page == nil {
		return ""
	}
	if page.SpecKind.IsAsyncAPI() {
		action := ""
		if page.AsyncAPI != nil {
			action = page.AsyncAPI.Action
		}
		return strings.TrimSpace(firstNonEmpty(strings.ToUpper(action)+" "+page.Path, page.OperationID, page.Path))
	}
	return strings.TrimSpace(page.Method + " " + page.Path)
}

func operationPathClass(page *ppmodel.OperationPage) string {
	if page != nil && page.SpecKind.IsAsyncAPI() {
		return "pp-operation-path pp-operation-path-asyncapi"
	}
	return "pp-operation-path"
}

func operationNavPathLabel(op *ppmodel.NavOperation) string {
	if op == nil {
		return ""
	}
	if op.SpecKind.IsAsyncAPI() {
		return firstNonEmpty(op.Path, op.OperationID, op.Summary)
	}
	return op.Path
}

func operationNavActionLabel(op *ppmodel.NavOperation) string {
	if op == nil {
		return ""
	}
	if op.SpecKind.IsAsyncAPI() {
		return op.Method
	}
	return op.Method
}

func operationRootIDLabel(op *ppmodel.NavOperation) string {
	if op != nil && op.SpecKind.IsAsyncAPI() {
		return "Operation:"
	}
	return "Operation ID:"
}

func asyncAPIActionName(action string) string {
	return strings.ToLower(strings.TrimSpace(action))
}

func asyncAPIActionSize(size string) string {
	switch strings.ToLower(strings.TrimSpace(size)) {
	case "small":
		return "small"
	default:
		return "large"
	}
}

func asyncAPIActionCode(action string) string {
	switch asyncAPIActionName(action) {
	case "receive":
		return "RCV"
	case "send":
		return "SND"
	default:
		return strings.ToUpper(strings.TrimSpace(action))
	}
}

func asyncAPIActionIcon(action string) string {
	switch asyncAPIActionName(action) {
	case "receive":
		return "arrow-left"
	case "send":
		return "arrow-right"
	default:
		return "arrow-right"
	}
}

func asyncAPIActionLabel(action string) string {
	switch asyncAPIActionName(action) {
	case "receive":
		return "Receive"
	case "send":
		return "Send"
	default:
		return strings.TrimSpace(action)
	}
}

func asyncAPIActionFallbackClass(action string, size string) string {
	classes := []string{
		"pp-asyncapi-action",
		"pp-asyncapi-action-" + asyncAPIActionSize(size),
	}
	if name := asyncAPIActionName(action); name != "" {
		classes = append(classes, "pp-asyncapi-action-"+name)
	}
	return strings.Join(classes, " ")
}

func contentPageBreadcrumb(page *ppmodel.ContentPage) []BreadcrumbItem {
	label := "Page"
	if page != nil {
		switch {
		case strings.TrimSpace(page.Label) != "":
			label = strings.TrimSpace(page.Label)
		case strings.TrimSpace(page.Title) != "":
			label = strings.TrimSpace(page.Title)
		case strings.TrimSpace(page.Slug) != "":
			label = slugToTitle(pathBaseSlug(page.Slug))
		}
	}
	return []BreadcrumbItem{
		{Label: "Home", Href: pppaths.FileIndexHTML, Caps: true},
		{Label: "Guides", Href: pppaths.GuidesIndexHTML(), Caps: true},
		{Label: label, Caps: true},
	}
}

// AssetHref resolves a relative asset reference against the configured hosted docs root.
// When no hosted docs root is configured, the original relative asset path is preserved.
func AssetHref(assetBaseURL, href string) string {
	return resolveDocHref(assetBaseURL, href, false)
}

// SharedAssetHref resolves an asset reference, preferring sharedAssetBaseURL
// for paths that live in the renderer's embedded static tree (any href whose
// first segment is the static directory). Falls back to AssetHref otherwise.
//
// This is how generated HTML references the JS bundle, CSS, fonts, and icons
// at a host-mounted shared URL while keeping per-artifact references relative.
func SharedAssetHref(sharedAssetBaseURL, assetBaseURL, href string) string {
	if sharedAssetBaseURL != "" && strings.HasPrefix(href, pppaths.DirStatic+"/") {
		trimmed := strings.TrimRight(sharedAssetBaseURL, "/")
		return trimmed + "/" + strings.TrimPrefix(href, pppaths.DirStatic+"/")
	}
	if assetBaseURL != "" && !isLiteralHref(href) {
		trimmed := strings.TrimRight(assetBaseURL, "/")
		return trimmed + "/" + strings.TrimLeft(href, "/")
	}
	return AssetHref(assetBaseURL, href)
}

// DocHref resolves a document link against the configured docs root.
// Empty bases preserve hrefs for callers that rely on a page-level <base href>.
func DocHref(baseURL, href string) string {
	return resolveDocHref(baseURL, href, true)
}

func OperationDocHref(baseURL, href string) string {
	return DocHref(baseURL, href)
}

func componentLinkHref(ref *ppmodel.ComponentLink) string {
	if ref == nil {
		return ""
	}
	if ref.Href != "" {
		return ref.Href
	}
	return pppaths.ModelHTML(ref.TypeSlug, ref.Slug)
}

func resolveDocHref(baseURL, href string, resolveRelativeBase bool) string {
	if baseURL == "" || href == "" || isLiteralHref(href) {
		return href
	}
	base, ref, ok := resolveHrefParts(baseURL, href)
	if !ok {
		return href
	}
	if isHostedAssetBase(base) {
		return base.ResolveReference(ref).String()
	}
	if resolveRelativeBase && isRelativePathBase(base) {
		return strings.TrimRight(base.Path, "/") + "/" + strings.TrimLeft(href, "/")
	}
	return href
}

func resolveHrefParts(baseURL, href string) (*url.URL, *url.URL, bool) {
	base, err := url.Parse(baseURL)
	if err != nil {
		return nil, nil, false
	}
	ref, refErr := url.Parse(href)
	if refErr != nil {
		return nil, nil, false
	}
	return base, ref, true
}

func isLiteralHref(href string) bool {
	if href == "" || strings.HasPrefix(href, "/") || strings.HasPrefix(href, "#") || strings.HasPrefix(href, "data:") {
		return true
	}
	ref, err := url.Parse(href)
	return err == nil && ref.Scheme != ""
}

func isHostedAssetBase(base *url.URL) bool {
	if base == nil {
		return false
	}
	if base.Scheme != "" || base.Host != "" {
		return base.Scheme != "" && base.Host != ""
	}
	return strings.HasPrefix(base.Path, "/")
}

func isRelativePathBase(base *url.URL) bool {
	return base != nil &&
		base.Scheme == "" &&
		base.Host == "" &&
		base.Path != "" &&
		!strings.HasPrefix(base.Path, "/") &&
		base.RawQuery == "" &&
		base.Fragment == ""
}

// ModelsIndexBreadcrumb builds the breadcrumb for the models index page.
func ModelsIndexBreadcrumb() []BreadcrumbItem {
	return []BreadcrumbItem{
		{Label: "Home", Href: pppaths.FileIndexHTML, Caps: true},
		{Label: "Models", Caps: true},
	}
}

// GuidesIndexBreadcrumb builds the breadcrumb for the generated custom content index.
func GuidesIndexBreadcrumb() []BreadcrumbItem {
	return []BreadcrumbItem{
		{Label: "Home", Href: pppaths.FileIndexHTML, Caps: true},
		{Label: "Guides", Caps: true},
	}
}

// ModelTypeIndexBreadcrumb builds the breadcrumb for a model type index page.
func ModelTypeIndexBreadcrumb(typeName string) []BreadcrumbItem {
	return []BreadcrumbItem{
		{Label: "Home", Href: pppaths.FileIndexHTML, Caps: true},
		{Label: "Models", Href: pppaths.ModelsIndexHTML(), Caps: true},
		{Label: typeName, Caps: true},
	}
}

// TagIndexBreadcrumb builds the breadcrumb for a tag index page using a pre-computed parent map.
func TagIndexBreadcrumb(tag *ppmodel.NavTag, tagParentMap map[string]*ppmodel.NavTag) []BreadcrumbItem {
	items := []BreadcrumbItem{
		{Label: "Home", Href: pppaths.FileIndexHTML, Caps: true},
		{Label: "Operations", Href: pppaths.FileIndexHTML, Caps: true},
	}
	var path []*ppmodel.NavTag
	for cur := tagParentMap[tag.Name]; cur != nil; cur = tagParentMap[cur.Name] {
		path = append(path, cur)
	}
	for i, j := 0, len(path)-1; i < j; i, j = i+1, j-1 {
		path[i], path[j] = path[j], path[i]
	}
	for _, ancestor := range path {
		items = append(items, BreadcrumbItem{Label: ancestor.DisplayName(), Href: pppaths.TagHTML(ancestor.Slug)})
	}
	items = append(items, BreadcrumbItem{Label: tag.DisplayName()})
	return items
}

// BuildTagParentMap walks the NavTag tree once and returns a map from tag name to parent NavTag.
func BuildTagParentMap(tags []*ppmodel.NavTag) map[string]*ppmodel.NavTag {
	m := make(map[string]*ppmodel.NavTag)
	var walk func([]*ppmodel.NavTag)
	walk = func(tags []*ppmodel.NavTag) {
		for _, t := range tags {
			for _, child := range t.Children {
				m[child.Name] = t
			}
			walk(t.Children)
		}
	}
	walk(tags)
	return m
}

func slugToTitle(slug string) string {
	words := strings.Split(slug, "-")
	for i, w := range words {
		if len(w) > 0 {
			runes := []rune(w)
			runes[0] = unicode.ToUpper(runes[0])
			words[i] = string(runes)
		}
	}
	return strings.Join(words, " ")
}

func pathBaseSlug(slugPath string) string {
	slugPath = strings.Trim(strings.TrimSpace(slugPath), "/")
	if slugPath == "" {
		return ""
	}
	parts := strings.Split(slugPath, "/")
	return parts[len(parts)-1]
}

func operationNavSections(page *ppmodel.OperationPage) string {
	type navSection struct {
		Label string `json:"label"`
		ID    string `json:"id"`
	}
	var sections []navSection
	if page.DescHTML != "" {
		sections = append(sections, navSection{"Description", "section-description"})
	}
	if page != nil && asyncAPIOperationSectionVisible(page.AsyncAPI) {
		sections = append(sections, navSection{"Channel", "section-asyncapi"})
	}
	if len(page.Security) > 0 {
		sections = append(sections, navSection{"Security", "section-security"})
	}
	if len(page.Servers) > 0 {
		sections = append(sections, navSection{"Servers", "section-servers"})
	}
	if page.RequestBody != nil {
		sections = append(sections, navSection{operationContentSectionTitle(page), "section-request-body"})
	}
	if page.ResponsesJSON != "" {
		sections = append(sections, navSection{"Responses", "section-responses"})
	}
	if page.ParametersJSON != "" {
		sections = append(sections, navSection{"Parameters", "section-parameters"})
	}
	if page.CurlJSON != "" {
		sections = append(sections, navSection{"cURL", "section-curl"})
	}
	if len(page.CodeSamples) > 0 {
		sections = append(sections, navSection{"Code Samples", "section-code-samples"})
	}
	if page.ExtensionsJSON != "" {
		sections = append(sections, navSection{"Extensions", "section-extensions"})
	}
	if page.PathExtensionsJSON != "" {
		sections = append(sections, navSection{"Path Extensions", "section-path-extensions"})
	}
	if page.CallbacksJSON != "" {
		sections = append(sections, navSection{"Callbacks", "section-callbacks"})
	}
	if page.ExternalDoc != nil {
		sections = append(sections, navSection{"External Docs", "section-external-docs"})
	}
	return MustJSON(sections)
}

func asyncAPIOperationSectionVisible(info *ppmodel.AsyncAPIOperationInfo) bool {
	return info != nil && (info.Channel != nil || info.Reply != nil || len(info.Bindings) > 0)
}

func operationContentSectionTitle(page *ppmodel.OperationPage) string {
	if page != nil && page.SpecKind.IsAsyncAPI() {
		if page.AsyncAPI != nil && len(page.AsyncAPI.Messages) > 1 {
			return "Messages"
		}
		return "Message"
	}
	return "Request Body"
}

func codeSampleTabLabel(sample *ppmodel.CodeSample, index int) string {
	return sample.DisplayLabel(index)
}

func codeSampleHighlightedHTML(sample *ppmodel.CodeSample) string {
	if sample == nil {
		return ""
	}
	if sample.HighlightedHTML != "" {
		return sample.HighlightedHTML
	}
	return html.EscapeString(sample.Source)
}

func truncateDesc(desc string, maxLen int) string {
	desc = strings.TrimSpace(singleLine(desc))
	if len(desc) <= maxLen {
		return desc
	}
	if maxLen <= 3 {
		return desc[:maxLen]
	}
	return desc[:maxLen-3] + "..."
}

func singleLine(s string) string {
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "\r", " ")
	return strings.Join(strings.Fields(s), " ")
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

// MustJSON encodes v as JSON, or "{}" when it cannot be encoded.
func MustJSON(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return "{}"
	}
	return string(b)
}
