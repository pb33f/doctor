// Copyright 2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io
// SPDX-License-Identifier: Apache-2.0

import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest';
import '../src/components/class-diagram/class-diagram.js';
import '../src/components/explorer/focused-explorer.js';
import '../src/components/mermaid/mermaid.js';
import '../src/components/shared/media-type-selector.js';
import '../src/components/shared/page-nav.js';

describe('component lifecycle', () => {
  const observe = vi.fn();

  beforeEach(() => {
    vi.useFakeTimers();
    observe.mockClear();
    vi.stubGlobal('ResizeObserver', class {
      observe = observe;
      unobserve() {}
      disconnect() {}
    });
  });

  afterEach(() => {
    document.body.replaceChildren();
    vi.useRealTimers();
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
  });

  it.each(['pp-class-diagram', 'pp-focused-explorer', 'pp-media-type-selector'])(
    'does not install deferred observers on a detached %s', tag => {
      const el = document.createElement(tag);
      const mutations = vi.spyOn(MutationObserver.prototype, 'observe');
      document.body.append(el);
      el.remove();
      observe.mockClear();
      mutations.mockClear();
      vi.advanceTimersByTime(0);
      expect(observe).not.toHaveBeenCalledWith(el);
      expect(mutations.mock.calls.some(([target]) => target === el)).toBe(false);
    });

  it.each(['pp-class-diagram', 'pp-media-type-selector'])(
    'defers %s layout changes and cancels pending changes on disconnect', tag => {
      let resize: (width: number) => void;
      const el = document.createElement(tag) as HTMLElement & {wide: boolean};
      vi.stubGlobal('ResizeObserver', class {
        constructor(private deliver: (sizes: {contentRect: {width: number}}[]) => void) {}
        observe(target: Element) {
          if (target === el) resize = width => this.deliver([{contentRect: {width}}]);
        }
        disconnect() {}
      });
      document.body.append(el);
      vi.advanceTimersByTime(0);
      resize!(1024);
      expect(el.wide).toBe(false);
      vi.advanceTimersToNextFrame();
      expect(el.wide).toBe(true);
      resize!(800);
      el.remove();
      vi.advanceTimersToNextFrame();
      expect(el.wide).toBe(true);
    });

  it('observes existing media panes again after a same-width move', async () => {
    const el = document.createElement('pp-media-type-selector') as HTMLElement & {updateComplete: Promise<unknown>};
    Object.defineProperty(el, 'offsetWidth', {value: 1000});
    el.setAttribute('content-json', JSON.stringify([{
      mediaType: 'application/json', schemaJson: '{"type":"object","properties":{"id":{"type":"integer"}}}', mockJson: '{"id":1}',
    }]));
    document.body.append(el);
    vi.advanceTimersByTime(0);
    await el.updateComplete;
    const pane = el.querySelector('.schema-example-pane');
    expect(pane).not.toBeNull();
    expect(observe).toHaveBeenCalledWith(pane);

    el.remove();
    observe.mockClear();
    document.body.append(el);
    vi.advanceTimersByTime(0);
    expect(observe).toHaveBeenCalledWith(pane);
  });

  it('keeps diagrams and navigation usable without access to browser storage', async () => {
    vi.stubGlobal('localStorage', undefined);
    for (const tag of ['pp-mermaid', 'pp-class-diagram', 'pp-focused-explorer', 'pp-page-nav']) {
      const el = document.createElement(tag) as HTMLElement & {updateComplete: Promise<unknown>};
      expect(el).toBeInstanceOf(customElements.get(tag)!);
      document.body.append(el);
      await el.updateComplete;
      if (tag === 'pp-page-nav') {
        el.querySelector<HTMLElement>('.collapse-tab')!.click();
        await el.updateComplete;
        expect(el.hasAttribute('nav-hidden')).toBe(true);
      }
      el.remove();
    }
  });
});
