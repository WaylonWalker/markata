// Progressive enhancement for the server-rendered CMS list (/cms). The page
// works without this script; it applies filters as they change and swaps the
// list regions in place instead of reloading the page. See
// spec/spec/EDITOR_CMS.md.
(function () {
  'use strict';
  var doc = document;
  doc.documentElement.classList.add('js');
  // Same registration as the editor (cms-flows.js): phones start here, so the
  // CMS must make the app installable and enable the share target.
  if ('serviceWorker' in navigator && (location.protocol === 'https:' || location.hostname === 'localhost' || location.hostname === '127.0.0.1')) {
    navigator.serviceWorker.register('/sw.js', { scope: '/' }).catch(function () {});
  }
  var form = doc.querySelector('.cms-filters');
  if (!form || !window.fetch || !window.DOMParser || !window.history || !window.URL) return;
  var listPath = new URL(form.action, location.href).pathname;
  var regions = ['feeds', 'status', 'results', 'detail'];
  var pending = null;
  var timer = 0;

  function region(root, name) {
    return root.querySelector('[data-region="' + name + '"]');
  }

  function syncForm(next) {
    if (!next) return;
    Array.prototype.forEach.call(next.elements, function (field) {
      var mine = field.name && form.elements.namedItem(field.name);
      if (mine && mine !== doc.activeElement && 'value' in mine) mine.value = field.value;
    });
  }

  function swap(next) {
    regions.forEach(function (name) {
      var fresh = region(next, name);
      var current = region(doc, name);
      if (fresh && current) current.replaceWith(fresh);
    });
    doc.body.className = next.body.className;
    doc.title = next.title;
    var notice = doc.querySelector('.cms-notice');
    if (notice) notice.remove();
    syncForm(next.querySelector('.cms-filters'));
  }

  function load(url, mode) {
    if (pending) pending.abort();
    var controller = window.AbortController ? new AbortController() : null;
    pending = controller;
    doc.body.setAttribute('aria-busy', 'true');
    return fetch(url, { credentials: 'same-origin', headers: { Accept: 'text/html' }, signal: controller && controller.signal })
      .then(function (response) {
        if (!response.ok) throw new Error('HTTP ' + response.status);
        return response.text();
      })
      .then(function (text) {
        swap(new DOMParser().parseFromString(text, 'text/html'));
        if (mode === 'push') history.pushState(null, '', url);
        else if (mode === 'replace') history.replaceState(null, '', url);
      })
      .catch(function (error) {
        if (!error || error.name !== 'AbortError') location.assign(url);
      })
      .then(function () {
        if (pending === controller) {
          pending = null;
          doc.body.removeAttribute('aria-busy');
        }
      });
  }

  function formURL() {
    var url = new URL(form.action, location.href);
    var params = new URLSearchParams();
    Array.prototype.forEach.call(form.elements, function (field) {
      if (field.name && field.value) params.set(field.name, field.value);
    });
    url.search = params.toString();
    return url.href;
  }

  form.addEventListener('submit', function (event) {
    event.preventDefault();
    clearTimeout(timer);
    load(formURL(), 'push');
  });
  form.addEventListener('change', function (event) {
    if (event.target.name === 'q') return;
    clearTimeout(timer);
    load(formURL(), 'push');
  });
  form.addEventListener('input', function (event) {
    if (event.target.name !== 'q') return;
    clearTimeout(timer);
    timer = setTimeout(function () { load(formURL(), 'replace'); }, 300);
  });

  doc.addEventListener('click', function (event) {
    if (event.defaultPrevented || event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;
    var link = event.target.closest && event.target.closest('a[href]');
    if (!link || link.target || link.hasAttribute('download')) return;
    var url = new URL(link.href, location.href);
    if (url.origin !== location.origin || url.pathname !== listPath) return;
    event.preventDefault();
    var opensPost = url.searchParams.has('post');
    load(url.href, 'push').then(function () {
      if (opensPost && window.matchMedia('(max-width: 759px)').matches) window.scrollTo(0, 0);
    });
  });

  window.addEventListener('popstate', function () { load(location.href, null); });

  doc.addEventListener('keydown', function (event) {
    if (event.key !== '/' || event.metaKey || event.ctrlKey || event.altKey) return;
    var tag = (doc.activeElement && doc.activeElement.tagName) || '';
    if (/^(INPUT|TEXTAREA|SELECT)$/.test(tag) || (doc.activeElement && doc.activeElement.isContentEditable)) return;
    var search = form.elements.namedItem('q');
    if (search) {
      event.preventDefault();
      search.focus();
    }
  });
})();
