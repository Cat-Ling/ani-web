// SPDX-FileCopyrightText: 2026 ani-web contributors
// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"bytes"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/Cat-Ling/ani-web/internal/anilist"
	"github.com/Cat-Ling/ani-web/internal/config"
)

const anilistTokenURL = "https://anilist.co/api/v2/oauth/token"

func (s *Server) handleAuthStatus(w http.ResponseWriter, r *http.Request) {
	if strings.EqualFold(strings.TrimSpace(r.Header.Get("Sec-Fetch-Site")), "cross-site") {
		writeError(w, http.StatusForbidden, "cross-site auth status request rejected")
		return
	}
	configured := s.cfg.AniListClientID != "" && s.cfg.AniListClientSecret != ""
	token, csrfTok, uid, _ := s.extractAuthSessionFull(r)
	loginURL := ""
	if configured {
		loginURL = "/api/auth/login"
	}
	directEnabled := s.cfg.AniListURL == config.DefaultAniListURL
	payload := map[string]any{
		"configured":     configured,
		"authenticated":  token != "",
		"csrf_token":     csrfTok,
		"login_url":      loginURL,
		"anilist_direct": directEnabled,
	}
	if token != "" {
		payload["anilist_token"] = token
		if uid > 0 {
			payload["user_id"] = uid
		}
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Vary", "Cookie, Authorization, Sec-Fetch-Site")
	writeJSON(w, http.StatusOK, payload)
}

func (s *Server) handleAuthLogin(w http.ResponseWriter, r *http.Request) {
	if s.cfg.AniListClientID == "" || s.cfg.AniListClientSecret == "" {
		writeError(w, http.StatusServiceUnavailable, "AniList sign-in is not configured on this server")
		return
	}
	stateHex, err := randomHex(24)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed creating oauth state")
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     oauthStateCookieName,
		Value:    stateHex,
		Path:     "/",
		MaxAge:   oauthStateMaxAgeSec,
		HttpOnly: true,
		Secure:   s.isHTTPS(r),
		SameSite: http.SameSiteLaxMode,
	})
	v := url.Values{}
	v.Set("client_id", s.cfg.AniListClientID)
	v.Set("redirect_uri", s.cfg.AniListRedirectURI)
	v.Set("response_type", "code")
	v.Set("state", stateHex)
	http.Redirect(w, r, "https://anilist.co/api/v2/oauth/authorize?"+v.Encode(), http.StatusFound)
}

func (s *Server) handleAuthLogout(w http.ResponseWriter, r *http.Request) {
	token, csrfTok, fromCookie := s.extractAuthSession(r)
	if !s.requireSameOriginAndCSRF(w, r, csrfTok, fromCookie) {
		return
	}
	if fromCookie {
		if c, err := r.Cookie(sessionCookieName); err == nil && c.Value != "" {
			s.revokeSessionCookie(c.Value)
		}
	}
	if token != "" && s.userIDCache != nil {
		s.userIDCache.Delete(tokenDigest(token))
	}
	s.clearCookie(w, r, sessionCookieName)
	s.clearCookie(w, r, oauthStateCookieName)
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{"authenticated": false})
}

// handleExchangeToken exchanges an AniList OAuth authorization code for a
// server-sealed HttpOnly session cookie after verifying the OAuth state nonce.
func (s *Server) handleExchangeToken(w http.ResponseWriter, r *http.Request) {
	if s.cfg.AniListClientID == "" || s.cfg.AniListClientSecret == "" {
		writeError(w, http.StatusServiceUnavailable, "AniList sign-in is not configured on this server")
		return
	}
	if !s.requireSameOriginAndCSRF(w, r, "", false) {
		return
	}

	var body struct {
		Code  string `json:"code"`
		State string `json:"state"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<14)).Decode(&body); err != nil {
		if isMaxBytesErr(err) {
			writeError(w, http.StatusRequestEntityTooLarge, "request body too large")
			return
		}
		writeError(w, http.StatusBadRequest, "invalid json payload")
		return
	}
	code := strings.TrimSpace(body.Code)
	stateParam := strings.TrimSpace(body.State)
	if code == "" {
		writeError(w, http.StatusBadRequest, "authorization code is required")
		return
	}

	stateCookie, err := r.Cookie(oauthStateCookieName)
	s.clearCookie(w, r, oauthStateCookieName)
	if err != nil || stateCookie.Value == "" || stateParam == "" ||
		subtle.ConstantTimeCompare([]byte(stateParam), []byte(stateCookie.Value)) != 1 {
		writeError(w, http.StatusForbidden, "invalid or expired oauth state")
		return
	}

	payload, _ := json.Marshal(map[string]string{
		"grant_type":    "authorization_code",
		"client_id":     s.cfg.AniListClientID,
		"client_secret": s.cfg.AniListClientSecret,
		"redirect_uri":  s.cfg.AniListRedirectURI,
		"code":          code,
	})

	req, err := http.NewRequestWithContext(r.Context(), http.MethodPost, anilistTokenURL, bytes.NewReader(payload))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed building oauth request")
		return
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := s.apiClient.Do(req)
	if err != nil {
		s.logger.Error("anilist token exchange failed", "err", err)
		writeError(w, http.StatusBadGateway, "failed to reach AniList OAuth server")
		return
	}
	defer func() { _ = resp.Body.Close() }()

	const maxTokenRespBytes = 1 << 16
	respData, readErr := io.ReadAll(io.LimitReader(resp.Body, maxTokenRespBytes+1))
	if readErr != nil {
		s.logger.Error("anilist token response read failed", "err", readErr)
		writeError(w, http.StatusBadGateway, "could not read AniList OAuth response")
		return
	}
	if len(respData) > maxTokenRespBytes {
		writeError(w, http.StatusBadGateway, "AniList OAuth response too large")
		return
	}
	var tokenResp struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
		Error       string `json:"error"`
		Message     string `json:"message"`
	}
	if unmarshalErr := json.Unmarshal(respData, &tokenResp); unmarshalErr != nil && resp.StatusCode >= 200 && resp.StatusCode < 300 {
		writeError(w, http.StatusBadGateway, "invalid AniList OAuth response")
		return
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 || tokenResp.AccessToken == "" {
		msg := tokenResp.Message
		if msg == "" {
			msg = tokenResp.Error
		}
		if msg == "" {
			msg = "AniList rejected authorization code"
		}
		writeError(w, http.StatusBadGateway, msg)
		return
	}

	csrfTok, err := randomHex(24)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed initializing session")
		return
	}
	uid, uidErr := s.anilist.ViewerID(r.Context(), tokenResp.AccessToken)
	if uidErr != nil || uid <= 0 {
		if uidErr != nil {
			s.logger.Warn("anilist viewer id lookup failed during login", "err", uidErr)
		}
		uid = 0
	}
	sealed, err := s.sealSession(sessionPayload{
		AccessToken: tokenResp.AccessToken,
		CSRFToken:   csrfTok,
		UserID:      uid,
		IssuedAt:    time.Now().Unix(),
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed sealing session")
		return
	}
	s.setSessionCookie(w, r, sealed)

	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{
		"authenticated":  true,
		"csrf_token":     csrfTok,
		"expiresIn":      tokenResp.ExpiresIn,
		"anilist_token":  tokenResp.AccessToken,
		"user_id":        uid,
		"anilist_direct": s.cfg.AniListURL == config.DefaultAniListURL,
	})
}

func (s *Server) handleAniListMe(w http.ResponseWriter, r *http.Request) {
	token, _, _ := s.extractAuthSession(r)
	if token == "" {
		writeError(w, http.StatusUnauthorized, "missing AniList session")
		return
	}

	query := `query {
		Viewer {
			id
			name
			avatar { large medium }
			statistics {
				anime {
					count
					episodesWatched
					meanScore
					minutesWatched
				}
			}
		}
	}`
	s.proxyAniListGraphQL(w, r, token, query, nil)
}

func (s *Server) handleAniListLists(w http.ResponseWriter, r *http.Request) {
	token, _, _ := s.extractAuthSession(r)
	if token == "" {
		writeError(w, http.StatusUnauthorized, "missing AniList session")
		return
	}
	userID := strings.TrimSpace(r.URL.Query().Get("user_id"))
	status := strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("status")))
	if status == "" {
		status = "CURRENT"
	}
	if !anilist.IsValidListStatus(status) {
		writeError(w, http.StatusBadRequest, "invalid list status")
		return
	}

	query := `query ($userId: Int, $status: MediaListStatus) {
		MediaListCollection(userId: $userId, type: ANIME, status: $status, sort: UPDATED_TIME_DESC) {
			lists {
				name
				entries {
					id
					progress
					score
					status
					updatedAt
					media {
						id
						idMal
						title { english romaji }
						format
						status
						episodes
						seasonYear
						averageScore
						isAdult
						coverImage { extraLarge large }
						bannerImage
					}
				}
			}
		}
	}`
	vars := map[string]any{"status": status}
	if userID != "" {
		if uid, err := strconv.Atoi(userID); err == nil && uid > 0 {
			vars["userId"] = uid
		}
	} else if uid, _, _, uidErr := s.resolveSessionUserID(r); uidErr == nil && uid > 0 {
		vars["userId"] = uid
	}
	s.proxyAniListGraphQL(w, r, token, query, vars)
}

func (s *Server) handleAniListProgress(w http.ResponseWriter, r *http.Request) {
	token, csrfTok, fromCookie := s.extractAuthSession(r)
	if !s.requireSameOriginAndCSRF(w, r, csrfTok, fromCookie) {
		return
	}
	if token == "" {
		writeError(w, http.StatusUnauthorized, "missing AniList session")
		return
	}

	var body struct {
		MediaID  int    `json:"media_id"`
		Progress int    `json:"progress"`
		Status   string `json:"status"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<14)).Decode(&body); err != nil {
		if isMaxBytesErr(err) {
			writeError(w, http.StatusRequestEntityTooLarge, "request body too large")
			return
		}
		writeError(w, http.StatusBadRequest, "invalid json payload")
		return
	}
	if body.MediaID <= 0 || body.Progress < 0 || body.Progress > 5000 {
		writeError(w, http.StatusBadRequest, "valid media_id and progress are required")
		return
	}
	if body.Status == "" {
		body.Status = "CURRENT"
	}
	if !anilist.IsValidListStatus(body.Status) {
		writeError(w, http.StatusBadRequest, "invalid list status")
		return
	}

	mutation := `mutation ($mediaId: Int, $progress: Int, $status: MediaListStatus) {
		SaveMediaListEntry(mediaId: $mediaId, progress: $progress, status: $status) {
			id
			mediaId
			progress
			status
		}
	}`
	ok := s.proxyAniListGraphQL(w, r, token, mutation, map[string]any{
		"mediaId":  body.MediaID,
		"progress": body.Progress,
		"status":   strings.ToUpper(body.Status),
	})
	if ok {
		s.publishSessionSyncEvent(r, "list")
	}
}

func (s *Server) proxyAniListGraphQL(w http.ResponseWriter, r *http.Request, token, query string, vars map[string]any) bool {
	payload, err := json.Marshal(struct {
		Query     string         `json:"query"`
		Variables map[string]any `json:"variables,omitempty"`
	}{
		Query:     query,
		Variables: vars,
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not encode AniList request")
		return false
	}
	req, err := http.NewRequestWithContext(r.Context(), http.MethodPost, s.cfg.AniListURL, bytes.NewReader(payload))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not build AniList request")
		return false
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}

	resp, err := s.apiClient.Do(req)
	if err != nil {
		writeError(w, http.StatusBadGateway, "AniList request failed")
		return false
	}
	defer func() { _ = resp.Body.Close() }()

	const maxGraphQLRespBytes = 4 << 20
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxGraphQLRespBytes+1))
	if err != nil {
		writeError(w, http.StatusBadGateway, "could not read AniList response")
		return false
	}
	if len(data) > maxGraphQLRespBytes {
		writeError(w, http.StatusBadGateway, "AniList response too large")
		return false
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(resp.StatusCode)
	_, _ = w.Write(data)
	return resp.StatusCode >= 200 && resp.StatusCode < 300
}

func bearerToken(r *http.Request) string {
	auth := strings.TrimSpace(r.Header.Get("Authorization"))
	if strings.HasPrefix(strings.ToLower(auth), "bearer ") {
		return strings.TrimSpace(auth[7:])
	}
	return ""
}

func (s *Server) handleProfile(w http.ResponseWriter, r *http.Request) {
	token, _, _ := s.extractAuthSession(r)
	if token == "" {
		writeError(w, http.StatusUnauthorized, "missing AniList session")
		return
	}
	profile, err := s.anilist.Viewer(r.Context(), token)
	if err != nil {
		s.logger.Warn("anilist profile fetch failed", "err", err)
		s.writeAniListError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Vary", "Cookie, Authorization")
	writeJSON(w, http.StatusOK, profile)
}

func (s *Server) handleFavoriteToggle(w http.ResponseWriter, r *http.Request) {
	token, csrfTok, fromCookie := s.extractAuthSession(r)
	if !s.requireSameOriginAndCSRF(w, r, csrfTok, fromCookie) {
		return
	}
	if token == "" {
		writeError(w, http.StatusUnauthorized, "missing AniList session")
		return
	}
	var body struct {
		AnimeID int `json:"anime_id"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<14)).Decode(&body); err != nil {
		if isMaxBytesErr(err) {
			writeError(w, http.StatusRequestEntityTooLarge, "request body too large")
			return
		}
		writeError(w, http.StatusBadRequest, "invalid json payload")
		return
	}
	if body.AnimeID <= 0 {
		writeError(w, http.StatusBadRequest, "valid anime_id is required")
		return
	}
	isFav, err := s.anilist.ToggleFavourite(r.Context(), token, body.AnimeID)
	if err != nil {
		s.logger.Warn("anilist favorite toggle failed", "anime_id", body.AnimeID, "err", err)
		s.writeAniListError(w, r, err)
		return
	}
	s.publishSessionSyncEvent(r, "favorite")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Vary", "Cookie, Authorization")
	writeJSON(w, http.StatusOK, map[string]any{
		"anime_id":     body.AnimeID,
		"is_favourite": isFav,
	})
}

func (s *Server) handleAniListActivitiesList(w http.ResponseWriter, r *http.Request) {
	token, _, _ := s.extractAuthSession(r)
	if token == "" {
		writeError(w, http.StatusUnauthorized, "missing AniList session")
		return
	}
	uid, _, _, err := s.resolveSessionUserID(r)
	if err != nil {
		s.writeAniListError(w, r, err)
		return
	}
	q := r.URL.Query()
	page := parsePageParam(q.Get("page"), 1)
	perPage := parseIntParam(q.Get("perPage"), 25)
	mediaID := parseOptionalInt(q.Get("media_id"))

	acts, hasNext, err := s.anilist.UserActivities(r.Context(), token, uid, mediaID, page, perPage)
	if err != nil {
		s.logger.Warn("anilist activities fetch failed", "err", err)
		s.writeAniListError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Vary", "Cookie, Authorization")
	writeJSON(w, http.StatusOK, map[string]any{
		"activities":    acts,
		"has_next_page": hasNext,
		"page":          page,
	})
}

func (s *Server) handleAniListActivityDelete(w http.ResponseWriter, r *http.Request) {
	token, csrfTok, fromCookie := s.extractAuthSession(r)
	if !s.requireSameOriginAndCSRF(w, r, csrfTok, fromCookie) {
		return
	}
	if token == "" {
		writeError(w, http.StatusUnauthorized, "missing AniList session")
		return
	}
	actID, err := strconv.Atoi(strings.TrimSpace(r.PathValue("id")))
	if err != nil || actID <= 0 {
		writeError(w, http.StatusBadRequest, "valid numeric activity id required")
		return
	}
	deleted, err := s.anilist.DeleteActivity(r.Context(), token, actID)
	if err != nil {
		s.logger.Warn("anilist activity delete failed", "activity_id", actID, "err", err)
		s.writeAniListError(w, r, err)
		return
	}
	s.publishSessionSyncEvent(r, "activity")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Vary", "Cookie, Authorization")
	writeJSON(w, http.StatusOK, map[string]any{
		"status":  "deleted",
		"deleted": deleted,
	})
}

func (s *Server) handleAniListMediaActivitiesDelete(w http.ResponseWriter, r *http.Request) {
	token, csrfTok, fromCookie := s.extractAuthSession(r)
	if !s.requireSameOriginAndCSRF(w, r, csrfTok, fromCookie) {
		return
	}
	if token == "" {
		writeError(w, http.StatusUnauthorized, "missing AniList session")
		return
	}
	mediaID := parseOptionalInt(r.URL.Query().Get("media_id"))
	if mediaID <= 0 {
		writeError(w, http.StatusBadRequest, "valid numeric media_id query parameter required")
		return
	}
	uid, _, _, err := s.resolveSessionUserID(r)
	if err != nil {
		s.writeAniListError(w, r, err)
		return
	}
	deletedCount, err := s.anilist.DeleteMediaActivities(r.Context(), token, uid, mediaID)
	if err != nil {
		s.logger.Warn("anilist media activities delete failed", "media_id", mediaID, "err", err)
		s.writeAniListError(w, r, err)
		return
	}
	s.publishSessionSyncEvent(r, "activity")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Vary", "Cookie, Authorization")
	writeJSON(w, http.StatusOK, map[string]any{
		"status":             "deleted",
		"activities_deleted": deletedCount,
	})
}

func (s *Server) writeAniListError(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, anilist.ErrUnauthorized) {
		s.clearCookie(w, r, sessionCookieName)
		writeError(w, http.StatusUnauthorized, "AniList session expired or unauthorized")
		return
	}
	if errors.Is(err, anilist.ErrRateLimited) {
		w.Header().Set("Retry-After", "30")
		writeError(w, http.StatusTooManyRequests, "AniList rate limit reached; try again shortly")
		return
	}
	writeError(w, http.StatusBadGateway, "AniList service temporarily unavailable")
}
