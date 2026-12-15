// SPDX-FileCopyrightText: 2026 ani-web contributors
// SPDX-License-Identifier: GPL-3.0-or-later

package extensions

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Cat-Ling/ani-web/internal/httpx"
	"github.com/Cat-Ling/ani-web/internal/miruro"
	"github.com/Cat-Ling/ani-web/internal/providers"
)

const (
	extSearchCacheTTL  = 5 * time.Minute
	extEpisodeCacheTTL = 5 * time.Minute
	extStreamCacheTTL  = 3 * time.Minute
)

var (
	regMu     sync.RWMutex
	factories []func() StreamingExtension
	resNumRe  = regexp.MustCompile(`(\d{3,4})p?`)
)

// Register registers a built-in extension factory for automatic discovery.
func Register(factory func() StreamingExtension) {
	if factory == nil {
		return
	}
	regMu.Lock()
	factories = append(factories, factory)
	regMu.Unlock()
}

// RegisteredFactories returns a copy of all registered extension factories.
func RegisteredFactories() []func() StreamingExtension {
	regMu.RLock()
	defer regMu.RUnlock()
	return slices.Clone(factories)
}

// Engine manages registered native Go streaming extensions, normalized caching,
// singleflight deduplication, and adapters for providers.Registry.
type Engine struct {
	runtime      *Runtime
	mu           sync.RWMutex
	exts         []StreamingExtension
	byID         map[string]StreamingExtension
	searchCache  *httpx.Cache[[]MediaMatch]
	searchFlight httpx.Group[[]MediaMatch]
	epCache      *httpx.Cache[[]Episode]
	epFlight     httpx.Group[[]Episode]
	streamCache  *httpx.Cache[[]VideoSource]
	streamFlight httpx.Group[[]VideoSource]
}

// NewEngine constructs an empty extension Engine over rt.
func NewEngine(rt *Runtime) *Engine {
	if rt == nil {
		rt = NewRuntime(nil, "", nil)
	}
	return &Engine{
		runtime:      rt,
		byID:         make(map[string]StreamingExtension),
		searchCache:  httpx.NewCache[[]MediaMatch](256),
		epCache:      httpx.NewCache[[]Episode](256),
		streamCache:  httpx.NewCache[[]VideoSource](256),
	}
}

// NewDefaultEngine constructs an Engine populated with all registered built-in extensions.
func NewDefaultEngine(rt *Runtime) *Engine {
	eng := NewEngine(rt)
	for _, f := range RegisteredFactories() {
		ext := f()
		if ext == nil {
			continue
		}
		if err := eng.RegisterExtension(ext); err != nil && eng.runtime.Logger != nil {
			eng.runtime.Logger.Warn("skip invalid extension", "err", err)
		}
	}
	return eng
}

// RegisterExtension validates and registers a StreamingExtension in priority order.
func (e *Engine) RegisterExtension(ext StreamingExtension) error {
	if ext == nil {
		return errors.New("nil extension")
	}
	mf := normalizeManifest(ext.Manifest())
	if mf.ID == "" {
		return errors.New("extension manifest requires non-empty id")
	}
	if mf.Kind != KindStreaming {
		return fmt.Errorf("extension %q unsupported kind %q", mf.ID, mf.Kind)
	}
	if mf.Rating != RatingSFW && mf.Rating != RatingAdult && mf.Rating != RatingMixed {
		return fmt.Errorf("extension %q invalid rating %q", mf.ID, mf.Rating)
	}

	e.mu.Lock()
	defer e.mu.Unlock()
	if _, exists := e.byID[mf.ID]; exists {
		return fmt.Errorf("duplicate extension id %q", mf.ID)
	}
	e.byID[mf.ID] = ext
	e.exts = append(e.exts, ext)
	sort.Slice(e.exts, func(i, j int) bool {
		mi := normalizeManifest(e.exts[i].Manifest())
		mj := normalizeManifest(e.exts[j].Manifest())
		if mi.Priority != mj.Priority {
			return mi.Priority < mj.Priority
		}
		return mi.ID < mj.ID
	})
	return nil
}

// Manifests returns normalized manifests for all registered extensions.
func (e *Engine) Manifests() []Manifest {
	e.mu.RLock()
	defer e.mu.RUnlock()
	out := make([]Manifest, 0, len(e.exts))
	for _, ext := range e.exts {
		out = append(out, normalizeManifest(ext.Manifest()))
	}
	return out
}

// Providers wraps all registered StreamingExtensions as providers.Provider adapters.
func (e *Engine) Providers() []providers.Provider {
	e.mu.RLock()
	defer e.mu.RUnlock()
	out := make([]providers.Provider, 0, len(e.exts))
	for _, ext := range e.exts {
		out = append(out, &extensionProviderAdapter{
			engine:   e,
			ext:      ext,
			manifest: normalizeManifest(ext.Manifest()),
		})
	}
	return out
}

// Search executes a cached, validated search against the named extension.
func (e *Engine) Search(ctx context.Context, ext StreamingExtension, q SearchQuery) ([]MediaMatch, error) {
	mf := normalizeManifest(ext.Manifest())
	key := mf.ID + ":" + strings.ToLower(strings.TrimSpace(q.Query)) + ":" + strings.ToLower(strings.TrimSpace(q.Mode))
	if cached, ok := e.searchCache.Get(key); ok {
		return cached, nil
	}
	return e.searchFlight.Do(ctx, key, func(callCtx context.Context) ([]MediaMatch, error) {
		if cached, ok := e.searchCache.Get(key); ok {
			return cached, nil
		}
		raw, err := ext.Search(callCtx, e.runtime, q)
		if err != nil {
			return nil, err
		}
		clean := normalizeMatches(raw, mf)
		e.searchCache.Set(key, clean, extSearchCacheTTL)
		return clean, nil
	})
}

// Episodes fetches, caches, deduplicates, and orders episodes for a show.
func (e *Engine) Episodes(ctx context.Context, ext StreamingExtension, showID string) ([]Episode, error) {
	mf := normalizeManifest(ext.Manifest())
	rawID := DecodeShowRef(showID)
	key := mf.ID + ":" + rawID
	if cached, ok := e.epCache.Get(key); ok {
		return cached, nil
	}
	return e.epFlight.Do(ctx, key, func(callCtx context.Context) ([]Episode, error) {
		if cached, ok := e.epCache.Get(key); ok {
			return cached, nil
		}
		raw, err := ext.Episodes(callCtx, e.runtime, rawID)
		if err != nil {
			return nil, err
		}
		clean := normalizeEpisodes(raw)
		e.epCache.Set(key, clean, extEpisodeCacheTTL)
		return clean, nil
	})
}

// Streams fetches, validates, deduplicates, and quality-sorts playable sources.
func (e *Engine) Streams(ctx context.Context, ext StreamingExtension, showID, epNum, mode string) ([]VideoSource, error) {
	mf := normalizeManifest(ext.Manifest())
	rawID := DecodeShowRef(showID)
	normMode := "sub"
	if strings.EqualFold(strings.TrimSpace(mode), "dub") {
		normMode = "dub"
	}

	eps, err := e.Episodes(ctx, ext, rawID)
	if err != nil {
		return nil, err
	}
	var targetEp Episode
	found := false
	for _, ep := range eps {
		if strings.EqualFold(strings.TrimSpace(ep.Number), strings.TrimSpace(epNum)) {
			targetEp = ep
			found = true
			break
		}
	}
	if !found {
		return nil, miruro.ErrNoStreams
	}

	key := mf.ID + ":" + rawID + ":" + targetEp.Number + ":" + normMode
	if cached, ok := e.streamCache.Get(key); ok {
		return cached, nil
	}
	return e.streamFlight.Do(ctx, key, func(callCtx context.Context) ([]VideoSource, error) {
		if cached, ok := e.streamCache.Get(key); ok {
			return cached, nil
		}
		raw, err := ext.Streams(callCtx, e.runtime, rawID, targetEp, normMode)
		if err != nil {
			return nil, err
		}
		clean := normalizeSources(raw, mf, normMode)
		if len(clean) == 0 {
			return nil, miruro.ErrNoStreams
		}
		e.streamCache.Set(key, clean, extStreamCacheTTL)
		return clean, nil
	})
}

func normalizeManifest(mf Manifest) Manifest {
	mf.ID = strings.ToLower(strings.TrimSpace(mf.ID))
	mf.Name = strings.TrimSpace(mf.Name)
	if mf.Name == "" {
		mf.Name = mf.ID
	}
	if mf.Kind == "" {
		mf.Kind = KindStreaming
	}
	if mf.Rating == "" {
		mf.Rating = RatingSFW
	}
	if mf.Priority <= 0 {
		mf.Priority = 100
	}
	return mf
}

func normalizeMatches(raw []MediaMatch, mf Manifest) []MediaMatch {
	out := make([]MediaMatch, 0, len(raw))
	seen := make(map[string]struct{}, len(raw))
	for _, m := range raw {
		m.ID = strings.TrimSpace(m.ID)
		m.Title = strings.TrimSpace(m.Title)
		if m.ID == "" || m.Title == "" {
			continue
		}
		if _, dup := seen[m.ID]; dup {
			continue
		}
		seen[m.ID] = struct{}{}
		if mf.Rating == RatingAdult {
			m.Adult = true
		}
		if !m.SubAvailable && !m.DubAvailable {
			m.SubAvailable = true
		}
		out = append(out, m)
	}
	return out
}

func normalizeEpisodes(raw []Episode) []Episode {
	out := make([]Episode, 0, len(raw))
	seen := make(map[string]struct{}, len(raw))
	for i, ep := range raw {
		ep.Number = strings.TrimSpace(ep.Number)
		if ep.Number == "" {
			ep.Number = strconv.Itoa(i + 1)
		}
		if _, dup := seen[ep.Number]; dup {
			continue
		}
		seen[ep.Number] = struct{}{}
		if ep.SortOrder == 0 {
			if n, err := strconv.ParseFloat(ep.Number, 64); err == nil {
				ep.SortOrder = n
			} else {
				ep.SortOrder = float64(i + 1)
			}
		}
		ep.Title = strings.TrimSpace(ep.Title)
		out = append(out, ep)
	}
	slices.SortStableFunc(out, func(a, b Episode) int {
		if a.SortOrder < b.SortOrder {
			return -1
		}
		if a.SortOrder > b.SortOrder {
			return 1
		}
		return strings.Compare(a.Number, b.Number)
	})
	return out
}

func normalizeSources(raw []VideoSource, mf Manifest, mode string) []VideoSource {
	out := make([]VideoSource, 0, len(raw))
	seen := make(map[string]struct{}, len(raw))
	for _, s := range raw {
		s.URL = strings.TrimSpace(s.URL)
		u, err := url.Parse(s.URL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			continue
		}
		if _, dup := seen[s.URL]; dup {
			continue
		}
		seen[s.URL] = struct{}{}

		lowerURL := strings.ToLower(s.URL)
		fmtLower := strings.ToLower(strings.TrimSpace(s.Format))
		if fmtLower == "m3u8" || fmtLower == "hls" || strings.Contains(lowerURL, ".m3u8") {
			s.Format = "hls"
		} else {
			s.Format = "mp4"
		}
		if strings.TrimSpace(s.Quality) == "" || strings.EqualFold(s.Quality, "default") {
			s.Quality = "Auto"
		}
		if strings.TrimSpace(s.Server) == "" {
			if len(mf.Servers) > 0 {
				s.Server = mf.Servers[0]
			} else {
				s.Server = mf.Name
			}
		}
		if strings.TrimSpace(s.Track) == "" {
			s.Track = mode
		}
		cleanSubs := make([]Subtitle, 0, len(s.Subtitles))
		seenSub := make(map[string]struct{}, len(s.Subtitles))
		for _, sub := range s.Subtitles {
			sub.URL = strings.TrimSpace(sub.URL)
			su, serr := url.Parse(sub.URL)
			if serr != nil || (su.Scheme != "http" && su.Scheme != "https") || su.Host == "" {
				continue
			}
			if _, dup := seenSub[sub.URL]; dup {
				continue
			}
			seenSub[sub.URL] = struct{}{}
			if sub.Label == "" {
				sub.Label = sub.Language
			}
			if sub.Label == "" {
				sub.Label = "Subtitles"
			}
			cleanSubs = append(cleanSubs, sub)
		}
		s.Subtitles = cleanSubs
		out = append(out, s)
	}
	slices.SortStableFunc(out, func(a, b VideoSource) int {
		if a.Format != b.Format {
			if a.Format == "hls" {
				return -1
			}
			return 1
		}
		return qualityScore(b.Quality) - qualityScore(a.Quality)
	})
	return out
}

func qualityScore(q string) int {
	m := resNumRe.FindStringSubmatch(strings.ToLower(q))
	if len(m) == 2 {
		if n, err := strconv.Atoi(m[1]); err == nil {
			return n
		}
	}
	if strings.Contains(strings.ToLower(q), "auto") {
		return 800
	}
	return 0
}

// extensionProviderAdapter bridges a StreamingExtension into providers.Provider.
type extensionProviderAdapter struct {
	engine   *Engine
	ext      StreamingExtension
	manifest Manifest
}

func (a *extensionProviderAdapter) ID() string   { return a.manifest.ID }
func (a *extensionProviderAdapter) Name() string { return a.manifest.Name }
func (a *extensionProviderAdapter) Adult() bool  { return a.manifest.Rating == RatingAdult }

func (a *extensionProviderAdapter) Search(ctx context.Context, query string) ([]providers.SearchResult, error) {
	matches, err := a.engine.Search(ctx, a.ext, SearchQuery{
		Query: query,
		Adult: a.Adult(),
	})
	if err != nil {
		return nil, err
	}
	out := make([]providers.SearchResult, 0, len(matches))
	for _, m := range matches {
		out = append(out, a.toSearchResult(m))
	}
	return out, nil
}

func (a *extensionProviderAdapter) LookupByAniListID(ctx context.Context, anilistID string) (providers.SearchResult, bool, error) {
	lp, ok := a.ext.(AniListLookupExtension)
	if !ok {
		return providers.SearchResult{}, false, nil
	}
	m, found, err := lp.LookupByAniListID(ctx, a.engine.runtime, anilistID)
	if err != nil || !found {
		return providers.SearchResult{}, false, err
	}
	return a.toSearchResult(m), true, nil
}

func (a *extensionProviderAdapter) Episodes(ctx context.Context, showID string) ([]miruro.EpisodeInfo, error) {
	eps, err := a.engine.Episodes(ctx, a.ext, showID)
	if err != nil {
		return nil, err
	}
	out := make([]miruro.EpisodeInfo, 0, len(eps))
	for _, ep := range eps {
		out = append(out, miruro.EpisodeInfo{
			Number:   ep.Number,
			Title:    ep.Title,
			Filler:   ep.Filler,
			AiredOn:  ep.AiredOn,
			Duration: ep.Duration,
		})
	}
	return out, nil
}

func (a *extensionProviderAdapter) Streams(ctx context.Context, showID, ep, mode string) ([]miruro.Stream, error) {
	sources, err := a.engine.Streams(ctx, a.ext, showID, ep, mode)
	if err != nil {
		return nil, err
	}
	out := make([]miruro.Stream, 0, len(sources))
	for _, s := range sources {
		var ref, orig string
		for k, v := range s.Headers {
			switch strings.ToLower(k) {
			case "referer":
				ref = v
			case "origin":
				orig = v
			}
		}
		if orig == "" && ref != "" {
			orig = OriginFromURL(ref)
		}
		subs := make([]miruro.SubtitleTrack, 0, len(s.Subtitles))
		defSub := ""
		for _, sub := range s.Subtitles {
			subs = append(subs, miruro.SubtitleTrack{
				Language: sub.Language,
				Label:    sub.Label,
				URL:      sub.URL,
				Default:  sub.Default,
			})
			if defSub == "" || sub.Default {
				defSub = sub.URL
			}
		}
		skips := make([]miruro.SkipInterval, 0, len(s.SkipSegments))
		for _, sk := range s.SkipSegments {
			skips = append(skips, miruro.SkipInterval{
				Type:      sk.Type,
				StartTime: sk.StartSec,
				EndTime:   sk.EndSec,
			})
		}
		out = append(out, miruro.Stream{
			Quality:       s.Quality,
			Server:        s.Server,
			Provider:      a.manifest.Name,
			Track:         s.Track,
			URL:           s.URL,
			Referer:       ref,
			Origin:        orig,
			Headers:       s.Headers,
			HLS:           s.Format == "hls",
			IsMaster:      s.Format == "hls",
			SubtitleURL:   defSub,
			Subtitles:     subs,
			SkipIntervals: skips,
		})
	}
	return out, nil
}

func (a *extensionProviderAdapter) toSearchResult(m MediaMatch) providers.SearchResult {
	encID := EncodeShowRef(m.ID)
	showID := providers.FormatShowID(a.manifest.ID, encID)
	eng, rom := "", ""
	if len(m.AltTitles) > 0 {
		eng = m.AltTitles[0]
	}
	if len(m.AltTitles) > 1 {
		rom = m.AltTitles[1]
	}
	return providers.SearchResult{
		ID:           encID,
		ShowID:       showID,
		MiruroID:     showID,
		ProviderID:   a.manifest.ID,
		ProviderName: a.manifest.Name,
		AniListID:    m.AniListID,
		MALID:        m.MALID,
		Title:        m.Title,
		EnglishTitle: eng,
		RomajiTitle:  rom,
		Format:       m.Format,
		Episodes:     m.Episodes,
		Adult:        a.Adult(),
	}
}
