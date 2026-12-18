import { describe, it, expect, beforeEach, vi } from 'vitest';
import '../src/components/nav/nav.js';
import '../src/components/nav/nav-tag.js';
import '../src/components/nav/nav-model-group.js';
import '@pb33f/printing-press-components/http-method/http-method.js';
import {readFileSync} from 'fs';
import {resolve} from 'path';

describe('pp-nav', () => {
  beforeEach(() => {
    vi.restoreAllMocks();
    document.head.innerHTML = '';
    document.body.innerHTML = '';
    delete document.body.dataset.ppBaseUrl;
    delete document.body.dataset.ppContracts;
    delete document.body.dataset.ppOverviewLabel;
    delete document.body.dataset.ppServiceName;
    delete document.body.dataset.ppDeveloperMode;
    window.history.replaceState({}, '', '/');
  });

  it('keeps the nav the server wrote until the nav data arrives, then draws the same rows', async () => {
    document.body.innerHTML = `<pp-nav id="pp-nav" data-active="create-burger" data-pp-owner="page" data-pp-ssr><a class="nav-home" href="index.html"><wa-icon name="chevron-right" class="nav-home-chevron"></wa-icon>API OVERVIEW</a><div class="nav-section nav-operations-section"><h4>Operations</h4><pp-nav-tag data-pp-owner="pp-nav" data-pp-ssr><button type="button" aria-expanded="true" class="tag-header active open"><wa-icon name="chevron-down" class="chevron"></wa-icon><span class="tag-name"><span>Burgers</span></span></button><div class="tag-body"><ul><li><a href="operations/create-burger.html" class="active"><span class="op-title">Create a new burger</span><pp-http-method mode="nav-naked" method="POST" data-pp-owner="pp-nav-tag" data-pp-ssr><span class="pp-http-method__naked post">POST</span></pp-http-method></a></li></ul></div></pp-nav-tag></div></pp-nav>`;
    const el = document.querySelector('pp-nav') as HTMLElement & {updateComplete: Promise<unknown>};
    await el.updateComplete;
    const written = el.querySelector('pp-nav-tag');
    expect(el.querySelector('.tag-header .tag-name')?.textContent).toBe('Burgers');
    expect(el.querySelector('.pp-nav-fallback')).toBeNull();

    el.setAttribute('data-nav', JSON.stringify([{
      name: 'burgers', summary: 'Burgers', children: null, isNavOnly: false,
      operations: [{method: 'POST', path: '/burgers', operationId: 'createBurger', summary: 'Create a new burger', slug: 'create-burger', deprecated: false}],
    }]));
    await el.updateComplete;
    const tag = el.querySelector('pp-nav-tag') as HTMLElement & {updateComplete: Promise<unknown>};
    await tag.updateComplete;
    expect(tag).not.toBe(written);
    expect(el.querySelectorAll('pp-nav-tag')).toHaveLength(1);
    expect(tag.querySelector('.tag-header')?.classList.contains('active')).toBe(true);
    expect(tag.querySelector('a.active')?.getAttribute('aria-current')).toBe('page');
    expect(tag.querySelector('a.active .op-title')?.textContent).toBe('Create a new burger');
    const header = tag.querySelector<HTMLButtonElement>('button.tag-header')!;
    expect(header.type).toBe('button');
    expect(header.getAttribute('aria-expanded')).toBe('true');
    header.click();
    await tag.updateComplete;
    expect(header.getAttribute('aria-expanded')).toBe('false');
    expect(tag.querySelector('.tag-body')).toBeNull();
  });

  it.each([true, false])('restores the server filter selection only when focused (%s)', async focused => {
    document.body.innerHTML = `<button>Elsewhere</button><pp-nav data-pp-ssr>
      <div class="nav-filter"><input type="search" class="nav-filter-input"></div></pp-nav>`;
    const el = document.querySelector('pp-nav') as HTMLElement & {updateComplete: Promise<unknown>};
    await el.updateComplete;
    const before = el.querySelector('input')!;
    const other = document.querySelector('button')!;
    before.value = 'pets';
    (focused ? before : other).focus();
    before.setSelectionRange(1, 3, 'backward');

    el.setAttribute('data-nav', JSON.stringify([{name: 'Pets', operations: [
      {method: 'GET', path: '/pets', slug: 'list', summary: 'List pets'},
    ]}]));
    await el.updateComplete;
    const input = el.querySelector('input')!;
    expect(input.value).toBe('pets');
    expect(el.querySelector('.nav-filter-list a')?.textContent).toContain('List pets');
    expect(document.activeElement).toBe(focused ? input : other);
    if (focused) {
      expect([input.selectionStart, input.selectionEnd, input.selectionDirection]).toEqual([1, 3, 'backward']);
    }
  });

  it.each([true, false])('scrolls to the active model only outside a focused filter (focused %s)', async focused => {
    document.body.innerHTML = `<pp-nav data-pp-ssr data-active="schemas/pet">
      <div class="nav-filter"><input type="search" class="nav-filter-input"></div></pp-nav>`;
    const nav = document.querySelector('pp-nav') as HTMLElement & {updateComplete: Promise<unknown>};
    await nav.updateComplete;
    if (focused) nav.querySelector('input')!.focus();
    nav.setAttribute('data-models', JSON.stringify([{name: 'Schemas', typeSlug: 'schemas', models: [
      {name: 'Pet', slug: 'pet', typeSlug: 'schemas'}, {name: 'Owner', slug: 'owner', typeSlug: 'schemas'},
    ]}]));
    await nav.updateComplete;
    await (nav.querySelector('pp-nav-model-group') as HTMLElement & {updateComplete: Promise<unknown>}).updateComplete;
    const current = nav.querySelector<HTMLElement>('a.active')!;
    expect(current.getAttribute('aria-current')).toBe('page');
    expect(nav.querySelectorAll('a[aria-current]')).toHaveLength(1);
    const scroll = vi.fn();
    current.scrollIntoView = scroll;
    await new Promise(resolve => requestAnimationFrame(resolve));
    expect(scroll).toHaveBeenCalledTimes(focused ? 0 : 1);
  });

  it('filters every operation and model into one flat list, and clears on Escape', async () => {
    document.body.innerHTML = '<pp-nav id="pp-nav" data-active="list-pets"></pp-nav>';
    const el = document.querySelector('pp-nav') as HTMLElement & {updateComplete: Promise<unknown>};
    el.setAttribute('data-nav', JSON.stringify([
      {name: 'Pets', summary: 'Pets', children: null, isNavOnly: false, operations: [
        {method: 'GET', path: '/pets', operationId: 'listPets', summary: 'List pets', slug: 'list-pets', deprecated: false},
        {method: 'POST', path: '/pets', operationId: 'createPet', summary: 'Create a pet', slug: 'create-pet', deprecated: false},
      ]},
      {name: 'Stores', summary: 'Stores', isNavOnly: false, operations: null, children: [
        {name: 'Orders', summary: 'Orders', children: null, isNavOnly: false, operations: [
          {method: 'DELETE', path: '/stores/{id}/orders', operationId: 'cancelOrders', summary: 'Cancel every order', slug: 'cancel-orders', deprecated: false},
        ]},
      ]},
    ]));
    el.setAttribute('data-models', JSON.stringify([{name: 'Schemas', typeSlug: 'schemas', models: [{name: 'Pet', slug: 'pet', typeSlug: 'schemas'}, {name: 'Order', slug: 'order', typeSlug: 'schemas'}]}]));
    await el.updateComplete;
    const input = el.querySelector('.nav-filter-input') as HTMLInputElement;
    expect(input).not.toBeNull();

    const type = async (value: string) => {
      input.value = value;
      input.dispatchEvent(new Event('input'));
      await el.updateComplete;
    };
    await type('pets get');
    expect(el.querySelector('pp-nav-tag')).toBeNull();
    expect([...el.querySelectorAll('.nav-filter-list .op-title')].map((n) => n.textContent)).toEqual(['List pets']);
    expect(el.querySelector('.nav-filter-list a')?.getAttribute('title')).toBe('List pets\nGET /pets');
    expect(el.querySelector('.nav-filter-list a')?.classList.contains('active')).toBe(true);
    expect(el.querySelector('.nav-filter-list a')?.getAttribute('aria-current')).toBe('page');

    const status = el.querySelector('[role="status"]')!;
    expect(status.textContent).toBe('1 result');
    await type('ORDER');
    expect(status.textContent).toBe('2 results');
    expect([...el.querySelectorAll('.nav-filter-list .op-title')].map((n) => n.textContent)).toEqual(['Cancel every order']);
    expect([...el.querySelectorAll('.nav-filter-list .model-name')].map((n) => n.textContent)).toEqual(['Order']);

    await type('nothing-here');
    expect(status.querySelector('.nav-filter-empty')?.textContent).toContain('nothing-here');

    input.dispatchEvent(new KeyboardEvent('keydown', {key: 'Escape'}));
    await el.updateComplete;
    expect(input.value).toBe('');
    expect(el.querySelectorAll('pp-nav-tag').length).toBeGreaterThan(0);
  });

  it('keeps a held nav exactly as the server wrote it, even when nav data arrives', async () => {
    document.body.innerHTML = '<pp-nav id="pp-nav" data-pp-preview-hold="true" data-pp-owner="page" data-pp-ssr>' +
      '<pp-slot name="default" data-pp-owner="page"><div class="pp-nav-preview"><a class="nav-home" href="index.html">Home</a></div></pp-slot></pp-nav>';
    const el = document.querySelector('pp-nav') as HTMLElement & {updateComplete: Promise<unknown>};
    const slot = el.querySelector(':scope > pp-slot');
    await el.updateComplete;
    el.setAttribute('data-nav', JSON.stringify([{name: 'Pets', slug: 'pets', operations: []}]));
    await el.updateComplete;

    expect(el.querySelector(':scope > pp-slot')).toBe(slot);
    expect(el.children).toHaveLength(1);
    expect(el.querySelector('a.nav-home')?.textContent).toBe('Home');
  });

  it('should render with nav data', async () => {
    const navData = [
      {
        Name: 'Users',
        Summary: '',
        Children: null,
        Operations: [
          {
            Method: 'GET',
            Path: '/users',
            OperationID: 'getUsers',
            Summary: 'List users',
            Slug: 'getusers',
            Deprecated: false,
          },
        ],
        IsNavOnly: false,
      },
    ];

    const el = document.createElement('pp-nav');
    el.setAttribute('data-nav', JSON.stringify(navData));
    el.setAttribute('data-active', 'receive-light-measurement');
    document.body.appendChild(el);
    await el.updateComplete;

    const homeLink = el.querySelector('.nav-home');
    expect(homeLink).toBeTruthy();
    expect(homeLink?.getAttribute('href')).toBe('http://localhost:3000/index.html');

    const tagEls = el.querySelectorAll('pp-nav-tag');
    expect(tagEls?.length).toBe(1);
  });

  it('renders AsyncAPI nav actions with directional abbreviations', async () => {
    const navData = [
      {
        name: 'Operations',
        summary: '',
        children: null,
        operations: [
          {
            specKind: 'asyncapi',
            method: 'receive',
            path: 'streetlights.{streetlightId}.measured',
            operationId: 'receiveLightMeasurement',
            summary: 'Receive information about environmental lighting conditions of a streetlight.',
            slug: 'receive-light-measurement',
            deprecated: false,
          },
        ],
        isNavOnly: false,
      },
    ];

    const el = document.createElement('pp-nav');
    el.setAttribute('data-nav', JSON.stringify(navData));
    el.setAttribute('data-active', 'receive-light-measurement');
    document.body.appendChild(el);
    await el.updateComplete;

    const tagEl = el.querySelector('pp-nav-tag') as HTMLElement & { updateComplete?: Promise<unknown> };
    await tagEl?.updateComplete;

    const action = tagEl?.querySelector('pp-asyncapi-action');
    expect(action?.getAttribute('action')).toBe('receive');
    expect(action?.getAttribute('size')).toBe('small');
    expect(tagEl?.querySelector('pb33f-http-method')).toBeNull();
  });

  it('renders protocol-named operation groups with the shared protocol component', async () => {
    const el = document.createElement('pp-nav');
    el.setAttribute('data-nav', JSON.stringify([{
      name: 'kafka',
      protocol: 'kafka',
      summary: 'kafka',
      children: null,
      operations: [],
      isNavOnly: false,
    }]));
    document.body.appendChild(el);
    await el.updateComplete;

    const tag = el.querySelector('pp-nav-tag') as HTMLElement & {updateComplete?: Promise<unknown>};
    await tag?.updateComplete;
    const protocol = tag?.querySelector('.tag-name pp-asyncapi-protocol');
    expect(protocol?.getAttribute('protocol')).toBe('kafka');
    expect(protocol?.getAttribute('size')).toBe('nav');
    const label = protocol?.querySelector('.label');
    const header = tag?.querySelector('.tag-header');
    expect(window.getComputedStyle(label as Element).fontSize).toBe(window.getComputedStyle(header as Element).fontSize);
  });

  it('renders protocol models with the shared protocol component', async () => {
    const el = document.createElement('pp-nav');
    el.setAttribute('data-models', JSON.stringify([{
      name: 'Operation Traits',
      typeSlug: 'operation-traits',
      models: [{
        name: 'kafka',
        slug: 'kafka',
        typeSlug: 'operation-traits',
        protocol: 'kafka',
      }],
    }]));
    el.setAttribute('data-active', 'operation-traits/kafka');
    document.body.appendChild(el);
    await el.updateComplete;

    const group = el.querySelector('pp-nav-model-group') as HTMLElement & {updateComplete?: Promise<unknown>};
    await group?.updateComplete;

    const protocol = group?.querySelector('pp-asyncapi-protocol');
    expect(protocol?.getAttribute('protocol')).toBe('kafka');
    expect(protocol?.getAttribute('size')).toBe('nav');
  });

  it('preserves named trait identity and renders all protocol markers', async () => {
    const group = document.createElement('pp-nav-model-group') as HTMLElement & {
      group: unknown;
      activeSlug: string;
      updateComplete: Promise<unknown>;
    };
    group.group = {
      name: 'Operation Traits',
      typeSlug: 'operation-traits',
      models: [{
        name: 'commandTransport',
        slug: 'command-transport',
        typeSlug: 'operation-traits',
        protocols: ['kafka', 'amqp'],
      }],
    };
    group.activeSlug = 'operation-traits/command-transport';
    document.body.appendChild(group);
    await group.updateComplete;

    expect(group.querySelector('.model-name > span')?.textContent).toBe('commandTransport');
    const protocols = Array.from(group.querySelectorAll('pp-asyncapi-protocol') ?? []);
    expect(protocols.map((protocol) => protocol.getAttribute('protocol'))).toEqual(['kafka', 'amqp']);
  });

  it('resolves internal links against the configured page base on nested pages', async () => {
    document.body.dataset.ppBaseUrl = '/harbor/';

    const navData = [
      {
        Name: 'Users',
        Summary: 'Users',
        Children: null,
        Operations: [
          {
            Method: 'GET',
            Path: '/users',
            OperationID: 'getUsers',
            Summary: 'List users',
            Slug: 'getusers',
            Deprecated: false,
          },
        ],
        IsNavOnly: false,
      },
    ];

    const el = document.createElement('pp-nav');
    el.setAttribute('data-nav', JSON.stringify(navData));
    el.setAttribute('data-active', 'getusers');
    document.body.appendChild(el);
    await el.updateComplete;

    const homeLink = el.querySelector('.nav-home');
    expect(homeLink?.getAttribute('href')).toBe('http://localhost:3000/harbor/index.html');
  });

  it('renders conventional content pages before generated sections', async () => {
    document.body.dataset.ppBaseUrl = '/docs/';

    const pages = [
      {
        title: 'Quickstart',
        label: 'Start Here',
        slug: 'quickstart',
        href: 'quickstart.html',
      },
      {
        title: 'Service Guide',
        label: 'Guide',
        slug: 'guides/setup',
        href: 'guides/setup.html',
      },
    ];
    const navData = [
      {
        name: 'Users',
        summary: 'Users',
        children: null,
        operations: [],
        isNavOnly: false,
      },
    ];

    const el = document.createElement('pp-nav');
    el.setAttribute('data-pages', JSON.stringify(pages));
    el.setAttribute('data-nav', JSON.stringify(navData));
    el.setAttribute('data-active', 'content/guides/setup');
    document.body.appendChild(el);
    await el.updateComplete;

    const sectionHeadings = Array.from(el.querySelectorAll('.nav-section h4') || [])
      .map((heading) => heading.textContent?.trim());
    expect(sectionHeadings.slice(0, 2)).toEqual(['Guides', 'Operations']);

    const links = Array.from(el.querySelectorAll('.nav-page-link') || []);
    expect(links.map((link) => link.textContent?.trim())).toEqual(['Start Here', 'Guide']);
    expect(links[0]?.getAttribute('href')).toBe('http://localhost:3000/docs/quickstart.html');
    expect(links[1]?.getAttribute('href')).toBe('http://localhost:3000/docs/guides/setup.html');
    expect(links[1]?.classList.contains('active')).toBe(true);
  });

  it('should render empty when no data', async () => {
    const el = document.createElement('pp-nav');
    document.body.appendChild(el);
    await el.updateComplete;

    const tagEls = el.querySelectorAll('pp-nav-tag');
    expect(tagEls?.length).toBe(0);
  });

  it('only shows guide fallback rows when content pages are expected', async () => {
    const empty = document.createElement('pp-nav');
    document.body.appendChild(empty);
    await empty.updateComplete;
    expect(empty.querySelector('.pp-nav-fallback-guides')).toBeNull();

    document.body.innerHTML = '';
    const withPages = document.createElement('pp-nav');
    withPages.setAttribute('data-has-content-pages', 'true');
    document.body.appendChild(withPages);
    await withPages.updateComplete;
    expect(withPages.querySelector('.pp-nav-fallback-guides')).not.toBeNull();
  });

  it('uses the archive controls sender origin when requesting exports', async () => {
    const el = document.createElement('pp-nav');
    document.body.appendChild(el);
    await el.updateComplete;

    window.dispatchEvent(new MessageEvent('message', {
      data: {type: 'doctor:archive-controls', enabled: true},
      origin: 'https://host.example',
      source: window.parent,
    }));
    await el.updateComplete;

    const postMessage = vi.spyOn(window.parent, 'postMessage').mockImplementation(() => {});
    const button = el.querySelector('.archive-download-button') as HTMLElement | null;
    button?.click();

    expect(postMessage).toHaveBeenCalledWith(expect.objectContaining({
      type: 'ppress:export',
      requestId: expect.any(Number),
      format: 'zip',
      diagnostics: false,
      llm: false,
    }), 'https://host.example');
  });

  it('prefers hosted archive export over a direct export URL when embedded by Doctor', async () => {
    const el = document.createElement('pp-nav');
    el.setAttribute('data-archive-export-url', '/ppress/docs/doc-1/export');
    document.body.appendChild(el);
    await el.updateComplete;

    window.dispatchEvent(new MessageEvent('message', {
      data: {type: 'doctor:archive-controls', enabled: true},
      origin: 'https://doctor.example',
      source: window.parent,
    }));
    await el.updateComplete;

    const postMessage = vi.spyOn(window.parent, 'postMessage').mockImplementation(() => {});
    const directExport = vi.spyOn(el as any, 'requestDirectArchiveExport');
    const button = el.querySelector('.archive-download-button') as HTMLElement | null;
    button?.click();

    expect(postMessage).toHaveBeenCalledWith(expect.objectContaining({
      type: 'ppress:export',
      requestId: expect.any(Number),
      format: 'zip',
      diagnostics: false,
      llm: false,
    }), 'https://doctor.example');
    expect(directExport).not.toHaveBeenCalled();
  });

  it('does not navigate to the direct export URL while embedded before hosted controls arrive', async () => {
    const el = document.createElement('pp-nav');
    el.setAttribute('data-archive-export-url', '/ppress/docs/doc-1/export');
    document.body.appendChild(el);
    await el.updateComplete;

    vi.spyOn(el as any, 'isEmbeddedInHost').mockReturnValue(true);
    const directExport = vi.spyOn(el as any, 'requestDirectArchiveExport');
    const button = el.querySelector('.archive-download-button') as HTMLElement | null;
    button?.click();

    expect(directExport).not.toHaveBeenCalled();
  });

  it('sends the llm archive option when AI docs are included', async () => {
    const el = document.createElement('pp-nav');
    document.body.appendChild(el);
    await el.updateComplete;

    window.dispatchEvent(new MessageEvent('message', {
      data: {type: 'doctor:archive-controls', enabled: true},
      origin: 'https://host.example',
      source: window.parent,
    }));
    await el.updateComplete;

    const checkboxes = Array.from(el.querySelectorAll('wa-checkbox') || []);
    const aiDocs = checkboxes.find((checkbox) => checkbox.textContent?.trim() === 'AI docs?') as
      | (HTMLElement & {checked: boolean})
      | undefined;
    expect(aiDocs).toBeTruthy();
    if (!aiDocs) {
      return;
    }
    aiDocs.checked = true;
    aiDocs.dispatchEvent(new Event('change'));
    await el.updateComplete;

    const postMessage = vi.spyOn(window.parent, 'postMessage').mockImplementation(() => {});
    const button = el.querySelector('.archive-download-button') as HTMLElement | null;
    button?.click();

    expect(postMessage).toHaveBeenCalledWith(expect.objectContaining({
      type: 'ppress:export',
      requestId: expect.any(Number),
      format: 'zip',
      diagnostics: false,
      llm: true,
    }), 'https://host.example');
  });

  it('shows a spinner and blocks duplicate hosted archive export requests until Doctor responds', async () => {
    const el = document.createElement('pp-nav');
    document.body.appendChild(el);
    await el.updateComplete;

    window.dispatchEvent(new MessageEvent('message', {
      data: {type: 'doctor:archive-controls', enabled: true},
      origin: 'https://host.example',
      source: window.parent,
    }));
    await el.updateComplete;

    const postMessage = vi.spyOn(window.parent, 'postMessage').mockImplementation(() => {});
    const button = el.querySelector('.archive-download-button') as HTMLElement | null;
    button?.click();
    await el.updateComplete;

    const request = postMessage.mock.calls[0]?.[0] as {requestId?: number} | undefined;
    expect(request?.requestId).toEqual(expect.any(Number));
    expect(button?.hasAttribute('disabled')).toBe(true);
    expect(button?.getAttribute('aria-busy')).toBe('true');
    expect(button?.textContent).not.toContain('export');
    expect(button?.querySelector('wa-spinner')).not.toBeNull();

    button?.click();
    expect(postMessage).toHaveBeenCalledTimes(1);

    window.dispatchEvent(new MessageEvent('message', {
      data: {type: 'doctor:archive-export-complete', requestId: request?.requestId},
      origin: 'https://host.example',
      source: window.parent,
    }));
    await el.updateComplete;

    expect(button?.hasAttribute('disabled')).toBe(false);
    expect(button?.getAttribute('aria-busy')).toBe('false');
    expect(button?.textContent).toContain('export');
    expect(button?.querySelector('wa-spinner')).toBeNull();
  });

  it('keeps direct archive exports loading until the fetch-backed download finishes', async () => {
    const el = document.createElement('pp-nav');
    el.setAttribute('data-archive-export-url', '/_printing-press/export');
    document.body.appendChild(el);
    await el.updateComplete;

    let finishExport!: () => void;
    const exportPromise = new Promise<void>((resolve) => {
      finishExport = resolve;
    });
    const directExport = vi.spyOn(el as any, 'requestDirectArchiveExport').mockReturnValue(exportPromise);
    const button = el.querySelector('.archive-download-button') as HTMLElement | null;

    button?.click();
    await el.updateComplete;

    expect(directExport).toHaveBeenCalledWith('/_printing-press/export');
    expect(button?.hasAttribute('disabled')).toBe(true);
    expect(button?.querySelector('wa-spinner')).not.toBeNull();

    button?.click();
    expect(directExport).toHaveBeenCalledTimes(1);

    finishExport();
    await exportPromise;
    await el.updateComplete;

    expect(button?.hasAttribute('disabled')).toBe(false);
    expect(button?.querySelector('wa-spinner')).toBeNull();
  });

  it.each(['/_printing-press/export', '/ppress/docs/doc-1/export'])(
    'posts direct archive exports to %s with boolean options and downloads the response', async (exportPath) => {
    const el = document.createElement('pp-nav') as any;
    document.body.appendChild(el);
    await el.updateComplete;
    el.includeDiagnostics = true;
    el.includeAIDocs = true;

    const response = new Response('archive', {
      status: 200,
      headers: new Headers({
        'content-disposition': 'attachment; filename="docs.zip"',
        'content-type': 'application/zip',
      }),
    });
    const fetchSpy = vi.spyOn(globalThis, 'fetch').mockResolvedValue(response);
    const clickSpy = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => {});
    const createObjectURL = vi.fn((_blob: Blob) => 'blob:docs');
    const revokeObjectURL = vi.fn();
    const originalCreateObjectURL = URL.createObjectURL;
    const originalRevokeObjectURL = URL.revokeObjectURL;
    Object.defineProperty(URL, 'createObjectURL', {configurable: true, value: createObjectURL});
    Object.defineProperty(URL, 'revokeObjectURL', {configurable: true, value: revokeObjectURL});
    vi.useFakeTimers();

    try {
      await el.requestDirectArchiveExport(exportPath);
      vi.advanceTimersByTime(500);
    } finally {
      vi.useRealTimers();
      Object.defineProperty(URL, 'createObjectURL', {configurable: true, value: originalCreateObjectURL});
      Object.defineProperty(URL, 'revokeObjectURL', {configurable: true, value: originalRevokeObjectURL});
    }

    expect(fetchSpy).toHaveBeenCalledWith(
      `http://localhost:3000${exportPath}?format=zip&diagnostics=true&llm=true`,
      {method: 'POST', credentials: 'include', headers: {'Idempotency-Key': expect.any(String)}},
    );
    expect(createObjectURL).toHaveBeenCalledTimes(1);
    const archiveBlob = createObjectURL.mock.calls[0]?.[0];
    expect(archiveBlob?.size).toBe(new TextEncoder().encode('archive').byteLength);
    expect(archiveBlob?.type).toBe('application/zip');
    const archiveText = await new Promise<string>((resolve, reject) => {
      const reader = new FileReader();
      reader.onload = () => resolve(reader.result as string);
      reader.onerror = () => reject(reader.error);
      reader.readAsText(archiveBlob!);
    });
    expect(archiveText).toBe('archive');
    expect(clickSpy).toHaveBeenCalled();
    expect(revokeObjectURL).toHaveBeenCalledWith('blob:docs');
  });

  it('renders archive option labels with explanatory tooltips', async () => {
    const el = document.createElement('pp-nav');
    el.setAttribute('data-archive-export-url', '/_printing-press/export');
    document.body.appendChild(el);
    await el.updateComplete;

    const title = el.querySelector('.host-archive-controls-title');
    expect(title?.textContent?.trim()).toBe('export documentation');

    const tooltips = Array.from(el.querySelectorAll('wa-tooltip.archive-option-tooltip') || []);
    expect(tooltips.map((tooltip) => tooltip.textContent?.trim())).toEqual([
      'Include quality diagnostics in generated docs',
      'INCLUDE llms.txt & AGENTIC READY VERSION OF DOCUMENTATION',
    ]);

    const labels = Array.from(el.querySelectorAll('wa-checkbox') || [])
      .map((checkbox) => checkbox.textContent?.trim());
    expect(labels).toEqual(['diagnostics?', 'AI docs?']);
  });

  it('shows retry guidance after a direct download failure and clears it on success', async () => {
    const el = document.createElement('pp-nav') as any;
    el.archiveExportUrl = '/ppress/docs/doc-1/export';
    document.body.appendChild(el);
    await el.updateComplete;
    vi.spyOn(el, 'downloadArchiveBlob').mockImplementation(() => {});
    vi.spyOn(globalThis, 'fetch').mockRejectedValueOnce(new TypeError('lost')).mockResolvedValueOnce(new Response('archive'));
    await el.requestArchiveExport();
    await el.updateComplete;
    expect(el.querySelector('[role="alert"]').textContent).toContain('Retry with these options');
    await el.requestArchiveExport();
    await el.updateComplete;
    expect(el.querySelector('[role="alert"]')).toBeNull();
  });

  it('exports from an HTTP preview where crypto.randomUUID is unavailable', async () => {
    const getRandomValues = crypto.getRandomValues.bind(crypto);
    vi.stubGlobal('crypto', {getRandomValues});
    try {
      const el = document.createElement('pp-nav') as any;
      el.archiveExportUrl = '/_printing-press/export';
      document.body.appendChild(el);
      await el.updateComplete;
      const download = vi.spyOn(el, 'downloadArchiveBlob').mockImplementation(() => {});
      const request = vi.spyOn(globalThis, 'fetch').mockResolvedValueOnce(new Response('archive'));
      await el.requestArchiveExport();
      await el.updateComplete;
      expect(request).toHaveBeenCalledOnce();
      const key = (request.mock.calls[0][1]?.headers as Record<string,string>)['Idempotency-Key'];
      expect(key).toMatch(/^[0-9a-f]{32}$/);
      expect(download).toHaveBeenCalledOnce();
      expect(el.querySelector('[role="alert"]')).toBeNull();
    } finally {
      vi.unstubAllGlobals();
    }
  });

  it('retains the direct export key after a lost response or active result and clears it after a confirmed outcome', async () => {
    const el = document.createElement('pp-nav') as any;
    document.body.appendChild(el);
    await el.updateComplete;
    vi.spyOn(el, 'downloadArchiveBlob').mockImplementation(() => {});
    const request = vi.spyOn(globalThis, 'fetch')
      .mockRejectedValueOnce(new TypeError('connection lost'))
      .mockResolvedValueOnce(new Response('{}', {status: 409, headers: {'Idempotency-Status': 'reserved'}}))
      .mockResolvedValueOnce(new Response('archive'))
      .mockResolvedValueOnce(new Response('{}', {status: 402, headers: {'Idempotency-Status': 'rejected'}}))
      .mockResolvedValueOnce(new Response('archive'));
    await expect(el.requestDirectArchiveExport('/ppress/docs/doc-1/export')).rejects.toThrow('connection lost');
    await expect(el.requestDirectArchiveExport('/ppress/docs/doc-1/export')).rejects.toEqual({});
    await el.requestDirectArchiveExport('/ppress/docs/doc-1/export');
    await expect(el.requestDirectArchiveExport('/ppress/docs/doc-1/export')).rejects.toEqual({});
    await el.requestDirectArchiveExport('/ppress/docs/doc-1/export');
    const keys = request.mock.calls.map(call => (call[1]?.headers as Record<string,string>)['Idempotency-Key']);
    expect(keys[0]).toBeTruthy();
    expect(keys[1]).toBe(keys[0]);
    expect(keys[2]).toBe(keys[0]);
    expect(keys[3]).not.toBe(keys[0]);
    expect(keys[4]).not.toBe(keys[3]);
  });

  it('renders archive controls when a direct export URL is configured', async () => {
    const el = document.createElement('pp-nav');
    el.setAttribute('data-archive-export-url', '/_printing-press/export');
    document.body.appendChild(el);
    await el.updateComplete;

    const controls = el.querySelector('.host-archive-controls');
    expect(controls).toBeTruthy();
  });

  const contractGroups = [
    {role: 'http-api', label: 'HTTP API', contracts: [
      {id: 'users-http', label: 'Users HTTP', specKind: 'openapi', href: 'index.html', active: true,
        currentVersion: 'v1', versions: [
          {label: 'v2', href: '../../../v2/specs/users-http/index.html'},
          {label: 'v1', href: 'index.html', active: true},
        ]},
      {id: 'admin-http', label: 'Admin HTTP', specKind: 'openapi', href: '../../../v3/specs/admin-http/index.html'},
    ]},
    {role: 'published-events', label: 'Published Events', contracts: [
      {id: 'published', label: 'Published Orders', specKind: 'asyncapi', href: '../../../v4/specs/published/index.html'},
    ]},
    {role: 'consumed-events', label: 'Consumed Events', contracts: [
      {id: 'consumed', label: 'Consumed Orders', specKind: 'asyncapi', href: '../../../v2/specs/consumed/index.html'},
    ]},
    {role: 'external-source', label: 'External Sources', contracts: [
      {id: 'external', label: 'External Orders', specKind: 'asyncapi', href: '../../../v1/specs/external/index.html'},
    ]},
    {role: 'events', label: 'Events', contracts: [
      {id: 'events', label: 'General Events', specKind: 'asyncapi', href: '../../../v1/specs/events/index.html'},
    ]},
  ];

  it('renders all contract groups permanently and nests local navigation only under the active contract', async () => {
    document.body.dataset.ppServiceName = 'Users';
    document.body.dataset.ppOverviewLabel = 'API OVERVIEW';
    document.body.dataset.ppContracts = JSON.stringify(contractGroups);
    document.body.dataset.ppDeveloperMode = 'true';
    const el = document.createElement('pp-nav');
    el.setAttribute('data-nav', JSON.stringify([{name: 'Users', summary: '', children: null, operations: [], isNavOnly: false}]));
    el.setAttribute('data-pages', JSON.stringify([{title: 'Guide', slug: 'guide', href: 'guide.html'}]));
    el.setAttribute('data-models', JSON.stringify([{name: 'Schemas', typeSlug: 'schemas', models: []}]));
    el.setAttribute('data-webhooks', JSON.stringify([{method: 'post', path: '/hook', operationId: 'hook', summary: 'Hook', slug: 'hook', deprecated: false}]));
    document.body.appendChild(el);
    await el.updateComplete;

    expect(Array.from(el.querySelectorAll('.contract-role-heading') ?? []).map((node) => node.textContent?.trim()))
      .toEqual(['HTTP API', 'Published Events', 'Consumed Events', 'External Sources', 'Events']);
    expect(Array.from(el.querySelectorAll('.contract-link') ?? []).map((node) => node.textContent?.trim()))
      .toEqual(['Users HTTP', 'Admin HTTP', 'Published Orders', 'Consumed Orders', 'External Orders', 'General Events']);
    expect(el.querySelectorAll('.contract-local-navigation')).toHaveLength(1);
    const local = el.querySelector('.contract-link[aria-current="page"]')?.closest('li')?.querySelector('.contract-local-navigation');
    expect(local?.querySelector('.nav-home')?.textContent).toContain('API OVERVIEW');
    expect(local?.textContent).toContain('Diagnostics');
    expect(local?.textContent).toContain('Guides');
    expect(local?.textContent).toContain('Operations');
    expect(local?.textContent).toContain('Models');
    expect(local?.textContent).toContain('Webhooks');
    expect(el.querySelector('.contract-link:not([aria-current])')?.closest('li')?.querySelector('.contract-local-navigation')).toBeNull();

    const links = Array.from(el.querySelectorAll('.contract-link') ?? []);
    expect(links[0]?.getAttribute('href')).toBe('http://localhost:3000/index.html');
    expect(links[1]?.getAttribute('href')).toBe('http://localhost:3000/v3/specs/admin-http/index.html');
    const versionItems = Array.from(el.querySelectorAll('.contract-version-dropdown wa-dropdown-item') ?? []);
    expect(versionItems.map((item) => item.getAttribute('value'))).toEqual([
      'http://localhost:3000/v2/specs/users-http/index.html',
      'http://localhost:3000/index.html',
    ]);
    expect(versionItems[1]?.getAttribute('aria-current')).toBe('page');
  });

  it('uses the supplied OpenAPI and AsyncAPI overview labels', async () => {
    const renderLabel = async (label: string) => {
      document.body.dataset.ppOverviewLabel = label;
      const el = document.createElement('pp-nav');
      el.setAttribute('data-nav', '[]');
      document.body.appendChild(el);
      await el.updateComplete;
      const text = el.querySelector('.nav-home')?.textContent?.trim();
      el.remove();
      return text;
    };
    expect(await renderLabel('API OVERVIEW')).toContain('API OVERVIEW');
    expect(await renderLabel('EVENT OVERVIEW')).toContain('EVENT OVERVIEW');
  });

  it.each([undefined, '', 'null', '{}', '[', '[]', JSON.stringify([{role: 'http-api', label: 'HTTP API', contracts: [{id: 'only', label: 'Only', specKind: 'openapi', href: 'index.html', active: true}]}])])(
    'falls back to the legacy DOM for absent, empty, malformed, or one-contract data: %s',
    async (raw) => {
      if (raw === undefined) delete document.body.dataset.ppContracts;
      else document.body.dataset.ppContracts = raw;
      const el = document.createElement('pp-nav');
      el.setAttribute('data-nav', '[]');
      document.body.appendChild(el);
      await el.updateComplete;
      expect(el.querySelector('.contract-navigation')).toBeNull();
      expect(el.querySelector('.nav-home')).toBeTruthy();
    },
  );

  it.each([
    {name: 'no active owner', activeIDs: []},
    {name: 'multiple active owners', activeIDs: ['users-http', 'admin-http']},
  ])('renders the ordinary full local navigation with $name', async ({activeIDs}) => {
    const ambiguousGroups = structuredClone(contractGroups);
    for (const group of ambiguousGroups) {
      for (const contract of group.contracts) {
        contract.active = activeIDs.includes(contract.id);
      }
    }
    document.body.dataset.ppContracts = JSON.stringify(ambiguousGroups);
    document.body.dataset.ppOverviewLabel = 'API OVERVIEW';
    const el = document.createElement('pp-nav');
    el.setAttribute('data-pages', JSON.stringify([{title: 'Guide', slug: 'guide', href: 'guide.html'}]));
    el.setAttribute('data-nav', JSON.stringify([{name: 'Users', summary: '', children: null, operations: [], isNavOnly: false}]));
    el.setAttribute('data-models', JSON.stringify([{name: 'Schemas', typeSlug: 'schemas', models: []}]));
    el.setAttribute('data-webhooks', JSON.stringify([{method: 'post', path: '/hook', operationId: 'hook', summary: 'Hook', slug: 'hook', deprecated: false}]));
    document.body.appendChild(el);
    await el.updateComplete;

    expect(el.querySelector('.contract-navigation')).toBeNull();
    expect(el.querySelector('.nav-home')?.textContent).toContain('API OVERVIEW');
    expect(el.querySelector('.nav-pages-section')).toBeTruthy();
    expect(el.querySelector('.nav-operations-section')).toBeTruthy();
    expect(el.querySelector('.nav-models-section')).toBeTruthy();
    expect(el.querySelector('.nav-webhooks-section')).toBeTruthy();
  });

  it('removes the retained server preview after normal hydration', async () => {
    const el = document.createElement('pp-nav');
    const preview = document.createElement('div');
    preview.className = 'pp-nav-fallback pp-nav-preview';
    preview.dataset.serverFallback = 'true';
    el.appendChild(preview);
    el.setAttribute('data-nav', JSON.stringify([{name: 'Users', summary: '', children: null, operations: [], isNavOnly: false}]));
    document.body.appendChild(el);
    await el.updateComplete;

    expect(el.querySelector('[data-server-fallback="true"]')).toBeNull();
    expect(el.querySelector('.nav-operations-section')).toBeTruthy();
  });

  it('keeps the retained server preview when preview hold is active', async () => {
    const el = document.createElement('pp-nav');
    const preview = document.createElement('div');
    preview.className = 'pp-nav-fallback pp-nav-preview';
    preview.dataset.serverFallback = 'true';
    el.appendChild(preview);
    el.setAttribute('data-pp-preview-hold', 'true');
    el.setAttribute('data-nav', JSON.stringify([{name: 'Users', summary: '', children: null, operations: [], isNavOnly: false}]));
    document.body.appendChild(el);
    await el.updateComplete;

    expect(el.querySelector('[data-server-fallback="true"]')).toBe(preview);
    expect(el.querySelector('pp-slot')?.contains(preview)).toBe(true);
  });

  it('keeps contract anchors and the active version trigger as separate keyboard-focusable controls', async () => {
    document.body.dataset.ppServiceName = 'Users';
    document.body.dataset.ppOverviewLabel = 'API OVERVIEW';
    document.body.dataset.ppContracts = JSON.stringify(contractGroups);
    const el = document.createElement('pp-nav');
    el.setAttribute('data-nav', '[]');
    document.body.appendChild(el);
    await el.updateComplete;

    const active = el.querySelector('.contract-link[aria-current="page"]') as HTMLAnchorElement | null;
    const trigger = el.querySelector('.contract-version-trigger') as HTMLElement | null;
    expect(active?.querySelector('button, wa-button')).toBeNull();
    expect(active?.getAttribute('aria-current')).toBe('page');
    expect(trigger?.getAttribute('aria-label')).toBe('Select version for Users HTTP, current version v1');
    active?.focus();
    expect(document.activeElement).toBe(active);
    trigger?.focus();
    expect(document.activeElement).toBe(trigger);
    const list = active?.closest('ul');
    expect(list?.getAttribute('aria-labelledby')).toBeTruthy();
  });

  it('navigates to the exact selected contract version through wa-select', async () => {
    document.body.dataset.ppContracts = JSON.stringify(contractGroups);
    const el = document.createElement('pp-nav');
    el.setAttribute('data-nav', '[]');
    document.body.appendChild(el);
    await el.updateComplete;

    const menu = el.querySelector('.contract-version-dropdown');
    const olderVersion = menu?.querySelector('wa-dropdown-item') as (HTMLElement & {value: string}) | null;
    const expectedTarget = 'http://localhost:3000/v2/specs/users-http/index.html';
    expect(menu).toBeTruthy();
    expect(olderVersion).toBeTruthy();

    const navigationWindow = {location: {href: window.location.href}};
    try {
      vi.stubGlobal('window', navigationWindow);
      menu!.dispatchEvent(new CustomEvent('wa-select', {
        detail: {item: olderVersion},
        bubbles: true,
        composed: true,
      }));
    } finally {
      vi.unstubAllGlobals();
    }

    expect(navigationWindow.location.href).toBe(expectedTarget);
    expect(olderVersion?.getAttribute('value')).toBe(expectedTarget);
    expect(olderVersion?.getAttribute('aria-current')).toBeNull();
    expect(el.querySelector('.contract-link[aria-current="page"]')?.textContent).toContain('Users HTTP');
  });

  it('preserves legacy navigation classes and order for one contract', async () => {
    document.body.dataset.ppContracts = JSON.stringify([{role: 'http-api', label: 'HTTP API', contracts: [
      {id: 'users', label: 'Users', specKind: 'openapi', href: 'index.html', active: true},
    ]}]);
    const el = document.createElement('pp-nav');
    el.setAttribute('data-pages', JSON.stringify([{title: 'Guide', slug: 'guide', href: 'guide.html'}]));
    el.setAttribute('data-nav', JSON.stringify([{name: 'Users', summary: '', children: null, operations: [], isNavOnly: false}]));
    el.setAttribute('data-models', JSON.stringify([{name: 'Schemas', typeSlug: 'schemas', models: []}]));
    document.body.appendChild(el);
    await el.updateComplete;

    const children = Array.from(el.children ?? []);
    expect(children[0]?.classList.contains('nav-home')).toBe(true);
    expect(children.slice(1).map((child) => child.className).filter(Boolean)).toEqual([
      'nav-section nav-pages-section',
      'nav-filter',
      'nav-section nav-operations-section',
      'nav-section nav-models-section',
    ]);
    expect(el.querySelector('.contract-navigation')).toBeNull();
  });

  it('renders only sanitized contract versions with one deterministic current item', async () => {
    document.body.dataset.ppContracts = JSON.stringify([{
      role: 'http-api',
      label: 'HTTP API',
      contracts: [{
        id: 'http',
        label: 'HTTP',
        specKind: 'openapi',
        href: 'index.html',
        active: true,
        currentVersion: 'v1',
        versions: [
          null,
          4,
          {label: '', href: 'bad.html'},
          {label: 'v3', href: 'v3.html', active: 'true'},
          {label: 'v2', href: 'v2.html', active: true},
          {label: 'v1', href: 'v1.html', active: true},
        ],
      }],
    }, {
      role: 'events',
      label: 'Events',
      contracts: [{id: 'events', label: 'Events', specKind: 'asyncapi', href: 'events.html'}],
    }]);

    const el = document.createElement('pp-nav');
    el.setAttribute('data-nav', '[]');
    document.body.appendChild(el);
    await el.updateComplete;

    const trigger = el.querySelector('.contract-version-trigger');
    const items = Array.from(el.querySelectorAll('.contract-version-dropdown wa-dropdown-item') ?? []);
    expect(trigger?.textContent?.trim()).toBe('v2');
    expect(items.map((item) => item.textContent?.trim())).toEqual(['v3', 'v2', 'v1']);
    expect(items.filter((item) => item.getAttribute('aria-current') === 'page')).toHaveLength(1);
    expect(items[1]?.getAttribute('aria-current')).toBe('page');
  });

  it('agrees with the header consumer when invalid contracts sanitize multi mode down to one', async () => {
    document.body.dataset.ppContracts = JSON.stringify([{
      role: 'http-api',
      label: 'HTTP API',
      contracts: [
        {id: 'http', label: 'HTTP', specKind: 'openapi', href: 'index.html', active: true},
        {id: '', label: 'Broken', specKind: 'asyncapi', href: 'events.html'},
      ],
    }]);
    const el = document.createElement('pp-nav');
    el.setAttribute('data-nav', '[]');
    document.body.appendChild(el);
    await el.updateComplete;

    expect(el.querySelector('.contract-navigation')).toBeNull();
    expect(el.querySelector('.nav-home')).toBeTruthy();
  });

  it('styles contract navigation only with the existing theme custom properties', () => {
    const source = readFileSync(resolve(__dirname, '../src/components/nav/nav.css'), 'utf8');
    expect(source).toContain('var(--primary-color)');
    expect(source).toContain('var(--background-color)');
    expect(source).toContain('var(--font-color)');
    expect(source).toContain('var(--global-padding)');
    expect(source).not.toMatch(/#[0-9a-f]{3,8}\b|rgba?\(|hsla?\(/i);
  });
});
