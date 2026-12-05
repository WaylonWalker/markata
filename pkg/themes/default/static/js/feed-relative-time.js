(() => {
  'use strict';
  if (window.__markataFeedRelativeTime) return;
  window.__markataFeedRelativeTime = true;
  const original = new WeakMap();
  const day = 86400000;
  const selector = '.card time.dt-published[datetime], .simple-item time.dt-published[datetime]';
  function refresh() {
    const now = Date.now();
    for (const el of document.querySelectorAll(selector)) {
      const raw = el.getAttribute('datetime');
      const stamp = Date.parse(raw);
      if (!Number.isFinite(stamp)) continue;
      if (!original.has(el)) original.set(el, el.textContent);
      const delta = now - stamp;
      // Date-only frontmatter can be normalized to midnight. Do not invent a time.
      const uncertain = /^\d{4}-\d{2}-\d{2}$/.test(raw) || /T00:00:00(?:\.0+)?(?:Z|[+-]\d{2}:\d{2})$/.test(raw);
      const seconds = Math.floor(delta / 1000);
      let label = original.get(el);
      if (!uncertain && delta >= 0 && delta < 30 * day) {
        if (seconds < 60) label = seconds + 's ago';
        else if (seconds < 3600) label = Math.floor(seconds / 60) + 'min ago';
        else if (seconds < 86400) label = Math.floor(seconds / 3600) + 'h ago';
        else label = Math.floor(seconds / 86400) + 'd ago';
      }
      if (!uncertain) {
        el.title = new Date(stamp).toLocaleString(undefined, {dateStyle: 'medium', timeStyle: 'long'});
        el.setAttribute('aria-label', label + ' — ' + el.title);
      }
      if (el.textContent !== label) el.textContent = label;
    }
  }
  let timer;
  function tick() {
    clearTimeout(timer);
    if (document.hidden) return;
    refresh();
    if (document.querySelector(selector)) timer = setTimeout(tick, 1000);
  }
  document.addEventListener('visibilitychange', tick);
  document.addEventListener('htmx:afterSwap', tick);
  window.addEventListener('view-transition-complete', tick);
  tick();
})();
