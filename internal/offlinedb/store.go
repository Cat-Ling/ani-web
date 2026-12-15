// SPDX-FileCopyrightText: 2026 ani-web contributors
// SPDX-License-Identifier: GPL-3.0-or-later

package offlinedb

import (
	"context"
	"crypto/sha256"
	"encoding/gob"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Cat-Ling/ani-web/internal/httpx"
	"github.com/klauspost/compress/zstd"
)

const (
	indexFileName = "index.gob.zst"
	metaFileName  = "meta.json"
)

// Store manages the local preprocessed anime-offline-database snapshot,
// atomic disk cache, and conditional background auto-updates.
type Store struct {
	cfg            Config
	dir            string
	httpClient     *http.Client
	usingSafeHTTP  bool
	snap           atomic.Pointer[snapshot]
	updateMu       sync.Mutex
	updating       atomic.Bool
	lastErrMu      sync.Mutex
	lastErr        string
	lastCheckedAt  atomic.Int64
}

type gobPayload struct {
	Version int
	Records []Record
	Meta    Meta
}

// NewStore creates a configured Store rooted at cfg.CacheDir/offlinedb.
func NewStore(cfg Config) *Store {
	if strings.TrimSpace(cfg.SourceURL) == "" {
		cfg.SourceURL = DefaultSourceURL
	}
	if cfg.UpdateInterval <= 0 {
		cfg.UpdateInterval = DefaultUpdateInterval
	} else if cfg.UpdateInterval < time.Hour && cfg.HTTPClient == nil {
		cfg.UpdateInterval = time.Hour
	}
	if cfg.MinRecords <= 0 {
		if cfg.HTTPClient == nil && strings.TrimSpace(cfg.SourceURL) == DefaultSourceURL {
			cfg.MinRecords = 100
		} else {
			cfg.MinRecords = 1
		}
	}
	if cfg.Logger == nil {
		cfg.Logger = slog.Default()
	}

	dir := ""
	if strings.TrimSpace(cfg.CacheDir) != "" {
		dir = filepath.Join(cfg.CacheDir, "offlinedb")
	}

	httpClient := cfg.HTTPClient
	usingSafe := false
	if httpClient == nil {
		usingSafe = true
		httpClient = &http.Client{
			Transport:     httpx.NewSafeTransport(),
			Timeout:       90 * time.Second,
			CheckRedirect: httpx.SafeCheckRedirect,
		}
	}

	return &Store{
		cfg:           cfg,
		dir:           dir,
		httpClient:    httpClient,
		usingSafeHTTP: usingSafe,
	}
}

// Ready reports whether an in-memory offline database snapshot is loaded.
func (s *Store) Ready() bool {
	if s == nil {
		return false
	}
	snap := s.snap.Load()
	return snap != nil && len(snap.records) > 0
}

// Status returns runtime status metadata for health reporting.
func (s *Store) Status() StatusInfo {
	if s == nil {
		return StatusInfo{}
	}
	s.lastErrMu.Lock()
	errStr := s.lastErr
	s.lastErrMu.Unlock()

	snap := s.snap.Load()
	checked := s.lastCheckedAt.Load()
	if snap == nil {
		return StatusInfo{
			Ready:     false,
			CheckedAt: checked,
			Updating:  s.updating.Load(),
			LastError: errStr,
		}
	}
	if checked == 0 {
		checked = snap.meta.CheckedAt
	}
	return StatusInfo{
		Ready:      len(snap.records) > 0,
		Records:    len(snap.records),
		LastUpdate: snap.meta.LastUpdate,
		CheckedAt:  checked,
		UpdatedAt:  snap.meta.UpdatedAt,
		Updating:   s.updating.Load(),
		LastError:  errStr,
	}
}

func (s *Store) setLastError(err error) {
	s.lastErrMu.Lock()
	if err == nil {
		s.lastErr = ""
	} else {
		s.lastErr = err.Error()
	}
	s.lastErrMu.Unlock()
}

// LoadFromRecords builds and installs an in-memory snapshot directly from records (handy for tests/embedding).
func (s *Store) LoadFromRecords(records []Record, lastUpdate string) {
	meta := Meta{
		FormatVersion: currentFormatVersion,
		LastUpdate:    lastUpdate,
		RecordCount:   len(records),
		UpdatedAt:     time.Now().Unix(),
	}
	snap := buildSnapshot(records, meta)
	s.snap.Store(snap)
	s.setLastError(nil)
}

// LoadLocal attempts to load the preprocessed index.gob.zst cache from disk,
// falling back to any configured SeedPaths if no compiled index exists yet.
func (s *Store) LoadLocal() error {
	if s == nil {
		return nil
	}
	if s.dir != "" {
		snap, err := s.readCompiledIndex()
		if err == nil && len(snap.records) > 0 {
			s.snap.Store(snap)
			if snap.meta.CheckedAt > 0 {
				s.lastCheckedAt.Store(snap.meta.CheckedAt)
			}
			s.setLastError(nil)
			return nil
		}
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			s.cfg.Logger.Warn("offlinedb cached index unreadable; trying seeds", "err", err)
		}
	}

	for _, rawPath := range s.cfg.SeedPaths {
		p := strings.TrimSpace(rawPath)
		if p == "" {
			continue
		}
		snap, err := s.buildFromLocalFile(p)
		if err != nil {
			if !errors.Is(err, os.ErrNotExist) {
				s.cfg.Logger.Warn("offlinedb seed load failed", "path", p, "err", err)
			}
			continue
		}
		s.snap.Store(snap)
		if s.dir != "" {
			if saveErr := s.persistSnapshot(snap); saveErr != nil {
				s.cfg.Logger.Warn("offlinedb persist compiled seed failed", "err", saveErr)
			}
		}
		s.setLastError(nil)
		return nil
	}
	return os.ErrNotExist
}

func (s *Store) buildFromLocalFile(path string) (*snapshot, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()

	h := sha256.New()
	records, lastUpdate, err := ParseStream(io.TeeReader(f, h))
	if err != nil {
		return nil, err
	}
	if len(records) < s.cfg.MinRecords {
		return nil, fmt.Errorf("offlinedb: seed %s had only %d records (< %d)", path, len(records), s.cfg.MinRecords)
	}
	now := time.Now().Unix()
	meta := Meta{
		FormatVersion: currentFormatVersion,
		LastUpdate:    lastUpdate,
		SHA256:        hex.EncodeToString(h.Sum(nil)),
		RecordCount:   len(records),
		UpdatedAt:     now,
		SourceURL:     path,
	}
	return buildSnapshot(records, meta), nil
}

// CheckAndUpdate performs a conditional HTTP fetch (If-None-Match / If-Modified-Since)
// against cfg.SourceURL and atomically swaps the live snapshot if newer data arrives.
func (s *Store) CheckAndUpdate(ctx context.Context) (bool, error) {
	if s == nil {
		return false, errors.New("offlinedb: nil store")
	}
	s.updateMu.Lock()
	defer s.updateMu.Unlock()

	s.updating.Store(true)
	defer s.updating.Store(false)

	target := strings.TrimSpace(s.cfg.SourceURL)
	if target == "" {
		err := errors.New("offlinedb: empty source URL")
		s.setLastError(err)
		return false, err
	}
	if s.usingSafeHTTP {
		if err := httpx.ValidatePublicURL(target); err != nil {
			s.setLastError(err)
			return false, err
		}
	}

	var curMeta Meta
	if cur := s.snap.Load(); cur != nil {
		curMeta = cur.meta
	} else if s.dir != "" {
		if m, mErr := s.readMeta(); mErr == nil {
			curMeta = m
		}
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		s.setLastError(err)
		return false, err
	}
	req.Header.Set("User-Agent", "ani-web/offlinedb-updater")
	if curMeta.ETag != "" {
		req.Header.Set("If-None-Match", curMeta.ETag)
	}
	if curMeta.LastModified != "" {
		req.Header.Set("If-Modified-Since", curMeta.LastModified)
	}

	resp, err := s.httpClient.Do(req)
	if err != nil {
		s.setLastError(err)
		return false, fmt.Errorf("offlinedb download: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	now := time.Now().Unix()
	s.lastCheckedAt.Store(now)

	if resp.StatusCode == http.StatusNotModified {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		if cur := s.snap.Load(); cur != nil && s.dir != "" {
			nextMeta := cur.meta
			nextMeta.CheckedAt = now
			_ = s.writeMeta(nextMeta)
		}
		s.setLastError(nil)
		return false, nil
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		httpErr := fmt.Errorf("offlinedb upstream HTTP %d", resp.StatusCode)
		s.setLastError(httpErr)
		return false, httpErr
	}

	h := sha256.New()
	limited := io.LimitReader(resp.Body, maxDownloadBytes+1)
	records, lastUpdate, parseErr := ParseStream(io.TeeReader(limited, h))
	if parseErr != nil {
		s.setLastError(parseErr)
		return false, parseErr
	}
	sumHex := hex.EncodeToString(h.Sum(nil))
	if len(records) < s.cfg.MinRecords {
		smallErr := fmt.Errorf("offlinedb rejected incomplete payload (%d records)", len(records))
		s.setLastError(smallErr)
		return false, smallErr
	}

	newETag := strings.TrimSpace(resp.Header.Get("ETag"))
	newLM := strings.TrimSpace(resp.Header.Get("Last-Modified"))

	if curMeta.SHA256 != "" && curMeta.SHA256 == sumHex && s.snap.Load() != nil {
		if s.dir != "" {
			curMeta.CheckedAt = now
			if newETag != "" {
				curMeta.ETag = newETag
			}
			if newLM != "" {
				curMeta.LastModified = newLM
			}
			_ = s.writeMeta(curMeta)
		}
		s.setLastError(nil)
		return false, nil
	}

	nextMeta := Meta{
		FormatVersion: currentFormatVersion,
		ETag:          newETag,
		LastModified:  newLM,
		LastUpdate:    lastUpdate,
		SHA256:        sumHex,
		RecordCount:   len(records),
		CheckedAt:     now,
		UpdatedAt:     now,
		SourceURL:     target,
	}
	snap := buildSnapshot(records, nextMeta)
	if s.dir != "" {
		if persistErr := s.persistSnapshot(snap); persistErr != nil {
			s.setLastError(persistErr)
			return false, persistErr
		}
	}
	s.snap.Store(snap)
	s.setLastError(nil)
	return true, nil
}

// StartAutoUpdate keeps the offline database updated conditionally in the background
// until ctx is cancelled.
func (s *Store) StartAutoUpdate(ctx context.Context) {
	if s == nil {
		return
	}

	// Run initial check promptly if database is not yet loaded or stale past UpdateInterval.
	shouldCheckNow := !s.Ready()
	if !shouldCheckNow {
		if snap := s.snap.Load(); snap != nil {
			lastCheck := snap.meta.CheckedAt
			if lastCheck == 0 {
				lastCheck = snap.meta.UpdatedAt
			}
			if lastCheck == 0 || time.Since(time.Unix(lastCheck, 0)) >= s.cfg.UpdateInterval {
				shouldCheckNow = true
			}
		}
	}

	if shouldCheckNow {
		backoffs := []time.Duration{30 * time.Second, 2 * time.Minute, 10 * time.Minute}
		for attempt := 0; attempt <= len(backoffs); attempt++ {
			if ctx.Err() != nil {
				return
			}
			checkCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
			updated, err := s.CheckAndUpdate(checkCtx)
			cancel()
			if err == nil {
				if updated {
					st := s.Status()
					s.cfg.Logger.Info("anime-offline-database synced", "records", st.Records, "last_update", st.LastUpdate)
				}
				break
			}
			if attempt >= len(backoffs) {
				s.cfg.Logger.Warn("initial offlinedb sync failed; will retry on periodic schedule", "err", err)
				break
			}
			s.cfg.Logger.Warn("offlinedb sync failed; backing off", "attempt", attempt+1, "retry_in", backoffs[attempt], "err", err)
			t := time.NewTimer(backoffs[attempt])
			select {
			case <-ctx.Done():
				t.Stop()
				return
			case <-t.C:
			}
		}
	}

	ticker := time.NewTicker(s.cfg.UpdateInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			checkCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
			updated, err := s.CheckAndUpdate(checkCtx)
			cancel()
			if err != nil {
				s.cfg.Logger.Warn("periodic offlinedb update check failed", "err", err)
				continue
			}
			if updated {
				st := s.Status()
				s.cfg.Logger.Info("anime-offline-database auto-updated", "records", st.Records, "last_update", st.LastUpdate)
			}
		}
	}
}

func (s *Store) readMeta() (Meta, error) {
	var m Meta
	data, err := os.ReadFile(filepath.Join(s.dir, metaFileName))
	if err != nil {
		return m, err
	}
	if err := json.Unmarshal(data, &m); err != nil {
		return m, err
	}
	return m, nil
}

func (s *Store) writeMeta(m Meta) error {
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return atomicWriteFile(filepath.Join(s.dir, metaFileName), data, 0o600)
}

func (s *Store) readCompiledIndex() (*snapshot, error) {
	f, err := os.Open(filepath.Join(s.dir, indexFileName))
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()

	zr, err := zstd.NewReader(f, zstd.WithDecoderMaxWindow(256<<20), zstd.WithDecoderMaxMemory(512<<20))
	if err != nil {
		return nil, err
	}
	defer zr.Close()

	var payload gobPayload
	if err := gob.NewDecoder(zr).Decode(&payload); err != nil {
		return nil, err
	}
	if payload.Version != currentFormatVersion || len(payload.Records) == 0 {
		return nil, fmt.Errorf("offlinedb index version mismatch (%d)", payload.Version)
	}
	if diskMeta, err := s.readMeta(); err == nil && diskMeta.FormatVersion == currentFormatVersion {
		payload.Meta = diskMeta
	}
	return buildSnapshot(payload.Records, payload.Meta), nil
}

func (s *Store) persistSnapshot(snap *snapshot) error {
	if s.dir == "" || snap == nil {
		return nil
	}
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return err
	}

	idxPath := filepath.Join(s.dir, indexFileName)
	tmp, err := os.CreateTemp(s.dir, ".offlinedb-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()

	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return err
	}
	zw, err := zstd.NewWriter(tmp, zstd.WithEncoderLevel(zstd.SpeedDefault))
	if err != nil {
		_ = tmp.Close()
		return err
	}
	if err := gob.NewEncoder(zw).Encode(gobPayload{
		Version: currentFormatVersion,
		Records: snap.records,
		Meta:    snap.meta,
	}); err != nil {
		_ = zw.Close()
		_ = tmp.Close()
		return err
	}
	if err := zw.Close(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, idxPath); err != nil {
		return err
	}
	cleanup = false
	return s.writeMeta(snap.meta)
}

func atomicWriteFile(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".offlinedb-meta-*")
	if err != nil {
		return err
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
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}
