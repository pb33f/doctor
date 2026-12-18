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

type ChoosingDiagram = Diagram & { classData: unknown; wide: boolean };

// The theme chooses the renderer with --pp-class-diagram. Cards need the
// diagram as data; a page without it keeps Mermaid.
describe('pp-class-diagram renderer choice', () => {
  const data = {classes: [{id: 'Pet', name: 'Pet'}, {id: 'Owner', name: 'Owner'}], relations: [{source: 'Pet', target: 'Owner', kind: 'composition'}]};

  async function draw(token: string | null, withData: boolean): Promise<ChoosingDiagram> {
    document.body.innerHTML = '';
    const el = document.createElement('pp-class-diagram') as ChoosingDiagram;
    if (token) el.style.setProperty('--pp-class-diagram', token);
    document.body.appendChild(el);
    if (withData) el.classData = data;
    el.diagram = 'classDiagram\n  class Pet\n  class Owner\n  Pet *-- Owner';
    await el.updateComplete;
    return el;
  }

  beforeEach(() => {
    document.body.innerHTML = '';
    localStorage.clear();
  });

  it.each([null, 'cards'])('opens only the requested source and keeps the %s renderer mounted', async token => {
    localStorage.setItem('pp-mermaid-source-collapsed', 'false');
    const el = await draw(token, true);
    el.wide = true;
    await el.updateComplete;
    const view = el.querySelector('pp-mermaid-renderer, pp-class-graph');
    const pane = el.querySelector('wa-split-panel');
    expect(view).not.toBeNull();
    expect(pane).toHaveProperty('position', 100);
    expect(el.querySelector('pp-code-viewer')).toBeNull();

    el.querySelector<HTMLButtonElement>('button[aria-label="Show Mermaid source"]')!.click();
    await el.updateComplete;
    expect(pane).toHaveProperty('position', 60);
    expect(el.querySelector('pp-code-viewer')).toHaveProperty('code', el.diagram);
    expect(el.querySelector('pp-mermaid-renderer, pp-class-graph')).toBe(view);

    el.querySelector<HTMLElement>('.collapse-btn')!.click();
    await el.updateComplete;
    expect(pane).toHaveProperty('position', 100);
    expect(el.querySelector('pp-code-viewer')).toBeNull();
    expect(el.querySelector('pp-mermaid-renderer, pp-class-graph')).toBe(view);
    expect(localStorage.getItem('pp-mermaid-source-collapsed')).toBe('false');

    el.querySelector<HTMLButtonElement>('.collapse-tab')!.click();
    await el.updateComplete;
    el.diagram = 'classDiagram\n  class Invoice';
    await el.updateComplete;
    expect(el.querySelector('pp-code-viewer')).toBeNull();
  });

  it('starts with source closed on a fresh visit and when another diagram is open', async () => {
    const first = await draw(null, true);
    first.wide = true;
    await first.updateComplete;
    expect(first.querySelector('pp-code-viewer')).toBeNull();
    first.querySelector<HTMLButtonElement>('.collapse-tab')!.click();
    await first.updateComplete;

    const second = document.body.appendChild(document.createElement('pp-class-diagram')) as ChoosingDiagram;
    second.wide = true;
    second.diagram = 'classDiagram\n  class Invoice';
    await second.updateComplete;
    expect(first.querySelector('pp-code-viewer')).not.toBeNull();
    expect(second.querySelector('pp-code-viewer')).toBeNull();
    expect(localStorage.getItem('pp-mermaid-source-collapsed')).toBeNull();
  });

  it('draws Mermaid by default', async () => {
    const el = await draw(null, true);
    expect(el.querySelector('pp-mermaid-renderer')).not.toBeNull();
    expect(el.querySelector('pp-class-graph')).toBeNull();
  });

  it('draws cards when the theme says cards', async () => {
    const el = await draw('cards', true);
    const graph = el.querySelector('pp-class-graph') as HTMLElement & { data: unknown } | null;
    expect(graph).not.toBeNull();
    expect(graph!.data).toBe(data);
    expect(el.querySelector('pp-mermaid-renderer')).toBeNull();
  });

  it('mounts the narrow source only while its disclosure is open', async () => {
    const el = await draw('cards', true);
    const details = el.querySelector('wa-details')!;
    expect(details.hasAttribute('open')).toBe(false);
    expect(el.querySelector('pp-code-viewer')).toBeNull();
    details.dispatchEvent(new Event('wa-show'));
    await el.updateComplete;
    expect(el.querySelector('pp-code-viewer')).toHaveProperty('code', el.diagram);
    details.dispatchEvent(new Event('wa-hide'));
    await el.updateComplete;
    expect(el.querySelector('pp-code-viewer')).toBeNull();
    details.dispatchEvent(new Event('wa-show'));
    await el.updateComplete;
    el.diagram = 'classDiagram\n  class Invoice';
    await el.updateComplete;
    expect(details.hasAttribute('open')).toBe(false);
    expect(el.querySelector('pp-code-viewer')).toBeNull();
  });

  it('zooms the cards in once they say they have drawn', async () => {
    const el = await draw('cards', true);
    const graph = el.querySelector('pp-class-graph') as HTMLElement & { zoomIn(): void };
    let zooms = 0;
    graph.zoomIn = () => { zooms++; };
    expect(zooms, 'nothing to zoom before the layout').toBe(0);
    graph.dispatchEvent(new CustomEvent('pp-class-graph-drawn'));
    expect(zooms).toBe(2);
    graph.dispatchEvent(new CustomEvent('pp-class-graph-drawn'));
    expect(zooms, 'only the first layout').toBe(2);
  });

  it('keeps Mermaid when the theme says cards but the page has no data for them', async () => {
    const el = await draw('cards', false);
    expect(el.querySelector('pp-mermaid-renderer')).not.toBeNull();
  });

  it('reads the data script beside the Mermaid text', async () => {
    document.body.innerHTML = '<pp-class-diagram style="--pp-class-diagram: cards">' +
      '<script type="text/plain" class="pp-mermaid-data">classDiagram\n  class Pet</script>' +
      `<script type="application/json" class="pp-class-data">${JSON.stringify(data)}</script>` +
      '</pp-class-diagram>';
    const el = document.querySelector('pp-class-diagram') as ChoosingDiagram & { hydrateEmbeddedData(): void };
    el.hydrateEmbeddedData();
    await el.updateComplete;
    expect(el.classData).toEqual(data);
    expect(el.querySelector('pp-class-graph')).not.toBeNull();
  });
});
