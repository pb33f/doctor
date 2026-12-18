// Copyright 2024-2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io
// SPDX-License-Identifier: Apache-2.0

package printingpress

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"github.com/pb33f/doctor/printingpress/content"
	ppmodel "github.com/pb33f/doctor/printingpress/model"
	slugpkg "github.com/pb33f/doctor/printingpress/slug"
	"github.com/pb33f/go-yaml"
	"github.com/pb33f/libopenapi/utils"
)

// operationShortcode is the name of the shortcode that embeds one API
// operation in a content page.
const operationShortcode = "operation"

// operationDescriptionLimit is the longest parameter or response description
// an embed shows. The operation page shows the full text.
const operationDescriptionLimit = 200

// ShortcodeOperation is one API operation, as the operation shortcode draws it.
type ShortcodeOperation struct {
	// ID is the operationId.
	ID string
	// Method is the HTTP method in upper case.
	Method  string
	Path    string
	Summary string
	// Service is the name of the API that holds the operation. It is empty in
	// a site with one API.
	Service    string
	Deprecated bool
	// Webhook is true when the operation is a webhook.
	Webhook bool
	// Href is the operation page, from the page that embeds it.
	Href string
	// MarkdownHref is the operation's page.md, from the page that embeds it.
	MarkdownHref string
	Parameters   []ShortcodeOperationParameter
	RequestBody  *ShortcodeOperationBody
	Responses    []ShortcodeOperationResponse
}

// ShortcodeOperationParameter is one parameter of an embedded operation.
type ShortcodeOperationParameter struct {
	Name string
	// In is where the parameter goes: path, query, header or cookie.
	In string
	// Type is the schema type, when the schema names one.
	Type        string
	Description string
	Required    bool
	Deprecated  bool
}

// ShortcodeOperationBody is the request body of an embedded operation.
type ShortcodeOperationBody struct {
	Description string
	Required    bool
	// MediaTypes are the content types the body accepts, in spec order.
	MediaTypes []string
}

// ShortcodeOperationResponse is one response of an embedded operation.
type ShortcodeOperationResponse struct {
	// Status is the status code, a range such as 4XX, or default.
	Status      string
	Description string
}

// Class is the status class for styling: 2xx, 4xx and so on, or default.
func (r ShortcodeOperationResponse) Class() string {
	return statusClass(strings.TrimSpace(r.Status))
}

// indexedOperation is one operation in the index. Its hrefs are from the
// site root; an embed makes them relative to its page.
type indexedOperation struct {
	op      ShortcodeOperation
	service *indexedService
}

// indexedService is one API of the site, with the names an author can use
// for it in service="…".
type indexedService struct {
	title string
	names []string
}

func (s *indexedService) matches(name string) bool {
	if s == nil {
		return false
	}
	for _, candidate := range s.names {
		if strings.EqualFold(candidate, name) {
			return true
		}
	}
	return false
}

// operationIndex finds the operations content pages embed. It loads once,
// when the first page needs it, so a site with no embeds does no extra work.
type operationIndex struct {
	once     sync.Once
	load     func() ([]*indexedOperation, []*indexedService)
	byID     map[string][]*indexedOperation
	services []*indexedService
	// single is true for a site with one API: service="…" is then not needed
	// and not checked.
	single bool
}

func (x *operationIndex) ensure() {
	x.once.Do(func() {
		ops, services := x.load()
		x.services = services
		x.byID = make(map[string][]*indexedOperation, len(ops))
		for _, op := range ops {
			if op.op.ID != "" {
				x.byID[op.op.ID] = append(x.byID[op.op.ID], op)
			}
		}
	})
}

// lookup finds an operation by its operationId, in the named service when
// service is set. The error says what is wrong, for the build warning and
// the page.
func (x *operationIndex) lookup(service, id string) (*indexedOperation, error) {
	if id == "" {
		return nil, fmt.Errorf(`the operation shortcode needs an id, such as id="listItems"`)
	}
	if x == nil {
		return nil, fmt.Errorf("operation %q not found: this site has no API reference", id)
	}
	x.ensure()
	candidates := x.byID[id]
	if service != "" && !x.single {
		known := false
		for _, s := range x.services {
			if s.matches(service) {
				known = true
				break
			}
		}
		if !known {
			return nil, fmt.Errorf("operation %q not found: this site has no API named %q", id, service)
		}
		for _, candidate := range candidates {
			if candidate.service.matches(service) {
				return candidate, nil
			}
		}
		return nil, fmt.Errorf("operation %q not found in the API %q", id, service)
	}
	if len(candidates) == 0 {
		return nil, fmt.Errorf("operation %q not found in this site's API reference", id)
	}
	if !x.single {
		var titles []string
		seen := make(map[*indexedService]bool)
		for _, candidate := range candidates {
			if !seen[candidate.service] {
				seen[candidate.service] = true
				titles = append(titles, candidate.service.title)
			}
		}
		if len(titles) > 1 {
			return nil, fmt.Errorf("operation %q is in more than one API (%s); add service=\"…\"", id, strings.Join(titles, ", "))
		}
	}
	return candidates[0], nil
}

// contentOperations is the operation index content pages use. A directory
// build sets it from its catalog. A single-spec build uses its own model,
// which is complete before content pages render.
func (pp *PrintingPress) contentOperations() *operationIndex {
	if pp.operations != nil {
		return pp.operations
	}
	if pp.site == nil || len(pp.site.Operations)+len(pp.site.Webhooks) == 0 {
		return nil
	}
	site := pp.site
	pp.operations = &operationIndex{single: true, load: func() ([]*indexedOperation, []*indexedService) {
		return siteOperations(site), nil
	}}
	return pp.operations
}

// siteOperations indexes the operations of a single-spec build, from its model.
func siteOperations(site *ppmodel.Site) []*indexedOperation {
	service := &indexedService{}
	var ops []*indexedOperation
	add := func(pages []*ppmodel.OperationPage, webhook bool) {
		for _, page := range pages {
			if page == nil || (page.SpecKind != "" && !page.SpecKind.IsOpenAPI()) {
				continue
			}
			op := ShortcodeOperation{
				ID:         page.OperationID,
				Method:     strings.ToUpper(page.Method),
				Path:       page.Path,
				Summary:    page.Summary,
				Deprecated: page.Deprecated,
				Webhook:    webhook,
				Href:       path.Join("operations", page.Slug+".html"),
			}
			for _, param := range page.Parameters {
				if param == nil {
					continue
				}
				op.Parameters = append(op.Parameters, ShortcodeOperationParameter{
					Name: param.Name, In: param.In, Type: schemaJSONType(param.SchemaJSON),
					Description: shortDescription(param.Description), Required: param.Required, Deprecated: param.Deprecated,
				})
			}
			if body := page.RequestBody; body != nil {
				op.RequestBody = &ShortcodeOperationBody{Description: shortDescription(body.Description), Required: body.Required}
				for _, media := range body.Content {
					if media != nil {
						op.RequestBody.MediaTypes = append(op.RequestBody.MediaTypes, media.MediaType)
					}
				}
			}
			for _, response := range page.Responses {
				if response != nil {
					op.Responses = append(op.Responses, ShortcodeOperationResponse{Status: response.StatusCode, Description: shortDescription(response.Description)})
				}
			}
			ops = append(ops, &indexedOperation{op: op, service: service})
		}
	}
	add(site.Operations, false)
	add(site.Webhooks, true)
	return ops
}

// schemaJSONType reads the type a JSON schema names, or empty.
func schemaJSONType(schemaJSON string) string {
	if !strings.Contains(schemaJSON, `"type"`) {
		return ""
	}
	var schema struct {
		Type json.RawMessage `json:"type"`
	}
	if err := json.Unmarshal([]byte(schemaJSON), &schema); err != nil || len(schema.Type) == 0 {
		return ""
	}
	var single string
	if json.Unmarshal(schema.Type, &single) == nil {
		return single
	}
	var several []string
	if json.Unmarshal(schema.Type, &several) == nil {
		return firstNonNullType(several)
	}
	return ""
}

func firstNonNullType(types []string) string {
	for _, t := range types {
		if t != "null" {
			return t
		}
	}
	return ""
}

// newCatalogOperationIndex indexes the OpenAPI operations of a directory
// build. Content pages render before the API models are built, so the index
// reads each API's latest spec on its own: only the paths and the parts they
// refer to. It reads them only when a page embeds an operation.
func newCatalogOperationIndex(scanRoot string, catalog *ppmodel.CatalogSite, warn func(message, context string, err error), hashes map[string]string) *operationIndex {
	services := visibleCatalogServices(catalog)
	if len(services) == 0 {
		return nil
	}
	return &operationIndex{load: func() ([]*indexedOperation, []*indexedService) {
		var ops []*indexedOperation
		var indexed []*indexedService
		for _, service := range services {
			entry := &indexedService{title: service.DisplayName, names: []string{service.Slug, service.Key, service.DisplayName}}
			indexed = append(indexed, entry)
			for _, spec := range catalogServiceLatestOpenAPIEntries(service) {
				file := filepath.Join(scanRoot, filepath.FromSlash(spec.RelativePath))
				data, err := os.ReadFile(file)
				if err != nil {
					warn("operation index: spec could not be read", spec.RelativePath, err)
					continue
				}
				var record func([]byte)
				if hashes != nil {
					record = func(bundle []byte) { hashes[spec.RelativePath] = hashSpecBytes(bundle) }
				}
				found, err := indexOperationsWithBundle(data, filepath.Dir(file), record)
				if err != nil {
					warn("operation index: spec could not be fully indexed", spec.RelativePath, err)
				}
				for i := range found {
					found[i].Service = service.DisplayName
					found[i].Href = path.Join(spec.OutputSubdir, "operations", found[i].Href+".html")
					ops = append(ops, &indexedOperation{op: found[i], service: entry})
				}
			}
		}
		return ops, indexed
	}}
}

// catalogServiceLatestOpenAPIEntries are the specs an embed can name in a
// service: the latest rendered version of each OpenAPI contract, the default
// contract first.
func catalogServiceLatestOpenAPIEntries(service *ppmodel.CatalogService) []*ppmodel.CatalogSpecEntry {
	var entries []*ppmodel.CatalogSpecEntry
	contracts := append([]*ppmodel.CatalogContract(nil), service.Contracts...)
	sort.SliceStable(contracts, func(i, j int) bool {
		return contracts[i] != nil && contracts[i].ID == service.DefaultContractID && (contracts[j] == nil || contracts[j].ID != service.DefaultContractID)
	})
	for _, contract := range contracts {
		if contract == nil {
			continue
		}
		for _, version := range contract.Versions {
			if version == nil || version.Entry == nil || version.Entry.RenderSkipped {
				continue
			}
			if version.Entry.SpecKind == "" || version.Entry.SpecKind.IsOpenAPI() {
				entries = append(entries, version.Entry)
			}
			break
		}
	}
	if len(entries) > 0 {
		return entries
	}
	if latest := catalogVisibleLatestVersion(service); latest != nil {
		for _, entry := range latest.Entries {
			if entry != nil && !entry.RenderSkipped && (entry.SpecKind == "" || entry.SpecKind.IsOpenAPI()) {
				entries = append(entries, entry)
			}
		}
	}
	return entries
}

// operationMethods are the path item keys that hold operations.
var operationMethods = map[string]bool{
	"get": true, "put": true, "post": true, "delete": true, "options": true,
	"head": true, "patch": true, "trace": true, "query": true,
}

// indexOpenAPIOperations reads only the fields the embed shows. If one of
// those fields refers to another file, use the same bundle as the API pages.
// A failed bundle still leaves the local operations available to authors.
func indexOpenAPIOperations(data []byte, basePath string) ([]ShortcodeOperation, error) {
	return indexOperationsWithBundle(data, basePath, nil)
}

// Report a bundle only when an external reference required assembling it.
// A fast build must update the API alongside the guide that names its routes.
func indexOperationsWithBundle(data []byte, basePath string, record func([]byte)) ([]ShortcodeOperation, error) {
	ops, ref, err := readOpenAPIOperations(data)
	if err != nil || ref == "" {
		return ops, err
	}
	cfg := newPrintingPressDocumentConfiguration(basePath, slog.Default())
	result, err := bundleBytesWithOrigins(data, cfg, nil)
	if err != nil {
		return ops, fmt.Errorf("external $ref %q not followed: %w", ref, err)
	}
	if result == nil {
		return ops, fmt.Errorf("external $ref %q not followed: empty bundle", ref)
	}
	if record != nil {
		record(result.Bytes)
	}
	bundled, ref, err := readOpenAPIOperations(result.Bytes)
	if err != nil {
		return ops, err
	}
	if ref != "" {
		return bundled, fmt.Errorf("external $ref %q not followed", ref)
	}
	return bundled, nil
}

// readOpenAPIOperations assigns slugs in model order (paths then webhooks)
// and returns the first external reference that needs a bundle.
func readOpenAPIOperations(data []byte) ([]ShortcodeOperation, string, error) {
	var root yaml.Node
	if err := yaml.Unmarshal(data, &root); err != nil {
		return nil, "", err
	}
	if root.Kind != yaml.DocumentNode || len(root.Content) == 0 {
		return nil, "", nil
	}
	doc := &openAPIDocument{root: root.Content[0]}
	if doc.root.Kind != yaml.MappingNode || mappingValue(doc.root, "openapi") == nil {
		return nil, "", nil
	}
	slugs := slugpkg.NewSlugRegistry()
	var ops []ShortcodeOperation
	for _, section := range []string{"paths", "webhooks"} {
		items := mappingValue(doc.root, section)
		if items == nil || items.Kind != yaml.MappingNode {
			continue
		}
		for i := 0; i+1 < len(items.Content); i += 2 {
			pathKey := items.Content[i].Value
			item := doc.resolve(items.Content[i+1])
			if item == nil || item.Kind != yaml.MappingNode {
				continue
			}
			shared := mappingValue(item, "parameters")
			for j := 0; j+1 < len(item.Content); j += 2 {
				method := item.Content[j].Value
				if !operationMethods[method] {
					continue
				}
				opNode := doc.resolve(item.Content[j+1])
				if opNode == nil || opNode.Kind != yaml.MappingNode {
					continue
				}
				id := scalarValue(mappingValue(opNode, "operationId"))
				op := ShortcodeOperation{
					ID:         id,
					Method:     strings.ToUpper(method),
					Path:       pathKey,
					Summary:    scalarValue(mappingValue(opNode, "summary")),
					Deprecated: scalarValue(mappingValue(opNode, "deprecated")) == "true",
					Webhook:    section == "webhooks",
					Href:       slugs.Register("operations", slugpkg.OperationSlug(method, pathKey, id)),
				}
				op.Parameters = doc.parameters(shared, mappingValue(opNode, "parameters"))
				op.RequestBody = doc.requestBody(mappingValue(opNode, "requestBody"))
				op.Responses = doc.responses(mappingValue(opNode, "responses"))
				ops = append(ops, op)
			}
		}
	}
	return ops, doc.externalRef, nil
}

// openAPIDocument is a parsed OpenAPI document, for reading operations.
type openAPIDocument struct {
	root        *yaml.Node
	externalRef string
}

// resolve follows YAML aliases and local $refs (#/…) to the node they name. It returns nil
// for a $ref to another file, and stops after a few hops so a cycle ends.
func (d *openAPIDocument) resolve(node *yaml.Node) *yaml.Node {
	for hops := 0; node != nil && hops < 8; hops++ {
		node = utils.NodeAlias(node)
		if node == nil || node.Kind != yaml.MappingNode {
			return node
		}
		ref := scalarValue(mappingValue(node, "$ref"))
		if ref == "" {
			return node
		}
		pointer, ok := strings.CutPrefix(ref, "#/")
		if !ok {
			if d.externalRef == "" && !strings.HasPrefix(ref, "#") {
				d.externalRef = ref
			}
			return nil
		}
		node = d.root
		for _, token := range strings.Split(pointer, "/") {
			if node = mappingValue(node, decodeJSONPointerToken(token)); node == nil {
				return nil
			}
		}
	}
	return node
}

// parameters merges path-level and operation parameters. An operation
// parameter replaces a path-level one with the same name and location.
func (d *openAPIDocument) parameters(shared, own *yaml.Node) []ShortcodeOperationParameter {
	var params []ShortcodeOperationParameter
	index := make(map[string]int)
	for _, list := range []*yaml.Node{shared, own} {
		if list == nil || list.Kind != yaml.SequenceNode {
			continue
		}
		for _, item := range list.Content {
			node := d.resolve(item)
			if node == nil || node.Kind != yaml.MappingNode {
				continue
			}
			param := ShortcodeOperationParameter{
				Name:        scalarValue(mappingValue(node, "name")),
				In:          scalarValue(mappingValue(node, "in")),
				Description: shortDescription(scalarValue(mappingValue(node, "description"))),
				Required:    scalarValue(mappingValue(node, "required")) == "true",
				Deprecated:  scalarValue(mappingValue(node, "deprecated")) == "true",
				Type:        d.schemaType(mappingValue(node, "schema")),
			}
			key := param.In + "\x00" + param.Name
			if at, ok := index[key]; ok {
				params[at] = param
				continue
			}
			index[key] = len(params)
			params = append(params, param)
		}
	}
	return params
}

func (d *openAPIDocument) schemaType(node *yaml.Node) string {
	schema := d.resolve(node)
	if schema == nil || schema.Kind != yaml.MappingNode {
		return ""
	}
	typeNode := mappingValue(schema, "type")
	if typeNode == nil {
		return ""
	}
	if typeNode.Kind == yaml.SequenceNode {
		var types []string
		for _, item := range typeNode.Content {
			types = append(types, item.Value)
		}
		return firstNonNullType(types)
	}
	return typeNode.Value
}

func (d *openAPIDocument) requestBody(node *yaml.Node) *ShortcodeOperationBody {
	body := d.resolve(node)
	if body == nil || body.Kind != yaml.MappingNode {
		return nil
	}
	out := &ShortcodeOperationBody{
		Description: shortDescription(scalarValue(mappingValue(body, "description"))),
		Required:    scalarValue(mappingValue(body, "required")) == "true",
	}
	if media := mappingValue(body, "content"); media != nil && media.Kind == yaml.MappingNode {
		for i := 0; i+1 < len(media.Content); i += 2 {
			out.MediaTypes = append(out.MediaTypes, media.Content[i].Value)
		}
	}
	return out
}

func (d *openAPIDocument) responses(node *yaml.Node) []ShortcodeOperationResponse {
	if node == nil || node.Kind != yaml.MappingNode {
		return nil
	}
	var out []ShortcodeOperationResponse
	for i := 0; i+1 < len(node.Content); i += 2 {
		status := node.Content[i].Value
		if strings.HasPrefix(status, "x-") {
			continue
		}
		description := ""
		if response := d.resolve(node.Content[i+1]); response != nil && response.Kind == yaml.MappingNode {
			description = shortDescription(scalarValue(mappingValue(response, "description")))
		}
		out = append(out, ShortcodeOperationResponse{Status: status, Description: description})
	}
	return out
}

// mappingValue is the value of key in a mapping node, or nil.
func mappingValue(node *yaml.Node, key string) *yaml.Node {
	if node == nil || node.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(node.Content); i += 2 {
		if node.Content[i].Value == key {
			return utils.NodeAlias(node.Content[i+1])
		}
	}
	return nil
}

func scalarValue(node *yaml.Node) string {
	if node == nil || node.Kind != yaml.ScalarNode {
		return ""
	}
	return node.Value
}

// shortDescription is the first paragraph of a description on one line,
// cut at operationDescriptionLimit.
func shortDescription(text string) string {
	text = strings.TrimSpace(text)
	if before, _, ok := strings.Cut(text, "\n\n"); ok {
		text = before
	}
	text = strings.Join(strings.Fields(text), " ")
	if runes := []rune(text); len(runes) > operationDescriptionLimit {
		text = strings.TrimSpace(string(runes[:operationDescriptionLimit-1])) + "…"
	}
	return text
}

// operation finds the operation a shortcode names and puts it, with its
// hrefs made relative to the page, in the shortcode's data. When it is not
// found, the build warns once per page and the data says why.
func (e *shortcodeExpander) operation(sc *content.Shortcode, data *ShortcodeData) {
	id := strings.TrimSpace(sc.Params.Get("id"))
	if id == "" {
		id = strings.TrimSpace(sc.Params.Positional(0))
	}
	service := strings.TrimSpace(sc.Params.Get("service"))
	found, err := e.pp.contentOperations().lookup(service, id)
	if err != nil {
		data.OperationError = err.Error()
		key := service + "\x00" + id
		if !e.warned[key] {
			if e.warned == nil {
				e.warned = make(map[string]bool)
			}
			e.warned[key] = true
			e.warn(sc, "operation embed: "+err.Error(), nil)
		}
		return
	}
	op := found.op
	target := op.Href
	op.Href = relativeContentHref(contentOutputPath(e.page), target)
	op.MarkdownHref = relativeContentHref(contentOutputPath(e.page), strings.TrimSuffix(target, ".html")+".md")
	e.ctx.markEmbedLink(e.page, op.MarkdownHref)
	data.Operation = &op
}
