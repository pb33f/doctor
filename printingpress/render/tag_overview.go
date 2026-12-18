// Copyright 2024-2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io
// SPDX-License-Identifier: Apache-2.0

package render

import (
	"regexp"
	"strings"

	ppmodel "github.com/pb33f/doctor/printingpress/model"
)

// TagHasPage reports whether a tag gets a page of its own. A grouping tag
// with nothing in it and nothing to say does not.
func TagHasPage(tag *ppmodel.NavTag) bool {
	return !(tag.IsNavOnly && len(tag.Operations) == 0 && len(tag.Children) == 0 && tag.DescHTML == "")
}

// TagCardsArgs is what api/partials/tag-cards.html draws: one card for each
// tag, with the tag's name and what it is for.
type TagCardsArgs struct {
	Tags []*ppmodel.NavTag
	Base string
}

func newTagCardsArgs(tags []*ppmodel.NavTag, base string) TagCardsArgs {
	return TagCardsArgs{Tags: tagsWithPages(tags), Base: base}
}

func tagsWithPages(tags []*ppmodel.NavTag) []*ppmodel.NavTag {
	paged := make([]*ppmodel.NavTag, 0, len(tags))
	for _, tag := range tags {
		if tag != nil && TagHasPage(tag) {
			paged = append(paged, tag)
		}
	}
	return paged
}

// TagOverviewGroup is one part of the tag summary on the API overview page.
// A tag that has child tags is a group: its name and blurb are the heading,
// and its children are the cards. Tags with no children that follow one
// another share a group with no heading.
type TagOverviewGroup struct {
	Tag  *ppmodel.NavTag
	Tags []*ppmodel.NavTag
}

// tagOverview arranges an API's tag tree for its overview page. The page
// says what each part of the API is for and links to the tag's page, where
// the operations are listed.
func tagOverview(tags []*ppmodel.NavTag) []TagOverviewGroup {
	var groups []TagOverviewGroup
	loose := -1
	for _, tag := range tagsWithPages(tags) {
		if children := tagsWithPages(tag.Children); len(children) > 0 {
			groups = append(groups, TagOverviewGroup{Tag: tag, Tags: children})
			loose = -1
			continue
		}
		if loose < 0 {
			groups = append(groups, TagOverviewGroup{})
			loose = len(groups) - 1
		}
		groups[loose].Tags = append(groups[loose].Tags, tag)
	}
	return groups
}

var (
	markdownLink     = regexp.MustCompile(`!?\[([^\]]*)\]\([^)]*\)`)
	markdownEmphasis = strings.NewReplacer("**", "", "__", "", "`", "")
)

// tagBlurb is the first paragraph of a tag's description as plain text. A
// card is a link, so it cannot hold the links a description may have.
func tagBlurb(tag *ppmodel.NavTag) string {
	text := strings.ReplaceAll(tag.Description, "\r\n", "\n")
	for _, paragraph := range strings.Split(text, "\n\n") {
		paragraph = strings.TrimSpace(paragraph)
		if paragraph == "" || strings.HasPrefix(paragraph, "#") {
			continue
		}
		paragraph = markdownLink.ReplaceAllString(paragraph, "$1")
		return singleLine(markdownEmphasis.Replace(paragraph))
	}
	return ""
}
