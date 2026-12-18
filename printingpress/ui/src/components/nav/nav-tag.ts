import {html, nothing} from 'lit';
import {customElement, property, state} from 'lit/decorators.js';
import {operationHref} from '../../utils/doc-links.js';
import {renderViolationBadges, type ViolationCounts} from '../../utils/violations.js';
import '../shared/asyncapi-action.js';
import '../shared/asyncapi-protocol.js';
import '@pb33f/printing-press-components/model-icon/model-icon.js';
import {LightElement} from '@pb33f/printing-press-components/base/light-element.js';

interface NavTag {
    name: string;
    protocol?: string;
    protocols?: string[];
    summary: string;
    children: NavTag[] | null;
    operations: NavOperation[] | null;
    isNavOnly: boolean;
    counts?: ViolationCounts;
}

interface NavOperation {
    specKind?: string;
    method: string;
    path: string;
    slug: string;
    summary: string;
    deprecated: boolean;
    counts?: ViolationCounts;
}

function isAsyncAPIOperation(op: NavOperation): boolean {
    return op.specKind === 'asyncapi';
}

function tagContainsSlug(tag: NavTag, slug: string): boolean {
    if (!slug) return false;
    if (tag.operations?.some((op) => op.slug === slug)) return true;
    if (tag.children?.some((child) => tagContainsSlug(child, slug))) return true;
    return false;
}

@customElement('pp-nav-tag')
export class PpNavTag extends LightElement {

    @property({type: Object}) tag: NavTag = {
        name: '',
        summary: '',
        children: null,
        operations: null,
        isNavOnly: false,
    };

    @property() activeSlug = '';
    @state() private open = false;

    // A server-written tag waits for pp-nav to hand it its tag.
    protected canReplaceServerMarkup(): boolean {
        return this.tag.name !== '';
    }

    willUpdate(changed: Map<string, unknown>) {
        if (changed.has('tag') || changed.has('activeSlug')) {
            if (tagContainsSlug(this.tag, this.activeSlug)) {
                this.open = true;
            }
        }
    }

    private toggle() {
        this.open = !this.open;
    }

    private developerMode(): boolean {
        return document.body?.dataset.ppDeveloperMode === 'true';
    }

    render() {
        const {tag, activeSlug, open} = this;
        const containsActive = tagContainsSlug(tag, activeSlug);
        const dev = this.developerMode();
        return html`
            <button type="button" aria-expanded=${open} class="tag-header ${containsActive ? 'active' : ''} ${open ? 'open' : ''} ${dev ? 'developer' : ''}" @click=${this.toggle}>
                <wa-icon name=${open ? 'chevron-down' : 'chevron-right'} class="chevron"></wa-icon>
                <span class="tag-icon"><pp-model-icon icon="operations" size="small" color="secondary"></pp-model-icon></span>
                <span class="tag-name">
                    ${tag.protocol
                        ? html`<pp-asyncapi-protocol protocol=${tag.protocol} size="nav"></pp-asyncapi-protocol>`
                        : html`
                            <span>${tag.summary || tag.name}</span>
                            ${tag.protocols?.length
                                ? html`<span class="tag-protocols">
                                    ${tag.protocols.map((protocol) => html`
                                        <pp-asyncapi-protocol protocol=${protocol} size="nav"></pp-asyncapi-protocol>`)}
                                  </span>`
                                : nothing}
                          `}
                </span>
                ${dev ? renderViolationBadges(tag.counts) : nothing}
            </button>
            ${open
                    ? html`
                        <div class="tag-body">
                            ${tag.operations?.length
                                    ? html`
                                        <ul>
                                            ${tag.operations.map(
                                                    (op) => html`
                                                        <li>
                                                            <a href=${operationHref(op.slug)} class="${op.deprecated ? 'deprecated' : ''} ${op.slug === activeSlug ? 'active' : ''} ${dev ? 'developer' : ''}" title=${navOperationTooltip(op)}
                                                               aria-current=${op.slug === activeSlug ? 'page' : nothing}>
                                                                <span class="op-title">${op.summary || op.path}</span>
                                                                ${isAsyncAPIOperation(op)
                                                                        ? html`<pp-asyncapi-action action=${op.method} size="small"></pp-asyncapi-action>`
                                                                        : html`<pp-http-method mode="nav-naked"
                                                                                method=${op.method}></pp-http-method>`}
                                                                ${dev ? renderViolationBadges(op.counts) : nothing}
                                                            </a>
                                                        </li>
                                                    `
                                            )}
                                        </ul>
                                    `
                                    : nothing}
                            ${tag.children?.length
                                    ? html`
                                        <div class="children">
                                            ${tag.children.map(
                                                    (child) => html`
                                                        <pp-nav-tag .tag=${child}
                                                                    .activeSlug=${activeSlug}></pp-nav-tag>`
                                            )}
                                        </div>
                                    `
                                    : nothing}
                        </div>
                    `
                    : nothing}
        `;
    }
}

/** An operation link's title: its summary, then its method and path. The server markup writes the same text. */
export function navOperationTooltip(op: { summary?: string; method?: string; path?: string }): string {
    const call = `${(op.method ?? '').toUpperCase()} ${op.path ?? ''}`;
    return op.summary ? `${op.summary}\n${call}` : call;
}
