import {html, nothing, TemplateResult} from 'lit';
import {customElement, property, state} from 'lit/decorators.js';
import '@awesome.me/webawesome/dist/components/dropdown/dropdown.js';
import '@awesome.me/webawesome/dist/components/dropdown-item/dropdown-item.js';
import '@awesome.me/webawesome/dist/components/checkbox/checkbox.js';
import '@awesome.me/webawesome/dist/components/button/button.js';
import '@awesome.me/webawesome/dist/components/icon/icon.js';
import '@awesome.me/webawesome/dist/components/spinner/spinner.js';
import '@awesome.me/webawesome/dist/components/tooltip/tooltip.js';
import {docHref, modelHref, operationHref, overviewHref} from '../../utils/doc-links.js';
import {navOperationTooltip} from './nav-tag.js';
import type {ViolationCounts} from '../../utils/violations.js';
import {multiContractGroups, type SiteContractGroup, type SiteContractLink} from '../../utils/contract-navigation.js';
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
    operationId: string;
    summary: string;
    slug: string;
    deprecated: boolean;
    counts?: ViolationCounts;
}

interface NavModelGroup {
    name: string;
    typeSlug: string;
    models: NavModel[] | null;
    counts?: ViolationCounts;
}

interface NavModel {
    name: string;
    slug: string;
    typeSlug: string;
    protocol?: string;
    protocols?: string[];
    counts?: ViolationCounts;
}

interface NavContentPage {
    title: string;
    label?: string;
    slug: string;
    href: string;
    description?: string;
}

let navInstanceID = 0;

@customElement('pp-nav')
export class PpNav extends LightElement {

    @property({attribute: 'data-nav'}) navJson = '';
    @property({attribute: 'data-pages'}) pagesJson = '';
    @property({attribute: 'data-models'}) modelsJson = '';
    @property({attribute: 'data-webhooks'}) webhooksJson = '';
    @property({attribute: 'data-active'}) activeSlug = '';
    @property({attribute: 'data-docs-expires-at'}) docsExpiresAt = '';
    @property({attribute: 'data-archive-export-url'}) archiveExportUrl = '';
    @property({attribute: 'data-has-content-pages', type: Boolean}) hasContentPagesFallback = false;
    @state() private tags: NavTag[] = [];
    @state() private pages: NavContentPage[] = [];
    @state() private modelGroups: NavModelGroup[] = [];
    @state() private webhooks: NavOperation[] = [];
    @state() private expiryTick = 0;
    /** The filter box's text. Rows match when every word is in them. */
    @state() private filter = '';
    private filterSelection?: [number, number, 'forward' | 'backward' | 'none'];
    @state() private hostedArchiveControls = false;
    @state() private archiveFormat: 'zip' | 'tar.gz' = 'zip';
    @state() private includeDiagnostics = false;
    @state() private includeAIDocs = false;
    @state() private archiveExporting = false;
    @state() private archiveExportError = "";
    private archiveExportTargetOrigin = '';
    private directArchiveAttempt?: {url: string; key: string};
    private archiveExportRequestId = 0;
    private activeArchiveExportRequestId = 0;
    private expiryTimer?: number;
    private loggedEmptyState = false;
    private loggedContentState = false;
    private readonly hostMessageHandler = (event: MessageEvent) => this.handleHostMessage(event);
    private readonly contractNavigationID = `pp-contract-navigation-${++navInstanceID}`;
    // The archive checkboxes' ids, which their tooltips name.
    private readonly archiveID = `pp-nav-archive-${navInstanceID}`;

    private logPerf(stage: string, detail?: unknown) {
        const logger = (globalThis as Record<string, unknown>).__PP_LOG as ((stage: string, detail?: unknown) => void) | undefined;
        if (typeof logger === 'function') {
            logger(stage, detail);
        }
    }

    private previewHoldEnabled(): boolean {
        return this.getAttribute('data-pp-preview-hold') === 'true';
    }

    private developerMode(): boolean {
        return document.body?.dataset.ppDeveloperMode === 'true';
    }

    private hasHydratedNav(): boolean {
        return this.hasAttribute('data-nav') ||
            this.hasAttribute('data-pages') ||
            this.hasAttribute('data-models') ||
            this.hasAttribute('data-webhooks') ||
            this.hasAttribute('data-pp-nav-cached');
    }

    private hasNavContent(): boolean {
        return this.tags.length > 0 || this.pages.length > 0 || this.modelGroups.length > 0 || this.webhooks.length > 0;
    }

    // The server wrote this page's navigation; it stays until the nav data
    // arrives and the same markup can be rendered in its place.
    protected canReplaceServerMarkup(): boolean {
        // A held nav (a docs or catalog page) keeps the markup the server wrote.
        if (this.previewHoldEnabled()) {
            return false;
        }
        // Lit asks before willUpdate parses the data, so this reads the
        // attributes the cache script sets, not the parsed lists.
        return this.hasHydratedNav();
    }

    private archiveControlsEnabled(): boolean {
        return this.hostedArchiveControls || this.archiveExportUrl.trim() !== '';
    }

    private ensureExpiryTimer() {
        const timestamp = Date.parse(this.docsExpiresAt);
        if (Number.isNaN(timestamp)) {
            this.stopExpiryTimer();
            return;
        }
        if (Date.now() >= timestamp) {
            this.stopExpiryTimer();
            return;
        }
        if (this.expiryTimer === undefined) {
            this.expiryTimer = window.setInterval(() => {
                this.expiryTick++;
                if (Date.now() >= timestamp) {
                    this.stopExpiryTimer();
                }
            }, 1000);
        }
    }

    private stopExpiryTimer() {
        if (this.expiryTimer !== undefined) {
            window.clearInterval(this.expiryTimer);
            this.expiryTimer = undefined;
        }
    }

    private docsExpiryLabel(timestamp: number): TemplateResult {
        this.expiryTick;
        const seconds = Math.floor(Math.max(0, timestamp - Date.now()) / 1000);
        if (seconds <= 0) {
            return html`docs expired!`;
        }
        const minutes = Math.floor(seconds / 60);
        if (minutes >= 2) {
            return html`docs expire in <strong>${minutes}</strong> minutes`;
        }
        if (minutes === 1) {
            return html`docs expire in <strong>under two minutes</strong>`;
        }
        return html`docs expiring in <strong>${seconds} second${seconds !== 1 ? 's' : ''}</strong>`;
    }

    private renderDocsExpiry() {
        const timestamp = Date.parse(this.docsExpiresAt);
        if (Number.isNaN(timestamp)) {
            return nothing;
        }
        const label = this.docsExpiryLabel(timestamp);
        const remaining = timestamp - Date.now();
        const expired = remaining <= 0;
        const critical = !expired && remaining < 60_000;
        return html`
            <div class="docs-expiry ${critical ? 'critical' : ''} ${expired ? 'expired' : ''}" aria-live="polite">${label}</div>`;
    }

    private renderHostedArchiveControls() {
        if (!this.archiveControlsEnabled()) {
            return nothing;
        }
        return html`
            <div class="host-archive-controls" aria-label="Documentation archive export">
                <div class="host-archive-controls-title">export documentation</div>
                <div class="host-archive-control-row">
                    <wa-checkbox
                        id=${`${this.archiveID}-diagnostics`}
                        class="archive-option"
                        ?checked=${this.includeDiagnostics}
                        @change=${this.handleIncludeDiagnosticsChange}>
                        diagnostics?
                    </wa-checkbox>
                    <wa-tooltip class="archive-option-tooltip" for=${`${this.archiveID}-diagnostics`} placement="top">
                        Include quality diagnostics in generated docs
                    </wa-tooltip>
                    <wa-checkbox
                        id=${`${this.archiveID}-ai-docs`}
                        class="archive-option"
                        ?checked=${this.includeAIDocs}
                        @change=${this.handleIncludeAIDocsChange}>
                        AI docs?
                    </wa-checkbox>
                    <wa-tooltip class="archive-option-tooltip" for=${`${this.archiveID}-ai-docs`} placement="top">
                        INCLUDE llms.txt & AGENTIC READY VERSION OF DOCUMENTATION
                    </wa-tooltip>
                    <wa-dropdown class="archive-format-dropdown" skidding="0" distance="4" @wa-select=${this.handleArchiveFormatSelect}>
                        <wa-button slot="trigger" class="archive-format-trigger" size="small" with-caret>
                            <wa-icon slot="start" name="download"></wa-icon>
                            ${this.archiveFormat}
                        </wa-button>
                        <wa-dropdown-item value="zip" type="checkbox" .checked=${this.archiveFormat === 'zip'}>
                            zip
                        </wa-dropdown-item>
                        <wa-dropdown-item value="tar.gz" type="checkbox" .checked=${this.archiveFormat === 'tar.gz'}>
                            tar.gz
                        </wa-dropdown-item>
                    </wa-dropdown>
                    <wa-button
                        class="archive-download-button"
                        ?disabled=${this.archiveExporting}
                        aria-busy=${this.archiveExporting ? 'true' : 'false'}
                        @click=${this.requestArchiveExport}
                        aria-label=${this.archiveExporting ? 'Exporting documentation archive' : 'Download documentation archive'}>
                        ${this.archiveExporting ? html`<wa-spinner></wa-spinner>` : 'export'}
                    </wa-button>
                </div>
                ${this.archiveExportError ? html`<p role="alert">${this.archiveExportError}</p>` : ''}
            </div>
        `;
    }

    private handleArchiveFormatSelect(event: CustomEvent) {
        const value = event.detail?.item?.value;
        if (value === 'zip' || value === 'tar.gz') {
            this.archiveFormat = value;
        }
    }

    private handleIncludeDiagnosticsChange(event: Event) {
        this.includeDiagnostics = Boolean((event.target as HTMLInputElement | null)?.checked);
    }

    private handleIncludeAIDocsChange(event: Event) {
        this.includeAIDocs = Boolean((event.target as HTMLInputElement | null)?.checked);
    }

    private canRequestHostedArchiveExport(): boolean {
        return this.hostedArchiveControls && this.archiveExportTargetOrigin !== '' && Boolean(window.parent);
    }

    private isEmbeddedInHost(): boolean {
        return Boolean(window.parent && window.parent !== window);
    }

    private postHostedArchiveExport(requestId: number) {
        if (!this.canRequestHostedArchiveExport()) {
            return false;
        }
        window.parent.postMessage({
            type: 'ppress:export',
            requestId,
            format: this.archiveFormat,
            diagnostics: this.includeDiagnostics,
            llm: this.includeAIDocs,
        }, this.archiveExportTargetOrigin);
        return true;
    }

    private archiveExportURL(directExportURL: string): URL {
        const url = new URL(directExportURL, window.location.href);
        url.searchParams.set('format', this.archiveFormat);
        if (this.includeDiagnostics) {
            url.searchParams.set('diagnostics', 'true');
        }
        if (this.includeAIDocs) {
            url.searchParams.set('llm', 'true');
        }
        return url;
    }

    private archiveFilenameFromResponse(response: Response, format: 'zip' | 'tar.gz'): string {
        const disposition = response.headers.get('content-disposition') || '';
        const encodedMatch = disposition.match(/filename\*=UTF-8''([^;]+)/i);
        if (encodedMatch?.[1]) {
            try {
                return decodeURIComponent(encodedMatch[1].replace(/^"|"$/g, ''));
            } catch {
                return encodedMatch[1].replace(/^"|"$/g, '');
            }
        }
        const filenameMatch = disposition.match(/filename="?([^";]+)"?/i);
        if (filenameMatch?.[1]) {
            return filenameMatch[1];
        }
        return `printing-press-docs.${format}`;
    }

    private async archiveErrorFromResponse(response: Response): Promise<unknown> {
        const body = await response.text();
        try {
            return JSON.parse(body);
        } catch {
            return new Error(body || response.statusText || 'Unable to export documentation archive.');
        }
    }

    private downloadArchiveBlob(blob: Blob, filename: string) {
        const url = URL.createObjectURL(blob);
        const link = document.createElement('a');
        link.href = url;
        link.download = filename;
        link.click();
        window.setTimeout(() => URL.revokeObjectURL(url), 500);
    }

    private async requestDirectArchiveExport(directExportURL: string) {
        const format = this.archiveFormat;
        const url = this.archiveExportURL(directExportURL);
        const identity = url.toString();
        if (this.directArchiveAttempt?.url !== identity) {
            // getRandomValues also works on HTTP preview origins, unlike randomUUID.
            const key = Array.from(crypto.getRandomValues(new Uint8Array(16)), byte => byte.toString(16).padStart(2, '0')).join('');
            this.directArchiveAttempt = {url: identity, key};
        }
        const attempt = this.directArchiveAttempt;
        const response = await fetch(identity, {
            method: 'POST',
            credentials: 'include',
            headers: {'Idempotency-Key': attempt.key},
        });
        if (!response.ok) {
            if (response.headers.get('Idempotency-Status') === 'rejected' && this.directArchiveAttempt === attempt) {
                this.directArchiveAttempt = undefined;
            }
            throw await this.archiveErrorFromResponse(response);
        }
        const blob = await response.blob();
        this.downloadArchiveBlob(blob, this.archiveFilenameFromResponse(response, format));
        if (this.directArchiveAttempt === attempt) this.directArchiveAttempt = undefined;
    }

    private beginArchiveExport(): number {
        this.archiveExporting = true;
        this.archiveExportError = '';
        this.activeArchiveExportRequestId = ++this.archiveExportRequestId;
        return this.activeArchiveExportRequestId;
    }

    private completeArchiveExport(requestId?: number) {
        if (requestId !== undefined && this.activeArchiveExportRequestId !== requestId) {
            return;
        }
        this.archiveExporting = false;
        this.activeArchiveExportRequestId = 0;
    }

    private async requestArchiveExport() {
        if (this.archiveExporting) {
            return;
        }
        if (this.canRequestHostedArchiveExport()) {
            const requestId = this.beginArchiveExport();
            if (!this.postHostedArchiveExport(requestId)) {
                this.completeArchiveExport(requestId);
            }
            return;
        }
        const directExportURL = this.archiveExportUrl.trim();
        if (directExportURL && !this.isEmbeddedInHost()) {
            const requestId = this.beginArchiveExport();
            try {
                await this.requestDirectArchiveExport(directExportURL);
            } catch (error) {
                const problem = error as {detail?: string};
                this.archiveExportError = problem?.detail || 'The export did not complete. Retry with these options to check the same request.';
            } finally {
                this.completeArchiveExport(requestId);
            }
        }
    }

    private handleHostMessage(event: MessageEvent) {
        if (event.source !== window.parent) {
            return;
        }
        const data = event.data as { type?: string; enabled?: boolean; requestId?: number; message?: string } | null;
        if (!data || typeof data !== 'object') {
            return;
        }
        if (data.type === 'doctor:archive-controls') {
            this.hostedArchiveControls = data.enabled === true;
            this.archiveExportTargetOrigin = this.hostedArchiveControls ? event.origin : '';
            return;
        }
        if (data.type === 'doctor:archive-export-complete' || data.type === 'doctor:archive-export-error') {
            if (this.archiveExportTargetOrigin && event.origin !== this.archiveExportTargetOrigin) {
                return;
            }
            this.completeArchiveExport(typeof data.requestId === 'number' ? data.requestId : undefined);
            if (data.type === 'doctor:archive-export-error' && data.message) {
                console.error('Unable to export documentation archive:', data.message);
            }
        }
    }

    private renderFallbackNav() {
        const guideRows = [74, 66, 58, 70];
        const operationRows = [100, 92, 84, 78, 88, 74];
        const modelRows = [96, 86, 82, 90, 76, 88, 80, 72];
        const local = html`
            <div class="pp-nav-fallback-home">${this.overviewLabel()}</div>
            ${this.developerMode()
                ? html`<div class="pp-nav-fallback-home diagnostics">Diagnostics</div>`
                : nothing}
            ${this.hasContentPagesFallback
                ? html`
                    <div class="pp-nav-fallback-section pp-nav-fallback-guides">
                        <h4>Guides</h4>
                        <div class="pp-nav-fallback-list">
                            ${guideRows.map((width) => html`
                                <div class="pp-nav-fallback-row" style=${`width:${width}%;`}></div>`)}
                        </div>
                    </div>
                `
                : nothing}
            <div class="pp-nav-fallback-section">
                <h4>Operations</h4>
                <div class="pp-nav-fallback-list">
                    ${operationRows.map((width) => html`
                        <div class="pp-nav-fallback-row" style=${`width:${width}%;`}></div>`)}
                </div>
            </div>
            <div class="pp-nav-fallback-section">
                <h4>Models</h4>
                <div class="pp-nav-fallback-list">
                    ${modelRows.map((width) => html`
                        <div class="pp-nav-fallback-row" style=${`width:${width}%;`}></div>`)}
                </div>
            </div>`;
        const groups = this.contractGroups();
        return html`
            <div class="pp-nav-fallback" aria-hidden="true">
                ${this.renderHostedArchiveControls()}
                ${this.renderDocsExpiry()}
                ${groups.length ? this.renderContractNavigation(groups, local, true) : local}
            </div>
        `;
    }

    private overviewLabel(): string {
        return document.body?.dataset.ppOverviewLabel?.trim() || 'API overview';
    }

    private contractGroups(): SiteContractGroup[] {
        return multiContractGroups(document.body?.dataset.ppContracts);
    }

    private handleContractVersionSelect(event: CustomEvent<{item?: {value?: string}}>) {
        const target = event.detail?.item?.value;
        if (typeof target === 'string' && target !== '') {
            window.location.href = target;
        }
    }

    private renderContractVersionPicker(contract: SiteContractLink) {
        const versions = contract.versions;
        if (!contract.active || versions.length <= 1) {
            return nothing;
        }
        const currentVersion = contract.currentVersion || versions.find((version) => version.active)?.label || '';
        return html`
            <wa-dropdown class="contract-version-dropdown" skidding="0" distance="4" @wa-select=${this.handleContractVersionSelect}>
                <wa-button
                    slot="trigger"
                    class="contract-version-trigger"
                    size="small"
                    with-caret
                    aria-label=${`Select version for ${contract.label}, current version ${currentVersion}`}>
                    ${currentVersion}
                </wa-button>
                ${versions.map((version) => html`
                    <wa-dropdown-item
                        class="contract-version-item"
                        value=${docHref(version.href)}
                        type="checkbox"
                        .checked=${Boolean(version.active)}
                        aria-current=${version.active ? 'page' : nothing}>
                        ${version.label}
                    </wa-dropdown-item>`)}
            </wa-dropdown>`;
    }

    private renderContractNavigation(groups: SiteContractGroup[], localNavigation: TemplateResult, fallback = false) {
        return html`
            <nav class="contract-navigation ${fallback ? 'pp-nav-fallback-contracts' : ''}" aria-label="Service contracts">
                ${document.body?.dataset.ppServiceName?.trim()
                    ? html`<div class="contract-service-name">${document.body.dataset.ppServiceName}</div>`
                    : nothing}
                ${groups.map((group, groupIndex) => {
                    const headingID = `${this.contractNavigationID}-${groupIndex}`;
                    return html`
                        <section class="contract-group" aria-labelledby=${headingID}>
                            <h4 id=${headingID} class="contract-role-heading">${group.label}</h4>
                            <ul class="contract-list" aria-labelledby=${headingID}>
                                ${group.contracts.map((contract) => html`
                                    <li class="contract-item ${contract.active ? 'active' : ''}">
                                        <div class="contract-row">
                                            <a
                                                class="contract-link ${contract.active ? 'active' : ''}"
                                                href=${docHref(contract.href)}
                                                aria-current=${contract.active ? 'page' : nothing}>
                                                ${contract.label}
                                            </a>
                                            ${fallback ? nothing : this.renderContractVersionPicker(contract)}
                                        </div>
                                        ${contract.active
                                            ? html`<div class="contract-local-navigation">${localNavigation}</div>`
                                            : nothing}
                                    </li>`)}
                            </ul>
                        </section>`;
                })}
            </nav>`;
    }

    /** The server's nav preview, among the nodes written inside the element. */
    private authoredPreview(): Element | null {
        for (const node of this.authored) {
            if (node instanceof Element) {
                const preview = node.matches('.pp-nav-preview') ? node : node.querySelector('.pp-nav-preview');
                if (preview) return preview;
            }
        }
        return null;
    }

    connectedCallback() {
        super.connectedCallback();
        window.addEventListener('message', this.hostMessageHandler);
        this.ensureExpiryTimer();
        const preview = this.authoredPreview();
        this.logPerf('nav:connected', {
            activeSlug: this.activeSlug,
            cached: this.hasAttribute('data-pp-nav-cached'),
            preview: !!preview,
            previewHold: this.previewHoldEnabled(),
        });
    }

    disconnectedCallback() {
        window.removeEventListener('message', this.hostMessageHandler);
        this.stopExpiryTimer();
        super.disconnectedCallback();
    }

    willUpdate(changed: Map<string, unknown>) {
        if (!this.hasUpdated) {
            // Text typed into the server-written box before the script ran.
            const input = this.querySelector<HTMLInputElement>('.nav-filter-input');
            if (input) {
                this.filter = input.value;
                if (input === document.activeElement) {
                    this.filterSelection = [input.selectionStart ?? 0, input.selectionEnd ?? 0, input.selectionDirection ?? 'none'];
                }
            }
        }
        if (changed.has('navJson')) {
            try {
                this.tags = this.navJson ? JSON.parse(this.navJson) || [] : [];
            } catch {
                this.tags = [];
            }
        }
        if (changed.has('pagesJson')) {
            try {
                this.pages = this.pagesJson ? JSON.parse(this.pagesJson) || [] : [];
            } catch {
                this.pages = [];
            }
        }
        if (changed.has('modelsJson')) {
            try {
                this.modelGroups = this.modelsJson ? JSON.parse(this.modelsJson) || [] : [];
            } catch {
                this.modelGroups = [];
            }
        }
        if (changed.has('webhooksJson')) {
            try {
                this.webhooks = this.webhooksJson ? JSON.parse(this.webhooksJson) || [] : [];
            } catch {
                this.webhooks = [];
            }
        }
        if (changed.has('docsExpiresAt')) {
            this.ensureExpiryTimer();
        }
    }

    protected firstUpdated() {
        if (!this.filterSelection) return;
        const input = this.querySelector<HTMLInputElement>('.nav-filter-input');
        input?.focus({preventScroll: true});
        input?.setSelectionRange(...this.filterSelection);
        this.filterSelection = undefined;
    }

    updated() {
        const hasContent = this.tags.length > 0 || this.pages.length > 0 || this.modelGroups.length > 0 || this.webhooks.length > 0;
        if (!hasContent && !this.loggedEmptyState) {
            this.loggedEmptyState = true;
            this.logPerf('nav:empty-render');
        }
        if (hasContent && !this.loggedContentState) {
            this.loggedContentState = true;
            this.logPerf('nav:content-render', {
                tags: this.tags.length,
                pages: this.pages.length,
                modelGroups: this.modelGroups.length,
                webhooks: this.webhooks.length,
            });
            if (this.previewHoldEnabled()) {
                this.logPerf('nav-preview:hold-active', {source: 'shadow-nav'});
                return;
            }
            const preview = this.authoredPreview();
            if (preview) {
                preview.remove();
                this.logPerf('nav-preview:removed', {source: 'shadow-nav'});
            }
        }
    }

    private renderLocalNavigation() {
        const terms = this.filterTerms();
        const results = terms.length ? this.filterResults(terms) : undefined;
        const count = results ? results.ops.length + results.models.length : 0;
        return html`
            <a class="nav-home ${!this.activeSlug ? 'active' : ''}" href=${overviewHref()}
               aria-current=${!this.activeSlug ? 'page' : nothing}>
                <wa-icon name="chevron-right" class="nav-home-chevron"></wa-icon>
                ${this.overviewLabel()}
            </a>
            ${this.developerMode()
                ? html`
                    <a class="nav-home diagnostics ${this.activeSlug === 'diagnostics' ? 'active' : ''}"
                       href=${docHref('diagnostics.html')} aria-current=${this.activeSlug === 'diagnostics' ? 'page' : nothing}>
                        <wa-icon name="chevron-right" class="nav-home-chevron"></wa-icon>
                        Diagnostics
                    </a>
                `
                : nothing}
            ${this.pages.length
                ? html`
                    <div class="nav-section nav-pages-section">
                        <h4>Guides</h4>
                        <ul class="nav-pages-list">
                            ${this.pages.map((page) => {
                                const active = this.activeSlug === `content/${page.slug}`;
                                return html`
                                    <li>
                                        <a class="nav-page-link ${active ? 'active' : ''}" href=${docHref(page.href || '')}
                                           aria-current=${active ? 'page' : nothing}>
                                            <wa-icon name="chevron-right" class="nav-page-chevron"></wa-icon>
                                            <span>${page.label || page.title || page.slug}</span>
                                        </a>
                                    </li>
                                `;
                            })}
                        </ul>
                    </div>
                `
                : nothing}
            ${this.hasFilterableRows() ? this.renderFilter() : nothing}
            <div role="status">${!results ? nothing : count
                ? html`<span class="nav-filter-count">${count} ${count === 1 ? 'result' : 'results'}</span>`
                : html`<p class="nav-filter-empty">Nothing matches “${this.filter.trim()}”.</p>`}</div>
            ${results ? this.renderFilterResults(results) : this.renderSections()}
        `;
    }

    private hasFilterableRows(): boolean {
        return this.tags.length > 0 || this.modelGroups.length > 0 || this.webhooks.length > 0;
    }

    private filterTerms(): string[] {
        return this.filter.toLowerCase().split(/\s+/).filter(Boolean);
    }

    /** The filter box. The server writes the same markup, so it is there before the script runs. */
    private renderFilter() {
        return html`
            <div class="nav-filter">
                <wa-icon name="search" class="nav-filter-icon"></wa-icon>
                <input type="search" class="nav-filter-input" placeholder="Filter" aria-label="Filter operations and models"
                       autocomplete="off" spellcheck="false" .value=${this.filter}
                       @input=${(event: Event) => { this.filter = (event.target as HTMLInputElement).value; }}
                       @keydown=${this.handleFilterKey}>
            </div>
        `;
    }

    private readonly handleFilterKey = (event: KeyboardEvent) => {
        if (event.key === 'Escape' && this.filter) {
            event.preventDefault();
            this.filter = '';
        } else if (event.key === 'Enter') {
            const first = this.querySelector<HTMLAnchorElement>('.nav-filter-list a');
            if (first) {
                event.preventDefault();
                first.click();
            }
        }
    };

    /** Every operation and webhook, with the tag it sits in. */
    private filterableOperations(): {op: NavOperation; tag: string}[] {
        const out: {op: NavOperation; tag: string}[] = [];
        const walk = (tags: NavTag[]) => {
            for (const tag of tags) {
                for (const op of tag.operations ?? []) out.push({op, tag: tag.name});
                if (tag.children) walk(tag.children);
            }
        };
        walk(this.tags);
        for (const op of this.webhooks) out.push({op, tag: 'Webhooks'});
        return out;
    }

    /** The rows that match the filter, in navigation order, as one flat list per kind. */
    private filterResults(terms: string[]) {
        const matches = (text: string) => {
            const lower = text.toLowerCase();
            return terms.every((term) => lower.includes(term));
        };
        const ops = this.filterableOperations().filter(({op, tag}) =>
            matches([op.summary, op.path, op.method, op.operationId, tag].join(' ')));
        const models = this.modelGroups.flatMap((group) => (group.models ?? [])
            .filter((model) => matches(`${model.name} ${group.name}`)));
        return {ops, models};
    }

    private renderFilterResults({ops, models}: ReturnType<PpNav['filterResults']>) {
        return html`
            ${ops.length
                ? html`
                    <div class="nav-section nav-filter-results">
                        <h4>Operations</h4>
                        <ul class="nav-filter-list">
                            ${ops.map(({op}) => html`
                                <li>
                                    <a href=${operationHref(op.slug)} class="${op.deprecated ? 'deprecated' : ''} ${op.slug === this.activeSlug ? 'active' : ''}" title=${navOperationTooltip(op)}
                                       aria-current=${op.slug === this.activeSlug ? 'page' : nothing}>
                                        <span class="op-title">${op.summary || op.path}</span>
                                        ${op.specKind === 'asyncapi'
                                            ? html`<pp-asyncapi-action action=${op.method} size="small"></pp-asyncapi-action>`
                                            : html`<pp-http-method mode="nav-naked" method=${op.method}></pp-http-method>`}
                                    </a>
                                </li>`)}
                        </ul>
                    </div>
                `
                : nothing}
            ${models.length
                ? html`
                    <div class="nav-section nav-filter-results">
                        <h4>Models</h4>
                        <ul class="nav-filter-list">
                            ${models.map((model) => html`
                                <li>
                                    <a href=${modelHref(model.typeSlug, model.slug)} class="${`${model.typeSlug}/${model.slug}` === this.activeSlug ? 'active' : ''}" title=${model.name}
                                       aria-current=${`${model.typeSlug}/${model.slug}` === this.activeSlug ? 'page' : nothing}>
                                        <span class="model-name">${model.name}</span>
                                    </a>
                                </li>`)}
                        </ul>
                    </div>
                `
                : nothing}
        `;
    }

    private renderSections() {
        return html`
            ${this.tags.length
                ? html`
                    <div class="nav-section nav-operations-section">
                        <h4>Operations</h4>
                        ${this.tags.map((tag) => html`
                            <pp-nav-tag .tag=${tag} .activeSlug=${this.activeSlug}></pp-nav-tag>`)}
                    </div>
                `
                : nothing}
            ${this.modelGroups.length
                ? html`
                    <div class="nav-section nav-models-section">
                        <h4>Models</h4>
                        ${this.modelGroups.map((group) => html`
                            <pp-nav-model-group .group=${group}
                                                .activeSlug=${this.activeSlug}></pp-nav-model-group>`)}
                    </div>
                `
                : nothing}
            ${this.webhooks.length
                ? html`
                    <div class="nav-section nav-webhooks-section">
                        <h4>Webhooks</h4>
                        <pp-nav-tag
                            .tag=${{
                                name: 'Webhooks',
                                summary: 'Webhooks',
                                children: null,
                                operations: this.webhooks,
                                isNavOnly: false
                            } as NavTag}
                            .activeSlug=${this.activeSlug}
                        ></pp-nav-tag>
                    </div>
                `
                : nothing}
        `;
    }

    render() {
        if (this.previewHoldEnabled()) {
            return this.slotted();
        }
        if (!this.hasNavContent() && !this.hasHydratedNav()) {
            return this.renderFallbackNav();
        }
        const localNavigation = this.renderLocalNavigation();
        const groups = this.contractGroups();
        return html`
            ${this.renderHostedArchiveControls()}
            ${this.renderDocsExpiry()}
            ${groups.length ? this.renderContractNavigation(groups, localNavigation) : localNavigation}
        `;
    }
}
