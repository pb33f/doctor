import { describe, it, expect, beforeEach } from 'vitest';
import '../src/components/layout/layout.js';

// The layout markup as the theme's engine-layout.html writes it.
function layoutMarkup(embedded = false): string {
  const header = embedded ? '' : `<header class="pp-doc-header"><button type="button" class="pp-nav-toggle" data-pp-nav-toggle aria-label="Show navigation" aria-expanded="false"><svg viewBox="0 0 16 16" aria-hidden="true"><path d="M2 4h12"/></svg></button><div class="logo"><span class="caret">$</span> <span class="name"><a class="doc-logo-link" href="index.html">API Catalog</a></span></div><div class="header-space"><div class="header-tools"><div class="theme-controls"><button type="button" class="theme-icon-button theme-mode-toggle" data-pp-palette-toggle data-pp-tooltip aria-label="Switch palette"><wa-icon name="sun" aria-hidden="true"></wa-icon></button></div></div></div></header>`;
  return `<pp-layout${embedded ? ' embedded' : ''}>${header}<div class="pp-split"><div class="nav-panel"><nav class="test-nav"><a class="active" href="page.html">NAV</a><a class="same-page" href="#section">SECTION</a></nav></div><div class="pp-split-divider" role="separator" aria-orientation="vertical" aria-label="Resize the navigation" aria-valuemin="0" aria-valuemax="100" tabindex="0"><wa-icon name="grip-vertical" class="divider-vert" aria-hidden="true"></wa-icon></div><div class="content-panel"><main>CONTENT</main></div></div></pp-layout>`;
}

function mountLayout(embedded = false): HTMLElement {
  document.body.innerHTML = layoutMarkup(embedded);
  return document.querySelector('pp-layout') as HTMLElement;
}

function splitPosition(): string {
  return document.documentElement.style.getPropertyValue('--pp-split-position');
}

function divider(el: HTMLElement): HTMLElement {
  return el.querySelector('.pp-split-divider') as HTMLElement;
}

describe('pp-layout', () => {
  beforeEach(() => {
    document.body.innerHTML = '';
    document.documentElement.style.removeProperty('--pp-split-position');
    localStorage.clear();
    sessionStorage.clear();
  });

  it('keeps the header, navigation and content the page wrote', () => {
    const before = layoutMarkup();
    const el = mountLayout();

    expect(el.querySelector('.doc-logo-link')?.textContent).toBe('API Catalog');
    expect(el.querySelector('.nav-panel > .test-nav')?.textContent).toBe('NAVSECTION');
    expect(el.querySelector('.content-panel > main')?.textContent).toBe('CONTENT');
    expect(el.querySelector('pp-slot')).toBeNull();
    // Only the attributes the behaviour adds differ from what the page wrote.
    expect(document.body.querySelectorAll('pp-layout *').length).toBe(
      new DOMParser().parseFromString(before, 'text/html').querySelectorAll('pp-layout *').length,
    );
  });

  it('applies the stored split position, and falls back to 20% for a bad one', () => {
    sessionStorage.setItem('pp-split-position', '33');
    let el = mountLayout();
    expect(splitPosition()).toBe('33%');
    expect(divider(el).getAttribute('aria-valuenow')).toBe('33');

    sessionStorage.setItem('pp-split-position', '0');
    el = mountLayout();
    expect(splitPosition()).toBe('20%');
    expect(divider(el).getAttribute('data-pp-resize-ready')).toBe('true');
  });

  it('resizes the navigation column when the divider is dragged', () => {
    const el = mountLayout();
    const split = el.querySelector('.pp-split') as HTMLElement;
    split.getBoundingClientRect = () => ({left: 0, width: 1000} as DOMRect);

    divider(el).dispatchEvent(new MouseEvent('mousedown', {button: 0, clientX: 300, bubbles: true}));
    expect(splitPosition()).toBe('30%');
    document.dispatchEvent(new MouseEvent('mousemove', {clientX: 250}));
    expect(splitPosition()).toBe('25%');
    document.dispatchEvent(new MouseEvent('mouseup'));
    document.dispatchEvent(new MouseEvent('mousemove', {clientX: 500}));

    expect(splitPosition()).toBe('25%');
    expect(sessionStorage.getItem('pp-split-position')).toBe('25');
  });

  it('moves the divider with the keyboard', () => {
    const el = mountLayout();
    const press = (key: string, shiftKey = false) =>
      divider(el).dispatchEvent(new KeyboardEvent('keydown', {key, shiftKey, bubbles: true}));

    press('ArrowRight');
    expect(splitPosition()).toBe('21%');
    press('ArrowLeft', true);
    expect(splitPosition()).toBe('11%');
    press('Home');
    expect(splitPosition()).toBe('1%');
    press('End');
    expect(splitPosition()).toBe('100%');
    expect(sessionStorage.getItem('pp-split-position')).toBe('100');
  });

  it('works embedded, with no header', () => {
    const el = mountLayout(true);
    expect(el.hasAttribute('embedded')).toBe(true);
    expect(el.querySelector('.pp-doc-header')).toBeNull();
    expect(divider(el).getAttribute('data-pp-resize-ready')).toBe('true');
  });

  it('opens and closes the navigation drawer from the header button', () => {
    const el = mountLayout();
    const toggle = el.querySelector('[data-pp-nav-toggle]') as HTMLButtonElement;

    toggle.click();
    expect(el.hasAttribute('nav-open')).toBe(true);
    expect(toggle.getAttribute('aria-expanded')).toBe('true');
    expect(toggle.getAttribute('aria-label')).toBe('Hide navigation');

    toggle.click();
    expect(el.hasAttribute('nav-open')).toBe(false);
    expect(toggle.getAttribute('aria-expanded')).toBe('false');
  });

  it('leaves Escape to the filter or an outside dialog before closing the drawer', () => {
    const el = mountLayout();
    const toggle = el.querySelector<HTMLButtonElement>('[data-pp-nav-toggle]')!;
    const filter = el.querySelector('.nav-panel')!.appendChild(document.createElement('input'));
    const dialog = el.querySelector('main')!.appendChild(document.createElement('dialog'));
    const escape = () => new KeyboardEvent('keydown', {key: 'Escape', bubbles: true, cancelable: true});

    toggle.click();
    dialog.dispatchEvent(escape());
    expect(el.hasAttribute('nav-open')).toBe(true);

    filter.focus();
    filter.addEventListener('keydown', event => event.preventDefault(), {once: true});
    filter.dispatchEvent(escape());
    expect(document.activeElement).toBe(filter);
    expect(el.hasAttribute('nav-open')).toBe(true);

    filter.dispatchEvent(escape());
    expect(el.hasAttribute('nav-open')).toBe(false);
    expect(document.activeElement).toBe(toggle);
  });

  it('closes the drawer on Escape, outside it, and on a link to this page', () => {
    const el = mountLayout();
    const toggle = el.querySelector('[data-pp-nav-toggle]') as HTMLButtonElement;

    toggle.click();
    toggle.dispatchEvent(new KeyboardEvent('keydown', {key: 'Escape', bubbles: true}));
    expect(el.hasAttribute('nav-open')).toBe(false);
    expect(document.activeElement).toBe(toggle);

    toggle.click();
    (el.querySelector('.content-panel main') as HTMLElement).click();
    expect(el.hasAttribute('nav-open')).toBe(false);

    // A link to another page leaves the drawer to the page load (jsdom cannot navigate).
    el.addEventListener('click', (event) => event.preventDefault());
    toggle.click();
    (el.querySelector('.test-nav a.active') as HTMLElement).click();
    expect(el.hasAttribute('nav-open')).toBe(true);
    (el.querySelector('.test-nav a.same-page') as HTMLElement).click();
    expect(el.hasAttribute('nav-open')).toBe(false);
  });
});
