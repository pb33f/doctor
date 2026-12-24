# Printing Press themes

This is the contract between the Printing Press engine and a theme. A theme
that uses only what this file names keeps working when the engine changes.
`theme/theme_contract_test.go` and `contract_docs_test.go` hold the engine to
it.

The content a theme draws (front matter, shortcodes, Markdown) is in
[CONTENT.md](CONTENT.md).

## What a theme is

A theme is a folder:

```text
my-theme/
  theme.yaml
  layouts/        Go html/template files: the page shell, page bodies, partials
  shortcodes/     name.html draws a shortcode; name.md writes it for agents
  assets/         CSS, JS modules, fonts, images, icons
```

Select it in `printing-press.yaml`:

```yaml
site:
  theme: ./my-theme      # a folder, relative to this file, or a built-in name
  layouts: ./layouts     # optional: the site's own layouts; default layouts/ beside the content
```

The built-in themes are `pb33f` (the default), `simple` and `corporate`.
Built-in names take precedence. Use `./simple` to select a local folder named `simple`. A folder can extend the built-in theme of the same name. Other folders resolve from the configuration file. Declared asset directories, stylesheets and modules must exist. Local inputs must stay inside their source tree and fit within 100 MiB per file.

`base` is the embedded layer under every theme. It cannot be selected.

### theme.yaml

| Field | Meaning |
| --- | --- |
| `name` | One folder name using ASCII letters, digits, dots, underscores and hyphens. The values `.` and `..` are reserved. The engine writes the theme assets to `static/themes/<name>/`. Required. |
| `extends` | The parent theme: a built-in name, or a folder relative to this theme's folder. Optional. Up to 8 themes in a chain; a cycle is an error. |
| `palettes` | The theme's colour palettes, each light or dark. A theme with none uses its parent's. See [Palettes](#palettes). |
| `defaultPalette` | The palette a reader sees before choosing one. Empty follows the system. |
| `css` | Stylesheets, as paths in the assets folder. Pages load them in this order, after the parent's. |
| `js` | ES modules, as paths in the assets folder. Pages load them with `<script type="module">`, after the parent's. |
| `assets` | The assets folder. Default `assets`. A theme that builds its assets points this at the build output. |

Unknown fields are an error.

### Lookup order

For every file under `layouts/`, `shortcodes/` and the assets folder, the
first match wins:

1. the site's `layouts/` and `shortcodes/` (beside the layouts folder);
2. the selected theme;
3. its parents, nearest first;
4. `base`.

So a theme replaces only the files it ships. "Start from `simple` and change
the header" is `extends: simple` plus one partial. A parent's `css` and `js`
load before the child's. A file listed by both loads once.

## Try It

Try It is off by default. For a hosted OpenAPI site, set `site.tryIt: true`
in `printing-press.yaml` or pass `--try-it`. Pass `--try-it=false` to override
an enabled site. The Go config field is `TryIt` for single and aggregate builds.
File previews, webhooks and AsyncAPI pages have no live action.

Before the first request, the editor labels the documented success example
as an example when one is available for the selected JSON response type.
The model name opens the definition in a new tab. Readers can inspect fields
without losing their input or sending a request. Inline schemas have a preview
on the operation page. A live response uses the documented status and media
type, including error responses. The editor shows a schema only when both
match.

The editor builds an ordinary browser request when the reader presses Send.
It uses the first effective server's path on the docs origin. It ignores the
server's origin, omits credentials by default and rejects redirects. Send
issues a real request, including for writes. The API must enforce permissions.

To use your own session, register a module in the theme's `js` list. Set
`window.printingPressTryIt` synchronously when the module loads. For example,
a site can restrict the editor to GET requests and serve its API under `/api`.

```js
window.printingPressTryIt = {
  basePath: '/api',
  context: 'Signed-in session',
  credentials: 'same-origin',
  canExecute: operation => operation.method === 'GET',
}
```

Every setting is optional. `basePath: ''` uses the root. The browser handles
cookies. Do not put credentials in the generated files. The other hooks are:

- `choices(parameter, operation, signal)` runs when the reader opens the
  editor. Return an array of `{value, label}` or a promise of one. Return
  `undefined` for the usual schema input. One choice fills a required field.
  The signal aborts when the reader closes the editor.
- `prepareRequest(request, operation)` can set headers before sending.
  Printing Press waits for it to finish.
- `execute(request, operation)` can replace `fetch`. Return a promise of a
  browser `Response`, including for HTTP errors. Respect `request.signal` when
  the reader cancels. A custom transport owns its destination and credentials.

Operations include `id`, `method` and `path`. Each parameter has a `name` and
`in` location. The editor handles path, query and header inputs, flat query
objects, text, JSON, files and flat forms. Enter arrays one value per line.
Text previews stop at 1 MiB and binary downloads at 25 MiB. The editor
marks incomplete responses and never offers a partial file as a download.

## Pages

Every page is drawn by `layout.html` with a `theme.PageView`
(`theme/view.go`). The base `layout.html` calls `engine-layout.html`, which
draws three shapes:

| `.Shape` | Page | Helpers |
| --- | --- | --- |
| `api` | A page of an API reference. | `.IsAPI`, `.HasNav` |
| `site-nav` | A docs or catalog page with a navigation column. | `.HasNav` |
| `site` | A page with a header and no navigation column. | |

`PageView` holds:

| Field | What it is |
| --- | --- |
| `.Page` | Title, heading, description, `RelPath` (the page's file from the site root), `URL` (its address from the site root: `guides/setup/`), `Canonical` (its public address, when the site sets `site.url`), `Source` (a docs page's source file from the docs folder), `HomeHref`, `Root`, `MarkdownHref`, `Headings` (for a table of contents), `Kind` (`home`, `section`, `page`), `Icon`, `Action`, `Params` with `.Page.Param "name" "fallback"`, and for a page that names a layout, `Layout` and `Body`. |
| `.Site` | Title, `Kind` (`docs`, `catalog`, empty for one API), `Brand`, and `Nav`: the whole navigation tree with hrefs relative to the page, for a theme that draws its own navigation. `.Site.Nav.Current` is the active tab. `URL` is the site's public address, or empty. `.Site.Link "guides/setup.md"` is the href, from this page, of a docs page named by its source file; empty for a file that is not a page. |
| `.Head` | `.Head.Static "name"` is the href of an engine asset. `.Head.Asset "name"` is the href of a theme asset. `.Head.Script` is the engine bundle. `.Head.Extra` are page stylesheets. `.Head.BaseHref` is set for portable builds. |
| `.Header` | The site title link and the version menu. |
| `.Hero`, `.Footer` | The title block and the footer settings. |
| `.Theme` | `Name`, `Palettes`, `DefaultPalette`, `CSS`, `JS`, filled in by the engine; `.Theme.SchemeSwitch` and `.Theme.ExtraPalettes` for drawing palette switches. |
| `.Engine` | Fragments the engine draws: `HTMLAttrs`, `BodyAttrs`, `Nav`, `SiteNav`, `HeaderTools`, `Breadcrumb`, `BeforeContent`, `AfterBody`. |
| `.Content` | The page body, already drawn. |
| `.Embedded` | The page is shown inside another page. |

### Named layouts

A page of a docs site can name the shell that draws it, with `layout:` in its
front matter (CONTENT.md). `layout: landing` is `landing.html` at the top of a
layouts folder, beside `layout.html`, found in the usual lookup order. The
layout gets the same `PageView`. `.Page.Body` is the page's own content with
nothing around it: no breadcrumb, title block or page lists. `.Content` is
still the body as `layout.html` would place it. A layout that draws its own
frame uses `.Page.Body`:

```html
<!doctype html>
<html lang="en"{{template "partials/html-class.html" .}}{{.Engine.HTMLAttrs}}>
{{template "partials/head.html" .}}
<body><main>{{.Page.Body}}</main>{{.Engine.AfterBody}}</body>
</html>
```

The built-in themes ship no named layouts.

### Linking pages from a layout

A layout never writes a page's file name. A page's address depends on its
slug and on the site's URL form (CONTENT.md, Page addresses), so a
hand-written `guides/setup.html` breaks when either changes. Use:

- `.Site.Link "guides/setup.md"` for a page, by its source file from the
  docs folder. The home page is `_index.md`.
- `.Page.HomeHref` for the home page.
- `.Site.Nav` for the navigation tree, whose hrefs are ready to place.
- `{{if eq .Page.Source "guides/setup.md"}}` to mark the current page.

`.Site.Link`, `.Site.URL`, `.Page.Source` and `.Page.Canonical` are filled on
the pages of the docs folder. On an API reference page they are empty, so a
partial that both kinds of page share guards the link:
`{{with .Site.Link "guides/setup.md"}}<a href="{{.}}">Setup</a>{{end}}`.

A layout with its own `<head>` adds the canonical link itself:
`{{with .Page.Canonical}}<link rel="canonical" href="{{.}}">{{end}}`. The
built-in heads have it.

`.Engine` fragments are opaque. Place each one where it belongs and do not
depend on the markup inside. On an API page, `.Engine.Nav`,
`.Engine.BodyAttrs` and `.Engine.AfterBody` must be on the page, or the page
does not hydrate.

### Page bodies

A theme replaces a page body by shipping a file with the same path under
`layouts/`.

| Template | Page | Data |
| --- | --- | --- |
| `api/root.html` | The API overview | `render.PageData[*model.RootPage]` |
| `api/operation.html` | An operation or webhook | `render.PageData[*model.OperationPage]` |
| `api/model.html` | A model | `render.PageData[*model.ModelPage]` |
| `api/tag-index.html` | A tag | `render.PageData[*model.NavTag]` |
| `api/models-index.html` | All models | `render.PageData[[]*model.NavModelGroup]` |
| `api/model-type-index.html` | The models of one type | `render.PageData[*model.NavModelGroup]` |
| `api/diagnostics.html` | Lint results | `render.PageData[*model.DiagnosticsPage]` |
| `content/page.html` | A guide page of an API | `render.PageData[*model.ContentPage]` |
| `content/index.html` | The guide list of an API | `render.PageData[[]render.GuideCard]` |
| `docs/page.html` | A docs site page | the engine's docs page view |
| `catalog/root.html` | A catalog home | the engine's catalog view |
| `catalog/version.html` | One version of a catalog service | the engine's catalog view |

The API bodies are large. Most themes keep them and restyle them with CSS.

### Partials

Templates are parsed exactly as written. Use Go template trim markers only
where surrounding whitespace is optional. A site can replace any file the
selected shell calls. All built-in shells call `head-extra.html`,
`html-attrs.html` and `theme-assets.html` on every page.

The base and pb33f shells use `engine-layout.html` and the general shell
partials below. Simple and corporate supply their own shells. In those
themes, replace `simple-head.html` or `simple-api-head.html` and
`simple-footer.html`. Simple uses `simple-header.html`. Corporate uses
`corporate-brand.html`. Neither uses the base `head.html`, `html-class.html`,
`doc-header.html`, `site-header.html`, `footer.html` or `palette-switch.html`.

| Partial | Purpose |
| --- | --- |
| `layout.html` | The page shell. Every page starts here. |
| `engine-layout.html` | The base shell for all three shapes. |
| `partials/head.html` | The `<head>`. |
| `partials/head-extra.html` | Extra head content, such as font preloads. Empty in base. |
| `partials/html-attrs.html` | Attributes for `<html>`. Empty in base. |
| `partials/html-class.html` | A class attribute for `<html>`. Empty in base. |
| `partials/theme-assets.html` | The theme's `css` and `js`, between `author-assets` and `site-assets`, then `palette`. |
| `partials/palette.html` | The palette script tag. |
| `partials/palette-switch.html` | Palette buttons drawn from the theme's palettes. |
| `partials/author-assets.html` | The icon sheet and the copy buttons. |
| `partials/site-assets.html` | The site stylesheet, `pp-site.css`. |
| `partials/favicon.html` | The site icon in the document head. |
| `partials/header-links.html` | The links configured for the site header. |
| `partials/site-title.html` | The site logo and title inside the home link. |
| `partials/doc-header.html` | The header of a page with a navigation column. |
| `partials/site-header.html` | The header of a page with no navigation column. |
| `partials/hero.html` | The title block of a site page. |
| `partials/footer.html` | The footer. |
| `api/partials/breadcrumb.html` | A breadcrumb. The engine also draws it into `.Engine.Breadcrumb`. |
| `api/partials/operation-item.html` | One operation in a list. |
| `api/partials/tag-cards.html` | The tag cards of the API overview and tag pages. |
| `api/partials/model-cards.html` | The card grid of a model group. |
| `api/partials/component-ref.html` | A link to a component. |
| `api/partials/code-sample.html` | A highlighted code sample. |
| `api/partials/security-badge.html` | The type of a security scheme. |
| `api/partials/source.html` | Where a page's content is defined. |
| `api/partials/external-examples.html` | Examples the spec links but the build does not fetch. |
| `api/partials/asyncapi-action.html` | The send or receive badge. |
| `api/partials/asyncapi-model.html` | The AsyncAPI part of a model page. |
| `catalog/partials/card.html` | A catalog card. |
| `catalog/partials/diagnostics.html` | A card's lint count. |
| `catalog/partials/version-picker.html` | The version menu. |
| `catalog/partials/warnings.html` | Specifications that did not render. |
| `content/partials/guide-card.html` | One page card in a list of pages. |
| `content/partials/guide-cards.html` | A grid of page cards. |

### The head

A theme that writes its own head must include
`{{template "partials/theme-assets.html" .}}` once, after the engine's
stylesheets. That one include loads, in this order:

1. the icon sheet (`pp-icons.css`) and the copy-button script;
2. the theme's `css`, parents first;
3. the theme's `js` modules, parents first;
4. the site stylesheet (`pp-site.css`), so a site's own styles win in every
   theme;
5. the palette script (`pp-palette.js`), last, so the first paint waits for
   the styles and shows the reader's palette.

On API pages the head must also load the engine's stylesheets
(`webawesome.css`, `printing-press.css` and `chroma.css` in the `page` layer,
`printing-press-components.css`, `printing-press-ui.css`) and
`<script defer src="{{.Head.Script}}">`. Copy `partials/head.html` and change
what you need.

### Template functions

Every template can call these:

| Function | Use |
| --- | --- |
| `raw` | Mark a trusted string as HTML. |
| `lower`, `split`, `add` | Text and numbers. |
| `css` | Mark a trusted string as a CSS value. |
| `icon` | An icon from the icon sheet, by name. |
| `copyButton` | A copy button for text. |
| `httpMethod`, `operationPath`, `modelIcon` | The engine's method tag, path and model icon markup. |
| `quote`, `indent` | Markdown helpers for `name.md` shortcodes. |

The other functions in `render/template_funcs.go` serve the API page bodies.
A theme that replaces a body can call them, but they are not part of this
contract.

## Styles

### Browser support and builds

Component styles require [CSS @scope](https://developer.mozilla.org/docs/Web/CSS/Reference/At-rules/@scope#browser_compatibility).
Support starts in Chromium 118, Firefox 146 and Safari 17.4. Safari 26.0
through 26.3 have partial support for scoped form controls. Test form styling
in Safari 26.4 or later.

Run `make deps build-ui` from `printingpress/` to build both the full and lite
bundles. The lockfile pins a checksummed source archive of the components.
The UI commands run `npm run build:components` explicitly with the locked
TypeScript compiler. Installation with `npm ci --ignore-scripts` is supported.


### Cascade layers

The engine declares five layers:
`@layer pp-base, pp-host, page, pp-reset, pp-host-nested;`

- `pp-base`: library defaults, including every `--pp-*` token default.
- `pp-host`: a component's rules about itself.
- `page`: page stylesheets. `printing-press.css`, `chroma.css` and the page's
  extra sheets are imported into it.
- `pp-reset`: inside a component, page rules stop.
- `pp-host-nested`: host rules for components inside components.

The rules about a component's insides are not layered, so they win.

A theme stylesheet linked through `css` is not layered. It beats every
layered rule, whatever its selector. That is the normal way to restyle the
engine. A theme that wants its rules under the components imports its sheet
into the `page` layer from its own head, as `pb33f` does.

### Tokens

The engine reads its look from custom properties. `printing-press-components.css`
sets a default for most of them in `pp-base`. A theme sets them on `:root`, and
on `:root[data-pp-scheme]` or `:root[data-pp-palette]` for its other palettes.

| Family | What it styles | A theme |
| --- | --- | --- |
| `--pp-color-*` | Text, surfaces, borders, primary and secondary, ok, warn and error, and their soft tints. | must set |
| `--pp-font-*` | The mono fonts and the type scale. | must set the fonts |
| `--pp-http-*` | Method tag colours and borders, by method. | should set |
| `--pp-text-case` | Case of structural labels (`uppercase` or `none`). | may set |
| `--pp-rule-*` | Dashed and dotted rule styles (`dashed`, `dotted` or `solid`). | may set |
| `--pp-icon-size-*` | Icon sizes. | may set |
| `--pp-space`, `--pp-padding` | Spacing. | may set |
| `--pp-diagram-*` | Mermaid and class diagram colours and fonts. | should set |
| `--pp-class-*` | Class diagram cards, labels and legends. | may set |
| `--pp-graph-*` | The dependency explorer. | may set |
| `--pp-popover-*` | Reference popovers. | may set |
| `--pp-field-legend` | Set to `flex` to explain required and optional field markers in Try It previews. Defaults to `none`. | may set |
| `--pp-split-position` | The navigation column width. The layout sets it. | do not set |
| `--pp-page-nav-start` | Set to `hidden` to start the "on this page" panel folded to its edge tab, for a theme whose pages have no free column. A reader's own choice wins. | may set |
| `--pp-header-height` | The header height, for sticky offsets. | may set |
| `--pp-section-heading-size` | Section heading size on API pages. | may set |
| `--pp-cards-columns`, `--pp-model-card-min` | Card grid columns and the minimum card width. | may set |
| `--pp-constraint-*`, `--pp-constraints-*` | Schema constraint labels. | may set |
| `--pp-op-path-*` | Operation path decoration. | may set |
| `--pp-glow` | The text and box glow (pb33f). | may set |
| `--pp-get`, `--pp-put`, `--pp-post`, `--pp-patch`, `--pp-delete`, `--pp-options`, `--pp-head`, `--pp-trace` | Method colours in the navigation preview. | should set |

Web Awesome components read `--wa-*` tokens. A theme sets those too.

## Palettes

A palette is one set of colours: light, dark, or any other. Each palette
belongs to a scheme, light or dark, which Web Awesome, the browser's own
controls and the reader's system setting understand.

### Declaring them

```yaml
palettes:
  - light                 # a bare name: light and dark need nothing more
  - dark
  - name: tektronix       # any other name needs a scheme
    scheme: dark
    label: Tektronix 4010 Mode   # the name on its switch; default: the name
    icon: display                # the icon on its own switch
defaultPalette: dark      # optional; without it, the page follows the system
```

Names are lower-case letters, digits and dashes. A theme with no `palettes`
uses its parent's, with the parent's `defaultPalette`.

### What a page carries

`pp-palette.js` runs in the head of every page, after the stylesheets and
before the first paint. It puts the active palette on `<html>`:

| On `<html>` | Value |
| --- | --- |
| `data-pp-palette` | The palette's name. |
| `data-pp-scheme` | `light` or `dark`. |
| class `wa-light` or `wa-dark` | For Web Awesome. |
| `style="color-scheme: …"` | For the browser's own controls. |

A theme keys its colours on these. Use `data-pp-scheme` for anything that
depends only on light or dark, and `data-pp-palette` for one palette:

```css
:root { --pp-color-background: #fff; }
:root[data-pp-scheme="dark"] { --pp-color-background: #111; }
:root[data-pp-palette="tektronix"] { --pp-color-text: #3f3; }
```

Do not use `@media (prefers-color-scheme)` for palette colours: the reader's
choice must win over the system.

A theme that others extend writes its palette rules as
`:root:where([data-pp-scheme="dark"])`. That has the specificity of `:root`,
so a child theme that maps the same tokens on plain `:root` still wins, as
`corporate` does over `simple`.

The palette a reader sees is their stored choice (stored per theme, under
`pp-palette:<theme name>`), else `defaultPalette`, else the first palette of
the system's scheme, else the first palette. While a reader has made no
choice, the page follows a change of the system setting. The script fires
`pp-palette-change` on `window` (`detail.palette`, `detail.scheme`) after
every change, and `window.ppPalette.set(name)` sets a palette from a host
page.

### Switches

Any button can switch the palette. No component is needed:

| Button | Does |
| --- | --- |
| `data-pp-palette-toggle` | Swaps light and dark: the first palette of the other scheme. |
| `data-pp-palette-toggle="name"` | Turns that palette on, and back off to the palette before it. |
| `data-pp-palette-set="name"` | Shows that palette. `"system"` follows the system again. |

The script sets `aria-pressed` on the last two. It labels a button from
`data-pp-label-light` and `data-pp-label-dark` (a light/dark swap, by the
scheme showing) or `data-pp-label-on` and `data-pp-label-off` (a palette's
own switch), and sets the `name` of its `wa-icon` from `data-pp-icon-light`
and `data-pp-icon-dark`. The label becomes `aria-label` and `title`; with
`data-pp-tooltip`, a `wa-tooltip` beside the button instead of a title.

`partials/palette-switch.html` draws these buttons from the theme's palettes:
one light/dark swap when the theme has both schemes, and one switch for each
palette beyond the first of its scheme. `pb33f` shows it in its headers.
`simple` and `corporate` show no switch and follow the system.

## Web components

A theme ships web components as ES modules in `js`. The engine copies them
and loads them as modules. It never runs Node, so ship built files.

Rules:

- **Light DOM.** Extend `LightElement` from `@pb33f/printing-press-components`,
  so theme CSS and tokens reach the component.
- **Nothing moves on load.** The server writes the markup a reader sees
  first, through a template or a shortcode. The component adds behaviour. A
  component that replaces server markup carries `data-pp-ssr` on its element
  and renders the same thing.
- **Do not define a tag the engine defines.** The engine bundle defines the
  `pp-*` elements and these Web Awesome elements: `wa-button`, `wa-tooltip`,
  `wa-icon`, `wa-split-panel`, `wa-drawer`, `wa-dialog`, `wa-dropdown`,
  `wa-dropdown-item`, `wa-details`, `wa-popup`, `wa-spinner`, `wa-badge`,
  `wa-format-number`. A second definition throws. Use a theme prefix for your
  own tags.
- **Bundle what you need.** On API pages the engine bundle runs first: module
  and deferred scripts run in document order. Docs pages in `simple` and
  `corporate` load no engine bundle, so a theme module cannot depend on it.

## The site layer

A site adds to any theme without a theme of its own:

| Path (beside the docs folder) | Effect |
| --- | --- |
| `layouts/` | Replaces any layout or partial above. |
| `shortcodes/` | Adds or replaces shortcodes. |
| `assets/css/*.css` | Copied to `static/site-css/`. The generated `pp-site.css` imports each file in filename order after the theme. Relative `url()` and `@import` paths resolve from `static/site-css/`. |
| `assets/icons/*.svg` | Site icons, by file name. `name.color.svg` keeps its own colours; `name.light.svg` and `name.dark.svg` are a pair: the dark file shows in every dark palette. |

## Stability

Stable: the file names, `theme.yaml` fields and lookup order, the palette
attributes, buttons and script, the `PageView` fields, the template functions
in the table, the shortcode data in CONTENT.md, the token families, and the
head order.

Not stable: the markup inside `.Engine` fragments, the engine's class names,
the API page bodies' internal partial arguments, and functions not in the
table. A theme that depends on them may break on any engine change.

## Open work

- Theme sources from git and npm (only local folders and built-in names
  today).
- `access:` for protected pages, search, and versions.
