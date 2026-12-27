// SPDX-FileCopyrightText: 2026 ani-web contributors
// SPDX-License-Identifier: GPL-3.0-or-later

/* global AniPlayer */
(() => {
  'use strict';

  const GENRES = [
    'Action', 'Adventure', 'Comedy', 'Drama', 'Ecchi', 'Fantasy', 'Horror',
    'Mahou Shoujo', 'Mecha', 'Music', 'Mystery', 'Psychological', 'Romance',
    'Sci-Fi', 'Slice of Life', 'Sports', 'Supernatural', 'Thriller',
  ];

  const ADULT_PROVIDER_PREFIXES = ['watchhentai:', 'oppai-stream:', 'hentaihaven:', 'hanime:'];

  function isAdultShowId(showId) {
    const s = String(showId || '').trim().toLowerCase();
    return s !== '' && ADULT_PROVIDER_PREFIXES.some((p) => s.startsWith(p));
  }

  function isItemAdult(item) {
    if (!item || typeof item !== 'object') return false;
    if (item.is_adult || item.isAdult) return true;
    if (item.media && (item.media.is_adult || item.media.isAdult)) return true;
    if (isAdultShowId(item.show_id || item.miruro_id || '')) return true;
    const alId = Number(item.anilist_id || item.media_id || item.id || 0);
    if (alId > 0 && typeof state !== 'undefined' && state.anilistEntries) {
      const entry = state.anilistEntries.get(alId);
      if (entry && entry.media && (entry.media.is_adult || entry.media.isAdult)) return true;
    }
    return false;
  }

  function isVisibleUnderNsfw(item) {
    return state.nsfw || !isItemAdult(item);
  }

  const STATUS_LABELS = {
    CURRENT: 'Watching',
    PLANNING: 'Planning',
    COMPLETED: 'Completed',
    PAUSED: 'Paused',
    DROPPED: 'Dropped',
    REPEATING: 'Rewatching',
  };

  const GENRE_COLORS = ['#f47521', '#2abdbb', '#3db4f2', '#e5a00d', '#e5484d', '#7c6ff6'];
  const STATUS_COLORS = {
    CURRENT: '#3db4f2',
    PLANNING: '#9aa1b2',
    COMPLETED: '#2abdbb',
    PAUSED: '#e5a00d',
    DROPPED: '#e5484d',
    REPEATING: '#f47521',
  };

  const MEDIA_FORMAT_LABELS = {
    TV: 'TV',
    TV_SHORT: 'TV Short',
    MOVIE: 'Movie',
    SPECIAL: 'Special',
    OVA: 'OVA',
    ONA: 'ONA',
    MUSIC: 'Music',
  };

  function formatMediaFormat(fmt) {
    if (!fmt) return '';
    return MEDIA_FORMAT_LABELS[fmt] || String(fmt).replace(/_/g, ' ');
  }

  const MEDIA_STATUS_LABELS = {
    RELEASING: 'Airing',
    FINISHED: 'Finished',
    NOT_YET_RELEASED: 'Upcoming',
    HIATUS: 'Hiatus',
    CANCELLED: 'Cancelled',
  };

  function formatMediaStatus(st) {
    if (!st) return '';
    return MEDIA_STATUS_LABELS[st] || String(st).replace(/_/g, ' ');
  }

  const ICONS = {
    play: '<svg width="16" height="16" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><path d="M7.5 4.8a1 1 0 0 1 1.52-.85l10.6 6.7a1 1 0 0 1 0 1.7l-10.6 6.7A1 1 0 0 1 7.5 18.2V4.8Z"/></svg>',
    playLg: '<svg width="20" height="20" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><path d="M8 5.2a1 1 0 0 1 1.52-.85l9.8 6.8a1 1 0 0 1 0 1.7l-9.8 6.8A1 1 0 0 1 8 18.8V5.2Z"/></svg>',
    plus: '<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" aria-hidden="true"><line x1="12" y1="5" x2="12" y2="19"/><line x1="5" y1="12" x2="19" y2="12"/></svg>',
    check: '<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><polyline points="20 6 9 17 4 12"/></svg>',
    close: '<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" aria-hidden="true"><line x1="18" y1="6" x2="6" y2="18"/><line x1="6" y1="6" x2="18" y2="18"/></svg>',
    chevLeft: '<svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><polyline points="15 18 9 12 15 6"/></svg>',
    chevRight: '<svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><polyline points="9 18 15 12 9 6"/></svg>',
    chevDown: '<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><polyline points="6 9 12 15 18 9"/></svg>',
    heart: '<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M20.84 4.61a5.5 5.5 0 0 0-7.78 0L12 5.67l-1.06-1.06a5.5 5.5 0 0 0-7.78 7.78l1.06 1.06L12 21.23l7.78-7.78 1.06-1.06a5.5 5.5 0 0 0 0-7.78z"/></svg>',
    heartFill: '<svg width="15" height="15" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><path d="M20.84 4.61a5.5 5.5 0 0 0-7.78 0L12 5.67l-1.06-1.06a5.5 5.5 0 0 0-7.78 7.78l1.06 1.06L12 21.23l7.78-7.78 1.06-1.06a5.5 5.5 0 0 0 0-7.78z"/></svg>',
    edit: '<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M12 20h9"/><path d="M16.5 3.5a2.12 2.12 0 0 1 3 3L7 19l-4 1 1-4Z"/></svg>',
    external: '<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M18 13v6a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2h6"/><polyline points="15 3 21 3 21 9"/><line x1="10" y1="14" x2="21" y2="3"/></svg>',
    film: '<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect x="2" y="4" width="20" height="16" rx="2"/><path d="m10 9 5 3-5 3V9Z"/></svg>',
    grid: '<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><rect x="3" y="3" width="7" height="7" rx="1"/><rect x="14" y="3" width="7" height="7" rx="1"/><rect x="3" y="14" width="7" height="7" rx="1"/><rect x="14" y="14" width="7" height="7" rx="1"/></svg>',
    list: '<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" aria-hidden="true"><line x1="8" y1="6" x2="21" y2="6"/><line x1="8" y1="12" x2="21" y2="12"/><line x1="8" y1="18" x2="21" y2="18"/><circle cx="4" cy="6" r="1" fill="currentColor"/><circle cx="4" cy="12" r="1" fill="currentColor"/><circle cx="4" cy="18" r="1" fill="currentColor"/></svg>',
    trash: '<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><polyline points="3 6 5 6 21 6"/><path d="M19 6l-1 14a2 2 0 0 1-2 2H8a2 2 0 0 1-2-2L5 6"/><path d="M10 11v6"/><path d="M14 11v6"/></svg>',
    sync: '<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.1" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M21 12a9 9 0 0 0-9-9 9.75 9.75 0 0 0-6.74 2.74L3 8"/><path d="M3 3v5h5"/><path d="M3 12a9 9 0 0 0 9 9 9.75 9.75 0 0 0 6.74-2.74L21 16"/><path d="M16 16h5v5"/></svg>',
    server: '<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect x="2" y="3" width="20" height="8" rx="2"/><rect x="2" y="13" width="20" height="8" rx="2"/><line x1="6" y1="7" x2="6.01" y2="7"/><line x1="6" y1="17" x2="6.01" y2="17"/></svg>',
    copy: '<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect x="9" y="9" width="13" height="13" rx="2"/><path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"/></svg>',
    camera: '<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M14.5 4h-5L7 7H4a2 2 0 0 0-2 2v9a2 2 0 0 0 2 2h16a2 2 0 0 0 2-2V9a2 2 0 0 0-2-2h-3l-2.5-3z"/><circle cx="12" cy="13" r="3"/></svg>',
    kbd: '<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect x="2" y="5" width="20" height="14" rx="2"/><line x1="6" y1="10" x2="6.01" y2="10"/><line x1="10" y1="10" x2="10.01" y2="10"/><line x1="14" y1="10" x2="14.01" y2="10"/><line x1="18" y1="10" x2="18.01" y2="10"/><line x1="7" y1="14" x2="17" y2="14"/></svg>',
    gear: '<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="12" cy="12" r="3"/><path d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 1 1-2.83 2.83l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 1 1-4 0v-.09A1.65 1.65 0 0 0 9 19.4a1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 1 1-2.83-2.83l.06-.06a1.65 1.65 0 0 0 .33-1.82 1.65 1.65 0 0 0-1.51-1H3a2 2 0 1 1 0-4h.09A1.65 1.65 0 0 0 4.6 9a1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 1 1 2.83-2.83l.06.06a1.65 1.65 0 0 0 1.82.33H9a1.65 1.65 0 0 0 1-1.51V3a2 2 0 1 1 4 0v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 1 1 2.83 2.83l-.06.06a1.65 1.65 0 0 0-.33 1.82V9a1.65 1.65 0 0 0 1.51 1H21a2 2 0 1 1 0 4h-.09a1.65 1.65 0 0 0-1.51 1z"/></svg>',
    thumbUp: '<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M7 10v11"/><path d="M15 5.88 14 10h5.83a2 2 0 0 1 1.92 2.56l-2.33 8A2 2 0 0 1 17.5 22H4a2 2 0 0 1-2-2v-8a2 2 0 0 1 2-2h2.76a2 2 0 0 0 1.79-1.11L12 2a3.13 3.13 0 0 1 3 3.88Z"/></svg>',
    thumbUpFill: '<svg width="14" height="14" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><path d="M2 12a2 2 0 0 1 2-2h2v12H4a2 2 0 0 1-2-2v-8Zm6.5-1.11L12 2a3.13 3.13 0 0 1 3 3.88L14 10h5.83a2 2 0 0 1 1.92 2.56l-2.33 8A2 2 0 0 1 17.5 22H8V11.4c0-.18.18-.35.5-.51Z"/></svg>',
    thumbDown: '<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M17 14V3"/><path d="M9 18.12 10 14H4.17a2 2 0 0 1-1.92-2.56l2.33-8A2 2 0 0 1 6.5 2H20a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2h-2.76a2 2 0 0 0-1.79 1.11L12 22a3.13 3.13 0 0 1-3-3.88Z"/></svg>',
    thumbDownFill: '<svg width="14" height="14" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><path d="M22 12a2 2 0 0 1-2 2h-2V2h2a2 2 0 0 1 2 2v8Zm-6.5 1.11L12 22a3.13 3.13 0 0 1-3-3.88L10 14H4.17a2 2 0 0 1-1.92-2.56l2.33-8A2 2 0 0 1 6.5 2H16v10.6c0 .18-.18.35-.5.51Z"/></svg>',
    scissors: '<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="6" cy="6" r="3"/><circle cx="6" cy="18" r="3"/><line x1="20" y1="4" x2="8.12" y2="15.88"/><line x1="14.47" y1="14.48" x2="20" y2="20"/><line x1="8.12" y1="8.12" x2="12" y2="12"/></svg>',
    user: '<svg class="auth-icon" width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="12" cy="8" r="4"/><path d="M5 20a7 7 0 0 1 14 0"/></svg>',
  };

  const DEFAULT_DESC = 'Watch anime and track your progress with AniList.';

  const appEl = document.getElementById('app');
  const splashEl = document.getElementById('app-splash');
  const splashStatusEl = document.getElementById('app-splash-status');
  const toastEl = document.getElementById('toast');
  const routeProgressEl = document.getElementById('route-progress');
  const searchForm = document.getElementById('search-form');
  const searchInput = document.getElementById('search-input');
  const nsfwBtn = document.getElementById('nsfw-toggle');
  const authBtn = document.getElementById('auth-btn');
  const topbarEl = document.getElementById('topbar');
  const navListLink = document.getElementById('nav-list-link');
  const bottomNavList = document.getElementById('bottom-nav-list');
  const bottomNavListLabel = document.getElementById('bottom-nav-list-label');
  const mobileSearchBtn = document.getElementById('mobile-search-toggle');
  const searchCloseBtn = document.getElementById('search-close-btn');
  const installBtn = document.getElementById('install-btn');
  const modeBtns = Array.from(document.querySelectorAll('.mode-btn'));

  const AGE_VERIFIED_KEY = 'ani_web_age_verified_v1';
  const VIEW_CACHE_TTL_MS = 60000;
  const MAX_VIEW_CACHE = 80;
  const viewCache = new Map();
  const CLIENT_ID = (window.crypto && typeof window.crypto.randomUUID === 'function')
    ? window.crypto.randomUUID()
    : `c-${Math.random().toString(36).slice(2)}-${Date.now().toString(36)}`;

  function getCachedView(key) {
    const item = viewCache.get(key);
    if (!item) return null;
    if (Date.now() > item.exp) {
      viewCache.delete(key);
      return null;
    }
    viewCache.delete(key);
    viewCache.set(key, item);
    return item.data;
  }

  function setCachedView(key, data, ttlMs = VIEW_CACHE_TTL_MS) {
    if (!key) return;
    if (viewCache.has(key)) {
      viewCache.delete(key);
    } else if (viewCache.size >= MAX_VIEW_CACHE) {
      const oldest = viewCache.keys().next().value;
      if (oldest !== undefined) viewCache.delete(oldest);
    }
    viewCache.set(key, { data, exp: Date.now() + Math.max(1000, Number(ttlMs) || VIEW_CACHE_TTL_MS) });
  }

  function clearViewCache() {
    viewCache.clear();
  }

  function setSplashStatus(msg) {
    if (splashStatusEl && msg) {
      splashStatusEl.textContent = msg;
    }
  }

  function hideSplash() {
    if (!splashEl || splashEl.dataset.hidden === '1') return;
    splashEl.dataset.hidden = '1';
    splashEl.classList.add('is-hidden');
    const delay = prefersReducedMotion() ? 0 : 280;
    setTimeout(() => {
      if (splashEl.parentNode) splashEl.remove();
    }, delay);
  }

  const NAV_STORAGE_KEY = 'ani_web_nav_tabs_v2';

  function normalizeRoute(raw) {
    let input = raw;
    if (input == null || input === '') {
      if (window.location.hash && window.location.hash.startsWith('#/')) {
        input = window.location.hash.slice(1);
      } else {
        input = `${window.location.pathname || '/'}${window.location.search || ''}`;
      }
    }
    let s = String(input || '/').trim();
    if (s.startsWith('#')) s = s.slice(1);
    if (!s.startsWith('/')) s = '/' + s;
    const qIdx = s.indexOf('?');
    let pathPart = qIdx >= 0 ? s.slice(0, qIdx) : s;
    const queryPart = qIdx >= 0 ? s.slice(qIdx + 1) : '';
    pathPart = pathPart.replace(/\/{2,}/g, '/');
    if (pathPart.length > 1 && pathPart.endsWith('/')) {
      pathPart = pathPart.slice(0, -1);
    }
    if (pathPart === '/search') pathPart = '/browse';
    if (!pathPart) pathPart = '/';
    return queryPart ? `${pathPart}?${queryPart}` : pathPart;
  }

  function parseRoute(raw) {
    const route = normalizeRoute(raw);
    const qIdx = route.indexOf('?');
    const path = qIdx >= 0 ? route.slice(0, qIdx) : route;
    const queryStr = qIdx >= 0 ? route.slice(qIdx + 1) : '';
    return { path, params: new URLSearchParams(queryStr), route };
  }

  function getRouteTab(raw) {
    const { path } = parseRoute(raw);
    if (path === '/') return 'home';
    if (path === '/browse') return 'browse';
    if (path === '/schedule') return 'schedule';
    if (path === '/profile' || path === '/list' || path === '/favorites') return 'list';
    return '';
  }

  function safeStorageGet(store, key) {
    try {
      return store ? store.getItem(key) : null;
    } catch {
      return null;
    }
  }

  function safeStorageSet(store, key, val) {
    try {
      if (store) store.setItem(key, String(val));
    } catch {
      // ignore storage errors
    }
  }

  function safeStorageRemove(store, key) {
    try {
      if (store) store.removeItem(key);
    } catch {
      // ignore storage errors
    }
  }

  function isMobileSheetViewport() {
    return Boolean(window.matchMedia && window.matchMedia('(max-width: 768px)').matches);
  }

  let navSeqCounter = 1;
  function nextNavKey() {
    navSeqCounter += 1;
    return `nav-${Date.now().toString(36)}-${navSeqCounter}`;
  }

  const navState = (() => {
    let savedTabs = { home: '/', browse: '/browse', schedule: '/schedule', list: '/list' };
    try {
      const raw = sessionStorage.getItem(NAV_STORAGE_KEY);
      if (raw) {
        const parsed = JSON.parse(raw);
        if (parsed && typeof parsed === 'object') {
          Object.keys(savedTabs).forEach((k) => {
            if (parsed[k]) savedTabs[k] = normalizeRoute(parsed[k]);
          });
        }
      }
    } catch {
      // ignore storage failure
    }
    return {
      tabRoutes: savedTabs,
      entryScrolls: new Map(),
      currentKey: '',
      currentIdx: 0,
      currentOverlay: null,
      ignoreNextPopstate: false,
      homeSnapshot: null,
      browseSnapshot: null,
      scheduleSnapshot: null,
      profileSnapshot: null,
      detailSnapshots: new Map(),
      saveTabs() {
        try {
          sessionStorage.setItem(NAV_STORAGE_KEY, JSON.stringify(this.tabRoutes));
        } catch {
          // ignore storage failure
        }
      },
      setEntryScroll(key, y) {
        if (!key) return;
        const val = Math.max(0, Number(y) || 0);
        this.entryScrolls.delete(key);
        this.entryScrolls.set(key, val);
        if (this.entryScrolls.size > 100) {
          const oldest = this.entryScrolls.keys().next().value;
          if (oldest) this.entryScrolls.delete(oldest);
        }
      },
      clearSnapshots() {
        this.homeSnapshot = null;
        this.browseSnapshot = null;
        this.scheduleSnapshot = null;
        this.profileSnapshot = null;
        this.detailSnapshots.clear();
      },
      setDetailSnapshot(key, snap) {
        if (!key) return;
        this.detailSnapshots.delete(key);
        this.detailSnapshots.set(key, snap);
        if (this.detailSnapshots.size > 20) {
          const oldest = this.detailSnapshots.keys().next().value;
          if (oldest) this.detailSnapshots.delete(oldest);
        }
      },
    };
  })();

  function makeHistoryState(route, opts = {}) {
    return {
      __aniWeb: true,
      key: opts.key || nextNavKey(),
      idx: Number(opts.idx) || 0,
      route: normalizeRoute(route),
      scrollY: Math.max(0, Number(opts.scrollY) || 0),
      overlay: opts.overlay || null,
    };
  }

  function isAppScrollContainer() {
    if (!appEl || typeof window.getComputedStyle !== 'function') return false;
    const ov = window.getComputedStyle(appEl).overflowY;
    return ov === 'auto' || ov === 'scroll';
  }

  function getScrollY() {
    return isAppScrollContainer() ? appEl.scrollTop : window.scrollY;
  }

  function setScrollY(y, { smooth = false } = {}) {
    const top = Math.max(0, Number(y) || 0);
    const behavior = smooth && !prefersReducedMotion() ? 'smooth' : 'auto';
    if (isAppScrollContainer()) {
      appEl.scrollTo({ top, left: 0, behavior });
    } else {
      window.scrollTo({ top, left: 0, behavior });
    }
  }

  function restoreScrollY(y) {
    if (!Number.isFinite(y) || y <= 0) {
      setScrollY(0);
      return;
    }
    requestAnimationFrame(() => {
      setScrollY(y);
    });
  }

  function saveCurrentScrollState() {
    const y = getScrollY();
    if (navState.currentKey) {
      navState.setEntryScroll(navState.currentKey, y);
    }
    const cur = window.history.state;
    if (cur && cur.__aniWeb && !cur.overlay) {
      try {
        window.history.replaceState(Object.assign({}, cur, { scrollY: y }), '', normalizeRoute());
      } catch {
        // ignore history error
      }
    }
  }

  function pushOverlayHistory(overlay) {
    if (!overlay || !overlay.type) return;
    const cur = window.history.state;
    if (cur && cur.__aniWeb && cur.overlay && cur.overlay.type === overlay.type && cur.overlay.id === overlay.id) {
      return;
    }
    saveCurrentScrollState();
    const curRoute = normalizeRoute();
    const nextState = makeHistoryState(curRoute, {
      idx: navState.currentIdx + 1,
      key: navState.currentKey || nextNavKey(),
      scrollY: getScrollY(),
      overlay,
    });
    navState.currentIdx = nextState.idx;
    navState.currentOverlay = overlay;
    try {
      window.history.pushState(nextState, '', curRoute);
    } catch {
      // ignore
    }
  }

  function popOverlayHistory(type, id = '') {
    const cur = window.history.state;
    if (!cur || !cur.__aniWeb || !cur.overlay) {
      navState.currentOverlay = modalStack.length ? { type: 'modal', id: modalStack[modalStack.length - 1].id } : null;
      return;
    }
    if (type && cur.overlay.type !== type) return;
    if (id && cur.overlay.id !== id) return;
    navState.currentOverlay = modalStack.length ? { type: 'modal', id: modalStack[modalStack.length - 1].id } : null;
    navState.ignoreNextPopstate = true;
    clearTimeout(navState.ignorePopTimer);
    navState.ignorePopTimer = setTimeout(() => {
      navState.ignoreNextPopstate = false;
    }, 350);
    try {
      window.history.back();
    } catch {
      clearTimeout(navState.ignorePopTimer);
      navState.ignoreNextPopstate = false;
    }
  }

  function replaceCurrentRouteUrl(dest) {
    const target = normalizeRoute(dest);
    const cur = window.history.state;
    const nextState = makeHistoryState(target, {
      key: (cur && cur.__aniWeb && cur.key) || navState.currentKey || nextNavKey(),
      idx: (cur && cur.__aniWeb && cur.idx) || navState.currentIdx,
      scrollY: getScrollY(),
      overlay: (cur && cur.__aniWeb && cur.overlay) || null,
    });
    try {
      window.history.replaceState(nextState, '', target);
    } catch {
      // ignore
    }
    state.currentRouteHash = target;
    return target;
  }

  function closeAllOverlaysForNavigation() {
    while (modalStack.length) {
      closeModal(modalStack[modalStack.length - 1].id, { fromPopstate: true });
    }
    if (topbarEl) topbarEl.classList.remove('is-search-open');
    if (mobileSearchBtn) mobileSearchBtn.setAttribute('aria-expanded', 'false');
    if (typeof state.closeActivePickers === 'function') {
      try { state.closeActivePickers({ fromPopstate: true }); } catch { /* ignore */ }
    }
    if (state.activePlayer && state.activePlayer.hasOpenMenu && state.activePlayer.hasOpenMenu()) {
      state.activePlayer.closeMenus({ fromPopstate: true });
    }
    navState.currentOverlay = modalStack.length ? { type: 'modal', id: modalStack[modalStack.length - 1].id } : null;
  }

  const DEMOTED_KEY = 'ani_web_session_demoted';
  const POST_LOGIN_HASH_KEY = 'ani_web_post_login_hash';
  const ACCOUNT_UID_KEY = 'ani_web_account_uid';

  function navigate(dest, { replace = false, force = false } = {}) {
    const target = normalizeRoute(dest);
    const curState = window.history.state;
    const hadOverlay = Boolean(curState && curState.__aniWeb && curState.overlay);
    closeAllOverlaysForNavigation();

    if (!force && normalizeRoute() === target && state.currentRouteHash === target) {
      if (hadOverlay) popOverlayHistory();
      return;
    }

    saveCurrentScrollState();
    if (typeof state.onSaveViewState === 'function') {
      try { state.onSaveViewState(); } catch { /* ignore */ }
    }

    const useReplace = replace || hadOverlay;
    const nextState = makeHistoryState(target, {
      idx: useReplace ? navState.currentIdx : navState.currentIdx + 1,
      scrollY: 0,
      overlay: null,
    });

    try {
      if (useReplace) window.history.replaceState(nextState, '', target);
      else window.history.pushState(nextState, '', target);
    } catch {
      window.location.assign(target);
      return;
    }
    navState.currentKey = nextState.key;
    navState.currentIdx = nextState.idx;
    navState.currentOverlay = modalStack.length ? { type: 'modal', id: modalStack[modalStack.length - 1].id } : null;
    router({ isPop: false, force });
  }

  const initialAniSkip = (typeof window !== 'undefined' && window.AniSkipClient && typeof window.AniSkipClient.loadSettings === 'function')
    ? window.AniSkipClient.loadSettings()
    : {
        autoSkip: safeStorageGet(typeof localStorage !== 'undefined' ? localStorage : null, 'ani_web_autoskip') === '1',
        categories: { op: 'auto', 'mixed-op': 'manual', recap: 'auto', ed: 'auto', 'mixed-ed': 'manual' },
        showMarkers: true,
        showVoteOnOverlay: true,
        showUndoToast: true,
        showSubmitButton: false,
        submitterId: '',
        stats: { skipped: 0, time_saved_sec: 0, submitted: 0, upvoted: 0, downvoted: 0 },
        votes: {},
      };

  const state = {
    mode: safeStorageGet(typeof localStorage !== 'undefined' ? localStorage : null, 'ani_web_mode') || 'sub',
    nsfw: safeStorageGet(typeof localStorage !== 'undefined' ? localStorage : null, 'ani_web_nsfw') === '1',
    autoNext: safeStorageGet(typeof localStorage !== 'undefined' ? localStorage : null, 'ani_web_autonext') !== '0',
    autoSkip: Boolean(initialAniSkip.autoSkip),
    aniskip: initialAniSkip,
    remoteHasAniSkip: false,
    remoteHasAniSkipId: false,
    theaterMode: safeStorageGet(typeof localStorage !== 'undefined' ? localStorage : null, 'ani_web_theater') === '1',
    authenticated: false,
    csrfToken: '',
    authConfigured: false,
    loginUrl: '',
    ageSignal: 'unknown',
    powRequired: false,
    powVerified: false,
    anilistDirect: false,
    localSyncDone: false,
    accountHydrationNeeded: false,
    accountHydrationInFlight: null,
    syncReconnectTimer: null,
    syncBackoffMs: 3000,
    lastSyncPullAt: 0,
    lastListPullAt: 0,
    lastSyncPushByKey: new Map(),
    syncEventSource: null,
    syncRefreshTimer: null,
    lastHiddenAt: 0,
    currentRouteHash: '',
    navigationSeq: 0,
    profile: null,
    anilistLists: null,
    anilistCustomLists: [],
    anilistEntries: new Map(),
    anilistFavorites: new Set(),
    activePlayer: null,
    activeWatchSession: null,
    onModeChanged: null,
    onListsChanged: null,
    onGlobalSearch: null,
    onGlobalSearchInput: null,
    onSaveViewState: null,
    onSyncRefreshed: null,
    onAniSkipUpdated: null,
    closeActivePickers: null,
    viewCleanups: [],
    routeAbort: null,
    heroTimer: null,
    toastTimer: null,
    toastHideTimer: null,
    progressTimer: null,
    deferredInstallPrompt: null,
  };

  function showSkeletonAfter(delayMs, html, signal) {
    let shown = false;
    const timer = setTimeout(() => {
      if (signal && signal.aborted) return;
      shown = true;
      appEl.innerHTML = html;
    }, delayMs);
    return () => {
      clearTimeout(timer);
      return shown;
    };
  }

  function prefersReducedMotion() {
    return Boolean(window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches);
  }

  function safeUrl(u) {
    const raw = String(u || '').trim();
    if (!raw) return '';
    if (raw.startsWith('/') && !raw.startsWith('//')) return raw;
    try {
      const parsed = new URL(raw, window.location.origin);
      if (parsed.protocol === 'http:' || parsed.protocol === 'https:') {
        return parsed.href;
      }
    } catch {
      // ignore invalid url
    }
    return '';
  }

  function safeCssUrl(u) {
    const clean = safeUrl(u);
    if (!clean) return '';
    if (/[\u0000-\u0020\u007f\\()]/.test(clean)) return '';
    return clean.replace(/'/g, '%27').replace(/"/g, '%22');
  }

  function fmtEpSubtitle(epNum, epTitle, animeTitle) {
    if (typeof window.AniPlayerFormatEpisodeSubtitle === 'function') {
      return window.AniPlayerFormatEpisodeSubtitle(epNum, epTitle, animeTitle);
    }
    const numStr = String(epNum || '').trim();
    const clean = String(epTitle || '').trim();
    if (numStr && clean && clean.toLowerCase() !== `episode ${numStr}`.toLowerCase()) {
      return `Episode ${numStr} · ${clean}`;
    }
    return numStr ? `Episode ${numStr}` : clean;
  }

  const localStore = (() => {
    const HISTORY_KEY = 'ani_web_local_history_v1';
    const WATCHLIST_KEY = 'ani_web_local_watchlist_v1';
    const DISMISSED_KEY = 'ani_web_dismissed_v1';
    const DISMISSED_TTL_SEC = 90 * 24 * 3600;

    function read(key) {
      try {
        const raw = localStorage.getItem(key);
        const parsed = raw ? JSON.parse(raw) : [];
        return Array.isArray(parsed) ? parsed : [];
      } catch {
        return [];
      }
    }

    function write(key, list) {
      try {
        localStorage.setItem(key, JSON.stringify(list));
      } catch {
        // ignore quota errors
      }
    }

    function readMap(key) {
      try {
        const raw = localStorage.getItem(key);
        const parsed = raw ? JSON.parse(raw) : null;
        if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) return {};
        const cutoff = Math.floor(Date.now() / 1000) - DISMISSED_TTL_SEC;
        const out = {};
        for (const [k, v] of Object.entries(parsed)) {
          const ts = Number(v || 0);
          if (k && Number.isFinite(ts) && ts >= cutoff) out[k] = ts;
        }
        return out;
      } catch {
        return {};
      }
    }

    function writeMap(key, map) {
      try {
        localStorage.setItem(key, JSON.stringify(map && typeof map === 'object' ? map : {}));
      } catch {
        // ignore quota errors
      }
    }

    function dismissedKeys(al, mid) {
      const keys = [];
      const a = String(al || '').trim();
      const m = String(mid || '').trim();
      if (a) keys.push(a);
      if (m) {
        keys.push(`m:${m}`);
        if (m !== a) keys.push(m);
      }
      return keys;
    }

    function getDismissedTsFromMap(map, al, mid = '') {
      if (!map || typeof map !== 'object') return 0;
      let maxTs = 0;
      for (const k of dismissedKeys(al, mid)) {
        const ts = Number(map[k] || 0);
        if (ts > maxTs) maxTs = ts;
      }
      return maxTs;
    }

    function getDismissedTs(al, mid = '') {
      return getDismissedTsFromMap(readMap(DISMISSED_KEY), al, mid);
    }

    function recordDismissed(keys, ts) {
      const cleanTs = Math.floor(Number(ts || 0));
      if (!Array.isArray(keys) || !keys.length || !Number.isFinite(cleanTs) || cleanTs <= 0) return false;
      const map = readMap(DISMISSED_KEY);
      let changed = false;
      for (const rawKey of keys) {
        const k = String(rawKey || '').trim();
        if (!k) continue;
        if (cleanTs > Number(map[k] || 0)) {
          map[k] = cleanTs;
          changed = true;
        }
      }
      if (changed) writeMap(DISMISSED_KEY, map);
      return changed;
    }

    function clearDismissedFromMap(map, al, mid = '') {
      if (!map || typeof map !== 'object') return false;
      let changed = false;
      for (const k of dismissedKeys(al, mid)) {
        if (Object.prototype.hasOwnProperty.call(map, k)) {
          delete map[k];
          changed = true;
        }
      }
      return changed;
    }

    function clearDismissed(al, mid = '') {
      const map = readMap(DISMISSED_KEY);
      if (clearDismissedFromMap(map, al, mid)) {
        writeMap(DISMISSED_KEY, map);
      }
    }

    function matchItem(x, al, mid) {
      return (al && String(x.anilist_id || '') === al) ||
        (mid && String(x.miruro_id || '') === mid && (!al || !x.anilist_id || String(x.anilist_id || '') === al));
    }

    function getHistory() {
      return read(HISTORY_KEY).sort((a, b) => (b.updated_at || 0) - (a.updated_at || 0));
    }

    function upsertHistory(entry) {
      if (!entry) return;
      const al = String(entry.anilist_id || '');
      const mid = String(entry.miruro_id || '');
      const epStr = String(entry.episode || '');
      if (!al && !mid) return;
      clearDismissed(al, mid);

      const items = read(HISTORY_KEY);
      const prevIdx = items.findIndex((x) => matchItem(x, al, mid));
      const prev = prevIdx >= 0 ? items[prevIdx] : {};
      if (prevIdx >= 0) items.splice(prevIdx, 1);

      const episodesMap = Object.assign({}, prev.episodes || {});
      const nowSec = Math.floor(Date.now() / 1000);
      let maxCompleted = Number(prev.max_completed_ep || 0);

      if (epStr) {
        const prevEp = episodesMap[epStr] || {};
        let pos = Math.max(0, Number(entry.position_sec || 0));
        let dur = Math.max(0, Number(entry.duration_sec || 0));
        if (pos === 0 && !entry.forceReset && Number(prevEp.position_sec || 0) > 5) {
          pos = Number(prevEp.position_sec);
          if (dur === 0) dur = Number(prevEp.duration_sec || 0);
        }
        const completed = Boolean(prevEp.completed || (dur > 30 && pos / dur >= 0.80));
        episodesMap[epStr] = {
          position_sec: pos,
          duration_sec: dur,
          completed,
          updated_at: nowSec,
        };
        const epNum = Math.floor(Number(epStr));
        if (completed && Number.isFinite(epNum) && epNum > maxCompleted) {
          maxCompleted = epNum;
        }
      }

      const rec = Object.assign({}, prev, entry, {
        is_adult: Boolean(prev.is_adult || entry.is_adult || isAdultShowId(mid)),
        banner_url: entry.banner_url || prev.banner_url || '',
        poster_url: entry.poster_url || prev.poster_url || '',
        mode: entry.mode || prev.mode || '',
        episodes: episodesMap,
        max_completed_ep: maxCompleted,
        synced_anilist_ep: Number(prev.synced_anilist_ep || 0),
        updated_at: nowSec,
      });
      if (rec.episodes && epStr && rec.episodes[epStr]) {
        rec.position_sec = rec.episodes[epStr].position_sec;
        rec.duration_sec = rec.episodes[epStr].duration_sec;
      }
      items.unshift(rec);
      write(HISTORY_KEY, items.slice(0, 200));
    }

    function markEpisodeCompleted(alId, showId, epStr, meta = null) {
      const al = String(alId || '');
      const mid = String(showId || '');
      const ep = String(epStr || '');
      if ((!al && !mid) || !ep) return;
      clearDismissed(al, mid);
      const items = read(HISTORY_KEY);
      const idx = items.findIndex((x) => matchItem(x, al, mid));
      const nowSec = Math.floor(Date.now() / 1000);
      let rec;
      if (idx >= 0) {
        rec = items[idx];
      } else {
        if (!meta) return;
        rec = {
          anilist_id: al,
          miruro_id: mid,
          title: meta.title || '',
          poster_url: meta.poster_url || '',
          banner_url: meta.banner_url || '',
          is_adult: Boolean(meta.is_adult || isAdultShowId(mid)),
          episode: ep,
          mode: meta.mode || state.mode || 'sub',
          position_sec: 0,
          duration_sec: 0,
          episodes: {},
          max_completed_ep: 0,
          updated_at: nowSec,
        };
        items.unshift(rec);
      }
      const episodesMap = Object.assign({}, rec.episodes || {});
      const prevEp = episodesMap[ep] || {};
      episodesMap[ep] = Object.assign({}, prevEp, {
        completed: true,
        updated_at: nowSec,
      });
      const epNum = Math.floor(Number(ep));
      let maxCompleted = Number(rec.max_completed_ep || 0);
      if (Number.isFinite(epNum) && epNum > maxCompleted) {
        maxCompleted = epNum;
      }
      rec.episodes = episodesMap;
      rec.max_completed_ep = maxCompleted;
      rec.updated_at = nowSec;
      write(HISTORY_KEY, items.slice(0, 200));
    }

    function setEpisodeCompletedRange(alId, showId, upToEp, meta = null) {
      const al = String(alId || '');
      const mid = String(showId || '');
      const maxEp = Math.floor(Number(upToEp || 0));
      if ((!al && !mid) || !Number.isFinite(maxEp) || maxEp <= 0) return;
      clearDismissed(al, mid);
      const items = read(HISTORY_KEY);
      const idx = items.findIndex((x) => matchItem(x, al, mid));
      const nowSec = Math.floor(Date.now() / 1000);
      let rec;
      if (idx >= 0) {
        rec = items[idx];
      } else {
        if (!meta) return;
        rec = {
          anilist_id: al,
          miruro_id: mid,
          title: meta.title || '',
          episode: String(maxEp),
          poster_url: meta.poster_url || '',
          banner_url: meta.banner_url || '',
          is_adult: Boolean(meta.is_adult || meta.isAdult),
          episodes: {},
          max_completed_ep: 0,
          synced_anilist_ep: 0,
          updated_at: nowSec,
        };
        items.unshift(rec);
      }
      const episodesMap = Object.assign({}, rec.episodes || {});
      for (let i = 1; i <= Math.min(maxEp, 2000); i++) {
        const k = String(i);
        const prevEp = episodesMap[k] || {};
        episodesMap[k] = Object.assign({}, prevEp, {
          position_sec: Number(prevEp.position_sec || 0),
          duration_sec: Number(prevEp.duration_sec || 0),
          completed: true,
          updated_at: Math.max(Number(prevEp.updated_at || 0), nowSec),
        });
      }
      rec.episodes = episodesMap;
      rec.max_completed_ep = Math.max(Number(rec.max_completed_ep || 0), maxEp);
      rec.synced_anilist_ep = Math.max(Number(rec.synced_anilist_ep || 0), maxEp);
      rec.updated_at = Math.max(Number(rec.updated_at || 0), nowSec);
      write(HISTORY_KEY, items.slice(0, 200));
    }

    function mergeRemoteEntries(remoteList, deletedMap = null) {
      const hasRemote = Array.isArray(remoteList) && remoteList.length > 0;
      const hasDeleted = Boolean(deletedMap && typeof deletedMap === 'object' && Object.keys(deletedMap).length > 0);
      const dismissedMap = readMap(DISMISSED_KEY);
      if (!hasRemote && !hasDeleted && !Object.keys(dismissedMap).length) return false;

      let items = read(HISTORY_KEY);
      let changed = false;
      let dismissedChanged = false;

      if (hasDeleted) {
        const cutoff = Math.floor(Date.now() / 1000) - DISMISSED_TTL_SEC;
        for (const [k, v] of Object.entries(deletedMap)) {
          const ts = Number(v || 0);
          if (k && Number.isFinite(ts) && ts >= cutoff && ts > Number(dismissedMap[k] || 0)) {
            dismissedMap[k] = ts;
            dismissedChanged = true;
          }
        }
      }

      if (Object.keys(dismissedMap).length > 0) {
        const beforeLen = items.length;
        items = items.filter((local) => {
          const al = String(local.anilist_id || '');
          const mid = String(local.miruro_id || '');
          const delTs = getDismissedTsFromMap(dismissedMap, al, mid);
          if (delTs > 0 && Number(local.updated_at || 0) <= delTs) {
            return false;
          }
          return true;
        });
        if (items.length !== beforeLen) changed = true;
      }

      (remoteList || []).forEach((remote) => {
        if (!remote) return;
        const al = String(remote.anilist_id || '');
        const mid = String(remote.miruro_id || '');
        if (!al && !mid) return;
        const delTs = getDismissedTsFromMap(dismissedMap, al, mid);
        if (delTs > 0) {
          if (Number(remote.updated_at || 0) <= delTs) return;
          if (clearDismissedFromMap(dismissedMap, al, mid)) dismissedChanged = true;
        }

        const idx = items.findIndex((x) => matchItem(x, al, mid));
        if (idx < 0) {
          items.push(remote);
          changed = true;
          return;
        }

        const local = items[idx];
        const rUpd = Number(remote.updated_at || 0);
        const lUpd = Number(local.updated_at || 0);
        const newer = rUpd > lUpd ? remote : local;
        const older = rUpd > lUpd ? local : remote;

        const mergedEps = Object.assign({}, local.episodes || {});
        Object.entries(remote.episodes || {}).forEach(([k, rEp]) => {
          const lEp = mergedEps[k];
          if (!lEp) {
            mergedEps[k] = rEp;
            return;
          }
          const rEpUpd = Number(rEp.updated_at || 0);
          const lEpUpd = Number(lEp.updated_at || 0);
          let win = lEp;
          let lose = rEp;
          if (rEpUpd > lEpUpd || (rEpUpd === lEpUpd && Number(rEp.position_sec || 0) > Number(lEp.position_sec || 0))) {
            win = rEp;
            lose = lEp;
          } else if (Math.abs(rEpUpd - lEpUpd) <= 2 && Number(lose.position_sec || 0) > Number(win.position_sec || 0)) {
            win = Object.assign({}, win, {
              position_sec: lose.position_sec,
              duration_sec: lose.duration_sec || win.duration_sec,
            });
          }
          mergedEps[k] = Object.assign({}, win, {
            completed: Boolean(lEp.completed || rEp.completed),
            duration_sec: Number(win.duration_sec || lose.duration_sec || 0),
          });
        });

        let maxComp = Math.max(Number(local.max_completed_ep || 0), Number(remote.max_completed_ep || 0));
        Object.entries(mergedEps).forEach(([k, val]) => {
          const n = Math.floor(Number(k));
          if (val && val.completed && Number.isFinite(n) && n > maxComp) maxComp = n;
        });

        const topEp = newer.episode || older.episode || '1';
        let topPos = Number(newer.position_sec || 0);
        let topDur = Number(newer.duration_sec || 0);
        if (local.episode === remote.episode && Math.abs(rUpd - lUpd) <= 2 && Number(older.position_sec || 0) > topPos) {
          topPos = Number(older.position_sec || 0);
          topDur = Number(older.duration_sec || topDur);
        }
        if (mergedEps[topEp] && Number(mergedEps[topEp].updated_at || 0) >= Math.max(rUpd, lUpd)) {
          topPos = Number(mergedEps[topEp].position_sec || topPos);
          topDur = Number(mergedEps[topEp].duration_sec || topDur);
        }

        items[idx] = {
          anilist_id: newer.anilist_id || older.anilist_id || '',
          miruro_id: newer.miruro_id || older.miruro_id || '',
          title: newer.title || older.title || '',
          episode: topEp,
          mode: newer.mode || older.mode || '',
          position_sec: topPos,
          duration_sec: topDur,
          poster_url: newer.poster_url || older.poster_url || '',
          banner_url: newer.banner_url || older.banner_url || '',
          is_adult: Boolean(local.is_adult || remote.is_adult),
          episodes: mergedEps,
          max_completed_ep: maxComp,
          synced_anilist_ep: Math.max(Number(local.synced_anilist_ep || 0), Number(remote.synced_anilist_ep || 0)),
          updated_at: Math.max(rUpd, lUpd),
        };
        changed = true;
      });

      if (dismissedChanged) {
        writeMap(DISMISSED_KEY, dismissedMap);
      }
      if (changed) {
        items.sort((a, b) => (b.updated_at || 0) - (a.updated_at || 0));
        write(HISTORY_KEY, items.slice(0, 200));
      }
      return changed || dismissedChanged;
    }

    function reconcileWithAniList(entriesMap) {
      if (!entriesMap || typeof entriesMap.get !== 'function') return;
      const items = read(HISTORY_KEY);
      let changed = false;
      items.forEach((rec) => {
        const alId = Number(rec.anilist_id || 0);
        if (!alId) return;
        const alEntry = entriesMap.get(alId);
        if (!alEntry) return;
        const totalEps = Number((alEntry.media && alEntry.media.episodes) || 0);
        let alUpTo = Number(alEntry.progress || 0);
        if (alEntry.status === 'COMPLETED' && totalEps > alUpTo) {
          alUpTo = totalEps;
        }
        if (alUpTo > Number(rec.max_completed_ep || 0)) {
          rec.max_completed_ep = alUpTo;
          changed = true;
        }
        if (alUpTo > Number(rec.synced_anilist_ep || 0)) {
          rec.synced_anilist_ep = alUpTo;
          changed = true;
        }
        if (alUpTo > 0) {
          const episodesMap = Object.assign({}, rec.episodes || {});
          for (let i = 1; i <= Math.min(alUpTo, 2000); i++) {
            const k = String(i);
            const prevEp = episodesMap[k];
            if (!prevEp || !prevEp.completed) {
              episodesMap[k] = Object.assign({}, prevEp || {}, {
                position_sec: Number((prevEp && prevEp.position_sec) || 0),
                duration_sec: Number((prevEp && prevEp.duration_sec) || 0),
                completed: true,
                updated_at: Math.max(Number((prevEp && prevEp.updated_at) || 0), Number(alEntry.updated_at || 0)),
              });
              changed = true;
            }
          }
          rec.episodes = episodesMap;
        }
      });
      if (changed) write(HISTORY_KEY, items);
    }

    function markSyncedToAniList(alId, epNum) {
      const al = String(alId || '');
      const num = Math.floor(Number(epNum || 0));
      if (!al || !Number.isFinite(num) || num <= 0) return;
      const items = read(HISTORY_KEY);
      let changed = false;
      items.forEach((x) => {
        if (String(x.anilist_id || '') === al && num > Number(x.synced_anilist_ep || 0)) {
          x.synced_anilist_ep = num;
          changed = true;
        }
      });
      if (changed) write(HISTORY_KEY, items);
    }

    function removeHistory(id, { dismissTs = 0 } = {}) {
      const target = String(id || '').trim();
      if (!target) return;
      const all = read(HISTORY_KEY);
      const kept = [];
      const keys = [target];
      if (!/^\d+$/.test(target)) keys.push(`m:${target}`);
      for (const x of all) {
        const al = String(x.anilist_id || '');
        const mid = String(x.miruro_id || '');
        if (al === target || mid === target) {
          if (al) keys.push(al);
          if (mid) keys.push(`m:${mid}`, mid);
        } else {
          kept.push(x);
        }
      }
      const ts = Math.max(Math.floor(Date.now() / 1000), Math.floor(Number(dismissTs || 0)));
      recordDismissed(keys, ts);
      write(HISTORY_KEY, kept);
    }

    function clearHistory() {
      write(HISTORY_KEY, []);
      writeMap(DISMISSED_KEY, {});
    }

    function getHistoryEntry(alId, showId) {
      const al = String(alId || '');
      const mid = String(showId || '');
      return getHistory().find((x) => matchItem(x, al, mid)) || null;
    }

    function getEpisodeProgress(alId, showId, epStr) {
      const entry = getHistoryEntry(alId, showId);
      if (!entry) return null;
      const ep = String(epStr || '');
      if (entry.episodes && entry.episodes[ep]) {
        return entry.episodes[ep];
      }
      if (String(entry.episode || '') === ep) {
        return {
          position_sec: Number(entry.position_sec || 0),
          duration_sec: Number(entry.duration_sec || 0),
          completed: false,
        };
      }
      return null;
    }

    function getWatchedEpisodeSet(alId, showId) {
      const set = new Set();
      const entry = getHistoryEntry(alId, showId);
      if (!entry) return set;
      if (entry.episodes) {
        Object.entries(entry.episodes).forEach(([k, val]) => {
          const n = Math.floor(Number(k));
          if (val && val.completed && Number.isFinite(n) && n > 0) set.add(n);
        });
      }
      const maxEp = Math.min(2000, Math.max(0, Math.floor(Number(entry.max_completed_ep || 0))));
      for (let i = 1; i <= maxEp; i++) set.add(i);
      return set;
    }

    function clearWatchlist() {
      write(WATCHLIST_KEY, []);
    }

    function getWatchlist() {
      return read(WATCHLIST_KEY);
    }

    function addWatchlist(item) {
      if (!item || !item.anilist_id) return;
      const id = String(item.anilist_id);
      const items = read(WATCHLIST_KEY).filter((x) => String(x.anilist_id || '') !== id);
      items.unshift(Object.assign({}, item, { added_at: Math.floor(Date.now() / 1000) }));
      write(WATCHLIST_KEY, items.slice(0, 300));
    }

    function removeWatchlist(id) {
      const target = String(id || '');
      write(WATCHLIST_KEY, read(WATCHLIST_KEY).filter((x) => String(x.anilist_id || '') !== target));
    }

    // Preserve active account watch state & planning entries in local storage on expiry demotion.
    function snapshotAccountState(entriesMap, listsByStatus) {
      if (!entriesMap && !listsByStatus) return;
      if (entriesMap && typeof entriesMap.get === 'function') {
        reconcileWithAniList(entriesMap);
      }
      const nowSec = Math.floor(Date.now() / 1000);
      const items = read(HISTORY_KEY);
      let histChanged = false;
      const activeEntries = [
        ...((listsByStatus && listsByStatus.CURRENT) || []),
        ...((listsByStatus && listsByStatus.REPEATING) || []),
      ];
      activeEntries.forEach((e) => {
        if (!e || !e.media) return;
        const alStr = String(e.media_id || '');
        if (!alStr) return;
        const totalEps = Number(e.media.episodes || 0);
        const alProg = Math.max(0, Math.floor(Number(e.progress || 0)));
        if (totalEps > 0 && alProg >= totalEps) return;

        const targetEp = String(alProg + 1);
        const upd = Number(e.updated_at || nowSec);
        const idx = items.findIndex((x) => matchItem(x, alStr, ''));
        if (idx >= 0) {
          const rec = items[idx];
          const episodesMap = Object.assign({}, rec.episodes || {});
          for (let i = 1; i <= Math.min(alProg, 2000); i++) {
            const k = String(i);
            const prevEp = episodesMap[k] || {};
            if (!prevEp.completed) {
              episodesMap[k] = Object.assign({}, prevEp, {
                position_sec: Number(prevEp.position_sec || 0),
                duration_sec: Number(prevEp.duration_sec || 0),
                completed: true,
                updated_at: Math.max(Number(prevEp.updated_at || 0), upd),
              });
            }
          }
          rec.title = rec.title || e.media.title || '';
          rec.poster_url = rec.poster_url || e.media.poster_url || '';
          rec.banner_url = rec.banner_url || e.media.banner_url || '';
          rec.is_adult = Boolean(rec.is_adult || e.media.is_adult || e.media.isAdult);
          rec.episodes = episodesMap;
          rec.max_completed_ep = Math.max(Number(rec.max_completed_ep || 0), alProg);
          rec.synced_anilist_ep = Math.max(Number(rec.synced_anilist_ep || 0), alProg);
          if (upd > Number(rec.updated_at || 0) && Number(rec.position_sec || 0) <= 5) {
            rec.episode = targetEp;
            rec.updated_at = upd;
          }
          histChanged = true;
        } else {
          const episodesMap = {};
          for (let i = 1; i <= Math.min(alProg, 2000); i++) {
            episodesMap[String(i)] = {
              position_sec: 0,
              duration_sec: 0,
              completed: true,
              updated_at: upd,
            };
          }
          items.push({
            anilist_id: alStr,
            miruro_id: '',
            title: e.media.title || `Anime #${alStr}`,
            episode: targetEp,
            mode: '',
            position_sec: 0,
            duration_sec: 0,
            poster_url: e.media.poster_url || '',
            banner_url: e.media.banner_url || '',
            is_adult: Boolean(e.media.is_adult || e.media.isAdult),
            episodes: episodesMap,
            max_completed_ep: alProg,
            synced_anilist_ep: alProg,
            updated_at: upd,
          });
          histChanged = true;
        }
      });
      if (histChanged) {
        items.sort((a, b) => (b.updated_at || 0) - (a.updated_at || 0));
        write(HISTORY_KEY, items.slice(0, 200));
      }

      const planningEntries = ((listsByStatus && listsByStatus.PLANNING) || [])
        .slice()
        .sort((a, b) => Number(b.updated_at || 0) - Number(a.updated_at || 0))
        .slice(0, 100);
      if (planningEntries.length) {
        const wl = read(WATCHLIST_KEY);
        const seen = new Set(wl.map((x) => String(x.anilist_id || '')));
        let wlChanged = false;
        planningEntries.forEach((e) => {
          if (!e || !e.media) return;
          const id = String(e.media_id || '');
          if (!id || seen.has(id)) return;
          seen.add(id);
          wl.push({
            anilist_id: id,
            title: e.media.title || `Anime #${id}`,
            poster_url: e.media.poster_url || '',
            is_adult: Boolean(e.media.is_adult || e.media.isAdult),
            added_at: Number(e.updated_at || nowSec),
          });
          wlChanged = true;
        });
        if (wlChanged) write(WATCHLIST_KEY, wl.slice(0, 300));
      }
    }

    return {
      getHistory,
      upsertHistory,
      markEpisodeCompleted,
      setEpisodeCompletedRange,
      mergeRemoteEntries,
      reconcileWithAniList,
      markSyncedToAniList,
      snapshotAccountState,
      removeHistory,
      clearHistory,
      getDismissedTs,
      getHistoryEntry,
      getEpisodeProgress,
      getWatchedEpisodeSet,
      getWatchlist,
      addWatchlist,
      removeWatchlist,
      clearWatchlist,
    };
  })();

  function esc(s) {
    return String(s == null ? '' : s)
      .replace(/&/g, '&amp;')
      .replace(/</g, '&lt;')
      .replace(/>/g, '&gt;')
      .replace(/"/g, '&quot;')
      .replace(/'/g, '&#39;');
  }

  function validateHexColor(c) {
    return typeof c === 'string' && /^#[0-9a-fA-F]{3,6}$/.test(c.trim()) ? c.trim() : '';
  }

  function showToast(msg, isError = false) {
    clearTimeout(state.toastTimer);
    clearTimeout(state.toastHideTimer);
    toastEl.textContent = msg;
    toastEl.classList.toggle('is-error', isError);
    toastEl.hidden = false;
    requestAnimationFrame(() => toastEl.classList.add('is-visible'));
    state.toastTimer = setTimeout(() => {
      toastEl.classList.remove('is-visible');
      const delay = prefersReducedMotion() ? 0 : 220;
      state.toastHideTimer = setTimeout(() => {
        toastEl.hidden = true;
      }, delay);
    }, 2800);
  }

  const progressState = {
    depth: 0,
    value: 0,
    showTimer: null,
    trickleTimer: null,
    doneTimer: null,
    hideTimer: null,
  };

  function setRouteBarScale(val) {
    if (routeProgressEl) {
      routeProgressEl.style.setProperty('--rp', String(val));
    }
  }

  function startRouteProgress() {
    if (!routeProgressEl) return;
    progressState.depth += 1;
    if (progressState.depth > 1) return;
    clearTimeout(progressState.doneTimer);
    clearTimeout(progressState.hideTimer);
    clearTimeout(progressState.showTimer);
    clearInterval(progressState.trickleTimer);
    progressState.showTimer = setTimeout(() => {
      if (progressState.depth <= 0) return;
      progressState.value = 0.14;
      routeProgressEl.classList.remove('is-completing', 'is-done');
      setRouteBarScale(progressState.value);
      routeProgressEl.classList.add('is-active');
      progressState.trickleTimer = setInterval(() => {
        if (progressState.depth <= 0) {
          clearInterval(progressState.trickleTimer);
          return;
        }
        progressState.value += (0.90 - progressState.value) * 0.22;
        setRouteBarScale(Number(progressState.value.toFixed(4)));
      }, 320);
    }, 100);
  }

  function doneRouteProgress() {
    if (!routeProgressEl) return;
    if (progressState.depth > 0) progressState.depth -= 1;
    if (progressState.depth > 0) return;
    clearTimeout(progressState.showTimer);
    clearInterval(progressState.trickleTimer);
    if (!routeProgressEl.classList.contains('is-active')) {
      setRouteBarScale(0);
      return;
    }
    routeProgressEl.classList.remove('is-active');
    routeProgressEl.classList.add('is-completing');
    setRouteBarScale(1);
    progressState.doneTimer = setTimeout(() => {
      routeProgressEl.classList.remove('is-completing');
      routeProgressEl.classList.add('is-done');
      progressState.hideTimer = setTimeout(() => {
        routeProgressEl.classList.remove('is-done');
        setRouteBarScale(0);
      }, 240);
    }, 180);
  }

  function setRouteProgress(active) {
    if (active) startRouteProgress();
    else doneRouteProgress();
  }

  function setPageMeta(title, description = DEFAULT_DESC) {
    document.title = title || 'ani-web';
    const desc = String(description || DEFAULT_DESC).replace(/\s+/g, ' ').trim().slice(0, 160);
    const setMeta = (sel, val) => {
      const el = document.querySelector(sel);
      if (el) el.setAttribute('content', val);
    };
    setMeta('meta[name="description"]', desc);
    setMeta('meta[property="og:title"]', title || 'ani-web');
    setMeta('meta[property="og:description"]', desc);
    setMeta('meta[name="twitter:title"]', title || 'ani-web');
    setMeta('meta[name="twitter:description"]', desc);
  }

  function bindLazyImages(root) {
    if (!root) return;
    root.querySelectorAll('img.lazy-img').forEach((img) => {
      if (img.complete && img.naturalWidth > 0) {
        img.classList.add('is-loaded');
        return;
      }
      const markLoaded = () => img.classList.add('is-loaded');
      img.addEventListener('load', markLoaded, { once: true });
      img.addEventListener('error', markLoaded, { once: true });
    });
  }

  function appendHTMLFragment(container, html, bindFn = null) {
    if (!container || !html) return;
    const tpl = document.createElement('template');
    tpl.innerHTML = html;
    if (bindFn) bindFn(tpl.content);
    container.appendChild(tpl.content);
  }

  function createInfinitePager(hostEl, { loadMore, getStatus, rootMargin = '0px 0px 420px 0px', maxSilentAuto = 4 } = {}) {
    if (!hostEl) {
      return { update() {}, reset() {}, destroy() {} };
    }
    hostEl.classList.add('load-more-wrap');
    hostEl.innerHTML = '<div class="pager-sentinel" aria-hidden="true"></div><div class="pager-status" aria-live="polite"></div>';
    const sentinel = hostEl.querySelector('.pager-sentinel');
    const statusEl = hostEl.querySelector('.pager-status');

    let observer = null;
    let activeRoot = undefined;
    let observing = false;
    let destroyed = false;
    let inFlight = false;
    let silentAutoCount = 0;
    let pausedForEmptyPages = false;
    let checkTimer = null;

    const getScrollRoot = () => (isAppScrollContainer() ? appEl : null);

    const stopObserving = () => {
      if (observer && observing) {
        observer.unobserve(sentinel);
        observing = false;
      }
    };

    const startObserving = () => {
      if (destroyed || typeof IntersectionObserver === 'undefined') return;
      const root = getScrollRoot();
      if (!observer || activeRoot !== root) {
        if (observer) observer.disconnect();
        activeRoot = root;
        observing = false;
        observer = new IntersectionObserver((entries) => {
          if (destroyed) return;
          for (const entry of entries) {
            if (entry.isIntersecting) {
              trigger(false);
              break;
            }
          }
        }, { root, rootMargin, threshold: 0 });
      }
      if (!observing) {
        observer.observe(sentinel);
        observing = true;
      }
    };

    const isSentinelNearViewport = () => {
      if (destroyed || hostEl.hidden) return false;
      if (!sentinel.getClientRects().length) return false;
      const rect = sentinel.getBoundingClientRect();
      const root = getScrollRoot();
      const rootBottom = root
        ? root.getBoundingClientRect().bottom
        : (window.innerHeight || document.documentElement.clientHeight || 0);
      return rect.top <= rootBottom + 420;
    };

    const scheduleCheck = () => {
      if (destroyed) return;
      if (checkTimer) clearTimeout(checkTimer);
      checkTimer = setTimeout(() => {
        checkTimer = null;
        if (destroyed) return;
        const st = (getStatus && getStatus()) || {};
        if (st.hasMore && !st.loading && !st.error && !pausedForEmptyPages && !inFlight && isSentinelNearViewport()) {
          trigger(false);
        }
      }, 80);
    };

    const bindRetryBtn = () => {
      const btn = statusEl.querySelector('[data-pager-retry]');
      if (btn) {
        btn.addEventListener('click', () => trigger(true));
      }
    };

    const update = () => {
      if (destroyed) return;
      const st = (getStatus && getStatus()) || {};
      const hasMore = Boolean(st.hasMore);
      const loading = Boolean(st.loading);
      const errMsg = st.error ? String(st.error) : '';
      const shown = Number(st.shown) || 0;
      const total = Number(st.total) || 0;
      const minForEndNote = Number(st.minForEndNote) || 0;

      if (!hasMore && !loading && !errMsg) {
        stopObserving();
        if (minForEndNote > 0 && shown >= minForEndNote) {
          hostEl.hidden = false;
          statusEl.innerHTML = `<span class="pager-end">All ${shown} items shown</span>`;
        } else {
          statusEl.innerHTML = '';
          hostEl.hidden = true;
        }
        return;
      }

      hostEl.hidden = false;
      if (loading) {
        stopObserving();
        const label = total > 0 ? `Loading more · ${shown} of ${total}` : 'Loading more...';
        statusEl.innerHTML = `<span class="pager-loading"><span class="pager-spinner" aria-hidden="true"></span><span>${esc(label)}</span></span>`;
        return;
      }

      if (errMsg) {
        stopObserving();
        statusEl.innerHTML = `
          <div class="pager-error">
            <span class="pager-error-msg">Could not load more (${esc(errMsg)})</span>
            <button type="button" class="btn btn-secondary btn-sm" data-pager-retry>Load More</button>
          </div>
        `;
        bindRetryBtn();
        return;
      }

      if (pausedForEmptyPages || typeof IntersectionObserver === 'undefined') {
        stopObserving();
        const countPart = total > 0 ? `<span class="pager-end">${shown} of ${total}</span>` : '';
        statusEl.innerHTML = `${countPart}<button type="button" class="btn btn-secondary btn-sm" data-pager-retry>Load More</button>`;
        bindRetryBtn();
        return;
      }

      statusEl.innerHTML = total > 0 ? `<span class="pager-end">${shown} of ${total}</span>` : '';
      startObserving();
      scheduleCheck();
    };

    const trigger = async (manual = false) => {
      if (destroyed || inFlight) return;
      const st = (getStatus && getStatus()) || {};
      if (!st.hasMore || st.loading) return;
      if (!manual && (st.error || pausedForEmptyPages)) return;

      if (manual) {
        silentAutoCount = 0;
        pausedForEmptyPages = false;
      }

      const prevShown = Number(st.shown) || 0;
      inFlight = true;
      try {
        if (loadMore) await loadMore({ manual });
      } finally {
        inFlight = false;
        if (!destroyed) {
          const nextSt = (getStatus && getStatus()) || {};
          if (!manual && nextSt.hasMore && !nextSt.error) {
            if ((Number(nextSt.shown) || 0) <= prevShown) {
              silentAutoCount += 1;
              if (silentAutoCount >= maxSilentAuto) {
                pausedForEmptyPages = true;
              }
            } else {
              silentAutoCount = 0;
            }
          } else if (manual && !nextSt.error) {
            silentAutoCount = 0;
            pausedForEmptyPages = false;
          }
          update();
        }
      }
    };

    const onUserScroll = () => {
      silentAutoCount = 0;
    };
    window.addEventListener('scroll', onUserScroll, { passive: true });
    if (appEl) appEl.addEventListener('scroll', onUserScroll, { passive: true });

    const destroy = () => {
      if (destroyed) return;
      destroyed = true;
      if (checkTimer) {
        clearTimeout(checkTimer);
        checkTimer = null;
      }
      if (observer) {
        observer.disconnect();
        observer = null;
      }
      window.removeEventListener('scroll', onUserScroll);
      if (appEl) appEl.removeEventListener('scroll', onUserScroll);
      hostEl.innerHTML = '';
      hostEl.hidden = true;
    };

    state.viewCleanups.push(destroy);

    return {
      update,
      reset() {
        silentAutoCount = 0;
        pausedForEmptyPages = false;
        update();
      },
      destroy,
    };
  }

  function initCarousels(root) {
    if (!root) return;
    root.querySelectorAll('.rail-wrap').forEach((wrap) => {
      const scroller = wrap.querySelector('.poster-rail, .continue-rail, .airing-strip');
      const prevBtn = wrap.querySelector('.rail-prev');
      const nextBtn = wrap.querySelector('.rail-next');
      if (!scroller) return;

      const sync = () => {
        const maxScroll = Math.max(0, scroller.scrollWidth - scroller.clientWidth);
        const left = scroller.scrollLeft;
        const hasLeft = left > 8;
        const hasRight = maxScroll - left > 8;
        wrap.classList.toggle('has-left', hasLeft);
        wrap.classList.toggle('has-right', hasRight);
        if (prevBtn) prevBtn.disabled = !hasLeft;
        if (nextBtn) nextBtn.disabled = !hasRight;
      };

      const stepScroll = (dir) => {
        const dist = Math.max(240, Math.round(scroller.clientWidth * 0.82));
        scroller.scrollBy({ left: dir * dist, behavior: prefersReducedMotion() ? 'auto' : 'smooth' });
      };

      if (prevBtn) prevBtn.addEventListener('click', () => stepScroll(-1));
      if (nextBtn) nextBtn.addEventListener('click', () => stepScroll(1));
      scroller.addEventListener('scroll', sync, { passive: true });
      if (wrap._carouselSyncResize) {
        window.removeEventListener('resize', wrap._carouselSyncResize);
      }
      wrap._carouselSyncResize = sync;
      window.addEventListener('resize', sync, { passive: true });
      state.viewCleanups.push(() => {
        if (wrap._carouselSyncResize === sync) {
          window.removeEventListener('resize', sync);
          wrap._carouselSyncResize = null;
        }
      });
      requestAnimationFrame(sync);
    });
  }

  function skeletonCards(count, isContinue = false) {
    return Array.from({ length: count }, () => (
      isContinue
        ? '<div class="skel-card"><div class="skeleton skel-continue"></div><div class="skeleton skel-card-title"></div><div class="skeleton skel-card-sub"></div></div>'
        : '<div class="skel-card"><div class="skeleton skel-card-poster"></div><div class="skeleton skel-card-title"></div><div class="skeleton skel-card-sub"></div></div>'
    )).join('');
  }

  function skeletonHome() {
    return `
      <div class="skeleton skel-hero"></div>
      <div class="page-wrap">
        <section class="section">
          <div class="skeleton skel-pill" style="width:180px;margin-bottom:16px"></div>
          <div class="skel-rail">${skeletonCards(7)}</div>
        </section>
        <section class="section">
          <div class="skeleton skel-pill" style="width:210px;margin-bottom:16px"></div>
          <div class="skel-rail">${skeletonCards(7)}</div>
        </section>
      </div>
    `;
  }

  function skeletonGrid(count = 12) {
    return `<div class="poster-grid">${skeletonCards(count)}</div>`;
  }

  function skeletonDetail() {
    return `
      <div class="skeleton skel-detail"></div>
      <div class="page-wrap">
        <div class="skeleton skel-pill" style="width:160px;margin-bottom:16px"></div>
        <div class="episode-grid">${Array.from({ length: 12 }, () => '<div class="skeleton skel-pill" style="height:42px"></div>').join('')}</div>
      </div>
    `;
  }

  function skeletonProfile() {
    return `
      <div class="skeleton" style="height:220px"></div>
      <div class="page-wrap">
        <div class="stats-grid">${Array.from({ length: 4 }, () => '<div class="skeleton" style="height:82px;border-radius:14px"></div>').join('')}</div>
        <div class="wl-list">${Array.from({ length: 5 }, () => '<div class="skeleton skel-row"></div>').join('')}</div>
      </div>
    `;
  }

  function skeletonSchedule() {
    return `
      <section class="section">
        <div class="skeleton skel-pill" style="width:180px;margin-bottom:16px"></div>
        <div class="poster-grid">${skeletonCards(10)}</div>
      </section>
    `;
  }

  function skeletonSidebarEps() {
    return Array.from({ length: 8 }, () => '<div class="skeleton" style="height:40px;border-radius:10px"></div>').join('');
  }

  const modalStack = [];

  function closeModal(id, opts = {}) {
    const el = document.getElementById(id);
    if (el && !el.classList.contains('is-closing')) {
      el.classList.remove('is-visible');
      el.classList.add('is-closing');
      const delay = prefersReducedMotion() ? 0 : 180;
      setTimeout(() => {
        if (el.parentNode) el.remove();
      }, delay);
    }
    const idx = modalStack.findIndex((m) => m.id === id);
    if (idx >= 0) {
      const [item] = modalStack.splice(idx, 1);
      if (item.restoreFocus && item.restoreFocus.isConnected && typeof item.restoreFocus.focus === 'function') {
        item.restoreFocus.focus();
      }
      if (!opts.fromPopstate) {
        popOverlayHistory('modal', id);
      }
      if (modalStack.length) {
        navState.currentOverlay = { type: 'modal', id: modalStack[modalStack.length - 1].id };
      }
    }
  }

  function closeTopModal(opts = {}) {
    if (!modalStack.length) return false;
    closeModal(modalStack[modalStack.length - 1].id, opts);
    return true;
  }

  function openModal(id, title, bodyHTML, opts = {}) {
    const prev = document.getElementById(id);
    if (prev) prev.remove();
    closeModal(id, { fromPopstate: true });
    const restoreFocus = document.activeElement;
    const backdrop = document.createElement('div');
    backdrop.className = 'modal-backdrop';
    backdrop.id = id;
    backdrop.setAttribute('role', 'dialog');
    backdrop.setAttribute('aria-modal', 'true');
    backdrop.setAttribute('aria-labelledby', `${id}-title`);
    backdrop.innerHTML = `
      <div class="modal-card ${opts.wide ? 'modal-card--wide' : ''}">
        <div class="modal-head">
          <h2 id="${id}-title" class="section-title" style="margin:0">${esc(title)}</h2>
          <button type="button" class="btn btn-secondary btn-sm btn-icon" data-modal-close aria-label="Close modal">${ICONS.close}</button>
        </div>
        <div class="modal-body">${bodyHTML}</div>
      </div>
    `;
    backdrop.addEventListener('click', (e) => {
      if (e.target === backdrop) closeModal(id);
    });
    const closeBtn = backdrop.querySelector('[data-modal-close]');
    if (closeBtn) closeBtn.addEventListener('click', () => closeModal(id));
    backdrop.addEventListener('keydown', (e) => {
      if (e.key !== 'Tab') return;
      const focusable = Array.from(backdrop.querySelectorAll('button:not([disabled]), [href], input:not([disabled]), select:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex="-1"])'))
        .filter((el) => el.offsetParent !== null || el === document.activeElement);
      if (!focusable.length) return;
      const first = focusable[0];
      const last = focusable[focusable.length - 1];
      if (e.shiftKey && document.activeElement === first) {
        e.preventDefault();
        last.focus();
      } else if (!e.shiftKey && document.activeElement === last) {
        e.preventDefault();
        first.focus();
      }
    });
    document.body.appendChild(backdrop);
    requestAnimationFrame(() => backdrop.classList.add('is-visible'));
    modalStack.push({ id, restoreFocus });
    pushOverlayHistory({ type: 'modal', id });
    if (closeBtn) closeBtn.focus();
    return backdrop;
  }

  function openShortcutsModal() {
    if (document.getElementById('shortcuts-modal')) return;
    const rows = [
      ['/', 'Focus search'],
      ['?', 'Toggle shortcuts'],
      ['Space / K', 'Play / Pause'],
      ['Left / Right', 'Seek 5s'],
      ['J / L', 'Seek 10s'],
      ['Up / Down', 'Volume 5%'],
      ['0 - 9', 'Jump 0% - 90%'],
      ['< / >', 'Playback speed'],
      [', / .', 'Step 1 frame'],
      [';', 'Mark skip start / end'],
      ["'", 'Open AniSkip submit'],
      ['M', 'Mute / Unmute'],
      ['C', 'Toggle subtitles'],
      ['S', 'Skip OP / ED'],
      ['T', 'Theater mode'],
      ['F', 'Fullscreen'],
      ['P', 'Picture-in-Picture'],
      ['Esc', 'Close menu / modal'],
    ];
    const body = `
      <div class="shortcuts-grid">
        ${rows.map(([k, lbl]) => `<div class="shortcut-row"><span>${esc(lbl)}</span><kbd class="shortcut-kbd">${esc(k)}</kbd></div>`).join('')}
      </div>
    `;
    openModal('shortcuts-modal', 'Keyboard Shortcuts', body);
  }

  function toggleShortcutsModal() {
    if (document.getElementById('shortcuts-modal')) closeModal('shortcuts-modal');
    else openShortcutsModal();
  }

  function openTrailerModal(trailer, title) {
    if (!trailer || trailer.site !== 'youtube' || !/^[a-zA-Z0-9_-]{6,20}$/.test(trailer.id || '')) {
      showToast('Trailer unavailable', true);
      return;
    }
    const src = `https://www.youtube-nocookie.com/embed/${encodeURIComponent(trailer.id)}?autoplay=1&rel=0`;
    openModal(
      'trailer-modal',
      `${title} Trailer`,
      `<iframe class="trailer-frame" src="${esc(src)}" title="${esc(title)} trailer" referrerpolicy="strict-origin-when-cross-origin" allow="autoplay; encrypted-media; picture-in-picture" allowfullscreen></iframe>`,
      { wide: true },
    );
  }

  function authHeaders(extra, method = 'GET') {
    const h = Object.assign({}, extra || {});
    if (method !== 'GET' && method !== 'HEAD') {
      h['X-Client-ID'] = CLIENT_ID;
      if (state.csrfToken) {
        h['X-CSRF-Token'] = state.csrfToken;
      }
    }
    return h;
  }

  let powInFlight = null;

  async function solvePowChallenge(ch) {
    if (!ch || !ch.challenge) throw new Error('missing challenge');
    const challenge = String(ch.challenge);
    const difficulty = Math.max(8, Math.min(24, Number(ch.difficulty) || 16));

    if (typeof Worker !== 'undefined') {
      try {
        return await new Promise((resolve, reject) => {
          const w = new Worker('/pow-worker.js?v=34');
          const finish = (fn, val) => {
            try { w.terminate(); } catch { /* ignore */ }
            fn(val);
          };
          w.onmessage = (ev) => {
            const msg = ev.data || {};
            if (msg.nonce) finish(resolve, msg.nonce);
            else finish(reject, new Error(msg.error || 'pow failed'));
          };
          w.onerror = () => finish(reject, new Error('pow worker error'));
          w.postMessage({ challenge, difficulty });
        });
      } catch {
        // Fallback to main-thread SubtleCrypto if worker creation is blocked.
      }
    }

    if (!window.crypto || !window.crypto.subtle) {
      throw new Error('browser verification requires WebCrypto');
    }
    const enc = new TextEncoder();
    const maxIter = 10000000;
    const deadline = Date.now() + 20000;
    for (let n = 0; n < maxIter; n++) {
      if ((n & 0x3ff) === 0 && Date.now() > deadline) {
        throw new Error('browser verification timed out');
      }
      const cand = n.toString(36);
      const dig = new Uint8Array(await window.crypto.subtle.digest('SHA-256', enc.encode(`${challenge}:${cand}`)));
      let zeros = 0;
      for (let i = 0; i < dig.length; i++) {
        if (dig[i] === 0) {
          zeros += 8;
        } else {
          zeros += Math.clz32(dig[i]) - 24;
          break;
        }
      }
      if (zeros >= difficulty) return cand;
    }
    throw new Error('browser verification limit exceeded');
  }

  async function ensurePowClearance(initialChallenge = null) {
    if (powInFlight) return powInFlight;
    powInFlight = (async () => {
      let ch = initialChallenge;
      if (!ch) {
        const chRes = await fetch('/api/pow/challenge', { credentials: 'same-origin' });
        if (!chRes.ok) throw new Error(`HTTP ${chRes.status}`);
        ch = await chRes.json();
      }
      const nonce = await solvePowChallenge(ch);
      const headers = authHeaders({ 'Content-Type': 'application/json' }, 'POST');
      const vRes = await fetch('/api/pow/verify', {
        method: 'POST',
        credentials: 'same-origin',
        headers,
        body: JSON.stringify({
          challenge: ch.challenge,
          nonce,
          difficulty: ch.difficulty,
          expires: ch.expires,
          sig: ch.sig,
        }),
      });
      if (!vRes.ok) {
        throw new Error('verification check failed');
      }
      state.powVerified = true;
    })().finally(() => {
      powInFlight = null;
    });
    return powInFlight;
  }

  async function apiFetch(url, opts = {}) {
    const method = String(opts.method || 'GET').toUpperCase();
    const headers = authHeaders(opts.headers, method);
    const reqOpts = Object.assign({ credentials: 'same-origin' }, opts, { headers });
    delete reqOpts.timeoutMs;
    delete reqOpts._skipAuthDemote;
    delete reqOpts._powRetried;

    let timeoutId = null;
    let timeoutCtrl = null;
    let abortCleanup = null;
    if (opts.timeoutMs > 0 && typeof AbortController !== 'undefined') {
      timeoutCtrl = new AbortController();
      if (opts.signal) {
        if (opts.signal.aborted) {
          timeoutCtrl.abort(opts.signal.reason);
        } else {
          const forwardAbort = () => timeoutCtrl.abort(opts.signal.reason);
          opts.signal.addEventListener('abort', forwardAbort, { once: true });
          abortCleanup = () => opts.signal.removeEventListener('abort', forwardAbort);
        }
      }
      reqOpts.signal = timeoutCtrl.signal;
      timeoutId = setTimeout(() => timeoutCtrl.abort(new DOMException('Request timeout', 'TimeoutError')), opts.timeoutMs);
    }

    if (opts.body && typeof opts.body === 'object' && !(opts.body instanceof FormData)) {
      headers['Content-Type'] = 'application/json';
      reqOpts.body = JSON.stringify(opts.body);
    }

    let res;
    try {
      res = await fetch(url, reqOpts);
    } finally {
      if (timeoutId) clearTimeout(timeoutId);
      if (abortCleanup) abortCleanup();
    }
    const ct = String(res.headers.get('content-type') || '').toLowerCase();
    let data = null;
    let rawText = '';

    if (ct.includes('application/json')) {
      try {
        data = await res.json();
      } catch {
        // invalid json
      }
    } else {
      try {
        rawText = await res.text();
        if (rawText && rawText.trim().startsWith('{')) {
          data = JSON.parse(rawText);
        }
      } catch {
        // non-json response
      }
    }

    if (
      res.headers.get('cf-mitigated') === 'challenge' ||
      ((res.status === 403 || res.status === 503) && ct.includes('text/html') &&
        /cdn-cgi|challenge-platform|just a moment/i.test(rawText))
    ) {
      const lastReload = Number(safeStorageGet(typeof sessionStorage !== 'undefined' ? sessionStorage : null, 'ani_cf_reload_ts') || '0');
      const err = new Error('Security verification required. Reloading...');
      err.status = res.status;
      if (Date.now() - lastReload > 8000) {
        safeStorageSet(typeof sessionStorage !== 'undefined' ? sessionStorage : null, 'ani_cf_reload_ts', String(Date.now()));
        showToast('Security verification required. Reloading...', true);
        setTimeout(() => window.location.reload(), 650);
      }
      throw err;
    }

    if (res.status === 428 && data && data.pow_required && !opts._powRetried) {
      await ensurePowClearance(data.challenge || null);
      return apiFetch(url, Object.assign({}, opts, { _powRetried: true }));
    }

    if (!res.ok) {
      const msg = (data && (data.error || data.message)) || `HTTP ${res.status}`;
      const err = new Error(msg);
      err.status = res.status;
      err.data = data;
      if (res.status === 401 && state.authenticated && !opts._skipAuthDemote) {
        demoteToLocalSession().catch(() => {});
      }
      throw err;
    }
    return data;
  }

  function detectClientAgeSignal() {
    try {
      const nav = window.navigator || {};
      const declared = nav.ageSignals || nav.declaredAgeRange;
      if (declared && typeof declared === 'object') {
        if (declared.isAdult === true || Number(declared.minAge) >= 18) return 'adult';
        if (declared.isMinor === true || (Number(declared.maxAge) > 0 && Number(declared.maxAge) < 18)) return 'minor';
      }
    } catch {
      // ignore unsupported platform bridge
    }
    return 'unknown';
  }

  function applyAgePolicy(serverSignal) {
    const clientSig = detectClientAgeSignal();
    let effective = serverSignal || 'unknown';
    if (serverSignal === 'minor' || clientSig === 'minor') {
      effective = 'minor';
    } else if (effective === 'unknown' && clientSig !== 'unknown') {
      effective = clientSig;
    }
    state.ageSignal = effective;
    if (effective === 'minor') {
      state.nsfw = false;
      localStorage.setItem('ani_web_nsfw', '0');
      localStorage.removeItem(AGE_VERIFIED_KEY);
      if (nsfwBtn) nsfwBtn.hidden = true;
      updateNsfwUI();
      return;
    }
    if (nsfwBtn) nsfwBtn.hidden = false;
    if (effective === 'adult') {
      localStorage.setItem(AGE_VERIFIED_KEY, '1');
    } else if (state.nsfw && localStorage.getItem(AGE_VERIFIED_KEY) !== '1') {
      state.nsfw = false;
      localStorage.setItem('ani_web_nsfw', '0');
      updateNsfwUI();
    }
  }

  function enableNsfwAndConfirm(markVerified = false) {
    if (state.ageSignal === 'minor') {
      showToast('18+ content is restricted on this device.', true);
      return false;
    }
    if (markVerified) {
      localStorage.setItem(AGE_VERIFIED_KEY, '1');
    }
    state.nsfw = true;
    localStorage.setItem('ani_web_nsfw', '1');
    updateNsfwUI();
    clearViewCache();
    navState.clearSnapshots();
    return true;
  }

  function renderAdultContentGate({ onUnlock = null, forceMinor = false } = {}) {
    setPageMeta('18+ Content Restricted · ani-web', 'Age verification required to view 18+ titles on ani-web.');
    const isMinor = forceMinor || state.ageSignal === 'minor';
    const verified = state.ageSignal === 'adult' || localStorage.getItem(AGE_VERIFIED_KEY) === '1';

    if (isMinor) {
      appEl.innerHTML = `
        <div class="page-wrap">
          <div class="adult-gate-card" role="alert">
            <span class="adult-gate-badge">18+ RESTRICTED</span>
            <h1 class="adult-gate-title">18+ Content Restricted</h1>
            <p class="adult-gate-desc">Access to 18+ anime is restricted based on your browser or device age signal.</p>
            <div class="adult-gate-actions">
              <button type="button" class="btn btn-primary" id="ag-home-btn">Back to Home</button>
            </div>
          </div>
        </div>
      `;
      const hb = document.getElementById('ag-home-btn');
      if (hb) hb.addEventListener('click', () => navigate('/'));
      setScrollY(0);
      return;
    }

    const title = verified ? '18+ content is off' : '18+ age verification required';
    const desc = verified
      ? 'This direct link leads to an 18+ title, but 18+ mode is currently turned off on this device.'
      : 'This direct link leads to an 18+ title intended strictly for viewers aged 18 or older. Confirm your age once to enable 18+ content on this browser.';
    const btnLabel = verified ? 'Enable 18+' : 'I am 18 or older';

    appEl.innerHTML = `
      <div class="page-wrap">
        <div class="adult-gate-card" role="region" aria-label="${esc(title)}">
          <span class="adult-gate-badge">18+ ONLY</span>
          <h1 class="adult-gate-title">${esc(title)}</h1>
          <p class="adult-gate-desc">${esc(desc)}</p>
          <div class="adult-gate-actions">
            <button type="button" class="btn btn-secondary" id="ag-safe-btn">Back to Home</button>
            <button type="button" class="btn btn-primary" id="ag-confirm-btn">${esc(btnLabel)}</button>
          </div>
        </div>
      </div>
    `;
    const sb = document.getElementById('ag-safe-btn');
    const cb = document.getElementById('ag-confirm-btn');
    if (sb) sb.addEventListener('click', () => navigate('/'));
    if (cb) {
      cb.addEventListener('click', () => {
        if (!enableNsfwAndConfirm(true)) return;
        showToast('18+ content enabled');
        if (typeof onUnlock === 'function') onUnlock();
        else router({ force: true });
      });
    }
    setScrollY(0);
  }

  function openAgeGateModal(onConfirm) {
    const body = `
      <div class="age-gate-body">
        <p class="age-gate-lead">You are about to show 18+ titles in search, browse grids, and release schedules.</p>
        <p class="age-gate-note">Adult entries may link to third-party sources intended strictly for viewers aged 18 or older. Confirm once for this browser.</p>
        <div class="age-gate-actions">
          <button type="button" class="btn btn-secondary" id="age-gate-cancel">Keep 18+ Off</button>
          <button type="button" class="btn btn-primary" id="age-gate-confirm">I am 18 or older</button>
        </div>
      </div>
    `;
    const modal = openModal('age-gate-modal', 'Age Verification', body);
    modal.querySelector('#age-gate-cancel').addEventListener('click', () => closeModal('age-gate-modal'));
    modal.querySelector('#age-gate-confirm').addEventListener('click', () => {
      localStorage.setItem(AGE_VERIFIED_KEY, '1');
      closeModal('age-gate-modal');
      if (onConfirm) onConfirm();
    });
  }

  function nsfwQuery() {
    return state.nsfw ? '1' : '0';
  }

  function fmtCountdown(sec) {
    if (!Number.isFinite(sec) || sec <= 0) return 'Airing soon';
    const d = Math.floor(sec / 86400);
    const h = Math.floor((sec % 86400) / 3600);
    const m = Math.floor((sec % 3600) / 60);
    if (d > 0) return `${d}d ${h}h`;
    if (h > 0) return `${h}h ${m}m`;
    return `${m}m`;
  }

  function isNextAiringFuture(nextAiring) {
    if (!nextAiring || !nextAiring.episode) return false;
    const nowSec = Math.floor(Date.now() / 1000);
    if (Number(nextAiring.airing_at || 0) > 0) {
      return Number(nextAiring.airing_at) > nowSec;
    }
    return Number(nextAiring.time_until_airing || 0) > 0;
  }

  function isEpisodeNumberUnreleased(epNum, meta) {
    if (!meta) return false;
    if (meta.status === 'NOT_YET_RELEASED') return true;
    const n = Number(epNum);
    if (Number.isFinite(n) && n > 0 && isNextAiringFuture(meta.next_airing)) {
      return n >= Number(meta.next_airing.episode);
    }
    return false;
  }

  function isEpisodeUnreleased(ep, meta) {
    if (!ep) return false;
    if (meta && meta.status === 'NOT_YET_RELEASED') return true;
    const epNum = Number(ep.number);
    if (meta && isNextAiringFuture(meta.next_airing) && Number.isFinite(epNum) && epNum > 0) {
      return epNum >= Number(meta.next_airing.episode);
    }
    if (meta && meta.status === 'FINISHED') return false;
    const nowMs = Date.now();
    if (ep.airing_at && Number(ep.airing_at) > 0) {
      return Number(ep.airing_at) * 1000 > nowMs;
    }
    if (ep.unreleased) return true;
    if (ep.aired_on) {
      const raw = String(ep.aired_on).trim();
      const parsedMs = /^\d{4}-\d{2}-\d{2}$/.test(raw) ? Date.parse(`${raw}T00:00:00Z`) : Date.parse(raw);
      if (Number.isFinite(parsedMs) && parsedMs > nowMs + 86400000) {
        return true;
      }
    }
    return false;
  }

  function formatEpisodeReleaseHint(ep, meta, { short = false } = {}) {
    const nowSec = Math.floor(Date.now() / 1000);
    const epNum = ep ? Number(ep.number) : NaN;
    let airAt = ep && Number(ep.airing_at || 0);
    if (!airAt && meta && isNextAiringFuture(meta.next_airing)) {
      if (!ep || (Number.isFinite(epNum) && epNum === Number(meta.next_airing.episode))) {
        airAt = Number(meta.next_airing.airing_at || (nowSec + Number(meta.next_airing.time_until_airing || 0)));
      }
    }
    if (airAt > nowSec) {
      const cd = fmtCountdown(airAt - nowSec);
      return short ? `In ${cd}` : `Airs in ${cd}`;
    }
    if (ep && ep.aired_on) {
      const raw = String(ep.aired_on).trim();
      const ts = /^\d{4}-\d{2}-\d{2}$/.test(raw) ? Date.parse(`${raw}T00:00:00Z`) : Date.parse(raw);
      if (Number.isFinite(ts)) {
        const d = new Date(ts).toLocaleDateString(undefined, { month: 'short', day: 'numeric', timeZone: 'UTC' });
        return short ? d : `Airs ${d}`;
      }
    }
    return 'Upcoming';
  }

  function fmtTimeShort(sec) {
    if (!Number.isFinite(sec) || sec <= 0) return '0:00';
    const m = Math.floor(sec / 60);
    const s = Math.floor(sec % 60);
    return `${m}:${s < 10 ? '0' + s : s}`;
  }

  function setNavActive(name) {
    document.querySelectorAll('.nav-link, .bottom-nav-link').forEach((el) => {
      const active = el.getAttribute('data-nav') === name;
      el.classList.toggle('is-active', active);
      if (active) el.setAttribute('aria-current', 'page');
      else el.removeAttribute('aria-current');
    });
  }

  function setMode(mode) {
    state.mode = mode === 'dub' ? 'dub' : 'sub';
    localStorage.setItem('ani_web_mode', state.mode);
    modeBtns.forEach((b) => {
      const active = b.getAttribute('data-mode') === state.mode;
      b.classList.toggle('is-active', active);
      b.setAttribute('aria-pressed', String(active));
    });
  }

  function updateNsfwUI() {
    nsfwBtn.classList.toggle('is-active', state.nsfw);
    nsfwBtn.setAttribute('aria-pressed', String(state.nsfw));
  }

  function updateAuthUI() {
    if (state.authenticated && state.profile) {
      const avatar = safeUrl(state.profile.avatar_medium || state.profile.avatar_large || '');
      authBtn.innerHTML = `${avatar ? `<img class="auth-avatar" src="${esc(avatar)}" alt="">` : `${ICONS.user}<span class="auth-dot"></span>`}<span class="auth-label">${esc(state.profile.name)}</span>`;
      authBtn.title = 'Open AniList Profile';
      authBtn.setAttribute('aria-label', `${state.profile.name} · Open AniList Profile`);
      authBtn.classList.add('is-authed');
      if (navListLink) navListLink.setAttribute('href', '/profile');
      if (bottomNavList) bottomNavList.setAttribute('href', '/profile');
      if (bottomNavListLabel) bottomNavListLabel.textContent = 'Profile';
    } else if (state.authenticated) {
      authBtn.innerHTML = `${ICONS.user}<span class="auth-dot"></span><span class="auth-label">Profile</span>`;
      authBtn.title = 'Open AniList Profile';
      authBtn.setAttribute('aria-label', 'Open AniList Profile');
      authBtn.classList.add('is-authed');
      if (navListLink) navListLink.setAttribute('href', '/profile');
      if (bottomNavList) bottomNavList.setAttribute('href', '/profile');
      if (bottomNavListLabel) bottomNavListLabel.textContent = 'Profile';
    } else {
      authBtn.innerHTML = `${ICONS.user}<span class="auth-label">Sign In</span>`;
      authBtn.title = 'Sign in with AniList';
      authBtn.setAttribute('aria-label', 'Sign in with AniList');
      authBtn.classList.remove('is-authed');
      if (navListLink) navListLink.setAttribute('href', '/list');
      if (bottomNavList) bottomNavList.setAttribute('href', '/list');
      if (bottomNavListLabel) bottomNavListLabel.textContent = 'My List';
    }
  }

  function startAniListLogin() {
    if (state.authConfigured) {
      safeStorageSet(typeof sessionStorage !== 'undefined' ? sessionStorage : null, POST_LOGIN_HASH_KEY, normalizeRoute());
      let targetUrl = '/api/auth/login';
      const cand = String(state.loginUrl || '').trim();
      if (cand.startsWith('/') && !cand.startsWith('//')) {
        targetUrl = cand;
      } else if (cand) {
        try {
          const parsed = new URL(cand, window.location.origin);
          if (parsed.protocol === 'https:' || parsed.protocol === 'http:') {
            targetUrl = parsed.href;
          }
        } catch {
          // fallback to default login path
        }
      }
      window.location.href = targetUrl;
    } else {
      showToast('AniList sign-in is not configured on this server.', true);
    }
  }

  function hydrateAniListLists(wl) {
    if (!wl || wl.source !== 'anilist') return;
    state.anilistLists = wl.lists_by_status || {
      CURRENT: [], PLANNING: [], COMPLETED: [], PAUSED: [], DROPPED: [], REPEATING: [],
    };
    state.anilistCustomLists = Array.isArray(wl.groups)
      ? wl.groups.filter((g) => g && g.is_custom_list)
      : [];
    state.anilistEntries.clear();
    Object.values(state.anilistLists).forEach((arr) => {
      (arr || []).forEach((e) => {
        state.anilistEntries.set(e.media_id, e);
      });
    });
    state.anilistCustomLists.forEach((grp) => {
      ((grp && grp.entries) || []).forEach((e) => {
        if (e && e.media_id && !state.anilistEntries.has(e.media_id)) {
          state.anilistEntries.set(e.media_id, e);
        }
      });
    });
  }

  const PREFS_UPDATED_KEY = 'ani_web_prefs_updated_at';
  const SUB_PREF_KEY = 'ani_web_sub_pref';
  const SERVER_PREF_KEY = 'ani_web_pref_server';

  function getSavedServerPref() {
    try {
      const raw = localStorage.getItem(SERVER_PREF_KEY);
      if (!raw) return null;
      const parsed = JSON.parse(raw);
      return parsed && typeof parsed === 'object' ? parsed : null;
    } catch {
      return null;
    }
  }

  let aniSkipSyncTimer = null;

  function syncAniSkipLiveUI() {
    state.autoSkip = Boolean(state.aniskip && state.aniskip.autoSkip);
    const btn = document.getElementById('w-autoskip');
    const split = document.getElementById('w-autoskip-split');
    if (btn) btn.setAttribute('aria-pressed', String(state.autoSkip));
    if (split) split.classList.toggle('is-active', state.autoSkip);
    if (state.activePlayer && typeof state.activePlayer.setAniSkipSettings === 'function') {
      state.activePlayer.setAniSkipSettings(state.aniskip);
    }
    if (typeof state.onAniSkipUpdated === 'function') {
      try { state.onAniSkipUpdated(); } catch { /* ignore */ }
    }
  }

  function persistAniSkipSettings({ syncStatsOnly = false } = {}) {
    const client = typeof window !== 'undefined' ? window.AniSkipClient : null;
    if (client) {
      state.aniskip = client.saveSettings(state.aniskip);
    }
    syncAniSkipLiveUI();
    if (!state.authenticated || !client) return;
    clearTimeout(aniSkipSyncTimer);
    const send = () => {
      saveSyncedPlaybackPrefs({ aniskip: client.toSyncPayload(state.aniskip) });
    };
    if (syncStatsOnly) {
      aniSkipSyncTimer = setTimeout(send, 2500);
    } else {
      send();
    }
  }

  function applySyncedPlaybackPrefs(prefs, { forceRemote = false } = {}) {
    const info = { localIsNewer: false, localStatsHigher: false, hadRemoteAniSkip: false, hadRemoteId: false };
    if (!prefs || typeof prefs !== 'object') return info;
    const remoteTs = Number(prefs.updated_at || 0);
    const localTs = Number(localStorage.getItem(PREFS_UPDATED_KEY) || '0');
    const localIsNewer = !forceRemote && localTs > 0 && (remoteTs <= 0 || localTs > remoteTs);
    info.localIsNewer = localIsNewer;
    try {
      if (!localIsNewer) {
        if (prefs.subtitle_pref && typeof prefs.subtitle_pref === 'object') {
          localStorage.setItem(SUB_PREF_KEY, JSON.stringify(prefs.subtitle_pref));
        }
        if (typeof prefs.subtitle_off === 'boolean') {
          localStorage.setItem('ani_web_sub_off', prefs.subtitle_off ? '1' : '0');
        }
        if (prefs.preferred_server) {
          localStorage.setItem(SERVER_PREF_KEY, JSON.stringify({
            server: prefs.preferred_server,
            provider: prefs.preferred_provider || '',
          }));
        }
        if (remoteTs > 0) {
          localStorage.setItem(PREFS_UPDATED_KEY, String(remoteTs));
        }
      }
      if (prefs.aniskip && typeof prefs.aniskip === 'object') {
        info.hadRemoteAniSkip = true;
        state.remoteHasAniSkip = true;
        const client = typeof window !== 'undefined' ? window.AniSkipClient : null;
        if (client && typeof client.isValidUUID === 'function') {
          const remoteUuid = client.isValidUUID(prefs.aniskip.submitter_id)
            ? String(prefs.aniskip.submitter_id).trim().toLowerCase()
            : (client.isValidUUID(prefs.aniskip.submitterId) ? String(prefs.aniskip.submitterId).trim().toLowerCase() : '');
          if (remoteUuid) {
            info.hadRemoteId = true;
            state.remoteHasAniSkipId = true;
          }
        }
        const localStats = (state.aniskip && state.aniskip.stats) || {};
        const rStats = (prefs.aniskip && prefs.aniskip.stats) || {};
        info.localStatsHigher = ['skipped', 'time_saved_sec', 'submitted', 'upvoted', 'downvoted']
          .some((k) => Number(localStats[k] || 0) > Number(rStats[k] || 0));
        if (client && typeof client.mergeRemoteSettings === 'function') {
          state.aniskip = client.mergeRemoteSettings(state.aniskip, prefs.aniskip, {
            applyRemoteSettings: !localIsNewer,
          });
          state.aniskip = client.saveSettings(state.aniskip);
          syncAniSkipLiveUI();
        }
      }
    } catch {
      // ignore storage errors
    }
    return info;
  }

  function saveSyncedPlaybackPrefs(patch) {
    if (!patch || typeof patch !== 'object') return;
    const nowSec = Math.floor(Date.now() / 1000);
    try {
      localStorage.setItem(PREFS_UPDATED_KEY, String(nowSec));
    } catch {
      // ignore
    }
    if (!state.authenticated) return;
    const body = Object.assign({ updated_at: nowSec }, patch);
    apiFetch('/api/sync/prefs', { method: 'POST', body })
      .then((res) => {
        const remoteAni = res && res.prefs && res.prefs.aniskip;
        const client = typeof window !== 'undefined' ? window.AniSkipClient : null;
        if (!remoteAni || !client || typeof client.mergeRemoteSettings !== 'function') return;
        const serverUuid = client.isValidUUID(remoteAni.submitter_id)
          ? String(remoteAni.submitter_id).trim().toLowerCase()
          : (client.isValidUUID(remoteAni.submitterId) ? String(remoteAni.submitterId).trim().toLowerCase() : '');
        if (serverUuid) {
          state.remoteHasAniSkip = true;
          state.remoteHasAniSkipId = true;
        }
        const prev = state.aniskip || {};
        const merged = client.mergeRemoteSettings(prev, remoteAni, { applyRemoteSettings: false });
        const prevStats = prev.stats || {};
        const nextStats = merged.stats || {};
        const statsChanged = ['skipped', 'time_saved_sec', 'submitted', 'upvoted', 'downvoted']
          .some((k) => Number(prevStats[k] || 0) !== Number(nextStats[k] || 0));
        if (merged.submitterId !== prev.submitterId || statsChanged) {
          state.aniskip = client.saveSettings(merged);
          syncAniSkipLiveUI();
        }
      })
      .catch(() => {});
  }

  let syncPullInFlight = null;

  async function pullServerProgressDetailed(force = false, { applyPrefs = true } = {}) {
    if (!state.authenticated) {
      return { ok: false, entries: [], deleted: null, prefs: null };
    }
    if (!force && Date.now() - state.lastSyncPullAt < 4000) {
      return { ok: true, entries: localStore.getHistory(), deleted: null, prefs: null };
    }
    if (syncPullInFlight) return syncPullInFlight;
    syncPullInFlight = apiFetch('/api/sync/progress', { timeoutMs: 4000 })
      .then((res) => {
        state.lastSyncPullAt = Date.now();
        const prefs = (res && res.prefs && typeof res.prefs === 'object') ? res.prefs : null;
        if (applyPrefs && prefs) {
          applySyncedPlaybackPrefs(prefs);
        }
        const entries = (res && Array.isArray(res.entries)) ? res.entries : [];
        const deleted = (res && res.deleted) ? res.deleted : null;
        if (applyPrefs && (entries.length || (deleted && Object.keys(deleted).length))) {
          const changed = localStore.mergeRemoteEntries(entries, deleted);
          if (changed) clearViewCache();
        }
        return { ok: true, entries, deleted, prefs };
      })
      .catch(() => ({ ok: false, entries: [], deleted: null, prefs: null }))
      .finally(() => {
        syncPullInFlight = null;
      });
    return syncPullInFlight;
  }

  async function pullServerProgress(force = false) {
    const res = await pullServerProgressDetailed(force, { applyPrefs: true });
    return res.entries;
  }

  async function pushServerProgress(entryOrList, { keepalive = false, force = false } = {}) {
    if (!state.authenticated || !entryOrList) return null;
    const isBatch = Array.isArray(entryOrList);
    if (isBatch && !entryOrList.length) return null;

    if (!isBatch && !force) {
      const k = String(entryOrList.anilist_id || entryOrList.miruro_id || '');
      const last = state.lastSyncPushByKey.get(k) || 0;
      if (Date.now() - last < 11000) return null;
      state.lastSyncPushByKey.set(k, Date.now());
    } else if (!isBatch) {
      const k = String(entryOrList.anilist_id || entryOrList.miruro_id || '');
      state.lastSyncPushByKey.set(k, Date.now());
    }

    const body = isBatch ? { entries: entryOrList } : entryOrList;
    if (keepalive) {
      try {
        fetch('/api/sync/progress', {
          method: 'POST',
          credentials: 'same-origin',
          keepalive: true,
          headers: authHeaders({ 'Content-Type': 'application/json' }, 'POST'),
          body: JSON.stringify(body),
        })
          .then((res) => {
            if (res && res.status === 401 && state.authenticated) {
              demoteToLocalSession().catch(() => {});
            }
          })
          .catch(() => {});
      } catch {
        // ignore keepalive failure
      }
      return null;
    }

    try {
      const res = await apiFetch('/api/sync/progress', { method: 'POST', body });
      if (res) {
        const entries = Array.isArray(res.entries) ? res.entries : [];
        const deleted = res.deleted || null;
        if (entries.length || (deleted && Object.keys(deleted).length)) {
          localStore.mergeRemoteEntries(entries, deleted);
        }
      }
      return res;
    } catch {
      return null;
    }
  }

  async function deleteServerProgress(id) {
    if (!state.authenticated || !id) return;
    await apiFetch(`/api/sync/progress/${encodeURIComponent(String(id))}`, { method: 'DELETE' }).catch(() => {});
  }

  let syncRefreshInFlight = null;

  const directAL = (typeof window !== 'undefined' && window.AniListClient) ? window.AniListClient : null;

  function notifyServerSync(type) {
    if (!state.authenticated) return;
    apiFetch('/api/sync/notify', {
      method: 'POST',
      body: { type },
      _skipAuthDemote: true,
    }).catch(() => {});
  }

  async function callAniListWithFallback(directFn, fallbackFn) {
    if (directAL && directAL.isDirectAvailable()) {
      try {
        return await directFn(directAL);
      } catch (err) {
        if (err && err.name === 'AbortError') throw err;
        if (err && err.status === 401) {
          await demoteToLocalSession();
          throw err;
        }
      }
    }
    return fallbackFn();
  }

  async function refreshAccountSync({ progress = true, list = false, favorite = false, prefs = false, activity = false } = {}) {
    if (!state.authenticated) return;
    if (syncRefreshInFlight) return syncRefreshInFlight;
    syncRefreshInFlight = (async () => {
      const tasks = [];
      if (progress) tasks.push(pullServerProgress(true));
      if (prefs) {
        tasks.push(
          apiFetch('/api/sync/prefs')
            .then((res) => {
              if (res && res.prefs) applySyncedPlaybackPrefs(res.prefs);
            })
            .catch(() => {}),
        );
      }
      if (list) {
        tasks.push(
          callAniListWithFallback(
            (al) => al.fetchWatchlist({ userId: (state.profile && state.profile.id) || 0 }),
            () => apiFetch('/api/watchlist'),
          )
            .then((wl) => {
              state.lastListPullAt = Date.now();
              hydrateAniListLists(wl);
            })
            .catch(() => {}),
        );
      }
      if (favorite) {
        tasks.push(
          callAniListWithFallback(
            (al) => al.fetchProfile(),
            () => apiFetch('/api/profile'),
          )
            .then((p) => {
              if (p) {
                state.profile = p;
                state.anilistFavorites = new Set((p.favourites || []).map((m) => m.id));
              }
            })
            .catch(() => {}),
        );
      }
      await Promise.all(tasks);
      localStore.reconcileWithAniList(state.anilistEntries);
      clearViewCache();
      if (typeof state.onSyncRefreshed === 'function') {
        state.onSyncRefreshed(activity ? 'activity' : progress ? 'progress' : list ? 'list' : favorite ? 'favorite' : 'prefs');
      }
    })().finally(() => {
      syncRefreshInFlight = null;
    });
    return syncRefreshInFlight;
  }

  function disconnectSyncStream() {
    clearTimeout(state.syncRefreshTimer);
    clearTimeout(state.syncReconnectTimer);
    state.syncRefreshTimer = null;
    state.syncReconnectTimer = null;
    if (state.syncEventSource) {
      try { state.syncEventSource.close(); } catch { /* ignore */ }
      state.syncEventSource = null;
    }
  }

  function connectSyncStream() {
    if (!state.authenticated || typeof EventSource === 'undefined') return;
    if (state.syncEventSource && state.syncEventSource.readyState !== EventSource.CLOSED) return;
    disconnectSyncStream();

    const es = new EventSource('/api/sync/events', { withCredentials: true });
    state.syncEventSource = es;
    let esErrors = 0;

    es.addEventListener('ready', () => {
      esErrors = 0;
      state.syncBackoffMs = 3000;
    });

    const pendingFlags = { progress: false, list: false, favorite: false, prefs: false, activity: false };
    es.addEventListener('sync', (ev) => {
      esErrors = 0;
      state.syncBackoffMs = 3000;
      let data = null;
      try { data = JSON.parse(ev.data || '{}'); } catch { return; }
      if (!data || data.origin_client === CLIENT_ID) return;
      if (data.type === 'progress') pendingFlags.progress = true;
      else if (data.type === 'list') pendingFlags.list = true;
      else if (data.type === 'favorite') pendingFlags.favorite = true;
      else if (data.type === 'prefs') pendingFlags.prefs = true;
      else if (data.type === 'activity') pendingFlags.activity = true;

      clearTimeout(state.syncRefreshTimer);
      state.syncRefreshTimer = setTimeout(() => {
        const opts = Object.assign({}, pendingFlags);
        pendingFlags.progress = false;
        pendingFlags.list = false;
        pendingFlags.favorite = false;
        pendingFlags.prefs = false;
        pendingFlags.activity = false;
        refreshAccountSync(opts).catch(() => {});
      }, 250);
    });

    es.onerror = () => {
      if (!state.authenticated) {
        disconnectSyncStream();
        return;
      }
      esErrors += 1;
      if (es.readyState !== EventSource.CLOSED && esErrors < 2) {
        return;
      }
      disconnectSyncStream();
      apiFetch('/api/auth/status', { timeoutMs: 3000, _skipAuthDemote: true })
        .then((st) => {
          if (st && !st.authenticated) {
            return demoteToLocalSession();
          }
          if (!state.authenticated) return;
          const wait = Math.min(30000, Math.max(3000, state.syncBackoffMs || 3000));
          state.syncBackoffMs = Math.min(30000, wait * 2);
          state.syncReconnectTimer = setTimeout(() => {
            if (state.authenticated) connectSyncStream();
          }, wait);
        })
        .catch(() => {
          if (!state.authenticated) return;
          const wait = Math.min(30000, Math.max(3000, state.syncBackoffMs || 3000));
          state.syncBackoffMs = Math.min(30000, wait * 2);
          state.syncReconnectTimer = setTimeout(() => {
            if (state.authenticated) connectSyncStream();
          }, wait);
        });
    };
  }

  function clearMemoryAccountState() {
    if (directAL) directAL.clearSession();
    state.profile = null;
    state.anilistLists = null;
    state.anilistCustomLists = [];
    state.anilistEntries.clear();
    state.anilistFavorites.clear();
    state.localSyncDone = false;
    state.accountHydrationNeeded = false;
    state.lastSyncPullAt = 0;
    state.lastListPullAt = 0;
    state.lastSyncPushByKey.clear();
  }

  async function hydrateAccountSession() {
    if (!state.authenticated) return;
    if (state.accountHydrationInFlight) return state.accountHydrationInFlight;

    state.accountHydrationInFlight = (async () => {
      state.accountHydrationNeeded = false;
      connectSyncStream();

      const progressPromise = pullServerProgressDetailed(true, { applyPrefs: false });
      const profilePromise = callAniListWithFallback(
        (al) => al.fetchProfile(),
        () => apiFetch('/api/profile', { timeoutMs: 12000 }),
      );
      const watchlistPromise = callAniListWithFallback(
        (al) => al.fetchWatchlist({ userId: (state.profile && state.profile.id) || 0 }),
        () => apiFetch('/api/watchlist', { timeoutMs: 12000 }),
      );

      const [progRes, profRes, wlRes] = await Promise.allSettled([
        progressPromise,
        profilePromise,
        watchlistPromise,
      ]);

      if (!state.authenticated) return;

      let loadedProfile = null;
      let loadedWl = null;
      let needsRetry = false;
      let accountSwitched = false;

      if (profRes.status === 'fulfilled' && profRes.value) {
        loadedProfile = profRes.value;
        state.profile = loadedProfile;
        state.anilistFavorites = new Set((loadedProfile.favourites || []).map((m) => m.id));
        const nextUid = String(loadedProfile.id || '');
        const prevUid = safeStorageGet(typeof localStorage !== 'undefined' ? localStorage : null, ACCOUNT_UID_KEY) || '';
        accountSwitched = Boolean(nextUid && prevUid && prevUid !== nextUid);
        if (accountSwitched) {
          localStore.clearHistory();
          localStore.clearWatchlist();
          clearViewCache();
          navState.clearSnapshots();
          safeStorageRemove(typeof localStorage !== 'undefined' ? localStorage : null, PREFS_UPDATED_KEY);
          state.remoteHasAniSkip = false;
          state.remoteHasAniSkipId = false;
          if (window.AniSkipClient) {
            state.aniskip = window.AniSkipClient.saveSettings(window.AniSkipClient.defaultSettings(null));
            syncAniSkipLiveUI();
          }
        }
        if (nextUid) {
          safeStorageSet(typeof localStorage !== 'undefined' ? localStorage : null, ACCOUNT_UID_KEY, nextUid);
        }
      } else if (profRes.status === 'rejected') {
        if (profRes.reason && profRes.reason.status === 401) {
          await demoteToLocalSession();
          return;
        }
        needsRetry = true;
      }

      if (wlRes.status === 'fulfilled' && wlRes.value) {
        loadedWl = wlRes.value;
        state.lastListPullAt = Date.now();
        hydrateAniListLists(loadedWl);
      } else if (wlRes.status === 'rejected') {
        if (wlRes.reason && wlRes.reason.status === 401) {
          await demoteToLocalSession();
          return;
        }
        needsRetry = true;
      }

      let mergeInfo = null;
      const pullVal = (progRes.status === 'fulfilled' && progRes.value) ? progRes.value : null;
      if (pullVal && pullVal.ok) {
        if (pullVal.entries.length || (pullVal.deleted && Object.keys(pullVal.deleted).length)) {
          const changed = localStore.mergeRemoteEntries(pullVal.entries, pullVal.deleted);
          if (changed) clearViewCache();
        }
        if (pullVal.prefs) {
          mergeInfo = applySyncedPlaybackPrefs(pullVal.prefs, { forceRemote: accountSwitched });
        }
      } else {
        needsRetry = true;
      }

      if (loadedProfile && loadedWl) {
        setCachedView('profile', { profile: loadedProfile, wl: loadedWl });
      }
      state.accountHydrationNeeded = needsRetry;
      updateAuthUI();

      localStore.reconcileWithAniList(state.anilistEntries);
      const localItems = localStore.getHistory();
      if (localItems.length) {
        pushServerProgress(localItems.slice(0, 100), { force: true }).catch(() => {});
      }
      if (pullVal && pullVal.ok && window.AniSkipClient) {
        if (!state.remoteHasAniSkip || !state.remoteHasAniSkipId) {
          persistAniSkipSettings();
        } else if (!accountSwitched && mergeInfo && (mergeInfo.localIsNewer || mergeInfo.localStatsHigher)) {
          persistAniSkipSettings();
        }
      }

      if (typeof state.onSyncRefreshed === 'function') {
        state.onSyncRefreshed(loadedWl ? 'list' : 'progress');
      }
      if (loadedWl && typeof state.onListsChanged === 'function') {
        state.onListsChanged();
      }
      if (loadedWl) {
        syncLocalHistoryToAniList().catch(() => {});
      }
    })().finally(() => {
      state.accountHydrationInFlight = null;
    });

    return state.accountHydrationInFlight;
  }

  async function loadAuthSession({ hydrate = true } = {}) {
    try {
      const st = await apiFetch('/api/auth/status', { timeoutMs: 2500 });
      state.authConfigured = Boolean(st.configured);
      state.loginUrl = st.login_url || '/api/auth/login';
      state.authenticated = Boolean(st.authenticated);
      state.csrfToken = st.csrf_token || '';
      state.anilistDirect = Boolean(st.anilist_direct);
      if (directAL) {
        if (state.authenticated && st.anilist_token) {
          directAL.setSession({
            token: st.anilist_token,
            userId: st.user_id || 0,
            directEnabled: state.anilistDirect,
          });
        } else {
          directAL.clearSession();
          directAL.setDirectEnabled(state.anilistDirect);
        }
      }
    } catch {
      state.authenticated = false;
      state.csrfToken = '';
      if (directAL) directAL.clearSession();
    }

    if (!state.authenticated) {
      disconnectSyncStream();
      clearMemoryAccountState();
      updateAuthUI();
      return false;
    }

    localStorage.removeItem(DEMOTED_KEY);
    updateAuthUI();
    if (hydrate) {
      hydrateAccountSession().catch(() => {});
    }
    return true;
  }

  let demoteInFlight = false;

  async function demoteToLocalSession() {
    if (!state.authenticated || demoteInFlight) return;
    demoteInFlight = true;
    try {
      localStore.snapshotAccountState(state.anilistEntries, state.anilistLists);
      disconnectSyncStream();

      const savedCsrf = state.csrfToken;
      state.authenticated = false;
      state.csrfToken = '';
      clearMemoryAccountState();

      if (savedCsrf) {
        fetch('/api/auth/logout', {
          method: 'POST',
          credentials: 'same-origin',
          headers: { 'X-Client-ID': CLIENT_ID, 'X-CSRF-Token': savedCsrf },
        }).catch(() => {});
      }

      localStorage.setItem(DEMOTED_KEY, '1');
      clearViewCache();
      updateAuthUI();

      const { path } = parseRoute();
      if (path === '/profile' || path === '/favorites') {
        cleanupView();
        await renderLocalList();
      } else {
        if (typeof state.onSyncRefreshed === 'function') {
          state.onSyncRefreshed('auth');
        }
        if (typeof state.onListsChanged === 'function') {
          state.onListsChanged();
        }
      }
      showToast('Session expired. Continuing locally with your progress saved; sign in to resume sync.');
    } finally {
      demoteInFlight = false;
    }
  }

  async function syncLocalHistoryToAniList() {
    if (!state.authenticated || state.localSyncDone) return;
    state.localSyncDone = true;
    let promotedCount = 0;
    let hadFailure = false;

    // Promote guest watchlist entries immediately into the AniList account.
    const guestWatchlist = localStore.getWatchlist();
    for (const w of guestWatchlist.slice(0, 50)) {
      if (!state.authenticated) break;
      const alId = Number(w.anilist_id);
      if (!Number.isFinite(alId) || alId <= 0) continue;
      if (state.anilistEntries.has(alId)) {
        localStore.removeWatchlist(alId);
        continue;
      }
      try {
        await saveAniListEntry(
          { media_id: alId, status: 'PLANNING' },
          { id: alId, title: w.title || `Anime #${alId}`, poster_url: w.poster_url || '' },
          { skipRefresh: true },
        );
        localStore.removeWatchlist(alId);
        promotedCount += 1;
      } catch (err) {
        if (err && err.status === 401) break;
        hadFailure = true;
      }
      await new Promise((r) => setTimeout(r, 200));
    }

    const items = localStore.getHistory();
    const candidates = items.filter((h) => {
      const alId = Number(h.anilist_id);
      if (!Number.isFinite(alId) || alId <= 0) return false;
      const maxEp = Number(h.max_completed_ep || 0);
      if (maxEp > Number(h.synced_anilist_ep || 0)) return true;
      return !state.anilistEntries.has(alId) && Number(h.position_sec || 0) >= 120;
    }).slice(0, 50);

    for (const h of candidates) {
      if (!state.authenticated) break;
      const alId = Number(h.anilist_id);
      const localMaxEp = Math.floor(Number(h.max_completed_ep || 0));

      const existing = state.anilistEntries.get(alId);
      if (existing) {
        if (localMaxEp <= 0) continue;
        const protectedStatuses = new Set(['COMPLETED', 'DROPPED', 'PAUSED']);
        if (protectedStatuses.has(existing.status) || Number(existing.progress || 0) >= localMaxEp) {
          localStore.markSyncedToAniList(alId, localMaxEp);
          continue;
        }
        const totalEps = Number((existing.media && existing.media.episodes) || 0);
        let nextStatus = existing.status === 'PLANNING' ? 'CURRENT' : existing.status;
        if (totalEps > 0 && localMaxEp >= totalEps && nextStatus === 'CURRENT') {
          nextStatus = 'COMPLETED';
        }
        try {
          await saveAniListEntry({
            media_id: alId,
            progress: localMaxEp,
            status: nextStatus || 'CURRENT',
          }, null, { skipRefresh: true });
          localStore.markSyncedToAniList(alId, localMaxEp);
          promotedCount += 1;
        } catch (err) {
          if (err && err.status === 401) break;
          hadFailure = true;
        }
      } else {
        try {
          await saveAniListEntry(
            { media_id: alId, progress: Math.max(0, localMaxEp), status: 'CURRENT' },
            { id: alId, title: h.title || `Anime #${alId}`, poster_url: h.poster_url || '' },
            { skipRefresh: true },
          );
          if (localMaxEp > 0) localStore.markSyncedToAniList(alId, localMaxEp);
          promotedCount += 1;
        } catch (err) {
          if (err && err.status === 401) break;
          hadFailure = true;
        }
      }
      await new Promise((r) => setTimeout(r, 200));
    }

    if (hadFailure && state.authenticated) {
      state.localSyncDone = false;
    }

    if (promotedCount > 0) {
      const seq = ++watchlistRefreshSeq;
      callAniListWithFallback(
        (al) => al.fetchWatchlist({ userId: (state.profile && state.profile.id) || 0 }),
        () => apiFetch('/api/watchlist'),
      )
        .then((wl) => {
          if (!state.authenticated || seq !== watchlistRefreshSeq) return;
          hydrateAniListLists(wl);
          if (typeof state.onListsChanged === 'function') state.onListsChanged();
        })
        .catch(() => {});
      clearViewCache();
      showToast(`Synced ${promotedCount} ${promotedCount === 1 ? 'title' : 'titles'} to your account`);
      if (typeof state.onSyncRefreshed === 'function') {
        state.onSyncRefreshed('list');
      }
    }
  }

  async function signOut(notify = true) {
    disconnectSyncStream();
    if (state.authenticated || state.csrfToken) {
      await apiFetch('/api/auth/logout', { method: 'POST', _skipAuthDemote: true }).catch(() => {});
    }
    state.authenticated = false;
    state.csrfToken = '';
    clearMemoryAccountState();
    localStore.clearHistory();
    localStore.clearWatchlist();
    clearViewCache();
    navState.clearSnapshots();
    clearTimeout(aniSkipSyncTimer);
    state.remoteHasAniSkip = false;
    state.remoteHasAniSkipId = false;
    safeStorageRemove(typeof localStorage !== 'undefined' ? localStorage : null, DEMOTED_KEY);
    safeStorageRemove(typeof localStorage !== 'undefined' ? localStorage : null, ACCOUNT_UID_KEY);
    safeStorageRemove(typeof localStorage !== 'undefined' ? localStorage : null, PREFS_UPDATED_KEY);
    safeStorageRemove(typeof localStorage !== 'undefined' ? localStorage : null, 'ani_web_anilist_token');
    if (window.AniSkipClient) {
      const prev = state.aniskip || {};
      state.aniskip = window.AniSkipClient.saveSettings({
        autoSkip: Boolean(prev.autoSkip),
        categories: Object.assign({}, prev.categories),
        showMarkers: prev.showMarkers,
        showVoteOnOverlay: prev.showVoteOnOverlay,
        showUndoToast: prev.showUndoToast,
        showSubmitButton: prev.showSubmitButton,
        submitterId: window.AniSkipClient.generateUUID(),
        stats: {},
        votes: {},
        updatedAt: 0,
      });
      syncAniSkipLiveUI();
    }
    updateAuthUI();
    if (notify) showToast('Signed out of AniList');
  }

  async function handleOAuthCallbackIfPresent() {
    const qs = new URLSearchParams(window.location.search);
    const errParam = qs.get('error');
    if (errParam) {
      showToast('AniList sign-in cancelled.', true);
      window.history.replaceState(makeHistoryState('/', { idx: 0 }), document.title, '/');
      return false;
    }
    const code = qs.get('code');
    if (!code) return false;
    const stateParam = qs.get('state') || '';
    try {
      const data = await apiFetch('/api/exchange-token', {
        method: 'POST',
        timeoutMs: 12000,
        body: { code, state: stateParam },
      });
      if (data && data.authenticated) {
        state.authenticated = true;
        state.csrfToken = data.csrf_token || '';
        state.anilistDirect = Boolean(data.anilist_direct);
        if (directAL) {
          directAL.setSession({
            token: data.anilist_token || '',
            userId: data.user_id || 0,
            directEnabled: state.anilistDirect,
          });
        }
        localStorage.removeItem(DEMOTED_KEY);
        clearViewCache();
        let savedPost = '';
        try {
          savedPost = sessionStorage.getItem(POST_LOGIN_HASH_KEY) || '';
          sessionStorage.removeItem(POST_LOGIN_HASH_KEY);
        } catch {
          // ignore
        }
        const normSaved = savedPost ? normalizeRoute(savedPost) : '';
        const targetRoute = (!normSaved || normSaved === '/list' || normSaved === '/callback') ? '/profile' : normSaved;
        const nextSt = makeHistoryState(targetRoute, { idx: 0 });
        navState.currentKey = nextSt.key;
        navState.currentIdx = 0;
        window.history.replaceState(nextSt, document.title, targetRoute);
        updateAuthUI();
        hydrateAccountSession().catch(() => {});
        await Promise.race([
          pullServerProgress(true),
          new Promise((r) => setTimeout(r, 800)),
        ]);
        showToast(state.profile ? `Signed in as ${state.profile.name}` : 'Signed in to AniList');
        return true;
      }
    } catch (err) {
      showToast(`AniList sign-in failed: ${err.message}`, true);
      window.history.replaceState(makeHistoryState('/', { idx: 0 }), document.title, '/');
    }
    return false;
  }

  function syncEntryIntoLocalLists(merged, mediaHint = null) {
    if (!merged || !merged.media_id) return;
    const existing = state.anilistEntries.get(merged.media_id);
    if (!merged.media) {
      merged.media = mediaHint || (existing && existing.media) || null;
    }
    state.anilistEntries.set(merged.media_id, merged);
    if (state.anilistLists) {
      Object.keys(state.anilistLists).forEach((stKey) => {
        state.anilistLists[stKey] = (state.anilistLists[stKey] || []).filter((x) => x.media_id !== merged.media_id);
      });
      if (merged.status && state.anilistLists[merged.status]) {
        state.anilistLists[merged.status] = [merged, ...state.anilistLists[merged.status]];
      }
    }
    if (Array.isArray(state.anilistCustomLists)) {
      state.anilistCustomLists.forEach((grp) => {
        if (!grp || !Array.isArray(grp.entries)) return;
        grp.entries = grp.entries.map((x) => (x.media_id === merged.media_id ? Object.assign({}, x, merged) : x));
      });
    }
    clearViewCache();
  }

  let watchlistRefreshSeq = 0;

  async function saveAniListEntry(payload, mediaHint = null, opts = {}) {
    if (!state.authenticated) {
      showToast('Sign in with AniList first', true);
      return null;
    }
    const res = await callAniListWithFallback(
      async (al) => {
        const out = await al.saveMediaListEntry(payload);
        notifyServerSync('list');
        return out;
      },
      () => apiFetch('/api/watchlist', { method: 'POST', body: payload }),
    );
    if (res && res.entry) {
      const prev = state.anilistEntries.get(res.entry.media_id);
      const merged = Object.assign({}, prev || {}, res.entry);
      syncEntryIntoLocalLists(merged, mediaHint || (prev && prev.media) || null);
      if (typeof state.onListsChanged === 'function') state.onListsChanged();
      if (!opts.skipRefresh) {
        const seq = ++watchlistRefreshSeq;
        callAniListWithFallback(
          (al) => al.fetchWatchlist({ userId: (state.profile && state.profile.id) || 0 }),
          () => apiFetch('/api/watchlist'),
        )
          .then((wl) => {
            if (!state.authenticated || seq !== watchlistRefreshSeq) return;
            hydrateAniListLists(wl);
            if (typeof state.onListsChanged === 'function') state.onListsChanged();
          })
          .catch(() => {});
      }
      return merged;
    }
    return null;
  }

  async function deleteAniListEntry(entryId, mediaId) {
    if (!state.authenticated || !entryId) return { deleted: false, activities_deleted: 0 };
    const qp = mediaId ? `?media_id=${encodeURIComponent(String(mediaId))}` : '';
    const res = await callAniListWithFallback(
      async (al) => {
        const out = await al.deleteMediaListEntry(entryId, mediaId);
        const delMediaId = Number(mediaId || (out && out.media_id) || 0);
        if (delMediaId > 0) deleteServerProgress(delMediaId);
        notifyServerSync('list');
        return out;
      },
      () => apiFetch(`/api/watchlist/${entryId}${qp}`, { method: 'DELETE' }),
    );
    state.anilistEntries.delete(mediaId);
    if (state.anilistLists) {
      Object.keys(state.anilistLists).forEach((k) => {
        state.anilistLists[k] = (state.anilistLists[k] || []).filter((x) => x.media_id !== mediaId && x.id !== entryId);
      });
    }
    if (Array.isArray(state.anilistCustomLists)) {
      state.anilistCustomLists.forEach((grp) => {
        if (!grp || !Array.isArray(grp.entries)) return;
        grp.entries = grp.entries.filter((x) => x.media_id !== mediaId && x.id !== entryId);
      });
    }
    if (mediaId) {
      localStore.removeHistory(String(mediaId));
      localStore.removeWatchlist(String(mediaId));
    }
    clearViewCache();
    if (typeof state.onListsChanged === 'function') state.onListsChanged();
    return res || { deleted: true, activities_deleted: 0 };
  }

  async function toggleFavorite(animeId) {
    if (!state.authenticated) {
      showToast('Sign in with AniList to favorite anime', true);
      return null;
    }
    const res = await callAniListWithFallback(
      async (al) => {
        const out = await al.toggleFavorite(animeId);
        notifyServerSync('favorite');
        return out;
      },
      () => apiFetch('/api/favorite', { method: 'POST', body: { anime_id: Number(animeId) } }),
    );
    if (res.is_favourite) state.anilistFavorites.add(Number(animeId));
    else state.anilistFavorites.delete(Number(animeId));
    return res.is_favourite;
  }

  async function resolveAndNavigate(anilistId, title, ep = '', isAdult = false, triggerEl = null) {
    if (triggerEl && triggerEl.classList.contains('is-resolving')) return;
    if (isAdult) {
      if (state.ageSignal === 'minor') {
        showToast('18+ content is restricted on this device.', true);
        return;
      }
      if (!state.nsfw) {
        openAgeGateModal(() => {
          if (enableNsfwAndConfirm(true)) {
            showToast('18+ content enabled');
            resolveAndNavigate(anilistId, title, ep, isAdult, triggerEl);
          }
        });
        return;
      }
    }
    const startNavSeq = state.navigationSeq;
    setRouteProgress(true);
    let spinner = null;
    if (triggerEl) {
      triggerEl.classList.add('is-resolving');
      const host = triggerEl.querySelector('.poster-frame, .continue-thumb');
      if (host) {
        spinner = document.createElement('div');
        spinner.className = 'resolve-spinner';
        host.appendChild(spinner);
      }
    }
    try {
      const q = new URLSearchParams({ title: title || '' });
      if (anilistId) q.set('anilist_id', String(anilistId));
      if (isAdult) q.set('is_adult', '1');
      const resolveKey = `resolve:${q.toString()}`;
      let res = getCachedView(resolveKey);
      if (!res) {
        res = await apiFetch(`/api/resolve?${q.toString()}`);
        if (res && (res.show_id || res.miruro_id || res.id)) {
          setCachedView(resolveKey, res, 600000);
        }
      }
      if (state.navigationSeq !== startNavSeq) return;
      const showId = res && (res.show_id || res.miruro_id || res.id);
      if (!showId) {
        throw new Error('missing show id');
      }
      const al = res.anilist_id || anilistId || '';
      const t = title || res.title || '';
      const qp = new URLSearchParams();
      if (al) qp.set('al', String(al));
      if (t) qp.set('title', t);
      if (ep) {
        navigate(`/watch/${encodeURIComponent(showId)}/${encodeURIComponent(ep)}?${qp.toString()}`);
      } else {
        navigate(`/anime/${encodeURIComponent(showId)}?${qp.toString()}`);
      }
    } catch {
      if (state.navigationSeq !== startNavSeq) return;
      showToast('No playable streams found for this title yet.', true);
      if (anilistId) {
        navigate(`/anilist/${encodeURIComponent(anilistId)}`);
      }
    } finally {
      setRouteProgress(false);
      if (triggerEl) triggerEl.classList.remove('is-resolving');
      if (spinner) spinner.remove();
    }
  }

  function fuzzyDateToInput(fd) {
    if (!fd || !fd.year) return '';
    const y = String(fd.year).padStart(4, '0');
    const m = String(fd.month || 1).padStart(2, '0');
    const d = String(fd.day || 1).padStart(2, '0');
    return `${y}-${m}-${d}`;
  }

  function inputToFuzzyDate(val) {
    const s = String(val || '').trim();
    if (!s) return { year: 0, month: 0, day: 0 };
    const m = s.match(/^(\d{4})-(\d{2})-(\d{2})$/);
    if (!m) return null;
    return { year: Number(m[1]), month: Number(m[2]), day: Number(m[3]) };
  }

  function openAniListModal(media, onUpdated = null) {
    if (!state.authenticated) {
      showToast('Sign in with AniList to manage your list', true);
      return;
    }
    const mediaId = Number(media.id || media.anilist_id || media.media_id || 0);
    if (!mediaId) return;
    const existing = state.anilistEntries.get(mediaId) || null;
    const totalEps = Number(media.episodes || (existing && existing.media && existing.media.episodes) || 0);
    const title = media.title || media.english_title || media.romaji_title || `Anime #${mediaId}`;
    const poster = safeUrl(media.poster_url || (existing && existing.media && existing.media.poster_url) || '');

    let draftStatus = (existing && existing.status) || 'CURRENT';
    let draftProgress = existing ? Number(existing.progress || 0) : 0;
    let draftScore = existing ? Number(existing.score || 0) : 0;
    let draftRepeat = existing ? Number(existing.repeat || 0) : 0;
    let draftNotes = (existing && existing.notes) || '';
    let draftPrivate = Boolean(existing && existing.private);
    let draftHiddenFromStatus = Boolean(existing && existing.hidden_from_status_lists);
    let draftStarted = fuzzyDateToInput(existing && existing.started_at);
    let draftCompleted = fuzzyDateToInput(existing && existing.completed_at);
    const userCustomNames = (state.profile && state.profile.media_list_options && state.profile.media_list_options.anime_list && state.profile.media_list_options.anime_list.custom_lists) || [];
    const entryCustomMap = (existing && existing.custom_lists) || {};
    const selectedCustom = new Set(Object.keys(entryCustomMap).filter((k) => entryCustomMap[k]));
    let isFav = state.anilistFavorites.has(mediaId);
    let confirmDelete = false;

    const body = `
      <div class="al-modal-head">
        ${poster ? `<img class="al-modal-poster" src="${esc(poster)}" alt="">` : '<div class="al-modal-poster"></div>'}
        <div style="min-width:0;flex:1">
          <div class="al-modal-title">${esc(title)}</div>
          <div class="meta-muted">${totalEps ? `${totalEps} episodes` : 'Ongoing series'} · <a href="https://anilist.co/anime/${mediaId}" target="_blank" rel="noopener" style="color:var(--anilist)">Open on AniList</a></div>
        </div>
        <button type="button" class="btn btn-secondary btn-sm btn-fav ${isFav ? 'is-fav' : ''}" id="alm-fav" title="Toggle Favorite" aria-label="Toggle Favorite">${isFav ? ICONS.heartFill : ICONS.heart}</button>
      </div>

      <div class="al-field">
        <span class="al-field-label">Status</span>
        <div class="al-status-pills" id="alm-statuses">
          ${Object.entries(STATUS_LABELS).map(([k, lbl]) => `
            <button type="button" class="al-status-pill ${k === draftStatus ? 'is-active' : ''}" data-al-status="${k}">${esc(lbl)}</button>
          `).join('')}
        </div>
      </div>

      <div class="al-field-row">
        <div class="al-field">
          <span class="al-field-label">Episode Progress ${totalEps ? `(of ${totalEps})` : ''}</span>
          <div class="filter-row">
            <div class="al-stepper">
              <button type="button" id="alm-prog-dec" aria-label="Decrease episode">-</button>
              <span id="alm-prog-disp">${draftProgress}</span>
              <button type="button" id="alm-prog-inc" aria-label="Increase episode">+</button>
            </div>
            <input type="number" class="al-num-input" id="alm-prog-input" min="0" ${totalEps ? `max="${totalEps}"` : ''} value="${draftProgress}" aria-label="Episode progress">
            ${totalEps ? `<button type="button" class="btn btn-secondary btn-sm" id="alm-prog-max">Max</button>` : ''}
          </div>
        </div>

        <div class="al-field">
          <span class="al-field-label">Score & Rewatches</span>
          <div class="filter-row">
            <select class="filter-select" id="alm-score" aria-label="Score" style="min-width:108px">
              <option value="0">No score</option>
              ${(() => {
                const presets = [10, 9.5, 9, 8.5, 8, 7.5, 7, 6.5, 6, 5.5, 5, 4, 3, 2, 1];
                const hasCustom = draftScore > 0 && !presets.some((sc) => Math.abs(draftScore - sc) < 0.05);
                return (hasCustom ? `<option value="${esc(draftScore)}" selected>${esc(draftScore)}</option>` : '') +
                  presets.map((sc) => `<option value="${sc}" ${Math.abs(draftScore - sc) < 0.05 ? 'selected' : ''}>${sc} / 10</option>`).join('');
              })()}
            </select>
            <div class="al-stepper" title="Rewatch count">
              <button type="button" id="alm-rep-dec" aria-label="Decrease rewatches">-</button>
              <span id="alm-rep-disp">${draftRepeat}x</span>
              <button type="button" id="alm-rep-inc" aria-label="Increase rewatches">+</button>
            </div>
          </div>
        </div>
      </div>

      <div class="al-date-row">
        <div class="al-field">
          <label class="al-field-label" for="alm-start-date">Start Date</label>
          <input type="date" class="al-date-input" id="alm-start-date" value="${esc(draftStarted)}">
        </div>
        <div class="al-field">
          <label class="al-field-label" for="alm-end-date">Completed Date</label>
          <input type="date" class="al-date-input" id="alm-end-date" value="${esc(draftCompleted)}">
        </div>
      </div>

      <div class="al-toggle-row">
        <label class="al-toggle">
          <input type="checkbox" id="alm-private" ${draftPrivate ? 'checked' : ''}>
          <span>Private entry</span>
        </label>
        <label class="al-toggle">
          <input type="checkbox" id="alm-hidden-status" ${draftHiddenFromStatus ? 'checked' : ''}>
          <span>Hide from status lists</span>
        </label>
      </div>

      ${userCustomNames.length ? `
        <div class="al-field">
          <span class="al-field-label">Custom Lists</span>
          <div class="al-custom-lists" id="alm-custom-lists">
            ${userCustomNames.map((cn) => `
              <button type="button" class="al-custom-chip ${selectedCustom.has(cn) ? 'is-active' : ''}" data-custom-list="${esc(cn)}" aria-pressed="${selectedCustom.has(cn)}">${esc(cn)}</button>
            `).join('')}
          </div>
        </div>
      ` : ''}

      <div class="al-field">
        <label class="al-field-label" for="alm-notes">Personal Notes</label>
        <textarea class="al-textarea" id="alm-notes" placeholder="Add episode notes or thoughts synced to AniList...">${esc(draftNotes)}</textarea>
      </div>

      <div class="al-modal-footer">
        <div>
          ${existing && existing.id ? `<button type="button" class="btn btn-ghost btn-sm btn-danger-ghost" id="alm-delete">${ICONS.trash}<span>Remove</span></button>` : ''}
        </div>
        <div class="filter-row">
          <button type="button" class="btn btn-secondary btn-sm" id="alm-cancel">Cancel</button>
          <button type="button" class="btn btn-primary btn-sm" id="alm-save">Save</button>
        </div>
      </div>
    `;

    const modal = openModal('anilist-edit-modal', existing ? 'Edit Entry' : 'Add to List', body);
    const progDisp = modal.querySelector('#alm-prog-disp');
    const progInput = modal.querySelector('#alm-prog-input');
    const repDisp = modal.querySelector('#alm-rep-disp');
    const scoreSel = modal.querySelector('#alm-score');
    const notesEl = modal.querySelector('#alm-notes');
    const startDateEl = modal.querySelector('#alm-start-date');
    const endDateEl = modal.querySelector('#alm-end-date');
    const privateEl = modal.querySelector('#alm-private');
    const hiddenEl = modal.querySelector('#alm-hidden-status');

    const syncProg = (val) => {
      let n = Math.max(0, Math.floor(Number(val) || 0));
      if (totalEps > 0 && n > totalEps) n = totalEps;
      draftProgress = n;
      progDisp.textContent = String(n);
      progInput.value = String(n);
      if (totalEps > 0 && n >= totalEps && (draftStatus === 'CURRENT' || draftStatus === 'REPEATING')) {
        if (draftStatus === 'REPEATING') {
          draftRepeat += 1;
          repDisp.textContent = `${draftRepeat}x`;
        }
        draftStatus = 'COMPLETED';
        modal.querySelectorAll('[data-al-status]').forEach((b) => {
          b.classList.toggle('is-active', b.getAttribute('data-al-status') === draftStatus);
        });
      }
    };

    modal.querySelectorAll('[data-al-status]').forEach((btn) => {
      btn.addEventListener('click', () => {
        const prevStatus = draftStatus;
        draftStatus = btn.getAttribute('data-al-status');
        modal.querySelectorAll('[data-al-status]').forEach((b) => b.classList.toggle('is-active', b === btn));
        if (draftStatus === 'COMPLETED' && prevStatus === 'REPEATING' && totalEps > 0 && draftProgress < totalEps) {
          draftRepeat += 1;
          repDisp.textContent = `${draftRepeat}x`;
        }
        if (draftStatus === 'COMPLETED' && totalEps > 0 && draftProgress < totalEps) {
          syncProg(totalEps);
        }
      });
    });

    modal.querySelectorAll('[data-custom-list]').forEach((btn) => {
      btn.addEventListener('click', () => {
        const name = btn.getAttribute('data-custom-list');
        if (selectedCustom.has(name)) selectedCustom.delete(name);
        else selectedCustom.add(name);
        const active = selectedCustom.has(name);
        btn.classList.toggle('is-active', active);
        btn.setAttribute('aria-pressed', String(active));
      });
    });

    modal.querySelector('#alm-prog-dec').addEventListener('click', () => syncProg(draftProgress - 1));
    modal.querySelector('#alm-prog-inc').addEventListener('click', () => syncProg(draftProgress + 1));
    progInput.addEventListener('input', () => syncProg(progInput.value));
    const maxBtn = modal.querySelector('#alm-prog-max');
    if (maxBtn) maxBtn.addEventListener('click', () => syncProg(totalEps));

    modal.querySelector('#alm-rep-dec').addEventListener('click', () => {
      draftRepeat = Math.max(0, draftRepeat - 1);
      repDisp.textContent = `${draftRepeat}x`;
    });
    modal.querySelector('#alm-rep-inc').addEventListener('click', () => {
      draftRepeat += 1;
      repDisp.textContent = `${draftRepeat}x`;
    });

    const favBtn = modal.querySelector('#alm-fav');
    favBtn.addEventListener('click', async () => {
      try {
        isFav = await toggleFavorite(mediaId);
        favBtn.classList.toggle('is-fav', isFav);
        favBtn.innerHTML = isFav ? ICONS.heartFill : ICONS.heart;
        showToast(isFav ? 'Added to favorites' : 'Removed from favorites');
        if (onUpdated) onUpdated(state.anilistEntries.get(mediaId) || null, isFav);
      } catch (err) {
        showToast(err.message, true);
      }
    });

    const delBtn = modal.querySelector('#alm-delete');
    if (delBtn && existing && existing.id) {
      delBtn.addEventListener('click', async () => {
        if (!confirmDelete) {
          confirmDelete = true;
          delBtn.textContent = 'Confirm Remove?';
          return;
        }
        delBtn.disabled = true;
        try {
          const delRes = await deleteAniListEntry(existing.id, mediaId);
          closeModal('anilist-edit-modal');
          const actCount = Number((delRes && delRes.activities_deleted) || 0);
          showToast(actCount > 0 ? 'Removed from AniList & cleared activity' : 'Removed from AniList');
          if (onUpdated) onUpdated(null, isFav);
        } catch (err) {
          delBtn.disabled = false;
          showToast(err.message, true);
        }
      });
    }

    modal.querySelector('#alm-cancel').addEventListener('click', () => closeModal('anilist-edit-modal'));
    const saveBtn = modal.querySelector('#alm-save');
    saveBtn.addEventListener('click', async () => {
      saveBtn.disabled = true;
      saveBtn.textContent = 'Saving...';
      try {
        const saveBody = {
          media_id: mediaId,
          status: draftStatus,
          progress: draftProgress,
          score: Number(scoreSel.value),
          repeat: draftRepeat,
          private: Boolean(privateEl && privateEl.checked),
          hidden_from_status_lists: Boolean(hiddenEl && hiddenEl.checked),
          notes: notesEl.value,
        };
        if (userCustomNames.length) {
          saveBody.custom_lists = Array.from(selectedCustom);
        }
        if (startDateEl && startDateEl.value !== draftStarted) {
          const sd = inputToFuzzyDate(startDateEl.value);
          if (sd) saveBody.started_at = sd;
        }
        if (endDateEl && endDateEl.value !== draftCompleted) {
          const ed = inputToFuzzyDate(endDateEl.value);
          if (ed) saveBody.completed_at = ed;
        }
        const updated = await saveAniListEntry(saveBody, media.id ? media : null);
        const completedUpTo = draftStatus === 'COMPLETED' && totalEps > 0 ? Math.max(draftProgress, totalEps) : draftProgress;
        if (completedUpTo > 0) {
          localStore.setEpisodeCompletedRange(mediaId, '', completedUpTo, { title, poster_url: poster });
          const syncedRec = localStore.getHistoryEntry(mediaId, '');
          if (syncedRec) pushServerProgress(syncedRec, { force: true }).catch(() => {});
        }
        closeModal('anilist-edit-modal');
        showToast(`AniList updated (${STATUS_LABELS[updated.status] || updated.status})`);
        if (onUpdated) onUpdated(updated, isFav);
      } catch (err) {
        saveBtn.disabled = false;
        saveBtn.textContent = 'Save';
        showToast(err.message, true);
      }
    });
  }

  // --- Shared Card Renderers ---
  function formatCardAniListLabel(entry) {
    if (!entry) return '';
    const st = STATUS_LABELS[entry.status] || entry.status;
    if (entry.progress > 0 && entry.status !== 'COMPLETED') return `${st} · ${entry.progress}`;
    return st;
  }

  function renderPosterCard(m) {
    const id = m.id || m.anilist_id || '';
    const title = m.title || m.english_title || m.romaji_title || 'Untitled';
    const poster = safeUrl(m.poster_url || '');
    const isAdult = Boolean(m.is_adult || m.isAdult);
    const score = m.average_score ? `${m.average_score}%` : '';
    const sub = [formatMediaFormat(m.format), m.episodes ? `${m.episodes} EP` : '', m.season_year || ''].filter(Boolean).join(' · ');
    const entry = id ? state.anilistEntries.get(Number(id)) : null;
    const alPill = state.authenticated && id
      ? `<button type="button" class="poster-al-pill ${entry ? 'is-on-list' : 'is-add'}" data-al-quick="${esc(id)}" title="${entry ? 'Edit AniList entry' : 'Add to AniList'}">${entry ? esc(formatCardAniListLabel(entry)) : `${ICONS.plus} List`}</button>`
      : (entry ? `<span class="card-badge is-anilist">${esc(formatCardAniListLabel(entry))}</span>` : '');

    return `
      <article class="poster-card" data-resolve-al="${esc(id)}" data-resolve-title="${esc(title)}" data-resolve-adult="${isAdult ? '1' : '0'}" data-media-eps="${esc(m.episodes || '')}" data-media-poster="${esc(poster)}" tabindex="0" role="button">
        <div class="poster-frame">
          ${poster ? `<img class="lazy-img" src="${esc(poster)}" alt="${esc(title)}" loading="lazy">` : '<div class="poster-fallback">No Art</div>'}
          ${score ? `<span class="card-score">${esc(score)}</span>` : ''}
          ${alPill}
        </div>
        <div class="poster-title" title="${esc(title)}">${esc(title)}</div>
        <div class="poster-sub">${esc(sub || 'Anime')}</div>
      </article>
    `;
  }

  function clearTouchSelection(exceptEl = null) {
    const active = document.activeElement;
    document.querySelectorAll('.is-touch-selected').forEach((node) => {
      if (node !== exceptEl) {
        node.classList.remove('is-touch-selected');
        if (active && (active === node || node.contains(active)) && typeof active.blur === 'function') {
          active.blur();
        }
      }
    });
  }

  function bindCardClicks(root, onListUpdated = null) {
    if (!root) return;
    bindLazyImages(root);
    root.querySelectorAll('[data-al-quick]').forEach((btn) => {
      btn.addEventListener('click', (e) => {
        e.stopPropagation();
        clearTouchSelection();
        const card = btn.closest('[data-resolve-al]');
        const id = Number(btn.getAttribute('data-al-quick'));
        const media = {
          id,
          title: card ? card.getAttribute('data-resolve-title') : '',
          episodes: card ? Number(card.getAttribute('data-media-eps') || 0) : 0,
          poster_url: card ? card.getAttribute('data-media-poster') : '',
        };
        openAniListModal(media, (updated) => {
          if (updated) {
            btn.className = 'poster-al-pill is-on-list';
            btn.textContent = formatCardAniListLabel(updated);
          } else {
            btn.className = 'poster-al-pill is-add';
            btn.innerHTML = `${ICONS.plus} List`;
          }
          if (onListUpdated) onListUpdated(updated);
        });
      });
    });

    root.querySelectorAll('[data-resolve-title]').forEach((el) => {
      let lastPointerType = 'mouse';
      el.addEventListener('pointerdown', (e) => {
        lastPointerType = e.pointerType || 'mouse';
      }, { passive: true });

      const go = () => {
        const al = el.getAttribute('data-resolve-al');
        const title = el.getAttribute('data-resolve-title');
        const ep = el.getAttribute('data-resolve-ep') || '';
        const showId = el.getAttribute('data-show-id') || '';
        const isAdult = el.getAttribute('data-resolve-adult') === '1';
        if (showId) {
          const qp = new URLSearchParams();
          if (al) qp.set('al', al);
          if (title) qp.set('title', title);
          navigate(ep
            ? `/watch/${encodeURIComponent(showId)}/${encodeURIComponent(ep)}?${qp.toString()}`
            : `/anime/${encodeURIComponent(showId)}?${qp.toString()}`);
        } else {
          resolveAndNavigate(al, title, ep, isAdult, el);
        }
      };
      el.addEventListener('click', (e) => {
        if (e.target && e.target.closest && e.target.closest('[data-al-quick], [data-remove-hist]')) return;
        const isCard = el.classList.contains('poster-card') || el.classList.contains('continue-card') || el.classList.contains('airing-chip-card');
        if (isCard && lastPointerType === 'touch') {
          if (!el.classList.contains('is-touch-selected')) {
            clearTouchSelection(el);
            el.classList.add('is-touch-selected');
            e.preventDefault();
            return;
          }
          el.classList.remove('is-touch-selected');
        }
        go();
      });
      el.addEventListener('keydown', (e) => {
        if (e.key === 'Enter' || e.key === ' ') {
          if (e.target.closest('[data-al-quick], [data-remove-hist]')) return;
          e.preventDefault();
          go();
        }
      });
    });
  }

  function renderCarouselSection(title, items, browseHash, onListUpdated = null) {
    const visibleItems = (items || []).filter(isVisibleUnderNsfw);
    if (!visibleItems.length) return '';
    return `
      <section class="section">
        <div class="section-head">
          <h2 class="section-title">${esc(title)}</h2>
          ${browseHash ? `<a class="section-more" href="${esc(browseHash)}">View all ${ICONS.chevRight}</a>` : ''}
        </div>
        <div class="rail-wrap">
          <button type="button" class="rail-nav rail-prev" aria-label="Scroll left">${ICONS.chevLeft}</button>
          <div class="poster-rail">${visibleItems.map(renderPosterCard).join('')}</div>
          <button type="button" class="rail-nav rail-next" aria-label="Scroll right">${ICONS.chevRight}</button>
        </div>
      </section>
    `;
  }

  // --- View 1: Homepage (/) ---
  async function renderHome(signal, navOpts = {}) {
    setNavActive('home');
    setPageMeta('ani-web');
    const cacheKey = `home:${nsfwQuery()}`;
    let data = getCachedView(cacheKey);
    const cancelSkeleton = data ? () => {} : showSkeletonAfter(140, skeletonHome(), signal);

    if (!data) {
      try {
        data = await apiFetch(`/api/home?nsfw=${nsfwQuery()}`, { signal });
        setCachedView(cacheKey, data, 120000);
      } catch (err) {
        cancelSkeleton();
        if (err.name === 'AbortError') return;
        appEl.innerHTML = `<div class="page-wrap"><div class="empty-msg">Could not load home catalog: ${esc(err.message)}</div></div>`;
        return;
      }
    }
    cancelSkeleton();
    if (signal.aborted) return;

    const snap = navState.homeSnapshot;
    const heroList = ((data.hero && data.hero.length) ? data.hero : (data.spotlight ? [data.spotlight] : [])).filter(isVisibleUnderNsfw);
    let heroIdx = snap && heroList.length ? Math.max(0, Math.min(snap.heroIdx || 0, heroList.length - 1)) : 0;
    let activeBgSlot = 0;
    let airingFilter = (snap && state.authenticated && snap.airingFilter) || 'all';

    const mediaByAlId = new Map();
    const indexHomeMedia = (arr) => {
      if (!Array.isArray(arr)) return;
      arr.forEach((m) => { if (m && m.id) mediaByAlId.set(Number(m.id), m); });
    };
    [data.trending, data.seasonal, data.upcoming, data.popular, data.top_rated, heroList].forEach(indexHomeMedia);
    if (Array.isArray(data.airing)) {
      data.airing.forEach((s) => { if (s && s.media && s.media.id) mediaByAlId.set(Number(s.media.id), s.media); });
    }

    const buildMergedContinue = () => {
      const list = [];
      const seenAl = new Set();
      const rawContinue = localStore.getHistory();
      rawContinue.forEach((h) => {
        const alIdStr = h.anilist_id ? String(h.anilist_id) : '';
        if (alIdStr) seenAl.add(alIdStr);
        if (!isVisibleUnderNsfw(h)) return;

        const alEntry = h.anilist_id ? state.anilistEntries.get(Number(h.anilist_id)) : null;
        if (alEntry && (alEntry.status === 'COMPLETED' || alEntry.status === 'DROPPED')) {
          return;
        }
        const metaObj = (alEntry && alEntry.media) || (h.anilist_id ? mediaByAlId.get(Number(h.anilist_id)) : null);
        const totalEps = Number((metaObj && metaObj.episodes) || 0);
        const totalSuffix = totalEps > 0 ? `/${totalEps}` : '';
        const localEpStr = String(h.episode || '1');
        const localEpNum = Math.floor(Number(localEpStr));
        const epRec = h.episodes && h.episodes[localEpStr];
        const nextAiring = metaObj ? metaObj.next_airing : null;
        const airedEp = nextAiring && isNextAiringFuture(nextAiring) && nextAiring.episode > 1 ? nextAiring.episode - 1 : 0;
        const epsBehind = airedEp > 0 && alEntry ? Math.max(0, airedEp - (alEntry.progress || 0)) : 0;
        const sortTs = Math.max(Number(h.updated_at || 0), Number((alEntry && alEntry.updated_at) || 0));

        let targetEp = localEpStr;
        let pct = 0;
        let badge = `EP ${localEpStr}${totalSuffix}`;
        let sub = 'Start episode';

        if (alEntry && Number(alEntry.progress || 0) >= localEpNum && Number.isFinite(localEpNum)) {
          const alProg = Number(alEntry.progress || 0);
          if (totalEps > 0 && alProg >= totalEps) return;
          targetEp = String(alProg + 1);
          pct = totalEps > 0 && alProg > 0 ? Math.min(100, Math.round((alProg / totalEps) * 100)) : 0;
          badge = `EP ${targetEp}${totalSuffix}`;
          sub = totalEps > 0 ? `${alProg}/${totalEps} eps watched` : `${alProg} eps watched`;
        } else if (epRec && (epRec.completed || (epRec.duration_sec > 30 && epRec.position_sec / epRec.duration_sec >= 0.85))) {
          if (totalEps > 0 && Number.isFinite(localEpNum) && localEpNum >= totalEps) return;
          if (Number.isFinite(localEpNum) && localEpNum > 0) {
            targetEp = String(localEpNum + 1);
            pct = totalEps > 0 ? Math.min(100, Math.round((localEpNum / totalEps) * 100)) : 0;
            badge = `EP ${targetEp}${totalSuffix}`;
            sub = totalEps > 0 ? `${localEpNum}/${totalEps} eps watched` : `${localEpNum} eps watched`;
          } else {
            pct = 100;
            sub = 'Episode completed';
          }
        } else {
          const pos = Number(h.position_sec || (epRec && epRec.position_sec) || 0);
          const dur = Number(h.duration_sec || (epRec && epRec.duration_sec) || 0);
          pct = dur > 0 ? Math.min(100, Math.round((pos / dur) * 100)) : 0;
          if (pos > 5) {
            badge = `EP ${localEpStr} · ${fmtTimeShort(pos)}`;
            sub = pct > 0 ? `${pct}% watched` : `Resume ${fmtTimeShort(pos)}`;
          } else if (pct > 0) {
            sub = `${pct}% watched`;
          }
        }

        if (metaObj && isEpisodeNumberUnreleased(Number(targetEp), metaObj)) {
          return;
        }

        list.push({
          show_id: h.miruro_id || '',
          anilist_id: alIdStr,
          title: h.title || (metaObj && metaObj.title) || 'Untitled',
          episode: targetEp,
          is_adult: Boolean(h.is_adult),
          art_url: safeUrl(h.banner_url || (metaObj && (metaObj.banner_url || metaObj.poster_url)) || h.poster_url || ''),
          pct,
          badge,
          sub,
          epsBehind,
          sortTs,
          removable: true,
        });
      });

      if (state.anilistLists) {
        const activeEntries = [
          ...(state.anilistLists.CURRENT || []),
          ...(state.anilistLists.REPEATING || []),
        ];
        activeEntries.forEach((e) => {
          if (!e.media || !isVisibleUnderNsfw(e) || seenAl.has(String(e.media_id))) return;
          seenAl.add(String(e.media_id));
          const delTs = localStore.getDismissedTs(String(e.media_id));
          if (delTs > 0 && Number(e.updated_at || 0) <= delTs) return;
          if (e.media.episodes > 0 && e.progress >= e.media.episodes) return;
          const watched = Number(e.progress || 0);
          const nextEp = watched + 1;
          if (isEpisodeNumberUnreleased(nextEp, e.media)) return;
          const totalEps = Number(e.media.episodes || 0);
          const totalSuffix = totalEps > 0 ? `/${totalEps}` : '';
          const nextAiring = e.media.next_airing;
          const airedEp = nextAiring && isNextAiringFuture(nextAiring) && nextAiring.episode > 1 ? nextAiring.episode - 1 : 0;
          const epsBehind = airedEp > 0 ? Math.max(0, airedEp - watched) : 0;
          const pct = totalEps > 0 && watched > 0 ? Math.min(100, Math.round((watched / totalEps) * 100)) : 0;
          list.push({
            show_id: '',
            anilist_id: String(e.media_id),
            title: e.media.title,
            episode: String(nextEp),
            is_adult: Boolean(e.media.is_adult || e.media.isAdult),
            art_url: safeUrl(e.media.banner_url || e.media.poster_url || ''),
            pct,
            badge: `EP ${nextEp}${totalSuffix}`,
            sub: watched > 0
              ? (totalEps > 0 ? `${watched}/${totalEps} eps watched` : `${watched} eps watched`)
              : 'Start episode',
            epsBehind,
            sortTs: Number(e.updated_at || 0),
            removable: true,
          });
        });
      }
      list.sort((a, b) => (b.sortTs || 0) - (a.sortTs || 0));
      return list;
    };

    const renderContinueHTML = (items) => (items.length ? `
      <section class="section" id="continue-section">
        <div class="section-head">
          <h2 class="section-title">Continue Watching</h2>
          <a class="section-more" href="${state.authenticated ? '/profile' : '/list'}">See all ${ICONS.chevRight}</a>
        </div>
        <div class="rail-wrap">
          <button type="button" class="rail-nav rail-prev" aria-label="Scroll left">${ICONS.chevLeft}</button>
          <div class="continue-rail" id="continue-rail">
            ${items.slice(0, 14).map((c) => `
              <article class="continue-card" data-show-id="${esc(c.show_id)}" data-resolve-al="${esc(c.anilist_id)}" data-resolve-title="${esc(c.title)}" data-resolve-ep="${esc(c.episode)}" data-resolve-adult="${c.is_adult ? '1' : '0'}" tabindex="0" role="button">
                <div class="continue-thumb">
                  ${c.art_url ? `<img class="lazy-img" src="${esc(c.art_url)}" alt="${esc(c.title)}" loading="lazy">` : '<div class="poster-fallback"></div>'}
                  <div class="continue-play"><span class="poster-hover-play-circle">${ICONS.playLg}</span></div>
                  ${c.epsBehind > 0 ? `<span class="continue-behind">${c.epsBehind} behind</span>` : ''}
                  ${c.removable ? `<button type="button" class="continue-remove" data-remove-hist="${esc(c.anilist_id || c.show_id)}" title="Remove from history" aria-label="Remove from continue watching">${ICONS.close}</button>` : ''}
                  <span class="continue-badge">${esc(c.badge)}</span>
                  ${c.pct > 0 ? `<div class="continue-progress"><div class="continue-progress-fill" style="width:${c.pct}%"></div></div>` : ''}
                </div>
                <div class="continue-body">
                  <div class="continue-title" title="${esc(c.title)}">${esc(c.title)}</div>
                  <div class="continue-sub">${esc(c.sub)}</div>
                </div>
              </article>
            `).join('')}
          </div>
          <button type="button" class="rail-nav rail-next" aria-label="Scroll right">${ICONS.chevRight}</button>
        </div>
      </section>
    ` : '');

    const mergedContinue = buildMergedContinue();

    const renderAiringCards = () => {
      let slots = (data.airing || []).filter((s) => isVisibleUnderNsfw(s.media));
      if (state.authenticated && airingFilter === 'mylist') {
        slots = slots.filter((s) => state.anilistEntries.has(Number(s.media.id)));
      }
      if (!slots.length) {
        return `<div class="empty-msg" style="width:100%">${airingFilter === 'mylist' ? 'No airing episodes from My List.' : 'No upcoming episodes in this window.'}</div>`;
      }
      return slots.slice(0, 16).map((slot) => {
        const onList = state.anilistEntries.get(Number(slot.media.id));
        const adult = Boolean(slot.media.is_adult || slot.media.isAdult);
        const poster = safeUrl(slot.media.poster_url || '');
        return `
          <div class="airing-chip-card ${onList ? 'is-on-list' : ''}" data-resolve-al="${esc(slot.media.id)}" data-resolve-title="${esc(slot.media.title)}" data-resolve-adult="${adult ? '1' : '0'}" tabindex="0" role="button">
            ${poster ? `<img class="airing-chip-img lazy-img" src="${esc(poster)}" alt="" loading="lazy">` : '<div class="airing-chip-img"></div>'}
            <div class="airing-chip-meta">
              <div class="airing-chip-title">${esc(slot.media.title)}</div>
              ${onList ? `<span class="airing-chip-list-tag">${esc(STATUS_LABELS[onList.status] || onList.status)} · ${onList.progress || 0}</span>` : ''}
              <div class="airing-chip-time">EP ${esc(slot.episode)} · ${esc(fmtCountdown(slot.time_until_airing))}</div>
            </div>
          </div>
        `;
      }).join('');
    };

    appEl.innerHTML = `
      <div>
        <div id="hero-host"></div>
        <div class="page-wrap">
          <div id="continue-host">${renderContinueHTML(mergedContinue)}</div>

          ${(data.airing && data.airing.length) ? `
            <section class="section">
              <div class="section-head">
                <h2 class="section-title">Airing Soon</h2>
                <div class="section-head-actions">
                  ${state.authenticated ? `
                    <button type="button" class="chip ${airingFilter === 'all' ? 'is-active' : ''}" data-home-airing="all">All</button>
                    <button type="button" class="chip is-anilist ${airingFilter === 'mylist' ? 'is-active' : ''}" data-home-airing="mylist">My List</button>
                  ` : ''}
                  <a class="section-more" id="home-airing-more" href="${airingFilter === 'mylist' ? '/schedule?mylist=1' : '/schedule'}">View all ${ICONS.chevRight}</a>
                </div>
              </div>
              <div class="rail-wrap">
                <button type="button" class="rail-nav rail-prev" aria-label="Scroll left">${ICONS.chevLeft}</button>
                <div class="airing-strip" id="home-airing-strip">${renderAiringCards()}</div>
                <button type="button" class="rail-nav rail-next" aria-label="Scroll right">${ICONS.chevRight}</button>
              </div>
            </section>
          ` : ''}

          ${renderCarouselSection('Trending Now', data.trending, '/browse?sort=TRENDING_DESC')}
          ${(() => {
            const m = new Date().getMonth();
            const yr = new Date().getFullYear();
            const sn = m <= 2 ? 'WINTER' : m <= 5 ? 'SPRING' : m <= 8 ? 'SUMMER' : 'FALL';
            const firstS = Array.isArray(data.seasonal) && data.seasonal[0] ? data.seasonal[0] : null;
            const sName = (firstS && firstS.season) || sn;
            const sYear = (firstS && firstS.season_year) || yr;
            return renderCarouselSection('Popular This Season', data.seasonal, `/browse?season=${encodeURIComponent(sName)}&year=${encodeURIComponent(sYear)}&sort=POPULARITY_DESC`);
          })()}
          ${renderCarouselSection('Upcoming Next Season', data.upcoming, '/browse?status=NOT_YET_RELEASED&sort=POPULARITY_DESC')}
          ${renderCarouselSection('Top Rated', data.top_rated, '/browse?sort=SCORE_DESC')}
          ${renderCarouselSection('All-Time Popular', data.popular, '/browse?sort=POPULARITY_DESC')}
        </div>
      </div>
    `;

    bindCardClicks(appEl);
    initCarousels(appEl);

    const bindContinueHost = () => {
      const host = document.getElementById('continue-host');
      if (!host) return;
      host.querySelectorAll('[data-remove-hist]').forEach((btn) => {
        btn.addEventListener('click', (e) => {
          e.stopPropagation();
          const id = btn.getAttribute('data-remove-hist');
          const card = btn.closest('.continue-card');
          const alEntries = state.anilistLists
            ? [...(state.anilistLists.CURRENT || []), ...(state.anilistLists.REPEATING || [])]
            : [];
          const alEntry = alEntries.find((entry) => String(entry && entry.media_id) === String(id));
          const dismissTs = Math.max(Math.floor(Date.now() / 1000), Number((alEntry && alEntry.updated_at) || 0));
          localStore.removeHistory(id, { dismissTs });
          deleteServerProgress(id);
          clearViewCache();
          if (card) card.remove();
          const rail = document.getElementById('continue-rail');
          if (rail && !rail.children.length) {
            const sec = document.getElementById('continue-section');
            if (sec) sec.remove();
          }
          showToast('Removed from continue watching');
        });
      });
    };

    const refreshContinueSection = () => {
      const host = document.getElementById('continue-host');
      if (!host) return;
      host.innerHTML = renderContinueHTML(buildMergedContinue());
      bindCardClicks(host);
      initCarousels(host);
      bindContinueHost();
    };

    bindContinueHost();

    let paintHero = null;
    state.onSaveViewState = () => {
      navState.homeSnapshot = { heroIdx, airingFilter, scrollY: getScrollY() };
    };
    state.onSyncRefreshed = () => {
      refreshContinueSection();
      if (typeof paintHero === 'function') paintHero(false);
    };
    state.onListsChanged = () => {
      refreshContinueSection();
      const strip = document.getElementById('home-airing-strip');
      if (strip) {
        strip.innerHTML = renderAiringCards();
        bindCardClicks(strip);
      }
      if (typeof paintHero === 'function') paintHero(false);
    };
    if (state.authenticated && Date.now() - state.lastSyncPullAt > 5000) {
      pullServerProgress(true)
        .then(() => {
          if (!signal.aborted) {
            localStore.reconcileWithAniList(state.anilistEntries);
            refreshContinueSection();
          }
        })
        .catch(() => {});
    }
    if (navOpts.isPop) {
      const targetY = Number.isFinite(navOpts.targetScrollY) ? navOpts.targetScrollY : ((snap && snap.scrollY) || 0);
      restoreScrollY(targetY);
    } else {
      setScrollY(0);
    }

    appEl.querySelectorAll('[data-home-airing]').forEach((btn) => {
      btn.addEventListener('click', () => {
        airingFilter = btn.getAttribute('data-home-airing');
        appEl.querySelectorAll('[data-home-airing]').forEach((b) => b.classList.toggle('is-active', b === btn));
        const moreLink = document.getElementById('home-airing-more');
        if (moreLink) {
          moreLink.href = airingFilter === 'mylist' ? '/schedule?mylist=1' : '/schedule';
        }
        const strip = document.getElementById('home-airing-strip');
        if (strip) {
          strip.innerHTML = renderAiringCards();
          bindCardClicks(strip);
          strip.scrollLeft = 0;
          strip.dispatchEvent(new Event('scroll'));
        }
      });
    });

    const heroHost = document.getElementById('hero-host');
    if (heroHost && heroList.length) {
      heroHost.innerHTML = `
        <section class="hero" id="hero-section">
          <div class="hero-bg-layer hero-bg-a"></div>
          <div class="hero-bg-layer hero-bg-b"></div>
          <div class="hero-scrim"></div>
          ${heroList.length > 1 ? `
            <button type="button" class="hero-nav-btn hero-nav-prev" id="hero-prev" aria-label="Previous slide">${ICONS.chevLeft}</button>
            <button type="button" class="hero-nav-btn hero-nav-next" id="hero-next" aria-label="Next slide">${ICONS.chevRight}</button>
          ` : ''}
          <div class="hero-inner" id="hero-inner"></div>
        </section>
      `;

      const heroSec = document.getElementById('hero-section');
      const bgA = heroSec.querySelector('.hero-bg-a');
      const bgB = heroSec.querySelector('.hero-bg-b');
      const heroInner = document.getElementById('hero-inner');

      paintHero = (animateText = true) => {
        if (!heroInner) return;
        const m = heroList[heroIdx];
        const bg = safeCssUrl(m.banner_url || m.poster_url || '');
        const accentHex = validateHexColor(m.accent_color);
        if (accentHex) heroSec.style.setProperty('--anime-accent', accentHex);
        else heroSec.style.removeProperty('--anime-accent');

        const incoming = activeBgSlot === 0 ? bgA : bgB;
        const outgoing = activeBgSlot === 0 ? bgB : bgA;
        activeBgSlot = activeBgSlot === 0 ? 1 : 0;
        if (bg) incoming.style.backgroundImage = `url('${bg}')`;
        else incoming.style.backgroundImage = '';
        incoming.classList.add('is-visible');
        outgoing.classList.remove('is-visible');

        const inEntry = state.authenticated ? state.anilistEntries.get(m.id) : null;
        const inLocalWl = !state.authenticated && localStore.getWatchlist().some((x) => String(x.anilist_id || '') === String(m.id));
        const isFav = state.anilistFavorites.has(m.id);
        const seasonText = m.season && m.season_year ? `${m.season} ${m.season_year}` : (m.season_year || 'Featured');
        const kickerText = `#${heroIdx + 1} Trending · ${seasonText}`;
        const metaLine = [
          m.average_score ? `${m.average_score}% Score` : '',
          formatMediaFormat(m.format),
          m.episodes ? `${m.episodes} Episodes` : '',
        ].filter(Boolean).join(' · ');

        const heroNextEp = inEntry && inEntry.progress > 0 ? Number(inEntry.progress) + 1 : 1;
        const heroTotal = Number(m.episodes || 0);
        const heroTargetEp = (heroTotal > 0 && heroNextEp > heroTotal) ? 1 : heroNextEp;
        const heroNotAired = m.status === 'NOT_YET_RELEASED';
        const heroCaughtUp = !heroNotAired && isEpisodeNumberUnreleased(heroTargetEp, m);
        const heroWatchDisabled = heroNotAired || heroCaughtUp;
        const heroBtnLabel = heroNotAired
          ? (isNextAiringFuture(m.next_airing) ? `EP ${m.next_airing.episode} in ${fmtCountdown(m.next_airing.time_until_airing)}` : 'Not Yet Aired')
          : (heroCaughtUp
            ? (isNextAiringFuture(m.next_airing) ? `Caught Up · EP ${m.next_airing.episode} in ${fmtCountdown(m.next_airing.time_until_airing)}` : 'Caught Up')
            : (inEntry && inEntry.progress > 0 && !(heroTotal > 0 && heroNextEp > heroTotal) ? `Watch EP ${heroTargetEp}` : 'Watch Now'));

        heroInner.innerHTML = `
          <div class="hero-content ${animateText ? 'is-entering' : ''}">
            <div class="hero-kicker">${esc(kickerText)}</div>
            <h1 class="hero-title">${esc(m.title)}</h1>
            <div class="hero-meta">
              <span>${esc(metaLine)}</span>
              ${inEntry ? `<span class="meta-pill is-anilist">${esc(formatCardAniListLabel(inEntry))}</span>` : ''}
            </div>
            <p class="hero-desc">${esc((m.description || '').slice(0, 250))}${m.description && m.description.length > 250 ? '...' : ''}</p>
            <div class="hero-actions">
              <button type="button" class="btn ${heroWatchDisabled ? 'btn-secondary is-upcoming' : 'btn-primary'}" id="hero-watch" ${heroWatchDisabled ? 'disabled aria-disabled="true"' : ''}>${ICONS.play}<span>${esc(heroBtnLabel)}</span></button>
              <button type="button" class="btn btn-secondary" id="hero-details">Details</button>
              <button type="button" class="btn ${(inEntry || inLocalWl) ? 'btn-anilist' : 'btn-secondary'}" id="hero-list">
                ${(inEntry || inLocalWl) ? ICONS.check : ICONS.plus}
                <span>${inEntry ? esc(STATUS_LABELS[inEntry.status] || inEntry.status) : (inLocalWl ? 'In My List' : 'Add to List')}</span>
              </button>
              ${state.authenticated ? `<button type="button" class="btn btn-secondary btn-icon btn-fav ${isFav ? 'is-fav' : ''}" id="hero-fav" title="Toggle Favorite" aria-label="Toggle Favorite">${isFav ? ICONS.heartFill : ICONS.heart}</button>` : ''}
            </div>
            ${heroList.length > 1 ? `
              <div class="hero-dots">
                ${heroList.map((_, i) => `<button type="button" class="hero-dot ${i === heroIdx ? 'is-active' : ''}" data-hdot="${i}" aria-label="Slide ${i + 1}"></button>`).join('')}
              </div>
            ` : ''}
          </div>
        `;

        heroInner.querySelector('#hero-watch').addEventListener('click', () => {
          if (heroWatchDisabled) return;
          resolveAndNavigate(m.id, m.title, String(heroTargetEp), Boolean(m.is_adult || m.isAdult));
        });
        heroInner.querySelector('#hero-details').addEventListener('click', () => {
          resolveAndNavigate(m.id, m.title, '', Boolean(m.is_adult || m.isAdult));
        });
        heroInner.querySelector('#hero-list').addEventListener('click', () => {
          if (state.authenticated) {
            openAniListModal(m, () => paintHero(false));
          } else if (inLocalWl) {
            localStore.removeWatchlist(String(m.id));
            showToast(`Removed ${m.title} from My List`);
            paintHero(false);
          } else {
            const wlItem = {
              anilist_id: String(m.id),
              title: m.title,
              poster_url: safeUrl(m.poster_url || ''),
              is_adult: Boolean(m.is_adult || m.isAdult),
            };
            localStore.addWatchlist(wlItem);
            showToast(`Added ${m.title} to My List`);
            paintHero(false);
          }
        });
        const favBtn = heroInner.querySelector('#hero-fav');
        if (favBtn) {
          favBtn.addEventListener('click', async () => {
            try {
              const nowFav = await toggleFavorite(m.id);
              showToast(nowFav ? `Added ${m.title} to favorites` : `Removed ${m.title} from favorites`);
              paintHero(false);
            } catch (err) {
              showToast(err.message, true);
            }
          });
        }
        heroInner.querySelectorAll('[data-hdot]').forEach((d) => {
          d.addEventListener('click', () => {
            heroIdx = Number(d.getAttribute('data-hdot'));
            resetHeroTimer();
            paintHero(true);
          });
        });
      };

      const stepHero = (delta) => {
        heroIdx = (heroIdx + delta + heroList.length) % heroList.length;
        resetHeroTimer();
        paintHero(true);
      };

      const prevHeroBtn = document.getElementById('hero-prev');
      const nextHeroBtn = document.getElementById('hero-next');
      if (prevHeroBtn) prevHeroBtn.addEventListener('click', () => stepHero(-1));
      if (nextHeroBtn) nextHeroBtn.addEventListener('click', () => stepHero(1));

      let heroPaused = false;
      heroSec.addEventListener('mouseenter', () => { heroPaused = true; });
      heroSec.addEventListener('mouseleave', () => { heroPaused = false; });

      const resetHeroTimer = () => {
        clearInterval(state.heroTimer);
        if (heroList.length > 1 && !prefersReducedMotion()) {
          state.heroTimer = setInterval(() => {
            if (!document.getElementById('hero-host')) {
              clearInterval(state.heroTimer);
              return;
            }
            if (heroPaused) return;
            heroIdx = (heroIdx + 1) % heroList.length;
            paintHero(true);
          }, 9000);
        }
      };

      paintHero(true);
      resetHeroTimer();
    } else if (heroHost) {
      heroHost.innerHTML = '<h1 class="sr-only">ani-web Home</h1>';
    }
  }

  // --- View 2: Advanced Search / Browse (/browse) ---
  async function renderBrowse(params, signal, navOpts = {}) {
    setNavActive('browse');
    setPageMeta('Browse · ani-web', 'Browse and filter anime by genre, season, year, and format.');
    const curYear = new Date().getFullYear() + 1;
    const years = [];
    for (let y = curYear; y >= 1970; y--) years.push(y);

    const routeSig = `${normalizeRoute()}|nsfw=${nsfwQuery()}`;
    const savedSnap = navState.browseSnapshot;
    const canRestore = Boolean(savedSnap && savedSnap.sig === routeSig && Array.isArray(savedSnap.loadedItems));

    const filters = {
      q: params.get('q') || '',
      genres: (params.get('genres') || '').split(',').map((s) => s.trim()).filter(Boolean),
      tags: (params.get('tags') || '').split(',').map((s) => s.trim()).filter(Boolean),
      season: params.get('season') || '',
      year: params.get('year') || '',
      format: params.get('format') || '',
      status: params.get('status') || '',
      adultOnly: state.nsfw && params.get('adult_only') === '1',
      sort: params.get('sort') || (params.get('q') ? 'SEARCH_MATCH' : 'TRENDING_DESC'),
    };
    let myListMode = canRestore ? (savedSnap.myListMode || 'all') : 'all';
    let loadedItems = canRestore ? savedSnap.loadedItems.slice() : [];
    let allTags = [];
    let tagsLoading = true;
    let page = canRestore ? (savedSnap.page || 1) : 1;
    let hasNext = canRestore ? Boolean(savedSnap.hasNext) : false;
    let loadingMore = false;
    let browseError = '';
    let visibleCount = 0;
    let activeQueryAbort = null;
    let pager = null;
    let userPickedSort = canRestore ? Boolean(savedSnap.userPickedSort) : Boolean(params.get('sort'));
    let filtersOpen = canRestore ? Boolean(savedSnap.filtersOpen) : false;
    searchInput.value = filters.q;
    const genreOptions = (state.nsfw ? GENRES.concat(['Hentai']) : GENRES).map((g) => ({ name: g, category: '' }));

    appEl.innerHTML = `
      <div class="page-wrap">
        <div class="browse-header">
          <h1 class="page-title">Browse Anime</h1>
          <span class="meta-muted" id="browse-count"></span>
        </div>

        <div class="browse-filters ${filtersOpen ? 'is-open' : ''}" id="bf-box">
          <div class="browse-search-bar">
            <input type="search" class="filter-input" id="bf-q" placeholder="Filter by title..." aria-label="Filter by title" value="${esc(filters.q)}">
            <button type="button" class="btn btn-secondary btn-sm bf-toggle-btn" id="bf-toggle" aria-expanded="${filtersOpen}" aria-controls="bf-body">Filters <span class="bf-badge" id="bf-badge" hidden></span></button>
          </div>
          <div class="browse-filters-body" id="bf-body">
            <div class="filter-row">
              <div class="tag-picker" id="bf-genres-picker">
                <button type="button" class="tag-picker-btn" id="bf-genres-trigger" aria-expanded="false" aria-haspopup="listbox">
                  <span class="tag-picker-btn-label" id="bf-genres-label">${filters.genres.length ? `Genres (${filters.genres.length})` : 'Genres'}</span>
                  ${ICONS.chevDown}
                </button>
                <div class="tag-picker-menu" id="bf-genres-menu" hidden>
                  <div class="tag-picker-sheet-bar">
                    <span class="tag-picker-sheet-title">Genres</span>
                    <button type="button" class="tag-picker-done" data-picker-done>Done</button>
                  </div>
                  <div class="tag-picker-search-wrap">
                    <input type="search" class="tag-picker-search" id="bf-genres-search" placeholder="Search genres..." aria-label="Search genres" autocomplete="off">
                  </div>
                  <div class="tag-picker-head" id="bf-genres-head" hidden></div>
                  <div class="tag-picker-list" id="bf-genres-list" role="listbox" aria-multiselectable="true"></div>
                </div>
              </div>
              <div class="tag-picker" id="bf-tags-picker">
                <button type="button" class="tag-picker-btn" id="bf-tags-trigger" aria-expanded="false" aria-haspopup="listbox">
                  <span class="tag-picker-btn-label" id="bf-tags-label">${filters.tags.length ? `Tags (${filters.tags.length})` : 'Tags'}</span>
                  ${ICONS.chevDown}
                </button>
                <div class="tag-picker-menu" id="bf-tags-menu" hidden>
                  <div class="tag-picker-sheet-bar">
                    <span class="tag-picker-sheet-title">Tags</span>
                    <button type="button" class="tag-picker-done" data-picker-done>Done</button>
                  </div>
                  <div class="tag-picker-search-wrap">
                    <input type="search" class="tag-picker-search" id="bf-tags-search" placeholder="Search tags (e.g. Isekai, Cyberpunk)..." aria-label="Search tags" autocomplete="off">
                  </div>
                  <div class="tag-picker-head" id="bf-tags-head" hidden></div>
                  <div class="tag-picker-list" id="bf-tags-list" role="listbox" aria-multiselectable="true"></div>
                </div>
              </div>
              <select class="filter-select" id="bf-season" aria-label="Season">
                <option value="">Any Season</option>
                ${['WINTER', 'SPRING', 'SUMMER', 'FALL'].map((s) => `<option value="${s}" ${filters.season === s ? 'selected' : ''}>${s}</option>`).join('')}
              </select>
              <select class="filter-select" id="bf-year" aria-label="Year">
                <option value="">Any Year</option>
                ${years.map((y) => `<option value="${y}" ${String(filters.year) === String(y) ? 'selected' : ''}>${y}</option>`).join('')}
              </select>
              <select class="filter-select" id="bf-format" aria-label="Format">
                <option value="">Any Format</option>
                ${['TV', 'MOVIE', 'OVA', 'ONA', 'SPECIAL', 'TV_SHORT'].map((f) => `<option value="${f}" ${filters.format === f ? 'selected' : ''}>${formatMediaFormat(f)}</option>`).join('')}
              </select>
              <select class="filter-select" id="bf-status" aria-label="Status">
                <option value="">Any Status</option>
                <option value="RELEASING" ${filters.status === 'RELEASING' ? 'selected' : ''}>Airing</option>
                <option value="FINISHED" ${filters.status === 'FINISHED' ? 'selected' : ''}>Finished</option>
                <option value="NOT_YET_RELEASED" ${filters.status === 'NOT_YET_RELEASED' ? 'selected' : ''}>Upcoming</option>
              </select>
              <select class="filter-select" id="bf-sort" aria-label="Sort">
                <option value="TRENDING_DESC" ${filters.sort === 'TRENDING_DESC' ? 'selected' : ''}>Trending</option>
                <option value="POPULARITY_DESC" ${filters.sort === 'POPULARITY_DESC' ? 'selected' : ''}>Popular</option>
                <option value="SCORE_DESC" ${filters.sort === 'SCORE_DESC' ? 'selected' : ''}>Top Rated</option>
                <option value="FAVOURITES_DESC" ${filters.sort === 'FAVOURITES_DESC' ? 'selected' : ''}>Most Favorited</option>
                <option value="START_DATE_DESC" ${filters.sort === 'START_DATE_DESC' ? 'selected' : ''}>Newest</option>
                ${filters.q ? `<option value="SEARCH_MATCH" ${filters.sort === 'SEARCH_MATCH' ? 'selected' : ''}>Relevance</option>` : ''}
              </select>
              ${state.nsfw ? `<button type="button" class="toggle-chip adult-only-chip" id="bf-adult-only" aria-pressed="${filters.adultOnly}"><span class="toggle-dot"></span>18+ Only</button>` : ''}
              <button type="button" class="btn btn-secondary btn-sm" id="bf-reset">Reset</button>
            </div>

            ${state.authenticated ? `
              <div class="chip-row" id="bf-anilist-filter">
                <button type="button" class="chip is-anilist ${myListMode === 'all' ? 'is-active' : ''}" data-al-filter="all">All Catalog</button>
                <button type="button" class="chip is-anilist ${myListMode === 'not_on_list' ? 'is-active' : ''}" data-al-filter="not_on_list">Not on My List</button>
                <button type="button" class="chip is-anilist ${myListMode === 'on_list' ? 'is-active' : ''}" data-al-filter="on_list">On My List</button>
                <button type="button" class="chip is-anilist ${myListMode === 'hide_completed' ? 'is-active' : ''}" data-al-filter="hide_completed">Hide Completed</button>
              </div>
            ` : ''}
          </div>
        </div>

        <div class="picker-backdrop" id="bf-picker-backdrop" hidden></div>
        <div class="active-filters" id="bf-active-chips" hidden></div>
        <div id="browse-grid">${canRestore ? '' : skeletonGrid(12)}</div>
        <div class="load-more-wrap" id="browse-more-wrap" hidden></div>
      </div>
    `;

    const grid = document.getElementById('browse-grid');
    const moreWrap = document.getElementById('browse-more-wrap');
    const countEl = document.getElementById('browse-count');
    const activeChipsEl = document.getElementById('bf-active-chips');
    const pickerBackdrop = document.getElementById('bf-picker-backdrop');
    const adultOnlyBtn = document.getElementById('bf-adult-only');

    const sortEl = document.getElementById('bf-sort');
    const qInputEl = document.getElementById('bf-q');

    const saveBrowseSnap = () => {
      const nextSig = `${normalizeRoute()}|nsfw=${nsfwQuery()}`;
      navState.browseSnapshot = {
        sig: nextSig,
        filters: Object.assign({}, filters, {
          genres: filters.genres.slice(),
          tags: filters.tags.slice(),
        }),
        myListMode,
        loadedItems: loadedItems.slice(),
        page,
        hasNext,
        filtersOpen: Boolean(document.getElementById('bf-box') && document.getElementById('bf-box').classList.contains('is-open')),
        userPickedSort,
        scrollY: getScrollY(),
      };
    };

    let genrePicker = null;
    let tagPicker = null;

    function createMultiPicker({ prefix, title, nounPlural, getOptions, getSelected, setSelected, getLoading = () => false, onOpen = null }) {
      const root = document.getElementById(`${prefix}-picker`);
      const trigger = document.getElementById(`${prefix}-trigger`);
      const labelEl = document.getElementById(`${prefix}-label`);
      const menu = document.getElementById(`${prefix}-menu`);
      const searchEl = document.getElementById(`${prefix}-search`);
      const head = document.getElementById(`${prefix}-head`);
      const listEl = document.getElementById(`${prefix}-list`);
      const doneBtn = menu ? menu.querySelector('[data-picker-done]') : null;
      let queryText = '';

      const syncTrigger = () => {
        const sel = getSelected();
        if (labelEl) {
          if (sel.length === 1) labelEl.textContent = `${title}: ${sel[0]}`;
          else if (sel.length > 1) labelEl.textContent = `${title} (${sel.length})`;
          else labelEl.textContent = title;
        }
        if (trigger) trigger.classList.toggle('has-selection', sel.length > 0);
      };

      const toggleVal = (val) => {
        const cur = getSelected();
        if (cur.includes(val)) setSelected(cur.filter((x) => x !== val));
        else setSelected(cur.concat(val));
        syncTrigger();
        updateFilterBadge();
        renderList();
        syncHash();
        runQuery(false);
      };

      const renderItemHTML = (opt, isSelected) => `
        <button type="button" class="tag-picker-item ${isSelected ? 'is-selected' : ''}" data-picker-val="${esc(opt.name)}" role="option" aria-selected="${isSelected}" title="${esc(opt.description || opt.name)}">
          <span class="tag-picker-main">
            <span class="tag-picker-name">${esc(opt.name)}</span>
            ${opt.category ? `<span class="tag-picker-cat">${esc(opt.category)}</span>` : ''}
          </span>
          <span class="tag-picker-check">${isSelected ? ICONS.check : ''}</span>
        </button>
      `;

      const renderList = () => {
        if (!listEl) return;
        const selected = getSelected();
        if (head) {
          if (selected.length) {
            head.hidden = false;
            head.innerHTML = `<span>${selected.length} selected</span><button type="button" class="tag-clear-btn" data-picker-clear>Clear ${esc(nounPlural)}</button>`;
            const cBtn = head.querySelector('[data-picker-clear]');
            if (cBtn) {
              cBtn.addEventListener('click', (e) => {
                e.stopPropagation();
                setSelected([]);
                syncTrigger();
                updateFilterBadge();
                renderList();
                syncHash();
                runQuery(false);
              });
            }
          } else {
            head.hidden = true;
            head.innerHTML = '';
          }
        }
        if (getLoading()) {
          listEl.innerHTML = `<div class="tag-picker-empty">Loading ${esc(nounPlural)}...</div>`;
          return;
        }
        const allOpts = getOptions();
        const optMap = new Map(allOpts.map((o) => [o.name, o]));
        const qLower = queryText.toLowerCase();
        const matchesQuery = (o) => !qLower || o.name.toLowerCase().includes(qLower) || (o.category || '').toLowerCase().includes(qLower);

        const selectedSet = new Set(selected);
        const selectedOpts = selected
          .map((name) => optMap.get(name) || { name, category: '' })
          .filter(matchesQuery);
        const unselectedMatched = allOpts.filter((o) => !selectedSet.has(o.name) && matchesQuery(o));

        if (!selectedOpts.length && !unselectedMatched.length) {
          listEl.innerHTML = `<div class="tag-picker-empty">No matching ${esc(nounPlural)}.</div>`;
          return;
        }

        const cap = qLower ? unselectedMatched.length : 80;
        const visibleUnselected = unselectedMatched.slice(0, cap);
        const parts = [];
        if (selectedOpts.length) {
          parts.push('<div class="tag-picker-section">Selected</div>');
          parts.push(selectedOpts.map((o) => renderItemHTML(o, true)).join(''));
          if (visibleUnselected.length) {
            parts.push(`<div class="tag-picker-section">All ${esc(title)}</div>`);
          }
        }
        parts.push(visibleUnselected.map((o) => renderItemHTML(o, false)).join(''));
        if (!qLower && unselectedMatched.length > visibleUnselected.length) {
          parts.push(`<div class="tag-picker-hint">Showing ${visibleUnselected.length} of ${unselectedMatched.length} ${esc(nounPlural)}. Type above to filter all.</div>`);
        }
        listEl.innerHTML = parts.join('');
        listEl.querySelectorAll('[data-picker-val]').forEach((btn) => {
          btn.addEventListener('click', (e) => {
            e.stopPropagation();
            toggleVal(btn.getAttribute('data-picker-val'));
          });
        });
      };

      const close = (opts = {}) => {
        if (!menu || menu.hidden) return;
        menu.hidden = true;
        if (trigger) trigger.setAttribute('aria-expanded', 'false');
        syncPickerBackdrop();
        if (!opts.fromPopstate && navState.currentOverlay && navState.currentOverlay.type === 'picker' && navState.currentOverlay.id === prefix) {
          popOverlayHistory('picker', prefix);
        }
      };

      const open = () => {
        if (!menu) return;
        if (onOpen) onOpen();
        menu.hidden = false;
        if (trigger) trigger.setAttribute('aria-expanded', 'true');
        syncPickerBackdrop();
        if (isMobileSheetViewport()) {
          pushOverlayHistory({ type: 'picker', id: prefix });
        }
        renderList();
        if (searchEl) requestAnimationFrame(() => searchEl.focus());
      };

      if (trigger) {
        trigger.addEventListener('click', (e) => {
          e.stopPropagation();
          if (menu && !menu.hidden) close();
          else open();
        });
      }
      if (doneBtn) {
        doneBtn.addEventListener('click', (e) => {
          e.stopPropagation();
          close();
        });
      }
      if (searchEl) {
        searchEl.addEventListener('input', (e) => {
          queryText = e.target.value.trim();
          renderList();
        });
        searchEl.addEventListener('keydown', (e) => {
          if (e.key === 'Escape') {
            e.preventDefault();
            close();
            if (trigger) trigger.focus();
          } else if (e.key === 'Enter') {
            e.preventDefault();
            const first = listEl && listEl.querySelector('[data-picker-val]');
            if (first) toggleVal(first.getAttribute('data-picker-val'));
          }
        });
      }

      return {
        root,
        menu,
        searchEl,
        syncTrigger,
        renderList,
        close,
        resetSearch: () => {
          queryText = '';
          if (searchEl) searchEl.value = '';
        },
      };
    }

    const syncPickerBackdrop = () => {
      if (!pickerBackdrop) return;
      const gOpen = genrePicker && genrePicker.menu && !genrePicker.menu.hidden;
      const tOpen = tagPicker && tagPicker.menu && !tagPicker.menu.hidden;
      pickerBackdrop.hidden = !(gOpen || tOpen);
    };

    const syncSortOptions = () => {
      if (!sortEl) return;
      let relOpt = sortEl.querySelector('option[value="SEARCH_MATCH"]');
      if (filters.q) {
        if (!relOpt) {
          relOpt = document.createElement('option');
          relOpt.value = 'SEARCH_MATCH';
          relOpt.textContent = 'Relevance';
          sortEl.appendChild(relOpt);
        }
        if (!userPickedSort) {
          filters.sort = 'SEARCH_MATCH';
        }
      } else {
        if (relOpt) relOpt.remove();
        if (filters.sort === 'SEARCH_MATCH') {
          filters.sort = 'TRENDING_DESC';
        }
      }
      sortEl.value = filters.sort;
    };

    const renderActiveChips = () => {
      if (!activeChipsEl) return;
      const chips = [];
      if (filters.q) chips.push({ key: 'q', val: filters.q, label: `Query: ${filters.q}` });
      if (filters.adultOnly) chips.push({ key: 'adultOnly', val: '1', label: '18+ Only' });
      if (filters.season) chips.push({ key: 'season', val: filters.season, label: filters.season });
      if (filters.year) chips.push({ key: 'year', val: filters.year, label: filters.year });
      if (filters.format) chips.push({ key: 'format', val: filters.format, label: formatMediaFormat(filters.format) });
      if (filters.status) chips.push({ key: 'status', val: filters.status, label: formatMediaStatus(filters.status) });
      filters.genres.forEach((g) => chips.push({ key: 'genre', val: g, label: `Genre: ${g}` }));
      filters.tags.forEach((t) => chips.push({ key: 'tag', val: t, label: `Tag: ${t}` }));

      if (!chips.length) {
        activeChipsEl.hidden = true;
        activeChipsEl.innerHTML = '';
        return;
      }
      activeChipsEl.hidden = false;
      activeChipsEl.innerHTML = chips.map((c) => `
        <button type="button" class="active-filter-chip" data-clear-key="${esc(c.key)}" data-clear-val="${esc(c.val)}">
          <span>${esc(c.label)}</span>
          ${ICONS.close}
        </button>
      `).join('');

      activeChipsEl.querySelectorAll('[data-clear-key]').forEach((btn) => {
        btn.addEventListener('click', () => {
          const k = btn.getAttribute('data-clear-key');
          const v = btn.getAttribute('data-clear-val');
          if (k === 'genre') {
            filters.genres = filters.genres.filter((x) => x !== v);
            if (genrePicker) { genrePicker.syncTrigger(); genrePicker.renderList(); }
          } else if (k === 'tag') {
            filters.tags = filters.tags.filter((x) => x !== v);
            if (tagPicker) { tagPicker.syncTrigger(); tagPicker.renderList(); }
          } else if (k === 'adultOnly') {
            filters.adultOnly = false;
            if (adultOnlyBtn) adultOnlyBtn.setAttribute('aria-pressed', 'false');
          } else {
            filters[k] = '';
            const inp = document.getElementById(`bf-${k}`);
            if (inp) inp.value = '';
            if (k === 'q') {
              searchInput.value = '';
              syncSortOptions();
            }
          }
          clearTimeout(debounceTimer);
          updateFilterBadge();
          syncHash();
          runQuery(false);
        });
      });
    };

    const filterItemsForMyList = (items) => {
      if (!state.authenticated || myListMode === 'all') return items;
      return items.filter((m) => {
        const entry = state.anilistEntries.get(Number(m.id));
        if (myListMode === 'not_on_list') return !entry;
        if (myListMode === 'on_list') return Boolean(entry);
        if (myListMode === 'hide_completed') return !entry || entry.status !== 'COMPLETED';
        return true;
      });
    };

    const onCardListChanged = () => {
      if (myListMode !== 'all') paintFilteredGrid();
    };

    const paintFilteredGrid = () => {
      const visible = filterItemsForMyList(loadedItems);
      visibleCount = visible.length;
      grid.className = 'poster-grid';
      grid.innerHTML = visible.length
        ? visible.map(renderPosterCard).join('')
        : `<div class="empty-msg">No anime matched these filters.</div>`;
      bindCardClicks(grid, onCardListChanged);
      countEl.textContent = `${visibleCount} shown`;
      saveBrowseSnap();
      if (pager) pager.update();
    };

    const appendBrowseItems = (newItems) => {
      const visibleNew = filterItemsForMyList(newItems);
      if (visibleNew.length) {
        const emptyEl = grid.querySelector('.empty-msg');
        if (emptyEl) emptyEl.remove();
        grid.className = 'poster-grid';
        appendHTMLFragment(grid, visibleNew.map(renderPosterCard).join(''), (frag) => {
          bindCardClicks(frag, onCardListChanged);
        });
        visibleCount += visibleNew.length;
      }
      countEl.textContent = `${visibleCount} shown`;
      saveBrowseSnap();
      if (pager) pager.update();
    };

    const syncHash = () => {
      const sp = new URLSearchParams();
      if (filters.q) sp.set('q', filters.q);
      if (filters.genres.length) sp.set('genres', filters.genres.join(','));
      if (filters.tags.length) sp.set('tags', filters.tags.join(','));
      if (filters.season) sp.set('season', filters.season);
      if (filters.year) sp.set('year', filters.year);
      if (filters.format) sp.set('format', filters.format);
      if (filters.status) sp.set('status', filters.status);
      if (filters.adultOnly && state.nsfw) sp.set('adult_only', '1');
      if (filters.sort) sp.set('sort', filters.sort);
      const nextRoute = `/browse${sp.toString() ? '?' + sp.toString() : ''}`;
      setPageMeta(filters.q ? `Search: ${filters.q} · ani-web` : 'Browse · ani-web');
      replaceCurrentRouteUrl(nextRoute);
      navState.tabRoutes.browse = nextRoute;
      navState.saveTabs();
      renderActiveChips();
    };

    const updateFilterBadge = () => {
      const n = filters.genres.length + filters.tags.length + (filters.season ? 1 : 0) + (filters.year ? 1 : 0) + (filters.format ? 1 : 0) + (filters.status ? 1 : 0) + (filters.adultOnly ? 1 : 0);
      const badge = document.getElementById('bf-badge');
      if (badge) { badge.textContent = String(n); badge.hidden = n === 0; }
    };

    const runQuery = async (append = false) => {
      if (append && loadingMore) return;
      if (!append && activeQueryAbort) {
        activeQueryAbort.abort();
      }
      const reqAbort = new AbortController();
      activeQueryAbort = reqAbort;
      const onRouteAbort = () => reqAbort.abort();
      if (signal) {
        if (signal.aborted) reqAbort.abort();
        else signal.addEventListener('abort', onRouteAbort, { once: true });
      }

      const targetPage = append ? (page + 1) : 1;
      loadingMore = true;
      browseError = '';
      if (!append) {
        page = 1;
        loadedItems = [];
        hasNext = false;
        visibleCount = 0;
        grid.className = '';
        grid.innerHTML = skeletonGrid(12);
        countEl.textContent = '';
        if (pager) pager.reset();
      } else if (pager) {
        pager.update();
      }

      const qp = new URLSearchParams({
        page: String(targetPage),
        perPage: '24',
        nsfw: nsfwQuery(),
      });
      if (filters.q) qp.set('q', filters.q);
      if (filters.genres.length) qp.set('genres', filters.genres.join(','));
      if (filters.tags.length) qp.set('tags', filters.tags.join(','));
      if (filters.season) qp.set('season', filters.season);
      if (filters.year) qp.set('year', filters.year);
      if (filters.format) qp.set('format', filters.format);
      if (filters.status) qp.set('status', filters.status);
      if (filters.adultOnly && state.nsfw) qp.set('adult_only', '1');
      if (filters.sort) qp.set('sort', filters.sort);

      try {
        let res;
        if (filters.q && directAL && (directAL.isDirectEnabled() || state.anilistDirect)) {
          try {
            res = await directAL.liveSearch({
              q: filters.q,
              genres: filters.genres,
              tags: filters.tags,
              season: filters.season,
              year: filters.year,
              format: filters.format,
              status: filters.status,
              sort: filters.sort,
              page: targetPage,
              perPage: 24,
              allowNSFW: state.nsfw && state.ageSignal !== 'minor',
              adultOnly: filters.adultOnly && state.nsfw,
            }, { signal: reqAbort.signal });
          } catch (directErr) {
            if (directErr && directErr.name === 'AbortError') throw directErr;
            res = await apiFetch(`/api/browse?${qp.toString()}`, { signal: reqAbort.signal });
          }
        } else {
          res = await apiFetch(`/api/browse?${qp.toString()}`, { signal: reqAbort.signal });
        }
        if (reqAbort.signal.aborted || activeQueryAbort !== reqAbort) return;
        const items = res.results || [];
        page = targetPage;
        hasNext = Boolean(res.has_next_page);
        browseError = '';
        if (append) {
          loadedItems = loadedItems.concat(items);
          appendBrowseItems(items);
        } else {
          loadedItems = items;
          paintFilteredGrid();
        }
      } catch (err) {
        if (err.name !== 'AbortError' && activeQueryAbort === reqAbort) {
          if (!append) {
            grid.className = '';
            grid.innerHTML = `
              <div class="empty-msg">
                <p>Could not load catalog: ${esc(err.message)}</p>
                <button type="button" class="btn btn-secondary btn-sm empty-msg-actions" id="browse-retry-btn">Retry</button>
              </div>
            `;
            const retryBtn = document.getElementById('browse-retry-btn');
            if (retryBtn) retryBtn.addEventListener('click', () => runQuery(false));
          } else {
            browseError = err.message || 'Request failed';
          }
        }
      } finally {
        if (signal) signal.removeEventListener('abort', onRouteAbort);
        if (activeQueryAbort === reqAbort) {
          activeQueryAbort = null;
          loadingMore = false;
          if (pager) pager.update();
        }
      }
    };

    pager = createInfinitePager(moreWrap, {
      loadMore: () => runQuery(true),
      getStatus: () => ({
        hasMore: hasNext,
        loading: loadingMore,
        error: browseError,
        shown: visibleCount,
        total: 0,
        minForEndNote: 25,
      }),
    });

    genrePicker = createMultiPicker({
      prefix: 'bf-genres',
      title: 'Genres',
      nounPlural: 'genres',
      getOptions: () => genreOptions,
      getSelected: () => filters.genres,
      setSelected: (next) => { filters.genres = next; },
      onOpen: () => { if (tagPicker) tagPicker.close({ fromPopstate: true }); },
    });

    tagPicker = createMultiPicker({
      prefix: 'bf-tags',
      title: 'Tags',
      nounPlural: 'tags',
      getOptions: () => allTags,
      getSelected: () => filters.tags,
      setSelected: (next) => { filters.tags = next; },
      getLoading: () => tagsLoading,
      onOpen: () => { if (genrePicker) genrePicker.close({ fromPopstate: true }); },
    });

    state.closeActivePickers = (opts) => {
      if (genrePicker) genrePicker.close(opts);
      if (tagPicker) tagPicker.close(opts);
    };

    let debounceTimer = null;
    const applyQuery = (rawVal, immediate = false, source = 'local') => {
      const nextQ = String(rawVal || '').trim();
      if (source !== 'local' && qInputEl && qInputEl.value !== rawVal) {
        qInputEl.value = rawVal;
      }
      if (source !== 'global' && searchInput.value !== rawVal) {
        searchInput.value = rawVal;
      }
      filters.q = nextQ;
      syncSortOptions();
      clearTimeout(debounceTimer);
      if (immediate) {
        syncHash();
        runQuery(false);
      } else {
        debounceTimer = setTimeout(() => {
          syncHash();
          runQuery(false);
        }, 320);
      }
    };

    state.onGlobalSearch = (q) => applyQuery(q, true, 'global');
    state.onGlobalSearchInput = (raw) => applyQuery(raw, false, 'global');
    state.onSaveViewState = saveBrowseSnap;
    state.onListsChanged = () => {
      if (document.getElementById('browse-grid')) paintFilteredGrid();
    };
    state.viewCleanups.push(() => {
      clearTimeout(debounceTimer);
      if (activeQueryAbort) activeQueryAbort.abort();
      state.closeActivePickers = null;
    });

    if (qInputEl) {
      qInputEl.addEventListener('input', (e) => applyQuery(e.target.value, false, 'local'));
      qInputEl.addEventListener('keydown', (e) => {
        if (e.key === 'Enter') {
          e.preventDefault();
          applyQuery(qInputEl.value, true, 'local');
        }
      });
    }
    ['season', 'year', 'format', 'status', 'sort'].forEach((key) => {
      document.getElementById(`bf-${key}`).addEventListener('change', (e) => {
        clearTimeout(debounceTimer);
        filters[key] = e.target.value;
        if (key === 'sort') userPickedSort = true;
        updateFilterBadge();
        syncHash();
        runQuery(false);
      });
    });
    if (adultOnlyBtn) {
      adultOnlyBtn.addEventListener('click', () => {
        clearTimeout(debounceTimer);
        filters.adultOnly = !filters.adultOnly;
        adultOnlyBtn.setAttribute('aria-pressed', String(filters.adultOnly));
        updateFilterBadge();
        syncHash();
        runQuery(false);
      });
    }
    document.querySelectorAll('[data-al-filter]').forEach((btn) => {
      btn.addEventListener('click', () => {
        myListMode = btn.getAttribute('data-al-filter');
        document.querySelectorAll('[data-al-filter]').forEach((b) => b.classList.toggle('is-active', b === btn));
        paintFilteredGrid();
      });
    });

    genrePicker.syncTrigger();
    tagPicker.syncTrigger();
    syncSortOptions();
    updateFilterBadge();
    renderActiveChips();
    genrePicker.renderList();
    tagPicker.renderList();

    const onPickerDocClick = (e) => {
      if (genrePicker.root && !genrePicker.root.contains(e.target)) genrePicker.close();
      if (tagPicker.root && !tagPicker.root.contains(e.target)) tagPicker.close();
    };
    if (pickerBackdrop) {
      pickerBackdrop.addEventListener('click', () => {
        genrePicker.close();
        tagPicker.close();
      });
    }
    document.addEventListener('click', onPickerDocClick);
    state.viewCleanups.push(() => document.removeEventListener('click', onPickerDocClick));

    const tagsCacheKey = `tags:${nsfwQuery()}`;
    const cachedTags = getCachedView(tagsCacheKey);
    if (cachedTags) {
      allTags = cachedTags;
      tagsLoading = false;
      tagPicker.renderList();
    } else {
      apiFetch(`/api/tags?nsfw=${nsfwQuery()}`, { signal })
        .then((res) => {
          allTags = res.tags || [];
          tagsLoading = false;
          setCachedView(tagsCacheKey, allTags, 3600000);
          tagPicker.renderList();
        })
        .catch(() => {
          tagsLoading = false;
          tagPicker.renderList();
        });
    }

    const bfToggle = document.getElementById('bf-toggle');
    if (bfToggle) {
      bfToggle.addEventListener('click', () => {
        const box = document.getElementById('bf-box');
        if (box) {
          const open = box.classList.toggle('is-open');
          bfToggle.setAttribute('aria-expanded', String(open));
          saveBrowseSnap();
        }
      });
    }
    document.getElementById('bf-reset').addEventListener('click', () => {
      clearTimeout(debounceTimer);
      filters.q = '';
      filters.genres = [];
      filters.tags = [];
      filters.season = '';
      filters.year = '';
      filters.format = '';
      filters.status = '';
      filters.adultOnly = false;
      filters.sort = 'TRENDING_DESC';
      userPickedSort = false;
      myListMode = 'all';
      if (qInputEl) qInputEl.value = '';
      if (adultOnlyBtn) adultOnlyBtn.setAttribute('aria-pressed', 'false');
      searchInput.value = '';
      ['season', 'year', 'format', 'status'].forEach((k) => {
        const el = document.getElementById(`bf-${k}`);
        if (el) el.value = '';
      });
      document.querySelectorAll('[data-al-filter]').forEach((b) => {
        b.classList.toggle('is-active', b.getAttribute('data-al-filter') === 'all');
      });
      genrePicker.resetSearch();
      tagPicker.resetSearch();
      genrePicker.syncTrigger();
      tagPicker.syncTrigger();
      genrePicker.renderList();
      tagPicker.renderList();
      syncSortOptions();
      updateFilterBadge();
      syncHash();
      runQuery(false);
    });

    if (canRestore) {
      paintFilteredGrid();
      if (navOpts.isPop) {
        const targetY = Number.isFinite(navOpts.targetScrollY) ? navOpts.targetScrollY : savedSnap.scrollY;
        restoreScrollY(targetY);
      } else {
        setScrollY(0);
      }
    } else {
      setScrollY(0);
      runQuery(false);
    }
  }

  // --- View 3: Anime Detail (/anime/:showId or /anilist/:alID) ---
  async function renderAnimeDetail(showId, params, signal, anilistOnlyId = '', navOpts = {}) {
    setNavActive('');
    if (showId && isAdultShowId(showId) && (state.ageSignal === 'minor' || !state.nsfw)) {
      renderAdultContentGate({ onUnlock: () => router({ force: true }) });
      return;
    }
    const detailCacheKey = anilistOnlyId
      ? `aldetail:${anilistOnlyId}:nsfw=${nsfwQuery()}`
      : `detail:${showId}:al=${params.get('al') || ''}:nsfw=${nsfwQuery()}`;
    let data = getCachedView(detailCacheKey);
    const cancelSkeleton = data ? () => {} : showSkeletonAfter(140, skeletonDetail(), signal);

    if (!data) {
      try {
        if (anilistOnlyId) {
          const res = await apiFetch(`/api/anilist/media/${encodeURIComponent(anilistOnlyId)}`, { signal });
          data = {
            miruro_id: '',
            anilist_id: anilistOnlyId,
            episodes: [],
            episode_details: [],
            metadata: res.metadata,
            is_favourite: res.is_favourite,
            media_list_entry: res.media_list_entry,
          };
        } else {
          const qp = new URLSearchParams();
          if (params.get('al')) qp.set('anilist_id', params.get('al'));
          if (params.get('title')) qp.set('title', params.get('title'));
          data = await apiFetch(`/api/anime/${encodeURIComponent(showId)}?${qp.toString()}`, { signal });
        }
        if (data && data.metadata && !state.authenticated) {
          setCachedView(detailCacheKey, data, 120000);
        }
      } catch (err) {
        cancelSkeleton();
        if (err.name === 'AbortError') return;
        if (err.status === 403) {
          renderAdultContentGate({ forceMinor: true });
          return;
        }
        appEl.innerHTML = `<div class="page-wrap"><div class="empty-msg">Could not load anime: ${esc(err.message)}</div></div>`;
        return;
      }
    }
    cancelSkeleton();
    if (signal.aborted) return;

    const resolvedShowId = data.miruro_id || showId || '';
    const meta = data.metadata || {};
    const isAdultItem = Boolean(data.provider_adult || isAdultShowId(resolvedShowId) || meta.is_adult || meta.isAdult);
    if (isAdultItem && (state.ageSignal === 'minor' || !state.nsfw)) {
      renderAdultContentGate({ onUnlock: () => router({ force: true }) });
      return;
    }
    const alId = Number(meta.id || data.anilist_id || params.get('al') || 0);
    const title = meta.title || params.get('title') || 'Anime';
    setPageMeta(`${title} · ani-web`, meta.description || `Watch ${title} episodes on ani-web.`);
    const epDetails = (data.episode_details && data.episode_details.length)
      ? data.episode_details
      : (data.episodes || []).map((n) => ({ number: n, title: '', filler: false }));
    let entry = (alId ? state.anilistEntries.get(alId) : null) || data.media_list_entry || null;
    if (entry && alId) syncEntryIntoLocalLists(entry, meta.id ? meta : null);
    let isFav = Boolean(data.is_favourite || (alId && state.anilistFavorites.has(alId)));
    const localProgress = localStore.getHistoryEntry(alId, resolvedShowId);
    const localWatchedSet = localStore.getWatchedEpisodeSet(alId, resolvedShowId);

    const getWatchedUpTo = () => {
      const alProg = entry ? Number(entry.progress || 0) : 0;
      const alCompletedCap = entry && entry.status === 'COMPLETED'
        ? Number(meta.episodes || epDetails.length || 0)
        : 0;
      const localMax = localProgress ? Number(localProgress.max_completed_ep || 0) : 0;
      return Math.max(alProg, alCompletedCap, localMax);
    };

    const releasedEps = epDetails.filter((e) => !isEpisodeUnreleased(e, meta));
    const unreleasedCount = epDetails.length - releasedEps.length;

    const watchCta = (() => {
      if (meta.status === 'NOT_YET_RELEASED' || (epDetails.length > 0 && releasedEps.length === 0)) {
        const nextEpRef = epDetails[0] || null;
        const hint = formatEpisodeReleaseHint(nextEpRef, meta);
        return {
          ep: '',
          disabled: true,
          label: isNextAiringFuture(meta.next_airing) ? `EP ${meta.next_airing.episode} · ${hint}` : (hint === 'Upcoming' ? 'Not Yet Aired' : hint),
        };
      }
      if (!releasedEps.length) return { ep: '', disabled: false, label: '' };

      if (localProgress && localProgress.episode) {
        const localEpObj = releasedEps.find((e) => String(e.number) === String(localProgress.episode));
        const epProg = localStore.getEpisodeProgress(alId, resolvedShowId, localProgress.episode);
        const epFinished = epProg && (epProg.completed || (epProg.duration_sec > 30 && epProg.position_sec / epProg.duration_sec >= 0.85));
        if (localEpObj && !epFinished) {
          return { ep: localEpObj.number, disabled: false, label: `Resume EP ${localEpObj.number}` };
        }
      }

      const alProg = entry ? Number(entry.progress || 0) : 0;
      const localMax = localProgress ? Number(localProgress.max_completed_ep || 0) : 0;
      const highestDone = Math.max(alProg, localMax);
      if (highestDone > 0 && !(entry && entry.status === 'COMPLETED' && (!meta.episodes || alProg >= meta.episodes))) {
        const nextStr = String(highestDone + 1);
        const cand = epDetails.find((e) => String(e.number) === nextStr);
        if (cand && !isEpisodeUnreleased(cand, meta)) {
          return { ep: cand.number, disabled: false, label: `Watch EP ${cand.number}` };
        }
        if ((cand && isEpisodeUnreleased(cand, meta)) || isEpisodeNumberUnreleased(highestDone + 1, meta)) {
          const hint = formatEpisodeReleaseHint(cand, meta);
          return {
            ep: '',
            disabled: true,
            label: isNextAiringFuture(meta.next_airing) ? `Caught Up · EP ${meta.next_airing.episode} ${hint}` : 'Caught Up',
          };
        }
      }

      return { ep: releasedEps[0].number, disabled: false, label: `Watch EP ${releasedEps[0].number}` };
    })();
    const nextEpToWatch = watchCta.ep;

    const bg = safeUrl(meta.banner_url || meta.poster_url || '');
    const posterSafe = safeUrl(meta.poster_url || '');
    const accentHex = validateHexColor(meta.accent_color);
    const studios = (meta.studios || []).join(', ');
    const airingText = meta.next_airing
      ? `EP ${meta.next_airing.episode} airing in ${fmtCountdown(meta.next_airing.time_until_airing)}`
      : '';
    const hasTrailer = Boolean(meta.trailer && meta.trailer.site === 'youtube' && /^[a-zA-Z0-9_-]{6,20}$/.test(meta.trailer.id || ''));

    const detailSnapKey = normalizeRoute();
    const detailSnap = navState.detailSnapshots.get(detailSnapKey);
    const CHUNK_SIZE = 50;
    const chunkCount = Math.ceil(epDetails.length / CHUNK_SIZE);
    let activeChunk = detailSnap ? Math.max(0, Math.min(detailSnap.activeChunk || 0, Math.max(0, chunkCount - 1))) : 0;
    let epSortDesc = detailSnap ? Boolean(detailSnap.epSortDesc) : false;
    let epFilter = detailSnap ? (detailSnap.epFilter || '') : '';
    let epViewMode = localStorage.getItem('ani_web_ep_view') || 'grid';
    let activeTab = detailSnap ? (detailSnap.activeTab || 'relations') : 'relations';

    const renderEditorHTML = () => {
      if (!alId) {
        return `
          <div class="al-editor">
            <span class="al-editor-label">AniList</span>
            <span class="meta-muted">Sign in with AniList to track progress, score, notes, and favorites.</span>
          </div>
        `;
      }
      if (!state.authenticated) {
        const inLocalWl = localStore.getWatchlist().some((x) => String(x.anilist_id || '') === String(alId));
        return `
          <div class="al-editor">
            <span class="al-editor-label">My List</span>
            <button type="button" class="btn btn-sm ${inLocalWl ? 'btn-anilist' : 'btn-secondary'}" id="local-wl-btn">
              ${inLocalWl ? ICONS.check : ICONS.plus}<span>${inLocalWl ? 'In My List' : 'Save to My List'}</span>
            </button>
            <span class="meta-muted">Saved in this browser. Sign in with AniList to sync across devices.</span>
          </div>
        `;
      }
      const curStatus = entry ? entry.status : '';
      const curProg = entry ? (Number(entry.progress) || 0) : 0;
      const curScore = entry ? (Number(entry.score) || 0) : 0;
      const curRepeat = entry ? (Number(entry.repeat) || 0) : 0;
      const totalEp = Number(meta.episodes || 0) || (meta.status === 'FINISHED' ? epDetails.length : 0) || '?';
      return `
        <div class="al-editor" id="al-editor">
          <span class="al-editor-label">AniList</span>
          <select class="filter-select" id="al-status" aria-label="List status">
            <option value="">Add to List</option>
            ${Object.entries(STATUS_LABELS).map(([k, v]) => `<option value="${k}" ${curStatus === k ? 'selected' : ''}>${v}</option>`).join('')}
          </select>
          <div class="al-stepper" title="Episode progress">
            <button type="button" id="al-prog-dec" aria-label="Decrease progress">-</button>
            <span id="al-prog-val">${curProg} / ${totalEp}</span>
            <button type="button" id="al-prog-inc" aria-label="Increase progress">+</button>
          </div>
          <select class="filter-select" id="al-score" aria-label="Score" style="min-width:96px">
            <option value="0">Score</option>
            ${[10, 9.5, 9, 8.5, 8, 7.5, 7, 6.5, 6, 5.5, 5, 4, 3, 2, 1].map((sc) => `<option value="${sc}" ${Math.abs(curScore - sc) < 0.05 ? 'selected' : ''}>${sc} / 10</option>`).join('')}
          </select>
          <button type="button" class="btn btn-secondary btn-sm btn-fav ${isFav ? 'is-fav' : ''}" id="al-fav-btn">${isFav ? ICONS.heartFill : ICONS.heart}<span>${isFav ? 'Favorited' : 'Favorite'}</span></button>
          <button type="button" class="btn btn-anilist btn-sm" id="al-full-edit">${ICONS.edit}<span>${curRepeat > 0 ? `Edit (${curRepeat}x)` : 'Notes & Edit'}</span></button>
          ${entry && entry.id ? `<button type="button" class="wl-del-btn" id="al-del-btn" title="Remove from AniList" aria-label="Remove from AniList">${ICONS.trash}</button>` : ''}
          ${entry && entry.notes ? `<div class="al-note-preview" title="${esc(entry.notes)}">Note: ${esc(entry.notes)}</div>` : ''}
        </div>
      `;
    };

    const visibleRelations = (meta.relations || []).filter(isVisibleUnderNsfw);
    const visibleRecs = (meta.recommendations || []).filter(isVisibleUnderNsfw);
    const bgCss = safeCssUrl(bg);

    appEl.innerHTML = `
      <div>
        <section class="detail-hero" style="${bgCss ? `background-image:url('${bgCss}');` : ''}${accentHex ? `--anime-accent:${accentHex}` : ''}">
          <div class="hero-scrim"></div>
          <div class="detail-hero-inner">
            ${posterSafe ? `<img class="detail-poster lazy-img" src="${esc(posterSafe)}" alt="${esc(title)}">` : '<div class="detail-poster"></div>'}
            <div class="detail-info">
              <h1 class="detail-title">${esc(title)}</h1>
              ${meta.native_title ? `<div class="detail-native">${esc(meta.native_title)}</div>` : ''}
              <div class="detail-meta-row">
                ${meta.average_score ? `<span class="meta-pill is-accent">${esc(meta.average_score)}% Score</span>` : ''}
                ${airingText ? `<span class="meta-pill is-teal">${esc(airingText)}</span>` : ''}
                <span class="detail-meta-text">${esc([formatMediaFormat(meta.format), formatMediaStatus(meta.status), meta.episodes ? `${meta.episodes} EP` : '', meta.duration ? `${meta.duration} min` : '', studios].filter(Boolean).join(' · '))}</span>
              </div>
              <div class="chip-row">
                ${(meta.genres || []).map((g) => `<a class="chip" href="/browse?genres=${encodeURIComponent(g)}">${esc(g)}</a>`).join('')}
              </div>
              ${meta.description ? `<p class="detail-desc">${esc(meta.description)}</p>` : ''}
              <div class="hero-actions">
                ${watchCta.disabled ? `<button type="button" class="btn btn-secondary is-upcoming" disabled aria-disabled="true">${ICONS.play}<span>${esc(watchCta.label)}</span></button>` : ''}
                ${nextEpToWatch && resolvedShowId && !watchCta.disabled ? `<button type="button" class="btn btn-primary" id="detail-watch-btn">${ICONS.play}<span>${esc(watchCta.label)}</span></button>` : ''}
                ${!resolvedShowId && meta.status !== 'NOT_YET_RELEASED' ? `<button type="button" class="btn btn-primary" id="detail-resolve-btn">${ICONS.play}<span>Find Streams</span></button>` : ''}
                ${resolvedShowId && !epDetails.length && meta.status !== 'NOT_YET_RELEASED' ? `<button type="button" class="btn btn-primary" id="detail-resolve-btn">${ICONS.play}<span>Try another source</span></button>` : ''}
                ${hasTrailer ? `<button type="button" class="btn btn-secondary" id="detail-trailer-btn">${ICONS.film}<span>Trailer</span></button>` : ''}
                ${alId ? `<a class="btn btn-secondary" href="https://anilist.co/anime/${alId}" target="_blank" rel="noopener">${ICONS.external}<span>AniList</span></a>` : ''}
              </div>
              <div id="al-editor-host">${renderEditorHTML()}</div>
            </div>
          </div>
        </section>

        <div class="page-wrap">
          ${resolvedShowId && !epDetails.length ? `
            <div class="empty-msg" style="margin-bottom:20px">No episodes found on ${esc(data.provider_name || data.provider_id || 'this source')}. Try another source or search again.</div>
          ` : ''}
          ${epDetails.length ? `
            <section class="section">
              <div class="section-head">
                <h2 class="section-title">${unreleasedCount > 0 ? `Episodes (${releasedEps.length} aired · ${unreleasedCount} upcoming)` : `Episodes (${epDetails.length})`}</h2>
                <div class="filter-row">
                  <input type="search" class="filter-input" id="ep-filter" placeholder="Filter episode..." aria-label="Filter episodes" value="${esc(epFilter)}" style="height:34px;max-width:180px">
                  <button type="button" class="btn btn-secondary btn-sm" id="ep-sort-btn">${epSortDesc ? 'Sort: Desc' : 'Sort: Asc'}</button>
                  <div class="ep-view-toggle" role="group" aria-label="Episode layout">
                    <button type="button" class="${epViewMode === 'grid' ? 'is-active' : ''}" data-ep-view="grid" title="Grid view" aria-label="Grid view">${ICONS.grid}</button>
                    <button type="button" class="${epViewMode === 'list' ? 'is-active' : ''}" data-ep-view="list" title="List view" aria-label="List view">${ICONS.list}</button>
                  </div>
                </div>
              </div>
              ${chunkCount > 1 ? `<div class="ep-chunks" id="ep-chunks"></div>` : ''}
              <div id="ep-grid"></div>
            </section>
          ` : ''}

          <div class="tabs-bar" id="detail-tabs">
            <button type="button" class="tab-btn ${activeTab === 'relations' ? 'is-active' : ''}" data-dtab="relations">Relations <span class="tab-count">${visibleRelations.length}</span></button>
            <button type="button" class="tab-btn ${activeTab === 'recommendations' ? 'is-active' : ''}" data-dtab="recommendations">Recommendations <span class="tab-count">${visibleRecs.length}</span></button>
            <button type="button" class="tab-btn ${activeTab === 'characters' ? 'is-active' : ''}" data-dtab="characters">Characters & VA <span class="tab-count">${(meta.characters || []).length}</span></button>
          </div>
          <div id="detail-tab-panel"></div>
        </div>
      </div>
    `;

    bindLazyImages(appEl);

    const syncChunkTabs = () => {
      const chunksEl = document.getElementById('ep-chunks');
      if (!chunksEl) return;
      chunksEl.hidden = Boolean(epFilter);
      if (epFilter) return;
      const ordered = epSortDesc ? epDetails.slice().reverse() : epDetails;
      chunksEl.innerHTML = Array.from({ length: chunkCount }, (_, i) => {
        const slice = ordered.slice(i * CHUNK_SIZE, (i + 1) * CHUNK_SIZE);
        const firstEp = slice[0] ? slice[0].number : (i * CHUNK_SIZE + 1);
        const lastEp = slice[slice.length - 1] ? slice[slice.length - 1].number : Math.min(epDetails.length, (i + 1) * CHUNK_SIZE);
        const label = firstEp === lastEp ? String(firstEp) : `${firstEp}-${lastEp}`;
        return `<button type="button" class="ep-chunk-btn ${i === activeChunk ? 'is-active' : ''}" data-chunk="${i}">${esc(label)}</button>`;
      }).join('');
      chunksEl.querySelectorAll('[data-chunk]').forEach((btn) => {
        btn.addEventListener('click', () => {
          activeChunk = Number(btn.getAttribute('data-chunk'));
          chunksEl.querySelectorAll('.ep-chunk-btn').forEach((b) => b.classList.toggle('is-active', b === btn));
          paintEpisodes();
        });
      });
    };

    const paintEpisodes = () => {
      syncChunkTabs();
      const grid = document.getElementById('ep-grid');
      if (!grid) return;
      const watchedUpTo = getWatchedUpTo();
      let list = epDetails.slice();
      if (epFilter) {
        const f = epFilter.toLowerCase();
        list = list.filter((e) => String(e.number).toLowerCase().includes(f) || (e.title || '').toLowerCase().includes(f));
      } else if (chunkCount > 1 && !epSortDesc) {
        list = list.slice(activeChunk * CHUNK_SIZE, (activeChunk + 1) * CHUNK_SIZE);
      } else if (chunkCount > 1 && epSortDesc) {
        list = list.slice().reverse().slice(activeChunk * CHUNK_SIZE, (activeChunk + 1) * CHUNK_SIZE);
      }
      if (epSortDesc && (epFilter || chunkCount <= 1)) list.reverse();

      const curWatchedSet = localStore.getWatchedEpisodeSet(alId, resolvedShowId);
      grid.className = epViewMode === 'list' ? 'episode-list' : 'episode-grid';
      grid.innerHTML = list.map((ep) => {
        const unreleased = isEpisodeUnreleased(ep, meta);
        const num = Number(ep.number);
        const watched = !unreleased && Number.isFinite(num) && num > 0 && (num <= watchedUpTo || curWatchedSet.has(num));
        const epProg = (!unreleased && !watched) ? localStore.getEpisodeProgress(alId, resolvedShowId, ep.number) : null;
        const pct = epProg && epProg.duration_sec > 30 && epProg.position_sec > 10
          ? Math.min(100, Math.round((epProg.position_sec / epProg.duration_sec) * 100))
          : 0;
        const progBar = pct > 0 ? `<span class="ep-prog-bar"><span style="width:${pct}%"></span></span>` : '';
        if (unreleased) {
          const hintLong = formatEpisodeReleaseHint(ep, meta);
          const hintShort = formatEpisodeReleaseHint(ep, meta, { short: true });
          const epTitleText = `EP ${ep.number} · ${hintLong}`;
          if (epViewMode === 'list') {
            return `
              <div class="ep-list-row is-unreleased" aria-disabled="true" title="${esc(epTitleText)}">
                <span style="display:flex;align-items:center;gap:10px;min-width:0">
                  <span class="sidebar-ep-num">EP ${esc(ep.number)}</span>
                  <span class="sidebar-ep-title">${esc(ep.title || `Episode ${ep.number}`)}</span>
                </span>
                <span class="ep-unreleased-tag">${esc(hintShort)}</span>
              </div>
            `;
          }
          return `
            <div class="ep-tile is-unreleased" aria-disabled="true" title="${esc(epTitleText)}">
              <span>EP ${esc(ep.number)}</span>
            </div>
          `;
        }
        const qp = new URLSearchParams();
        if (alId) qp.set('al', String(alId));
        qp.set('title', title);
        const href = `/watch/${encodeURIComponent(resolvedShowId)}/${encodeURIComponent(ep.number)}?${qp.toString()}`;
        if (epViewMode === 'list') {
          return `
            <a class="ep-list-row ${watched ? 'is-watched' : ''}" href="${href}">
              <span style="display:flex;align-items:center;gap:10px;min-width:0">
                <span class="sidebar-ep-num">EP ${esc(ep.number)}</span>
                <span class="sidebar-ep-title">${esc(ep.title || `Episode ${ep.number}`)}</span>
              </span>
              <span style="display:flex;align-items:center;gap:8px;flex-shrink:0">
                ${ep.filler ? '<span class="badge-filler">FILLER</span>' : ''}
                ${watched ? `<span class="ep-watched-check">${ICONS.check}</span>` : ''}
              </span>
              ${progBar}
            </a>
          `;
        }
        return `
          <a class="ep-tile ${watched ? 'is-watched' : ''}" href="${href}" title="${esc(ep.title || 'Episode ' + ep.number)}">
            <span>EP ${esc(ep.number)}</span>
            ${ep.filler ? '<span class="badge-filler">F</span>' : ''}
            ${watched ? `<span class="ep-watched-check">${ICONS.check}</span>` : ''}
            ${progBar}
          </a>
        `;
      }).join('');
    };

    const bindEditor = () => {
      if (!alId) return;
      const refreshEditor = () => {
        const host = document.getElementById('al-editor-host');
        if (!host) return;
        host.innerHTML = renderEditorHTML();
        bindEditor();
        paintEpisodes();
      };
      if (!state.authenticated) {
        const localBtn = document.getElementById('local-wl-btn');
        if (localBtn) {
          localBtn.addEventListener('click', () => {
            const alKey = String(alId);
            const inLocalWl = localStore.getWatchlist().some((x) => String(x.anilist_id || '') === alKey);
            if (inLocalWl) {
              localStore.removeWatchlist(alKey);
              showToast(`Removed ${title} from My List`);
            } else {
              localStore.addWatchlist({
                anilist_id: alKey,
                title,
                poster_url: posterSafe,
                is_adult: Boolean(meta.is_adult || meta.isAdult || data.provider_adult),
              });
              showToast(`Added ${title} to My List`);
            }
            refreshEditor();
          });
        }
        return;
      }
      const statusSel = document.getElementById('al-status');
      const scoreSel = document.getElementById('al-score');
      const decBtn = document.getElementById('al-prog-dec');
      const incBtn = document.getElementById('al-prog-inc');
      const favBtn = document.getElementById('al-fav-btn');
      const fullEditBtn = document.getElementById('al-full-edit');
      const delBtn = document.getElementById('al-del-btn');

      const doSave = async (patch) => {
        try {
          const updated = await saveAniListEntry(Object.assign({ media_id: alId }, patch), meta.id ? meta : null);
          if (updated) {
            entry = updated;
            refreshEditor();
            showToast(`AniList updated (${STATUS_LABELS[entry.status] || entry.status} · EP ${entry.progress})`);
          }
        } catch (err) {
          showToast(err.message, true);
        }
      };

      if (statusSel) {
        statusSel.addEventListener('change', () => {
          if (!statusSel.value) return;
          const total = Number(meta.episodes || (meta.status === 'FINISHED' ? epDetails.length : 0) || 0);
          const patch = { status: statusSel.value };
          if (statusSel.value === 'COMPLETED' && total > 0 && (!entry || (entry.progress || 0) < total)) {
            patch.progress = total;
            localStore.setEpisodeCompletedRange(alId, resolvedShowId, total, {
              title,
              poster_url: posterSafe,
              banner_url: bg,
              is_adult: Boolean(meta.is_adult || meta.isAdult || data.provider_adult),
            });
            const rec = localStore.getHistoryEntry(alId, resolvedShowId);
            if (rec) pushServerProgress(rec, { force: true }).catch(() => {});
          }
          doSave(patch);
        });
      }
      if (scoreSel) {
        scoreSel.addEventListener('change', () => {
          doSave({ score: Number(scoreSel.value), status: (entry && entry.status) || 'CURRENT' });
        });
      }
      if (decBtn) {
        decBtn.addEventListener('click', () => {
          const next = Math.max(0, (entry ? entry.progress : 0) - 1);
          doSave({ progress: next, status: (entry && entry.status) || 'CURRENT' });
        });
      }
      if (incBtn) {
        incBtn.addEventListener('click', () => {
          const next = (entry ? entry.progress : 0) + 1;
          const total = Number(meta.episodes || (meta.status === 'FINISHED' ? epDetails.length : 0) || 0);
          const nextStatus = total > 0 && next >= total ? 'COMPLETED' : ((entry && entry.status) || 'CURRENT');
          const patch = { progress: next, status: nextStatus };
          if (entry && entry.status === 'REPEATING' && nextStatus === 'COMPLETED') {
            patch.repeat = (entry.repeat || 0) + 1;
          }
          doSave(patch);
        });
      }
      if (favBtn) {
        favBtn.addEventListener('click', async () => {
          try {
            isFav = await toggleFavorite(alId);
            refreshEditor();
            showToast(isFav ? 'Added to favorites' : 'Removed from favorites');
          } catch (err) {
            showToast(err.message, true);
          }
        });
      }
      if (fullEditBtn) {
        fullEditBtn.addEventListener('click', () => {
          openAniListModal(Object.assign({ id: alId, title }, meta), (updated, newFav) => {
            entry = updated;
            isFav = Boolean(newFav);
            refreshEditor();
          });
        });
      }
      if (delBtn && entry && entry.id) {
        let confirmDel = false;
        let confirmResetTimer = null;
        delBtn.addEventListener('click', async () => {
          if (!confirmDel) {
            confirmDel = true;
            delBtn.textContent = 'Confirm?';
            delBtn.classList.add('is-confirming');
            clearTimeout(confirmResetTimer);
            confirmResetTimer = setTimeout(() => {
              confirmDel = false;
              delBtn.innerHTML = ICONS.trash;
              delBtn.classList.remove('is-confirming');
            }, 3000);
            return;
          }
          clearTimeout(confirmResetTimer);
          delBtn.disabled = true;
          try {
            const res = await deleteAniListEntry(entry.id, alId);
            entry = null;
            refreshEditor();
            const actNote = res && res.activities_deleted > 0 ? ` (${res.activities_deleted} activity removed)` : '';
            showToast(`Removed from AniList${actNote}`);
          } catch (err) {
            delBtn.disabled = false;
            showToast(err.message, true);
          }
        });
      }
    };
    bindEditor();

    const watchBtn = document.getElementById('detail-watch-btn');
    if (watchBtn) {
      watchBtn.addEventListener('click', () => {
        const qp = new URLSearchParams();
        if (alId) qp.set('al', String(alId));
        qp.set('title', title);
        navigate(`/watch/${encodeURIComponent(resolvedShowId)}/${encodeURIComponent(nextEpToWatch)}?${qp.toString()}`);
      });
    }
    const resolveBtn = document.getElementById('detail-resolve-btn');
    if (resolveBtn) {
      resolveBtn.addEventListener('click', () => resolveAndNavigate(alId, title, '', Boolean(meta.is_adult || meta.isAdult || data.provider_adult), resolveBtn));
    }
    const trailerBtn = document.getElementById('detail-trailer-btn');
    if (trailerBtn) {
      trailerBtn.addEventListener('click', () => openTrailerModal(meta.trailer, title));
    }

    paintEpisodes();

    document.querySelectorAll('[data-ep-view]').forEach((btn) => {
      btn.addEventListener('click', () => {
        epViewMode = btn.getAttribute('data-ep-view');
        localStorage.setItem('ani_web_ep_view', epViewMode);
        document.querySelectorAll('[data-ep-view]').forEach((b) => b.classList.toggle('is-active', b === btn));
        paintEpisodes();
      });
    });

    const epFilterEl = document.getElementById('ep-filter');
    if (epFilterEl) {
      epFilterEl.addEventListener('input', (e) => { epFilter = e.target.value.trim(); paintEpisodes(); });
    }
    const epSortBtn = document.getElementById('ep-sort-btn');
    if (epSortBtn) {
      epSortBtn.addEventListener('click', () => {
        epSortDesc = !epSortDesc;
        epSortBtn.textContent = epSortDesc ? 'Sort: Desc' : 'Sort: Asc';
        paintEpisodes();
      });
    }

    const tabPanel = document.getElementById('detail-tab-panel');
    const paintTab = () => {
      if (activeTab === 'relations') {
        tabPanel.innerHTML = visibleRelations.length
          ? `<div class="poster-grid view-enter">${visibleRelations.map((r) => renderPosterCard(Object.assign({}, r, { format: (r.relation_type || r.format || '').replace(/_/g, ' ') }))).join('')}</div>`
          : `<div class="empty-msg">No related anime listed.</div>`;
        bindCardClicks(tabPanel);
      } else if (activeTab === 'recommendations') {
        tabPanel.innerHTML = visibleRecs.length
          ? `<div class="poster-grid view-enter">${visibleRecs.map(renderPosterCard).join('')}</div>`
          : `<div class="empty-msg">No recommendations available.</div>`;
        bindCardClicks(tabPanel);
      } else {
        const chars = meta.characters || [];
        tabPanel.innerHTML = chars.length
          ? `<div class="char-grid view-enter">${chars.map((c) => {
              const charImg = safeUrl(c.image_url || '');
              const vaImg = safeUrl(c.voice_actor_image || '');
              return `
              <div class="char-card">
                <div class="char-side">
                  ${charImg ? `<img class="char-img lazy-img" src="${esc(charImg)}" alt="" loading="lazy">` : ''}
                  <div>
                    <div class="char-name" title="${esc(c.name)}">${esc(c.name)}</div>
                    <div class="char-role">${esc(c.role || '')}</div>
                  </div>
                </div>
                ${c.voice_actor_name ? `
                  <div class="char-side is-right">
                    ${vaImg ? `<img class="char-img lazy-img" src="${esc(vaImg)}" alt="" loading="lazy">` : ''}
                    <div>
                      <div class="char-name" title="${esc(c.voice_actor_name)}">${esc(c.voice_actor_name)}</div>
                      <div class="char-role">Japanese VA</div>
                    </div>
                  </div>
                ` : ''}
              </div>
            `;
            }).join('')}</div>`
          : `<div class="empty-msg">No character data available.</div>`;
        bindLazyImages(tabPanel);
      }
    };
    paintTab();
    document.querySelectorAll('#detail-tabs [data-dtab]').forEach((btn) => {
      btn.addEventListener('click', () => {
        activeTab = btn.getAttribute('data-dtab');
        document.querySelectorAll('#detail-tabs .tab-btn').forEach((b) => b.classList.toggle('is-active', b === btn));
        paintTab();
      });
    });

    state.onSaveViewState = () => {
      navState.setDetailSnapshot(detailSnapKey, {
        activeChunk,
        epSortDesc,
        epFilter,
        activeTab,
        scrollY: getScrollY(),
      });
    };
    state.onSyncRefreshed = () => {
      if (alId) {
        const refreshedEntry = state.anilistEntries.get(alId);
        entry = refreshedEntry || (state.authenticated ? entry : null);
      }
      const host = document.getElementById('al-editor-host');
      if (host) {
        host.innerHTML = renderEditorHTML();
        bindEditor();
      }
      paintEpisodes();
    };
    if (state.authenticated && Date.now() - state.lastSyncPullAt > 5000) {
      pullServerProgress(true)
        .then(() => {
          if (!signal.aborted) {
            localStore.reconcileWithAniList(state.anilistEntries);
            paintEpisodes();
          }
        })
        .catch(() => {});
    }
    if (navOpts.isPop) {
      const targetY = Number.isFinite(navOpts.targetScrollY) ? navOpts.targetScrollY : ((detailSnap && detailSnap.scrollY) || 0);
      restoreScrollY(targetY);
    } else {
      setScrollY(0);
    }
  }

  // --- View 4: Watch Page (/watch/:showId/:episode) ---
  async function renderWatch(showId, episode, params, signal) {
    setNavActive('');
    let alIdStr = params.get('al') || '';
    let alId = Number(alIdStr) || 0;

    if (isAdultShowId(showId) && (state.ageSignal === 'minor' || !state.nsfw)) {
      renderAdultContentGate({ onUnlock: () => router({ force: true }) });
      return;
    }

    const detailUrl = `/api/anime/${encodeURIComponent(showId)}?anilist_id=${encodeURIComponent(alIdStr)}&title=${encodeURIComponent(params.get('title') || '')}`;
    let prefetchedDetail = null;
    if (!state.nsfw || state.ageSignal === 'minor') {
      try {
        prefetchedDetail = await apiFetch(detailUrl, { signal });
      } catch (err) {
        if (err.name === 'AbortError') return;
        if (err.status === 403) {
          renderAdultContentGate({ forceMinor: true });
          return;
        }
      }
      if (signal.aborted) return;
      if (prefetchedDetail) {
        const pMeta = prefetchedDetail.metadata || {};
        if (prefetchedDetail.provider_adult || isAdultShowId(prefetchedDetail.miruro_id) || pMeta.is_adult || pMeta.isAdult) {
          renderAdultContentGate({ onUnlock: () => router({ force: true }) });
          return;
        }
      }
    }

    const initTitle = (prefetchedDetail && prefetchedDetail.metadata && prefetchedDetail.metadata.title) || params.get('title') || 'Watching';
    setPageMeta(`${initTitle} · Episode ${episode} · ani-web`, `Watch ${initTitle} Episode ${episode} on ani-web.`);

    appEl.innerHTML = `
      <div class="watch-layout ${state.theaterMode ? 'is-theater' : ''}" id="watch-layout">
        <div class="watch-main">
          <div class="theater-stage" id="player-host"></div>
          <div class="aniskip-submit-bar" id="w-aniskip-submit" hidden></div>
          <div class="watch-bar">
            <div class="watch-header">
              <div class="watch-title-block">
                <h1 class="watch-heading">
                  <a class="watch-series-link" id="watch-back-link" href="/anime/${encodeURIComponent(showId)}?al=${encodeURIComponent(alIdStr)}&title=${encodeURIComponent(initTitle)}">${esc(initTitle)}</a>
                </h1>
                <div class="watch-ep-sub" id="w-ep-sub">${esc(fmtEpSubtitle(episode, '', initTitle))}</div>
              </div>
              <div class="watch-nav-cluster">
                <div class="watch-seg-group">
                  <button type="button" class="watch-pill-btn" id="w-prev" disabled aria-disabled="true">${ICONS.chevLeft}<span>Prev</span></button>
                  <button type="button" class="watch-pill-btn" id="w-next" disabled aria-disabled="true"><span>Next</span>${ICONS.chevRight}</button>
                </div>
                <button type="button" class="watch-pill-btn watch-mode-pill" id="w-mode-btn" title="Switch audio track">${state.mode.toUpperCase()}</button>
                <button type="button" class="watch-pill-btn" id="w-server-btn" data-player-menu-trigger="server" title="Choose stream server">
                  ${ICONS.server}
                  <span id="w-server-label">Server</span>
                </button>
                <button type="button" class="toggle-chip" id="w-autonext" aria-pressed="${state.autoNext}"><span class="toggle-dot"></span>Auto-Next</button>
                <div class="autoskip-wrap" id="w-autoskip-wrap">
                  <div class="autoskip-split ${state.autoSkip ? 'is-active' : ''}" id="w-autoskip-split">
                    <button type="button" class="toggle-chip autoskip-main" id="w-autoskip" aria-pressed="${state.autoSkip}"><span class="toggle-dot"></span>Auto-Skip</button>
                    <button type="button" class="autoskip-gear" id="w-autoskip-settings" title="AniSkip settings &amp; submit" aria-label="AniSkip settings" aria-expanded="false" aria-haspopup="dialog">${ICONS.gear}</button>
                  </div>
                </div>
                <div class="watch-icon-tools">
                  <button type="button" class="watch-tool-btn" id="w-shot" title="Save frame screenshot" aria-label="Screenshot">${ICONS.camera}</button>
                  <button type="button" class="watch-tool-btn" id="w-shortcuts" title="Keyboard shortcuts (?)" aria-label="Keyboard shortcuts">${ICONS.kbd}</button>
                </div>
              </div>
            </div>
            <div id="w-al-host"></div>
          </div>
        </div>
        <aside class="watch-sidebar">
          <div class="sidebar-head">
            <span>Episodes</span>
            <input type="search" class="sidebar-search" id="w-ep-search" placeholder="Find episode..." hidden aria-label="Filter episodes">
          </div>
          <div class="sidebar-eps" id="w-ep-list">${skeletonSidebarEps()}</div>
        </aside>
      </div>
    `;
    setScrollY(0);
    requestAnimationFrame(() => setScrollY(0));

    let episodes = [];
    let currentStreams = [];
    let currentStreamIdx = 0;
    let detailMeta = null;
    let providerAdult = isAdultShowId(showId);
    let anilistSynced = false;
    const initProg = localStore.getEpisodeProgress(alIdStr || alId, showId, episode);
    let resumeSec = initProg && initProg.position_sec > 5 && (!initProg.completed || (initProg.duration_sec > 30 && initProg.position_sec < initProg.duration_sec - 10))
      ? Number(initProg.position_sec)
      : 0;

    const watchLayout = document.getElementById('watch-layout');
    const alHost = document.getElementById('w-al-host');

    const paintWatchAniListStrip = () => {
      if (!alHost) return;
      if (!alId) {
        alHost.innerHTML = '';
        return;
      }
      if (!state.authenticated) {
        if (!state.authConfigured) {
          alHost.innerHTML = '';
          return;
        }
        alHost.innerHTML = `
          <div class="watch-tracker is-guest">
            <div class="watch-tracker-brand">
              <span class="watch-tracker-brand-label">AniList</span>
              <span class="watch-tracker-guest-msg">Sign in to AniList to sync episodes automatically</span>
            </div>
            <button type="button" class="btn btn-anilist btn-sm" id="w-al-login">Sign In</button>
          </div>
        `;
        const loginBtn = alHost.querySelector('#w-al-login');
        if (loginBtn) loginBtn.addEventListener('click', startAniListLogin);
        return;
      }

      const entry = state.anilistEntries.get(alId);
      const isFav = state.anilistFavorites.has(alId);
      const totalNum = Number((detailMeta && detailMeta.episodes) || (detailMeta && detailMeta.status === 'FINISHED' ? episodes.length : 0) || 0);
      const totalLabel = totalNum > 0 ? String(totalNum) : '?';
      const prog = entry ? (entry.progress || 0) : 0;
      const pct = totalNum > 0 ? Math.min(100, Math.round((prog / totalNum) * 100)) : (prog > 0 ? 100 : 0);
      const statusKey = entry ? entry.status : '';
      const epNum = Math.floor(Number(episode));
      const isCurrentEpSynced = anilistSynced || (Number.isFinite(epNum) && epNum > 0 && prog >= epNum);

      alHost.innerHTML = `
        <div class="watch-tracker">
          <div class="watch-tracker-left">
            <span class="watch-tracker-brand-label">AniList</span>
            <select class="watch-tracker-select" id="w-al-status" aria-label="AniList status">
              <option value="">Not on List</option>
              ${Object.entries(STATUS_LABELS).map(([k, lbl]) => `<option value="${k}" ${statusKey === k ? 'selected' : ''}>${lbl}</option>`).join('')}
            </select>
            ${isCurrentEpSynced ? `<span class="watch-tracker-synced">${ICONS.check}<span>Synced</span></span>` : ''}
          </div>
          <div class="watch-tracker-mid">
            <div class="watch-tracker-prog-bar" aria-hidden="true">
              <div class="watch-tracker-prog-fill" style="width:${pct}%"></div>
            </div>
            <span class="watch-tracker-count">${prog} / ${totalLabel}</span>
            <div class="watch-tracker-steppers">
              <button type="button" class="watch-step-btn" id="w-al-dec" title="Decrease progress" aria-label="Decrease progress" ${prog <= 0 ? 'disabled' : ''}>-</button>
              <button type="button" class="watch-step-btn" id="w-al-inc" title="Increase progress" aria-label="Increase progress">+</button>
            </div>
          </div>
          <div class="watch-tracker-actions">
            <button type="button" class="btn btn-secondary btn-sm btn-icon btn-fav ${isFav ? 'is-fav' : ''}" id="w-al-fav" title="Toggle Favorite" aria-label="Toggle Favorite">${isFav ? ICONS.heartFill : ICONS.heart}</button>
            <button type="button" class="btn btn-secondary btn-sm" id="w-al-edit">${ICONS.edit}<span>Edit</span></button>
          </div>
        </div>
      `;

      const statusSel = alHost.querySelector('#w-al-status');
      if (statusSel) {
        statusSel.addEventListener('change', async () => {
          if (!statusSel.value) return;
          try {
            const patch = { media_id: alId, status: statusSel.value };
            if (statusSel.value === 'COMPLETED' && totalNum > 0 && prog < totalNum) {
              patch.progress = totalNum;
              localStore.setEpisodeCompletedRange(alId, showId, totalNum, {
                title: (detailMeta && detailMeta.title) || initTitle,
                poster_url: safeUrl((detailMeta && detailMeta.poster_url) || ''),
                banner_url: safeUrl((detailMeta && detailMeta.banner_url) || ''),
                is_adult: providerAdult,
              });
              const rec = localStore.getHistoryEntry(alId, showId);
              if (rec) pushServerProgress(rec, { force: true }).catch(() => {});
            }
            await saveAniListEntry(patch, detailMeta);
            paintWatchAniListStrip();
            paintSidebar((document.getElementById('w-ep-search') || {}).value || '');
            showToast(`AniList status: ${STATUS_LABELS[statusSel.value] || statusSel.value}`);
          } catch (err) {
            showToast(err.message, true);
          }
        });
      }
      const decBtn = alHost.querySelector('#w-al-dec');
      if (decBtn) {
        decBtn.addEventListener('click', async () => {
          const next = Math.max(0, prog - 1);
          try {
            await saveAniListEntry({ media_id: alId, progress: next, status: statusKey || 'CURRENT' }, detailMeta);
            anilistSynced = false;
            paintWatchAniListStrip();
            paintSidebar((document.getElementById('w-ep-search') || {}).value || '');
          } catch (err) {
            showToast(err.message, true);
          }
        });
      }
      const incBtn = alHost.querySelector('#w-al-inc');
      if (incBtn) {
        incBtn.addEventListener('click', async () => {
          const next = prog + 1;
          const nextStatus = totalNum > 0 && next >= totalNum ? 'COMPLETED' : (statusKey || 'CURRENT');
          const patch = { media_id: alId, progress: next, status: nextStatus };
          if (statusKey === 'REPEATING' && nextStatus === 'COMPLETED') {
            patch.repeat = ((entry && entry.repeat) || 0) + 1;
          }
          try {
            await saveAniListEntry(patch, detailMeta);
            paintWatchAniListStrip();
            paintSidebar((document.getElementById('w-ep-search') || {}).value || '');
            showToast(`AniList progress: ${next}/${totalLabel}`);
          } catch (err) {
            showToast(err.message, true);
          }
        });
      }
      const favBtn = alHost.querySelector('#w-al-fav');
      if (favBtn) {
        favBtn.addEventListener('click', async () => {
          try {
            const nowFav = await toggleFavorite(alId);
            showToast(nowFav ? 'Added to favorites' : 'Removed from favorites');
            paintWatchAniListStrip();
          } catch (err) {
            showToast(err.message, true);
          }
        });
      }
      const editBtn = alHost.querySelector('#w-al-edit');
      if (editBtn) {
        editBtn.addEventListener('click', () => {
          openAniListModal(Object.assign({ id: alId, title: (detailMeta && detailMeta.title) || initTitle }, detailMeta || {}), () => {
            paintWatchAniListStrip();
            paintSidebar((document.getElementById('w-ep-search') || {}).value || '');
          });
        });
      }
    };

    const getAdjacentPlayableEpisode = (delta) => {
      const idx = episodes.findIndex((e) => String(e.number) === String(episode));
      if (idx < 0) return null;
      const target = episodes[idx + delta];
      if (!target || isEpisodeUnreleased(target, detailMeta)) return null;
      return target;
    };

    const navEpisode = (delta, navOpts = {}) => {
      if (navOpts.fromAutoNext && isSwitchingEp) return;
      const target = getAdjacentPlayableEpisode(delta);
      if (!target) {
        if (delta > 0) {
          const idx = episodes.findIndex((e) => String(e.number) === String(episode));
          const rawNext = idx >= 0 ? episodes[idx + 1] : null;
          if (rawNext && isEpisodeUnreleased(rawNext, detailMeta)) {
            showToast(`Episode ${rawNext.number} ${formatEpisodeReleaseHint(rawNext, detailMeta)}`, false);
          }
        }
        return;
      }
      const qp = new URLSearchParams();
      if (alIdStr) qp.set('al', alIdStr);
      qp.set('title', (detailMeta && detailMeta.title) || initTitle);
      navigate(`/watch/${encodeURIComponent(showId)}/${encodeURIComponent(target.number)}?${qp.toString()}`);
    };

    const paintSidebar = (query = '') => {
      const epListEl = document.getElementById('w-ep-list');
      if (!epListEl) return;
      const entry = alId ? state.anilistEntries.get(alId) : null;
      const alProg = entry ? Number(entry.progress || 0) : 0;
      const alCompCap = entry && entry.status === 'COMPLETED'
        ? Number((detailMeta && detailMeta.episodes) || episodes.length || 0)
        : 0;
      const watchedUpTo = Math.max(alProg, alCompCap);
      const localWatched = localStore.getWatchedEpisodeSet(alIdStr || alId, showId);
      const q = query.trim().toLowerCase();
      const filtered = q
        ? episodes.filter((e) => String(e.number).toLowerCase().includes(q) || (e.title || '').toLowerCase().includes(q))
        : episodes;
      const qp = new URLSearchParams();
      if (alIdStr) qp.set('al', alIdStr);
      qp.set('title', (detailMeta && detailMeta.title) || initTitle);

      epListEl.innerHTML = filtered.length ? filtered.map((ep) => {
        const unreleased = isEpisodeUnreleased(ep, detailMeta);
        if (unreleased) {
          const hintLong = formatEpisodeReleaseHint(ep, detailMeta);
          const hintShort = formatEpisodeReleaseHint(ep, detailMeta, { short: true });
          return `
            <div class="sidebar-ep is-unreleased" aria-disabled="true" title="${esc(`EP ${ep.number} · ${hintLong}`)}">
              <span class="sidebar-ep-num">EP ${esc(ep.number)}</span>
              <span class="sidebar-ep-title">${esc(ep.title || `Episode ${ep.number}`)}</span>
              <span class="ep-unreleased-tag">${esc(hintShort)}</span>
            </div>
          `;
        }
        const active = String(ep.number) === String(episode);
        const epNum = Math.floor(Number(ep.number));
        const watched = Number.isFinite(epNum) && epNum > 0 && (epNum <= watchedUpTo || localWatched.has(epNum));
        const epProg = !watched ? localStore.getEpisodeProgress(alIdStr || alId, showId, ep.number) : null;
        const pct = epProg && epProg.duration_sec > 30 && epProg.position_sec > 10
          ? Math.min(100, Math.round((epProg.position_sec / epProg.duration_sec) * 100))
          : 0;
        const progBar = pct > 0 ? `<span class="ep-prog-bar"><span style="width:${pct}%"></span></span>` : '';
        return `
          <a class="sidebar-ep ${active ? 'is-active' : ''} ${watched ? 'is-watched' : ''}" href="/watch/${encodeURIComponent(showId)}/${encodeURIComponent(ep.number)}?${qp.toString()}">
            <span class="sidebar-ep-num">EP ${esc(ep.number)}</span>
            <span class="sidebar-ep-title">${esc(ep.title || '')}${ep.filler ? ' <span class="badge-filler">FILLER</span>' : ''}</span>
            ${watched ? `<span class="sidebar-ep-check">${ICONS.check}</span>` : ''}
            ${progBar}
          </a>
        `;
      }).join('') : '<div class="empty-msg">No matching episodes.</div>';

      if (!q && epListEl.scrollHeight > epListEl.clientHeight) {
        const activeEl = epListEl.querySelector('.is-active');
        if (activeEl) {
          const targetTop = activeEl.offsetTop - Math.max(0, (epListEl.clientHeight - activeEl.offsetHeight) / 2);
          epListEl.scrollTo({ top: Math.max(0, targetTop), behavior: 'auto' });
        }
      }
    };

    const triggerAniListSync = async (manual = false) => {
      if (!state.authenticated || !alId) return;
      const epNum = Math.floor(Number(episode));
      if (!Number.isFinite(epNum) || epNum <= 0) return;
      const existing = state.anilistEntries.get(alId);
      if (!manual && existing && existing.progress >= epNum) {
        anilistSynced = true;
        localStore.markSyncedToAniList(alId, epNum);
        paintWatchAniListStrip();
        return;
      }
      anilistSynced = true;
      try {
        const totalEps = detailMeta ? Number(detailMeta.episodes || 0) : 0;
        const prevStatus = existing ? existing.status : '';
        let status = totalEps > 0 && epNum >= totalEps
          ? 'COMPLETED'
          : (prevStatus === 'REPEATING' ? 'REPEATING' : 'CURRENT');
        const patch = { media_id: alId, progress: epNum, status };
        if (prevStatus === 'REPEATING' && status === 'COMPLETED') {
          patch.repeat = (existing.repeat || 0) + 1;
        }
        await saveAniListEntry(patch, detailMeta);
        localStore.markSyncedToAniList(alId, epNum);
        paintWatchAniListStrip();
        paintSidebar((document.getElementById('w-ep-search') || {}).value || '');
        showToast(`AniList synced: EP ${epNum}`);
      } catch (err) {
        anilistSynced = false;
        if (manual) showToast(err.message, true);
      }
    };

    const toggleTheater = () => {
      state.theaterMode = !state.theaterMode;
      localStorage.setItem('ani_web_theater', state.theaterMode ? '1' : '0');
      if (watchLayout) watchLayout.classList.toggle('is-theater', state.theaterMode);
      player.setTheaterMode(state.theaterMode);
    };

    let lastCompletedMarkedEp = '';
    let isSwitchingEp = false;
    let skipResolvedForEp = '';
    let streamFallbackSkips = [];
    const localSubmittedSkips = new Map();

    const getSkipVote = (skipId) => {
      if (!skipId || !state.aniskip || !state.aniskip.votes) return '';
      return state.aniskip.votes[String(skipId).trim().toLowerCase()] || '';
    };

    const mergeWithSubmittedSkips = (baseSegs) => {
      const base = Array.isArray(baseSegs) ? baseSegs.slice() : [];
      if (detailMalId <= 0) return base;
      const extra = localSubmittedSkips.get(`${detailMalId}:${episode}`) || [];
      if (!extra.length) return base;
      const seen = new Set(base.map((s) => `${s.skip_id || ''}:${s.type}:${Math.round(s.start_time * 1000)}`));
      for (const s of extra) {
        const k = `${s.skip_id || ''}:${s.type}:${Math.round(s.start_time * 1000)}`;
        if (!seen.has(k)) {
          seen.add(k);
          base.push(s);
        }
      }
      return base;
    };

    const handleAniSkipVote = async (seg, voteType) => {
      const client = window.AniSkipClient;
      if (!client || !seg || !seg.skip_id) {
        showToast('Cannot vote on a segment without an AniSkip ID', true);
        return;
      }
      const skipId = String(seg.skip_id).trim().toLowerCase();
      const prevVote = getSkipVote(skipId);
      if (prevVote === voteType) {
        showToast(`Already ${voteType}d this segment`);
        return;
      }
      try {
        await client.voteSkipTime(skipId, voteType);
        const nextVotes = Object.assign({}, state.aniskip.votes || {});
        nextVotes[skipId] = voteType;
        const nextStats = Object.assign({}, state.aniskip.stats || {});
        if (voteType === 'upvote') nextStats.upvoted = (nextStats.upvoted || 0) + 1;
        else nextStats.downvoted = (nextStats.downvoted || 0) + 1;
        state.aniskip = Object.assign({}, state.aniskip, { votes: nextVotes, stats: nextStats });
        persistAniSkipSettings({ syncStatsOnly: true });
        if (state.activePlayer) state.activePlayer.refreshSkipVoteStates();
        const meta = client.getTypeMeta(seg.type);
        showToast(`${voteType === 'upvote' ? 'Upvoted' : 'Downvoted'} ${meta.short} skip`);
      } catch (err) {
        showToast((err && err.message) || 'AniSkip vote failed', true);
      }
    };

    const saveCurrentWatchProgress = (curSec, durSec, meta = {}) => {
      const resolvedAlId = alIdStr || (alId ? String(alId) : '');
      const histPayload = {
        anilist_id: resolvedAlId,
        miruro_id: showId,
        title: (detailMeta && detailMeta.title) || initTitle,
        episode,
        mode: state.mode,
        position_sec: Math.floor(curSec),
        duration_sec: Number.isFinite(durSec) && durSec > 0 ? Math.floor(durSec) : 0,
        poster_url: safeUrl((detailMeta && detailMeta.poster_url) || ''),
        banner_url: safeUrl((detailMeta && detailMeta.banner_url) || ''),
        is_adult: Boolean(providerAdult || (detailMeta && (detailMeta.is_adult || detailMeta.isAdult))),
      };
      localStore.upsertHistory(histPayload);

      const isCompleted = durSec > 30 && curSec / durSec >= 0.80;
      const newlyCompleted = isCompleted && lastCompletedMarkedEp !== episode;
      if (newlyCompleted) {
        lastCompletedMarkedEp = episode;
        localStore.markEpisodeCompleted(resolvedAlId || showId, showId, episode, histPayload);
        paintSidebar((document.getElementById('w-ep-search') || {}).value || '');
      }
      if (isCompleted && !anilistSynced) {
        triggerAniListSync(false);
      }

      const fullRec = localStore.getHistoryEntry(resolvedAlId || showId, showId) || histPayload;
      pushServerProgress(fullRec, {
        force: Boolean(meta.force || newlyCompleted),
        keepalive: Boolean(meta.unloading || document.visibilityState === 'hidden'),
      }).catch(() => {});
    };

    const switchAudioMode = () => {
      const curTime = player.getCurrentTime();
      if (curTime > 3) {
        resumeSec = curTime;
        const rawDur = player.els && player.els.video ? Number(player.els.video.duration) : 0;
        const vidDur = Number.isFinite(rawDur) && rawDur > 0 ? rawDur : 0;
        saveCurrentWatchProgress(curTime, vidDur, { force: true });
      }
      setMode(state.mode === 'dub' ? 'sub' : 'dub');
      const btn = document.getElementById('w-mode-btn');
      if (btn) btn.textContent = state.mode.toUpperCase();
      abortEpFetch();
      epAbort = new AbortController();
      loadEpisodeStreams(epAbort.signal);
    };

    let epAbort = new AbortController();
    const abortEpFetch = () => {
      try { epAbort.abort(); } catch { /* ignore */ }
    };
    signal.addEventListener('abort', abortEpFetch, { once: true });
    state.viewCleanups.push(() => {
      abortEpFetch();
      state.activeWatchSession = null;
      state.onAniSkipUpdated = null;
      state.closeActivePickers = null;
    });

    const prefetchedStreams = new Map();
    const prefetchInFlight = new Set();
    let detailMalId = 0;

    const prefetchEpisodeStreams = (nextEp) => {
      if (!nextEp || !nextEp.number || signal.aborted) return;
      const cacheKey = `${nextEp.number}:${state.mode}`;
      if (prefetchedStreams.has(cacheKey) || prefetchInFlight.has(cacheKey)) return;
      prefetchInFlight.add(cacheKey);
      apiFetch(
        `/api/streams/${encodeURIComponent(showId)}/${encodeURIComponent(nextEp.number)}?mode=${encodeURIComponent(state.mode)}`,
        { signal },
      )
        .then((res) => {
          if (!signal.aborted && res && Array.isArray(res.streams) && res.streams.length) {
            prefetchedStreams.set(cacheKey, { data: res, fetchedAt: Date.now() });
          }
        })
        .catch(() => {})
        .finally(() => {
          prefetchInFlight.delete(cacheKey);
        });
    };

    const player = new AniPlayer(document.getElementById('player-host'), {
      autoNext: state.autoNext,
      autoSkip: state.autoSkip,
      aniskip: state.aniskip,
      theaterMode: state.theaterMode,
      onToggleTheater: toggleTheater,
      onPrevEpisode: () => navEpisode(-1),
      onNextEpisode: () => navEpisode(1, { fromAutoNext: true }),
      onPrefetchNext: prefetchEpisodeStreams,
      onSkipVote: handleAniSkipVote,
      getSkipVote,
      onSkipEvent: ({ savedSec }) => {
        if (!state.aniskip) return;
        const nextStats = Object.assign({}, state.aniskip.stats || {});
        nextStats.skipped = (nextStats.skipped || 0) + 1;
        nextStats.time_saved_sec = (nextStats.time_saved_sec || 0) + Math.max(0, Math.round(Number(savedSec) || 0));
        state.aniskip = Object.assign({}, state.aniskip, { stats: nextStats });
        persistAniSkipSettings({ syncStatsOnly: true });
      },
      onToggleMarkSkip: () => toggleMarkSkipSegment(),
      onCancelMarkSkip: () => cancelMarkingSkipSegment(),
      onOpenSubmitSkip: (curSec) => openSubmitSkipBar(curSec),
      onDurationKnown: (dur) => {
        if (detailMalId > 0 && skipResolvedForEp !== episode && Number.isFinite(dur) && dur > 20) {
          loadSkipForCurrentEpisode(epAbort.signal, dur);
        }
      },
      onRetryLoad: () => {
        abortEpFetch();
        epAbort = new AbortController();
        loadEpisodeStreams(epAbort.signal);
      },
      onSourceChange: (idx, st) => {
        currentStreamIdx = idx;
        const lbl = document.getElementById('w-server-label');
        if (lbl) lbl.textContent = (st && st.server) ? st.server : `Server ${idx + 1}`;
        streamFallbackSkips = normalizeStreamSkipIntervals(st && st.skip_intervals);
        if (!player.skipSegments.length && streamFallbackSkips.length) {
          player.setSkipSegments(mergeWithSubmittedSkips(streamFallbackSkips));
        }
      },
      onSubtitleChange: (pref, subOff) => {
        saveSyncedPlaybackPrefs(subOff ? { subtitle_off: true } : { subtitle_pref: pref, subtitle_off: false });
      },
      onServerPreferenceChange: (pref) => {
        if (pref && pref.server) {
          saveSyncedPlaybackPrefs({ preferred_server: pref.server, preferred_provider: pref.provider || '' });
        }
      },
      onMenuOpen: (view) => {
        if (isMobileSheetViewport()) {
          pushOverlayHistory({ type: 'player_menu', id: view || 'root' });
        }
      },
      onMenuClose: (opts) => {
        if (!(opts && opts.fromPopstate)) {
          popOverlayHistory('player_menu');
        }
      },
      onSwitchMode: switchAudioMode,
      onProgress: (curSec, durSec, meta) => {
        saveCurrentWatchProgress(curSec, durSec, meta);
      },
      onEnded: (endInfo = {}) => {
        if (lastCompletedMarkedEp !== episode) {
          lastCompletedMarkedEp = episode;
          localStore.markEpisodeCompleted(alIdStr || alId || showId, showId, episode, {
            title: (detailMeta && detailMeta.title) || initTitle,
            poster_url: safeUrl((detailMeta && detailMeta.poster_url) || ''),
            banner_url: safeUrl((detailMeta && detailMeta.banner_url) || ''),
            is_adult: Boolean(providerAdult || (detailMeta && (detailMeta.is_adult || detailMeta.isAdult))),
            mode: state.mode,
          });
          paintSidebar((document.getElementById('w-ep-search') || {}).value || '');
          const fullRec = localStore.getHistoryEntry(alIdStr || alId || showId, showId);
          if (fullRec) pushServerProgress(fullRec, { force: true }).catch(() => {});
        }
        if (!anilistSynced) triggerAniListSync(false);
        if (!state.autoNext || (endInfo && endInfo.cancelled)) return;
        const nextEp = getAdjacentPlayableEpisode(1);
        if (nextEp) {
          const shownMs = Number((endInfo && endInfo.countdownShownMs) || 0);
          const inNativeFs = Boolean(endInfo && endInfo.inNativeFullscreen);
          if (shownMs >= 1500 || inNativeFs) {
            navEpisode(1, { fromAutoNext: true });
          } else {
            player.showAutoNext(nextEp, 5);
          }
        } else {
          player.cancelAutoNext();
          const idx = episodes.findIndex((e) => String(e.number) === String(episode));
          const rawNext = idx >= 0 ? episodes[idx + 1] : null;
          if (rawNext && isEpisodeUnreleased(rawNext, detailMeta)) {
            player.showPill(`Caught up · EP ${rawNext.number} ${formatEpisodeReleaseHint(rawNext, detailMeta)}`);
          }
        }
      },
    });
    state.activePlayer = player;
    player.setHeaderInfo({ title: initTitle, episode, episodeTitle: '' });
    paintWatchAniListStrip();

    document.getElementById('w-prev').addEventListener('click', () => navEpisode(-1));
    document.getElementById('w-next').addEventListener('click', () => navEpisode(1));
    document.getElementById('w-mode-btn').addEventListener('click', () => switchAudioMode());
    const serverBtn = document.getElementById('w-server-btn');
    if (serverBtn) {
      serverBtn.addEventListener('click', (e) => {
        e.stopPropagation();
        if (player.menuView === 'server') player.closeMenus();
        else player.openMenu('server');
      });
    }
    document.getElementById('w-autonext').addEventListener('click', (e) => {
      state.autoNext = !state.autoNext;
      localStorage.setItem('ani_web_autonext', state.autoNext ? '1' : '0');
      e.currentTarget.setAttribute('aria-pressed', String(state.autoNext));
      player.setAutoNext(state.autoNext);
      showToast(`Auto-Next ${state.autoNext ? 'enabled' : 'disabled'}`);
    });
    document.getElementById('w-autoskip').addEventListener('click', (e) => {
      e.stopPropagation();
      const nextAuto = !state.autoSkip;
      if (state.aniskip) {
        state.aniskip = Object.assign({}, state.aniskip, { autoSkip: nextAuto });
      }
      persistAniSkipSettings();
      player.setAutoSkip(state.autoSkip);
    });
    document.getElementById('w-shortcuts').addEventListener('click', () => openShortcutsModal());
    document.getElementById('w-shot').addEventListener('click', () => {
      showToast(player.takeScreenshot() ? 'Screenshot saved' : 'Cannot capture frame', false);
    });

    const staleBackdrop = document.getElementById('w-aniskip-backdrop');
    if (staleBackdrop) staleBackdrop.remove();
    const stalePop = document.getElementById('w-aniskip-pop');
    if (stalePop) stalePop.remove();

    const aniskipBackdropEl = document.createElement('div');
    aniskipBackdropEl.className = 'aniskip-backdrop';
    aniskipBackdropEl.id = 'w-aniskip-backdrop';
    aniskipBackdropEl.hidden = true;

    const aniskipPopEl = document.createElement('div');
    aniskipPopEl.className = 'aniskip-popover';
    aniskipPopEl.id = 'w-aniskip-pop';
    aniskipPopEl.hidden = true;
    aniskipPopEl.setAttribute('role', 'dialog');
    aniskipPopEl.setAttribute('aria-label', 'AniSkip settings');

    document.body.appendChild(aniskipBackdropEl);
    document.body.appendChild(aniskipPopEl);

    const aniskipGearBtn = document.getElementById('w-autoskip-settings');
    const aniskipWrapEl = document.getElementById('w-autoskip-wrap');
    const submitBarEl = document.getElementById('w-aniskip-submit');
    let aniskipPopOpen = false;
    let editingSubmitterId = false;

    const getEpisodeDuration = () => {
      const vid = player.els && player.els.video;
      return vid && Number.isFinite(vid.duration) && vid.duration > 0 ? vid.duration : 0;
    };

    let draftSeq = 0;
    let draftSegments = [];
    let submitPanelOpen = false;
    let activeStep = 0.1;
    let submitHintError = '';

    const isFullscreenActive = () => Boolean(document.fullscreenElement || document.webkitFullscreenElement);

    const getSubmitHostEl = () => {
      const inPlayer = player && player.els && player.els.skipEditorHost;
      if (inPlayer && (isFullscreenActive() || !isMobileSheetViewport())) {
        return { active: inPlayer, inactive: submitBarEl };
      }
      return { active: submitBarEl, inactive: inPlayer };
    };

    const guessSkipCategory = (startSec) => {
      const dur = getEpisodeDuration();
      if (dur > 30 && startSec >= dur * 0.65) return 'ed';
      const all = (Array.isArray(player.skipSegments) ? player.skipSegments : []).concat(draftSegments);
      const hasOp = all.some((s) => s.type === 'op' || s.type === 'mixed-op');
      const hasEd = all.some((s) => s.type === 'ed' || s.type === 'mixed-ed');
      if (hasOp && !hasEd && dur > 30 && startSec >= dur * 0.4) return 'ed';
      return 'op';
    };

    const isCreatingDraft = () => {
      const last = draftSegments[draftSegments.length - 1];
      return Boolean(last && !Number.isFinite(last.end_time));
    };

    const syncDraftsToPlayer = () => {
      if (player && typeof player.setDraftSkipSegments === 'function') {
        player.setDraftSkipSegments(draftSegments);
      }
      if (player && typeof player.setSkipEditorState === 'function') {
        player.setSkipEditorState({
          creating: isCreatingDraft(),
          draftCount: draftSegments.length,
          editorOpen: submitPanelOpen,
        });
      }
    };

    const closeSubmitSkipBar = ({ clearDrafts = false } = {}) => {
      submitPanelOpen = false;
      submitHintError = '';
      if (clearDrafts) {
        draftSegments = [];
      }
      if (player && player.els && player.els.skipEditorHost) {
        player.els.skipEditorHost.hidden = true;
        player.els.skipEditorHost.innerHTML = '';
      }
      if (submitBarEl) {
        submitBarEl.hidden = true;
        submitBarEl.innerHTML = '';
      }
      syncDraftsToPlayer();
    };

    const toggleMarkSkipSegment = () => {
      const client = window.AniSkipClient;
      if (!client) return;
      if (detailMalId <= 0) {
        showToast('AniSkip submission requires a mapped MyAnimeList ID', true);
        return;
      }
      const cur = Math.round(Math.max(0, player.getCurrentTime()) * 1000) / 1000;
      const last = draftSegments[draftSegments.length - 1];
      if (last && !Number.isFinite(last.end_time)) {
        const s = Math.min(last.start_time, cur);
        const e = Math.max(last.start_time, cur);
        last.start_time = s;
        last.end_time = e;
        last.editing = false;
        syncDraftsToPlayer();
        player.showPill(`Segment: ${client.formatTimestamp(s, true)} – ${client.formatTimestamp(e, true)} · press ' to submit`);
      } else {
        draftSegments.push({
          id: `d${++draftSeq}`,
          type: guessSkipCategory(cur),
          start_time: cur,
          end_time: NaN,
          editing: false,
        });
        syncDraftsToPlayer();
        player.showPill(`Start marked: ${client.formatTimestamp(cur, true)} · press ; for end`);
      }
      if (submitPanelOpen) renderSubmitPanel();
    };

    const cancelMarkingSkipSegment = () => {
      if (!isCreatingDraft()) return;
      draftSegments.pop();
      syncDraftsToPlayer();
      player.showPill('Cancelled mark');
      if (submitPanelOpen) {
        if (!draftSegments.length) closeSubmitSkipBar();
        else renderSubmitPanel();
      }
    };

    const validateDraftRange = (item) => {
      const client = window.AniSkipClient;
      const dur = getEpisodeDuration();
      const sSec = item.start_time;
      const eSec = item.end_time;
      if (!Number.isFinite(sSec) || sSec < 0) {
        return { text: 'Invalid start', error: true, validComplete: false, validStart: false };
      }
      if (!Number.isFinite(eSec)) {
        return { text: 'Mark end (;)', error: false, validComplete: false, validStart: true };
      }
      if (eSec <= sSec) {
        return { text: 'End ≤ start', error: true, validComplete: false, validStart: true };
      }
      if (dur > 0 && eSec > dur + 1) {
        return { text: `Exceeds ${client.formatTimestamp(dur, true)}`, error: true, validComplete: false, validStart: true };
      }
      if (eSec - sSec < 1) {
        return { text: `${client.formatTimestamp(eSec - sSec, true)} (min 1.000s)`, error: true, validComplete: false, validStart: true };
      }
      return { text: client.formatTimestamp(eSec - sSec, true), error: false, validComplete: true, validStart: true };
    };

    const renderSubmitPanel = () => {
      const client = window.AniSkipClient;
      if (!client || !submitPanelOpen) return;
      const { active: hostEl, inactive: otherEl } = getSubmitHostEl();
      if (otherEl) {
        otherEl.hidden = true;
        otherEl.innerHTML = '';
      }
      if (!hostEl) return;

      const dur = getEpisodeDuration();
      const defaultHint = 'Scroll / ↑↓: 10ms · Shift 1ms · Ctrl 0.1s · ; mark · ,/. frame';
      const completeCount = draftSegments.filter((it) => validateDraftRange(it).validComplete).length;
      const autoExpandSingle = draftSegments.length === 1;

      hostEl.hidden = false;
      hostEl.innerHTML = `
        <div class="skip-ed-card" role="region" aria-label="AniSkip submission editor">
          <div class="skip-ed-head">
            <div class="aniskip-submit-title">${ICONS.scissors}<span>AniSkip · EP ${esc(episode)}</span></div>
            <div class="aniskip-submit-head-right">
              <button type="button" class="btn btn-secondary btn-xs" id="as-sub-add" title="Add segment at current time">+ Mark</button>
              <button type="button" class="btn btn-secondary btn-xs btn-icon" id="as-sub-close" aria-label="Hide editor">${ICONS.close}</button>
            </div>
          </div>
          <div class="skip-ed-stepbar">
            <span class="skip-ed-steplabel">Step</span>
            <div class="aniskip-seg-ctrl" role="group" aria-label="Nudge step size">
              ${[0.001, 0.01, 0.1, 1].map((v) => `<button type="button" data-as-step="${v}" class="${activeStep === v ? 'is-active' : ''}">${v < 0.1 ? `${v * 1000}ms` : `${v}s`}</button>`).join('')}
            </div>
          </div>
          <div class="skip-ed-list">
            ${draftSegments.map((item, idx) => {
              const meta = client.getTypeMeta(item.type);
              const vState = validateDraftRange(item);
              const expanded = Boolean(item.editing || autoExpandSingle);
              const startStr = Number.isFinite(item.start_time) ? client.formatTimestamp(item.start_time, true) : '';
              const endStr = Number.isFinite(item.end_time) ? client.formatTimestamp(item.end_time, true) : '';
              return `
                <div class="skip-ed-item" data-as-item="${idx}">
                  <div class="skip-ed-summary">
                    <button type="button" class="skip-ed-range" data-as-toggle-edit="${idx}" title="Click to edit timestamps">
                      <span class="aniskip-dot ${meta.markerClass}"></span>
                      <span class="skip-ed-times">${esc(startStr || '0:00.000')} – ${esc(endStr || '...')}</span>
                    </button>
                    <span class="aniskip-submit-len ${vState.error ? 'is-error' : ''}" data-as-len="${idx}">${esc(vState.text)}</span>
                  </div>
                  <div class="skip-ed-catrow">
                    <select class="filter-select skip-ed-select" data-as-type="${idx}" aria-label="Segment type">
                      ${client.SKIP_TYPES.map((t) => `<option value="${t}" ${item.type === t ? 'selected' : ''}>${esc(client.getTypeMeta(t).label)}</option>`).join('')}
                    </select>
                  </div>
                  ${expanded ? `
                    <div class="skip-ed-inputs">
                      <div class="aniskip-time-group">
                        <span class="skip-ed-inlabel">Start</span>
                        <button type="button" class="btn btn-secondary btn-xs" data-as-zero="${idx}" title="Set Start to 0:00.000">0:00</button>
                        <button type="button" class="btn btn-secondary btn-xs" data-as-start-now="${idx}">Now</button>
                        <button type="button" class="btn btn-secondary btn-xs" data-as-nudge="${idx}:start:-1" aria-label="Decrease start">−</button>
                        <input type="text" class="filter-input aniskip-time-input" data-as-in="${idx}:start" inputmode="decimal" spellcheck="false" autocomplete="off" value="${esc(startStr)}" aria-label="Start timestamp">
                        <button type="button" class="btn btn-secondary btn-xs" data-as-nudge="${idx}:start:1" aria-label="Increase start">+</button>
                      </div>
                      <div class="aniskip-time-group">
                        <span class="skip-ed-inlabel">End</span>
                        <button type="button" class="btn btn-secondary btn-xs" data-as-nudge="${idx}:end:-1" aria-label="Decrease end">−</button>
                        <input type="text" class="filter-input aniskip-time-input" data-as-in="${idx}:end" inputmode="decimal" spellcheck="false" autocomplete="off" value="${esc(endStr)}" placeholder="m:ss.sss" aria-label="End timestamp">
                        <button type="button" class="btn btn-secondary btn-xs" data-as-nudge="${idx}:end:1" aria-label="Increase end">+</button>
                        <button type="button" class="btn btn-secondary btn-xs" data-as-end-now="${idx}">Now</button>
                        <button type="button" class="btn btn-secondary btn-xs" data-as-eof="${idx}" ${dur > 0 ? '' : 'disabled'} title="Set End to episode duration">EOF</button>
                        <button type="button" class="btn btn-secondary btn-xs" data-as-plus90="${idx}" title="Set End = Start + 90s">+90s</button>
                      </div>
                    </div>
                  ` : ''}
                  <div class="skip-ed-actions">
                    <button type="button" class="btn btn-secondary btn-xs" data-as-preview="${idx}" ${Number.isFinite(item.end_time) && item.end_time > item.start_time ? '' : 'disabled'} title="Start 2s before segment and skip to end (Ctrl: 0.5s, Shift: 0.25s)">Preview</button>
                    <button type="button" class="btn btn-secondary btn-xs" data-as-inspect="${idx}" ${vState.validStart ? '' : 'disabled'} title="Jump to start without skipping">Inspect</button>
                    <button type="button" class="btn btn-secondary btn-xs" data-as-jump-end="${idx}" ${Number.isFinite(item.end_time) && item.end_time > item.start_time ? '' : 'disabled'} title="Jump player to end timestamp">Jump End</button>
                    ${autoExpandSingle ? '' : `<button type="button" class="btn btn-secondary btn-xs" data-as-toggle-edit="${idx}">${expanded ? 'Done' : 'Edit'}</button>`}
                    <button type="button" class="btn btn-secondary btn-xs skip-ed-del" data-as-del="${idx}">Delete</button>
                  </div>
                </div>
              `;
            }).join('')}
          </div>
          <div class="skip-ed-foot">
            <div class="aniskip-submit-hint ${submitHintError ? 'is-error' : ''}" id="as-sub-msg">${esc(submitHintError || defaultHint)}</div>
            <div class="skip-ed-foot-btns">
              <button type="button" class="btn btn-primary btn-sm" id="as-sub-send" ${completeCount > 0 ? '' : 'disabled'}>${completeCount > 1 ? `Submit (${completeCount})` : 'Submit'}</button>
            </div>
          </div>
        </div>
      `;

      const msgEl = hostEl.querySelector('#as-sub-msg');
      const sendBtn = hostEl.querySelector('#as-sub-send');
      const setHintError = (text) => {
        submitHintError = text || '';
        if (!msgEl) return;
        msgEl.textContent = submitHintError || defaultHint;
        msgEl.classList.toggle('is-error', Boolean(submitHintError));
      };

      const updateItemMetaDOM = (idx) => {
        const item = draftSegments[idx];
        if (!item) return;
        const vState = validateDraftRange(item);
        const lenEl = hostEl.querySelector(`[data-as-len="${idx}"]`);
        if (lenEl) {
          lenEl.textContent = vState.text;
          lenEl.classList.toggle('is-error', vState.error);
        }
        const rangeEl = hostEl.querySelector(`[data-as-item="${idx}"] .skip-ed-times`);
        if (rangeEl) {
          const s = Number.isFinite(item.start_time) ? client.formatTimestamp(item.start_time, true) : '0:00.000';
          const e = Number.isFinite(item.end_time) ? client.formatTimestamp(item.end_time, true) : '...';
          rangeEl.textContent = `${s} – ${e}`;
        }
        const prevBtn = hostEl.querySelector(`[data-as-preview="${idx}"]`);
        const inspBtn = hostEl.querySelector(`[data-as-inspect="${idx}"]`);
        const jumpBtn = hostEl.querySelector(`[data-as-jump-end="${idx}"]`);
        const canPrev = Number.isFinite(item.start_time) && Number.isFinite(item.end_time) && item.end_time > item.start_time;
        if (prevBtn) prevBtn.disabled = !canPrev;
        if (jumpBtn) jumpBtn.disabled = !canPrev;
        if (inspBtn) inspBtn.disabled = !vState.validStart;
        const validCount = draftSegments.filter((it) => validateDraftRange(it).validComplete).length;
        if (sendBtn) {
          sendBtn.disabled = validCount === 0;
          sendBtn.textContent = validCount > 1 ? `Submit (${validCount})` : 'Submit';
        }
        syncDraftsToPlayer();
      };

      const buttonStep = (e) => ((e.shiftKey || e.ctrlKey || e.metaKey) ? client.getWheelStep(e) : activeStep);

      const nudgeItemField = (idx, field, delta) => {
        const item = draftSegments[idx];
        if (!item) return;
        const key = field === 'start' ? 'start_time' : 'end_time';
        const base = Number.isFinite(item[key]) ? item[key] : player.getCurrentTime();
        const maxDur = getEpisodeDuration();
        const nextVal = Math.max(0, maxDur > 0 ? Math.min(maxDur, base + delta) : base + delta);
        item[key] = Math.round(nextVal * 1000) / 1000;
        const inp = hostEl.querySelector(`[data-as-in="${idx}:${field}"]`);
        if (inp) inp.value = client.formatTimestamp(item[key], true);
        setHintError('');
        updateItemMetaDOM(idx);
      };

      hostEl.querySelector('#as-sub-close').addEventListener('click', () => closeSubmitSkipBar());
      hostEl.querySelector('#as-sub-add').addEventListener('click', () => {
        const cur = Math.round(Math.max(0, player.getCurrentTime()) * 1000) / 1000;
        const maxDur = getEpisodeDuration();
        const end = maxDur > 0 ? Math.min(maxDur, Math.round((cur + 90) * 1000) / 1000) : Math.round((cur + 90) * 1000) / 1000;
        draftSegments.push({ id: `d${++draftSeq}`, type: guessSkipCategory(cur), start_time: cur, end_time: end, editing: true });
        syncDraftsToPlayer();
        renderSubmitPanel();
      });

      hostEl.querySelectorAll('[data-as-step]').forEach((btn) => {
        btn.addEventListener('click', () => {
          const val = Number(btn.getAttribute('data-as-step'));
          if (!Number.isFinite(val) || val <= 0) return;
          activeStep = val;
          hostEl.querySelectorAll('[data-as-step]').forEach((b) => b.classList.toggle('is-active', b === btn));
        });
      });

      hostEl.querySelectorAll('[data-as-toggle-edit]').forEach((btn) => {
        btn.addEventListener('click', () => {
          const idx = Number(btn.getAttribute('data-as-toggle-edit'));
          if (!draftSegments[idx]) return;
          draftSegments[idx].editing = !draftSegments[idx].editing;
          renderSubmitPanel();
        });
      });

      hostEl.querySelectorAll('[data-as-type]').forEach((sel) => {
        sel.addEventListener('change', () => {
          const idx = Number(sel.getAttribute('data-as-type'));
          if (!draftSegments[idx]) return;
          draftSegments[idx].type = sel.value;
          const dot = hostEl.querySelector(`[data-as-item="${idx}"] .aniskip-dot`);
          if (dot) dot.className = `aniskip-dot ${client.getTypeMeta(sel.value).markerClass}`;
          syncDraftsToPlayer();
        });
      });

      hostEl.querySelectorAll('[data-as-in]').forEach((inp) => {
        const [idxStr, field] = inp.getAttribute('data-as-in').split(':');
        const idx = Number(idxStr);
        const key = field === 'start' ? 'start_time' : 'end_time';
        inp.addEventListener('input', () => {
          if (!draftSegments[idx]) return;
          const parsed = client.parseTimestamp(inp.value);
          draftSegments[idx][key] = Number.isFinite(parsed) ? parsed : NaN;
          setHintError('');
          updateItemMetaDOM(idx);
        });
        inp.addEventListener('blur', () => {
          if (!draftSegments[idx]) return;
          const parsed = client.parseTimestamp(inp.value);
          if (Number.isFinite(parsed)) {
            draftSegments[idx][key] = parsed;
            inp.value = client.formatTimestamp(parsed, true);
            updateItemMetaDOM(idx);
          }
        });
        inp.addEventListener('wheel', (e) => {
          e.preventDefault();
          const step = client.getWheelStep(e);
          if (e.deltaY !== 0) nudgeItemField(idx, field, e.deltaY < 0 ? step : -step);
        }, { passive: false });
        inp.addEventListener('keydown', (e) => {
          if (e.key === 'Escape') {
            inp.blur();
            closeSubmitSkipBar();
            return;
          }
          e.stopPropagation();
          if (e.key === 'ArrowUp' || e.key === 'ArrowDown') {
            e.preventDefault();
            const step = client.getWheelStep(e);
            nudgeItemField(idx, field, e.key === 'ArrowUp' ? step : -step);
          }
        });
      });

      hostEl.querySelectorAll('[data-as-nudge]').forEach((btn) => {
        btn.addEventListener('click', (e) => {
          const [idxStr, field, dirStr] = btn.getAttribute('data-as-nudge').split(':');
          nudgeItemField(Number(idxStr), field, Number(dirStr) * buttonStep(e));
        });
      });
      hostEl.querySelectorAll('[data-as-zero]').forEach((btn) => {
        btn.addEventListener('click', () => {
          const idx = Number(btn.getAttribute('data-as-zero'));
          if (!draftSegments[idx]) return;
          draftSegments[idx].start_time = 0;
          const inp = hostEl.querySelector(`[data-as-in="${idx}:start"]`);
          if (inp) inp.value = client.formatTimestamp(0, true);
          updateItemMetaDOM(idx);
        });
      });
      hostEl.querySelectorAll('[data-as-start-now]').forEach((btn) => {
        btn.addEventListener('click', () => {
          const idx = Number(btn.getAttribute('data-as-start-now'));
          if (!draftSegments[idx]) return;
          draftSegments[idx].start_time = Math.round(player.getCurrentTime() * 1000) / 1000;
          const inp = hostEl.querySelector(`[data-as-in="${idx}:start"]`);
          if (inp) inp.value = client.formatTimestamp(draftSegments[idx].start_time, true);
          updateItemMetaDOM(idx);
        });
      });
      hostEl.querySelectorAll('[data-as-end-now]').forEach((btn) => {
        btn.addEventListener('click', () => {
          const idx = Number(btn.getAttribute('data-as-end-now'));
          if (!draftSegments[idx]) return;
          draftSegments[idx].end_time = Math.round(player.getCurrentTime() * 1000) / 1000;
          const inp = hostEl.querySelector(`[data-as-in="${idx}:end"]`);
          if (inp) inp.value = client.formatTimestamp(draftSegments[idx].end_time, true);
          updateItemMetaDOM(idx);
        });
      });
      hostEl.querySelectorAll('[data-as-eof]').forEach((btn) => {
        btn.addEventListener('click', () => {
          const idx = Number(btn.getAttribute('data-as-eof'));
          const maxDur = getEpisodeDuration();
          if (!draftSegments[idx] || maxDur <= 0) return;
          draftSegments[idx].end_time = Math.round(maxDur * 1000) / 1000;
          const inp = hostEl.querySelector(`[data-as-in="${idx}:end"]`);
          if (inp) inp.value = client.formatTimestamp(draftSegments[idx].end_time, true);
          updateItemMetaDOM(idx);
        });
      });
      hostEl.querySelectorAll('[data-as-plus90]').forEach((btn) => {
        btn.addEventListener('click', () => {
          const idx = Number(btn.getAttribute('data-as-plus90'));
          if (!draftSegments[idx]) return;
          const sSec = Number.isFinite(draftSegments[idx].start_time) ? draftSegments[idx].start_time : player.getCurrentTime();
          const maxDur = getEpisodeDuration();
          draftSegments[idx].start_time = Math.round(sSec * 1000) / 1000;
          draftSegments[idx].end_time = Math.round((maxDur > 0 ? Math.min(maxDur, sSec + 90) : sSec + 90) * 1000) / 1000;
          const sInp = hostEl.querySelector(`[data-as-in="${idx}:start"]`);
          const eInp = hostEl.querySelector(`[data-as-in="${idx}:end"]`);
          if (sInp) sInp.value = client.formatTimestamp(draftSegments[idx].start_time, true);
          if (eInp) eInp.value = client.formatTimestamp(draftSegments[idx].end_time, true);
          updateItemMetaDOM(idx);
        });
      });
      hostEl.querySelectorAll('[data-as-preview]').forEach((btn) => {
        btn.addEventListener('click', (e) => {
          const idx = Number(btn.getAttribute('data-as-preview'));
          setHintError('');
          player.previewDraftSkip({ index: idx, ctrlKey: e.ctrlKey || e.metaKey, shiftKey: e.shiftKey });
        });
      });
      hostEl.querySelectorAll('[data-as-inspect]').forEach((btn) => {
        btn.addEventListener('click', () => {
          const idx = Number(btn.getAttribute('data-as-inspect'));
          setHintError('');
          player.inspectDraftSkip(idx);
        });
      });
      hostEl.querySelectorAll('[data-as-jump-end]').forEach((btn) => {
        btn.addEventListener('click', () => {
          const idx = Number(btn.getAttribute('data-as-jump-end'));
          setHintError('');
          player.previewDraftSkip({ index: idx, skipToEnd: true });
        });
      });
      hostEl.querySelectorAll('[data-as-del]').forEach((btn) => {
        btn.addEventListener('click', () => {
          const idx = Number(btn.getAttribute('data-as-del'));
          draftSegments.splice(idx, 1);
          syncDraftsToPlayer();
          if (!draftSegments.length) closeSubmitSkipBar();
          else renderSubmitPanel();
        });
      });

      if (sendBtn) {
        sendBtn.addEventListener('click', async () => {
          setHintError('');
          const epLen = getEpisodeDuration();
          const ready = draftSegments.filter((it) => validateDraftRange(it).validComplete);
          if (!ready.length) {
            setHintError('Finish at least one valid segment before submitting.');
            return;
          }
          sendBtn.disabled = true;
          sendBtn.textContent = 'Submitting...';
          const curStream = currentStreams[currentStreamIdx];
          const providerName = (curStream && (curStream.provider || curStream.server)) || 'ani-web';
          let okCount = 0;
          const remaining = [];
          try {
            for (const item of draftSegments) {
              if (!validateDraftRange(item).validComplete) {
                remaining.push(item);
                continue;
              }
              const res = await client.submitSkipTime({
                malId: detailMalId,
                episode,
                skipType: item.type,
                providerName,
                startTime: item.start_time,
                endTime: item.end_time,
                episodeLength: epLen,
                submitterId: state.aniskip.submitterId,
              });
              const key = `${detailMalId}:${episode}`;
              const existing = localSubmittedSkips.get(key) || [];
              existing.push(res.segment);
              localSubmittedSkips.set(key, existing);
              okCount += 1;
            }
          } catch (err) {
            setHintError((err && err.message) || 'Failed to submit segment.');
            draftSegments = draftSegments.filter((it) => !localSubmittedSkips.get(`${detailMalId}:${episode}`)?.some((s) => Math.abs(s.start_time - it.start_time) < 0.002 && s.type === it.type));
            if (okCount > 0) {
              player.setSkipSegments(mergeWithSubmittedSkips(player.skipSegments));
              apiFetch(`/api/skip/${detailMalId}/${encodeURIComponent(episode)}/invalidate`, { method: 'POST' }).catch(() => {});
              const nextStats = Object.assign({}, state.aniskip.stats || {});
              nextStats.submitted = (nextStats.submitted || 0) + okCount;
              state.aniskip = Object.assign({}, state.aniskip, { stats: nextStats });
              persistAniSkipSettings();
            }
            syncDraftsToPlayer();
            renderSubmitPanel();
            return;
          }
          if (okCount > 0) {
            player.setSkipSegments(mergeWithSubmittedSkips(player.skipSegments));
            apiFetch(`/api/skip/${detailMalId}/${encodeURIComponent(episode)}/invalidate`, { method: 'POST' }).catch(() => {});
            const nextStats = Object.assign({}, state.aniskip.stats || {});
            nextStats.submitted = (nextStats.submitted || 0) + okCount;
            state.aniskip = Object.assign({}, state.aniskip, { stats: nextStats });
            persistAniSkipSettings();
            showToast(okCount === 1 ? 'Submitted skip segment to AniSkip' : `Submitted ${okCount} skip segments to AniSkip`);
          }
          draftSegments = remaining;
          syncDraftsToPlayer();
          if (!draftSegments.length) closeSubmitSkipBar();
          else renderSubmitPanel();
        });
      }
    };

    const openSubmitSkipBar = (seedStartSec = null) => {
      const client = window.AniSkipClient;
      if (!client) return;
      if (detailMalId <= 0) {
        showToast('AniSkip submission requires a mapped MyAnimeList ID', true);
        return;
      }
      if (aniskipPopOpen) closeAniSkipPopover();
      if (!draftSegments.length) {
        const cur = Number.isFinite(Number(seedStartSec)) ? Math.max(0, Number(seedStartSec)) : player.getCurrentTime();
        const dur = getEpisodeDuration();
        const startDefault = Math.max(0, Math.round(cur * 1000) / 1000);
        const endDefault = dur > 0
          ? Math.min(dur, Math.round((startDefault + 90) * 1000) / 1000)
          : Math.round((startDefault + 90) * 1000) / 1000;
        draftSegments.push({
          id: `d${++draftSeq}`,
          type: guessSkipCategory(startDefault),
          start_time: startDefault,
          end_time: endDefault,
          editing: true,
        });
      }
      submitPanelOpen = true;
      syncDraftsToPlayer();
      renderSubmitPanel();
    };

    const renderAniSkipPopover = () => {
      const client = window.AniSkipClient;
      if (!aniskipPopEl || !client) return;
      const cfg = state.aniskip;
      const segs = Array.isArray(player.skipSegments) ? player.skipSegments : [];
      const stats = cfg.stats || {};
      const shortId = cfg.submitterId ? `${cfg.submitterId.slice(0, 8)}...${cfg.submitterId.slice(-4)}` : 'not set';
      const idLocked = Boolean(state.authenticated && state.remoteHasAniSkipId);
      if (idLocked) editingSubmitterId = false;

      aniskipPopEl.innerHTML = `
        <div class="aniskip-pop-head">
          <div>
            <div class="aniskip-pop-title">AniSkip</div>
            <div class="aniskip-pop-sub">${segs.length ? `${segs.length} segment${segs.length === 1 ? '' : 's'} on EP ${esc(episode)}` : `No segments on EP ${esc(episode)} yet`}</div>
          </div>
          <div class="aniskip-pop-head-actions">
            <button type="button" class="btn btn-secondary btn-xs" id="as-pop-open-submit" ${detailMalId > 0 ? '' : 'disabled title="No MAL ID available for this title"'}>${ICONS.scissors}<span>Submit</span></button>
            <button type="button" class="aniskip-pop-close" id="as-pop-close" aria-label="Close AniSkip settings">${ICONS.close}</button>
          </div>
        </div>

        <div class="aniskip-section">
          <div class="aniskip-section-label">Behavior when Auto-Skip is On</div>
          <div class="aniskip-cat-list">
            ${client.SKIP_TYPES.map((t) => {
              const meta = client.getTypeMeta(t);
              const mode = (cfg.categories && cfg.categories[t]) || 'auto';
              return `
                <div class="aniskip-cat-row">
                  <span class="aniskip-cat-name"><span class="aniskip-dot ${meta.markerClass}"></span>${esc(meta.label)}</span>
                  <div class="aniskip-seg-ctrl" role="group" aria-label="${esc(meta.label)} behavior">
                    <button type="button" class="${mode === 'auto' ? 'is-active' : ''}" data-cat="${t}" data-mode="auto">Auto</button>
                    <button type="button" class="${mode === 'manual' ? 'is-active' : ''}" data-cat="${t}" data-mode="manual">Btn</button>
                    <button type="button" class="${mode === 'off' ? 'is-active' : ''}" data-cat="${t}" data-mode="off">Off</button>
                  </div>
                </div>
              `;
            }).join('')}
          </div>
        </div>

        <div class="aniskip-section">
          <div class="aniskip-section-label">Player Overlays &amp; Controls</div>
          <label class="aniskip-switch-row">
            <span>Timeline skip markers</span>
            <input type="checkbox" class="aniskip-switch" data-as-flag="showMarkers" ${cfg.showMarkers ? 'checked' : ''}>
          </label>
          <label class="aniskip-switch-row">
            <span>Undo toast after skip</span>
            <input type="checkbox" class="aniskip-switch" data-as-flag="showUndoToast" ${cfg.showUndoToast ? 'checked' : ''}>
          </label>
          <label class="aniskip-switch-row">
            <span>Vote emotes on skip overlay</span>
            <input type="checkbox" class="aniskip-switch" data-as-flag="showVoteOnOverlay" ${cfg.showVoteOnOverlay ? 'checked' : ''}>
          </label>
          <label class="aniskip-switch-row">
            <span>Submit button inside player bar</span>
            <input type="checkbox" class="aniskip-switch" data-as-flag="showSubmitButton" ${cfg.showSubmitButton ? 'checked' : ''}>
          </label>
        </div>

        <div class="aniskip-section">
          <div class="aniskip-section-label">Episode Segments</div>
          ${segs.length ? `
            <div class="aniskip-seg-list">
              ${segs.map((seg, i) => {
                const meta = client.getTypeMeta(seg.type);
                const vote = seg.skip_id ? getSkipVote(seg.skip_id) : '';
                return `
                  <div class="aniskip-seg-row">
                    <button type="button" class="aniskip-seg-jump" data-as-jump="${seg.start_time}" title="Jump to ${client.formatTimestamp(seg.start_time)}">
                      <span class="aniskip-dot ${meta.markerClass}"></span>
                      <span class="aniskip-seg-tag">${esc(meta.short)}</span>
                      <span class="aniskip-seg-time">${esc(client.formatTimestamp(seg.start_time))} - ${esc(client.formatTimestamp(seg.end_time))}</span>
                    </button>
                    ${seg.skip_id ? `
                      <div class="aniskip-row-votes">
                        <button type="button" class="skip-vote-btn ${vote === 'upvote' ? 'is-voted' : ''}" data-as-vote="upvote" data-as-idx="${i}" title="Upvote" aria-label="Upvote ${esc(meta.short)}" aria-pressed="${vote === 'upvote'}">${vote === 'upvote' ? ICONS.thumbUpFill : ICONS.thumbUp}</button>
                        <button type="button" class="skip-vote-btn ${vote === 'downvote' ? 'is-voted' : ''}" data-as-vote="downvote" data-as-idx="${i}" title="Downvote" aria-label="Downvote ${esc(meta.short)}" aria-pressed="${vote === 'downvote'}">${vote === 'downvote' ? ICONS.thumbDownFill : ICONS.thumbDown}</button>
                      </div>
                    ` : '<span class="meta-muted" style="font-size:11px">Stream</span>'}
                  </div>
                `;
              }).join('')}
            </div>
          ` : `<div class="aniskip-empty">No skip timestamps found for EP ${esc(episode)}.</div>`}
        </div>

        <div class="aniskip-footer">
          <div class="aniskip-stats-line">
            <span><strong>${Number(stats.skipped || 0)}</strong> skipped</span>
            <span>·</span>
            <span><strong>${esc(client.formatDurationSaved(stats.time_saved_sec || 0))}</strong> saved</span>
            <span>·</span>
            <span><strong>${Number(stats.submitted || 0)}</strong> submitted</span>
          </div>
          <div class="aniskip-id-row">
            <span class="aniskip-id-label">ID <code class="aniskip-id-code" title="${esc(cfg.submitterId)}">${esc(shortId)}</code></span>
            <div class="aniskip-id-actions">
              <span class="aniskip-sync-note" ${idLocked ? 'title="Submitter ID is permanently bound to your AniList account"' : ''}>${idLocked ? 'Account-locked' : (state.authenticated ? 'AniList synced' : 'Local browser')}</span>
              <button type="button" class="btn btn-secondary btn-xs btn-icon" id="as-id-copy" title="Copy Submitter UUID" aria-label="Copy Submitter UUID">${ICONS.copy}</button>
              ${idLocked ? '' : `<button type="button" class="btn btn-secondary btn-xs" id="as-id-edit-toggle">${editingSubmitterId ? 'Cancel' : 'Edit'}</button>`}
            </div>
          </div>
          ${(!idLocked && editingSubmitterId) ? `
            <div class="aniskip-id-editor">
              <input type="text" class="filter-input" id="as-id-input" value="${esc(cfg.submitterId)}" placeholder="xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx" aria-label="AniSkip Submitter UUID">
              <button type="button" class="btn btn-primary btn-xs" id="as-id-save">Save</button>
              <button type="button" class="btn btn-secondary btn-xs" id="as-id-new">New</button>
            </div>
          ` : ''}
        </div>
      `;

      aniskipPopEl.querySelector('#as-pop-close').addEventListener('click', () => closeAniSkipPopover());
      aniskipPopEl.querySelector('#as-pop-open-submit').addEventListener('click', () => openSubmitSkipBar());

      aniskipPopEl.querySelectorAll('[data-cat]').forEach((btn) => {
        btn.addEventListener('click', () => {
          const cat = btn.getAttribute('data-cat');
          const mode = btn.getAttribute('data-mode');
          const nextCats = Object.assign({}, state.aniskip.categories || {}, { [cat]: mode });
          state.aniskip = Object.assign({}, state.aniskip, { categories: nextCats });
          persistAniSkipSettings();
          renderAniSkipPopover();
        });
      });

      aniskipPopEl.querySelectorAll('[data-as-flag]').forEach((chk) => {
        chk.addEventListener('change', () => {
          const flag = chk.getAttribute('data-as-flag');
          state.aniskip = Object.assign({}, state.aniskip, { [flag]: chk.checked });
          persistAniSkipSettings();
        });
      });

      aniskipPopEl.querySelectorAll('[data-as-jump]').forEach((btn) => {
        btn.addEventListener('click', () => {
          const sec = Number(btn.getAttribute('data-as-jump'));
          const v = player.els && player.els.video;
          if (v && Number.isFinite(sec)) {
            player.userSeeked = true;
            v.currentTime = Math.max(0, sec);
          }
          closeAniSkipPopover();
        });
      });

      aniskipPopEl.querySelectorAll('[data-as-vote]').forEach((btn) => {
        btn.addEventListener('click', async () => {
          const idx = Number(btn.getAttribute('data-as-idx'));
          const voteType = btn.getAttribute('data-as-vote');
          const seg = segs[idx];
          if (!seg) return;
          btn.disabled = true;
          await handleAniSkipVote(seg, voteType);
          renderAniSkipPopover();
        });
      });

      aniskipPopEl.querySelector('#as-id-copy').addEventListener('click', () => {
        if (navigator.clipboard && navigator.clipboard.writeText) {
          navigator.clipboard.writeText(state.aniskip.submitterId).then(() => showToast('Submitter ID copied')).catch(() => {});
        }
      });

      const editToggleBtn = aniskipPopEl.querySelector('#as-id-edit-toggle');
      if (editToggleBtn) {
        editToggleBtn.addEventListener('click', () => {
          editingSubmitterId = !editingSubmitterId;
          renderAniSkipPopover();
        });
      }

      const idSaveBtn = aniskipPopEl.querySelector('#as-id-save');
      if (idSaveBtn) {
        idSaveBtn.addEventListener('click', () => {
          const raw = (aniskipPopEl.querySelector('#as-id-input').value || '').trim().toLowerCase();
          if (!client.isValidUUID(raw)) {
            showToast('Enter a valid UUID (8-4-4-4-12 hex)', true);
            return;
          }
          state.aniskip = Object.assign({}, state.aniskip, { submitterId: raw });
          editingSubmitterId = false;
          persistAniSkipSettings();
          renderAniSkipPopover();
          showToast('AniSkip ID updated');
        });
      }
      const idNewBtn = aniskipPopEl.querySelector('#as-id-new');
      if (idNewBtn) {
        idNewBtn.addEventListener('click', () => {
          const nextUuid = client.generateUUID();
          state.aniskip = Object.assign({}, state.aniskip, { submitterId: nextUuid });
          editingSubmitterId = false;
          persistAniSkipSettings();
          renderAniSkipPopover();
          showToast('Generated new Submitter ID');
        });
      }
    };

    const positionAniSkipPopover = () => {
      if (!aniskipPopEl || !aniskipPopOpen) return;
      if (isMobileSheetViewport()) {
        aniskipPopEl.style.top = '';
        aniskipPopEl.style.bottom = '';
        aniskipPopEl.style.left = '';
        aniskipPopEl.style.right = '';
        aniskipPopEl.style.maxHeight = '';
        return;
      }
      if (!aniskipGearBtn) return;
      const rect = aniskipGearBtn.getBoundingClientRect();
      const vw = window.innerWidth || document.documentElement.clientWidth || 1280;
      const vh = window.innerHeight || document.documentElement.clientHeight || 720;
      const popWidth = aniskipPopEl.offsetWidth || 348;
      const pad = 12;
      const left = Math.max(pad, Math.min(vw - popWidth - pad, rect.right - popWidth));
      const spaceBelow = vh - rect.bottom - pad - 8;
      const spaceAbove = rect.top - pad - 8;

      aniskipPopEl.style.left = `${Math.round(left)}px`;
      aniskipPopEl.style.right = 'auto';
      if (spaceBelow < 280 && spaceAbove > spaceBelow) {
        aniskipPopEl.style.top = 'auto';
        aniskipPopEl.style.bottom = `${Math.round(vh - rect.top + 8)}px`;
        aniskipPopEl.style.maxHeight = `${Math.max(220, Math.min(560, Math.floor(spaceAbove)))}px`;
      } else {
        aniskipPopEl.style.bottom = 'auto';
        aniskipPopEl.style.top = `${Math.round(rect.bottom + 8)}px`;
        aniskipPopEl.style.maxHeight = `${Math.max(220, Math.min(560, Math.floor(spaceBelow)))}px`;
      }
    };

    const closeAniSkipPopover = (opts = {}) => {
      if (!aniskipPopOpen) return;
      aniskipPopOpen = false;
      editingSubmitterId = false;
      if (aniskipPopEl) aniskipPopEl.hidden = true;
      if (aniskipBackdropEl) {
        aniskipBackdropEl.classList.remove('is-visible');
        aniskipBackdropEl.hidden = true;
      }
      if (aniskipGearBtn) aniskipGearBtn.setAttribute('aria-expanded', 'false');
      if (!(opts && opts.fromPopstate)) {
        popOverlayHistory('aniskip_pop', 'settings');
      }
    };

    const openAniSkipPopover = () => {
      if (!aniskipPopEl) return;
      if (player.menuView) player.closeMenus({ fromPopstate: true });
      aniskipPopOpen = true;
      renderAniSkipPopover();
      aniskipPopEl.hidden = false;
      positionAniSkipPopover();
      if (aniskipGearBtn) aniskipGearBtn.setAttribute('aria-expanded', 'true');
      if (isMobileSheetViewport() && aniskipBackdropEl) {
        aniskipBackdropEl.hidden = false;
        requestAnimationFrame(() => aniskipBackdropEl.classList.add('is-visible'));
        pushOverlayHistory({ type: 'aniskip_pop', id: 'settings' });
      }
    };

    state.onAniSkipUpdated = () => {
      if (aniskipPopOpen) {
        renderAniSkipPopover();
        positionAniSkipPopover();
      }
    };
    state.closeActivePickers = (opts) => closeAniSkipPopover(opts);

    if (aniskipGearBtn) {
      aniskipGearBtn.addEventListener('click', (e) => {
        e.stopPropagation();
        if (aniskipPopOpen) closeAniSkipPopover();
        else openAniSkipPopover();
      });
    }
    if (aniskipBackdropEl) {
      aniskipBackdropEl.addEventListener('click', () => closeAniSkipPopover());
    }
    const onWatchDocPointerDown = (e) => {
      if (!aniskipPopOpen) return;
      if (aniskipWrapEl && aniskipWrapEl.contains(e.target)) return;
      if (aniskipPopEl && aniskipPopEl.contains(e.target)) return;
      closeAniSkipPopover();
    };
    const onWatchEscKey = (e) => {
      if (e.key !== 'Escape') return;
      if (aniskipPopOpen) closeAniSkipPopover();
      else if (submitPanelOpen) closeSubmitSkipBar();
    };
    const onAniSkipReposition = () => {
      if (aniskipPopOpen) positionAniSkipPopover();
    };
    const onSkipEditorHostSwap = () => {
      if (submitPanelOpen) renderSubmitPanel();
    };
    document.addEventListener('pointerdown', onWatchDocPointerDown);
    document.addEventListener('keydown', onWatchEscKey);
    document.addEventListener('fullscreenchange', onSkipEditorHostSwap);
    document.addEventListener('webkitfullscreenchange', onSkipEditorHostSwap);
    window.addEventListener('resize', onAniSkipReposition);
    window.addEventListener('resize', onSkipEditorHostSwap);
    window.addEventListener('scroll', onAniSkipReposition, { passive: true });
    if (appEl) appEl.addEventListener('scroll', onAniSkipReposition, { passive: true });
    state.viewCleanups.push(() => {
      document.removeEventListener('pointerdown', onWatchDocPointerDown);
      document.removeEventListener('keydown', onWatchEscKey);
      document.removeEventListener('fullscreenchange', onSkipEditorHostSwap);
      document.removeEventListener('webkitfullscreenchange', onSkipEditorHostSwap);
      window.removeEventListener('resize', onAniSkipReposition);
      window.removeEventListener('resize', onSkipEditorHostSwap);
      window.removeEventListener('scroll', onAniSkipReposition);
      if (appEl) appEl.removeEventListener('scroll', onAniSkipReposition);
      if (aniskipBackdropEl) aniskipBackdropEl.remove();
      if (aniskipPopEl) aniskipPopEl.remove();
      draftSegments = [];
      submitPanelOpen = false;
      if (player && typeof player.clearDraftSkipSegments === 'function') player.clearDraftSkipSegments();
    });

    function normalizeStreamSkipIntervals(raw) {
      if (!Array.isArray(raw)) return [];
      return raw
        .map((s) => ({
          type: String((s && (s.type || s.skipType)) || 'op'),
          label: String((s && s.label) || ''),
          start_time: Number(s && (s.start_time ?? s.start)),
          end_time: Number(s && (s.end_time ?? s.end)),
        }))
        .filter((s) => Number.isFinite(s.start_time) && Number.isFinite(s.end_time) && s.end_time > s.start_time && s.start_time >= 0);
    }

    let streamLoadFailed = false;
    const applyLoadedStreams = (res) => {
      currentStreams = (res && res.streams) || [];
      const savedPref = getSavedServerPref();
      const defaultIdx = (res && res.selected_index) || 0;
      const selIdx = typeof window.AniPlayerMatchServer === 'function'
        ? window.AniPlayerMatchServer(currentStreams, savedPref, defaultIdx)
        : defaultIdx;
      const lbl = document.getElementById('w-server-label');
      if (lbl && currentStreams[selIdx]) {
        lbl.textContent = currentStreams[selIdx].server || `Server ${selIdx + 1}`;
      }
      player.loadSources(currentStreams, selIdx, resumeSec);
    };

    const loadEpisodeStreams = async (epSignal = epAbort.signal) => {
      streamLoadFailed = false;
      const cacheKey = `${episode}:${state.mode}`;
      try {
        if (prefetchedStreams.has(cacheKey)) {
          const cached = prefetchedStreams.get(cacheKey);
          prefetchedStreams.delete(cacheKey);
          if (cached && cached.data && (Date.now() - cached.fetchedAt) < 30 * 60 * 1000) {
            applyLoadedStreams(cached.data);
            return;
          }
        }
        const res = await apiFetch(
          `/api/streams/${encodeURIComponent(showId)}/${encodeURIComponent(episode)}?mode=${encodeURIComponent(state.mode)}`,
          { signal: epSignal },
        );
        if (epSignal.aborted) return;
        applyLoadedStreams(res);
      } catch (err) {
        if (err.name === 'AbortError' || epSignal.aborted) return;
        if (err.status === 403) {
          if (state.activePlayer) {
            state.activePlayer.destroy();
            state.activePlayer = null;
          }
          renderAdultContentGate({ forceMinor: true });
          return;
        }
        streamLoadFailed = true;
        const curEpObj = episodes.find((e) => String(e.number) === String(episode));
        if ((curEpObj && isEpisodeUnreleased(curEpObj, detailMeta)) || (!episodes.length && detailMeta && isEpisodeNumberUnreleased(episode, detailMeta))) {
          player.showError(`Episode ${episode} hasn't aired yet (${formatEpisodeReleaseHint(curEpObj, detailMeta)}).`);
          return;
        }
        player.showError(err.message || 'Could not load streams for this episode.');
      } finally {
        if (!epSignal.aborted) {
          isSwitchingEp = false;
        }
      }
    };

    const loadSkipForCurrentEpisode = (epSignal = epAbort.signal, knownDur = 0) => {
      const targetEp = episode;
      const vidDur = knownDur > 20
        ? knownDur
        : ((player.els && player.els.video && Number.isFinite(player.els.video.duration) && player.els.video.duration > 20)
          ? player.els.video.duration
          : 0);
      if (vidDur <= 0) {
        player.setSkipSegments(mergeWithSubmittedSkips(streamFallbackSkips));
        if (aniskipPopOpen) renderAniSkipPopover();
      }
      if (detailMalId > 0) {
        const lenQuery = vidDur > 20 ? `?length=${Math.round(vidDur)}` : '';
        if (vidDur > 20) skipResolvedForEp = targetEp;
        apiFetch(`/api/skip/${detailMalId}/${encodeURIComponent(targetEp)}${lenQuery}`, { signal: epSignal })
          .then((sk) => {
            if (epSignal.aborted || episode !== targetEp) return;
            if (sk && sk.segments && sk.segments.length) {
              player.setSkipSegments(mergeWithSubmittedSkips(sk.segments));
              if (vidDur > 20) skipResolvedForEp = targetEp;
            } else {
              const mergedFallback = mergeWithSubmittedSkips(streamFallbackSkips);
              if (mergedFallback.length && !player.skipSegments.length) {
                player.setSkipSegments(mergedFallback);
              } else {
                const subOnly = mergeWithSubmittedSkips([]);
                if (subOnly.length) player.setSkipSegments(subOnly);
              }
            }
            if (aniskipPopOpen) renderAniSkipPopover();
          })
          .catch(() => {});
      }
    };

    const syncWatchEpisodeUI = () => {
      const seriesTitle = (detailMeta && detailMeta.title) || initTitle;
      const curEpObj = episodes.find((e) => String(e.number) === String(episode));
      const curEpTitle = curEpObj ? curEpObj.title : '';
      const formattedSub = fmtEpSubtitle(episode, curEpTitle, seriesTitle);

      const epSubEl = document.getElementById('w-ep-sub');
      if (epSubEl) epSubEl.textContent = formattedSub || fmtEpSubtitle(episode, '', seriesTitle);
      setPageMeta(`${seriesTitle} · ${formattedSub || `Episode ${episode}`} · ani-web`, `Watch ${seriesTitle} Episode ${episode} on ani-web.`);
      player.setHeaderInfo({ title: seriesTitle, episode, episodeTitle: curEpTitle });
      player.setMediaMetadata({
        title: formattedSub || `Episode ${episode}`,
        artist: seriesTitle,
        artworkUrl: safeUrl((detailMeta && detailMeta.poster_url) || ''),
      });

      paintWatchAniListStrip();
      paintSidebar((document.getElementById('w-ep-search') || {}).value || '');

      const curIdx = episodes.findIndex((e) => String(e.number) === String(episode));
      const prevTarget = getAdjacentPlayableEpisode(-1);
      const nextTarget = getAdjacentPlayableEpisode(1);
      const rawNextEp = curIdx >= 0 ? episodes[curIdx + 1] : null;
      const nextReason = rawNextEp && isEpisodeUnreleased(rawNextEp, detailMeta)
        ? `EP ${rawNextEp.number} hasn't aired yet (${formatEpisodeReleaseHint(rawNextEp, detailMeta)})`
        : '';
      const prevB = document.getElementById('w-prev');
      const nextB = document.getElementById('w-next');
      if (prevB) {
        prevB.disabled = !prevTarget;
        prevB.setAttribute('aria-disabled', String(!prevTarget));
      }
      if (nextB) {
        nextB.disabled = !nextTarget;
        nextB.setAttribute('aria-disabled', String(!nextTarget));
        nextB.title = nextReason || 'Next episode';
      }
      player.setEpisodeNavState({
        hasPrev: Boolean(prevTarget),
        hasNext: Boolean(nextTarget),
        nextReason,
        nextEp: nextTarget,
      });
    };

    const switchEpisode = async (nextEp) => {
      if (signal.aborted || !nextEp || String(nextEp) === String(episode)) return;
      isSwitchingEp = true;
      if (!player.isTransitioning && player.sourceHasPlayed) {
        player.flushProgress(true);
      }
      player.beginEpisodeTransition();
      abortEpFetch();
      epAbort = new AbortController();

      episode = String(nextEp);
      anilistSynced = false;
      lastCompletedMarkedEp = '';
      skipResolvedForEp = '';
      streamFallbackSkips = [];
      streamLoadFailed = false;
      currentStreams = [];
      currentStreamIdx = 0;

      const epProg = localStore.getEpisodeProgress(alIdStr || alId, showId, episode);
      resumeSec = (epProg && epProg.position_sec > 5 && (!epProg.completed || (epProg.duration_sec > 30 && epProg.position_sec < epProg.duration_sec - 10)))
        ? Number(epProg.position_sec)
        : 0;
      player.pendingResumeSec = resumeSec;
      player.resumeApplied = false;
      player.userSeeked = false;

      if (episodes.length) {
        syncWatchEpisodeUI();
      } else {
        setPageMeta(`${initTitle} · Episode ${episode} · ani-web`, `Watch ${initTitle} Episode ${episode} on ani-web.`);
        player.setHeaderInfo({ title: initTitle, episode, episodeTitle: '' });
        const epSubEl = document.getElementById('w-ep-sub');
        if (epSubEl) epSubEl.textContent = fmtEpSubtitle(episode, '', initTitle);
        paintWatchAniListStrip();
      }

      loadSkipForCurrentEpisode(epAbort.signal);
      closeSubmitSkipBar({ clearDrafts: true });
      if (aniskipPopOpen) renderAniSkipPopover();
      await loadEpisodeStreams(epAbort.signal);
    };

    state.activeWatchSession = {
      showId,
      switchEpisode,
      toggleMarkSkip: toggleMarkSkipSegment,
      toggleSubmitPanel: () => {
        if (submitPanelOpen) closeSubmitSkipBar();
        else openSubmitSkipBar();
      },
    };

    state.onModeChanged = () => {
      const curTime = player.getCurrentTime();
      if (curTime > 3) {
        resumeSec = curTime;
        const rawDur = player.els && player.els.video ? Number(player.els.video.duration) : 0;
        const vidDur = Number.isFinite(rawDur) && rawDur > 0 ? rawDur : 0;
        saveCurrentWatchProgress(curTime, vidDur, { force: true });
      }
      const btn = document.getElementById('w-mode-btn');
      if (btn) btn.textContent = state.mode.toUpperCase();
      abortEpFetch();
      epAbort = new AbortController();
      loadEpisodeStreams(epAbort.signal);
    };

    state.onSyncRefreshed = () => {
      paintWatchAniListStrip();
      paintSidebar((document.getElementById('w-ep-search') || {}).value || '');
      const pulled = localStore.getEpisodeProgress(alIdStr || alId, showId, episode);
      const vid = player.els && player.els.video;
      if (
        pulled &&
        pulled.position_sec > 5 &&
        vid &&
        vid.paused &&
        !player.userSeeked &&
        Math.abs((vid.currentTime || 0) - pulled.position_sec) > 10 &&
        (!pulled.completed || (pulled.duration_sec > 30 && pulled.position_sec < pulled.duration_sec - 10))
      ) {
        resumeSec = Number(pulled.position_sec);
        player.applyResume(resumeSec);
        player.showPill(`Synced to ${fmtTimeShort(resumeSec)}`);
      }
    };

    if (state.authenticated) {
      pullServerProgress(Date.now() - state.lastSyncPullAt > 4000)
        .then(() => {
          if (signal.aborted) return;
          const pulled = localStore.getEpisodeProgress(alIdStr || alId, showId, episode);
          const vid = player.els && player.els.video;
          if (pulled && pulled.position_sec > 5 && (!pulled.completed || (pulled.duration_sec > 30 && pulled.position_sec < pulled.duration_sec - 10))) {
            if (pulled.position_sec > resumeSec + 2 && !player.userSeeked && (!vid || vid.paused || vid.currentTime < 15)) {
              resumeSec = Number(pulled.position_sec);
              player.applyResume(resumeSec);
            }
          }
          paintSidebar((document.getElementById('w-ep-search') || {}).value || '');
        })
        .catch(() => {});
    }

    const detailPromise = (prefetchedDetail ? Promise.resolve(prefetchedDetail) : apiFetch(detailUrl, { signal }))
      .then((d) => {
        detailMeta = d.metadata || null;
        if (d.provider_adult) providerAdult = true;
        if (signal.aborted) return;
        if ((providerAdult || (detailMeta && (detailMeta.is_adult || detailMeta.isAdult))) && (state.ageSignal === 'minor' || !state.nsfw)) {
          if (state.activePlayer) {
            state.activePlayer.destroy();
            state.activePlayer = null;
          }
          renderAdultContentGate({ onUnlock: () => router({ force: true }) });
          return;
        }
        if (!alId && detailMeta && detailMeta.id) {
          alId = Number(detailMeta.id);
          if (!alIdStr && alId > 0) alIdStr = String(alId);
        }
        if (d.media_list_entry && alId) syncEntryIntoLocalLists(d.media_list_entry, detailMeta);
        const seriesTitle = (detailMeta && detailMeta.title) || initTitle;
        episodes = (d.episode_details && d.episode_details.length)
          ? d.episode_details
          : (d.episodes || []).map((n) => ({ number: n, title: '', filler: false }));
        detailMalId = Number(d.mal_id || 0);
        player.setCanSubmitSkip(detailMalId > 0);
        if (aniskipPopOpen) renderAniSkipPopover();
        const curEpObj = episodes.find((e) => String(e.number) === String(episode));

        const backLink = document.getElementById('watch-back-link');
        if (backLink) {
          backLink.textContent = seriesTitle;
          const bqp = new URLSearchParams();
          if (alIdStr) bqp.set('al', alIdStr);
          bqp.set('title', seriesTitle);
          backLink.href = `/anime/${encodeURIComponent(showId)}?${bqp.toString()}`;
        }

        const prog = localStore.getEpisodeProgress(alIdStr || alId, showId, episode);
        if (prog && prog.position_sec > 5 && (!prog.completed || (prog.duration_sec > 30 && prog.position_sec < prog.duration_sec - 10))) {
          if (prog.position_sec > resumeSec) {
            resumeSec = Number(prog.position_sec);
            player.applyResume(resumeSec);
          }
        }

        const epSearchEl = document.getElementById('w-ep-search');
        if (epSearchEl && episodes.length > 24) {
          epSearchEl.hidden = false;
          epSearchEl.addEventListener('input', () => paintSidebar(epSearchEl.value));
        }

        syncWatchEpisodeUI();
        if (streamLoadFailed && ((curEpObj && isEpisodeUnreleased(curEpObj, detailMeta)) || (!episodes.length && isEpisodeNumberUnreleased(episode, detailMeta)))) {
          player.showError(`Episode ${episode} hasn't aired yet (${formatEpisodeReleaseHint(curEpObj, detailMeta)}).`);
        }
        loadSkipForCurrentEpisode(epAbort.signal);
      })
      .catch((err) => {
        if (err && err.status === 403) {
          if (state.activePlayer) {
            state.activePlayer.destroy();
            state.activePlayer = null;
          }
          renderAdultContentGate({ forceMinor: true });
        }
      });

    await Promise.all([detailPromise, loadEpisodeStreams()]);
  }

  // --- View 5: AniList Profile & Watchlist Manager (/profile) ---
  async function renderProfile(signal, params = null, navOpts = {}) {
    setNavActive('list');
    if (!state.authenticated) {
      renderLocalList();
      return;
    }

    const cachedProf = getCachedView('profile');
    const cancelSkeleton = cachedProf ? () => {} : showSkeletonAfter(140, skeletonProfile(), signal);
    let profile = cachedProf ? cachedProf.profile : null;
    let wl = cachedProf ? cachedProf.wl : null;
    const historyItems = localStore.getHistory();

    try {
      if (!profile || !wl) {
        [profile, wl] = await Promise.all([
          callAniListWithFallback(
            (al) => al.fetchProfile({ signal }),
            () => apiFetch('/api/profile', { signal, timeoutMs: 12000 }),
          ),
          callAniListWithFallback(
            (al) => al.fetchWatchlist({ userId: (state.profile && state.profile.id) || 0, signal }),
            () => apiFetch('/api/watchlist', { signal, timeoutMs: 12000 }),
          ),
        ]);
        setCachedView('profile', { profile, wl });
      }
      cancelSkeleton();
      if (signal.aborted) return;
      state.profile = profile;
      state.anilistFavorites = new Set((profile.favourites || []).map((m) => m.id));
      hydrateAniListLists(wl);
      updateAuthUI();
    } catch (err) {
      cancelSkeleton();
      if (err.name === 'AbortError') return;
      if (err.status === 401) {
        return;
      }
      if (state.profile && state.anilistLists) {
        profile = state.profile;
        wl = { source: 'anilist', lists_by_status: state.anilistLists, groups: [] };
        showToast('AniList temporarily unreachable; showing cached data');
      } else {
        await renderLocalList(`AniList is temporarily unreachable (${err.message}). Showing your local history and saved list.`);
        return;
      }
    }

    setPageMeta(`${profile.name} · ani-web`, `${profile.name}'s AniList profile, stats, and watchlist on ani-web.`);
    const stats = profile.stats || {};
    const daysWatched = ((stats.minutes_watched || 0) / 1440).toFixed(1);
    const topGenres = (stats.genres || []).slice(0, 6);
    const totalGenreCount = topGenres.reduce((acc, g) => acc + (g.count || 0), 0) || 1;
    const statusStats = (stats.statuses || []).filter((s) => s.count > 0);
    const totalStatusCount = statusStats.reduce((acc, s) => acc + (s.count || 0), 0) || 1;
    const visibleFavs = (profile.favourites || []).filter(isVisibleUnderNsfw);
    const visibleHistory = historyItems.filter(isVisibleUnderNsfw);

    const profSnap = navState.profileSnapshot;
    const requestedTab = params ? (params.get('tab') || '') : '';
    const WL_PAGE_SIZE = 48;
    let activeTab = requestedTab || (profSnap && profSnap.activeTab) || 'CURRENT';
    let filterText = (profSnap && profSnap.filterText) || '';
    let sortBy = (profSnap && profSnap.sortBy) || 'updated';
    let visibleLimit = (profSnap && profSnap.visibleLimit) || WL_PAGE_SIZE;
    let viewMode = localStorage.getItem('ani_web_wl_view') || 'list';
    let activityItems = (profSnap && Array.isArray(profSnap.activityItems)) ? profSnap.activityItems.slice() : [];
    let activityPage = (profSnap && profSnap.activityPage) || 1;
    let activityHasNext = Boolean(profSnap && profSnap.activityHasNext);
    let activityLoaded = Boolean(profSnap && profSnap.activityLoaded);
    let activityLoading = false;
    let activityError = '';
    let currentFilteredList = [];
    let renderedClientCount = 0;
    let renderedActivityCount = 0;

    const profBannerCss = safeCssUrl(profile.banner_image);
    const profAvatarSafe = safeUrl(profile.avatar_large);
    const profSiteSafe = safeUrl(profile.site_url);

    appEl.innerHTML = `
      <div>
        <section class="profile-banner" style="${profBannerCss ? `background-image:url('${profBannerCss}')` : ''}">
          <div class="profile-banner-inner">
            <div class="profile-ident">
              ${profAvatarSafe ? `<img class="profile-avatar lazy-img" src="${esc(profAvatarSafe)}" alt="${esc(profile.name)}">` : ''}
              <div>
                <h1 class="profile-name">${esc(profile.name)}</h1>
                ${profile.about ? `<p class="profile-bio">${esc(profile.about)}</p>` : ''}
              </div>
            </div>
            <div class="hero-actions">
              ${profSiteSafe ? `<a class="btn btn-secondary btn-sm" href="${esc(profSiteSafe)}" target="_blank" rel="noopener">${ICONS.external}<span>AniList Profile</span></a>` : ''}
              <button type="button" class="btn btn-secondary btn-sm" id="prof-signout">Sign Out</button>
            </div>
          </div>
        </section>

        <div class="page-wrap">
          <div class="stats-grid">
            <div class="stat-card"><div class="stat-val accent">${Number(stats.count) || 0}</div><div class="stat-label">Total Anime</div></div>
            <div class="stat-card"><div class="stat-val">${Number(stats.episodes_watched) || 0}</div><div class="stat-label">Episodes Watched</div></div>
            <div class="stat-card"><div class="stat-val">${esc(daysWatched)}</div><div class="stat-label">Days Watched</div></div>
            <div class="stat-card"><div class="stat-val">${stats.mean_score ? Number(stats.mean_score).toFixed(1) : 'N/A'}</div><div class="stat-label">Mean Score</div></div>
          </div>

          ${(statusStats.length || topGenres.length) ? `
            <div class="bars-grid">
              ${statusStats.length ? `
                <div class="genre-bar-wrap">
                  <div class="section-title" style="font-size:15px">List Distribution</div>
                  <div class="genre-bar">
                    ${statusStats.map((s) => `<div style="width:${((s.count / totalStatusCount) * 100).toFixed(2)}%;background:${STATUS_COLORS[s.status] || '#687082'}" title="${esc(STATUS_LABELS[s.status] || s.status)}: ${s.count}"></div>`).join('')}
                  </div>
                  <div class="genre-legend">
                    ${statusStats.map((s) => `<span><span class="genre-dot" style="background:${STATUS_COLORS[s.status] || '#687082'}"></span>${esc(STATUS_LABELS[s.status] || s.status)} (${s.count})</span>`).join('')}
                  </div>
                </div>
              ` : ''}
              ${topGenres.length ? `
                <div class="genre-bar-wrap">
                  <div class="section-title" style="font-size:15px">Top Genres</div>
                  <div class="genre-bar">
                    ${topGenres.map((g, i) => `<div style="width:${((g.count / totalGenreCount) * 100).toFixed(2)}%;background:${GENRE_COLORS[i % GENRE_COLORS.length]}" title="${esc(g.genre)}: ${g.count}"></div>`).join('')}
                  </div>
                  <div class="genre-legend">
                    ${topGenres.map((g, i) => `<span><span class="genre-dot" style="background:${GENRE_COLORS[i % GENRE_COLORS.length]}"></span>${esc(g.genre)} (${g.count}${g.mean_score ? ` · ${Number(g.mean_score).toFixed(0)}%` : ''})</span>`).join('')}
                  </div>
                </div>
              ` : ''}
            </div>
          ` : ''}

          ${visibleFavs.length ? renderCarouselSection(`Favorites (${visibleFavs.length})`, visibleFavs, visibleFavs.length > 4 ? '/favorites' : '') : ''}

          <div class="tabs-bar" id="wl-tabs">
            ${Object.entries(STATUS_LABELS).map(([k, lbl]) => `
              <button type="button" class="tab-btn ${k === activeTab ? 'is-active' : ''}" data-wtab="${k}">
                ${lbl} <span class="tab-count" data-tcount="${k}">${(((state.anilistLists || {})[k] || []).filter(isVisibleUnderNsfw)).length}</span>
              </button>
            `).join('')}
            ${(state.anilistCustomLists || []).map((cg, idx) => `
              <button type="button" class="tab-btn" data-wtab="CUSTOM:${idx}">
                ${esc(cg.name)} <span class="tab-count">${((cg.entries || []).filter(isVisibleUnderNsfw)).length}</span>
              </button>
            `).join('')}
            <button type="button" class="tab-btn" data-wtab="HISTORY">
              History <span class="tab-count" data-tcount="HISTORY">${visibleHistory.length}</span>
            </button>
            <button type="button" class="tab-btn ${activeTab === 'ACTIVITY' ? 'is-active' : ''}" data-wtab="ACTIVITY">
              Activity
            </button>
          </div>

          <div class="wl-toolbar">
            <input type="search" class="filter-input" id="wl-filter" placeholder="Filter list by title..." aria-label="Filter list by title" value="${esc(filterText)}">
            <select class="filter-select" id="wl-sort" aria-label="Sort list" ${activeTab === 'HISTORY' || activeTab === 'ACTIVITY' ? 'hidden' : ''}>
              <option value="updated" ${sortBy === 'updated' ? 'selected' : ''}>Last Updated</option>
              <option value="score" ${sortBy === 'score' ? 'selected' : ''}>Highest Score</option>
              <option value="title" ${sortBy === 'title' ? 'selected' : ''}>Title (A-Z)</option>
              <option value="progress" ${sortBy === 'progress' ? 'selected' : ''}>Progress</option>
            </select>
            <div class="ep-view-toggle" id="wl-view-toggle" role="group" aria-label="List layout" ${activeTab === 'HISTORY' || activeTab === 'ACTIVITY' ? 'hidden' : ''}>
              <button type="button" class="${viewMode === 'list' ? 'is-active' : ''}" data-wl-view="list" title="List view" aria-label="List view">${ICONS.list}</button>
              <button type="button" class="${viewMode === 'grid' ? 'is-active' : ''}" data-wl-view="grid" title="Grid view" aria-label="Grid view">${ICONS.grid}</button>
            </div>
          </div>

          <div id="wl-rows"></div>
          <div class="load-more-wrap" id="wl-more" hidden></div>
        </div>
      </div>
    `;

    bindCardClicks(appEl);
    initCarousels(appEl);
    bindLazyImages(appEl);

    document.getElementById('prof-signout').addEventListener('click', async () => {
      await signOut(true);
      navigate('/');
    });

    const syncTabCounts = () => {
      const liveLists = state.anilistLists || {};
      const liveCustom = state.anilistCustomLists || [];
      Object.keys(STATUS_LABELS).forEach((k) => {
        const el = document.querySelector(`[data-tcount="${k}"]`);
        if (el) el.textContent = String((liveLists[k] || []).filter(isVisibleUnderNsfw).length);
      });
      liveCustom.forEach((cg, idx) => {
        const btn = document.querySelector(`#wl-tabs [data-wtab="CUSTOM:${idx}"] .tab-count`);
        if (btn) btn.textContent = String((cg.entries || []).filter(isVisibleUnderNsfw).length);
      });
      const histEl = document.querySelector('[data-tcount="HISTORY"]');
      if (histEl) histEl.textContent = String(localStore.getHistory().filter(isVisibleUnderNsfw).length);
    };

    const rowsHost = document.getElementById('wl-rows');
    const moreHost = document.getElementById('wl-more');
    let pager = null;

    const filterActivities = (list) => list
      .filter((a) => !a.media || isVisibleUnderNsfw(a.media))
      .filter((a) => !filterText || ((a.media && a.media.title) || '').toLowerCase().includes(filterText));

    const renderActivityRowsHTML = (slice) => slice.map((a) => {
      const m = a.media || { id: 0, title: 'Anime' };
      const poster = safeUrl(m.poster_url || '');
      const statusText = [a.status, a.progress].filter(Boolean).join(' ');
      const timeStr = a.created_at ? new Date(a.created_at * 1000).toLocaleDateString(undefined, { month: 'short', day: 'numeric', year: 'numeric' }) : '';
      return `
        <div class="wl-row wl-row--activity" data-act-id="${Number(a.id) || 0}">
          ${poster ? `<img class="wl-thumb lazy-img" src="${esc(poster)}" alt="" loading="lazy">` : '<div class="wl-thumb"></div>'}
          <div class="wl-meta">
            <div class="wl-title" data-resolve-al="${Number(m.id) || ''}" data-resolve-title="${esc(m.title)}" data-resolve-adult="${(m.is_adult || m.isAdult) ? '1' : '0'}" tabindex="0" role="button">${esc(m.title)}</div>
            <div class="wl-sub"><span>${esc(statusText || 'Updated list')}</span></div>
          </div>
          <div class="wl-act-time">${esc(timeStr)}</div>
          <button type="button" class="wl-del-btn" data-del-act="${Number(a.id) || 0}" title="Delete from AniList profile activity" aria-label="Delete activity">${ICONS.trash}</button>
        </div>
      `;
    }).join('');

    const bindActivityRowHandlers = (root) => {
      bindCardClicks(root);
      root.querySelectorAll('[data-del-act]').forEach((b) => {
        b.addEventListener('click', async () => {
          const actId = Number(b.getAttribute('data-del-act'));
          if (!actId) return;
          b.disabled = true;
          try {
            await callAniListWithFallback(
              async (al) => {
                const out = await al.deleteActivity(actId);
                notifyServerSync('activity');
                return out;
              },
              () => apiFetch(`/api/anilist/activities/${actId}`, { method: 'DELETE' }),
            );
            activityItems = activityItems.filter((it) => it.id !== actId);
            const rowEl = b.closest('[data-act-id]');
            if (rowEl) rowEl.remove();
            renderedActivityCount = Math.max(0, renderedActivityCount - 1);
            if (!rowsHost.querySelector('.wl-row--activity')) paintRows();
            else if (pager) pager.update();
            showToast('Deleted activity from AniList');
          } catch (err) {
            b.disabled = false;
            showToast(err.message || 'Could not delete activity', true);
          }
        });
      });
    };

    const renderHistoryRowsHTML = (slice) => slice.map((h) => {
      const poster = safeUrl(h.poster_url || '');
      return `
      <div class="wl-row wl-row--history">
        ${poster ? `<img class="wl-thumb lazy-img" src="${esc(poster)}" alt="" loading="lazy">` : '<div class="wl-thumb"></div>'}
        <div class="wl-meta">
          <div class="wl-title" data-show-id="${esc(h.miruro_id || '')}" data-resolve-al="${esc(h.anilist_id || '')}" data-resolve-title="${esc(h.title)}" data-resolve-ep="${esc(h.episode)}" data-resolve-adult="${h.is_adult ? '1' : '0'}" tabindex="0" role="button">${esc(h.title)}</div>
          <div class="wl-sub">EP ${esc(h.episode)}${h.position_sec > 5 ? ` · ${fmtTimeShort(h.position_sec)}` : ''}</div>
        </div>
        <button type="button" class="wl-del-btn" data-del-hist="${esc(h.anilist_id || h.miruro_id)}" title="Remove from history" aria-label="Remove from history">${ICONS.close}</button>
      </div>
    `;
    }).join('');

    const bindHistoryRowHandlers = (root) => {
      bindCardClicks(root);
      root.querySelectorAll('[data-del-hist]').forEach((b) => {
        b.addEventListener('click', () => {
          const id = b.getAttribute('data-del-hist');
          localStore.removeHistory(id);
          deleteServerProgress(id);
          paintRows();
        });
      });
    };

    const renderEntryRowsHTML = (slice, mode) => {
      if (mode === 'grid') {
        return slice.map((e) => renderPosterCard(e.media || { id: e.media_id, title: `Anime #${e.media_id}` })).join('');
      }
      return slice.map((e) => {
        const m = e.media || { id: e.media_id, title: `Anime #${e.media_id}` };
        const poster = safeUrl(m.poster_url || '');
        const total = m.episodes || '?';
        const nextEp = m.episodes && e.progress >= m.episodes ? e.progress : (e.progress || 0) + 1;
        const futureAiring = isNextAiringFuture(m.next_airing);
        const airedEp = futureAiring && m.next_airing.episode > 1 ? m.next_airing.episode - 1 : 0;
        const epsBehind = airedEp > 0 ? Math.max(0, airedEp - (e.progress || 0)) : 0;
        const nextEpUnreleased = m.status === 'NOT_YET_RELEASED' || e.status === 'PLANNING' || isEpisodeNumberUnreleased(nextEp, m);
        const subMeta = [formatMediaFormat(m.format), m.season_year || '', m.average_score ? `${m.average_score}%` : ''].filter(Boolean).join(' · ');
        return `
          <div class="wl-row" data-entry-id="${Number(e.id) || 0}" data-media-id="${Number(e.media_id) || 0}">
            ${poster ? `<img class="wl-thumb lazy-img" src="${esc(poster)}" alt="" loading="lazy">` : '<div class="wl-thumb"></div>'}
            <div class="wl-meta">
              <div class="wl-title" data-resolve-al="${Number(m.id) || 0}" data-resolve-title="${esc(m.title)}" data-resolve-ep="${nextEpUnreleased ? '' : esc(nextEp)}" data-resolve-adult="${(m.is_adult || m.isAdult) ? '1' : '0'}" tabindex="0" role="button">${esc(m.title)}</div>
              <div class="wl-sub">
                <span>${esc(subMeta)}</span>
                ${epsBehind > 0 ? `<span class="meta-pill meta-pill--compact is-anilist">${epsBehind} behind</span>` : ''}
                ${e.status === 'CURRENT' && epsBehind === 0 && futureAiring ? `<span class="meta-pill meta-pill--compact is-teal">EP ${Number(m.next_airing.episode) || 0} in ${esc(fmtCountdown(m.next_airing.time_until_airing))}</span>` : ''}
                ${e.repeat > 0 ? `<span class="meta-pill meta-pill--compact">${Number(e.repeat) || 0}x</span>` : ''}
              </div>
              ${e.notes ? `<div class="wl-note" title="${esc(e.notes)}">${esc(e.notes)}</div>` : ''}
            </div>
            <div class="wl-prog">
              <span>${Number(e.progress) || 0} / ${esc(total)}</span>
              <button type="button" class="wl-plus-btn" data-plus="${Number(e.media_id) || 0}" data-total="${Number(m.episodes) || 0}">+1</button>
            </div>
            <select class="filter-select wl-score" data-score="${Number(e.media_id) || 0}" aria-label="Score">
              <option value="0">Score</option>
              ${[10, 9.5, 9, 8.5, 8, 7.5, 7, 6.5, 6, 5.5, 5, 4, 3, 2, 1].map((sc) => `<option value="${sc}" ${Math.abs((e.score || 0) - sc) < 0.05 ? 'selected' : ''}>${sc}</option>`).join('')}
            </select>
            <select class="filter-select wl-status" data-status="${Number(e.media_id) || 0}" aria-label="Status">
              ${Object.entries(STATUS_LABELS).map(([k, lbl]) => `<option value="${k}" ${e.status === k ? 'selected' : ''}>${esc(lbl)}</option>`).join('')}
            </select>
            <button type="button" class="wl-edit-btn" data-edit-mid="${Number(e.media_id) || 0}" title="Edit entry & notes" aria-label="Edit entry">${ICONS.edit}</button>
            <button type="button" class="wl-del-btn" data-del="${Number(e.id) || 0}" data-media="${Number(e.media_id) || 0}" title="Remove from AniList" aria-label="Remove from AniList">${ICONS.trash}</button>
          </div>
        `;
      }).join('');
    };

    const bindEntryRowHandlers = (root, mode) => {
      bindCardClicks(root, mode === 'grid' ? () => paintRows() : null);
      if (mode === 'grid') return;

      root.querySelectorAll('[data-edit-mid]').forEach((btn) => {
        btn.addEventListener('click', () => {
          const mid = Number(btn.getAttribute('data-edit-mid'));
          const entry = state.anilistEntries.get(mid);
          if (!entry) return;
          openAniListModal(entry.media || { id: mid, title: `Anime #${mid}` }, () => paintRows());
        });
      });

      root.querySelectorAll('[data-plus]').forEach((btn) => {
        btn.addEventListener('click', async () => {
          const mid = Number(btn.getAttribute('data-plus'));
          const total = Number(btn.getAttribute('data-total')) || 0;
          const entry = state.anilistEntries.get(mid);
          if (!entry) return;
          const next = (entry.progress || 0) + 1;
          const nextStatus = total > 0 && next >= total ? 'COMPLETED' : entry.status;
          const patch = { media_id: mid, progress: next, status: nextStatus };
          if (entry.status === 'REPEATING' && nextStatus === 'COMPLETED') {
            patch.repeat = (entry.repeat || 0) + 1;
          }
          try {
            const updated = await saveAniListEntry(patch);
            if (updated) {
              paintRows();
              showToast(`Updated progress to EP ${updated.progress}`);
            }
          } catch (err) {
            showToast(err.message, true);
          }
        });
      });

      root.querySelectorAll('[data-score]').forEach((sel) => {
        sel.addEventListener('change', async () => {
          const mid = Number(sel.getAttribute('data-score'));
          try {
            const updated = await saveAniListEntry({ media_id: mid, score: Number(sel.value) });
            if (updated) paintRows();
            showToast('Score updated');
          } catch (err) {
            showToast(err.message, true);
          }
        });
      });

      root.querySelectorAll('[data-status]').forEach((sel) => {
        sel.addEventListener('change', async () => {
          const mid = Number(sel.getAttribute('data-status'));
          const existing = state.anilistEntries.get(mid);
          const total = Number((existing && existing.media && existing.media.episodes) || 0);
          const payload = { media_id: mid, status: sel.value };
          if (sel.value === 'COMPLETED' && total > 0 && (!existing || (existing.progress || 0) < total)) {
            payload.progress = total;
            localStore.setEpisodeCompletedRange(mid, '', total, existing && existing.media ? existing.media : null);
            const rec = localStore.getHistoryEntry(mid, '');
            if (rec) pushServerProgress(rec, { force: true }).catch(() => {});
          }
          try {
            const updated = await saveAniListEntry(payload);
            if (updated) {
              paintRows();
              showToast(`Moved to ${STATUS_LABELS[updated.status]}`);
            }
          } catch (err) {
            showToast(err.message, true);
          }
        });
      });

      root.querySelectorAll('[data-del]').forEach((btn) => {
        let confirmDel = false;
        let confirmTimer = null;
        btn.addEventListener('click', async () => {
          if (!confirmDel) {
            confirmDel = true;
            btn.textContent = '?';
            btn.title = 'Click again to confirm removal';
            btn.classList.add('is-confirming');
            clearTimeout(confirmTimer);
            confirmTimer = setTimeout(() => {
              confirmDel = false;
              btn.innerHTML = ICONS.trash;
              btn.title = 'Remove from AniList';
              btn.classList.remove('is-confirming');
            }, 3000);
            return;
          }
          clearTimeout(confirmTimer);
          btn.disabled = true;
          const eid = Number(btn.getAttribute('data-del'));
          const mid = Number(btn.getAttribute('data-media'));
          try {
            const res = await deleteAniListEntry(eid, mid);
            if (mid) activityItems = activityItems.filter((a) => !a.media || Number(a.media.id) !== mid);
            paintRows();
            const actNote = res && res.activities_deleted > 0 ? ` (${res.activities_deleted} activity removed)` : '';
            showToast(`Removed from AniList${actNote}`);
          } catch (err) {
            btn.disabled = false;
            showToast(err.message, true);
          }
        });
      });
    };

    const loadActivities = async (append = false) => {
      if (activityLoading) return;
      const targetPage = append ? (activityPage + 1) : 1;
      activityLoading = true;
      activityError = '';
      if (!append) {
        activityPage = 1;
        activityHasNext = false;
        renderedActivityCount = 0;
        if (activeTab === 'ACTIVITY') {
          rowsHost.className = 'wl-list';
          rowsHost.innerHTML = `<div class="loading-msg">Loading AniList activity...</div>`;
        }
        if (pager) pager.reset();
      } else if (pager) {
        pager.update();
      }
      try {
        const res = await callAniListWithFallback(
          (al) => al.fetchActivities({ userId: (profile && profile.id) || 0, page: targetPage, perPage: 25, signal }),
          () => apiFetch(`/api/anilist/activities?page=${targetPage}&perPage=25`, { signal }),
        );
        if (signal.aborted) return;
        const incoming = (res && Array.isArray(res.activities)) ? res.activities : [];
        activityPage = targetPage;
        activityHasNext = Boolean(res && res.has_next_page);
        activityLoaded = true;
        activityError = '';
        if (append) {
          activityItems = activityItems.concat(incoming);
          if (activeTab === 'ACTIVITY') {
            const visibleNew = filterActivities(incoming);
            if (visibleNew.length) {
              const emptyEl = rowsHost.querySelector('.empty-msg');
              if (emptyEl) emptyEl.remove();
              rowsHost.className = 'wl-list';
              appendHTMLFragment(rowsHost, renderActivityRowsHTML(visibleNew), bindActivityRowHandlers);
              renderedActivityCount += visibleNew.length;
            }
          }
        } else {
          activityItems = incoming;
          if (activeTab === 'ACTIVITY') paintRows();
        }
      } catch (err) {
        if (err.name === 'AbortError') return;
        if (!append) {
          activityError = '';
          if (activeTab === 'ACTIVITY') {
            rowsHost.className = 'wl-list';
            rowsHost.innerHTML = `
              <div class="empty-msg">
                <p>Could not load activity: ${esc(err.message)}</p>
                <button type="button" class="btn btn-secondary btn-sm empty-msg-actions" id="act-retry-btn">Retry</button>
              </div>
            `;
            const rBtn = document.getElementById('act-retry-btn');
            if (rBtn) rBtn.addEventListener('click', () => loadActivities(false));
          }
        } else {
          activityError = err.message || 'Request failed';
        }
      } finally {
        activityLoading = false;
        if (activeTab === 'ACTIVITY' && pager) pager.update();
      }
    };

    const appendNextClientPage = () => {
      const prev = renderedClientCount;
      if (prev >= currentFilteredList.length) return;
      const next = Math.min(currentFilteredList.length, prev + WL_PAGE_SIZE);
      visibleLimit = Math.max(visibleLimit, next);
      const slice = currentFilteredList.slice(prev, next);
      renderedClientCount = next;
      if (activeTab === 'HISTORY') {
        appendHTMLFragment(rowsHost, renderHistoryRowsHTML(slice), bindHistoryRowHandlers);
      } else {
        appendHTMLFragment(rowsHost, renderEntryRowsHTML(slice, viewMode), (frag) => bindEntryRowHandlers(frag, viewMode));
      }
    };

    pager = createInfinitePager(moreHost, {
      loadMore: () => {
        if (activeTab === 'ACTIVITY') return loadActivities(true);
        appendNextClientPage();
      },
      getStatus: () => {
        if (activeTab === 'ACTIVITY') {
          return {
            hasMore: activityHasNext && activityLoaded,
            loading: activityLoading,
            error: activityError,
            shown: renderedActivityCount,
            total: 0,
            minForEndNote: 26,
          };
        }
        return {
          hasMore: renderedClientCount < currentFilteredList.length,
          loading: false,
          error: '',
          shown: renderedClientCount,
          total: currentFilteredList.length,
          minForEndNote: WL_PAGE_SIZE + 1,
        };
      },
    });

    const paintRows = () => {
      const liveLists = state.anilistLists || {};
      const liveCustom = state.anilistCustomLists || [];
      const sortEl = document.getElementById('wl-sort');
      const viewToggleEl = document.getElementById('wl-view-toggle');
      const hideListCtrls = activeTab === 'HISTORY' || activeTab === 'ACTIVITY';
      if (sortEl) sortEl.hidden = hideListCtrls;
      if (viewToggleEl) viewToggleEl.hidden = hideListCtrls;
      syncTabCounts();
      if (activeTab === 'ACTIVITY') {
        if (!activityLoaded && !activityLoading) {
          loadActivities(false);
          return;
        }
        rowsHost.className = 'wl-list';
        const filteredActs = filterActivities(activityItems);
        renderedActivityCount = filteredActs.length;
        if (!filteredActs.length) {
          rowsHost.innerHTML = `<div class="empty-msg">${activityItems.length ? 'No matching activity entries.' : 'No recent list activity on AniList.'}</div>`;
          pager.update();
          return;
        }
        rowsHost.innerHTML = renderActivityRowsHTML(filteredActs);
        bindActivityRowHandlers(rowsHost);
        pager.reset();
        return;
      }
      if (activeTab === 'HISTORY') {
        rowsHost.className = 'wl-list';
        currentFilteredList = localStore.getHistory()
          .filter(isVisibleUnderNsfw)
          .filter((h) => !filterText || (h.title || '').toLowerCase().includes(filterText));
        const shown = currentFilteredList.slice(0, visibleLimit);
        renderedClientCount = shown.length;
        rowsHost.innerHTML = shown.length ? renderHistoryRowsHTML(shown) : `<div class="empty-msg">No watch history yet.</div>`;
        bindHistoryRowHandlers(rowsHost);
        pager.reset();
        return;
      }

      const isCustom = activeTab.startsWith('CUSTOM:');
      let items = (isCustom
        ? ((liveCustom[Number(activeTab.slice(7))] && liveCustom[Number(activeTab.slice(7))].entries) || [])
        : (liveLists[activeTab] || [])
      ).filter(isVisibleUnderNsfw);

      if (filterText) {
        items = items.filter((e) => e.media && (e.media.title || '').toLowerCase().includes(filterText));
      }
      if (sortBy === 'score') items.sort((a, b) => (b.score || 0) - (a.score || 0));
      else if (sortBy === 'title') items.sort((a, b) => ((a.media && a.media.title) || '').localeCompare((b.media && b.media.title) || ''));
      else if (sortBy === 'progress') items.sort((a, b) => (b.progress || 0) - (a.progress || 0));
      else items.sort((a, b) => (b.updated_at || 0) - (a.updated_at || 0));

      currentFilteredList = items;
      if (!items.length) {
        renderedClientCount = 0;
        rowsHost.className = 'wl-list';
        rowsHost.innerHTML = `<div class="empty-msg">No anime in this list.</div>`;
        pager.reset();
        return;
      }

      const shown = items.slice(0, visibleLimit);
      renderedClientCount = shown.length;
      rowsHost.className = viewMode === 'grid' ? 'wl-grid' : 'wl-list';
      rowsHost.innerHTML = renderEntryRowsHTML(shown, viewMode);
      bindEntryRowHandlers(rowsHost, viewMode);
      pager.reset();
    };

    paintRows();
    state.onListsChanged = () => {
      activityLoaded = false;
      if (document.getElementById('wl-rows')) paintRows();
    };
    state.onSyncRefreshed = () => {
      activityLoaded = false;
      if (document.getElementById('wl-rows')) paintRows();
    };
    document.querySelectorAll('#wl-tabs [data-wtab]').forEach((btn) => {
      btn.classList.toggle('is-active', btn.getAttribute('data-wtab') === activeTab);
      btn.addEventListener('click', () => {
        activeTab = btn.getAttribute('data-wtab');
        visibleLimit = WL_PAGE_SIZE;
        document.querySelectorAll('#wl-tabs .tab-btn').forEach((b) => b.classList.toggle('is-active', b === btn));
        const nextRoute = activeTab && activeTab !== 'CURRENT'
          ? `/profile?tab=${encodeURIComponent(activeTab)}`
          : '/profile';
        replaceCurrentRouteUrl(nextRoute);
        paintRows();
      });
    });
    document.querySelectorAll('[data-wl-view]').forEach((btn) => {
      btn.addEventListener('click', () => {
        viewMode = btn.getAttribute('data-wl-view');
        localStorage.setItem('ani_web_wl_view', viewMode);
        document.querySelectorAll('[data-wl-view]').forEach((b) => b.classList.toggle('is-active', b === btn));
        paintRows();
      });
    });
    document.getElementById('wl-filter').addEventListener('input', (e) => {
      filterText = e.target.value.trim().toLowerCase();
      visibleLimit = WL_PAGE_SIZE;
      paintRows();
    });
    document.getElementById('wl-sort').addEventListener('change', (e) => {
      sortBy = e.target.value;
      visibleLimit = WL_PAGE_SIZE;
      paintRows();
    });

    state.onSaveViewState = () => {
      navState.profileSnapshot = {
        activeTab,
        filterText,
        sortBy,
        visibleLimit,
        activityItems,
        activityPage,
        activityHasNext,
        activityLoaded,
        scrollY: getScrollY(),
      };
    };
    if (navOpts.isPop) {
      const targetY = Number.isFinite(navOpts.targetScrollY) ? navOpts.targetScrollY : ((profSnap && profSnap.scrollY) || 0);
      restoreScrollY(targetY);
    } else {
      setScrollY(0);
    }
  }

  // --- View 6: Local Watchlist & History Fallback (/list when signed out) ---
  async function renderLocalList(customNotice = '', navOpts = {}) {
    setNavActive('list');
    setPageMeta('My List · ani-web', 'Your local watch history and saved anime watchlist on ani-web.');
    let hist = localStore.getHistory().filter(isVisibleUnderNsfw);
    let wl = localStore.getWatchlist().filter(isVisibleUnderNsfw);
    const LOCAL_PAGE_SIZE = 48;
    let activeLocalTab = hist.length > 0 || wl.length === 0 ? 'history' : 'watchlist';
    let shownCount = 0;
    const isDemoted = !state.authenticated && localStorage.getItem(DEMOTED_KEY) === '1';
    const noticeMsg = customNotice || (isDemoted
      ? 'Your AniList session expired. Your watch history and saved list are stored locally; sign in again to resume syncing across devices.'
      : '');
    appEl.innerHTML = `
      <div class="page-wrap">
        <div class="browse-header">
          <h1 class="page-title">My List</h1>
          <div class="filter-row">
            <button type="button" class="btn btn-secondary btn-sm" id="local-clear-hist" ${activeLocalTab === 'history' && hist.length ? '' : 'hidden'}>Clear History</button>
            ${state.authConfigured && !state.authenticated ? `<button type="button" class="btn btn-anilist btn-sm" id="list-login-btn">${isDemoted ? 'Sign In to Sync' : 'Sign In'}</button>` : ''}
          </div>
        </div>
        ${noticeMsg ? `<div class="session-notice">${esc(noticeMsg)}</div>` : ''}
        <div class="tabs-bar" id="local-tabs">
          <button type="button" class="tab-btn ${activeLocalTab === 'history' ? 'is-active' : ''}" data-ltab="history">
            History <span class="tab-count" id="local-hist-count">${hist.length}</span>
          </button>
          <button type="button" class="tab-btn ${activeLocalTab === 'watchlist' ? 'is-active' : ''}" data-ltab="watchlist">
            Saved <span class="tab-count" id="local-wl-count">${wl.length}</span>
          </button>
        </div>
        <div class="poster-grid" id="local-list-grid"></div>
        <div class="load-more-wrap" id="local-list-more" hidden></div>
      </div>
    `;

    const grid = document.getElementById('local-list-grid');
    const moreEl = document.getElementById('local-list-more');
    const clearHistBtn = document.getElementById('local-clear-hist');

    const getActiveItems = () => (activeLocalTab === 'history' ? hist : wl);
    const syncLocalCounts = () => {
      const hc = document.getElementById('local-hist-count');
      const wc = document.getElementById('local-wl-count');
      if (hc) hc.textContent = String(hist.length);
      if (wc) wc.textContent = String(wl.length);
      if (clearHistBtn) clearHistBtn.hidden = !(activeLocalTab === 'history' && hist.length > 0);
    };

    const renderLocalCardsHTML = (slice) => {
      if (activeLocalTab === 'history') {
        return slice.map((h) => {
          const rid = h.anilist_id || h.miruro_id || '';
          return `
          <article class="poster-card" data-show-id="${esc(h.miruro_id || '')}" data-resolve-al="${esc(h.anilist_id || '')}" data-resolve-title="${esc(h.title)}" data-resolve-ep="${esc(h.episode)}" data-resolve-adult="${h.is_adult ? '1' : '0'}" tabindex="0" role="button">
            <div class="poster-frame">
              ${safeUrl(h.poster_url) ? `<img class="lazy-img" src="${esc(safeUrl(h.poster_url))}" alt="${esc(h.title)}" loading="lazy">` : '<div class="poster-fallback"></div>'}
              <div class="poster-hover-play"><span class="poster-hover-play-circle">${ICONS.playLg}</span></div>
              ${rid ? `<button type="button" class="continue-remove" data-remove-local-hist="${esc(rid)}" title="Remove from history" aria-label="Remove from history">${ICONS.close}</button>` : ''}
              <span class="card-badge">EP ${esc(h.episode)}</span>
            </div>
            <div class="poster-title">${esc(h.title)}</div>
          </article>
        `;
        }).join('');
      }
      return slice.map((w) => {
        const wid = String(w.anilist_id || w.id || '');
        const adult = Boolean(w.is_adult || w.isAdult);
        const poster = safeUrl(w.poster_url || '');
        return `
          <article class="poster-card" data-resolve-al="${esc(wid)}" data-resolve-title="${esc(w.title)}" data-resolve-adult="${adult ? '1' : '0'}" tabindex="0" role="button">
            <div class="poster-frame">
              ${poster ? `<img class="lazy-img" src="${esc(poster)}" alt="${esc(w.title)}" loading="lazy">` : '<div class="poster-fallback"></div>'}
              <div class="poster-hover-play"><span class="poster-hover-play-circle">${ICONS.playLg}</span></div>
              ${wid ? `<button type="button" class="continue-remove" data-remove-local-wl="${esc(wid)}" title="Remove from saved" aria-label="Remove from saved">${ICONS.close}</button>` : ''}
            </div>
            <div class="poster-title">${esc(w.title)}</div>
          </article>
        `;
      }).join('');
    };

    const bindLocalListHandlers = (root) => {
      bindCardClicks(root);
      root.querySelectorAll('[data-remove-local-hist]').forEach((btn) => {
        btn.addEventListener('click', (e) => {
          e.stopPropagation();
          const id = btn.getAttribute('data-remove-local-hist');
          localStore.removeHistory(id);
          hist = localStore.getHistory().filter(isVisibleUnderNsfw);
          syncLocalCounts();
          paintLocalList();
          showToast('Removed from history');
        });
      });
      root.querySelectorAll('[data-remove-local-wl]').forEach((btn) => {
        btn.addEventListener('click', (e) => {
          e.stopPropagation();
          const id = btn.getAttribute('data-remove-local-wl');
          localStore.removeWatchlist(id);
          wl = localStore.getWatchlist().filter(isVisibleUnderNsfw);
          syncLocalCounts();
          paintLocalList();
          showToast('Removed from Saved');
        });
      });
    };

    const appendNextLocalPage = () => {
      const items = getActiveItems();
      if (shownCount >= items.length) return;
      const next = Math.min(items.length, shownCount + LOCAL_PAGE_SIZE);
      const slice = items.slice(shownCount, next);
      shownCount = next;
      appendHTMLFragment(grid, renderLocalCardsHTML(slice), bindLocalListHandlers);
    };

    const pager = createInfinitePager(moreEl, {
      loadMore: appendNextLocalPage,
      getStatus: () => {
        const items = getActiveItems();
        return {
          hasMore: shownCount < items.length,
          loading: false,
          error: '',
          shown: shownCount,
          total: items.length,
          minForEndNote: LOCAL_PAGE_SIZE + 1,
        };
      },
    });

    const paintLocalList = () => {
      syncLocalCounts();
      const items = getActiveItems();
      const shown = items.slice(0, LOCAL_PAGE_SIZE);
      shownCount = shown.length;
      grid.innerHTML = shown.length
        ? renderLocalCardsHTML(shown)
        : `<div class="empty-msg">${activeLocalTab === 'history' ? 'No watch history yet.' : 'No anime saved yet.'}</div>`;
      bindLocalListHandlers(grid);
      pager.reset();
    };

    if (clearHistBtn) {
      let confirmClear = false;
      let clearTimer = null;
      clearHistBtn.addEventListener('click', () => {
        if (!confirmClear) {
          confirmClear = true;
          clearHistBtn.textContent = 'Confirm Clear?';
          clearTimeout(clearTimer);
          clearTimer = setTimeout(() => {
            confirmClear = false;
            clearHistBtn.textContent = 'Clear History';
          }, 3000);
          return;
        }
        clearTimeout(clearTimer);
        confirmClear = false;
        clearHistBtn.textContent = 'Clear History';
        localStore.clearHistory();
        hist = [];
        paintLocalList();
        showToast('Watch history cleared');
      });
    }

    document.querySelectorAll('#local-tabs [data-ltab]').forEach((btn) => {
      btn.addEventListener('click', () => {
        activeLocalTab = btn.getAttribute('data-ltab');
        document.querySelectorAll('#local-tabs .tab-btn').forEach((b) => b.classList.toggle('is-active', b === btn));
        paintLocalList();
      });
    });

    paintLocalList();
    if (navOpts.isPop && Number.isFinite(navOpts.targetScrollY)) {
      restoreScrollY(navOpts.targetScrollY);
    } else {
      setScrollY(0);
    }
    const lb = document.getElementById('list-login-btn');
    if (lb) lb.addEventListener('click', startAniListLogin);
  }

  // --- View 6b: All Favorites (/favorites) ---
  async function renderFavorites(signal, navOpts = {}) {
    setNavActive('list');
    if (!state.authenticated) {
      renderLocalList();
      return;
    }
    const cachedProf = getCachedView('profile');
    const cancelSkeleton = cachedProf ? () => {} : showSkeletonAfter(140, skeletonProfile(), signal);
    let profile = cachedProf ? cachedProf.profile : null;
    try {
      if (!profile) {
        const [p, wl] = await Promise.all([
          callAniListWithFallback(
            (al) => al.fetchProfile({ signal }),
            () => apiFetch('/api/profile', { signal }),
          ),
          callAniListWithFallback(
            (al) => al.fetchWatchlist({ userId: (state.profile && state.profile.id) || 0, signal }),
            () => apiFetch('/api/watchlist', { signal }),
          ),
        ]);
        profile = p;
        setCachedView('profile', { profile: p, wl });
        hydrateAniListLists(wl);
      }
      cancelSkeleton();
      if (signal.aborted) return;
      state.profile = profile;
      state.anilistFavorites = new Set((profile.favourites || []).map((m) => m.id));
    } catch (err) {
      cancelSkeleton();
      if (err.name === 'AbortError') return;
      appEl.innerHTML = `<div class="page-wrap"><div class="empty-msg">Could not load favorites: ${esc(err.message)}</div></div>`;
      return;
    }

    const baseFavs = (profile.favourites || []).filter(isVisibleUnderNsfw);
    setPageMeta(`Favorites (${baseFavs.length}) · ani-web`, `${profile.name}'s favorite anime on ani-web.`);
    const FAV_PAGE_SIZE = 48;
    let favQuery = '';
    let favSort = 'order';
    let currentFavs = [];
    let favLimit = FAV_PAGE_SIZE;
    let renderedFavCount = 0;

    appEl.innerHTML = `
      <div class="page-wrap">
        <div class="browse-header">
          <div style="display:flex;align-items:center;gap:12px;flex-wrap:wrap">
            <a href="/profile" class="fav-back-link">${ICONS.chevLeft}<span>Profile</span></a>
            <h1 class="page-title">Favorites</h1>
          </div>
          <span class="meta-muted" id="fav-count">${baseFavs.length} shown</span>
        </div>
        <div class="wl-toolbar">
          <input type="search" class="filter-input" id="fav-filter" placeholder="Filter favorites..." aria-label="Filter favorites">
          <select class="filter-select" id="fav-sort" aria-label="Sort favorites">
            <option value="order">AniList Order</option>
            <option value="score">Highest Score</option>
            <option value="title">Title (A-Z)</option>
            <option value="year">Newest Year</option>
          </select>
        </div>
        <div class="poster-grid" id="fav-grid"></div>
        <div class="load-more-wrap" id="fav-more" hidden></div>
      </div>
    `;

    const gridEl = document.getElementById('fav-grid');
    const countEl = document.getElementById('fav-count');
    const favMoreEl = document.getElementById('fav-more');

    const appendNextFavPage = () => {
      if (renderedFavCount >= currentFavs.length) return;
      const next = Math.min(currentFavs.length, renderedFavCount + FAV_PAGE_SIZE);
      const slice = currentFavs.slice(renderedFavCount, next);
      renderedFavCount = next;
      favLimit = Math.max(favLimit, next);
      appendHTMLFragment(gridEl, slice.map(renderPosterCard).join(''), (frag) => bindCardClicks(frag));
    };

    const pager = createInfinitePager(favMoreEl, {
      loadMore: appendNextFavPage,
      getStatus: () => ({
        hasMore: renderedFavCount < currentFavs.length,
        loading: false,
        error: '',
        shown: renderedFavCount,
        total: currentFavs.length,
        minForEndNote: FAV_PAGE_SIZE + 1,
      }),
    });

    const paintFavs = () => {
      let list = baseFavs.slice();
      if (favQuery) {
        const f = favQuery.toLowerCase();
        list = list.filter((m) => (m.title || m.english_title || m.romaji_title || '').toLowerCase().includes(f));
      }
      if (favSort === 'score') list.sort((a, b) => (b.average_score || 0) - (a.average_score || 0));
      else if (favSort === 'title') list.sort((a, b) => (a.title || '').localeCompare(b.title || ''));
      else if (favSort === 'year') list.sort((a, b) => (b.season_year || 0) - (a.season_year || 0));

      currentFavs = list;
      const shown = currentFavs.slice(0, favLimit);
      renderedFavCount = shown.length;
      if (countEl) countEl.textContent = `${currentFavs.length} shown`;
      gridEl.innerHTML = shown.length
        ? shown.map(renderPosterCard).join('')
        : `<div class="empty-msg">${baseFavs.length ? 'No favorites match this filter.' : 'No favorites saved yet.'}</div>`;
      bindCardClicks(gridEl);
      pager.reset();
    };

    paintFavs();
    document.getElementById('fav-filter').addEventListener('input', (e) => {
      favQuery = e.target.value.trim();
      favLimit = FAV_PAGE_SIZE;
      paintFavs();
    });
    document.getElementById('fav-sort').addEventListener('change', (e) => {
      favSort = e.target.value;
      favLimit = FAV_PAGE_SIZE;
      paintFavs();
    });
    if (navOpts.isPop && Number.isFinite(navOpts.targetScrollY)) {
      restoreScrollY(navOpts.targetScrollY);
    } else {
      setScrollY(0);
    }
  }

  // --- View 7: Airing Schedule (/schedule) ---
  async function renderSchedule(signal, params = null, navOpts = {}) {
    setNavActive('schedule');
    setPageMeta('Airing Schedule · ani-web', 'Upcoming anime simulcast schedule and episode countdowns on ani-web.');
    const schedSig = `${normalizeRoute()}|nsfw=${nsfwQuery()}`;
    const schedSnap = navState.scheduleSnapshot;
    const canRestoreSched = Boolean(schedSnap && schedSnap.sig === schedSig && Array.isArray(schedSnap.cachedSlots));
    let range = canRestoreSched ? schedSnap.range : (params && params.get('range') === 'today' ? 'today' : 'week');
    let onlyMyList = canRestoreSched ? schedSnap.onlyMyList : Boolean(state.authenticated && params && params.get('mylist') === '1');

    appEl.innerHTML = `
      <div class="page-wrap">
        <div class="browse-header">
          <h1 class="page-title">Airing Schedule</h1>
          <div class="filter-row">
            <button type="button" class="chip ${range === 'week' ? 'is-active' : ''}" data-srange="week" aria-pressed="${range === 'week'}">Next 7 Days</button>
            <button type="button" class="chip ${range === 'today' ? 'is-active' : ''}" data-srange="today" aria-pressed="${range === 'today'}">Next 24 Hours</button>
            ${state.authenticated ? `<button type="button" class="chip is-anilist ${onlyMyList ? 'is-active' : ''}" id="sched-mylist" aria-pressed="${onlyMyList}">My List Only</button>` : ''}
          </div>
        </div>
        <form class="schedule-search" id="sched-search-form" role="search">
          <input type="search" class="filter-input" id="sched-q" placeholder="Search countdown for an anime..." aria-label="Search episode countdown">
          <button type="submit" class="btn btn-primary btn-sm">Check Countdown</button>
          <button type="button" class="btn btn-secondary btn-sm" id="sched-clear" hidden>Back to Calendar</button>
        </form>
        <div id="sched-host">${canRestoreSched ? '' : skeletonSchedule()}</div>
      </div>
    `;

    const host = document.getElementById('sched-host');
    let cachedSlots = canRestoreSched ? schedSnap.cachedSlots : [];
    let schedReqSeq = 0;
    let schedAbort = null;
    const nextSchedSignal = () => {
      if (schedAbort) {
        try { schedAbort.abort(); } catch { /* ignore */ }
      }
      schedAbort = new AbortController();
      if (signal) {
        if (signal.aborted) schedAbort.abort();
        else signal.addEventListener('abort', () => {
          try { schedAbort.abort(); } catch { /* ignore */ }
        }, { once: true });
      }
      return schedAbort.signal;
    };
    state.viewCleanups.push(() => {
      if (schedAbort) {
        try { schedAbort.abort(); } catch { /* ignore */ }
      }
    });

    const paintSlots = () => {
      let slots = cachedSlots.filter((s) => isVisibleUnderNsfw(s.media));
      if (state.authenticated && onlyMyList) {
        slots = slots.filter((s) => state.anilistEntries.has(Number(s.media.id)));
      }
      if (!slots.length) {
        host.innerHTML = `<div class="empty-msg">${onlyMyList ? 'No anime from My List airing in this window.' : 'No upcoming episodes found in this window.'}</div>`;
        return;
      }
      const byDay = new Map();
      slots.forEach((s) => {
        const day = new Date(s.airing_at * 1000).toLocaleDateString(undefined, { weekday: 'long', month: 'short', day: 'numeric' });
        if (!byDay.has(day)) byDay.set(day, []);
        byDay.get(day).push(s);
      });
      let html = '';
      byDay.forEach((daySlots, dayLabel) => {
        html += `
          <section class="section">
            <div class="section-head"><h2 class="section-title">${esc(dayLabel)}</h2></div>
            <div class="poster-grid">
              ${daySlots.map((s) => {
                const entry = state.anilistEntries.get(Number(s.media.id));
                const adult = Boolean(s.media.is_adult || s.media.isAdult);
                const poster = safeUrl(s.media.poster_url || '');
                return `
                  <article class="poster-card" data-resolve-al="${s.media.id}" data-resolve-title="${esc(s.media.title)}" data-resolve-adult="${adult ? '1' : '0'}" tabindex="0" role="button">
                    <div class="poster-frame">
                      ${poster ? `<img class="lazy-img" src="${esc(poster)}" alt="" loading="lazy">` : '<div class="poster-fallback"></div>'}
                      ${entry ? `<span class="poster-al-pill is-on-list">${esc(formatCardAniListLabel(entry))}</span>` : ''}
                      <span class="card-badge is-teal">EP ${s.episode} · ${esc(fmtCountdown(s.time_until_airing))}</span>
                    </div>
                    <div class="poster-title">${esc(s.media.title)}</div>
                    <div class="poster-sub">${new Date(s.airing_at * 1000).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })}</div>
                  </article>
                `;
              }).join('')}
            </div>
          </section>
        `;
      });
      host.innerHTML = html;
      bindCardClicks(host);
    };

    const loadRange = async () => {
      const reqSeq = ++schedReqSeq;
      const reqSignal = nextSchedSignal();
      host.innerHTML = skeletonSchedule();
      try {
        const res = await apiFetch(`/api/airing?range=${range}&nsfw=${nsfwQuery()}`, { signal: reqSignal });
        if (reqSeq !== schedReqSeq || reqSignal.aborted) return;
        cachedSlots = res.airing || [];
        paintSlots();
      } catch (err) {
        if (err.name !== 'AbortError' && reqSeq === schedReqSeq) {
          host.innerHTML = `<div class="empty-msg">Could not load schedule: ${esc(err.message)}</div>`;
        }
      }
    };

    const clearBtn = document.getElementById('sched-clear');
    const qInput = document.getElementById('sched-q');
    document.getElementById('sched-search-form').addEventListener('submit', async (e) => {
      e.preventDefault();
      const q = qInput.value.trim();
      if (!q) { clearBtn.hidden = true; loadRange(); return; }
      const reqSeq = ++schedReqSeq;
      const reqSignal = nextSchedSignal();
      clearBtn.hidden = false;
      host.innerHTML = `<div class="loading-msg">Checking episode countdown for "${esc(q)}"...</div>`;
      try {
        const res = await apiFetch(`/api/schedule?q=${encodeURIComponent(q)}`, { signal: reqSignal });
        if (reqSeq !== schedReqSeq || reqSignal.aborted) return;
        const list = res.countdowns || [];
        if (!list.length) {
          host.innerHTML = `<div class="empty-msg">No upcoming countdown found for "${esc(q)}".</div>`;
          return;
        }
        host.innerHTML = `<div class="schedule-list">${list.map((it) => {
          const title = it.english_title || it.romaji_title || q;
          const nextEp = it.next_sub_episode
            ? `Sub EP ${it.next_sub_episode}`
            : it.next_dub_episode
              ? `Dub EP ${it.next_dub_episode}`
              : '';
          const nextTime = it.next_sub_datetime || it.next_dub_datetime || 'Scheduled';
          return `
            <div class="schedule-row" data-resolve-title="${esc(title)}" tabindex="0" role="button">
              <div>
                <div class="schedule-name">${esc(title)}</div>
                <div class="schedule-sub">${esc(it.status || '')}</div>
              </div>
              <div class="schedule-ep">${esc(nextEp)}</div>
              <div class="schedule-time">${esc(nextTime)}</div>
            </div>
          `;
        }).join('')}</div>`;
        bindCardClicks(host);
      } catch (err) {
        if (err.name !== 'AbortError' && reqSeq === schedReqSeq) host.innerHTML = `<div class="empty-msg">${esc(err.message)}</div>`;
      }
    });
    clearBtn.addEventListener('click', () => {
      qInput.value = '';
      clearBtn.hidden = true;
      loadRange();
    });

    const syncSchedUrl = () => {
      const sp = new URLSearchParams();
      if (range === 'today') sp.set('range', 'today');
      if (onlyMyList) sp.set('mylist', '1');
      const nextRoute = `/schedule${sp.toString() ? '?' + sp.toString() : ''}`;
      replaceCurrentRouteUrl(nextRoute);
      navState.tabRoutes.schedule = nextRoute;
      navState.saveTabs();
    };

    const myListBtn = document.getElementById('sched-mylist');
    if (myListBtn) {
      myListBtn.addEventListener('click', () => {
        onlyMyList = !onlyMyList;
        myListBtn.classList.toggle('is-active', onlyMyList);
        myListBtn.setAttribute('aria-pressed', String(onlyMyList));
        syncSchedUrl();
        paintSlots();
      });
    }

    document.querySelectorAll('[data-srange]').forEach((btn) => {
      btn.addEventListener('click', () => {
        range = btn.getAttribute('data-srange');
        qInput.value = '';
        clearBtn.hidden = true;
        document.querySelectorAll('[data-srange]').forEach((b) => {
          const act = b === btn;
          b.classList.toggle('is-active', act);
          b.setAttribute('aria-pressed', String(act));
        });
        syncSchedUrl();
        loadRange();
      });
    });

    state.onListsChanged = () => {
      if (document.getElementById('sched-host') && clearBtn.hidden) paintSlots();
    };

    state.onSaveViewState = () => {
      navState.scheduleSnapshot = {
        sig: `${normalizeRoute()}|nsfw=${nsfwQuery()}`,
        range,
        onlyMyList,
        cachedSlots,
        scrollY: getScrollY(),
      };
    };

    if (canRestoreSched) {
      paintSlots();
      if (navOpts.isPop) {
        const targetY = Number.isFinite(navOpts.targetScrollY) ? navOpts.targetScrollY : schedSnap.scrollY;
        restoreScrollY(targetY);
      } else {
        setScrollY(0);
      }
    } else {
      setScrollY(0);
      loadRange();
    }
  }

  // --- Router ---
  function cleanupView() {
    clearInterval(state.heroTimer);
    clearTouchSelection();
    state.onModeChanged = null;
    state.onListsChanged = null;
    state.onGlobalSearch = null;
    state.onGlobalSearchInput = null;
    state.onSaveViewState = null;
    state.onSyncRefreshed = null;
    if (typeof state.closeActivePickers === 'function') {
      try { state.closeActivePickers({ fromPopstate: true }); } catch { /* ignore */ }
      state.closeActivePickers = null;
    }
    while (state.viewCleanups.length) {
      const fn = state.viewCleanups.pop();
      try { fn(); } catch { /* ignore */ }
    }
    while (modalStack.length) {
      closeModal(modalStack[modalStack.length - 1].id, { fromPopstate: true });
    }
    if (state.activePlayer) {
      state.activePlayer.destroy();
      state.activePlayer = null;
    }
    state.activeWatchSession = null;
    if (state.routeAbort) {
      state.routeAbort.abort();
    }
    state.routeAbort = new AbortController();
    return state.routeAbort.signal;
  }

  function safeDecodeURIComponent(s) {
    try {
      return decodeURIComponent(s);
    } catch {
      return s;
    }
  }

  async function router(opts = {}) {
    const force = Boolean(opts && opts.force);
    const isPop = Boolean(opts && opts.isPop);
    const currentRoute = normalizeRoute();
    if (!force && state.currentRouteHash === currentRoute) {
      return;
    }

    const histSt = window.history.state;
    const targetScrollY = isPop
      ? (histSt && histSt.__aniWeb
          ? (Number.isFinite(histSt.scrollY) ? histSt.scrollY : (navState.entryScrolls.get(histSt.key) || 0))
          : 0)
      : 0;

    if (!isPop && state.currentRouteHash) {
      saveCurrentScrollState();
    }
    if (state.currentRouteHash && typeof state.onSaveViewState === 'function') {
      try { state.onSaveViewState(); } catch { /* ignore */ }
    }

    const navSeq = ++state.navigationSeq;
    const { path, params } = parseRoute(currentRoute);

    if (!force && path.startsWith('/watch/') && state.activeWatchSession && state.activePlayer) {
      const parts = path.slice('/watch/'.length).split('/');
      const nextShowId = safeDecodeURIComponent(parts[0] || '');
      const nextEp = safeDecodeURIComponent(parts[1] || '1');
      if (nextShowId && nextShowId === state.activeWatchSession.showId) {
        state.currentRouteHash = currentRoute;
        startRouteProgress();
        try {
          await state.activeWatchSession.switchEpisode(nextEp, params, { isPop });
        } finally {
          doneRouteProgress();
        }
        return;
      }
    }

    const signal = cleanupView();
    state.currentRouteHash = currentRoute;

    const tab = getRouteTab(currentRoute);
    if (tab) {
      navState.tabRoutes[tab] = currentRoute;
      navState.saveTabs();
    }

    const navOpts = { isPop, targetScrollY, navSeq };
    startRouteProgress();

    try {
      if (path === '/' || path === '') {
        await renderHome(signal, navOpts);
      } else if (path === '/browse' || path === '/search') {
        await renderBrowse(params, signal, navOpts);
      } else if (path === '/schedule') {
        await renderSchedule(signal, params, navOpts);
      } else if (path === '/favorites') {
        await renderFavorites(signal, navOpts);
      } else if (path === '/profile') {
        await renderProfile(signal, params, navOpts);
      } else if (path === '/list') {
        if (state.authenticated) await renderProfile(signal, params, navOpts);
        else await renderLocalList('', navOpts);
      } else if (path.startsWith('/anilist/')) {
        const alId = safeDecodeURIComponent(path.slice('/anilist/'.length));
        await renderAnimeDetail('', params, signal, alId, navOpts);
      } else if (path.startsWith('/anime/')) {
        const showId = safeDecodeURIComponent(path.slice('/anime/'.length));
        await renderAnimeDetail(showId, params, signal, '', navOpts);
      } else if (path.startsWith('/watch/')) {
        const parts = path.slice('/watch/'.length).split('/');
        const showId = safeDecodeURIComponent(parts[0] || '');
        const episode = safeDecodeURIComponent(parts[1] || '1');
        await renderWatch(showId, episode, params, signal);
      } else {
        await renderHome(signal, navOpts);
      }
    } finally {
      doneRouteProgress();
    }
  }

  // --- Global Topbar & Keyboard Bindings ---
  function bindGlobalEvents() {
    const closeMobileSearch = (opts = {}) => {
      const wasOpen = topbarEl && topbarEl.classList.contains('is-search-open');
      if (topbarEl) topbarEl.classList.remove('is-search-open');
      if (mobileSearchBtn) mobileSearchBtn.setAttribute('aria-expanded', 'false');
      if (wasOpen && !(opts && opts.fromPopstate)) {
        popOverlayHistory('search', 'mobile');
      }
    };
    if (mobileSearchBtn) {
      mobileSearchBtn.addEventListener('click', () => {
        if (topbarEl) topbarEl.classList.add('is-search-open');
        mobileSearchBtn.setAttribute('aria-expanded', 'true');
        if (isMobileSheetViewport()) {
          pushOverlayHistory({ type: 'search', id: 'mobile' });
        }
        searchInput.focus();
      });
    }
    if (searchCloseBtn) {
      searchCloseBtn.addEventListener('click', () => closeMobileSearch());
    }
    searchInput.addEventListener('keydown', (e) => {
      if (e.key === 'Escape') closeMobileSearch();
    });
    searchInput.addEventListener('input', () => {
      if (typeof state.onGlobalSearchInput === 'function') {
        state.onGlobalSearchInput(searchInput.value);
      }
    });

    searchForm.addEventListener('submit', (e) => {
      e.preventDefault();
      const q = searchInput.value.trim();
      if (typeof state.onGlobalSearch === 'function') {
        closeMobileSearch();
        state.onGlobalSearch(q);
        return;
      }
      closeMobileSearch({ fromPopstate: true });
      navigate(q ? `/browse?q=${encodeURIComponent(q)}` : '/browse');
    });

    const isStandalone = () =>
      window.matchMedia('(display-mode: standalone)').matches || window.navigator.standalone === true;
    const syncStandaloneClass = () => {
      if (document.documentElement && document.documentElement.classList) {
        document.documentElement.classList.toggle('is-standalone', isStandalone());
      }
    };
    syncStandaloneClass();
    try {
      const dmQuery = window.matchMedia('(display-mode: standalone)');
      if (dmQuery && typeof dmQuery.addEventListener === 'function') {
        dmQuery.addEventListener('change', syncStandaloneClass);
      }
    } catch {
      // ignore unsupported media listener
    }
    window.addEventListener('beforeinstallprompt', (e) => {
      e.preventDefault();
      state.deferredInstallPrompt = e;
      if (installBtn && !isStandalone()) installBtn.hidden = false;
    });
    window.addEventListener('appinstalled', () => {
      state.deferredInstallPrompt = null;
      if (installBtn) installBtn.hidden = true;
      showToast('ani-web installed');
    });
    if (installBtn) {
      installBtn.addEventListener('click', async () => {
        if (!state.deferredInstallPrompt) return;
        state.deferredInstallPrompt.prompt();
        await state.deferredInstallPrompt.userChoice;
        state.deferredInstallPrompt = null;
        installBtn.hidden = true;
      });
    }

    modeBtns.forEach((btn) => {
      btn.addEventListener('click', () => {
        setMode(btn.getAttribute('data-mode'));
        showToast(`Default audio: ${state.mode.toUpperCase()}`);
        if (typeof state.onModeChanged === 'function') state.onModeChanged(state.mode);
      });
    });

    document.querySelectorAll('.nav-link, .bottom-nav-link, #brand-link').forEach((link) => {
      link.addEventListener('click', (e) => {
        if (e.metaKey || e.ctrlKey || e.shiftKey || e.altKey || e.button !== 0) return;
        e.preventDefault();
        const navKey = link.getAttribute('data-nav') || 'home';
        const href = normalizeRoute(link.getAttribute('href') || '/');
        const currentRoute = normalizeRoute();
        const activeTab = getRouteTab(currentRoute);

        if (activeTab === navKey) {
          if (currentRoute === href || (navKey === 'list' && currentRoute.startsWith('/profile'))) {
            setScrollY(0, { smooth: true });
            return;
          }
          navigate(href);
          return;
        }

        const savedTarget = navState.tabRoutes[navKey];
        let dest = savedTarget || href;
        if (navKey === 'list') {
          if (state.authenticated && (!dest || dest === '/list')) dest = '/profile';
          if (!state.authenticated && (dest.startsWith('/profile') || dest === '/favorites')) dest = '/list';
        }
        navigate(dest);
      });
    });

    document.addEventListener('click', (e) => {
      if (e.target && e.target.closest && !e.target.closest('.poster-card, .continue-card, .airing-chip-card')) {
        clearTouchSelection();
      }
      if (e.defaultPrevented || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey || e.button !== 0) return;
      const a = e.target && e.target.closest ? e.target.closest('a[href]') : null;
      if (!a || a.target || a.hasAttribute('download')) return;
      const rawHref = a.getAttribute('href') || '';
      if (!rawHref || rawHref === '#app') return;
      if (rawHref.startsWith('#') && !rawHref.startsWith('#/')) return;
      let parsedUrl;
      try {
        parsedUrl = new URL(a.href, window.location.href);
      } catch {
        return;
      }
      if (parsedUrl.origin !== window.location.origin) return;
      if (parsedUrl.pathname.startsWith('/api/') || parsedUrl.pathname.startsWith('/auth/')) return;
      e.preventDefault();
      navigate(rawHref.startsWith('#/') ? rawHref.slice(1) : `${parsedUrl.pathname}${parsedUrl.search}`);
    });

    nsfwBtn.addEventListener('click', () => {
      if (state.ageSignal === 'minor') {
        showToast('18+ content is restricted on this device.', true);
        return;
      }
      const applyToggle = (nextVal) => {
        state.nsfw = nextVal;
        localStorage.setItem('ani_web_nsfw', state.nsfw ? '1' : '0');
        updateNsfwUI();
        clearViewCache();
        navState.clearSnapshots();
        showToast(state.nsfw ? '18+ content enabled' : '18+ content hidden');
        router({ force: true });
      };
      if (!state.nsfw && state.ageSignal !== 'adult' && localStorage.getItem(AGE_VERIFIED_KEY) !== '1') {
        openAgeGateModal(() => applyToggle(true));
        return;
      }
      applyToggle(!state.nsfw);
    });

    authBtn.addEventListener('click', () => {
      if (state.authenticated) {
        navigate('/profile');
      } else {
        startAniListLogin();
      }
    });

    document.addEventListener('keydown', (e) => {
      const tag = (e.target && e.target.tagName) || '';
      const inInput = tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT';

      if (e.key === '/' && !inInput && !e.ctrlKey && !e.metaKey && !e.altKey && modalStack.length === 0) {
        e.preventDefault();
        const localFilter = document.getElementById('bf-q');
        const target = localFilter || searchInput;
        target.focus();
        target.select();
        return;
      }
      if (e.key === 'Escape' && modalStack.length) {
        e.preventDefault();
        closeTopModal();
        return;
      }
      if (e.key === '?' && !inInput && !e.ctrlKey && !e.metaKey && !e.altKey) {
        e.preventDefault();
        toggleShortcutsModal();
        return;
      }
      if (inInput || modalStack.length || !state.activePlayer || e.ctrlKey || e.metaKey || e.altKey) return;
      const interactive = e.target && e.target.closest('button, a, select, input, [role="button"], [role="menuitem"], .sidebar-ep');
      if (interactive) {
        const inPlayer = Boolean(e.target.closest('.player-root'));
        if (!inPlayer) {
          if (e.key === ' ' || e.key.startsWith('Arrow')) return;
        } else if (e.key === ' ' || e.key === 'Enter' || e.key === 'ArrowUp' || e.key === 'ArrowDown') {
          return;
        }
      }

      const p = state.activePlayer;
      switch (e.key) {
        case ' ':
        case 'k':
        case 'K':
          e.preventDefault();
          p.togglePlay();
          break;
        case 'ArrowLeft':
          e.preventDefault();
          p.seekBy(-5);
          break;
        case 'ArrowRight':
          e.preventDefault();
          p.seekBy(5);
          break;
        case 'j':
        case 'J':
          p.seekBy(-10);
          break;
        case 'l':
        case 'L':
          p.seekBy(10);
          break;
        case 'ArrowUp':
          e.preventDefault();
          p.setVolumeDelta(0.05);
          break;
        case 'ArrowDown':
          e.preventDefault();
          p.setVolumeDelta(-0.05);
          break;
        case 'm':
        case 'M':
          p.toggleMute();
          break;
        case 'c':
        case 'C':
          p.toggleSubtitles();
          break;
        case 'f':
        case 'F':
          p.toggleFullscreen();
          break;
        case 'p':
        case 'P':
          p.togglePiP();
          break;
        case 't':
        case 'T':
          if (p.opts && p.opts.onToggleTheater) p.opts.onToggleTheater();
          break;
        case 's':
        case 'S':
          p.triggerSkip();
          break;
        case '<':
          p.stepSpeed(-1);
          break;
        case '>':
          p.stepSpeed(1);
          break;
        case ',':
          e.preventDefault();
          p.stepFrame(-1);
          break;
        case '.':
          e.preventDefault();
          p.stepFrame(1);
          break;
        case ';':
          e.preventDefault();
          if (state.activeWatchSession && state.activeWatchSession.toggleMarkSkip) {
            state.activeWatchSession.toggleMarkSkip();
          }
          break;
        case "'":
          e.preventDefault();
          if (state.activeWatchSession && state.activeWatchSession.toggleSubmitPanel) {
            state.activeWatchSession.toggleSubmitPanel();
          }
          break;
        case 'Escape':
          p.closeMenus();
          p.cancelAutoNext({ userCancelled: true });
          break;
        default:
          if (e.key >= '0' && e.key <= '9') {
            p.seekToFraction(Number(e.key) / 10);
          }
      }
    });

    const triggerForegroundSync = () => {
      if (!state.authenticated) return;
      connectSyncStream();
      if (state.accountHydrationNeeded) {
        hydrateAccountSession().catch(() => {});
      }
      if (Date.now() - state.lastSyncPullAt > 4000) {
        refreshAccountSync({
          progress: true,
          list: Date.now() - state.lastListPullAt > 15000,
        }).catch(() => {});
      }
    };

    let scrollSaveTimer = null;
    const onViewportScroll = () => {
      if (scrollSaveTimer) return;
      scrollSaveTimer = setTimeout(() => {
        scrollSaveTimer = null;
        saveCurrentScrollState();
      }, 150);
    };
    window.addEventListener('scroll', onViewportScroll, { passive: true });
    if (appEl) appEl.addEventListener('scroll', onViewportScroll, { passive: true });

    window.addEventListener('popstate', (e) => {
      clearTimeout(navState.ignorePopTimer);
      if (navState.ignoreNextPopstate) {
        navState.ignoreNextPopstate = false;
        return;
      }
      const nextSt = e.state;
      const prevOverlay = navState.currentOverlay;
      if (prevOverlay) {
        closeAllOverlaysForNavigation();
        navState.currentIdx = (nextSt && nextSt.__aniWeb) ? Number(nextSt.idx || 0) : navState.currentIdx;
        navState.currentKey = (nextSt && nextSt.__aniWeb && nextSt.key) ? nextSt.key : navState.currentKey;
        navState.currentOverlay = (nextSt && nextSt.__aniWeb && nextSt.overlay) ? nextSt.overlay : null;
        if (normalizeRoute() === state.currentRouteHash && (!nextSt || !nextSt.overlay)) {
          return;
        }
      }
      if (nextSt && nextSt.__aniWeb) {
        navState.currentKey = nextSt.key || navState.currentKey;
        navState.currentIdx = Number(nextSt.idx) || 0;
        navState.currentOverlay = nextSt.overlay || null;
      }
      router({ isPop: true });
    });
    window.addEventListener('hashchange', () => {
      if (window.location.hash && window.location.hash.startsWith('#/')) {
        const clean = normalizeRoute(window.location.hash.slice(1));
        replaceCurrentRouteUrl(clean);
        router({ isPop: false });
      }
    });
    window.addEventListener('focus', triggerForegroundSync);
    document.addEventListener('visibilitychange', () => {
      if (document.visibilityState === 'hidden') {
        state.lastHiddenAt = Date.now();
        if (typeof state.onSaveViewState === 'function') {
          try { state.onSaveViewState(); } catch { /* ignore */ }
        }
        return;
      }
      if (document.visibilityState === 'visible') {
        state.lastHiddenAt = 0;
        triggerForegroundSync();
      }
    });
  }

  async function init() {
    const splashTimer = setTimeout(hideSplash, 3500);
    window.addEventListener('error', hideSplash);
    try {
      if ('scrollRestoration' in window.history) {
        window.history.scrollRestoration = 'manual';
      }
      localStorage.removeItem('ani_web_anilist_token');
      if ('serviceWorker' in navigator) {
        navigator.serviceWorker.register('/sw.js', { scope: '/', updateViaCache: 'none' }).catch(() => {});
      }
      setMode(state.mode);
      updateNsfwUI();
      bindGlobalEvents();

      setSplashStatus('Connecting...');
      let serverAgeSignal = 'unknown';
      const healthPromise = apiFetch('/api/health', { timeoutMs: 2500 })
        .then((h) => {
          if (h) {
            state.powRequired = Boolean(h.pow_required);
            state.powVerified = Boolean(h.pow_verified);
            state.anilistDirect = Boolean(h.anilist_direct);
            if (directAL) directAL.setDirectEnabled(state.anilistDirect);
            if (h.age_signal) serverAgeSignal = String(h.age_signal);
          }
        })
        .catch(() => {});

      const hasOAuthParams = new URLSearchParams(window.location.search).has('code') ||
        new URLSearchParams(window.location.search).has('error');

      let handled = false;
      let isAuthed = false;
      if (hasOAuthParams) {
        const [oauthRes] = await Promise.all([handleOAuthCallbackIfPresent(), healthPromise]);
        handled = Boolean(oauthRes);
        if (!state.authConfigured) {
          await loadAuthSession({ hydrate: false });
        }
        isAuthed = state.authenticated;
      } else {
        const [, authRes] = await Promise.all([
          healthPromise,
          loadAuthSession({ hydrate: false }),
        ]);
        isAuthed = Boolean(authRes);
      }

      applyAgePolicy(serverAgeSignal);
      if (state.powRequired && !state.powVerified) {
        setSplashStatus('Verifying browser...');
        await ensurePowClearance().catch(() => {});
      }

      if (!handled && isAuthed) {
        hydrateAccountSession().catch(() => {});
        await Promise.race([
          pullServerProgress(true),
          new Promise((r) => setTimeout(r, 400)),
        ]);
      }

      setSplashStatus('Loading catalog...');
      const initialRoute = normalizeRoute();
      if (!window.history.state || !window.history.state.__aniWeb || window.location.hash.startsWith('#/')) {
        const initState = makeHistoryState(initialRoute, { idx: 0, scrollY: 0, overlay: null });
        navState.currentKey = initState.key;
        navState.currentIdx = initState.idx;
        navState.currentOverlay = modalStack.length ? { type: 'modal', id: modalStack[modalStack.length - 1].id } : null;
        try {
          window.history.replaceState(initState, '', initialRoute);
        } catch {
          // ignore
        }
      } else {
        navState.currentKey = window.history.state.key || nextNavKey();
        navState.currentIdx = Number(window.history.state.idx) || 0;
        navState.currentOverlay = window.history.state.overlay || null;
      }
      await router({ force: true });
    } catch (err) {
      console.error('app init failed:', err);
    } finally {
      window.removeEventListener('error', hideSplash);
      clearTimeout(splashTimer);
      hideSplash();
    }
  }

  window.AniWebTestHooks = Object.freeze({
    normalizeRoute,
    parseRoute,
    getRouteTab,
    isNextAiringFuture,
    isEpisodeNumberUnreleased,
    isEpisodeUnreleased,
    formatEpisodeReleaseHint,
    fmtCountdown,
    safeCssUrl,
  });

  init();
})();
