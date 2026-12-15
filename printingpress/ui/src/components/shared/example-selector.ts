import {html, nothing} from 'lit';
import {customElement, property, state} from 'lit/decorators.js';
import '@awesome.me/webawesome/dist/components/dropdown/dropdown.js';
import '@awesome.me/webawesome/dist/components/dropdown-item/dropdown-item.js';
import '@awesome.me/webawesome/dist/components/button/button.js';
import '@awesome.me/webawesome/dist/components/icon/icon.js';
import '@awesome.me/webawesome/dist/components/tooltip/tooltip.js';
import {elementID} from '../../utils/icon-button.js';
import type {ShowExampleDetail} from './example-drawer.js';
import {renderMarkdown} from '../../utils/markdown.js';
import '../shared/code-viewer.js';
import {LightElement} from '@pb33f/printing-press-components/base/light-element.js';
import {bindExampleActions} from '../../utils/content-behaviour.js';

interface ExamplesData {
  mockJson?: string;
  examples?: Record<string, string>;
}

@customElement('pp-example-selector')
export class PpExampleSelector extends LightElement {

  // Accepts a JSON object with { mockJson, examples }
  @property({attribute: 'examples-data'}) examplesData = '';
  // Or individual attributes for inline use in Lit templates
  @property({attribute: 'mock-json'}) mockJson = '';
  @property({attribute: 'examples-json'}) examplesJson = '';
  @property({attribute: 'descriptions-json'}) descriptionsJson = '';
  @property() mode: 'drawer' | 'inline' = 'drawer';
  @property({attribute: 'code-language'}) codeLanguage: 'json' | 'yaml' | 'xml' = 'json';
  @property({type: Boolean, attribute: 'hide-label'}) hideLabel = false;
  @property({type: Boolean, attribute: 'show-expand'}) showExpand = false;
  @property({type: Boolean, attribute: 'show-visibility-toggle'}) showVisibilityToggle = false;
  @property({attribute: 'example-title'}) exampleTitle = 'Example';

  @state() private entries: Array<{key: string; json: string}> = [];
  @state() private descriptions: Record<string, string> = {};
  @state() private selectedIndex = 0;
  private readonly ids = elementID('pp-example-selector');

  // Server-written examples are never drawn again; the drawer draws its own.
  protected canReplaceServerMarkup(): boolean {
    return false;
  }

  connectedCallback() {
    super.connectedCallback();
    if (this.serverRendered) {
      bindExampleActions(this, () => this.exampleTitle, () => this.codeLanguage);
    }
  }

  willUpdate(changed: Map<string, unknown>) {
    if (changed.has('examplesData') || changed.has('mockJson') || changed.has('examplesJson') || changed.has('descriptionsJson') || changed.has('codeLanguage') || changed.has('mode')) {
      this.buildEntries();
    }
  }

  private buildEntries() {
    const entries: Array<{key: string; json: string}> = [];
    let mock = this.mockJson;
    let examples: Record<string, string> = {};

    // Parse composite data attribute
    if (this.examplesData) {
      try {
        const data: ExamplesData = JSON.parse(this.examplesData);
        if (data.mockJson) mock = data.mockJson;
        if (data.examples) examples = data.examples;
      } catch { /* ignore */ }
    }

    // Parse individual examples-json attribute
    if (this.examplesJson) {
      try {
        examples = {...examples, ...JSON.parse(this.examplesJson)};
      } catch { /* ignore */ }
    }

    // Named examples first
    for (const [key, json] of Object.entries(examples)) {
      if (json) entries.push({key, json});
    }

    // Generated mock last
    if (mock) {
      const duplicate = entries.some(entry => entry.json === mock);
      if (!duplicate && !this.matchesFormattedExample(mock, entries)) {
        entries.push({key: '', json: mock});
      }
    }

    this.entries = entries;
    this.selectedIndex = 0;

    if (this.descriptionsJson) {
      try {
        this.descriptions = JSON.parse(this.descriptionsJson);
      } catch { this.descriptions = {}; }
    } else {
      this.descriptions = {};
    }
  }

  // Only compare formatted JSON for inline mocks with a named alternative.
  // Keep the original text for Copy, including whitespace inside strings.
  private matchesFormattedExample(mock: string, entries: {json: string}[]) {
    if (this.mode !== 'inline' || this.codeLanguage !== 'json' || !entries.length) return false;
    const formatted = this.formatExample(mock);
    return entries.some(entry => this.formatExample(entry.json) === formatted);
  }

  private formatExample(code: string) {
    if (this.codeLanguage !== 'json') return code;
    try { return JSON.stringify(JSON.parse(code), null, 2); }
    catch { return code; }
  }

  private showExample(entry: {key: string; json: string}) {
    const event = new CustomEvent<ShowExampleDetail>('pp-show-example', {
      bubbles: true,
      composed: true,
      detail: {title: entry.key, json: this.formatExample(entry.json), language: this.codeLanguage},
    });
    this.dispatchEvent(event);
  }

  private handleSelect(e: CustomEvent) {
    const value = e.detail?.item?.value;
    if (value === undefined) return;
    const idx = parseInt(value, 10);
    if (idx >= 0 && idx < this.entries.length) {
      this.showExample(this.entries[idx]);
    }
  }

  render() {
    if (!this.entries.length) return nothing;

    if (this.mode === 'inline') {
      return this.renderInline();
    }

    // Single entry: simple button
    if (this.entries.length === 1) {
      const entry = this.entries[0];
      return html`
        <div class="selector">
          <button @click=${() => this.showExample(entry)}>${entry.key}</button>
        </div>
      `;
    }

    // Multiple entries: a dropdown
    return html`
      <div class="selector">
        <wa-dropdown skidding="5" distance="5" @wa-select=${this.handleSelect}>
          <wa-button slot="trigger" with-caret>View Example...</wa-button>
          ${this.entries.map((entry, i) => html`
            <wa-dropdown-item value="${i}">${entry.key}</wa-dropdown-item>
          `)}
        </wa-dropdown>
      </div>
    `;
  }

  private inlineLabel(key: string) {
    if (!key) return 'Generated example';
    return key.toLowerCase().includes('example') ? key : `${key} Example`;
  }

  private expandToDrawer(code: string) {
    this.dispatchEvent(new CustomEvent('pp-show-example', {
      bubbles: true,
      composed: true,
      detail: {
        title: this.exampleTitle,
        json: code,
        language: this.codeLanguage,
      },
    }));
  }

  private requestHideExample() {
    this.dispatchEvent(new CustomEvent('pp-hide-example', {
      bubbles: true,
      composed: true,
    }));
  }

  // An example action: the button and tooltip the server writes (content_example.go).
  private renderAction(action: string, icon: string, label: string, tooltip: string, onClick: () => void) {
    const id = `${this.ids}-${action}`;
    return html`<button type="button" id=${id} class="floating-action floating-${action}" aria-label=${label}
      @click=${onClick}><wa-icon name=${icon} aria-hidden="true"></wa-icon></button><wa-tooltip for=${id}>${tooltip}</wa-tooltip>`;
  }

  private renderInline() {
    const current = this.entries[this.selectedIndex];
    const desc = this.descriptions[current.key];
    const code = current.json;
    return html`
      <div class="example-toolbar">
        ${this.hideLabel
          ? html`<span class="example-language">${this.codeLanguage.toUpperCase()}</span>`
          : this.entries.length === 1 ? html`<span class="inline-example-label">${this.inlineLabel(current.key)}</span>` : nothing}
        ${this.entries.length > 1 ? html`
          <select class="pp-example-select" aria-label="Example"
              @change=${(event: Event) => this.selectedIndex = (event.currentTarget as HTMLSelectElement).selectedIndex}>
            ${this.entries.map((entry, i) => html`<option value=${i} .selected=${i === this.selectedIndex}>${this.inlineLabel(entry.key)}</option>`)}
          </select>
        ` : nothing}
        <div class="floating-actions">
          ${this.showVisibilityToggle
            ? this.renderAction('hide', 'eye-slash', 'Hide example', 'Hide example', () => this.requestHideExample())
            : nothing}
          ${this.showExpand
            ? this.renderAction('expand', 'arrows-fullscreen', 'Expand', 'View expanded example', () => this.expandToDrawer(code))
            : nothing}
          ${this.renderAction('copy', 'copy', 'Copy example to clipboard', 'Copy example to clipboard',
            () => void navigator.clipboard.writeText(code))}
        </div>
      </div>
      <div class="pp-example-entry">
        <pp-code-viewer .code=${code} .language=${this.codeLanguage}
            ?pretty=${this.codeLanguage === 'json'}></pp-code-viewer>
      </div>
      ${desc ? renderMarkdown(desc, {className: 'inline-example-desc pp-markdown'}) : nothing}
    `;
  }
}
