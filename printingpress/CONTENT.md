# Printing Press content format

This is the format a Printing Press docs site is written in. The engine
reads it, and so can any other program: the `content` package
(`printingpress/content`) is a leaf package with no dependency on the rest of
the engine, so a host that serves the same pages through its own API parses
them the same way. `contract_docs_test.go` holds the engine to this file.

How a theme draws this content is in [THEMES.md](THEMES.md).

## A site

```text
my-site/
  printing-press.yaml   title, description, site: settings
  docs/                 the pages
    _index.md           the home page
    guide.md
    getting-started/    a section (a tab, at the top level)
      _index.md         the section's title, order and landing page
      first-steps.md
    nav.yaml            optional: the whole navigation, by hand
  specs/                optional: API specifications
    my-api.yaml
    docs/               optional: guide pages of that API
  shortcodes/           optional: the site's own shortcodes
  layouts/              optional: the site's own layouts
  assets/
    css/                optional: the site's styles (pp-site.css)
    icons/              optional: the site's icons
```

Passing a specification file builds a single API reference by default, even
when it sits beside `docs/`. With content pages enabled, `docs/_index.md`
becomes a guide at `home.html` (or its explicit `slug`). The API keeps
`index.html`. Use `--mode docs` or set `site.mode` to `docs` to build a
docs site around that API.

Root Markdown files can also be pages. If a root file and a file in `docs/`
have the same name, the root file wins. The engine ignores the repository's
root `AGENTS.md`, and a docs site ignores a root `README.md`: it describes
the project, not the product. A link to `AGENTS.md` or `../AGENTS.md` points to the
generated index. The exact slugs `agents` and `overview` are reserved for
generated files, regardless of case. Give a guide with one of these names
another slug. Nested paths such as `guide/overview` are valid.

## Page addresses

A docs site writes each page as the index of a folder of its own name, so its
address has no file extension:

| Source | File written | Address |
| --- | --- | --- |
| `docs/_index.md` | `index.html` | `/` |
| `docs/install.md` | `install/index.html` | `/install/` |
| `docs/guides/_index.md` | `guides/index.html` | `/guides/` |
| `docs/guides/setup.md` | `guides/setup/index.html` | `/guides/setup/` |

The page's Markdown is beside it, as `index.md`. Any static host serves a
folder's `index.html` at the folder's address, so nothing is configured on
the host.

`site.urls` in `printing-press.yaml` chooses the form for the whole site:

```yaml
site:
  urls: directory   # the default for a docs site
  # urls: file      # install.html, guides/setup.html; the default for a catalog
```

A page's `slug` is its path from the site root, and can name its own form:

| `slug` | File written |
| --- | --- |
| `features/governance` | The site's form. |
| `features/governance/` | `features/governance/index.html`, on any site. |
| `features/governance.html` | `features/governance.html`, on any site. |

A folder has one index. A page whose folder already has an index page, such
as a section's `_index.md`, is written as a file, with a warning.

Links between pages are written from the `.md` file names, so they follow a
page wherever its slug puts it. A build that will be served (`--serve` or
`--publish`) links a folder index as the folder: `guides/setup/`. A build
made to open from disk names the file, `guides/setup/index.html`, because a
folder address shows no page there. The files are the same in both.

API reference pages keep their own addresses (`operations/get-pet.html`).

### Site address

`site.url` is the site's public address:

```yaml
site:
  url: https://docs.example.com
```

With it, a build writes `sitemap.xml` at the site root, listing the home page
and every page of the docs folder a person can open, and puts a canonical
link on each of those pages. Both use the address a visitor types
(`https://docs.example.com/guides/setup/`). Without it, neither is written.
API reference pages are not in the sitemap yet.

## Navigation

Without `nav.yaml`, the folders are the navigation:

- top-level pages form the home tab's Guides section;
- each top-level folder is a tab; folders whose `_index.md` names the same
  `tab:` share one;
- a folder's pages form a section; each subfolder is a section, and deeper
  folders nest inside it;
- API references form an APIs tab.

Pages sort by `order`, then by title, then by source path. Equal folder
titles stay in separate tabs unless both folders explicitly set the same
`tab` value. A folder's title is its `_index.md`
`label`, else its `title`, else its folder name.

`nav.yaml` (in `docs/`, at the site root, or at `site.nav`) replaces all of
that. The build fails if the configured file is missing or the YAML is
invalid. A page omitted from this file still builds. The engine warns
about each omitted page unless it is hidden. Page paths are relative to
the file that defines the navigation. An explicit tab landing page appears in
reading order even if it has only HTML. The engine warns and skips links
that contain ASCII controls or use a script or data URL.

```yaml
tabs:
  - title: Guides
    slug: guides
    page: getting-started/_index.md
    sections:
      - title: Start here
        page: getting-started/_index.md
        items:
          - page: getting-started/first-steps.md
          - service: my-api            # an API reference
          - link: https://example.com
            title: Status
          - title: More
            items:
              - page: guide.md
```

## Front matter

A page opens with a YAML block between `---` lines. Every field is optional.
Unknown fields are ignored. A block with only unknown fields produces a
warning and the page uses filename defaults. A broken or unclosed YAML
block, an invalid field type or an unknown audience produces a warning
and skips the page. Use a single YAML document. Both delimiter lines must
have the same indentation. A UTF-8 byte order mark and trailing spaces
on the delimiter lines are allowed.

| Field | Meaning |
| --- | --- |
| `title` | The page title. Default: the file name. |
| `label` | A shorter title for the navigation. |
| `slug` | The page's path from the site root, with no extension (`features/governance`). End it with `/` or `.html` to choose how the page is written; see Page addresses. The default comes from the file's folder and name. Unicode letters and digits are preserved. Duplicate slugs get a suffix such as `-2`. |
| `order` | Sort position among its siblings. |
| `description` | One sentence. Used for cards, the meta description and agent indexes. |
| `hidden` | Build the page but leave it out of the navigation and page lists. |
| `tab` | On `_index.md`: the top-level tab the section belongs to. |
| `icon` | An icon name. A theme may draw it beside the page or section. On a top-level `_index.md` it is also the tab's icon. |
| `draft` | Leave the page out of the build. |
| `audience` | `all` (default), `agents` or `humans`. See below. |
| `action` | The one thing to do after reading: `label`, `href` (a URL, or a route of the product at `site.appURL`) and `icon`. A theme may draw it as a button. |
| `params` | Free values for the theme (strings). A page gets its section's params unless it sets its own. The engine reads none of them. |
| `layout` | The page shell that draws this page of a docs site, in place of `layout.html`: `layout: landing` is `landing.html` in a layouts folder. See below. |

### Layout

A page in a docs site's `docs/` folder, the home page included, can name the
shell that draws it:

```yaml
---
title: Welcome
layout: landing
---
```

The engine draws that page with `landing.html`, found where every template is
found: the site's `layouts/`, then the theme, its parents and the base. A
layout is a file at the top of a layouts folder, beside `layout.html`, so a
partial or a page body is never one. The built-in themes ship none: a site or
a theme adds its own. THEMES.md says what a layout gets.

A page with no `layout` is drawn by `layout.html`. A name no layouts folder
has is a warning, and the page is drawn by `layout.html`. A section does not
pass its layout to its pages.

## Audience

| `audience` | HTML page | `page.md` and `llms` files |
| --- | --- | --- |
| `all` | yes | yes |
| `humans` | yes | no |
| `agents` | no | yes, listed first under "Start here" in `AGENTS.md` |

Inside a page, `{{< agents >}}…{{< /agents >}}` and
`{{< humans >}}…{{< /humans >}}` do the same for part of a page.
Blocks can include fenced code. An HTML link to a page for agents only
produces a warning and has no page destination. The Markdown mirror still
links to the page.

Audience controls presentation, not secrecy. Everything it writes is public.

## Markdown

GitHub-flavoured Markdown, with heading IDs and attributes. Raw HTML passes
through.

- A link to another page's `.md` file becomes a link to its `.html` page.
  The mirror links to the target's Markdown file when available. Both
  formats support inline and reference links and preserve query strings
  and fragments.
- The engine also copies local images in raw HTML `<img src="...">` tags.
  Use URL encoding in paths, such as `my%20photo.png`.
- Images, video, audio, PDF and zip files a page links are copied into the
  output: images up to 5 MB, video and audio up to 100 MB, PDF and zip up to
  20 MB.
- A `mermaid` code fence draws a diagram. Its source stays in `page.md`.
- A shell code fence (`sh`, `bash`, `zsh`, `fish`, `shell`, `console`,
  `shell-session`) draws as a console.

## Shortcodes

A shortcode is a named block a theme draws. Two forms:

```text
{{< name key="value" other="value" >}}inner Markdown{{< /name >}}
{{< name key="value" >}}
```

and a fenced form with a JSON body:

````text
```name
{"key": "value"}
```
````

Parameters are named (`key="value"`) or positional (`"value"`). Use double
or single quotes, or omit quotes for one word. A tag can span lines. A
separate `/` before `>}}` makes it self-closing. A slash attached to an
unquoted URL belongs to the URL. On `item`, `open` and `open=true` start
the item open, and `open=false` keeps it closed.

Shortcodes nest. Shortcodes in inline code, indented code and fenced code
stay literal, including `partial` and audience tags. To show a tag outside
code, escape the opening braces with a backslash, as in
`\{{< icon "rocket" >}}`. An unknown name stays text.

`{{< partial "path.md" >}}` includes another file before anything else runs.
Use a relative file path inside `_partials/` or `docs/_partials/`. The first
directory takes precedence. URLs, absolute paths, `..` segments and
symlinks that leave the partial directory are invalid. A partial takes
no closing tag. Includes nest up to 8 deep. A partial can set `audience`
in its front matter to limit who sees it. Nested partials inherit this limit.

Each shortcode has `name.html` for the HTML page and, optionally, `name.md`
for `page.md`. Without `name.md`, `page.md` gets the inner Markdown.

### Built-in shortcodes

| Shortcode | Parameters | Draws |
| --- | --- | --- |
| `callout` | `type` (`note`, the default, `tip`, `warning`, `danger`), `title` | A note box. |
| `tabs`, `tab` | `tab`: `title` | Tabs; works without script. |
| `code-group` | | The code blocks inside it as tabs. |
| `steps`, `step` | `step`: `title` | A numbered procedure. |
| `cards`, `card` | `cards`: `layout` (`grid`, `list`, `path`), `columns` (positive integer). `card`: `title`, `href`, `icon`, `image`, `command`, `prompt`. | Link cards. |
| `card-plain` | as `card` | A card with no link. |
| `accordion`, `item` | `title`, `open` | Collapsible sections. |
| `figure` | `src`, `alt`, `caption` | An image with a caption. |
| `video` | `src`, `youtube` (video ID), `vimeo` (numeric ID), `poster`, `seconds`, `title`, `width`, `height` | A video. |
| `icon` | `name` | An inline icon. |
| `operation` | `id`, `service` | An API operation, embedded: method, path, summary, parameters, request body, responses, and a link to its page. |

### What a shortcode template gets

`name.html` (Go `html/template`) and `name.md` (Go `text/template`) get a
`ShortcodeData`:

| Field or method | Value |
| --- | --- |
| `.Name` | The shortcode's name. |
| `.Params` | The parameters, in order. `.Params.Get "key"`. |
| `.Data` | The fenced form's JSON body. |
| `.Get "key"`, `.Has "key"` | A parameter, else a JSON field. |
| `.PositiveInt "key"` | A positive integer value, or zero. |
| `.VideoID "youtube"`, `.VideoID "vimeo"` | A video ID for an embed, or empty for invalid input. |
| `.MarkdownDestination value` | A URL or file path escaped for a Markdown link. |
| `.MarkdownLabel value` | A single line of text escaped for a link or image label. |
| `.Inner` | The content between the tags: HTML in `name.html`, Markdown in `name.md`. |
| `.Children` | The shortcodes directly inside, for a parent to lay out (tabs, steps). |
| `.ID` | A unique ID on the page. |
| `.Blocks` | The code blocks inside, for a code group: `Title`, `Language`, `HTML`. |
| `.Operation`, `.OperationError` | For `operation`: the operation, or why there is none. |
| `.Asset "path"` | Copies a file the page refers to and returns its href. |
| `.ThemeAsset "path"` | The href of a file in the theme's assets folder, from this page: what `.Head.Asset` is to a layout. |
| `.Link "other.md"` | A page link, as Markdown links are rewritten. |
| `.AppLink "route"` | A link into the product at `site.appURL`; empty when the site sets none. |

A fenced body that is not valid JSON is a warning with the file and line, and
the block stays a code block.

## What a build writes for agents

When agent output is selected, each `all` or `agents` page writes `page.md`,
with shortcodes written through their `name.md`. The site writes `llms.txt`
(the tree, then the APIs), `llms-full.txt`, and `AGENTS.md` (what the site is,
the section map, and how to read it). For docs sites, both indexes link the
home mirror at `index.md` when available. HTML-only builds omit the
`<link rel="alternate" type="text/markdown">` link to missing mirrors.
An agent-only build also copies local media for its pages.
When using the Go API, request HTML and agent files together with
`PrintSelectedOutputs` for a directory, or call `PrintLLM` before
`PrintHTML` for one specification.

## Not yet part of the format

`access:` (protected pages), `aliases:`, search and versions are not built
yet. The engine ignores those fields today.
