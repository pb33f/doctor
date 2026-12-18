import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest';
import {PpRefPopover} from '../src/components/shared/ref-popover.js';
import {
  resetRegistry,
  seedCachedSchemaModels,
  setSchemaRegistryEntries,
  type RegistryEntry,
} from '../src/utils/schema-registry.js';

describe('pp-ref-popover', () => {
  beforeEach(() => {
    document.body.innerHTML = '';
    resetRegistry();
    vi.useFakeTimers();
  });

  afterEach(() => {
    document.body.replaceChildren();
    vi.useRealTimers();
    resetRegistry();
  });

  it('preserves the exact inline type when the reference becomes interactive', async () => {
    const type = document.createElement('span');
    const ref = new PpRefPopover();
    const link = document.createElement('a');
    link.textContent = 'Parcel';
    ref.append(link);
    type.append('Array<', ref, '>');
    document.body.append(type);
    await ref.updateComplete;
    expect(type.textContent).toBe('Array<Parcel>');
  });

  it('shows a popover when hovering a slotted schema reference link', async () => {
    const registry: Record<string, RegistryEntry> = {
      'schemas/Note': {
        name: 'Note',
        componentType: 'schemas',
        typeSlug: 'schemas',
        slug: 'note',
        href: 'models/schemas/note.html',
        pageDataBase: 'static/page-data/models/schemas/note',
        hasExample: true,
      },
    };
    setSchemaRegistryEntries(registry);
    seedCachedSchemaModels({
      'schemas/Note': {
        name: 'Note',
        componentType: 'schemas',
        typeSlug: 'schemas',
        slug: 'note',
        schemaJson: JSON.stringify({
          type: 'object',
          properties: {
            id: {type: 'string'},
          },
        }),
        mockJson: JSON.stringify({id: '123'}),
      },
    });

    const el = document.createElement('pp-ref-popover') as HTMLElement & {
      updateComplete?: Promise<unknown>;
    };
    el.setAttribute('schema-ref', '#/components/schemas/Note');

    const anchor = document.createElement('a');
    anchor.href = 'models/schemas/note.html';
    anchor.textContent = '-> Note';
    el.appendChild(anchor);

    document.body.appendChild(el);
    await el.updateComplete;
    await Promise.resolve();

    anchor.dispatchEvent(new MouseEvent('mouseenter', {bubbles: true, composed: true}));
    await vi.advanceTimersByTimeAsync(300);
    await el.updateComplete;

    expect(el.querySelector('wa-popup')).toBeTruthy();
    expect(el.querySelector('.pp-ref-popover-content')).toBeTruthy();
    expect(el.querySelector('pp-icon-title')?.getAttribute('heading')).toBe('Note');
    const schemaProps = el.querySelector('pp-schema-properties');
    expect(schemaProps?.hasAttribute('compact')).toBe(true);
    expect(schemaProps?.hasAttribute('condensed')).toBe(true);
    expect(schemaProps?.hasAttribute('constrained')).toBe(true);
    expect(schemaProps?.hasAttribute('popover')).toBe(false);
    expect(schemaProps?.hasAttribute('popover-context')).toBe(true);
  });

  it('stays open while moving into the popup and scrolling its contents', async () => {
    const registry: Record<string, RegistryEntry> = {
      'schemas/Note': {
        name: 'Note',
        componentType: 'schemas',
        typeSlug: 'schemas',
        slug: 'note',
        href: 'models/schemas/note.html',
        pageDataBase: 'static/page-data/models/schemas/note',
        hasExample: true,
      },
    };
    setSchemaRegistryEntries(registry);
    seedCachedSchemaModels({
      'schemas/Note': {
        name: 'Note',
        componentType: 'schemas',
        typeSlug: 'schemas',
        slug: 'note',
        schemaJson: JSON.stringify({
          type: 'object',
          properties: {
            id: {type: 'string'},
            description: {type: 'string'},
          },
        }),
        mockJson: JSON.stringify({id: '123', description: 'hello'}),
      },
    });

    const el = document.createElement('pp-ref-popover') as HTMLElement & {
      updateComplete?: Promise<unknown>;
    };
    el.setAttribute('schema-ref', '#/components/schemas/Note');

    const anchor = document.createElement('a');
    anchor.href = 'models/schemas/note.html';
    anchor.textContent = '-> Note';
    el.appendChild(anchor);

    document.body.appendChild(el);
    await el.updateComplete;
    await Promise.resolve();

    anchor.dispatchEvent(new MouseEvent('mouseenter', {bubbles: true, composed: true}));
    await vi.advanceTimersByTimeAsync(300);
    await el.updateComplete;

    const popupContent = el.querySelector('.pp-ref-popover-content') as HTMLElement | null;
    expect(popupContent).toBeTruthy();

    anchor.dispatchEvent(new MouseEvent('mouseleave', {bubbles: true, composed: true}));
    popupContent?.dispatchEvent(new MouseEvent('mouseenter', {bubbles: true, composed: true}));
    popupContent?.dispatchEvent(new WheelEvent('wheel', {bubbles: true, composed: true, deltaY: 120}));

    await vi.advanceTimersByTimeAsync(450);
    await el.updateComplete;

    expect(el.querySelector('wa-popup')).toBeTruthy();
    expect(el.querySelector('.pp-ref-popover-content')).toBeTruthy();
  });

  it('opens at the theme width and keeps it while wide content renders', async () => {
    const registry: Record<string, RegistryEntry> = {
      'schemas/Note': {
        name: 'Note',
        componentType: 'schemas',
        typeSlug: 'schemas',
        slug: 'note',
        href: 'models/schemas/note.html',
        pageDataBase: 'static/page-data/models/schemas/note',
      },
    };
    setSchemaRegistryEntries(registry);
    seedCachedSchemaModels({
      'schemas/Note': {
        name: 'Note',
        componentType: 'schemas',
        typeSlug: 'schemas',
        slug: 'note',
        schemaJson: JSON.stringify({
          type: 'object',
          properties: {
            id: {type: 'string'},
          },
        }),
      },
    });

    const el = document.createElement('pp-ref-popover') as HTMLElement & {
      updateComplete?: Promise<unknown>;
    };
    el.setAttribute('schema-ref', '#/components/schemas/Note');
    const anchor = document.createElement('a');
    anchor.href = 'models/schemas/note.html';
    anchor.textContent = '-> Note';
    el.appendChild(anchor);
    document.body.appendChild(el);
    await el.updateComplete;
    await Promise.resolve();

    anchor.dispatchEvent(new MouseEvent('mouseenter', {bubbles: true, composed: true}));
    await vi.advanceTimersByTimeAsync(300);
    await el.updateComplete;

    const popupContent = el.querySelector('.pp-ref-popover-content') as HTMLElement | null;
    expect(popupContent).toBeTruthy();

    // Wide content must not resize the shell: no width is written on it,
    // so the theme's --ref-popover-width holds from the first frame.
    Object.defineProperty(popupContent, 'scrollWidth', {value: 940, configurable: true});
    await vi.advanceTimersByTimeAsync(100);
    await el.updateComplete;
    expect(popupContent?.getAttribute('style') ?? '').not.toContain('--ref-popover-width');
    expect(el.querySelector('.pp-ref-popover-content')).toBe(popupContent);
  });
});
