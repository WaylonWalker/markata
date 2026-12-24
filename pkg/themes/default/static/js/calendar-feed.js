(() => {
  'use strict';

  // View Transitions may remove and later reinsert this head script. Keep one
  // persistent initializer and only bind handlers to newly swapped roots.
  if (window.__markataCalendarFeedBootstrapped) return;
  window.__markataCalendarFeedBootstrapped = true;
  const calendarControllers = new WeakMap();

  const monthNames = [
    'January', 'February', 'March', 'April', 'May', 'June',
    'July', 'August', 'September', 'October', 'November', 'December'
  ];
  const weekdayNames = ['Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat'];
  const dropperHosts = new Set([
    'dropper.wayl.one',
    'dropper.waylonwalker.com',
    'dropper-dev.wayl.one'
  ]);

  // Smallest preview height worth showing: the date line plus a post row.
  const minPreviewHeight = 128;
  // Grace period for moving the pointer across the gap into a hover preview.
  const hoverCloseDelay = 150;

  const pad2 = (value) => String(value).padStart(2, '0');
  const dateKey = (year, month, day) => `${year}-${pad2(month + 1)}-${pad2(day)}`;

  function parseDate(value) {
    const match = /^(\d{4})-(\d{2})-(\d{2})$/.exec(value || '');
    if (!match) return null;

    const year = Number(match[1]);
    const month = Number(match[2]) - 1;
    const day = Number(match[3]);
    const candidate = new Date(year, month, day);

    if (
      candidate.getFullYear() !== year ||
      candidate.getMonth() !== month ||
      candidate.getDate() !== day
    ) {
      return null;
    }

    return { year, month, day };
  }

  function element(tag, className, text) {
    const node = document.createElement(tag);
    if (className) node.className = className;
    if (text !== undefined) node.textContent = text;
    return node;
  }

  function dropperThumbURL(raw) {
    if (!raw) return '';
    try {
      const url = new URL(raw, window.location.href);
      if (!dropperHosts.has(url.hostname.toLowerCase())) return '';

      const slash = url.pathname.lastIndexOf('/');
      const dot = url.pathname.lastIndexOf('.');
      if (dot <= slash) return '';

      const stem = url.pathname.slice(0, dot);
      if (!stem.endsWith('_thumb')) {
        url.pathname = `${stem}_thumb${url.pathname.slice(dot)}`;
      }
      for (const key of ['w', 'h', 'width', 'height']) url.searchParams.delete(key);
      return url.toString();
    } catch (error) {
      return '';
    }
  }

  function previewImageCandidates(raw) {
    const thumb = dropperThumbURL(raw);
    if (thumb && thumb !== raw) return [thumb, raw];
    return raw ? [thumb || raw] : [];
  }

  function postPreview(post) {
    const item = element('li', 'calendar-preview-post');
    const link = element('a', 'calendar-preview-link');
    link.href = post.href;

    const imageCandidates = previewImageCandidates(post.image);
    if (imageCandidates.length > 0) {
      const image = document.createElement('img');
      image.className = 'calendar-preview-image';
      image.alt = '';
      image.decoding = 'async';
      image.width = 72;
      image.height = 54;
      if (imageCandidates.length > 1) {
        image.addEventListener('error', () => {
          if (image.dataset.fallbackUsed === 'true') {
            image.hidden = true;
            return;
          }
          image.dataset.fallbackUsed = 'true';
          image.src = imageCandidates[1];
        });
      } else {
        image.addEventListener('error', () => { image.hidden = true; });
      }
      image.src = imageCandidates[0];
      link.append(image);
    }

    const copy = element('span', 'calendar-preview-copy');
    copy.append(element('strong', 'calendar-preview-title', post.title));
    if (post.description) {
      copy.append(element('span', 'calendar-preview-description', post.description));
    }
    link.append(copy);
    item.append(link);
    return item;
  }

  function renderPreview(details, year, month, day, posts) {
    const preview = element('div', 'calendar-day-preview');
    if (typeof preview.showPopover === 'function') preview.setAttribute('popover', 'manual');
    const dateLabel = `${monthNames[month]} ${day}, ${year}`;
    const postWord = posts.length === 1 ? 'post' : 'posts';
    preview.append(element('div', 'calendar-preview-summary', `${dateLabel} · ${posts.length} ${postWord}`));

    const postList = element('ul', 'calendar-day-posts');
    for (const post of posts) postList.append(postPreview(post));
    preview.append(postList);
    details.append(preview);
  }

  function closeDay(details) {
    const preview = details.querySelector('.calendar-day-preview[popover]');
    if (preview && preview.matches(':popover-open')) preview.hidePopover();
    details.open = false;
    delete details.dataset.calendarHoverPreview;
  }

  function positionPreview(details) {
    const preview = details.querySelector('.calendar-day-preview[popover]');
    if (!preview || !preview.matches(':popover-open')) return;
    const anchor = details.querySelector('summary').getBoundingClientRect();
    const width = document.documentElement.clientWidth;
    const height = document.documentElement.clientHeight;
    const edge = 8;
    const gap = 2;
    if (anchor.bottom <= 0 || anchor.top >= height || anchor.right <= 0 || anchor.left >= width) {
      closeDay(details);
      return;
    }
    const below = Math.max(0, height - edge - anchor.bottom - gap);
    const above = Math.max(0, anchor.top - edge - gap);
    // Use the same layout viewport for sizing and positioning (100vw can
    // include a classic vertical scrollbar).
    preview.style.maxWidth = `${Math.max(0, width - 2 * edge)}px`;
    const naturalHeight = preview.scrollHeight + preview.offsetHeight - preview.clientHeight;
    const opensAbove = naturalHeight > below && above > below;
    // In a short viewport neither side may fit a readable preview; keep a
    // usable minimum and let it overlap the day rather than show a strip.
    const minHeight = Math.min(naturalHeight, minPreviewHeight, Math.max(0, height - 2 * edge));
    preview.style.maxHeight = `${Math.max(opensAbove ? above : below, minHeight)}px`;
    const rect = preview.getBoundingClientRect();
    const left = Math.max(edge, Math.min(anchor.left + (anchor.width - rect.width) / 2, width - edge - rect.width));
    const top = opensAbove ? anchor.top - gap - rect.height : anchor.bottom + gap;
    preview.style.left = `${left}px`;
    preview.style.top = `${Math.max(edge, Math.min(top, height - edge - rect.height))}px`;
  }

  function showPreview(details) {
    const preview = details.querySelector('.calendar-day-preview[popover]');
    if (!preview) return;
    if (!preview.matches(':popover-open')) preview.showPopover();
    positionPreview(details);
  }

  function renderMonth(year, month, postsByDate, previewData) {
    const section = element('section', 'calendar-month');
    section.setAttribute('aria-labelledby', `calendar-${year}-${month + 1}`);

    const heading = element('h3', '', monthNames[month]);
    heading.id = `calendar-${year}-${month + 1}`;
    section.append(heading);

    const weekdayRow = element('div', 'calendar-weekdays');
    weekdayRow.setAttribute('aria-hidden', 'true');
    for (const weekday of weekdayNames) weekdayRow.append(element('span', '', weekday));
    section.append(weekdayRow);

    const grid = element('div', 'calendar-days');
    const firstWeekday = new Date(year, month, 1).getDay();
    const daysInMonth = new Date(year, month + 1, 0).getDate();

    for (let i = 0; i < firstWeekday; i += 1) {
      const blank = element('span', 'calendar-day-empty');
      blank.setAttribute('aria-hidden', 'true');
      grid.append(blank);
    }

    for (let day = 1; day <= daysInMonth; day += 1) {
      const key = dateKey(year, month, day);
      const posts = postsByDate.get(key) || [];
      const cell = element('div', 'calendar-day');

      if (posts.length === 0) {
        const quiet = element('span', 'calendar-day-quiet', String(day));
        quiet.setAttribute('aria-label', `${monthNames[month]} ${day}, ${year}`);
        cell.append(quiet);
        grid.append(cell);
        continue;
      }

      const details = document.createElement('details');
      const summary = document.createElement('summary');
      const postWord = posts.length === 1 ? 'post' : 'posts';
      details.dataset.postCount = String(posts.length);
      summary.setAttribute('aria-label', `${monthNames[month]} ${day}, ${year}: ${posts.length} ${postWord}`);
      summary.append(element('span', 'calendar-day-number', String(day)));

      const marker = element('span', 'calendar-day-marker');
      marker.setAttribute('aria-hidden', 'true');
      marker.style.setProperty('--calendar-density', String(Math.min(posts.length, 6)));
      summary.append(marker);

      if (posts.length > 1) {
        const count = element('span', 'calendar-day-count', String(posts.length));
        count.setAttribute('aria-hidden', 'true');
        summary.append(count);
      }

      details.append(summary);
      previewData.set(details, { year, month, day, posts });
      cell.append(details);
      grid.append(cell);
    }

    const usedCells = firstWeekday + daysInMonth;
    const trailingCells = (7 - (usedCells % 7)) % 7;
    for (let i = 0; i < trailingCells; i += 1) {
      const blank = element('span', 'calendar-day-empty');
      blank.setAttribute('aria-hidden', 'true');
      grid.append(blank);
    }

    section.append(grid);
    return section;
  }

  function renderCalendar(root, calendar, datedPosts) {
    const postsByDate = new Map();
    const years = new Set();
    const previewData = new WeakMap();

    for (const post of datedPosts) {
      const parsed = parseDate(post.date);
      if (!parsed) continue;

      years.add(parsed.year);
      const existing = postsByDate.get(post.date) || [];
      existing.push(post);
      postsByDate.set(post.date, existing);
    }

    const sortedYears = Array.from(years).sort((a, b) => b - a);
    if (sortedYears.length === 0) return false;

    const yearNav = element('nav', 'calendar-year-nav calendar-view-switch');
    yearNav.setAttribute('aria-label', 'Calendar year');
    const olderButton = element('button', 'calendar-year-step calendar-year-older');
    olderButton.type = 'button';
    const yearSelect = document.createElement('select');
    yearSelect.className = 'calendar-year-select';
    yearSelect.setAttribute('aria-label', 'Calendar year');
    const newerButton = element('button', 'calendar-year-step calendar-year-newer');
    newerButton.type = 'button';

    for (const year of sortedYears) {
      const option = document.createElement('option');
      option.value = String(year);
      option.textContent = String(year);
      yearSelect.append(option);
    }
    yearNav.append(olderButton, yearSelect, newerButton);

    const syncYearControls = (year) => {
      const index = sortedYears.indexOf(year);
      const olderYear = index >= 0 ? sortedYears[index + 1] : undefined;
      const newerYear = index > 0 ? sortedYears[index - 1] : undefined;

      yearSelect.value = String(year);
      olderButton.disabled = olderYear === undefined;
      newerButton.disabled = newerYear === undefined;
      olderButton.textContent = olderYear === undefined ? '← Older' : `← ${olderYear}`;
      newerButton.textContent = newerYear === undefined ? 'Newer →' : `${newerYear} →`;
    };

    const renderYear = (year, persistURL = true) => {
      if (!years.has(year)) year = sortedYears[0];

      const yearSection = element('section', 'calendar-year');
      const yearHeading = element('h2', '', String(year));
      yearHeading.id = `calendar-year-${year}`;
      yearSection.setAttribute('aria-labelledby', yearHeading.id);
      const yearHeader = element('header', 'calendar-year-header');
      yearHeader.append(yearHeading);
      const yearPosts = datedPosts.filter(post => post.date.startsWith(`${year}-`));
      const activeDays = new Set(yearPosts.map(post => post.date)).size;
      yearHeader.append(element('p', 'calendar-year-stats', `${yearPosts.length} posts · ${activeDays} publishing days`));
      yearSection.append(yearHeader);

      const months = element('div', 'calendar-months');
      for (let month = 0; month < 12; month += 1) {
        months.append(renderMonth(year, month, postsByDate, previewData));
      }
      yearSection.append(months);

      for (const details of calendar.querySelectorAll('.calendar-day details[open]')) closeDay(details);
      calendar.replaceChildren();
      if (sortedYears.length > 1) calendar.append(yearNav);
      calendar.append(yearSection);
      syncYearControls(year);
      if (persistURL) updateURLYear(year);
    };

    olderButton.addEventListener('click', () => {
      const currentIndex = sortedYears.indexOf(Number(yearSelect.value));
      const olderYear = sortedYears[currentIndex + 1];
      if (olderYear !== undefined) renderYear(olderYear);
    });
    newerButton.addEventListener('click', () => {
      const currentIndex = sortedYears.indexOf(Number(yearSelect.value));
      const newerYear = sortedYears[currentIndex - 1];
      if (newerYear !== undefined) renderYear(newerYear);
    });
    yearSelect.addEventListener('change', () => renderYear(Number(yearSelect.value)));

    const initialYear = calendarYearFromURL(sortedYears) || sortedYears[0];
    renderYear(initialYear, false);
    window.addEventListener('popstate', () => {
      renderYear(calendarYearFromURL(sortedYears) || sortedYears[0], false);
    });

    const ensurePreview = (details) => {
      if (details.querySelector('.calendar-day-preview')) return;
      const data = previewData.get(details);
      if (!data) return;
      renderPreview(details, data.year, data.month, data.day, data.posts);
    };

    const openExclusive = (details, interaction = 'interactive') => {
      if (details.open) {
        // Keyboard focus pins a preview that hover opened.
        if (interaction !== 'hover') delete details.dataset.calendarHoverPreview;
        return;
      }
      ensurePreview(details);
      for (const candidate of root.querySelectorAll('.calendar-day details[open]')) {
        if (candidate !== details) closeDay(candidate);
      }
      if (interaction === 'hover') details.dataset.calendarHoverPreview = 'true';
      else delete details.dataset.calendarHoverPreview;
      details.open = true;
      showPreview(details);
    };

    // The top-layer preview stays a DOM descendant of its details, so pointer
    // events from either the day or the preview bubble through it.
    let hoverClose = null;
    const cancelHoverClose = () => {
      if (!hoverClose) return;
      window.clearTimeout(hoverClose.timer);
      hoverClose = null;
    };
    const scheduleHoverClose = (details) => {
      cancelHoverClose();
      const timer = window.setTimeout(() => {
        hoverClose = null;
        if (details.dataset.calendarHoverPreview === 'true' && !details.matches(':hover')) closeDay(details);
      }, hoverCloseDelay);
      hoverClose = { details, timer };
    };

    calendar.addEventListener('pointerover', (event) => {
      const hovered = event.target.closest('.calendar-day details');
      if (hoverClose && hovered === hoverClose.details) cancelHoverClose();
      if (!window.matchMedia('(hover: hover) and (pointer: fine)').matches) return;
      const summary = event.target.closest('.calendar-day details > summary');
      if (!summary || !calendar.contains(summary)) return;
      openExclusive(summary.parentElement, 'hover');
    });

    calendar.addEventListener('pointerout', (event) => {
      if (event.pointerType === 'touch') return;
      const details = event.target.closest('.calendar-day details');
      if (!details || details.dataset.calendarHoverPreview !== 'true') return;
      if (event.relatedTarget instanceof Node && details.contains(event.relatedTarget)) return;
      scheduleHoverClose(details);
    });

    calendar.addEventListener('focusin', (event) => {
      const details = event.target.closest('.calendar-day details');
      // Pointer activation is handled by the summary's native click. Opening
      // on pointer-induced focus would immediately toggle it closed on touch.
      if (details && calendar.contains(details) && event.target.matches(':focus-visible')) {
        openExclusive(details, 'interactive');
      }
    });

    calendar.addEventListener('click', (event) => {
      const summary = event.target.closest('.calendar-day details > summary');
      if (!summary || !calendar.contains(summary)) return;
      const details = summary.parentElement;
      if (details && details.dataset.calendarHoverPreview === 'true') {
        event.preventDefault();
        delete details.dataset.calendarHoverPreview;
      }
    });

    calendar.addEventListener('toggle', (event) => {
      const opened = event.target;
      if (!(opened instanceof HTMLDetailsElement)) return;
      if (!opened.open) {
        closeDay(opened);
        return;
      }
      ensurePreview(opened);
      for (const details of root.querySelectorAll('.calendar-day details[open]')) {
        if (details !== opened) closeDay(details);
      }
      showPreview(opened);
    }, true);

    return true;
  }

  function calendarModeFromURL(defaultMode = 'list') {
    try {
      const mode = new URLSearchParams(window.location.search).get('view');
      return mode === 'calendar' || mode === 'list' ? mode : defaultMode;
    } catch (error) {
      return defaultMode;
    }
  }

  function calendarYearFromURL(years) {
    try {
      const raw = new URLSearchParams(window.location.search).get('year');
      if (!/^\d{4}$/.test(raw || '')) return null;
      const year = Number(raw);
      return years.includes(year) ? year : null;
    } catch (error) {
      return null;
    }
  }

  function updateURLMode(mode, defaultMode = 'list') {
    try {
      const url = new URL(window.location.href);
      if (mode === 'calendar') url.searchParams.set('view', 'calendar');
      else if (defaultMode === 'calendar') url.searchParams.set('view', 'list');
      else if (['calendar', 'list'].includes(url.searchParams.get('view'))) url.searchParams.delete('view');
      if (url.toString() !== window.location.href) window.history.pushState(window.history.state, '', url.toString());
    } catch (error) {
      // URL state is progressive enhancement only.
    }
  }

  function updateURLYear(year) {
    try {
      const url = new URL(window.location.href);
      url.searchParams.set('year', String(year));
      if (url.toString() !== window.location.href) window.history.pushState(window.history.state, '', url.toString());
    } catch (error) {
      // URL state is progressive enhancement only.
    }
  }

  function primaryNodesFor(root, sourceList) {
    const nodes = Array.from(root.querySelectorAll('[data-calendar-primary]'));
    for (const child of root.children) {
      if (child.classList.contains('pagination') || child.classList.contains('pagination-infinite') || child.classList.contains('feed-empty')) {
        if (!nodes.includes(child)) nodes.push(child);
      }
    }
    if (nodes.length === 0 && sourceList) nodes.push(sourceList);
    return nodes;
  }

  function initialize(root) {
    if (calendarControllers.has(root)) return;
    const sourceList = root.querySelector('[data-calendar-list]');
    const calendar = root.querySelector('[data-calendar-years]');
    const switcher = root.querySelector('[data-calendar-switch]');
    const calendarSource = root.getAttribute('data-calendar-src') || '';
    const errorMessage = root.querySelector('[data-calendar-error]');
    if ((!sourceList && !calendarSource) || !calendar || !switcher) return;

    let datedPosts = null;
    let postsPromise = null;
    const loadDatedPosts = async () => {
      if (datedPosts) return datedPosts;

      if (sourceList) {
        datedPosts = [];
        for (const item of sourceList.querySelectorAll('[data-calendar-post]')) {
          const date = item.getAttribute('data-date') || '';
          const link = item.querySelector('a[href]');
          if (!parseDate(date) || !link) continue;
          datedPosts.push({
            date,
            href: link.href,
            title: link.textContent.trim() || link.href,
            description: item.getAttribute('data-description') || '',
            image: item.getAttribute('data-image') || ''
          });
        }
        return datedPosts;
      }

      if (!postsPromise) {
        postsPromise = fetch(calendarSource, { headers: { Accept: 'application/json' } })
          .then((response) => {
            if (!response.ok) throw new Error(`Calendar request failed (${response.status})`);
            return response.json();
          })
          .then((payload) => {
            const items = Array.isArray(payload) ? payload : payload.items;
            if (!Array.isArray(items)) throw new Error('Calendar response has no items');
            return items.filter((item) => parseDate(item.date) && item.href).map((item) => ({
              date: item.date,
              href: new URL(item.href, window.location.href).href,
              title: item.title || item.href,
              description: item.description || '',
              image: item.image || ''
            }));
          });
      }

      try {
        datedPosts = await postsPromise;
        return datedPosts;
      } catch (error) {
        postsPromise = null;
        throw error;
      }
    };

    let calendarRendered = false;
    let calendarPromise = null;
    const ensureCalendar = async () => {
      if (calendarRendered) return true;
      if (!calendarPromise) {
        calendarPromise = loadDatedPosts().then((posts) => renderCalendar(root, calendar, posts));
      }
      try {
        calendarRendered = await calendarPromise;
        return calendarRendered;
      } catch (error) {
        calendarPromise = null;
        return false;
      }
    };

    const defaultMode = root.getAttribute('data-calendar-default') === 'calendar' ? 'calendar' : 'list';
    const primaryNodes = primaryNodesFor(root, sourceList);
    const sourceIsPrimary = primaryNodes.includes(sourceList);
    const buttons = Array.from(switcher.querySelectorAll('[data-calendar-mode]'));
    let modeRequest = 0;
    const setMode = async (mode, persistURL = true) => {
      const request = ++modeRequest;
      const calendarMode = mode === 'calendar';
      if (calendarMode) {
        const ready = await ensureCalendar();
        // A later click or navigation wins over an outstanding JSON request.
        if (request !== modeRequest || !root.isConnected) return;
        if (!ready) {
          if (errorMessage) errorMessage.hidden = false;
          return;
        }
      }
      if (request !== modeRequest || !root.isConnected) return;
      if (!calendarMode) {
        for (const details of calendar.querySelectorAll('.calendar-day details[open]')) closeDay(details);
      }
      calendar.hidden = !calendarMode;
      for (const node of primaryNodes) node.hidden = calendarMode;
      if (!sourceIsPrimary && sourceList) sourceList.hidden = true;
      if (!calendarMode && errorMessage) errorMessage.hidden = true;

      for (const button of buttons) {
        button.setAttribute('aria-pressed', button.getAttribute('data-calendar-mode') === mode ? 'true' : 'false');
      }

      if (persistURL && root.hasAttribute('data-calendar-url-state')) updateURLMode(mode, defaultMode);
    };

    for (const button of buttons) button.addEventListener('click', () => {
      void setMode(button.getAttribute('data-calendar-mode'));
    });

    const initialMode = root.hasAttribute('data-calendar-url-state') ? calendarModeFromURL(defaultMode) : defaultMode;

    calendarControllers.set(root, () => {
      const mode = calendarModeFromURL(defaultMode);
      void setMode(mode, false);
    });
    switcher.hidden = false;
    void setMode(initialMode, false);
  }

  function initializeAll() {
    for (const root of document.querySelectorAll('[data-calendar-feed]')) initialize(root);
  }

  // A single popstate listener avoids retaining detached calendar roots after
  // repeated SPA navigations. The WeakMap contains only live root controllers.
  window.addEventListener('popstate', () => {
    for (const root of document.querySelectorAll('[data-calendar-feed]')) {
      const restoreMode = calendarControllers.get(root);
      if (restoreMode) restoreMode();
    }
  });
  // Query only live calendars; these shared listeners do not retain SPA roots.
  const openDays = () => document.querySelectorAll('[data-calendar-years] .calendar-day details[open]');
  const repositionOpenDays = () => {
    for (const details of openDays()) positionPreview(details);
  };
  window.addEventListener('resize', repositionOpenDays);
  document.addEventListener('scroll', (event) => {
    if (event.target instanceof Element && event.target.closest('.calendar-day-preview')) return;
    repositionOpenDays();
  }, { capture: true, passive: true });
  // Capture so outside controls that stop propagation (theme picker, sidebar
  // toggles) still dismiss a preview that would otherwise sit above them.
  document.addEventListener('click', (event) => {
    for (const details of openDays()) {
      if (!details.contains(event.target)) closeDay(details);
    }
  }, true);
  document.addEventListener('focusout', (event) => {
    // A null relatedTarget can mean a pointer interaction with a scrollbar
    // or focus leaving the browser; neither should dismiss a reading preview.
    if (!(event.relatedTarget instanceof Element)) return;
    for (const details of openDays()) {
      if (details.contains(event.target) && !details.contains(event.relatedTarget)) closeDay(details);
    }
  });
  document.addEventListener('keydown', (event) => {
    if (event.key !== 'Escape' || event.defaultPrevented) return;
    for (const details of openDays()) {
      if (details.contains(document.activeElement)) details.querySelector('summary').focus();
      closeDay(details);
    }
  });
  window.addEventListener('view-transition-complete', initializeAll);
  if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', initializeAll, { once: true });
  } else {
    initializeAll();
  }
})();
