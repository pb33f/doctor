// Copyright 2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io
// SPDX-License-Identifier: Apache-2.0

import {transferableAbortController} from 'node:util';
import {afterEach, beforeAll, describe, expect, it, vi} from 'vitest';
import '../src/components/try-it/try-it.js';
import {preloadSchemaReferences, resetRegistry, setSchemaRegistryEntries, seedCachedSchemaModels} from '../src/utils/schema-registry.js';
import type {PpTryIt} from '../src/components/try-it/try-it.js';
import type {Operation, TryItOptions} from '../src/components/try-it/request.js';

const op: Operation = {
  id: 'changeDepot', method: 'PATCH', path: '/depots/{id}',
  parameters: [
    {name: 'id', in: 'path', required: true},
    {name: 'notify', in: 'query', schema: '{"type":"boolean","default":false}'},
  ],
  bodies: [{mediaType: 'application/json', examples: {first: '{"name":"A"}', second: '{"name":"B"}'}}],
};

beforeAll(() => {
  // jsdom lacks native dialog methods.
  HTMLDialogElement.prototype.showModal = function () { this.open = true; };
  HTMLDialogElement.prototype.close = function () { this.open = false; };
});

afterEach(() => {
  document.body.replaceChildren();
  delete window.printingPressTryIt;
  resetRegistry();
  vi.unstubAllGlobals();
});

async function mount(options: TryItOptions, operation = op) {
  // Node's Request accepts only native AbortSignals, not jsdom's implementation.
  vi.stubGlobal('AbortController', transferableAbortController().constructor);
  window.printingPressTryIt = options;
  const el = document.createElement('pp-try-it') as PpTryIt;
  el.dataset.operation = JSON.stringify(operation);
  document.body.append(el);
  await el.updateComplete;
  return el;
}

async function open(options: TryItOptions, operation = op) {
  const el = await mount(options, operation);
  el.querySelector<HTMLButtonElement>('.launch')!.click();
  await vi.waitFor(() => expect(el.querySelector('dialog[open] fieldset')).toBeTruthy());
  return el;
}

describe('Try It editor', () => {
  it('keeps help and examples separate from request values and the live response', async () => {
    const execute = vi.fn(async (_req: Request) => new Response('{"name":"Live"}', {
      headers: {'Content-Type': 'application/json'},
    }));
    const el = await open({execute}, {
      id: 'listDepots', summary: 'List depots', path: '/depots', method: 'GET',
      accept: 'application/json', example: {status: '200', json: '{"name":"Sample"}'},
      parameters: [
        {in: 'query', name: 'cursor', description: 'Paste `nextCursor` here. <b>First page</b>',
          schema: '{"type":"string","example":"ab7cde"}'},
        {in: 'query', name: 'limit', schema: '{"type":"integer","default":20}'},
      ],
    });
    expect(el.querySelector('.heading')?.textContent).toBe('List depots');
    expect(el.querySelector('.reply-pane h2')?.textContent).toBe('Example response');
    expect(el.querySelector('.example')?.textContent).toContain('Sample');
    expect(el.querySelector('.stats')).toBeNull();
    expect(el.querySelector<HTMLInputElement>('[name="query:cursor"]')!.placeholder).toBe('Optional');
    expect(el.querySelector<HTMLInputElement>('[name="query:limit"]')!.placeholder).toBe('Default (20)');
    const help = el.querySelector('details')!;
    expect(help.open).toBe(false);
    help.querySelector('summary')!.click();
    expect(help.open).toBe(true);
    expect(help.querySelector('code')?.textContent).toBe('nextCursor');
    expect(help.querySelector('b')).toBeNull();
    expect(help.textContent).toContain('ab7cde');
    expect(execute).not.toHaveBeenCalled();
    el.querySelector<HTMLButtonElement>('.send')!.click();
    await vi.waitFor(() => expect(el.querySelector('.result')?.textContent).toContain('Live'));
    expect(execute.mock.calls[0][0].url).toBe(location.origin + '/depots');
    expect(el.querySelector('.example')).toBeNull();
    expect(el.querySelector('.reply-pane h2')?.textContent).toBe('Response');
  });

  it('follows the selected request, example and live error without sending the preview', async () => {
    const ref = (name: string) => ({name, slug: name.toLowerCase(), typeSlug: 'schemas', componentType: 'schemas'});
    const nested = {...ref('Depot_Code'), slug: 'depot-code-2'};
    setSchemaRegistryEntries({
      'schemas/Depot_Code': {...nested, href: 'models/schemas/depot-code-2.html', pageDataBase: 'data/depot-code-2'},
    });
    seedCachedSchemaModels({
      'schemas/Problem': {...ref('Problem'), description: 'Invalid shipment.', schemaJson: JSON.stringify({
        type: 'object', required: ['detail'], properties: {detail: {type: 'string'}, code: {$ref: '#/components/schemas/Depot_Code'}},
      })},
    });
    const execute = vi.fn(async () => new Response('{"detail":"Unknown code"}', {
      status: 400, headers: {'Content-Type': 'application/problem+json; charset=utf-8'},
    }));
    const el = await open({execute}, {
      id: 'register', path: '/depots', method: 'POST',
      bodies: [
        {mediaType: 'application/json', itemsRef: ref('Depot'), mock: '[]'},
        {mediaType: 'text/plain', schemaJson: '{"type":"string","minLength":2}', mock: 'test'},
      ],
      accept: 'application/json', example: {status: '201', json: '{}'},
      responses: [
        {status: '201', content: [{mediaType: 'application/json', schemaRef: ref('Receipt')}]},
        {status: '400', content: [{mediaType: 'application/problem+json', schemaRef: ref('Problem')}]},
      ],
    });
    const model = () => el.querySelector<HTMLAnchorElement>('.reply-pane pp-try-schema a');
    expect(el.querySelector('.request .model')?.textContent?.trim()).toBe('Array<Depot>');
    expect(model()?.href).toMatch(/models\/schemas\/receipt\.html$/);
    expect(model()?.target).toBe('_blank');
    const select = el.querySelector<HTMLSelectElement>('select[aria-label="Content type"]')!;
    select.selectedIndex = 1;
    select.dispatchEvent(new Event('change'));
    await el.updateComplete;
    const popup = el.querySelector<HTMLElement>('.request pp-try-schema [popover]')!;
    popup.dispatchEvent(Object.assign(new Event('beforetoggle'), {newState: 'open'}));
    await vi.waitFor(() => expect(popup.querySelector('pp-schema-properties')?.textContent).toContain('minLength'));
    expect(execute).not.toHaveBeenCalled();
    el.querySelector<HTMLButtonElement>('.send')!.click();
    await vi.waitFor(() => expect(model()?.href).toMatch(/models\/schemas\/problem\.html$/));
    expect(el.querySelector('.reply-pane .model')?.textContent).not.toContain('Receipt');
    const problem = el.querySelector<HTMLElement>('.reply-pane pp-try-schema [popover]')!;
    problem.dispatchEvent(Object.assign(new Event('beforetoggle'), {newState: 'open'}));
    await vi.waitFor(() => expect(problem.querySelector('.prop-name.required')?.textContent).toBe('detail'));
    expect(problem.textContent).toContain('Invalid shipment.');
    expect(problem.querySelector<HTMLAnchorElement>('.ref-type-link')?.href).toMatch(/depot-code-2\.html$/);
    expect(problem.querySelector('.ref-type-link')?.getAttribute('target')).toBe('_blank');
    expect(execute).toHaveBeenCalledOnce();
  });

  it('loads composition ancestors without following unrelated field references', async () => {
    const entry = (name: string) => ({
      componentType: 'schemas', name, slug: name.toLowerCase(), typeSlug: 'schemas',
      href: 'models/schemas/' + name.toLowerCase() + '.html', pageDataBase: 'data/' + name,
    });
    setSchemaRegistryEntries({'schemas/Base': entry('Base'), 'schemas/Depot': entry('Depot')});
    const fetch = vi.fn(async () => new Response(JSON.stringify({model: {
      ...entry('Base'), schemaJson: '{"properties":{"depot":{"$ref":"#/components/schemas/Depot"}}}',
    }})));
    vi.stubGlobal('fetch', fetch);
    document.body.dataset.ppAssetMode = 'served';
    try {
      await preloadSchemaReferences({allOf: [{$ref: '#/components/schemas/Base'}]}, new Set(), 'composition');
      expect(fetch).toHaveBeenCalledExactlyOnceWith('data/Base.json');
    } finally {
      delete document.body.dataset.ppAssetMode;
    }
  });

  it('sets visibility before page navigation connects, even for unavailable operations', () => {
    for (const [protocol, allowed, hidden] of [['file:', true, true], ['https:', false, true], ['https:', true, false]] as const) {
      vi.stubGlobal('location', {protocol});
      window.printingPressTryIt = {canExecute: () => allowed};
      const el = document.createElement('pp-try-it');
      el.dataset.operation = JSON.stringify(op);
      document.body.append(el);
      expect(el.hidden).toBe(hidden);
      el.remove();
    }
  });

  it('starts just one session when launched twice before the dialog opens', async () => {
    const choices = vi.fn(() => [{label: 'North', value: '42'}]);
    const el = await mount({choices}, {...op, parameters: [op.parameters![0]]});
    const launch = el.querySelector<HTMLButtonElement>('.launch')!;
    launch.click();
    launch.click();
    await vi.waitFor(() => expect(el.querySelector('dialog[open] select')?.value).toBe('42'));
    expect(choices).toHaveBeenCalledTimes(1);
    el.querySelector<HTMLButtonElement>('.close')!.click();
    await el.updateComplete;
    launch.click();
    await vi.waitFor(() => expect(choices).toHaveBeenCalledTimes(2));
  });

  it('shows object examples as JSON and skips null enum members without losing the string "null"', async () => {
    const el = await open({}, {id: 'list', path: '/parcels', method: 'GET', parameters: [
      {name: 'filter', in: 'query', description: 'Match by bay', schema: '{"type":"object","example":{"bay":3}}'},
      {name: 'rows', in: 'query', schema: '{"type":"array","example":[{"id":1},{"id":2}]}'},
      {name: 'tags', in: 'query', schema: '{"type":"array"}', example: '[{"tag":"a"},{"tag":"b"}]'},
      {name: 'status', in: 'query', schema: '{"type":["string","null"],"enum":["active",null]}'},
      {name: 'mode', in: 'query', schema: '{"type":"string","enum":["null",null]}'},
    ]});
    expect(el.querySelector('.example-value code')?.textContent).toBe('{"bay":3}');
    expect([...el.querySelectorAll('textarea')].map(input => input.placeholder)).toEqual([
      '{"bay":3}', '{"id":1}\n{"id":2}', '{"tag":"a"}\n{"tag":"b"}',
    ]);
    const [status, mode] = el.querySelectorAll('select');
    expect([...status.options].map(option => option.value)).toEqual(['', 'active']);
    expect([...mode.options].map(option => option.value)).toEqual(['', 'null']);
    expect(el.querySelector('.target code')?.textContent).toBe(location.origin + '/parcels');
  });

  it('keeps multipart object examples and array file controls intact after form projection', async () => {
    const el = await open({}, {id: 'upload', path: '/parcels', method: 'POST', bodies: [{
      mediaType: 'multipart/form-data', formSchema: JSON.stringify({properties: {
        metadata: {type: 'object', example: {bay: 3, fragile: true}},
        photos: {type: 'array', items: {type: 'string', format: 'binary'}},
        name: {type: 'string', minLength: 2, maxLength: 8},
        count: {type: 'integer', minimum: 0, maximum: 15},
      }}),
    }]});
    expect(el.querySelector('[name="form:metadata"]')).toHaveProperty('placeholder', '{"bay":3,"fragile":true}');
    expect(el.querySelector('input[type="file"][multiple][name="form:photos"]')).not.toBeNull();
    expect(el.querySelector('[name="form:name"]')).toMatchObject({minLength: 2, maxLength: 8});
    expect(el.querySelector('[name="form:count"]')).toMatchObject({min: '0', max: '15'});
  });

  it('allows the host to exclude operations without resolving any inputs', async () => {
    const choices = vi.fn();
    const el = await mount({canExecute: current => current.id !== op.id, choices});
    expect(el.querySelector('button')).toBeNull();
    expect(el.hidden).toBe(true);
    expect(choices).not.toHaveBeenCalled();
  });

  it('keeps edits when a selection ends outside and dismisses on a backdrop press', async () => {
    const el = await open({});
    const editor = el.querySelector('textarea')!;
    editor.value = '{"name":"Updated"}';
    const dialog = el.querySelector('dialog')!;
    editor.dispatchEvent(new Event('pointerdown', {bubbles: true}));
    dialog.click();
    await el.updateComplete;
    expect(el.querySelector('dialog[open] textarea')).toHaveProperty('value', editor.value);
    dialog.dispatchEvent(new Event('pointerdown', {bubbles: true}));
    dialog.click();
    await el.updateComplete;
    expect(el.querySelector('dialog')).toBeNull();
  });

  it('offers file inputs for binary media and honours an explicit binary string schema', async () => {
    const el = await open({}, {...op, bodyRequired: true, bodies: [
      {mediaType: 'image/png'}, {mediaType: 'application/pdf'}, {mediaType: 'application/zip'},
      {mediaType: 'text/plain', schemaJson: '{"type":"string","format":"binary"}'},
      {mediaType: 'text/plain; charset=utf-8', examples: {numbers: '[1,2,3]'}},
    ]});
    const select = el.querySelector<HTMLSelectElement>('select[aria-label="Content type"]')!;
    for (let index = 0; index < select.options.length; index++) {
      select.selectedIndex = index;
      select.dispatchEvent(new Event('change'));
      await el.updateComplete;
      if (index < 4) {
        expect(el.querySelector('input[type=file][name=body]')).toHaveProperty('required', true);
        expect(el.querySelector('textarea[name=body]')).toBeNull();
      } else {
        expect(el.querySelector('textarea[name=body]')).toHaveProperty('value', '[1,2,3]');
      }
    }
  });

  it('offers the JSON field for multipart objects and marks other form objects unsupported', async () => {
    const formSchema = '{"properties":{"meta":{"type":["object","null"]},"file":{"type":"string","format":"binary"}}}';
    const el = await open({}, {id: 'upload', path: '/files', method: 'POST', bodies: [
      {mediaType: 'multipart/form-data', formSchema},
      {mediaType: 'application/x-www-form-urlencoded', formSchema: '{"properties":{"meta":{"type":"object"}}}'},
    ]});
    expect(el.querySelector('textarea[name="form:meta"]')).not.toBeNull();
    expect(el.querySelector('input[type=file][name="form:file"]')).not.toBeNull();
    const select = el.querySelector<HTMLSelectElement>('select[aria-label="Content type"]')!;
    select.selectedIndex = 1;
    select.dispatchEvent(new Event('change'));
    await el.updateComplete;
    expect(el.querySelector('textarea[name="form:meta"]')).toBeNull();
    expect(el.querySelector('form')?.textContent).toContain('Object values are unsupported');
  });

  it('omits reserved header controls and explains multipart bodies without fields', async () => {
    const choices = vi.fn();
    const execute = vi.fn();
    const el = await open({choices, execute}, {
      id: 'upload', method: 'POST', path: '/files', bodyRequired: true,
      parameters: ['Authorization', 'Content-Type', 'accept'].map(name => ({in: 'header', name, required: true})),
      bodies: [{mediaType: 'multipart/form-data'}],
    });
    expect(choices).not.toHaveBeenCalled();
    expect(el.querySelector('form [name]')).toBeNull();
    expect(el.querySelector('form [role=status]')?.textContent).toContain('named fields');
    el.querySelector<HTMLButtonElement>('.send')!.click();
    await el.updateComplete;
    expect(execute).not.toHaveBeenCalled();
  });

  it('edits and serializes nullable arrays, object parameters and booleans', async () => {
    const el = await open({}, {id: 'find', path: '/parcels', method: 'GET', parameters: [
      {name: 'ids', in: 'query', schema: '{"type":["array","null"]}', example: '[9007199254740993,2]'},
      {name: 'meta', in: 'query', schema: '{"type":["null","object"]}'},
      {name: 'fragile', in: 'query', schema: '{"type":["boolean","null"]}'},
    ]});
    const ids = el.querySelector<HTMLTextAreaElement>('textarea[name="query:ids"]')!;
    expect(ids.placeholder).toBe('9007199254740993\n2');
    ids.value = ids.placeholder;
    const meta = el.querySelector<HTMLTextAreaElement>('textarea[name="query:meta"]')!;
    meta.value = '{"name":"sample"}';
    const fragile = el.querySelector<HTMLSelectElement>('select[name="query:fragile"]')!;
    fragile.value = 'true';
    fragile.dispatchEvent(new Event('input', {bubbles: true}));
    await el.updateComplete;
    expect(el.querySelector('.target code')?.textContent).toBe(location.origin + '/parcels?ids=9007199254740993&ids=2&name=sample&fragile=true');
  });

  it('uses the editor preview for the actual call only after Send and displays a problem response', async () => {
    const execute = vi.fn(async (_req: Request) => new Response('{"detail":"Check the depot"}', {
      status: 422, headers: {'Content-Type': 'application/problem+json', 'x-id': 'test-id'},
    }));
    const el = await open({
      credentials: 'same-origin',
      choices: p => p.name === 'id' ? [{value: '42', label: 'North yard'}] : undefined,
      prepareRequest: req => req.headers.set('X-Client', 'docs'),
      execute,
    });
    expect(el.querySelector('.target code')?.textContent).toBe(location.origin + '/depots/42');
    const select = el.querySelector<HTMLSelectElement>('[aria-label="Body example"]')!;
    select.value = 'second';
    select.dispatchEvent(new Event('change'));
    expect(execute).not.toHaveBeenCalled();
    el.querySelector<HTMLButtonElement>('.send')!.click();
    await vi.waitFor(() => expect(el.querySelector('.stats')?.textContent).toContain('422'));
    const request = execute.mock.calls[0][0];
    expect(request.credentials).toBe('same-origin');
    expect(request.headers.get('x-client')).toBe('docs');
    expect(request.url).toBe(el.querySelector('.target code')!.textContent);
    expect(await request.text()).toBe('{"name":"B"}');
    expect(el.querySelector('pp-code-viewer')?.textContent).toContain('Check the depot');
    el.querySelectorAll<HTMLButtonElement>('.result button')[1].click();
    await el.updateComplete;
    expect(el.querySelector('dl')?.textContent).toContain('test-id');
    const notify = el.querySelector<HTMLSelectElement>('[name="query:notify"]')!;
    notify.value = 'true';
    notify.dispatchEvent(new Event('input', {bubbles: true}));
    await el.updateComplete;
    expect(el.querySelector('.target code')?.textContent).toContain('?notify=true');
    expect(el.querySelector('.result')).toBeNull();
    el.querySelector<HTMLButtonElement>('.bar button')!.click();
    await el.updateComplete;
    expect(el.querySelector('textarea')?.value).toBe('{"name":"A"}');
    expect(el.querySelector('dl')).toBeNull();
  });

  it('requires an explicit choice when several are available and blocks invalid JSON', async () => {
    const execute = vi.fn();
    const el = await open({execute, choices: p => p.name === 'id' ?
      [{value: '1', label: 'North'}, {value: '2', label: 'South'}] : undefined});
    const id = el.querySelector<HTMLSelectElement>('select')!;
    expect(id.value).toBe('');
    expect(id.parentElement?.classList.contains('picker')).toBe(true);
    const copy = el.querySelector<HTMLButtonElement>('[aria-label="Copy URL"]')!;
    expect(copy.disabled).toBe(true);
    const send = el.querySelector<HTMLButtonElement>('.send')!;
    send.click();
    await el.updateComplete;
    expect(execute).not.toHaveBeenCalled();
    id.value = '2';
    id.dispatchEvent(new Event('input', {bubbles: true}));
    await el.updateComplete;
    expect(copy.disabled).toBe(false);
    el.querySelector('textarea')!.value = '{';
    send.click();
    await el.updateComplete;
    expect(execute).not.toHaveBeenCalled();
    expect(el.querySelector('[role=alert]')?.textContent).toContain('JSON syntax');
  });

  it('preserves adjacent int64 choices and defaults in the preview and the outgoing request', async () => {
    const execute = vi.fn(async (_request: Request) => new Response(null, {status: 204}));
    const el = await open({execute}, {
      id: 'lookUp', method: 'GET', path: '/depots/{id}',
      parameters: [
        {in: 'path', name: 'id', required: true,
          schema: '{"type":"integer","format":"int64","enum":[912345678912345678,912345678912345679]}'},
        {in: 'query', name: 'since', required: true,
          schema: '{"type":"integer","format":"int64","default":912345678912345678}'},
      ],
    });
    const select = el.querySelector('select')!;
    expect(Array.from(select.options, option => option.value)).toEqual(['', '912345678912345678', '912345678912345679']);
    select.value = '912345678912345679';
    select.dispatchEvent(new Event('input', {bubbles: true}));
    await el.updateComplete;
    const url = location.origin + '/depots/912345678912345679?since=912345678912345678';
    expect(el.querySelector('.target code')?.textContent).toBe(url);
    el.querySelector<HTMLButtonElement>('.send')!.click();
    await vi.waitFor(() => expect(execute).toHaveBeenCalledOnce());
    expect(execute.mock.calls[0][0].url).toBe(url);
  });

  it('aborts the request and drops its result when closed', async () => {
    let finish!: (response: Response) => void;
    const fetch = vi.fn((_req: Request) => new Promise<Response>(resolve => { finish = resolve; }));
    // Web Awesome also fetches its icons. Only hold the API request open.
    vi.stubGlobal('fetch', (input: RequestInfo | URL) => input instanceof Request
      ? fetch(input) : Promise.resolve(new Response(null, {status: 404})));
    const el = await open({}, {id: 'depots', method: 'GET', path: '/depots'});
    el.querySelector<HTMLButtonElement>('.send')!.click();
    await vi.waitFor(() => expect(fetch).toHaveBeenCalledOnce());
    expect(fetch.mock.calls[0][0].url).toBe(location.origin + '/depots');
    el.querySelector<HTMLButtonElement>('.close')!.click();
    expect(fetch.mock.calls[0][0].signal.aborted).toBe(true);
    finish(new Response('stale'));
    await el.updateComplete;
    expect(el.querySelector('dialog')).toBeNull();
    expect(el.textContent).not.toContain('stale');
  });
});
