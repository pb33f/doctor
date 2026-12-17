// Copyright 2024-2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io
// SPDX-License-Identifier: Apache-2.0

package render

import ppmodel "github.com/pb33f/doctor/printingpress/model"

// The page body templates. A theme replaces a body by shipping a file of the
// same name under layouts/.
const (
	TemplateRoot           = "api/root.html"
	TemplateOperation      = "api/operation.html"
	TemplateModel          = "api/model.html"
	TemplateTagIndex       = "api/tag-index.html"
	TemplateModelsIndex    = "api/models-index.html"
	TemplateModelTypeIndex = "api/model-type-index.html"
	TemplateDiagnostics    = "api/diagnostics.html"
)

// Body is one page body: the template that draws it, and its data.
type Body struct {
	Template string
	Data     any
}

// PageData is what a page body template gets: the page, its breadcrumb, and
// the base URL its links resolve against.
type PageData[T any] struct {
	Page       T
	Breadcrumb []BreadcrumbItem
	Base       string
}

// Crumbs is the page's breadcrumb, ready for api/partials/breadcrumb.html.
func (d PageData[T]) Crumbs() BreadcrumbArgs {
	return BreadcrumbArgs{Base: d.Base, Items: d.Breadcrumb}
}

// crumbsProvider is a page body that has a breadcrumb.
type crumbsProvider interface {
	Crumbs() BreadcrumbArgs
}

// Breadcrumb is the body's breadcrumb, as api/partials/breadcrumb.html draws
// it, and whether the body has one with any items.
func (b Body) Breadcrumb() (BreadcrumbArgs, bool) {
	if data, ok := b.Data.(crumbsProvider); ok {
		args := data.Crumbs()
		return args, len(args.Items) > 0
	}
	return BreadcrumbArgs{}, false
}

// WithBreadcrumbPrefix puts prefix in front of the body's breadcrumb, and
// names the API's own home crumb apiLabel. A page with no breadcrumb (the
// API overview) gets prefix and apiLabel as its breadcrumb.
func (b Body) WithBreadcrumbPrefix(prefix []BreadcrumbItem, apiLabel string) Body {
	if data, ok := b.Data.(breadcrumbPrefixer); ok {
		b.Data = data.prefixBreadcrumb(prefix, apiLabel)
	}
	return b
}

type breadcrumbPrefixer interface {
	prefixBreadcrumb(prefix []BreadcrumbItem, apiLabel string) any
}

func (d PageData[T]) prefixBreadcrumb(prefix []BreadcrumbItem, apiLabel string) any {
	items := append([]BreadcrumbItem{}, prefix...)
	if len(d.Breadcrumb) == 0 && apiLabel != "" {
		d.Breadcrumb = append(items, BreadcrumbItem{Label: apiLabel, Caps: true})
		return d
	}
	for i, item := range d.Breadcrumb {
		if i == 0 && apiLabel != "" {
			item.Label, item.Caps = apiLabel, true
		}
		items = append(items, item)
	}
	d.Breadcrumb = items
	return d
}

func body[T any](name string, page T, breadcrumb []BreadcrumbItem, base string) Body {
	return Body{Template: name, Data: PageData[T]{Page: page, Breadcrumb: breadcrumb, Base: base}}
}

// RootBody is the API overview page.
func RootBody(page *ppmodel.RootPage, base string) Body {
	return body(TemplateRoot, page, nil, base)
}

// OperationBody is one operation or webhook page.
func OperationBody(page *ppmodel.OperationPage, base string) Body {
	return body(TemplateOperation, page, operationBreadcrumb(page), base)
}

// ModelBody is one model page.
func ModelBody(page *ppmodel.ModelPage, base string) Body {
	return body(TemplateModel, page, modelBreadcrumb(page), base)
}

// TagIndexBody is one tag's page.
func TagIndexBody(tag *ppmodel.NavTag, breadcrumb []BreadcrumbItem, base string) Body {
	return body(TemplateTagIndex, tag, breadcrumb, base)
}

// ModelsIndexBody is the page that lists every model group.
func ModelsIndexBody(groups []*ppmodel.NavModelGroup, breadcrumb []BreadcrumbItem, base string) Body {
	return body(TemplateModelsIndex, groups, breadcrumb, base)
}

// ModelTypeIndexBody is the page of one model group.
func ModelTypeIndexBody(group *ppmodel.NavModelGroup, breadcrumb []BreadcrumbItem, base string) Body {
	return body(TemplateModelTypeIndex, group, breadcrumb, base)
}

// DiagnosticsBody is the developer diagnostics page.
func DiagnosticsBody(page *ppmodel.DiagnosticsPage) Body {
	return body(TemplateDiagnostics, page, nil, "")
}
