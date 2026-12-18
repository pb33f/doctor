// Copyright 2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io
// SPDX-License-Identifier: Apache-2.0

// @vitest-environment node
// Use one implementation of Request, FormData, Blob and File for wire-level tests.
import {describe, expect, it, vi} from 'vitest';
import {indentJSON} from '../src/utils/indent-json.js';
import {buildRequest, requestURL, type Operation} from '../src/components/try-it/request.js';
import {byteSize, readReply, responseMedia} from '../src/components/try-it/response.js';

vi.stubGlobal('location', {origin: 'https://docs.example.org'});

const array = '{"type":"array","items":{"type":"string"}}';
const list: Operation = {
  id: 'listParcels', path: '/depots/{id}/parcels', basePath: '/v1/', method: 'GET',
  parameters: [
    {in: 'path', name: 'id', required: true},
    {in: 'query', name: 'id', schema: array},
    {in: 'query', name: 'page'},
    {in: 'header', name: 'If-Match'},
  ],
};

function build(op: Operation, data: FormData) {
  return buildRequest(op, op.bodies?.[0], data, {}, new AbortController().signal);
}

describe('Try It response schemas', () => {
  it('uses the most specific status and media range, including explicit empty responses', () => {
    const op = {...list, responses: [
      {status: 'default', content: [{mediaType: '*/*'}]},
      {status: '4XX', content: [{mediaType: 'application/problem+json'}]},
      {status: '404', content: [{mediaType: 'text/*'}, {mediaType: 'text/plain'}]},
      {status: '204'},
    ]};
    expect(responseMedia(op, '404', 'TEXT/PLAIN; charset=utf-8')?.mediaType).toBe('text/plain');
    expect(responseMedia(op, '404', 'text/html')?.mediaType).toBe('text/*');
    expect(responseMedia(op, '404', 'application/problem+json')).toBeUndefined();
    expect(responseMedia(op, '422', 'application/problem+json')?.mediaType).toBe('application/problem+json');
    expect(responseMedia(op, '204', 'application/json')).toBeUndefined();
    expect(responseMedia(op, '500', 'application/json')?.mediaType).toBe('*/*');
    expect(responseMedia(op, '500', '')).toBeUndefined();
  });
});

describe('Try It requests', () => {
  it('uses a same-origin destination, omits credentials and keeps like-named fields separate', () => {
    const data = new FormData();
    data.set('path:id', 'a #1');
    data.set('query:id', 'A + B\nC&d');
    data.set('query:page', '');
    data.set('header:If-Match', '"a1"');
    const req = build(list, data);
    expect(req.url).toBe(location.origin + '/v1/depots/a%20%231/parcels?id=A+%2B+B&id=C%26d');
    expect(req.headers.get('if-match')).toBe('"a1"');
    expect([req.credentials, req.redirect, req.cache, req.mode]).toEqual(['omit', 'error', 'no-store', 'same-origin']);
    expect(requestURL(list, data, {basePath: '/proxy'})).toBe(req.url.replace('/v1/', '/proxy/'));
  });

  it.each([['form', ','], ['spaceDelimited', ' '], ['pipeDelimited', '|']])(
    'serializes %s query arrays', (style, delimiter) => {
      const data = new FormData();
      data.set('query:tags', 'a\nb');
      const op = {...list, path: '/', parameters: [
        {in: 'query' as const, name: 'tags', schema: array, style, explode: false},
      ]};
      expect(new URL(build(op, data).url).searchParams.getAll('tags')).toEqual(['a' + delimiter + 'b']);
    });

  it('retains exact JSON numbers, punctuation in strings and duplicate keys when formatting', () => {
    const raw = `{"id":912345678912345678,"rows":[{ "a": "x, } : \\" y" },{}],"id":1.10e+10}`;
    expect(indentJSON(raw)).toBe([
      '{', '  "id": 912345678912345678,', '  "rows": [', '    {', '      "a": "x, } : \\" y"',
      '    },', '    {}', '  ],', '  "id": 1.10e+10', '}',
    ].join('\n'));
    expect(indentJSON('[{ \n },[  ],"[  ]"]')).toBe('[\n  {},\n  [],\n  "[  ]"\n]');
    expect(() => indentJSON('{oops')).toThrow();
  });

  it.each([['deepObject', 'filter[ready]'], ['form', 'ready']])('serializes %s objects', (style, key) => {
    const data = new FormData();
    const op = {...list, path: '/', parameters: [
      {in: 'query' as const, name: 'filter', style, schema: '{"type":"object"}'},
    ]};
    data.set('query:filter', '{"ready":true,"limit":5}');
    expect(new URL(build(op, data).url).searchParams.get(key)).toBe('true');
    data.set('query:filter', '{"ready":912345678912345678}');
    expect(new URL(build(op, data).url).searchParams.get(key)).toBe('912345678912345678');
    data.set('query:filter', '{"ready":{"x":true}}');
    expect(() => build(op, data)).toThrow('flat JSON');
  });

  it('rejects unfilled parameters and invalid destinations', () => {
    const data = new FormData();
    expect(() => build(list, data)).toThrow('id');
    data.set('path:id', '..');
    expect(() => build(list, data)).toThrow('segment');
    for (const path of ['https://api.example.org/other', '//api.example.org', '/v1/%2e%2e/other', '/x?y', '/{other}']) {
      expect(() => build({...list, basePath: '', path, parameters: []}, data)).toThrow();
    }
  });

  it('checks JSON syntax and sends the exact text with the selected representation', async () => {
    const op = {id: 'create', method: 'POST', path: '/parcels', accept: 'application/json',
      bodyRequired: true, bodies: [{mediaType: 'application/merge-patch+json'}]};
    const data = new FormData();
    expect(() => build(op, data)).toThrow('body');
    data.set('body', '{bad}');
    expect(() => build(op, data)).toThrow('JSON');
    data.set('body', '{"tracking": 912345678912345678}');
    const request = build(op, data);
    expect(request.headers.get('Content-Type')).toBe(op.bodies[0].mediaType);
    expect(request.headers.get('Accept')).toBe(op.accept);
    expect(await request.text()).toBe(data.get('body'));
  });

  it('sends metadata and files with the browser-selected multipart boundary and content types', async () => {
    const op: Operation = {
      id: 'upload', path: '/parcels', method: 'POST', accept: 'application/json', bodyRequired: true,
      parameters: ['Content-Type', 'ACCEPT', 'authorization'].map(name => ({in: 'header', name, required: true})),
      bodies: [{mediaType: 'Multipart/Form-Data; charset=utf-8', formSchema: JSON.stringify({
        required: ['meta', 'photo'],
        properties: {
          meta: {type: ['null', 'object']},
          photo: {type: 'string', format: 'binary'},
          labels: {type: ['array', 'null'], items: {type: 'string'}},
        },
      })}],
    };
    const data = new FormData();
    data.set('header:Content-Type', 'multipart/form-data');
    data.set('header:ACCEPT', 'text/plain');
    const metadata = '{"parcel":{"id":9007199254740993},"weight":1.10}';
    data.set('form:meta', metadata);
    expect(() => build(op, data)).toThrow('photo');
    const bytes = new Uint8Array([0, 255, 1, 42]);
    data.set('form:photo', new File([bytes], 'label.png', {type: 'image/png'}));
    data.set('form:labels', 'new\nscanned');
    const request = build(op, data);
    expect(request.headers.get('content-type')).toMatch(/^multipart\/form-data; boundary=.+/);
    expect(request.headers.get('accept')).toBe('application/json');
    expect(request.headers.has('authorization')).toBe(false);
    const form = await request.formData();
    const meta = form.get('meta') as File;
    expect(meta.type).toBe('application/json');
    expect(await meta.text()).toBe(metadata);
    const photo = form.get('photo') as File;
    expect(photo.name).toBe('label.png');
    expect(photo.type).toBe('image/png');
    expect(new Uint8Array(await photo.arrayBuffer())).toEqual(bytes);
    expect(form.getAll('labels')).toEqual(['new', 'scanned']);

    for (const invalid of ['{', 'null', '[]', '42']) {
      data.set('form:meta', invalid);
      expect(() => build(op, data)).toThrow('JSON object for meta');
    }
  });

  it('never sends a string body as multipart when fields are missing', () => {
    const op = {id: 'upload', path: '/files', method: 'POST', bodies: [{mediaType: 'multipart/form-data'}]};
    const data = new FormData();
    const empty = build(op, data);
    expect(empty.body).toBeNull();
    expect(empty.headers.has('content-type')).toBe(false);
    expect(() => build({...op, bodyRequired: true}, data)).toThrow('named fields');
    data.set('body', 'text');
    expect(() => build(op, data)).toThrow('named fields');
  });

  it('sends file bytes unchanged under the documented request media type', async () => {
    const op = {id: 'upload', path: '/files', method: 'PUT', bodies: [{mediaType: 'image/png'}]};
    const bytes = new Uint8Array([0, 255, 1, 42]);
    const data = new FormData();
    data.set('body', new File([bytes], 'photo.png'));
    const request = build(op, data);
    expect(request.headers.get('content-type')).toBe('image/png');
    expect(new Uint8Array(await request.arrayBuffer())).toEqual(bytes);
  });

  it('keeps a GraphQL document editable and sends its literal text', async () => {
    const mediaType = 'application/graphql';
    const op = {id: 'query', method: 'POST', path: '/query', bodies: [{mediaType, schemaJson: '{"type":"string"}'}]};
    const data = new FormData();
    data.set('body', 'query { ok }');
    expect(await build(op, data).text()).toBe('query { ok }');
  });

  it('sends a raw URL-encoded body when the schema names no fields', async () => {
    const mediaType = 'application/x-www-form-urlencoded';
    const op = {id: 'tag', method: 'PUT', path: '/parcels', bodies: [{mediaType, formSchema: '{}'}]};
    const data = new FormData();
    data.set('body', 'labels=one&labels=two');
    const request = build(op, data);
    expect(request.headers.get('content-type')).toBe(mediaType);
    expect(await request.text()).toBe('labels=one&labels=two');
  });

  it('encodes repeated form entries and omits empty optional bodies', async () => {
    const formSchema = JSON.stringify({required: ['note'], properties: {tags: {type: 'array'}, note: {type: 'string'}}});
    const op = {id: 'tag', method: 'PUT', path: '/parcels', bodies: [{mediaType: 'application/x-www-form-urlencoded', formSchema}]};
    const data = new FormData();
    expect(build(op, data).body).toBeNull();
    data.set('form:tags', '1\n2');
    expect(() => build(op, data)).toThrow('note');
    data.set('form:note', 'A & B');
    expect(await build(op, data).text()).toBe('tags=1&tags=2&note=A+%26+B');
  });
});

describe('Try It responses', () => {
  it('retains an empty response and a complete binary file', async () => {
    const empty = await readReply(new Response(null, {status: 204}), 0, vi.fn());
    expect(empty).toMatchObject({status: 204, size: 0, text: ''});
    const emptyFile = await readReply(new Response(new Uint8Array(), {
      headers: {'content-type': 'application/octet-stream'},
    }), 0, vi.fn());
    expect(emptyFile.binary).toBeUndefined();
    const file = await readReply(new Response(new Uint8Array([1, 255]), {
      headers: {'content-type': 'application/octet-stream'},
    }), 0, vi.fn());
    expect(file.binary?.size).toBe(2);
    expect(file.text).toBe('');
  });

  it('shows live events without splitting a UTF-8 character', async () => {
    const data = new TextEncoder().encode('data: café\n\n');
    const response = new Response(new ReadableStream({
      start(stream) {
        stream.enqueue(data.slice(0, 10));
        stream.enqueue(data.slice(10));
        stream.close();
      },
    }), {headers: {'Content-Type': 'text/event-stream; charset=UTF-8'}});
    const update = vi.fn();
    const result = await readReply(response, 0, update);
    expect(update).toHaveBeenCalledWith(expect.objectContaining({mediaType: 'text/event-stream'}));
    expect(result).toMatchObject({text: 'data: café\n\n', size: data.length});
    expect(byteSize(result.size)).toBe('13 B');
  });

  it('flushes a burst even when the event stream stays open and stops it on abort', async () => {
    vi.useFakeTimers();
    const abort = new AbortController();
    try {
      const cancel = vi.fn();
      const update = vi.fn();
      const response = new Response(new ReadableStream({
        start(controller) {
          controller.enqueue(new TextEncoder().encode('data: one\n\n'));
          controller.enqueue(new TextEncoder().encode('data: two\n\n'));
        }, cancel,
      }), {headers: {'content-type': 'text/event-stream'}});
      const pending = readReply(response, 0, update, abort.signal);
      await vi.advanceTimersByTimeAsync(100);
      expect(update).toHaveBeenLastCalledWith(expect.objectContaining({text: 'data: one\n\ndata: two\n\n'}));
      abort.abort();
      await pending;
      expect(cancel).toHaveBeenCalledOnce();
    } finally {
      abort.abort();
      vi.useRealTimers();
    }
  });

  it('cancels a long response and marks its preview incomplete', async () => {
    const cancel = vi.fn();
    const response = new Response(new ReadableStream({
      start(stream) { stream.enqueue(new Uint8Array(1024 * 1024 + 1)); }, cancel,
    }));
    const result = await readReply(response, 0, vi.fn());
    expect(cancel).toHaveBeenCalledOnce();
    expect(result.truncated).toBe(true);
    expect(byteSize(result.size)).toBe('1.0 MB');
    expect(result.binary).toBeUndefined();
  });
});
