import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest';
import {render} from 'lit';
import {renderMarkdown} from '../src/utils/markdown.js';
import '../src/components/mermaid/mermaid.js';
import type {PpMermaid} from '../src/components/mermaid/mermaid.js';

class ResizeObserverStub {
    observe() {}
    unobserve() {}
    disconnect() {}
}

describe('pp-mermaid', () => {
    beforeEach(() => {
        document.body.innerHTML = '';
        localStorage.clear();
        (globalThis as unknown as {ResizeObserver: typeof ResizeObserver}).ResizeObserver =
            ResizeObserverStub as unknown as typeof ResizeObserver;
    });

    afterEach(() => {
        vi.useRealTimers();
        vi.restoreAllMocks();
        vi.unstubAllGlobals();
    });

    it('switches layout after resize delivery and cancels the frame on disconnect', async () => {
        vi.useFakeTimers();
        let resize: (width: number) => void;
        vi.stubGlobal('ResizeObserver', class extends ResizeObserverStub {
            constructor(callback: (sizes: {contentRect: {width: number}}[]) => void) {
                super();
                callback([]);
                resize = width => callback([{contentRect: {width}}]);
            }
        });
        const el = document.createElement('pp-mermaid') as PpMermaid;
        document.body.appendChild(el);
        vi.advanceTimersByTime(0);
        await el.updateComplete;

        resize!(940);
        expect(el.wide).toBe(false);
        vi.advanceTimersToNextFrame();
        expect(el.wide).toBe(true);
        resize!(500);
        el.remove();
        vi.advanceTimersToNextFrame();
        expect(el.wide).toBe(true);
    });

    it.each([false, true])('opens only the requested source with wide layout %s', async wide => {
        vi.useFakeTimers();
        localStorage.setItem('pp-inline-mermaid-source-collapsed', 'false');
        const source = 'graph TD\nA-->B';
        const fence = ['```mermaid', source, '```'].join('\n');
        const container = document.body.appendChild(document.createElement('div'));
        render(renderMarkdown(fence + '\n\n' + fence), container);
        const [first, second] = container.querySelectorAll<PpMermaid>('pp-mermaid');
        vi.runOnlyPendingTimers();
        first.wide = second.wide = wide;
        await Promise.all([first.updateComplete, second.updateComplete]);

        for (const diagram of [first, second]) {
            const fallback = diagram.querySelector('details')!;
            expect(fallback.open).toBe(false);
            expect(fallback.querySelector('code')?.textContent).toBe(source);
            expect(diagram.querySelector('pp-code-viewer')).toBeNull();
        }
        const root = first;
        const renderer = first.renderer;
        const sourceButton = root.querySelector<HTMLButtonElement>('button.source-toggle[type="button"]')!;
        expect(sourceButton.getAttribute('aria-label')).toBe('Show Source');
        expect(sourceButton.getAttribute('aria-expanded')).toBe('false');
        sourceButton.click();
        await first.updateComplete;
        expect(sourceButton.getAttribute('aria-label')).toBe('Hide Source');
        expect(sourceButton.getAttribute('aria-expanded')).toBe('true');
        expect(root.querySelector('pp-code-viewer')).toHaveProperty('code', source);
        expect(first.renderer).toBe(renderer);
        expect(second.querySelector('pp-code-viewer')).toBeNull();
        root.querySelector<HTMLElement>('[aria-label="Hide Source"]')!.click();
        await first.updateComplete;
        expect(root.querySelector('pp-code-viewer')).toBeNull();

        root.querySelector<HTMLElement>('[aria-label="Show Source"]')!.click();
        await first.updateComplete;
        first.diagram = 'graph LR\nC-->D';
        await first.updateComplete;
        expect(root.querySelector('pp-code-viewer')).toBeNull();
    });

    it('stops waiting for hidden diagrams when detached with a render frame queued', async () => {
        vi.useFakeTimers();
        const el = document.createElement('pp-mermaid') as PpMermaid;
        el.innerHTML = '<script class="pp-mermaid-data" type="text/plain">graph TD\nA-->B</script>';
        document.body.append(el);
        vi.advanceTimersByTime(0);
        await el.updateComplete;
        // jsdom has no layout. A hidden diagram stays pending until it has width.
        const measure = vi.spyOn(el, 'getBoundingClientRect');
        vi.advanceTimersByTime(10000);
        expect(measure.mock.calls.length).toBeGreaterThan(120);
        expect(el.hasAttribute('data-render-failed')).toBe(false);
        expect(el.renderer.diagram).toBe('');

        const frames = vi.spyOn(window, 'requestAnimationFrame');
        const cancel = vi.spyOn(window, 'cancelAnimationFrame');
        vi.advanceTimersToNextTimer();
        expect(frames).toHaveBeenCalledTimes(1);
        el.remove();
        expect(cancel).toHaveBeenCalledWith(frames.mock.results[0].value);
        vi.advanceTimersByTime(2000);
        expect(frames).toHaveBeenCalledTimes(1);
    });

    it('shows the error and reveals the original source on request', async () => {
        vi.useFakeTimers();
        const el = document.createElement('pp-mermaid') as PpMermaid;
        const script = document.createElement('script');
        script.type = 'application/json';
        script.className = 'pp-mermaid-data';
        script.textContent = JSON.stringify('graph TD\nA-->');
        el.diagram = 'graph TD\nA-->';
        el.appendChild(script);
        document.body.appendChild(el);
        vi.runOnlyPendingTimers();
        await el.updateComplete;

        (el as any).setRenderFailed(true);
        await el.updateComplete;

        const root = el;
        expect(root.querySelector('[role="status"]')?.textContent).toContain('Could not render');
        expect(root.querySelector('pp-code-viewer')).toBeNull();
        root.querySelector<HTMLElement>('[aria-label="Show Source"]')!.click();
        await el.updateComplete;
        expect(root.querySelector('pp-code-viewer')).toHaveProperty('code', el.diagram);
    });

    it('clears renderer polling and stale failures when diagrams are hidden', async () => {
        vi.useFakeTimers();

        const el = document.createElement('pp-mermaid') as PpMermaid;
        el.diagram = 'graph TD\nA-->B';
        const script = document.createElement('script');
        script.type = 'application/json';
        script.className = 'pp-mermaid-data';
        script.textContent = JSON.stringify(el.diagram);
        el.appendChild(script);
        (el as any).canRenderDiagram = () => false;
        document.body.appendChild(el);
        vi.runOnlyPendingTimers();
        await el.updateComplete;

        const renderer = (el as any).renderer;
        expect(renderer).toBeTruthy();
        (el as any).rendererDiagram = el.diagram;
        (el as any).watchRenderer(renderer);
        (el as any).toggleDiagram();
        await el.updateComplete;

        vi.advanceTimersByTime(40 * 200);
        expect(el.hasAttribute('data-render-failed')).toBe(false);
        expect((el as any).rendererDiagram).toBe('');

        (el as any).setRenderFailed(true);
        (el as any).toggleDiagram();
        await el.updateComplete;

        expect(el.hasAttribute('data-render-failed')).toBe(false);
    });

    it('decodes json script data without changing literal closing tags', async () => {
        vi.useFakeTimers();
        const el = document.createElement('pp-mermaid') as PpMermaid;
        const script = document.createElement('script');
        script.type = 'application/json';
        script.className = 'pp-mermaid-data';
        script.textContent = '"graph TD\\nA[\\"\\u003cb\\u003eLabel\\u003c/b\\u003e\\"]"';
        el.appendChild(script);
        document.body.appendChild(el);

        vi.runOnlyPendingTimers();
        await el.updateComplete;

        expect(el.diagram).toBe('graph TD\nA["<b>Label</b>"]');
    });
});
