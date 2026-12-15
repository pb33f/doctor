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

A specification file with a `docs/` folder beside it is a docs site too, with
that one API.

## Navigation

Without `nav.yaml`, the folders are the navigation:

- top-level pages form the home tab's Guides section;
- each top-level folder is a tab; folders whose `_index.md` names the same
  `tab:` share one;
- a folder's pages form a section; each subfolder is a section, and deeper
  folders nest inside it;
- API references form an APIs tab.

Pages sort by `order`, then by title. A folder's title is its `_index.md`
`label`, else its `title`, else its folder name.

`nav.yaml` (in `docs/`, at the site root, or at `site.nav`) replaces all of
that. When it exists, it is the whole navigation:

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
Unknown fields are ignored. A block that cannot be parsed, or has no known
field, is a warning: the page uses its file name for its title and slug.

| Field | Meaning |
| --- | --- |
| `title` | The page title. Default: the file name. |
| `label` | A shorter title for the navigation. |
| `slug` | The page's URL name. Default: the file name. |
| `order` | Sort position among its siblings. |
| `description` | One sentence. Used for cards, the meta description and agent indexes. |
| `hidden` | Build the page but leave it out of the navigation and page lists. |
| `tab` | On `_index.md`: the top-level tab the section belongs to. |
| `icon` | An icon name. A theme may draw it beside the page or section. On a top-level `_index.md` it is also the tab's icon. |
| `draft` | Leave the page out of the build. |
| `audience` | `all` (default), `agents` or `humans`. See below. |
| `action` | The one thing to do after reading: `label`, `href` (a URL, or a route of the product at `site.appURL`) and `icon`. A theme may draw it as a button. |
| `params` | Free values for the theme (strings). A page gets its section's params unless it sets its own. The engine reads none of them. |

## Audience

| `audience` | HTML page | `page.md` and `llms` files |
| --- | --- | --- |
| `all` | yes | yes |
| `humans` | yes | no |
| `agents` | no | yes, listed first under "Start here" in `AGENTS.md` |

Inside a page, `{{< agents >}}…{{< /agents >}}` and
`{{< humans >}}…{{< /humans >}}` do the same for part of a page.

Audience controls presentation, not secrecy. Everything it writes is public.

## Markdown

GitHub-flavoured Markdown, with heading IDs and attributes. Raw HTML passes
through.

- A link to another page's `.md` file becomes a link to its `.html` page.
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

Parameters are named (`key="value"`) or positional (`"value"`). Shortcodes
nest. Inside a code fence a shortcode is text. An unknown name stays text.

`{{< partial "path.md" >}}` includes another file before anything else runs.
Includes nest up to 8 deep.

Each shortcode has `name.html` for the HTML page and, optionally, `name.md`
for `page.md`. Without `name.md`, `page.md` gets the inner Markdown.

### Built-in shortcodes

| Shortcode | Parameters | Draws |
| --- | --- | --- |
| `callout` | `type` (`note`, the default, `tip`, `warning`, `danger`), `title` | A note box. |
| `tabs`, `tab` | `tab`: `title` | Tabs; works without script. |
| `code-group` | | The code blocks inside it as tabs. |
| `steps`, `step` | `step`: `title` | A numbered procedure. |
| `cards`, `card` | `cards`: `layout` (`grid`, `list`, `path`), `columns`. `card`: `title`, `href`, `icon`, `image`, `command`, `prompt`. | Link cards. |
| `card-plain` | as `card` | A card with no link. |
| `accordion`, `item` | `title`, `open` | Collapsible sections. |
| `figure` | `src`, `alt`, `caption` | An image with a caption. |
| `video` | `src`, `youtube`, `vimeo`, `poster`, `seconds`, `title`, `width`, `height` | A video. |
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
| `.Inner` | The content between the tags: HTML in `name.html`, Markdown in `name.md`. |
| `.Children` | The shortcodes directly inside, for a parent to lay out (tabs, steps). |
| `.ID` | A unique ID on the page. |
| `.Blocks` | The code blocks inside, for a code group: `Title`, `Language`, `HTML`. |
| `.Operation`, `.OperationError` | For `operation`: the operation, or why there is none. |
| `.Asset "path"` | Copies a file the page refers to and returns its href. |
| `.Link "other.md"` | A page link, as Markdown links are rewritten. |
| `.AppLink "route"` | A link into the product at `site.appURL`; empty when the site sets none. |

A fenced body that is not valid JSON is a warning with the file and line, and
the block stays a code block.

## What a build writes for agents

Every page with `audience` `all` or `agents` writes `page.md` beside its HTML,
with shortcodes written through their `name.md`. The site writes `llms.txt`
(the tree, then the APIs), `llms-full.txt`, and `AGENTS.md` (what the site is,
the section map, and how to read it). HTML pages link their `page.md` with
`<link rel="alternate" type="text/markdown">`.

## Not yet part of the format

`access:` (protected pages), `aliases:`, `layout:`, search and versions are
not built yet. The engine ignores those fields today.
