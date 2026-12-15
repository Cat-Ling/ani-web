// SPDX-FileCopyrightText: 2026 ani-web contributors
// SPDX-License-Identifier: GPL-3.0-or-later

const ASSET_VER = '33';
const CACHE_NAME = `ani-web-shell-v${ASSET_VER}`;
const APP_SHELL = [
  '/index.html',
  `/styles.css?v=${ASSET_VER}`,
  `/player.js?v=${ASSET_VER}`,
  `/anilist-client.js?v=${ASSET_VER}`,
  `/aniskip-client.js?v=${ASSET_VER}`,
  `/app.js?v=${ASSET_VER}`,
  `/pow-worker.js?v=${ASSET_VER}`,
  `/manifest.webmanifest?v=${ASSET_VER}`,
  '/icon-192.png',
];

const BYPASS_PREFIXES = ['/api/', '/cdn-cgi/', '/callback', '/exchange-token', '/robots.txt'];
const MEDIA_EXT_RE = /\.(m3u8|ts|m4s|mp4|webm|mkv|vtt|srt)(\?|$)/i;

self.addEventListener('install', (event) => {
  event.waitUntil(
    caches.open(CACHE_NAME).then((cache) => cache.addAll(APP_SHELL)).then(() => self.skipWaiting()).catch(() => {})
  );
});

self.addEventListener('activate', (event) => {
  event.waitUntil(
    caches.keys()
      .then((keys) => Promise.all(keys.filter((k) => k !== CACHE_NAME).map((k) => caches.delete(k))))
      .then(() => self.clients.claim())
  );
});

self.addEventListener('fetch', (event) => {
  const { request } = event;
  const url = new URL(request.url);

  // Strict bypass for API, OAuth callback, cross-origin, Range requests, and media/HLS streams.
  if (
    request.method !== 'GET' ||
    url.origin !== self.location.origin ||
    request.headers.has('range') ||
    request.destination === 'video' ||
    request.destination === 'audio' ||
    BYPASS_PREFIXES.some((p) => url.pathname.startsWith(p)) ||
    MEDIA_EXT_RE.test(url.pathname)
  ) {
    return;
  }

  // Network-first for HTML navigations so index.html always references the newest asset version.
  if (request.mode === 'navigate') {
    event.respondWith(
      fetch(request, { cache: 'no-cache' })
        .then((res) => {
          if (res.ok && res.type === 'basic' && !res.headers.has('cf-mitigated')) {
            const copy = res.clone();
            caches.open(CACHE_NAME).then((cache) => cache.put('/index.html', copy)).catch(() => {});
          }
          return res;
        })
        .catch(() => caches.match('/index.html').then((r) => r || new Response('', { status: 503, statusText: 'Offline' })))
    );
    return;
  }

  const isCacheableAsset = (res) => {
    if (!res || !res.ok || res.type !== 'basic' || res.headers.has('cf-mitigated')) return false;
    const ct = (res.headers.get('content-type') || '').toLowerCase();
    return !ct.includes('text/html');
  };

  // Cache-first for versioned immutable assets (?v=...), network-first for unversioned scripts/styles.
  if (
    url.searchParams.has('v') &&
    (request.destination === 'script' || request.destination === 'style' || request.destination === 'worker' || request.destination === 'manifest' || url.pathname === '/manifest.webmanifest')
  ) {
    event.respondWith(
      caches.match(request).then((cached) => {
        if (cached) return cached;
        return fetch(request)
          .then((res) => {
            if (isCacheableAsset(res)) {
              const copy = res.clone();
              caches.open(CACHE_NAME).then((cache) => cache.put(request, copy)).catch(() => {});
            }
            return res;
          })
          .catch(() => new Response('', { status: 503, statusText: 'Offline' }));
      })
    );
    return;
  }

  if (request.destination === 'script' || request.destination === 'style' || request.destination === 'worker') {
    event.respondWith(
      fetch(request, { cache: 'no-cache' })
        .then((res) => {
          if (isCacheableAsset(res)) {
            const copy = res.clone();
            caches.open(CACHE_NAME).then((cache) => cache.put(request, copy)).catch(() => {});
          }
          return res;
        })
        .catch(() => caches.match(request).then((r) => r || new Response('', { status: 503, statusText: 'Offline' })))
    );
    return;
  }

  // Cache-first with network fallback for immutable static icons/images.
  event.respondWith(
    caches.match(request).then((cached) => {
      if (cached) return cached;
      return fetch(request)
        .then((res) => {
          if (isCacheableAsset(res)) {
            const copy = res.clone();
            caches.open(CACHE_NAME).then((cache) => cache.put(request, copy)).catch(() => {});
          }
          return res;
        })
        .catch(() => new Response('', { status: 503, statusText: 'Offline' }));
    })
  );
});
