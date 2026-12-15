import {html, nothing} from 'lit';
import {customElement, property, state} from 'lit/decorators.js';
import {LightElement} from '@pb33f/printing-press-components/base/light-element.js';

interface NavSection {
    label: string;
    id: string;
    children?: NavSection[];
}

const COLLAPSED_KEY = 'pp-page-nav-collapsed';
const HIDDEN_KEY = 'pp-page-nav-hidden';

@customElement('pp-page-nav')
export class PpPageNav extends LightElement {

    @property({attribute: 'page-title'}) pageTitle = '';
    @property({attribute: 'sections-json'}) sectionsJson = '';
    @state() private sections: NavSection[] = [];
    @state() private collapsed = false;
    @state() private navHidden = false;
    @state() private activeId = '';

    private scrollContainer: Element | null = null;
    private rafId = 0;
    private scrollSpySuppressed = false;
    private suppressionTimerId = 0;
    private boundScrollHandler = () => this.onScroll();
    private boundHydrationHandler = () => this.handleHydrationComplete();

    connectedCallback() {
        super.connectedCallback();
        this.collapsed = localStorage.getItem(COLLAPSED_KEY) === 'true';
        // The reader's own choice wins. Without one, a theme may start the
        // panel folded to its edge tab (--pp-page-nav-start: hidden), when
        // its pages have no free column for it.
        const stored = localStorage.getItem(HIDDEN_KEY);
        this.navHidden = stored !== null
            ? stored === 'true'
            : getComputedStyle(this).getPropertyValue('--pp-page-nav-start').trim() === 'hidden';
        document.addEventListener('pp:hydrated', this.boundHydrationHandler);
    }

    disconnectedCallback() {
        super.disconnectedCallback();
        this.scrollContainer?.removeEventListener('scroll', this.boundScrollHandler);
        this.clearSuppressionTimer();
        document.removeEventListener('pp:hydrated', this.boundHydrationHandler);
    }

    private clearSuppressionTimer() {
        if (this.suppressionTimerId) {
            window.clearTimeout(this.suppressionTimerId);
            this.suppressionTimerId = 0;
        }
    }

    updated(changed: Map<string, unknown>) {
        if (changed.has('navHidden')) {
            this.toggleAttribute('nav-hidden', this.navHidden);
        }
    }

    willUpdate(changed: Map<string, unknown>) {
        if (changed.has('sectionsJson') && this.sectionsJson) {
            try {
                this.sections = JSON.parse(this.sectionsJson);
            } catch {
                this.sections = [];
            }
            this.loadResponseChildren();
            requestAnimationFrame(() => this.setupScrollSpy());
        }
    }

    private loadResponseChildren() {
        const responsesSection = this.sections.find(s => s.id === 'section-responses');
        if (!responsesSection) return;

        const tryLoad = () => {
            const respComp = document.getElementById('section-responses') as any;
            if (respComp && typeof respComp.getResponseNavItems === 'function') {
                responsesSection.children = respComp.getResponseNavItems();
                this.requestUpdate();
            }
        };

        tryLoad();
        if (!responsesSection.children?.length) {
            customElements.whenDefined('pp-operation-responses').then(() => {
                requestAnimationFrame(() => {
                    requestAnimationFrame(() => tryLoad());
                });
            });
        }
    }

    private setupScrollSpy() {
        this.scrollContainer?.removeEventListener('scroll', this.boundScrollHandler);
        const layout = document.querySelector('pp-layout');
        this.scrollContainer = layout?.querySelector('.content-panel') || null;
        if (!this.scrollContainer) return;
        this.scrollContainer.addEventListener('scroll', this.boundScrollHandler, {passive: true});
    }

    private handleHydrationComplete() {
        this.loadResponseChildren();
        requestAnimationFrame(() => this.setupScrollSpy());
    }

    private suppressScrollSpy() {
        this.scrollSpySuppressed = true;
        this.clearSuppressionTimer();
    }

    private scheduleScrollSpyResume() {
        this.clearSuppressionTimer();
        this.suppressionTimerId = window.setTimeout(() => {
            this.scrollSpySuppressed = false;
            this.suppressionTimerId = 0;
        }, 150);
    }

    private onScroll() {
        if (this.scrollSpySuppressed) {
            this.scheduleScrollSpyResume();
            return;
        }
        if (this.rafId) return;
        this.rafId = requestAnimationFrame(() => {
            this.rafId = 0;
            this.updateActiveSection();
        });
    }

    private updateActiveSection() {
        const threshold = 100;
        let activeId = '';

        for (const s of this.sections) {
            const el = this.findElement(s.id);
            if (el) {
                const rect = el.getBoundingClientRect();
                if (rect.top <= threshold) {
                    activeId = s.id;
                }
            }
            if (s.children) {
                for (const c of s.children) {
                    const childEl = this.findElement(c.id);
                    if (childEl) {
                        const rect = childEl.getBoundingClientRect();
                        if (rect.top <= threshold) {
                            activeId = c.id;
                        }
                    }
                }
            }
        }
        if (activeId && activeId !== this.activeId) {
            this.activeId = activeId;
        }
    }

    private findElement(id: string): Element | null {
        const el = document.getElementById(id);
        if (el) return el;
        const respComp = document.getElementById('section-responses');
        if (respComp) {
            return respComp.querySelector(`#${CSS.escape(id)}`);
        }
        return null;
    }

    private navigateTo(id: string) {
        this.suppressScrollSpy();
        this.activeId = id;

        const el = this.findElement(id);
        if (!el) return;

        const details = el.closest('wa-details') as any;
        if (details && !details.open) {
            details.addEventListener('wa-after-show', () => {
                el.scrollIntoView({behavior: 'auto', block: 'center'});
            }, {once: true});
            details.open = true;
        } else {
            el.scrollIntoView({behavior: 'auto', block: 'center'});
        }
    }

    private toggleCollapsed() {
        this.collapsed = !this.collapsed;
        localStorage.setItem(COLLAPSED_KEY, String(this.collapsed));
    }

    private toggleNavHidden() {
        const tab = this.querySelector('.collapse-tab') as HTMLElement;
        if (tab) {
            tab.addEventListener('animationend', () => tab.classList.remove('flashing'), {once: true});
            tab.classList.add('flashing');
        }
        const container = this.querySelector('.nav-container') as HTMLElement;
        if (!this.navHidden && container) {
            // capture current height before hiding so the tab keeps the same size
            container.style.height = container.offsetHeight + 'px';
        } else if (this.navHidden && container) {
            // clear fixed height so nav sizes naturally when shown
            container.style.height = '';
        }
        this.navHidden = !this.navHidden;
        localStorage.setItem(HIDDEN_KEY, String(this.navHidden));
    }

    private handleTabKeydown(e: KeyboardEvent) {
        if (e.key === 'Enter' || e.key === ' ') {
            e.preventDefault();
            this.toggleNavHidden();
        }
    }

    private statusColorClass(label: string): string {
        const code = label.substring(0, 1);
        if (code === '2') return 'status-2xx';
        if (code === '3') return 'status-3xx';
        if (code === '4') return 'status-4xx';
        if (code === '5') return 'status-5xx';
        return '';
    }

    render() {
        return html`
            <div class="nav-container">
                <nav aria-label="Page sections">
                    <div class="nav-header" @click=${this.toggleCollapsed}
                         aria-expanded=${!this.collapsed}>
                        <span class="nav-title">${this.pageTitle}</span>
                        <wa-icon name=${this.collapsed ? 'chevron-right' : 'chevron-down'}></wa-icon>
                    </div>
                    ${this.collapsed ? nothing : html`
                        <ul class="nav-sections">
                            ${this.sections.map(s => html`
                                <li>
                                    <a href="#${s.id}"
                                       class=${s.id === this.activeId ? 'active' : ''}
                                       aria-current=${s.id === this.activeId ? 'true' : nothing}
                                       @click=${(e: Event) => { e.preventDefault(); this.navigateTo(s.id); }}>
                                        ${s.label}
                                    </a>
                                    ${s.children?.length ? html`
                                        <ul class="nav-children">
                                            ${s.children.map(c => html`
                                                <li>
                                                    <wa-icon name="chevron-right"></wa-icon>
                                                    <a href="#${c.id}"
                                                       class="${c.id === this.activeId ? 'active' : ''} ${this.statusColorClass(c.label)}"
                                                       @click=${(e: Event) => { e.preventDefault(); this.navigateTo(c.id); }}>
                                                        ${c.label}
                                                    </a>
                                                </li>
                                            `)}
                                        </ul>
                                    ` : nothing}
                                </li>
                            `)}
                        </ul>
                    `}
                </nav>
                <div class="collapse-tab"
                     role="button"
                     tabindex="0"
                     aria-label=${this.navHidden ? 'Expand navigation' : 'Collapse navigation'}
                     @click=${this.toggleNavHidden}
                     @keydown=${this.handleTabKeydown}>
                    <wa-icon name=${this.navHidden ? 'chevron-left' : 'chevron-right'}></wa-icon>
                </div>
            </div>
        `;
    }
}
