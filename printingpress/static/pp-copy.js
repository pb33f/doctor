// Printing Press - copy buttons
// Copyright 2024-2026 Princess Beef Heavy Industries, LLC
// SPDX-License-Identifier: Apache-2.0
//
// One small script, with no build step and no imports, so a page that loads
// no other script can still copy. It does two things:
//   1. a click on any .pp-copy button copies its text: the data-pp-copy
//      value, else the code block the button sits on;
//   2. when the page asks for it (<meta name="pp-copy-code" content="on">),
//      every code block of a content page gets a copy button. The button is
//      placed over the block's corner, so nothing on the page moves.

const COPIED_MS = 1400;

const ICONS =
  '<svg class="pp-copy-idle" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect x="5.5" y="5.5" width="8" height="8" rx="1.6"/><path d="M10.5 5.5v-1.4A1.6 1.6 0 0 0 8.9 2.5H4.1a1.6 1.6 0 0 0-1.6 1.6v4.8a1.6 1.6 0 0 0 1.6 1.6h1.4"/></svg>' +
  '<svg class="pp-copy-done" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="m3.5 8.5 3 3 6-7"/></svg>';

async function writeClipboard(text) {
  if (navigator.clipboard && navigator.clipboard.writeText) {
    try {
      await navigator.clipboard.writeText(text);
      return true;
    } catch {
      // Fall through to the older way below.
    }
  }
  const area = document.createElement('textarea');
  area.value = text;
  area.setAttribute('readonly', '');
  area.style.position = 'fixed';
  area.style.left = '-9999px';
  document.body.appendChild(area);
  area.select();
  let copied = false;
  try {
    copied = document.execCommand('copy');
  } catch {
    copied = false;
  }
  area.remove();
  return copied;
}

function textFor(button) {
  if (button.hasAttribute('data-pp-copy')) {
    return button.getAttribute('data-pp-copy') || '';
  }
  const block = button.closest('.pp-code-copy');
  const pre = block ? block.querySelector('pre') : null;
  return pre ? (pre.textContent || '').replace(/\n$/, '') : '';
}

document.addEventListener('click', async (event) => {
  const button = event.target instanceof Element ? event.target.closest('.pp-copy') : null;
  if (!button) {
    return;
  }
  event.preventDefault();
  const copied = await writeClipboard(textFor(button));
  const label = button.getAttribute('aria-label') || 'Copy';
  button.setAttribute('data-pp-copied', copied ? 'yes' : 'no');
  button.setAttribute('aria-label', copied ? 'Copied' : 'Copy failed');
  setTimeout(() => {
    button.removeAttribute('data-pp-copied');
    button.setAttribute('aria-label', label);
  }, COPIED_MS);
});

function addCodeButtons() {
  for (const pre of document.querySelectorAll('.pp-content-page-markdown pre')) {
    // A diagram's source is not a code block: pp-mermaid shows it, with its
    // own copy button, and hides it once the diagram draws.
    if (pre.closest('.pp-code-copy, .pp-content-code-block, pp-mermaid')) {
      continue;
    }
    const block = document.createElement('div');
    block.className = 'pp-code-copy';
    pre.parentNode.insertBefore(block, pre);
    block.appendChild(pre);
    const button = document.createElement('button');
    button.type = 'button';
    button.className = 'pp-copy';
    button.setAttribute('aria-label', 'Copy');
    button.title = 'Copy';
    button.innerHTML = ICONS;
    block.appendChild(button);
  }
}

if (document.querySelector('meta[name="pp-copy-code"][content="on"]')) {
  if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', addCodeButtons, {once: true});
  } else {
    addCodeButtons();
  }
}
