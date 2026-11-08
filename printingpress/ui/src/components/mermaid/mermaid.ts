import {html, nothing} from 'lit';
import {customElement, property, query, state} from 'lit/decorators.js';
import '@pb33f/printing-press-components/mermaid/mermaid-renderer.js';
import '@awesome.me/webawesome/dist/components/icon/icon.js';
import '@awesome.me/webawesome/dist/components/split-panel/split-panel.js';
import type {MermaidRenderer} from '@pb33f/printing-press-components/mermaid/mermaid-renderer.js';
import '../shared/code-viewer.js';
import {LightElement} from '@pb33f/printing-press-components/base/light-element.js';
import {elementID, iconButton} from '../../utils/icon-button.js';
import {openExpandedDialog} from '../../utils/expanded-dialog.js';

/** True when a mutation adds or removes a data script. */
function touchesDataScript(record: MutationRecord): boolean {
    return [...record.addedNodes, ...record.removedNodes].some((node) => node instanceof HTMLScriptElement && node.matches('script.pp-mermaid-data'));
}

const diagramHiddenKey = 'pp-inline-mermaid-hidden';

@customElement('pp-mermaid')
export class PpMermaid extends LightElement {
    protected static keepChildren = true;

    @property({attribute: false}) diagram = '';
    @state() private rendererDiagram = '';
    @state() wide = false;
    @state() private renderFailed = false;
    @state() private sourceOpen = false;
    @state() private diagramHidden = localStorage.getItem(diagramHiddenKey) === 'true';

    @query('pp-mermaid-renderer')
    renderer!: MermaidRenderer;

    private resizeObserver: ResizeObserver | null = null;
    private embeddedDataObserver: MutationObserver | null = null;
    private expandedDialog: HTMLElement | null = null;
    private readonly ids = elementID('pp-mermaid');
    private renderCheckInterval = 0;
    private renderScheduleHandle = 0;

    private hydrateEmbeddedData() {
        const scriptEl = this.querySelector<HTMLScriptElement>(':scope > script.pp-mermaid-data');
        const diagram = this.readEmbeddedDiagram(scriptEl);
        if (diagram === this.diagram) return;
        this.diagram = diagram;
        this.setRenderFailed(false);
        this.setRendered(false);
        this.scheduleRenderer();
    }

    private readEmbeddedDiagram(scriptEl: HTMLScriptElement | null): string {
        if (!scriptEl) return '';
        const text = scriptEl.textContent || '';
        if (scriptEl.type === 'application/json') {
            try {
                const parsed = JSON.parse(text);
                return typeof parsed === 'string' ? parsed : '';
            } catch {
                return '';
            }
        }
        return text.replaceAll('<\\/', '</');
    }

    connectedCallback() {
        super.connectedCallback();
        setTimeout(() => {
            this.hydrateEmbeddedData();
            this.wide = this.offsetWidth >= 900;

            // The component renders into itself, so only a change to its
            // data script is a reason to read the data again.
            this.embeddedDataObserver = new MutationObserver((records) => {
                if (records.some(touchesDataScript)) {
                    this.hydrateEmbeddedData();
                }
            });
            this.embeddedDataObserver.observe(this, {childList: true});

            this.resizeObserver = new ResizeObserver((entries) => {
                for (const entry of entries) {
                    this.wide = entry.contentRect.width >= 900;
                }
                this.scheduleRenderer();
            });
            this.resizeObserver.observe(this);
            this.scheduleRenderer();
        }, 0);
    }

    disconnectedCallback() {
        super.disconnectedCallback();
        this.clearRendererPolling();
        this.clearScheduledRender();
        this.embeddedDataObserver?.disconnect();
        this.embeddedDataObserver = null;
        this.resizeObserver?.disconnect();
        this.resizeObserver = null;
        this.expandedDialog?.remove();
        this.expandedDialog = null;
    }

    protected willUpdate(changed: Map<string, unknown>) {
        if (changed.has('diagram')) this.sourceOpen = false;
    }

    updated(changed: Map<string, unknown>) {
        if (changed.has('diagram')) {
            this.setRenderFailed(false);
            this.setRendered(false);
            this.rendererDiagram = '';
            this.scheduleRenderer();
        }
        if ((changed.has('diagram') || changed.has('wide') || changed.has('diagramHidden')) &&
            this.diagram && !this.diagramHidden && !this.renderFailed) {
            this.scheduleRenderer();
        }
        if ((changed.has('rendererDiagram') || changed.has('wide')) && this.rendererDiagram && this.renderer && !this.renderFailed) {
            this.watchRenderer(this.renderer);
        }
    }

    private setRenderFailed(failed: boolean) {
        this.renderFailed = failed;
        this.toggleAttribute('data-render-failed', failed);
        if (failed) {
            this.setRendered(false);
        }
    }

    private setRendered(rendered: boolean) {
        this.toggleAttribute('data-rendered', rendered);
    }

    private clearRendererPolling() {
        clearInterval(this.renderCheckInterval);
        this.renderCheckInterval = 0;
    }

    private clearScheduledRender() {
        clearTimeout(this.renderScheduleHandle);
        this.renderScheduleHandle = 0;
    }

    private canRenderDiagram(): boolean {
        if (!this.isConnected) return false;
        const style = getComputedStyle(this);
        if (style.display === 'none' || style.visibility === 'hidden') return false;
        const rect = this.getBoundingClientRect();
        return rect.width > 0 && this.getClientRects().length > 0;
    }

    private scheduleRenderer() {
        this.clearScheduledRender();
        if (!this.diagram || this.diagramHidden) {
            this.clearRendererPolling();
            this.rendererDiagram = '';
            this.setRendered(false);
            return;
        }
        if (this.renderFailed) {
            this.rendererDiagram = '';
            this.setRendered(false);
            return;
        }

        let attempts = 0;
        const tryRender = () => {
            if (!this.diagram || this.diagramHidden || this.renderFailed) return;
            if (this.canRenderDiagram()) {
                if (this.rendererDiagram !== this.diagram) {
                    this.rendererDiagram = this.diagram;
                }
                return;
            }
            if (attempts > 120) {
                this.renderScheduleHandle = window.setTimeout(() => requestAnimationFrame(tryRender), 500);
                return;
            }
            attempts += 1;
            this.renderScheduleHandle = window.setTimeout(() => requestAnimationFrame(tryRender), 50);
        };
        this.renderScheduleHandle = window.setTimeout(() => requestAnimationFrame(tryRender), 0);
    }

    private watchRenderer(renderer: MermaidRenderer) {
        this.clearRendererPolling();
        let attempts = 0;
        this.renderCheckInterval = window.setInterval(() => {
            if (!this.isConnected || this.diagramHidden || renderer !== this.renderer || !this.rendererDiagram) {
                this.clearRendererPolling();
                return;
            }
            attempts += 1;
            const hasError = !!renderer.querySelector('.pp-mermaid__error');
            const hasSVG = !!renderer.svg;
            if (hasError) {
                this.clearRendererPolling();
                this.setRenderFailed(true);
                return;
            }
            if (hasSVG) {
                this.clearRendererPolling();
                this.setRendered(true);
                this.setRenderFailed(false);
                return;
            }
            if (attempts > 150) {
                this.clearRendererPolling();
                this.setRenderFailed(true);
            }
        }, 40);
    }

    private toggleSource(event: Event) {
        const trigger = event.currentTarget as HTMLElement;
        if (trigger.matches(':focus-within') && !trigger.classList.contains('source-toggle')) {
            this.querySelector<HTMLElement>('.source-toggle')?.focus();
        }
        this.sourceOpen = !this.sourceOpen;
    }

    private toggleDiagram() {
        this.diagramHidden = !this.diagramHidden;
        localStorage.setItem(diagramHiddenKey, String(this.diagramHidden));
        this.clearScheduledRender();
        this.clearRendererPolling();
        this.setRenderFailed(false);
        if (this.diagramHidden) {
            this.rendererDiagram = '';
            this.setRendered(false);
        } else {
            this.scheduleRenderer();
        }
    }

    private copySource() {
        void navigator.clipboard?.writeText(this.diagram);
    }

    zoomIn() { this.renderer?.zoomIn(); }
    zoomOut() { this.renderer?.zoomOut(); }

    openExpanded() {
        if (this.expandedDialog) {
            this.expandedDialog.remove();
        }

        const mermaidRenderer = document.createElement('pp-mermaid-renderer') as MermaidRenderer;
        mermaidRenderer.diagram = this.diagram;
        mermaidRenderer.setAttribute('fit-width', '');

        this.expandedDialog = openExpandedDialog({
            title: 'DIAGRAM',
            buttons: [
                {icon: 'zoom-in', label: 'Zoom In', tip: 'Zoom in', onClick: () => mermaidRenderer.zoomIn()},
                {icon: 'zoom-out', label: 'Zoom Out', tip: 'Zoom out', onClick: () => mermaidRenderer.zoomOut()},
            ],
            content: mermaidRenderer,
            onClosed: () => {
                this.expandedDialog = null;
            },
        });
    }

    renderToolbar() {
        const ids = this.ids;
        return html`
            <div class="toolbar">
                ${iconButton({id: `${ids}-hide`, icon: this.diagramHidden ? 'eye-slash' : 'eye',
                    label: this.diagramHidden ? 'Show Diagram' : 'Hide Diagram',
                    tip: this.diagramHidden ? 'Show diagram' : 'Hide diagram',
                    className: this.diagramHidden ? 'hide-toggle hidden' : 'hide-toggle', onClick: () => this.toggleDiagram()})}
                ${iconButton({id: `${ids}-zoom-in`, icon: 'zoom-in', label: 'Zoom In', tip: 'Zoom in', onClick: () => this.zoomIn()})}
                ${iconButton({id: `${ids}-zoom-out`, icon: 'zoom-out', label: 'Zoom Out', tip: 'Zoom out', onClick: () => this.zoomOut()})}
                ${iconButton({id: `${ids}-expand`, icon: 'arrows-fullscreen', label: 'Expand', tip: 'Expand fullscreen', onClick: () => this.openExpanded()})}
                ${iconButton({id: `${ids}-copy`, icon: 'copy', label: 'Copy Mermaid source to clipboard', tip: 'Copy Mermaid source to clipboard',
                    onClick: () => this.copySource()})}
                <wa-button appearance="plain" class="pp-icon-button source-toggle" aria-expanded=${this.sourceOpen}
                    aria-label=${this.sourceOpen ? 'Hide Source' : 'Show Source'} @click=${this.toggleSource}>
                    <wa-icon name="braces"></wa-icon>
                </wa-button>
            </div>
        `;
    }

    renderCode() {
        return html`<pp-code-viewer .code=${this.diagram} language="mermaid" embedded></pp-code-viewer>`;
    }

    renderWide() {
        return html`
            <div class="diagram-wrapper">
                <h2>DIAGRAM</h2>
                ${this.renderToolbar()}
                <wa-split-panel class="diagram-split" .position=${this.sourceOpen ? 60 : 100} ?disabled=${!this.sourceOpen}>
                    <div slot="start" class="diagram-view">
                        <pp-mermaid-renderer .diagram=${this.rendererDiagram} fit-width></pp-mermaid-renderer>
                        ${this.sourceOpen ? nothing : html`
                            <button type="button" class="collapse-tab" aria-label="Show Mermaid source" aria-expanded="false" @click=${this.toggleSource}>
                                <wa-icon name="chevron-left"></wa-icon>
                            </button>
                        `}
                    </div>
                    ${this.sourceOpen ? html`
                        <wa-icon slot="divider" name="grip-vertical"></wa-icon>
                        <div slot="end" class="code-view">
                            <div class="code-header">
                                MERMAID SOURCE
                                ${iconButton({id: `${this.ids}-copy-source`, icon: 'copy', label: 'Copy Mermaid source to clipboard',
                                    tip: 'Copy Mermaid source to clipboard', className: 'copy-source-btn', onClick: () => this.copySource()})}
                                ${iconButton({id: `${this.ids}-collapse`, icon: 'chevron-right', label: 'Collapse source',
                                    className: 'collapse-btn', onClick: (event) => this.toggleSource(event)})}
                            </div>
                            <div class="code-content">
                                ${this.renderCode()}
                            </div>
                        </div>
                    ` : nothing}
                </wa-split-panel>
            </div>
        `;
    }

    renderNarrow() {
        return html`
            <div class="diagram-wrapper">
                <h2>DIAGRAM</h2>
                <div class="diagram-area">
                    <pp-mermaid-renderer .diagram=${this.rendererDiagram} fit-width></pp-mermaid-renderer>
                </div>
                ${this.renderToolbar()}
                ${this.sourceOpen ? this.renderCode() : nothing}
            </div>
        `;
    }

    render() {
        if (!this.diagram) return nothing;
        if (this.renderFailed || this.diagramHidden) {
            return html`
                <div class="diagram-wrapper">
                    <h2>DIAGRAM</h2>
                    ${this.renderToolbar()}
                    ${this.renderFailed ? html`<p role="status">Could not render this diagram.</p>` : nothing}
                    ${this.sourceOpen ? this.renderCode() : nothing}
                </div>
            `;
        }
        return this.wide ? this.renderWide() : this.renderNarrow();
    }
}
