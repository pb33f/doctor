// Copyright 2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io
// SPDX-License-Identifier: Apache-2.0

import {html, nothing, type TemplateResult} from 'lit';
import {exampleText, fieldKey, inputType, parseInput, type Choice, type Parameter, type InputSchema} from './request.js';

/** Keep the platform picker and reserve space for one aligned chevron. */
export function picker(select: TemplateResult) {
  return html`<span class="picker">${select}<wa-icon name="chevron-down" aria-hidden="true"></wa-icon></span>`;
}

/** Render native inputs so keyboard navigation and constraint validation also work on phones. */
export function inputField(p: Parameter, choices?: Choice[], multipart = false) {
  const schema: InputSchema = parseInput(p.schema || '{}');
  const key = fieldKey(p);
  const kind = inputType(schema);
  const multiple = kind === 'array';
  const example = p.example ? exampleText(p.example, multiple) : schema.example;
  const defaultValue = schema.default == null ? '' : String(schema.default);
  const hint = Array.isArray(example) ? example.join('\n') : String(example ?? '');
  const unset = defaultValue ? `Default (${defaultValue})` : 'Not set';
  const items = choices ?? (schema.enum ?? (kind === 'boolean' ? [true, false] : undefined))
    ?.map(value => ({value: String(value), label: String(value)}));
  const initial = choices?.length === 1 && p.required ? choices[0].value : p.required ? defaultValue : '';
  const type = schema.format === 'int64' ? 'text' : kind === 'number' || kind === 'integer' ? 'number'
    : schema.format === 'date' ? 'date' : schema.format === 'email' ? 'email' : 'text';

  const control = () => {
    if (items) return picker(html`<select name=${key} ?required=${p.required}>
      <option value="">${p.required ? 'Choose…' : unset}</option>
      ${items.map(item => html`<option value=${item.value} ?selected=${initial === item.value}>${item.label}</option>`)}
    </select>`);
    if (schema.format === 'binary' || schema.items?.format === 'binary') {
      return html`<input type="file" name=${key} ?required=${p.required} ?multiple=${multiple}>`;
    }
    if (kind === 'object' || p.style === 'deepObject') {
      if (p.in !== 'query' && !multipart) return html`<span>Object values are unsupported here.</span>`;
      return html`<textarea name=${key} rows="3" spellcheck="false" ?required=${p.required}
        placeholder=${hint || 'JSON object'}></textarea>`;
    }
    if (multiple) return html`<textarea name=${key} rows="2" spellcheck="false" ?required=${p.required}
      placeholder=${hint || 'One value per line'}></textarea>`;
    const placeholder = defaultValue && !p.required ? unset : hint && !p.description ? `e.g. ${hint}` :
      schema.format || (p.required ? 'Enter a value' : 'Optional');
    return html`<input type=${type} name=${key} ?required=${p.required} value=${initial} spellcheck="false"
      pattern=${schema.format === 'int64' ? '-?[0-9]+' : nothing}
      placeholder=${placeholder}
      min=${schema.minimum ?? nothing} max=${schema.maximum ?? nothing} minlength=${schema.minLength ?? nothing}
      maxlength=${schema.maxLength ?? nothing} step=${kind === 'number' ? 'any' : nothing}>`;
  };
  const format = multiple && schema.items?.format !== 'binary' ? 'One per line' : schema.format ?? kind;
  return html`<div class="field">
    <label>
      <span class="field-label">
        <strong>${p.name}</strong>
        ${p.required ? html`<span class="required">Required</span>` : nothing}
        ${!choices && format ? html`<span class="type">${format}</span>` : nothing}
      </span>
      ${control()}
    </label>
    ${p.description || p.ref ? html`<details class="help">
      <summary aria-label=${'Help for ' + p.name} title=${'Help for ' + p.name}>
        <svg width="16" height="16" viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="1.5" aria-hidden="true">
          <circle cx="10" cy="10" r="7.6"/><path d="M10 9.5v4" stroke-linecap="round"/>
          <circle cx="10" cy="6.5" r="1" fill="currentColor" stroke="none"/>
        </svg>
      </summary>
      <div>${p.ref ? html`<pp-try-schema .parameter=${p.ref}></pp-try-schema>` : nothing}${p.description?.split(/(`[^`\n]+`)/).map((part, index) =>
        index % 2 ? html`<code>${part.slice(1, -1)}</code>` : part)}${hint && !items && !multiple && type !== 'date'
          ? html`<span class="example-value">Example <code>${hint}</code></span>` : nothing}</div>
    </details>` : nothing}
  </div>`;
}
