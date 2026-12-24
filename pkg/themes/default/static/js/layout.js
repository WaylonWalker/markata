/**
 * Layout System JavaScript
 * Handles sidebar toggle, mobile menu, and keyboard navigation
 */

(function() {
  'use strict';

  // DOM elements
  const toggle = document.querySelector('.mobile-menu-toggle');
  const sidebar = document.querySelector('.layout-sidebar');
  const overlay = document.querySelector('.sidebar-overlay');
  const body = document.body;

  if (!toggle || !sidebar) return;

  /**
   * Toggle sidebar open/closed state
   */
  function toggleSidebar() {
    const isOpen = sidebar.dataset.open === 'true';
    setSidebarState(!isOpen);
  }

  /**
   * Set sidebar state
   * @param {boolean} open - Whether sidebar should be open
   */
  function setSidebarState(open) {
    sidebar.dataset.open = open;
    toggle.setAttribute('aria-expanded', open);
    body.classList.toggle('sidebar-open', open);

    if (open) {
      // Focus first link in sidebar for accessibility
      const firstLink = sidebar.querySelector('a');
      if (firstLink) {
        firstLink.focus();
      }
    } else {
      // Return focus to toggle button
      toggle.focus();
    }
  }

  /**
   * Close sidebar
   */
  function closeSidebar() {
    setSidebarState(false);
  }

  // Toggle button click
  toggle.addEventListener('click', toggleSidebar);

  // Overlay click closes sidebar
  if (overlay) {
    overlay.addEventListener('click', closeSidebar);
  }

  // Escape key closes sidebar
  document.addEventListener('keydown', function(e) {
    if (e.key === 'Escape' && sidebar.dataset.open === 'true') {
      closeSidebar();
    }
  });

  // Close sidebar when clicking a link (mobile)
  sidebar.addEventListener('click', function(e) {
    if (e.target.matches('a') && window.innerWidth < 1024) {
      closeSidebar();
    }
  });

  // Handle window resize
  let resizeTimeout;
  window.addEventListener('resize', function() {
    clearTimeout(resizeTimeout);
    resizeTimeout = setTimeout(function() {
      // Close mobile sidebar if window is resized to desktop
      if (window.innerWidth >= 1024 && sidebar.dataset.open === 'true') {
        closeSidebar();
      }
    }, 100);
  });

  // Trap focus within sidebar when open (accessibility)
  sidebar.addEventListener('keydown', function(e) {
    if (e.key !== 'Tab' || sidebar.dataset.open !== 'true') return;

    const focusableElements = sidebar.querySelectorAll(
      'a[href], button, [tabindex]:not([tabindex="-1"])'
    );
    const firstElement = focusableElements[0];
    const lastElement = focusableElements[focusableElements.length - 1];

    if (e.shiftKey && document.activeElement === firstElement) {
      e.preventDefault();
      lastElement.focus();
    } else if (!e.shiftKey && document.activeElement === lastElement) {
      e.preventDefault();
      firstElement.focus();
    }
  });
})();

/**
 * Theme Toggle
 * Handles light/dark theme switching with localStorage persistence.
 * Supports intelligent palette mapping where different palettes can be used
 * for light and dark modes.
 *
 * CSS Variables used:
 * - --palette-light: Name of the light mode palette
 * - --palette-dark: Name of the dark mode palette
 */
(function() {
  'use strict';

  const toggle = document.querySelector('.theme-toggle');
  if (!toggle) return;

  // palette-switcher.js owns mode and palette state (including visitor theme
  // picks restored in <head>). Legacy toggles delegate to it instead of
  // resetting data-palette to the site defaults.
  if (document.querySelector('.theme-switcher, [data-theme-picker]')) {
    toggle.addEventListener('click', () => {
      const switcher = window.markata && window.markata.paletteSwitcher;
      if (switcher) switcher.toggleColorMode();
    });
    return;
  }

  const STORAGE_KEY = 'theme';
  const DARK_CLASS = 'dark';

  function getFallbackMode() {
    if (typeof window !== 'undefined' && window.__markataThemeFallbackMode === 'light') {
      return 'light';
    }
    return 'dark';
  }

  /**
   * Get palette names from CSS custom properties
   * @returns {{light: string, dark: string}} Palette names
   */
  function getPaletteNames() {
    const styles = getComputedStyle(document.documentElement);
    return {
      light: styles.getPropertyValue('--palette-light').trim().replace(/"/g, '') || 'default-light',
      dark: styles.getPropertyValue('--palette-dark').trim().replace(/"/g, '') || 'default-dark'
    };
  }

  /**
   * Get current theme preference
   * @returns {string} 'dark' or 'light'
   */
  function getTheme() {
    // Check localStorage first
    let stored = null;
    try {
      stored = localStorage.getItem(STORAGE_KEY) || localStorage.getItem('color-mode');
    } catch (_) {
      // Storage can be blocked; fall through to the resolved mode.
    }
    if (stored === 'light' || stored === 'dark') return stored;

    // theme-bootstrap.html already resolved the system preference and the
    // configured fallback before first paint.
    const resolved = document.documentElement.dataset.theme;
    if (resolved === 'light' || resolved === 'dark') return resolved;
    return getFallbackMode();
  }

  /**
   * Set theme
   * @param {string} theme - 'dark' or 'light'
   */
  function setTheme(theme, persist = true) {
    const root = document.documentElement;
    const palettes = getPaletteNames();

    // Set data-theme attribute (used by CSS for styling)
    root.dataset.theme = theme;

    // Set data-palette attribute for the current palette name
    root.dataset.palette = theme === 'dark' ? palettes.dark : palettes.light;

    // Toggle dark class for backward compatibility
    root.classList.toggle(DARK_CLASS, theme === 'dark');

    // Persist only an explicit visitor choice, so the system preference
    // keeps applying until the visitor toggles the mode.
    if (persist) {
      try {
        localStorage.setItem(STORAGE_KEY, theme);
        localStorage.setItem('color-mode', theme);
      } catch (_) {
        // Keep the change for this page when storage is unavailable.
      }
    }

    // Update toggle button aria-label
    const label = theme === 'dark'
      ? `Switch to light mode (${palettes.light})`
      : `Switch to dark mode (${palettes.dark})`;
    toggle.setAttribute('aria-label', label);

    // Dispatch custom event for other scripts to listen to
    window.dispatchEvent(new CustomEvent('theme-change', {
      detail: {
        theme: theme,
        palette: theme === 'dark' ? palettes.dark : palettes.light,
        palettes: palettes
      }
    }));
  }

  /**
   * Toggle between light and dark themes
   */
  function toggleTheme() {
    const current = getTheme();
    setTheme(current === 'dark' ? 'light' : 'dark');
  }

  // Initialize theme on page load
  setTheme(getTheme(), false);

  // Toggle button click
  toggle.addEventListener('click', toggleTheme);

  // Expose theme API globally for programmatic control
  window.markata = window.markata || {};
  window.markata.theme = {
    get: getTheme,
    set: setTheme,
    toggle: toggleTheme,
    getPalettes: getPaletteNames
  };
})();
