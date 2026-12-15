// SPDX-FileCopyrightText: 2026 ani-web contributors
// SPDX-License-Identifier: GPL-3.0-or-later

(() => {
  'use strict';

  const ANILIST_ENDPOINT = 'https://graphql.anilist.co';
  const MAX_CONCURRENT = 2;
  const LIST_STATUSES = ['CURRENT', 'PLANNING', 'COMPLETED', 'PAUSED', 'DROPPED', 'REPEATING'];

  let endpoint = ANILIST_ENDPOINT;
  let accessToken = '';
  let sessionUserId = 0;
  let directEnabled = false;
  let activeCount = 0;
  const waitQueue = [];

  function setSession({ token = '', userId = 0, directEnabled: direct = false } = {}) {
    accessToken = String(token || '').trim();
    sessionUserId = Number(userId) > 0 ? Number(userId) : 0;
    directEnabled = Boolean(direct);
  }

  function clearSession() {
    accessToken = '';
    sessionUserId = 0;
  }

  function setDirectEnabled(enabled) {
    directEnabled = Boolean(enabled);
  }

  function setEndpointForTest(url) {
    endpoint = String(url || ANILIST_ENDPOINT).trim() || ANILIST_ENDPOINT;
  }

  function isDirectEnabled() {
    return directEnabled;
  }

  function isDirectAvailable() {
    return Boolean(directEnabled && accessToken);
  }

  function hasToken() {
    return Boolean(accessToken);
  }

  function getUserId() {
    return sessionUserId;
  }

  function abortError() {
    const err = new Error('The operation was aborted');
    err.name = 'AbortError';
    return err;
  }

  function acquireSlot(signal) {
    if (signal && signal.aborted) {
      return Promise.reject(abortError());
    }
    if (activeCount < MAX_CONCURRENT) {
      activeCount++;
      return Promise.resolve();
    }
    return new Promise((resolve, reject) => {
      const entry = {
        resolve: () => {
          cleanup();
          resolve();
        },
        reject: (err) => {
          cleanup();
          reject(err);
        },
      };
      const onAbort = () => {
        const idx = waitQueue.indexOf(entry);
        if (idx >= 0) waitQueue.splice(idx, 1);
        entry.reject(abortError());
      };
      const cleanup = () => {
        if (signal && onAbort) signal.removeEventListener('abort', onAbort);
      };
      if (signal) signal.addEventListener('abort', onAbort, { once: true });
      waitQueue.push(entry);
    });
  }

  function releaseSlot() {
    activeCount = Math.max(0, activeCount - 1);
    while (activeCount < MAX_CONCURRENT && waitQueue.length > 0) {
      const next = waitQueue.shift();
      activeCount++;
      next.resolve();
    }
  }

  function sleepWithSignal(ms, signal) {
    if (signal && signal.aborted) return Promise.reject(abortError());
    return new Promise((resolve, reject) => {
      const timer = setTimeout(() => {
        if (signal) signal.removeEventListener('abort', onAbort);
        resolve();
      }, ms);
      const onAbort = () => {
        clearTimeout(timer);
        reject(abortError());
      };
      if (signal) signal.addEventListener('abort', onAbort, { once: true });
    });
  }

  function parseRetryAfterMs(headers, attempt) {
    if (headers && typeof headers.get === 'function') {
      const ra = headers.get('Retry-After');
      if (ra) {
        const secs = Number(ra);
        if (Number.isFinite(secs) && secs > 0) {
          return Math.min(12000, Math.round(secs * 1000));
        }
      }
      const reset = headers.get('X-RateLimit-Reset');
      if (reset) {
        const ts = Number(reset);
        if (Number.isFinite(ts) && ts > 1000000000) {
          const diff = ts * 1000 - Date.now();
          if (diff > 0) return Math.min(12000, diff);
        }
      }
    }
    return Math.min(6000, 750 * Math.pow(2, attempt));
  }

  async function gqlRequest(query, variables = {}, { auth = true, signal = null, isMutation = false } = {}) {
    if (auth && !accessToken) {
      const err = new Error('Missing AniList access token');
      err.status = 401;
      throw err;
    }

    const maxAttempts = isMutation ? 2 : 3;
    let lastErr = null;

    for (let attempt = 0; attempt < maxAttempts; attempt++) {
      await acquireSlot(signal);
      let resp;
      try {
        const headers = {
          'Content-Type': 'application/json',
          Accept: 'application/json',
        };
        if (auth && accessToken) {
          headers.Authorization = `Bearer ${accessToken}`;
        }
        resp = await fetch(endpoint, {
          method: 'POST',
          headers,
          body: JSON.stringify({ query, variables }),
          signal,
        });
      } catch (netErr) {
        releaseSlot();
        if (netErr && netErr.name === 'AbortError') throw netErr;
        lastErr = netErr;
        if (isMutation || attempt >= maxAttempts - 1) throw netErr;
        await sleepWithSignal(400 * (attempt + 1), signal);
        continue;
      }
      releaseSlot();

      let payload = null;
      try {
        payload = await resp.json();
      } catch {
        payload = null;
      }

      if (resp.status === 401) {
        const err = new Error('AniList session unauthorized');
        err.status = 401;
        throw err;
      }
      if (resp.status === 429) {
        lastErr = new Error('AniList rate limit reached');
        lastErr.status = 429;
        if (attempt < maxAttempts - 1) {
          const waitMs = parseRetryAfterMs(resp.headers, attempt);
          await sleepWithSignal(waitMs, signal);
          continue;
        }
        throw lastErr;
      }
      if (resp.status >= 500) {
        lastErr = new Error(`AniList HTTP ${resp.status}`);
        lastErr.status = resp.status;
        if (!isMutation && attempt < maxAttempts - 1) {
          await sleepWithSignal(parseRetryAfterMs(resp.headers, attempt), signal);
          continue;
        }
        throw lastErr;
      }
      if (payload && Array.isArray(payload.errors) && payload.errors.length > 0) {
        const first = payload.errors[0];
        const msg = (first && first.message) || 'AniList GraphQL error';
        const err = new Error(msg);
        err.status = (first && first.status) || resp.status || 400;
        if (err.status === 429 && attempt < maxAttempts - 1) {
          await sleepWithSignal(parseRetryAfterMs(resp.headers, attempt), signal);
          continue;
        }
        throw err;
      }
      if (!resp.ok || !payload || !payload.data) {
        const err = new Error(`AniList HTTP ${resp.status}`);
        err.status = resp.status;
        throw err;
      }
      return payload.data;
    }
    throw lastErr || new Error('AniList request failed');
  }

  function normalizeMedia(raw) {
    if (!raw || typeof raw !== 'object') return null;
    const t = raw.title || {};
    const title = String(t.english || t.romaji || t.native || '').trim();
    const cover = raw.coverImage || {};
    const poster = String(cover.extraLarge || cover.large || '').trim();
    const out = {
      id: Number(raw.id) || 0,
      id_mal: Number(raw.idMal) || 0,
      title,
      english_title: t.english || '',
      romaji_title: t.romaji || '',
      native_title: t.native || '',
      format: raw.format || '',
      status: raw.status || '',
      episodes: Number(raw.episodes) || 0,
      duration: Number(raw.duration) || 0,
      season: raw.season || '',
      season_year: Number(raw.seasonYear) || 0,
      average_score: Number(raw.averageScore) || 0,
      is_adult: Boolean(raw.isAdult),
      poster_url: poster,
      banner_url: raw.bannerImage || '',
      accent_color: cover.color || '',
      genres: Array.isArray(raw.genres) ? raw.genres : [],
    };
    if (raw.nextAiringEpisode && raw.nextAiringEpisode.episode > 0) {
      out.next_airing = {
        episode: raw.nextAiringEpisode.episode,
        airing_at: raw.nextAiringEpisode.airingAt,
        time_until_airing: raw.nextAiringEpisode.timeUntilAiring,
      };
    }
    return out;
  }

  function normalizeFuzzyDate(d) {
    if (!d || typeof d !== 'object' || (!d.year && !d.month && !d.day)) return null;
    return {
      year: Number(d.year) || 0,
      month: Number(d.month) || 0,
      day: Number(d.day) || 0,
    };
  }

  function normalizeCustomLists(cl) {
    if (!cl || typeof cl !== 'object' || Array.isArray(cl)) return undefined;
    const out = {};
    let hasKeys = false;
    for (const [k, v] of Object.entries(cl)) {
      out[k] = Boolean(v);
      hasKeys = true;
    }
    return hasKeys ? out : undefined;
  }

  function normalizeEntry(raw) {
    if (!raw || typeof raw !== 'object') return null;
    const out = {
      id: Number(raw.id) || 0,
      media_id: Number(raw.mediaId) || 0,
      status: raw.status || '',
      progress: Number(raw.progress) || 0,
      score: Number(raw.score) || 0,
      repeat: Number(raw.repeat) || 0,
      priority: Number(raw.priority) || 0,
      private: Boolean(raw.private),
      hidden_from_status_lists: Boolean(raw.hiddenFromStatusLists),
      custom_lists: normalizeCustomLists(raw.customLists),
      started_at: normalizeFuzzyDate(raw.startedAt),
      completed_at: normalizeFuzzyDate(raw.completedAt),
      notes: raw.notes || '',
      created_at: Number(raw.createdAt) || 0,
      updated_at: Number(raw.updatedAt) || 0,
    };
    if (raw.media) {
      out.media = normalizeMedia(raw.media);
    }
    return out;
  }

  async function ensureUserId(signal) {
    if (sessionUserId > 0) return sessionUserId;
    const data = await gqlRequest('query { Viewer { id } }', {}, { auth: true, signal });
    const uid = Number(data && data.Viewer && data.Viewer.id) || 0;
    if (uid > 0) sessionUserId = uid;
    return uid;
  }

  async function fetchProfile({ signal = null } = {}) {
    const query = `query ViewerProfile {
      Viewer {
        id
        name
        about(asHtml: false)
        avatar { large medium }
        bannerImage
        siteUrl
        createdAt
        options {
          titleLanguage
          displayAdultContent
          profileColor
        }
        mediaListOptions {
          scoreFormat
          animeList {
            customLists
            sectionOrder
            splitCompletedSectionByFormat
          }
        }
        statistics {
          anime {
            count
            meanScore
            minutesWatched
            episodesWatched
            genres(limit: 10, sort: [COUNT_DESC]) {
              genre
              count
              meanScore
              minutesWatched
            }
            statuses {
              status
              count
            }
          }
        }
        favourites {
          anime(page: 1, perPage: 25) {
            pageInfo { hasNextPage }
            nodes {
              id
              idMal
              title { english romaji native }
              format
              status
              episodes
              averageScore
              seasonYear
              isAdult
              coverImage { extraLarge large color }
              bannerImage
            }
          }
        }
      }
    }`;
    const data = await gqlRequest(query, {}, { auth: true, signal });
    const v = data.Viewer;
    if (!v || !v.id) throw new Error('Viewer not found');
    sessionUserId = Number(v.id);

    const stats = (v.statistics && v.statistics.anime) || {};
    const mlo = v.mediaListOptions || {};
    const al = mlo.animeList || {};
    const favNodes = (v.favourites && v.favourites.anime && v.favourites.anime.nodes) || [];

    return {
      id: v.id,
      name: v.name || '',
      about: v.about || '',
      avatar_large: (v.avatar && v.avatar.large) || '',
      avatar_medium: (v.avatar && v.avatar.medium) || '',
      banner_image: v.bannerImage || '',
      site_url: v.siteUrl || '',
      created_at: v.createdAt || 0,
      options: {
        title_language: (v.options && v.options.titleLanguage) || '',
        display_adult_content: Boolean(v.options && v.options.displayAdultContent),
        profile_color: (v.options && v.options.profileColor) || '',
      },
      media_list_options: {
        score_format: mlo.scoreFormat || '',
        anime_list: {
          custom_lists: Array.isArray(al.customLists) ? al.customLists : [],
          section_order: Array.isArray(al.sectionOrder) ? al.sectionOrder : [],
          split_completed_section_by_format: Boolean(al.splitCompletedSectionByFormat),
        },
      },
      stats: {
        count: Number(stats.count) || 0,
        mean_score: Number(stats.meanScore) || 0,
        minutes_watched: Number(stats.minutesWatched) || 0,
        episodes_watched: Number(stats.episodesWatched) || 0,
        genres: Array.isArray(stats.genres) ? stats.genres.map((g) => ({
          genre: g.genre || '',
          count: Number(g.count) || 0,
          mean_score: Number(g.meanScore) || 0,
          minutes_watched: Number(g.minutesWatched) || 0,
        })) : [],
        statuses: Array.isArray(stats.statuses) ? stats.statuses.map((s) => ({
          status: s.status || '',
          count: Number(s.count) || 0,
        })) : [],
      },
      favourites: favNodes.map(normalizeMedia).filter(Boolean),
    };
  }

  async function fetchWatchlist({ userId = 0, status = '', signal = null } = {}) {
    let uid = Number(userId) || 0;
    if (uid <= 0) {
      uid = await ensureUserId(signal);
    }
    const normStatus = String(status || '').trim().toUpperCase();
    let varDefs = '$userId: Int, $chunk: Int, $perChunk: Int';
    let collArgs = 'userId: $userId, type: ANIME, sort: UPDATED_TIME_DESC, chunk: $chunk, perChunk: $perChunk';
    if (normStatus && LIST_STATUSES.includes(normStatus)) {
      varDefs += ', $status: MediaListStatus';
      collArgs += ', status: $status';
    }

    const query = `query (${varDefs}) {
      MediaListCollection(${collArgs}) {
        hasNextChunk
        lists {
          name
          isCustomList
          status
          entries {
            id
            mediaId
            status
            progress
            score(format: POINT_10_DECIMAL)
            repeat
            priority
            private
            hiddenFromStatusLists
            customLists
            startedAt { year month day }
            completedAt { year month day }
            notes
            createdAt
            updatedAt
            media {
              id
              idMal
              title { english romaji native }
              format
              status
              episodes
              duration
              season
              seasonYear
              averageScore
              isAdult
              coverImage { extraLarge large color }
              bannerImage
              nextAiringEpisode { episode airingAt timeUntilAiring }
            }
          }
        }
      }
    }`;

    const groupOrder = [];
    const groupMap = new Map();

    for (let chunk = 1; chunk <= 10; chunk++) {
      const vars = { userId: uid, chunk, perChunk: 500 };
      if (normStatus && LIST_STATUSES.includes(normStatus)) {
        vars.status = normStatus;
      }
      const data = await gqlRequest(query, vars, { auth: true, signal });
      const coll = (data && data.MediaListCollection) || {};
      const lists = Array.isArray(coll.lists) ? coll.lists : [];
      for (const rawList of lists) {
        const key = `${rawList.name || ''}|${rawList.status || ''}|${Boolean(rawList.isCustomList)}`;
        let grp = groupMap.get(key);
        if (!grp) {
          grp = {
            name: rawList.name || '',
            status: rawList.status || '',
            is_custom_list: Boolean(rawList.isCustomList),
            entries: [],
          };
          groupMap.set(key, grp);
          groupOrder.push(grp);
        }
        const entries = Array.isArray(rawList.entries) ? rawList.entries : [];
        for (const e of entries) {
          const norm = normalizeEntry(e);
          if (norm) grp.entries.push(norm);
        }
      }
      if (!coll.hasNextChunk) break;
    }

    const byStatus = {
      CURRENT: [],
      PLANNING: [],
      COMPLETED: [],
      PAUSED: [],
      DROPPED: [],
      REPEATING: [],
    };
    const seenByStatus = new Map();
    for (const grp of groupOrder) {
      if (grp.is_custom_list) continue;
      for (const e of grp.entries) {
        if (!byStatus[e.status]) continue;
        let seen = seenByStatus.get(e.status);
        if (!seen) {
          seen = new Set();
          seenByStatus.set(e.status, seen);
        }
        if (seen.has(e.media_id)) continue;
        seen.add(e.media_id);
        byStatus[e.status].push(e);
      }
    }

    return {
      source: 'anilist',
      groups: groupOrder,
      lists_by_status: byStatus,
    };
  }

  function toFuzzyDateInput(d) {
    if (!d || typeof d !== 'object') return { year: null, month: null, day: null };
    return {
      year: d.year > 0 ? d.year : null,
      month: d.month > 0 ? d.month : null,
      day: d.day > 0 ? d.day : null,
    };
  }

  async function saveMediaListEntry(payload = {}) {
    const mediaId = Number(payload.media_id) || 0;
    if (mediaId <= 0) throw new Error('media_id is required');

    const vars = { mediaId };
    const varDefs = ['$mediaId: Int'];
    const args = ['mediaId: $mediaId'];

    if (payload.status) {
      const st = String(payload.status).trim().toUpperCase();
      if (!LIST_STATUSES.includes(st)) throw new Error(`Invalid list status ${st}`);
      varDefs.push('$status: MediaListStatus');
      args.push('status: $status');
      vars.status = st;
    }
    if (payload.progress !== undefined && payload.progress !== null && Number(payload.progress) >= 0) {
      varDefs.push('$progress: Int');
      args.push('progress: $progress');
      vars.progress = Math.round(Number(payload.progress));
    }
    if (payload.score !== undefined && payload.score !== null && Number(payload.score) >= 0) {
      const rawScore = Math.min(100, Math.round(Number(payload.score) * 10));
      varDefs.push('$scoreRaw: Int');
      args.push('scoreRaw: $scoreRaw');
      vars.scoreRaw = rawScore;
    }
    if (payload.repeat !== undefined && payload.repeat !== null && Number(payload.repeat) >= 0) {
      varDefs.push('$repeat: Int');
      args.push('repeat: $repeat');
      vars.repeat = Math.round(Number(payload.repeat));
    }
    if (payload.priority !== undefined && payload.priority !== null && Number(payload.priority) >= 0) {
      varDefs.push('$priority: Int');
      args.push('priority: $priority');
      vars.priority = Math.round(Number(payload.priority));
    }
    if (typeof payload.private === 'boolean') {
      varDefs.push('$private: Boolean');
      args.push('private: $private');
      vars.private = payload.private;
    }
    if (typeof payload.hidden_from_status_lists === 'boolean') {
      varDefs.push('$hiddenFromStatusLists: Boolean');
      args.push('hiddenFromStatusLists: $hiddenFromStatusLists');
      vars.hiddenFromStatusLists = payload.hidden_from_status_lists;
    }
    if (Array.isArray(payload.custom_lists)) {
      varDefs.push('$customLists: [String]');
      args.push('customLists: $customLists');
      vars.customLists = payload.custom_lists;
    }
    if (payload.started_at !== undefined && payload.started_at !== null) {
      varDefs.push('$startedAt: FuzzyDateInput');
      args.push('startedAt: $startedAt');
      vars.startedAt = toFuzzyDateInput(payload.started_at);
    }
    if (payload.completed_at !== undefined && payload.completed_at !== null) {
      varDefs.push('$completedAt: FuzzyDateInput');
      args.push('completedAt: $completedAt');
      vars.completedAt = toFuzzyDateInput(payload.completed_at);
    }
    if (typeof payload.notes === 'string') {
      varDefs.push('$notes: String');
      args.push('notes: $notes');
      vars.notes = payload.notes;
    }

    const mutation = `mutation (${varDefs.join(', ')}) {
      SaveMediaListEntry(${args.join(', ')}) {
        id
        mediaId
        status
        progress
        score(format: POINT_10_DECIMAL)
        repeat
        priority
        private
        hiddenFromStatusLists
        customLists
        startedAt { year month day }
        completedAt { year month day }
        notes
        createdAt
        updatedAt
      }
    }`;

    const data = await gqlRequest(mutation, vars, { auth: true, isMutation: true });
    return {
      status: 'saved',
      entry: normalizeEntry(data.SaveMediaListEntry),
    };
  }

  async function fetchActivities({ userId = 0, mediaId = 0, page = 1, perPage = 25, signal = null } = {}) {
    let uid = Number(userId) || 0;
    if (uid <= 0) uid = await ensureUserId(signal);

    const vars = {
      userId: uid,
      page: Math.max(1, Number(page) || 1),
      perPage: Math.min(50, Math.max(1, Number(perPage) || 25)),
    };
    let varDefs = '$userId: Int, $page: Int, $perPage: Int';
    let actArgs = 'userId: $userId, type: ANIME_LIST, sort: ID_DESC';
    if (Number(mediaId) > 0) {
      varDefs += ', $mediaId: Int';
      actArgs += ', mediaId: $mediaId';
      vars.mediaId = Number(mediaId);
    }

    const query = `query (${varDefs}) {
      Page(page: $page, perPage: $perPage) {
        pageInfo { hasNextPage }
        activities(${actArgs}) {
          ... on ListActivity {
            id
            status
            progress
            createdAt
            siteUrl
            media {
              id
              idMal
              title { english romaji native }
              format
              episodes
              isAdult
              coverImage { extraLarge large color }
              bannerImage
            }
          }
        }
      }
    }`;

    const data = await gqlRequest(query, vars, { auth: true, signal });
    const p = (data && data.Page) || {};
    const list = Array.isArray(p.activities) ? p.activities : [];
    return {
      activities: list.filter((a) => a && a.id > 0).map((a) => ({
        id: a.id,
        status: a.status || '',
        progress: a.progress || '',
        created_at: a.createdAt || 0,
        site_url: a.siteUrl || '',
        media: normalizeMedia(a.media),
      })),
      has_next_page: Boolean(p.pageInfo && p.pageInfo.hasNextPage),
      page: vars.page,
    };
  }

  async function deleteActivity(activityId) {
    const id = Number(activityId) || 0;
    if (id <= 0) throw new Error('valid activity id required');
    const data = await gqlRequest(
      'mutation ($id: Int) { DeleteActivity(id: $id) { deleted } }',
      { id },
      { auth: true, isMutation: true }
    );
    return {
      status: 'deleted',
      deleted: Boolean(data && data.DeleteActivity && data.DeleteActivity.deleted),
    };
  }

  async function deleteMediaListEntry(entryId, mediaId = 0, { keepActivities = false } = {}) {
    const id = Number(entryId) || 0;
    if (id <= 0) throw new Error('valid entry id required');
    let mId = Number(mediaId) || 0;
    if (!keepActivities && mId <= 0) {
      try {
        const lookup = await gqlRequest(
          'query ($id: Int) { MediaList(id: $id) { mediaId } }',
          { id },
          { auth: true }
        );
        mId = Number(lookup && lookup.MediaList && lookup.MediaList.mediaId) || 0;
      } catch {
        // optional lookup
      }
    }

    const data = await gqlRequest(
      'mutation ($id: Int) { DeleteMediaListEntry(id: $id) { deleted } }',
      { id },
      { auth: true, isMutation: true }
    );
    const deleted = Boolean(data && data.DeleteMediaListEntry && data.DeleteMediaListEntry.deleted);
    let activitiesDeleted = 0;

    if (!keepActivities && mId > 0) {
      try {
        const uid = await ensureUserId(null);
        if (uid > 0) {
          const actPage = await fetchActivities({ userId: uid, mediaId: mId, page: 1, perPage: 25 });
          for (const act of actPage.activities) {
            try {
              const res = await deleteActivity(act.id);
              if (res.deleted) activitiesDeleted++;
            } catch {
              // ignore individual failure
            }
          }
        }
      } catch {
        // non-fatal cleanup failure
      }
    }

    return {
      status: 'deleted',
      deleted,
      activities_deleted: activitiesDeleted,
      media_id: mId,
    };
  }

  async function toggleFavorite(animeId) {
    const id = Number(animeId) || 0;
    if (id <= 0) throw new Error('valid anime_id required');
    const mutation = `mutation ($id: Int) {
      ToggleFavourite(animeId: $id) {
        anime {
          nodes { id }
        }
      }
    }`;
    const data = await gqlRequest(mutation, { id }, { auth: true, isMutation: true });
    const nodes = (data && data.ToggleFavourite && data.ToggleFavourite.anime && data.ToggleFavourite.anime.nodes) || [];
    const isFav = nodes.some((n) => Number(n.id) === id);
    return {
      anime_id: id,
      is_favourite: isFav,
    };
  }

  async function liveSearch(filters = {}, { signal = null } = {}) {
    const page = Math.max(1, Number(filters.page) || 1);
    const perPage = Math.min(50, Math.max(1, Number(filters.perPage) || 24));
    const q = String(filters.q || '').trim();
    const rawSort = Array.isArray(filters.sort)
      ? filters.sort
      : String(filters.sort || '').split(',').map((s) => s.trim()).filter(Boolean);
    const sort = rawSort.length > 0 ? rawSort : (q ? ['SEARCH_MATCH'] : ['POPULARITY_DESC']);

    const vars = { page, perPage, sort };
    const varDefs = ['$page: Int', '$perPage: Int', '$sort: [MediaSort]'];
    const args = ['type: ANIME', 'sort: $sort'];

    if (!filters.allowNSFW) {
      args.push('isAdult: false');
    } else if (filters.adultOnly) {
      args.push('isAdult: true');
    }
    if (q) {
      varDefs.push('$search: String');
      args.push('search: $search');
      vars.search = q;
    }
    if (Array.isArray(filters.genres) && filters.genres.length > 0) {
      varDefs.push('$genres: [String]');
      args.push('genre_in: $genres');
      vars.genres = filters.genres;
    }
    if (Array.isArray(filters.tags) && filters.tags.length > 0) {
      varDefs.push('$tags: [String]');
      args.push('tag_in: $tags');
      vars.tags = filters.tags;
    }
    if (filters.season) {
      varDefs.push('$season: MediaSeason');
      args.push('season: $season');
      vars.season = String(filters.season).trim().toUpperCase();
    }
    if (Number(filters.year) > 0) {
      varDefs.push('$year: Int');
      args.push('seasonYear: $year');
      vars.year = Number(filters.year);
    }
    if (filters.format) {
      varDefs.push('$format: MediaFormat');
      args.push('format: $format');
      vars.format = String(filters.format).trim().toUpperCase();
    }
    if (filters.status) {
      varDefs.push('$status: MediaStatus');
      args.push('status: $status');
      vars.status = String(filters.status).trim().toUpperCase();
    }

    const query = `query (${varDefs.join(', ')}) {
      Page(page: $page, perPage: $perPage) {
        pageInfo { currentPage hasNextPage }
        media(${args.join(', ')}) {
          id
          idMal
          title { english romaji native }
          format
          status
          episodes
          duration
          season
          seasonYear
          averageScore
          genres
          isAdult
          coverImage { extraLarge large color }
          bannerImage
          nextAiringEpisode { episode airingAt timeUntilAiring }
        }
      }
    }`;

    let data;
    try {
      data = await gqlRequest(query, vars, { auth: Boolean(accessToken), signal });
    } catch (err) {
      // If a stale user token returns 401 during public search, retry anonymously.
      if (err && err.status === 401 && accessToken) {
        data = await gqlRequest(query, vars, { auth: false, signal });
      } else {
        throw err;
      }
    }
    const p = (data && data.Page) || {};
    return {
      current_page: Number(p.pageInfo && p.pageInfo.currentPage) || page,
      has_next_page: Boolean(p.pageInfo && p.pageInfo.hasNextPage),
      results: (Array.isArray(p.media) ? p.media : []).map(normalizeMedia).filter(Boolean),
    };
  }

  window.AniListClient = {
    setSession,
    clearSession,
    setDirectEnabled,
    setEndpointForTest,
    isDirectEnabled,
    isDirectAvailable,
    hasToken,
    getUserId,
    fetchProfile,
    fetchWatchlist,
    saveMediaListEntry,
    deleteMediaListEntry,
    toggleFavorite,
    fetchActivities,
    deleteActivity,
    liveSearch,
  };
})();
