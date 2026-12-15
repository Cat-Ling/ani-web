// SPDX-FileCopyrightText: 2026 ani-web contributors
// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/Cat-Ling/ani-web/internal/history"
)

const maxSyncSubsPerUser = 16

type syncEvent struct {
	Type         string `json:"type"`
	OriginClient string `json:"origin_client,omitempty"`
	TS           int64  `json:"ts"`
}

type syncHub struct {
	mu        sync.Mutex
	subs      map[int]map[chan syncEvent]uint64
	nextSeq   uint64
	done      chan struct{}
	closeOnce sync.Once
	closed    bool
}

func newSyncHub() *syncHub {
	return &syncHub{
		subs: make(map[int]map[chan syncEvent]uint64),
		done: make(chan struct{}),
	}
}

func (h *syncHub) Close() {
	if h == nil {
		return
	}
	h.closeOnce.Do(func() {
		close(h.done)
		h.mu.Lock()
		h.closed = true
		for uid, set := range h.subs {
			for ch := range set {
				close(ch)
			}
			delete(h.subs, uid)
		}
		h.mu.Unlock()
	})
}

func (h *syncHub) subscribe(userID int) (<-chan syncEvent, func()) {
	ch := make(chan syncEvent, 8)
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		close(ch)
		return ch, func() {}
	}
	set := h.subs[userID]
	if set == nil {
		set = make(map[chan syncEvent]uint64)
		h.subs[userID] = set
	}
	if len(set) >= maxSyncSubsPerUser {
		// Evict the oldest subscriber channel to keep per-user fan-out bounded.
		var oldestCh chan syncEvent
		var oldestSeq uint64
		for candidate, seq := range set {
			if oldestCh == nil || seq < oldestSeq {
				oldestCh = candidate
				oldestSeq = seq
			}
		}
		if oldestCh != nil {
			delete(set, oldestCh)
			close(oldestCh)
		}
	}
	h.nextSeq++
	set[ch] = h.nextSeq
	h.mu.Unlock()

	var once sync.Once
	unsub := func() {
		once.Do(func() {
			h.mu.Lock()
			if cur := h.subs[userID]; cur != nil {
				if _, ok := cur[ch]; ok {
					delete(cur, ch)
					close(ch)
				}
				if len(cur) == 0 {
					delete(h.subs, userID)
				}
			}
			h.mu.Unlock()
		})
	}
	return ch, unsub
}

func (h *syncHub) publish(userID int, ev syncEvent) {
	if h == nil || userID <= 0 {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return
	}
	set := h.subs[userID]
	for ch := range set {
		select {
		case ch <- ev:
		default:
		}
	}
}

func (s *Server) publishUserSyncEvent(userID int, evType, originClient string) {
	if s.syncHub == nil || userID <= 0 {
		return
	}
	s.syncHub.publish(userID, syncEvent{
		Type:         evType,
		OriginClient: strings.TrimSpace(originClient),
		TS:           time.Now().Unix(),
	})
}

func (s *Server) publishSessionSyncEvent(r *http.Request, evType string) {
	token, _, uid, _ := s.extractAuthSessionFull(r)
	if token == "" {
		return
	}
	if uid <= 0 {
		sum := sha256.Sum256([]byte(token))
		key := hex.EncodeToString(sum[:])
		if cachedID, ok := s.userIDCache.Get(key); ok && cachedID > 0 {
			uid = cachedID
		}
	}
	if uid > 0 {
		s.publishUserSyncEvent(uid, evType, r.Header.Get("X-Client-ID"))
	}
}

func (s *Server) resolveSessionUserID(r *http.Request) (userID int, csrfTok string, fromCookie bool, err error) {
	token, csrf, uid, fc := s.extractAuthSessionFull(r)
	if token == "" {
		return 0, "", false, errUnauthorized
	}
	if uid > 0 {
		return uid, csrf, fc, nil
	}

	sum := sha256.Sum256([]byte(token))
	key := hex.EncodeToString(sum[:])
	if cachedID, ok := s.userIDCache.Get(key); ok && cachedID > 0 {
		return cachedID, csrf, fc, nil
	}

	fetchedID, fetchErr := s.anilist.ViewerID(r.Context(), token)
	if fetchErr != nil || fetchedID <= 0 {
		return 0, csrf, fc, fetchErr
	}
	s.userIDCache.Set(key, fetchedID, 30*time.Minute)
	return fetchedID, csrf, fc, nil
}

func (s *Server) handleSyncEvents(w http.ResponseWriter, r *http.Request) {
	uid, _, _, err := s.resolveSessionUserID(r)
	if err != nil {
		if errors.Is(err, errUnauthorized) {
			writeError(w, http.StatusUnauthorized, "missing AniList session")
			return
		}
		s.writeAniListError(w, r, err)
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "private, no-store, no-transform")
	w.Header().Set("X-Accel-Buffering", "no")
	w.Header().Set("Vary", "Cookie, Authorization")

	rc := http.NewResponseController(w)
	ch, unsub := s.syncHub.subscribe(uid)
	defer unsub()

	readyPayload, _ := json.Marshal(map[string]any{"user_id": uid})
	_, _ = fmt.Fprintf(w, "event: ready\ndata: %s\n\n", readyPayload)
	_ = rc.Flush()

	ticker := time.NewTicker(25 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case <-s.syncHub.done:
			return
		case ev, ok := <-ch:
			if !ok {
				return
			}
			payload, mErr := json.Marshal(ev)
			if mErr != nil {
				continue
			}
			if _, wErr := fmt.Fprintf(w, "event: sync\ndata: %s\n\n", payload); wErr != nil {
				return
			}
			_ = rc.Flush()
		case <-ticker.C:
			if _, wErr := fmt.Fprint(w, ": ping\n\n"); wErr != nil {
				return
			}
			_ = rc.Flush()
		}
	}
}

func (s *Server) handleSyncProgressList(w http.ResponseWriter, r *http.Request) {
	uid, _, _, err := s.resolveSessionUserID(r)
	if err != nil {
		if errors.Is(err, errUnauthorized) {
			writeError(w, http.StatusUnauthorized, "missing AniList session")
			return
		}
		s.writeAniListError(w, r, err)
		return
	}

	entries, deleted, listErr := s.userSync.ListWithDeleted(uid)
	if listErr != nil {
		s.logger.Warn("sync progress list failed", "user_id", uid, "err", listErr)
		writeError(w, http.StatusInternalServerError, "failed to load synced progress")
		return
	}
	prefs, _ := s.userSync.GetPrefs(uid)

	resp := map[string]any{
		"user_id": uid,
		"entries": entries,
		"deleted": deleted,
	}
	if prefs != nil {
		resp["prefs"] = prefs
	}

	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Vary", "Cookie, Authorization")
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleSyncProgressUpsert(w http.ResponseWriter, r *http.Request) {
	uid, csrfTok, fromCookie, err := s.resolveSessionUserID(r)
	if err != nil {
		if errors.Is(err, errUnauthorized) {
			writeError(w, http.StatusUnauthorized, "missing AniList session")
			return
		}
		s.writeAniListError(w, r, err)
		return
	}
	if !s.requireSameOriginAndCSRF(w, r, csrfTok, fromCookie) {
		return
	}

	body, readErr := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if readErr != nil {
		if isMaxBytesErr(readErr) {
			writeError(w, http.StatusRequestEntityTooLarge, "request body too large")
			return
		}
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	trimmed := bytes.TrimSpace(body)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("{}")) {
		writeError(w, http.StatusBadRequest, "empty sync payload")
		return
	}

	var incoming []history.SyncEntry
	var batch struct {
		Entries []history.SyncEntry `json:"entries"`
	}
	if err := json.Unmarshal(trimmed, &batch); err == nil && batch.Entries != nil {
		incoming = batch.Entries
	} else {
		var single history.SyncEntry
		if err := json.Unmarshal(trimmed, &single); err != nil {
			writeError(w, http.StatusBadRequest, "invalid sync json payload")
			return
		}
		if strings.TrimSpace(single.MiruroID) == "" && strings.TrimSpace(single.AniListID) == "" && strings.TrimSpace(single.Title) == "" && strings.TrimSpace(single.Episode) == "" {
			writeError(w, http.StatusBadRequest, "empty sync entry")
			return
		}
		incoming = []history.SyncEntry{single}
	}

	merged, deleted, mergeErr := s.userSync.MergeWithDeleted(uid, incoming)
	if mergeErr != nil {
		s.logger.Warn("sync progress merge failed", "user_id", uid, "err", mergeErr)
		writeError(w, http.StatusInternalServerError, "failed to save synced progress")
		return
	}

	s.publishUserSyncEvent(uid, "progress", r.Header.Get("X-Client-ID"))

	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Vary", "Cookie, Authorization")
	writeJSON(w, http.StatusOK, map[string]any{
		"status":  "synced",
		"entries": merged,
		"deleted": deleted,
	})
}

func (s *Server) handleSyncProgressDelete(w http.ResponseWriter, r *http.Request) {
	uid, csrfTok, fromCookie, err := s.resolveSessionUserID(r)
	if err != nil {
		if errors.Is(err, errUnauthorized) {
			writeError(w, http.StatusUnauthorized, "missing AniList session")
			return
		}
		s.writeAniListError(w, r, err)
		return
	}
	if !s.requireSameOriginAndCSRF(w, r, csrfTok, fromCookie) {
		return
	}

	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		writeError(w, http.StatusBadRequest, "id is required")
		return
	}
	if delErr := s.userSync.Delete(uid, id); delErr != nil {
		s.logger.Warn("sync progress delete failed", "user_id", uid, "id", id, "err", delErr)
		writeError(w, http.StatusInternalServerError, "failed to delete synced progress")
		return
	}

	s.publishUserSyncEvent(uid, "progress", r.Header.Get("X-Client-ID"))

	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Vary", "Cookie, Authorization")
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

func (s *Server) handleSyncPrefsGet(w http.ResponseWriter, r *http.Request) {
	uid, _, _, err := s.resolveSessionUserID(r)
	if err != nil {
		if errors.Is(err, errUnauthorized) {
			writeError(w, http.StatusUnauthorized, "missing AniList session")
			return
		}
		s.writeAniListError(w, r, err)
		return
	}

	prefs, getErr := s.userSync.GetPrefs(uid)
	if getErr != nil {
		s.logger.Warn("sync prefs get failed", "user_id", uid, "err", getErr)
		writeError(w, http.StatusInternalServerError, "failed to load synced preferences")
		return
	}

	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Vary", "Cookie, Authorization")
	writeJSON(w, http.StatusOK, map[string]any{
		"user_id": uid,
		"prefs":   prefs,
	})
}

func (s *Server) handleSyncPrefsSave(w http.ResponseWriter, r *http.Request) {
	uid, csrfTok, fromCookie, err := s.resolveSessionUserID(r)
	if err != nil {
		if errors.Is(err, errUnauthorized) {
			writeError(w, http.StatusUnauthorized, "missing AniList session")
			return
		}
		s.writeAniListError(w, r, err)
		return
	}
	if !s.requireSameOriginAndCSRF(w, r, csrfTok, fromCookie) {
		return
	}

	var incoming history.UserPrefs
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<14)).Decode(&incoming); err != nil {
		if isMaxBytesErr(err) {
			writeError(w, http.StatusRequestEntityTooLarge, "request body too large")
			return
		}
		writeError(w, http.StatusBadRequest, "invalid json payload")
		return
	}

	merged, mergeErr := s.userSync.MergePrefs(uid, incoming)
	if mergeErr != nil {
		s.logger.Warn("sync prefs save failed", "user_id", uid, "err", mergeErr)
		writeError(w, http.StatusInternalServerError, "failed to save synced preferences")
		return
	}

	s.publishUserSyncEvent(uid, "prefs", r.Header.Get("X-Client-ID"))

	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Vary", "Cookie, Authorization")
	writeJSON(w, http.StatusOK, map[string]any{
		"status": "synced",
		"prefs":  merged,
	})
}

func (s *Server) handleSyncNotify(w http.ResponseWriter, r *http.Request) {
	uid, csrfTok, fromCookie, err := s.resolveSessionUserID(r)
	if err != nil {
		if errors.Is(err, errUnauthorized) {
			writeError(w, http.StatusUnauthorized, "missing AniList session")
			return
		}
		s.writeAniListError(w, r, err)
		return
	}
	if !s.requireSameOriginAndCSRF(w, r, csrfTok, fromCookie) {
		return
	}
	var body struct {
		Type string `json:"type"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil {
		if isMaxBytesErr(err) {
			writeError(w, http.StatusRequestEntityTooLarge, "request body too large")
			return
		}
		writeError(w, http.StatusBadRequest, "invalid json payload")
		return
	}
	evType := strings.ToLower(strings.TrimSpace(body.Type))
	switch evType {
	case "list", "favorite", "activity", "progress":
	default:
		evType = "list"
	}
	s.publishUserSyncEvent(uid, evType, r.Header.Get("X-Client-ID"))
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Vary", "Cookie, Authorization")
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}
