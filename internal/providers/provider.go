// SPDX-FileCopyrightText: 2026 ani-web contributors
// SPDX-License-Identifier: GPL-3.0-or-later

// Package providers implements a pluggable multi-provider registry and strict
// title/audience resolver to prevent false-positive anime matches.
package providers

import (
	"context"
	"errors"

	"github.com/Cat-Ling/ani-web/internal/miruro"
)

var (
	// ErrProviderNotFound indicates an unknown provider prefix in a show ID.
	ErrProviderNotFound = errors.New("provider not found")
	// ErrNotFound indicates no enabled provider produced a confident match.
	ErrNotFound = errors.New("anime not found on any enabled provider")
)

// SearchResult is a normalized anime match returned by any streaming provider.
type SearchResult struct {
	ID           string  `json:"id"`
	ShowID       string  `json:"show_id"`
	MiruroID     string  `json:"miruro_id"`
	ProviderID   string  `json:"provider_id"`
	ProviderName string  `json:"provider_name"`
	AniListID    string  `json:"anilist_id,omitempty"`
	MALID        string  `json:"mal_id,omitempty"`
	Title        string  `json:"title"`
	EnglishTitle string  `json:"english_title,omitempty"`
	RomajiTitle  string  `json:"romaji_title,omitempty"`
	Format       string  `json:"format,omitempty"`
	Episodes     int     `json:"episodes,omitempty"`
	Adult        bool    `json:"adult,omitempty"`
	MatchScore   float64 `json:"match_score,omitempty"`
}

// ProviderInfo describes a registered provider for GET /api/providers.
type ProviderInfo struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Adult    bool   `json:"adult"`
	Priority int    `json:"priority"`
}

// Provider is the unified interface implemented by built-in and external providers.
type Provider interface {
	ID() string
	Name() string
	Adult() bool
	Search(ctx context.Context, query string) ([]SearchResult, error)
	Episodes(ctx context.Context, showID string) ([]miruro.EpisodeInfo, error)
	Streams(ctx context.Context, showID, ep, mode string) ([]miruro.Stream, error)
}

// AniListLookupProvider is an optional fast-path interface for providers that
// support direct AniList ID lookup.
type AniListLookupProvider interface {
	LookupByAniListID(ctx context.Context, anilistID string) (SearchResult, bool, error)
}
