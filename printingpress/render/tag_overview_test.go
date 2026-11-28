// Copyright 2024-2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io
// SPDX-License-Identifier: Apache-2.0

package render

import (
	"strings"
	"testing"

	ppmodel "github.com/pb33f/doctor/printingpress/model"
)

func overviewOperation(slug string) []*ppmodel.NavOperation {
	return []*ppmodel.NavOperation{{Method: "GET", Path: "/" + slug, Slug: slug}}
}

// A tag with child tags is a group with a heading. Tags with no children
// that follow one another share one group with no heading.
func TestTagOverviewGroups(t *testing.T) {
	work := &ppmodel.NavTag{Name: "Work", Slug: "work", IsNavOnly: true, Children: []*ppmodel.NavTag{
		{Name: "accounts", Slug: "accounts", Operations: overviewOperation("list-accounts")},
		{Name: "empty", Slug: "empty", IsNavOnly: true},
	}}
	groups := tagOverview([]*ppmodel.NavTag{
		{Name: "pets", Slug: "pets", Operations: overviewOperation("list-pets")},
		{Name: "store", Slug: "store", Operations: overviewOperation("get-store")},
		work,
		{Name: "users", Slug: "users", Operations: overviewOperation("list-users")},
		{Name: "nothing", Slug: "nothing", IsNavOnly: true},
		nil,
	})

	if len(groups) != 3 {
		t.Fatalf("expected 3 groups, got %d", len(groups))
	}
	if groups[0].Tag != nil || len(groups[0].Tags) != 2 {
		t.Fatalf("expected the first two tags in one group with no heading, got %+v", groups[0])
	}
	if groups[1].Tag != work || len(groups[1].Tags) != 1 || groups[1].Tags[0].Name != "accounts" {
		t.Fatalf("expected Work with its one child that has a page, got %+v", groups[1])
	}
	if groups[2].Tag != nil || len(groups[2].Tags) != 1 || groups[2].Tags[0].Name != "users" {
		t.Fatalf("expected users alone after the group, got %+v", groups[2])
	}
}

func TestTagBlurb(t *testing.T) {
	cases := []struct{ name, description, want string }{
		{"one line", "Customer accounts and the Book.", "Customer accounts and the Book."},
		{"first paragraph only", "Accounts and\nthe Book.\n\n## More\n\nA long page.", "Accounts and the Book."},
		{"heading first", "# Work\r\n\r\nThe daily work surface.", "The daily work surface."},
		{"markdown", "Read the **Book** with `pf` or [the API](other.md).", "Read the Book with pf or the API."},
		{"none", "", ""},
	}
	for _, c := range cases {
		if got := tagBlurb(&ppmodel.NavTag{Description: c.description}); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

// The API overview and a tag's page name each tag once, say what it is for,
// and link to its page. Neither lists the operations of another tag.
func TestTagCardsOnOverviewAndTagPage(t *testing.T) {
	stack, err := LoadTheme("pb33f", "")
	if err != nil {
		t.Fatal(err)
	}
	work := &ppmodel.NavTag{
		Name: "Work", Slug: "work", IsNavOnly: true,
		Description: "The daily work surface.\n\nMore about it.",
		Children: []*ppmodel.NavTag{{
			Name: "accounts", Summary: "Accounts", Slug: "accounts",
			Description: "Customer accounts.",
			Operations:  overviewOperation("list-accounts"),
		}},
	}

	root, err := stack.RenderTemplate(TemplateRoot, PageData[*ppmodel.RootPage]{
		Page: &ppmodel.RootPage{Title: "API", TagTree: []*ppmodel.NavTag{work}},
	})
	if err != nil {
		t.Fatal(err)
	}
	page, err := stack.RenderTemplate(TemplateTagIndex, PageData[*ppmodel.NavTag]{Page: work, Base: "../"})
	if err != nil {
		t.Fatal(err)
	}

	for name, check := range map[string]struct {
		html string
		want []string
	}{
		"overview": {string(root), []string{
			`<a class="pp-tag-group-link" href="tags/work.html">Work</a>`,
			`<p class="pp-tag-blurb">The daily work surface.</p>`,
			`<a class="pp-card" href="tags/accounts.html">`,
			`<p class="pp-card-title">Accounts</p>`,
			`<div class="pp-card-body"><p>Customer accounts.</p></div>`,
		}},
		"tag page": {string(page), []string{
			`<a class="pp-card" href="../tags/accounts.html">`,
			`<p class="pp-card-title">Accounts</p>`,
		}},
	} {
		for _, want := range check.want {
			if !strings.Contains(check.html, want) {
				t.Errorf("%s: expected %q in\n%s", name, want, check.html)
			}
		}
		if strings.Contains(check.html, "list-accounts") {
			t.Errorf("%s: must not list a child tag's operations:\n%s", name, check.html)
		}
	}
}
