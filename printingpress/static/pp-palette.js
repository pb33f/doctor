// Printing Press - palettes
// Copyright 2024-2026 Princess Beef Heavy Industries, LLC
// SPDX-License-Identifier: Apache-2.0
//
// One small script, with no build step and no imports, in every theme. The
// head loads it as a plain script after the stylesheets, so it runs before the
// first paint and the page never shows the wrong palette.
//
// It reads the theme's palettes from its own tag:
//   data-pp-theme      the theme's name, which keys the stored choice
//   data-pp-palettes   "name:scheme" pairs, in theme order
//   data-pp-default    the first palette; empty follows the system
//
// and puts the active one on <html>: data-pp-palette (its name),
// data-pp-scheme (light or dark), the wa-light or wa-dark class for Web
// Awesome, and color-scheme for the browser's own controls.
//
// Buttons switch it. No component is needed:
//   [data-pp-palette-set="name"]    shows that palette; "system" follows the system
//   [data-pp-palette-toggle]        swaps light and dark
//   [data-pp-palette-toggle="name"] turns that palette on, and back off
// A button's label comes from data-pp-label-light/-dark (a light/dark
// switch, by the scheme showing) or data-pp-label-on/-off (a palette's own
// switch); data-pp-icon-light/-dark name the icon of its wa-icon. A button
// with data-pp-tooltip gets a wa-tooltip beside it instead of a title.
//
// window.ppPalette.set(name) lets a host page set the palette.
(function () {
  'use strict';
  var script = document.currentScript;
  if (!script) return;
  var themeName = script.getAttribute('data-pp-theme') || 'site';
  var defaultName = script.getAttribute('data-pp-default') || '';
  var palettes = [];
  (script.getAttribute('data-pp-palettes') || '').split(/\s+/).forEach(function (pair) {
    var parts = pair.split(':');
    if (parts.length === 2 && parts[0] && (parts[1] === 'light' || parts[1] === 'dark')) {
      palettes.push({name: parts[0], scheme: parts[1]});
    }
  });
  if (!palettes.length) return;

  var KEY = 'pp-palette:' + themeName;
  var PREVIOUS_KEY = KEY + ':previous';
  var root = document.documentElement;
  var media = window.matchMedia ? window.matchMedia('(prefers-color-scheme: dark)') : null;

  function read(key) {
    try { return localStorage.getItem(key); } catch (_) { return null; }
  }
  function write(key, value) {
    try {
      if (value === null) localStorage.removeItem(key); else localStorage.setItem(key, value);
    } catch (_) {
      // The palette still changes when storage is blocked.
    }
  }
  function find(name) {
    for (var i = 0; i < palettes.length; i++) if (palettes[i].name === name) return palettes[i];
    return null;
  }
  function firstOf(scheme) {
    for (var i = 0; i < palettes.length; i++) if (palettes[i].scheme === scheme) return palettes[i];
    return null;
  }
  function systemScheme() {
    return media && media.matches ? 'dark' : 'light';
  }

  // The palette a reader sees: their choice, else the theme's default, else
  // the first palette of the system's scheme, else the first palette.
  function resolve() {
    return find(read(KEY)) || find(defaultName) || firstOf(systemScheme()) || palettes[0];
  }
  function current() {
    return find(root.getAttribute('data-pp-palette')) || resolve();
  }

  function apply(palette) {
    root.setAttribute('data-pp-palette', palette.name);
    root.setAttribute('data-pp-scheme', palette.scheme);
    root.classList.toggle('wa-dark', palette.scheme === 'dark');
    root.classList.toggle('wa-light', palette.scheme === 'light');
    root.style.colorScheme = palette.scheme;
    syncButtons();
    window.dispatchEvent(new CustomEvent('pp-palette-change', {detail: {palette: palette.name, scheme: palette.scheme}}));
  }

  // choose shows a palette and remembers it; null follows the system again.
  function choose(palette) {
    var before = current();
    if (palette && before && palette.name !== before.name) write(PREVIOUS_KEY, before.name);
    write(KEY, palette ? palette.name : null);
    apply(palette || resolve());
  }

  function toggle(name) {
    var active = current();
    if (!name) {
      choose(firstOf(active.scheme === 'dark' ? 'light' : 'dark') || active);
      return;
    }
    var target = find(name);
    if (!target) return;
    if (active.name !== target.name) {
      choose(target);
      return;
    }
    // Off again: back to the palette before it, or the first of its scheme.
    var previous = find(read(PREVIOUS_KEY));
    choose(previous && previous.name !== target.name ? previous : firstOf(target.scheme === 'dark' ? 'light' : 'dark') || firstOf(target.scheme));
  }

  var tooltips = 0;
  function label(button, text) {
    if (!text) return;
    button.setAttribute('aria-label', text);
    if (!button.hasAttribute('data-pp-tooltip')) {
      button.setAttribute('title', text);
      return;
    }
    button.removeAttribute('title');
    if (!button.id) button.id = 'pp-palette-button-' + (++tooltips);
    var tip = button.parentElement && button.parentElement.querySelector('wa-tooltip[for="' + button.id + '"]');
    if (!tip) {
      tip = document.createElement('wa-tooltip');
      tip.setAttribute('for', button.id);
      tip.setAttribute('placement', 'bottom');
      button.after(tip);
    }
    tip.textContent = text;
  }

  function syncButtons() {
    if (!document.body) return;
    var active = current();
    var stored = read(KEY);
    var buttons = document.querySelectorAll('[data-pp-palette-set],[data-pp-palette-toggle]');
    for (var i = 0; i < buttons.length; i++) {
      var button = buttons[i];
      var set = button.getAttribute('data-pp-palette-set');
      var named = button.getAttribute('data-pp-palette-toggle');
      if (set !== null) {
        button.setAttribute('aria-pressed', String(set === 'system' ? !find(stored) : set === active.name));
      } else if (named) {
        var on = named === active.name;
        button.setAttribute('aria-pressed', String(on));
        label(button, button.getAttribute(on ? 'data-pp-label-on' : 'data-pp-label-off'));
      } else {
        label(button, button.getAttribute('data-pp-label-' + active.scheme));
        var icon = button.getAttribute('data-pp-icon-' + active.scheme);
        var iconElement = button.querySelector('wa-icon');
        if (icon && iconElement) iconElement.setAttribute('name', icon);
      }
    }
  }

  apply(resolve());

  document.addEventListener('click', function (event) {
    var target = event.target;
    var button = target && target.closest ? target.closest('[data-pp-palette-set],[data-pp-palette-toggle]') : null;
    if (!button) return;
    var set = button.getAttribute('data-pp-palette-set');
    if (set === 'system') {
      choose(null);
    } else if (set !== null) {
      if (find(set)) choose(find(set));
    } else {
      toggle(button.getAttribute('data-pp-palette-toggle'));
    }
  });
  if (media && media.addEventListener) {
    media.addEventListener('change', function () {
      if (!find(read(KEY))) apply(resolve());
    });
  }
  if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', syncButtons, {once: true});
  }

  window.ppPalette = {
    set: function (name) {
      var palette = find(name);
      if (palette) choose(palette);
      return !!palette;
    },
    current: function () { return current().name; },
  };
})();
