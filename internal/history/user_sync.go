// SPDX-FileCopyrightText: 2026 ani-web contributors
// SPDX-License-Identifier: GPL-3.0-or-later

package history

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	maxSyncEntries       = 200
	tombstoneRetention   = 90 * 24 * time.Hour
	sameEpPositionWindow = 2
)

// SyncEpisode tracks playback progress and completion for one episode.
type SyncEpisode struct {
	PositionSec float64 `json:"position_sec"`
	DurationSec float64 `json:"duration_sec"`
	Completed   bool    `json:"completed"`
	UpdatedAt   int64   `json:"updated_at"`
}

// SyncEntry represents per-anime cross-device watch progress for an authenticated user.
type SyncEntry struct {
	AniListID       string                 `json:"anilist_id"`
	MiruroID        string                 `json:"miruro_id,omitempty"`
	Title           string                 `json:"title"`
	Episode         string                 `json:"episode"`
	Mode            string                 `json:"mode,omitempty"`
	PositionSec     float64                `json:"position_sec,omitempty"`
	DurationSec     float64                `json:"duration_sec,omitempty"`
	PosterURL       string                 `json:"poster_url,omitempty"`
	BannerURL       string                 `json:"banner_url,omitempty"`
	IsAdult         bool                   `json:"is_adult,omitempty"`
	MaxCompletedEp  int                    `json:"max_completed_ep,omitempty"`
	SyncedAniListEp int                    `json:"synced_anilist_ep,omitempty"`
	UpdatedAt       int64                  `json:"updated_at"`
	Episodes        map[string]SyncEpisode `json:"episodes,omitempty"`
}

// SubtitlePref stores the user's preferred subtitle language and variant.
type SubtitlePref struct {
	Label         string `json:"label,omitempty"`
	Language      string `json:"language,omitempty"`
	BaseLang      string `json:"base_lang,omitempty"`
	VariantNum    int    `json:"variant_num,omitempty"`
	SameLangIndex int    `json:"same_lang_index,omitempty"`
}

// AniSkipStats tracks personal contribution and skip statistics attached to the user's account.
type AniSkipStats struct {
	Skipped      int   `json:"skipped,omitempty"`
	TimeSavedSec int64 `json:"time_saved_sec,omitempty"`
	Submitted    int   `json:"submitted,omitempty"`
	Upvoted      int   `json:"upvoted,omitempty"`
	Downvoted    int   `json:"downvoted,omitempty"`
}

// AniSkipPrefs stores SponsorBlock-style AniSkip settings and submitter identity per user.
type AniSkipPrefs struct {
	AutoSkip          *bool             `json:"auto_skip,omitempty"`
	SubmitterID       string            `json:"submitter_id,omitempty"`
	Categories        map[string]string `json:"categories,omitempty"`
	ShowMarkers       *bool             `json:"show_markers,omitempty"`
	ShowVoteOnOverlay *bool             `json:"show_vote_on_overlay,omitempty"`
	ShowUndoToast     *bool             `json:"show_undo_toast,omitempty"`
	ShowSubmitButton  *bool             `json:"show_submit_button,omitempty"`
	Stats             *AniSkipStats     `json:"stats,omitempty"`
}

// UserPrefs stores cross-device playback preferences for an authenticated user.
type UserPrefs struct {
	SubtitlePref      *SubtitlePref `json:"subtitle_pref,omitempty"`
	SubtitleOff       *bool         `json:"subtitle_off,omitempty"`
	PreferredServer   string        `json:"preferred_server,omitempty"`
	PreferredProvider string        `json:"preferred_provider,omitempty"`
	AniSkip           *AniSkipPrefs `json:"aniskip,omitempty"`
	UpdatedAt         int64         `json:"updated_at"`
}

type userSyncFile struct {
	Entries map[string]SyncEntry `json:"entries"`
	Deleted map[string]int64     `json:"deleted,omitempty"`
	Prefs   *UserPrefs           `json:"prefs,omitempty"`
}

// UserSyncStore persists cross-device watch progress per authenticated AniList user ID.
type UserSyncStore struct {
	baseDir string
	mu      sync.Mutex
	locks   map[int]*sync.Mutex
}

// NewUserSyncStore creates a UserSyncStore storing per-user JSON files in baseDir.
func NewUserSyncStore(baseDir string) *UserSyncStore {
	return &UserSyncStore{
		baseDir: strings.TrimSpace(baseDir),
		locks:   make(map[int]*sync.Mutex),
	}
}

func (s *UserSyncStore) userLock(userID int) *sync.Mutex {
	s.mu.Lock()
	defer s.mu.Unlock()
	l, ok := s.locks[userID]
	if !ok {
		l = &sync.Mutex{}
		s.locks[userID] = l
	}
	return l
}

func (s *UserSyncStore) userPath(userID int) (string, error) {
	if userID <= 0 {
		return "", errors.New("invalid user id")
	}
	if s.baseDir == "" {
		return "", errors.New("user sync base directory not configured")
	}
	return filepath.Join(s.baseDir, strconv.Itoa(userID)+".json"), nil
}

// List returns the user's synced entries ordered most-recent first.
func (s *UserSyncStore) List(userID int) ([]SyncEntry, error) {
	entries, _, err := s.ListWithDeleted(userID)
	return entries, err
}

// ListWithDeleted returns the user's synced entries ordered most-recent first
// along with active deletion tombstones keyed by normalized anime/miruro ID.
func (s *UserSyncStore) ListWithDeleted(userID int) ([]SyncEntry, map[string]int64, error) {
	path, err := s.userPath(userID)
	if err != nil {
		return nil, nil, err
	}
	ul := s.userLock(userID)
	ul.Lock()
	defer ul.Unlock()

	doc, err := readUserSyncFile(path)
	if err != nil {
		return nil, nil, err
	}
	return sortedSyncEntries(doc.Entries), maps.Clone(doc.Deleted), nil
}

// Merge integrates incoming watch progress from a client device using per-episode
// timestamp reconciliation and returns the resulting sorted entry list.
func (s *UserSyncStore) Merge(userID int, incoming []SyncEntry) ([]SyncEntry, error) {
	entries, _, err := s.MergeWithDeleted(userID, incoming)
	return entries, err
}

// MergeWithDeleted integrates incoming watch progress and returns both the
// resulting sorted entry list and active deletion tombstones.
func (s *UserSyncStore) MergeWithDeleted(userID int, incoming []SyncEntry) ([]SyncEntry, map[string]int64, error) {
	path, err := s.userPath(userID)
	if err != nil {
		return nil, nil, err
	}
	ul := s.userLock(userID)
	ul.Lock()
	defer ul.Unlock()

	doc, err := readUserSyncFile(path)
	if err != nil {
		return nil, nil, err
	}

	nowSec := time.Now().Unix()
	changed := false

	for _, raw := range incoming {
		inc, key, ok := normalizeSyncEntry(raw, nowSec)
		if !ok {
			continue
		}

		// Check tombstone under primary key (and miruro key if upgrading).
		if delTS, hasDel := doc.Deleted[key]; hasDel {
			if inc.UpdatedAt <= delTS {
				continue
			}
			delete(doc.Deleted, key)
			changed = true
		}

		existing, found := doc.Entries[key]
		if !found && inc.AniListID != "" && inc.MiruroID != "" {
			mKey := "m:" + inc.MiruroID
			if prevM, okM := doc.Entries[mKey]; okM {
				existing = prevM
				found = true
				delete(doc.Entries, mKey)
			}
		}

		if !found {
			doc.Entries[key] = inc
		} else {
			doc.Entries[key] = mergeSyncEntries(existing, inc)
		}
		changed = true
	}

	if pruneUserSyncDoc(&doc, nowSec) {
		changed = true
	}

	if changed {
		if err := writeUserSyncFile(path, doc); err != nil {
			return nil, nil, err
		}
	}

	return sortedSyncEntries(doc.Entries), maps.Clone(doc.Deleted), nil
}

// Delete removes a synced anime entry for userID and records a deletion tombstone
// so stale client caches do not re-upload the removed item.
func (s *UserSyncStore) Delete(userID int, id string) error {
	path, err := s.userPath(userID)
	if err != nil {
		return err
	}
	target := strings.TrimSpace(id)
	if target == "" {
		return errors.New("sync delete: empty id")
	}
	normAL := normalizeAniListID(target)

	ul := s.userLock(userID)
	ul.Lock()
	defer ul.Unlock()

	doc, err := readUserSyncFile(path)
	if err != nil {
		return err
	}

	nowSec := time.Now().Unix()
	for k, e := range doc.Entries {
		if k == target ||
			(normAL != "" && e.AniListID == normAL) ||
			(e.MiruroID != "" && (e.MiruroID == target || k == "m:"+target)) {
			delete(doc.Entries, k)
			doc.Deleted[k] = nowSec
		}
	}
	if normAL != "" {
		doc.Deleted[normAL] = nowSec
	} else {
		doc.Deleted["m:"+target] = nowSec
	}

	return writeUserSyncFile(path, doc)
}

// GetPrefs returns the user's stored playback preferences, or nil if unset.
func (s *UserSyncStore) GetPrefs(userID int) (*UserPrefs, error) {
	path, err := s.userPath(userID)
	if err != nil {
		return nil, err
	}
	ul := s.userLock(userID)
	ul.Lock()
	defer ul.Unlock()

	doc, err := readUserSyncFile(path)
	if err != nil {
		return nil, err
	}
	if doc.Prefs == nil {
		return nil, nil
	}
	cp := cloneUserPrefs(*doc.Prefs)
	return &cp, nil
}

// MergePrefs updates user playback preferences using last-write-wins timestamp reconciliation.
func (s *UserSyncStore) MergePrefs(userID int, incoming UserPrefs) (UserPrefs, error) {
	path, err := s.userPath(userID)
	if err != nil {
		return UserPrefs{}, err
	}
	ul := s.userLock(userID)
	ul.Lock()
	defer ul.Unlock()

	doc, err := readUserSyncFile(path)
	if err != nil {
		return UserPrefs{}, err
	}

	nowSec := time.Now().Unix()
	inc := sanitizeUserPrefs(incoming, nowSec)
	if doc.Prefs == nil || inc.UpdatedAt >= doc.Prefs.UpdatedAt {
		merged := UserPrefs{UpdatedAt: inc.UpdatedAt}
		if doc.Prefs != nil {
			merged = cloneUserPrefs(*doc.Prefs)
			merged.UpdatedAt = inc.UpdatedAt
		}
		if inc.SubtitlePref != nil {
			cp := *inc.SubtitlePref
			merged.SubtitlePref = &cp
		}
		if inc.SubtitleOff != nil {
			b := *inc.SubtitleOff
			merged.SubtitleOff = &b
		}
		if inc.PreferredServer != "" {
			merged.PreferredServer = inc.PreferredServer
			merged.PreferredProvider = inc.PreferredProvider
		}
		if inc.AniSkip != nil {
			merged.AniSkip = mergeAniSkipPrefs(merged.AniSkip, inc.AniSkip, true)
		}
		doc.Prefs = &merged
		if err := writeUserSyncFile(path, doc); err != nil {
			return UserPrefs{}, err
		}
	} else if inc.AniSkip != nil && (inc.AniSkip.Stats != nil || inc.AniSkip.SubmitterID != "") {
		// Even on stale timestamp races across devices, preserve monotonic stats and missing SubmitterID.
		merged := cloneUserPrefs(*doc.Prefs)
		nextAni := mergeAniSkipPrefs(merged.AniSkip, inc.AniSkip, false)
		if !aniSkipEqual(merged.AniSkip, nextAni) {
			merged.AniSkip = nextAni
			doc.Prefs = &merged
			if err := writeUserSyncFile(path, doc); err != nil {
				return UserPrefs{}, err
			}
		}
	}
	return cloneUserPrefs(*doc.Prefs), nil
}

func cloneAniSkipPrefs(p *AniSkipPrefs) *AniSkipPrefs {
	if p == nil {
		return nil
	}
	cp := *p
	if p.AutoSkip != nil {
		b := *p.AutoSkip
		cp.AutoSkip = &b
	}
	if p.ShowMarkers != nil {
		b := *p.ShowMarkers
		cp.ShowMarkers = &b
	}
	if p.ShowVoteOnOverlay != nil {
		b := *p.ShowVoteOnOverlay
		cp.ShowVoteOnOverlay = &b
	}
	if p.ShowUndoToast != nil {
		b := *p.ShowUndoToast
		cp.ShowUndoToast = &b
	}
	if p.ShowSubmitButton != nil {
		b := *p.ShowSubmitButton
		cp.ShowSubmitButton = &b
	}
	if p.Categories != nil {
		cp.Categories = maps.Clone(p.Categories)
	}
	if p.Stats != nil {
		st := *p.Stats
		cp.Stats = &st
	}
	return &cp
}

func cloneUserPrefs(p UserPrefs) UserPrefs {
	out := p
	if p.SubtitlePref != nil {
		cp := *p.SubtitlePref
		out.SubtitlePref = &cp
	}
	if p.SubtitleOff != nil {
		b := *p.SubtitleOff
		out.SubtitleOff = &b
	}
	if p.AniSkip != nil {
		out.AniSkip = cloneAniSkipPrefs(p.AniSkip)
	}
	return out
}

func sanitizeUserPrefs(in UserPrefs, nowSec int64) UserPrefs {
	out := UserPrefs{
		PreferredServer:   clampPrefStr(in.PreferredServer, 120),
		PreferredProvider: clampPrefStr(in.PreferredProvider, 120),
		UpdatedAt:         in.UpdatedAt,
	}
	if out.UpdatedAt <= 0 {
		out.UpdatedAt = nowSec
	}
	if in.SubtitleOff != nil {
		b := *in.SubtitleOff
		out.SubtitleOff = &b
	}
	if in.SubtitlePref != nil {
		out.SubtitlePref = &SubtitlePref{
			Label:         clampPrefStr(in.SubtitlePref.Label, 120),
			Language:      clampPrefStr(in.SubtitlePref.Language, 40),
			BaseLang:      clampPrefStr(in.SubtitlePref.BaseLang, 40),
			VariantNum:    max(0, min(99, in.SubtitlePref.VariantNum)),
			SameLangIndex: max(0, min(99, in.SubtitlePref.SameLangIndex)),
		}
	}
	if in.AniSkip != nil {
		out.AniSkip = sanitizeAniSkipPrefs(in.AniSkip)
	}
	return out
}

func sanitizeAniSkipPrefs(in *AniSkipPrefs) *AniSkipPrefs {
	if in == nil {
		return nil
	}
	out := &AniSkipPrefs{
		SubmitterID: sanitizeUUID(in.SubmitterID),
	}
	if in.AutoSkip != nil {
		b := *in.AutoSkip
		out.AutoSkip = &b
	}
	if in.ShowMarkers != nil {
		b := *in.ShowMarkers
		out.ShowMarkers = &b
	}
	if in.ShowVoteOnOverlay != nil {
		b := *in.ShowVoteOnOverlay
		out.ShowVoteOnOverlay = &b
	}
	if in.ShowUndoToast != nil {
		b := *in.ShowUndoToast
		out.ShowUndoToast = &b
	}
	if in.ShowSubmitButton != nil {
		b := *in.ShowSubmitButton
		out.ShowSubmitButton = &b
	}
	if len(in.Categories) > 0 {
		cats := make(map[string]string, 5)
		for k, v := range in.Categories {
			key := strings.ToLower(strings.TrimSpace(k))
			switch key {
			case "op", "mixed-op", "ed", "mixed-ed", "recap":
			default:
				continue
			}
			val := strings.ToLower(strings.TrimSpace(v))
			switch val {
			case "auto", "manual", "off":
				cats[key] = val
			}
		}
		if len(cats) > 0 {
			out.Categories = cats
		}
	}
	if in.Stats != nil {
		out.Stats = &AniSkipStats{
			Skipped:      max(0, min(1_000_000, in.Stats.Skipped)),
			TimeSavedSec: max(int64(0), min(int64(1_000_000_000), in.Stats.TimeSavedSec)),
			Submitted:    max(0, min(1_000_000, in.Stats.Submitted)),
			Upvoted:      max(0, min(1_000_000, in.Stats.Upvoted)),
			Downvoted:    max(0, min(1_000_000, in.Stats.Downvoted)),
		}
	}
	return out
}

func mergeAniSkipPrefs(cur, inc *AniSkipPrefs, overwriteSettings bool) *AniSkipPrefs {
	if inc == nil {
		return cloneAniSkipPrefs(cur)
	}
	merged := cloneAniSkipPrefs(cur)
	if merged == nil {
		merged = &AniSkipPrefs{}
	}
	if overwriteSettings {
		if inc.AutoSkip != nil {
			b := *inc.AutoSkip
			merged.AutoSkip = &b
		}
		if inc.ShowMarkers != nil {
			b := *inc.ShowMarkers
			merged.ShowMarkers = &b
		}
		if inc.ShowVoteOnOverlay != nil {
			b := *inc.ShowVoteOnOverlay
			merged.ShowVoteOnOverlay = &b
		}
		if inc.ShowUndoToast != nil {
			b := *inc.ShowUndoToast
			merged.ShowUndoToast = &b
		}
		if inc.ShowSubmitButton != nil {
			b := *inc.ShowSubmitButton
			merged.ShowSubmitButton = &b
		}
		if len(inc.Categories) > 0 {
			if merged.Categories == nil {
				merged.Categories = make(map[string]string, 5)
			}
			maps.Copy(merged.Categories, inc.Categories)
		}
	}
	// SubmitterID is immutable once bound to an account; only bind when unset.
	if merged.SubmitterID == "" && inc.SubmitterID != "" {
		merged.SubmitterID = inc.SubmitterID
	}

	if inc.Stats != nil {
		st := AniSkipStats{}
		if merged.Stats != nil {
			st = *merged.Stats
		}
		st.Skipped = max(st.Skipped, inc.Stats.Skipped)
		st.TimeSavedSec = max(st.TimeSavedSec, inc.Stats.TimeSavedSec)
		st.Submitted = max(st.Submitted, inc.Stats.Submitted)
		st.Upvoted = max(st.Upvoted, inc.Stats.Upvoted)
		st.Downvoted = max(st.Downvoted, inc.Stats.Downvoted)
		merged.Stats = &st
	}
	return merged
}

func aniSkipEqual(a, b *AniSkipPrefs) bool {
	if a == nil || b == nil {
		return a == b
	}
	if a.SubmitterID != b.SubmitterID || !maps.Equal(a.Categories, b.Categories) {
		return false
	}
	if !boolPtrEqual(a.AutoSkip, b.AutoSkip) ||
		!boolPtrEqual(a.ShowMarkers, b.ShowMarkers) ||
		!boolPtrEqual(a.ShowVoteOnOverlay, b.ShowVoteOnOverlay) ||
		!boolPtrEqual(a.ShowUndoToast, b.ShowUndoToast) ||
		!boolPtrEqual(a.ShowSubmitButton, b.ShowSubmitButton) {
		return false
	}
	if (a.Stats == nil) != (b.Stats == nil) {
		return false
	}
	return a.Stats == nil || *a.Stats == *b.Stats
}

func boolPtrEqual(a, b *bool) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

func sanitizeUUID(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	if len(s) != 36 {
		return ""
	}
	for i := 0; i < 36; i++ {
		c := s[i]
		switch i {
		case 8, 13, 18, 23:
			if c != '-' {
				return ""
			}
		default:
			if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
				return ""
			}
		}
	}
	return s
}

func clampPrefStr(s string, maxLen int) string {
	s = strings.TrimSpace(s)
	if len(s) <= maxLen {
		return s
	}
	runes := []rune(s)
	if len(runes) <= maxLen {
		return s
	}
	return string(runes[:maxLen])
}

func syncEntryKey(alID, miruroID string) string {
	if alID != "" {
		return alID
	}
	if miruroID != "" {
		return "m:" + miruroID
	}
	return ""
}

func normalizeSyncEntry(raw SyncEntry, nowSec int64) (SyncEntry, string, bool) {
	al := normalizeAniListID(raw.AniListID)
	mid := strings.TrimSpace(raw.MiruroID)
	key := syncEntryKey(al, mid)
	if key == "" {
		return SyncEntry{}, "", false
	}

	ep := strings.TrimSpace(raw.Episode)
	if ep == "" {
		ep = "1"
	}
	updatedAt := raw.UpdatedAt
	if updatedAt <= 0 {
		updatedAt = nowSec
	}

	pos := maxFloat0(raw.PositionSec)
	dur := maxFloat0(raw.DurationSec)
	mode := strings.ToLower(strings.TrimSpace(raw.Mode))
	if mode != "sub" && mode != "dub" {
		mode = ""
	}

	maxComp := max(0, raw.MaxCompletedEp)
	syncedAL := max(0, raw.SyncedAniListEp)

	eps := make(map[string]SyncEpisode, len(raw.Episodes)+1)
	for k, v := range raw.Episodes {
		ek := strings.TrimSpace(k)
		if ek == "" {
			continue
		}
		epUpd := v.UpdatedAt
		if epUpd <= 0 {
			epUpd = updatedAt
		}
		epPos := maxFloat0(v.PositionSec)
		epDur := maxFloat0(v.DurationSec)
		comp := v.Completed || (epDur > 30 && epPos/epDur >= 0.80)
		eps[ek] = SyncEpisode{
			PositionSec: epPos,
			DurationSec: epDur,
			Completed:   comp,
			UpdatedAt:   epUpd,
		}
		if comp {
			if n, err := strconv.Atoi(ek); err == nil && n > maxComp {
				maxComp = n
			}
		}
	}

	if _, exists := eps[ep]; !exists && (pos > 0 || dur > 0) {
		comp := dur > 30 && pos/dur >= 0.80
		eps[ep] = SyncEpisode{
			PositionSec: pos,
			DurationSec: dur,
			Completed:   comp,
			UpdatedAt:   updatedAt,
		}
		if comp {
			if n, err := strconv.Atoi(ep); err == nil && n > maxComp {
				maxComp = n
			}
		}
	}

	if curRec, ok := eps[ep]; ok && curRec.UpdatedAt >= updatedAt {
		if curRec.PositionSec > pos || curRec.UpdatedAt > updatedAt {
			pos = curRec.PositionSec
			dur = curRec.DurationSec
		}
	}

	out := SyncEntry{
		AniListID:       al,
		MiruroID:        mid,
		Title:           sanitizeTitle(raw.Title),
		Episode:         sanitizeTitle(ep),
		Mode:            mode,
		PositionSec:     pos,
		DurationSec:     dur,
		PosterURL:       strings.TrimSpace(raw.PosterURL),
		BannerURL:       strings.TrimSpace(raw.BannerURL),
		IsAdult:         raw.IsAdult,
		MaxCompletedEp:  maxComp,
		SyncedAniListEp: syncedAL,
		UpdatedAt:       updatedAt,
		Episodes:        eps,
	}
	return out, key, true
}

func mergeSyncEntries(a, b SyncEntry) SyncEntry {
	newer, older := a, b
	if b.UpdatedAt > a.UpdatedAt {
		newer, older = b, a
	}

	merged := SyncEntry{
		AniListID:       firstNonEmptyStr(newer.AniListID, older.AniListID),
		MiruroID:        firstNonEmptyStr(newer.MiruroID, older.MiruroID),
		Title:           firstNonEmptyStr(newer.Title, older.Title),
		Episode:         firstNonEmptyStr(newer.Episode, older.Episode),
		Mode:            firstNonEmptyStr(newer.Mode, older.Mode),
		PositionSec:     newer.PositionSec,
		DurationSec:     newer.DurationSec,
		PosterURL:       firstNonEmptyStr(newer.PosterURL, older.PosterURL),
		BannerURL:       firstNonEmptyStr(newer.BannerURL, older.BannerURL),
		IsAdult:         a.IsAdult || b.IsAdult,
		MaxCompletedEp:  max(a.MaxCompletedEp, b.MaxCompletedEp),
		SyncedAniListEp: max(a.SyncedAniListEp, b.SyncedAniListEp),
		UpdatedAt:       max(a.UpdatedAt, b.UpdatedAt),
		Episodes:        make(map[string]SyncEpisode, len(a.Episodes)+len(b.Episodes)),
	}

	// Same episode with near-identical timestamps: keep the further playback point.
	if a.Episode == b.Episode && absInt64(a.UpdatedAt-b.UpdatedAt) <= sameEpPositionWindow {
		if older.PositionSec > merged.PositionSec {
			merged.PositionSec = older.PositionSec
			if older.DurationSec > 0 {
				merged.DurationSec = older.DurationSec
			}
		}
	}

	maps.Copy(merged.Episodes, a.Episodes)
	for epKey, bEp := range b.Episodes {
		aEp, exists := merged.Episodes[epKey]
		if !exists {
			merged.Episodes[epKey] = bEp
		} else {
			winEp := aEp
			loseEp := bEp
			if bEp.UpdatedAt > aEp.UpdatedAt {
				winEp, loseEp = bEp, aEp
			} else if bEp.UpdatedAt == aEp.UpdatedAt && bEp.PositionSec > aEp.PositionSec {
				winEp, loseEp = bEp, aEp
			} else if absInt64(bEp.UpdatedAt-aEp.UpdatedAt) <= sameEpPositionWindow && loseEp.PositionSec > winEp.PositionSec {
				winEp.PositionSec = loseEp.PositionSec
				if loseEp.DurationSec > 0 {
					winEp.DurationSec = loseEp.DurationSec
				}
			}
			winEp.Completed = aEp.Completed || bEp.Completed
			if winEp.DurationSec == 0 && loseEp.DurationSec > 0 {
				winEp.DurationSec = loseEp.DurationSec
			}
			merged.Episodes[epKey] = winEp
		}
	}

	for epKey, epRec := range merged.Episodes {
		if epRec.Completed {
			if n, err := strconv.Atoi(epKey); err == nil && n > merged.MaxCompletedEp {
				merged.MaxCompletedEp = n
			}
		}
	}

	if curEp, ok := merged.Episodes[merged.Episode]; ok {
		if curEp.UpdatedAt >= merged.UpdatedAt || absInt64(curEp.UpdatedAt-merged.UpdatedAt) <= sameEpPositionWindow {
			if curEp.PositionSec > merged.PositionSec || curEp.UpdatedAt > merged.UpdatedAt {
				merged.PositionSec = curEp.PositionSec
				if curEp.DurationSec > 0 {
					merged.DurationSec = curEp.DurationSec
				}
			}
		}
	}

	return merged
}

func sortedSyncEntries(entries map[string]SyncEntry) []SyncEntry {
	out := make([]SyncEntry, 0, len(entries))
	for _, e := range entries {
		out = append(out, e)
	}
	slices.SortFunc(out, func(a, b SyncEntry) int {
		if a.UpdatedAt != b.UpdatedAt {
			if b.UpdatedAt > a.UpdatedAt {
				return 1
			}
			return -1
		}
		return strings.Compare(a.AniListID+a.MiruroID, b.AniListID+b.MiruroID)
	})
	return out
}

func pruneUserSyncDoc(doc *userSyncFile, nowSec int64) bool {
	changed := false
	cutoff := nowSec - int64(tombstoneRetention.Seconds())
	for k, ts := range doc.Deleted {
		if ts < cutoff {
			delete(doc.Deleted, k)
			changed = true
		}
	}
	if len(doc.Entries) > maxSyncEntries {
		sorted := sortedSyncEntries(doc.Entries)
		kept := make(map[string]SyncEntry, maxSyncEntries)
		for _, e := range sorted[:maxSyncEntries] {
			kept[syncEntryKey(e.AniListID, e.MiruroID)] = e
		}
		doc.Entries = kept
		changed = true
	}
	return changed
}

func readUserSyncFile(path string) (userSyncFile, error) {
	doc := userSyncFile{
		Entries: map[string]SyncEntry{},
		Deleted: map[string]int64{},
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return doc, nil
		}
		return doc, fmt.Errorf("read user sync %s: %w", path, err)
	}
	if len(strings.TrimSpace(string(data))) == 0 {
		return doc, nil
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return doc, fmt.Errorf("parse user sync %s: %w", path, err)
	}
	if doc.Entries == nil {
		doc.Entries = map[string]SyncEntry{}
	}
	if doc.Deleted == nil {
		doc.Deleted = map[string]int64{}
	}
	return doc, nil
}

func writeUserSyncFile(path string, doc userSyncFile) error {
	data, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal user sync: %w", err)
	}
	data = append(data, '\n')
	return atomicWriteFile(path, data, 0o600)
}

func firstNonEmptyStr(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return a
	}
	return b
}

func maxFloat0(v float64) float64 {
	if v < 0 {
		return 0
	}
	return v
}

func absInt64(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}

func atomicWriteFile(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create dir %s: %w", dir, err)
	}

	tmp, err := os.CreateTemp(dir, ".ani-web-*")
	if err != nil {
		return fmt.Errorf("create temp file in %s: %w", dir, err)
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()

	if err := tmp.Chmod(perm); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("chmod temp file: %w", err)
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write temp file: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("sync temp file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temp file: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("rename temp file to %s: %w", path, err)
	}
	cleanup = false
	return nil
}

func normalizeAniListID(raw string) string {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "al:")
	if idx := strings.IndexByte(s, ':'); idx >= 0 {
		s = s[:idx]
	}
	return strings.TrimSpace(s)
}

func sanitizeTitle(raw string) string {
	s := strings.NewReplacer("\n", " ", "\r", " ", "\t", " ").Replace(raw)
	return strings.TrimSpace(s)
}
