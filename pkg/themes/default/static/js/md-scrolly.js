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
  let header = -1;

  function scan() {
    scenes = scenes.filter(s => s.el.isConnected);
    document.querySelectorAll('.md-scrolly').forEach(el => {
      if (scenes.some(s => s.el === el)) return;
      const steps = kids(el, 'md-step');
      if (!steps.length) return;
      const stage = kids(el, 'md-stage')[0] || null;
      const head = el.closest('.md-section.sticky')?.querySelector(':scope > .md-section-head > h2') || null;
      const s = {el, steps, stage, head, active: -1, focus: -1, headPx: -1, copied: [], base: stage ? Object.assign({}, stage.dataset) : {}};
      // The live stage spans one grid row per step (internal, not a token).
      el.style.setProperty('--md-scrolly-steps', String(steps.length));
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

  // Sticky bands and stages sit under the site header only while it really
  // sticks: a .site-header--sticky class can be overridden (docs layout).
  function headerOffset() {
    const el = document.querySelector('.site-header');
    if (!el) return 0;
    const css = getComputedStyle(el);
    if (css.position !== 'sticky' && css.position !== 'fixed') return 0;
    return Math.max(0, Math.round((parseFloat(css.top) || 0) + el.offsetHeight));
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
    // A removed scrolly reads as a zero rect; drop it before it can match.
    scenes = scenes.filter(s => s.el.isConnected);
    const H = innerHeight;
    const phone = innerWidth <= PHONE;
    const root = document.documentElement;
    const atBottom = scrollY + H >= root.scrollHeight - 4;
    // Reads first: band heights and every pick, then all writes below.
    const heads = all ? scenes.map(s => (s.head ? s.head.offsetHeight : 0)) : null;
    const headerPx = all ? headerOffset() : null;
    const picks = scenes.map(s => {
      const box = s.el.getBoundingClientRect();
      if (!all && (box.top > H * 1.5 || box.bottom < -H * 0.5)) return -1;
      const under = phone && s.stage ? s.stage.getBoundingClientRect().bottom : 0;
      if (s.focus >= 0) {
        // Keyboard focus wins while its step is in view (not under the stage).
        const r = s.steps[s.focus].getBoundingClientRect();
        if (r.top < H && r.bottom > Math.max(0, under)) return s.focus;
        s.focus = -1;
      }
      if (atBottom && box.bottom <= H + 2) return s.steps.length - 1;
      let y = H * LINE_WIDE;
      // On phones the stage covers the top, so read from the free space below
      // where it is now (stuck under any sticky band, or still scrolling in).
      if (under > 0 && under < H) y = under + (H - under) * LINE_PHONE;
      return crossed(s, y);
    });
    picks.forEach((index, n) => index >= 0 && activate(scenes[n], index));
    if (heads) {
      // Offset stages below a sticky section band; re-measure if it moved.
      let moved = false;
      if (headerPx !== header) {
        header = headerPx;
        root.style.setProperty('--md-header-offset', headerPx + 'px');
        moved = true;
      }
      scenes.forEach((s, n) => {
        if (s.headPx === heads[n]) return;
        s.headPx = heads[n];
        s.el.style.setProperty('--md-scrolly-head', heads[n] + 'px');
        moved = true;
      });
      scenes.forEach(fitCharts);
      if (moved) ask(true);
    }
  }

  function ask(all) {
    if (all) force = true;
    if (queued) return;
    queued = true;
    requestAnimationFrame(frame);
  }

  window.MarkataScrolly = {scan};
  // Remember the step that holds keyboard focus; never move focus.
  document.addEventListener('focusin', e => {
    const step = e.target.closest && e.target.closest('.md-scrolly > .md-step');
    scenes.forEach(s => { s.focus = step ? s.steps.indexOf(step) : -1; });
    if (step) ask(false);
  });
  document.addEventListener('focusout', () => scenes.forEach(s => { s.focus = -1; }));
  addEventListener('scroll', () => ask(false), {passive: true});
  addEventListener('resize', () => ask(true));
  addEventListener('load', () => ask(true));
  addEventListener('pageshow', scan);
  addEventListener('view-transition-complete', scan);
  if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', scan, {once: true});
  else scan();
})();
