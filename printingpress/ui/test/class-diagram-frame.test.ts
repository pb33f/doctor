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

type ChoosingDiagram = Diagram & { classData: unknown };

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
    // The Mermaid source stays: it is the export format.
    expect(el.querySelector('pp-code-viewer')).not.toBeNull();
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
