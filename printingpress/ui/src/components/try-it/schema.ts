// Copyright 2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io
// SPDX-License-Identifier: Apache-2.0

import {html, nothing} from 'lit';
import {customElement, property, query, state} from 'lit/decorators.js';
import {LightElement} from '@pb33f/printing-press-components/base/light-element.js';
import {modelHref} from '../../utils/doc-links.js';
import {elementID} from '../../utils/icon-button.js';
import {renderMarkdown} from '../../utils/markdown.js';
import {loadSchemaModel} from '../../utils/schema-registry.js';
import type {ComponentLinkData} from '../../utils/schema.js';
import '../shared/schema-properties.js';
import type {BodyChoice} from './request.js';

/** A model link and a field preview that leave the current request intact. */
@customElement('pp-try-schema')
export class PpTrySchema extends LightElement {
  @property({attribute: false}) media?: BodyChoice;
  @property({attribute: false}) parameter?: ComponentLinkData;
  @property() label = 'Schema';
  @query('[popover]') private panel?: HTMLElement;
  @state() private schema = '';
  @state() private description = '';
  @state() private failed = false;
  private readonly panelID = elementID('try-schema');
  private hover?: number;
  private transient = false;

  private get ref() { return this.parameter ?? this.media?.schemaRef ?? this.media?.itemsRef; }
  private get inline() { return this.media?.schemaJson || this.media?.formSchema; }

  override disconnectedCallback() {
    clearTimeout(this.hover);
    document.removeEventListener('pp:hydrated', this.onReady);
    super.disconnectedCallback();
  }

  private readonly onReady = () => { void this.load(); };

  private async load() {
    if (this.schema) return;
    // The editor can open before a slow page has loaded its model registry.
    if (document.body.dataset.ppShared && !document.body.dataset.ppHydrated) {
      document.addEventListener('pp:hydrated', this.onReady, {once: true});
      return;
    }
    const ref = this.ref;
    this.failed = false;
    try {
      const model = ref && await loadSchemaModel(`${ref.componentType}/${ref.name}`);
      const raw = model?.schemaJson || this.inline;
      if (!raw) { this.failed = true; return; }
      const parsed = JSON.parse(raw);
      const content = this.parameter && parsed?.schema ? parsed.schema : parsed;
      const summary = model?.description || parsed?.description || '';
      // The scalar schema renderer already includes its own description.
      this.description = content?.properties || content?.allOf || content?.oneOf || content?.anyOf || content?.description !== summary ? summary : '';
      this.schema = content === parsed ? raw : JSON.stringify(content);
    } catch {
      this.failed = true;
    }
  }

  private toggle(event: ToggleEvent) {
    if (event.newState !== 'open') {
      this.transient = false;
      document.removeEventListener('pp:hydrated', this.onReady);
      return;
    }
    // A native popover escapes the form's scroll area and closes on Escape
    // before the surrounding Try It dialog does.
    const panel = event.currentTarget as HTMLElement;
    // Keep the JSON visible while the reader compares it with its fields.
    const other = this.closest('.request') ? '.reply-pane' : '.request';
    const pane = this.closest('.panels')?.querySelector(other)?.getBoundingClientRect();
    panel.style.removeProperty('--preview-width');
    if (pane?.width) {
      const width = Math.min(560, pane.width - 32);
      const left = other === '.request' ? pane.right - 16 - width : pane.left + 16;
      panel.style.setProperty('--preview-width', width + 'px');
      panel.style.setProperty('--left', left + 'px');
      panel.style.setProperty('--top', pane.top + 16 + 'px');
      panel.style.setProperty('--height', pane.height - 32 + 'px');
    } else {
      const rect = this.getBoundingClientRect();
      panel.style.setProperty('--left', rect.left + 'px');
      panel.style.setProperty('--top', rect.bottom + 'px');
      panel.style.setProperty('--height', innerHeight - rect.bottom - 16 + 'px');
    }
    void this.load();
  }

  private preview(event: PointerEvent) {
    if (event.pointerType !== 'mouse') return;
    clearTimeout(this.hover);
    this.hover = window.setTimeout(() => {
      if (!this.panel?.isConnected || this.panel.matches(':popover-open')) return;
      this.transient = true;
      this.panel.showPopover();
    }, 260);
  }

  private pin(event: MouseEvent) {
    // A click on Fields keeps the hover preview open for reading.
    if (!this.transient) return;
    event.preventDefault();
    this.transient = false;
  }

  private leave() {
    clearTimeout(this.hover);
    if (this.transient) this.hover = window.setTimeout(() => {
      if (this.transient && !this.panel?.matches(':focus-within')) this.panel?.hidePopover();
    }, 300);
  }

  override render() {
    const ref = this.ref;
    if (!ref && !this.inline) return nothing;
    const title = ref?.name || this.label;
    const link = ref ? html`<a href=${modelHref(ref.typeSlug, ref.slug)} target="_blank" rel="noopener"
      aria-label=${'Open ' + ref.name + ' in a new tab'}>${ref.name}<wa-icon name="box-arrow-up-right" aria-hidden="true"></wa-icon></a>` : nothing;
    return html`<div class="schema-line" @pointerleave=${this.leave}>
      ${ref ? html`<span class="model" @pointerenter=${this.preview}>
        ${this.media?.itemsRef ? html`Array&lt;${link}&gt;` : link}
      </span>` : nothing}
      <button type="button" class="inspect" @click=${this.pin} popovertarget=${this.panelID} aria-label=${'Preview ' + title}>
        <wa-icon name="braces" aria-hidden="true"></wa-icon>${this.parameter ? 'Details' : ref ? 'Fields' : 'View schema'}
      </button>
      <div id=${this.panelID} popover="auto" role="dialog" aria-label=${title}
        @beforetoggle=${this.toggle} @pointerenter=${() => clearTimeout(this.hover)}
        @pointerdown=${() => this.transient = false} @input=${(e: Event) => e.stopPropagation()}>
        <div class="title">${ref ? link : title}
          <span class="legend" aria-hidden="true"><span class="required-badge"></span>Required
            <span class="required-badge required-badge-placeholder"></span>Optional</span>
          <button type="button" aria-label="Close schema preview" popovertarget=${this.panelID} popovertargetaction="hide">
            <wa-icon name="x-lg" aria-hidden="true"></wa-icon>
          </button>
        </div>
        <div class="fields" tabindex="0">
          ${this.failed ? html`<span role="status">Schema preview unavailable.</span>` :
            this.schema ? html`
              ${renderMarkdown(this.description)}
              <pp-schema-properties compact condensed constrained popover-context editor-preview
                .schemaJson=${this.schema}></pp-schema-properties>` :
              html`<span role="status">Loading schema…</span>`}
        </div>
      </div>
    </div>`;
  }
}
