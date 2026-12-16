// Copyright 2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io
// SPDX-License-Identifier: Apache-2.0

import {html, nothing, type TemplateResult} from 'lit';
import '@awesome.me/webawesome/dist/components/split-panel/split-panel.js';
import {iconButton} from '../../utils/icon-button.js';
import '../shared/code-viewer.js';

/** Render the original Mermaid text only when a reader asks for it. */
export function mermaidCode(source: string) {
    return html`<pp-code-viewer .code=${source} language="mermaid" embedded></pp-code-viewer>`;
}

/** A null source gives the diagram all the space. Keep the view mounted so toggling source preserves pan and zoom. */
export function diagramSplit(view: TemplateResult, source: string | null, ids: string, toggle: (event: Event) => void) {
    return html`
        <wa-split-panel class="diagram-split" .position=${source === null ? 100 : 60} ?disabled=${source === null}>
            <div slot="start" class="diagram-view">
                ${view}
                ${source === null ? html`
                    <button type="button" class="collapse-tab" aria-label="Show Mermaid source" aria-expanded="false" @click=${toggle}>
                        <wa-icon name="chevron-left"></wa-icon>
                    </button>
                ` : nothing}
            </div>
            ${source === null ? nothing : html`
                <wa-icon slot="divider" name="grip-vertical"></wa-icon>
                <div slot="end" class="code-view">
                    <div class="code-header">
                        Mermaid source
                        ${iconButton({id: `${ids}-copy-source`, icon: 'copy', label: 'Copy Mermaid source to clipboard',
                            tip: 'Copy Mermaid source to clipboard', className: 'copy-source-btn',
                            onClick: () => void navigator.clipboard?.writeText(source)})}
                        ${iconButton({id: `${ids}-collapse`, icon: 'chevron-right', label: 'Collapse source',
                            className: 'collapse-btn', onClick: toggle})}
                    </div>
                    <div class="code-content">${mermaidCode(source)}</div>
                </div>
            `}
        </wa-split-panel>
    `;
}
