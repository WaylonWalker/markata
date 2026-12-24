(() => {
  'use strict';
  if (window.__markataFeedRelativeTime) return;
  window.__markataFeedRelativeTime = true;
  const day = 86400000;
  const selector = 'time[data-feed-time-precision]';
  const original = new WeakMap();
  let timer;
  const precisionFormat = {
    minute: {year: 'numeric', month: 'short', day: 'numeric', hour: 'numeric', minute: '2-digit', timeZoneName: 'short'},
    second: {dateStyle: 'medium', timeStyle: 'long'}
  };
  function relative(delta, precision, fallback) {
    if (delta < 0 || delta >= 30 * day) return fallback;
    const seconds = Math.floor(delta / 1000);
    if (seconds < 60) return precision === 'minute' ? '<1min ago' : seconds + 's ago';
    if (seconds < 3600) return Math.floor(seconds / 60) + 'min ago';
    if (seconds < 86400) return Math.floor(seconds / 3600) + 'h ago';
    return Math.floor(seconds / 86400) + 'd ago';
  }
  function refresh() {
    clearTimeout(timer);
    if (document.hidden) return;
    const now = Date.now();
    let next = Infinity;
    for (const el of document.querySelectorAll(selector)) {
      const precision = el.dataset.feedTimePrecision;
      if (precision !== 'minute' && precision !== 'second') continue;
      const stamp = Date.parse(el.getAttribute('datetime'));
      if (!Number.isFinite(stamp)) continue;
      if (!original.has(el)) {
        original.set(el, el.textContent);
        const exact = new Date(stamp).toLocaleString(undefined, precisionFormat[precision]);
        el.dataset.hoverTitle = 'Published';
        el.dataset.hoverDescription = exact;
        // The server title is the no-JS tooltip; move it aside so the
        // browser tooltip does not stack on the reader-local hover card.
        if (el.hasAttribute('title')) {
          el.dataset.hoverNativeTitle = el.title;
          el.removeAttribute('title');
        }
        el.tabIndex = 0;
        // Keep the exact date as an invisible sizer stacked under the label
        // (CSS grid in main.css), so a shorter "3d ago" never changes the
        // box width and nothing on the meta line shifts.
        const sizer = document.createElement('span');
        sizer.setAttribute('aria-hidden', 'true');
        sizer.textContent = el.textContent;
        const text = document.createElement('span');
        el.replaceChildren(sizer, text);
      }
      const delta = now - stamp;
      const label = relative(delta, precision, original.get(el));
      const text = el.lastElementChild;
      if (text && text.textContent !== label) text.textContent = label;
      if (delta < 0) next = Math.min(next, -delta);
      else if (delta < 30 * day) {
        const unit = delta < 60000 && precision === 'second' ? 1000 : delta < 3600000 ? 60000 : delta < day ? 3600000 : day;
        next = Math.min(next, unit - delta % unit);
      }
    }
    if (Number.isFinite(next)) timer = setTimeout(refresh, Math.max(50, Math.min(next, 60000)));
  }
  document.addEventListener('visibilitychange', refresh);
  document.addEventListener('htmx:afterSwap', refresh);
  window.addEventListener('view-transition-complete', refresh);
  document.addEventListener('click', event => {
    const el = event.target.closest?.(selector + '[data-hover-description]');
    if (!el || event.pointerType !== 'touch') return;
    window.MarkataHoverCards?.show(el);
  });
  refresh();
})();
