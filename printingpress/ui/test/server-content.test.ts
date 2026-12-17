import { describe, it, expect, beforeAll, beforeEach } from 'vitest';
import '../src/components/shared/media-type-selector.js';
import '../src/components/operations/curl-command.js';
import '../src/components/operations/operation-responses.js';
import '../src/components/operations/operation-parameters.js';
import '../src/components/shared/code-viewer.js';
import '../src/components/shared/cross-refs.js';
import '../src/components/shared/security-scheme.js';
import type { PpOperationResponses } from '../src/components/operations/operation-responses.js';

// Server markup as the Go content writers write it (content_*.go). The
// components keep it and give it behaviour.

class ResizeObserverStub {
    observe() {}
    unobserve() {}
    disconnect() {}
}

async function mount<T extends HTMLElement>(markup: string, selector: string): Promise<T> {
    document.body.innerHTML = markup;
    const el = document.querySelector(selector) as T & {updateComplete?: Promise<unknown>};
    await el.updateComplete;
    return el;
}

function change(select: HTMLSelectElement, value: string) {
    select.value = value;
    select.dispatchEvent(new Event('change', {bubbles: true}));
}

const block = (index: number, mediaType: string, hidden: boolean) =>
    `<div class="pp-media-type-block" data-index="${index}"${hidden ? ' hidden' : ''}><div class="media-type-ref"><select class="pp-media-type-select" aria-label="Media type">` +
    `<option value="0"${index === 0 ? ' selected' : ''}>application/xml</option><option value="1"${index === 1 ? ' selected' : ''}>application/json</option></select></div>` +
    `<p class="body">${mediaType}</p></div>`;

describe('server-written content', () => {
    beforeAll(() => {
        (globalThis as any).ResizeObserver = ResizeObserverStub;
    });

    beforeEach(() => {
        document.body.innerHTML = '';
    });

    it('moves focus, selection and the narrow select within one group of variant tabs', async () => {
        const group = `<div data-pp-variants><div class="pp-variant-tabs" role="tablist" aria-orientation="vertical">
            <button class="pp-variant-tab" role="tab" aria-selected="true" data-index="0">A</button>
            <button class="pp-variant-tab" role="tab" aria-selected="false" data-index="1" tabindex="-1">B</button>
            <button class="pp-variant-tab" role="tab" aria-selected="false" data-index="2" tabindex="-1">C</button></div>
            <select class="pp-variant-select"><option value="0">A</option><option value="1">B</option><option value="2">C</option></select>
            <div class="pp-variant-panel" data-index="0">A</div>
            <div class="pp-variant-panel" data-index="1" hidden>B</div>
            <div class="pp-variant-panel" data-index="2" hidden>C</div></div>`;
        const el = await mount<HTMLElement>(`<pp-schema-properties data-pp-ssr>${group}${group}</pp-schema-properties>`, 'pp-schema-properties');
        const [first, other] = el.querySelectorAll('[data-pp-variants]');
        const tabs = [...first.querySelectorAll('button')];
        const select = first.querySelector('select')!;
        const expectChosen = (index: number) => {
            expect(tabs.map(t => t.tabIndex)).toEqual(tabs.map((_, i) => i === index ? 0 : -1));
            expect(first.querySelector('[aria-selected="true"]')).toBe(tabs[index]);
            expect(first.querySelector<HTMLElement>('.pp-variant-panel:not([hidden])')!.dataset.index).toBe(String(index));
            expect(select.value).toBe(String(index));
            expect(other.querySelector('select')!.value).toBe('0');
        };

        tabs[0].focus();
        for (const [key, index] of [['ArrowLeft', 2], ['ArrowRight', 0], ['ArrowDown', 1], ['End', 2], ['ArrowUp', 1], ['Home', 0]] as const) {
            const event = new KeyboardEvent('keydown', {key, bubbles: true, cancelable: true});
            document.activeElement!.dispatchEvent(event);
            expect(event.defaultPrevented).toBe(true);
            expect(document.activeElement).toBe(tabs[index]);
            expectChosen(index);
        }
        tabs[2].click();
        expectChosen(2);
        change(select, '1');
        expectChosen(1);
    });

    it('keeps media-type blocks and switches them from each block select', async () => {
        const el = await mount<HTMLElement>(
            `<pp-media-type-selector id="pp-request-body-content" data-pp-owner="page" data-pp-ssr>${block(0, 'xml', true)}${block(1, 'json', false)}</pp-media-type-selector>`,
            'pp-media-type-selector');
        const blocks = () => Array.from(el.querySelectorAll<HTMLElement>(':scope > .pp-media-type-block')).map((b) => b.hidden);
        expect(blocks()).toEqual([true, false]);

        const shown = el.querySelector<HTMLSelectElement>('.pp-media-type-block[data-index="1"] .pp-media-type-select')!;
        change(shown, '0');

        expect(blocks()).toEqual([false, true]);
        expect(el.querySelector('.body:not([hidden])')?.textContent).toBe('xml');
        const next = el.querySelector<HTMLSelectElement>('.pp-media-type-block[data-index="0"] .pp-media-type-select')!;
        expect(next.value).toBe('0');
        expect(document.activeElement).toBe(next);
    });

    it('keeps cURL variants and switches them from the select', async () => {
        const el = await mount<HTMLElement>(
            `<pp-curl-command id="pp-operation-curl" data-pp-owner="page" data-pp-ssr><div class="selector-row"><div class="selector"><select class="pp-curl-select" aria-label="cURL variant"><option value="0">Prod</option><option value="1">Mock</option></select></div></div>` +
            `<pp-terminal-example class="pp-curl-variant" data-index="0" data-pp-owner="pp-curl-command" data-pp-ssr><button type="button" class="pp-terminal-example__copy">copy</button><pre>curl https://prod</pre></pp-terminal-example>` +
            `<pp-terminal-example class="pp-curl-variant" data-index="1" hidden data-pp-owner="pp-curl-command" data-pp-ssr><button type="button" class="pp-terminal-example__copy">copy</button><pre>curl https://mock</pre></pp-terminal-example></pp-curl-command>`,
            'pp-curl-command');

        change(el.querySelector<HTMLSelectElement>('.pp-curl-select')!, '1');

        const variants = Array.from(el.querySelectorAll<HTMLElement>('.pp-curl-variant'));
        expect(variants.map((v) => v.hidden)).toEqual([true, false]);
        expect(variants[1].querySelector('pre')?.textContent).toBe('curl https://mock');
    });

    it('keeps responses, lists them for the page nav, and opens a reveal link target', async () => {
        const el = await mount<PpOperationResponses>(
            `<pp-operation-responses id="section-responses" data-nav-label="Responses" data-pp-owner="page" data-pp-ssr><h2>Responses</h2>` +
            `<div class="response" id="response-200" data-nav-label="200 OK"><h3>200 OK</h3><ul><li><a class="header-anchor" href="#header-X-Rate" data-pp-reveal>X-Rate</a></li></ul></div>` +
            `<wa-details class="pp-details"><span slot="summary" class="pp-details-summary"><h3>Common Response Headers</h3></span><div id="header-X-Rate">X-Rate</div></wa-details>` +
            `<wa-details class="pp-details"><div slot="summary" class="pp-details-summary"><h3>Error Responses</h3></div><div class="response" id="response-404" data-nav-label="404 Not Found"></div></wa-details>` +
            `</pp-operation-responses>`,
            'pp-operation-responses');

        expect(el.querySelector('h2')?.textContent).toBe('Responses');
        expect(el.getResponseNavItems()).toEqual([
            {label: '200 OK', id: 'response-200'},
            {label: '404 Not Found', id: 'response-404'},
        ]);

        const target = document.getElementById('header-X-Rate')!;
        let scrolled = false;
        target.scrollIntoView = () => { scrolled = true; };
        const details = target.closest('wa-details') as HTMLElement & {open?: boolean};
        el.querySelector<HTMLAnchorElement>('a[data-pp-reveal]')!.click();
        await Promise.resolve();
        await Promise.resolve();

        expect(details.open).toBe(true);
        expect(scrolled).toBe(true);
    });

    it('reveals encoded fragments and literal percent signs once after reconnection', async () => {
        const el = await mount<HTMLElement>(
            `<pp-operation-responses data-pp-ssr>
              <a data-pp-reveal href="#rate%">Literal</a>
              <a data-pp-reveal href="#rate%25">Encoded</a>
              <div id="rate%"></div>
            </pp-operation-responses>`, 'pp-operation-responses');
        el.remove();
        document.body.append(el);
        const target = document.getElementById('rate%')!;
        let scrolls = 0;
        target.scrollIntoView = () => { scrolls++; };
        for (const link of el.querySelectorAll('a')) link.click();
        expect(scrolls).toBe(2);
    });

    it('expands the selected example from the shared toolbar without changing its JSON', async () => {
        const code = '{"text":"A long string with  two spaces"}';
        const el = await mount<HTMLElement>(
            `<pp-example-selector data-pp-ssr mode="inline" example-title="Orders">
              <div class="example-toolbar">
                <select class="pp-example-select"><option value="0">One</option><option value="1">Two</option></select>
                <button data-pp-example-action="expand"></button>
              </div>
              <div class="pp-example-entry" data-index="0"><pre><code>{}</code></pre></div>
              <div class="pp-example-entry" data-index="1" hidden><pre><code><span>${code}</span></code></pre></div>
              <div class="pp-example-desc" data-index="1" hidden>Second</div>
            </pp-example-selector>`, 'pp-example-selector');
        el.remove();
        document.body.append(el);
        const details: unknown[] = [];
        el.addEventListener('pp-show-example', event => { details.push((event as CustomEvent).detail); });
        change(el.querySelector('select')!, '1');
        expect(el.querySelector<HTMLElement>('.pp-example-desc')!.hidden).toBe(false);
        el.querySelector('button')!.click();
        expect(details).toEqual([{title: 'Orders', json: code, language: 'json'}]);
    });

    it('keeps the keyboard divider in sync with its limits through hide and restore', async () => {
        const el = await mount<HTMLElement>(
            `<pp-media-type-selector data-pp-ssr><div class="schema-split" data-pp-model-split>
              <div class="schema-split-divider" aria-valuenow="45" aria-valuemin="35" aria-valuemax="65"></div>
              <button data-pp-example-restore hidden></button></div></pp-media-type-selector>`, 'pp-media-type-selector');
        el.remove();
        document.body.append(el);
        const split = el.querySelector<HTMLElement>('.schema-split')!;
        const divider = el.querySelector<HTMLElement>('.schema-split-divider')!;
        const move = (key: string) => divider.dispatchEvent(new KeyboardEvent('keydown', {key}));
        move('Home');
        move('ArrowLeft');
        expect(divider.getAttribute('aria-valuenow')).toBe('35');
        move('End');
        move('ArrowLeft');
        expect(divider.getAttribute('aria-valuenow')).toBe('64');
        split.dispatchEvent(new CustomEvent('pp-hide-example'));
        expect(split.hasAttribute('data-example-hidden')).toBe(true);
        el.querySelector('button')!.click();
        expect(split.hasAttribute('data-example-hidden')).toBe(false);
        expect(split.style.getPropertyValue('--schema-split-position')).toBe('64%');
    });

    it('opens a drawer-mode parameter example from its template', async () => {
        const el = await mount<HTMLElement>(
            `<pp-operation-parameters id="pp-operation-parameters" data-pp-owner="page" data-pp-ssr><div class="parameter"><div class="param-extras">` +
            `<pp-example-selector data-pp-owner="pp-operation-parameters" data-pp-ssr><div class="selector"><button type="button" data-pp-example-show="0">Example</button></div>` +
            `<template class="pp-example-data" data-index="0" data-key="">{&#34;id&#34;:9007199254740993,&#34;price&#34;:1.10,&#34;big&#34;:1e400}</template></pp-example-selector></div></div></pp-operation-parameters>`,
            'pp-operation-parameters');
        let detail: {title: string; json: string; language: string} | null = null;
        document.addEventListener('pp-show-example', (event) => { detail = (event as CustomEvent).detail; }, {once: true});

        el.querySelector<HTMLButtonElement>('button[data-pp-example-show]')!.click();

        expect(el.querySelector('.parameter')).not.toBeNull();
        expect(detail).toEqual({title: '', json: '{\n  "id": 9007199254740993,\n  "price": 1.10,\n  "big": 1e400\n}', language: 'json'});
    });

    it('highlights server-written YAML in place', async () => {
        const el = await mount<HTMLElement>(
            `<pp-code-viewer language="yaml" data-pp-highlight data-pp-owner="page" data-pp-ssr><pre class="language-yaml"><code>name: burger</code></pre></pp-code-viewer>`,
            'pp-code-viewer');

        expect(el.hasAttribute('data-pp-highlight')).toBe(false);
        expect(el.querySelector('code .token')).not.toBeNull();
        expect(el.querySelector('code')?.textContent).toBe('name: burger');
    });

    it('draws cross-refs again from refs-json with a native toolbar', async () => {
        const ops = Array.from({length: 21}, (_, i) => ({method: i % 2 ? 'get' : 'post', path: '/things/{id}', slug: 'op-' + i}));
        const refs = JSON.stringify({usedByOperations: ops});
        const el = await mount<HTMLElement & {updateComplete: Promise<unknown>}>(
            `<pp-cross-refs refs-json='${refs}' data-pp-owner="page" data-pp-ssr><pp-ref-list type="operations" heading="Consumed By" data-pp-owner="pp-cross-refs" data-pp-ssr><h2>Consumed By</h2></pp-ref-list></pp-cross-refs>`,
            'pp-cross-refs');
        const list = el.querySelector('pp-ref-list') as HTMLElement & {updateComplete: Promise<unknown>};
        await list.updateComplete;

        expect(list.querySelector('h2')?.textContent).toBe('Consumed By');
        const filter = list.querySelector<HTMLSelectElement>('select.pp-ref-filter')!;
        expect(Array.from(filter.options).map((o) => o.value)).toEqual(['', 'GET', 'POST']);
        expect(list.querySelector('input.pp-ref-search[type="search"]')).not.toBeNull();

        change(filter, 'GET');
        await list.updateComplete;
        const paginated = list.querySelector('pp-paginated-list') as HTMLElement & {updateComplete: Promise<unknown>};
        await paginated.updateComplete;
        expect(list.querySelectorAll('.operation-ref-row')).toHaveLength(10);
    });

    it('keeps a server-written security scheme', async () => {
        const el = await mount<HTMLElement & {updateComplete: Promise<unknown>}>(
            `<pp-security-scheme id="pp-model-security-scheme" data-pp-owner="page" data-pp-ssr><div class="scheme-properties"><div class="property"><span class="prop-name">type</span></div></div></pp-security-scheme>`,
            'pp-security-scheme');
        el.setAttribute('scheme-json', '{"type":"http"}');
        await el.updateComplete;

        expect(el.querySelector('.scheme-properties .prop-name')?.textContent).toBe('type');
        expect(el.querySelectorAll('.property')).toHaveLength(1);
    });
});
