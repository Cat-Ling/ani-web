// SPDX-FileCopyrightText: 2026 ani-web contributors
// SPDX-License-Identifier: GPL-3.0-or-later

import test from 'node:test';
import assert from 'node:assert/strict';
import AniSkipClient from '../../web/aniskip-client.js';

function makeMemoryStorage(seed = {}) {
  const map = new Map(Object.entries(seed));
  return {
    getItem: (k) => (map.has(k) ? map.get(k) : null),
    setItem: (k, v) => map.set(k, String(v)),
    removeItem: (k) => map.delete(k),
  };
}

test('defaultSettings preserves defaults, generates UUID, and respects legacy autoSkip', () => {
  const st1 = makeMemoryStorage();
  const s1 = AniSkipClient.loadSettings(st1);
  assert.equal(s1.autoSkip, false);
  assert.equal(s1.categories.op, 'auto');
  assert.equal(s1.categories['mixed-op'], 'manual');
  assert.equal(s1.categories.ed, 'auto');
  assert.equal(s1.categories['mixed-ed'], 'manual');
  assert.equal(s1.categories.recap, 'auto');
  assert.equal(s1.showMarkers, true);
  assert.equal(s1.showUndoToast, true);
  assert.equal(s1.showVoteOnOverlay, true);
  assert.equal(s1.showSubmitButton, false);
  assert.equal(AniSkipClient.isValidUUID(s1.submitterId), true);

  // Reloading keeps the persisted UUID.
  const s1Again = AniSkipClient.loadSettings(st1);
  assert.equal(s1Again.submitterId, s1.submitterId);

  // Legacy ani_web_autoskip=1 migrates seamlessly on first load.
  const st2 = makeMemoryStorage({ ani_web_autoskip: '1' });
  const s2 = AniSkipClient.loadSettings(st2);
  assert.equal(s2.autoSkip, true);
});

test('resolveSegmentAction handles master Auto-Skip ON/OFF and per-category modes', () => {
  const settings = AniSkipClient.defaultSettings(null);

  // Master Auto-Skip OFF: op -> manual, mixed-op -> manual, off -> off.
  settings.autoSkip = false;
  assert.equal(AniSkipClient.resolveSegmentAction({ type: 'op' }, settings), 'manual');
  assert.equal(AniSkipClient.resolveSegmentAction({ type: 'mixed-op' }, settings), 'manual');
  settings.categories.recap = 'off';
  assert.equal(AniSkipClient.resolveSegmentAction({ type: 'recap' }, settings), 'off');

  // Master Auto-Skip ON: op/ed -> auto, mixed-op/mixed-ed -> manual by default.
  settings.autoSkip = true;
  assert.equal(AniSkipClient.resolveSegmentAction({ type: 'op' }, settings), 'auto');
  assert.equal(AniSkipClient.resolveSegmentAction({ type: 'mixed-op' }, settings), 'manual');
  assert.equal(AniSkipClient.resolveSegmentAction({ type: 'ed' }, settings), 'auto');
  assert.equal(AniSkipClient.resolveSegmentAction({ type: 'mixed-ed' }, settings), 'manual');
  assert.equal(AniSkipClient.resolveSegmentAction({ type: 'recap' }, settings), 'off');
});

test('timestamp parsing, formatting, and saved duration helpers', () => {
  assert.equal(AniSkipClient.parseTimestamp('1:25'), 85);
  assert.equal(AniSkipClient.parseTimestamp('01:25.5'), 85.5);
  assert.equal(AniSkipClient.parseTimestamp('1:02:03'), 3723);
  assert.equal(AniSkipClient.parseTimestamp('90.25'), 90.25);
  assert.equal(Number.isNaN(AniSkipClient.parseTimestamp('-5')), true);
  assert.equal(Number.isNaN(AniSkipClient.parseTimestamp('1:75')), true);
  assert.equal(Number.isNaN(AniSkipClient.parseTimestamp('abc')), true);

  assert.equal(AniSkipClient.formatTimestamp(85), '1:25');
  assert.equal(AniSkipClient.formatTimestamp(85.5), '1:25.5');
  assert.equal(AniSkipClient.formatTimestamp(3723), '1:02:03');

  assert.equal(AniSkipClient.formatDurationSaved(45), '45s');
  assert.equal(AniSkipClient.formatDurationSaved(125), '2m');
  assert.equal(AniSkipClient.formatDurationSaved(4680), '1h 18m');
});

test('voteSkipTime and submitSkipTime validate inputs and hit AniSkip v2 directly', async () => {
  const calls = [];
  const fakeFetch = async (url, init) => {
    calls.push({ url, method: init.method, body: JSON.parse(init.body) });
    if (url.includes('/vote/')) {
      return {
        ok: true,
        status: 201,
        json: async () => ({ statusCode: 201, message: 'Success' }),
      };
    }
    return {
      ok: true,
      status: 200,
      json: async () => ({
        statusCode: 200,
        message: 'Created',
        skipId: '92965d0e-bd0f-4753-a520-c2d6f2dffc47',
      }),
    };
  };

  const skipUuid = 'c2cacbe5-4247-4ed7-bb64-28e780daf975';
  const submitterId = '6d856a3b-5363-41bf-8e92-69c6df57e936';

  const voteRes = await AniSkipClient.voteSkipTime(skipUuid, 'upvote', { fetchImpl: fakeFetch });
  assert.equal(voteRes.voteType, 'upvote');
  assert.equal(calls[0].url, `https://api.aniskip.com/v2/skip-times/vote/${skipUuid}`);
  assert.deepEqual(calls[0].body, { voteType: 'upvote' });

  await assert.rejects(() => AniSkipClient.voteSkipTime('bad-uuid', 'upvote', { fetchImpl: fakeFetch }));

  const subRes = await AniSkipClient.submitSkipTime({
    malId: 52991,
    episode: '3',
    skipType: 'op',
    providerName: 'AnimeKai',
    startTime: 85.5,
    endTime: 175.5,
    episodeLength: 1440,
    submitterId,
  }, { fetchImpl: fakeFetch });
  assert.equal(subRes.skipId, '92965d0e-bd0f-4753-a520-c2d6f2dffc47');
  assert.equal(subRes.segment.type, 'op');
  assert.equal(subRes.segment.start_time, 85.5);
  assert.equal(calls[1].url, 'https://api.aniskip.com/v2/skip-times/52991/3');
  assert.equal(calls[1].body.submitterId, submitterId);

  await assert.rejects(() => AniSkipClient.submitSkipTime({
    malId: 52991,
    episode: '3',
    skipType: 'op',
    startTime: 100,
    endTime: 100.5,
    episodeLength: 1440,
    submitterId,
  }, { fetchImpl: fakeFetch }));
});

test('mergeRemoteSettings keeps monotonic stats and respects applyRemoteSettings', () => {
  const local = AniSkipClient.defaultSettings(null);
  local.autoSkip = false;
  local.stats = { skipped: 5, time_saved_sec: 450, submitted: 1, upvoted: 2, downvoted: 0 };

  const remote = {
    auto_skip: true,
    submitter_id: 'c2cacbe5-4247-4ed7-bb64-28e780daf975',
    categories: { op: 'auto', 'mixed-op': 'off', ed: 'manual', 'mixed-ed': 'manual', recap: 'auto' },
    show_markers: false,
    show_submit_button: true,
    stats: { skipped: 3, time_saved_sec: 900, submitted: 4, upvoted: 1, downvoted: 2 },
  };

  const merged = AniSkipClient.mergeRemoteSettings(local, remote, { applyRemoteSettings: true });
  assert.equal(merged.autoSkip, true);
  assert.equal(merged.submitterId, 'c2cacbe5-4247-4ed7-bb64-28e780daf975');
  assert.equal(merged.categories['mixed-op'], 'off');
  assert.equal(merged.showMarkers, false);
  assert.equal(merged.showSubmitButton, true);
  assert.deepEqual(merged.stats, { skipped: 5, time_saved_sec: 900, submitted: 4, upvoted: 2, downvoted: 2 });

  const localPriority = AniSkipClient.mergeRemoteSettings(local, remote, { applyRemoteSettings: false });
  assert.equal(localPriority.autoSkip, false);
  assert.equal(localPriority.submitterId, 'c2cacbe5-4247-4ed7-bb64-28e780daf975');
  assert.deepEqual(localPriority.stats, { skipped: 5, time_saved_sec: 900, submitted: 4, upvoted: 2, downvoted: 2 });

  const remoteNoId = AniSkipClient.mergeRemoteSettings(local, {
    auto_skip: true,
    stats: { skipped: 1 },
  }, { applyRemoteSettings: true });
  assert.equal(remoteNoId.submitterId, local.submitterId);
});

test('millisecond formatting, comma decimal parsing, preview lead, and wheel step helpers', () => {
  assert.equal(AniSkipClient.parseTimestamp('1:25.342'), 85.342);
  assert.equal(AniSkipClient.parseTimestamp('1:25,005'), 85.005);
  assert.equal(AniSkipClient.parseTimestamp('90,125'), 90.125);

  assert.equal(AniSkipClient.formatTimestamp(85, true), '1:25.000');
  assert.equal(AniSkipClient.formatTimestamp(85.342, true), '1:25.342');
  assert.equal(AniSkipClient.formatTimestamp(85.342, false), '1:25.342');
  assert.equal(AniSkipClient.formatTimestamp(59.9999, true), '1:00.000');
  assert.equal(AniSkipClient.formatTimestamp(3723.005, true), '1:02:03.005');
  assert.equal(AniSkipClient.formatTimestamp(-1, true), '0:00.000');
  assert.equal(AniSkipClient.formatTimestamp(1e15, true), '0:00.000');

  assert.equal(AniSkipClient.getPreviewSeekTime(10, 100), 8);
  assert.equal(AniSkipClient.getPreviewSeekTime(10, 100, { ctrlKey: true }), 9.5);
  assert.equal(AniSkipClient.getPreviewSeekTime(10, 100, { shiftKey: true }), 9.75);
  assert.equal(AniSkipClient.getPreviewSeekTime(10, 100, { playbackRate: 1.5 }), 7);
  assert.equal(AniSkipClient.getPreviewSeekTime(0, 90), 90);
  assert.equal(AniSkipClient.getPreviewSeekTime(10, 100, { skipToEnd: true }), 100);
  assert.equal(AniSkipClient.getPreviewSeekTime(1, 100), 0);

  assert.equal(AniSkipClient.getWheelStep({}), 0.01);
  assert.equal(AniSkipClient.getWheelStep({ shiftKey: true }), 0.001);
  assert.equal(AniSkipClient.getWheelStep({ ctrlKey: true }), 0.1);
  assert.equal(AniSkipClient.getWheelStep({ ctrlKey: true, shiftKey: true }), 1);
  assert.equal(AniSkipClient.getWheelStep({ metaKey: true }), 0.1);
});
