import { describe, it, expect, beforeEach } from 'vitest';
import '../src/components/class-diagram/class-diagram.js';

// jsdom has no ResizeObserver; the component watches its width with one.
globalThis.ResizeObserver ??= class {
  observe() {}
  unobserve() {}
  disconnect() {}
} as unknown as typeof ResizeObserver;

type Diagram = HTMLElement & { diagram: string; updateComplete: Promise<unknown> };

// The server writes the class diagram's frame at its drawn size. The page
// later adds the diagram source as a script inside the element. The frame
// must stay until the source is there, and the script must survive the swap.
describe('pp-class-diagram server frame', () => {
  beforeEach(() => {
    document.body.innerHTML = '';
  });

  it('keeps the frame until the diagram arrives, then keeps the data script', async () => {
    document.body.innerHTML = '<pp-class-diagram id="pp-model-diagram" name="Pet" data-pp-owner="page" data-pp-ssr>' +
      '<div class="diagram-wrapper"><h2 class="pp-caps">Class diagram</h2><div class="toolbar"></div><div class="diagram-area"></div><div class="pp-diagram-source-pending"></div></div>' +
      '</pp-class-diagram>';
    const el = document.querySelector('pp-class-diagram') as Diagram;
    await el.updateComplete;
    expect(el.querySelector('.pp-diagram-source-pending'), 'no data yet: the frame stays').not.toBeNull();

    const script = document.createElement('script');
    script.type = 'text/plain';
    script.className = 'pp-mermaid-data';
    script.textContent = 'classDiagram\n  class Pet';
    el.appendChild(script);
    el.diagram = script.textContent;
    await el.updateComplete;

    expect(el.querySelector('.pp-diagram-source-pending'), 'the frame is gone').toBeNull();
    expect(el.querySelector(':scope > script.pp-mermaid-data'), 'the data script stays').not.toBeNull();
    expect(el.hasAttribute('data-pp-ssr')).toBe(false);
    expect(el.querySelector('h2')?.textContent).toBe('Class diagram');
  });
});
