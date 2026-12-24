(() => {
  const collator = new Intl.Collator(undefined, { numeric: true, sensitivity: 'base' });
  const numberPattern = /^[+-]?(?:\d+\.?\d*|\.\d+)(?:e[+-]?\d+)?%?$/i;

  // A Markdown container opts in to search; ordinary tables retain existing sorting.
  const searches = new WeakMap();

  function initializeSearch(table) {
    const wrapper = table.parentElement;
    if (!wrapper?.classList.contains('md-table') ||
        wrapper.querySelectorAll(':scope > table').length !== 1 ||
        table.tBodies.length !== 1) return;
    const body = table.tBodies[0];
    const header = table.tHead?.rows[table.tHead.rows.length - 1];
    if (!header || Array.from(header.cells).some(cell => cell.colSpan !== 1 || cell.rowSpan !== 1)) return;
    const rows = () => Array.from(body.rows);
    if (rows().some(row => row.cells.length !== header.cells.length ||
        Array.from(row.cells).some(cell => cell.colSpan !== 1 || cell.rowSpan !== 1))) return;

    const previous = searches.get(table);
    if (previous?.toolbar.parentElement === wrapper && previous.body === body && previous.header === header) {
      previous.apply();
      return;
    }
    // Preview replacement can retain the container while replacing the table.
    wrapper.querySelectorAll(':scope > [data-markata-table-search]').forEach(node => node.remove());
    const toolbar = document.createElement('div');
    toolbar.setAttribute('data-markata-table-search', '');
    const label = document.createElement('label');
    const input = document.createElement('input');
    input.type = 'search';
    input.placeholder = 'Search rows';
    label.append('Search rows ', input);

    const columnLabel = document.createElement('label');
    const column = document.createElement('select');
    const all = document.createElement('option');
    all.value = '';
    all.textContent = 'All columns';
    column.append(all);
    Array.from(header.cells).forEach((cell, index) => {
      const option = document.createElement('option');
      option.value = String(index);
      option.textContent = cell.textContent.trim() || 'Column ' + (index + 1);
      column.append(option);
    });
    columnLabel.append('Column ', column);
    const reset = document.createElement('button');
    reset.type = 'button';
    reset.textContent = 'Clear search';
    const status = document.createElement('span');
    status.setAttribute('role', 'status');
    status.setAttribute('aria-live', 'polite');
    toolbar.append(label, columnLabel, reset, status);

    function apply() {
      const query = input.value.trim().toLocaleLowerCase();
      const current = rows();
      let visible = 0;
      current.forEach(row => {
        // Only restore rows hidden by this feature, not authored hidden rows.
        if (row.hasAttribute('data-markata-search-hidden')) {
          row.removeAttribute('data-markata-search-hidden');
          row.hidden = false;
        }
        if (row.hidden) return;
        const cells = column.value === '' ? Array.from(row.cells) : [row.cells[Number(column.value)]];
        const match = !query || cells.some(cell => cell?.textContent.toLocaleLowerCase().includes(query));
        if (!match) {
          row.setAttribute('data-markata-search-hidden', '');
          row.hidden = true;
        } else {
          visible++;
        }
      });
      status.textContent = visible + ' of ' + current.length + ' rows';
    }
    input.addEventListener('input', apply);
    column.addEventListener('change', apply);
    reset.addEventListener('click', () => {
      input.value = '';
      column.value = '';
      apply();
      input.focus();
    });
    wrapper.insertBefore(toolbar, table);
    searches.set(table, { toolbar, body, header, apply });
    apply();
  }

  function initializeTables(root) {
    const selector = root === document ? '.post-content table thead' : 'table thead';
    root.querySelectorAll(selector).forEach((head) => {
      const table = head.closest('table');
      const body = table?.tBodies[0];
      const headerRow = head.rows[head.rows.length - 1];
      if (!table || !body || !headerRow) return;

      initializeSearch(table);

      Array.from(headerRow.cells).forEach((cell, column) => {
        const label = cell.textContent.trim();
        // Sorting controls may wrap formatted text but must not swallow
        // links, nested controls, or incorrectly indexed spanning headers.
        if (!label || cell.tagName !== 'TH' || cell.colSpan !== 1 || cell.dataset.sortableInitialized === 'true' ||
            cell.querySelector('a, button, input, select, textarea, [tabindex]')) return;

        const button = document.createElement('button');
        button.type = 'button';
        button.className = 'table-sort-button';
        button.setAttribute('aria-label', `Sort by ${label}`);
        // Preserve <code>, <em>, <abbr>, and other authored heading markup.
        // Replacing the header with its text lost these details and links.
        while (cell.firstChild) button.appendChild(cell.firstChild);
        cell.appendChild(button);
        cell.setAttribute('aria-sort', 'none');

        button.addEventListener('click', () => {
        const ascending = cell.getAttribute('aria-sort') !== 'ascending';
        headerRow.querySelectorAll('th').forEach((header) => {
          if (header !== cell) header.setAttribute('aria-sort', 'none');
        });
        cell.setAttribute('aria-sort', ascending ? 'ascending' : 'descending');

        const rows = Array.from(body.rows).map((row, index) => ({
          row,
          index,
          value: row.cells[column]?.textContent.trim() ?? '',
        }));
        const values = rows.map(({ value }) => value.replace(/[,\s%]/g, ''));
        const numeric = values.length > 0 && values.every((value) => value === '' || numberPattern.test(value));

        rows.sort((a, b) => {
          if (!a.value) return b.value ? 1 : a.index - b.index;
          if (!b.value) return -1;
          const result = numeric
            ? Number(a.value.replace(/[,\s%]/g, '')) - Number(b.value.replace(/[,\s%]/g, ''))
            : collator.compare(a.value, b.value);
          return (ascending ? result : -result) || a.index - b.index;
        });
        rows.forEach(({ row }) => body.append(row));
        });
        cell.dataset.sortableInitialized = 'true';
      });
    });
  }

  window.markataInitSortableTables = initializeTables;
  initializeTables(document);
  window.addEventListener('view-transition-complete', () => initializeTables(document));
  document.addEventListener('markata:content-decrypted', (event) => {
    if (event.detail?.container) initializeTables(event.detail.container);
  });
})();
