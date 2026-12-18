// Printing Press - the expanded diagram dialog
// Copyright 2024-2026 Princess Beef Heavy Industries, LLC
//
// The class diagram, the mermaid diagram and the dependency explorer open a
// full-screen copy of themselves in a wa-dialog on the body, so no stacking
// context on the page holds it. The title is light DOM in the label slot, so
// a theme styles it, and the name after the colon, with plain CSS.

import '@awesome.me/webawesome/dist/components/dialog/dialog.js';
import type WaDialog from '@awesome.me/webawesome/dist/components/dialog/dialog.js';
import {createIconButton, elementID} from './icon-button.js';

export interface ExpandedDialogButton {
  icon: string;
  label: string;
  tip: string;
  onClick: () => void;
}

export interface ExpandedDialogOptions {
  /** The dialog title, such as "Class diagram". */
  title: string;
  /** The diagram or schema name. It follows the title and keeps its own case. */
  name?: string;
  /** The toolbar buttons, in order. */
  buttons: ExpandedDialogButton[];
  /** The diagram the dialog shows. */
  content: HTMLElement;
  /** Runs once the dialog is shown. */
  onShown?: () => void;
  /** Runs once the dialog is closed and removed. */
  onClosed?: () => void;
}

/** openExpandedDialog adds the dialog to the body and opens it. Closing it removes it. */
export function openExpandedDialog(options: ExpandedDialogOptions): WaDialog {
  const dialog = document.createElement('wa-dialog');
  dialog.classList.add('pp-expanded-diagram-dialog');
  dialog.setAttribute('light-dismiss', '');
  dialog.label = options.name ? `${options.title}: ${options.name}` : options.title;

  const label = document.createElement('span');
  label.slot = 'label';
  label.append(options.name ? `${options.title}: ` : options.title);
  if (options.name) {
    const name = document.createElement('span');
    name.className = 'title-name';
    name.textContent = options.name;
    label.append(name);
  }

  const toolbar = document.createElement('div');
  toolbar.className = 'expanded-toolbar';
  const ids = elementID('pp-expanded-dialog');
  options.buttons.forEach((button, index) => {
    toolbar.append(...createIconButton({id: `${ids}-${index}`, icon: button.icon, label: button.label, tip: button.tip,
      onClick: button.onClick}));
  });

  const area = document.createElement('div');
  area.className = 'expanded-diagram-area';
  area.appendChild(options.content);

  dialog.append(label, toolbar, area);

  // Tooltips inside send show and hide events too; only the dialog's count.
  dialog.addEventListener('wa-after-show', (event: Event) => {
    if (event.target === dialog) options.onShown?.();
  });
  dialog.addEventListener('wa-hide', (event: Event) => {
    if (event.target === dialog) document.body.classList.remove('pp-dialog-open');
  });
  dialog.addEventListener('wa-after-hide', (event: Event) => {
    if (event.target !== dialog) return;
    dialog.remove();
    options.onClosed?.();
  });

  document.body.classList.add('pp-dialog-open');
  document.body.appendChild(dialog);
  requestAnimationFrame(() => {
    dialog.open = true;
  });
  return dialog;
}
