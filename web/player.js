// SPDX-FileCopyrightText: 2026 ani-web contributors
// SPDX-License-Identifier: GPL-3.0-or-later

/* global Hls */
(() => {
  'use strict';

  const SPEED_STEPS = [0.5, 0.75, 1, 1.25, 1.5, 1.75, 2];
  const DRAFT_SKIP_BUFFER = 0.003;
  const FRAME_STEP_SEC = 1001 / 24000;

  const ICONS = {
    play: '<svg width="18" height="18" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><path d="M7.5 4.8a1 1 0 0 1 1.52-.85l10.6 6.7a1 1 0 0 1 0 1.7l-10.6 6.7A1 1 0 0 1 7.5 18.2V4.8Z"/></svg>',
    pause: '<svg width="18" height="18" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><rect x="6" y="4" width="4.5" height="16" rx="1.5"/><rect x="13.5" y="4" width="4.5" height="16" rx="1.5"/></svg>',
    volHigh: '<svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><polygon points="11 5 6 9 2 9 2 15 6 15 11 19 11 5" fill="currentColor"/><path d="M15.5 8.5a5 5 0 0 1 0 7"/><path d="M19 5a9.5 9.5 0 0 1 0 14"/></svg>',
    volLow: '<svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><polygon points="11 5 6 9 2 9 2 15 6 15 11 19 11 5" fill="currentColor"/><path d="M15.5 8.5a5 5 0 0 1 0 7"/></svg>',
    volMute: '<svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><polygon points="11 5 6 9 2 9 2 15 6 15 11 19 11 5" fill="currentColor"/><line x1="22" y1="9" x2="16" y2="15"/><line x1="16" y1="9" x2="22" y2="15"/></svg>',
    cc: '<svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect x="2" y="5" width="20" height="14" rx="3"/><path d="M9.5 10.5a2 2 0 1 0 0 3"/><path d="M16.5 10.5a2 2 0 1 0 0 3"/></svg>',
    gear: '<svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="12" cy="12" r="3"/><path d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 1 1-2.83 2.83l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 1 1-4 0v-.09A1.65 1.65 0 0 0 9 19.4a1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 1 1-2.83-2.83l.06-.06a1.65 1.65 0 0 0 .33-1.82 1.65 1.65 0 0 0-1.51-1H3a2 2 0 1 1 0-4h.09A1.65 1.65 0 0 0 4.6 9a1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 1 1 2.83-2.83l.06.06a1.65 1.65 0 0 0 1.82.33H9a1.65 1.65 0 0 0 1-1.51V3a2 2 0 1 1 4 0v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 1 1 2.83 2.83l-.06.06a1.65 1.65 0 0 0-.33 1.82V9a1.65 1.65 0 0 0 1.51 1H21a2 2 0 1 1 0 4h-.09a1.65 1.65 0 0 0-1.51 1z"/></svg>',
    pip: '<svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect x="2" y="4" width="20" height="16" rx="3"/><rect x="12" y="11" width="7" height="5" rx="1" fill="currentColor"/></svg>',
    theaterEnter: '<svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect x="2" y="5" width="20" height="14" rx="2.5"/><path d="M16 9v6"/></svg>',
    theaterExit: '<svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect x="4" y="6" width="16" height="12" rx="2.5"/><path d="M2 5v14"/><path d="M22 5v14"/></svg>',
    fsEnter: '<svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><polyline points="15 3 21 3 21 9"/><polyline points="9 21 3 21 3 15"/><line x1="21" y1="3" x2="14" y2="10"/><line x1="3" y1="21" x2="10" y2="14"/></svg>',
    fsExit: '<svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><polyline points="4 14 10 14 10 20"/><polyline points="20 10 14 10 14 4"/><line x1="14" y1="10" x2="21" y2="3"/><line x1="3" y1="21" x2="10" y2="14"/></svg>',
    prev: '<svg width="16" height="16" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><rect x="4" y="5" width="3" height="14" rx="1"/><path d="M19.5 5.4a1 1 0 0 1 0 1.7l-9.2 5.6a1 1 0 0 1 0-1.4l9.2-5.9Z" opacity="0"/><path d="M20 6.2v11.6a1 1 0 0 1-1.52.85l-9.4-5.8a1 1 0 0 1 0-1.7l9.4-5.8A1 1 0 0 1 20 6.2Z"/></svg>',
    next: '<svg width="16" height="16" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><path d="M4 6.2v11.6a1 1 0 0 0 1.52.85l9.4-5.8a1 1 0 0 0 0-1.7l-9.4-5.8A1 1 0 0 0 4 6.2Z"/><rect x="17" y="5" width="3" height="14" rx="1"/></svg>',
    back10: '<svg width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M3 12a9 9 0 1 0 3-6.7L3 8"/><polyline points="3 3 3 8 8 8"/></svg>',
    fwd10: '<svg width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M21 12a9 9 0 1 1-3-6.7L21 8"/><polyline points="21 3 21 8 16 8"/></svg>',
    chevronLeft: '<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><polyline points="15 18 9 12 15 6"/></svg>',
    chevronRight: '<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><polyline points="9 18 15 12 9 6"/></svg>',
    check: '<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><polyline points="20 6 9 17 4 12"/></svg>',
    skip: '<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><polygon points="5 4 15 12 5 20 5 4" fill="currentColor"/><line x1="19" y1="5" x2="19" y2="19"/></svg>',
    thumbUp: '<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M7 10v11"/><path d="M15 5.88 14 10h5.83a2 2 0 0 1 1.92 2.56l-2.33 8A2 2 0 0 1 17.5 22H4a2 2 0 0 1-2-2v-8a2 2 0 0 1 2-2h2.76a2 2 0 0 0 1.79-1.11L12 2a3.13 3.13 0 0 1 3 3.88Z"/></svg>',
    thumbUpFill: '<svg width="14" height="14" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><path d="M2 12a2 2 0 0 1 2-2h2v12H4a2 2 0 0 1-2-2v-8Zm6.5-1.11L12 2a3.13 3.13 0 0 1 3 3.88L14 10h5.83a2 2 0 0 1 1.92 2.56l-2.33 8A2 2 0 0 1 17.5 22H8V11.4c0-.18.18-.35.5-.51Z"/></svg>',
    thumbDown: '<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M17 14V3"/><path d="M9 18.12 10 14H4.17a2 2 0 0 1-1.92-2.56l2.33-8A2 2 0 0 1 6.5 2H20a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2h-2.76a2 2 0 0 0-1.79 1.11L12 22a3.13 3.13 0 0 1-3-3.88Z"/></svg>',
    thumbDownFill: '<svg width="14" height="14" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><path d="M22 12a2 2 0 0 1-2 2h-2V2h2a2 2 0 0 1 2 2v8Zm-6.5 1.11L12 22a3.13 3.13 0 0 1-3-3.88L10 14H4.17a2 2 0 0 1-1.92-2.56l2.33-8A2 2 0 0 1 6.5 2H16v10.6c0 .18-.18.35-.5.51Z"/></svg>',
    undo: '<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.1" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M9 14 4 9l5-5"/><path d="M4 9h10.5a5.5 5.5 0 0 1 5.5 5.5a5.5 5.5 0 0 1-5.5 5.5H11"/></svg>',
    scissors: '<svg width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="6" cy="6" r="3"/><circle cx="6" cy="18" r="3"/><line x1="20" y1="4" x2="8.12" y2="15.88"/><line x1="14.47" y1="14.48" x2="20" y2="20"/><line x1="8.12" y1="8.12" x2="12" y2="12"/></svg>',
    close: '<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" aria-hidden="true"><line x1="18" y1="6" x2="6" y2="18"/><line x1="6" y1="6" x2="18" y2="18"/></svg>',
  };

  function fmtTime(sec) {
    if (!Number.isFinite(sec) || sec < 0) return '0:00';
    const s = Math.floor(sec);
    const h = Math.floor(s / 3600);
    const m = Math.floor((s % 3600) / 60);
    const r = s % 60;
    const pad = (n) => (n < 10 ? '0' + n : '' + n);
    return h > 0 ? `${h}:${pad(m)}:${pad(r)}` : `${m}:${pad(r)}`;
  }

  function escHtml(s) {
    return String(s || '')
      .replace(/&/g, '&amp;')
      .replace(/</g, '&lt;')
      .replace(/>/g, '&gt;')
      .replace(/"/g, '&quot;');
  }

  function formatSkipType(type) {
    const t = String(type || '').toLowerCase().trim();
    if (t === 'ed' || t === 'mixed-ed' || t === 'outro' || t === 'ending') return 'Ending';
    if (t === 'recap') return 'Recap';
    return 'Intro';
  }

  function decodeVTTEntities(str) {
    return String(str || '')
      .replace(/&nbsp;/gi, ' ')
      .replace(/&quot;/gi, '"')
      .replace(/&#39;|&apos;/gi, "'")
      .replace(/&lt;/gi, '<')
      .replace(/&gt;/gi, '>')
      .replace(/&amp;/gi, '&');
  }

  function cleanEpisodeTitle(epTitle, epNum, animeTitle) {
    let raw = String(epTitle || '').replace(/<[^>]*>/g, '').replace(/\s+/g, ' ').trim();
    if (!raw) return '';
    const epStr = String(epNum || '').trim();
    const norm = (s) => String(s || '').toLowerCase().replace(/[\s:\-–—_.]+/g, ' ').trim();
    const nRaw = norm(raw);
    const nAnime = norm(animeTitle);

    if (/^(?:ep(?:isode)?\s*#?\s*\d+(?:\.\d+)?|e\s*\d+(?:\.\d+)?|\d+(?:\.\d+)?)$/i.test(raw)) {
      return '';
    }
    if (nAnime) {
      if (nRaw === nAnime || nRaw === `${nAnime} episode ${epStr}`.trim() || nRaw === `${nAnime} ep ${epStr}`.trim()) {
        return '';
      }
      const escapedAnime = String(animeTitle).trim().replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
      const strippedAnime = raw.replace(new RegExp(`^${escapedAnime}\\s*(?:[:\\-–—]|\\bep(?:isode)?\\b)?\\s*`, 'i'), '').trim();
      if (strippedAnime && strippedAnime.length < raw.length) {
        raw = strippedAnime;
      }
    }
    raw = raw.replace(/^(?:episode|ep\.?)\s*#?\s*\d+(?:\.\d+)?\s*(?:[:\-–—]|$)\s*/i, '').trim();
    if (/^(?:ep(?:isode)?\s*#?\s*\d+(?:\.\d+)?|\d+(?:\.\d+)?)$/i.test(raw)) {
      return '';
    }
    if (nAnime && norm(raw) === nAnime) return '';
    return raw;
  }

  function formatEpisodeSubtitle(epNum, epTitle, animeTitle) {
    const epStr = String(epNum || '').trim();
    const clean = cleanEpisodeTitle(epTitle, epStr, animeTitle);
    if (epStr && clean) return `Episode ${epStr} · ${clean}`;
    if (epStr) return `Episode ${epStr}`;
    return clean;
  }

  const SUB_PREF_KEY = 'ani_web_sub_pref';
  const SERVER_PREF_KEY = 'ani_web_pref_server';

  const LANG_ALIASES = {
    en: 'en', eng: 'en', english: 'en',
    es: 'es', spa: 'es', spanish: 'es', espanol: 'es', 'español': 'es',
    pt: 'pt', por: 'pt', portuguese: 'pt', portugues: 'pt', 'português': 'pt',
    fr: 'fr', fra: 'fr', fre: 'fr', french: 'fr', francais: 'fr', 'français': 'fr',
    de: 'de', deu: 'de', ger: 'de', german: 'de', deutsch: 'de',
    it: 'it', ita: 'it', italian: 'it', italiano: 'it',
    ja: 'ja', jpn: 'ja', japanese: 'ja',
    ko: 'ko', kor: 'ko', korean: 'ko',
    zh: 'zh', zho: 'zh', chi: 'zh', chinese: 'zh',
    ar: 'ar', ara: 'ar', arabic: 'ar',
    ru: 'ru', rus: 'ru', russian: 'ru',
    id: 'id', ind: 'id', indonesian: 'id',
    vi: 'vi', vie: 'vi', vietnamese: 'vi',
    th: 'th', tha: 'th', thai: 'th',
    tr: 'tr', tur: 'tr', turkish: 'tr',
    pl: 'pl', pol: 'pl', polish: 'pl',
    nl: 'nl', nld: 'nl', dut: 'nl', dutch: 'nl',
    hi: 'hi', hin: 'hi', hindi: 'hi',
    ms: 'ms', msa: 'ms', malay: 'ms',
  };

  const GENERIC_SUB_LABELS = new Set(['subtitles', 'subtitle', 'sub', 'track', 'default', 'unknown', 'cc']);
  const CANONICAL_MOD_TOKENS = new Set([
    'sdh', 'hoh', 'hearing', 'impaired',
    'signs', 'sign', 'songs', 'song', 'forced',
    'latin', 'america', 'latam', 'latino', 'latinoamericano', '419',
    'brazil', 'brazilian', 'brasil', 'br',
    'castilian', 'castellano', 'spain',
    'full', 'dialogue',
  ]);

  function normalizeLangCode(raw) {
    const clean = String(raw || '').toLowerCase().trim();
    if (!clean) return '';
    if (LANG_ALIASES[clean]) return LANG_ALIASES[clean];
    const head = clean.split(/[-_\s/]+/)[0];
    if (LANG_ALIASES[head]) return LANG_ALIASES[head];
    return head;
  }

  function parseSubtitleTrack(sub, sameLangIndex = 0) {
    const rawLabel = String((sub && sub.label) || '').trim();
    const rawLang = String((sub && sub.language) || '').trim();
    const exactKey = rawLabel.toLowerCase().replace(/\s+/g, ' ').trim();
    const looseKey = exactKey.replace(/[()[\]#\-–—_.:]+/g, ' ').replace(/\s+/g, ' ').trim();

    let baseLang = '';
    const labelTokens = looseKey ? looseKey.split(' ').filter(Boolean) : [];
    const firstWord = labelTokens[0] || '';
    if (firstWord && !GENERIC_SUB_LABELS.has(firstWord)) {
      baseLang = LANG_ALIASES[firstWord] || '';
      if (!baseLang && rawLabel) {
        const langNorm = normalizeLangCode(rawLang);
        if (langNorm && LANG_ALIASES[langNorm] && rawLang.toLowerCase() !== 'en') {
          baseLang = LANG_ALIASES[langNorm];
        } else {
          baseLang = firstWord;
        }
      }
    }
    if (!baseLang && rawLang) {
      baseLang = normalizeLangCode(rawLang);
    }

    let variantNum = 0;
    const parenMatch = rawLabel.match(/(?:\(|\[|#|\s[-–—]\s*|\s)(\d{1,2})(?:\)|\])?\s*$/);
    if (parenMatch) {
      const n = Number(parenMatch[1]);
      if (Number.isFinite(n) && n > 0) variantNum = n;
    }

    const modSet = new Set();
    if (/\b(sdh|cc|hoh|hearing impaired)\b/i.test(rawLabel)) modSet.add('sdh');
    if (/\b(signs?(?:\s*(?:&|and|\/)\s*songs?)?|songs?|forced)\b/i.test(rawLabel)) modSet.add('signs');
    if (/\b(latin(?:\s*america)?|latam|latino(?:americano)?|419)\b/i.test(rawLabel) || /(?:^|[-_])419$/i.test(rawLang)) modSet.add('latam');
    if (/\b(brazil(?:ian)?|brasil|br)\b/i.test(rawLabel) || /(?:^|[-_])br$/i.test(rawLang)) modSet.add('br');
    if (/\b(castilian|castellano|spain)\b/i.test(rawLabel) || /(?:^|[-_])es$/i.test(rawLang)) modSet.add('spain');
    if (/\b(full|dialogue)\b/i.test(rawLabel)) modSet.add('full');

    for (const tok of labelTokens) {
      if (!tok || /^\d+$/.test(tok)) continue;
      if (tok === firstWord && baseLang && (LANG_ALIASES[tok] === baseLang || tok === baseLang)) continue;
      if (GENERIC_SUB_LABELS.has(tok) || CANONICAL_MOD_TOKENS.has(tok) || tok === 'and' || tok === 'or') continue;
      modSet.add(tok);
    }

    return {
      rawLabel,
      rawLang,
      exactKey,
      looseKey,
      baseLang,
      variantNum,
      modifiers: Array.from(modSet),
      sameLangIndex: Math.max(0, Number(sameLangIndex) || 0),
    };
  }

  function findBestSubtitleIndex(subtitles, pref) {
    if (!Array.isArray(subtitles) || !subtitles.length) return -1;

    const langCounts = new Map();
    const parsedTracks = subtitles.map((sub) => {
      const pre = parseSubtitleTrack(sub, 0);
      const langKey = pre.baseLang || '__unknown__';
      const idxInLang = langCounts.get(langKey) || 0;
      langCounts.set(langKey, idxInLang + 1);
      return parseSubtitleTrack(sub, idxInLang);
    });

    if (pref && (pref.label || pref.base_lang || pref.baseLang || pref.language)) {
      const prefParsed = parseSubtitleTrack({
        label: pref.label || '',
        language: pref.language || pref.base_lang || pref.baseLang || '',
      }, pref.same_lang_index ?? pref.sameLangIndex ?? 0);
      if (pref.base_lang || pref.baseLang) {
        prefParsed.baseLang = normalizeLangCode(pref.base_lang || pref.baseLang) || prefParsed.baseLang;
      }
      if (Number.isFinite(Number(pref.variant_num ?? pref.variantNum)) && Number(pref.variant_num ?? pref.variantNum) > 0) {
        prefParsed.variantNum = Number(pref.variant_num ?? pref.variantNum);
      }

      const prefMods = new Set(prefParsed.modifiers);
      let bestIdx = -1;
      let bestScore = -Infinity;

      for (let i = 0; i < parsedTracks.length; i++) {
        const cand = parsedTracks[i];
        const sameBase = prefParsed.baseLang && cand.baseLang && cand.baseLang === prefParsed.baseLang;
        const exactNoLang = !prefParsed.baseLang && prefParsed.exactKey && cand.exactKey === prefParsed.exactKey;
        if (!sameBase && !exactNoLang) continue;

        let score = 0;
        if (prefParsed.exactKey && cand.exactKey === prefParsed.exactKey) {
          score += 1000;
        } else if (prefParsed.looseKey && cand.looseKey === prefParsed.looseKey) {
          score += 850;
        }

        if (prefParsed.variantNum > 0 && cand.variantNum > 0) {
          if (cand.variantNum === prefParsed.variantNum) {
            score += 500;
          } else {
            score -= 20 * Math.abs(cand.variantNum - prefParsed.variantNum);
          }
        } else if (prefParsed.variantNum > 0 && cand.variantNum === 0 && cand.sameLangIndex === prefParsed.variantNum - 1) {
          score += 350;
        } else if (prefParsed.variantNum === 0 && prefParsed.sameLangIndex > 0 && cand.variantNum === prefParsed.sameLangIndex + 1) {
          score += 350;
        }

        if (cand.sameLangIndex === prefParsed.sameLangIndex) {
          score += 220;
          if (prefParsed.variantNum === 0 && prefMods.size === 0 && cand.variantNum === 0 && cand.modifiers.length === 0) {
            score += 150;
          }
        }

        const candMods = new Set(cand.modifiers);
        if (prefMods.size > 0 && candMods.size > 0) {
          let shared = 0;
          prefMods.forEach((m) => { if (candMods.has(m)) shared += 1; });
          if (shared === prefMods.size && shared === candMods.size) {
            score += 400;
          } else if (shared > 0) {
            const union = new Set([...prefMods, ...candMods]).size;
            score += Math.round(300 * (shared / union));
          }
        } else if (prefMods.size === 0 && candMods.size === 0) {
          score += 80;
        }

        if (candMods.has('signs') && !prefMods.has('signs')) score -= 260;
        if (candMods.has('sdh') && !prefMods.has('sdh')) score -= 80;
        if (!subtitles[i] || !subtitles[i].borrowed) score += 120;

        if (score > bestScore) {
          bestScore = score;
          bestIdx = i;
        }
      }

      if (bestIdx >= 0) return bestIdx;
    }

    let defIdx = subtitles.findIndex((s) => s && !s.borrowed && s.default);
    if (defIdx < 0) defIdx = parsedTracks.findIndex((t, i) => !subtitles[i]?.borrowed && t.baseLang === 'en');
    if (defIdx < 0) defIdx = subtitles.findIndex((s) => s && s.default);
    if (defIdx < 0) defIdx = parsedTracks.findIndex((t) => t.baseLang === 'en');
    if (defIdx < 0) defIdx = 0;
    return defIdx;
  }

  function extractStreamSubtitles(st) {
    if (!st || typeof st !== 'object') return [];
    const list = Array.isArray(st.subtitles) ? st.subtitles.filter((s) => s && (s.proxy_url || s.raw_url)) : [];
    if (list.length) return list;
    if (st.proxy_subtitle_url) {
      return [{ label: 'English', language: 'en', proxy_url: st.proxy_subtitle_url, default: true }];
    }
    return [];
  }

  function resolveSubtitlesForStream(stream, allSources = [], pref = null) {
    const rawNative = extractStreamSubtitles(stream);
    const seenUrls = new Set();
    const tracks = [];
    const addTrack = (sub, borrowed, sourceServer) => {
      const urlKey = String(sub.raw_url || sub.proxy_url || '').trim();
      if (!urlKey || seenUrls.has(urlKey)) return false;
      seenUrls.add(urlKey);
      tracks.push(Object.assign({}, sub, {
        borrowed: Boolean(borrowed),
        source_server: borrowed ? String(sourceServer || 'other') : '',
      }));
      return true;
    };

    for (const sub of rawNative) {
      addTrack(sub, false, '');
    }
    const nativeCount = tracks.length;

    const sources = Array.isArray(allSources) ? allSources : [];
    const curProv = String((stream && stream.provider) || '').trim().toLowerCase();
    const prefLang = pref ? parseSubtitleTrack({
      label: pref.label || '',
      language: pref.language || pref.base_lang || pref.baseLang || '',
    }, 0).baseLang : '';

    const donors = [];
    for (const st of sources) {
      if (!st || st === stream) continue;
      const stSubs = extractStreamSubtitles(st);
      if (!stSubs.length) continue;
      const stProv = String(st.provider || '').trim().toLowerCase();
      let score = Math.min(50, stSubs.length * 5);
      if (curProv && stProv && stProv === curProv) score += 1000;
      const parsed = stSubs.map((s, idx) => parseSubtitleTrack(s, idx));
      if (prefLang && parsed.some((p) => p.baseLang === prefLang)) score += 300;
      if (parsed.some((p) => p.baseLang === 'en' && !p.modifiers.includes('signs'))) score += 200;
      donors.push({
        stream: st,
        subs: stSubs,
        parsed,
        label: String(st.server || st.provider || 'other').trim() || 'other',
        score,
      });
    }
    donors.sort((a, b) => b.score - a.score);

    if (!donors.length) {
      return { tracks, borrowedAny: false, nativeCount };
    }

    if (nativeCount === 0) {
      const primary = donors[0];
      for (const sub of primary.subs) {
        addTrack(sub, true, primary.label);
      }
      let extraDonors = 0;
      for (let d = 1; d < donors.length && extraDonors < 2; d++) {
        const donor = donors[d];
        let addedFromDonor = false;
        if (pref) {
          const idx = findBestSubtitleIndex(donor.subs, pref);
          if (idx >= 0 && addTrack(donor.subs[idx], true, donor.label)) {
            addedFromDonor = true;
          }
        }
        const enIdx = donor.parsed.findIndex((p) => p.baseLang === 'en' && !p.modifiers.includes('signs'));
        if (enIdx >= 0 && addTrack(donor.subs[enIdx], true, donor.label)) {
          addedFromDonor = true;
        }
        if (addedFromDonor) extraDonors += 1;
      }
    } else {
      const nativeFullLangs = new Set();
      const nativeAnyLangs = new Set();
      for (const t of tracks) {
        const p = parseSubtitleTrack(t, 0);
        if (!p.baseLang) continue;
        nativeAnyLangs.add(p.baseLang);
        if (!p.modifiers.includes('signs')) nativeFullLangs.add(p.baseLang);
      }
      let usedDonors = 0;
      for (let d = 0; d < donors.length && usedDonors < 2; d++) {
        const donor = donors[d];
        let addedFromDonor = false;
        for (let i = 0; i < donor.subs.length; i++) {
          const p = donor.parsed[i];
          if (!p.baseLang) continue;
          const missingLang = !nativeAnyLangs.has(p.baseLang);
          const fillsFullEnglish = p.baseLang === 'en' && !p.modifiers.includes('signs') && !nativeFullLangs.has('en');
          if (missingLang || fillsFullEnglish) {
            if (addTrack(donor.subs[i], true, donor.label)) {
              nativeAnyLangs.add(p.baseLang);
              if (!p.modifiers.includes('signs')) nativeFullLangs.add(p.baseLang);
              addedFromDonor = true;
            }
          }
        }
        if (addedFromDonor) usedDonors += 1;
      }
    }

    return { tracks, borrowedAny: tracks.some((t) => t.borrowed), nativeCount };
  }

  function findPreferredStreamIndex(streams, pref, fallbackIdx = 0) {
    if (!Array.isArray(streams) || !streams.length) return 0;
    const clampedFallback = Math.max(0, Math.min(Number(fallbackIdx) || 0, streams.length - 1));
    if (!pref || !pref.server) return clampedFallback;

    const targetServer = String(pref.server || '').trim().toLowerCase();
    const targetProvider = String(pref.provider || '').trim().toLowerCase();
    if (!targetServer) return clampedFallback;

    let matches = [];
    if (targetProvider) {
      for (let i = 0; i < streams.length; i++) {
        const st = streams[i] || {};
        if (
          String(st.server || '').trim().toLowerCase() === targetServer &&
          String(st.provider || '').trim().toLowerCase() === targetProvider
        ) {
          matches.push(i);
        }
      }
    }
    if (!matches.length) {
      for (let i = 0; i < streams.length; i++) {
        const st = streams[i] || {};
        if (String(st.server || '').trim().toLowerCase() === targetServer) {
          matches.push(i);
        }
      }
    }
    if (!matches.length) return clampedFallback;

    const targetQuality = String((streams[clampedFallback] && streams[clampedFallback].quality) || '').trim().toLowerCase();
    if (targetQuality) {
      const qualMatch = matches.find((idx) => String((streams[idx] && streams[idx].quality) || '').trim().toLowerCase() === targetQuality);
      if (qualMatch !== undefined) return qualMatch;
    }
    return matches[0];
  }

  function readSavedSubtitlePref() {
    try {
      const raw = localStorage.getItem(SUB_PREF_KEY);
      if (!raw) return null;
      const parsed = JSON.parse(raw);
      return parsed && typeof parsed === 'object' ? parsed : null;
    } catch {
      return null;
    }
  }

  function writeSavedSubtitlePref(pref) {
    try {
      if (pref) localStorage.setItem(SUB_PREF_KEY, JSON.stringify(pref));
    } catch {
      // ignore storage errors
    }
  }

  function writeSavedServerPref(pref) {
    try {
      if (pref && pref.server) localStorage.setItem(SERVER_PREF_KEY, JSON.stringify(pref));
    } catch {
      // ignore storage errors
    }
  }

  class AniPlayer {
    constructor(container, opts) {
      this.container = container;
      this.opts = Object.assign(
        {
          onProgress: null,
          onEnded: null,
          onPrevEpisode: null,
          onNextEpisode: null,
          onSourceChange: null,
          onSwitchMode: null,
          onToggleTheater: null,
          onSubtitleChange: null,
          onServerPreferenceChange: null,
          onMenuOpen: null,
          onMenuClose: null,
          onPrefetchNext: null,
          onDurationKnown: null,
          onRetryLoad: null,
          onSkipVote: null,
          onSkipEvent: null,
          onOpenSubmitSkip: null,
          getSkipVote: null,
          aniskip: null,
          autoNext: false,
          autoSkip: false,
          theaterMode: false,
        },
        opts || {},
      );

      this.hls = null;
      this.sources = [];
      this.sourceIndex = 0;
      this.failedSources = new Set();
      this.manualSourceIdx = -1;
      this.sourceHasPlayed = false;
      this.autoplayBlocked = false;
      this.isTearingDown = false;
      this.offlinePaused = false;
      this.offlineRetryTimer = null;
      this.inPlaceRecoveries = 0;
      this.sourceSession = 0;
      this.netRetries = 0;
      this.mediaRetries = 0;
      this.pendingResumeSec = 0;
      this.resumeApplied = false;
      this.userSeeked = false;
      this._sessionAbort = null;

      this.headerInfo = {
        title: '',
        episode: '',
        episodeTitle: '',
      };

      this.skipSegments = [];
      this.activeSkip = null;
      this.autoSkippedIds = new Set();
      this.draftSkipSegments = [];
      this._skipTimeout = null;
      this._skipInterval = null;
      this._draftVirtualAnchor = null;
      this._skipEditorOpen = false;
      this.aniskipSettings = this.opts.aniskip || null;
      this._canSubmitSkip = false;
      this._lastSkippedInfo = null;
      this.skipToastTimer = null;
      this._skipToastWaitingForPlay = false;
      this._skipToastPostSeekTime = 0;
      this._skipToastHovering = false;

      this.subtitles = [];
      this.activeSubIdx = -1;
      this.lastSubIdx = 0;
      this.subCues = [];
      this.nativeTrackEls = [];
      this.nativeFullscreen = false;
      this._syncingNativeTracks = false;
      this.subDelaySec = 0;
      this.subScale = Number(localStorage.getItem('ani_web_sub_scale') || '1') || 1;
      this.subBg = localStorage.getItem('ani_web_sub_bg') || 'shadow';

      this.idleTimer = null;
      this.hudTimer = null;
      this.pillTimer = null;
      this.popoverHideTimer = null;
      this.bufDebounceTimer = null;
      this.stallTimer = null;
      this.clickTimer = null;
      this.tapTimer = null;
      this.rippleTimer = null;
      this.autoNextTimer = null;
      this.autoNextInterval = null;
      this.autoNextEnabled = Boolean(this.opts.autoNext);
      this.nextEpInfo = null;
      this.autoNextCancelled = false;
      this.autoNextPrefetched = false;
      this.endCountdownActive = false;
      this.endCountdownShownAt = 0;
      this.autoNextWindowSec = 5;
      this.endCountdownRaf = null;
      this.eofFallbackTimer = null;
      this.episodeEndedHandled = false;
      this.isTransitioning = false;
      this.durationNotifiedSession = -1;
      this.desiredPlaybackRate = 1;
      this.lastRippleSide = null;

      this.isHoveringControls = false;
      this.isScrubbing = false;
      this.scrubFraction = 0;
      this.menuView = null;
      this.lastProgressSaved = 0;
      this.destroyed = false;
      this.lastPointerType = 'mouse';
      this.lastInputWasKeyboard = false;
      this.lastMousePos = { x: -1, y: -1 };
      this.lastTapTime = 0;
      this.lastTapSide = null;
      this.seekBurstSec = 0;
      this.touchDownPos = null;
      this.hasPrevEpisode = false;
      this.hasNextEpisode = false;
      this.wakeLock = null;

      this._onDocPointerDown = (e) => {
        this.lastInputWasKeyboard = false;
        if (this.els && this.els.root) {
          this.els.root.classList.remove('is-kb-focus');
        }
        const isMenuTrigger = e.target && e.target.closest && e.target.closest('[data-player-menu-trigger]');
        if (
          this.menuView &&
          this.els.popover &&
          !this.els.popover.contains(e.target) &&
          !this.els.settingsBtn.contains(e.target) &&
          !isMenuTrigger
        ) {
          this.closeMenus();
        }
      };

      this._onDocKeyDown = (e) => {
        if (e.key === 'Tab' || e.key.startsWith('Arrow')) {
          this.lastInputWasKeyboard = true;
        }
      };

      this._onFullscreenChange = () => {
        this.isHoveringControls = false;
        this.lastMousePos = { x: -1, y: -1 };
        if (this.els && this.els.root) {
          this.els.root.classList.remove('is-kb-focus');
        }
        this.updateFullscreenIcon();
        if (!document.fullscreenElement && !document.webkitFullscreenElement) {
          this.unlockOrientation();
        }
        this.resetIdle();
      };

      this._onVisibilityChange = () => {
        if (this.destroyed || !this.els) return;
        if (document.visibilityState === 'visible') {
          if (!this.els.video.paused && !this.els.video.ended) {
            this.acquireWakeLock();
          }
        } else {
          this.flushProgress(true, { unloading: true });
        }
      };

      this._onPageHide = () => {
        this.flushProgress(true, { unloading: true });
      };

      this._onOffline = () => {
        if (this.destroyed || !this.sources.length || !this.els) return;
        const v = this.els.video;
        if (!v || v.ended) return;
        if (!v.paused || this.els.scrubTrack.classList.contains('is-loading') || this.els.root.classList.contains('is-buffering')) {
          this.enterOfflineWait();
        }
      };

      this._onOnline = () => {
        if (!this.destroyed && this.offlinePaused) {
          this.resumeFromOffline();
        }
      };

      this.renderShell();
      this.bindEvents();
      this.bindMediaSessionHandlers();
      this.setTheaterMode(this.opts.theaterMode);
      document.addEventListener('pointerdown', this._onDocPointerDown);
      document.addEventListener('keydown', this._onDocKeyDown, true);
      document.addEventListener('fullscreenchange', this._onFullscreenChange);
      document.addEventListener('webkitfullscreenchange', this._onFullscreenChange);
      document.addEventListener('visibilitychange', this._onVisibilityChange);
      window.addEventListener('pagehide', this._onPageHide);
      window.addEventListener('offline', this._onOffline);
      window.addEventListener('online', this._onOnline);
    }

    renderShell() {
      this.container.innerHTML = `
        <div class="player-root is-paused" tabindex="0">
          <video class="player-video" playsinline webkit-playsinline crossorigin="anonymous"></video>
          <button type="button" class="player-center-play" id="p-center-play" aria-label="Play">${ICONS.play}</button>
          <div class="seek-ripple seek-ripple-left" id="p-ripple-left" hidden aria-hidden="true"></div>
          <div class="seek-ripple seek-ripple-right" id="p-ripple-right" hidden aria-hidden="true"></div>
          <div class="player-sub-layer" aria-live="off"></div>

          <div class="player-top" id="p-top">
            <div class="player-top-main">
              <div class="player-top-title" id="p-top-title"></div>
              <div class="player-top-sub" id="p-top-sub" hidden></div>
            </div>
          </div>

          <div class="player-buf-ring" id="p-buf-ring" hidden aria-hidden="true"></div>
          <div class="player-hud" id="p-hud" hidden></div>
          <div class="player-pill" id="p-pill" hidden role="status" aria-live="polite"></div>

          <div class="player-error-card" id="p-error" hidden role="alert">
            <div class="player-error-title" id="p-error-title">Stream Unavailable</div>
            <div class="player-error-msg" id="p-error-msg">All available servers failed to load this episode.</div>
            <div class="player-error-actions">
              <button type="button" class="btn btn-primary btn-sm" id="p-retry-all">Retry All Servers</button>
              <button type="button" class="btn btn-secondary btn-sm" id="p-switch-mode">Switch SUB / DUB</button>
            </div>
          </div>

          <div class="autonext-card" id="p-autonext" hidden role="dialog" aria-label="Up next">
            <div class="autonext-kicker">Up Next in <span id="p-autonext-sec">5</span>s</div>
            <div class="autonext-title" id="p-autonext-title"></div>
            <div class="autonext-bar"><div class="autonext-bar-fill" id="p-autonext-fill"></div></div>
            <div class="autonext-actions">
              <button type="button" class="btn btn-primary btn-sm" id="p-autonext-play">Play Now</button>
              <button type="button" class="btn btn-secondary btn-sm" id="p-autonext-cancel">Cancel</button>
            </div>
          </div>

          <div class="skip-overlay-wrap" id="p-skip-wrap" hidden>
            <button type="button" class="skip-cta" id="p-skip-cta">
              ${ICONS.skip}
              <span id="p-skip-label">Skip Intro</span>
              <kbd class="skip-kbd">S</kbd>
            </button>
            <div class="skip-vote-group" id="p-skip-votes" hidden>
              <button type="button" class="skip-vote-btn" id="p-skip-up" title="Upvote skip time" aria-label="Upvote skip time" aria-pressed="false">${ICONS.thumbUp}</button>
              <button type="button" class="skip-vote-btn" id="p-skip-down" title="Downvote skip time" aria-label="Downvote skip time" aria-pressed="false">${ICONS.thumbDown}</button>
            </div>
          </div>

          <div class="skip-toast" id="p-skip-toast" hidden role="status" aria-live="polite">
            <span class="skip-toast-label" id="p-skip-toast-label">Skipped Intro</span>
            <button type="button" class="skip-toast-undo" id="p-skip-undo">${ICONS.undo}<span>Undo</span></button>
            <div class="skip-vote-group is-toast" id="p-skip-toast-votes" hidden>
              <button type="button" class="skip-vote-btn" id="p-skip-toast-up" title="Upvote skip time" aria-label="Upvote skip time" aria-pressed="false">${ICONS.thumbUp}</button>
              <button type="button" class="skip-vote-btn" id="p-skip-toast-down" title="Downvote skip time" aria-label="Downvote skip time" aria-pressed="false">${ICONS.thumbDown}</button>
            </div>
            <button type="button" class="skip-toast-close" id="p-skip-toast-close" title="Dismiss" aria-label="Dismiss">${ICONS.close}</button>
          </div>

          <div class="player-controls" id="p-controls">
            <div class="scrub-wrap" id="p-scrub" role="slider" tabindex="0" aria-label="Seek timeline" aria-valuemin="0" aria-valuemax="100" aria-valuenow="0">
              <div class="scrub-tooltip" id="p-scrub-tip" hidden>0:00</div>
              <div class="scrub-track" id="p-scrub-track">
                <div class="scrub-buffered" id="p-scrub-buf"></div>
                <div class="scrub-played" id="p-scrub-played"></div>
                <div class="scrub-markers" id="p-scrub-markers"></div>
                <div class="scrub-thumb" id="p-scrub-thumb"></div>
              </div>
            </div>

            <div class="ctrl-bar">
              <div class="ctrl-group">
                <button type="button" class="ctrl-btn" id="p-play" title="Play / Pause (Space)" aria-label="Play">${ICONS.play}</button>
                <button type="button" class="ctrl-btn" id="p-prev" title="Previous episode" aria-label="Previous episode">${ICONS.prev}</button>
                <button type="button" class="ctrl-btn" id="p-next" title="Next episode" aria-label="Next episode">${ICONS.next}</button>
                <button type="button" class="ctrl-btn" id="p-back10" title="Back 10s (J / Left)" aria-label="Rewind 10 seconds">${ICONS.back10}</button>
                <button type="button" class="ctrl-btn" id="p-fwd10" title="Forward 10s (L / Right)" aria-label="Forward 10 seconds">${ICONS.fwd10}</button>
                <div class="vol-wrap">
                  <button type="button" class="ctrl-btn" id="p-mute" title="Mute (M)" aria-label="Mute">${ICONS.volHigh}</button>
                  <input type="range" class="vol-slider" id="p-vol" min="0" max="1" step="0.02" value="1" aria-label="Volume">
                </div>
                <span class="time-readout" id="p-time">0:00 / 0:00</span>
              </div>

              <div class="ctrl-group">
                <button type="button" class="ctrl-btn" id="p-skip-submit" hidden title="Submit skip segment (')" aria-label="Submit skip segment" aria-pressed="false">${ICONS.scissors}</button>
                <button type="button" class="ctrl-btn" id="p-cc" title="Toggle subtitles (C)" aria-label="Subtitles">${ICONS.cc}</button>
                <button type="button" class="ctrl-btn" id="p-settings" title="Settings" aria-label="Player settings">${ICONS.gear}</button>
                <button type="button" class="ctrl-btn" id="p-pip" title="Picture in Picture (P)" aria-label="Picture in Picture">${ICONS.pip}</button>
                <button type="button" class="ctrl-btn" id="p-theater" title="Theater mode (T)" aria-label="Theater mode">${ICONS.theaterEnter}</button>
                <button type="button" class="ctrl-btn" id="p-fs" title="Fullscreen (F)" aria-label="Enter fullscreen">${ICONS.fsEnter}</button>
              </div>
            </div>
          </div>

          <div class="skip-editor-host" id="p-skip-editor-host" hidden></div>
          <div class="settings-backdrop" id="p-popover-backdrop" hidden></div>
          <div class="settings-popover" id="p-popover" hidden role="menu"></div>
        </div>
      `;

      const q = (sel) => this.container.querySelector(sel);
      this.els = {
        root: q('.player-root'),
        video: q('.player-video'),
        topBar: q('#p-top'),
        topTitle: q('#p-top-title'),
        topSub: q('#p-top-sub'),
        subLayer: q('.player-sub-layer'),
        bufRing: q('#p-buf-ring'),
        hud: q('#p-hud'),
        pill: q('#p-pill'),
        errorCard: q('#p-error'),
        errorTitle: q('#p-error-title'),
        errorMsg: q('#p-error-msg'),
        retryAllBtn: q('#p-retry-all'),
        switchModeBtn: q('#p-switch-mode'),
        skipWrap: q('#p-skip-wrap'),
        skipCta: q('#p-skip-cta'),
        skipLabel: q('#p-skip-label'),
        skipVotes: q('#p-skip-votes'),
        skipUpBtn: q('#p-skip-up'),
        skipDownBtn: q('#p-skip-down'),
        skipToast: q('#p-skip-toast'),
        skipToastLabel: q('#p-skip-toast-label'),
        skipUndoBtn: q('#p-skip-undo'),
        skipToastVotes: q('#p-skip-toast-votes'),
        skipToastUpBtn: q('#p-skip-toast-up'),
        skipToastDownBtn: q('#p-skip-toast-down'),
        skipToastCloseBtn: q('#p-skip-toast-close'),
        skipSubmitBtn: q('#p-skip-submit'),
        skipEditorHost: q('#p-skip-editor-host'),
        controls: q('#p-controls'),
        scrub: q('#p-scrub'),
        scrubTrack: q('#p-scrub-track'),
        scrubTip: q('#p-scrub-tip'),
        scrubBuf: q('#p-scrub-buf'),
        scrubPlayed: q('#p-scrub-played'),
        scrubMarkers: q('#p-scrub-markers'),
        scrubThumb: q('#p-scrub-thumb'),
        playBtn: q('#p-play'),
        prevBtn: q('#p-prev'),
        nextBtn: q('#p-next'),
        back10Btn: q('#p-back10'),
        fwd10Btn: q('#p-fwd10'),
        muteBtn: q('#p-mute'),
        volSlider: q('#p-vol'),
        timeReadout: q('#p-time'),
        ccBtn: q('#p-cc'),
        settingsBtn: q('#p-settings'),
        pipBtn: q('#p-pip'),
        theaterBtn: q('#p-theater'),
        fsBtn: q('#p-fs'),
        popover: q('#p-popover'),
        popoverBackdrop: q('#p-popover-backdrop'),
        centerPlayBtn: q('#p-center-play'),
        rippleLeft: q('#p-ripple-left'),
        rippleRight: q('#p-ripple-right'),
        autoNextCard: q('#p-autonext'),
        autoNextSec: q('#p-autonext-sec'),
        autoNextTitle: q('#p-autonext-title'),
        autoNextFill: q('#p-autonext-fill'),
        autoNextPlayBtn: q('#p-autonext-play'),
        autoNextCancelBtn: q('#p-autonext-cancel'),
      };

      if (!document.pictureInPictureEnabled && typeof this.els.video.webkitSetPresentationMode !== 'function') {
        this.els.pipBtn.hidden = true;
      }

      const savedVol = Number(localStorage.getItem('ani_web_volume'));
      if (Number.isFinite(savedVol) && savedVol >= 0 && savedVol <= 1) {
        this.els.video.volume = savedVol;
        this.els.volSlider.value = String(savedVol);
      }
      this.updateVolumeIcon();
    }

    bindEvents() {
      const v = this.els.video;

      this.els.root.addEventListener('pointerdown', (e) => {
        this.lastInputWasKeyboard = false;
        this.els.root.classList.remove('is-kb-focus');
        this.lastPointerType = e.pointerType || 'mouse';
        if (this.lastPointerType === 'touch') {
          this.els.root.classList.add('is-touch');
        }
      }, { passive: true });

      this.els.controls.addEventListener('focusin', () => {
        if (this.lastInputWasKeyboard) {
          this.els.root.classList.add('is-kb-focus');
          this.clearIdle();
        }
      });

      this.els.controls.addEventListener('focusout', (e) => {
        if (!e.relatedTarget || !this.els.controls.contains(e.relatedTarget)) {
          this.els.root.classList.remove('is-kb-focus');
          this.resetIdle();
        }
      });

      v.addEventListener('pointerdown', (e) => {
        if (e.pointerType === 'touch') {
          this.touchDownPos = { x: e.clientX, y: e.clientY };
        }
      }, { passive: true });

      v.addEventListener('pointerup', (e) => {
        if (e.pointerType !== 'touch') return;
        if (this.isScrubbing) return;
        if (this.touchDownPos) {
          const dx = Math.abs(e.clientX - this.touchDownPos.x);
          const dy = Math.abs(e.clientY - this.touchDownPos.y);
          this.touchDownPos = null;
          if (dx > 12 || dy > 12) return;
        }
        if (this.menuView) {
          this.closeMenus();
          return;
        }
        const rect = v.getBoundingClientRect();
        const frac = rect.width > 0 ? (e.clientX - rect.left) / rect.width : 0.5;
        const side = frac <= 0.35 ? 'left' : frac >= 0.65 ? 'right' : 'center';
        const now = Date.now();
        if (side !== 'center' && side === this.lastTapSide && now - this.lastTapTime < 290) {
          clearTimeout(this.tapTimer);
          this.lastTapTime = now;
          const delta = side === 'left' ? -10 : 10;
          if (this.lastRippleSide && this.lastRippleSide !== side) {
            this.seekBurstSec = 0;
          }
          this.lastRippleSide = side;
          this.seekBurstSec += delta;
          this.seekBy(delta, true);
          this.showSeekRipple(side, this.seekBurstSec);
          return;
        }
        this.lastTapTime = now;
        this.lastTapSide = side;
        clearTimeout(this.tapTimer);
        this.tapTimer = setTimeout(() => {
          if (this.els.root.classList.contains('is-idle')) {
            this.resetIdle();
          } else if (!v.paused && !this.menuView) {
            clearTimeout(this.idleTimer);
            this.els.root.classList.add('is-idle');
          }
        }, 240);
      });

      v.addEventListener('click', () => {
        if (this.lastPointerType === 'touch') return;
        if (this.menuView) {
          this.closeMenus();
          return;
        }
        clearTimeout(this.clickTimer);
        this.clickTimer = setTimeout(() => {
          this.togglePlay();
        }, 180);
      });

      v.addEventListener('dblclick', () => {
        if (this.lastPointerType === 'touch') return;
        clearTimeout(this.clickTimer);
        this.toggleFullscreen();
      });

      this.els.centerPlayBtn.addEventListener('click', (e) => {
        e.stopPropagation();
        e.currentTarget.blur();
        this.togglePlay();
        this.resetIdle();
      });

      this.els.popoverBackdrop.addEventListener('click', () => this.closeMenus());
      v.addEventListener('webkitbeginfullscreen', () => {
        this.nativeFullscreen = true;
        this.syncNativeTracksForFullscreen(true);
        this.updateFullscreenIcon();
      });
      v.addEventListener('webkitendfullscreen', () => {
        this.nativeFullscreen = false;
        this.syncNativeTracksForFullscreen(false);
        this.updateFullscreenIcon();
      });
      if (v.textTracks && typeof v.textTracks.addEventListener === 'function') {
        v.textTracks.addEventListener('addtrack', () => {
          if (this.destroyed) return;
          if (!this.nativeFullscreen) {
            this.enforceNativeTrackSilence();
          }
        });
        v.textTracks.addEventListener('change', () => {
          if (this._syncingNativeTracks || this.destroyed) return;
          if (!this.nativeFullscreen) {
            this.enforceNativeTrackSilence();
            return;
          }
          let matchedIdx = -1;
          for (let i = 0; i < this.nativeTrackEls.length; i++) {
            const t = this.nativeTrackEls[i] && this.nativeTrackEls[i].track;
            if (t && t.mode === 'showing') {
              const subIdx = Number(this.nativeTrackEls[i].dataset && this.nativeTrackEls[i].dataset.subIdx);
              matchedIdx = Number.isFinite(subIdx) ? subIdx : i;
              break;
            }
          }
          if (matchedIdx !== this.activeSubIdx) {
            if (matchedIdx >= 0) {
              this.selectSubtitleTrack(matchedIdx, { userInitiated: true });
            } else {
              this.selectSubtitleTrack(-1, { userInitiated: true });
            }
          }
        });
      }

      this.els.playBtn.addEventListener('click', (e) => { e.currentTarget.blur(); this.togglePlay(); });
      this.els.prevBtn.disabled = true;
      this.els.prevBtn.setAttribute('aria-disabled', 'true');
      this.els.nextBtn.disabled = true;
      this.els.nextBtn.setAttribute('aria-disabled', 'true');
      this.els.prevBtn.addEventListener('click', (e) => {
        e.currentTarget.blur();
        if (this.hasPrevEpisode && this.opts.onPrevEpisode) this.opts.onPrevEpisode();
      });
      this.els.nextBtn.addEventListener('click', (e) => {
        e.currentTarget.blur();
        if (this.hasNextEpisode && this.opts.onNextEpisode) this.opts.onNextEpisode();
      });
      this.els.back10Btn.addEventListener('click', (e) => { e.currentTarget.blur(); this.seekBy(-10); });
      this.els.fwd10Btn.addEventListener('click', (e) => { e.currentTarget.blur(); this.seekBy(10); });
      this.els.muteBtn.addEventListener('click', (e) => { e.currentTarget.blur(); this.toggleMute(); });
      this.els.ccBtn.addEventListener('click', (e) => { e.currentTarget.blur(); this.toggleSubtitles(); });
      this.els.settingsBtn.addEventListener('click', (e) => {
        e.stopPropagation();
        e.currentTarget.blur();
        if (this.menuView) this.closeMenus();
        else this.openMenu('main');
      });
      this.els.pipBtn.addEventListener('click', (e) => { e.currentTarget.blur(); this.togglePiP(); });
      this.els.theaterBtn.addEventListener('click', (e) => {
        e.currentTarget.blur();
        if (this.opts.onToggleTheater) {
          this.opts.onToggleTheater();
        }
      });
      this.els.fsBtn.addEventListener('click', (e) => { e.currentTarget.blur(); this.toggleFullscreen(); });
      this.els.skipCta.addEventListener('click', (e) => { e.currentTarget.blur(); this.triggerSkip(false); });
      const handleVoteBtn = (segGetter, voteType, btn) => {
        if (btn) btn.blur();
        const seg = segGetter();
        if (!seg || !seg.skip_id || !this.opts.onSkipVote) return;
        Promise.resolve(this.opts.onSkipVote(seg, voteType))
          .then(() => { this.refreshSkipVoteStates(); })
          .catch(() => {});
      };
      if (this.els.skipUpBtn) {
        this.els.skipUpBtn.addEventListener('click', (e) => { e.stopPropagation(); handleVoteBtn(() => this.activeSkip, 'upvote', e.currentTarget); });
      }
      if (this.els.skipDownBtn) {
        this.els.skipDownBtn.addEventListener('click', (e) => { e.stopPropagation(); handleVoteBtn(() => this.activeSkip, 'downvote', e.currentTarget); });
      }
      if (this.els.skipToastUpBtn) {
        this.els.skipToastUpBtn.addEventListener('click', (e) => {
          e.stopPropagation();
          handleVoteBtn(() => (this._lastSkippedInfo ? this._lastSkippedInfo.segment : null), 'upvote', e.currentTarget);
        });
      }
      if (this.els.skipToastDownBtn) {
        this.els.skipToastDownBtn.addEventListener('click', (e) => {
          e.stopPropagation();
          handleVoteBtn(() => (this._lastSkippedInfo ? this._lastSkippedInfo.segment : null), 'downvote', e.currentTarget);
        });
      }
      if (this.els.skipUndoBtn) {
        this.els.skipUndoBtn.addEventListener('click', (e) => { e.stopPropagation(); this.undoLastSkip(); });
      }
      if (this.els.skipToastCloseBtn) {
        this.els.skipToastCloseBtn.addEventListener('click', (e) => { e.stopPropagation(); this.hideSkipToast(); });
      }
      if (this.els.skipToast) {
        this.els.skipToast.addEventListener('pointerenter', () => {
          this._skipToastHovering = true;
          clearTimeout(this.skipToastTimer);
          this.skipToastTimer = null;
        });
        this.els.skipToast.addEventListener('pointerleave', () => {
          this._skipToastHovering = false;
          if (this.els.skipToast && !this.els.skipToast.hidden && !this._skipToastWaitingForPlay) {
            this.syncSkipToastTimer(3500);
          }
        });
        this.els.skipToast.addEventListener('focusin', () => {
          this._skipToastHovering = true;
          clearTimeout(this.skipToastTimer);
          this.skipToastTimer = null;
        });
        this.els.skipToast.addEventListener('focusout', (e) => {
          if (this.els.skipToast && e.relatedTarget && this.els.skipToast.contains(e.relatedTarget)) return;
          this._skipToastHovering = false;
          if (this.els.skipToast && !this.els.skipToast.hidden && !this._skipToastWaitingForPlay) {
            this.syncSkipToastTimer(3500);
          }
        });
      }
      if (this.els.skipSubmitBtn) {
        this.els.skipSubmitBtn.addEventListener('click', (e) => {
          e.currentTarget.blur();
          if (this.opts.onOpenSubmitSkip) this.opts.onOpenSubmitSkip(this.getCurrentTime());
        });
      }
      if (this.els.skipEditorHost) {
        ['pointerdown', 'pointerup', 'click', 'dblclick'].forEach((evName) => {
          this.els.skipEditorHost.addEventListener(evName, (e) => e.stopPropagation());
        });
      }

      this.els.retryAllBtn.addEventListener('click', () => {
        if (this.offlinePaused) {
          this.resumeFromOffline({ manual: true });
          return;
        }
        if (!this.sources.length) {
          this.hideError();
          if (this.opts.onRetryLoad) this.opts.onRetryLoad();
          return;
        }
        this.failedSources.clear();
        this.hideError();
        this.loadCurrentSource(0, this.getCurrentTime() || this.pendingResumeSec);
      });
      this.els.autoNextPlayBtn.addEventListener('click', () => {
        if (this.isTransitioning) return;
        this.cancelAutoNext({ userCancelled: true });
        this.isTransitioning = true;
        if (this.hasNextEpisode && this.opts.onNextEpisode) this.opts.onNextEpisode();
      });
      this.els.autoNextCancelBtn.addEventListener('click', () => this.cancelAutoNext({ userCancelled: true }));
      this.els.switchModeBtn.addEventListener('click', () => {
        if (this.opts.onSwitchMode) this.opts.onSwitchMode();
      });

      this.els.volSlider.addEventListener('input', () => {
        const val = Number(this.els.volSlider.value);
        v.volume = val;
        v.muted = val === 0;
        localStorage.setItem('ani_web_volume', String(val));
        this.updateVolumeIcon();
        this.resetIdle();
      });
      this.els.volSlider.addEventListener('change', () => {
        if (!this.lastInputWasKeyboard) this.els.volSlider.blur();
      });

      v.addEventListener('play', () => {
        if (this.autoNextTimer) this.cancelAutoNext();
        this.updateEndAutoNext();
        this.els.root.classList.remove('is-paused');
        this.els.playBtn.innerHTML = ICONS.pause;
        this.els.playBtn.setAttribute('aria-label', 'Pause');
        this.els.centerPlayBtn.innerHTML = ICONS.pause;
        this.els.centerPlayBtn.setAttribute('aria-label', 'Pause');
        if ('mediaSession' in navigator) navigator.mediaSession.playbackState = 'playing';
        this.acquireWakeLock();
        this.syncMediaSessionPosition();
        this.syncDraftVirtualAnchor();
        this.scheduleDraftSkip();
        this.resetIdle();
      });
      v.addEventListener('pause', () => {
        this.els.root.classList.add('is-paused');
        this.els.playBtn.innerHTML = ICONS.play;
        this.els.playBtn.setAttribute('aria-label', 'Play');
        this.els.centerPlayBtn.innerHTML = ICONS.play;
        this.els.centerPlayBtn.setAttribute('aria-label', 'Play');
        if ('mediaSession' in navigator) navigator.mediaSession.playbackState = 'paused';
        this.releaseWakeLock();
        this.clearIdle();
        this.pauseSkipToastTimer();
        this.cancelDraftSkipSchedule();
        this._draftVirtualAnchor = null;
        this.flushProgress(true);
      });
      v.addEventListener('volumechange', () => this.updateVolumeIcon());
      v.addEventListener('ratechange', () => {
        if (!v.paused && !v.seeking) {
          this.syncDraftVirtualAnchor();
          this.scheduleDraftSkip();
        }
      });

      v.addEventListener('loadedmetadata', () => {
        if (this.desiredPlaybackRate && v.playbackRate !== this.desiredPlaybackRate) {
          v.playbackRate = this.desiredPlaybackRate;
        }
        this.updateTimeUI();
        this.renderSkipMarkers();
        if (!this.nativeFullscreen) this.enforceNativeTrackSilence();
        if (this.opts.onDurationKnown && Number.isFinite(v.duration) && v.duration > 0 && this.durationNotifiedSession !== this.sourceSession) {
          this.durationNotifiedSession = this.sourceSession;
          this.opts.onDurationKnown(v.duration);
        }
      });
      v.addEventListener('durationchange', () => {
        this.updateTimeUI();
        this.renderSkipMarkers();
        if (this.opts.onDurationKnown && Number.isFinite(v.duration) && v.duration > 0 && this.durationNotifiedSession !== this.sourceSession) {
          this.durationNotifiedSession = this.sourceSession;
          this.opts.onDurationKnown(v.duration);
        }
      });

      const onPlaybackHealthy = (ev) => {
        if (ev && ev.type === 'playing') {
          this.sourceHasPlayed = true;
          this.autoplayBlocked = false;
          this.inPlaceRecoveries = 0;
          this.netRetries = 0;
          this.mediaRetries = 0;
          if (!v.seeking && (typeof v.readyState !== 'number' || v.readyState >= 3)) {
            this.syncSkipToastTimer(6500);
          }
          if (!v.seeking) {
            this.syncDraftVirtualAnchor();
            this.scheduleDraftSkip();
          }
        }
        this.setBuffering(false);
        this.clearStallTimer();
        this.els.scrubTrack.classList.remove('is-loading');
        this.hideError();
        if (!this.nativeFullscreen) this.enforceNativeTrackSilence();
      };
      v.addEventListener('playing', onPlaybackHealthy);
      v.addEventListener('canplay', onPlaybackHealthy);
      v.addEventListener('loadeddata', onPlaybackHealthy);

      v.addEventListener('waiting', () => {
        this.pauseSkipToastTimer();
        this.cancelDraftSkipSchedule();
        this._draftVirtualAnchor = null;
        if (!v.paused && v.readyState < 3 && !this.offlinePaused) {
          if (this.isNearEOF(1.2)) {
            this.armEofFallback(900);
            return;
          }
          this.setBuffering(true);
          this.armStallTimer(12000, 'playback stalled');
        }
      });
      v.addEventListener('stalled', () => {
        this.pauseSkipToastTimer();
        this.cancelDraftSkipSchedule();
        this._draftVirtualAnchor = null;
        if (!v.paused && v.readyState < 3 && !this.offlinePaused) {
          if (this.isNearEOF(1.2)) {
            this.armEofFallback(900);
            return;
          }
          this.setBuffering(true);
          this.armStallTimer(12000, 'stream stalled');
        }
      });
      v.addEventListener('seeking', () => {
        this.pauseSkipToastTimer();
        this.cancelDraftSkipSchedule();
        this._draftVirtualAnchor = null;
        this.setBuffering(true);
      });
      v.addEventListener('seeked', () => {
        this.setBuffering(false);
        if (Number.isFinite(v.duration) && (v.duration - (v.currentTime || 0)) > 2) {
          this.episodeEndedHandled = false;
          this.clearEofFallback();
        }
        this.renderActiveSubtitle();
        this.updateEndAutoNext();
        if (!v.paused && (typeof v.readyState !== 'number' || v.readyState >= 3)) {
          this.syncSkipToastTimer(6500);
        }
        if (!v.paused && !v.seeking) {
          this.syncDraftVirtualAnchor();
          this.scheduleDraftSkip();
        }
        this.flushProgress(true);
      });

      v.addEventListener('error', () => {
        if (this.destroyed || this.isTearingDown || this.offlinePaused || !this.sources.length) return;
        // HLS.js emits its own Hls.Events.ERROR for fatal stream failures; avoid double failover.
        if (this.hls) return;
        const session = this.sourceSession;
        const sessionSignal = this._sessionAbort ? this._sessionAbort.signal : undefined;
        const code = v.error ? v.error.code : 0;
        this.isClientOnline(sessionSignal).then((online) => {
          if (this.destroyed || session !== this.sourceSession || this.offlinePaused) return;
          if (!online) {
            this.enterOfflineWait();
            return;
          }
          this.handleSourceFailure(`video error ${code}`);
        });
      });

      v.addEventListener('timeupdate', () => {
        if (this.isTransitioning) return;
        if (!this.isScrubbing) this.updateTimeUI();
        this.renderActiveSubtitle();
        this.updateSkipButton();
        this.updateEndAutoNext();
        if (!v.paused && !v.seeking) {
          this.syncDraftVirtualAnchor();
          if ((this.draftSkipSegments.length || this.skipSegments.length) && !this._skipTimeout && !this._skipInterval) {
            this.scheduleNextSkip();
          }
        }
        if (v.currentTime > 0.5) {
          this.sourceHasPlayed = true;
          this.inPlaceRecoveries = 0;
          this.netRetries = 0;
          this.mediaRetries = 0;
          this.setBuffering(false);
          this.clearStallTimer();
          this.els.scrubTrack.classList.remove('is-loading');
        }
        if (
          this._skipToastWaitingForPlay &&
          !v.paused &&
          !v.seeking &&
          (typeof v.readyState !== 'number' || v.readyState >= 3) &&
          Math.abs((v.currentTime || 0) - this._skipToastPostSeekTime) >= 0.25
        ) {
          this.syncSkipToastTimer(6500);
        }
        this.flushProgress(false);
      });

      v.addEventListener('progress', () => this.updateBufferedUI());
      v.addEventListener('ended', () => {
        this.cancelDraftSkipSchedule();
        this._draftVirtualAnchor = null;
        this.handleVideoEnded();
      });

      this.els.controls.addEventListener('pointerenter', (e) => {
        if (e.pointerType !== 'mouse') return;
        this.isHoveringControls = true;
        this.resetIdle();
      });
      this.els.controls.addEventListener('pointerleave', (e) => {
        if (e.pointerType !== 'mouse') return;
        this.isHoveringControls = false;
        this.resetIdle();
      });
      this.els.root.addEventListener('pointerleave', (e) => {
        if (e.pointerType !== 'mouse') return;
        this.isHoveringControls = false;
        this.lastMousePos = { x: -1, y: -1 };
        this.scheduleIdle(350);
      });
      this.els.root.addEventListener('pointermove', (e) => {
        if (e.pointerType !== 'mouse') return;
        const dx = e.clientX - this.lastMousePos.x;
        const dy = e.clientY - this.lastMousePos.y;
        if (this.lastMousePos.x >= 0 && Math.hypot(dx, dy) < 3) return;
        this.lastMousePos = { x: e.clientX, y: e.clientY };
        this.resetIdle();
      }, { passive: true });

      const calcFrac = (clientX) => {
        const rect = this.els.scrubTrack.getBoundingClientRect();
        if (rect.width <= 0) return 0;
        return Math.max(0, Math.min(1, (clientX - rect.left) / rect.width));
      };
      const showTipAt = (frac) => {
        const dur = v.duration || 0;
        if (dur <= 0) return;
        const targetSec = frac * dur;
        const rect = this.els.scrubTrack.getBoundingClientRect();
        const px = Math.max(44, Math.min(rect.width - 44, frac * rect.width));
        const draft = this.draftSkipSegments.find((d) =>
          Number.isFinite(d.start_time) && Number.isFinite(d.end_time) &&
          d.end_time > d.start_time && targetSec >= d.start_time && targetSec <= d.end_time,
        );
        if (draft) {
          this.els.scrubTip.textContent = `${fmtTime(targetSec)} · Draft ${formatSkipType(draft.type)}`;
        } else {
          const seg = this.skipSegments.find((s) => targetSec >= s.start_time && targetSec <= s.end_time);
          this.els.scrubTip.textContent = seg
            ? `${fmtTime(targetSec)} · ${formatSkipType(seg.type)}`
            : fmtTime(targetSec);
        }
        this.els.scrubTip.style.left = `${px}px`;
        this.els.scrubTip.hidden = false;
      };
      const previewFrac = (frac) => {
        this.scrubFraction = frac;
        const pct = `${(frac * 100).toFixed(3)}%`;
        this.els.scrubPlayed.style.width = pct;
        this.els.scrubThumb.style.left = pct;
        showTipAt(frac);
      };

      this.els.scrub.addEventListener('pointerdown', (e) => {
        if (e.pointerType === 'mouse' && e.button !== 0) return;
        if (!v.duration) return;
        this.isScrubbing = true;
        this.clearIdle();
        this.els.scrub.setPointerCapture(e.pointerId);
        previewFrac(calcFrac(e.clientX));
      });
      this.els.scrub.addEventListener('pointermove', (e) => {
        const frac = calcFrac(e.clientX);
        if (this.isScrubbing) {
          previewFrac(frac);
        } else if (v.duration > 0) {
          showTipAt(frac);
        }
      });
      this.els.scrub.addEventListener('pointerup', (e) => {
        if (!this.isScrubbing) return;
        this.isScrubbing = false;
        this.els.scrubTip.hidden = true;
        const frac = calcFrac(e.clientX);
        if (v.duration > 0) {
          this.userSeeked = true;
          v.currentTime = frac * v.duration;
        }
        this.updateTimeUI();
        if (!this.lastInputWasKeyboard) this.els.scrub.blur();
        this.resetIdle();
      });
      this.els.scrub.addEventListener('pointercancel', () => {
        this.isScrubbing = false;
        this.els.scrubTip.hidden = true;
        if (!this.lastInputWasKeyboard) this.els.scrub.blur();
        this.resetIdle();
      });
      this.els.scrub.addEventListener('pointerleave', () => {
        if (!this.isScrubbing) this.els.scrubTip.hidden = true;
      });
      this.els.scrub.addEventListener('keydown', (e) => {
        if (e.key === 'ArrowLeft') { e.preventDefault(); e.stopPropagation(); this.seekBy(-5); }
        else if (e.key === 'ArrowRight') { e.preventDefault(); e.stopPropagation(); this.seekBy(5); }
      });
    }

    setHeaderInfo({ title, episode, episodeTitle } = {}) {
      if (this.destroyed || !this.els) return;
      if (title !== undefined) this.headerInfo.title = title;
      if (episode !== undefined) this.headerInfo.episode = episode;
      if (episodeTitle !== undefined) this.headerInfo.episodeTitle = episodeTitle;

      this.els.topTitle.textContent = this.headerInfo.title || '';
      const subText = formatEpisodeSubtitle(
        this.headerInfo.episode,
        this.headerInfo.episodeTitle,
        this.headerInfo.title,
      );
      if (subText) {
        this.els.topSub.textContent = subText;
        this.els.topSub.hidden = false;
      } else {
        this.els.topSub.textContent = '';
        this.els.topSub.hidden = true;
      }
    }

    setTheaterMode(active) {
      this.opts.theaterMode = Boolean(active);
      if (this.destroyed || !this.els || !this.els.theaterBtn) return;
      this.els.theaterBtn.innerHTML = this.opts.theaterMode ? ICONS.theaterExit : ICONS.theaterEnter;
      this.els.theaterBtn.classList.toggle('is-active', this.opts.theaterMode);
      this.els.theaterBtn.setAttribute('aria-pressed', String(this.opts.theaterMode));
      this.els.theaterBtn.setAttribute(
        'aria-label',
        this.opts.theaterMode ? 'Exit theater mode' : 'Enter theater mode',
      );
    }

    beginEpisodeTransition() {
      this.isTransitioning = true;
      this.sourceSession += 1;
      this.durationNotifiedSession = -1;
      this.episodeEndedHandled = false;
      this.sourceHasPlayed = false;
      this.autoplayBlocked = false;
      this.offlinePaused = false;
      this.autoNextPrefetched = false;
      this.autoNextCancelled = false;
      this.activeSkip = null;
      this.skipSegments = [];
      this.autoSkippedIds.clear();
      this.subDelaySec = 0;
      this.sources = [];
      this.failedSources.clear();
      clearTimeout(this.offlineRetryTimer);
      if (this._sessionAbort) {
        this._sessionAbort.abort();
        this._sessionAbort = null;
      }
      this.cancelAutoNext();
      this.clearStallTimer();
      this.clearEofFallback();
      this.stopEndCountdownRaf();
      this.hideError();
      this.isTearingDown = true;
      try {
        this.destroyHls();
        const v = this.els && this.els.video;
        if (v) {
          try { v.pause(); } catch { /* ignore */ }
        }
      } finally {
        this.isTearingDown = false;
      }
      if (this.els) {
        if (this.els.scrubMarkers) this.els.scrubMarkers.innerHTML = '';
        if (this.els.skipWrap) this.els.skipWrap.hidden = true;
        else if (this.els.skipCta) this.els.skipCta.hidden = true;
        this.hideSkipToast();
        if (this.els.autoNextCard) this.els.autoNextCard.hidden = true;
        if (this.els.timeReadout) this.els.timeReadout.textContent = '0:00 / 0:00';
        if (this.els.scrubPlayed) this.els.scrubPlayed.style.width = '0%';
        if (this.els.scrubBuf) this.els.scrubBuf.style.width = '0%';
        if (this.els.scrubThumb) this.els.scrubThumb.style.left = '0%';
        if (this.els.subLayer) this.els.subLayer.innerHTML = '';
      }
    }

    loadSources(streams, startIndex = 0, resumeSec = 0) {
      this.isTransitioning = false;
      this.sources = Array.isArray(streams) ? streams : [];
      this.failedSources.clear();
      this.pendingResumeSec = Number(resumeSec) || 0;
      this.autoNextCancelled = false;
      this.autoNextPrefetched = false;
      this.endCountdownActive = false;
      this.endCountdownShownAt = 0;
      this.episodeEndedHandled = false;
      this.activeSkip = null;
      this.clearEofFallback();
      this.stopEndCountdownRaf();
      this.cancelAutoNext();
      this.hideError();
      this.hideSkipToast();
      if (this.els && this.els.scrubPlayed) this.els.scrubPlayed.style.width = '0%';
      if (this.els && this.els.scrubBuf) this.els.scrubBuf.style.width = '0%';
      if (this.els && this.els.scrubThumb) this.els.scrubThumb.style.left = '0%';
      if (this.els && this.els.timeReadout) this.els.timeReadout.textContent = '0:00 / 0:00';
      if (this.els && this.els.skipWrap) this.els.skipWrap.hidden = true;
      else if (this.els && this.els.skipCta) this.els.skipCta.hidden = true;

      if (!this.sources.length) {
        this.showError('No playable streams were found for this episode.');
        return;
      }
      const idx = Math.max(0, Math.min(startIndex, this.sources.length - 1));
      this.loadCurrentSource(idx, this.pendingResumeSec);
    }

    getServerGroups() {
      const groups = [];
      const byName = new Map();
      this.sources.forEach((st, idx) => {
        const name = String((st && st.server) || '').trim() || 'Default';
        let grp = byName.get(name);
        if (!grp) {
          grp = { name, indices: [], active: false };
          byName.set(name, grp);
          groups.push(grp);
        }
        grp.indices.push(idx);
        if (idx === this.sourceIndex) grp.active = true;
      });
      return groups;
    }

    getCurrentTime() {
      const v = this.els && this.els.video;
      if (v && Number.isFinite(v.currentTime) && v.currentTime > 3) {
        return v.currentTime;
      }
      return this.pendingResumeSec || 0;
    }

    flushProgress(force = false, meta = {}) {
      if (this.destroyed || this.isTransitioning || !this.els || !this.opts.onProgress) return;
      const v = this.els.video;
      if (!v || !Number.isFinite(v.duration) || v.duration <= 5) return;
      // Prevent initial 0:00 buffer ticks from overwriting a saved resume timestamp.
      if (this.pendingResumeSec > 5 && !this.resumeApplied && !this.userSeeked && v.currentTime < 5) {
        return;
      }
      const now = Date.now();
      if (!force && now - this.lastProgressSaved < 4000) return;
      this.lastProgressSaved = now;
      this.opts.onProgress(v.currentTime, v.duration, Object.assign({ force: Boolean(force) }, meta));
    }

    selectSource(idx, opts = {}) {
      if (idx < 0 || idx >= this.sources.length) return;
      const resume = this.getCurrentTime();
      this.failedSources.delete(idx);
      clearTimeout(this.offlineRetryTimer);
      this.offlinePaused = false;
      this.hideError();
      const st = this.sources[idx];
      const isManualServerPick = !opts.isQualitySwitch;
      if (isManualServerPick && st && st.server) {
        const pref = {
          server: String(st.server).trim(),
          provider: String(st.provider || '').trim(),
        };
        writeSavedServerPref(pref);
        if (this.opts.onServerPreferenceChange) {
          this.opts.onServerPreferenceChange(pref);
        }
      }
      this.loadCurrentSource(idx, resume, { manual: isManualServerPick });
      if (st) {
        this.showPill(
          opts.isQualitySwitch
            ? `Quality: ${st.quality || 'Auto'}`
            : `Server: ${st.server || 'Server ' + (idx + 1)}`,
        );
      }
    }

    tryApplyPendingResume(session) {
      if (session !== this.sourceSession || this.destroyed || !this.els) return;
      if (this.resumeApplied || this.userSeeked) return;
      const v = this.els.video;
      const target = Number(this.pendingResumeSec) || 0;
      if (target <= 3) {
        this.resumeApplied = true;
        return;
      }
      if (!Number.isFinite(v.duration) || v.duration <= 10) return;
      if (target >= v.duration - 8) {
        this.resumeApplied = true;
        return;
      }
      if (Math.abs(v.currentTime - target) <= 2.5) {
        this.resumeApplied = true;
        return;
      }
      try {
        v.currentTime = target;
        this.resumeApplied = true;
      } catch {
        // Retry on loadeddata/canplay if media wasn't seekable yet
      }
    }

    loadCurrentSource(idx, resumeSec = 0, opts = {}) {
      this.sourceIndex = idx;
      this.sourceSession += 1;
      const session = this.sourceSession;
      this.netRetries = 0;
      this.mediaRetries = 0;
      this.sourceHasPlayed = false;
      this.autoplayBlocked = false;
      this.offlinePaused = false;
      clearTimeout(this.offlineRetryTimer);
      this.inPlaceRecoveries = Number(opts.inPlaceRecoveries) || 0;
      this.manualSourceIdx = opts.manual ? idx : -1;
      this.pendingResumeSec = Math.max(0, Number(resumeSec) || 0);
      this.resumeApplied = false;
      this.userSeeked = false;
      this.episodeEndedHandled = false;
      this.clearEofFallback();
      this.stopEndCountdownRaf();

      if (this._sessionAbort) {
        this._sessionAbort.abort();
      }
      this._sessionAbort = new AbortController();
      const sessionSignal = this._sessionAbort.signal;

      const stream = this.sources[idx];
      if (!stream) return;

      if (this.opts.onSourceChange) {
        this.opts.onSourceChange(idx, stream);
      }

      const url = stream.proxy_url || stream.raw_url;
      const v = this.els.video;
      const isHlsStream = Boolean(stream.hls);
      const useHls = isHlsStream && typeof Hls !== 'undefined' && Hls.isSupported();
      const useNativeHls = isHlsStream && !useHls && Boolean(v.canPlayType('application/vnd.apple.mpegurl'));

      this.cancelAutoNext();
      this.cancelSkipSchedule();
      this._draftVirtualAnchor = null;
      this.isTearingDown = true;
      try {
        this.destroyHls();
        // Only clear src + load() when tearing down into HLS.js or an empty stream;
        // keeping v.src intact until direct assignment preserves iOS native fullscreen.
        if ((useHls || !url) && v.hasAttribute('src')) {
          v.removeAttribute('src');
          v.load();
        }
      } finally {
        this.isTearingDown = false;
      }
      this.clearStallTimer();
      this.els.scrubTrack.classList.add('is-loading');
      this.setBuffering(true);

      this.loadSubtitlesForStream(stream);

      if (!url) {
        this.failoverSource('empty stream url');
        return;
      }

      this.armStallTimer(8000, 'initial load timeout', true);

      const applyResumeAndPlay = () => {
        if (session !== this.sourceSession || this.destroyed) return;
        this.tryApplyPendingResume(session);
        if (this.nativeFullscreen || v.webkitDisplayingFullscreen) {
          this.syncNativeTracksForFullscreen(true);
        } else {
          this.enforceNativeTrackSilence();
        }
        v.play().catch((err) => {
          if (err && err.name === 'NotAllowedError') {
            this.autoplayBlocked = true;
            this.clearStallTimer();
            this.setBuffering(false);
            this.els.scrubTrack.classList.remove('is-loading');
          }
        });
      };

      v.addEventListener('loadedmetadata', () => this.tryApplyPendingResume(session), { signal: sessionSignal });
      v.addEventListener('loadeddata', () => this.tryApplyPendingResume(session), { signal: sessionSignal });
      v.addEventListener('canplay', () => this.tryApplyPendingResume(session), { signal: sessionSignal });

      if (isHlsStream && !useHls && !useNativeHls) {
        this.failoverSource('HLS unsupported in browser');
        return;
      }
      if (useHls) {
        const hls = new Hls({
          enableWorker: true,
          lowLatencyMode: false,
          renderTextTracksNatively: false,
          startPosition: this.pendingResumeSec > 3 ? this.pendingResumeSec : -1,
          backBufferLength: 60,
          maxBufferLength: 30,
          fragLoadingTimeOut: 12000,
          manifestLoadingTimeOut: 9000,
        });
        hls.subtitleDisplay = false;
        hls.subtitleTrack = -1;
        this.hls = hls;

        hls.on(Hls.Events.MANIFEST_PARSED, () => {
          if (session !== this.sourceSession) return;
          hls.subtitleDisplay = false;
          hls.subtitleTrack = -1;
          applyResumeAndPlay();
          if (this.menuView) this.renderMenu();
        });

        hls.on(Hls.Events.SUBTITLE_TRACKS_UPDATED, () => {
          if (session !== this.sourceSession) return;
          hls.subtitleDisplay = false;
          hls.subtitleTrack = -1;
          if (!this.nativeFullscreen) this.enforceNativeTrackSilence();
        });

        hls.on(Hls.Events.LEVEL_SWITCHED, () => {
          if (session !== this.sourceSession) return;
          if (this.menuView === 'quality' || this.menuView === 'main') this.renderMenu();
        });

        hls.on(Hls.Events.AUDIO_TRACKS_UPDATED, () => {
          if (session === this.sourceSession && this.menuView) this.renderMenu();
        });

        hls.on(Hls.Events.ERROR, (_ev, data) => {
          if (session !== this.sourceSession || this.destroyed || this.offlinePaused) return;
          if (!data || !data.fatal) return;
          if (this.isNearEOF(1.5)) {
            this.handleVideoEnded();
            return;
          }

          const httpCode = data.response ? data.response.code : 0;
          const isHardStatus = [401, 403, 404, 410, 500, 502, 503, 504].includes(httpCode);

          if (isHardStatus) {
            if (this.manualSourceIdx === this.sourceIndex && this.sourceHasPlayed && this.netRetries < 1) {
              this.netRetries += 1;
              hls.startLoad();
              return;
            }
            this.handleSourceFailure(`HTTP ${httpCode}`);
            return;
          }

          if (data.type === Hls.ErrorTypes.NETWORK_ERROR) {
            this.isClientOnline(sessionSignal).then((online) => {
              if (session !== this.sourceSession || this.destroyed || this.offlinePaused) return;
              if (!online) {
                this.enterOfflineWait();
                return;
              }
              const maxRetries = this.sourceHasPlayed ? 2 : 1;
              if (this.netRetries < maxRetries && data.details !== 'manifestParsingError') {
                this.netRetries += 1;
                hls.startLoad();
                return;
              }
              this.handleSourceFailure(data.details || 'network error');
            });
            return;
          }

          if (data.type === Hls.ErrorTypes.MEDIA_ERROR && this.mediaRetries < 2) {
            this.mediaRetries += 1;
            if (this.mediaRetries === 2 && typeof hls.swapAudioCodec === 'function') {
              try { hls.swapAudioCodec(); } catch { /* ignore */ }
            }
            hls.recoverMediaError();
            return;
          }
          this.handleSourceFailure(data.details || data.type || 'fatal hls error');
        });

        hls.loadSource(url);
        hls.attachMedia(v);
      } else if (useNativeHls) {
        v.src = url;
        v.load();
        v.addEventListener('loadedmetadata', () => {
          if (session !== this.sourceSession || this.destroyed) return;
          applyResumeAndPlay();
        }, { once: true, signal: sessionSignal });
        v.addEventListener('canplay', () => {
          if (session !== this.sourceSession || this.destroyed) return;
          if (this.nativeFullscreen && v.paused && !this.autoplayBlocked) {
            v.play().catch(() => {});
          }
        }, { once: true, signal: sessionSignal });
      } else {
        v.src = url;
        v.load();
        applyResumeAndPlay();
      }
    }

    async isClientOnline(signal) {
      if (typeof navigator !== 'undefined' && navigator.onLine === false) return false;
      if (typeof fetch !== 'function') return true;
      const ctrl = new AbortController();
      let onParentAbort = null;
      if (signal) {
        if (signal.aborted) return true;
        onParentAbort = () => ctrl.abort();
        signal.addEventListener('abort', onParentAbort, { once: true });
      }
      const timer = setTimeout(() => ctrl.abort(), 2500);
      try {
        await fetch('/api/health', { cache: 'no-store', signal: ctrl.signal });
        return true;
      } catch (err) {
        if (signal && signal.aborted) return true;
        if (err && err.name === 'AbortError') return false;
        return false;
      } finally {
        clearTimeout(timer);
        if (signal && onParentAbort) signal.removeEventListener('abort', onParentAbort);
      }
    }

    enterOfflineWait() {
      if (this.destroyed || this.offlinePaused || !this.els) return;
      this.offlinePaused = true;
      this.clearStallTimer();
      this.setBuffering(false);
      this.releaseWakeLock();
      const v = this.els.video;
      if (v && !v.paused) {
        try { v.pause(); } catch { /* ignore */ }
      }
      if (this.hls && typeof this.hls.stopLoad === 'function') {
        try { this.hls.stopLoad(); } catch { /* ignore */ }
      }
      this.els.scrubTrack.classList.remove('is-loading');
      this.els.root.classList.add('has-error');
      if (this.els.errorTitle) this.els.errorTitle.textContent = 'Connection Lost';
      this.els.errorMsg.textContent = 'Waiting for your internet connection to return...';
      if (this.els.retryAllBtn) this.els.retryAllBtn.textContent = 'Retry Now';
      if (this.els.switchModeBtn) this.els.switchModeBtn.hidden = true;
      this.els.errorCard.hidden = false;

      clearTimeout(this.offlineRetryTimer);
      const scheduleProbe = () => {
        if (this.destroyed || !this.offlinePaused) return;
        this.offlineRetryTimer = setTimeout(async () => {
          if (this.destroyed || !this.offlinePaused) return;
          if (document.visibilityState === 'visible') {
            const sig = this._sessionAbort ? this._sessionAbort.signal : undefined;
            const ok = await this.isClientOnline(sig);
            if (ok && !this.destroyed && this.offlinePaused) {
              this.resumeFromOffline({ preVerified: true });
              return;
            }
          }
          scheduleProbe();
        }, 4000);
      };
      scheduleProbe();
    }

    async resumeFromOffline(opts = {}) {
      if (this.destroyed || !this.offlinePaused) return;
      const sig = this._sessionAbort ? this._sessionAbort.signal : undefined;
      if (!opts.preVerified) {
        const online = await this.isClientOnline(sig);
        if (!online || this.destroyed || !this.offlinePaused) {
          if (opts.manual && !this.destroyed && this.els && this.els.errorMsg) {
            this.els.errorMsg.textContent = 'Still offline — waiting for connection...';
          }
          return;
        }
      }
      clearTimeout(this.offlineRetryTimer);
      this.offlinePaused = false;
      this.hideError();
      this.showPill('Connection restored');
      const v = this.els && this.els.video;
      if (this.hls && this.sourceHasPlayed && v) {
        this.setBuffering(true);
        this.armStallTimer(10000, 'resume timeout');
        this.hls.startLoad();
        v.play().catch(() => {});
      } else {
        this.loadCurrentSource(this.sourceIndex, this.getCurrentTime(), {
          manual: this.manualSourceIdx === this.sourceIndex,
          inPlaceRecoveries: this.inPlaceRecoveries,
        });
      }
    }

    handleSourceFailure(reason) {
      if (this.destroyed || this.offlinePaused) return;
      if (this.manualSourceIdx === this.sourceIndex && this.sourceHasPlayed && this.inPlaceRecoveries < 1) {
        const nextCount = this.inPlaceRecoveries + 1;
        this.inPlaceRecoveries = nextCount;
        this.showPill('Reconnecting to server...');
        this.loadCurrentSource(this.sourceIndex, this.getCurrentTime(), {
          manual: true,
          inPlaceRecoveries: nextCount,
        });
        return;
      }
      this.failoverSource(reason);
    }

    failoverSource(reason) {
      if (this.destroyed || this.offlinePaused) return;
      this.clearStallTimer();
      this.failedSources.add(this.sourceIndex);

      const savedTime = this.getCurrentTime();
      const total = this.sources.length;
      let nextIdx = -1;
      for (let step = 1; step < total; step++) {
        const cand = (this.sourceIndex + step) % total;
        if (!this.failedSources.has(cand)) {
          nextIdx = cand;
          break;
        }
      }

      if (nextIdx >= 0) {
        const nextStream = this.sources[nextIdx];
        const label = nextStream.server || `Server ${nextIdx + 1}`;
        this.showPill(`Switched to ${label} (${nextIdx + 1}/${total})`);
        this.loadCurrentSource(nextIdx, savedTime, { manual: false });
      } else {
        this.sourceSession += 1;
        this.isTearingDown = true;
        try {
          this.destroyHls();
        } finally {
          this.isTearingDown = false;
        }
        this.setBuffering(false);
        this.els.scrubTrack.classList.remove('is-loading');
        this.showError(`All ${total} server(s) failed (${reason}). Try retrying or switching SUB/DUB.`);
      }
    }

    armStallTimer(ms, reason, isInitial = false) {
      this.clearStallTimer();
      const session = this.sourceSession;
      const v = this.els && this.els.video;
      const startPos = v ? v.currentTime : 0;
      const sessionSignal = this._sessionAbort ? this._sessionAbort.signal : undefined;
      this.stallTimer = setTimeout(async () => {
        if (this.destroyed || session !== this.sourceSession || this.offlinePaused) return;
        const vid = this.els.video;
        if (isInitial) {
          if (this.autoplayBlocked || vid.paused || vid.readyState >= 2 || vid.currentTime > startPos + 0.1) return;
        } else {
          if (vid.paused || vid.readyState >= 3 || vid.currentTime > startPos + 0.25) return;
        }
        const online = await this.isClientOnline(sessionSignal);
        if (this.destroyed || session !== this.sourceSession || this.offlinePaused) return;
        if (!online) {
          this.enterOfflineWait();
          return;
        }
        this.handleSourceFailure(reason);
      }, ms);
    }

    applyResume(sec) {
      const target = Number(sec) || 0;
      if (target <= 5 || this.userSeeked) return;
      const v = this.els && this.els.video;
      if (v && v.currentTime >= 15) return;
      this.pendingResumeSec = target;
      this.resumeApplied = false;
      if (v) {
        this.tryApplyPendingResume(this.sourceSession);
      }
    }

    clearStallTimer() {
      if (this.stallTimer) {
        clearTimeout(this.stallTimer);
        this.stallTimer = null;
      }
    }

    setBuffering(active) {
      clearTimeout(this.bufDebounceTimer);
      if (this.destroyed || !this.els) return;
      if (!active) {
        this.els.bufRing.hidden = true;
        this.els.root.classList.remove('is-buffering');
        return;
      }
      // 350ms debounce prevents spinner flashes during micro-seeks
      this.bufDebounceTimer = setTimeout(() => {
        if (!this.destroyed && this.els.errorCard.hidden) {
          this.els.bufRing.hidden = false;
          this.els.root.classList.add('is-buffering');
        }
      }, 350);
    }

    showPill(msg) {
      if (this.destroyed || !this.els) return;
      clearTimeout(this.pillTimer);
      clearTimeout(this.pillHideTimer);
      this.els.pill.textContent = msg;
      this.els.pill.hidden = false;
      requestAnimationFrame(() => {
        if (!this.destroyed && this.els) this.els.pill.classList.add('is-visible');
      });
      this.pillTimer = setTimeout(() => {
        if (this.destroyed || !this.els) return;
        this.els.pill.classList.remove('is-visible');
        this.pillHideTimer = setTimeout(() => {
          if (!this.destroyed && this.els) this.els.pill.hidden = true;
        }, 200);
      }, 2400);
    }

    showHud(msg) {
      if (this.destroyed || !this.els) return;
      clearTimeout(this.hudTimer);
      clearTimeout(this.hudHideTimer);
      this.els.hud.textContent = msg;
      this.els.hud.hidden = false;
      this.els.hud.classList.remove('is-pop');
      void this.els.hud.offsetWidth;
      this.els.hud.classList.add('is-pop', 'is-visible');
      this.hudTimer = setTimeout(() => {
        if (this.destroyed || !this.els) return;
        this.els.hud.classList.remove('is-visible');
        this.hudHideTimer = setTimeout(() => {
          if (!this.destroyed && this.els) this.els.hud.hidden = true;
        }, 180);
      }, 760);
    }

    showError(msg) {
      if (this.destroyed || !this.els) return;
      this.isTransitioning = false;
      this.offlinePaused = false;
      clearTimeout(this.offlineRetryTimer);
      this.setBuffering(false);
      this.releaseWakeLock();
      this.els.root.classList.add('has-error');
      if (this.els.errorTitle) this.els.errorTitle.textContent = 'Stream Unavailable';
      this.els.errorMsg.textContent = msg;
      if (this.els.retryAllBtn) this.els.retryAllBtn.textContent = 'Retry All Servers';
      if (this.els.switchModeBtn) this.els.switchModeBtn.hidden = false;
      this.els.errorCard.hidden = false;
    }

    hideError() {
      if (this.destroyed || !this.els) return;
      this.els.root.classList.remove('has-error');
      this.els.errorCard.hidden = true;
      if (this.els.errorTitle) this.els.errorTitle.textContent = 'Stream Unavailable';
      if (this.els.retryAllBtn) this.els.retryAllBtn.textContent = 'Retry All Servers';
      if (this.els.switchModeBtn) this.els.switchModeBtn.hidden = false;
    }

    clearNativeTracks() {
      if (!this.els || !this.els.video) return;
      this.nativeTrackEls.forEach((el) => {
        if (el.parentNode) el.parentNode.removeChild(el);
      });
      this.nativeTrackEls = [];
    }

    mountNativeTracks() {
      this.clearNativeTracks();
      const v = this.els && this.els.video;
      if (!v || !this.subtitles.length) return;

      this._syncingNativeTracks = true;
      this.nativeTrackEls = new Array(this.subtitles.length).fill(null);
      try {
        this.subtitles.forEach((sub, i) => {
          const src = sub.proxy_url || '';
          if (!src || src.startsWith('blob:')) return;
          const tr = document.createElement('track');
          tr.kind = 'subtitles';
          tr.label = sub.label || sub.language || `Track ${i + 1}`;
          tr.srclang = (sub.language || 'en').slice(0, 12);
          tr.src = src;
          tr.dataset.subIdx = String(i);
          v.appendChild(tr);
          this.nativeTrackEls[i] = tr;
          if (tr.track) {
            tr.track.mode = this.nativeFullscreen && i === this.activeSubIdx ? 'showing' : 'disabled';
          }
        });
      } finally {
        this._syncingNativeTracks = false;
      }
      if (!this.nativeFullscreen) {
        this.enforceNativeTrackSilence();
      }
    }

    enforceNativeTrackSilence() {
      if (this.nativeFullscreen || this.destroyed || !this.els || !this.els.video) return;
      const tracks = this.els.video.textTracks;
      if (!tracks || !tracks.length) return;
      this._syncingNativeTracks = true;
      try {
        for (let i = 0; i < tracks.length; i++) {
          if (tracks[i] && tracks[i].mode !== 'disabled') {
            tracks[i].mode = 'disabled';
          }
        }
      } finally {
        this._syncingNativeTracks = false;
      }
    }

    applyNativeTrackMode() {
      const v = this.els && this.els.video;
      if (!v || !v.textTracks) return;
      if (!this.nativeFullscreen) {
        this.enforceNativeTrackSilence();
        return;
      }
      const activeEl = this.activeSubIdx >= 0 ? this.nativeTrackEls[this.activeSubIdx] : null;
      const activeTrack = activeEl ? activeEl.track : null;
      this._syncingNativeTracks = true;
      try {
        for (let i = 0; i < v.textTracks.length; i++) {
          const tr = v.textTracks[i];
          if (!tr) continue;
          tr.mode = activeTrack && tr === activeTrack ? 'showing' : 'disabled';
        }
      } finally {
        this._syncingNativeTracks = false;
      }
    }

    syncNativeTracksForFullscreen(entering) {
      clearTimeout(this.nativeFsSyncTimer);
      this.applyNativeTrackMode();
      if (entering) {
        this.nativeFsSyncTimer = setTimeout(() => {
          if (!this.destroyed && this.nativeFullscreen) {
            this.applyNativeTrackMode();
          }
        }, 150);
      }
      if (this.els && this.els.subLayer) {
        this.els.subLayer.hidden = entering;
      }
      if (!entering) {
        this.renderActiveSubtitle();
      }
    }

    loadSubtitlesForStream(stream) {
      const savedPref = readSavedSubtitlePref();
      const resolved = resolveSubtitlesForStream(stream, this.sources, savedPref);
      this.subtitles = resolved.tracks;
      this._triedSubUrls = new Set();
      this._borrowedNoticeSession = -1;
      this.subCues = [];
      this.els.subLayer.innerHTML = '';

      if (!this.subtitles.length) {
        this.activeSubIdx = -1;
        this.clearNativeTracks();
        this.els.ccBtn.classList.remove('is-active');
        return;
      }

      const defIdx = findBestSubtitleIndex(this.subtitles, savedPref);

      this.lastSubIdx = defIdx >= 0 ? defIdx : 0;
      const prefOff = localStorage.getItem('ani_web_sub_off') === '1';
      if (prefOff) {
        this.activeSubIdx = -1;
        this.els.ccBtn.classList.remove('is-active');
        this.mountNativeTracks();
      } else {
        this.activeSubIdx = this.lastSubIdx;
        this.mountNativeTracks();
        this.selectSubtitleTrack(this.lastSubIdx, { userInitiated: false });
      }
    }

    async selectSubtitleTrack(idx, opts = {}) {
      const userInitiated = Boolean(opts && opts.userInitiated);
      if (idx < 0 || idx >= this.subtitles.length) {
        this.activeSubIdx = -1;
        this.subCues = [];
        this.els.subLayer.innerHTML = '';
        this.els.ccBtn.classList.remove('is-active');
        if (userInitiated) {
          localStorage.setItem('ani_web_sub_off', '1');
          if (this.opts.onSubtitleChange) {
            this.opts.onSubtitleChange(null, true);
          }
        }
        this.applyNativeTrackMode();
        return;
      }
      this.activeSubIdx = idx;
      this.lastSubIdx = idx;
      this.els.ccBtn.classList.add('is-active');
      if (userInitiated) {
        localStorage.setItem('ani_web_sub_off', '0');
        const track = this.subtitles[idx];
        const parsed = parseSubtitleTrack(track, 0);
        let sameLangIdx = 0;
        for (let i = 0; i < idx; i++) {
          if (parseSubtitleTrack(this.subtitles[i], 0).baseLang === parsed.baseLang) {
            sameLangIdx += 1;
          }
        }
        const pref = {
          label: String(track.label || track.language || ''),
          language: String(track.language || ''),
          base_lang: parsed.baseLang,
          variant_num: parsed.variantNum,
          same_lang_index: sameLangIdx,
        };
        writeSavedSubtitlePref(pref);
        if (this.opts.onSubtitleChange) {
          this.opts.onSubtitleChange(pref, false);
        }
      }
      this.applyNativeTrackMode();

      const track = this.subtitles[idx];
      const url = track.proxy_url || track.raw_url;
      this.subCues = [];
      this.els.subLayer.innerHTML = '';
      if (!url) return;
      if (!this._triedSubUrls) this._triedSubUrls = new Set();
      this._triedSubUrls.add(url);

      const tryFallback = () => {
        if (opts && opts._isFallback) return false;
        const targetLang = parseSubtitleTrack(track, 0).baseLang;
        const fallbackIdx = this.subtitles.findIndex((cand, i) => {
          if (i === idx) return false;
          const u = cand.proxy_url || cand.raw_url;
          if (!u || this._triedSubUrls.has(u)) return false;
          return !targetLang || parseSubtitleTrack(cand, 0).baseLang === targetLang;
        });
        if (fallbackIdx >= 0) {
          this.selectSubtitleTrack(fallbackIdx, { userInitiated: false, _isFallback: true });
          return true;
        }
        return false;
      };

      const session = this.sourceSession;
      const signal = this._sessionAbort ? this._sessionAbort.signal : undefined;
      try {
        const res = await fetch(url, signal ? { signal } : undefined);
        if (session !== this.sourceSession || idx !== this.activeSubIdx || this.destroyed) return;
        if (!res.ok) {
          tryFallback();
          return;
        }
        const text = await res.text();
        if (session !== this.sourceSession || idx !== this.activeSubIdx || this.destroyed) return;
        const cues = parseVTT(text);
        if (!cues.length) {
          tryFallback();
          return;
        }
        this.subCues = cues;
        this.renderActiveSubtitle();
        if (
          track.borrowed &&
          track.source_server &&
          !(opts && opts.silentBorrowedNotice) &&
          this._borrowedNoticeSession !== this.sourceSession
        ) {
          this._borrowedNoticeSession = this.sourceSession;
          this.showPill(`Subtitles borrowed from ${track.source_server}`);
        }
      } catch {
        if (session === this.sourceSession && idx === this.activeSubIdx && !this.destroyed) {
          tryFallback();
        }
      }
    }

    toggleSubtitles() {
      if (!this.subtitles.length) {
        this.showHud('No subtitles');
        return;
      }
      if (this.activeSubIdx >= 0) {
        this.selectSubtitleTrack(-1, { userInitiated: true });
        this.showHud('Subtitles: Off');
      } else {
        const savedPref = readSavedSubtitlePref();
        let target = this.lastSubIdx >= 0 && this.lastSubIdx < this.subtitles.length
          ? this.lastSubIdx
          : findBestSubtitleIndex(this.subtitles, savedPref);
        if (target < 0 || target >= this.subtitles.length) target = 0;
        this.selectSubtitleTrack(target, { userInitiated: true });
        this.showHud(`Subtitles: ${this.subtitles[target].label || 'On'}`);
      }
    }

    renderActiveSubtitle() {
      if (this.destroyed || !this.els) return;
      if (this.nativeFullscreen || this.activeSubIdx < 0 || !this.subCues.length) {
        if (this.els.subLayer.innerHTML) this.els.subLayer.innerHTML = '';
        return;
      }
      const t = this.els.video.currentTime - this.subDelaySec;
      const lines = [];
      const seen = new Set();
      for (let i = 0; i < this.subCues.length; i++) {
        const c = this.subCues[i];
        if (t >= c.start && t <= c.end) {
          const norm = c.text.trim();
          if (!seen.has(norm)) {
            seen.add(norm);
            lines.push(c.text);
          }
        }
      }
      if (!lines.length) {
        if (this.els.subLayer.innerHTML) this.els.subLayer.innerHTML = '';
        return;
      }
      const bgClass = this.subBg === 'box' ? 'sub-cue sub-cue-box' : 'sub-cue';
      this.els.subLayer.style.fontSize = `${(1.15 * this.subScale).toFixed(2)}rem`;
      this.els.subLayer.innerHTML = lines.map((l) => `<div class="${bgClass}">${escHtml(l).replace(/\n/g, '<br>')}</div>`).join('');
    }

    get draftSkipSegment() {
      return this.draftSkipSegments[0] || null;
    }

    setSkipSegments(segments) {
      this.skipSegments = Array.isArray(segments) ? segments : [];
      this.autoSkippedIds.clear();
      this.renderSkipMarkers();
      this.updateSkipButton();
      this.scheduleNextSkip();
    }

    syncDraftVirtualAnchor() {
      if (this.destroyed || !this.els || !this.els.video) {
        this._draftVirtualAnchor = null;
        return;
      }
      const v = this.els.video;
      if (!v.paused && !v.seeking) {
        this._draftVirtualAnchor = {
          videoTime: Number.isFinite(v.currentTime) ? v.currentTime : 0,
          perfNow: (typeof performance !== 'undefined' && performance.now) ? performance.now() : Date.now(),
        };
      } else {
        this._draftVirtualAnchor = null;
      }
    }

    getVirtualVideoTime() {
      const v = this.els && this.els.video;
      const ct = (v && Number.isFinite(v.currentTime)) ? v.currentTime : 0;
      if (v && !v.paused && !v.seeking && this._draftVirtualAnchor) {
        const now = (typeof performance !== 'undefined' && performance.now) ? performance.now() : Date.now();
        const vt = this._draftVirtualAnchor.videoTime + ((now - this._draftVirtualAnchor.perfNow) * (v.playbackRate || 1)) / 1000;
        if (vt > ct && (vt - ct) < 0.8 && ct !== 0) {
          return vt;
        }
      }
      return ct;
    }

    cancelSkipSchedule() {
      if (this._skipTimeout !== null) {
        clearTimeout(this._skipTimeout);
        this._skipTimeout = null;
      }
      if (this._skipInterval !== null) {
        clearInterval(this._skipInterval);
        this._skipInterval = null;
      }
    }

    cancelDraftSkipSchedule() {
      this.cancelSkipSchedule();
    }

    overlapsAnyDraft(seg, padSec = 3) {
      if (!seg || !this.draftSkipSegments.length) return false;
      return this.draftSkipSegments.some((d) => {
        if (!Number.isFinite(d.start_time)) return false;
        const dEnd = Number.isFinite(d.end_time) && d.end_time > d.start_time ? d.end_time : d.start_time;
        return seg.start_time <= dEnd + padSec && seg.end_time >= d.start_time - padSec;
      });
    }

    setDraftSkipSegments(segments) {
      const list = Array.isArray(segments) ? segments : [];
      this.draftSkipSegments = list
        .filter((seg) => seg && Number.isFinite(Number(seg.start_time)) && Number(seg.start_time) >= 0)
        .map((seg) => {
          const endNum = Number(seg.end_time);
          return {
            id: seg.id || '',
            type: String(seg.type || 'op').toLowerCase().trim(),
            start_time: Math.round(Number(seg.start_time) * 1000) / 1000,
            end_time: Number.isFinite(endNum) ? Math.round(endNum * 1000) / 1000 : NaN,
          };
        });
      this.renderSkipMarkers();
      this.updateSkipButton();
      this.scheduleNextSkip();
    }

    clearDraftSkipSegments() {
      this.setDraftSkipSegments([]);
    }

    setDraftSkipSegment(seg) {
      this.setDraftSkipSegments(seg ? [seg] : []);
    }

    clearDraftSkipSegment() {
      this.clearDraftSkipSegments();
    }

    executeDraftSkip(seg) {
      this.cancelSkipSchedule();
      const v = this.els && this.els.video;
      if (!v || !seg) return;
      const dur = Number.isFinite(v.duration) && v.duration > 0 ? v.duration : 0;
      const target = (dur > 1 && seg.end_time >= dur) ? Math.max(0, dur - 0.001) : Math.max(0, seg.end_time);
      this.userSeeked = true;
      v.currentTime = target;
      this._draftVirtualAnchor = null;
      this.updateTimeUI();
      const label = (typeof window !== 'undefined' && window.AniSkipClient && window.AniSkipClient.formatTimestamp)
        ? window.AniSkipClient.formatTimestamp(target, true)
        : fmtTime(target);
      this.showHud(`Preview skipped → ${label}`);
    }

    scheduleNextSkip({ allowImmediate = false } = {}) {
      this.cancelSkipSchedule();
      if (this.destroyed || !this.els || !this.els.video) return;
      const v = this.els.video;
      if (v.paused || v.seeking || v.ended) return;
      if (typeof v.readyState === 'number' && v.readyState < 3) return;
      const cur = this.getVirtualVideoTime();
      const dur = Number.isFinite(v.duration) && v.duration > 0 ? v.duration : 0;

      const candidates = [];
      for (const seg of this.draftSkipSegments) {
        if (!Number.isFinite(seg.start_time) || !Number.isFinite(seg.end_time) || seg.end_time <= seg.start_time) continue;
        if (cur < seg.start_time || (allowImmediate && cur < seg.end_time - 0.01)) {
          candidates.push({ isDraft: true, seg, start_time: seg.start_time, key: '' });
        }
      }
      if (!this.isTransitioning && (!this.els.autoNextCard || this.els.autoNextCard.hidden)) {
        for (const seg of this.skipSegments) {
          if (dur > 0 && seg.start_time >= dur) continue;
          if (this.resolveSegmentAction(seg) !== 'auto') continue;
          if (this.overlapsAnyDraft(seg, 3)) continue;
          const key = `${seg.skip_id || seg.type}:${seg.start_time}`;
          if (this.autoSkippedIds.has(key)) continue;
          if (cur < seg.start_time || (allowImmediate && cur < seg.end_time - 0.5)) {
            candidates.push({ isDraft: false, seg, start_time: seg.start_time, key });
          }
        }
      }
      if (!candidates.length) return;
      candidates.sort((a, b) => (a.start_time !== b.start_time ? a.start_time - b.start_time : (a.isDraft ? -1 : 1)));
      const cand = candidates[0];

      const fireCandidate = () => {
        if (cand.isDraft) {
          this.executeDraftSkip(cand.seg);
        } else {
          this.activeSkip = cand.seg;
          this.autoSkippedIds.add(cand.key);
          this.triggerSkip(true);
        }
        this.scheduleNextSkip();
      };

      const timeUntil = cand.start_time - cur;
      if (timeUntil <= DRAFT_SKIP_BUFFER) {
        fireCandidate();
        return;
      }
      const rate = (Number.isFinite(v.playbackRate) && v.playbackRate > 0) ? v.playbackRate : 1;
      const delayMs = (timeUntil / rate) * 1000;
      if (delayMs > 300) {
        this._skipTimeout = setTimeout(() => {
          this._skipTimeout = null;
          this.scheduleNextSkip({ allowImmediate: true });
        }, Math.max(0, delayMs - 150));
      } else {
        const getNow = () => ((typeof performance !== 'undefined' && performance.now) ? performance.now() : Date.now());
        const startPerf = getNow();
        this._skipInterval = setInterval(() => {
          if (this.destroyed || v.paused || v.seeking || v.ended || (typeof v.readyState === 'number' && v.readyState < 3)) {
            this.cancelSkipSchedule();
            return;
          }
          const elapsedMs = getNow() - startPerf;
          const vt = this.getVirtualVideoTime();
          if (elapsedMs + DRAFT_SKIP_BUFFER * 1000 >= delayMs || vt + DRAFT_SKIP_BUFFER >= cand.start_time) {
            fireCandidate();
          }
        }, 4);
      }
    }

    scheduleDraftSkip(opts) {
      this.scheduleNextSkip(opts);
    }

    previewDraftSkip({ index = null, ctrlKey = false, shiftKey = false, skipToEnd = false } = {}) {
      const v = this.els && this.els.video;
      let seg = null;
      if (Number.isInteger(index) && index >= 0 && index < this.draftSkipSegments.length) {
        seg = this.draftSkipSegments[index];
      } else {
        for (let i = this.draftSkipSegments.length - 1; i >= 0; i--) {
          const d = this.draftSkipSegments[i];
          if (Number.isFinite(d.start_time) && Number.isFinite(d.end_time) && d.end_time > d.start_time) {
            seg = d;
            break;
          }
        }
      }
      if (!v || !seg || !Number.isFinite(seg.start_time) || !Number.isFinite(seg.end_time) || seg.end_time <= seg.start_time) {
        return false;
      }
      let target;
      if (typeof window !== 'undefined' && window.AniSkipClient && typeof window.AniSkipClient.getPreviewSeekTime === 'function') {
        target = window.AniSkipClient.getPreviewSeekTime(seg.start_time, seg.end_time, {
          playbackRate: v.playbackRate || 1,
          ctrlKey,
          shiftKey,
          skipToEnd,
        });
      } else {
        let lead = 2;
        if (ctrlKey) lead = 0.5;
        if (shiftKey) lead = 0.25;
        const rate = (Number.isFinite(v.playbackRate) && v.playbackRate > 0) ? v.playbackRate : 1;
        target = (skipToEnd || seg.start_time <= 0.001) ? Math.max(0, seg.end_time) : Math.max(0, seg.start_time - lead * rate);
      }
      const dur = Number.isFinite(v.duration) && v.duration > 0 ? v.duration : 0;
      if (dur > 0) {
        target = Math.max(0, Math.min(dur > 1 ? dur - 0.001 : dur, target));
      }
      this.cancelSkipSchedule();
      this._draftVirtualAnchor = null;
      this.userSeeked = true;
      v.currentTime = target;
      this.updateTimeUI();
      if (skipToEnd) {
        return true;
      }
      if (v.paused) {
        const p = v.play();
        if (p && typeof p.catch === 'function') p.catch(() => {});
      }
      if (seg.start_time <= 0.001) {
        const label = (typeof window !== 'undefined' && window.AniSkipClient && window.AniSkipClient.formatTimestamp)
          ? window.AniSkipClient.formatTimestamp(target, true)
          : fmtTime(target);
        this.showHud(`Preview skipped → ${label}`);
      } else if (!v.seeking && !v.paused) {
        this.syncDraftVirtualAnchor();
        this.scheduleNextSkip();
      }
      return true;
    }

    inspectDraftSkip(index = null) {
      const v = this.els && this.els.video;
      const seg = (Number.isInteger(index) && index >= 0 && index < this.draftSkipSegments.length)
        ? this.draftSkipSegments[index]
        : this.draftSkipSegments[this.draftSkipSegments.length - 1];
      if (!v || !seg || !Number.isFinite(seg.start_time)) return false;
      this.cancelSkipSchedule();
      this._draftVirtualAnchor = null;
      this.userSeeked = true;
      const dur = Number.isFinite(v.duration) && v.duration > 0 ? v.duration : 0;
      const target = dur > 0 ? Math.min(dur, seg.start_time + 0.0001) : seg.start_time + 0.0001;
      v.currentTime = target;
      this.updateTimeUI();
      return true;
    }

    stepFrame(dir) {
      const v = this.els && this.els.video;
      if (!v || !Number.isFinite(v.duration) || v.duration <= 0) return;
      if (!v.paused) v.pause();
      this.userSeeked = true;
      const next = Math.max(0, Math.min(v.duration, (v.currentTime || 0) + (dir < 0 ? -FRAME_STEP_SEC : FRAME_STEP_SEC)));
      v.currentTime = Math.round(next * 1000) / 1000;
      this.updateTimeUI();
      const label = (typeof window !== 'undefined' && window.AniSkipClient && window.AniSkipClient.formatTimestamp)
        ? window.AniSkipClient.formatTimestamp(v.currentTime, true)
        : fmtTime(v.currentTime);
      this.showHud(label);
    }

    setAutoSkip(enabled) {
      this.opts.autoSkip = Boolean(enabled);
      if (this.aniskipSettings) {
        this.aniskipSettings = Object.assign({}, this.aniskipSettings, { autoSkip: this.opts.autoSkip });
      }
      if (this.opts.autoSkip) {
        this.updateSkipButton();
        this.scheduleNextSkip();
      } else {
        this.cancelSkipSchedule();
      }
      this.showPill(`Auto-Skip: ${this.opts.autoSkip ? 'On' : 'Off'}`);
    }

    setAniSkipSettings(settings) {
      this.aniskipSettings = settings ? Object.assign({}, settings) : null;
      if (settings && typeof settings.autoSkip === 'boolean') {
        this.opts.autoSkip = settings.autoSkip;
      }
      this.syncSubmitButtonVisibility();
      this.renderSkipMarkers();
      this.updateSkipButton();
      this.scheduleNextSkip();
      this.refreshSkipVoteStates();
    }

    setCanSubmitSkip(canSubmit) {
      this._canSubmitSkip = Boolean(canSubmit);
      this.syncSubmitButtonVisibility();
    }

    setSkipEditorState({ editorOpen = false } = {}) {
      this._skipEditorOpen = Boolean(editorOpen);
      this.syncSubmitButtonVisibility();
    }

    syncSubmitButtonVisibility() {
      if (!this.els || !this.els.skipSubmitBtn) return;
      const hasPref = Boolean(this.aniskipSettings && this.aniskipSettings.showSubmitButton);
      const show = Boolean(this._canSubmitSkip && (this._skipEditorOpen || hasPref));
      this.els.skipSubmitBtn.hidden = !show;
      this.els.skipSubmitBtn.classList.toggle('is-active', this._skipEditorOpen);
      this.els.skipSubmitBtn.setAttribute('aria-pressed', String(this._skipEditorOpen));
    }

    resolveSegmentAction(seg) {
      if (typeof window !== 'undefined' && window.AniSkipClient && typeof window.AniSkipClient.resolveSegmentAction === 'function') {
        return window.AniSkipClient.resolveSegmentAction(seg, this.aniskipSettings || { autoSkip: this.opts.autoSkip });
      }
      const cats = this.aniskipSettings && this.aniskipSettings.categories;
      const normType = String((seg && seg.type) || 'op').toLowerCase().trim();
      const mode = cats && cats[normType];
      if (mode === 'off') return 'off';
      if (!this.opts.autoSkip) return 'manual';
      if (mode === 'manual' || mode === 'auto') return mode;
      return (normType === 'mixed-op' || normType === 'mixed-ed') ? 'manual' : 'auto';
    }

    getSkipVote(skipId) {
      if (!skipId) return '';
      if (typeof this.opts.getSkipVote === 'function') {
        return this.opts.getSkipVote(skipId) || '';
      }
      return (this.aniskipSettings && this.aniskipSettings.votes && this.aniskipSettings.votes[String(skipId).toLowerCase()]) || '';
    }

    refreshSkipVoteStates() {
      if (!this.els) return;
      const applyPair = (seg, upBtn, downBtn) => {
        if (!upBtn || !downBtn) return;
        const vote = seg && seg.skip_id ? this.getSkipVote(seg.skip_id) : '';
        const up = vote === 'upvote';
        const down = vote === 'downvote';
        upBtn.classList.toggle('is-voted', up);
        upBtn.setAttribute('aria-pressed', String(up));
        upBtn.innerHTML = up ? ICONS.thumbUpFill : ICONS.thumbUp;
        downBtn.classList.toggle('is-voted', down);
        downBtn.setAttribute('aria-pressed', String(down));
        downBtn.innerHTML = down ? ICONS.thumbDownFill : ICONS.thumbDown;
      };
      applyPair(this.activeSkip, this.els.skipUpBtn, this.els.skipDownBtn);
      applyPair(this._lastSkippedInfo ? this._lastSkippedInfo.segment : null, this.els.skipToastUpBtn, this.els.skipToastDownBtn);
    }

    setAutoNext(enabled) {
      this.autoNextEnabled = Boolean(enabled);
      if (!this.autoNextEnabled) {
        this.cancelAutoNext();
      } else {
        this.autoNextCancelled = false;
        this.updateEndAutoNext();
      }
    }

    stopEndCountdownRaf() {
      if (this.endCountdownRaf && typeof cancelAnimationFrame === 'function') {
        cancelAnimationFrame(this.endCountdownRaf);
      }
      this.endCountdownRaf = null;
    }

    clearEofFallback() {
      clearTimeout(this.eofFallbackTimer);
      this.eofFallbackTimer = null;
    }

    isNearEOF(thresholdSec = 1.2) {
      const v = this.els && this.els.video;
      if (!this.sourceHasPlayed || !v || !Number.isFinite(v.duration) || v.duration < 20) return false;
      return (v.duration - (v.currentTime || 0)) <= thresholdSec;
    }

    armEofFallback(delayMs = 800) {
      if (this.eofFallbackTimer || this.episodeEndedHandled || this.destroyed) return;
      this.eofFallbackTimer = setTimeout(() => {
        this.eofFallbackTimer = null;
        if (this.destroyed || this.episodeEndedHandled || !this.els || !this.els.video) return;
        const v = this.els.video;
        if (v.ended || (this.isNearEOF(1.2) && (!v.paused || this.endCountdownActive))) {
          this.handleVideoEnded();
        }
      }, delayMs);
    }

    handleVideoEnded() {
      if (this.destroyed || this.isTransitioning || this.episodeEndedHandled || !this.els || !this.els.video) return;
      this.episodeEndedHandled = true;
      this.clearEofFallback();
      this.clearStallTimer();
      this.stopEndCountdownRaf();
      const v = this.els.video;
      this.els.root.classList.add('is-paused');
      this.clearIdle();
      this.releaseWakeLock();
      if ('mediaSession' in navigator) navigator.mediaSession.playbackState = 'paused';
      const shownMs = this.endCountdownShownAt > 0 ? (Date.now() - this.endCountdownShownAt) : 0;
      const wasCancelled = Boolean(this.autoNextCancelled);
      const inNativeFs = Boolean(this.nativeFullscreen || v.webkitDisplayingFullscreen);
      if (this.endCountdownActive) {
        this.endCountdownActive = false;
        this.endCountdownShownAt = 0;
        if (this.els && this.els.autoNextCard) this.els.autoNextCard.hidden = true;
      }
      if (this.opts.onProgress && v.duration > 0) {
        this.lastProgressSaved = Date.now();
        this.opts.onProgress(v.duration, v.duration, { force: true, ended: true });
      }
      if (this.opts.onEnded) {
        this.opts.onEnded({
          cancelled: wasCancelled,
          countdownShownMs: shownMs,
          inNativeFullscreen: inNativeFs,
        });
      }
    }

    startEndCountdownRaf(windowSec) {
      if (this.endCountdownRaf || typeof requestAnimationFrame !== 'function') return;
      const tick = () => {
        this.endCountdownRaf = null;
        if (this.destroyed || !this.endCountdownActive || !this.els || !this.els.video || this.autoNextTimer) return;
        const v = this.els.video;
        const inNativeFs = Boolean(this.nativeFullscreen || v.webkitDisplayingFullscreen);
        if (inNativeFs || !this.autoNextEnabled || !this.hasNextEpisode || this.autoNextCancelled || v.ended || this.isTransitioning) {
          this.endCountdownActive = false;
          this.endCountdownShownAt = 0;
          if (this.els.autoNextCard) this.els.autoNextCard.hidden = true;
          return;
        }
        const rem = Math.max(0, v.duration - (v.currentTime || 0));
        if (rem > windowSec + 1.5) {
          this.endCountdownActive = false;
          this.endCountdownShownAt = 0;
          if (this.els.autoNextCard) this.els.autoNextCard.hidden = true;
          return;
        }
        const frac = Math.max(0, Math.min(1, rem / windowSec));
        this.els.autoNextSec.textContent = String(Math.max(1, Math.ceil(rem)));
        this.els.autoNextFill.style.transform = `scaleX(${frac.toFixed(4)})`;
        if (rem <= 0.12 && !v.paused) {
          this.armEofFallback(700);
        }
        if (v.paused) return;
        this.endCountdownRaf = requestAnimationFrame(tick);
      };
      this.endCountdownRaf = requestAnimationFrame(tick);
    }

    updateEndAutoNext() {
      if (this.destroyed || this.isTransitioning || !this.els || !this.els.video || this.autoNextTimer) return;
      const v = this.els.video;
      const canShow = Boolean(
        this.autoNextEnabled &&
        this.hasNextEpisode &&
        this.nextEpInfo &&
        !this.autoNextCancelled &&
        Number.isFinite(v.duration) &&
        v.duration >= 20,
      );
      if (!canShow) {
        if (this.endCountdownActive) {
          this.stopEndCountdownRaf();
          this.clearEofFallback();
          this.endCountdownActive = false;
          this.endCountdownShownAt = 0;
          if (this.els.autoNextCard) this.els.autoNextCard.hidden = true;
        }
        return;
      }

      const rem = Math.max(0, v.duration - (v.currentTime || 0));
      const windowSec = Math.min(this.autoNextWindowSec, Math.max(3, Math.floor(v.duration * 0.25)));
      if (rem <= Math.max(20, windowSec + 12) && !this.autoNextPrefetched) {
        this.autoNextPrefetched = true;
        if (this.opts.onPrefetchNext) {
          try { this.opts.onPrefetchNext(this.nextEpInfo); } catch { /* ignore */ }
        }
      }

      if (rem <= 0.12 && !v.paused && !v.ended) {
        this.armEofFallback(700);
      }

      const inNativeFs = Boolean(this.nativeFullscreen || v.webkitDisplayingFullscreen);
      if (!inNativeFs && rem <= windowSec && rem > 0.05 && !v.ended) {
        if (!this.endCountdownActive) {
          this.endCountdownActive = true;
          this.endCountdownShownAt = Date.now();
          if (this.els.skipWrap) this.els.skipWrap.hidden = true;
          else if (this.els.skipCta) this.els.skipCta.hidden = true;
          const sub = formatEpisodeSubtitle(this.nextEpInfo.number, this.nextEpInfo.title, this.headerInfo.title);
          this.els.autoNextTitle.textContent = sub || `Episode ${this.nextEpInfo.number}`;
          this.els.autoNextFill.style.transition = 'none';
          this.els.autoNextFill.style.width = '100%';
          this.els.autoNextCard.hidden = false;
        }
        const frac = Math.max(0, Math.min(1, rem / windowSec));
        this.els.autoNextSec.textContent = String(Math.max(1, Math.ceil(rem)));
        this.els.autoNextFill.style.transform = `scaleX(${frac.toFixed(4)})`;
        if (!v.paused) {
          this.startEndCountdownRaf(windowSec);
        }
      } else if (this.endCountdownActive && (inNativeFs || rem > windowSec + 1.5)) {
        this.stopEndCountdownRaf();
        this.clearEofFallback();
        this.endCountdownActive = false;
        this.endCountdownShownAt = 0;
        if (this.els.autoNextCard) this.els.autoNextCard.hidden = true;
      }
    }

    showAutoNext(nextEp, seconds = 5) {
      if (!nextEp || this.destroyed) return;
      this.cancelAutoNext();
      this.clearIdle();
      if (this.els.skipWrap) this.els.skipWrap.hidden = true;
      else if (this.els.skipCta) this.els.skipCta.hidden = true;
      const sub = formatEpisodeSubtitle(nextEp.number, nextEp.title, this.headerInfo.title);
      this.els.autoNextTitle.textContent = sub || `Episode ${nextEp.number}`;
      this.els.autoNextSec.textContent = String(seconds);
      const reduced = window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches;
      this.els.autoNextFill.style.transition = 'none';
      this.els.autoNextFill.style.width = '100%';
      this.els.autoNextFill.style.transform = 'scaleX(1)';
      this.els.autoNextCard.hidden = false;
      if (!reduced) {
        void this.els.autoNextFill.offsetWidth;
        this.els.autoNextFill.style.transition = `transform ${seconds}s linear`;
        this.els.autoNextFill.style.transform = 'scaleX(0)';
      }
      let rem = seconds;
      this.autoNextInterval = setInterval(() => {
        rem -= 1;
        if (rem >= 0 && !this.destroyed) {
          this.els.autoNextSec.textContent = String(rem);
          if (reduced) {
            this.els.autoNextFill.style.transform = `scaleX(${Math.max(0, rem / seconds).toFixed(4)})`;
          }
        }
      }, 1000);
      this.autoNextTimer = setTimeout(() => {
        this.cancelAutoNext();
        if (!this.destroyed && this.opts.onNextEpisode) this.opts.onNextEpisode();
      }, seconds * 1000);
    }

    cancelAutoNext(opts = {}) {
      clearTimeout(this.autoNextTimer);
      clearInterval(this.autoNextInterval);
      this.stopEndCountdownRaf();
      this.clearEofFallback();
      this.autoNextTimer = null;
      this.autoNextInterval = null;
      this.endCountdownActive = false;
      this.endCountdownShownAt = 0;
      if (opts && opts.userCancelled) {
        this.autoNextCancelled = true;
      }
      if (this.els && this.els.autoNextCard) this.els.autoNextCard.hidden = true;
    }

    renderSkipMarkers() {
      if (this.destroyed || !this.els) return;
      const dur = this.els.video.duration || 0;
      const showMarkers = !this.aniskipSettings || this.aniskipSettings.showMarkers !== false;
      const typeCls = (rawType) => {
        const norm = String(rawType || '').toLowerCase().trim();
        return norm === 'mixed-ed' ? 'is-mixed-ed'
          : norm === 'ed' || norm === 'outro' || norm === 'ending' ? 'is-ed'
            : norm === 'recap' ? 'is-recap'
              : norm === 'mixed-op' ? 'is-mixed-op'
                : 'is-op';
      };
      const parts = [];
      if (dur > 0 && showMarkers && this.skipSegments.length) {
        for (const seg of this.skipSegments) {
          if (this.resolveSegmentAction(seg) === 'off') continue;
          const left = Math.max(0, Math.min(100, (seg.start_time / dur) * 100));
          const width = Math.max(0.4, Math.min(100 - left, ((seg.end_time - seg.start_time) / dur) * 100));
          const norm = String(seg.type || '').toLowerCase().trim();
          const cls = typeCls(norm);
          const title = norm === 'mixed-ed' ? 'Mixed Ending'
            : norm === 'mixed-op' ? 'Mixed Intro'
              : formatSkipType(seg.type);
          parts.push(`<span class="scrub-marker ${cls}" style="left:${left}%;width:${width}%" title="${escHtml(title)}"></span>`);
        }
      }
      if (dur > 0 && this.draftSkipSegments.length) {
        for (const draft of this.draftSkipSegments) {
          if (!Number.isFinite(draft.start_time)) continue;
          const left = Math.max(0, Math.min(100, (draft.start_time / dur) * 100));
          const cls = typeCls(draft.type);
          if (Number.isFinite(draft.end_time) && draft.end_time > draft.start_time) {
            const width = Math.max(0.4, Math.min(100 - left, ((draft.end_time - draft.start_time) / dur) * 100));
            parts.push(`<span class="scrub-marker is-draft ${cls}" style="left:${left}%;width:${width}%" title="${escHtml(`Draft ${formatSkipType(draft.type)}`)}"></span>`);
          } else {
            parts.push(`<span class="scrub-marker is-draft is-draft-point ${cls}" style="left:${left}%" title="${escHtml(`Draft ${formatSkipType(draft.type)} start`)}"></span>`);
          }
        }
      }
      this.els.scrubMarkers.innerHTML = parts.join('');
    }

    hideSkipToast() {
      clearTimeout(this.skipToastTimer);
      this.skipToastTimer = null;
      this._skipToastWaitingForPlay = false;
      this._skipToastPostSeekTime = 0;
      this._skipToastHovering = false;
      this._lastSkippedInfo = null;
      if (this.els && this.els.skipToast) this.els.skipToast.hidden = true;
    }

    armSkipToastTimer(delayMs = 6500) {
      clearTimeout(this.skipToastTimer);
      this.skipToastTimer = setTimeout(() => {
        this.hideSkipToast();
      }, delayMs);
    }

    pauseSkipToastTimer() {
      clearTimeout(this.skipToastTimer);
      this.skipToastTimer = null;
      if (this.els && this.els.skipToast && !this.els.skipToast.hidden) {
        this._skipToastWaitingForPlay = true;
      }
    }

    syncSkipToastTimer(delayMs = 6500) {
      if (!this.els || !this.els.skipToast || this.els.skipToast.hidden || this._skipToastHovering) {
        return;
      }
      const v = this.els.video;
      if (!v || v.paused || v.seeking || (typeof v.readyState === 'number' && v.readyState < 3)) {
        this.pauseSkipToastTimer();
        return;
      }
      const shouldArm = this._skipToastWaitingForPlay || !this.skipToastTimer;
      this._skipToastWaitingForPlay = false;
      if (shouldArm) {
        this.armSkipToastTimer(delayMs);
      }
    }

    undoLastSkip() {
      if (!this._lastSkippedInfo || !this.els || !this.els.video) return;
      const { preTime, key } = this._lastSkippedInfo;
      if (key) this.autoSkippedIds.add(key);
      this.userSeeked = true;
      this.els.video.currentTime = Math.max(0, preTime);
      this.hideSkipToast();
      this.updateSkipButton();
      this.showHud('Undo skip');
    }

    skipOverlayLabel(seg) {
      if (typeof window !== 'undefined' && window.AniSkipClient && typeof window.AniSkipClient.getTypeMeta === 'function') {
        return window.AniSkipClient.getTypeMeta(seg && seg.type).skipLabel;
      }
      const norm = String((seg && seg.type) || '').toLowerCase().trim();
      if (norm === 'mixed-op') return 'Skip Mixed Intro';
      if (norm === 'mixed-ed') return 'Skip Mixed Ending';
      const kind = formatSkipType(norm);
      return kind === 'Ending' ? 'Skip Ending' : kind === 'Recap' ? 'Skip Recap' : 'Skip Intro';
    }

    setSkipOverlayHidden(isHidden) {
      if (!this.els) return;
      if (this.els.skipWrap) this.els.skipWrap.hidden = isHidden;
      if (this.els.skipCta) this.els.skipCta.hidden = isHidden;
    }

    updateSkipButton() {
      if (this.destroyed || this.isTransitioning || !this.els) return;
      if (!this.els.autoNextCard.hidden) {
        this.activeSkip = null;
        this.setSkipOverlayHidden(true);
        return;
      }
      const v = this.els.video;
      const t = v.currentTime;
      const dur = Number.isFinite(v.duration) && v.duration > 0 ? v.duration : 0;
      const hit = this.skipSegments.find((s) => {
        if (dur > 0 && s.start_time >= dur) return false;
        if (this.resolveSegmentAction(s) === 'off') return false;
        return t >= s.start_time && t < s.end_time - 0.5;
      });
      if (!hit) {
        this.activeSkip = null;
        this.setSkipOverlayHidden(true);
        return;
      }
      this.activeSkip = hit;
      const label = this.skipOverlayLabel(hit);
      this.els.skipLabel.textContent = label;
      const showVotes = Boolean(
        hit.skip_id &&
        (!this.aniskipSettings || this.aniskipSettings.showVoteOnOverlay !== false),
      );
      if (this.els.skipVotes) this.els.skipVotes.hidden = !showVotes;
      this.refreshSkipVoteStates();
      this.setSkipOverlayHidden(false);

      const key = `${hit.skip_id || hit.type}:${hit.start_time}`;
      if (!this.overlapsAnyDraft(hit, 3) && this.resolveSegmentAction(hit) === 'auto' && !this.autoSkippedIds.has(key)) {
        this.autoSkippedIds.add(key);
        this.triggerSkip(true);
      }
    }

    triggerSkip(isAuto = false) {
      if (!this.activeSkip) return;
      const seg = this.activeSkip;
      const key = `${seg.skip_id || seg.type}:${seg.start_time}`;
      const labelText = this.els.skipLabel ? this.els.skipLabel.textContent : this.skipOverlayLabel(seg);
      this.activeSkip = null;
      this.userSeeked = true;
      const v = this.els.video;
      const preTime = Number.isFinite(v.currentTime) ? v.currentTime : 0;
      const target = Number.isFinite(v.duration) && v.duration > 1 && seg.end_time >= v.duration
        ? Math.max(0, v.duration - 0.001)
        : Math.max(0, seg.end_time);
      v.currentTime = target;
      this.setSkipOverlayHidden(true);

      const savedSec = Math.max(0, target - preTime);
      if (typeof this.opts.onSkipEvent === 'function') {
        this.opts.onSkipEvent({ segment: seg, isAuto: Boolean(isAuto), savedSec });
      }

      const showUndo = !this.aniskipSettings || this.aniskipSettings.showUndoToast !== false;
      if (showUndo && this.els.skipToast) {
        this._lastSkippedInfo = { segment: seg, preTime, key };
        if (this.els.skipToastLabel) {
          this.els.skipToastLabel.textContent = labelText.replace(/^Skip\s+/i, 'Skipped ');
        }
        const canVote = Boolean(seg.skip_id);
        if (this.els.skipToastVotes) this.els.skipToastVotes.hidden = !canVote;
        this.refreshSkipVoteStates();
        this.els.skipToast.hidden = false;
        clearTimeout(this.skipToastTimer);
        this.skipToastTimer = null;
        this._skipToastWaitingForPlay = true;
        this._skipToastPostSeekTime = target;
        this._skipToastHovering = false;
      } else {
        this.showHud(labelText);
      }
    }

    togglePlay() {
      const v = this.els.video;
      if (v.paused) {
        v.play().catch(() => {});
      } else {
        v.pause();
      }
    }

    seekBy(delta, silentHud = false) {
      const v = this.els.video;
      if (!Number.isFinite(v.duration) || v.duration <= 0) return;
      this.userSeeked = true;
      v.currentTime = Math.max(0, Math.min(v.duration, v.currentTime + delta));
      this.updateTimeUI();
      this.syncMediaSessionPosition();
      if (!silentHud) this.showHud(delta > 0 ? `+${delta}s` : `${delta}s`);
    }

    showSeekRipple(side, totalSec) {
      const el = side === 'left' ? this.els.rippleLeft : this.els.rippleRight;
      const other = side === 'left' ? this.els.rippleRight : this.els.rippleLeft;
      other.hidden = true;
      el.textContent = totalSec < 0 ? `-${Math.abs(totalSec)}s` : `+${totalSec}s`;
      el.hidden = false;
      el.classList.remove('is-pop');
      void el.offsetWidth;
      el.classList.add('is-pop');
      clearTimeout(this.rippleTimer);
      this.rippleTimer = setTimeout(() => {
        if (!this.destroyed && this.els) el.hidden = true;
        this.seekBurstSec = 0;
      }, 650);
    }

    seekToFraction(frac) {
      const v = this.els.video;
      if (!Number.isFinite(v.duration) || v.duration <= 0) return;
      this.userSeeked = true;
      v.currentTime = Math.max(0, Math.min(v.duration, v.duration * frac));
      this.updateTimeUI();
      this.showHud(fmtTime(v.currentTime));
    }

    setVolumeDelta(delta) {
      const v = this.els.video;
      const next = Math.max(0, Math.min(1, Math.round((v.volume + delta) * 100) / 100));
      v.volume = next;
      v.muted = next === 0;
      this.els.volSlider.value = String(next);
      localStorage.setItem('ani_web_volume', String(next));
      this.updateVolumeIcon();
      this.showHud(`Volume ${Math.round(next * 100)}%`);
    }

    toggleMute() {
      const v = this.els.video;
      if (v.muted) {
        v.muted = false;
        if (v.volume === 0) {
          v.volume = 0.5;
          localStorage.setItem('ani_web_volume', '0.5');
        }
      } else {
        v.muted = true;
      }
      this.updateVolumeIcon();
      this.showHud(v.muted ? 'Muted' : `Volume ${Math.round(v.volume * 100)}%`);
    }

    stepSpeed(dir) {
      const cur = this.els.video.playbackRate;
      let idx = SPEED_STEPS.findIndex((s) => Math.abs(s - cur) < 0.05);
      if (idx < 0) idx = 2;
      const nextIdx = Math.max(0, Math.min(SPEED_STEPS.length - 1, idx + dir));
      this.desiredPlaybackRate = SPEED_STEPS[nextIdx];
      this.els.video.playbackRate = this.desiredPlaybackRate;
      this.syncMediaSessionPosition();
      if (this.menuView === 'speed' || this.menuView === 'main') this.renderMenu();
      this.showHud(`${this.desiredPlaybackRate}x`);
    }

    async toggleFullscreen() {
      const root = this.els.root;
      const v = this.els.video;
      const fsEl = document.fullscreenElement || document.webkitFullscreenElement;
      if (fsEl) {
        try {
          if (document.exitFullscreen) await document.exitFullscreen();
          else if (document.webkitExitFullscreen) document.webkitExitFullscreen();
        } catch {
          // ignore
        }
        this.unlockOrientation();
        return;
      }
      if (v.webkitDisplayingFullscreen && typeof v.webkitExitFullscreen === 'function') {
        try { v.webkitExitFullscreen(); } catch { /* ignore */ }
        return;
      }
      try {
        if (root.requestFullscreen) {
          await root.requestFullscreen();
          this.lockLandscape();
        } else if (root.webkitRequestFullscreen) {
          root.webkitRequestFullscreen();
          this.lockLandscape();
        } else if (typeof v.webkitEnterFullscreen === 'function') {
          v.webkitEnterFullscreen();
        }
      } catch {
        // ignore
      }
    }

    lockLandscape() {
      if (screen.orientation && typeof screen.orientation.lock === 'function') {
        screen.orientation.lock('landscape').catch(() => {});
      }
    }

    unlockOrientation() {
      if (screen.orientation && typeof screen.orientation.unlock === 'function') {
        try { screen.orientation.unlock(); } catch { /* ignore */ }
      }
    }

    updateFullscreenIcon() {
      if (this.destroyed || !this.els) return;
      const isFs = Boolean(
        document.fullscreenElement ||
        document.webkitFullscreenElement ||
        this.els.video.webkitDisplayingFullscreen,
      );
      this.els.fsBtn.innerHTML = isFs ? ICONS.fsExit : ICONS.fsEnter;
      this.els.fsBtn.setAttribute('aria-label', isFs ? 'Exit fullscreen' : 'Enter fullscreen');
    }

    setMediaMetadata({ title, artist, album = 'ani-web', artworkUrl }) {
      if (!('mediaSession' in navigator) || typeof MediaMetadata === 'undefined') return;
      try {
        navigator.mediaSession.metadata = new MediaMetadata({
          title: title || 'ani-web',
          artist: artist || 'ani-web',
          album,
          artwork: artworkUrl ? [{ src: artworkUrl }] : [],
        });
      } catch {
        // ignore
      }
    }

    setEpisodeNavState({ hasPrev = true, hasNext = true, nextReason = '', nextEp = null } = {}) {
      if (this.destroyed || !this.els) return;
      this.hasPrevEpisode = Boolean(hasPrev);
      this.hasNextEpisode = Boolean(hasNext);
      const prevNextNum = this.nextEpInfo ? String(this.nextEpInfo.number) : '';
      const newNextNum = (this.hasNextEpisode && nextEp) ? String(nextEp.number) : '';
      if (prevNextNum !== newNextNum) {
        this.autoNextPrefetched = false;
      }
      this.nextEpInfo = (this.hasNextEpisode && nextEp) ? nextEp : null;
      if (this.els.prevBtn) {
        this.els.prevBtn.disabled = !this.hasPrevEpisode;
        this.els.prevBtn.setAttribute('aria-disabled', String(!this.hasPrevEpisode));
      }
      if (this.els.nextBtn) {
        this.els.nextBtn.disabled = !this.hasNextEpisode;
        this.els.nextBtn.setAttribute('aria-disabled', String(!this.hasNextEpisode));
        this.els.nextBtn.title = (!this.hasNextEpisode && nextReason) ? nextReason : 'Next episode';
      }
      this.bindMediaSessionHandlers();
      this.updateEndAutoNext();
    }

    bindMediaSessionHandlers() {
      if (!('mediaSession' in navigator)) return;
      const actions = [
        ['play', () => this.els.video.play().catch(() => {})],
        ['pause', () => this.els.video.pause()],
        ['seekbackward', (d) => this.seekBy(-((d && d.seekOffset) || 10), true)],
        ['seekforward', (d) => this.seekBy((d && d.seekOffset) || 10, true)],
        ['previoustrack', (this.hasPrevEpisode && this.opts.onPrevEpisode) ? () => this.opts.onPrevEpisode() : null],
        ['nexttrack', (this.hasNextEpisode && this.opts.onNextEpisode) ? () => this.opts.onNextEpisode() : null],
      ];
      for (const [act, fn] of actions) {
        try { navigator.mediaSession.setActionHandler(act, fn); } catch { /* ignore */ }
      }
    }

    syncMediaSessionPosition() {
      if (!('mediaSession' in navigator) || typeof navigator.mediaSession.setPositionState !== 'function') return;
      const v = this.els.video;
      if (!Number.isFinite(v.duration) || v.duration <= 0) return;
      try {
        navigator.mediaSession.setPositionState({
          duration: v.duration,
          playbackRate: v.playbackRate || 1,
          position: Math.max(0, Math.min(v.currentTime || 0, v.duration)),
        });
      } catch {
        // ignore
      }
    }

    async acquireWakeLock() {
      if (this.destroyed || this.wakeLock || !('wakeLock' in navigator)) return;
      if (document.visibilityState !== 'visible') return;
      try {
        const sentinel = await navigator.wakeLock.request('screen');
        if (this.destroyed || this.els.video.paused) {
          sentinel.release().catch(() => {});
          return;
        }
        this.wakeLock = sentinel;
        sentinel.addEventListener('release', () => {
          if (this.wakeLock === sentinel) this.wakeLock = null;
        }, { once: true });
      } catch {
        // ignore
      }
    }

    releaseWakeLock() {
      if (!this.wakeLock) return;
      const s = this.wakeLock;
      this.wakeLock = null;
      s.release().catch(() => {});
    }

    togglePiP() {
      const v = this.els && this.els.video;
      if (!v) return;
      if (document.pictureInPictureEnabled && typeof v.requestPictureInPicture === 'function') {
        if (document.pictureInPictureElement) {
          document.exitPictureInPicture().catch(() => {});
        } else {
          v.requestPictureInPicture().catch(() => {});
        }
        return;
      }
      if (typeof v.webkitSetPresentationMode === 'function') {
        const nextMode = v.webkitPresentationMode === 'picture-in-picture' ? 'inline' : 'picture-in-picture';
        try { v.webkitSetPresentationMode(nextMode); } catch { /* ignore */ }
      }
    }

    takeScreenshot() {
      const v = this.els.video;
      if (!v.videoWidth || !v.videoHeight) return false;
      try {
        const canvas = document.createElement('canvas');
        canvas.width = v.videoWidth;
        canvas.height = v.videoHeight;
        canvas.getContext('2d').drawImage(v, 0, 0, canvas.width, canvas.height);
        const a = document.createElement('a');
        a.href = canvas.toDataURL('image/png');
        a.download = `ani-web-frame-${Math.floor(v.currentTime)}s.png`;
        a.click();
        return true;
      } catch {
        return false;
      }
    }

    updateVolumeIcon() {
      if (this.destroyed || !this.els) return;
      const v = this.els.video;
      const pct = v.muted ? 0 : Math.round((v.volume || 0) * 100);
      this.els.volSlider.value = String(v.muted ? 0 : (v.volume ?? 1));
      this.els.volSlider.style.setProperty('--vol-pct', `${pct}%`);
      const isMuted = v.muted || v.volume === 0;
      this.els.muteBtn.setAttribute('aria-label', isMuted ? 'Unmute' : 'Mute');
      this.els.muteBtn.title = isMuted ? 'Unmute (M)' : 'Mute (M)';
      if (isMuted) {
        this.els.muteBtn.innerHTML = ICONS.volMute;
      } else if (v.volume < 0.5) {
        this.els.muteBtn.innerHTML = ICONS.volLow;
      } else {
        this.els.muteBtn.innerHTML = ICONS.volHigh;
      }
    }

    updateTimeUI() {
      if (this.destroyed || !this.els) return;
      const v = this.els.video;
      const cur = v.currentTime || 0;
      const dur = v.duration || 0;
      const pct = dur > 0 ? Math.min(100, (cur / dur) * 100) : 0;
      this.els.scrubPlayed.style.width = `${pct}%`;
      this.els.scrubThumb.style.left = `${pct}%`;
      this.els.scrub.setAttribute('aria-valuenow', String(Math.round(pct)));
      this.els.timeReadout.textContent = `${fmtTime(cur)} / ${fmtTime(dur)}`;
    }

    updateBufferedUI() {
      if (this.destroyed || !this.els) return;
      const v = this.els.video;
      if (!v.duration || !v.buffered.length) return;
      const end = v.buffered.end(v.buffered.length - 1);
      this.els.scrubBuf.style.width = `${Math.min(100, (end / v.duration) * 100)}%`;
    }

    canAutoHide() {
      if (this.destroyed || !this.els) return false;
      const v = this.els.video;
      return Boolean(
        !v.paused &&
        !this.isScrubbing &&
        !this.menuView &&
        !this.autoNextTimer &&
        !this.els.root.classList.contains('is-kb-focus'),
      );
    }

    scheduleIdle(delayMs) {
      clearTimeout(this.idleTimer);
      if (!this.canAutoHide()) return;
      this.idleTimer = setTimeout(() => {
        if (this.canAutoHide()) {
          this.els.root.classList.add('is-idle');
        }
      }, delayMs);
    }

    resetIdle() {
      if (this.destroyed || !this.els) return;
      this.els.root.classList.remove('is-idle');
      const delay = this.isHoveringControls ? 4000 : 2400;
      this.scheduleIdle(delay);
    }

    clearIdle() {
      clearTimeout(this.idleTimer);
      if (this.els && this.els.root) {
        this.els.root.classList.remove('is-idle');
      }
    }

    hasOpenMenu() {
      return Boolean(this.menuView);
    }

    openMenu(view) {
      const wasOpen = Boolean(this.menuView);
      this.menuView = view;
      clearTimeout(this.popoverHideTimer);
      this.clearIdle();
      this.els.popoverBackdrop.hidden = false;
      this.els.popover.hidden = false;
      this.renderMenu();
      requestAnimationFrame(() => {
        if (this.destroyed || !this.els || !this.menuView) return;
        this.els.popoverBackdrop.classList.add('is-visible');
        this.els.popover.classList.add('is-visible');
        if (this.lastInputWasKeyboard) {
          const first = this.els.popover.querySelector('button');
          if (first) first.focus();
        }
      });
      if (!wasOpen && this.opts.onMenuOpen) {
        this.opts.onMenuOpen(view);
      }
    }

    closeMenus(opts = {}) {
      const wasOpen = Boolean(this.menuView);
      this.menuView = null;
      clearTimeout(this.popoverHideTimer);
      if (this.els) {
        this.els.popoverBackdrop.classList.remove('is-visible');
        this.els.popover.classList.remove('is-visible');
        this.popoverHideTimer = setTimeout(() => {
          if (!this.destroyed && this.els && !this.menuView) {
            this.els.popoverBackdrop.hidden = true;
            this.els.popover.hidden = true;
          }
        }, 180);
      }
      this.resetIdle();
      if (wasOpen && this.opts.onMenuClose) {
        this.opts.onMenuClose(opts);
      }
    }

    renderMenu() {
      const pop = this.els.popover;
      const curStream = this.sources[this.sourceIndex] || {};
      const serverGroups = this.getServerGroups();
      const activeGroup = serverGroups.find((g) => g.active) || serverGroups[0] || null;
      const hasHlsLevels = Boolean(this.hls && Array.isArray(this.hls.levels) && this.hls.levels.length > 1);
      const isHlsAuto = Boolean(this.hls && (this.hls.autoLevelEnabled !== false && (this.hls.manualLevel === undefined || this.hls.manualLevel < 0)));
      const activeHlsLv = this.hls && this.hls.currentLevel >= 0 ? this.hls.levels[this.hls.currentLevel] : null;
      const hlsLabel = activeHlsLv ? (activeHlsLv.height ? `${activeHlsLv.height}p` : `Level ${this.hls.currentLevel + 1}`) : '';
      const curQuality = hasHlsLevels
        ? (isHlsAuto ? (hlsLabel ? `Auto (${hlsLabel})` : 'Auto') : (hlsLabel || 'Auto'))
        : (curStream.quality || 'Auto');
      const curSub = this.activeSubIdx >= 0 && this.subtitles[this.activeSubIdx]
        ? this.subtitles[this.activeSubIdx].label || 'On'
        : 'Off';
      const curAudio = this.hls && this.hls.audioTracks && this.hls.audioTracks[this.hls.audioTrack]
        ? this.hls.audioTracks[this.hls.audioTrack].name || 'Default'
        : 'Default';

      if (this.menuView === 'main') {
        pop.innerHTML = `
          <div class="pop-list">
            ${serverGroups.length > 1 ? `<button type="button" class="pop-row" data-nav="server"><span>Server</span><span class="pop-val">${escHtml(curStream.server || 'Default')} ${ICONS.chevronRight}</span></button>` : ''}
            <button type="button" class="pop-row" data-nav="quality"><span>Quality</span><span class="pop-val">${escHtml(curQuality)} ${ICONS.chevronRight}</span></button>
            ${this.hls && this.hls.audioTracks && this.hls.audioTracks.length > 1 ? `<button type="button" class="pop-row" data-nav="audio"><span>Audio</span><span class="pop-val">${escHtml(curAudio)} ${ICONS.chevronRight}</span></button>` : ''}
            <button type="button" class="pop-row" data-nav="subtitles"><span>Subtitles</span><span class="pop-val">${escHtml(curSub)} ${ICONS.chevronRight}</span></button>
            <button type="button" class="pop-row" data-nav="substyle"><span>Subtitle Style</span><span class="pop-val">${Math.round(this.subScale * 100)}% ${ICONS.chevronRight}</span></button>
            <button type="button" class="pop-row" data-nav="speed"><span>Speed</span><span class="pop-val">${this.els.video.playbackRate}x ${ICONS.chevronRight}</span></button>
          </div>
        `;
      } else if (this.menuView === 'server') {
        pop.innerHTML = `
          <button type="button" class="pop-back" data-nav="main">${ICONS.chevronLeft}<span>Server</span></button>
          <div class="pop-list">
            ${serverGroups.map((grp) => `
              <button type="button" class="pop-row ${grp.active ? 'is-selected' : ''}" data-server="${grp.indices[0]}">
                <span>${escHtml(grp.name)}</span>
                <span class="pop-check">${grp.active ? ICONS.check : ''}</span>
              </button>
            `).join('')}
          </div>
        `;
      } else if (this.menuView === 'quality') {
        const levels = hasHlsLevels ? this.hls.levels : [];
        const manualLvl = this.hls
          ? (typeof this.hls.manualLevel === 'number' ? this.hls.manualLevel : (this.hls.autoLevelEnabled ? -1 : this.hls.currentLevel))
          : -1;
        let qualityRows = '';
        if (hasHlsLevels) {
          qualityRows = `
            <button type="button" class="pop-row ${manualLvl < 0 ? 'is-selected' : ''}" data-level="-1">
              <span>Auto</span><span class="pop-check">${manualLvl < 0 ? ICONS.check : ''}</span>
            </button>
            ${levels.map((lv, i) => `
              <button type="button" class="pop-row ${i === manualLvl ? 'is-selected' : ''}" data-level="${i}">
                <span>${lv && lv.height ? `${lv.height}p` : `Level ${i + 1}`}</span>
                <span class="pop-check">${i === manualLvl ? ICONS.check : ''}</span>
              </button>
            `).join('')}
          `;
        } else if (activeGroup && activeGroup.indices.length > 1) {
          qualityRows = activeGroup.indices.map((srcIdx) => {
            const st = this.sources[srcIdx] || {};
            const sel = srcIdx === this.sourceIndex;
            return `
              <button type="button" class="pop-row ${sel ? 'is-selected' : ''}" data-quality-source="${srcIdx}">
                <span>${escHtml(st.quality || 'Auto')}</span>
                <span class="pop-check">${sel ? ICONS.check : ''}</span>
              </button>
            `;
          }).join('');
        } else {
          qualityRows = `
            <button type="button" class="pop-row is-selected" data-quality-source="${this.sourceIndex}">
              <span>${escHtml(curStream.quality || 'Auto')}</span>
              <span class="pop-check">${ICONS.check}</span>
            </button>
          `;
        }
        pop.innerHTML = `
          <button type="button" class="pop-back" data-nav="main">${ICONS.chevronLeft}<span>Quality</span></button>
          <div class="pop-list">${qualityRows}</div>
        `;
      } else if (this.menuView === 'audio') {
        const tracks = this.hls && Array.isArray(this.hls.audioTracks) ? this.hls.audioTracks : [];
        const curTrk = this.hls ? this.hls.audioTrack : 0;
        pop.innerHTML = `
          <button type="button" class="pop-back" data-nav="main">${ICONS.chevronLeft}<span>Audio Track</span></button>
          <div class="pop-list">
            ${tracks.map((tr, i) => `
              <button type="button" class="pop-row ${i === curTrk ? 'is-selected' : ''}" data-audio="${i}">
                <span>${escHtml(tr.name || tr.lang || `Track ${i + 1}`)}</span>
                <span class="pop-check">${i === curTrk ? ICONS.check : ''}</span>
              </button>
            `).join('')}
          </div>
        `;
      } else if (this.menuView === 'subtitles') {
        const activeBorrowed = this.activeSubIdx >= 0 && this.subtitles[this.activeSubIdx] && this.subtitles[this.activeSubIdx].borrowed;
        pop.innerHTML = `
          <button type="button" class="pop-back" data-nav="main">${ICONS.chevronLeft}<span>Subtitles</span></button>
          <div class="pop-list">
            <button type="button" class="pop-row ${this.activeSubIdx < 0 ? 'is-selected' : ''}" data-sub="-1">
              <span>Off</span><span class="pop-check">${this.activeSubIdx < 0 ? ICONS.check : ''}</span>
            </button>
            ${this.subtitles.map((s, i) => `
              <button type="button" class="pop-row ${i === this.activeSubIdx ? 'is-selected' : ''}" data-sub="${i}">
                <span>${escHtml(s.label || s.language || `Track ${i + 1}`)}${s.borrowed && s.source_server ? `<span class="pop-sub-src">from ${escHtml(s.source_server)}</span>` : ''}</span>
                <span class="pop-check">${i === this.activeSubIdx ? ICONS.check : ''}</span>
              </button>
            `).join('')}
            ${activeBorrowed ? `
              <div class="pop-sep" role="separator"></div>
              <button type="button" class="pop-row" data-nav="substyle">
                <span>Adjust Sync / Style</span>
                <span class="pop-val">${this.subDelaySec.toFixed(1)}s ${ICONS.chevronRight}</span>
              </button>
            ` : ''}
          </div>
        `;
      } else if (this.menuView === 'substyle') {
        pop.innerHTML = `
          <button type="button" class="pop-back" data-nav="main">${ICONS.chevronLeft}<span>Subtitle Style</span></button>
          <div class="pop-list">
            <div class="pop-control-row">
              <span>Size (${Math.round(this.subScale * 100)}%)</span>
              <div class="pop-stepper">
                <button type="button" data-subscale="-0.1" aria-label="Decrease subtitle size">-</button>
                <button type="button" data-subscale="0.1" aria-label="Increase subtitle size">+</button>
              </div>
            </div>
            <div class="pop-control-row">
              <span>Delay (${this.subDelaySec.toFixed(1)}s)</span>
              <div class="pop-stepper">
                <button type="button" data-subdelay="-0.25" aria-label="Decrease subtitle delay">-</button>
                <button type="button" data-subdelay="0.25" aria-label="Increase subtitle delay">+</button>
              </div>
            </div>
            <button type="button" class="pop-row" data-subbg="toggle">
              <span>Background</span>
              <span class="pop-val">${this.subBg === 'box' ? 'Boxed' : 'Outline'}</span>
            </button>
          </div>
        `;
      } else if (this.menuView === 'speed') {
        const rate = this.els.video.playbackRate;
        pop.innerHTML = `
          <button type="button" class="pop-back" data-nav="main">${ICONS.chevronLeft}<span>Playback Speed</span></button>
          <div class="pop-list">
            ${SPEED_STEPS.map((sp) => `
              <button type="button" class="pop-row ${Math.abs(sp - rate) < 0.05 ? 'is-selected' : ''}" data-speed="${sp}">
                <span>${sp === 1 ? 'Normal (1x)' : `${sp}x`}</span>
                <span class="pop-check">${Math.abs(sp - rate) < 0.05 ? ICONS.check : ''}</span>
              </button>
            `).join('')}
          </div>
        `;
      }

      pop.querySelectorAll('[data-nav]').forEach((btn) => {
        btn.addEventListener('click', (e) => {
          e.stopPropagation();
          this.openMenu(btn.getAttribute('data-nav'));
        });
      });
      pop.querySelectorAll('[data-server]').forEach((btn) => {
        btn.addEventListener('click', (e) => {
          e.stopPropagation();
          const targetIdx = Number(btn.getAttribute('data-server'));
          if (activeGroup && activeGroup.indices.includes(targetIdx)) {
            this.closeMenus();
            return;
          }
          this.selectSource(targetIdx);
          this.closeMenus();
        });
      });
      pop.querySelectorAll('[data-quality-source]').forEach((btn) => {
        btn.addEventListener('click', (e) => {
          e.stopPropagation();
          const targetIdx = Number(btn.getAttribute('data-quality-source'));
          if (targetIdx !== this.sourceIndex) {
            this.selectSource(targetIdx, { isQualitySwitch: true });
          }
          this.closeMenus();
        });
      });
      pop.querySelectorAll('[data-level]').forEach((btn) => {
        btn.addEventListener('click', (e) => {
          e.stopPropagation();
          if (this.hls) this.hls.currentLevel = Number(btn.getAttribute('data-level'));
          this.closeMenus();
        });
      });
      pop.querySelectorAll('[data-audio]').forEach((btn) => {
        btn.addEventListener('click', (e) => {
          e.stopPropagation();
          if (this.hls) this.hls.audioTrack = Number(btn.getAttribute('data-audio'));
          this.closeMenus();
        });
      });
      pop.querySelectorAll('[data-sub]').forEach((btn) => {
        btn.addEventListener('click', (e) => {
          e.stopPropagation();
          this.selectSubtitleTrack(Number(btn.getAttribute('data-sub')), { userInitiated: true });
          this.closeMenus();
        });
      });
      pop.querySelectorAll('[data-speed]').forEach((btn) => {
        btn.addEventListener('click', (e) => {
          e.stopPropagation();
          this.desiredPlaybackRate = Number(btn.getAttribute('data-speed')) || 1;
          this.els.video.playbackRate = this.desiredPlaybackRate;
          this.syncMediaSessionPosition();
          this.closeMenus();
        });
      });
      pop.querySelectorAll('[data-subscale]').forEach((btn) => {
        btn.addEventListener('click', (e) => {
          e.stopPropagation();
          this.subScale = Math.max(0.7, Math.min(1.8, Math.round((this.subScale + Number(btn.getAttribute('data-subscale'))) * 10) / 10));
          localStorage.setItem('ani_web_sub_scale', String(this.subScale));
          this.renderActiveSubtitle();
          this.renderMenu();
        });
      });
      pop.querySelectorAll('[data-subdelay]').forEach((btn) => {
        btn.addEventListener('click', (e) => {
          e.stopPropagation();
          this.subDelaySec = Math.round((this.subDelaySec + Number(btn.getAttribute('data-subdelay'))) * 100) / 100;
          this.renderActiveSubtitle();
          this.renderMenu();
        });
      });
      const bgBtn = pop.querySelector('[data-subbg]');
      if (bgBtn) {
        bgBtn.addEventListener('click', (e) => {
          e.stopPropagation();
          this.subBg = this.subBg === 'box' ? 'shadow' : 'box';
          localStorage.setItem('ani_web_sub_bg', this.subBg);
          this.renderActiveSubtitle();
          this.renderMenu();
        });
      }
    }

    destroyHls() {
      if (this.hls) {
        try {
          this.hls.destroy();
        } catch {
          // ignore
        }
        this.hls = null;
      }
    }

    destroy() {
      this.flushProgress(true, { unloading: true });
      this.destroyed = true;
      this.sourceSession += 1;
      if (this._sessionAbort) {
        this._sessionAbort.abort();
        this._sessionAbort = null;
      }
      clearTimeout(this.idleTimer);
      clearTimeout(this.hudTimer);
      clearTimeout(this.hudHideTimer);
      clearTimeout(this.pillTimer);
      clearTimeout(this.pillHideTimer);
      clearTimeout(this.popoverHideTimer);
      clearTimeout(this.nativeFsSyncTimer);
      clearTimeout(this.bufDebounceTimer);
      clearTimeout(this.stallTimer);
      clearTimeout(this.clickTimer);
      clearTimeout(this.tapTimer);
      clearTimeout(this.rippleTimer);
      clearTimeout(this.offlineRetryTimer);
      clearTimeout(this.skipToastTimer);
      this.cancelDraftSkipSchedule();
      this._draftVirtualAnchor = null;
      this.clearNativeTracks();
      this.cancelAutoNext();
      this.releaseWakeLock();
      this.unlockOrientation();
      const fsEl = document.fullscreenElement || document.webkitFullscreenElement;
      if (fsEl && this.els && (fsEl === this.els.root || (this.els.root.contains && this.els.root.contains(fsEl)))) {
        try {
          if (document.exitFullscreen) document.exitFullscreen().catch(() => {});
          else if (document.webkitExitFullscreen) document.webkitExitFullscreen();
        } catch {
          // ignore
        }
      }
      if ('mediaSession' in navigator) {
        navigator.mediaSession.metadata = null;
        navigator.mediaSession.playbackState = 'none';
        ['play', 'pause', 'seekbackward', 'seekforward', 'previoustrack', 'nexttrack'].forEach((a) => {
          try { navigator.mediaSession.setActionHandler(a, null); } catch { /* ignore */ }
        });
      }
      document.removeEventListener('pointerdown', this._onDocPointerDown);
      document.removeEventListener('keydown', this._onDocKeyDown, true);
      document.removeEventListener('fullscreenchange', this._onFullscreenChange);
      document.removeEventListener('webkitfullscreenchange', this._onFullscreenChange);
      document.removeEventListener('visibilitychange', this._onVisibilityChange);
      window.removeEventListener('pagehide', this._onPageHide);
      window.removeEventListener('offline', this._onOffline);
      window.removeEventListener('online', this._onOnline);
      this.isTearingDown = true;
      try {
        this.destroyHls();
        if (this.els && this.els.video) {
          this.els.video.pause();
          this.els.video.removeAttribute('src');
          this.els.video.load();
        }
      } finally {
        this.isTearingDown = false;
      }
    }
  }

  function cleanSubtitleCueText(raw) {
    let s = String(raw || '');
    s = s.replace(/\{\\[^}]*\}/g, '');
    s = s.replace(/<br\s*\/?>/gi, '\n');
    s = s.replace(/<[^>]+>/g, '');
    s = s.replace(/\\\\[nN]|\\[nN]/g, '\n');
    s = s.replace(/\\\\h|\\h/g, ' ');
    s = s.replace(/[ \t]*\/[nN](?=$|[ \tA-Z\u2E80-\u9FFF\u3040-\u30FF("'“‘—–-])[ \t]*/g, '\n');
    return decodeVTTEntities(s)
      .split('\n')
      .map((line) => line.trim())
      .join('\n')
      .trim();
  }

  function parseVTT(text) {
    const cues = [];
    const blocks = text.replace(/\r\n/g, '\n').split(/\n\n+/);
    for (const block of blocks) {
      const lines = block.trim().split('\n');
      const timeIdx = lines.findIndex((l) => l.includes('-->'));
      if (timeIdx < 0) continue;
      const parts = lines[timeIdx].split('-->');
      if (parts.length < 2) continue;
      const start = parseVTTTime(parts[0].trim());
      const end = parseVTTTime(parts[1].trim().split(/\s+/)[0]);
      const content = cleanSubtitleCueText(lines.slice(timeIdx + 1).join('\n'));
      if (Number.isFinite(start) && Number.isFinite(end) && content) {
        cues.push({ start, end, text: content });
      }
    }
    return cues;
  }

  function parseVTTTime(str) {
    const clean = str.replace(',', '.');
    const p = clean.split(':').map(Number);
    if (p.some(Number.isNaN)) return NaN;
    if (p.length === 3) return p[0] * 3600 + p[1] * 60 + p[2];
    if (p.length === 2) return p[0] * 60 + p[1];
    return NaN;
  }

  window.AniPlayer = AniPlayer;
  window.AniPlayerFormatSkipType = formatSkipType;
  window.AniPlayerFormatEpisodeSubtitle = formatEpisodeSubtitle;
  window.AniPlayerCleanEpisodeTitle = cleanEpisodeTitle;
  window.AniPlayerParseSubtitle = parseSubtitleTrack;
  window.AniPlayerMatchSubtitle = findBestSubtitleIndex;
  window.AniPlayerResolveSubtitles = resolveSubtitlesForStream;
  window.AniPlayerMatchServer = findPreferredStreamIndex;
  window.AniPlayerParseVTT = parseVTT;
})();
