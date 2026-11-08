// Copyright 2024-2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io
// SPDX-License-Identifier: Apache-2.0

// Package content reads Printing Press content: a page's front matter and the
// shortcodes in its body. It is a leaf package, with no dependency on the rest
// of the engine, so any program that reads the same content (Playing Field's
// docs API, for one) uses the same parser.
package content

import (
	"errors"
	"strings"

	"github.com/pb33f/go-yaml"
)

// FrontMatter is the YAML block at the top of a page.
type FrontMatter struct {
	Title       string `yaml:"title"`
	Label       string `yaml:"label"`
	Slug        string `yaml:"slug"`
	Order       *int   `yaml:"order"`
	Description string `yaml:"description"`
	Hidden      bool   `yaml:"hidden"`
	// Tab names the top-level tab a section belongs to (on _index.md).
	Tab string `yaml:"tab"`
	// Icon is a short icon name a theme may draw beside the page or section.
	Icon string `yaml:"icon"`
	// Draft keeps the page out of the build.
	Draft bool `yaml:"draft"`
	// Audience is all (the default), agents or humans.
	Audience string `yaml:"audience"`
}

// HasRecognizedKey reports whether the front matter set any known field.
func (f FrontMatter) HasRecognizedKey() bool {
	return strings.TrimSpace(f.Title) != "" ||
		strings.TrimSpace(f.Label) != "" ||
		strings.TrimSpace(f.Slug) != "" ||
		f.Order != nil ||
		strings.TrimSpace(f.Description) != "" ||
		f.Hidden ||
		strings.TrimSpace(f.Tab) != "" ||
		strings.TrimSpace(f.Icon) != "" ||
		f.Draft ||
		strings.TrimSpace(f.Audience) != ""
}

// ErrFrontMatterUnclosed reports a front matter block with no closing ---.
var ErrFrontMatterUnclosed = errors.New("front matter close delimiter not found")

// ErrFrontMatterUnrecognized reports front matter with no known field.
var ErrFrontMatterUnrecognized = errors.New("front matter did not contain recognized keys")

// ParseFrontMatter splits a page into its front matter and body. hasMeta is
// true when the page opens with a front matter block. On an error the body is
// the whole page, so the page still renders.
func ParseFrontMatter(raw string) (body string, meta FrontMatter, hasMeta bool, err error) {
	normalized := strings.ReplaceAll(raw, "\r\n", "\n")
	if !strings.HasPrefix(normalized, "---\n") {
		return raw, meta, false, nil
	}
	rest := normalized[len("---\n"):]
	end, delimiterLen := findFrontMatterClose(rest)
	if end < 0 {
		return raw, meta, false, ErrFrontMatterUnclosed
	}
	block := rest[:end]
	body = rest[end+delimiterLen:]
	if err := yaml.Unmarshal([]byte(block), &meta); err != nil {
		return raw, FrontMatter{}, true, err
	}
	if strings.TrimSpace(block) != "" && !meta.HasRecognizedKey() {
		return raw, FrontMatter{}, true, ErrFrontMatterUnrecognized
	}
	return body, meta, true, nil
}

func findFrontMatterClose(rest string) (int, int) {
	offset := 0
	for len(rest) > 0 {
		line := rest
		advance := len(rest)
		if idx := strings.IndexByte(rest, '\n'); idx >= 0 {
			line = rest[:idx]
			advance = idx + 1
		}
		if strings.TrimSpace(line) == "---" {
			return offset, advance
		}
		offset += advance
		rest = rest[advance:]
	}
	return -1, 0
}
