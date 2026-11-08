// Copyright 2024-2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io
// SPDX-License-Identifier: Apache-2.0

package printingpress

import (
	"testing"

	. "github.com/pb33f/doctor/printingpress/model"
	"github.com/pb33f/testify/assert"
	"github.com/pb33f/testify/require"
)

func navModelTagNames(tags []*NavModelTag) []string {
	names := make([]string, 0, len(tags))
	for _, tag := range tags {
		names = append(names, tag.Name)
	}
	return names
}

func navModelNames(models []*NavModel) []string {
	names := make([]string, 0, len(models))
	for _, model := range models {
		names = append(names, model.Name)
	}
	return names
}

func schemaPage(name string, usedByOps []string, usedByModels ...string) *ModelPage {
	refs := &ModelCrossRefs{}
	for _, slug := range usedByOps {
		refs.UsedByOperations = append(refs.UsedByOperations, &OperationRef{Slug: slug})
	}
	for _, model := range usedByModels {
		refs.UsedByModels = append(refs.UsedByModels, &ComponentRef{Name: model, TypeSlug: "schemas", Slug: model})
	}
	return &ModelPage{Name: name, Slug: name, TypeSlug: "schemas", ComponentType: "schemas", CrossRefs: refs}
}

// Work > Accounts and Work > Situations, and a second root, Admin.
func navModelTagTestSite() *PrintingPress {
	accounts := &NavTag{Name: "Accounts", Slug: "accounts", Operations: []*NavOperation{{Slug: "get-account"}}}
	situations := &NavTag{Name: "Situations", Slug: "situations", Operations: []*NavOperation{{Slug: "list-situations"}}}
	work := &NavTag{Name: "Work", Slug: "work", Children: []*NavTag{accounts, situations}}
	admin := &NavTag{Name: "Admin", Summary: "Administration", Slug: "admin", Operations: []*NavOperation{{Slug: "list-keys"}}}

	pages := []*ModelPage{
		schemaPage("account", []string{"get-account"}),
		schemaPage("claim", nil, "account"), // reached through account
		schemaPage("finding", []string{"get-account", "list-situations"}),
		schemaPage("problem", []string{"get-account", "list-keys"}),
		schemaPage("api-key", []string{"list-keys"}),
		schemaPage("orphan", nil),
	}
	group := &NavModelGroup{Name: "Schemas", TypeSlug: "schemas"}
	for _, page := range pages {
		group.Models = append(group.Models, &NavModel{Name: page.Name, Slug: page.Slug, TypeSlug: "schemas"})
	}
	return &PrintingPress{site: &Site{
		NavTags:        []*NavTag{work, admin},
		Models:         map[string][]*ModelPage{"schemas": pages},
		NavModelGroups: []*NavModelGroup{group},
	}}
}

func TestGroupNavModelsByTagsFollowsTheOperationsThatUseEachModel(t *testing.T) {
	pp := navModelTagTestSite()
	pp.groupNavModelsByTags()
	tags := pp.site.NavModelGroups[0].Tags

	// The operation tree's order, then Shared and Other.
	require.Equal(t, []string{"Work", "Admin", "Shared", "Other"}, navModelTagNames(tags))
	work, admin, shared, other := tags[0], tags[1], tags[2], tags[3]

	// A model used by two child tags goes under the tag they share, in a
	// Shared group after the child tags. Only child tags that hold models stay.
	assert.Empty(t, work.Models)
	require.Equal(t, []string{"Accounts", "Shared"}, navModelTagNames(work.Children))
	assert.Equal(t, []string{"finding"}, navModelNames(work.Children[1].Models))
	// A model reached through another model takes that model's operations.
	assert.Equal(t, []string{"account", "claim"}, navModelNames(work.Children[0].Models))

	assert.Equal(t, "Administration", admin.DisplayName())
	assert.Equal(t, []string{"api-key"}, navModelNames(admin.Models))
	// Tags with no shared root put the model under Shared.
	assert.Equal(t, []string{"problem"}, navModelNames(shared.Models))
	// A model no operation reaches goes under Other.
	assert.Equal(t, []string{"orphan"}, navModelNames(other.Models))

	// The flat list stays whole for the index, the filter and the agent files.
	assert.Len(t, pp.site.NavModelGroups[0].Models, 6)
}

func TestGroupNavModelsByTagsLeavesAGroupFlatWhenNoModelReachesATag(t *testing.T) {
	pp := navModelTagTestSite()
	pp.site.NavModelGroups = append(pp.site.NavModelGroups, &NavModelGroup{
		Name: "Examples", TypeSlug: "examples",
		Models: []*NavModel{{Name: "orphan", Slug: "orphan", TypeSlug: "schemas"}},
	})
	pp.groupNavModelsByTags()
	assert.Nil(t, pp.site.NavModelGroups[1].Tags)

	untagged := navModelTagTestSite()
	untagged.site.NavTags = nil
	untagged.groupNavModelsByTags()
	assert.Nil(t, untagged.site.NavModelGroups[0].Tags)
}
