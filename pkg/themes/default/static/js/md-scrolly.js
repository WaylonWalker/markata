/* md-scrolly: sticky stage + scrolling steps (spec/spec/SCROLLYTELLING.md).
 * Progressive enhancement: without this script every step stays stacked and
 * visible. One rAF-throttled page-level scroll/resize handler serves every
 * scrolly. The active step gets .is-active and aria-current="step"; the
 * scrolly and its stage get data-md-active, the stage mirrors the step's
 * data-*, and the scrolly fires `md:step` {index, step, data}. Focus is never
 * moved. Safe to load more than once; rescans after view transitions. */
(() => {
  if (window.MarkataScrolly) {
    window.MarkataScrolly.scan();
    return;
  }
  const PHONE = 820;
  const LINE_WIDE = 0.45; // reading line, share of the viewport height
  const LINE_PHONE = 0.35; // share of the free space below the stage
  const kids = (el, cls) => Array.from(el.children).filter(c => c.classList.contains(cls));
  let scenes = [];
  let queued = false;
  let force = false;

  function scan() {
    scenes = scenes.filter(s => s.el.isConnected);
    document.querySelectorAll('.md-scrolly').forEach(el => {
      if (scenes.some(s => s.el === el)) return;
      const steps = kids(el, 'md-step');
      if (!steps.length) return;
      const stage = kids(el, 'md-stage')[0] || null;
      const head = el.closest('.md-section.sticky')?.querySelector(':scope > .md-section-head > h2') || null;
      const s = {el, steps, stage, head, active: -1, copied: [], base: stage ? Object.assign({}, stage.dataset) : {}};
      scenes.push(s);
      // Go live at once so the first measurement sees the live layout.
      activate(s, 0);
    });
    ask(true);
  }

  function activate(s, index) {
    if (index === s.active) return;
    s.active = index;
    s.steps.forEach((step, k) => {
      step.classList.toggle('is-active', k === index);
      if (k === index) step.setAttribute('aria-current', 'step');
      else step.removeAttribute('aria-current');
    });
    const step = s.steps[index];
    const data = Object.assign({}, step.dataset);
    s.el.dataset.mdActive = String(index);
    if (s.stage) {
      // Drop what the previous step copied, restoring the stage's own values.
      for (const key of s.copied) {
        if (key in s.base) s.stage.dataset[key] = s.base[key];
        else delete s.stage.dataset[key];
      }
      s.copied = Object.keys(data);
      Object.assign(s.stage.dataset, data);
      s.stage.dataset.mdActive = String(index);
    }
    s.el.dispatchEvent(new CustomEvent('md:step', {bubbles: true, detail: {index, step, data}}));
  }

  // The active step is the last one whose top has crossed the reading line.
  function crossed(s, y) {
    let k = 0;
    s.steps.forEach((step, n) => { if (step.getBoundingClientRect().top <= y) k = n; });
    return k;
  }

  // Compact bar charts keep a short fixed ratio; on a stage, fill its box.
  function fitCharts(s) {
    const lib = window.Chart;
    if (!s.stage || !lib || !lib.getChart) return;
    s.stage.querySelectorAll('.chartjs-figure-compact canvas').forEach(canvas => {
      const chart = lib.getChart(canvas);
      if (!chart || chart.options.maintainAspectRatio === false) return;
      chart.options.maintainAspectRatio = false;
      chart.resize();
    });
  }

  function frame() {
    queued = false;
    const all = force;
    force = false;
    const H = innerHeight;
    const phone = innerWidth <= PHONE;
    const root = document.documentElement;
    const atBottom = scrollY + H >= root.scrollHeight - 4;
    if (all) {
      // Layout pass: offset stages below a sticky section band.
      const heights = scenes.map(s => (s.head ? s.head.offsetHeight : 0));
      scenes.forEach((s, n) => s.el.style.setProperty('--md-scrolly-head', heights[n] + 'px'));
      scenes.forEach(fitCharts);
    }
    // Read every position first, then write, so scrollies never thrash layout.
    const picks = scenes.map(s => {
      const box = s.el.getBoundingClientRect();
      if (!all && (box.top > H * 1.5 || box.bottom < -H * 0.5)) return -1;
      if (atBottom && box.bottom <= H + 2) return s.steps.length - 1;
      let y = H * LINE_WIDE;
      if (phone && s.stage) {
        // The stage covers the top, so read from the free space below where
        // it is now (stuck under any sticky band, or still scrolling in).
        const under = s.stage.getBoundingClientRect().bottom;
        if (under > 0 && under < H) y = under + (H - under) * LINE_PHONE;
      }
      return crossed(s, y);
    });
    picks.forEach((index, n) => index >= 0 && activate(scenes[n], index));
  }

  function ask(all) {
    if (all) force = true;
    if (queued) return;
    queued = true;
    requestAnimationFrame(frame);
  }

  window.MarkataScrolly = {scan};
  addEventListener('scroll', () => ask(false), {passive: true});
  addEventListener('resize', () => ask(true));
  addEventListener('load', () => ask(true));
  addEventListener('pageshow', scan);
  addEventListener('view-transition-complete', scan);
  if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', scan, {once: true});
  else scan();
})();
