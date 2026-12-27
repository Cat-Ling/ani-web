// SPDX-FileCopyrightText: 2026 ani-web contributors
// SPDX-License-Identifier: GPL-3.0-or-later

import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import vm from 'node:vm';

function makeEl(tag = 'div', id = '') {
  const attrs = new Map();
  const classSet = new Set();
  const listeners = new Map();
  return {
    tagName: tag.toUpperCase(),
    id,
    hidden: false,
    disabled: false,
    textContent: '',
    innerHTML: '',
    dataset: {},
    style: { setProperty: () => {} },
    attributes: attrs,
    classList: {
      add: (...c) => c.forEach((x) => classSet.add(x)),
      remove: (...c) => c.forEach((x) => classSet.delete(x)),
      toggle: (x, force) => (force === undefined ? (classSet.has(x) ? classSet.delete(x) : classSet.add(x)) : (force ? classSet.add(x) : classSet.delete(x))),
      contains: (x) => classSet.has(x),
    },
    setAttribute: (k, v) => attrs.set(k, String(v)),
    getAttribute: (k) => (attrs.has(k) ? attrs.get(k) : null),
    hasAttribute: (k) => attrs.has(k),
    removeAttribute: function (k) {
      if (k === 'src') this._removedSrc = (this._removedSrc || 0) + 1;
      attrs.delete(k);
    },
    appendChild: (c) => c,
    remove: () => {},
    querySelectorAll: () => [],
    contains: () => false,
    blur: () => {},
    addEventListener: (ev, fn) => {
      if (!listeners.has(ev)) listeners.set(ev, []);
      listeners.get(ev).push(fn);
    },
    dispatchEvent: (evName, evObj = {}) => {
      const fns = listeners.get(evName) || [];
      const ev = Object.assign({ type: evName, preventDefault: () => {}, stopPropagation: () => {} }, evObj);
      for (const fn of fns) fn(ev);
    },
    dispatchClick: () => {
      const fns = listeners.get('click') || [];
      const ev = { preventDefault: () => {}, stopPropagation: () => {} };
      for (const fn of fns) fn(ev);
    },
  };
}

function loadPlayerSandbox() {
  const byId = new Map();
  const ids = [
    'p-video', 'p-sub-layer', 'p-poster', 'p-top', 'p-top-title', 'p-top-sub', 'p-buf-ring',
    'p-hud', 'p-pill', 'p-error', 'p-error-title', 'p-error-msg', 'p-retry-all', 'p-switch-mode',
    'p-autonext', 'p-autonext-sec', 'p-autonext-title', 'p-autonext-fill', 'p-autonext-play',
    'p-autonext-cancel', 'p-skip-wrap', 'p-skip-cta', 'p-skip-label', 'p-skip-votes',
    'p-skip-up', 'p-skip-down', 'p-skip-toast', 'p-skip-toast-label', 'p-skip-undo',
    'p-skip-toast-votes', 'p-skip-toast-up', 'p-skip-toast-down', 'p-skip-toast-close',
    'p-skip-submit', 'p-controls', 'p-scrub', 'p-scrub-tip',
    'p-scrub-track', 'p-scrub-buf', 'p-scrub-played', 'p-scrub-markers', 'p-scrub-thumb', 'p-play',
    'p-prev', 'p-next', 'p-back10', 'p-fwd10', 'p-mute', 'p-vol', 'p-time', 'p-cc', 'p-settings',
    'p-pip', 'p-theater', 'p-fs', 'p-popover', 'p-center-play', 'p-ripple',
  ];
  for (const id of ids) byId.set(id, makeEl('div', id));
  const root = makeEl('div', 'p-root');
  root.querySelector = (sel) => (sel.startsWith('#') ? (byId.get(sel.slice(1)) || makeEl('div')) : makeEl('div'));
  const host = makeEl('div', 'player-host');
  host.querySelector = (sel) => (sel === '.player-root' ? root : (sel.startsWith('#') ? (byId.get(sel.slice(1)) || makeEl('div')) : makeEl('div')));
  Object.defineProperty(host, 'innerHTML', { set: () => {}, get: () => '' });

  const storage = new Map();
  const context = {
    window: {
      matchMedia: () => ({ matches: false }),
      addEventListener: () => {},
      removeEventListener: () => {},
      location: { origin: 'http://localhost', pathname: '/', search: '', hash: '' },
    },
    document: {
      createElement: (t) => makeEl(t),
      addEventListener: () => {},
      removeEventListener: () => {},
    },
    navigator: { onLine: true },
    screen: {},
    localStorage: {
      getItem: (k) => (storage.has(k) ? storage.get(k) : null),
      setItem: (k, v) => storage.set(k, String(v)),
      removeItem: (k) => storage.delete(k),
    },
    AbortController,
    URL,
    URLSearchParams,
    console,
    setTimeout,
    clearTimeout,
    setInterval,
    clearInterval,
    requestAnimationFrame: () => 0,
    cancelAnimationFrame: () => {},
  };
  context.window.localStorage = context.localStorage;
  context.globalThis = context;
  vm.runInNewContext(fs.readFileSync(new URL('../../web/player.js', import.meta.url), 'utf8'), context);
  return { context, host };
}

test('subtitle variant matching handles numbered variants, SDH/CC, Signs avoidance, and label-over-defaulted-en', () => {
  const { context } = loadPlayerSandbox();
  const matchSub = context.window.AniPlayerMatchSubtitle;
  const parseSub = context.window.AniPlayerParseSubtitle;

  const makePref = (track, sameLangIdx = 0) => {
    const p = parseSub(track, sameLangIdx);
    return {
      label: track.label,
      language: track.language,
      base_lang: p.baseLang,
      variant_num: p.variantNum,
      same_lang_index: p.sameLangIndex,
    };
  };

  const prefEng2 = makePref({ label: 'English (2)', language: 'en' }, 1);
  assert.equal(matchSub([
    { label: 'Japanese', language: 'jp' },
    { label: 'English', language: 'en' },
    { label: 'English (2)', language: 'en' },
  ], prefEng2), 2);

  assert.equal(matchSub([
    { label: 'English', language: 'en' },
    { label: 'English 2', language: 'en' },
  ], prefEng2), 1);

  assert.equal(matchSub([
    { label: 'Spanish', language: 'en' },
    { label: 'English', language: 'en' },
    { label: 'English', language: 'en' },
  ], prefEng2), 2);

  const prefSDH = makePref({ label: 'English (SDH)', language: 'en' }, 0);
  assert.equal(matchSub([
    { label: 'English', language: 'en' },
    { label: 'English [CC]', language: 'en' },
  ], prefSDH), 1);

  const prefPlain = makePref({ label: 'English', language: 'en' }, 0);
  assert.equal(matchSub([
    { label: 'English (Signs & Songs)', language: 'en' },
    { label: 'English - Dialogue', language: 'en' },
  ], prefPlain), 1);

  const prefEs = makePref({ label: 'Spanish (Latin America)', language: 'en' }, 0);
  assert.equal(matchSub([
    { label: 'English', language: 'en' },
    { label: 'Spanish', language: 'en' },
  ], prefEs), 1);
});

test('server preference matcher selects exact provider+server, server fallback, or default index', () => {
  const { context } = loadPlayerSandbox();
  const matchSrv = context.window.AniPlayerMatchServer;
  const streams = [
    { server: 'kiwi', provider: 'zoro' },
    { server: 'megacloud', provider: 'animepahe' },
    { server: 'megacloud', provider: 'zoro' },
  ];
  assert.equal(matchSrv(streams, { server: 'megacloud', provider: 'zoro' }, 0), 2);
  assert.equal(matchSrv(streams, { server: 'megacloud', provider: 'other' }, 0), 1);
  assert.equal(matchSrv(streams, { server: 'missing', provider: 'zoro' }, 0), 0);
});

test('end-synced auto-next prefetches, counts down, handles native fullscreen, and preserves iOS v.src', () => {
  const { context, host } = loadPlayerSandbox();
  const prefetched = [];
  const endedCalls = [];
  const player = new context.window.AniPlayer(host, {
    autoNext: true,
    onPrefetchNext: (ep) => prefetched.push(ep.number),
    onEnded: (info) => endedCalls.push(info),
  });

  const v = player.els.video;
  v.duration = 120;
  v.currentTime = 0;
  v.paused = false;
  v.ended = false;
  v.readyState = 4;
  v.volume = 1;
  v.muted = false;
  v.buffered = { length: 0 };
  v.textTracks = [];
  v.src = '';
  v._removedSrc = 0;
  v.load = () => {};
  v.play = () => Promise.resolve();
  v.pause = () => {};
  v.canPlayType = (m) => (m === 'application/vnd.apple.mpegurl' ? 'maybe' : '');

  const card = player.els.autoNextCard;
  card.hidden = true;

  player.setEpisodeNavState({ hasPrev: false, hasNext: true, nextEp: { number: '2', title: 'Next Ep' } });

  v.currentTime = 50;
  player.updateEndAutoNext();
  assert.equal(prefetched.length, 0);
  assert.equal(card.hidden, true);

  v.currentTime = 104;
  player.updateEndAutoNext();
  assert.deepEqual(prefetched, ['2']);
  assert.equal(card.hidden, true);

  // Outside 5-second end window: card stays hidden
  v.currentTime = 112.4;
  player.updateEndAutoNext();
  assert.equal(card.hidden, true);

  // Inside 5-second end window: card shows countdown and smooth GPU scaleX transform
  v.currentTime = 115.8;
  player.updateEndAutoNext();
  assert.equal(card.hidden, false);
  assert.equal(player.els.autoNextSec.textContent, '5');
  assert.match(player.els.autoNextFill.style.transform, /^scaleX\(0\.\d+\)$/);

  // Scrubbing backward hides countdown without marking cancelled
  v.currentTime = 80;
  player.updateEndAutoNext();
  assert.equal(card.hidden, true);
  assert.equal(player.autoNextCancelled, false);

  v.currentTime = 116.5;
  player.updateEndAutoNext();
  assert.equal(card.hidden, false);
  assert.equal(player.els.autoNextSec.textContent, '4');

  // Native fullscreen suppresses web overlay while letting end transition run
  player.nativeFullscreen = true;
  player.updateEndAutoNext();
  assert.equal(card.hidden, true);
  player.nativeFullscreen = false;

  // Idempotent handleVideoEnded triggers onEnded once even if called twice
  v.currentTime = 119.5;
  player.sourceHasPlayed = true;
  player.handleVideoEnded();
  player.handleVideoEnded();
  assert.equal(endedCalls.length, 1);
  assert.equal(card.hidden, true);

  // Explicit cancel suppresses end countdown until reset
  player.episodeEndedHandled = false;
  player.cancelAutoNext({ userCancelled: true });
  v.currentTime = 117;
  player.updateEndAutoNext();
  assert.equal(player.autoNextCancelled, true);
  assert.equal(card.hidden, true);

  v.src = '/ep1.m3u8';
  v.setAttribute('src', '/ep1.m3u8');
  v._removedSrc = 0;
  player.loadSources([{ proxy_url: '/ep2.m3u8', hls: true, server: 'kiwi' }], 0, 0);
  assert.equal(v._removedSrc, 0);
  assert.equal(v.src, '/ep2.m3u8');

  player.destroy();
});

test('skip type classification distinguishes mixed-op from endings and parses VTT entities', () => {
  const { context } = loadPlayerSandbox();
  const formatSkip = context.window.AniPlayerFormatSkipType;
  assert.equal(formatSkip('op'), 'Intro');
  assert.equal(formatSkip('mixed-op'), 'Intro');
  assert.equal(formatSkip('ed'), 'Ending');
  assert.equal(formatSkip('mixed-ed'), 'Ending');
  assert.equal(formatSkip('outro'), 'Ending');
  assert.equal(formatSkip('recap'), 'Recap');

  const parseVTT = context.window.AniPlayerParseVTT;
  const cues = parseVTT(`WEBVTT

00:00:01.000 --> 00:00:03.500
<i>&quot;Hello &amp; &#39;world&#39;&quot;</i>&nbsp;&lt;3

00:00:04.000 --> 00:00:06.000
{\\an8}First\\NSecond\\nThird<br/>Fourth

00:00:07.000 --> 00:00:09.000
Donghua /n line /N Break/NHere\\h!

00:00:10.000 --> 00:00:12.000
yes/no and https://example.com/new
`);
  assert.equal(cues.length, 4);
  assert.equal(cues[0].text, `"Hello & 'world'" <3`);
  assert.equal(cues[1].text, 'First\nSecond\nThird\nFourth');
  assert.equal(cues[2].text, 'Donghua\nline\nBreak\nHere !');
  assert.equal(cues[3].text, 'yes/no and https://example.com/new');
});

test('beginEpisodeTransition and auto-next Next button prevent double episode skips', () => {
  const { context, host } = loadPlayerSandbox();
  const nextCalls = [];
  const player = new context.window.AniPlayer(host, {
    autoNext: true,
    onNextEpisode: () => nextCalls.push('next'),
  });

  const v = player.els.video;
  v.duration = 120;
  v.currentTime = 117;
  v.paused = false;
  v.ended = false;
  v.readyState = 4;
  v.volume = 1;
  v.muted = false;
  v.buffered = { length: 0 };
  v.textTracks = [];
  v.src = '/ep1.m3u8';
  v._removedSrc = 0;
  v.load = () => {};
  v.play = () => Promise.resolve();
  v.pause = () => {};
  v.canPlayType = (m) => (m === 'application/vnd.apple.mpegurl' ? 'maybe' : '');

  player.setEpisodeNavState({ hasPrev: false, hasNext: true, nextEp: { number: '2', title: 'Episode 2' } });
  player.sourceHasPlayed = true;
  player.updateEndAutoNext();
  assert.equal(player.els.autoNextCard.hidden, false);

  // Rapid double-click on Play Next triggers only one transition.
  player.els.autoNextPlayBtn.dispatchClick();
  player.els.autoNextPlayBtn.dispatchClick();
  assert.equal(nextCalls.length, 1);

  // beginEpisodeTransition suppresses stale near-EOF overlay while keeping iOS v.src intact.
  player.episodeEndedHandled = false;
  player.autoNextCancelled = false;
  player.beginEpisodeTransition();
  assert.equal(player.isTransitioning, true);
  assert.equal(player.els.autoNextCard.hidden, true);
  assert.equal(v._removedSrc, 0);

  player.updateEndAutoNext();
  assert.equal(player.els.autoNextCard.hidden, true);

  player.destroy();
});

test('AniSkip per-category auto/manual/off, inline vote buttons, and undo toast seek-back', async () => {
  const { context, host } = loadPlayerSandbox();
  const aniskipSrc = fs.readFileSync(new URL('../../web/aniskip-client.js', import.meta.url), 'utf8');
  vm.runInContext(aniskipSrc, context);

  const votes = {};
  const skipEvents = [];
  const voteCalls = [];
  const settings = context.window.AniSkipClient.defaultSettings(null);
  settings.autoSkip = true;
  // op='auto', mixed-op='manual', recap='auto'
  settings.categories.recap = 'off';

  const player = new context.window.AniPlayer(host, {
    autoSkip: true,
    aniskip: settings,
    getSkipVote: (id) => votes[id] || '',
    onSkipVote: async (seg, voteType) => {
      voteCalls.push({ id: seg.skip_id, voteType });
      votes[seg.skip_id] = voteType;
    },
    onSkipEvent: (ev) => skipEvents.push(ev),
  });

  const v = player.els.video;
  player.els.autoNextCard.hidden = true;
  player.els.skipToast.hidden = true;
  v.duration = 1440;
  v.paused = false;
  v.pause = () => {};
  v.load = () => {};

  const segs = [
    { skip_id: '11111111-1111-4111-8111-111111111111', type: 'op', start_time: 10, end_time: 100 },
    { skip_id: '22222222-2222-4222-8222-222222222222', type: 'mixed-op', start_time: 200, end_time: 290 },
    { skip_id: '33333333-3333-4333-8333-333333333333', type: 'recap', start_time: 400, end_time: 450 },
  ];
  player.setSkipSegments(segs);

  // 1. Entering 'op' when autoSkip=true + category='auto' auto-skips and shows Undo toast.
  v.currentTime = 12;
  player.updateSkipButton();
  assert.equal(v.currentTime, 100);
  assert.equal(skipEvents.length, 1);
  assert.equal(player.els.skipToast.hidden, false);
  assert.equal(player.els.skipToastLabel.textContent, 'Skipped Intro');

  // 2. Voting upvote from Undo toast calls callback and reflects active state.
  player.els.skipToastUpBtn.dispatchClick();
  await Promise.resolve();
  assert.deepEqual(voteCalls, [{ id: '11111111-1111-4111-8111-111111111111', voteType: 'upvote' }]);

  // 3. Clicking Undo restores pre-skip timestamp (12) and does not re-auto-skip.
  player.els.skipUndoBtn.dispatchClick();
  assert.equal(v.currentTime, 12);
  assert.equal(player.els.skipToast.hidden, true);
  player.updateSkipButton();
  assert.equal(v.currentTime, 12);
  assert.equal(player.els.skipWrap.hidden, false);

  // 4. Entering 'mixed-op' (category='manual') shows Skip Mixed Intro button without auto-skipping.
  v.currentTime = 205;
  player.updateSkipButton();
  assert.equal(v.currentTime, 205);
  assert.equal(player.els.skipWrap.hidden, false);
  assert.equal(player.els.skipLabel.textContent, 'Skip Mixed Intro');

  // 5. Entering 'recap' (category='off') keeps overlay hidden.
  v.currentTime = 410;
  player.updateSkipButton();
  assert.equal(player.els.skipWrap.hidden, true);

  player.destroy();
});

test('skip toast waits until playback finishes buffering/seeking before arming auto-hide timer', () => {
  const { context, host } = loadPlayerSandbox();
  const player = new context.window.AniPlayer(host, { autoSkip: true });
  const v = player.els.video;
  player.els.autoNextCard.hidden = true;
  player.els.skipToast.hidden = true;
  v.duration = 1440;
  v.currentTime = 15;
  v.paused = false;
  v.seeking = true;
  v.readyState = 1;
  v.pause = () => {};
  v.load = () => {};

  player.setSkipSegments([
    { skip_id: '44444444-4444-4111-8111-444444444444', type: 'op', start_time: 10, end_time: 100 },
  ]);

  player.updateSkipButton();
  assert.equal(v.currentTime, 100);
  assert.equal(player.els.skipToast.hidden, false);
  assert.equal(player._skipToastWaitingForPlay, true);
  assert.equal(player.skipToastTimer, null);

  v.dispatchEvent('waiting');
  v.dispatchEvent('stalled');
  assert.equal(player.skipToastTimer, null);
  assert.equal(player._skipToastWaitingForPlay, true);

  v.seeking = false;
  v.readyState = 4;
  v.dispatchEvent('playing');
  assert.equal(player._skipToastWaitingForPlay, false);
  assert.notEqual(player.skipToastTimer, null);

  // Buffering or pausing clears the active timer until playback resumes.
  v.readyState = 2;
  v.dispatchEvent('waiting');
  assert.equal(player.skipToastTimer, null);
  assert.equal(player._skipToastWaitingForPlay, true);

  v.readyState = 4;
  v.paused = true;
  v.dispatchEvent('pause');
  assert.equal(player.skipToastTimer, null);

  v.paused = false;
  v.dispatchEvent('playing');
  assert.equal(player._skipToastWaitingForPlay, false);
  assert.notEqual(player.skipToastTimer, null);

  player.destroy();
});

test('draft skip marker, preview auto-skip, inspect, and frame stepping match SponsorBlock behavior', async () => {
  const { context, host } = loadPlayerSandbox();
  const aniskipSrc = fs.readFileSync(new URL('../../web/aniskip-client.js', import.meta.url), 'utf8');
  vm.runInContext(aniskipSrc, context);

  const skipEvents = [];
  const settings = context.window.AniSkipClient.defaultSettings(null);
  settings.autoSkip = true;
  settings.showMarkers = false;

  const player = new context.window.AniPlayer(host, {
    autoSkip: true,
    aniskip: settings,
    onSkipEvent: (ev) => skipEvents.push(ev),
  });

  const v = player.els.video;
  player.els.autoNextCard.hidden = true;
  player.els.skipToast.hidden = true;
  v.duration = 1440;
  v.currentTime = 0;
  v.playbackRate = 1;
  v.paused = true;
  v.seeking = false;
  v.ended = false;
  v.readyState = 4;
  v.load = () => {};
  v.pause = () => { v.paused = true; };
  v.play = () => { v.paused = false; return Promise.resolve(); };

  // Draft marker renders even when showMarkers is false.
  player.setDraftSkipSegment({ type: 'op', start_time: 10.25, end_time: 100.5 });
  assert.match(player.els.scrubMarkers.innerHTML, /scrub-marker is-draft is-op/);

  // Existing auto-skip is suppressed while a draft segment is being edited.
  player.setSkipSegments([
    { skip_id: '55555555-5555-4111-8111-555555555555', type: 'op', start_time: 5, end_time: 50 },
  ]);
  v.currentTime = 6;
  player.updateSkipButton();
  assert.equal(v.currentTime, 6);

  // previewDraftSkip seeks 2s before start (scaled by playbackRate), unpauses, and skips to exact end.
  v.playbackRate = 1;
  assert.equal(player.previewDraftSkip(), true);
  assert.equal(v.currentTime, 8.25);
  assert.equal(v.paused, false);

  // Modifier keys tighten preview lead time.
  assert.equal(player.previewDraftSkip({ ctrlKey: true }), true);
  assert.equal(v.currentTime, 9.75);
  assert.equal(player.previewDraftSkip({ shiftKey: true }), true);
  assert.equal(v.currentTime, 10);

  // skipToEnd jumps directly to end_time without unpausing.
  v.paused = true;
  assert.equal(player.previewDraftSkip({ skipToEnd: true }), true);
  assert.equal(v.currentTime, 100.5);
  assert.equal(v.paused, true);

  // Start at 0:00 previews straight at end_time.
  player.setDraftSkipSegment({ type: 'op', start_time: 0, end_time: 90.123 });
  assert.equal(player.previewDraftSkip(), true);
  assert.equal(v.currentTime, 90.123);

  // executeDraftSkip lands on exact end_time without firing onSkipEvent or showing undo toast.
  player.setDraftSkipSegment({ type: 'op', start_time: 10.25, end_time: 100.5 });
  player.executeDraftSkip(player.draftSkipSegment);
  assert.equal(v.currentTime, 100.5);
  assert.equal(skipEvents.length, 0);
  assert.equal(player.els.skipToast.hidden, true);

  // inspectDraftSkip lands at start_time + 0.0001 and stays paused.
  v.paused = true;
  assert.equal(player.inspectDraftSkip(), true);
  assert.equal(Math.abs(v.currentTime - 10.2501) < 1e-6, true);
  assert.equal(v.paused, true);

  // Playing forward from inside the draft segment does not yank to end_time.
  v.paused = false;
  player.scheduleDraftSkip();
  assert.equal(v.currentTime, 10.2501);

  // stepFrame pauses and moves by one 23.976fps frame (1001/24000 s).
  v.currentTime = 20;
  v.paused = false;
  player.stepFrame(1);
  assert.equal(v.paused, true);
  assert.equal(v.currentTime, 20.042);
  player.stepFrame(-1);
  assert.equal(v.currentTime, 20);

  // Clearing draft segment removes the draft marker.
  player.clearDraftSkipSegment();
  assert.equal(player.els.scrubMarkers.innerHTML, '');

  player.destroy();
});

test('unified skip scheduler fires via timer, guards readyState<3, cancels on loadCurrentSource, and scopes draft suppression', async () => {
  const { context, host } = loadPlayerSandbox();
  const aniskipSrc = fs.readFileSync(new URL('../../web/aniskip-client.js', import.meta.url), 'utf8');
  vm.runInContext(aniskipSrc, context);

  const settings = context.window.AniSkipClient.defaultSettings(null);
  settings.autoSkip = true;
  const player = new context.window.AniPlayer(host, {
    autoSkip: true,
    aniskip: settings,
  });

  const v = player.els.video;
  player.els.autoNextCard.hidden = true;
  player.els.skipToast.hidden = true;
  v.duration = 1440;
  v.playbackRate = 1;
  v.paused = false;
  v.seeking = false;
  v.ended = false;
  v.readyState = 2; // buffering
  v.currentTime = 9.95;
  v.load = () => {};
  v.pause = () => { v.paused = true; };
  v.play = () => { v.paused = false; return Promise.resolve(); };
  v.canPlayType = () => '';

  // 1. readyState < 3 must NOT schedule or fire a premature wall-clock skip.
  player.setDraftSkipSegments([
    { type: 'op', start_time: 10, end_time: 90 },
    { type: 'ed', start_time: 1300, end_time: 1390 },
  ]);
  assert.equal(player._skipTimeout, null);
  assert.equal(player._skipInterval, null);

  // 2. Multiple draft segments render multiple draft markers.
  const draftMatches = player.els.scrubMarkers.innerHTML.match(/scrub-marker is-draft/g) || [];
  assert.equal(draftMatches.length, 2);

  // 3. Non-overlapping live segment is NOT suppressed while overlapping one IS.
  assert.equal(player.overlapsAnyDraft({ type: 'op', start_time: 12, end_time: 80 }, 3), true);
  assert.equal(player.overlapsAnyDraft({ type: 'recap', start_time: 400, end_time: 460 }, 3), false);

  // 4. With readyState >= 3, scheduleNextSkip fires via 4ms interval and jumps to exact end_time.
  v.readyState = 4;
  v.currentTime = 9.96;
  player.syncDraftVirtualAnchor();
  player.scheduleNextSkip();
  assert.notEqual(player._skipInterval, null);

  await new Promise((resolve) => setTimeout(resolve, 90));
  assert.equal(v.currentTime, 90);

  // 5. loadCurrentSource cancels active skip timers.
  v.currentTime = 1299.9;
  player.syncDraftVirtualAnchor();
  player.scheduleNextSkip();
  assert.notEqual(player._skipInterval, null);
  player.loadSources([{ proxy_url: '/ep2.mp4', hls: false, server: 'test' }], 0, 0);
  assert.equal(player._skipTimeout, null);
  assert.equal(player._skipInterval, null);

  // 6. Live auto-skip also fires accurately via unified scheduler.
  player.clearDraftSkipSegments();
  v.currentTime = 399.96;
  v.readyState = 4;
  v.paused = false;
  v.seeking = false;
  player.setSkipSegments([
    { skip_id: '77777777-7777-4111-8111-777777777777', type: 'recap', start_time: 400, end_time: 460 },
  ]);
  await new Promise((resolve) => setTimeout(resolve, 90));
  assert.equal(v.currentTime, 460);

  player.destroy();
});

test('cross-stream subtitle borrowing prefers same provider, avoids duplicates, preserves native subs, and falls back on fetch error', async () => {
  const { context, host } = loadPlayerSandbox();
  const resolveSubs = context.window.AniPlayerResolveSubtitles;
  const matchSub = context.window.AniPlayerMatchSubtitle;

  const activeNoSubs = { server: 'hd-1', provider: 'zoro', proxy_url: '/a.mp4', subtitles: [] };
  const donorOtherProv = {
    server: 'kiwi',
    provider: 'animepahe',
    proxy_url: '/b.mp4',
    subtitles: [{ label: 'English', language: 'en', proxy_url: '/sub/kiwi-en.vtt' }],
  };
  const donorSameProv = {
    server: 'megacloud',
    provider: 'zoro',
    proxy_url: '/c.mp4',
    subtitles: [
      { label: 'English', language: 'en', proxy_url: '/sub/mc-en.vtt', default: true },
      { label: 'Spanish', language: 'es', proxy_url: '/sub/mc-es.vtt' },
    ],
  };

  // Case A: no native subs -> same-provider donor ranked first, backup donor English included.
  const resA = resolveSubs(activeNoSubs, [activeNoSubs, donorOtherProv, donorSameProv], null);
  assert.equal(resA.nativeCount, 0);
  assert.equal(resA.borrowedAny, true);
  assert.equal(resA.tracks[0].proxy_url, '/sub/mc-en.vtt');
  assert.equal(resA.tracks[0].borrowed, true);
  assert.equal(resA.tracks[0].source_server, 'megacloud');
  assert.equal(resA.tracks.some((t) => t.proxy_url === '/sub/mc-es.vtt'), true);
  assert.equal(resA.tracks.some((t) => t.proxy_url === '/sub/kiwi-en.vtt' && t.source_server === 'kiwi'), true);

  // Case B: native English exists -> native wins selection; missing Spanish borrowed.
  const activeWithEn = {
    server: 'hd-1',
    provider: 'zoro',
    proxy_url: '/a.mp4',
    subtitles: [{ label: 'English', language: 'en', proxy_url: '/sub/native-en.vtt' }],
  };
  const resB = resolveSubs(activeWithEn, [activeWithEn, donorSameProv], null);
  assert.equal(resB.nativeCount, 1);
  assert.equal(matchSub(resB.tracks, { label: 'English', language: 'en' }), 0);
  assert.equal(resB.tracks.some((t) => t.proxy_url === '/sub/mc-es.vtt' && t.borrowed === true), true);
  assert.equal(resB.tracks.some((t) => t.proxy_url === '/sub/mc-en.vtt'), false);

  // Case C: fetch fallback switches from broken donor URL to backup donor URL cleanly.
  const fetchedUrls = [];
  context.fetch = async (url) => {
    fetchedUrls.push(url);
    if (url === '/sub/mc-en.vtt') {
      return { ok: false, status: 404, text: async () => '' };
    }
    if (url === '/sub/kiwi-en.vtt') {
      return {
        ok: true,
        status: 200,
        text: async () => 'WEBVTT\n\n00:00:01.000 --> 00:00:04.000\nBackup line\n',
      };
    }
    return { ok: false, status: 404, text: async () => '' };
  };

  const player = new context.window.AniPlayer(host, {});
  const v = player.els.video;
  v.load = () => {};
  v.pause = () => {};
  v.play = () => Promise.resolve();
  v.canPlayType = () => '';
  v.textTracks = [];
  player.sources = [activeNoSubs, donorOtherProv, donorSameProv];
  player.loadSubtitlesForStream(activeNoSubs);

  for (let i = 0; i < 10; i++) await Promise.resolve();
  assert.deepEqual(fetchedUrls, ['/sub/mc-en.vtt', '/sub/kiwi-en.vtt']);
  assert.equal(player.subCues.length, 1);
  assert.equal(player.subCues[0].text, 'Backup line');
  assert.equal(player.subtitles[player.activeSubIdx].source_server, 'kiwi');

  player.destroy();
});
