import {html, nothing} from 'lit';
import {customElement, property, state} from 'lit/decorators.js';
import '@awesome.me/webawesome/dist/components/dropdown/dropdown.js';
import '@awesome.me/webawesome/dist/components/dropdown-item/dropdown-item.js';
import '@awesome.me/webawesome/dist/components/button/button.js';
import '@pb33f/printing-press-components/terminal-example/terminal-example.js';
import {LightElement} from '@pb33f/printing-press-components/base/light-element.js';
import {bindCurlChoice} from '../../utils/content-behaviour.js';

interface CurlVariant {
  label: string;
  serverUrl: string;
  serverDescription?: string;
  securityLabel?: string;
  command: string;
}

@customElement('pp-curl-command')
export class PpCurlCommand extends LightElement {

  @property({attribute: 'curl-json'}) curlJson = '';
  @state() private variants: CurlVariant[] = [];
  @state() private selectedIndex = 0;

  // Server-written variants are never drawn again.
  protected canReplaceServerMarkup(): boolean {
    return false;
  }

  connectedCallback() {
    super.connectedCallback();
    if (this.serverRendered) {
      bindCurlChoice(this);
    }
  }

  willUpdate(changed: Map<string, unknown>) {
    if (changed.has('curlJson')) {
      try {
        const parsed = JSON.parse(this.curlJson);
        this.variants = Array.isArray(parsed) ? parsed : [];
      } catch {
        this.variants = [];
      }
      this.selectedIndex = 0;
    }
  }

  private renderSelector() {
    if (this.variants.length <= 1) return nothing;

    const current = this.variants[this.selectedIndex] || this.variants[0];
    if (!current) return nothing;

    return html`
      <div class="selector-row">
        <div class="selector">
          <wa-dropdown skidding="5" distance="5" @wa-select=${this.handleSelect}>
            <wa-button slot="trigger" with-caret>${current.label || `Variant ${this.selectedIndex + 1}`}</wa-button>
            ${this.variants.map((variant, index) => html`
              <wa-dropdown-item value="${index}">${variant.label || `Variant ${index + 1}`}</wa-dropdown-item>
            `)}
          </wa-dropdown>
        </div>
      </div>
    `;
  }

  private handleSelect(e: CustomEvent) {
    const value = e.detail?.item?.value;
    if (value === undefined) return;
    const idx = parseInt(value, 10);
    if (idx >= 0 && idx < this.variants.length) {
      this.selectedIndex = idx;
    }
  }

  private renderSkeleton() {
    return html`
      <div class="selector-row curl-skeleton-row" aria-hidden="true">
        <div class="curl-skeleton-button"></div>
      </div>
      <div class="curl-skeleton-terminal" aria-hidden="true">
        <div class="curl-skeleton-line short"></div>
        <div class="curl-skeleton-line"></div>
        <div class="curl-skeleton-line mid"></div>
      </div>
    `;
  }

  render() {
    if (this.variants.length === 0) return this.renderSkeleton();

    const current = this.variants[this.selectedIndex] || this.variants[0];
    if (!current) return nothing;

    return html`
      ${this.renderSelector()}
      <pp-terminal-example .command=${current.command}></pp-terminal-example>
    `;
  }
}
