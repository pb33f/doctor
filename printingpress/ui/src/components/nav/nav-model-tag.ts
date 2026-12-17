import {html, nothing, type TemplateResult} from 'lit';
import {customElement, property, state} from 'lit/decorators.js';
import {modelHref} from '../../utils/doc-links.js';
import {renderViolationBadges, type ViolationCounts} from '../../utils/violations.js';
import '../shared/asyncapi-protocol.js';
import {LightElement} from '@pb33f/printing-press-components/base/light-element.js';

export interface NavModel {
    name: string;
    slug: string;
    typeSlug: string;
    protocol?: string;
    protocols?: string[];
    counts?: ViolationCounts;
}

/** One tag in a model group's tag tree: its models and the child tags that hold models. */
export interface NavModelTag {
    name: string;
    summary?: string;
    slug: string;
    children?: NavModelTag[] | null;
    models?: NavModel[] | null;
}

export function modelTagContainsSlug(tag: NavModelTag, slug: string): boolean {
    if (!slug) return false;
    if (tag.models?.some((m) => m.typeSlug + '/' + m.slug === slug)) return true;
    return tag.children?.some((child) => modelTagContainsSlug(child, slug)) ?? false;
}

/** One model link. The server markup writes the same row. */
export function renderNavModelRow(model: NavModel, activeSlug: string, dev: boolean): TemplateResult {
    const modelSlug = model.typeSlug + '/' + model.slug;
    return html`
        <li>
            <a href=${modelHref(model.typeSlug, model.slug)}
               class="${modelSlug === activeSlug ? 'active' : ''} ${dev ? 'developer' : ''}"
               aria-current=${modelSlug === activeSlug ? 'page' : nothing}
               title=${model.name}>
                <span class="model-name">
                    ${model.protocol
                        ? html`<pp-asyncapi-protocol protocol=${model.protocol} size="nav"></pp-asyncapi-protocol>`
                        : html`
                            <span>${model.name}</span>
                            ${model.protocols?.length
                                ? html`<span class="model-protocols">
                                    ${model.protocols.map((protocol) => html`
                                        <pp-asyncapi-protocol protocol=${protocol} size="nav"></pp-asyncapi-protocol>`)}
                                  </span>`
                                : nothing}
                          `}
                </span>
                ${dev ? renderViolationBadges(model.counts) : nothing}
            </a>
        </li>
    `;
}

@customElement('pp-nav-model-tag')
export class PpNavModelTag extends LightElement {

    @property({type: Object}) tag: NavModelTag = {name: '', slug: ''};
    @property() activeSlug = '';
    // The tag's place in the tree, and the tree's record of open tags. When
    // the reader has opened or closed this tag, that choice holds; until then
    // the tag opens when it holds the page.
    @property() path = '';
    @property({attribute: false}) openTags?: Map<string, boolean>;
    @state() private open = false;

    // A server-written tag waits for its group to hand it its tag.
    protected canReplaceServerMarkup(): boolean {
        return this.tag.name !== '';
    }

    willUpdate(changed: Map<string, unknown>) {
        if (changed.has('tag') || changed.has('activeSlug') || changed.has('openTags') || changed.has('path')) {
            const chosen = this.openTags?.get(this.path);
            this.open = chosen ?? (this.open || modelTagContainsSlug(this.tag, this.activeSlug));
        }
    }

    private toggle() {
        this.open = !this.open;
        this.openTags?.set(this.path, this.open);
    }

    render() {
        const {tag, activeSlug, open} = this;
        const dev = document.body?.dataset.ppDeveloperMode === 'true';
        return html`
            <button type="button" aria-expanded=${open} class="tag-header ${modelTagContainsSlug(tag, activeSlug) ? 'active' : ''} ${open ? 'open' : ''} ${dev ? 'developer' : ''}" @click=${this.toggle}>
                <wa-icon name=${open ? 'chevron-down' : 'chevron-right'} class="chevron"></wa-icon>
                <span class="tag-name"><span>${tag.summary || tag.name}</span></span>
            </button>
            ${open
                ? html`
                    <div class="tag-body">
                        ${tag.models?.length
                            ? html`<ul>${tag.models.map((model) => renderNavModelRow(model, activeSlug, dev))}</ul>`
                            : nothing}
                        ${tag.children?.length
                            ? html`<div class="children">
                                ${tag.children.map((child) => html`
                                    <pp-nav-model-tag .tag=${child} .activeSlug=${activeSlug}
                                                      .openTags=${this.openTags} path=${this.path + '/' + child.slug}></pp-nav-model-tag>`)}
                              </div>`
                            : nothing}
                    </div>
                `
                : nothing}
        `;
    }
}
