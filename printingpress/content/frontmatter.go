// Copyright 2024-2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io
// SPDX-License-Identifier: Apache-2.0

// Package content reads Printing Press content: a page's front matter and the
// shortcodes in its body. It is a leaf package, with no dependency on the rest
// of the engine, so other programs can read the same content with one parser.
package content

import (
	"errors"
	"io"
	"reflect"
	"strings"

	"github.com/pb33f/go-yaml"
)

// FrontMatter is the YAML block at the top of a page.
type FrontMatter struct {
	recognized  bool   // includes explicit false, zero and empty values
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
	// Action is the one thing to do after reading the page, such as opening
	// the screen it describes. A theme may draw it as a button.
	Action FrontMatterAction `yaml:"action"`
	// Params are values for the theme, such as the colours of a section's
	// artwork. The engine reads none of them: a theme's templates do. A page
	// gets its section's params unless it sets its own.
	Params map[string]string `yaml:"params"`
	// Layout names the page shell that draws the page, in place of
	// layout.html: "landing" is landing.html at the top of a layouts folder.
	Layout string `yaml:"layout"`
}

// FrontMatterAction is a page's action: a label, and where it goes. href is
// a URL, or a route of the product the docs describe (the site's appURL).
type FrontMatterAction struct {
	Label string `yaml:"label"`
	Href  string `yaml:"href"`
	// Icon is an icon name for the button.
	Icon string `yaml:"icon"`
}

// HasRecognizedKey reports whether the front matter set any known field.
func (f FrontMatter) HasRecognizedKey() bool {
	return f.recognized || strings.TrimSpace(f.Title) != "" ||
		strings.TrimSpace(f.Label) != "" ||
		strings.TrimSpace(f.Slug) != "" ||
		f.Order != nil ||
		strings.TrimSpace(f.Description) != "" ||
		f.Hidden ||
		strings.TrimSpace(f.Tab) != "" ||
		strings.TrimSpace(f.Icon) != "" ||
		f.Draft ||
		strings.TrimSpace(f.Audience) != "" ||
		f.Action != (FrontMatterAction{}) ||
		len(f.Params) > 0 ||
		strings.TrimSpace(f.Layout) != ""
}

// ErrFrontMatterUnclosed reports a front matter block with no closing ---.
var ErrFrontMatterUnclosed = errors.New("front matter close delimiter not found")

// ErrFrontMatterUnrecognized reports front matter with no known field.
var ErrFrontMatterUnrecognized = errors.New("front matter did not contain recognized keys")

// ParseFrontMatter splits a page into its front matter and body. A malformed
// block is never returned as page text. Callers should skip pages on decode
// errors. ErrFrontMatterUnrecognized is a warning for unknown fields.
func ParseFrontMatter(raw string) (body string, meta FrontMatter, hasMeta bool, err error) {
	raw = strings.ReplaceAll(strings.TrimPrefix(raw, "\ufeff"), "\r\n", "\n")
	header, rest, ok := strings.Cut(raw, "\n")
	if !ok || strings.TrimSpace(header) != "---" {
		return raw, meta, false, nil
	}
	end, delimiterLen := findFrontMatterClose(rest, strings.TrimRight(header, " \t\r"))
	if end < 0 {
		return "", meta, true, ErrFrontMatterUnclosed
	}
	block := rest[:end]
	body = rest[end+delimiterLen:]
	var doc yaml.Node
	decoder := yaml.NewDecoder(strings.NewReader(block))
	if err := decoder.Decode(&doc); err != nil && !errors.Is(err, io.EOF) {
		return body, FrontMatter{}, true, err
	}
	// The first document may end with "...". Reject any remaining YAML
	// instead of silently ignoring fields such as draft or audience.
	if err := decoder.Decode(new(yaml.Node)); !errors.Is(err, io.EOF) {
		if err == nil {
			err = errors.New("front matter must contain a single YAML document")
		}
		return body, FrontMatter{}, true, err
	}
	if len(doc.Content) == 0 {
		// A Markdown heading between thematic breaks is only a YAML
		// comment. Leave this established Markdown form intact.
		if strings.HasPrefix(strings.TrimSpace(block), "#") {
			return raw, meta, false, nil
		}
		return body, meta, true, nil
	}
	fields := doc.Content[0]
	if err := fields.Decode(&meta); err != nil {
		return body, FrontMatter{}, true, err
	}
	if !meta.HasRecognizedKey() {
		kind := reflect.TypeFor[FrontMatter]()
		for i := 0; i+1 < len(fields.Content); i += 2 {
			for j := range kind.NumField() {
				if key := kind.Field(j).Tag.Get("yaml"); key != "" && fields.Content[i].Value == key {
					meta.recognized = true
					return body, meta, true, nil
				}
			}
		}
		return body, meta, true, ErrFrontMatterUnrecognized
	}
	return body, meta, true, nil
}

func findFrontMatterClose(rest, delimiter string) (int, int) {
	offset := 0
	for len(rest) > 0 {
		line := rest
		advance := len(rest)
		if idx := strings.IndexByte(rest, '\n'); idx >= 0 {
			line = rest[:idx]
			advance = idx + 1
		}
		if strings.TrimRight(line, " \t\r") == delimiter {
			return offset, advance
		}
		offset += advance
		rest = rest[advance:]
	}
	return -1, 0
}
