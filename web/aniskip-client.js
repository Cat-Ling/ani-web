// SPDX-FileCopyrightText: 2026 ani-web contributors
// SPDX-License-Identifier: GPL-3.0-or-later

(() => {
  'use strict';

  const API_BASE = 'https://api.aniskip.com';
  const STORAGE_KEY = 'ani_web_aniskip_v1';
  const LEGACY_AUTOSKIP_KEY = 'ani_web_autoskip';
  const MAX_VOTE_HISTORY = 500;
  const DEFAULT_PREVIEW_TIME = 2;
  const SKIP_BUFFER = 0.003;
  const SKIP_TYPES = ['op', 'mixed-op', 'recap', 'ed', 'mixed-ed'];
  const CATEGORY_MODES = ['auto', 'manual', 'off'];
  const UUID_RE = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

  const TYPE_META = {
    op: {
      key: 'op',
      label: 'Intro (OP)',
      short: 'OP',
      noun: 'Intro',
      skipLabel: 'Skip Intro',
      markerClass: 'is-op',
    },
    'mixed-op': {
      key: 'mixed-op',
      label: 'Mixed Intro',
      short: 'Mixed OP',
      noun: 'Mixed Intro',
      skipLabel: 'Skip Mixed Intro',
      markerClass: 'is-mixed-op',
    },
    recap: {
      key: 'recap',
      label: 'Recap',
      short: 'Recap',
      noun: 'Recap',
      skipLabel: 'Skip Recap',
      markerClass: 'is-recap',
    },
    ed: {
      key: 'ed',
      label: 'Ending (ED)',
      short: 'ED',
      noun: 'Ending',
      skipLabel: 'Skip Ending',
      markerClass: 'is-ed',
    },
    'mixed-ed': {
      key: 'mixed-ed',
      label: 'Mixed Ending',
      short: 'Mixed ED',
      noun: 'Mixed Ending',
      skipLabel: 'Skip Mixed Ending',
      markerClass: 'is-mixed-ed',
    },
  };

  function defaultCategories() {
    return {
      op: 'auto',
      'mixed-op': 'manual',
      recap: 'auto',
      ed: 'auto',
      'mixed-ed': 'manual',
    };
  }

  function normalizeSkipType(raw) {
    const t = String(raw || '').toLowerCase().trim();
    if (t === 'mixed-op') return 'mixed-op';
    if (t === 'mixed-ed') return 'mixed-ed';
    if (t === 'recap') return 'recap';
    if (t === 'ed' || t === 'outro' || t === 'ending') return 'ed';
    return 'op';
  }

  function getTypeMeta(raw) {
    return TYPE_META[normalizeSkipType(raw)] || TYPE_META.op;
  }

  function isValidUUID(raw) {
    return UUID_RE.test(String(raw || '').trim());
  }

  function generateUUID() {
    const g = typeof globalThis !== 'undefined' ? globalThis : {};
    if (g.crypto && typeof g.crypto.randomUUID === 'function') {
      return g.crypto.randomUUID().toLowerCase();
    }
    const bytes = new Uint8Array(16);
    if (g.crypto && typeof g.crypto.getRandomValues === 'function') {
      g.crypto.getRandomValues(bytes);
    } else {
      for (let i = 0; i < 16; i++) {
        bytes[i] = Math.floor(Math.random() * 256);
      }
    }
    bytes[6] = (bytes[6] & 0x0f) | 0x40;
    bytes[8] = (bytes[8] & 0x3f) | 0x80;
    const hex = Array.from(bytes, (b) => b.toString(16).padStart(2, '0')).join('');
    return `${hex.slice(0, 8)}-${hex.slice(8, 12)}-${hex.slice(12, 16)}-${hex.slice(16, 20)}-${hex.slice(20)}`;
  }

  function sanitizeStats(raw) {
    const s = raw && typeof raw === 'object' ? raw : {};
    const clampInt = (v, max) => {
      const n = Math.floor(Number(v) || 0);
      return Number.isFinite(n) && n > 0 ? Math.min(max, n) : 0;
    };
    return {
      skipped: clampInt(s.skipped, 1000000),
      time_saved_sec: clampInt(s.time_saved_sec, 1000000000),
      submitted: clampInt(s.submitted, 1000000),
      upvoted: clampInt(s.upvoted, 1000000),
      downvoted: clampInt(s.downvoted, 1000000),
    };
  }

  function sanitizeVotes(raw) {
    if (!raw || typeof raw !== 'object') return {};
    const kept = [];
    for (const [k, v] of Object.entries(raw)) {
      if (isValidUUID(k) && (v === 'upvote' || v === 'downvote')) {
        kept.push([k.toLowerCase(), v]);
      }
    }
    const sliced = kept.slice(-MAX_VOTE_HISTORY);
    const out = {};
    for (const [k, v] of sliced) {
      out[k] = v;
    }
    return out;
  }

  function getStorage(explicit) {
    if (explicit !== undefined) return explicit;
    try {
      return typeof localStorage !== 'undefined' ? localStorage : null;
    } catch {
      return null;
    }
  }

  function defaultSettings(storageArg) {
    const st = getStorage(storageArg);
    let legacyAuto = false;
    try {
      legacyAuto = Boolean(st && st.getItem(LEGACY_AUTOSKIP_KEY) === '1');
    } catch {
      legacyAuto = false;
    }
    return {
      autoSkip: legacyAuto,
      categories: defaultCategories(),
      showMarkers: true,
      showVoteOnOverlay: true,
      showUndoToast: true,
      showSubmitButton: false,
      submitterId: generateUUID(),
      stats: sanitizeStats(null),
      votes: {},
      updatedAt: 0,
    };
  }

  function normalizeSettings(raw, fallbackStorage) {
    const base = defaultSettings(fallbackStorage);
    if (!raw || typeof raw !== 'object') return base;

    const cats = defaultCategories();
    if (raw.categories && typeof raw.categories === 'object') {
      for (const t of SKIP_TYPES) {
        const val = String(raw.categories[t] || '').toLowerCase().trim();
        if (CATEGORY_MODES.includes(val)) {
          cats[t] = val;
        }
      }
    }

    const rawId = raw.submitterId || raw.submitter_id;
    const rawAuto = raw.autoSkip !== undefined ? raw.autoSkip : raw.auto_skip;
    const rawMarkers = raw.showMarkers !== undefined ? raw.showMarkers : raw.show_markers;
    const rawVoteOverlay = raw.showVoteOnOverlay !== undefined ? raw.showVoteOnOverlay : raw.show_vote_on_overlay;
    const rawUndo = raw.showUndoToast !== undefined ? raw.showUndoToast : raw.show_undo_toast;
    const rawSubmitBtn = raw.showSubmitButton !== undefined ? raw.showSubmitButton : raw.show_submit_button;

    return {
      autoSkip: typeof rawAuto === 'boolean' ? rawAuto : base.autoSkip,
      categories: cats,
      showMarkers: typeof rawMarkers === 'boolean' ? rawMarkers : base.showMarkers,
      showVoteOnOverlay: typeof rawVoteOverlay === 'boolean' ? rawVoteOverlay : base.showVoteOnOverlay,
      showUndoToast: typeof rawUndo === 'boolean' ? rawUndo : base.showUndoToast,
      showSubmitButton: typeof rawSubmitBtn === 'boolean' ? rawSubmitBtn : base.showSubmitButton,
      submitterId: isValidUUID(rawId) ? String(rawId).trim().toLowerCase() : base.submitterId,
      stats: sanitizeStats(raw.stats),
      votes: sanitizeVotes(raw.votes),
      updatedAt: Math.max(0, Math.floor(Number(raw.updatedAt || raw.updated_at || 0) || 0)),
    };
  }

  function loadSettings(storageArg) {
    const st = getStorage(storageArg);
    if (!st) return defaultSettings(null);
    let parsed = null;
    try {
      const raw = st.getItem(STORAGE_KEY);
      if (raw) parsed = JSON.parse(raw);
    } catch {
      parsed = null;
    }
    const normalized = normalizeSettings(parsed, st);
    if (!parsed || !isValidUUID(parsed.submitterId)) {
      saveSettings(normalized, st);
    }
    return normalized;
  }

  function saveSettings(settings, storageArg) {
    const st = getStorage(storageArg);
    const next = normalizeSettings(settings, st);
    next.votes = sanitizeVotes(next.votes);
    if (st) {
      try {
        st.setItem(STORAGE_KEY, JSON.stringify(next));
        st.setItem(LEGACY_AUTOSKIP_KEY, next.autoSkip ? '1' : '0');
      } catch {
        // ignore storage quota errors
      }
    }
    return next;
  }

  function resolveSegmentAction(seg, settings) {
    const type = normalizeSkipType(seg && (seg.type || seg.skipType));
    const cats = (settings && settings.categories) || defaultCategories();
    const fallbackMode = (type === 'mixed-op' || type === 'mixed-ed') ? 'manual' : 'auto';
    const mode = CATEGORY_MODES.includes(cats[type]) ? cats[type] : fallbackMode;
    if (mode === 'off') return 'off';
    if (!settings || !settings.autoSkip) return 'manual';
    return mode;
  }

  function toSyncPayload(settings) {
    const s = normalizeSettings(settings, null);
    return {
      auto_skip: Boolean(s.autoSkip),
      submitter_id: s.submitterId,
      categories: Object.assign({}, s.categories),
      show_markers: Boolean(s.showMarkers),
      show_vote_on_overlay: Boolean(s.showVoteOnOverlay),
      show_undo_toast: Boolean(s.showUndoToast),
      show_submit_button: Boolean(s.showSubmitButton),
      stats: Object.assign({}, s.stats),
    };
  }

  function mergeRemoteSettings(localRaw, remoteRaw, { applyRemoteSettings = true } = {}) {
    const local = normalizeSettings(localRaw, null);
    if (!remoteRaw || typeof remoteRaw !== 'object') return local;

    const remoteCats = defaultCategories();
    const hasRemoteCats = Boolean(remoteRaw.categories && typeof remoteRaw.categories === 'object');
    if (hasRemoteCats) {
      for (const t of SKIP_TYPES) {
        const v = String(remoteRaw.categories[t] || '').toLowerCase().trim();
        remoteCats[t] = CATEGORY_MODES.includes(v) ? v : local.categories[t];
      }
    }

    const rStats = sanitizeStats(remoteRaw.stats);
    const mergedStats = {
      skipped: Math.max(local.stats.skipped, rStats.skipped),
      time_saved_sec: Math.max(local.stats.time_saved_sec, rStats.time_saved_sec),
      submitted: Math.max(local.stats.submitted, rStats.submitted),
      upvoted: Math.max(local.stats.upvoted, rStats.upvoted),
      downvoted: Math.max(local.stats.downvoted, rStats.downvoted),
    };

    const remoteUuid = isValidUUID(remoteRaw.submitter_id)
      ? String(remoteRaw.submitter_id).trim().toLowerCase()
      : (isValidUUID(remoteRaw.submitterId) ? String(remoteRaw.submitterId).trim().toLowerCase() : '');

    return {
      autoSkip: applyRemoteSettings && typeof remoteRaw.auto_skip === 'boolean' ? remoteRaw.auto_skip : local.autoSkip,
      categories: applyRemoteSettings && hasRemoteCats ? remoteCats : Object.assign({}, local.categories),
      showMarkers: applyRemoteSettings && typeof remoteRaw.show_markers === 'boolean' ? remoteRaw.show_markers : local.showMarkers,
      showVoteOnOverlay: applyRemoteSettings && typeof remoteRaw.show_vote_on_overlay === 'boolean' ? remoteRaw.show_vote_on_overlay : local.showVoteOnOverlay,
      showUndoToast: applyRemoteSettings && typeof remoteRaw.show_undo_toast === 'boolean' ? remoteRaw.show_undo_toast : local.showUndoToast,
      showSubmitButton: applyRemoteSettings && typeof remoteRaw.show_submit_button === 'boolean' ? remoteRaw.show_submit_button : local.showSubmitButton,
      submitterId: remoteUuid || local.submitterId || generateUUID(),
      stats: mergedStats,
      votes: Object.assign({}, local.votes),
      updatedAt: Math.max(local.updatedAt, Number(remoteRaw.updated_at || 0) || 0),
    };
  }

  function parseTimestamp(raw) {
    if (typeof raw === 'number') {
      return Number.isFinite(raw) && raw >= 0 ? Math.round(raw * 1000) / 1000 : NaN;
    }
    const s = String(raw ?? '').trim().replace(',', '.');
    if (!s) return NaN;
    if (/^\d+(?:\.\d+)?$/.test(s)) {
      const n = Number(s);
      return Number.isFinite(n) && n >= 0 ? Math.round(n * 1000) / 1000 : NaN;
    }
    const parts = s.split(':');
    if (parts.length < 2 || parts.length > 3) return NaN;
    let total = 0;
    for (let i = 0; i < parts.length; i++) {
      const p = parts[i].trim();
      const isLast = i === parts.length - 1;
      const re = isLast ? /^\d+(?:\.\d+)?$/ : /^\d+$/;
      if (!re.test(p)) return NaN;
      const val = Number(p);
      if (!Number.isFinite(val) || val < 0) return NaN;
      if (i > 0 && val >= 60) return NaN;
      total = total * 60 + val;
    }
    return Number.isFinite(total) ? Math.round(total * 1000) / 1000 : NaN;
  }

  function formatTimestamp(sec, precise = false) {
    const n = Number(sec);
    if (!Number.isFinite(n) || n < 0 || n > 86400 * 100) return precise ? '0:00.000' : '0:00';
    const totalMs = Math.round(n * 1000);
    const whole = Math.floor(totalMs / 1000);
    const ms = totalMs % 1000;
    const h = Math.floor(whole / 3600);
    const m = Math.floor((whole % 3600) / 60);
    const s = whole % 60;
    const pad = (v) => (v < 10 ? `0${v}` : String(v));
    const base = h > 0 ? `${h}:${pad(m)}:${pad(s)}` : `${m}:${pad(s)}`;
    if (precise) return `${base}.${String(ms).padStart(3, '0')}`;
    if (ms === 0) return base;
    return `${base}.${String(ms).padStart(3, '0').replace(/0+$/, '')}`;
  }

  function getPreviewSeekTime(startTime, endTime, { playbackRate = 1, ctrlKey = false, shiftKey = false, skipToEnd = false } = {}) {
    let lead = DEFAULT_PREVIEW_TIME;
    if (ctrlKey) lead = 0.5;
    if (shiftKey) lead = 0.25;
    const rate = Number.isFinite(Number(playbackRate)) && Number(playbackRate) > 0 ? Number(playbackRate) : 1;
    if (skipToEnd || startTime <= 0.001) {
      return Math.max(0, Number(endTime) || 0);
    }
    return Math.max(0, (Number(startTime) || 0) - lead * rate);
  }

  function getWheelStep({ ctrlKey = false, shiftKey = false, metaKey = false } = {}) {
    const ctrl = Boolean(ctrlKey || metaKey);
    if (shiftKey) return ctrl ? 1 : 0.001;
    return ctrl ? 0.1 : 0.01;
  }

  function formatDurationSaved(sec) {
    const total = Math.max(0, Math.floor(Number(sec) || 0));
    if (total < 60) return `${total}s`;
    const mins = Math.floor(total / 60);
    if (mins < 60) return `${mins}m`;
    const hrs = Math.floor(mins / 60);
    const remMins = mins % 60;
    return remMins > 0 ? `${hrs}h ${remMins}m` : `${hrs}h`;
  }

  function resolveFetch(opts) {
    if (opts && typeof opts.fetchImpl === 'function') return opts.fetchImpl;
    if (typeof fetch === 'function') return fetch.bind(globalThis);
    throw new Error('fetch is not available');
  }

  async function readAniSkipResponse(res) {
    let data = null;
    try {
      data = await res.json();
    } catch {
      data = null;
    }
    return data;
  }

  async function voteSkipTime(skipId, voteType, opts = {}) {
    const id = String(skipId || '').trim();
    if (!isValidUUID(id)) {
      throw new Error('This skip segment does not have a valid AniSkip ID.');
    }
    if (voteType !== 'upvote' && voteType !== 'downvote') {
      throw new Error('Vote must be upvote or downvote.');
    }
    const fetchFn = resolveFetch(opts);
    const base = String(opts.baseUrl || API_BASE).replace(/\/+$/, '');
    const res = await fetchFn(`${base}/v2/skip-times/vote/${encodeURIComponent(id)}`, {
      method: 'POST',
      headers: {
        'Content-Type': 'application/json',
        Accept: 'application/json',
      },
      body: JSON.stringify({ voteType }),
      signal: opts.signal,
    });
    const data = await readAniSkipResponse(res);
    if (res.status === 429) {
      throw new Error('AniSkip rate limit reached. Wait a minute before voting again.');
    }
    if (!res.ok) {
      const msg = (data && (Array.isArray(data.message) ? data.message.join(', ') : data.message)) || `Vote failed (HTTP ${res.status})`;
      throw new Error(String(msg));
    }
    return {
      skipId: id,
      voteType,
      message: (data && data.message) || 'Success',
    };
  }

  async function submitSkipTime(params, opts = {}) {
    const malId = Math.floor(Number(params && params.malId));
    const epNum = Number(params && params.episode);
    const skipType = normalizeSkipType(params && params.skipType);
    const startTime = Number(params && params.startTime);
    const endTime = Number(params && params.endTime);
    const episodeLength = Number(params && params.episodeLength);
    const submitterId = String((params && params.submitterId) || '').trim().toLowerCase();
    const providerName = String((params && params.providerName) || 'ani-web').trim().slice(0, 64) || 'ani-web';

    if (!Number.isFinite(malId) || malId < 1) {
      throw new Error('Missing MyAnimeList ID for this title.');
    }
    if (!Number.isFinite(epNum) || epNum < 0) {
      throw new Error('Invalid episode number for AniSkip.');
    }
    if (!Number.isFinite(startTime) || startTime < 0 || !Number.isFinite(endTime) || endTime <= startTime) {
      throw new Error('End time must be after start time.');
    }
    if (endTime - startTime < 1) {
      throw new Error('Skip segment must be at least 1 second long.');
    }
    if (!Number.isFinite(episodeLength) || episodeLength <= 0) {
      throw new Error('Wait for the video duration to load before submitting.');
    }
    if (endTime > episodeLength + 1) {
      throw new Error('End time cannot exceed episode duration.');
    }
    if (!isValidUUID(submitterId)) {
      throw new Error('Invalid submitter UUID.');
    }

    const epStr = String(params.episode).trim();
    const round3 = (n) => Math.round(n * 1000) / 1000;
    const body = {
      skipType,
      providerName,
      startTime: round3(startTime),
      endTime: round3(Math.min(endTime, episodeLength)),
      episodeLength: round3(episodeLength),
      submitterId,
    };

    const fetchFn = resolveFetch(opts);
    const base = String(opts.baseUrl || API_BASE).replace(/\/+$/, '');
    const res = await fetchFn(`${base}/v2/skip-times/${malId}/${encodeURIComponent(epStr)}`, {
      method: 'POST',
      headers: {
        'Content-Type': 'application/json',
        Accept: 'application/json',
      },
      body: JSON.stringify(body),
      signal: opts.signal,
    });
    const data = await readAniSkipResponse(res);
    if (res.status === 429) {
      throw new Error('AniSkip rate limit reached. Wait a minute before submitting again.');
    }
    if (!res.ok) {
      const msg = (data && (Array.isArray(data.message) ? data.message.join(', ') : data.message)) || `Submit failed (HTTP ${res.status})`;
      throw new Error(String(msg));
    }

    const skipId = (data && data.skipId) || '';
    const meta = getTypeMeta(skipType);
    return {
      skipId,
      message: (data && data.message) || 'Submitted',
      segment: {
        skip_id: skipId,
        type: skipType,
        label: meta.skipLabel,
        start_time: body.startTime,
        end_time: body.endTime,
        episode_length: body.episodeLength,
      },
    };
  }

  async function fetchSkipTimesDirect(malId, episode, episodeLength = 0, opts = {}) {
    const id = Math.floor(Number(malId));
    const epStr = String(episode ?? '').trim();
    const epNum = Number(epStr);
    if (!Number.isFinite(id) || id < 1 || !epStr || !Number.isFinite(epNum) || epNum < 0) {
      return [];
    }
    const len = Number.isFinite(Number(episodeLength)) && Number(episodeLength) > 0
      ? (Math.round(Number(episodeLength) * 1000) / 1000)
      : 0;
    const qs = new URLSearchParams();
    for (const t of ['op', 'ed', 'mixed-op', 'mixed-ed', 'recap']) {
      qs.append('types', t);
    }
    qs.set('episodeLength', String(len));

    const fetchFn = resolveFetch(opts);
    const base = String(opts.baseUrl || API_BASE).replace(/\/+$/, '');
    const res = await fetchFn(`${base}/v2/skip-times/${id}/${encodeURIComponent(epStr)}?${qs.toString()}`, {
      method: 'GET',
      headers: { Accept: 'application/json' },
      signal: opts.signal,
    });
    if (res.status === 404) return [];
    if (!res.ok) {
      throw new Error(`AniSkip fetch failed (HTTP ${res.status})`);
    }
    const data = await readAniSkipResponse(res);
    if (!data || !data.found || !Array.isArray(data.results)) return [];
    return data.results
      .map((r) => {
        const start = Number(r && r.interval && r.interval.startTime);
        const end = Number(r && r.interval && r.interval.endTime);
        if (!Number.isFinite(start) || !Number.isFinite(end) || end <= start) return null;
        const type = normalizeSkipType(r.skipType);
        const meta = getTypeMeta(type);
        return {
          skip_id: String((r && r.skipId) || '').trim(),
          type,
          label: meta.skipLabel,
          start_time: start,
          end_time: end,
          episode_length: Number((r && r.episodeLength) || 0) || 0,
        };
      })
      .filter(Boolean);
  }

  const exported = {
    API_BASE,
    STORAGE_KEY,
    DEFAULT_PREVIEW_TIME,
    SKIP_BUFFER,
    SKIP_TYPES,
    CATEGORY_MODES,
    TYPE_META,
    defaultCategories,
    normalizeSkipType,
    getTypeMeta,
    isValidUUID,
    generateUUID,
    defaultSettings,
    normalizeSettings,
    loadSettings,
    saveSettings,
    resolveSegmentAction,
    toSyncPayload,
    mergeRemoteSettings,
    parseTimestamp,
    formatTimestamp,
    getPreviewSeekTime,
    getWheelStep,
    formatDurationSaved,
    voteSkipTime,
    submitSkipTime,
    fetchSkipTimesDirect,
  };

  if (typeof window !== 'undefined') {
    window.AniSkipClient = exported;
  }
  if (typeof module !== 'undefined' && module.exports) {
    module.exports = exported;
  }
})();
