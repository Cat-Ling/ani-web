// SPDX-FileCopyrightText: 2026 ani-web contributors
// SPDX-License-Identifier: GPL-3.0-or-later

package providers

import (
	"context"

	"github.com/Cat-Ling/ani-web/internal/miruro"
)

// MiruroAdapter adapts *miruro.Client to the unified Provider interface.
type MiruroAdapter struct {
	client *miruro.Client
}

// NewMiruroAdapter wraps an existing Miruro client as a non-adult Provider.
func NewMiruroAdapter(c *miruro.Client) *MiruroAdapter {
	return &MiruroAdapter{client: c}
}

func (m *MiruroAdapter) ID() string   { return "miruro" }
func (m *MiruroAdapter) Name() string { return "Miruro" }
func (m *MiruroAdapter) Adult() bool  { return false }

func (m *MiruroAdapter) Search(ctx context.Context, query string) ([]SearchResult, error) {
	raw, err := m.client.Search(ctx, query)
	if err != nil {
		return nil, err
	}
	out := make([]SearchResult, 0, len(raw))
	for _, r := range raw {
		out = append(out, m.convert(r))
	}
	return out, nil
}

func (m *MiruroAdapter) LookupByAniListID(ctx context.Context, anilistID string) (SearchResult, bool, error) {
	r, ok, err := m.client.LookupByAniListID(ctx, anilistID)
	if err != nil || !ok {
		return SearchResult{}, false, err
	}
	return m.convert(r), true, nil
}

func (m *MiruroAdapter) Episodes(ctx context.Context, showID string) ([]miruro.EpisodeInfo, error) {
	return m.client.EpisodeDetails(ctx, showID)
}

func (m *MiruroAdapter) Streams(ctx context.Context, showID, ep, mode string) ([]miruro.Stream, error) {
	return m.client.Streams(ctx, showID, ep, mode)
}

func (m *MiruroAdapter) convert(r miruro.SearchResult) SearchResult {
	return SearchResult{
		ID:           r.MiruroID,
		ShowID:       r.MiruroID,
		MiruroID:     r.MiruroID,
		ProviderID:   "miruro",
		ProviderName: "Miruro",
		AniListID:    r.AniListID,
		MALID:        r.MALID,
		Title:        r.Title,
		EnglishTitle: r.EnglishTitle,
		RomajiTitle:  r.RomajiTitle,
		Format:       r.Format,
		Adult:        false,
	}
}
