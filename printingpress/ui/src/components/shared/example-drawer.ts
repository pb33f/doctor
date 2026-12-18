import {html} from 'lit';
import {customElement, state, query} from 'lit/decorators.js';
import '@awesome.me/webawesome/dist/components/drawer/drawer.js';
import type WaDrawer from '@awesome.me/webawesome/dist/components/drawer/drawer.js';
import {elementID, iconButton} from '../../utils/icon-button.js';
import './code-viewer.js';
import type {PpCodeViewer} from './code-viewer.js';
import {LightElement} from '@pb33f/printing-press-components/base/light-element.js';

export interface ShowExampleDetail {
  title: string;
  json: string;
  yaml?: string;
  language?: 'json' | 'yaml' | 'xml';
  rawMode?: boolean;
  highlightLines?: string;
  startLine?: number;
  location?: string;
  method?: string;
  path?: string;
  componentType?: string;
}

@customElement('pp-example-drawer')
export class PpExampleDrawer extends LightElement {

  @state() private exampleTitle = '';
  @state() private json = '';
  @state() private yaml = '';
  @state() private format: 'json' | 'yaml' | 'xml' = 'json';
  @state() private rawMode = false;
  @state() private highlightLines = '';
  @state() private startLine = 1;
  @state() private location = '';
  @state() private method = '';
  @state() private path = '';
  @state() private componentType = '';
  @query('wa-drawer') private drawer?: WaDrawer;
  private readonly ids = elementID('pp-example-drawer');

  connectedCallback() {
    super.connectedCallback();
    document.addEventListener('pp-show-example', this.handleShowExample);
  }

  disconnectedCallback() {
    super.disconnectedCallback();
    document.removeEventListener('pp-show-example', this.handleShowExample);
  }

  private handleShowExample = (e: Event) => {
    const detail = (e as CustomEvent<ShowExampleDetail>).detail;
    const problems = document.querySelector('pp-problems-drawer') as HTMLElement | null;
    const problemsDrawer = problems?.querySelector('wa-drawer');
    if (problemsDrawer) problemsDrawer.open = false;
    this.exampleTitle = detail.title;
    this.json = detail.json;
    this.yaml = detail.yaml || '';
    this.rawMode = detail.rawMode ?? false;
    this.highlightLines = detail.highlightLines || '';
    this.startLine = detail.startLine ?? 1;
    this.location = detail.location || '';
    this.method = detail.method || '';
    this.path = detail.path || '';
    this.componentType = detail.componentType || '';
    if (detail.language) {
      this.format = detail.language;
    } else {
      const specFmt = document.body.getAttribute('data-spec-format');
      if (specFmt === 'yaml' && detail.yaml) {
        this.format = 'yaml';
      } else if (specFmt === 'json' && detail.json) {
        this.format = 'json';
      } else {
        this.format = detail.yaml ? 'yaml' : 'json';
      }
    }
    this.updateComplete.then(() => {
      if (this.drawer) this.drawer.open = true;
    });
  };

  private get copyText(): string {
    const viewer = this.querySelector('pp-code-viewer') as PpCodeViewer | null;
    if (viewer) return viewer.displayCode;
    if (this.format === 'yaml' && this.yaml) return this.yaml;
    return this.json;
  }

  private async copyCurrentCode() {
    const code = this.copyText;
    if (!code) return;
    await navigator.clipboard.writeText(code);
  }

  private renderHeader() {
    if (this.method && this.path) {
      return html`
        <div class="rich-header">
          <pp-http-method method=${this.method}></pp-http-method>
          <pp-render-operation-path path=${this.path} nowrap></pp-render-operation-path>
        </div>
      `;
    }
    if (this.componentType) {
      return html`
        <div class="component-header">
          <pp-model-icon icon=${this.componentType} size="large"></pp-model-icon>
          <span class="drawer-component-title">${this.exampleTitle}</span>
        </div>
      `;
    }
    return html`<h3 class="drawer-title">${this.exampleTitle || 'Example'}</h3>`;
  }

  render() {
    const code = this.format === 'yaml' && this.yaml ? this.yaml : this.json;
    const lang = this.format;
    return html`
      <wa-drawer placement="end" without-header light-dismiss label=${this.exampleTitle || 'Example'}>
        <div class="drawer-header">
          ${this.renderHeader()}
          <div class="header-actions">
            ${this.yaml ? html`
              <div class="format-toggle">
                <button class="${this.format === 'json' ? 'active' : ''}"
                        ?disabled=${!this.json}
                        @click=${() => this.format = 'json'}>JSON</button>
                <button class="${this.format === 'yaml' ? 'active' : ''}"
                        @click=${() => this.format = 'yaml'}>YAML</button>
              </div>
            ` : ''}
            ${iconButton({id: `${this.ids}-close`, icon: 'x-lg', label: 'Close', className: 'close-btn',
              onClick: () => { if (this.drawer) this.drawer.open = false; }})}
          </div>
        </div>
        <div class="code-container">
          <div class="floating-actions">
            ${iconButton({id: `${this.ids}-copy`, icon: 'copy', label: 'Copy example to clipboard',
              tip: 'Copy example to clipboard', className: 'floating-copy', onClick: () => void this.copyCurrentCode()})}
          </div>
          <pp-code-viewer
            .code=${code}
            .language=${lang}
            ?line-numbers=${this.rawMode}
            .pretty=${lang === 'json'}
            reserve-location
            .startLine=${this.startLine}
            .location=${this.location}
            highlight-lines=${this.highlightLines}
            embedded>
          </pp-code-viewer>
        </div>
      </wa-drawer>
    `;
  }
}
