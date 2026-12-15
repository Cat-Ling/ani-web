// SPDX-FileCopyrightText: 2026 ani-web contributors
// SPDX-License-Identifier: GPL-3.0-or-later

package providers

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/Cat-Ling/ani-web/internal/anilist"
	"github.com/Cat-Ling/ani-web/internal/httpx"
	"github.com/Cat-Ling/ani-web/internal/offlinedb"
)

const (
	resolveFreshTTL    = 15 * time.Minute
	resolveStaleTTL    = 45 * time.Minute
	resolveNegativeTTL = 2 * time.Minute
)

type cachedResolve struct {
	res   ResolveResponse
	found bool
}

// ResolveRequest carries inputs for resolving an AniList title to a provider show.
type ResolveRequest struct {
	AniListID string
	Title     string
	IsAdult   *bool
}

// ResolveResponse contains the matched provider result and audit trail of checked providers.
type ResolveResponse struct {
	SearchResult
	ProvidersChecked []string `json:"providers_checked"`
}

// Resolver maps AniList titles to registered providers using authoritative IsAdult
// partitioning and strict title-similarity thresholds so false positives are rejected.
type Resolver struct {
	registry  *Registry
	anilist   *anilist.Client
	offlineDB atomic.Pointer[offlinedb.Store]
	cache     *httpx.Cache[cachedResolve]
	flight    httpx.Group[cachedResolve]
}

// NewResolver constructs a Resolver over reg and optional anilist metadata client.
func NewResolver(reg *Registry, al *anilist.Client) *Resolver {
	return &Resolver{
		registry: reg,
		anilist:  al,
		cache:    httpx.NewCache[cachedResolve](1024),
	}
}

// SetOfflineDB attaches an offlinedb Store so Resolve can read authoritative
// IsAdult flags and synonyms locally without hitting AniList.
func (r *Resolver) SetOfflineDB(db *offlinedb.Store) {
	if r == nil {
		return
	}
	r.offlineDB.Store(db)
}

// Resolve finds a confident provider match or returns ErrNotFound with providersChecked.
func (r *Resolver) Resolve(ctx context.Context, req ResolveRequest) (ResolveResponse, error) {
	adultTag := "auto"
	if req.IsAdult != nil {
		if *req.IsAdult {
			adultTag = "1"
		} else {
			adultTag = "0"
		}
	}
	cacheKey := fmt.Sprintf("al=%s|t=%s|a=%s|n=%d", strings.TrimSpace(req.AniListID), NormalizeTitle(req.Title), adultTag, len(r.registry.List()))
	if r.cache != nil {
		if entry, fresh, ok := r.cache.GetStale(cacheKey); ok {
			if !fresh && entry.found {
				r.flight.DoAsync("swr:"+cacheKey, 20*time.Second, func(bgCtx context.Context) (cachedResolve, error) {
					res, err := r.resolveUncached(bgCtx, req)
					if err == nil {
						cr := cachedResolve{res: res, found: true}
						r.cache.SetWithStale(cacheKey, cr, resolveFreshTTL, resolveStaleTTL)
						return cr, nil
					}
					return cachedResolve{}, err
				})
			}
			return cloneResolveResult(entry)
		}
	}

	entry, waitErr := r.flight.Do(ctx, cacheKey, func(callCtx context.Context) (cachedResolve, error) {
		if r.cache != nil {
			if cached, _, ok := r.cache.GetStale(cacheKey); ok {
				return cached, nil
			}
		}
		res, err := r.resolveUncached(callCtx, req)
		if err == nil {
			cr := cachedResolve{res: res, found: true}
			if r.cache != nil {
				r.cache.SetWithStale(cacheKey, cr, resolveFreshTTL, resolveStaleTTL)
			}
			return cr, nil
		}
		cr := cachedResolve{res: res, found: false}
		if r.cache != nil && len(res.ProvidersChecked) > 0 {
			r.cache.Set(cacheKey, cr, resolveNegativeTTL)
		}
		return cr, nil
	})
	if waitErr != nil {
		return ResolveResponse{}, waitErr
	}
	return cloneResolveResult(entry)
}

func cloneResolveResult(entry cachedResolve) (ResolveResponse, error) {
	cp := entry.res
	cp.ProvidersChecked = slices.Clone(entry.res.ProvidersChecked)
	if !entry.found {
		return cp, ErrNotFound
	}
	return cp, nil
}

func (r *Resolver) resolveUncached(ctx context.Context, req ResolveRequest) (ResolveResponse, error) {
	isAdult := req.IsAdult != nil && *req.IsAdult
	searchQueries := []string{}
	targetTitles := []string{}

	addUnique := func(dst *[]string, val string) {
		val = strings.TrimSpace(val)
		if val == "" {
			return
		}
		for _, existing := range *dst {
			if strings.EqualFold(existing, val) {
				return
			}
		}
		*dst = append(*dst, val)
	}

	// Step 1: Consult local offline database first (zero AniList quota),
	// falling back to live AniList API only if missing.
	if req.AniListID != "" {
		if n, err := strconv.Atoi(req.AniListID); err == nil && n > 0 {
			resolvedMeta := false
			if db := r.offlineDB.Load(); db != nil && db.Ready() {
				if rec, ok := db.ByAniListID(n); ok {
					resolvedMeta = true
					isAdult = rec.IsAdult
					addUnique(&searchQueries, rec.Title)
					addUnique(&targetTitles, rec.Title)
					for _, syn := range rec.Synonyms {
						addUnique(&targetTitles, syn)
						if len(searchQueries) < 3 {
							addUnique(&searchQueries, syn)
						}
					}
				}
			}
			if !resolvedMeta && r.anilist != nil {
				if mMap, err := r.anilist.MediaByIDs(ctx, []int{n}); err == nil {
					if m, ok := mMap[n]; ok {
						isAdult = m.IsAdult
						addUnique(&searchQueries, m.RomajiTitle)
						addUnique(&searchQueries, m.EnglishTitle)
						addUnique(&searchQueries, m.Title)
						addUnique(&targetTitles, m.RomajiTitle)
						addUnique(&targetTitles, m.EnglishTitle)
						addUnique(&targetTitles, m.Title)
						addUnique(&targetTitles, m.NativeTitle)
						for _, syn := range m.Synonyms {
							addUnique(&targetTitles, syn)
						}
					}
				}
			}
		}
	}

	addUnique(&searchQueries, req.Title)
	addUnique(&targetTitles, req.Title)
	for _, base := range append([]string{}, searchQueries...) {
		stripped := stripNoiseSuffixes(NormalizeTitle(base))
		if stripped != "" && stripped != NormalizeTitle(base) {
			addUnique(&searchQueries, stripped)
		}
	}
	if len(searchQueries) > 3 {
		searchQueries = searchQueries[:3]
	}

	candidates := r.registry.Providers(isAdult)
	checked := make([]string, 0, len(candidates))
	var fallback *SearchResult

	// Step 2: Strict audience partitioning — adult titles NEVER fall back to SFW providers.
	for _, p := range candidates {
		checked = append(checked, p.ID())

		// Fast path: direct AniList ID lookup (e.g. Miruro for SFW).
		if req.AniListID != "" {
			if lp, ok := p.(AniListLookupProvider); ok {
				if exact, found, err := lp.LookupByAniListID(ctx, req.AniListID); err == nil && found {
					exact.ShowID = FormatShowID(p.ID(), exact.ID)
					exact.MiruroID = exact.ShowID
					exact.ProviderID = p.ID()
					exact.ProviderName = p.Name()
					exact.Adult = p.Adult()
					exact.MatchScore = 1.0
					return ResolveResponse{SearchResult: exact, ProvidersChecked: checked}, nil
				}
			}
		}

		// Search with up to 2 primary titles and apply strict similarity threshold.
		var best *SearchResult
		for _, q := range searchQueries {
			results, err := p.Search(ctx, q)
			if err != nil {
				continue
			}
			for i := range results {
				cand := results[i]
				if req.AniListID != "" && cand.AniListID != "" && cand.AniListID == req.AniListID {
					cand.MatchScore = 1.0
					cp := cand
					best = &cp
					break
				}
				sc := BestTitleScore(targetTitles, []string{cand.Title, cand.EnglishTitle, cand.RomajiTitle})
				if sc >= MinMatchScore && (best == nil || sc > best.MatchScore) {
					cand.MatchScore = sc
					cp := cand
					best = &cp
				}
			}
			if best != nil && best.MatchScore >= 0.95 {
				break
			}
		}

		if best != nil {
			best.ShowID = FormatShowID(p.ID(), best.ID)
			best.MiruroID = best.ShowID
			best.ProviderID = p.ID()
			best.ProviderName = p.Name()
			best.Adult = p.Adult()
			if p.Adult() {
				if eps, epErr := p.Episodes(ctx, best.ID); epErr != nil || len(eps) == 0 {
					if fallback == nil {
						cp := *best
						fallback = &cp
					}
					continue
				}
			}
			return ResolveResponse{SearchResult: *best, ProvidersChecked: checked}, nil
		}
	}

	if fallback != nil {
		return ResolveResponse{SearchResult: *fallback, ProvidersChecked: checked}, nil
	}

	return ResolveResponse{ProvidersChecked: checked}, ErrNotFound
}
