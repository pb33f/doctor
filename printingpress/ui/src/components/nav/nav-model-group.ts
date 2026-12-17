import {html, nothing} from 'lit';
import {customElement, property, state} from 'lit/decorators.js';
import {renderViolationBadges, type ViolationCounts} from '../../utils/violations.js';
import {renderNavModelRow, type NavModel, type NavModelTag} from './nav-model-tag.js';
import './nav-model-tag.js';
import '@pb33f/printing-press-components/model-icon/model-icon.js';
import {LightElement} from '@pb33f/printing-press-components/base/light-element.js';

interface NavModelGroup {
    name: string;
    typeSlug: string;
    models: NavModel[] | null;
    // The models by the tags of the operations that use them; absent when the API has no tags.
    tags?: NavModelTag[] | null;
    counts?: ViolationCounts;
}


/** The node type whose icon stands for a group: its type slug in camel case. The server writes the same. */
function groupIcon(typeSlug: string): string {
    return typeSlug.replace(/-([a-z])/g, (_, c: string) => c.toUpperCase());
}

function groupContainsSlug(group: NavModelGroup, slug: string): boolean {
    if (!slug) return false;
    return group.models?.some((m) => m.typeSlug + '/' + m.slug === slug) ?? false;
}

@customElement('pp-nav-model-group')
export class PpNavModelGroup extends LightElement {

    @property({type: Object}) group: NavModelGroup = {
        name: '',
        typeSlug: '',
        models: null,
    };

    @property() activeSlug = '';
    @state() private open = false;
    // Which tags in the tree are open, by path. A tag's element is made again
    // each time its parent opens, so the choice lives here, not in the tag.
    private readonly openTags = new Map<string, boolean>();

    // A server-written group waits for pp-nav to hand it its group.
    protected canReplaceServerMarkup(): boolean {
        return this.group.name !== '';
    }

    willUpdate(changed: Map<string, unknown>) {
        if (changed.has('group') || changed.has('activeSlug')) {
            if (groupContainsSlug(this.group, this.activeSlug)) {
                this.open = true;
            }
        }
    }

    protected updated(changed: Map<string, unknown>) {
        if (changed.has('activeSlug') || changed.has('group')) {
            if (this.open && this.activeSlug) {
                requestAnimationFrame(() => {
                    // Hydration may finish after the reader starts filtering.
                    if (!this.isConnected || this.closest('pp-nav')?.querySelector('.nav-filter-input:focus')) return;
                    const active = this.renderRoot.querySelector('a.active');
                    active?.scrollIntoView?.({block: 'center', behavior: 'auto'});
                });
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
        const {group, activeSlug, open} = this;
        const containsActive = groupContainsSlug(group, activeSlug);
        const dev = this.developerMode();
        return html`
            <button type="button" aria-expanded=${open} class="group-header ${containsActive ? 'active' : ''} ${open ? 'open' : ''} ${dev ? 'developer' : ''}" @click=${this.toggle}>
                <wa-icon name=${open ? 'chevron-down' : 'chevron-right'} class="chevron"></wa-icon>
                <span class="group-icon"><pp-model-icon icon=${groupIcon(group.typeSlug)} size="small" color="secondary"></pp-model-icon></span>
                <span>${group.name}</span>
                ${dev ? renderViolationBadges(group.counts) : nothing}
            </button>
            ${open && group.tags?.length
                ? html`
                    <div class="group-body group-tags">
                        ${group.tags.map((tag) => html`
                            <pp-nav-model-tag .tag=${tag} .activeSlug=${activeSlug}
                                              .openTags=${this.openTags} path=${tag.slug}></pp-nav-model-tag>`)}
                    </div>
                `
                : open && group.models?.length
                ? html`
                    <div class="group-body">
                        <ul>${group.models.map((model) => renderNavModelRow(model, activeSlug, dev))}</ul>
                    </div>
                `
                : nothing}
        `;
    }
}
