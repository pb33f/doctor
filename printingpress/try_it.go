// Copyright 2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io
// SPDX-License-Identifier: Apache-2.0

package printingpress

import (
	"net/url"
	"strings"

	"github.com/pb33f/doctor/printingpress/curl"
	"github.com/pb33f/doctor/printingpress/model"
	"github.com/pb33f/doctor/printingpress/render"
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

func tryItJSON(op *model.OperationPage, root *model.RootPage) string {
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
				b.Mock = m.MockJSON
				if strings.Contains(m.MediaType, "xml") {
					b.Mock = m.MockXML
				}
				if strings.Contains(m.MediaType, "yaml") {
					b.Mock = m.MockYAML
				}
			}
			if m.MediaType == "multipart/form-data" || m.MediaType == "application/x-www-form-urlencoded" {
				b.FormSchema = m.SchemaJSON
				b.SchemaJSON = "" // The form already carries the resolved schema.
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
			// Keep the first JSON success example, but keep collecting error schemas.
			if !strings.HasPrefix(res.Status, "2") || req.Accept == "application/json" ||
				(req.Accept != "" && m.MediaType != "application/json") {
				continue
			}
			req.Accept = m.MediaType
			req.Example = nil
			if m.MockJSON != "" && (m.MediaType == "application/json" || strings.HasSuffix(m.MediaType, "+json")) {
				req.Example = &tryExample{Status: res.Status, JSON: m.MockJSON}
			}
		}
		req.Responses = append(req.Responses, res)
	}
	return render.MustJSON(req)
}
