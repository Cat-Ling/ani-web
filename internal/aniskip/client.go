// SPDX-FileCopyrightText: 2026 ani-web contributors
// SPDX-License-Identifier: GPL-3.0-or-later

// Package aniskip fetches crowd-sourced anime opening, ending, and recap
// timestamps from the AniSkip v2 API with LRU/TTL caching and backoff.
package aniskip

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Cat-Ling/ani-web/internal/httpx"
)

const (
	defaultBaseURL  = "https://api.aniskip.com"
	skipCacheTTL    = 15 * time.Minute
	skipNegativeTTL = 2 * time.Minute
	rulesCacheTTL   = 24 * time.Hour
	maxRespBytes    = 1 << 20
)

// Segment represents a skippable interval within an episode (OP, ED, or recap).
type Segment struct {
	SkipID        string  `json:"skip_id,omitempty"`
	Type          string  `json:"type"`
	Label         string  `json:"label"`
	StartTime     float64 `json:"start_time"`
	EndTime       float64 `json:"end_time"`
	EpisodeLength float64 `json:"episode_length,omitempty"`
}

type relationRule struct {
	From struct {
		Start int `json:"start"`
		End   int `json:"end"`
	} `json:"from"`
	To struct {
		Start int `json:"start"`
		End   int `json:"end"`
		MalID int `json:"malId"`
	} `json:"to"`
}

// Client queries AniSkip v2 with bounded caching, singleflight, and retry.
type Client struct {
	baseURL     string
	httpClient  *http.Client
	retry       httpx.RetryPolicy
	cache       *httpx.Cache[[]Segment]
	flight      httpx.Group[[]Segment]
	rulesCache  *httpx.Cache[[]relationRule]
	rulesFlight httpx.Group[[]relationRule]
}

// NewClient creates an AniSkip v2 client.
func NewClient(baseURL string, httpClient *http.Client) *Client {
	if baseURL == "" {
		baseURL = defaultBaseURL
	}
	if httpClient == nil {
		httpClient = &http.Client{
			Transport: httpx.NewTransport(),
			Timeout:   10 * time.Second,
		}
	}
	return &Client{
		baseURL:    strings.TrimRight(baseURL, "/"),
		httpClient: httpClient,
		retry:      httpx.DefaultRetryPolicy(),
		cache:      httpx.NewCache[[]Segment](512),
		rulesCache: httpx.NewCache[[]relationRule](256),
	}
}

// Invalidate clears all cached skip entries for a MAL ID and episode
// across all episode-length buckets (e.g. immediately after a submission).
func (c *Client) Invalidate(malID int, episode string) {
	ep := strings.TrimSpace(episode)
	if c == nil || malID <= 0 || ep == "" {
		return
	}
	c.cache.DeletePrefix(fmt.Sprintf("skip:%d:%s:", malID, ep))
}

// SkipTimes fetches OP, ED, mixed-OP, mixed-ED, and recap intervals for a MAL ID
// and episode number, falling back to AniSkip relation rules if unfound.
// Returns an empty slice (no error) when no skip data exists.
func (c *Client) SkipTimes(ctx context.Context, malID int, episode string, episodeLength float64) ([]Segment, error) {
	return c.skipTimes(ctx, malID, episode, episodeLength, true)
}

func (c *Client) skipTimes(ctx context.Context, malID int, episode string, episodeLength float64, allowRelation bool) ([]Segment, error) {
	ep := strings.TrimSpace(episode)
	if malID <= 0 || ep == "" {
		return []Segment{}, nil
	}
	epNum, err := strconv.ParseFloat(ep, 64)
	if err != nil || math.IsNaN(epNum) || math.IsInf(epNum, 0) || epNum < 0 {
		return []Segment{}, nil
	}
	if math.IsNaN(episodeLength) || math.IsInf(episodeLength, 0) || episodeLength < 0 || episodeLength > 86400 {
		episodeLength = 0
	}

	lenBucket := 0
	if episodeLength > 0 {
		lenBucket = int(math.Round(episodeLength/10.0)) * 10
	}
	cacheKey := fmt.Sprintf("skip:%d:%s:%d", malID, ep, lenBucket)
	if cached, ok := c.cache.Get(cacheKey); ok {
		return cached, nil
	}

	return c.flight.Do(ctx, cacheKey, func(callCtx context.Context) ([]Segment, error) {
		if cached, ok := c.cache.Get(cacheKey); ok {
			return cached, nil
		}

		q := url.Values{}
		q.Add("types", "op")
		q.Add("types", "ed")
		q.Add("types", "mixed-op")
		q.Add("types", "mixed-ed")
		q.Add("types", "recap")
		if episodeLength > 0 {
			q.Set("episodeLength", strconv.FormatFloat(episodeLength, 'f', 3, 64))
		} else {
			q.Set("episodeLength", "0")
		}

		target := fmt.Sprintf("%s/v2/skip-times/%d/%s?%s", c.baseURL, malID, url.PathEscape(ep), q.Encode())
		resp, err := httpx.DoWithRetry(callCtx, c.httpClient, c.retry, func(reqCtx context.Context) (*http.Request, error) {
			req, reqErr := http.NewRequestWithContext(reqCtx, http.MethodGet, target, nil)
			if reqErr != nil {
				return nil, reqErr
			}
			req.Header.Set("Accept", "application/json")
			return req, nil
		})
		if err != nil {
			return nil, fmt.Errorf("aniskip fetch mal=%d ep=%s: %w", malID, ep, err)
		}
		defer func() { _ = resp.Body.Close() }()

		segments := []Segment{}
		found := false
		if resp.StatusCode != http.StatusNotFound {
			if resp.StatusCode < 200 || resp.StatusCode >= 300 {
				return nil, fmt.Errorf("aniskip HTTP %d", resp.StatusCode)
			}
			body, err := io.ReadAll(io.LimitReader(resp.Body, maxRespBytes))
			if err != nil {
				return nil, fmt.Errorf("aniskip read body: %w", err)
			}
			var payload struct {
				Found   bool `json:"found"`
				Results []struct {
					Interval struct {
						StartTime float64 `json:"startTime"`
						EndTime   float64 `json:"endTime"`
					} `json:"interval"`
					SkipID        string  `json:"skipId"`
					SkipType      string  `json:"skipType"`
					EpisodeLength float64 `json:"episodeLength"`
				} `json:"results"`
			}
			if err := json.Unmarshal(body, &payload); err != nil {
				return nil, fmt.Errorf("aniskip decode: %v", err)
			}
			for _, r := range payload.Results {
				if r.Interval.EndTime <= r.Interval.StartTime {
					continue
				}
				segments = append(segments, Segment{
					SkipID:        strings.TrimSpace(r.SkipID),
					Type:          r.SkipType,
					Label:         labelForType(r.SkipType),
					StartTime:     r.Interval.StartTime,
					EndTime:       r.Interval.EndTime,
					EpisodeLength: r.EpisodeLength,
				})
			}
			found = payload.Found && len(segments) > 0
		}

		if !found && allowRelation && epNum >= 1 && math.Floor(epNum) == epNum {
			if targetMal, targetEp, ok := c.resolveRelationTarget(callCtx, malID, int(epNum)); ok {
				if relSegs, relErr := c.skipTimes(callCtx, targetMal, strconv.Itoa(targetEp), episodeLength, false); relErr == nil && len(relSegs) > 0 {
					c.cache.Set(cacheKey, relSegs, skipCacheTTL)
					return relSegs, nil
				}
			}
		}

		if !found {
			empty := []Segment{}
			c.cache.Set(cacheKey, empty, skipNegativeTTL)
			return empty, nil
		}

		segments = normalizeSegments(segments, episodeLength)
		c.cache.Set(cacheKey, segments, skipCacheTTL)
		return segments, nil
	})
}

func (c *Client) resolveRelationTarget(ctx context.Context, malID, epNum int) (int, int, bool) {
	if malID <= 0 || epNum < 1 {
		return 0, 0, false
	}
	rules, err := c.relationRules(ctx, malID)
	if err != nil {
		return 0, 0, false
	}
	for _, r := range rules {
		if r.From.Start < 1 || r.To.MalID <= 0 || r.To.Start < 1 {
			continue
		}
		if epNum < r.From.Start {
			continue
		}
		if r.From.End > 0 && epNum > r.From.End {
			continue
		}
		mappedEp := r.To.Start + (epNum - r.From.Start)
		if r.To.End > 0 && mappedEp > r.To.End {
			continue
		}
		if r.To.MalID == malID && mappedEp == epNum {
			continue
		}
		return r.To.MalID, mappedEp, true
	}
	return 0, 0, false
}

func (c *Client) relationRules(ctx context.Context, malID int) ([]relationRule, error) {
	key := strconv.Itoa(malID)
	if cached, ok := c.rulesCache.Get(key); ok {
		return cached, nil
	}
	return c.rulesFlight.Do(ctx, key, func(callCtx context.Context) ([]relationRule, error) {
		if cached, ok := c.rulesCache.Get(key); ok {
			return cached, nil
		}
		target := fmt.Sprintf("%s/v2/relation-rules/%d", c.baseURL, malID)
		resp, err := httpx.DoWithRetry(callCtx, c.httpClient, c.retry, func(reqCtx context.Context) (*http.Request, error) {
			req, reqErr := http.NewRequestWithContext(reqCtx, http.MethodGet, target, nil)
			if reqErr != nil {
				return nil, reqErr
			}
			req.Header.Set("Accept", "application/json")
			return req, nil
		})
		if err != nil {
			return nil, err
		}
		defer func() { _ = resp.Body.Close() }()

		if resp.StatusCode == http.StatusNotFound {
			empty := []relationRule{}
			c.rulesCache.Set(key, empty, rulesCacheTTL)
			return empty, nil
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return nil, fmt.Errorf("aniskip relation-rules HTTP %d", resp.StatusCode)
		}
		body, err := io.ReadAll(io.LimitReader(resp.Body, maxRespBytes))
		if err != nil {
			return nil, err
		}
		var payload struct {
			Found bool           `json:"found"`
			Rules []relationRule `json:"rules"`
		}
		if err := json.Unmarshal(body, &payload); err != nil {
			return nil, err
		}
		if !payload.Found || len(payload.Rules) == 0 {
			empty := []relationRule{}
			c.rulesCache.Set(key, empty, rulesCacheTTL)
			return empty, nil
		}
		c.rulesCache.Set(key, payload.Rules, rulesCacheTTL)
		return payload.Rules, nil
	})
}

func canonicalCategory(skipType string) string {
	switch strings.ToLower(strings.TrimSpace(skipType)) {
	case "ed", "mixed-ed", "outro", "ending":
		return "ed"
	case "recap":
		return "recap"
	default:
		return "op"
	}
}

func normalizeSegments(segments []Segment, targetLen float64) []Segment {
	if len(segments) <= 1 {
		return segments
	}
	sort.SliceStable(segments, func(i, j int) bool {
		if segments[i].StartTime != segments[j].StartTime {
			return segments[i].StartTime < segments[j].StartTime
		}
		return segments[i].EndTime < segments[j].EndTime
	})
	if targetLen <= 0 {
		return segments
	}
	kept := make([]Segment, 0, len(segments))
	for _, cand := range segments {
		cat := canonicalCategory(cand.Type)
		replaced := false
		for idx, prev := range kept {
			if canonicalCategory(prev.Type) != cat {
				continue
			}
			overlapStart := math.Max(prev.StartTime, cand.StartTime)
			overlapEnd := math.Min(prev.EndTime, cand.EndTime)
			if overlapEnd <= overlapStart {
				continue
			}
			minDur := math.Min(prev.EndTime-prev.StartTime, cand.EndTime-cand.StartTime)
			if minDur > 0 && (overlapEnd-overlapStart)/minDur >= 0.5 {
				prevDiff := math.Abs(prev.EpisodeLength - targetLen)
				candDiff := math.Abs(cand.EpisodeLength - targetLen)
				if prev.EpisodeLength <= 0 {
					prevDiff = math.MaxFloat64
				}
				if cand.EpisodeLength <= 0 {
					candDiff = math.MaxFloat64
				}
				if candDiff < prevDiff {
					kept[idx] = cand
				}
				replaced = true
				break
			}
		}
		if !replaced {
			kept = append(kept, cand)
		}
	}
	return kept
}

func labelForType(skipType string) string {
	switch skipType {
	case "op", "mixed-op":
		return "Skip Intro"
	case "ed", "mixed-ed":
		return "Skip Outro"
	case "recap":
		return "Skip Recap"
	default:
		return "Skip"
	}
}
