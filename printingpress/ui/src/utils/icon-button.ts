// Printing Press - icon buttons
// Copyright 2024-2026 Princess Beef Heavy Industries, LLC
//
// An icon button is a plain wa-button that holds one wa-icon. A tooltip names
// its anchor by id, so each button gets a page-unique id.

import {html, nothing, type TemplateResult} from 'lit';
import '@awesome.me/webawesome/dist/components/button/button.js';
import '@awesome.me/webawesome/dist/components/icon/icon.js';
import '@awesome.me/webawesome/dist/components/tooltip/tooltip.js';

let elementCount = 0;

/** elementID returns a new page-unique id that starts with prefix. */
export function elementID(prefix: string): string {
  return `${prefix}-${++elementCount}`;
}

export interface IconButtonOptions {
  /** The button's id. The tooltip names it. */
  id: string;
  /** The wa-icon name. */
  icon: string;
  /** The accessible name. */
  label: string;
  /** The tooltip text. No tooltip when empty. */
  tip?: string;
  /** More classes for the button. */
  className?: string;
  onClick: (event: Event) => void;
}

function buttonClass(className?: string): string {
  return className ? `pp-icon-button ${className}` : 'pp-icon-button';
}

/** iconButton renders an icon button, and its tooltip after it. */
export function iconButton(options: IconButtonOptions): TemplateResult {
  return html`<wa-button appearance="plain" id=${options.id} class=${buttonClass(options.className)}
      @click=${options.onClick}><wa-icon name=${options.icon} label=${options.label}></wa-icon></wa-button>${options.tip
      ? html`<wa-tooltip for=${options.id}>${options.tip}</wa-tooltip>` : nothing}`;
}

/** createIconButton builds an icon button and its tooltip as elements, for markup made outside a template. */
export function createIconButton(options: IconButtonOptions): HTMLElement[] {
  const button = document.createElement('wa-button');
  button.setAttribute('appearance', 'plain');
  button.id = options.id;
  button.className = buttonClass(options.className);
  const icon = document.createElement('wa-icon');
  icon.setAttribute('name', options.icon);
  icon.setAttribute('label', options.label);
  button.appendChild(icon);
  button.addEventListener('click', options.onClick);
  if (!options.tip) {
    return [button];
  }
  const tooltip = document.createElement('wa-tooltip');
  tooltip.setAttribute('for', options.id);
  tooltip.textContent = options.tip;
  return [button, tooltip];
}
