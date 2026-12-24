/* Make horizontally scrolling code blocks, tables and diagrams keyboard
 * reachable (WCAG 2.1.1, axe "scrollable-region-focusable").
 *
 * Only an element that really scrolls gets tabindex="0" and an accessible
 * name; a block that fits adds no tab stop. A ResizeObserver re-checks after
 * fonts, viewport changes or late rendering, and reads sizes inside its
 * callback, where layout is already clean, so the check forces no extra
 * layout. Each element this script changed carries data-markata-scroll-region
 * so it can undo exactly its own attributes (spec/spec/THEMES.md).
 */
(() => {
  'use strict';

  if (typeof window.markataInitScrollRegions === 'function') {
    window.markataInitScrollRegions();
    return;
  }

  const SELECTOR = [
    '.post-content pre',
    '.post-content table',
    '.post-content .mermaid',
    '.card-content pre',
    '.card-content table',
  ].join(', ');
  const MARK = 'data-markata-scroll-region';
  // Observed elements and their page-order number, assigned once per init
  // pass (O(n)); region landmarks need distinct names.
  const observed = new Set();
  const numbers = new WeakMap();
  const observer = typeof ResizeObserver === 'function'
    ? new ResizeObserver((entries) => entries.forEach((entry) => update(entry.target)))
    : null;

  // Many blocks share a title such as "Terminal", so every name carries the
  // block's number on the page.
  function regionNumber(el) {
    return numbers.get(el) || 0;
  }

  function codeLabel(el) {
    const block = el.closest('.code-block');
    const title = block && block.dataset.title;
    const lang = (block && block.dataset.lang) ||
      ((el.querySelector('code') || el).className.match(/(?:^|\s)language-([\w+.-]+)/) || [])[1];
    const detail = [title, lang && '(' + lang + ')'].filter(Boolean).join(' ');
    return 'Code block ' + regionNumber(el) + (detail ? ': ' + detail : '');
  }

  function tableLabel(el) {
    const caption = el.caption && el.caption.textContent.trim();
    if (caption) return 'Table: ' + caption.slice(0, 120);
    const header = el.querySelector('th');
    const text = header && header.textContent.trim();
    return text ? 'Table: ' + text.slice(0, 80) : 'Table';
  }

  function makeFocusable(el) {
    const marks = [];
    el.tabIndex = 0;
    marks.push('tabindex');
    if (el.tagName === 'TABLE') {
      // A table keeps its table role; its name tells the region apart.
      if (!el.hasAttribute('aria-label') && !el.hasAttribute('aria-labelledby') && !el.caption) {
        el.setAttribute('aria-label', tableLabel(el));
        marks.push('aria-label');
      }
    } else {
      if (!el.hasAttribute('role')) {
        el.setAttribute('role', 'region');
        marks.push('role');
      }
      if (!el.hasAttribute('aria-label') && !el.hasAttribute('aria-labelledby')) {
        el.setAttribute('aria-label', el.classList.contains('mermaid') ? 'Diagram ' + regionNumber(el) : codeLabel(el));
        marks.push('aria-label');
      }
    }
    el.setAttribute(MARK, marks.join(' '));
  }

  function undo(el) {
    (el.getAttribute(MARK) || '').split(' ').forEach((name) => {
      if (name) el.removeAttribute(name);
    });
    el.removeAttribute(MARK);
  }

  // Focusable content (links, sort buttons) already lets the keyboard reach
  // and scroll the region, so it needs no extra tab stop.
  const FOCUSABLE = 'a[href], button, input, select, textarea, [tabindex]:not([tabindex="-1"])';

  function update(el) {
    if (!el.isConnected) return;
    const scrolls = el.scrollWidth > el.clientWidth + 1;
    if (scrolls) {
      if (!el.hasAttribute(MARK) && !el.hasAttribute('tabindex') && !el.querySelector(FOCUSABLE)) makeFocusable(el);
    } else if (el.hasAttribute(MARK)) {
      undo(el);
    }
  }

  function initScrollRegions() {
    // A view-transition swap removes the previous page's blocks; stop
    // observing them so they can be garbage collected.
    observed.forEach((el) => {
      if (el.isConnected) return;
      if (observer) observer.unobserve(el);
      observed.delete(el);
    });
    document.querySelectorAll(SELECTOR).forEach((el, index) => {
      if (observed.has(el)) return;
      numbers.set(el, index + 1);
      observed.add(el);
      if (observer) observer.observe(el);
      else update(el);
    });
  }

  window.markataInitScrollRegions = initScrollRegions;
  if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', initScrollRegions, { once: true });
  } else {
    initScrollRegions();
  }
  window.addEventListener('view-transition-complete', initScrollRegions);
})();
