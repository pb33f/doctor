// Copyright 2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io
// SPDX-License-Identifier: Apache-2.0

package printingpress

import (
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

// Only resolve the controls on the form. Nested object fields are edited as
// JSON. Retain the reference, field order, and any constraints on the use site.
func tryFormSchema(source string, refs map[string]*model.ModelPage) string {
	if !strings.Contains(source, "\"$ref\"") {
		return source
	}
	var schema orderedmap.OrderedMap[string, json.RawMessage]
	if json.Unmarshal([]byte(source), &schema) != nil {
		return source
	}
	raw, _ := schema.Get("properties")
	var fields orderedmap.OrderedMap[string, json.RawMessage]
	if json.Unmarshal(raw, &fields) != nil {
		return source
	}
	changed := false
	for name, field := range fields.FromOldest() {
		var link struct {
			Ref string `json:"$ref"`
		}
		if json.Unmarshal(field, &link) != nil || refs[link.Ref] == nil {
			continue
		}
		//untyped:boundary OpenAPI property schemas can contain arbitrary keywords.
		var property, definition map[string]json.RawMessage
		if json.Unmarshal(field, &property) != nil || json.Unmarshal([]byte(refs[link.Ref].SchemaJSON), &definition) != nil {
			continue
		}
		for _, key := range []string{"type", "format", "enum", "description", "default", "example"} {
			if property[key] == nil && definition[key] != nil {
				property[key] = definition[key]
			}
		}
		fields.Set(name, json.RawMessage(render.MustJSON(property)))
		changed = true
	}
	if !changed {
		return source
	}
	schema.Set("properties", json.RawMessage(render.MustJSON(&fields)))
	return render.MustJSON(&schema)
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
			switch mediaTypeName(m.MediaType) {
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
	kind := mediaTypeName(media.MediaType)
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
