import {html, nothing, type PropertyValues} from 'lit';
import {customElement, property, state, query} from 'lit/decorators.js';
import '@pb33f/printing-press-components/mermaid/mermaid-renderer.js';
import {CLASS_GRAPH_DRAWN, ClassGraph, type ClassGraphData} from '@pb33f/printing-press-components/class-graph/class-graph.js';
import {classDiagramRenderer, type ClassDiagramRenderer} from '@pb33f/printing-press-components/class-graph/renderer.js';
import {createElkLayoutWorker} from '../../elk-layout-worker-inline.js';
import '@awesome.me/webawesome/dist/components/split-panel/split-panel.js';
import {elementID, iconButton} from '../../utils/icon-button.js';
import {openExpandedDialog} from '../../utils/expanded-dialog.js';
import type {MermaidRenderer} from '@pb33f/printing-press-components/mermaid/mermaid-renderer.js';
import {ensureModelDiagramVisualization} from '../../utils/model-visualization.js';
import '../shared/code-viewer.js';
import {LightElement} from '@pb33f/printing-press-components/base/light-element.js';

// Class graphs lay out with the same ELK worker the dependency explorer uses.
ClassGraph.elkWorkerFactory ??= createElkLayoutWorker;

/** The data scripts: the Mermaid text, and the same diagram as data for the card renderer. */
const DATA_SCRIPTS = 'script.pp-mermaid-data, script.pp-class-data';

/** The renderers draw the same diagram; the host zooms and fits both the same way. */
type DiagramView = Pick<ClassGraph, 'svg' | 'zoomW' | 'zoomIn' | 'zoomOut' | 'resetZoom'> & HTMLElement;

/** True when a mutation adds or removes a data script. */
function touchesDataScript(record: MutationRecord): boolean {
    return [...record.addedNodes, ...record.removedNodes].some((node) => node instanceof HTMLScriptElement && node.matches(DATA_SCRIPTS));
}

/** parseClassData reads the card renderer's data, or null when it is missing or not JSON. */
function parseClassData(text: string | null | undefined): ClassGraphData | null {
    if (!text) return null;
    try {
        const data = JSON.parse(text) as ClassGraphData;
        return Array.isArray(data?.classes) && Array.isArray(data?.relations) ? data : null;
    } catch {
        return null;
    }
}

@customElement('pp-class-diagram')
export class PpClassDiagram extends LightElement {
    protected static keepChildren = true;

    @property() name = '';
    @property({attribute: false}) diagram = '';
    /** The same diagram as data, for the card renderer. */
    @property({attribute: false}) classData: ClassGraphData | null = null;
    @state() wide = false;

    private diagramConfig = { class: { padding: 15 } };
    @state() private sourceCollapsed = localStorage.getItem('pp-mermaid-source-collapsed') === 'true';
    @state() private diagramHidden = localStorage.getItem('pp-diagram-hidden') === 'true';

    @query('pp-mermaid-renderer, pp-class-graph')
    renderer!: DiagramView;

    // The renderer the theme chose, read once when the diagram first draws.
    private rendererChoice: ClassDiagramRenderer | null = null;

    private resizeObserver: ResizeObserver | null = null;
    private expandedDialog: HTMLElement | null = null;
    private readonly ids = elementID('pp-class-diagram');
    private embeddedDataObserver: MutationObserver | null = null;
    private tabShowHandler: ((event: Event) => void) | null = null;
    private visualizationLoaded = false;

    private hydrateEmbeddedData() {
        const scriptEl = this.querySelector(':scope > script.pp-mermaid-data');
        this.classData = parseClassData(this.querySelector(':scope > script.pp-class-data')?.textContent);
        this.diagram = scriptEl?.textContent?.trim() || '';
    }

    connectedCallback() {
        super.connectedCallback();
        setTimeout(() => {
            this.wide = this.offsetWidth >= 900;
            this.requestUpdate();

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
            });
            this.resizeObserver.observe(this);
            if (this.shouldLoadOnConnect()) {
                void this.loadVisualizationData();
            }
            this.setupTabHooks();
        }, 0);
    }

    disconnectedCallback() {
        super.disconnectedCallback();
        clearInterval(this._zoomCheckInterval);
        clearInterval(this._modalZoomInterval);
        this.embeddedDataObserver?.disconnect();
        this.embeddedDataObserver = null;
        this.resizeObserver?.disconnect();
        this.resizeObserver = null;
        if (this.tabShowHandler) {
            this.closest('wa-tab-group')?.removeEventListener('wa-tab-show', this.tabShowHandler);
            this.tabShowHandler = null;
        }
        this.expandedDialog?.remove();
        this.expandedDialog = null;
    }

    private shouldLoadOnConnect(): boolean {
        const group = this.closest('wa-tab-group');
        if (!group) return true;
        const panel = this.closest('wa-tab-panel');
        return panel?.getAttribute('name') === 'class-diagram';
    }

    private setupTabHooks() {
        const panel = this.closest('wa-tab-panel');
        const panelName = panel?.getAttribute('name');
        if (!panelName || this.tabShowHandler) return;
        this.tabShowHandler = (event: Event) => {
            const detail = (event as CustomEvent<{ name?: string }>).detail;
            if (detail?.name !== panelName) return;
            void this.loadVisualizationData();
        };
        this.closest('wa-tab-group')?.addEventListener('wa-tab-show', this.tabShowHandler);
    }

    private async loadVisualizationData() {
        if (this.visualizationLoaded) return;
        this.visualizationLoaded = await ensureModelDiagramVisualization('pp-model-diagram');
        if (this.visualizationLoaded) {
            this.hydrateEmbeddedData();
            this._initialZoomDone = false;
            this.requestUpdate();
        }
    }

    private _initialZoomDone = false;
    private _zoomCheckInterval = 0;
    private _modalZoomInterval = 0;

    updated(changed: Map<string, unknown>) {
        if ((changed.has('diagram') || changed.has('wide')) && !this._initialZoomDone && this.renderer && this.diagram) {
            this._initialZoomDone = true;
            clearInterval(this._zoomCheckInterval);
            this._zoomCheckInterval = this.zoomInOnceDrawn(this.renderer, 2);
        }
    }

    // zoomInOnceDrawn zooms in the given notches once the diagram has drawn.
    // A class graph says when it has drawn; it may wait a long time, until
    // its tab or dialog is shown. Mermaid is polled. Returns the interval id,
    // or 0 when there is none.
    private zoomInOnceDrawn(renderer: DiagramView, zoomCount: number): number {
        if (!(renderer instanceof ClassGraph)) return this.pollRendererThenZoom(renderer, zoomCount);
        const zoom = () => { for (let i = 0; i < zoomCount; i++) renderer.zoomIn(); };
        if (renderer.drawn) zoom();
        else renderer.addEventListener(CLASS_GRAPH_DRAWN, zoom, {once: true});
        return 0;
    }

    // polls until the renderer's viewBox stabilizes after async mermaid render,
    // then zooms in the specified number of notches. returns the interval id.
    private pollRendererThenZoom(renderer: DiagramView, zoomCount: number): number {
        let attempts = 0;
        const id = window.setInterval(() => {
            if (++attempts > 150) {
                clearInterval(id);
                return;
            }
            const svg = renderer?.svg;
            if (!svg) return;
            const viewBox = svg.viewBox?.baseVal;
            const zoomW = renderer.zoomW;
            if (viewBox && zoomW && Math.abs(viewBox.width - zoomW) < 1) {
                clearInterval(id);
                if (renderer.localName === 'pp-mermaid-renderer') this.hideEmptyMemberGroups(svg);
                for (let i = 0; i < zoomCount; i++) renderer.zoomIn();
            }
        }, 20);
        return id;
    }

    private toggleSource() {
        this.sourceCollapsed = !this.sourceCollapsed;
        localStorage.setItem('pp-mermaid-source-collapsed', String(this.sourceCollapsed));
    }

    private toggleDiagram() {
        this.diagramHidden = !this.diagramHidden;
        localStorage.setItem('pp-diagram-hidden', String(this.diagramHidden));
        if (!this.diagramHidden) {
            this._initialZoomDone = false;
        }
    }

    // hide empty members-group boxes and their dividers (same as methods-group handling)
    private hideEmptyMemberGroups(svg: SVGSVGElement) {
        svg.querySelectorAll('.members-group').forEach((group) => {
            const hasContent = group.querySelector('.label');
            if (!hasContent || group.children.length === 0) {
                (group as SVGElement).style.display = 'none';
            }
        });
        svg.querySelectorAll('g.divider').forEach((divider) => {
            const parent = divider.parentElement;
            if (!parent) return;
            const membersGroup = parent.querySelector('.members-group');
            const hasMembers = membersGroup && membersGroup.querySelector('.label');
            const methodsGroup = parent.querySelector('.methods-group');
            const hasMethods = methodsGroup && methodsGroup.querySelector('.label');
            if (!hasMembers && !hasMethods) {
                divider.remove();
            } else if (!hasMembers) {
                const dividers = parent.querySelectorAll('.divider');
                if (dividers.length > 1) {
                    dividers[0].remove();
                }
            }
        });
    }

    zoomIn() { this.renderer?.zoomIn(); }
    zoomOut() { this.renderer?.zoomOut(); }
    resetZoom() { this.renderer?.resetZoom(); }

    openExpanded() {
        // The dialog goes on the body, so no stacking context holds it.
        if (this.expandedDialog) {
            this.expandedDialog.remove();
        }

        const view = this.createView();
        this._modalZoomInterval = this.zoomInOnceDrawn(view, 3);
        this.expandedDialog = openExpandedDialog({
            title: 'Class diagram',
            name: this.name,
            buttons: [
                {icon: 'zoom-in', label: 'Zoom In', tip: 'Zoom in', onClick: () => view.zoomIn()},
                {icon: 'zoom-out', label: 'Zoom Out', tip: 'Zoom out', onClick: () => view.zoomOut()},
            ],
            content: view,
            onClosed: () => {
                clearInterval(this._modalZoomInterval);
                this.expandedDialog = null;
            },
        });
    }

    // useCards is true when the theme chose cards and the page carries the data for them.
    private get useCards(): boolean {
        return this.rendererChoice === 'cards' && !!this.classData?.classes.length;
    }

    /** The diagram, drawn by the renderer the theme chose. */
    private renderView() {
        if (this.useCards) return html`<pp-class-graph .data=${this.classData}></pp-class-graph>`;
        return html`<pp-mermaid-renderer .diagram=${this.diagram} .config=${this.diagramConfig} fit-width></pp-mermaid-renderer>`;
    }

    /** A second copy of the diagram, for the expanded dialog. */
    private createView(): DiagramView {
        if (this.useCards) {
            const graph = document.createElement('pp-class-graph');
            graph.data = this.classData;
            return graph;
        }
        const mermaidRenderer = document.createElement('pp-mermaid-renderer') as MermaidRenderer;
        mermaidRenderer.diagram = this.diagram;
        mermaidRenderer.config = this.diagramConfig;
        mermaidRenderer.setAttribute('fit-width', '');
        return mermaidRenderer;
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
            </div>
        `;
    }

    renderCode() {
        return html`<pp-code-viewer .code=${this.diagram} language="mermaid" embedded></pp-code-viewer>`;
    }

    renderWide() {
        if (this.sourceCollapsed) {
            return html`
                <div class="diagram-wrapper">
                    <h2 class="pp-caps">Class diagram</h2>
                    ${this.renderToolbar()}
                    <div class="diagram-full">
                        ${this.renderView()}
                        <div class="collapse-tab" @click=${this.toggleSource}
                            role="button" tabindex="0"
                            @keydown=${(e: KeyboardEvent) => { if (e.key === 'Enter' || e.key === ' ') this.toggleSource(); }}>
                            <wa-icon name="chevron-left"></wa-icon>
                        </div>
                    </div>
                </div>
            `;
        }
        return html`
            <div class="diagram-wrapper">
                <h2 class="pp-caps">Class diagram</h2>
                ${this.renderToolbar()}
                <wa-split-panel class="diagram-split" position="60">
                    <div slot="start" class="diagram-view">
                        ${this.renderView()}
                    </div>
                    <wa-icon slot="divider" name="grip-vertical"></wa-icon>
                    <div slot="end" class="code-view">
                        <div class="code-header">
                            Mermaid source
                            ${iconButton({id: `${this.ids}-copy-source`, icon: 'copy', label: 'Copy Mermaid source to clipboard',
                                tip: 'Copy Mermaid source to clipboard', className: 'copy-source-btn',
                                onClick: () => void navigator.clipboard.writeText(this.diagram)})}
                            ${iconButton({id: `${this.ids}-collapse`, icon: 'chevron-right', label: 'Collapse source',
                                className: 'collapse-btn', onClick: () => this.toggleSource()})}
                        </div>
                        <div class="code-content">
                            ${this.renderCode()}
                        </div>
                    </div>
                </wa-split-panel>
            </div>
        `;
    }

    renderNarrow() {
        return html`
            <div class="diagram-wrapper">
                <h2 class="pp-caps">Class diagram</h2>
                <div class="diagram-area">
                    ${this.renderView()}
                </div>
                ${this.renderToolbar()}
                <wa-details class="code-section" summary="Mermaid Source">
                    ${this.renderCode()}
                </wa-details>
            </div>
        `;
    }

    // The page adds the diagram source as a script inside this element. On the first
    // render, drop only the server frame, keep that script, and stop being
    // server markup, so the base class does not clear the element.
    protected willUpdate(changed: PropertyValues): void {
        // The theme chooses the renderer with a token. It is read once, when
        // there is a diagram to draw, so a page keeps one renderer.
        if (this.diagram && !this.rendererChoice) {
            this.rendererChoice = classDiagramRenderer(this);
        }
        if (!this.hasUpdated && this.hasAttribute('data-pp-ssr')) {
            this.querySelectorAll(':scope > :not(script)').forEach((node) => node.remove());
            this.removeAttribute('data-pp-ssr');
        }
        super.willUpdate(changed);
    }

    // The server wrote a frame at the drawn size; keep it until the diagram arrives.
    protected canReplaceServerMarkup(): boolean {
        return !!this.diagram;
    }

    render() {
        if (!this.diagram) return nothing;
        if (this.diagramHidden) {
            return html`
                <div class="diagram-wrapper">
                    <h2 class="pp-caps">Class diagram</h2>
                    ${this.renderToolbar()}
                </div>
            `;
        }
        return this.wide ? this.renderWide() : this.renderNarrow();
    }
}
