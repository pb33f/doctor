import {describe, it, expect, beforeEach} from 'vitest';
import '../src/components/nav/nav-model-group.js';

const model = (name: string) => ({name, slug: name, typeSlug: 'schemas'});

async function settle(root: Element) {
  for (let i = 0; i < 4; i++) {
    const pending = [root, ...root.querySelectorAll('pp-nav-model-tag')] as Array<Element & {updateComplete?: Promise<unknown>}>;
    await Promise.all(pending.map((el) => el.updateComplete));
  }
}

describe('pp-nav-model-group tag tree', () => {
  beforeEach(() => {
    document.body.innerHTML = '';
  });

  it('draws the models under their tags and opens the path to the page', async () => {
    const el = document.createElement('pp-nav-model-group') as any;
    el.activeSlug = 'schemas/claim';
    el.group = {
      name: 'Schemas',
      typeSlug: 'schemas',
      models: [model('finding'), model('claim'), model('api-key')],
      tags: [
        {name: 'Work', slug: 'work', models: [model('finding')], children: [
          {name: 'Accounts', slug: 'accounts', models: [model('claim')]},
        ]},
        {name: 'Admin', summary: 'Administration', slug: 'admin', models: [model('api-key')]},
      ],
    };
    document.body.appendChild(el);
    await settle(el);

    const headers = Array.from(el.querySelectorAll('.tag-header')) as HTMLElement[];
    expect(headers.map((h) => h.textContent?.trim())).toEqual(['Work', 'Accounts', 'Administration']);
    expect(headers.every(h => h.matches('button[type="button"]'))).toBe(true);
    expect(headers.map(h => h.getAttribute('aria-expanded'))).toEqual(['true', 'true', 'false']);
    expect(headers.map((h) => h.classList.contains('active'))).toEqual([true, true, false]);
    expect(el.querySelector('a.active')?.getAttribute('href')).toContain('models/schemas/claim.html');
    // A tag that does not hold the page stays closed until it is clicked.
    expect(el.querySelector('a[href*="api-key"]')).toBeNull();
    headers[2].click();
    await settle(el);
    expect(headers[2].getAttribute('aria-expanded')).toBe('true');
    expect(el.querySelector('a[href*="api-key"]')).not.toBeNull();
  });

  it('keeps a tag closed after the reader closes it, when its group opens again', async () => {
    const el = document.createElement('pp-nav-model-group') as any;
    el.activeSlug = 'schemas/claim';
    el.group = {
      name: 'Schemas',
      typeSlug: 'schemas',
      models: [model('claim')],
      tags: [{name: 'Work', slug: 'work', children: [{name: 'Accounts', slug: 'accounts', models: [model('claim')]}]}],
    };
    document.body.appendChild(el);
    await settle(el);
    const work = () => el.querySelector('pp-nav-model-tag > .tag-header') as HTMLElement;
    work().click();
    await settle(el);
    expect(el.querySelector('a.active')).toBeNull();

    const groupHeader = el.querySelector('button.group-header[type="button"]') as HTMLButtonElement;
    expect(groupHeader.getAttribute('aria-expanded')).toBe('true');
    groupHeader.click();
    await settle(el);
    expect(groupHeader.getAttribute('aria-expanded')).toBe('false');
    groupHeader.click();
    await settle(el);
    expect(work().textContent?.trim()).toBe('Work');
    expect(el.querySelector('a.active')).toBeNull();
    // The tree is one level in from the group's own row.
    expect(el.querySelector('.group-body.group-tags')).not.toBeNull();
  });

  it('keeps the flat list when the group has no tags', async () => {
    const el = document.createElement('pp-nav-model-group') as any;
    el.activeSlug = 'schemas/claim';
    el.group = {name: 'Schemas', typeSlug: 'schemas', models: [model('finding'), model('claim')]};
    document.body.appendChild(el);
    await settle(el);
    expect(el.querySelector('pp-nav-model-tag')).toBeNull();
    expect(el.querySelectorAll('.group-body li a').length).toBe(2);
  });
});
