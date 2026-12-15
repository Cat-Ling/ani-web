// SPDX-FileCopyrightText: 2026 ani-web contributors
// SPDX-License-Identifier: GPL-3.0-or-later

package providers

import (
	"context"
	"strings"
	"sync"

	"github.com/Cat-Ling/ani-web/internal/miruro"
)

// ParseShowID splits a provider-prefixed show ID ("provider:rawID") into its
// provider ID and raw provider-local ID. Bare IDs without ":" default to "miruro"
// for full backwards compatibility with existing bookmarks and sync history.
func ParseShowID(showID string) (providerID, rawID string) {
	if p, r, ok := strings.Cut(strings.TrimSpace(showID), ":"); ok && p != "" && r != "" {
		return strings.ToLower(p), r
	}
	return "miruro", strings.TrimSpace(showID)
}

// FormatShowID encodes a provider ID and raw show ID into a canonical show ID.
// Miruro IDs remain bare for backwards compatibility.
func FormatShowID(providerID, rawID string) string {
	pid := strings.ToLower(strings.TrimSpace(providerID))
	raw := strings.TrimSpace(rawID)
	if pid == "" || pid == "miruro" {
		return raw
	}
	return pid + ":" + raw
}

// Registry maintains ordered streaming providers and routes show IDs to them.
type Registry struct {
	mu      sync.RWMutex
	ordered []Provider
	byID    map[string]Provider
}

// NewRegistry creates a Registry from providers in priority order.
func NewRegistry(list ...Provider) *Registry {
	r := &Registry{
		ordered: make([]Provider, 0, len(list)),
		byID:    make(map[string]Provider, len(list)),
	}
	for _, p := range list {
		r.Register(p)
	}
	return r
}

// Register adds a provider to the registry if non-nil and not already registered.
func (r *Registry) Register(p Provider) {
	if p == nil {
		return
	}
	id := strings.ToLower(strings.TrimSpace(p.ID()))
	if id == "" {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.byID == nil {
		r.byID = make(map[string]Provider)
	}
	if _, exists := r.byID[id]; exists {
		return
	}
	r.ordered = append(r.ordered, p)
	r.byID[id] = p
}

// Get looks up a provider by ID.
func (r *Registry) Get(providerID string) (Provider, bool) {
	key := strings.ToLower(strings.TrimSpace(providerID))
	r.mu.RLock()
	defer r.mu.RUnlock()
	p, ok := r.byID[key]
	return p, ok
}

// Route resolves a show ID to its owning Provider and raw local ID.
func (r *Registry) Route(showID string) (Provider, string, error) {
	pid, raw := ParseShowID(showID)
	p, ok := r.Get(pid)
	if !ok {
		return nil, "", ErrProviderNotFound
	}
	return p, raw, nil
}

// Providers returns registered providers filtered strictly by adult flag.
func (r *Registry) Providers(adult bool) []Provider {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]Provider, 0, len(r.ordered))
	for _, p := range r.ordered {
		if p.Adult() == adult {
			out = append(out, p)
		}
	}
	return out
}

// List returns metadata for all registered providers in priority order.
func (r *Registry) List() []ProviderInfo {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]ProviderInfo, 0, len(r.ordered))
	for i, p := range r.ordered {
		out = append(out, ProviderInfo{
			ID:       p.ID(),
			Name:     p.Name(),
			Adult:    p.Adult(),
			Priority: i + 1,
		})
	}
	return out
}

// Episodes dispatches an episode-list request to the provider owning showID.
func (r *Registry) Episodes(ctx context.Context, showID string) ([]miruro.EpisodeInfo, Provider, error) {
	p, raw, err := r.Route(showID)
	if err != nil {
		return nil, nil, err
	}
	eps, err := p.Episodes(ctx, raw)
	return eps, p, err
}

// Streams dispatches a stream lookup to the provider owning showID.
func (r *Registry) Streams(ctx context.Context, showID, ep, mode string) ([]miruro.Stream, Provider, error) {
	p, raw, err := r.Route(showID)
	if err != nil {
		return nil, nil, err
	}
	streams, err := p.Streams(ctx, raw, ep, mode)
	if err == nil {
		for i := range streams {
			if streams[i].Provider == "" {
				streams[i].Provider = p.Name()
			}
		}
	}
	return streams, p, err
}
