// Copyright 2024-2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io
// SPDX-License-Identifier: Apache-2.0

package printingpress

import (
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/pb33f/doctor/printingpress/content"
	"github.com/pb33f/doctor/printingpress/theme"
	"github.com/pb33f/testify/require"
)

// THEMES.md and CONTENT.md are the contract with theme and content authors.
// These tests fail when the engine gains a file, field or token that the
// contract does not name, so the documents cannot fall behind the code.

func readContractDoc(t *testing.T, name string) string {
	t.Helper()
	raw, err := os.ReadFile(name)
	require.NoError(t, err)
	return string(raw)
}

// missingFromDoc returns the names the document does not mention as code
// (`name`).
func missingFromDoc(doc string, names []string, format func(string) string) []string {
	var missing []string
	for _, name := range names {
		if !strings.Contains(doc, "`"+format(name)+"`") {
			missing = append(missing, name)
		}
	}
	sort.Strings(missing)
	return missing
}

func yamlFields(t *testing.T, value any) []string {
	t.Helper()
	var names []string
	kind := reflect.TypeOf(value)
	for i := 0; i < kind.NumField(); i++ {
		tag := strings.Split(kind.Field(i).Tag.Get("yaml"), ",")[0]
		if tag != "" && tag != "-" {
			names = append(names, tag)
		}
	}
	return names
}

func baseThemeFiles(t *testing.T, dir, ext string) []string {
	t.Helper()
	root := filepath.Join("theme", "themes", "base", dir)
	var names []string
	require.NoError(t, filepath.WalkDir(root, func(file string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || path.Ext(file) != ext {
			return err
		}
		rel, err := filepath.Rel(root, file)
		names = append(names, filepath.ToSlash(rel))
		return err
	}))
	require.NotEmpty(t, names)
	return names
}

func TestContractDocs_ThemesNamesEveryBaseTemplate(t *testing.T) {
	doc := readContractDoc(t, "THEMES.md")
	missing := missingFromDoc(doc, baseThemeFiles(t, "layouts", ".html"), func(s string) string { return s })
	require.Empty(t, missing, "THEMES.md must name every template a theme can replace")
}

func TestContractDocs_ThemesNamesEveryThemeYAMLField(t *testing.T) {
	doc := readContractDoc(t, "THEMES.md")
	missing := missingFromDoc(doc, yamlFields(t, theme.Config{}), func(s string) string { return s })
	require.Empty(t, missing, "THEMES.md must describe every theme.yaml field")
}

func TestContractDocs_ThemesNamesEveryPageViewField(t *testing.T) {
	doc := readContractDoc(t, "THEMES.md")
	var fields []string
	kind := reflect.TypeOf(theme.PageView{})
	for i := 0; i < kind.NumField(); i++ {
		if kind.Field(i).IsExported() && kind.Field(i).Name != "Shape" {
			fields = append(fields, kind.Field(i).Name)
		}
	}
	missing := missingFromDoc(doc, fields, func(s string) string { return "." + s })
	require.Empty(t, missing, "THEMES.md must describe every PageView field")
}

// Every token the engine's CSS reads belongs to a family THEMES.md names:
// `--pp-name` for one token, `--pp-name-*` for a family.
func TestContractDocs_ThemesNamesEveryTokenFamily(t *testing.T) {
	doc := readContractDoc(t, "THEMES.md")
	documented := regexp.MustCompile("`(--pp-[a-z0-9-]+)(-\\*)?`").FindAllStringSubmatch(doc, -1)
	read := regexp.MustCompile(`var\(\s*(--pp-[a-z0-9-]+)`)
	sheets, err := filepath.Glob(filepath.Join("static", "*.css"))
	require.NoError(t, err)
	require.NotEmpty(t, sheets)

	tokens := map[string]bool{}
	for _, sheet := range sheets {
		raw, err := os.ReadFile(sheet)
		require.NoError(t, err)
		for _, match := range read.FindAllStringSubmatch(string(raw), -1) {
			tokens[match[1]] = true
		}
	}
	var missing []string
	for token := range tokens {
		covered := false
		for _, entry := range documented {
			if token == entry[1] || (entry[2] != "" && strings.HasPrefix(token, entry[1]+"-")) {
				covered = true
				break
			}
		}
		if !covered {
			missing = append(missing, token)
		}
	}
	sort.Strings(missing)
	require.Empty(t, missing, "THEMES.md must name the family of every --pp token the engine reads")
}

func TestContractDocs_ContentNamesEveryFrontMatterField(t *testing.T) {
	doc := readContractDoc(t, "CONTENT.md")
	missing := missingFromDoc(doc, yamlFields(t, content.FrontMatter{}), func(s string) string { return s })
	require.Empty(t, missing, "CONTENT.md must describe every front matter field")
}

func TestContractDocs_ContentNamesEveryBuiltinShortcode(t *testing.T) {
	doc := readContractDoc(t, "CONTENT.md")
	seen := map[string]bool{}
	var names []string
	for _, file := range baseThemeFiles(t, "shortcodes", ".html") {
		if name := strings.TrimSuffix(file, ".html"); !seen[name] {
			seen[name] = true
			names = append(names, name)
		}
	}
	missing := missingFromDoc(doc, names, func(s string) string { return s })
	require.Empty(t, missing, "CONTENT.md must list every built-in shortcode")
}

func TestContractDocs_ContentNamesEveryShortcodeDataMember(t *testing.T) {
	doc := readContractDoc(t, "CONTENT.md")
	var members []string
	kind := reflect.TypeOf(&ShortcodeData{})
	for i := 0; i < kind.Elem().NumField(); i++ {
		if kind.Elem().Field(i).IsExported() {
			members = append(members, kind.Elem().Field(i).Name)
		}
	}
	for i := 0; i < kind.NumMethod(); i++ {
		members = append(members, kind.Method(i).Name)
	}
	var missing []string
	for _, member := range members {
		if !strings.Contains(doc, "`."+member) {
			missing = append(missing, member)
		}
	}
	sort.Strings(missing)
	require.Empty(t, missing, "CONTENT.md must describe every field and method a shortcode template gets")
}
