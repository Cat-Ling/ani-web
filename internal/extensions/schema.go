// SPDX-FileCopyrightText: 2026 ani-web contributors
// SPDX-License-Identifier: GPL-3.0-or-later

// Package extensions provides a native Go extension engine with a normalized
// manifest, runtime helpers, bounded caching, and provider adapters.
package extensions

import "context"

// ExtensionKind classifies what domain capability an extension implements.
type ExtensionKind string

const (
	KindStreaming ExtensionKind = "streaming"
	KindMetadata  ExtensionKind = "metadata"
	KindSubtitles ExtensionKind = "subtitles"
	KindSkip      ExtensionKind = "skip"
)

// ContentRating classifies the audience safety of an extension's catalog.
type ContentRating string

const (
	RatingSFW   ContentRating = "sfw"
	RatingAdult ContentRating = "adult"
	RatingMixed ContentRating = "mixed"
)

// Capability declares optional features supported by an extension.
type Capability string

const (
	CapSearch        Capability = "search"
	CapEpisodes      Capability = "episodes"
	CapStreams       Capability = "streams"
	CapDub           Capability = "dub"
	CapSubtitles     Capability = "subtitles"
	CapAniListLookup Capability = "anilist_lookup"
	CapHLS           Capability = "hls"
	CapDirectMP4     Capability = "mp4"
)

// Manifest describes an extension's identity, rating, routing priority, and capabilities.
type Manifest struct {
	ID           string        `json:"id"`
	Name         string        `json:"name"`
	Version      string        `json:"version"`
	Kind         ExtensionKind `json:"kind"`
	Language     string        `json:"language"`
	Rating       ContentRating `json:"rating"`
	Priority     int           `json:"priority"`
	BaseURL      string        `json:"base_url"`
	Capabilities []Capability  `json:"capabilities"`
	Servers      []string      `json:"servers,omitempty"`
	SupportsDub  bool          `json:"supports_dub"`
}

// SearchQuery carries normalized search criteria passed to an extension.
type SearchQuery struct {
	Query     string
	AniListID string
	MALID     string
	AltTitles []string
	Mode      string
	Adult     bool
}

// MediaMatch is the normalized search result produced by a streaming extension.
type MediaMatch struct {
	ID           string   `json:"id"`
	Title        string   `json:"title"`
	AltTitles    []string `json:"alt_titles,omitempty"`
	URL          string   `json:"url,omitempty"`
	PosterURL    string   `json:"poster_url,omitempty"`
	AniListID    string   `json:"anilist_id,omitempty"`
	MALID        string   `json:"mal_id,omitempty"`
	Format       string   `json:"format,omitempty"`
	Episodes     int      `json:"episodes,omitempty"`
	Year         int      `json:"year,omitempty"`
	SubAvailable bool     `json:"sub_available"`
	DubAvailable bool     `json:"dub_available"`
	Adult        bool     `json:"adult"`
}

// Episode is a normalized episode entry returned by a streaming extension.
type Episode struct {
	ID        string  `json:"id"`
	Number    string  `json:"number"`
	SortOrder float64 `json:"sort_order"`
	Title     string  `json:"title,omitempty"`
	URL       string  `json:"url,omitempty"`
	Filler    bool    `json:"filler,omitempty"`
	AiredOn   string  `json:"aired_on,omitempty"`
	Duration  float64 `json:"duration_seconds,omitempty"`
	Thumbnail string  `json:"thumbnail,omitempty"`
}

// Subtitle is a normalized subtitle track attached to a video source.
type Subtitle struct {
	URL      string            `json:"url"`
	Language string            `json:"language"`
	Label    string            `json:"label"`
	Format   string            `json:"format,omitempty"`
	Default  bool              `json:"default,omitempty"`
	Headers  map[string]string `json:"headers,omitempty"`
}

// SkipSegment is a normalized intro/ending/recap time range in seconds.
type SkipSegment struct {
	Type     string  `json:"type"`
	StartSec float64 `json:"start_sec"`
	EndSec   float64 `json:"end_sec"`
}

// VideoSource is a normalized playable video stream returned by an extension.
type VideoSource struct {
	URL          string            `json:"url"`
	Quality      string            `json:"quality"`
	Server       string            `json:"server"`
	Format       string            `json:"format"`
	Track        string            `json:"track"`
	Headers      map[string]string `json:"headers,omitempty"`
	Subtitles    []Subtitle        `json:"subtitles,omitempty"`
	SkipSegments []SkipSegment     `json:"skip_segments,omitempty"`
}

// Extension is the base contract implemented by every native Go extension.
type Extension interface {
	Manifest() Manifest
}

// StreamingExtension provides anime search, episode listing, and stream extraction.
type StreamingExtension interface {
	Extension
	Search(ctx context.Context, rt *Runtime, q SearchQuery) ([]MediaMatch, error)
	Episodes(ctx context.Context, rt *Runtime, showID string) ([]Episode, error)
	Streams(ctx context.Context, rt *Runtime, showID string, ep Episode, mode string) ([]VideoSource, error)
}

// AniListLookupExtension is an optional fast-path interface for extensions that
// support direct AniList ID resolution.
type AniListLookupExtension interface {
	LookupByAniListID(ctx context.Context, rt *Runtime, anilistID string) (MediaMatch, bool, error)
}
