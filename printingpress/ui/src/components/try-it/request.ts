// Copyright 2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io
// SPDX-License-Identifier: Apache-2.0

import type {ComponentLinkData, MediaTypeData} from '../../utils/schema.js';

/** Request inputs compiled from a single OpenAPI operation. */
export interface Operation {
  id: string;
  summary?: string;
  method: string;
  path: string;
  basePath?: string;
  parameters?: Parameter[];
  bodies?: BodyChoice[];
  bodyRequired?: boolean;
  accept?: string;
  /** Documentation only. Never sent as part of the request. */
  example?: {status: string; json: string};
  responses?: {status: string; content?: TryMedia[]}[];
}

/** A named input with the serialization rules of its resolved parameter. */
export interface Parameter {
  name: string;
  in: 'path' | 'query' | 'header' | 'form';
  required?: boolean;
  description?: string;
  schema?: string;
  example?: string;
  style?: string;
  explode?: boolean;
  ref?: ComponentLinkData;
}

/** Enough of each representation to preview the documented schema on demand. */
export type TryMedia = Pick<MediaTypeData, 'mediaType' | 'schemaRef' | 'itemsRef'> & {schemaJson?: string};

/** One request representation, including only inline examples. */
export interface BodyChoice extends TryMedia {
  examples?: Record<string, string>;
  mock?: string;
  formSchema?: string;
}

/** A host-supplied value and its human-readable label. */
export interface Choice {
  label: string;
  value: string;
}

/** Optional site integration. The generator must also enable Try It. */
export interface TryItOptions {
  /** Override the API path prefix on this origin. */
  basePath?: string;
  /** Describe whose credentials the call will use. */
  context?: string;
  /** The browser omits credentials unless the host requests its own session. */
  credentials?: 'omit' | 'same-origin';
  /** Hide the action for operations the host does not offer. */
  canExecute?: (operation: Operation) => boolean;
  /** Resolve choices when the editor opens. Return undefined to use the schema. */
  choices?: (parameter: Parameter, operation: Operation, signal: AbortSignal) =>
    Promise<Choice[] | undefined> | Choice[] | undefined;
  /** Set application headers on the prepared request. */
  prepareRequest?: (request: Request, operation: Operation) => void | Promise<void>;
  /** Replace fetch while retaining status, headers, streaming and cancellation. */
  execute?: (request: Request, operation: Operation) => Promise<Response>;
}

declare global {
  interface Window {
    printingPressTryIt?: TryItOptions;
  }
}

/** The schema facets used by native form controls. */
export interface InputSchema {
  type?: string | string[];
  format?: string;
  items?: InputSchema;
  enum?: unknown[];
  description?: string;
  default?: unknown;
  example?: unknown;
  minimum?: string | number;
  maximum?: string | number;
  maxLength?: string | number;
  minLength?: string | number;
  properties?: Record<string, InputSchema>;
  required?: string[];
}

/** Use the same non-null OpenAPI 3.1 type for the control and its wire format. */
export function inputType(schema: InputSchema): string | undefined {
  return Array.isArray(schema.type) ? schema.type.find(type => type !== 'null') : schema.type;
}

/** The browser and the selected representations own these reserved OpenAPI headers. */
export function editableParameter(p: Parameter): boolean {
  return p.in !== 'header' || !/^(accept|authorization|content-type)$/i.test(p.name);
}

/** Stable field keys keep header, query, path and multipart names independent. */
export function fieldKey(p: Parameter): string {
  return `${p.in}:${p.name}`;
}

/** Native controls work in strings. Keep numeric lexemes, including int64
 * identifiers, intact before parsing schemas, examples and object parameters. */
export function parseInput<T = unknown>(source: string): T {
  const tokens = /"(?:[^"\\]|\\.)*"|-?(?:0|[1-9]\d*)(?:\.\d+)?(?:[eE][+-]?\d+)?/g;
  return JSON.parse(source.replace(tokens, value => {
    // Keep ordinary numbers numeric in structured examples. Preserve the exact
    // text of IDs and decimals that JavaScript would otherwise round or rewrite.
    if (value.startsWith('"') || String(Number(value)) === value) return value;
    return `"${value}"`;
  }));
}

/** Format native controls as text and show structured examples as editable JSON. */
export function fieldText(value: unknown): string {
  if (Array.isArray(value)) return value.map(itemText).join('\n');
  return itemText(value);
}

function itemText(value: unknown): string {
  return value !== null && typeof value === 'object' ? JSON.stringify(value) : String(value ?? '');
}

/** Preserve text examples while unwrapping JSON-encoded strings. */
export function exampleText(value: string, multiple = false): string {
  try {
    const parsed: unknown = parseInput(value);
    if (typeof parsed === 'string') return parsed;
    if (multiple && Array.isArray(parsed)) return fieldText(parsed);
  } catch { /* Plain text is already ready to edit. */ }
  return value;
}

/** Translate the flat properties of an encoded form into the same editor inputs. */
export function formFields(body?: BodyChoice): Parameter[] {
  if (!body?.formSchema) return [];
  const schema: InputSchema = parseInput(body.formSchema);
  return Object.entries(schema.properties ?? {}).map(([name, prop]) => ({
    name, in: 'form', required: schema.required?.includes(name), description: prop.description,
    schema: JSON.stringify(prop),
  }));
}

/** Return the first example or generated body without changing numeric literals. */
export function bodyExample(body?: BodyChoice, name?: string): string {
  if (!body) return '';
  const examples = body.examples ?? {};
  const raw = (name === undefined ? Object.values(examples)[0] : examples[name]) ?? body.mock ?? '';
  return isJSON(body.mediaType) ? raw : exampleText(raw);
}

/** Recognize JSON and structured suffixes such as application/problem+json. */
export function isJSON(type: string): boolean {
  return /[+/]json(?:\s*;|$)/i.test(type);
}

/** The editor cannot infer multipart field names from a raw request body. */
export const multipartSchemaMessage = 'This multipart body needs a schema with named fields.';

/** Multipart requests need FormData so the browser can supply the boundary. */
export function isMultipart(type: string): boolean {
  return /^multipart\/form-data(?:\s*;|$)/i.test(type);
}

/** Use the same text and file distinction for a request and its response. */
export function isBinaryMediaType(type: string): boolean {
  const media = type.split(';', 1)[0].trim().toLowerCase();
  return !!media && !/^text\/|json|xml|yaml|javascript|graphql|x-www-form-urlencoded/.test(media);
}

/** A binary string can be declared under an otherwise textual representation. */
export function isFileBody(body: BodyChoice): boolean {
  if (body.schemaJson) {
    try {
      if (JSON.parse(body.schemaJson)?.format === 'binary') return true;
    } catch { /* An opaque schema still has a media type. */ }
  }
  return isBinaryMediaType(body.mediaType);
}

function parameterType(p: Parameter): string | undefined {
  if (p.style === 'deepObject') return 'object';
  return p.schema ? inputType(JSON.parse(p.schema)) : undefined;
}

function valuesFor(p: Parameter, raw: FormDataEntryValue | null, type: string | undefined): string[] {
  if (typeof raw !== 'string' || raw === '') return [];
  if (type === 'object') {
    if (p.in !== 'query') throw Error(`Object parameters in ${p.in} are not supported.`);
    let obj: unknown;
    try { JSON.parse(raw); obj = parseInput(raw); } catch { /* Report the input name below. */ }
    if (!obj || typeof obj !== 'object' || Array.isArray(obj) ||
        Object.values(obj).some(v => v === null || typeof v === 'object')) {
      throw Error(`Enter a flat JSON object for ${p.name}.`);
    }
    return Object.entries(obj).flatMap(([k, v]) => [k, String(v)]);
  }
  return type === 'array' ? raw.split(/\r?\n/).filter(Boolean) : [raw];
}

function pathValue(p: Parameter, values: string[]): string {
  const parts = values.map(v => {
    if (v === '.' || v === '..' || /[\/\\]/.test(v)) throw Error(`Enter one path segment for ${p.name}.`);
    return encodeURIComponent(v);
  });
  if (p.style === 'label') return '.' + parts.join(p.explode ? '.' : ',');
  if (p.style === 'matrix') {
    const key = `;${encodeURIComponent(p.name)}=`;
    return key + parts.join(p.explode ? key : ',');
  }
  return parts.join(',');
}

/** Resolve the preview and transport from the same fields. Never follow a spec's server origin. */
export function requestURL(op: Operation, data: FormData, options: TryItOptions): string {
  const prefix = (options.basePath ?? op.basePath ?? '').replace(/\/+$/, '');
  let path = (prefix ? '/' + prefix.replace(/^\/+/, '') : '') + op.path;
  const query = new URLSearchParams();
  for (const p of op.parameters ?? []) {
    if (p.in !== 'path' && p.in !== 'query') continue;
    const type = parameterType(p);
    const values = valuesFor(p, data.get(fieldKey(p)), type);
    if (!values.length) continue;
    if (p.in === 'path') path = path.replaceAll(`{${p.name}}`, pathValue(p, values));
    if (p.in === 'query') {
      if (type === 'object' && (p.style === 'deepObject' || p.explode !== false && (!p.style || p.style === 'form'))) {
        for (let i = 0; i < values.length; i += 2) {
          const name = p.style === 'deepObject' ? `${p.name}[${values[i]}]` : values[i];
          query.append(name, values[i + 1]);
        }
      } else if (p.style === 'pipeDelimited') query.append(p.name, values.join('|'));
      else if (p.style === 'spaceDelimited') query.append(p.name, values.join(' '));
      else if (p.explode === false) query.append(p.name, values.join(','));
      else for (const value of values) query.append(p.name, value);
    }
  }
  if (!path.startsWith('/') || /^\/\//.test(path) || /[?#\\\s]/.test(path) ||
    /(?:^|\/)(?:\.|%2e){1,2}(?:\/|$)/i.test(path)) throw Error('This operation needs a valid API path.');
  return location.origin + path + (query.size ? '?' + query : '');
}

function appendField(form: FormData | URLSearchParams, field: Parameter, data: FormData) {
  const key = fieldKey(field);
  const raw = data.get(key);
  if (typeof raw !== 'string') {
    if (form instanceof FormData) {
      for (const file of data.getAll(key)) {
        if (typeof file !== 'string' && file.name) form.append(field.name, file);
      }
    }
    return;
  }
  if (!raw) return;
  const kind = parameterType(field);
  if (form instanceof FormData && kind === 'object') {
    let object: unknown;
    try { object = JSON.parse(raw); } catch { /* Report the field below. */ }
    if (!object || typeof object !== 'object' || Array.isArray(object)) {
      throw Error(`Enter a JSON object for ${field.name}.`);
    }
    // JSON is the default multipart encoding for an object. Preserve its numeric literals.
    form.append(field.name, new Blob([raw], {type: 'application/json'}));
    return;
  }
  for (const part of valuesFor(field, raw, kind)) form.append(field.name, part);
}

function requestBody(op: Operation, body: BodyChoice, data: FormData, headers: Headers): BodyInit | undefined {
  const type = body.mediaType;
  const multipart = isMultipart(type);
  const fields = formFields(body);
  if (multipart && !fields.length) {
    if (op.bodyRequired || data.has('body')) throw Error(multipartSchemaMessage);
    return undefined;
  }
  if (fields.length) {
    const form = multipart ? new FormData() : new URLSearchParams();
    for (const field of fields) appendField(form, field, data);
    if (!op.bodyRequired && form.keys().next().done) return undefined;
    const missing = fields.find(field => field.required && !form.has(field.name));
    if (missing) throw Error(`Enter a value for ${missing.name}.`);
    return form;
  }
  const value = data.get('body');
  if (value === null || value === '' || (typeof value !== 'string' && !value.name)) {
    if (op.bodyRequired) throw Error('Add a request body before sending.');
    return undefined;
  }
  if (typeof value === 'string' && isJSON(type)) {
    try { JSON.parse(value); }
    catch { throw Error('Fix the JSON syntax in the request body before sending.'); }
  }
  headers.set('Content-Type', type);
  return value;
}

/** Build the actual browser request only on explicit Send. The browser owns cookies and multipart boundaries. */
export function buildRequest(op: Operation, body: BodyChoice | undefined, data: FormData,
  options: TryItOptions, signal: AbortSignal): Request {
  const url = requestURL(op, data, options);
  const headers = new Headers({Accept: op.accept ?? '*/*'});
  for (const p of op.parameters ?? []) {
    if (!editableParameter(p)) continue;
    const values = valuesFor(p, data.get(fieldKey(p)), parameterType(p));
    if (p.required && !values.length) throw Error(`Enter a value for ${p.name}.`);
    if (p.in === 'header' && values.length) headers.set(p.name, values.join(','));
  }
  if (url.includes('{')) throw Error('Fill in all path parameters.');
  return new Request(url, {
    method: op.method, headers, signal, mode: 'same-origin', redirect: 'error',
    credentials: options.credentials ?? 'omit', cache: 'no-store',
    body: body ? requestBody(op, body, data, headers) : undefined,
  });
}
