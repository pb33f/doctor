import {html, nothing, type PropertyValues} from 'lit';
import {customElement, property, state, query} from 'lit/decorators.js';
// The explorer imports the method tags and paths its nodes draw.
import {ExplorerComponent, ExplorerNodeClicked} from '@pb33f/printing-press-components/explorer/explorer.js';
import {createElkLayoutWorker} from '../../elk-layout-worker-inline.js';
import {createGraphDependentWorker} from '../../graph-dependent-worker-inline.js';
import {ensureModelGraphVisualization} from '../../utils/model-visualization.js';
import {docHref} from '../../utils/doc-links.js';
import {LightElement} from '@pb33f/printing-press-components/base/light-element.js';
import {elementID, iconButton} from '../../utils/icon-button.js';
import {openExpandedDialog} from '../../utils/expanded-dialog.js';

/** True when a mutation adds or removes a data script. */
function touchesDataScript(record: MutationRecord): boolean {
    return [...record.addedNodes, ...record.removedNodes].some((node) => node instanceof HTMLScriptElement && node.matches('script.pp-graph-data'));
}

// Set worker factories before any explorer element is created
ExplorerComponent.elkWorkerFactory = createElkLayoutWorker;
ExplorerComponent.graphDependentWorkerFactory = createGraphDependentWorker;

@customElement('pp-focused-explorer')
export class PpFocusedExplorer extends LightElement {
    protected static keepChildren = true;

    @property({attribute: 'node-id'}) nodeId = '';
    @property() name = '';
    @query('pp-explorer') private explorer!: ExplorerComponent;
    @query('.explorer-container') private explorerContainer!: HTMLDivElement;
    @state() private graphData: any = null;
    @state() private explorerHidden = localStorage.getItem('pp-explorer-hidden') === 'true';

    private _readyPoll = 0;
    private _readyTimeout = 0;
    private expandedDialog: HTMLElement | null = null;
    private readonly ids = elementID('pp-focused-explorer');
    private _initializedExplorer: ExplorerComponent | null = null;
    private _fitRaf = 0;
    private _visibilityResizeObserver: ResizeObserver | null = null;
    private _tabShowHandler: ((event: Event) => void) | null = null;
    private embeddedDataObserver: MutationObserver | null = null;
    private visualizationLoaded = false;
    private readonly _handleExplorerNodeClick = (event: Event) => {
        const detail = (event as CustomEvent<{nodeId?: string}>).detail;
        const nodeId = detail?.nodeId;
        if (!nodeId) return;
        const href = this.graphData?.nodes?.find((node: any) => node?.id === nodeId)?.href;
        if (!href) return;
        window.location.href = docHref(href);
    };

    private hydrateEmbeddedData() {
        const scriptEl = this.querySelector(':scope > script.pp-graph-data');
        if (!scriptEl?.textContent) {
            this.graphData = null;
            return;
        }
        try {
            this.graphData = JSON.parse(scriptEl.textContent.trim());
        } catch {
            this.graphData = null;
        }
    }

    connectedCallback() {
        super.connectedCallback();
        setTimeout(() => {
            // The component renders into itself, so only a change to its
            // data script is a reason to read the data again.
            this.embeddedDataObserver = new MutationObserver((records) => {
                if (records.some(touchesDataScript)) {
                    this.hydrateEmbeddedData();
                }
            });
            this.embeddedDataObserver.observe(this, {childList: true});
            if (!this.closest('wa-tab-group')) {
                void this.loadVisualizationData();
            }
        }, 0);
        this._setupVisibilityHooks();
    }

    disconnectedCallback() {
        super.disconnectedCallback();
        clearInterval(this._readyPoll);
        clearTimeout(this._readyTimeout);
        cancelAnimationFrame(this._fitRaf);
        this.embeddedDataObserver?.disconnect();
        this.embeddedDataObserver = null;
        this._visibilityResizeObserver?.disconnect();
        this._visibilityResizeObserver = null;
        if (this._tabShowHandler) {
            this.closest('wa-tab-group')?.removeEventListener('wa-tab-show', this._tabShowHandler);
            this._tabShowHandler = null;
        }
        this.expandedDialog?.remove();
        this.expandedDialog = null;
    }

    updated(changed: Map<string, unknown>) {
        if (changed.has('graphData') && this.graphData) {
            this._ensureExplorerReady();
        }
        if (changed.has('explorerHidden') && !this.explorerHidden && this.graphData) {
            this._ensureExplorerReady();
        }
    }

    private _setupVisibilityHooks() {
        if (!this._visibilityResizeObserver) {
            this._visibilityResizeObserver = new ResizeObserver(() => {
                if (!this.graphData || this.explorerHidden) return;
                this._scheduleViewportRefresh();
            });
            this._visibilityResizeObserver.observe(this);
        }

        if (!this._tabShowHandler) {
            const panel = this.closest('wa-tab-panel');
            const panelName = panel?.getAttribute('name');
            this._tabShowHandler = (event: Event) => {
                const detail = (event as CustomEvent<{ name?: string }>).detail;
                if (!panelName || detail?.name !== panelName) return;
                void this.loadVisualizationData().then(() => {
                    this._ensureExplorerReady();
                    this._scheduleViewportRefresh();
                });
            };
            this.closest('wa-tab-group')?.addEventListener('wa-tab-show', this._tabShowHandler);
        }
    }

    private async loadVisualizationData() {
        if (this.visualizationLoaded) return;
        this.visualizationLoaded = await ensureModelGraphVisualization('pp-model-explorer');
        if (this.visualizationLoaded) {
            this.hydrateEmbeddedData();
        }
    }

    private _scheduleViewportRefresh() {
        cancelAnimationFrame(this._fitRaf);
        this._fitRaf = requestAnimationFrame(() => {
            if (!this.graphData || this.explorerHidden) return;
            const explorerAny = this.explorer as any;
            if (!this.explorer || !explorerAny?.ready) return;
            void this._applyInitialViewport();
        });
    }

    private _cloneGraphData() {
        if (!this.graphData) return null;
        if (typeof structuredClone === 'function') {
            return structuredClone(this.graphData);
        }
        return JSON.parse(JSON.stringify(this.graphData));
    }

    private async _ensureExplorerReady() {
        await this.updateComplete;
        if (!this.explorer || !this.graphData || this.explorerHidden) return;
        await this._initExplorer();
    }

    private _fitGraphToViewport(): boolean {
        const explorer = this.explorer as any;
        const graphNodes = explorer?.graph?.children;
        const svg = explorer?.svgItem as SVGSVGElement | undefined;
        if (!svg || !graphNodes?.length) return false;

        const visibleNodes = graphNodes.filter((node: any) =>
            node &&
            node.id !== 'root' &&
            node.x !== undefined &&
            node.y !== undefined &&
            !node.filtered
        );
        if (!visibleNodes.length) return false;

        let minX = Number.POSITIVE_INFINITY;
        let minY = Number.POSITIVE_INFINITY;
        let maxX = Number.NEGATIVE_INFINITY;
        let maxY = Number.NEGATIVE_INFINITY;

        for (const node of visibleNodes) {
            const width = node.width || 0;
            const height = node.height || 0;
            minX = Math.min(minX, node.x);
            minY = Math.min(minY, node.y);
            maxX = Math.max(maxX, node.x + width);
            maxY = Math.max(maxY, node.y + height);
        }

        const containerRect = this.explorerContainer?.getBoundingClientRect();
        const viewportWidth = containerRect?.width || this.explorer.getBoundingClientRect().width;
        const viewportHeight = containerRect?.height || this.explorer.getBoundingClientRect().height;
        if (!viewportWidth || !viewportHeight) return false;

        const boundsWidth = Math.max(1, maxX - minX);
        const boundsHeight = Math.max(1, maxY - minY);
        const padding = Math.max(80, Math.min(180, Math.max(boundsWidth, boundsHeight) * 0.12));

        let viewBoxWidth = boundsWidth + padding * 2;
        let viewBoxHeight = boundsHeight + padding * 2;
        const aspectRatio = viewportWidth / viewportHeight;
        const graphRatio = viewBoxWidth / viewBoxHeight;

        if (graphRatio > aspectRatio) {
            viewBoxHeight = viewBoxWidth / aspectRatio;
        } else {
            viewBoxWidth = viewBoxHeight * aspectRatio;
        }

        let centerX = minX + boundsWidth / 2;
        let centerY = minY + boundsHeight / 2;

        const maxInitialDimension = typeof explorer?.zoomMax === 'number'
            ? explorer.zoomMax * 0.9
            : Number.POSITIVE_INFINITY;
        if (Number.isFinite(maxInitialDimension)) {
            const dominantDimension = Math.max(viewBoxWidth, viewBoxHeight);
            if (dominantDimension > maxInitialDimension) {
                const scale = maxInitialDimension / dominantDimension;
                viewBoxWidth *= scale;
                viewBoxHeight *= scale;

                const focusNode = visibleNodes.find((node: any) => node.id === this.nodeId);
                if (focusNode) {
                    centerX = focusNode.x + (focusNode.width || 0) / 2;
                    centerY = focusNode.y + (focusNode.height || 0) / 2;
                }
            }
        }

        const viewBoxX = centerX - viewBoxWidth / 2;
        const viewBoxY = centerY - viewBoxHeight / 2;

        svg.setAttribute('viewBox', `${viewBoxX} ${viewBoxY} ${viewBoxWidth} ${viewBoxHeight}`);
        explorer.zoomX = viewBoxX;
        explorer.zoomY = viewBoxY;
        explorer.zoomW = viewBoxWidth;
        explorer.zoomH = viewBoxHeight;
        explorer.requestUpdate();
        return true;
    }

    private async _initExplorer() {
        if (!this.graphData) return;

        await this.updateComplete;
        if (!this.explorer) return;
        if (this._initializedExplorer === this.explorer) {
            return;
        }

        this.explorer.embeddedMode = true;
        this.explorer.renderEqualizer = false;
        this.explorer.hideExamples = true;

        if (this.nodeId) {
            this.explorer.povMode = true;
            this.explorer.povNodeId = this.nodeId;
            this.explorer.disablePovMode = false;
        }

        this.explorer.hideControls = true;
        const graphData = this._cloneGraphData();
        if (!graphData) return;
        this.explorer.updateGraphResponse(graphData);
        this._initializedExplorer = this.explorer;

        if (this.nodeId) {
            clearInterval(this._readyPoll);
            clearTimeout(this._readyTimeout);
            this._readyPoll = window.setInterval(() => {
                if ((this.explorer as any).ready) {
                    clearInterval(this._readyPoll);
                    this._applyInitialViewport();
                }
            }, 20);
            this._readyTimeout = window.setTimeout(() => clearInterval(this._readyPoll), 3000);
        }
    }

    private async _applyInitialViewport() {
        for (let attempt = 0; attempt < 12; attempt++) {
            await this.explorer.updateComplete;
            await new Promise(resolve => requestAnimationFrame(() => resolve(undefined)));
            if (this._fitGraphToViewport()) return;
        }

        const targetNode = this.graphData.nodes?.find(
            (n: any) => n.id === this.nodeId
        );
        if (targetNode) {
            this.explorer.moveToNode(targetNode, false, true);
        }
    }

    private toggleExplorer() {
        this.explorerHidden = !this.explorerHidden;
        localStorage.setItem('pp-explorer-hidden', String(this.explorerHidden));
        if (this.explorerHidden) {
            this._initializedExplorer = null;
            return;
        }
        void this._ensureExplorerReady();
    }

    zoomIn() { this.explorer?.zoomIn(); }
    zoomOut() { this.explorer?.zoomOut(); }
    rotate() { this.explorer?.rotate(); }
    resetView() {
        if (!this.explorer || !this.graphData) return;
        (this.explorer as any).direction = 'RIGHT';
        const graphData = this._cloneGraphData();
        if (!graphData) return;
        this.explorer.updateGraphResponse(graphData);
        this._readyPoll = window.setInterval(() => {
            if ((this.explorer as any).ready) {
                clearInterval(this._readyPoll);
                this._applyInitialViewport();
            }
        }, 20);
        this._readyTimeout = window.setTimeout(() => clearInterval(this._readyPoll), 3000);
    }

    openExpanded() {
        if (this.expandedDialog) {
            this.expandedDialog.remove();
        }

        const modalExplorer = document.createElement('pp-explorer');
        modalExplorer.embeddedMode = true;
        modalExplorer.renderEqualizer = false;
        modalExplorer.hideExamples = true;
        modalExplorer.hideControls = true;
        modalExplorer.addEventListener(ExplorerNodeClicked, this._handleExplorerNodeClick as EventListener);
        if (this.nodeId) {
            modalExplorer.povMode = true;
            modalExplorer.povNodeId = this.nodeId;
            modalExplorer.disablePovMode = false;
        }

        this.expandedDialog = openExpandedDialog({
            title: 'Dependency explorer',
            name: this.name,
            buttons: [
                {icon: 'zoom-in', label: 'Zoom In', tip: 'Zoom in', onClick: () => modalExplorer.zoomIn()},
                {icon: 'zoom-out', label: 'Zoom Out', tip: 'Zoom out', onClick: () => modalExplorer.zoomOut()},
                {icon: 'arrow-clockwise', label: 'Rotate', tip: 'Rotate layout', onClick: () => modalExplorer.rotate()},
                {icon: 'x-diamond', label: 'Reset View', tip: 'Reset view', onClick: () => {
                    (modalExplorer as any).direction = 'RIGHT';
                    const graphData = this._cloneGraphData();
                    if (!graphData) return;
                    modalExplorer.updateGraphResponse(graphData);
                }},
            ],
            content: modalExplorer,
            // Load graph data into the modal explorer once it is in the DOM.
            onShown: () => {
                const graphData = this._cloneGraphData();
                if (!graphData) return;
                modalExplorer.updateGraphResponse(graphData);
            },
            onClosed: () => {
                this.expandedDialog = null;
            },
        });
    }

    renderToolbar() {
        const ids = this.ids;
        return html`
            <div class="toolbar">
                ${iconButton({id: `${ids}-hide`, icon: this.explorerHidden ? 'eye-slash' : 'eye',
                    label: this.explorerHidden ? 'Show Explorer' : 'Hide Explorer',
                    tip: this.explorerHidden ? 'Show explorer' : 'Hide explorer',
                    className: this.explorerHidden ? 'hide-toggle hidden' : 'hide-toggle', onClick: () => this.toggleExplorer()})}
                ${iconButton({id: `${ids}-zoom-in`, icon: 'zoom-in', label: 'Zoom In', tip: 'Zoom in', onClick: () => this.zoomIn()})}
                ${iconButton({id: `${ids}-zoom-out`, icon: 'zoom-out', label: 'Zoom Out', tip: 'Zoom out', onClick: () => this.zoomOut()})}
                ${iconButton({id: `${ids}-rotate`, icon: 'arrow-clockwise', label: 'Rotate', tip: 'Rotate layout', onClick: () => this.rotate()})}
                ${iconButton({id: `${ids}-reset`, icon: 'x-diamond', label: 'Reset View', tip: 'Reset view', onClick: () => this.resetView()})}
                ${iconButton({id: `${ids}-expand`, icon: 'arrows-fullscreen', label: 'Expand', tip: 'Expand fullscreen', onClick: () => this.openExpanded()})}
            </div>
        `;
    }

    // The page adds the graph data as a script inside this element. On the first
    // render, drop only the server frame, keep that script, and stop being
    // server markup, so the base class does not clear the element.
    protected willUpdate(changed: PropertyValues): void {
        if (!this.hasUpdated && this.hasAttribute('data-pp-ssr')) {
            this.querySelectorAll(':scope > :not(script)').forEach((node) => node.remove());
            this.removeAttribute('data-pp-ssr');
        }
        super.willUpdate(changed);
    }

    // The server wrote a frame at the drawn size; keep it until the graph arrives.
    protected canReplaceServerMarkup(): boolean {
        return !!this.graphData;
    }

    render() {
        if (!this.graphData) return nothing;
        if (this.explorerHidden) {
            return html`
                <div class="explorer-wrapper">
                    <h2 class="pp-caps">Dependency explorer</h2>
                    ${this.renderToolbar()}
                </div>
            `;
        }
        return html`
            <div class="explorer-wrapper">
                <h2 class="pp-caps">Dependency explorer</h2>
                ${this.renderToolbar()}
                <div class="explorer-container">
                    <pp-explorer @explorerNodeClicked=${this._handleExplorerNodeClick}></pp-explorer>
                </div>
            </div>
        `;
    }
}
