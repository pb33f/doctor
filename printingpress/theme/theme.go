// Copyright 2024-2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io
// SPDX-License-Identifier: Apache-2.0

// Package theme renders Printing Press pages through Go templates. A page is
// drawn by layout.html, found in the first of: the site's own layouts folder,
// the selected theme, the embedded base. A site can override one partial,
// one page body (api/operation.html, for example) or every page.
//
// Parse original source so whitespace and error locations stay intact.
// Authors can use Go template trim markers to control rendered spaces.
//
// Shortcodes are templates too, under shortcodes/ in the same three layers:
// the site's shortcodes folder (beside its layouts folder), the theme, the
// embedded base. name.html draws the shortcode in a page; name.md, when there
// is one, writes it into the page's Markdown for agents.
//
// A theme can extend one parent theme (extends: in theme.yaml). The parent's
// layouts, shortcodes and assets sit between the base and the theme, so the
// theme replaces only the files it has. The parent's CSS and JS load first.
package theme

import (
	"bytes"
	"crypto/sha256"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	ttemplate "text/template"

	"github.com/pb33f/doctor/printingpress/internal/sitefs"
	"github.com/pb33f/go-yaml"
)

//go:embed all:themes
var builtins embed.FS

var validName = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

const (
	// DefaultName is the theme used when none is selected.
	DefaultName   = "pb33f"
	baseName      = "base"
	layoutsDir    = "layouts"
	shortcodesDir = "shortcodes"
	assetsDir     = "assets"
	configFile    = "theme.yaml"
	// LayoutTemplate is the template every page starts from.
	LayoutTemplate = "layout.html"
)

// Config is theme.yaml.
type Config struct {
	Name string `yaml:"name"`
	// Extends names the parent theme: a built-in theme, or a theme folder
	// relative to this theme's folder.
	Extends string `yaml:"extends"`
	// Palettes are the theme's colour palettes. A theme with none uses its
	// parent's. See Palette.
	Palettes []Palette `yaml:"palettes"`
	// DefaultPalette is the palette a reader sees before choosing one. Empty
	// follows the system: the first palette whose scheme matches it.
	DefaultPalette string `yaml:"defaultPalette"`
	// CSS and JS are the theme's stylesheets and script modules, as paths
	// in its assets folder. Pages load the parent's first.
	CSS []string `yaml:"css"`
	JS  []string `yaml:"js"`
	// Assets is the theme's assets folder. The default is "assets". A theme
	// that builds its assets can point it at the build output.
	Assets string `yaml:"assets"`
}

// maxThemeDepth is the longest extends chain a theme can have.
const maxThemeDepth = 8

// themeLayer is one theme of a parent chain.
type themeLayer struct {
	fs     fs.FS
	dir    string // the folder, for a theme that is not built in
	config Config
}

// Stack is a loaded theme: its templates, parsed once, and its assets.
type Stack struct {
	config      Config
	fingerprint string
	// chain is the theme and its parents, the furthest parent first.
	chain     []themeLayer
	templates *template.Template
	// assets are the assets folders of the chain, the furthest parent first.
	assets []fs.FS
	// shortcodeHTML and shortcodeMarkdown are the shortcode templates, by
	// name: name.html and name.md.
	shortcodeHTML     *template.Template
	shortcodeMarkdown *ttemplate.Template
}

// Name is the theme's name.
func (s *Stack) Name() string { return s.config.Name }

// Palettes are the theme's palettes, or its nearest parent's.
func (s *Stack) Palettes() []Palette {
	return append([]Palette(nil), s.paletteLayer().Palettes...)
}

// DefaultPalette is the palette a reader sees first, from the theme that
// defines the palettes; empty follows the system.
func (s *Stack) DefaultPalette() string {
	return s.paletteLayer().DefaultPalette
}

// paletteLayer is the nearest theme in the chain that defines palettes.
func (s *Stack) paletteLayer() Config {
	for i := len(s.chain) - 1; i >= 0; i-- {
		if len(s.chain[i].config.Palettes) > 0 {
			return s.chain[i].config
		}
	}
	return s.config
}

// Parents are the names of the themes this theme extends, nearest first.
func (s *Stack) Parents() []string {
	var names []string
	for i := len(s.chain) - 2; i >= 0; i-- {
		names = append(names, s.chain[i].config.Name)
	}
	return names
}

// Stylesheets are the CSS files of the theme and its parents, in load order:
// the furthest parent first. Each name appears once.
func (s *Stack) Stylesheets() []string {
	return s.chainFiles(func(c Config) []string { return c.CSS })
}

// Scripts are the JS modules of the theme and its parents, in load order.
func (s *Stack) Scripts() []string {
	return s.chainFiles(func(c Config) []string { return c.JS })
}

func (s *Stack) chainFiles(files func(Config) []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, layer := range s.chain {
		for _, name := range files(layer.config) {
			name = assetName(name)
			if name == "." || seen[name] {
				continue
			}
			seen[name] = true
			out = append(out, name)
		}
	}
	return out
}

// BuiltinNames lists the themes that ship with the engine.
func BuiltinNames() []string {
	entries, err := fs.ReadDir(builtins, "themes")
	if err != nil {
		return nil
	}
	var names []string
	for _, entry := range entries {
		if entry.IsDir() && entry.Name() != baseName {
			names = append(names, entry.Name())
		}
	}
	sort.Strings(names)
	return names
}

// Load builds the template stack for a theme. selection is a built-in theme
// name or a path to a theme folder; empty selects the default theme.
// siteLayouts, when it exists, is the site's own layouts folder and wins over
// the theme. funcs are the engine's template functions; the page bodies call
// them, so every theme gets them.
func Load(selection, siteLayouts string, funcs template.FuncMap) (*Stack, error) {
	chain, err := resolveChain(selection)
	if err != nil {
		return nil, err
	}
	config := chain[len(chain)-1].config
	base, err := fs.Sub(builtins, path.Join("themes", baseName))
	if err != nil {
		return nil, err
	}
	layers := []fs.FS{base}
	// The base's assets are the first layer: the icons every theme has, which
	// a theme replaces by name.
	baseAssets, err := fs.Sub(base, assetsDir)
	if err != nil {
		return nil, err
	}
	assets := []fs.FS{baseAssets}
	for _, layer := range chain {
		layers = append(layers, layer.fs)
		dir := strings.TrimSpace(layer.config.Assets)
		if dir == "" {
			dir = assetsDir
		}
		sub, err := fs.Sub(layer.fs, path.Clean(dir))
		if err != nil {
			return nil, fmt.Errorf("theme %q: assets %q: %w", layer.config.Name, dir, err)
		}
		if strings.TrimSpace(layer.config.Assets) != "" {
			info, err := fs.Stat(sub, ".")
			if err != nil {
				return nil, fmt.Errorf("theme %q: assets %q: %w", layer.config.Name, dir, err)
			}
			if !info.IsDir() {
				return nil, fmt.Errorf("theme %q: assets %q is not a directory", layer.config.Name, dir)
			}
		}
		assets = append(assets, sub)
		for _, file := range slices.Concat(layer.config.CSS, layer.config.JS) {
			if err := checkAsset(assets, assetName(file)); err != nil {
				return nil, fmt.Errorf("theme %q: asset %q: %w", layer.config.Name, file, err)
			}
		}
	}
	shortcodeLayers := append([]fs.FS(nil), layers...)
	if siteLayouts = strings.TrimSpace(siteLayouts); siteLayouts != "" {
		siteLayouts = filepath.Clean(siteLayouts)
		// A configured layouts folder and its sibling shortcodes folder
		// are separate inputs. Neither grants access to the rest of their parent.
		for _, name := range []string{layoutsDir, shortcodesDir} {
			dir := siteLayouts
			if name == shortcodesDir {
				dir = filepath.Join(filepath.Dir(siteLayouts), name)
			}
			info, err := os.Lstat(dir)
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			if err != nil {
				return nil, err
			}
			if !info.IsDir() {
				return nil, fmt.Errorf("%s must be a directory", dir)
			}
			layer := prefixFS{prefix: name, FS: sitefs.Dir(dir)}
			if name == layoutsDir {
				layers = append(layers, layer)
			} else {
				shortcodeLayers = append(shortcodeLayers, layer)
			}
		}
	}
	digest := sha256.New()
	for _, layer := range chain {
		if err := json.NewEncoder(digest).Encode(layer.config); err != nil {
			return nil, err
		}
	}
	templates, err := parseLayers(layers, funcs, digest)
	if err != nil {
		if siteLayouts != "" {
			return nil, fmt.Errorf("theme %q with site layouts %q: %w", config.Name, siteLayouts, err)
		}
		return nil, fmt.Errorf("theme %q: %w", config.Name, err)
	}
	if templates.Lookup(LayoutTemplate) == nil {
		return nil, fmt.Errorf("theme %q has no %s", config.Name, LayoutTemplate)
	}
	shortcodeHTML, shortcodeMarkdown, err := parseShortcodes(shortcodeLayers, funcs, digest)
	if err != nil {
		return nil, fmt.Errorf("theme %q: %w", config.Name, err)
	}
	return &Stack{config: config, fingerprint: fmt.Sprintf("%x", digest.Sum(nil)), chain: chain, templates: templates, assets: assets, shortcodeHTML: shortcodeHTML, shortcodeMarkdown: shortcodeMarkdown}, nil
}

// Fingerprint identifies the configuration and template sources used to render pages.
func (s *Stack) Fingerprint() string { return s.fingerprint }

// resolveChain loads a theme and its parents, the furthest parent first.
func resolveChain(selection string) ([]themeLayer, error) {
	var chain []themeLayer
	var names []string
	fromDir := ""
	for {
		themeFS, dir, err := resolveTheme(selection, fromDir)
		if err != nil {
			if len(chain) > 0 {
				return nil, fmt.Errorf("theme %q extends %q: %w", chain[0].config.Name, selection, err)
			}
			return nil, err
		}
		config, err := readConfig(themeFS, selection)
		if err != nil {
			return nil, err
		}
		for _, prev := range chain {
			if prev.dir == dir && prev.config.Name == config.Name {
				return nil, fmt.Errorf("theme %q extends itself: %s", config.Name, strings.Join(append(names, config.Name), " extends "))
			}
		}
		names = append(names, config.Name)
		if len(names) > maxThemeDepth {
			return nil, fmt.Errorf("theme %q: more than %d themes in its extends chain: %s", names[0], maxThemeDepth, strings.Join(names, " extends "))
		}
		chain = append([]themeLayer{{fs: themeFS, dir: dir, config: config}}, chain...)
		parent := strings.TrimSpace(config.Extends)
		if parent == "" {
			return chain, nil
		}
		selection, fromDir = parent, dir
	}
}

// resolveTheme finds a theme: a built-in name, or a folder. A relative folder
// is taken from fromDir when the theme is another theme's parent.
func resolveTheme(selection, fromDir string) (fs.FS, string, error) {
	selection = strings.TrimSpace(selection)
	if selection == "" {
		selection = DefaultName
	}
	if selection != baseName && !strings.ContainsAny(selection, `/\`) {
		if sub, err := fs.Sub(builtins, path.Join("themes", selection)); err == nil {
			if _, statErr := fs.Stat(sub, configFile); statErr == nil {
				return sub, "", nil
			}
		}
	}
	dir := selection
	if fromDir != "" && !filepath.IsAbs(dir) {
		dir = filepath.Join(fromDir, dir)
	}
	info, err := os.Stat(dir)
	if err != nil {
		return nil, "", fmt.Errorf("theme %q is not a built-in theme (%s) or a theme folder", selection, strings.Join(BuiltinNames(), ", "))
	}
	if !info.IsDir() {
		return nil, "", fmt.Errorf("theme %q is not a folder", selection)
	}
	dir, err = filepath.EvalSymlinks(dir)
	if err != nil {
		return nil, "", err
	}
	return sitefs.Dir(dir), dir, nil
}

func readConfig(themeFS fs.FS, selection string) (Config, error) {
	raw, err := fs.ReadFile(themeFS, configFile)
	if err != nil {
		return Config{}, fmt.Errorf("theme %q needs a %s: %w", selection, configFile, err)
	}
	var config Config
	decoder := yaml.NewDecoder(bytes.NewReader(raw))
	decoder.KnownFields(true)
	if err := decoder.Decode(&config); err != nil {
		return Config{}, fmt.Errorf("theme %q: %s: %w", selection, configFile, err)
	}
	if strings.TrimSpace(config.Name) == "" {
		return Config{}, fmt.Errorf("theme %q: %s needs a name", selection, configFile)
	}
	if err := checkPalettes(config); err != nil {
		return Config{}, fmt.Errorf("theme %q: %s: %w", selection, configFile, err)
	}
	// The name becomes a directory under static/themes on every platform.
	if config.Name == "." || !filepath.IsLocal(config.Name) || !validName.MatchString(config.Name) {
		return Config{}, fmt.Errorf("theme %q: %s name must be a single directory name", selection, configFile)
	}
	return config, nil
}

func assetName(name string) string {
	return strings.TrimPrefix(path.Clean(strings.TrimSpace(name)), "/")
}

// A child may list an inherited stylesheet or module without copying it.
func checkAsset(assets []fs.FS, file string) error {
	for i := len(assets) - 1; i >= 0; i-- {
		info, err := fs.Stat(assets[i], file)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("expected a file")
		}
		return nil
	}
	return fs.ErrNotExist
}

// parseLayers parses every template under layouts/ in each layer. A file in a
// later layer replaces the file with the same path in an earlier one.
func parseLayers(layers []fs.FS, funcs template.FuncMap, digest io.Writer) (*template.Template, error) {
	sources := make(map[string]string)
	for _, layer := range layers {
		err := fs.WalkDir(layer, layoutsDir, func(filePath string, entry fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				if filePath == layoutsDir && errors.Is(walkErr, fs.ErrNotExist) {
					return fs.SkipDir
				}
				return walkErr
			}
			if entry.IsDir() || path.Ext(filePath) != ".html" {
				return nil
			}
			raw, err := fs.ReadFile(layer, filePath)
			if err != nil {
				return err
			}
			sources[strings.TrimPrefix(filePath, layoutsDir+"/")] = string(raw)
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	names := make([]string, 0, len(sources))
	for name := range sources {
		names = append(names, name)
	}
	sort.Strings(names)
	root := template.New("").Funcs(funcs)
	for _, name := range names {
		fmt.Fprintf(digest, "layout %q %d\n%s", name, len(sources[name]), sources[name])
		if _, err := root.New(name).Parse(sources[name]); err != nil {
			return nil, err
		}
	}
	return root, nil
}

// Render draws one page through layout.html, or through the layout the page
// names when the stack has it.
func (s *Stack) Render(w io.Writer, view *PageView) error {
	view.Theme = ThemeView{Name: s.config.Name, Palettes: s.Palettes(), DefaultPalette: s.DefaultPalette(), CSS: s.Stylesheets(), JS: s.Scripts()}
	layout := LayoutTemplate
	if named, ok := s.PageLayout(view.Page.Layout); ok {
		layout = named
	}
	return s.templates.ExecuteTemplate(w, layout, view)
}

// PageLayout is the template a page that names a layout starts from: the
// layout "landing" is landing.html. A layout is a template at the top of a
// layouts folder, beside layout.html, so a partial or a page body, which sit
// in folders below, is never one. ok is false for an empty name, and for a
// name no layer has: the page is then drawn by layout.html.
func (s *Stack) PageLayout(name string) (file string, ok bool) {
	name = strings.TrimSuffix(strings.TrimSpace(name), ".html")
	if s == nil || name == "" || strings.ContainsAny(name, `/\`) {
		return "", false
	}
	file = name + ".html"
	if s.templates.Lookup(file) == nil {
		return "", false
	}
	return file, true
}

// RenderTemplate draws one named template, such as a page body, and returns
// it, so a failed template writes nothing.
func (s *Stack) RenderTemplate(name string, data any) (template.HTML, error) {
	var buffer bytes.Buffer
	if err := s.templates.ExecuteTemplate(&buffer, name, data); err != nil {
		return "", err
	}
	return template.HTML(buffer.String()), nil
}

// RenderString draws one page and returns it, so a failed page writes
// nothing.
func (s *Stack) RenderString(view *PageView) (string, error) {
	var buffer bytes.Buffer
	if err := s.Render(&buffer, view); err != nil {
		return "", err
	}
	return buffer.String(), nil
}

// AssetDir is where the theme's own assets are written, under the output.
func (s *Stack) AssetDir() string {
	return path.Join("static", "themes", s.config.Name)
}

// CopyAssets writes the assets folders of the theme and its parents into the
// output, the furthest parent first, so a theme's file replaces its parent's
// file of the same path. It returns the files written.
func (s *Stack) CopyAssets(outputDir string) ([]string, error) {
	var written []string
	seen := map[string]bool{}
	target := filepath.Join(outputDir, filepath.FromSlash(s.AssetDir()))
	for _, assets := range s.assets {
		files, err := copyAssetLayer(assets, target)
		if err != nil {
			return nil, fmt.Errorf("theme %q: %w", s.Name(), err)
		}
		for _, file := range files {
			if !seen[file] {
				seen[file] = true
				written = append(written, file)
			}
		}
	}
	return written, nil
}

func copyAssetLayer(assets fs.FS, target string) ([]string, error) {
	var written []string
	// ReadDir reports a directory symlink as a file. Follow it through the
	// confined filesystem and compare ancestors, so aliases work without loops.
	var copyDir func(string, []fs.FileInfo) error
	copyDir = func(dir string, parents []fs.FileInfo) error {
		info, err := fs.Stat(assets, dir)
		if err != nil {
			if dir == "." && errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			return err
		}
		for _, parent := range parents {
			if os.SameFile(parent, info) {
				return fmt.Errorf("asset directory cycle at %q", dir)
			}
		}
		entries, err := fs.ReadDir(assets, dir)
		if err != nil {
			return err
		}
		parents = append(parents, info)
		for _, entry := range entries {
			name := path.Join(dir, entry.Name())
			isDir := entry.IsDir()
			if entry.Type()&fs.ModeSymlink != 0 {
				target, err := fs.Stat(assets, name)
				if err != nil {
					return fmt.Errorf("reading asset %q: %w", name, err)
				}
				isDir = target.IsDir()
			}
			if isDir {
				if err := copyDir(name, parents); err != nil {
					return err
				}
				continue
			}
			data, err := fs.ReadFile(assets, name)
			if err != nil {
				return fmt.Errorf("reading asset %q: %w", name, err)
			}
			out := filepath.Join(target, filepath.FromSlash(name))
			if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
				return err
			}
			if err := os.WriteFile(out, data, 0o644); err != nil {
				return err
			}
			written = append(written, out)
		}
		return nil
	}
	if err := copyDir(".", nil); err != nil {
		return nil, err
	}
	return written, nil
}

// prefixFS presents a folder as the named folder of a layer.
type prefixFS struct {
	prefix string
	fs.FS
}

func (p prefixFS) Open(name string) (fs.File, error) {
	rel, ok := strings.CutPrefix(name, p.prefix)
	if !ok {
		return nil, fs.ErrNotExist
	}
	rel = strings.TrimPrefix(rel, "/")
	if rel == "" {
		rel = "."
	}
	return p.FS.Open(rel)
}

// parseShortcodes parses shortcodes/name.html and shortcodes/name.md in each
// layer. A later layer's file replaces an earlier one's of the same name.
func parseShortcodes(layers []fs.FS, funcs template.FuncMap, digest io.Writer) (*template.Template, *ttemplate.Template, error) {
	htmlSources := map[string]string{}
	markdownSources := map[string]string{}
	for _, layer := range layers {
		entries, err := fs.ReadDir(layer, shortcodesDir)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, nil, err
		}
		for _, entry := range entries {
			if entry.IsDir() {
				continue
			}
			ext := path.Ext(entry.Name())
			name := strings.TrimSuffix(entry.Name(), ext)
			if ext != ".html" && ext != ".md" {
				continue
			}
			raw, err := fs.ReadFile(layer, path.Join(shortcodesDir, entry.Name()))
			if err != nil {
				return nil, nil, err
			}
			fmt.Fprintf(digest, "shortcode %q %d\n", entry.Name(), len(raw))
			_, _ = digest.Write(raw)
			if ext == ".html" {
				htmlSources[name] = string(raw)
			} else {
				markdownSources[name] = string(raw)
			}
		}
	}
	htmlRoot := template.New("").Funcs(funcs)
	for _, name := range sortedKeys(htmlSources) {
		if _, err := htmlRoot.New(name).Parse(htmlSources[name]); err != nil {
			return nil, nil, fmt.Errorf("shortcode %s.html: %w", name, err)
		}
	}
	markdownRoot := ttemplate.New("").Funcs(ttemplate.FuncMap(funcs))
	for _, name := range sortedKeys(markdownSources) {
		if _, err := markdownRoot.New(name).Parse(markdownSources[name]); err != nil {
			return nil, nil, fmt.Errorf("shortcode %s.md: %w", name, err)
		}
	}
	return htmlRoot, markdownRoot, nil
}

func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

// HasShortcode reports whether name is a shortcode: a name.html or name.md
// template in one of the layers.
func (s *Stack) HasShortcode(name string) bool {
	if s == nil || name == "" {
		return false
	}
	return (s.shortcodeHTML != nil && s.shortcodeHTML.Lookup(name) != nil) ||
		(s.shortcodeMarkdown != nil && s.shortcodeMarkdown.Lookup(name) != nil)
}

// ShortcodeHTML draws a shortcode for a page. ok is false when the shortcode
// has no name.html.
func (s *Stack) ShortcodeHTML(name string, data any) (out template.HTML, ok bool, err error) {
	if s == nil || s.shortcodeHTML == nil || s.shortcodeHTML.Lookup(name) == nil {
		return "", false, nil
	}
	var buffer bytes.Buffer
	if err := s.shortcodeHTML.ExecuteTemplate(&buffer, name, data); err != nil {
		return "", true, err
	}
	return template.HTML(buffer.String()), true, nil
}

// ShortcodeMarkdown writes a shortcode into a page's Markdown. ok is false
// when the shortcode has no name.md.
func (s *Stack) ShortcodeMarkdown(name string, data any) (out string, ok bool, err error) {
	if s == nil || s.shortcodeMarkdown == nil || s.shortcodeMarkdown.Lookup(name) == nil {
		return "", false, nil
	}
	var buffer bytes.Buffer
	if err := s.shortcodeMarkdown.ExecuteTemplate(&buffer, name, data); err != nil {
		return "", true, err
	}
	return buffer.String(), true, nil
}
