// SPDX-FileCopyrightText: 2026 ani-web contributors
// SPDX-License-Identifier: GPL-3.0-or-later

import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import vm from 'node:vm';

function loadAniListClientSandbox(fetchImpl) {
  const localStorageWrites = [];
  const context = {
    window: {},
    fetch: fetchImpl,
    AbortController,
    setTimeout,
    clearTimeout,
    localStorage: {
      setItem: (...a) => localStorageWrites.push(a),
      getItem: () => null,
    },
  };
  context.globalThis = context;
  vm.runInNewContext(fs.readFileSync(new URL('../../web/anilist-client.js', import.meta.url), 'utf8'), context);
  return { client: context.window.AniListClient, localStorageWrites };
}

test('AniListClient keeps tokens in memory, normalizes profile/watchlist/search, and handles 429 retry + 401', async () => {
  let calls = 0;
  let sawAuthHeader = '';
  const { client, localStorageWrites } = loadAniListClientSandbox(async (url, opts) => {
    calls++;
    sawAuthHeader = (opts.headers && opts.headers.Authorization) || '';
    const body = JSON.parse(opts.body || '{}');

    if (calls === 1) {
      return {
        ok: false,
        status: 429,
        headers: { get: (k) => (k === 'Retry-After' ? '0.01' : null) },
        json: async () => ({ errors: [{ message: 'Rate limited', status: 429 }] }),
      };
    }

    if (body.query.includes('ViewerProfile')) {
      return {
        ok: true,
        status: 200,
        headers: { get: () => null },
        json: async () => ({
          data: {
            Viewer: {
              id: 77,
              name: 'Sakura',
              about: 'Hi',
              avatar: { large: 'https://img/a.png', medium: 'https://img/m.png' },
              bannerImage: 'https://img/b.png',
              siteUrl: 'https://anilist.co/user/77',
              createdAt: 1700000000,
              options: { titleLanguage: 'ENGLISH', displayAdultContent: false, profileColor: 'blue' },
              mediaListOptions: { scoreFormat: 'POINT_10_DECIMAL', animeList: { customLists: ['Rewatch'] } },
              statistics: { anime: { count: 10, meanScore: 80, minutesWatched: 500, episodesWatched: 24, genres: [], statuses: [] } },
              favourites: { anime: { nodes: [{ id: 154587, title: { english: 'Frieren' }, coverImage: { large: 'https://img/f.jpg' } }] } },
            },
          },
        }),
      };
    }

    if (body.query.includes('MediaListCollection')) {
      return {
        ok: true,
        status: 200,
        headers: { get: () => null },
        json: async () => ({
          data: {
            MediaListCollection: {
              hasNextChunk: false,
              lists: [
                {
                  name: 'Watching',
                  status: 'CURRENT',
                  isCustomList: false,
                  entries: [
                    {
                      id: 901,
                      mediaId: 154587,
                      status: 'CURRENT',
                      progress: 12,
                      score: 9.5,
                      repeat: 0,
                      media: { id: 154587, title: { english: 'Frieren' }, episodes: 28, coverImage: { large: 'https://img/f.jpg' } },
                    },
                  ],
                },
              ],
            },
          },
        }),
      };
    }

    if (body.query.includes('SaveMediaListEntry')) {
      assert.equal(body.variables.scoreRaw, 95);
      return {
        ok: true,
        status: 200,
        headers: { get: () => null },
        json: async () => ({
          data: {
            SaveMediaListEntry: {
              id: 901,
              mediaId: 154587,
              status: 'CURRENT',
              progress: 13,
              score: 9.5,
            },
          },
        }),
      };
    }

    if (body.query.includes('Page(page:')) {
      return {
        ok: true,
        status: 200,
        headers: { get: () => null },
        json: async () => ({
          data: {
            Page: {
              pageInfo: { currentPage: 1, hasNextPage: false },
              media: [{ id: 21, title: { romaji: 'ONE PIECE' }, episodes: 1100, coverImage: { large: 'https://img/op.jpg' } }],
            },
          },
        }),
      };
    }

    return { ok: false, status: 401, headers: { get: () => null }, json: async () => ({}) };
  });

  client.setEndpointForTest('https://mock-anilist.test/graphql');
  client.setSession({ token: 'secret-tok', userId: 77, directEnabled: true });
  assert.equal(client.isDirectAvailable(), true);
  assert.equal(localStorageWrites.length, 0);

  // First call hits 429 and retries cleanly.
  const prof = await client.fetchProfile();
  assert.equal(prof.id, 77);
  assert.equal(prof.name, 'Sakura');
  assert.equal(prof.favourites[0].id, 154587);
  assert.equal(sawAuthHeader, 'Bearer secret-tok');
  assert.equal(localStorageWrites.length, 0);

  const wl = await client.fetchWatchlist({ userId: 77 });
  assert.equal(wl.source, 'anilist');
  assert.equal(wl.lists_by_status.CURRENT.length, 1);
  assert.equal(wl.lists_by_status.CURRENT[0].progress, 12);

  const saved = await client.saveMediaListEntry({ media_id: 154587, status: 'CURRENT', progress: 13, score: 9.5 });
  assert.equal(saved.status, 'saved');
  assert.equal(saved.entry.progress, 13);

  const searchRes = await client.liveSearch({ q: 'one piece', page: 1, perPage: 20, allowNSFW: false });
  assert.equal(searchRes.results.length, 1);
  assert.equal(searchRes.results[0].id, 21);

  // clearSession scrubs access token from memory.
  client.clearSession();
  assert.equal(client.isDirectAvailable(), false);
  await assert.rejects(() => client.fetchProfile(), (err) => err && err.status === 401);
});
