/**
 * Keep <meta name="theme-color"> matched to the rendered page background.
 *
 * Mobile status bars and installed-app title bars take their color from
 * theme-color. base.html renders one static tag per color scheme from the
 * configured palettes, so a visitor on the default palette for their system
 * scheme needs no style reads at all. This script only corrects the tags when
 * the page differs from that default (a stored mode or palette choice, or a
 * later toggle). It reads the painted background when the browser is idle,
 * not while the page loads, so it does not force a style recalculation
 * (spec/spec/THEMES.md).
 */
(function () {
  'use strict';

  if (window.__markataThemeColor) return;
  window.__markataThemeColor = true;

  var root = document.documentElement;
  var metas = Array.prototype.slice.call(document.querySelectorAll('meta[name="theme-color"]'));
  if (!metas.length) {
    var created = document.createElement('meta');
    created.name = 'theme-color';
    document.head.appendChild(created);
    metas = [created];
  }
  metas.forEach(function (meta) {
    if (!meta.hasAttribute('data-static-content')) {
      meta.setAttribute('data-static-content', meta.getAttribute('content') || '');
    }
  });
  var hasStatic = metas.some(function (meta) { return !!meta.getAttribute('data-static-content'); });

  // True when the static per-scheme tags already describe the page: the mode
  // matches the system scheme (or the fallback) and the palette is the
  // configured default for that mode. Reads only attributes, never styles.
  function staticMatches() {
    if (!hasStatic) return false;
    var mode = root.dataset.theme;
    if (mode !== 'light' && mode !== 'dark') return false;
    var defaults = window.__markataThemeDefaults || {};
    if (defaults[mode] && root.dataset.palette && root.dataset.palette !== defaults[mode]) return false;
    var fallback = window.__markataThemeFallbackMode === 'light' ? 'light' : 'dark';
    // Mirrors theme-bootstrap.html: one palette for both modes ignores the
    // system scheme.
    var system = defaults.light !== defaults.dark && typeof window.__markataSystemColorMode === 'function'
      ? window.__markataSystemColorMode() : '';
    return mode === (system || fallback);
  }

  function painted(el) {
    var bg = el && getComputedStyle(el).backgroundColor;
    return bg && bg !== 'transparent' && bg !== 'rgba(0, 0, 0, 0)' ? bg : '';
  }

  function sync() {
    if (staticMatches()) {
      metas.forEach(function (meta) {
        var value = meta.getAttribute('data-static-content');
        if (value && meta.content !== value) meta.content = value;
      });
      return;
    }
    var bg = painted(document.body) || painted(root);
    if (!bg) return;
    metas.forEach(function (meta) {
      if (meta.content !== bg) meta.content = bg;
    });
  }

  function whenIdle(callback) {
    if (typeof window.requestIdleCallback === 'function') {
      window.requestIdleCallback(callback, { timeout: 3000 });
    } else {
      window.setTimeout(callback, 300);
    }
  }

  function schedule() { requestAnimationFrame(sync); }

  if (!staticMatches()) {
    if (document.readyState === 'complete') whenIdle(sync);
    else window.addEventListener('load', function () { whenIdle(sync); }, { once: true });
  }
  new MutationObserver(schedule).observe(root, {
    attributes: true,
    attributeFilter: ['data-theme', 'data-palette', 'class'],
  });
  window.addEventListener('view-transition-complete', schedule);
  // Palette stylesheets can arrive after a palette change. While the page
  // still matches the static tags there is nothing to re-read.
  document.addEventListener('load', function (event) {
    if (event.target && event.target.tagName === 'LINK' && !staticMatches()) schedule();
  }, true);
})();
