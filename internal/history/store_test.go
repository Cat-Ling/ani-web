// SPDX-FileCopyrightText: 2026 ani-web contributors
// SPDX-License-Identifier: GPL-3.0-or-later

package history_test

import (
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/Cat-Ling/ani-web/internal/history"
)

func TestUserSyncStoreCrossDeviceReconciliationAndIsolation(t *testing.T) {
	t.Parallel()

	syncStore := history.NewUserSyncStore(filepath.Join(t.TempDir(), "users"))

	// Device A watches episode 3 up to 17:00 (1020s) at t=1000.
	mergedA, err := syncStore.Merge(101, []history.SyncEntry{
		{
			AniListID:   "154587",
			MiruroID:    "mir-frieren",
			Title:       "Frieren",
			Episode:     "3",
			Mode:        "sub",
			PositionSec: 1020,
			DurationSec: 1440,
			UpdatedAt:   1000,
			Episodes: map[string]history.SyncEpisode{
				"1": {PositionSec: 1400, DurationSec: 1440, Completed: true, UpdatedAt: 800},
				"3": {PositionSec: 1020, DurationSec: 1440, Completed: false, UpdatedAt: 1000},
			},
		},
	})
	if err != nil {
		t.Fatalf("Device A Merge: %v", err)
	}
	if len(mergedA) != 1 || mergedA[0].PositionSec != 1020 || mergedA[0].MaxCompletedEp != 1 {
		t.Fatalf("unexpected Device A merge result: %+v", mergedA)
	}

	// Device B (stale cache from t=900 at 05:00 = 300s) syncs: must NOT regress Device A's 1020s.
	mergedB, err := syncStore.Merge(101, []history.SyncEntry{
		{
			AniListID:   "154587",
			MiruroID:    "mir-frieren",
			Title:       "Frieren",
			Episode:     "3",
			PositionSec: 300,
			DurationSec: 1440,
			UpdatedAt:   900,
			Episodes: map[string]history.SyncEpisode{
				"3": {PositionSec: 300, DurationSec: 1440, Completed: false, UpdatedAt: 900},
			},
		},
	})
	if err != nil {
		t.Fatalf("Stale Device B Merge: %v", err)
	}
	if mergedB[0].PositionSec != 1020 || mergedB[0].Episodes["3"].PositionSec != 1020 {
		t.Fatalf("stale sync regressed progress: got %+v", mergedB[0])
	}

	// Device B advances to episode 4 at t=1100 and completes episode 3; Episode 3 completion stays monotonic.
	mergedB2, err := syncStore.Merge(101, []history.SyncEntry{
		{
			AniListID:   "154587",
			Episode:     "4",
			PositionSec: 600,
			DurationSec: 1440,
			UpdatedAt:   1100,
			Episodes: map[string]history.SyncEpisode{
				"3": {PositionSec: 1380, DurationSec: 1440, Completed: true, UpdatedAt: 1050},
				"4": {PositionSec: 600, DurationSec: 1440, Completed: false, UpdatedAt: 1100},
			},
		},
	})
	if err != nil {
		t.Fatalf("Device B2 Merge: %v", err)
	}
	if mergedB2[0].Episode != "4" || mergedB2[0].PositionSec != 600 || mergedB2[0].MaxCompletedEp != 3 || !mergedB2[0].Episodes["3"].Completed {
		t.Fatalf("unexpected Device B2 merge: %+v", mergedB2[0])
	}

	// Separate user 202 must not see user 101's progress.
	otherList, err := syncStore.List(202)
	if err != nil || len(otherList) != 0 {
		t.Fatalf("expected isolated empty sync list for user 202, got %+v (err=%v)", otherList, err)
	}

	// Delete records tombstone preventing stale re-uploads from resurrecting the entry.
	if err := syncStore.Delete(101, "154587"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	afterDel, delMap, err := syncStore.MergeWithDeleted(101, []history.SyncEntry{
		{AniListID: "154587", Episode: "3", PositionSec: 500, UpdatedAt: 1000},
	})
	if err != nil {
		t.Fatalf("MergeWithDeleted after delete: %v", err)
	}
	if len(afterDel) != 0 || delMap["154587"] == 0 {
		t.Fatalf("expected tombstone returned and stale resurrection blocked, got entries=%+v deleted=%+v", afterDel, delMap)
	}
	listEntries, listDel, err := syncStore.ListWithDeleted(101)
	if err != nil || len(listEntries) != 0 || listDel["154587"] == 0 {
		t.Fatalf("expected ListWithDeleted to include tombstone, got entries=%+v deleted=%+v err=%v", listEntries, listDel, err)
	}
}

func TestUserSyncStorePrefs(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	syncStore := history.NewUserSyncStore(dir)

	initial, err := syncStore.GetPrefs(101)
	if err != nil {
		t.Fatalf("GetPrefs initial: %v", err)
	}
	if initial != nil {
		t.Fatalf("expected nil initial prefs, got %+v", initial)
	}

	subOffFalse := false
	merged, err := syncStore.MergePrefs(101, history.UserPrefs{
		SubtitlePref: &history.SubtitlePref{
			Label:         "English (2)",
			Language:      "en",
			BaseLang:      "en",
			VariantNum:    2,
			SameLangIndex: 1,
		},
		SubtitleOff:       &subOffFalse,
		PreferredServer:   "megacloud",
		PreferredProvider: "zoro",
		UpdatedAt:         2000,
	})
	if err != nil {
		t.Fatalf("MergePrefs newer: %v", err)
	}
	if merged.PreferredServer != "megacloud" || merged.PreferredProvider != "zoro" || merged.SubtitlePref == nil || merged.SubtitlePref.VariantNum != 2 {
		t.Fatalf("unexpected merged prefs: %+v", merged)
	}

	// Older update must not clobber newer preferences (last-write-wins).
	subOffTrue := true
	staleMerged, err := syncStore.MergePrefs(101, history.UserPrefs{
		SubtitleOff:     &subOffTrue,
		PreferredServer: "kiwi",
		UpdatedAt:       1500,
	})
	if err != nil {
		t.Fatalf("MergePrefs older: %v", err)
	}
	if staleMerged.PreferredServer != "megacloud" || staleMerged.SubtitleOff == nil || *staleMerged.SubtitleOff {
		t.Fatalf("stale update overwrote newer prefs: %+v", staleMerged)
	}

	// Verify user isolation.
	otherPrefs, err := syncStore.GetPrefs(202)
	if err != nil {
		t.Fatalf("GetPrefs other user: %v", err)
	}
	if otherPrefs != nil {
		t.Fatalf("expected isolated nil prefs for user 202, got %+v", otherPrefs)
	}
}

func TestStoreAtomicPersistencePermissions(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	st := history.NewUserSyncStore(dir)

	var wg sync.WaitGroup
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			_, _ = st.Merge(101, []history.SyncEntry{{
				AniListID:   "1001",
				Title:       "Concurrent Show",
				Episode:     "1",
				PositionSec: float64(idx * 10),
				DurationSec: 1440,
			}})
			_, _ = st.List(101)
		}(i)
	}
	wg.Wait()

	p := filepath.Join(dir, "101.json")
	info, err := os.Stat(p)
	if err != nil {
		t.Fatalf("stat %s: %v", p, err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("%s perm = %o, want 0600", p, info.Mode().Perm())
	}
	entries, err := st.List(101)
	if err != nil || len(entries) != 1 || entries[0].AniListID != "1001" {
		t.Fatalf("unexpected persisted entries: %+v err=%v", entries, err)
	}
}

func TestUserSyncStoreAniSkipPrefsAndStatsMerge(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	st := history.NewUserSyncStore(dir)
	autoOn := true
	showMarkers := true

	merged1, err := st.MergePrefs(101, history.UserPrefs{
		UpdatedAt: 2000,
		AniSkip: &history.AniSkipPrefs{
			AutoSkip:    &autoOn,
			SubmitterID: "C2CACBE5-4247-4ED7-BB64-28E780DAF975",
			Categories: map[string]string{
				"op":       "auto",
				"mixed-op": "manual",
				"bogus":    "auto",
				"ed":       "invalid-mode",
			},
			ShowMarkers: &showMarkers,
			Stats: &history.AniSkipStats{
				Skipped:      5,
				TimeSavedSec: 450,
				Submitted:    1,
			},
		},
	})
	if err != nil {
		t.Fatalf("MergePrefs initial: %v", err)
	}
	if merged1.AniSkip == nil || merged1.AniSkip.SubmitterID != "c2cacbe5-4247-4ed7-bb64-28e780daf975" {
		t.Fatalf("expected lowercased valid UUID, got %+v", merged1.AniSkip)
	}
	if len(merged1.AniSkip.Categories) != 2 || merged1.AniSkip.Categories["op"] != "auto" || merged1.AniSkip.Categories["mixed-op"] != "manual" {
		t.Fatalf("expected sanitized categories, got %+v", merged1.AniSkip.Categories)
	}

	// Older timestamp still monotonically advances stats without clobbering newer settings or rejecting invalid UUID.
	autoOff := false
	merged2, err := st.MergePrefs(101, history.UserPrefs{
		UpdatedAt: 1500,
		AniSkip: &history.AniSkipPrefs{
			AutoSkip:    &autoOff,
			SubmitterID: "not-a-uuid",
			Stats: &history.AniSkipStats{
				Skipped:      9,
				TimeSavedSec: 300,
				Submitted:    2,
				Upvoted:      3,
			},
		},
	})
	if err != nil {
		t.Fatalf("MergePrefs stale stats: %v", err)
	}
	if merged2.AniSkip == nil || merged2.AniSkip.AutoSkip == nil || !*merged2.AniSkip.AutoSkip {
		t.Fatalf("expected newer AutoSkip=true preserved, got %+v", merged2.AniSkip)
	}
	if merged2.AniSkip.Stats == nil || merged2.AniSkip.Stats.Skipped != 9 || merged2.AniSkip.Stats.TimeSavedSec != 450 || merged2.AniSkip.Stats.Submitted != 2 || merged2.AniSkip.Stats.Upvoted != 3 {
		t.Fatalf("expected monotonic max stats merge, got %+v", merged2.AniSkip.Stats)
	}

	// Newer push with a different valid SubmitterID (e.g. logged-out ID then login) must NOT overwrite bound SubmitterID.
	merged3, err := st.MergePrefs(101, history.UserPrefs{
		UpdatedAt: 3000,
		AniSkip: &history.AniSkipPrefs{
			AutoSkip:    &autoOff,
			SubmitterID: "11111111-2222-4333-8444-555555555555",
			Stats: &history.AniSkipStats{
				Skipped: 12,
			},
		},
	})
	if err != nil {
		t.Fatalf("MergePrefs newer different UUID: %v", err)
	}
	if merged3.AniSkip == nil || merged3.AniSkip.SubmitterID != "c2cacbe5-4247-4ed7-bb64-28e780daf975" {
		t.Fatalf("expected bound SubmitterID to remain immutable, got %+v", merged3.AniSkip)
	}
	if merged3.AniSkip.AutoSkip == nil || *merged3.AniSkip.AutoSkip {
		t.Fatalf("expected newer AutoSkip=false applied, got %+v", merged3.AniSkip)
	}
	if merged3.AniSkip.Stats == nil || merged3.AniSkip.Stats.Skipped != 12 || merged3.AniSkip.Stats.TimeSavedSec != 450 {
		t.Fatalf("expected monotonic stats preserved on immutable merge, got %+v", merged3.AniSkip.Stats)
	}

	// User with existing prefs but empty SubmitterID binds on first valid UUID, then locks it.
	if _, err := st.MergePrefs(102, history.UserPrefs{
		UpdatedAt: 1000,
		AniSkip:   &history.AniSkipPrefs{AutoSkip: &autoOn},
	}); err != nil {
		t.Fatalf("MergePrefs user 102 seed: %v", err)
	}
	bound102, err := st.MergePrefs(102, history.UserPrefs{
		UpdatedAt: 1100,
		AniSkip:   &history.AniSkipPrefs{SubmitterID: "aaaaaaaa-bbbb-4ccc-8ddd-eeeeeeeeeeee"},
	})
	if err != nil {
		t.Fatalf("MergePrefs user 102 bind: %v", err)
	}
	if bound102.AniSkip == nil || bound102.AniSkip.SubmitterID != "aaaaaaaa-bbbb-4ccc-8ddd-eeeeeeeeeeee" {
		t.Fatalf("expected user 102 first UUID bind, got %+v", bound102.AniSkip)
	}
	relock102, err := st.MergePrefs(102, history.UserPrefs{
		UpdatedAt: 1200,
		AniSkip:   &history.AniSkipPrefs{SubmitterID: "99999999-8888-4777-8666-555555555555"},
	})
	if err != nil {
		t.Fatalf("MergePrefs user 102 relock attempt: %v", err)
	}
	if relock102.AniSkip == nil || relock102.AniSkip.SubmitterID != "aaaaaaaa-bbbb-4ccc-8ddd-eeeeeeeeeeee" {
		t.Fatalf("expected user 102 bound UUID to remain locked, got %+v", relock102.AniSkip)
	}
}
