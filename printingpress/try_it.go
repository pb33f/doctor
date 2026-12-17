// Copyright 2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io
// SPDX-License-Identifier: Apache-2.0

package printingpress

import (
	"bytes"
	"encoding/json"
	"net/url"
	"strings"

	"github.com/pb33f/doctor/printingpress/curl"
	"github.com/pb33f/doctor/printingpress/model"
	"github.com/pb33f/doctor/printingpress/render"
	"github.com/pb33f/ordered-map/v2"
)

// Keep the request and its documented example usable without JSON artifacts
// or a separate download of the source specification.
type tryOperation struct {
	ID           string         `json:"id"`
	Summary      string         `json:"summary,omitempty"`
	Method       string         `json:"method"`
	Path         string         `json:"path"`
	BasePath     string         `json:"basePath,omitempty"`
	Parameters   []tryParameter `json:"parameters,omitempty"`
	BodyRequired bool           `json:"bodyRequired,omitempty"`
	Bodies       []tryBody      `json:"bodies,omitempty"`
	Accept       string         `json:"accept,omitempty"`
	Example      *tryExample    `json:"example,omitempty"`
	Responses    []tryResponse  `json:"responses,omitempty"`
}

// Match the returned status before the media type. An explicit response
// without content must still take precedence over a range or default.
type tryResponse struct {
	Status  string     `json:"status"`
	Content []tryMedia `json:"content,omitempty"`
}

// Named schemas use the site's model registry. Only anonymous schemas
// need their definition in the editor.
type tryMedia struct {
	MediaType  string               `json:"mediaType"`
	SchemaRef  *model.ComponentLink `json:"schemaRef,omitempty"`
	ItemsRef   *model.ComponentLink `json:"itemsRef,omitempty"`
	SchemaJSON string               `json:"schemaJson,omitempty"`
}

func tryMediaFor(m *model.MediaTypeInfo) tryMedia {
	media := tryMedia{MediaType: m.MediaType, SchemaRef: m.SchemaRef}
	if media.SchemaRef == nil {
		media.ItemsRef = m.ItemsRef
		if media.ItemsRef == nil && m.SchemaJSON != "{}" {
			media.SchemaJSON = m.SchemaJSON
		}
	}
	return media
}

type tryExample struct {
	Status string `json:"status"`
	JSON   string `json:"json"`
}

type tryParameter struct {
	Name        string               `json:"name"`
	In          string               `json:"in"`
	Required    bool                 `json:"required,omitempty"`
	Description string               `json:"description,omitempty"`
	Schema      string               `json:"schema,omitempty"`
	Example     string               `json:"example,omitempty"`
	Style       string               `json:"style,omitempty"`
	Explode     *bool                `json:"explode,omitempty"`
	Ref         *model.ComponentLink `json:"ref,omitempty"`
}

type tryBody struct {
	tryMedia
	Examples   map[string]string `json:"examples,omitempty"`
	Mock       string            `json:"mock,omitempty"`
	FormSchema string            `json:"formSchema,omitempty"`
}

//untyped:boundary A form field can carry arbitrary JSON Schema keywords.
type formKeywords map[string]json.RawMessage

// formDefinitions visits the use site first, then its referenced and allOf
// schemas. A component contributes once per field, even in a cycle.
func formDefinitions(schema formKeywords, refs map[string]*model.ModelPage, visit func(formKeywords)) {
	seen := map[*model.ModelPage]bool{}
	var walk func(formKeywords)
	walk = func(node formKeywords) {
		visit(node)
		var ref string
		if raw := node["$ref"]; raw != nil && json.Unmarshal(raw, &ref) == nil {
			if page := contentRefPage(refs, ref); page != nil && !seen[page] {
				seen[page] = true
				var target formKeywords
				if json.Unmarshal([]byte(page.SchemaJSON), &target) == nil {
					walk(target)
				}
			}
		}
		var parts []formKeywords
		if raw := node["allOf"]; raw != nil && json.Unmarshal(raw, &parts) == nil {
			for _, part := range parts {
				walk(part)
			}
		}
	}
	walk(schema)
}

// The editor needs the control and the immediate item type for file lists.
// Leave nested objects as JSON and preserve constraints at the use site.
func tryFormField(raw json.RawMessage, refs map[string]*model.ModelPage, withItems bool) json.RawMessage {
	if !bytes.Contains(raw, []byte(`"$ref"`)) && !bytes.Contains(raw, []byte(`"allOf"`)) {
		return raw
	}
	var field formKeywords
	if json.Unmarshal(raw, &field) != nil || field == nil {
		return raw
	}
	formDefinitions(field, refs, func(node formKeywords) {
		for _, key := range []string{"type", "format", "enum", "description", "default", "example", "minimum", "maximum", "minLength", "maxLength", "items"} {
			if field[key] == nil && node[key] != nil {
				field[key] = node[key]
			}
		}
	})
	if withItems && field["items"] != nil {
		field["items"] = tryFormField(field["items"], refs, false)
	}
	return json.RawMessage(render.MustJSON(field))
}

// Flatten the properties and required names a composed form contributes.
// Keep declaration order and the original schema for the model preview.
func tryFormSchema(source string, refs map[string]*model.ModelPage) string {
	if !strings.Contains(source, `"$ref"`) && !strings.Contains(source, `"allOf"`) {
		return source
	}
	var root formKeywords
	if json.Unmarshal([]byte(source), &root) != nil {
		return source
	}
	fields := orderedmap.New[string, json.RawMessage]()
	var required []string
	seenRequired := map[string]bool{}
	formDefinitions(root, refs, func(node formKeywords) {
		var names []string
		if raw := node["required"]; raw != nil && json.Unmarshal(raw, &names) == nil {
			for _, name := range names {
				if !seenRequired[name] {
					seenRequired[name] = true
					required = append(required, name)
				}
			}
		}
		var properties orderedmap.OrderedMap[string, json.RawMessage]
		if raw := node["properties"]; raw != nil && json.Unmarshal(raw, &properties) == nil {
			for name, field := range properties.FromOldest() {
				// Two branches may each supply a reference. Resolve both before
				// merging so one reference cannot hide the other field's type.
				field = tryFormField(field, refs, true)
				if prior, exists := fields.Get(name); exists {
					// A second branch can describe or constrain a field from
					// the first. Keep earlier (use-site) keywords on conflict.
					var merged formKeywords
					if json.Unmarshal(field, &merged) != nil || json.Unmarshal(prior, &merged) != nil {
						continue
					}
					field = json.RawMessage(render.MustJSON(merged))
				}
				fields.Set(name, field)
			}
		}
	})
	if fields.Len() == 0 {
		return source
	}
	root["properties"] = json.RawMessage(render.MustJSON(fields))
	if len(required) > 0 {
		root["required"] = json.RawMessage(render.MustJSON(required))
	}
	return render.MustJSON(root)
}

func tryItJSON(op *model.OperationPage, root *model.RootPage, refs map[string]*model.ModelPage) string {
	req := tryOperation{ID: op.OperationID, Summary: op.Summary, Method: strings.ToUpper(op.Method), Path: op.Path}
	servers := op.Servers
	if len(servers) == 0 && root != nil {
		servers = root.Servers
	}
	// The document can describe a deployment elsewhere. Only use the path
	// prefix. The site owner controls the destination and credentials.
	if len(servers) > 0 && servers[0] != nil {
		if u, err := url.Parse(curl.ResolveServerURL(servers[0])); err == nil {
			req.BasePath = strings.TrimRight(u.EscapedPath(), "/")
		}
	}
	for _, p := range op.Parameters {
		if p == nil || p.In == "cookie" {
			continue
		}
		if p.In == "header" {
			// OpenAPI reserves these for security and media type selection.
			switch strings.ToLower(p.Name) {
			case "authorization", "accept", "content-type":
				continue
			}
		}
		field := tryParameter{Name: p.Name, In: p.In, Required: p.Required || p.In == "path", Description: p.Description, Schema: p.SchemaJSON, Style: p.Style, Explode: p.Explode, Ref: p.Ref}
		if examples := sortedExamples(p.Examples); len(examples) > 0 {
			field.Example = examples[0].JSON
		}
		req.Parameters = append(req.Parameters, field)
	}
	if body := op.RequestBody; body != nil {
		req.BodyRequired = body.Required
		for _, m := range body.Content {
			if m == nil {
				continue
			}
			b := tryBody{tryMedia: tryMediaFor(m), Examples: m.Examples}
			if len(m.Examples) == 0 {
				b.Mock, _ = mediaTypeMock(m)
			}
			switch model.MediaTypeName(m.MediaType) {
			case "multipart/form-data", "application/x-www-form-urlencoded":
				b.FormSchema = tryFormSchema(m.SchemaJSON, refs)
				b.SchemaJSON = "" // The form already carries the resolved schema.
			default:
				if b.SchemaRef != nil && strings.Contains(m.SchemaJSON, "\"binary\"") {
					var schema struct {
						Format string `json:"format"`
					}
					if json.Unmarshal([]byte(m.SchemaJSON), &schema) == nil && schema.Format == "binary" {
						b.SchemaJSON = m.SchemaJSON
					}
				}
			}
			req.Bodies = append(req.Bodies, b)
		}
	}
	for _, response := range op.Responses {
		if response == nil {
			continue
		}
		res := tryResponse{Status: response.StatusCode}
		for _, m := range response.Content {
			if m == nil {
				continue
			}
			res.Content = append(res.Content, tryMediaFor(m))
			if statusClass(res.Status) == "2xx" {
				req.considerExample(res.Status, m)
			}
		}
		req.Responses = append(req.Responses, res)
	}
	return render.MustJSON(req)
}

// considerExample keeps the first JSON success example in document order.
// Prefer the declared examples to the mock, retaining the full Accept value.
func (req *tryOperation) considerExample(status string, media *model.MediaTypeInfo) {
	if req.Example != nil {
		return
	}
	kind := model.MediaTypeName(media.MediaType)
	if kind != "application/json" && !strings.HasSuffix(kind, "+json") {
		if req.Accept == "" {
			req.Accept = media.MediaType
		}
		return
	}
	example := media.MockJSON
	if declared := sortedExamples(media.Examples); len(declared) > 0 {
		example = declared[0].JSON
	}
	if example != "" {
		req.Example = &tryExample{Status: status, JSON: example}
		req.Accept = media.MediaType
	} else if req.Accept == "" || kind == "application/json" {
		req.Accept = media.MediaType
	}
}
