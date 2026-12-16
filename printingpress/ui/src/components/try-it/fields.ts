// Copyright 2026 Princess Beef Heavy Industries, LLC / Dave Shanley
// https://pb33f.io
// SPDX-License-Identifier: Apache-2.0

import {html, nothing} from 'lit';
import {exampleText, fieldKey, parseInput, type Choice, type Parameter, type InputSchema} from './request.js';

/** Render native inputs so keyboard navigation and constraint validation also work on phones. */
export function inputField(p: Parameter, choices?: Choice[]) {
  const schema: InputSchema = parseInput(p.schema || '{}');
  const key = fieldKey(p);
  const multiple = schema.type === 'array';
  const example = p.example ? exampleText(p.example) : schema.example;
  const defaultValue = schema.default == null ? '' : String(schema.default);
  const hint = Array.isArray(example) ? example.join('\n') : String(example ?? defaultValue);
  const items = choices ?? (schema.enum ?? (schema.type === 'boolean' ? [true, false] : undefined))
    ?.map(value => ({value: String(value), label: String(value)}));
  const initial = choices?.length === 1 && p.required ? choices[0].value : p.required ? defaultValue : '';
  const type = schema.format === 'int64' ? 'text' : schema.type === 'number' || schema.type === 'integer' ? 'number'
    : schema.format === 'date' ? 'date' : schema.format === 'email' ? 'email' : 'text';

  const control = () => {
    if (items) return html`<select name=${key} ?required=${p.required}>
      <option value="">${p.required ? 'Choose…' : 'Omit'}</option>
      ${items.map(item => html`<option value=${item.value} ?selected=${initial === item.value}>${item.label}</option>`)}
    </select>`;
    if (schema.format === 'binary' || schema.items?.format === 'binary') {
      return html`<input type="file" name=${key} ?required=${p.required} ?multiple=${multiple}>`;
    }
    if (schema.type === 'object' || p.style === 'deepObject') {
      return html`<textarea name=${key} rows="3" spellcheck="false" ?required=${p.required}
        placeholder=${hint || 'JSON object'}></textarea>`;
    }
    if (multiple) return html`<textarea name=${key} rows="2" spellcheck="false" ?required=${p.required}
      placeholder=${hint || 'One value per line'}></textarea>`;
    return html`<input type=${type} name=${key} ?required=${p.required} value=${initial} spellcheck="false"
      pattern=${schema.format === 'int64' ? '-?[0-9]+' : nothing}
      placeholder=${hint || schema.format || (p.required ? 'Enter a value' : 'Optional')}
      min=${schema.minimum ?? nothing} max=${schema.maximum ?? nothing} minlength=${schema.minLength ?? nothing}
      maxlength=${schema.maxLength ?? nothing} step=${schema.type === 'number' ? 'any' : nothing}>`;
  };
  const longHint = (p.description?.length ?? 0) > 100;
  return html`<label class="field">
    <span class="field-label"><strong>${p.name}</strong>${p.required ? html`<span class="required">Required</span>` : nothing}
      <span class="type">${multiple && schema.items?.format !== 'binary' ? 'One per line' :
        (choices ? '' : schema.format ?? schema.type)}</span></span>
    ${control()}
    ${p.description && !longHint ? html`<span class="hint">${p.description}</span>` : nothing}
  </label>
  ${longHint ? html`<details class="hint help"><summary>About ${p.name}</summary>${p.description}</details>` : nothing}`;
}
