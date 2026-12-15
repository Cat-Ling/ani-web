// SPDX-FileCopyrightText: 2026 ani-web contributors
// SPDX-License-Identifier: GPL-3.0-or-later

// Package anilist queries the public AniList GraphQL API for cover artwork,
// synopses, trending catalogs, advanced search, rich series relations, and
// airing schedules with bounded LRU/TTL caching, singleflight, and backoff.
package anilist

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/Cat-Ling/ani-web/internal/httpx"
	"github.com/Cat-Ling/ani-web/internal/offlinedb"
)

const (
	defaultEndpoint = "https://graphql.anilist.co"
	cacheFreshTTL   = 15 * time.Minute
	cacheStaleTTL   = 3 * time.Hour
	catalogFreshTTL = 30 * time.Minute
	catalogStaleTTL = 6 * time.Hour
	detailFreshTTL  = 2 * time.Hour
	detailStaleTTL  = 24 * time.Hour
	tagsFreshTTL    = 12 * time.Hour
	tagsStaleTTL    = 48 * time.Hour
	maxRespBytes    = 4 << 20
)

var errMediaNotFound = errors.New("anilist media not found")

// Trailer holds YouTube/Dailymotion trailer metadata from AniList.
type Trailer struct {
	ID        string `json:"id,omitempty"`
	Site      string `json:"site,omitempty"`
	Thumbnail string `json:"thumbnail,omitempty"`
}

// RelatedMedia represents a relation (sequel, prequel, side story) or recommendation.
type RelatedMedia struct {
	ID           int    `json:"id"`
	RelationType string `json:"relation_type,omitempty"`
	Title        string `json:"title"`
	EnglishTitle string `json:"english_title,omitempty"`
	RomajiTitle  string `json:"romaji_title,omitempty"`
	Format       string `json:"format,omitempty"`
	Status       string `json:"status,omitempty"`
	Episodes     int    `json:"episodes,omitempty"`
	AverageScore int    `json:"average_score,omitempty"`
	IsAdult      bool   `json:"is_adult,omitempty"`
	PosterURL    string `json:"poster_url,omitempty"`
	BannerURL    string `json:"banner_url,omitempty"`
}

// Media holds normalized anime metadata from AniList.
type Media struct {
	ID              int            `json:"id"`
	IDMal           int            `json:"id_mal,omitempty"`
	Title           string         `json:"title"`
	EnglishTitle    string         `json:"english_title,omitempty"`
	RomajiTitle     string         `json:"romaji_title,omitempty"`
	NativeTitle     string         `json:"native_title,omitempty"`
	Description     string         `json:"description,omitempty"`
	Format          string         `json:"format,omitempty"`
	Status          string         `json:"status,omitempty"`
	Episodes        int            `json:"episodes,omitempty"`
	Duration        int            `json:"duration,omitempty"`
	Season          string         `json:"season,omitempty"`
	SeasonYear      int            `json:"season_year,omitempty"`
	AverageScore    int            `json:"average_score,omitempty"`
	Popularity      int            `json:"popularity,omitempty"`
	CountryOfOrigin string         `json:"country_of_origin,omitempty"`
	Genres          []string       `json:"genres"`
	Studios         []string       `json:"studios,omitempty"`
	Synonyms        []string       `json:"synonyms,omitempty"`
	IsAdult         bool           `json:"is_adult,omitempty"`
	PosterURL       string         `json:"poster_url,omitempty"`
	BannerURL       string         `json:"banner_url,omitempty"`
	AccentColor     string         `json:"accent_color,omitempty"`
	Trailer         *Trailer       `json:"trailer,omitempty"`
	NextAiring      *AiringEpisode `json:"next_airing,omitempty"`
	Relations       []RelatedMedia  `json:"relations,omitempty"`
	Recommendations []RelatedMedia  `json:"recommendations,omitempty"`
	Characters      []CharacterEdge `json:"characters,omitempty"`
}

// CharacterEdge holds a primary character and Japanese voice actor from AniList.
type CharacterEdge struct {
	Role            string `json:"role,omitempty"`
	Name            string `json:"name"`
	NativeName      string `json:"native_name,omitempty"`
	ImageURL        string `json:"image_url,omitempty"`
	VoiceActorName  string `json:"voice_actor_name,omitempty"`
	VoiceActorImage string `json:"voice_actor_image,omitempty"`
}

// AiringEpisode holds the next scheduled broadcast timestamp for an airing series.
type AiringEpisode struct {
	Episode         int   `json:"episode"`
	AiringAt        int64 `json:"airing_at"`
	TimeUntilAiring int64 `json:"time_until_airing"`
}

// AiringSlot represents a single entry in the upcoming simulcast schedule.
type AiringSlot struct {
	Episode         int   `json:"episode"`
	AiringAt        int64 `json:"airing_at"`
	TimeUntilAiring int64 `json:"time_until_airing"`
	Media           Media `json:"media"`
}

// SearchFilter defines parameters for AniList advanced search.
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

// MediaTag describes an AniList catalog content tag from MediaTagCollection.
type MediaTag struct {
	Name        string `json:"name"`
	Category    string `json:"category,omitempty"`
	Description string `json:"description,omitempty"`
	IsAdult     bool   `json:"is_adult,omitempty"`
}

// PageResult holds a paginated AniList media search response.
type PageResult struct {
	CurrentPage int     `json:"current_page"`
	HasNextPage bool    `json:"has_next_page"`
	Media       []Media `json:"media"`
}

// Client queries AniList GraphQL with bounded LRU/TTL caching, singleflight,
// priority rate scheduling, circuit breaking, and offline database fallback.
type Client struct {
	endpoint   string
	httpClient *http.Client
	retry      httpx.RetryPolicy
	cache      *httpx.Cache[any]
	flight     httpx.Group[any]
	scheduler  *RateScheduler
	offlineDB  atomic.Pointer[offlinedb.Store]
}

// NewClient creates an AniList GraphQL client.
func NewClient(endpoint string, httpClient *http.Client) *Client {
	if endpoint == "" {
		endpoint = defaultEndpoint
	}
	if httpClient == nil {
		httpClient = &http.Client{
			Transport: httpx.NewTransport(),
			Timeout:   15 * time.Second,
		}
	}
	rpm := defaultAniListRPM
	burst := defaultLimiterBurst
	if endpoint != defaultEndpoint {
		rpm = 6000
		burst = 100
	}
	return &Client{
		endpoint:   endpoint,
		httpClient: httpClient,
		retry:      httpx.DefaultRetryPolicy(),
		cache:      httpx.NewCache[any](8192),
		scheduler:  NewRateScheduler(rpm, burst),
	}
}

// SetOfflineDB attaches a local anime-offline-database store for zero-hit enrichment
// and outage fallback. Safe for concurrent invocation.
func (c *Client) SetOfflineDB(db *offlinedb.Store) {
	if c == nil {
		return
	}
	c.offlineDB.Store(db)
}

// OfflineDB returns the configured offline database store, if any.
func (c *Client) OfflineDB() *offlinedb.Store {
	if c == nil {
		return nil
	}
	return c.offlineDB.Load()
}

// SetScheduler replaces the rate scheduler (primarily for tests).
func (c *Client) SetScheduler(s *RateScheduler) {
	if c == nil {
		return
	}
	c.scheduler = s
}

// SchedulerStats returns current server-side AniList rate-limiter & circuit stats.
func (c *Client) SchedulerStats() LimiterStats {
	if c == nil || c.scheduler == nil {
		return LimiterStats{}
	}
	return c.scheduler.Stats()
}

const mediaFields = `
  id
  idMal
  title { english romaji native }
  description(asHtml: false)
  format
  status
  episodes
  duration
  season
  seasonYear
  averageScore
  popularity
  countryOfOrigin
  genres
  synonyms
  isAdult
  coverImage { extraLarge large color }
  bannerImage
  trailer { id site thumbnail }
  nextAiringEpisode { episode airingAt timeUntilAiring }
`

const detailExtraFields = `
  studios(isMain: true) {
    nodes { name }
  }
  relations {
    edges {
      relationType
      node {
        id
        type
        title { english romaji }
        format
        status
        episodes
        averageScore
        isAdult
        coverImage { large }
        bannerImage
      }
    }
  }
  recommendations(perPage: 10, sort: RATING_DESC) {
    nodes {
      mediaRecommendation {
        id
        type
        title { english romaji }
        format
        status
        episodes
        averageScore
        isAdult
        coverImage { large }
        bannerImage
      }
    }
  }
  characters(page: 1, perPage: 12, sort: [ROLE, RELEVANCE, ID]) {
    edges {
      role
      node {
        name { full native }
        image { large medium }
      }
      voiceActors(language: JAPANESE, sort: [RELEVANCE, ID]) {
        name { full }
        image { large medium }
      }
    }
  }
`

// Trending returns currently trending anime.
func (c *Client) Trending(ctx context.Context, perPage int, allowNSFW bool) ([]Media, error) {
	res, err := c.AdvancedSearch(ctx, SearchFilter{
		Sort:      []string{"TRENDING_DESC"},
		Page:      1,
		PerPage:   perPage,
		AllowNSFW: allowNSFW,
	})
	if err != nil {
		return nil, err
	}
	return res.Media, nil
}

// Popular returns top popular anime.
func (c *Client) Popular(ctx context.Context, perPage int, allowNSFW bool) ([]Media, error) {
	res, err := c.AdvancedSearch(ctx, SearchFilter{
		Sort:      []string{"POPULARITY_DESC"},
		Page:      1,
		PerPage:   perPage,
		AllowNSFW: allowNSFW,
	})
	if err != nil {
		return nil, err
	}
	return res.Media, nil
}

// Seasonal returns popular anime for the current release season.
func (c *Client) Seasonal(ctx context.Context, now time.Time, perPage int, allowNSFW bool) ([]Media, error) {
	season, year := currentSeason(now)
	res, err := c.AdvancedSearch(ctx, SearchFilter{
		Season:    season,
		Year:      year,
		Sort:      []string{"POPULARITY_DESC"},
		Page:      1,
		PerPage:   perPage,
		AllowNSFW: allowNSFW,
	})
	if err != nil {
		return nil, err
	}
	return res.Media, nil
}

// Upcoming returns anticipated anime for the next release season.
func (c *Client) Upcoming(ctx context.Context, now time.Time, perPage int, allowNSFW bool) ([]Media, error) {
	season, year := nextSeason(now)
	res, err := c.AdvancedSearch(ctx, SearchFilter{
		Season:    season,
		Year:      year,
		Sort:      []string{"POPULARITY_DESC"},
		Page:      1,
		PerPage:   perPage,
		AllowNSFW: allowNSFW,
	})
	if err != nil {
		return nil, err
	}
	return res.Media, nil
}

// TopRated returns highest-scored anime on AniList.
func (c *Client) TopRated(ctx context.Context, perPage int, allowNSFW bool) ([]Media, error) {
	res, err := c.AdvancedSearch(ctx, SearchFilter{
		Sort:      []string{"SCORE_DESC"},
		Page:      1,
		PerPage:   perPage,
		AllowNSFW: allowNSFW,
	})
	if err != nil {
		return nil, err
	}
	return res.Media, nil
}

// AdvancedSearch executes a filtered, paginated AniList GraphQL catalog search.
func (c *Client) AdvancedSearch(ctx context.Context, f SearchFilter) (PageResult, error) {
	if f.Page < 1 {
		f.Page = 1
	}
	if f.PerPage < 1 || f.PerPage > 50 {
		f.PerPage = 20
	}
	cleanSort := make([]string, 0, len(f.Sort))
	for _, s := range f.Sort {
		u := strings.ToUpper(strings.TrimSpace(s))
		if u == "" || (u == "SEARCH_MATCH" && strings.TrimSpace(f.Query) == "") {
			continue
		}
		cleanSort = append(cleanSort, u)
	}
	if len(cleanSort) == 0 {
		if strings.TrimSpace(f.Query) != "" {
			cleanSort = []string{"SEARCH_MATCH"}
		} else {
			cleanSort = []string{"POPULARITY_DESC"}
		}
	}
	f.Sort = cleanSort

	cacheKey := fmt.Sprintf("adv:%s:%s:%s:%s:%d:%s:%s:%s:%d:%d:%t:%t",
		strings.ToLower(strings.TrimSpace(f.Query)),
		strings.Join(f.Genres, ","),
		strings.Join(f.Tags, ","),
		f.Season, f.Year, f.Format, f.Status,
		strings.Join(f.Sort, ","), f.Page, f.PerPage, f.AllowNSFW, f.AdultOnly)

	freshTTL := cacheFreshTTL
	staleTTL := cacheStaleTTL
	if strings.TrimSpace(f.Query) == "" {
		freshTTL = catalogFreshTTL
		staleTTL = catalogStaleTTL
	}

	val, err := httpx.GetOrFetchSWR(ctx, c.cache, &c.flight, cacheKey, freshTTL, staleTTL, func(callCtx context.Context) (any, error) {
		vars := map[string]any{
			"page":    f.Page,
			"perPage": f.PerPage,
			"sort":    f.Sort,
		}
		varDefs := []string{"$page: Int", "$perPage: Int", "$sort: [MediaSort]"}
		args := []string{"type: ANIME", "sort: $sort"}

		if !f.AllowNSFW {
			args = append(args, "isAdult: false")
		} else if f.AdultOnly {
			args = append(args, "isAdult: true")
		}
		if q := strings.TrimSpace(f.Query); q != "" {
			varDefs = append(varDefs, "$search: String")
			args = append(args, "search: $search")
			vars["search"] = q
		}
		if len(f.Genres) > 0 {
			varDefs = append(varDefs, "$genres: [String]")
			args = append(args, "genre_in: $genres")
			vars["genres"] = f.Genres
		}
		if len(f.Tags) > 0 {
			varDefs = append(varDefs, "$tags: [String]")
			args = append(args, "tag_in: $tags")
			vars["tags"] = f.Tags
		}
		if f.Season != "" {
			varDefs = append(varDefs, "$season: MediaSeason")
			args = append(args, "season: $season")
			vars["season"] = strings.ToUpper(f.Season)
		}
		if f.Year > 0 {
			varDefs = append(varDefs, "$year: Int")
			args = append(args, "seasonYear: $year")
			vars["year"] = f.Year
		}
		if f.Format != "" {
			varDefs = append(varDefs, "$format: MediaFormat")
			args = append(args, "format: $format")
			vars["format"] = strings.ToUpper(f.Format)
		}
		if f.Status != "" {
			varDefs = append(varDefs, "$status: MediaStatus")
			args = append(args, "status: $status")
			vars["status"] = strings.ToUpper(f.Status)
		}

		query := fmt.Sprintf(`query (%s) {
			Page(page: $page, perPage: $perPage) {
				pageInfo { currentPage hasNextPage }
				media(%s) {
					%s
				}
			}
		}`, strings.Join(varDefs, ", "), strings.Join(args, ", "), mediaFields)

		var resp struct {
			Data struct {
				Page struct {
					PageInfo struct {
						CurrentPage int  `json:"currentPage"`
						HasNextPage bool `json:"hasNextPage"`
					} `json:"pageInfo"`
					Media []rawMedia `json:"media"`
				} `json:"Page"`
			} `json:"data"`
		}
		if err := c.doQuery(callCtx, query, vars, &resp); err != nil {
			return nil, err
		}

		out := PageResult{
			CurrentPage: resp.Data.Page.PageInfo.CurrentPage,
			HasNextPage: resp.Data.Page.PageInfo.HasNextPage,
			Media:       normalizeMediaSlice(resp.Data.Page.Media),
		}
		if out.CurrentPage == 0 {
			out.CurrentPage = f.Page
		}
		return out, nil
	})
	if err != nil {
		if fb, ok := c.offlineSearchFallback(f); ok {
			return fb, nil
		}
		return PageResult{}, err
	}
	return val.(PageResult), nil
}

// MediaDetailByID fetches full metadata for one anime including studios,
// relations (seasons/sequels), recommendations, and trailer.
func (c *Client) MediaDetailByID(ctx context.Context, id int) (Media, bool, error) {
	if id <= 0 {
		return Media{}, false, nil
	}
	cacheKey := fmt.Sprintf("detail:%d", id)
	val, err := httpx.GetOrFetchSWR(ctx, c.cache, &c.flight, cacheKey, detailFreshTTL, detailStaleTTL, func(callCtx context.Context) (any, error) {
		query := fmt.Sprintf(`query ($id: Int) {
			Media(id: $id, type: ANIME) {
				%s
				%s
			}
		}`, mediaFields, detailExtraFields)

		var resp struct {
			Data struct {
				Media *rawMedia `json:"Media"`
			} `json:"data"`
		}
		if err := c.doQuery(callCtx, query, map[string]any{"id": id}, &resp); err != nil {
			return nil, err
		}
		if resp.Data.Media == nil || resp.Data.Media.ID == 0 {
			return nil, errMediaNotFound
		}
		m := resp.Data.Media.normalize()
		if m.IDMal == 0 {
			if db := c.OfflineDB(); db != nil && db.Ready() {
				if rec, ok := db.ByAniListID(m.ID); ok && rec.MALID > 0 {
					m.IDMal = rec.MALID
				}
			}
		}
		c.cache.SetWithStale(fmt.Sprintf("media:%d", m.ID), m, detailFreshTTL, detailStaleTTL)
		return m, nil
	})
	if errors.Is(err, errMediaNotFound) {
		return Media{}, false, nil
	}
	if err != nil || val == nil {
		if db := c.OfflineDB(); db != nil && db.Ready() {
			if rec, ok := db.ByAniListID(id); ok {
				return RecordToMedia(rec, db), true, nil
			}
		}
		return Media{}, false, err
	}
	return val.(Media), true, nil
}

// MediaByIDsOfflineFirst resolves IDs from memory cache and the local offline database
// before touching the AniList API for any remaining unindexed IDs.
func (c *Client) MediaByIDsOfflineFirst(ctx context.Context, ids []int) (map[int]Media, error) {
	result := make(map[int]Media, len(ids))
	missing := make([]int, 0, len(ids))
	db := c.OfflineDB()
	dbReady := db != nil && db.Ready()

	for _, id := range ids {
		if id <= 0 {
			continue
		}
		key := fmt.Sprintf("media:%d", id)
		if v, ok := c.cache.Get(key); ok {
			result[id] = v.(Media)
			continue
		}
		if dbReady {
			if rec, ok := db.ByAniListID(id); ok {
				result[id] = RecordToMedia(rec, nil)
				continue
			}
		}
		missing = append(missing, id)
	}
	if len(missing) == 0 {
		return result, nil
	}
	fetched, err := c.MediaByIDs(ctx, missing)
	for id, m := range fetched {
		result[id] = m
	}
	return result, err
}

// MediaByIDs fetches metadata for up to 50 AniList IDs keyed by ID.
func (c *Client) MediaByIDs(ctx context.Context, ids []int) (map[int]Media, error) {
	result := map[int]Media{}
	missing := make([]int, 0, len(ids))

	for _, id := range ids {
		if id <= 0 {
			continue
		}
		key := fmt.Sprintf("media:%d", id)
		if v, ok := c.cache.Get(key); ok {
			result[id] = v.(Media)
			continue
		}
		missing = append(missing, id)
	}

	if len(missing) == 0 {
		return result, nil
	}
	if len(missing) > 50 {
		missing = missing[:50]
	}

	query := `query ($ids: [Int]) {
		Page(page: 1, perPage: 50) {
			media(id_in: $ids, type: ANIME) {
				` + mediaFields + `
			}
		}
	}`

	var resp struct {
		Data struct {
			Page struct {
				Media []rawMedia `json:"media"`
			} `json:"Page"`
		} `json:"data"`
	}
	if err := c.doQuery(ctx, query, map[string]any{"ids": missing}, &resp); err != nil {
		if db := c.OfflineDB(); db != nil && db.Ready() {
			recs := db.ByAniListIDs(missing)
			for id, rec := range recs {
				result[id] = RecordToMedia(rec, nil)
			}
			if len(recs) > 0 {
				return result, nil
			}
		}
		return result, err
	}

	for _, raw := range resp.Data.Page.Media {
		m := raw.normalize()
		result[m.ID] = m
		c.cache.SetWithStale(fmt.Sprintf("media:%d", m.ID), m, detailFreshTTL, detailStaleTTL)
	}
	return result, nil
}

// AiringPageResult holds a paginated AniList airing schedule response.
type AiringPageResult struct {
	CurrentPage int          `json:"current_page"`
	HasNextPage bool         `json:"has_next_page"`
	Slots       []AiringSlot `json:"slots"`
}

// AiringSchedule returns upcoming anime episodes airing in the next 7 days.
func (c *Client) AiringSchedule(ctx context.Context, now time.Time, perPage int, allowNSFW bool) ([]AiringSlot, error) {
	res, err := c.AiringWindow(ctx, now, now.Add(7*24*time.Hour), 1, perPage, allowNSFW)
	if err != nil {
		return nil, err
	}
	return res.Slots, nil
}

// AiringWindow returns paginated upcoming episodes airing between start and end.
func (c *Client) AiringWindow(ctx context.Context, start, end time.Time, page, perPage int, allowNSFW bool) (AiringPageResult, error) {
	if page < 1 {
		page = 1
	}
	if perPage < 1 || perPage > 50 {
		perPage = 40
	}
	startBucket := start.Unix() / 300
	endBucket := end.Unix() / 300
	cacheKey := fmt.Sprintf("airing:%d:%d:%d:%d:nsfw=%t", startBucket, endBucket, page, perPage, allowNSFW)
	val, err := httpx.GetOrFetchSWR(ctx, c.cache, &c.flight, cacheKey, cacheFreshTTL, cacheStaleTTL, func(callCtx context.Context) (any, error) {
		query := `query ($page: Int, $perPage: Int, $start: Int, $end: Int) {
			Page(page: $page, perPage: $perPage) {
				pageInfo { currentPage hasNextPage }
				airingSchedules(airingAt_greater: $start, airingAt_lesser: $end, sort: [TIME, ID]) {
					episode
					airingAt
					timeUntilAiring
					media {
						` + mediaFields + `
					}
				}
			}
		}`

		var resp struct {
			Data struct {
				Page struct {
					PageInfo struct {
						CurrentPage int  `json:"currentPage"`
						HasNextPage bool `json:"hasNextPage"`
					} `json:"pageInfo"`
					AiringSchedules []struct {
						Episode         int      `json:"episode"`
						AiringAt        int64    `json:"airingAt"`
						TimeUntilAiring int64    `json:"timeUntilAiring"`
						Media           rawMedia `json:"media"`
					} `json:"airingSchedules"`
				} `json:"Page"`
			} `json:"data"`
		}

		err := c.doQuery(callCtx, query, map[string]any{
			"page":    page,
			"perPage": perPage,
			"start":   start.Unix(),
			"end":     end.Unix(),
		}, &resp)
		if err != nil {
			return nil, err
		}

		slots := make([]AiringSlot, 0, len(resp.Data.Page.AiringSchedules))
		for _, s := range resp.Data.Page.AiringSchedules {
			if !allowNSFW && s.Media.IsAdult {
				continue
			}
			slots = append(slots, AiringSlot{
				Episode:         s.Episode,
				AiringAt:        s.AiringAt,
				TimeUntilAiring: s.TimeUntilAiring,
				Media:           s.Media.normalize(),
			})
		}
		out := AiringPageResult{
			CurrentPage: resp.Data.Page.PageInfo.CurrentPage,
			HasNextPage: resp.Data.Page.PageInfo.HasNextPage,
			Slots:       slots,
		}
		if out.CurrentPage == 0 {
			out.CurrentPage = page
		}
		return out, nil
	})
	if err != nil {
		return AiringPageResult{}, err
	}
	return val.(AiringPageResult), nil
}

// MediaTags returns AniList catalog tags from MediaTagCollection, cached and filtered by allowNSFW.
func (c *Client) MediaTags(ctx context.Context, allowNSFW bool) ([]MediaTag, error) {
	const cacheKey = "media_tags"
	val, err := httpx.GetOrFetchSWR(ctx, c.cache, &c.flight, cacheKey, tagsFreshTTL, tagsStaleTTL, func(callCtx context.Context) (any, error) {
		const query = `query {
			MediaTagCollection {
				name
				category
				description
				isAdult
			}
		}`
		var resp struct {
			Data struct {
				MediaTagCollection []struct {
					Name        string `json:"name"`
					Category    string `json:"category"`
					Description string `json:"description"`
					IsAdult     bool   `json:"isAdult"`
				} `json:"MediaTagCollection"`
			} `json:"data"`
		}
		if err := c.doQuery(callCtx, query, nil, &resp); err != nil {
			return nil, err
		}
		out := make([]MediaTag, 0, len(resp.Data.MediaTagCollection))
		for _, t := range resp.Data.MediaTagCollection {
			name := strings.TrimSpace(t.Name)
			if name == "" {
				continue
			}
			out = append(out, MediaTag{
				Name:        name,
				Category:    strings.TrimSpace(t.Category),
				Description: strings.TrimSpace(t.Description),
				IsAdult:     t.IsAdult,
			})
		}
		slices.SortFunc(out, func(a, b MediaTag) int {
			return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
		})
		return out, nil
	})
	if err != nil {
		if db := c.OfflineDB(); db != nil && db.Ready() {
			rawTags := db.Tags(allowNSFW)
			out := make([]MediaTag, 0, len(rawTags))
			for _, t := range rawTags {
				out = append(out, MediaTag{
					Name:    t.Name,
					IsAdult: t.IsAdult,
				})
			}
			return out, nil
		}
		return nil, err
	}
	all := val.([]MediaTag)

	out := make([]MediaTag, 0, len(all))
	for _, t := range all {
		if !allowNSFW && t.IsAdult {
			continue
		}
		out = append(out, t)
	}
	return out, nil
}

type gqlRequest struct {
	Query     string         `json:"query"`
	Variables map[string]any `json:"variables,omitempty"`
}

type schedulerTransport struct {
	base  http.RoundTripper
	sched *RateScheduler
}

func (t schedulerTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	base := t.base
	if base == nil {
		base = http.DefaultTransport
	}
	resp, err := base.RoundTrip(req)
	if t.sched != nil {
		if err != nil {
			t.sched.ObserveError(err)
		} else {
			t.sched.ObserveResponse(resp)
		}
	}
	return resp, err
}

func (c *Client) doQuery(ctx context.Context, query string, vars map[string]any, dst any) error {
	bodyBytes, err := json.Marshal(gqlRequest{
		Query:     query,
		Variables: vars,
	})
	if err != nil {
		return fmt.Errorf("marshal anilist query: %w", err)
	}

	client := c.httpClient
	if c.scheduler != nil {
		client = &http.Client{
			Transport:     schedulerTransport{base: c.httpClient.Transport, sched: c.scheduler},
			Timeout:       c.httpClient.Timeout,
			CheckRedirect: c.httpClient.CheckRedirect,
		}
	}

	prio := PriorityFromContext(ctx)
	resp, err := httpx.DoWithRetry(ctx, client, c.retry, func(reqCtx context.Context) (*http.Request, error) {
		if c.scheduler != nil {
			if schedErr := c.scheduler.Acquire(reqCtx, prio); schedErr != nil {
				return nil, schedErr
			}
		}
		req, reqErr := http.NewRequestWithContext(reqCtx, http.MethodPost, c.endpoint, bytes.NewReader(bodyBytes))
		if reqErr != nil {
			return nil, fmt.Errorf("build anilist request: %w", reqErr)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json")
		return req, nil
	})
	if err != nil {
		return fmt.Errorf("anilist request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusTooManyRequests {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return ErrRateLimited
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("anilist HTTP %d", resp.StatusCode)
	}

	data, err := io.ReadAll(io.LimitReader(resp.Body, maxRespBytes+1))
	if err != nil {
		return fmt.Errorf("read anilist response: %w", err)
	}
	if len(data) > maxRespBytes {
		return fmt.Errorf("anilist response exceeds %d bytes", maxRespBytes)
	}
	var gqlErr struct {
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	if json.Unmarshal(data, &gqlErr) == nil && len(gqlErr.Errors) > 0 {
		return fmt.Errorf("anilist graphql error: %s", gqlErr.Errors[0].Message)
	}
	if err := json.Unmarshal(data, dst); err != nil {
		return fmt.Errorf("decode anilist response: %w", err)
	}
	return nil
}

type rawAiringEpisode struct {
	Episode         int   `json:"episode"`
	AiringAt        int64 `json:"airingAt"`
	TimeUntilAiring int64 `json:"timeUntilAiring"`
}

type rawShortMedia struct {
	ID   int    `json:"id"`
	Type string `json:"type"`
	Title struct {
		English string `json:"english"`
		Romaji  string `json:"romaji"`
	} `json:"title"`
	Format       string `json:"format"`
	Status       string `json:"status"`
	Episodes     int    `json:"episodes"`
	AverageScore int    `json:"averageScore"`
	IsAdult      bool   `json:"isAdult"`
	CoverImage   struct {
		Large string `json:"large"`
	} `json:"coverImage"`
	BannerImage string `json:"bannerImage"`
}

func (r rawShortMedia) isAnime() bool {
	if r.ID <= 0 {
		return false
	}
	if r.Type != "" && !strings.EqualFold(r.Type, "ANIME") {
		return false
	}
	f := strings.ToUpper(strings.TrimSpace(r.Format))
	return f != "MANGA" && f != "NOVEL" && f != "ONE_SHOT"
}

func (r rawShortMedia) toRelated(relType string) RelatedMedia {
	title := r.Title.English
	if title == "" {
		title = r.Title.Romaji
	}
	return RelatedMedia{
		ID:           r.ID,
		RelationType: relType,
		Title:        title,
		EnglishTitle: r.Title.English,
		RomajiTitle:  r.Title.Romaji,
		Format:       r.Format,
		Status:       r.Status,
		Episodes:     r.Episodes,
		AverageScore: r.AverageScore,
		IsAdult:      r.IsAdult,
		PosterURL:    r.CoverImage.Large,
		BannerURL:    r.BannerImage,
	}
}

type rawMedia struct {
	ID    int `json:"id"`
	IDMal int `json:"idMal"`
	Title struct {
		English string `json:"english"`
		Romaji  string `json:"romaji"`
		Native  string `json:"native"`
	} `json:"title"`
	Description     string   `json:"description"`
	Format          string   `json:"format"`
	Status          string   `json:"status"`
	Episodes        int      `json:"episodes"`
	Duration        int      `json:"duration"`
	Season          string   `json:"season"`
	SeasonYear      int      `json:"seasonYear"`
	AverageScore    int      `json:"averageScore"`
	Popularity      int      `json:"popularity"`
	CountryOfOrigin string   `json:"countryOfOrigin"`
	Genres          []string `json:"genres"`
	Synonyms        []string `json:"synonyms"`
	IsAdult         bool     `json:"isAdult"`
	CoverImage      struct {
		ExtraLarge string `json:"extraLarge"`
		Large      string `json:"large"`
		Color      string `json:"color"`
	} `json:"coverImage"`
	BannerImage       string         `json:"bannerImage"`
	Trailer           *Trailer       `json:"trailer"`
	NextAiringEpisode *rawAiringEpisode `json:"nextAiringEpisode"`
	Studios           struct {
		Nodes []struct {
			Name string `json:"name"`
		} `json:"nodes"`
	} `json:"studios"`
	Relations struct {
		Edges []struct {
			RelationType string        `json:"relationType"`
			Node         rawShortMedia `json:"node"`
		} `json:"edges"`
	} `json:"relations"`
	Recommendations struct {
		Nodes []struct {
			MediaRecommendation *rawShortMedia `json:"mediaRecommendation"`
		} `json:"nodes"`
	} `json:"recommendations"`
	Characters struct {
		Edges []struct {
			Role string `json:"role"`
			Node struct {
				Name struct {
					Full   string `json:"full"`
					Native string `json:"native"`
				} `json:"name"`
				Image struct {
					Large  string `json:"large"`
					Medium string `json:"medium"`
				} `json:"image"`
			} `json:"node"`
			VoiceActors []struct {
				Name struct {
					Full string `json:"full"`
				} `json:"name"`
				Image struct {
					Large  string `json:"large"`
					Medium string `json:"medium"`
				} `json:"image"`
			} `json:"voiceActors"`
		} `json:"edges"`
	} `json:"characters"`
}

func (r rawMedia) normalize() Media {
	title := r.Title.English
	if title == "" {
		title = r.Title.Romaji
	}
	poster := r.CoverImage.ExtraLarge
	if poster == "" {
		poster = r.CoverImage.Large
	}
	genres := r.Genres
	if genres == nil {
		genres = []string{}
	}
	studios := make([]string, 0, len(r.Studios.Nodes))
	for _, st := range r.Studios.Nodes {
		if st.Name != "" {
			studios = append(studios, st.Name)
		}
	}
	relations := make([]RelatedMedia, 0, len(r.Relations.Edges))
	for _, edge := range r.Relations.Edges {
		if edge.Node.isAnime() {
			relations = append(relations, edge.Node.toRelated(edge.RelationType))
		}
	}
	recs := make([]RelatedMedia, 0, len(r.Recommendations.Nodes))
	for _, node := range r.Recommendations.Nodes {
		if node.MediaRecommendation != nil && node.MediaRecommendation.isAnime() {
			recs = append(recs, node.MediaRecommendation.toRelated(""))
		}
	}
	chars := make([]CharacterEdge, 0, len(r.Characters.Edges))
	for _, edge := range r.Characters.Edges {
		if edge.Node.Name.Full == "" {
			continue
		}
		img := edge.Node.Image.Large
		if img == "" {
			img = edge.Node.Image.Medium
		}
		ce := CharacterEdge{
			Role:       edge.Role,
			Name:       edge.Node.Name.Full,
			NativeName: edge.Node.Name.Native,
			ImageURL:   img,
		}
		if len(edge.VoiceActors) > 0 {
			ce.VoiceActorName = edge.VoiceActors[0].Name.Full
			ce.VoiceActorImage = edge.VoiceActors[0].Image.Large
			if ce.VoiceActorImage == "" {
				ce.VoiceActorImage = edge.VoiceActors[0].Image.Medium
			}
		}
		chars = append(chars, ce)
	}
	return Media{
		ID:              r.ID,
		IDMal:           r.IDMal,
		Title:           title,
		EnglishTitle:    r.Title.English,
		RomajiTitle:     r.Title.Romaji,
		NativeTitle:     r.Title.Native,
		Description:     stripHTMLTags(r.Description),
		Format:          r.Format,
		Status:          r.Status,
		Episodes:        r.Episodes,
		Duration:        r.Duration,
		Season:          r.Season,
		SeasonYear:      r.SeasonYear,
		AverageScore:    r.AverageScore,
		Popularity:      r.Popularity,
		CountryOfOrigin: r.CountryOfOrigin,
		Genres:          genres,
		Studios:         studios,
		Synonyms:        r.Synonyms,
		IsAdult:         r.IsAdult,
		PosterURL:       poster,
		BannerURL:       r.BannerImage,
		AccentColor:     r.CoverImage.Color,
		Trailer:         r.Trailer,
		NextAiring:      normalizeAiring(r.NextAiringEpisode),
		Relations:       relations,
		Recommendations: recs,
		Characters:      chars,
	}
}


func normalizeAiring(r *rawAiringEpisode) *AiringEpisode {
	if r == nil || (r.Episode == 0 && r.AiringAt == 0) {
		return nil
	}
	return &AiringEpisode{
		Episode:         r.Episode,
		AiringAt:        r.AiringAt,
		TimeUntilAiring: r.TimeUntilAiring,
	}
}

func normalizeMediaSlice(raw []rawMedia) []Media {
	out := make([]Media, 0, len(raw))
	for _, r := range raw {
		out = append(out, r.normalize())
	}
	return out
}

func stripHTMLTags(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	inTag := false
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '<':
			inTag = true
		case '>':
			inTag = false
		default:
			if !inTag {
				b.WriteByte(s[i])
			}
		}
	}
	return strings.TrimSpace(b.String())
}

func currentSeason(t time.Time) (string, int) {
	switch t.Month() {
	case time.January, time.February, time.March:
		return "WINTER", t.Year()
	case time.April, time.May, time.June:
		return "SPRING", t.Year()
	case time.July, time.August, time.September:
		return "SUMMER", t.Year()
	default:
		return "FALL", t.Year()
	}
}

func nextSeason(t time.Time) (string, int) {
	s, y := currentSeason(t)
	switch s {
	case "WINTER":
		return "SPRING", y
	case "SPRING":
		return "SUMMER", y
	case "SUMMER":
		return "FALL", y
	default:
		return "WINTER", y + 1
	}
}

// RecordToMedia converts an offline database Record to an anilist.Media model,
// optionally hydrating related anime nodes when db is provided.
func RecordToMedia(rec offlinedb.Record, db *offlinedb.Store) Media {
	poster := rec.PosterURL
	if poster == "" {
		poster = rec.ThumbURL
	}
	genres := slices.Clone(rec.Tags)
	if len(genres) > 5 {
		genres = genres[:5]
	}
	m := Media{
		ID:           rec.AniListID,
		IDMal:        rec.MALID,
		Title:        rec.Title,
		RomajiTitle:  rec.Title,
		Synonyms:     slices.Clone(rec.Synonyms),
		Format:       rec.Format,
		Status:       rec.Status,
		Episodes:     rec.Episodes,
		Duration:     rec.DurationMin,
		Season:       rec.Season,
		SeasonYear:   rec.SeasonYear,
		AverageScore: rec.AverageScore,
		Genres:       genres,
		Studios:      slices.Clone(rec.Studios),
		IsAdult:      rec.IsAdult,
		PosterURL:    poster,
	}
	if db != nil && rec.AniListID > 0 && len(rec.RelatedAniListIDs) > 0 {
		relRecs := db.RelatedByAniListID(rec.AniListID, true, 12)
		if len(relRecs) > 0 {
			rels := make([]RelatedMedia, 0, len(relRecs))
			for _, r := range relRecs {
				relPoster := r.PosterURL
				if relPoster == "" {
					relPoster = r.ThumbURL
				}
				rels = append(rels, RelatedMedia{
					ID:           r.AniListID,
					RelationType: "RELATED",
					Title:        r.Title,
					RomajiTitle:  r.Title,
					Format:       r.Format,
					Status:       r.Status,
					Episodes:     r.Episodes,
					AverageScore: r.AverageScore,
					IsAdult:      r.IsAdult,
					PosterURL:    relPoster,
				})
			}
			m.Relations = rels
		}
	}
	return m
}

func (c *Client) offlineSearchFallback(f SearchFilter) (PageResult, bool) {
	db := c.OfflineDB()
	if db == nil || !db.Ready() {
		return PageResult{}, false
	}
	if len(f.Sort) == 1 && f.Sort[0] == "TRENDING_DESC" &&
		strings.TrimSpace(f.Query) == "" && f.Season == "" && f.Year == 0 &&
		len(f.Genres) == 0 && len(f.Tags) == 0 && f.Format == "" && f.Status == "" && !f.AdultOnly {
		recs := db.Trending(time.Now(), f.PerPage, f.AllowNSFW)
		items := make([]Media, 0, len(recs))
		for _, r := range recs {
			items = append(items, RecordToMedia(r, nil))
		}
		return PageResult{
			CurrentPage: 1,
			HasNextPage: false,
			Media:       items,
		}, true
	}

	res := db.Search(offlinedb.SearchFilter{
		Query:     f.Query,
		Genres:    f.Genres,
		Tags:      f.Tags,
		Season:    f.Season,
		Year:      f.Year,
		Format:    f.Format,
		Status:    f.Status,
		Sort:      f.Sort,
		Page:      f.Page,
		PerPage:   f.PerPage,
		AllowNSFW: f.AllowNSFW,
		AdultOnly: f.AdultOnly,
	})
	items := make([]Media, 0, len(res.Records))
	for _, r := range res.Records {
		items = append(items, RecordToMedia(r, nil))
	}
	return PageResult{
		CurrentPage: res.CurrentPage,
		HasNextPage: res.HasNextPage,
		Media:       items,
	}, true
}
