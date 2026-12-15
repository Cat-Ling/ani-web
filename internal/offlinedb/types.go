// SPDX-FileCopyrightText: 2026 ani-web contributors
// SPDX-License-Identifier: GPL-3.0-or-later

// Package offlinedb indexes manami-project/anime-offline-database releases
// into a preprocessed gob+zstd cache and lock-free in-memory lookup tables,
// eliminating redundant AniList API calls and serving as an automatic outage fallback.
package offlinedb

import (
	"log/slog"
	"net/http"
	"time"
)

const (
	// DefaultSourceURL points to the compact weekly zstd JSONL release asset (~6 MB).
	DefaultSourceURL = "https://github.com/manami-project/anime-offline-database/releases/latest/download/anime-offline-database.jsonl.zst"

	// DefaultUpdateInterval is the cadence for conditional ETag/Last-Modified update checks.
	DefaultUpdateInterval = 24 * time.Hour

	currentFormatVersion = 1
	maxDownloadBytes     = 80 << 20  // 80 MiB compressed/raw stream guard
	maxDecodedBytes      = 256 << 20 // 256 MiB decompressed JSON guard
)

// Record holds the compact normalized subset of an anime-offline-database entry.
type Record struct {
	AniListID         int
	MALID             int
	AniDBID           int
	KitsuID           int
	Title             string
	Synonyms          []string
	Format            string
	Status            string
	Episodes          int
	DurationMin       int
	Season            string
	SeasonYear        int
	AverageScore      int // Scaled 0..100 to match AniList averageScore.
	PosterURL         string
	ThumbURL          string
	Studios           []string
	Tags              []string
	IsAdult           bool
	RelatedAniListIDs []int
}

// SearchFilter mirrors anilist.SearchFilter without importing internal/anilist.
type SearchFilter struct {
	Query     string
	Genres    []string
	Tags      []string
	Season    string
	Year      int
	Format    string
	Status    string
	Sort      []string
	Page      int
	PerPage   int
	AllowNSFW bool
	AdultOnly bool
}

// SearchResult holds paginated results from an offline index query.
type SearchResult struct {
	CurrentPage int
	HasNextPage bool
	Total       int
	Records     []Record
}

// TagInfo represents a catalog tag and its offline database frequency.
type TagInfo struct {
	Name    string
	Count   int
	IsAdult bool
}

// Meta persists update headers and build provenance alongside index.gob.zst.
type Meta struct {
	FormatVersion int    `json:"format_version"`
	ETag          string `json:"etag,omitempty"`
	LastModified  string `json:"last_modified,omitempty"`
	LastUpdate    string `json:"last_update,omitempty"`
	SHA256        string `json:"sha256,omitempty"`
	RecordCount   int    `json:"record_count"`
	CheckedAt     int64  `json:"checked_at,omitempty"`
	UpdatedAt     int64  `json:"updated_at,omitempty"`
	SourceURL     string `json:"source_url,omitempty"`
}

// StatusInfo reports runtime offline database health (exposed via /api/health).
type StatusInfo struct {
	Ready      bool   `json:"ready"`
	Records    int    `json:"records"`
	LastUpdate string `json:"last_update,omitempty"`
	CheckedAt  int64  `json:"checked_at,omitempty"`
	UpdatedAt  int64  `json:"updated_at,omitempty"`
	Updating   bool   `json:"updating"`
	LastError  string `json:"last_error,omitempty"`
}

// Config configures Store persistence, local seed files, and conditional auto-updates.
type Config struct {
	CacheDir       string
	SourceURL      string
	SeedPaths      []string
	UpdateInterval time.Duration
	MinRecords     int // Sanity threshold before replacing an index (default 100 for prod).
	HTTPClient     *http.Client
	Logger         *slog.Logger
}
