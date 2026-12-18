import {describe, it, expect, beforeEach, afterEach, vi} from 'vitest';
import {readFileSync} from 'fs';
import {resolve} from 'path';

// static/pp-palette.js is a plain script with no build step. Each test runs it
// as the head would: with its own tag as document.currentScript.
const source = readFileSync(resolve(__dirname, '../../static/pp-palette.js'), 'utf8');

const PB33F = 'dark:dark light:light tektronix:dark';

let systemDark = false;
let systemListeners: Array<() => void> = [];
// The click listeners each run binds, removed after each test, as a page runs the script once.
let bound: Array<[string, EventListenerOrEventListenerObject]> = [];

function runPalette(palettes: string, options: {theme?: string; defaultPalette?: string} = {}) {
  const tag = document.createElement('script');
  tag.setAttribute('data-pp-theme', options.theme ?? 'test');
  tag.setAttribute('data-pp-palettes', palettes);
  if (options.defaultPalette) tag.setAttribute('data-pp-default', options.defaultPalette);
  Object.defineProperty(document, 'currentScript', {value: tag, configurable: true});
  const add = document.addEventListener.bind(document);
  const spy = vi.spyOn(document, 'addEventListener').mockImplementation((type: string, listener: EventListenerOrEventListenerObject, opts?: boolean | AddEventListenerOptions) => {
    bound.push([type, listener]);
    add(type, listener, opts);
  });
  try {
    new Function(source)();
  } finally {
    spy.mockRestore();
  }
}

function root() {
  return document.documentElement;
}

function pb33fSwitch() {
  document.body.innerHTML =
    '<button class="mode" data-pp-palette-toggle data-pp-tooltip data-pp-label-dark="Switch to Roger Mode (light)" data-pp-label-light="Switch to PB33F Mode (dark)" data-pp-icon-dark="sun" data-pp-icon-light="moon"><wa-icon name="sun"></wa-icon></button>' +
    '<button class="tek" data-pp-palette-toggle="tektronix" data-pp-tooltip data-pp-label-on="Disable Tektronix 4010 Mode" data-pp-label-off="Enable Tektronix 4010 Mode"><wa-icon name="display"></wa-icon></button>';
  return {
    mode: document.querySelector('.mode') as HTMLButtonElement,
    tek: document.querySelector('.tek') as HTMLButtonElement,
  };
}

describe('pp-palette.js', () => {
  beforeEach(() => {
    localStorage.clear();
    document.body.innerHTML = '';
    for (const name of ['data-pp-palette', 'data-pp-scheme', 'class', 'style']) root().removeAttribute(name);
    systemDark = false;
    systemListeners = [];
    vi.stubGlobal('matchMedia', (query: string) => ({
      get matches() {
        return query.includes('dark') && systemDark;
      },
      addEventListener: (_: string, listener: () => void) => systemListeners.push(listener),
    }));
  });

  afterEach(() => {
    for (const [type, listener] of bound) document.removeEventListener(type, listener);
    bound = [];
    vi.restoreAllMocks();
    vi.unstubAllGlobals();
  });

  it('follows the system when the theme names no default', () => {
    systemDark = true;
    runPalette('light:light dark:dark');
    expect(root().getAttribute('data-pp-palette')).toBe('dark');
    expect(root().getAttribute('data-pp-scheme')).toBe('dark');
    expect(root().classList.contains('wa-dark')).toBe(true);
    expect(root().style.colorScheme).toBe('dark');

    systemDark = false;
    for (const listener of systemListeners) listener();
    expect(root().getAttribute('data-pp-palette')).toBe('light');
    expect(root().classList.contains('wa-light')).toBe(true);
    expect(root().classList.contains('wa-dark')).toBe(false);
  });

  it('starts on the default palette whatever the system says', () => {
    runPalette(PB33F, {defaultPalette: 'dark'});
    expect(root().getAttribute('data-pp-palette')).toBe('dark');
  });

  it('keeps the reader\'s choice, per theme, and ignores one the theme lacks', () => {
    localStorage.setItem('pp-palette:pb33f', 'tektronix');
    runPalette(PB33F, {theme: 'pb33f', defaultPalette: 'dark'});
    expect(root().getAttribute('data-pp-palette')).toBe('tektronix');
    expect(root().getAttribute('data-pp-scheme')).toBe('dark');

    localStorage.setItem('pp-palette:simple', 'tektronix');
    runPalette('light:light dark:dark', {theme: 'simple'});
    expect(root().getAttribute('data-pp-palette')).toBe('light');
  });

  it('swaps light and dark, and turns a further palette on and back off', () => {
    const {mode, tek} = pb33fSwitch();
    runPalette(PB33F, {theme: 'pb33f', defaultPalette: 'dark'});
    expect(mode.getAttribute('aria-label')).toBe('Switch to Roger Mode (light)');
    expect(tek.getAttribute('aria-label')).toBe('Enable Tektronix 4010 Mode');
    expect(tek.getAttribute('aria-pressed')).toBe('false');

    mode.click();
    expect(root().getAttribute('data-pp-palette')).toBe('light');
    expect(localStorage.getItem('pp-palette:pb33f')).toBe('light');
    expect(mode.querySelector('wa-icon')?.getAttribute('name')).toBe('moon');
    expect(mode.getAttribute('aria-label')).toBe('Switch to PB33F Mode (dark)');

    tek.click();
    expect(root().getAttribute('data-pp-palette')).toBe('tektronix');
    expect(tek.getAttribute('aria-pressed')).toBe('true');
    expect(tek.getAttribute('aria-label')).toBe('Disable Tektronix 4010 Mode');

    tek.click();
    expect(root().getAttribute('data-pp-palette')).toBe('light');

    tek.click();
    mode.click();
    expect(root().getAttribute('data-pp-palette')).toBe('light');
  });

  it('labels a button with a tooltip, or with a title', () => {
    document.body.innerHTML = '<span><button class="tip" data-pp-palette-toggle data-pp-tooltip data-pp-label-light="To dark"></button></span><button class="plain" data-pp-palette-toggle data-pp-label-light="To dark"></button>';
    runPalette('light:light dark:dark');
    const tip = document.querySelector('.tip') as HTMLElement;
    expect(tip.hasAttribute('title')).toBe(false);
    expect(document.querySelector(`wa-tooltip[for="${tip.id}"]`)?.textContent).toBe('To dark');
    expect(document.querySelector('.plain')?.getAttribute('title')).toBe('To dark');
  });

  it('sets a named palette, and follows the system again', () => {
    document.body.innerHTML = '<button class="paper" data-pp-palette-set="paper"></button><button class="system" data-pp-palette-set="system"></button><button class="nope" data-pp-palette-set="nope"></button>';
    systemDark = true;
    runPalette('paper:light dark:dark', {theme: 'pf'});
    const paper = document.querySelector('.paper') as HTMLElement;
    const system = document.querySelector('.system') as HTMLElement;
    expect(root().getAttribute('data-pp-palette')).toBe('dark');
    expect(system.getAttribute('aria-pressed')).toBe('true');

    paper.click();
    expect(root().getAttribute('data-pp-palette')).toBe('paper');
    expect(paper.getAttribute('aria-pressed')).toBe('true');
    expect(system.getAttribute('aria-pressed')).toBe('false');

    (document.querySelector('.nope') as HTMLElement).click();
    expect(root().getAttribute('data-pp-palette')).toBe('paper');

    system.click();
    expect(localStorage.getItem('pp-palette:pf')).toBeNull();
    expect(root().getAttribute('data-pp-palette')).toBe('dark');
  });

  it('lets a host page set the palette, and tells the page', () => {
    runPalette(PB33F, {theme: 'pb33f', defaultPalette: 'dark'});
    const seen: string[] = [];
    window.addEventListener('pp-palette-change', (event) => seen.push((event as CustomEvent).detail.palette));
    const api = (window as unknown as {ppPalette: {set(name: string): boolean; current(): string}}).ppPalette;
    expect(api.set('nope')).toBe(false);
    expect(api.set('light')).toBe(true);
    expect(api.current()).toBe('light');
    expect(seen).toContain('light');
  });

  it('still switches when storage is blocked', () => {
    const {mode} = pb33fSwitch();
    vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => {
      throw new Error('blocked');
    });
    runPalette(PB33F, {defaultPalette: 'dark'});
    mode.click();
    expect(root().getAttribute('data-pp-palette')).toBe('light');
    vi.restoreAllMocks();
  });

  it('does nothing without palettes', () => {
    runPalette('');
    expect(root().hasAttribute('data-pp-palette')).toBe(false);
  });
});
