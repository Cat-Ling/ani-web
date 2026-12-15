// SPDX-FileCopyrightText: 2026 ani-web contributors
// SPDX-License-Identifier: GPL-3.0-or-later

import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import vm from 'node:vm';

function makeStubEl() {
  const attrs = new Map();
  const classSet = new Set();
  return {
    hidden: false,
    disabled: false,
    value: '',
    textContent: '',
    innerHTML: '',
    href: '',
    scrollTop: 0,
    style: { setProperty: () => {} },
    classList: {
      add: (...c) => c.forEach((x) => classSet.add(x)),
      remove: (...c) => c.forEach((x) => classSet.delete(x)),
      toggle: (x, f) => (f ? classSet.add(x) : classSet.delete(x)),
      contains: (x) => classSet.has(x),
    },
    setAttribute: (k, v) => attrs.set(k, String(v)),
    getAttribute: (k) => (attrs.has(k) ? attrs.get(k) : null),
    removeAttribute: (k) => attrs.delete(k),
    addEventListener: () => {},
    querySelector: () => null,
    querySelectorAll: () => [],
    focus: () => {},
    scrollTo: () => {},
    remove: () => {},
  };
}

function loadAppHooks() {
  const storage = new Map();
  const sessStorage = new Map();
  const docEl = makeStubEl();
  const context = {
    window: {
      location: { origin: 'http://localhost:8089', pathname: '/', search: '', hash: '' },
      history: { state: null, scrollRestoration: 'auto', replaceState: () => {}, pushState: () => {} },
      matchMedia: () => ({ matches: false }),
      getComputedStyle: () => ({ overflowY: 'visible' }),
      addEventListener: () => {},
      removeEventListener: () => {},
      scrollY: 0,
      scrollTo: () => {},
      navigator: {},
    },
    document: {
      title: 'ani-web',
      visibilityState: 'visible',
      getElementById: () => docEl,
      querySelector: () => docEl,
      querySelectorAll: () => [],
      createElement: () => makeStubEl(),
      addEventListener: () => {},
    },
    navigator: { onLine: true },
    localStorage: {
      getItem: (k) => (storage.has(k) ? storage.get(k) : null),
      setItem: (k, v) => storage.set(k, String(v)),
      removeItem: (k) => storage.delete(k),
    },
    sessionStorage: {
      getItem: (k) => (sessStorage.has(k) ? sessStorage.get(k) : null),
      setItem: (k, v) => sessStorage.set(k, String(v)),
      removeItem: (k) => sessStorage.delete(k),
    },
    fetch: () => new Promise(() => {}),
    AbortController,
    URL,
    URLSearchParams,
    EventSource: undefined,
    console,
    setTimeout: () => 0,
    clearTimeout: () => {},
    setInterval: () => 0,
    clearInterval: () => {},
    requestAnimationFrame: () => 0,
  };
  context.window.localStorage = context.localStorage;
  context.window.sessionStorage = context.sessionStorage;
  context.globalThis = context;
  vm.runInNewContext(fs.readFileSync(new URL('../../web/app.js', import.meta.url), 'utf8'), context);
  return context.window.AniWebTestHooks;
}

test('route normalization, parsing, and tab classification handle clean paths and legacy hash URLs', () => {
  const hooks = loadAppHooks();

  assert.equal(hooks.normalizeRoute('/'), '/');
  assert.equal(hooks.normalizeRoute('#/browse?sort=TRENDING_DESC'), '/browse?sort=TRENDING_DESC');
  assert.equal(hooks.normalizeRoute('/search?q=frieren'), '/browse?q=frieren');
  assert.equal(hooks.normalizeRoute('/anime/miruro:123/'), '/anime/miruro:123');

  const parsed = hooks.parseRoute('/watch/miruro:123/12.5?al=99&title=Test');
  assert.equal(parsed.path, '/watch/miruro:123/12.5');
  assert.equal(parsed.params.get('al'), '99');

  assert.equal(hooks.getRouteTab('/'), 'home');
  assert.equal(hooks.getRouteTab('/browse?sort=SCORE_DESC'), 'browse');
  assert.equal(hooks.getRouteTab('/schedule?mylist=1'), 'schedule');
  assert.equal(hooks.getRouteTab('/profile?tab=ACTIVITY'), 'list');
  assert.equal(hooks.getRouteTab('/favorites'), 'list');
  assert.equal(hooks.getRouteTab('/watch/miruro:1/1'), '');
});

test('unreleased episode classification handles NOT_YET_RELEASED, next_airing, FINISHED, and aired_on fallback', () => {
  const hooks = loadAppHooks();
  const futureUnix = Math.floor(Date.now() / 1000) + 5 * 86400;

  // 1. NOT_YET_RELEASED marks everything unreleased.
  assert.equal(hooks.isEpisodeUnreleased({ number: '1', aired_on: '2020-01-01' }, { status: 'NOT_YET_RELEASED' }), true);
  assert.equal(hooks.isEpisodeNumberUnreleased(1, { status: 'NOT_YET_RELEASED' }), true);

  // 2. RELEASING with future next_airing overrides stale aired_on for prior episodes.
  const releasingMeta = {
    status: 'RELEASING',
    next_airing: { episode: 12, airing_at: futureUnix, time_until_airing: 5 * 86400 },
  };
  assert.equal(hooks.isEpisodeUnreleased({ number: '11', aired_on: '2099-01-01' }, releasingMeta), false);
  assert.equal(hooks.isEpisodeUnreleased({ number: '12', aired_on: '2099-01-08' }, releasingMeta), true);
  assert.equal(hooks.isEpisodeNumberUnreleased(11, releasingMeta), false);
  assert.equal(hooks.isEpisodeNumberUnreleased(12, releasingMeta), true);

  // 3. FINISHED show overrides any placeholder future aired_on.
  assert.equal(hooks.isEpisodeUnreleased({ number: '12', aired_on: '2099-01-01', unreleased: true }, { status: 'FINISHED' }), false);

  // 4. Without next_airing, aired_on > 24h in future falls back to unreleased; >past stays released.
  assert.equal(hooks.isEpisodeUnreleased({ number: '5', aired_on: '2099-05-01' }, { status: 'RELEASING' }), true);
  assert.equal(hooks.isEpisodeUnreleased({ number: '4', aired_on: '2020-05-01' }, { status: 'RELEASING' }), false);

  // Hint formatting
  const shortHint = hooks.formatEpisodeReleaseHint({ number: '12', airing_at: futureUnix }, releasingMeta, { short: true });
  assert.match(shortHint, /^In \d+d /);
  const longHint = hooks.formatEpisodeReleaseHint({ number: '13', aired_on: '2099-05-01' }, releasingMeta);
  assert.match(longHint, /^Airs /);
});

test('safeCssUrl allows safe URLs and blocks CSS injection or dangerous schemes', () => {
  const hooks = loadAppHooks();
  assert.equal(hooks.safeCssUrl('https://cdn.example.com/poster.jpg'), 'https://cdn.example.com/poster.jpg');
  assert.equal(hooks.safeCssUrl('/assets/bg.webp'), '/assets/bg.webp');
  assert.equal(hooks.safeCssUrl('javascript:alert(1)'), '');
  assert.equal(hooks.safeCssUrl('data:text/html,<script>'), '');
  assert.equal(hooks.safeCssUrl('https://cdn.example.com/a"b.jpg'), 'https://cdn.example.com/a%22b.jpg');
  assert.equal(hooks.safeCssUrl("https://cdn.example.com/a'b.jpg"), 'https://cdn.example.com/a%27b.jpg');
  assert.equal(hooks.safeCssUrl('https://cdn.example.com/a(1).jpg'), '');
  assert.equal(hooks.safeCssUrl('/path/with space.jpg'), '');
  assert.equal(hooks.safeCssUrl('https://cdn.example.com/a\\b.jpg'), 'https://cdn.example.com/a/b.jpg');
});
