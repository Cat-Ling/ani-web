// SPDX-FileCopyrightText: 2026 ani-web contributors
// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"maps"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/Cat-Ling/ani-web/internal/anilist"
	"github.com/Cat-Ling/ani-web/internal/aniskip"
	"github.com/Cat-Ling/ani-web/internal/config"
	"github.com/Cat-Ling/ani-web/internal/httpx"
	"github.com/Cat-Ling/ani-web/internal/miruro"
	"github.com/Cat-Ling/ani-web/internal/offlinedb"
	"github.com/Cat-Ling/ani-web/internal/providers"
)

type enrichedSearchResult struct {
	MiruroID     string   `json:"miruro_id"`
	AniListID    string   `json:"anilist_id"`
	MALID        string   `json:"mal_id,omitempty"`
	Title        string   `json:"title"`
	EnglishTitle string   `json:"english_title,omitempty"`
	RomajiTitle  string   `json:"romaji_title,omitempty"`
	Format       string   `json:"format,omitempty"`
	Status       string   `json:"status,omitempty"`
	Episodes     int      `json:"episodes,omitempty"`
	SeasonYear   int      `json:"season_year,omitempty"`
	AverageScore int      `json:"average_score,omitempty"`
	Genres       []string `json:"genres"`
	IsAdult      bool     `json:"is_adult,omitempty"`
	PosterURL    string   `json:"poster_url,omitempty"`
	BannerURL    string   `json:"banner_url,omitempty"`
	Description  string   `json:"description,omitempty"`
}

type proxiedSubtitle struct {
	Language string `json:"language"`
	Label    string `json:"label"`
	ProxyURL string `json:"proxy_url"`
	RawURL   string `json:"raw_url"`
	Default  bool   `json:"default,omitempty"`
}

type proxiedStream struct {
	Quality          string                `json:"quality"`
	Qualities        []string              `json:"qualities,omitempty"`
	Server           string                `json:"server"`
	Provider         string                `json:"provider,omitempty"`
	Track            string                `json:"track"`
	HLS              bool                  `json:"hls"`
	IsMaster         bool                  `json:"is_master,omitempty"`
	HasAudioTrack    bool                  `json:"has_audio_track,omitempty"`
	ProxyURL         string                `json:"proxy_url"`
	ProxySubtitleURL string                `json:"proxy_subtitle_url,omitempty"`
	ProxyAudioURL    string                `json:"proxy_audio_url,omitempty"`
	Subtitles        []proxiedSubtitle     `json:"subtitles"`
	SkipIntervals    []miruro.SkipInterval `json:"skip_intervals,omitempty"`
	RawURL           string                `json:"raw_url"`
	Referer          string                `json:"referer,omitempty"`
	Origin           string                `json:"origin,omitempty"`
	SubtitleURL      string                `json:"subtitle_url,omitempty"`
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	ageSig := detectAgeSignal(r)
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Vary", "Cookie, Sec-CH-Age-Bracket, X-Age-Range")
	resp := map[string]any{
		"status":          "ok",
		"default_mode":    s.cfg.Mode,
		"default_quality": s.cfg.Quality,
		"default_nsfw":    s.cfg.AllowNSFW && ageSig.Status != ageStatusMinor,
		"age_signal":      ageSig.Status,
		"pow_required":    s.cfg.PoWEnabled,
		"pow_verified":    !s.cfg.PoWEnabled || s.hasValidClearance(r),
		"anilist_direct":  s.cfg.AniListURL == config.DefaultAniListURL,
		"anilist_limiter": s.anilist.SchedulerStats(),
	}
	if db := s.offlineDB.Load(); db != nil {
		resp["offline_db"] = db.Status()
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) allowNSFW(r *http.Request) bool {
	if detectAgeSignal(r).Status == ageStatusMinor {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(r.URL.Query().Get("nsfw"))) {
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	default:
		return s.cfg.AllowNSFW
	}
}

func (s *Server) buildHomePayload(ctx context.Context, allowNSFW bool) map[string]any {
	var (
		wg       sync.WaitGroup
		trending = []anilist.Media{}
		seasonal = []anilist.Media{}
		upcoming = []anilist.Media{}
		popular  = []anilist.Media{}
		topRated = []anilist.Media{}
		airing   = []anilist.AiringSlot{}
		warnings = []string{}
		warnMu   sync.Mutex
	)

	addWarn := func(msg string) {
		warnMu.Lock()
		warnings = append(warnings, msg)
		warnMu.Unlock()
	}

	now := time.Now()
	wg.Add(6)
	go func() {
		defer wg.Done()
		items, err := s.anilist.Trending(ctx, 18, allowNSFW)
		if err != nil {
			s.logger.Warn("fetch trending failed", "err", err)
			addWarn("trending catalog unavailable")
			return
		}
		trending = items
	}()
	go func() {
		defer wg.Done()
		items, err := s.anilist.Seasonal(ctx, now, 18, allowNSFW)
		if err != nil {
			s.logger.Warn("fetch seasonal failed", "err", err)
			return
		}
		seasonal = items
	}()
	go func() {
		defer wg.Done()
		items, err := s.anilist.Upcoming(ctx, now, 18, allowNSFW)
		if err != nil {
			s.logger.Warn("fetch upcoming failed", "err", err)
			return
		}
		upcoming = items
	}()
	go func() {
		defer wg.Done()
		items, err := s.anilist.Popular(ctx, 18, allowNSFW)
		if err != nil {
			s.logger.Warn("fetch popular failed", "err", err)
			return
		}
		popular = items
	}()
	go func() {
		defer wg.Done()
		items, err := s.anilist.TopRated(ctx, 18, allowNSFW)
		if err != nil {
			s.logger.Warn("fetch top rated failed", "err", err)
			return
		}
		topRated = items
	}()
	go func() {
		defer wg.Done()
		slots, err := s.anilist.AiringSchedule(ctx, now, 24, allowNSFW)
		if err != nil {
			s.logger.Warn("fetch airing schedule failed", "err", err)
			return
		}
		airing = slots
	}()
	wg.Wait()

	hero := make([]anilist.Media, 0, 6)
	for _, m := range trending {
		if m.BannerURL != "" && len(hero) < 6 {
			hero = append(hero, m)
		}
	}
	if len(hero) == 0 && len(trending) > 0 {
		limit := len(trending)
		if limit > 5 {
			limit = 5
		}
		hero = append(hero, trending[:limit]...)
	}
	var spotlight *anilist.Media
	if len(hero) > 0 {
		cp := hero[0]
		spotlight = &cp
	}

	return map[string]any{
		"spotlight": spotlight,
		"hero":      hero,
		"trending":  trending,
		"seasonal":  seasonal,
		"upcoming":  upcoming,
		"popular":   popular,
		"top_rated": topRated,
		"airing":    airing,
		"warnings":  warnings,
		"defaults": map[string]string{
			"mode":    s.cfg.Mode,
			"quality": s.cfg.Quality,
		},
	}
}

func stripWeakETag(tag string) string {
	t := strings.TrimSpace(tag)
	if strings.HasPrefix(t, "W/") || strings.HasPrefix(t, "w/") {
		return strings.TrimSpace(t[2:])
	}
	return t
}

func etagMatches(inmHeader, currentETag string) bool {
	target := stripWeakETag(currentETag)
	if target == "" {
		return false
	}
	for _, part := range strings.Split(inmHeader, ",") {
		p := strings.TrimSpace(part)
		if p == "*" || stripWeakETag(p) == target {
			return true
		}
	}
	return false
}

func (s *Server) setCatalogCacheControl(w http.ResponseWriter, r *http.Request, directive string) {
	scope := "public"
	if s.allowNSFW(r) || detectAgeSignal(r).Status == ageStatusMinor {
		scope = "private"
	}
	w.Header().Set("Cache-Control", scope+", "+directive)
	w.Header().Add("Vary", "Accept-Encoding")
}

func (s *Server) buildPublicHomeCached(ctx context.Context, allowNSFW bool) (cachedHomeResponse, error) {
	key := "home:nsfw=0"
	if allowNSFW {
		key = "home:nsfw=1"
	}
	return httpx.GetOrFetchSWR(ctx, s.homeCache, &s.homeFlight, key, 15*time.Minute, 60*time.Minute, func(callCtx context.Context) (cachedHomeResponse, error) {
		payload := s.buildHomePayload(callCtx, allowNSFW)
		trending, _ := payload["trending"].([]anilist.Media)
		seasonal, _ := payload["seasonal"].([]anilist.Media)
		popular, _ := payload["popular"].([]anilist.Media)
		if len(trending) == 0 && len(seasonal) == 0 && len(popular) == 0 {
			return cachedHomeResponse{}, errors.New("home catalog empty")
		}
		raw, err := json.Marshal(payload)
		if err != nil {
			return cachedHomeResponse{}, err
		}
		sum := sha256.Sum256(raw)
		return cachedHomeResponse{
			body: raw,
			etag: `"home-` + hex.EncodeToString(sum[:8]) + `"`,
		}, nil
	})
}

// WarmPublicHome primes the public SFW home catalog in the background on startup.
func (s *Server) WarmPublicHome(ctx context.Context) {
	warmCtx, cancel := context.WithTimeout(anilist.WithPriority(ctx, anilist.PriorityLow), 10*time.Second)
	defer cancel()
	_, _ = s.buildPublicHomeCached(warmCtx, false)
}

func (s *Server) handleHome(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	allowNSFW := s.allowNSFW(r)

	entry, err := s.buildPublicHomeCached(ctx, allowNSFW)
	if err != nil {
		writeError(w, http.StatusBadGateway, "home catalog unavailable")
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	s.setCatalogCacheControl(w, r, "max-age=120, stale-while-revalidate=300")
	w.Header().Set("ETag", entry.etag)
	if etagMatches(r.Header.Get("If-None-Match"), entry.etag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(entry.body)
}

func (s *Server) handleSearch(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	allowNSFW := s.allowNSFW(r)
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if q == "" {
		writeJSON(w, http.StatusOK, map[string]any{"results": []enrichedSearchResult{}})
		return
	}

	raw, err := s.miruro.Search(ctx, q)
	if err != nil {
		if errors.Is(err, miruro.ErrCloudflareBlocked) {
			writeError(w, http.StatusBadGateway, "search upstream temporarily blocked")
			return
		}
		s.logger.Error("miruro search failed", "query", q, "err", err)
		writeError(w, http.StatusBadGateway, "search upstream unavailable")
		return
	}

	ids := make([]int, 0, len(raw))
	for _, item := range raw {
		if n, err := strconv.Atoi(item.AniListID); err == nil && n > 0 {
			ids = append(ids, n)
		}
	}

	metaMap, _ := s.anilist.MediaByIDsOfflineFirst(anilist.WithPriority(ctx, anilist.PriorityHigh), ids)
	out := make([]enrichedSearchResult, 0, len(raw))
	for _, item := range raw {
		res := enrichedSearchResult{
			MiruroID:     item.MiruroID,
			AniListID:    item.AniListID,
			MALID:        item.MALID,
			Title:        item.Title,
			EnglishTitle: item.EnglishTitle,
			RomajiTitle:  item.RomajiTitle,
			Format:       item.Format,
			Genres:       []string{},
		}
		if n, err := strconv.Atoi(item.AniListID); err == nil {
			if m, ok := metaMap[n]; ok {
				res.Status = m.Status
				res.Episodes = m.Episodes
				res.SeasonYear = m.SeasonYear
				res.AverageScore = m.AverageScore
				res.Genres = m.Genres
				res.PosterURL = m.PosterURL
				res.BannerURL = m.BannerURL
				res.Description = m.Description
				res.IsAdult = m.IsAdult
				if res.MALID == "" && m.IDMal > 0 {
					res.MALID = strconv.Itoa(m.IDMal)
				}
			}
		}
		if !allowNSFW && res.IsAdult {
			continue
		}
		out = append(out, res)
	}

	s.setCatalogCacheControl(w, r, "max-age=180, stale-while-revalidate=300")
	writeJSON(w, http.StatusOK, map[string]any{"results": out})
}

func (s *Server) handleProviders(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"providers": s.registry.List(),
	})
}

func (s *Server) handleResolve(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	anilistID := strings.TrimSpace(r.URL.Query().Get("anilist_id"))
	title := strings.TrimSpace(r.URL.Query().Get("title"))
	if title == "" && anilistID == "" {
		writeError(w, http.StatusBadRequest, "title or anilist_id query parameter is required")
		return
	}

	ageSig := detectAgeSignal(r)
	var isAdult *bool
	if ageSig.Status == ageStatusMinor {
		v := false
		isAdult = &v
	} else {
		switch strings.ToLower(strings.TrimSpace(r.URL.Query().Get("is_adult"))) {
		case "1", "true", "yes":
			v := true
			isAdult = &v
		case "0", "false", "no":
			v := false
			isAdult = &v
		}
	}

	res, err := s.resolver.Resolve(ctx, providers.ResolveRequest{
		AniListID: anilistID,
		Title:     title,
		IsAdult:   isAdult,
	})
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]any{
			"error":             "no confident stream match found on enabled providers",
			"message":           "no confident stream match found on enabled providers",
			"providers_checked": res.ProvidersChecked,
		})
		return
	}
	if ageSig.Status == ageStatusMinor && res.Adult {
		writeError(w, http.StatusForbidden, "18+ content is restricted")
		return
	}
	if ageSig.Status == ageStatusMinor {
		w.Header().Set("Cache-Control", "private, max-age=300")
	} else {
		w.Header().Set("Cache-Control", "public, max-age=600, stale-while-revalidate=300")
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleAnimeDetail(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	miruroID := strings.TrimSpace(r.PathValue("miruroID"))
	anilistIDStr := strings.TrimSpace(r.URL.Query().Get("anilist_id"))
	titleHint := strings.TrimSpace(r.URL.Query().Get("title"))
	if miruroID == "" {
		writeError(w, http.StatusBadRequest, "anime id is required")
		return
	}
	if detectAgeSignal(r).Status == ageStatusMinor {
		if p, _, err := s.registry.Route(miruroID); err == nil && p.Adult() {
			writeError(w, http.StatusForbidden, "18+ content is restricted")
			return
		}
	}

	token, _, _ := s.extractAuthSession(r)
	var (
		wg        sync.WaitGroup
		epDetails []miruro.EpisodeInfo
		epProv    providers.Provider
		epErr     error
		meta      *anilist.Media
		userState anilist.UserMediaState
	)

	wg.Add(1)
	go func() {
		defer wg.Done()
		epDetails, epProv, epErr = s.registry.Episodes(ctx, miruroID)
	}()

	if n, err := strconv.Atoi(anilistIDStr); err == nil && n > 0 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if found, ok, err := s.anilist.MediaDetailByID(anilist.WithPriority(ctx, anilist.PriorityHigh), n); err == nil && ok {
				meta = &found
			}
		}()
		if token != "" {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if st, err := s.anilist.UserMediaStateByID(ctx, token, n); err == nil {
					userState = st
				}
			}()
		}
	}
	wg.Wait()

	if meta == nil && titleHint != "" {
		if sr, sErr := s.anilist.AdvancedSearch(ctx, anilist.SearchFilter{
			Query:     titleHint,
			PerPage:   5,
			AllowNSFW: s.allowNSFW(r),
		}); sErr == nil {
			bestID := 0
			bestScore := 0.0
			for _, cand := range sr.Media {
				sc := providers.BestTitleScore(
					[]string{titleHint},
					[]string{cand.Title, cand.EnglishTitle, cand.RomajiTitle},
				)
				if sc >= providers.MinMatchScore && sc > bestScore {
					bestScore = sc
					bestID = cand.ID
				}
			}
			if bestID > 0 {
				if found, ok, dErr := s.anilist.MediaDetailByID(ctx, bestID); dErr == nil && ok {
					meta = &found
					anilistIDStr = strconv.Itoa(bestID)
					if token != "" {
						if st, stErr := s.anilist.UserMediaStateByID(ctx, token, bestID); stErr == nil {
							userState = st
						}
					}
				}
			}
		}
	}

	if epErr != nil {
		if errors.Is(epErr, miruro.ErrCloudflareBlocked) {
			writeError(w, http.StatusBadGateway, "upstream blocked while loading episodes")
			return
		}
		s.logger.Error("fetch episodes failed", "miruro_id", miruroID, "err", epErr)
		writeError(w, http.StatusBadGateway, "failed to load episode list")
		return
	}

	epDetails = annotateEpisodeReleaseStatus(epDetails, meta, time.Now())

	malID := 0
	if meta != nil {
		malID = meta.IDMal
	}

	episodes := make([]string, 0, len(epDetails))
	for _, d := range epDetails {
		episodes = append(episodes, d.Number)
	}

	provID, provName, provAdult := "miruro", "Miruro", false
	if epProv != nil {
		provID = epProv.ID()
		provName = epProv.Name()
		provAdult = epProv.Adult()
	}
	if detectAgeSignal(r).Status == ageStatusMinor && (provAdult || (meta != nil && meta.IsAdult)) {
		writeError(w, http.StatusForbidden, "18+ content is restricted")
		return
	}
	if token != "" {
		w.Header().Set("Cache-Control", "private, no-store")
		w.Header().Set("Vary", "Cookie, Authorization, Accept-Encoding")
	} else {
		s.setCatalogCacheControl(w, r, "max-age=180, stale-while-revalidate=300")
		w.Header().Set("Vary", "Cookie, Authorization, Accept-Encoding")
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"miruro_id":        miruroID,
		"provider_id":      provID,
		"provider_name":    provName,
		"provider_adult":   provAdult,
		"anilist_id":       anilistIDStr,
		"mal_id":           malID,
		"episodes":         episodes,
		"episode_details":  epDetails,
		"metadata":         meta,
		"is_favourite":     userState.IsFavourite,
		"media_list_entry": userState.MediaListEntry,
	})
}

func (s *Server) handleStreams(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	miruroID := strings.TrimSpace(r.PathValue("miruroID"))
	episode := strings.TrimSpace(r.PathValue("episode"))
	mode := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("mode")))
	if mode != "dub" {
		mode = "sub"
	}
	quality := strings.TrimSpace(r.URL.Query().Get("quality"))
	if quality == "" {
		quality = s.cfg.Quality
	}
	if anilistID := parseOptionalInt(r.URL.Query().Get("anilist_id")); anilistID > 0 && !s.allowNSFW(r) {
		adultKnown := false
		if db := s.offlineDB.Load(); db != nil && db.Ready() {
			if rec, ok := db.ByAniListID(anilistID); ok {
				adultKnown = true
				if rec.IsAdult {
					writeError(w, http.StatusForbidden, "18+ content is restricted")
					return
				}
			}
		}
		if !adultKnown {
			if meta, ok, metaErr := s.anilist.MediaDetailByID(ctx, anilistID); metaErr == nil && ok && meta.IsAdult {
				writeError(w, http.StatusForbidden, "18+ content is restricted")
				return
			}
		}
	}
	if detectAgeSignal(r).Status == ageStatusMinor {
		if p, _, err := s.registry.Route(miruroID); err == nil && p.Adult() {
			writeError(w, http.StatusForbidden, "18+ content is restricted")
			return
		}
	}

	streams, stProv, err := s.registry.Streams(ctx, miruroID, episode, mode)
	if err != nil {
		if errors.Is(err, miruro.ErrCloudflareBlocked) {
			writeError(w, http.StatusBadGateway, "upstream blocked while resolving streams")
			return
		}
		if errors.Is(err, miruro.ErrNoStreams) {
			writeError(w, http.StatusNotFound, "no streams found for this episode and audio mode")
			return
		}
		s.logger.Error("fetch streams failed", "miruro_id", miruroID, "episode", episode, "err", err)
		writeError(w, http.StatusBadGateway, "failed to resolve streams")
		return
	}
	if detectAgeSignal(r).Status == ageStatusMinor && stProv != nil && stProv.Adult() {
		writeError(w, http.StatusForbidden, "18+ content is restricted")
		return
	}

	selected, _ := miruro.SelectQuality(streams, quality)
	proxied := make([]proxiedStream, 0, len(streams))
	selectedIndex := 0
	matchedSelected := false
	for i, st := range streams {
		if !matchedSelected && st.URL == selected.URL && st.Quality == selected.Quality && st.Server == selected.Server {
			selectedIndex = i
			matchedSelected = true
		}
		proxied = append(proxied, s.toProxiedStream(st))
	}

	w.Header().Set("Cache-Control", "no-store")
	provID, provName := "miruro", "Miruro"
	if stProv != nil {
		provID = stProv.ID()
		provName = stProv.Name()
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"miruro_id":      miruroID,
		"provider_id":    provID,
		"provider_name":  provName,
		"episode":        episode,
		"mode":           mode,
		"selected_index": selectedIndex,
		"streams":        proxied,
	})
}

func (s *Server) handleSkipTimes(w http.ResponseWriter, r *http.Request) {
	malID, err := strconv.Atoi(strings.TrimSpace(r.PathValue("malID")))
	if err != nil || malID <= 0 {
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, map[string]any{"found": false, "segments": []aniskip.Segment{}, "results": []any{}})
		return
	}
	episode := strings.TrimSpace(r.PathValue("episode"))
	epLen, _ := strconv.ParseFloat(strings.TrimSpace(r.URL.Query().Get("length")), 64)
	if math.IsNaN(epLen) || math.IsInf(epLen, 0) || epLen < 0 || epLen > 86400 {
		epLen = 0
	}

	segs, err := s.aniskip.SkipTimes(r.Context(), malID, episode, epLen)
	if err != nil {
		s.logger.Debug("aniskip lookup failed", "mal_id", malID, "episode", episode, "err", err)
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, map[string]any{"found": false, "segments": []aniskip.Segment{}, "results": []any{}})
		return
	}

	results := make([]map[string]any, 0, len(segs))
	for _, seg := range segs {
		results = append(results, map[string]any{
			"skipId":   seg.SkipID,
			"skipType": seg.Type,
			"interval": map[string]float64{
				"startTime": seg.StartTime,
				"endTime":   seg.EndTime,
			},
			"episodeLength": seg.EpisodeLength,
		})
	}

	if len(segs) > 0 {
		w.Header().Set("Cache-Control", "public, max-age=300, stale-while-revalidate=600")
	} else {
		w.Header().Set("Cache-Control", "no-store")
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"found":    len(segs) > 0,
		"segments": segs,
		"results":  results,
	})
}

func (s *Server) handleSkipInvalidate(w http.ResponseWriter, r *http.Request) {
	_, csrfTok, fromCookie := s.extractAuthSession(r)
	if !s.requireSameOriginAndCSRF(w, r, csrfTok, fromCookie) {
		return
	}
	malID, err := strconv.Atoi(strings.TrimSpace(r.PathValue("malID")))
	episode := strings.TrimSpace(r.PathValue("episode"))
	epNum, epErr := strconv.ParseFloat(episode, 64)
	if err != nil || malID <= 0 || episode == "" || epErr != nil || math.IsNaN(epNum) || math.IsInf(epNum, 0) || epNum < 0 {
		writeError(w, http.StatusBadRequest, "valid malID and episode are required")
		return
	}
	s.aniskip.Invalidate(malID, episode)
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]string{"status": "invalidated"})
}

func (s *Server) handleSchedule(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	allowNSFW := s.allowNSFW(r)
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if q != "" {
		entries, err := s.miruro.NextEpisode(ctx, q)
		if err != nil {
			s.logger.Warn("schedule lookup failed", "query", q, "err", err)
			writeError(w, http.StatusBadGateway, "schedule lookup failed")
			return
		}
		if !allowNSFW && len(entries) > 0 {
			adultTitles := make(map[string]struct{})
			checkedOffline := false
			if db := s.offlineDB.Load(); db != nil && db.Ready() {
				checkedOffline = true
				for _, rec := range db.ByTitle(q, true, 10) {
					if !rec.IsAdult {
						continue
					}
					if k := strings.ToLower(strings.TrimSpace(rec.Title)); k != "" {
						adultTitles[k] = struct{}{}
					}
					for _, syn := range rec.Synonyms {
						if k := strings.ToLower(strings.TrimSpace(syn)); k != "" {
							adultTitles[k] = struct{}{}
						}
					}
				}
			}
			if !checkedOffline {
				if srch, srchErr := s.anilist.AdvancedSearch(ctx, anilist.SearchFilter{Query: q, PerPage: 5, AllowNSFW: true}); srchErr == nil && len(srch.Media) > 0 {
					for _, m := range srch.Media {
						if !m.IsAdult {
							continue
						}
						for _, t := range []string{m.Title, m.EnglishTitle, m.RomajiTitle} {
							if k := strings.ToLower(strings.TrimSpace(t)); k != "" {
								adultTitles[k] = struct{}{}
							}
						}
					}
				}
			}
			if len(adultTitles) > 0 {
				filtered := make([]miruro.ScheduleEntry, 0, len(entries))
				for _, e := range entries {
					ek := strings.ToLower(strings.TrimSpace(e.EnglishTitle))
					rk := strings.ToLower(strings.TrimSpace(e.RomajiTitle))
					if _, isAdultEn := adultTitles[ek]; isAdultEn {
						continue
					}
					if _, isAdultRo := adultTitles[rk]; isAdultRo {
						continue
					}
					filtered = append(filtered, e)
				}
				entries = filtered
			}
		}
		s.setCatalogCacheControl(w, r, "max-age=300, stale-while-revalidate=300")
		writeJSON(w, http.StatusOK, map[string]any{"countdowns": entries})
		return
	}

	slots, err := s.anilist.AiringSchedule(ctx, time.Now(), 40, allowNSFW)
	if err != nil {
		s.logger.Warn("airing schedule failed", "err", err)
		writeError(w, http.StatusBadGateway, "airing schedule unavailable")
		return
	}
	s.setCatalogCacheControl(w, r, "max-age=300, stale-while-revalidate=300")
	writeJSON(w, http.StatusOK, map[string]any{"airing": slots})
}

func (s *Server) handleBrowse(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	searchTerm := strings.TrimSpace(q.Get("q"))
	if searchTerm == "" {
		searchTerm = strings.TrimSpace(q.Get("query"))
	}
	allowNSFW := s.allowNSFW(r)
	adultOnly := false
	switch strings.ToLower(strings.TrimSpace(q.Get("adult_only"))) {
	case "1", "true", "yes", "on":
		adultOnly = true
	}
	filter := anilist.SearchFilter{
		Query:     searchTerm,
		Genres:    parseStringListParam(q.Get("genres")),
		Tags:      parseStringListParam(q.Get("tags")),
		Season:    strings.TrimSpace(q.Get("season")),
		Year:      parseOptionalInt(q.Get("year")),
		Format:    strings.TrimSpace(q.Get("format")),
		Status:    strings.TrimSpace(q.Get("status")),
		Sort:      parseStringListParam(q.Get("sort")),
		Page:      parsePageParam(q.Get("page"), 1),
		PerPage:   parseIntParam(q.Get("perPage"), 24),
		AllowNSFW: allowNSFW,
		AdultOnly: adultOnly && allowNSFW,
	}
	if strings.EqualFold(strings.TrimSpace(q.Get("source")), "offline") {
		if db := s.offlineDB.Load(); db != nil && db.Ready() {
			offRes := db.Search(offlinedb.SearchFilter{
				Query:     filter.Query,
				Genres:    filter.Genres,
				Tags:      filter.Tags,
				Season:    filter.Season,
				Year:      filter.Year,
				Format:    filter.Format,
				Status:    filter.Status,
				Sort:      filter.Sort,
				Page:      filter.Page,
				PerPage:   filter.PerPage,
				AllowNSFW: filter.AllowNSFW,
				AdultOnly: filter.AdultOnly,
			})
			media := make([]anilist.Media, 0, len(offRes.Records))
			for _, rec := range offRes.Records {
				media = append(media, anilist.RecordToMedia(rec, nil))
			}
			s.setCatalogCacheControl(w, r, "max-age=180, stale-while-revalidate=300")
			writeJSON(w, http.StatusOK, map[string]any{
				"source":        "offline",
				"current_page":  offRes.CurrentPage,
				"has_next_page": offRes.HasNextPage,
				"results":       media,
			})
			return
		}
	}
	res, err := s.anilist.AdvancedSearch(r.Context(), filter)
	if err != nil {
		s.logger.Warn("browse query failed", "err", err)
		writeError(w, http.StatusBadGateway, "anilist browse unavailable")
		return
	}
	s.setCatalogCacheControl(w, r, "max-age=180, stale-while-revalidate=300")
	writeJSON(w, http.StatusOK, map[string]any{
		"current_page":  res.CurrentPage,
		"has_next_page": res.HasNextPage,
		"results":       res.Media,
	})
}

func (s *Server) handleTags(w http.ResponseWriter, r *http.Request) {
	tags, err := s.anilist.MediaTags(r.Context(), s.allowNSFW(r))
	if err != nil {
		s.logger.Warn("fetch tags failed", "err", err)
		writeError(w, http.StatusBadGateway, "anilist tags unavailable")
		return
	}
	s.setCatalogCacheControl(w, r, "max-age=3600, stale-while-revalidate=86400")
	writeJSON(w, http.StatusOK, map[string]any{"tags": tags})
}

func (s *Server) handleAiring(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	rangeName := strings.ToLower(strings.TrimSpace(q.Get("range")))
	if rangeName == "" {
		rangeName = "week"
	}
	now := time.Now()
	start := now
	end := now.Add(7 * 24 * time.Hour)
	if rangeName == "today" {
		end = now.Add(24 * time.Hour)
	}
	page := parsePageParam(q.Get("page"), 1)
	perPage := parseIntParam(q.Get("perPage"), 50)
	res, err := s.anilist.AiringWindow(r.Context(), start, end, page, perPage, s.allowNSFW(r))
	if err != nil {
		s.logger.Warn("airing window failed", "err", err)
		writeError(w, http.StatusBadGateway, "airing schedule unavailable")
		return
	}
	s.setCatalogCacheControl(w, r, "max-age=300, stale-while-revalidate=300")
	writeJSON(w, http.StatusOK, map[string]any{
		"range":         rangeName,
		"start":         start.Unix(),
		"end":           end.Unix(),
		"current_page":  res.CurrentPage,
		"has_next_page": res.HasNextPage,
		"airing":        res.Slots,
	})
}

func (s *Server) handleAniListMediaDetail(w http.ResponseWriter, r *http.Request) {
	idStr := strings.TrimSpace(r.PathValue("id"))
	idNum, err := strconv.Atoi(idStr)
	if err != nil || idNum <= 0 {
		writeError(w, http.StatusBadRequest, "valid numeric anilist id required")
		return
	}
	ctx := r.Context()
	token, _, _ := s.extractAuthSession(r)

	var (
		wg        sync.WaitGroup
		meta      anilist.Media
		found     bool
		metaErr   error
		userState anilist.UserMediaState
	)
	wg.Add(1)
	go func() {
		defer wg.Done()
		meta, found, metaErr = s.anilist.MediaDetailByID(ctx, idNum)
	}()
	if token != "" {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if st, err := s.anilist.UserMediaStateByID(ctx, token, idNum); err == nil {
				userState = st
			}
		}()
	}
	wg.Wait()

	if metaErr != nil {
		s.logger.Warn("anilist detail lookup failed", "id", idNum, "err", metaErr)
		writeError(w, http.StatusBadGateway, "metadata lookup failed")
		return
	}
	if !found {
		writeError(w, http.StatusNotFound, "anime not found")
		return
	}
	if detectAgeSignal(r).Status == ageStatusMinor && meta.IsAdult {
		writeError(w, http.StatusForbidden, "18+ content is restricted")
		return
	}
	if token != "" {
		w.Header().Set("Cache-Control", "private, no-store")
		w.Header().Set("Vary", "Cookie, Authorization, Accept-Encoding")
	} else {
		s.setCatalogCacheControl(w, r, "max-age=300, stale-while-revalidate=300")
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"metadata":         meta,
		"is_favourite":     userState.IsFavourite,
		"media_list_entry": userState.MediaListEntry,
	})
}

func (s *Server) handleWatchlistGet(w http.ResponseWriter, r *http.Request) {
	token, _, _ := s.extractAuthSession(r)
	if token == "" {
		writeError(w, http.StatusUnauthorized, "missing AniList session")
		return
	}
	userID := parseOptionalInt(r.URL.Query().Get("user_id"))
	status := strings.TrimSpace(r.URL.Query().Get("status"))
	groups, err := s.anilist.UserMediaLists(r.Context(), token, userID, status)
	if err != nil {
		s.writeAniListError(w, r, err)
		return
	}
	byStatus := map[string][]anilist.MediaListEntry{
		"CURRENT":   {},
		"PLANNING":  {},
		"COMPLETED": {},
		"PAUSED":    {},
		"DROPPED":   {},
		"REPEATING": {},
	}
	seenByStatus := map[string]map[int]bool{}
	for _, g := range groups {
		if g.IsCustomList {
			continue
		}
		for _, e := range g.Entries {
			seen := seenByStatus[e.Status]
			if seen == nil {
				seen = map[int]bool{}
				seenByStatus[e.Status] = seen
			}
			if seen[e.MediaID] {
				continue
			}
			seen[e.MediaID] = true
			byStatus[e.Status] = append(byStatus[e.Status], e)
		}
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Vary", "Cookie, Authorization")
	writeJSON(w, http.StatusOK, map[string]any{
		"source":          "anilist",
		"groups":          groups,
		"lists_by_status": byStatus,
	})
}

func (s *Server) handleWatchlistSave(w http.ResponseWriter, r *http.Request) {
	token, csrfTok, fromCookie := s.extractAuthSession(r)
	if !s.requireSameOriginAndCSRF(w, r, csrfTok, fromCookie) {
		return
	}
	if token == "" {
		writeError(w, http.StatusUnauthorized, "missing AniList session")
		return
	}
	var in anilist.SaveListInput
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&in); err != nil {
		if isMaxBytesErr(err) {
			writeError(w, http.StatusRequestEntityTooLarge, "request body too large")
			return
		}
		writeError(w, http.StatusBadRequest, "invalid json payload")
		return
	}
	if in.MediaID <= 0 {
		writeError(w, http.StatusBadRequest, "valid media_id is required")
		return
	}
	if in.Status != "" && !anilist.IsValidListStatus(in.Status) {
		writeError(w, http.StatusBadRequest, "invalid list status")
		return
	}
	if in.Progress != nil && (*in.Progress < 0 || *in.Progress > 5000) {
		writeError(w, http.StatusBadRequest, "progress out of range")
		return
	}
	if in.Score != nil && (*in.Score < 0 || *in.Score > 10) {
		writeError(w, http.StatusBadRequest, "score out of range")
		return
	}
	if in.Repeat != nil && (*in.Repeat < 0 || *in.Repeat > 500) {
		writeError(w, http.StatusBadRequest, "repeat count out of range")
		return
	}
	if in.Priority != nil && (*in.Priority < 0 || *in.Priority > 100) {
		writeError(w, http.StatusBadRequest, "priority out of range")
		return
	}
	if in.Notes != nil && utf8.RuneCountInString(*in.Notes) > 2000 {
		writeError(w, http.StatusBadRequest, "notes exceed maximum length")
		return
	}
	entry, err := s.anilist.SaveMediaListEntry(r.Context(), token, in)
	if err != nil {
		s.writeAniListError(w, r, err)
		return
	}
	s.publishSessionSyncEvent(r, "list")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Vary", "Cookie, Authorization")
	writeJSON(w, http.StatusOK, map[string]any{
		"status": "saved",
		"entry":  entry,
	})
}

func (s *Server) handleWatchlistRemove(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	token, csrfTok, fromCookie := s.extractAuthSession(r)
	if !s.requireSameOriginAndCSRF(w, r, csrfTok, fromCookie) {
		return
	}
	if token == "" {
		writeError(w, http.StatusUnauthorized, "missing AniList session")
		return
	}
	entryID, err := strconv.Atoi(id)
	if err != nil || entryID <= 0 {
		writeError(w, http.StatusBadRequest, "valid numeric entry id required")
		return
	}
	mediaID := parseOptionalInt(r.URL.Query().Get("media_id"))
	if mediaID <= 0 {
		if existing, ok, lookupErr := s.anilist.MediaListEntryByID(r.Context(), token, entryID); lookupErr == nil && ok {
			mediaID = existing.MediaID
		}
	}
	deleted, err := s.anilist.DeleteMediaListEntry(r.Context(), token, entryID)
	if err != nil {
		s.writeAniListError(w, r, err)
		return
	}
	uid, _, _, _ := s.resolveSessionUserID(r)
	activitiesDeleted := 0
	if r.URL.Query().Get("keep_activities") != "1" && mediaID > 0 && uid > 0 {
		if n, actErr := s.anilist.DeleteMediaActivities(r.Context(), token, uid, mediaID); actErr != nil {
			s.logger.Warn("anilist activity cleanup after list delete failed", "entry_id", entryID, "media_id", mediaID, "err", actErr)
		} else {
			activitiesDeleted = n
		}
	}
	if mediaID > 0 && uid > 0 && s.userSync != nil {
		if delErr := s.userSync.Delete(uid, strconv.Itoa(mediaID)); delErr != nil {
			s.logger.Warn("sync progress delete after watchlist remove failed", "user_id", uid, "media_id", mediaID, "err", delErr)
		}
		origin := r.Header.Get("X-Client-ID")
		s.publishUserSyncEvent(uid, "list", origin)
		s.publishUserSyncEvent(uid, "progress", origin)
	} else {
		s.publishSessionSyncEvent(r, "list")
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Vary", "Cookie, Authorization")
	writeJSON(w, http.StatusOK, map[string]any{
		"status":             "deleted",
		"deleted":            deleted,
		"activities_deleted": activitiesDeleted,
	})
}

func (s *Server) toProxiedStream(st miruro.Stream) proxiedStream {
	endpoint := "/api/proxy/stream"
	if st.HLS {
		endpoint = "/api/proxy/hls"
	}

	if len(st.Headers) > 0 {
		hdrCopy := maps.Clone(st.Headers)
		s.proxyHeaderCache.Set(st.URL, hdrCopy, 2*time.Hour)
		if st.AudioURL != "" {
			s.proxyHeaderCache.Set(st.AudioURL, hdrCopy, 2*time.Hour)
		}
		if st.SubtitleURL != "" {
			s.proxyHeaderCache.Set(st.SubtitleURL, hdrCopy, 2*time.Hour)
		}
	}

	subs := make([]proxiedSubtitle, 0, len(st.Subtitles))
	for _, sub := range st.Subtitles {
		if len(st.Headers) > 0 {
			s.proxyHeaderCache.Set(sub.URL, maps.Clone(st.Headers), 2*time.Hour)
		}
		subs = append(subs, proxiedSubtitle{
			Language: sub.Language,
			Label:    sub.Label,
			ProxyURL: s.signProxyURL("/api/proxy/subtitle", sub.URL, st.Referer, st.Origin),
			RawURL:   sub.URL,
			Default:  sub.Default,
		})
	}

	ps := proxiedStream{
		Quality:       st.Quality,
		Qualities:     st.Qualities,
		Server:        st.Server,
		Provider:      st.Provider,
		Track:         st.Track,
		HLS:           st.HLS,
		IsMaster:      st.IsMaster,
		HasAudioTrack: st.HasAudioTrack,
		ProxyURL:      s.signProxyURL(endpoint, st.URL, st.Referer, st.Origin),
		Subtitles:     subs,
		SkipIntervals: st.SkipIntervals,
		RawURL:        st.URL,
		Referer:       st.Referer,
		Origin:        st.Origin,
		SubtitleURL:   st.SubtitleURL,
	}
	if st.SubtitleURL != "" {
		ps.ProxySubtitleURL = s.signProxyURL("/api/proxy/subtitle", st.SubtitleURL, st.Referer, st.Origin)
	}
	if st.AudioURL != "" {
		ps.ProxyAudioURL = s.signProxyURL("/api/proxy/hls", st.AudioURL, st.Referer, st.Origin)
	}
	return ps
}

func buildProxyURL(endpoint, target, referer, origin string) string {
	v := url.Values{}
	v.Set("url", target)
	if referer != "" {
		v.Set("referer", referer)
	}
	if origin != "" {
		v.Set("origin", origin)
	}
	return endpoint + "?" + v.Encode()
}

func parseEpisodeAirTime(raw string) (time.Time, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return time.Time{}, false
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t, true
	}
	if len(s) >= 10 {
		if t, err := time.Parse("2006-01-02", s[:10]); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

// annotateEpisodeReleaseStatus returns a fresh copy of details with Unreleased
// and AiringAt populated using AniList release metadata (primary) and aired_on
// (fallback), without mutating cached upstream slices.
func annotateEpisodeReleaseStatus(details []miruro.EpisodeInfo, meta *anilist.Media, now time.Time) []miruro.EpisodeInfo {
	if len(details) == 0 {
		return details
	}
	out := make([]miruro.EpisodeInfo, len(details))
	copy(out, details)

	nowUnix := now.Unix()
	notYetAired := meta != nil && strings.EqualFold(meta.Status, "NOT_YET_RELEASED")
	finished := meta != nil && strings.EqualFold(meta.Status, "FINISHED")

	var nextAiringEp int
	var nextAiringAt int64
	hasFutureNextAiring := false
	if meta != nil && meta.NextAiring != nil && meta.NextAiring.Episode > 0 {
		if meta.NextAiring.AiringAt > nowUnix {
			hasFutureNextAiring = true
			nextAiringEp = meta.NextAiring.Episode
			nextAiringAt = meta.NextAiring.AiringAt
		} else if meta.NextAiring.AiringAt == 0 && meta.NextAiring.TimeUntilAiring > 0 {
			hasFutureNextAiring = true
			nextAiringEp = meta.NextAiring.Episode
			nextAiringAt = nowUnix + int64(meta.NextAiring.TimeUntilAiring)
		}
	}

	fallbackCutoff := now.Add(24 * time.Hour)
	for i := range out {
		out[i].Unreleased = false
		out[i].AiringAt = 0

		epNum, numErr := strconv.ParseFloat(strings.TrimSpace(out[i].Number), 64)
		if notYetAired {
			out[i].Unreleased = true
			if nextAiringAt > 0 && numErr == nil && epNum == float64(nextAiringEp) {
				out[i].AiringAt = nextAiringAt
			}
			continue
		}
		if hasFutureNextAiring && numErr == nil {
			if epNum >= float64(nextAiringEp) {
				out[i].Unreleased = true
				if epNum == float64(nextAiringEp) && nextAiringAt > 0 {
					out[i].AiringAt = nextAiringAt
				}
			}
			continue
		}
		if !finished {
			if airTime, ok := parseEpisodeAirTime(out[i].AiredOn); ok && airTime.After(fallbackCutoff) {
				out[i].Unreleased = true
			}
		}
	}
	return out
}

func parsePageParam(raw string, def int) int {
	n, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || n < 1 {
		return def
	}
	return n
}

func parseIntParam(raw string, def int) int {
	n, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || n <= 0 {
		return def
	}
	return n
}

func parseOptionalInt(raw string) int {
	n, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || n <= 0 {
		return 0
	}
	return n
}

func parseStringListParam(raw string) []string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return nil
	}
	if strings.HasPrefix(s, "[") {
		var arr []string
		if err := json.Unmarshal([]byte(s), &arr); err == nil {
			out := make([]string, 0, len(arr))
			for _, item := range arr {
				if trimmed := strings.TrimSpace(item); trimmed != "" {
					out = append(out, trimmed)
				}
			}
			return out
		}
	}
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if trimmed := strings.TrimSpace(p); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}
