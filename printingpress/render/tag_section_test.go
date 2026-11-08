// Copyright 2024-2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io
// SPDX-License-Identifier: Apache-2.0

package render

import (
	"strings"
	"testing"

	ppmodel "github.com/pb33f/doctor/printingpress/model"
)

// The API overview names each tag group: a tag's summary when it has one
// (OpenAPI 3.2), else its name. Most specs give no summary.
func TestTagSectionNamesEveryGroup(t *testing.T) {
	stack, err := LoadTheme("pb33f", "")
	if err != nil {
		t.Fatal(err)
	}
	tag := &ppmodel.NavTag{
		Name: "Work",
		Children: []*ppmodel.NavTag{{
			Name:       "accounts",
			Summary:    "Accounts",
			Operations: []*ppmodel.NavOperation{{Method: "GET", Path: "/accounts", Slug: "list-accounts"}},
		}},
	}
	out, err := stack.RenderTemplate("api/partials/tag-section.html", newTagSectionArgs(tag, 0, ""))
	if err != nil {
		t.Fatal(err)
	}
	html := string(out)
	for _, want := range []string{
		`<h3>Work</h3>`,
		`<h4><span class="blue-chevron"><span class="pp-tag-chevron">&gt; </span>Accounts</span></h4>`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("expected %q in\n%s", want, html)
		}
	}
}
