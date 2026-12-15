// SPDX-FileCopyrightText: 2026 ani-web contributors
// SPDX-License-Identifier: GPL-3.0-or-later

// Package miruro implements the upstream Miruro v1 JSON catalog/playback API
// (with XOR+gzip deobfuscation), HTML fallback parsers, and AnimeSchedule client.
package miruro

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Cat-Ling/ani-web/internal/httpx"
)

const (
	defaultUserAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36"
	maxResponseBytes = 16 << 20 // 16 MiB cap (One Piece episode list is ~1 MiB decoded)

	searchCacheTTL   = 5 * time.Minute
	episodesCacheTTL = 5 * time.Minute
	streamsCacheTTL  = 3 * time.Minute
	scheduleCacheTTL = 15 * time.Minute

	defaultMiruroEntrance = "https://miruro.moe"
)

var defaultMiruroMirrors = []string{
	"https://www.miruro.cx",
	"https://www.miruro.tv",
	"https://www.miruro.bz",
}

// catalogKey is the repeating XOR key Miruro's /api/v1/ catalog applies over gzipped JSON.
var catalogKey = []byte("miruro/catalog")

// ErrCloudflareBlocked is returned when the upstream returns a Cloudflare challenge page.
var ErrCloudflareBlocked = errors.New("upstream blocked by cloudflare challenge")

// ErrNoStreams is returned when an episode has no playable stream sources.
var ErrNoStreams = errors.New("no playable streams found")

// SearchResult represents an anime entry returned by Miruro search.
type SearchResult struct {
	MiruroID     string `json:"miruro_id"`
	AniListID    string `json:"anilist_id"`
	MALID        string `json:"mal_id,omitempty"`
	Title        string `json:"title"`
	EnglishTitle string `json:"english_title,omitempty"`
	RomajiTitle  string `json:"romaji_title,omitempty"`
	Format       string `json:"format,omitempty"`
	Episodes     int    `json:"episodes,omitempty"`
}

// EpisodeInfo represents rich episode metadata from Miruro's v1 catalog API.
type EpisodeInfo struct {
	Number     string         `json:"number"`
	Title      string         `json:"title,omitempty"`
	Filler     bool           `json:"filler,omitempty"`
	AiredOn    string         `json:"aired_on,omitempty"`
	Unreleased bool           `json:"unreleased,omitempty"`
	AiringAt   int64          `json:"airing_at,omitempty"`
	Duration   float64        `json:"duration_seconds,omitempty"`
	SkipTimes  []SkipInterval `json:"skip_times,omitempty"`
}

// SubtitleTrack represents an external subtitle track (VTT or SRT) on a stream.
type SubtitleTrack struct {
	Language string `json:"language"`
	Label    string `json:"label"`
	URL      string `json:"url"`
	Default  bool   `json:"default,omitempty"`
}

// SkipInterval represents an intro or outro interval.
type SkipInterval struct {
	Type      string  `json:"type"`
	Label     string  `json:"label"`
	StartTime float64 `json:"start_time"`
	EndTime   float64 `json:"end_time"`
}

// Stream represents a resolved playable media stream for an episode.
type Stream struct {
	Quality       string          `json:"quality"`
	Qualities     []string        `json:"qualities,omitempty"`
	Server        string          `json:"server"`
	Provider      string          `json:"provider,omitempty"`
	Track         string          `json:"track"`
	URL           string          `json:"url"`
	Referer       string            `json:"referer,omitempty"`
	Origin        string            `json:"origin,omitempty"`
	Headers       map[string]string `json:"headers,omitempty"`
	HLS           bool              `json:"hls"`
	IsMaster      bool            `json:"is_master,omitempty"`
	HasAudioTrack bool            `json:"has_audio_track,omitempty"`
	AudioURL      string          `json:"audio_url,omitempty"`
	SubtitleURL   string          `json:"subtitle_url,omitempty"`
	Subtitles     []SubtitleTrack `json:"subtitles,omitempty"`
	SkipIntervals []SkipInterval  `json:"skip_intervals,omitempty"`
}

// ScheduleEntry represents release status and countdown data from animeschedule.net.
type ScheduleEntry struct {
	Route           string `json:"route"`
	EnglishTitle    string `json:"english_title"`
	RomajiTitle     string `json:"romaji_title"`
	Status          string `json:"status"`
	NextSubEpisode  string `json:"next_sub_episode,omitempty"`
	NextSubDatetime string `json:"next_sub_datetime,omitempty"`
	NextDubEpisode  string `json:"next_dub_episode,omitempty"`
	NextDubDatetime string `json:"next_dub_datetime,omitempty"`
}

// Client fetches anime metadata and streams from Miruro's v1 JSON API and
// AnimeSchedule with bounded LRU/TTL caching, singleflight, and backoff.
type Client struct {
	mu           sync.RWMutex
	baseURL      string
	entranceURL  string
	mirrors      []string
	customBase   bool
	scheduleBase      string
	httpClient        *http.Client
	defaultHTTPClient bool
	retry             httpx.RetryPolicy
	userAgent    string
	curlBin      string

	searchCache  *httpx.Cache[[]SearchResult]
	searchFlight httpx.Group[[]SearchResult]
	epCache      *httpx.Cache[[]EpisodeInfo]
	epFlight     httpx.Group[[]EpisodeInfo]
	streamCache  *httpx.Cache[[]Stream]
	streamFlight httpx.Group[[]Stream]
	schedCache   *httpx.Cache[[]ScheduleEntry]
	schedFlight  httpx.Group[[]ScheduleEntry]
}

// NewClient creates a Miruro client using HTTP/2-capable pooled transport.
func NewClient(baseURL, scheduleBase, curlBin string, httpClient *http.Client) *Client {
	trimmedBase := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	customBase := trimmedBase != "" && !isMiruroURL(trimmedBase)
	mirrors := slices.Clone(defaultMiruroMirrors)
	if trimmedBase == "" {
		trimmedBase = mirrors[0]
	} else if !customBase {
		trimmedBase, _ = HostPair(trimmedBase)
		if !slices.Contains(mirrors, trimmedBase) {
			mirrors = append([]string{trimmedBase}, mirrors...)
		}
	} else {
		mirrors = []string{trimmedBase}
	}

	if scheduleBase == "" {
		scheduleBase = "https://animeschedule.net"
	}
	defaultClient := false
	if httpClient == nil {
		defaultClient = true
		tr := httpx.NewTransport()
		var checkRedirect func(*http.Request, []*http.Request) error
		if trimmedBase == "" || httpx.ValidatePublicURL(trimmedBase) == nil {
			tr = httpx.NewSafeTransport()
			checkRedirect = httpx.SafeCheckRedirect
		}
		httpClient = &http.Client{
			Transport:     tr,
			Timeout:       25 * time.Second,
			CheckRedirect: checkRedirect,
		}
	}
	return &Client{
		baseURL:           trimmedBase,
		entranceURL:       defaultMiruroEntrance,
		mirrors:           mirrors,
		customBase:        customBase,
		scheduleBase:      strings.TrimRight(scheduleBase, "/"),
		httpClient:        httpClient,
		defaultHTTPClient: defaultClient,
		retry:        httpx.DefaultRetryPolicy(),
		userAgent:    defaultUserAgent,
		curlBin:      httpx.DetectCurlBin(curlBin),
		searchCache:  httpx.NewCache[[]SearchResult](512),
		epCache:      httpx.NewCache[[]EpisodeInfo](1024),
		streamCache:  httpx.NewCache[[]Stream](512),
		schedCache:   httpx.NewCache[[]ScheduleEntry](256),
	}
}

// HostPair splits a Miruro base URL into its v1 API host (www.<domain>) and
// SSR HTML host (apex <domain>). Non-Miruro hosts (such as local test servers
// or custom proxies) are returned unchanged for both.
func HostPair(baseURL string) (apiBase, htmlBase string) {
	cleaned := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if cleaned == "" {
		return "", ""
	}
	u, err := url.Parse(cleaned)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return cleaned, cleaned
	}
	host := strings.ToLower(u.Hostname())
	if !isMiruroHost(host) {
		return cleaned, cleaned
	}
	apex := strings.TrimPrefix(host, "www.")
	portSuffix := ""
	if p := u.Port(); p != "" {
		portSuffix = ":" + p
	}
	return u.Scheme + "://www." + apex + portSuffix, u.Scheme + "://" + apex + portSuffix
}

func isMiruroHost(host string) bool {
	h := strings.ToLower(strings.TrimSpace(host))
	return strings.HasPrefix(h, "miruro.") || strings.HasPrefix(h, "www.miruro.")
}

func isMiruroURL(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return false
	}
	return isMiruroHost(u.Hostname())
}

// SetMirrors overrides the discovery entrance URL and mirror list (primarily for tests).
func (c *Client) SetMirrors(entranceURL string, mirrors []string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.entranceURL = strings.TrimRight(strings.TrimSpace(entranceURL), "/")
	cleaned := make([]string, 0, len(mirrors))
	for _, m := range mirrors {
		if s := strings.TrimRight(strings.TrimSpace(m), "/"); s != "" && !slices.Contains(cleaned, s) {
			cleaned = append(cleaned, s)
		}
	}
	if len(cleaned) > 0 {
		c.mirrors = cleaned
		c.baseURL = cleaned[0]
		c.customBase = false
	}
	if c.defaultHTTPClient {
		hasNonPublic := c.entranceURL != "" && httpx.ValidatePublicURL(c.entranceURL) != nil
		if !hasNonPublic {
			for _, m := range cleaned {
				if httpx.ValidatePublicURL(m) != nil {
					hasNonPublic = true
					break
				}
			}
		}
		if hasNonPublic {
			c.httpClient = &http.Client{
				Transport: httpx.NewTransport(),
				Timeout:   25 * time.Second,
			}
		}
	}
}

// ActiveBase returns the currently active Miruro API base URL.
func (c *Client) ActiveBase() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.baseURL
}

// ResolveActiveDomain queries the miruro.moe entrance redirector and probes
// fallback mirrors, promoting the first healthy Miruro v1 API host.
func (c *Client) ResolveActiveDomain(ctx context.Context) (string, error) {
	c.mu.RLock()
	custom := c.customBase
	active := c.baseURL
	entrance := c.entranceURL
	mirrors := slices.Clone(c.mirrors)
	c.mu.RUnlock()

	if custom {
		return active, nil
	}

	candidates := make([]string, 0, len(mirrors)+1)
	if entrance != "" {
		if redirected := c.resolveEntranceRedirect(ctx, entrance); redirected != "" {
			apiBase, _ := HostPair(redirected)
			candidates = append(candidates, apiBase)
		}
	}
	for _, m := range mirrors {
		apiBase, _ := HostPair(m)
		if apiBase != "" && !slices.Contains(candidates, apiBase) {
			candidates = append(candidates, apiBase)
		}
	}

	var lastErr error
	for _, cand := range candidates {
		probeCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		err := c.probeAPI(probeCtx, cand)
		cancel()
		if err == nil {
			c.promoteMirror(cand)
			return cand, nil
		}
		lastErr = err
	}
	if lastErr == nil {
		lastErr = errors.New("no miruro mirrors configured")
	}
	return "", fmt.Errorf("miruro domain discovery: %w", lastErr)
}

func (c *Client) resolveEntranceRedirect(ctx context.Context, entrance string) string {
	reqCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()

	c.mu.RLock()
	tr := c.httpClient.Transport
	c.mu.RUnlock()

	redirectClient := &http.Client{
		Transport: tr,
		Timeout:   4 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}

	publicEntrance := httpx.ValidatePublicURL(entrance) == nil

	for _, method := range []string{http.MethodHead, http.MethodGet} {
		req, err := http.NewRequestWithContext(reqCtx, method, entrance, nil)
		if err != nil {
			return ""
		}
		req.Header.Set("User-Agent", c.userAgent)
		resp, err := redirectClient.Do(req)
		if err != nil {
			return ""
		}
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		_ = resp.Body.Close()

		if resp.StatusCode == http.StatusMethodNotAllowed && method == http.MethodHead {
			continue
		}
		if resp.StatusCode < 300 || resp.StatusCode >= 400 {
			return ""
		}
		loc := strings.TrimSpace(resp.Header.Get("Location"))
		if loc == "" {
			return ""
		}
		base, err := url.Parse(entrance)
		if err != nil {
			return ""
		}
		target, err := url.Parse(loc)
		if err != nil {
			return ""
		}
		resolved := base.ResolveReference(target)
		if (resolved.Scheme != "http" && resolved.Scheme != "https") || resolved.Host == "" {
			return ""
		}
		if publicEntrance && (!isMiruroHost(resolved.Hostname()) || httpx.ValidatePublicURL(resolved.String()) != nil) {
			return ""
		}
		return resolved.Scheme + "://" + resolved.Host
	}
	return ""
}

func (c *Client) probeAPI(ctx context.Context, apiBase string) error {
	body, err := c.fetchAPIOnce(ctx, apiBase, "/api/v1/anime?q=frieren&limit=15&sort=-popularity")
	if err != nil {
		return err
	}
	var payload struct {
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return fmt.Errorf("miruro probe %s invalid json: %w", apiBase, err)
	}
	if len(payload.Data) == 0 {
		return fmt.Errorf("miruro probe %s missing data field", apiBase)
	}
	return nil
}

func (c *Client) candidateBases() []string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if c.customBase {
		return []string{c.baseURL}
	}
	out := make([]string, 0, len(c.mirrors)+1)
	if c.baseURL != "" {
		out = append(out, c.baseURL)
	}
	for _, m := range c.mirrors {
		if m != "" && !slices.Contains(out, m) {
			out = append(out, m)
		}
	}
	return out
}

func (c *Client) promoteMirror(base string) {
	apiBase, _ := HostPair(base)
	if apiBase == "" {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.customBase {
		return
	}
	c.baseURL = apiBase
	next := make([]string, 0, len(c.mirrors)+1)
	next = append(next, apiBase)
	for _, m := range c.mirrors {
		if m != "" && m != apiBase {
			next = append(next, m)
		}
	}
	c.mirrors = next
}

type apiTitle struct {
	ID          string              `json:"id"`
	ExternalIDs map[string][]string `json:"external_ids"`
	Title       struct {
		English string `json:"english"`
		Romaji  string `json:"romaji"`
	} `json:"title"`
	Format       string `json:"format"`
	EpisodeCount *int   `json:"episode_count"`
}

func (t apiTitle) toSearchResult() SearchResult {
	title := strings.TrimSpace(t.Title.English)
	if title == "" {
		title = strings.TrimSpace(t.Title.Romaji)
	}
	alID := ""
	if ids := t.ExternalIDs["anilist"]; len(ids) > 0 {
		alID = ids[0]
	}
	malID := ""
	if ids := t.ExternalIDs["mal"]; len(ids) > 0 {
		malID = ids[0]
	}
	eps := 0
	if t.EpisodeCount != nil {
		eps = *t.EpisodeCount
	}
	return SearchResult{
		MiruroID:     t.ID,
		AniListID:    alID,
		MALID:        malID,
		Title:        title,
		EnglishTitle: strings.TrimSpace(t.Title.English),
		RomajiTitle:  strings.TrimSpace(t.Title.Romaji),
		Format:       t.Format,
		Episodes:     eps,
	}
}

// LookupByAniListID resolves an AniList ID directly to its Miruro catalog entry
// via /api/v1/anime?anilist_id_in=<id>&limit=100.
func (c *Client) LookupByAniListID(ctx context.Context, anilistID string) (SearchResult, bool, error) {
	id := strings.TrimSpace(anilistID)
	if id == "" {
		return SearchResult{}, false, nil
	}
	q := url.Values{"anilist_id_in": {id}, "limit": {"100"}}
	body, err := c.fetchAPI(ctx, "/api/v1/anime?"+q.Encode())
	if err != nil {
		return SearchResult{}, false, err
	}
	var payload struct {
		Data []apiTitle `json:"data"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return SearchResult{}, false, err
	}
	for _, t := range payload.Data {
		res := t.toSearchResult()
		if res.AniListID == id && res.MiruroID != "" {
			return res, true, nil
		}
	}
	return SearchResult{}, false, nil
}

// Search queries Miruro's v1 JSON catalog API, falling back to HTML search if needed.
func (c *Client) Search(ctx context.Context, query string) ([]SearchResult, error) {
	q := strings.TrimSpace(query)
	if q == "" {
		return []SearchResult{}, nil
	}

	key := strings.ToLower(q)
	if cached, ok := c.searchCache.Get(key); ok {
		return cached, nil
	}

	return c.searchFlight.Do(ctx, key, func(callCtx context.Context) ([]SearchResult, error) {
		if cached, ok := c.searchCache.Get(key); ok {
			return cached, nil
		}

		params := url.Values{"q": {q}, "limit": {"15"}, "sort": {"-popularity"}}
		if body, err := c.fetchAPI(callCtx, "/api/v1/anime?"+params.Encode()); err == nil {
			var payload struct {
				Data []apiTitle `json:"data"`
			}
			if jsonErr := json.Unmarshal(body, &payload); jsonErr == nil {
				out := make([]SearchResult, 0, len(payload.Data))
				for _, t := range payload.Data {
					res := t.toSearchResult()
					if res.MiruroID != "" && res.Title != "" {
						out = append(out, res)
					}
				}
				c.searchCache.Set(key, out, searchCacheTTL)
				return out, nil
			}
		}

		// Fallback to HTML scraping on apex Miruro host if the v1 API route fails.
		htmlBody, err := c.fetchMiruroHTML(callCtx, "/search?q="+url.QueryEscape(q))
		if err != nil {
			return nil, fmt.Errorf("miruro search %q: %w", q, err)
		}
		results := ParseSearchPage(htmlBody)
		c.searchCache.Set(key, results, searchCacheTTL)
		return results, nil
	})
}

// EpisodeDetails returns rich episode metadata (titles, filler flags, skip times)
// from Miruro's v1 catalog API, falling back to HTML episode scraping if needed.
func (c *Client) EpisodeDetails(ctx context.Context, miruroID string) ([]EpisodeInfo, error) {
	id := strings.TrimSpace(miruroID)
	if id == "" {
		return nil, errors.New("miruro episodes: empty id")
	}

	return httpx.GetOrFetchSWR(ctx, c.epCache, &c.epFlight, id, episodesCacheTTL, 15*time.Minute, func(callCtx context.Context) ([]EpisodeInfo, error) {
		ref := "/api/v1/anime/" + url.PathEscape(id) + "/episodes?limit=10000"
		if body, err := c.fetchAPI(callCtx, ref); err == nil {
			var payload struct {
				Data []struct {
					Number    float64 `json:"episode_number"`
					Kind      string  `json:"kind"`
					Title     string  `json:"title"`
					CanonType string  `json:"canon_type"`
					AiredOn   string  `json:"aired_on"`
					Duration  float64 `json:"duration_seconds"`
					SkipTimes []struct {
						Kind  string  `json:"kind"`
						Start float64 `json:"start_seconds"`
						End   float64 `json:"end_seconds"`
					} `json:"skip_times"`
				} `json:"data"`
			}
			if jsonErr := json.Unmarshal(body, &payload); jsonErr == nil && len(payload.Data) > 0 {
				out := make([]EpisodeInfo, 0, len(payload.Data))
				seen := map[string]struct{}{}
				for _, e := range payload.Data {
					if e.Kind == "special" && e.Number >= 20000 {
						continue
					}
					if e.Number < 1 || e.Number != float64(int(e.Number)) {
						continue
					}
					numStr := strconv.Itoa(int(e.Number))
					if _, dup := seen[numStr]; dup {
						continue
					}
					seen[numStr] = struct{}{}

					skips := make([]SkipInterval, 0, len(e.SkipTimes))
					for _, st := range e.SkipTimes {
						if st.End <= st.Start {
							continue
						}
						t := strings.ToLower(st.Kind)
						lbl := "Skip"
						if t == "op" || t == "intro" || t == "mixed_op" {
							t = "op"
							lbl = "Skip Intro"
						} else if t == "ed" || t == "outro" || t == "mixed_ed" {
							t = "ed"
							lbl = "Skip Outro"
						} else if t == "recap" {
							lbl = "Skip Recap"
						}
						skips = append(skips, SkipInterval{
							Type:      t,
							Label:     lbl,
							StartTime: st.Start,
							EndTime:   st.End,
						})
					}
					out = append(out, EpisodeInfo{
						Number:    numStr,
						Title:     strings.TrimSpace(e.Title),
						Filler:    strings.EqualFold(e.CanonType, "filler"),
						AiredOn:   e.AiredOn,
						Duration:  e.Duration,
						SkipTimes: skips,
					})
				}
				if len(out) > 0 {
					return out, nil
				}
			}
		}

		// Fallback to HTML watch page scraping on apex Miruro host.
		htmlBody, err := c.fetchMiruroHTML(callCtx, fmt.Sprintf("/watch/%s/x?ep=1", url.PathEscape(id)))
		if err != nil {
			return nil, fmt.Errorf("miruro episodes %s: %w", id, err)
		}
		nums := ParseEpisodesPage(htmlBody)
		out := make([]EpisodeInfo, 0, len(nums))
		for _, n := range nums {
			out = append(out, EpisodeInfo{Number: n})
		}
		return out, nil
	})
}

// Episodes returns the sorted list of episode numbers for miruroID.
func (c *Client) Episodes(ctx context.Context, miruroID string) ([]string, error) {
	details, err := c.EpisodeDetails(ctx, miruroID)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(details))
	for _, d := range details {
		out = append(out, d.Number)
	}
	return out, nil
}

// Streams resolves all playable HLS (master playlist preserved for demuxed audio)
// and MP4 streams via Miruro's v1 JSON /play endpoint, falling back to HTML scraping.
func (c *Client) Streams(ctx context.Context, miruroID, episode, mode string) ([]Stream, error) {
	id := strings.TrimSpace(miruroID)
	ep := strings.TrimSpace(episode)
	if id == "" || ep == "" {
		return nil, errors.New("miruro streams: miruro id and episode are required")
	}
	if !strings.EqualFold(mode, "dub") {
		mode = "sub"
	} else {
		mode = "dub"
	}

	cacheKey := id + ":" + ep + ":" + mode
	if cached, ok := c.streamCache.Get(cacheKey); ok {
		return cached, nil
	}

	return c.streamFlight.Do(ctx, cacheKey, func(callCtx context.Context) ([]Stream, error) {
		if cached, ok := c.streamCache.Get(cacheKey); ok {
			return cached, nil
		}

		var candidates []Stream
		var pageSkips []SkipInterval

		// 1. Primary: Miruro v1 JSON playback API (/api/v1/anime/{id}/episodes/{ep}/play).
		playRef := fmt.Sprintf("/api/v1/anime/%s/episodes/%s/play", url.PathEscape(id), url.PathEscape(ep))
		if body, err := c.fetchAPI(callCtx, playRef); err == nil {
			candidates = parsePlayJSON(body, mode)
		}

		// 2. Fallback: HTML watch page parser on apex Miruro host.
		if len(candidates) == 0 {
			htmlBody, err := c.fetchMiruroHTML(callCtx, fmt.Sprintf("/watch/%s/x?ep=%s", url.PathEscape(id), url.QueryEscape(ep)))
			if err != nil {
				return nil, fmt.Errorf("miruro streams %s ep %s: %w", id, ep, err)
			}
			candidates = ParseTracksPage(htmlBody, mode)
			pageSkips = ParsePageSkipIntervals(htmlBody)
		}

		if len(candidates) == 0 {
			return nil, fmt.Errorf("miruro streams %s ep %s (%s): %w", id, ep, mode, ErrNoStreams)
		}

		resolved := make([]Stream, len(candidates))
		var wg sync.WaitGroup
		for i, cand := range candidates {
			if len(pageSkips) > 0 {
				cand.SkipIntervals = pageSkips
			}
			resolved[i] = cand
			if !cand.HLS {
				continue
			}
			resolved[i].IsMaster = true
			wg.Add(1)
			go func(idx int, st Stream) {
				defer wg.Done()
				probeCtx, cancel := context.WithTimeout(callCtx, 4*time.Second)
				defer cancel()
				headers := map[string]string{}
				if st.Referer != "" {
					headers["Referer"] = st.Referer
				}
				if st.Origin != "" {
					headers["Origin"] = st.Origin
				}
				if playlist, err := c.fetchRaw(probeCtx, st.URL, headers); err == nil {
					variants, audioURL := ParseM3U8(playlist, st.URL)
					if audioURL != "" {
						st.HasAudioTrack = true
						st.AudioURL = audioURL
					}
					quals := make([]string, 0, len(variants))
					for _, v := range variants {
						if v.Quality != "" && v.Quality != "default" && !slices.Contains(quals, v.Quality) {
							quals = append(quals, v.Quality)
						}
					}
					st.Qualities = quals
					if len(quals) > 0 {
						st.Quality = quals[0]
					} else {
						st.Quality = "Auto"
					}
				} else if st.Quality == "" || st.Quality == "default" {
					st.Quality = "Auto"
				}
				resolved[idx] = st
			}(i, resolved[i])
		}
		wg.Wait()

		if len(resolved) == 0 {
			return nil, fmt.Errorf("miruro streams %s ep %s (%s): %w", id, ep, mode, ErrNoStreams)
		}

		slices.SortStableFunc(resolved, compareStreamsDesc)
		c.streamCache.Set(cacheKey, resolved, streamsCacheTTL)
		return resolved, nil
	})
}

func parsePlayJSON(body []byte, mode string) []Stream {
	var pb struct {
		Tracks []struct {
			Track     string `json:"track"`
			Providers []struct {
				Provider  string `json:"provider"`
				Subtitles []struct {
					Language string `json:"language"`
					Label    string `json:"label"`
					File     string `json:"file"`
					Format   string `json:"format"`
					Default  bool   `json:"default"`
				} `json:"subtitles"`
				Servers []struct {
					Server  string            `json:"server"`
					Headers map[string]string `json:"headers"`
					Streams []struct {
						URL     string `json:"url"`
						Format  string `json:"format"`
						Quality string `json:"quality"`
					} `json:"streams"`
				} `json:"servers"`
			} `json:"providers"`
		} `json:"tracks"`
	}
	if err := json.Unmarshal(body, &pb); err != nil {
		return nil
	}

	wanted := map[string]bool{"ssub": true, "sub": true}
	if strings.EqualFold(mode, "dub") {
		wanted = map[string]bool{"dub": true}
	}

	out := []Stream{}
	seen := map[string]struct{}{}
	for _, tr := range pb.Tracks {
		if !wanted[strings.ToLower(tr.Track)] {
			continue
		}
		for _, prov := range tr.Providers {
			subs := make([]SubtitleTrack, 0, len(prov.Subtitles))
			for _, sub := range prov.Subtitles {
				if sub.File == "" {
					continue
				}
				fmtLow := strings.ToLower(sub.Format)
	if fmtLow != "" && fmtLow != "vtt" && fmtLow != "webvtt" && fmtLow != "srt" {
					continue
				}
				lbl := sub.Label
				if lbl == "" {
					lbl = sub.Language
				}
				if lbl == "" {
					lbl = "Subtitles"
				}
				subs = append(subs, SubtitleTrack{
					Language: sub.Language,
					Label:    lbl,
					URL:      sub.File,
					Default:  sub.Default,
				})
			}
			defaultSub := pickDefaultEnglishSub(subs)

			for _, srv := range prov.Servers {
				var ref, orig string
				for k, v := range srv.Headers {
					switch strings.ToLower(k) {
					case "referer":
						ref = v
					case "origin":
						orig = v
					}
				}
				if orig == "" && ref != "" {
					orig = originFromURL(ref)
				}
				for _, st := range srv.Streams {
					if st.URL == "" {
						continue
					}
					if _, dup := seen[st.URL]; dup {
						continue
					}
					seen[st.URL] = struct{}{}
					isHLS := strings.Contains(strings.ToLower(st.Format), "hls") ||
						strings.Contains(strings.ToLower(st.URL), ".m3u8")
					q := st.Quality
					if q == "" {
						q = "Auto"
					}
					out = append(out, Stream{
						Quality:     q,
						Server:      srv.Server,
						Provider:    prov.Provider,
						Track:       strings.ToLower(tr.Track),
						URL:         st.URL,
						Referer:     ref,
						Origin:      orig,
						HLS:         isHLS,
						SubtitleURL: defaultSub,
						Subtitles:   subs,
					})
				}
			}
		}
	}
	return out
}

// NextEpisode queries animeschedule.net for release status and countdowns.
func (c *Client) NextEpisode(ctx context.Context, query string) ([]ScheduleEntry, error) {
	q := strings.TrimSpace(query)
	if q == "" {
		return []ScheduleEntry{}, nil
	}

	key := strings.ToLower(q)
	return httpx.GetOrFetchSWR(ctx, c.schedCache, &c.schedFlight, key, scheduleCacheTTL, 30*time.Minute, func(callCtx context.Context) ([]ScheduleEntry, error) {
		apiURL := c.scheduleBase + "/api/v3/anime?q=" + url.QueryEscape(q)
		body, err := c.fetchRaw(callCtx, apiURL, nil)
		if err != nil {
			return nil, fmt.Errorf("schedule search %q: %w", q, err)
		}

		var payload struct {
			Anime []struct {
				Route string `json:"route"`
				Title string `json:"title"`
				Names struct {
					English string `json:"english"`
					Romaji  string `json:"romaji"`
				} `json:"names"`
				Status string `json:"status"`
			} `json:"anime"`
		}

		if err := json.Unmarshal([]byte(body), &payload); err != nil {
			return nil, fmt.Errorf("parse schedule api response: %v", err)
		}

		limit := min(len(payload.Anime), 8)
		entries := make([]ScheduleEntry, limit)
		var wg sync.WaitGroup
		for i, item := range payload.Anime[:limit] {
			eng := item.Names.English
			if eng == "" {
				eng = item.Title
			}
			entry := ScheduleEntry{
				Route:        item.Route,
				EnglishTitle: eng,
				RomajiTitle:  item.Names.Romaji,
				Status:       item.Status,
			}
			if entry.Status == "" {
				entry.Status = "Unknown"
			}
			entries[i] = entry
			if entry.Status != "Finished" && item.Route != "" {
				wg.Add(1)
				go func(idx int, route string) {
					defer wg.Done()
					pageCtx, cancel := context.WithTimeout(callCtx, 5*time.Second)
					defer cancel()
					pageURL := c.scheduleBase + "/anime/" + url.PathEscape(route)
					if page, err := c.fetchRaw(pageCtx, pageURL, nil); err == nil {
						subEp, subDT, dubEp, dubDT := ParseSchedulePage(page)
						entries[idx].NextSubEpisode = subEp
						entries[idx].NextSubDatetime = subDT
						entries[idx].NextDubEpisode = dubEp
						entries[idx].NextDubDatetime = dubDT
					}
				}(i, item.Route)
			}
		}
		wg.Wait()
		return entries, nil
	})
}

// fetchAPI calls Miruro's /api/v1/* endpoints across configured mirrors with
// XOR+gzip unmasking and curl fallback on Cloudflare blocks.
func (c *Client) fetchAPI(ctx context.Context, ref string) ([]byte, error) {
	candidates := c.candidateBases()
	var lastErr error
	for i, cand := range candidates {
		apiBase, _ := HostPair(cand)
		data, err := c.fetchAPIOnce(ctx, apiBase, ref)
		if err == nil {
			if i > 0 {
				c.promoteMirror(apiBase)
			}
			return data, nil
		}
		lastErr = err
	}
	return nil, lastErr
}

func (c *Client) fetchAPIOnce(ctx context.Context, apiBase, ref string) ([]byte, error) {
	targetURL := apiBase + ref
	resp, err := httpx.DoWithRetry(ctx, c.httpClient, c.retry, func(reqCtx context.Context) (*http.Request, error) {
		req, reqErr := http.NewRequestWithContext(reqCtx, http.MethodGet, targetURL, nil)
		if reqErr != nil {
			return nil, reqErr
		}
		req.Header.Set("User-Agent", c.userAgent)
		req.Header.Set("Accept", "application/json, text/plain, */*")
		req.Header.Set("Accept-Language", "en-US,en;q=0.5")
		req.Header.Set("Referer", apiBase+"/")
		req.Header.Set("Origin", apiBase)
		req.Header.Set("Sec-Fetch-Dest", "empty")
		req.Header.Set("Sec-Fetch-Mode", "cors")
		req.Header.Set("Sec-Fetch-Site", "same-origin")
		return req, nil
	})
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()

	data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read miruro api: %w", err)
	}
	if len(data) > maxResponseBytes {
		return nil, fmt.Errorf("miruro api response exceeds %d bytes", maxResponseBytes)
	}

	mediaType, _, _ := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if resp.StatusCode == http.StatusForbidden {
		if c.curlBin != "" {
			if curlData, curlErr := c.fetchAPIViaCurl(ctx, apiBase, targetURL); curlErr == nil {
				return curlData, nil
			}
		}
		return nil, ErrCloudflareBlocked
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("miruro api HTTP %d", resp.StatusCode)
	}
	if mediaType == "text/html" {
		if isChallengeHTML(string(data)) && c.curlBin != "" {
			if curlData, curlErr := c.fetchAPIViaCurl(ctx, apiBase, targetURL); curlErr == nil {
				return curlData, nil
			}
			return nil, ErrCloudflareBlocked
		}
		return nil, errors.New("miruro api returned html shell")
	}
	if mediaType == "application/octet-stream" {
		return unmaskCatalog(data)
	}
	return data, nil
}

func (c *Client) fetchAPIViaCurl(ctx context.Context, apiBase, targetURL string) ([]byte, error) {
	headers := map[string]string{
		"Accept":          "application/json, text/plain, */*",
		"Accept-Language": "en-US,en;q=0.5",
		"Referer":         apiBase + "/",
		"Origin":          apiBase,
		"Sec-Fetch-Dest":  "empty",
		"Sec-Fetch-Mode":  "cors",
		"Sec-Fetch-Site":  "same-origin",
	}
	raw, err := c.fetchBytesViaCurl(ctx, targetURL, headers)
	if err != nil {
		return nil, err
	}
	if isChallengeHTML(string(raw)) {
		return nil, ErrCloudflareBlocked
	}
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) > 0 && (trimmed[0] == '{' || trimmed[0] == '[') {
		return raw, nil
	}
	if len(trimmed) > 0 && trimmed[0] == '<' {
		return nil, errors.New("miruro api returned html shell")
	}
	return unmaskCatalog(raw)
}

func (c *Client) fetchMiruroHTML(ctx context.Context, ref string) (string, error) {
	candidates := c.candidateBases()
	var lastErr error
	for i, cand := range candidates {
		apiBase, htmlBase := HostPair(cand)
		body, err := c.fetchRaw(ctx, htmlBase+ref, nil)
		if err == nil {
			if i > 0 {
				c.promoteMirror(apiBase)
			}
			return body, nil
		}
		lastErr = err
	}
	return "", lastErr
}

// unmaskCatalog reverses Miruro's repeating XOR ("miruro/catalog") over gzip.
func unmaskCatalog(body []byte) ([]byte, error) {
	buf := make([]byte, len(body))
	for i := range body {
		buf[i] = body[i] ^ catalogKey[i%len(catalogKey)]
	}
	zr, err := gzip.NewReader(bytes.NewReader(buf))
	if err != nil {
		return nil, fmt.Errorf("inflate masked miruro payload: %w", err)
	}
	defer func() { _ = zr.Close() }()
	out, err := io.ReadAll(io.LimitReader(zr, maxResponseBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read inflated miruro payload: %w", err)
	}
	if len(out) > maxResponseBytes {
		return nil, fmt.Errorf("inflated miruro payload exceeds %d bytes", maxResponseBytes)
	}
	return out, nil
}

func (c *Client) fetchRaw(ctx context.Context, targetURL string, headers map[string]string) (string, error) {
	resp, err := httpx.DoWithRetry(ctx, c.httpClient, c.retry, func(reqCtx context.Context) (*http.Request, error) {
		req, reqErr := http.NewRequestWithContext(reqCtx, http.MethodGet, targetURL, nil)
		if reqErr != nil {
			return nil, fmt.Errorf("build request: %w", reqErr)
		}
		req.Header.Set("User-Agent", c.userAgent)
		req.Header.Set("Accept", "text/html,application/xhtml+xml,application/json,*/*;q=0.8")
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		return req, nil
	})
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()

	data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if err != nil {
		return "", fmt.Errorf("read response: %w", err)
	}
	if len(data) > maxResponseBytes {
		return "", fmt.Errorf("upstream response exceeds %d bytes", maxResponseBytes)
	}
	body := string(data)

	if isChallengeHTML(body) || resp.StatusCode == http.StatusForbidden {
		if c.curlBin != "" {
			if curlBody, curlErr := c.fetchViaCurl(ctx, targetURL, headers); curlErr == nil {
				return curlBody, nil
			}
		}
		if isChallengeHTML(body) || resp.StatusCode == http.StatusForbidden {
			return "", ErrCloudflareBlocked
		}
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("upstream HTTP %d from %s", resp.StatusCode, targetURL)
	}
	return body, nil
}

func isChallengeHTML(body string) bool {
	lower := strings.ToLower(body)
	return strings.Contains(lower, "<title>just a moment") || strings.Contains(lower, "cf-challenge")
}

func (c *Client) fetchViaCurl(ctx context.Context, targetURL string, headers map[string]string) (string, error) {
	raw, err := c.fetchBytesViaCurl(ctx, targetURL, headers)
	if err != nil {
		return "", err
	}
	body := string(raw)
	if isChallengeHTML(body) {
		return "", ErrCloudflareBlocked
	}
	return body, nil
}

func (c *Client) fetchBytesViaCurl(ctx context.Context, targetURL string, headers map[string]string) ([]byte, error) {
	if !c.customBase {
		if err := httpx.ValidatePublicURL(targetURL); err != nil {
			return nil, err
		}
	}
	args := []string{
		"-fsSL",
		"--proto", "=http,https",
		"--proto-redir", "=http,https",
		"--max-filesize", fmt.Sprintf("%d", maxResponseBytes),
		"-A", c.userAgent,
		"--max-time", "15",
	}
	for k, v := range headers {
		kClean := strings.TrimSpace(strings.NewReplacer("\r", "", "\n", "").Replace(k))
		vClean := strings.TrimSpace(strings.NewReplacer("\r", "", "\n", "").Replace(v))
		if kClean != "" && vClean != "" {
			args = append(args, "-H", kClean+": "+vClean)
		}
	}
	args = append(args, "--", targetURL)

	cmd := exec.CommandContext(ctx, c.curlBin, args...)
	cmd.Env = sanitizedCurlEnv()

	stdout := &httpx.BoundedBuffer{Limit: maxResponseBytes}
	stderr := &httpx.BoundedBuffer{Limit: 16 << 10}
	cmd.Stdout = stdout
	cmd.Stderr = stderr

	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.Buf.String())
		if msg != "" {
			return nil, fmt.Errorf("curl %s: %w (%s)", targetURL, err, msg)
		}
		return nil, fmt.Errorf("curl %s: %w", targetURL, err)
	}
	return stdout.Buf.Bytes(), nil
}

func sanitizedCurlEnv() []string {
	env := []string{"LC_ALL=C"}
	for _, k := range []string{"HTTP_PROXY", "http_proxy", "HTTPS_PROXY", "https_proxy", "NO_PROXY", "no_proxy", "SSL_CERT_FILE", "SSL_CERT_DIR"} {
		if v := os.Getenv(k); v != "" {
			env = append(env, k+"="+v)
		}
	}
	return env
}
