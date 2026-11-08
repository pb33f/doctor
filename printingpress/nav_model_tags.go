// Copyright 2024-2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io
// SPDX-License-Identifier: Apache-2.0

package printingpress

import (
	. "github.com/pb33f/doctor/printingpress/model"
)

// OpenAPI puts tags on operations only, so a model's place in the tag tree
// comes from the operations that use it. A model goes under the tag of every
// operation that reaches it, directly or through the models that reference
// it. When those tags differ, it goes under the closest tag they share (in
// that tag's Shared group); when they share none, it goes under the top-level
// Shared group. A model no operation reaches goes
// under Other.
const (
	navModelTagShared = "Shared"
	navModelTagOther  = "Other"
)

// navTagPath is a tag and its ancestors, root first.
type navTagPath []*NavTag

// groupNavModelsByTags sets each model group's tag tree from the operation
// tag tree and the cross-references. It needs both, so it runs after
// buildCrossRefs. A group whose models reach no tagged operation keeps its
// flat list only.
func (pp *PrintingPress) groupNavModelsByTags() {
	if pp == nil || pp.site == nil || len(pp.site.NavTags) == 0 {
		return
	}
	opPaths := operationTagPaths(pp.site.NavTags)
	if len(opPaths) == 0 {
		return
	}
	pages := make(map[string]*ModelPage)
	for typeSlug, list := range pp.site.Models {
		for _, page := range list {
			pages[typeSlug+"/"+page.Slug] = page
		}
	}
	for _, group := range pp.site.NavModelGroups {
		group.Tags = buildNavModelTags(group, pages, opPaths, pp.site.NavTags)
	}
}

// operationTagPaths maps each operation slug to the tag paths that list it.
func operationTagPaths(tags []*NavTag) map[string][]navTagPath {
	out := make(map[string][]navTagPath)
	var walk func(tags []*NavTag, parent navTagPath)
	walk = func(tags []*NavTag, parent navTagPath) {
		for _, tag := range tags {
			if tag == nil {
				continue
			}
			path := append(append(navTagPath{}, parent...), tag)
			for _, op := range tag.Operations {
				if op != nil {
					out[op.Slug] = append(out[op.Slug], path)
				}
			}
			walk(tag.Children, path)
		}
	}
	walk(tags, nil)
	return out
}

// reachingOperations is every operation that uses the page, directly or
// through the models that reference it.
func reachingOperations(start *ModelPage, pages map[string]*ModelPage) []*OperationRef {
	var ops []*OperationRef
	seenOps := make(map[string]bool)
	seenPages := map[*ModelPage]bool{start: true}
	queue := []*ModelPage{start}
	for len(queue) > 0 {
		page := queue[0]
		queue = queue[1:]
		if page.CrossRefs == nil {
			continue
		}
		for _, op := range page.CrossRefs.UsedByOperations {
			if op != nil && !seenOps[op.Slug] {
				seenOps[op.Slug] = true
				ops = append(ops, op)
			}
		}
		for _, ref := range page.CrossRefs.UsedByModels {
			if ref == nil {
				continue
			}
			if next := pages[ref.TypeSlug+"/"+ref.Slug]; next != nil && !seenPages[next] {
				seenPages[next] = true
				queue = append(queue, next)
			}
		}
	}
	return ops
}

// commonTagPath is the longest root-first prefix all paths share.
func commonTagPath(paths []navTagPath) navTagPath {
	if len(paths) == 0 {
		return nil
	}
	common := paths[0]
	for _, path := range paths[1:] {
		n := 0
		for n < len(common) && n < len(path) && common[n] == path[n] {
			n++
		}
		common = common[:n]
	}
	return common
}

// buildNavModelTags places each model of the group, then returns the tag
// tree in the operation tree's order with Shared and Other last. It returns
// nil when no model reaches a tagged operation.
func buildNavModelTags(group *NavModelGroup, pages map[string]*ModelPage, opPaths map[string][]navTagPath, navTags []*NavTag) []*NavModelTag {
	placed := make(map[*NavTag][]*NavModel)
	var shared, other []*NavModel
	for _, model := range group.Models {
		if model == nil {
			continue
		}
		page := pages[model.TypeSlug+"/"+model.Slug]
		var paths []navTagPath
		if page != nil {
			for _, op := range reachingOperations(page, pages) {
				paths = append(paths, opPaths[op.Slug]...)
			}
		}
		switch common := commonTagPath(paths); {
		case len(paths) == 0:
			other = append(other, model)
		case len(common) == 0:
			shared = append(shared, model)
		default:
			leaf := common[len(common)-1]
			placed[leaf] = append(placed[leaf], model)
		}
	}
	if len(placed) == 0 {
		return nil
	}
	tags := mirrorNavTags(navTags, placed)
	if len(shared) > 0 {
		tags = append(tags, &NavModelTag{Name: navModelTagShared, Slug: "pp-shared", Models: shared})
	}
	if len(other) > 0 {
		tags = append(tags, &NavModelTag{Name: navModelTagOther, Slug: "pp-other", Models: other})
	}
	return tags
}

// mirrorNavTags copies the operation tag tree, keeping only the tags that
// hold models themselves or through a child. A tag with child tags puts its
// own models (the ones its children share) in a Shared child after them, so
// the child tags stay at the top.
func mirrorNavTags(tags []*NavTag, placed map[*NavTag][]*NavModel) []*NavModelTag {
	var out []*NavModelTag
	for _, tag := range tags {
		if tag == nil {
			continue
		}
		children := mirrorNavTags(tag.Children, placed)
		models := placed[tag]
		if len(children) == 0 && len(models) == 0 {
			continue
		}
		if len(children) > 0 && len(models) > 0 {
			children = append(children, &NavModelTag{Name: navModelTagShared, Slug: tag.Slug + "-shared", Models: models})
			models = nil
		}
		out = append(out, &NavModelTag{
			Name:     tag.Name,
			Summary:  tag.Summary,
			Slug:     tag.Slug,
			Children: children,
			Models:   models,
		})
	}
	return out
}
