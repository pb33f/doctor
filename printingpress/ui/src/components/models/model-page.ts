import {html, nothing} from 'lit';
import {customElement, property, state, query} from 'lit/decorators.js';
import '@awesome.me/webawesome/dist/components/split-panel/split-panel.js';
import '@awesome.me/webawesome/dist/components/icon/icon.js';
import '@awesome.me/webawesome/dist/components/tooltip/tooltip.js';
import {elementID} from '../../utils/icon-button.js';
import '../shared/inline-code.js';
import '../shared/code-viewer.js';
import '../shared/schema-properties.js';
import '../shared/example-selector.js';
import '../shared/media-type-selector.js';

import {TYPE_SLUG_PATH_ITEMS, collectConstraints} from '../../utils/schema.js';
import {LightElement} from '@pb33f/printing-press-components/base/light-element.js';
import {bindSplits, SCHEMA_SPLIT_POSITION} from '../../utils/content-behaviour.js';

const refSegmentToTypeSlug: Record<string, string> = {
  schemas: 'schemas',
  responses: 'responses',
  parameters: 'parameters',
  requestBodies: 'request-bodies',
  headers: 'headers',
  securitySchemes: 'security',
  examples: 'examples',
  links: 'links',
  callbacks: 'callbacks',
  pathItems: TYPE_SLUG_PATH_ITEMS,
};

@customElement('pp-model-page')
export class PpModelPage extends LightElement {

  @property({attribute: 'model-json'}) modelJson = '';
  @property() name = '';
  @property({attribute: 'component-type'}) componentType = '';
  @property({attribute: 'layout-mode'}) layoutMode = 'stacked';
  @property({attribute: 'estimated-body-height', type: Number}) estimatedBodyHeight = 0;
  @property({attribute: 'estimated-split-height', type: Number}) estimatedSplitHeight = 0;
  @property({attribute: 'property-count', type: Number}) propertyCount = 0;
  @property({attribute: 'required-count', type: Number}) requiredCount = 0;
  @property({attribute: 'has-example', type: Boolean}) hasExample = false;
  @property({attribute: 'raw-yaml'}) rawYaml = '';
  @property({attribute: 'schema-raw-yaml'}) schemaRawYaml = '';
  @property({attribute: 'schema-raw-json'}) schemaRawJson = '';
  @property({attribute: 'schema-start-line', type: Number}) schemaStartLine = 1;
  @property({attribute: 'start-line', type: Number}) startLine = 1;
  @property() location = '';
  @property({attribute: 'mock-json'}) mockJson = '';
  @state() private parsed: any = null;
  @state() private wide = typeof window !== 'undefined' ? window.innerWidth >= 900 : false;
  @state() private exampleJson = '';
  @state() private exampleHidden = false;
  private resizeObserver: ResizeObserver | null = null;
  private paneResizeObserver: ResizeObserver | null = null;
  private _sizePending = false;
  private _rafId = 0;
  private readonly ids = elementID('pp-model-page');
  private _splitRepositioning = false;
  private _splitRepositionTimer = 0;
  @query('.schema-split') splitPanel!: HTMLElement;
  @query('.schema-props-pane') propsPane!: HTMLElement;
  @query('.schema-example-pane') examplePane!: HTMLElement;
  private observedPropsPane: HTMLElement | null = null;
  private observedExamplePane: HTMLElement | null = null;
  private observedPropsContent: Element | null = null;
  private observedExampleContent: Element | null = null;

  // The server wrote this page's content; the component only gives it behaviour.
  protected canReplaceServerMarkup(): boolean {
    return false;
  }

  connectedCallback() {
    super.connectedCallback();
    if (this.serverRendered) {
      bindSplits(this);
      return;
    }
    this.wide = this.offsetWidth >= 900;
    if (typeof ResizeObserver === 'undefined') return;
    this.resizeObserver = new ResizeObserver((entries) => {
      for (const entry of entries) {
        this.wide = entry.contentRect.width >= 900;
      }
    });
    this.resizeObserver.observe(this);
    this.paneResizeObserver = new ResizeObserver(() => {
      this.sizeSplitPanel();
    });
  }

  disconnectedCallback() {
    super.disconnectedCallback();
    cancelAnimationFrame(this._rafId);
    window.clearTimeout(this._splitRepositionTimer);
    this.resizeObserver?.disconnect();
    this.resizeObserver = null;
    this.paneResizeObserver?.disconnect();
    this.paneResizeObserver = null;
    this.observedPropsPane = null;
    this.observedExamplePane = null;
    this.observedPropsContent = null;
    this.observedExampleContent = null;
  }

  updated(changed: Map<string, unknown>) {
    if (changed.has('wide') || changed.has('parsed') || changed.has('exampleJson') || changed.has('exampleHidden')) {
      this.sizeSplitPanel();
    }
    this.syncPaneObservers();
  }

  private sizeSplitPanel() {
    if (!this.splitPanel || !this.propsPane || !this.examplePane || this._sizePending || this._splitRepositioning) return;
    this._sizePending = true;
    this._rafId = requestAnimationFrame(() => {
      this._sizePending = false;
      if (!this.splitPanel || !this.propsPane || !this.examplePane || this._splitRepositioning) return;

      const propsHeight = this.measurePaneContentHeight(this.propsPane);
      const exampleHeight = this.exampleHidden ? 0 : this.measurePaneContentHeight(this.examplePane);

      const vh = document.documentElement.clientHeight || 800;
      const propCount = this.parsed?.properties ? Object.keys(this.parsed.properties).length : 0;
      const preferredHeight = this.exampleHidden ? propsHeight : Math.max(propsHeight, exampleHeight);
      const hintedHeight = this.estimatedSplitHeight > 0 ? this.estimatedSplitHeight : 0;
      const minHeight = hintedHeight || (propCount >= 6 ? 300 : 220);
      const h = Math.max(minHeight, Math.min(preferredHeight, vh * 0.75));
      const splitStyle = getComputedStyle(this.splitPanel);
      const splitPadding = parseFloat(splitStyle.paddingTop) + parseFloat(splitStyle.paddingBottom);
      const nextHeight = Math.round(h + splitPadding);
      const currentHeight = parseFloat(this.splitPanel.style.height);
      if (!Number.isFinite(currentHeight) || Math.abs(currentHeight - nextHeight) >= 1) {
        this.splitPanel.style.height = `${nextHeight}px`;
      }
    });
  }

  private handleSplitReposition() {
    this._splitRepositioning = true;
    if (this._rafId) {
      cancelAnimationFrame(this._rafId);
      this._rafId = 0;
      this._sizePending = false;
    }
    window.clearTimeout(this._splitRepositionTimer);
    this._splitRepositionTimer = window.setTimeout(() => {
      this._splitRepositioning = false;
      this.sizeSplitPanel();
    }, 120);
  }

  private measurePaneContentHeight(pane: HTMLElement): number {
    const children = Array.from(pane.children) as HTMLElement[];
    const contentHeight = children.reduce((sum, child) => {
      return sum + Math.max(child.offsetHeight, child.scrollHeight);
    }, 0);
    const style = getComputedStyle(pane);
    const padding = parseFloat(style.paddingTop) + parseFloat(style.paddingBottom);
    return contentHeight + padding;
  }

  private syncPaneObservers() {
    if (!this.paneResizeObserver || typeof ResizeObserver === 'undefined') return;
    const nextPropsPane = this.propsPane ?? null;
    const nextExamplePane = this.examplePane ?? null;
    const nextPropsContent = nextPropsPane?.firstElementChild ?? null;
    const nextExampleContent = nextExamplePane?.firstElementChild ?? null;

    if (this.observedPropsPane !== nextPropsPane) {
      if (this.observedPropsPane) this.paneResizeObserver.unobserve(this.observedPropsPane);
      if (nextPropsPane) this.paneResizeObserver.observe(nextPropsPane);
      this.observedPropsPane = nextPropsPane;
    }

    if (this.observedExamplePane !== nextExamplePane) {
      if (this.observedExamplePane) this.paneResizeObserver.unobserve(this.observedExamplePane);
      if (nextExamplePane) this.paneResizeObserver.observe(nextExamplePane);
      this.observedExamplePane = nextExamplePane;
    }

    if (this.observedPropsContent !== nextPropsContent) {
      if (this.observedPropsContent) this.paneResizeObserver.unobserve(this.observedPropsContent);
      if (nextPropsContent instanceof Element) this.paneResizeObserver.observe(nextPropsContent);
      this.observedPropsContent = nextPropsContent;
    }

    if (this.observedExampleContent !== nextExampleContent) {
      if (this.observedExampleContent) this.paneResizeObserver.unobserve(this.observedExampleContent);
      if (nextExampleContent instanceof Element) this.paneResizeObserver.observe(nextExampleContent);
      this.observedExampleContent = nextExampleContent;
    }
  }

  willUpdate(changed: Map<string, unknown>) {
    if (changed.has('modelJson') && this.modelJson) {
      try {
        this.parsed = JSON.parse(this.modelJson);
      } catch {
        this.parsed = null;
      }
    }
    if (changed.has('parsed') || changed.has('mockJson')) {
      const schema = this.parsed;
      if (schema?.example !== undefined) {
        this.exampleJson = JSON.stringify(schema.example, null, 2);
      } else {
        this.exampleJson = this.mockJson || '';
      }
    }
  }

  private renderExamples(data: any, schema: any) {
    if (data.examples) {
      const examplesMap: Record<string, string> = {};
      const descriptionsMap: Record<string, string> = {};
      for (const [name, ex] of Object.entries(data.examples as Record<string, any>)) {
        if (ex.value !== undefined) examplesMap[name] = JSON.stringify(ex.value, null, 2);
        const desc = ex.description || ex.summary || '';
        if (desc) descriptionsMap[name] = desc;
      }
      if (!Object.keys(examplesMap).length) return nothing;
      const descAttr = Object.keys(descriptionsMap).length ? JSON.stringify(descriptionsMap) : '';
      return html`<pp-example-selector mode="inline"
        examples-json=${JSON.stringify(examplesMap)}
        descriptions-json=${descAttr}></pp-example-selector>`;
    }
    const example = data.example ?? schema?.example;
    if (example !== undefined) {
      return html`<pp-example-selector mode="inline" mock-json=${JSON.stringify(example, null, 2)}></pp-example-selector>`;
    }
    return nothing;
  }

  private collectSchemaEntries(schema: any): Array<{label: string; value: unknown; isCode?: boolean}> {
    const entries: Array<{label: string; value: unknown; isCode?: boolean}> = [];
    if (schema.type) entries.push({label: 'type', value: schema.type + (schema.format ? ` (${schema.format})` : ''), isCode: true});
    if (schema.default !== undefined) entries.push({label: 'default', value: JSON.stringify(schema.default), isCode: true});
    for (const c of collectConstraints(schema)) entries.push(c);
    if (schema.enum?.length) {
      entries.push({label: 'enum', value: html`<div class="enum-grid">${schema.enum.map((v: any) => html`<span class="enum-value">${JSON.stringify(v)}</span>`)}</div>`});
    }
    return entries;
  }

  private renderPropertyGrid(entries: Array<{label: string; value: unknown; isCode?: boolean}>) {
    if (!entries.length) return nothing;
    return html`
      <div class="property-grid">
        ${entries.map(e => html`
          <div class="property-grid-entry">
            <span class="property-grid-label">${e.label}</span>
            <span class="property-grid-value">${e.isCode ? html`<code>${e.value}</code>` : e.value}</span>
          </div>
        `)}
      </div>
    `;
  }

  private renderParameter(data: any) {
    const schema = data.schema || {};
    const entries: Array<{label: string; value: unknown; isCode?: boolean}> = [
      {label: 'name', value: data.name},
      {label: 'in', value: data.in},
    ];
    if (data.required !== undefined) entries.push({label: 'required', value: String(data.required)});
    if (data.deprecated) entries.push({label: 'deprecated', value: 'true'});
    entries.push(...this.collectSchemaEntries(schema));

    return html`
      ${schema.type !== 'boolean' ? this.renderExamples(data, schema) : nothing}
      ${this.renderPropertyGrid(entries)}
    `;
  }

  private renderAsyncAPIParameter(data: any) {
    const entries: Array<{label: string; value: unknown; isCode?: boolean}> = [];
    if (data.location) entries.push({label: 'location', value: data.location, isCode: true});
    if (data.default !== undefined) entries.push({label: 'default', value: JSON.stringify(data.default), isCode: true});
    if (Array.isArray(data.enum) && data.enum.length) {
      entries.push({
        label: 'enum',
        value: html`<div class="enum-grid">${data.enum.map((value: unknown) => html`<span class="enum-value">${JSON.stringify(value)}</span>`)}</div>`,
      });
    }

    const examples: Record<string, string> = {};
    if (Array.isArray(data.examples)) {
      data.examples.forEach((value: unknown, index: number) => {
        examples[`Example ${index + 1}`] = JSON.stringify(value, null, 2);
      });
    }

    return html`
      ${Object.keys(examples).length
        ? html`<pp-example-selector mode="inline" examples-json=${JSON.stringify(examples)}></pp-example-selector>`
        : nothing}
      ${this.renderPropertyGrid(entries)}
    `;
  }

  private renderHeader(data: any) {
    const schema = data.schema || {};
    const entries: Array<{label: string; value: unknown; isCode?: boolean}> = [];
    if (data.required) entries.push({label: 'required', value: 'true'});
    if (data.deprecated) entries.push({label: 'deprecated', value: 'true'});
    entries.push(...this.collectSchemaEntries(schema));

    return html`
      ${this.renderExamples(data, schema)}
      ${this.renderPropertyGrid(entries)}
    `;
  }

  private renderContent(data: any) {
    const mediaTypes = Array.isArray(data.content)
      ? data.content
      : this.normalizeRawContent(data.content);
    if (!mediaTypes.length) return nothing;
    return html`<pp-media-type-selector content-json=${JSON.stringify(mediaTypes)} hide-ref-links></pp-media-type-selector>`;
  }

  private normalizeRawContent(content: unknown) {
    if (!content || typeof content !== 'object' || Array.isArray(content)) return [];
    return Object.entries(content as Record<string, any>).map(([mediaType, definition]) => {
      const schema = definition?.schema ?? {};
      const examples = this.normalizeRawExamples(definition);
      const normalized: Record<string, unknown> = {
        mediaType,
        schemaJson: schema ? JSON.stringify(schema) : '',
      };

      if (schema?.$ref) {
        const link = this.resolveComponentLink(schema.$ref);
        if (link) normalized.schemaRef = link;
      }

      if (schema?.type === 'array' && schema.items) {
        normalized.isArray = true;
        normalized.itemsSchemaJson = JSON.stringify(schema.items);
        if (schema.items.$ref) {
          const link = this.resolveComponentLink(schema.items.$ref);
          if (link) normalized.itemsRef = link;
        }
      }

      if (Object.keys(examples).length) {
        normalized.examples = examples;
      }

      return normalized;
    }).filter((entry) => {
      return Boolean(
        entry.schemaJson ||
        entry.schemaRef ||
        entry.itemsRef ||
        (entry.examples && Object.keys(entry.examples as Record<string, string>).length),
      );
    });
  }

  private normalizeRawExamples(definition: any) {
    const examples: Record<string, string> = {};
    if (definition?.examples && typeof definition.examples === 'object' && !Array.isArray(definition.examples)) {
      for (const [name, example] of Object.entries(definition.examples as Record<string, any>)) {
        if (example?.value !== undefined) {
          examples[name] = JSON.stringify(example.value, null, 2);
        }
      }
    }
    if (!Object.keys(examples).length && definition?.example !== undefined) {
      examples.Example = JSON.stringify(definition.example, null, 2);
    }
    return examples;
  }

  private resolveComponentLink(ref: string) {
    if (!ref || !ref.startsWith('#/components/')) return null;
    const parts = ref.replace('#/components/', '').split('/');
    if (parts.length !== 2) return null;
    const [segment, name] = parts;
    const typeSlug = refSegmentToTypeSlug[segment];
    if (!typeSlug) return null;
    return {
      name,
      componentType: segment,
      typeSlug,
      slug: this.slugify(name),
    };
  }

  private slugify(value: string) {
    let slug = value.replace(/([a-z0-9])([A-Z])/g, '$1-$2');
    slug = slug.toLowerCase();
    slug = slug.replace(/[/]/g, '-').replace(/[{}_.]/g, '-').replace(/ /g, '-');
    slug = slug.replace(/[^a-z0-9-]/g, '');
    slug = slug.replace(/-{2,}/g, '-');
    slug = slug.replace(/^-|-$/g, '');
    return slug || 'unnamed';
  }

  private renderExampleModel(data: any) {
    const entries: Array<{label: string; value: unknown; isCode?: boolean}> = [];
    if (data.summary) entries.push({label: 'summary', value: data.summary});
    if (data.externalValue) {
      entries.push({
        label: 'externalValue',
        value: html`
          <span class="example-external">
            <a href=${data.externalValue} target="_blank" rel="noreferrer">${data.externalValue}</a>
          </span>
        `,
      });
    }
    const inlineExample = data.value !== undefined
      ? html`<pp-example-selector mode="inline" mock-json=${JSON.stringify(data.value, null, 2)}></pp-example-selector>`
      : nothing;

    return html`
      ${inlineExample}
      ${this.renderPropertyGrid(entries)}
    `;
  }

  private renderSchema(schema: any) {
    const isComplex = schema.properties || schema.allOf || schema.oneOf || schema.anyOf;

    if (!isComplex) {
      const entries = this.collectSchemaEntries(schema);
      return html`
        ${schema.type !== 'boolean' && this.exampleJson
          ? html`<pp-example-selector mode="inline" mock-json=${this.exampleJson}></pp-example-selector>`
          : nothing}
        ${this.renderPropertyGrid(entries)}
      `;
    }

    const heading = schema.properties ? 'Properties' : (schema.allOf ? 'Composition' : 'Variants');

    if (this.wide && this.exampleJson) {
      return this.renderSchemaSplit(heading);
    }
    return this.renderSchemaStacked(heading);
  }

  private renderSchemaSplit(heading: string) {
    const splitStyle = this.estimatedSplitHeight > 0 ? `height: ${this.estimatedSplitHeight}px;` : '';
    const splitClass = this.exampleHidden ? 'schema-split example-hidden' : 'schema-split';
    const position = this.exampleHidden ? 100 : SCHEMA_SPLIT_POSITION;
    return html`
      <wa-split-panel class=${splitClass} position=${position} style=${splitStyle} @wa-reposition=${(event: Event) => event.target === event.currentTarget && this.handleSplitReposition()}>
        <div slot="start" class="split-pane schema-props-pane">
          <h2>${heading}</h2>
          <pp-schema-properties schema-json=${this.modelJson} compact></pp-schema-properties>
        </div>
        <wa-icon slot="divider" name="grip-vertical"></wa-icon>
        <div slot="end" class="split-pane schema-example-pane">
          ${this.exampleHidden ? this.renderExampleRestore() : html`
            <pp-example-selector mode="inline" mock-json=${this.exampleJson} hide-label show-expand
              show-visibility-toggle
              example-title="${this.name} Example"
              @pp-hide-example=${this.hideExamplePane}></pp-example-selector>
          `}
        </div>
      </wa-split-panel>
    `;
  }

  private hideExamplePane() {
    this.exampleHidden = true;
  }

  private showExamplePane() {
    this.exampleHidden = false;
  }

  // The restore button is the one the server writes, with a tooltip.
  private renderExampleRestore() {
    const id = `${this.ids}-restore`;
    return html`<button type="button" id=${id} class="example-restore" aria-label="Show example"
      @click=${this.showExamplePane}><wa-icon name="eye" aria-hidden="true"></wa-icon></button><wa-tooltip
      for=${id}>Show example</wa-tooltip>`;
  }

  private renderSchemaStacked(heading: string) {
    const style = this.estimatedBodyHeight > 0 ? `min-height: ${this.estimatedBodyHeight}px;` : '';
    return html`
      <div class="schema-stacked" style=${style}>
        ${this.exampleJson
          ? html`<pp-example-selector mode="inline" mock-json=${this.exampleJson}></pp-example-selector>`
          : nothing}
        <h2>${heading}</h2>
        <pp-schema-properties schema-json=${this.modelJson}></pp-schema-properties>
      </div>
    `;
  }

  private getReservedHeight(): number {
    if (this.wide && this.layoutMode === 'split' && this.estimatedSplitHeight > 0) {
      return this.estimatedSplitHeight;
    }
    if (this.estimatedBodyHeight > 0) {
      return this.estimatedBodyHeight;
    }
    if (this.propertyCount > 0) {
      return Math.min(640, Math.max(220, 160 + this.propertyCount * 40));
    }
    return this.hasExample ? 360 : 240;
  }

  private renderSkeletonRows(count: number) {
    return Array.from({length: Math.max(3, count || 4)}, (_, index) => html`
      <div class="skeleton-row" style=${`width: ${100 - Math.min(index * 7, 28)}%;`}></div>
    `);
  }

  private renderSkeleton() {
    const reservedHeight = this.getReservedHeight();
    const style = `min-height: ${reservedHeight}px;`;
    if (this.wide && this.layoutMode === 'split') {
      return html`
        <div class="model-skeleton model-skeleton-split" style=${style}>
          <div class="model-skeleton-pane">
            <div class="skeleton-heading"></div>
            <div class="skeleton-list">
              ${this.renderSkeletonRows(this.propertyCount)}
            </div>
          </div>
          <div class="model-skeleton-divider"></div>
          <div class="model-skeleton-pane">
            ${this.hasExample ? html`
              <div class="skeleton-example-header"></div>
              <div class="skeleton-example-block"></div>
            ` : html`
              <div class="skeleton-example-block skeleton-example-block-muted"></div>
            `}
          </div>
        </div>
      `;
    }

    return html`
      <div class="model-skeleton" style=${style}>
        ${this.hasExample ? html`
          <div class="skeleton-example-header"></div>
          <div class="skeleton-example-block"></div>
        ` : nothing}
        <div class="skeleton-heading"></div>
        <div class="skeleton-list">
          ${this.renderSkeletonRows(this.propertyCount)}
        </div>
      </div>
    `;
  }

  render() {
    if (!this.parsed) return this.renderSkeleton();
    const data = this.parsed;

    // Parameter: has "in" field
    if (data.in) return this.renderParameter(data);

    // AsyncAPI channel parameter: uses location and scalar example arrays.
    if (this.componentType === 'parameters') return this.renderAsyncAPIParameter(data);

    // Header: has "schema" but no "in" and no "properties"
    if (data.schema && !data.properties && !data.in) return this.renderHeader(data);

    // Example component: raw OpenAPI example object with value / externalValue.
    if (data.value !== undefined || data.externalValue !== undefined) return this.renderExampleModel(data);

    // Content-bearing components like responses and request bodies.
    if (data.content) return this.renderContent(data);

    // Schema (default)
    return this.renderSchema(data);
  }
}
