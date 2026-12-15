// SPDX-FileCopyrightText: 2026 ani-web contributors
// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Cat-Ling/ani-web/internal/anilist"
	"github.com/Cat-Ling/ani-web/internal/aniskip"
	"github.com/Cat-Ling/ani-web/internal/config"
	"github.com/Cat-Ling/ani-web/internal/miruro"
	"github.com/Cat-Ling/ani-web/internal/offlinedb"
	"github.com/Cat-Ling/ani-web/web"
)

func newTestServer(t *testing.T) *Server {
	t.Helper()
	dir := t.TempDir()
	cfg := config.Config{
		ListenAddr:          "127.0.0.1:0",
		Mode:                "sub",
		Quality:             "best",
		StateDir:            dir,
		AniListClientID:     "test-client-id",
		AniListClientSecret: "test-client-secret",
		AniListRedirectURI:  "http://localhost:8090/",
		SessionSecret:       "unit-test-secret-key",
	}

	return New(
		cfg,
		slog.Default(),
		miruro.NewClient("", "", "", nil),
		anilist.NewClient("", nil),
		aniskip.NewClient("", nil),
		nil,
	)
}

func TestOAuthStateCSRFProtection(t *testing.T) {
	srv := newTestServer(t)

	// 1. /api/auth/login sets HttpOnly state cookie and redirects with matching state query param.
	loginReq := httptest.NewRequest(http.MethodGet, "/api/auth/login", nil)
	loginRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(loginRec, loginReq)

	if loginRec.Code != http.StatusFound {
		t.Fatalf("expected 302 redirect from /api/auth/login, got %d", loginRec.Code)
	}
	loc := loginRec.Header().Get("Location")
	if !strings.Contains(loc, "state=") {
		t.Fatalf("expected redirect Location to include state param, got %q", loc)
	}
	var stateCookie *http.Cookie
	for _, c := range loginRec.Result().Cookies() {
		if c.Name == oauthStateCookieName {
			stateCookie = c
			break
		}
	}
	if stateCookie == nil || stateCookie.Value == "" || !stateCookie.HttpOnly {
		t.Fatalf("expected non-empty HttpOnly %s cookie, got %+v", oauthStateCookieName, stateCookie)
	}

	// 2. Missing state fails with 403.
	badReq := httptest.NewRequest(http.MethodPost, "/api/exchange-token", strings.NewReader(`{"code":"abc"}`))
	badReq.Header.Set("Content-Type", "application/json")
	badRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(badRec, badReq)
	if badRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for missing oauth state, got %d", badRec.Code)
	}

	// 3. Mismatched state cookie vs body fails with 403.
	mismatchReq := httptest.NewRequest(http.MethodPost, "/api/exchange-token", strings.NewReader(`{"code":"abc","state":"wrong-state"}`))
	mismatchReq.Header.Set("Content-Type", "application/json")
	mismatchReq.AddCookie(stateCookie)
	mismatchRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(mismatchRec, mismatchReq)
	if mismatchRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for mismatched oauth state, got %d", mismatchRec.Code)
	}

	// 4. Auth status never exposes client_id.
	stReq := httptest.NewRequest(http.MethodGet, "/api/auth/status", nil)
	stRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(stRec, stReq)
	if stRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on /api/auth/status, got %d", stRec.Code)
	}
	if strings.Contains(stRec.Body.String(), "test-client-id") {
		t.Fatalf("/api/auth/status leaked AniList client_id: %s", stRec.Body.String())
	}
}

func TestSealedSessionCookieAndCSRFRules(t *testing.T) {
	srv := newTestServer(t)

	payload := sessionPayload{
		AccessToken: "al-secret-token",
		CSRFToken:   "csrf-token-xyz",
		IssuedAt:    time.Now().Unix(),
	}
	sealed, err := srv.sealSession(payload)
	if err != nil {
		t.Fatalf("sealSession error: %v", err)
	}
	unsealed, ok := srv.unsealSession(sealed)
	if !ok || unsealed.AccessToken != payload.AccessToken || unsealed.CSRFToken != payload.CSRFToken {
		t.Fatalf("unsealSession mismatch: ok=%v got=%+v", ok, unsealed)
	}
	if _, badOK := srv.unsealSession(sealed + "tampered"); badOK {
		t.Fatal("expected tampered session cookie to be rejected")
	}

	cookie := &http.Cookie{Name: sessionCookieName, Value: sealed}

	// Missing X-CSRF-Token on cookie-authenticated POST mutation must fail with 403.
	noCSRFReq := httptest.NewRequest(http.MethodPost, "/api/watchlist", strings.NewReader(`{"media_id":1,"status":"CURRENT"}`))
	noCSRFReq.Header.Set("Content-Type", "application/json")
	noCSRFReq.AddCookie(cookie)
	noCSRFRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(noCSRFRec, noCSRFReq)
	if noCSRFRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 when CSRF header missing, got %d", noCSRFRec.Code)
	}

	// Cross-site Sec-Fetch-Site header must be rejected with 403.
	crossReq := httptest.NewRequest(http.MethodPost, "/api/auth/logout", nil)
	crossReq.Header.Set("Sec-Fetch-Site", "cross-site")
	crossReq.Header.Set("X-CSRF-Token", payload.CSRFToken)
	crossReq.AddCookie(cookie)
	crossRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(crossRec, crossReq)
	if crossRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for cross-site request, got %d", crossRec.Code)
	}

	// Valid CSRF token passes /api/auth/logout and clears cookie.
	goodReq := httptest.NewRequest(http.MethodPost, "/api/auth/logout", nil)
	goodReq.Header.Set("X-CSRF-Token", payload.CSRFToken)
	goodReq.AddCookie(cookie)
	goodRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(goodRec, goodReq)
	if goodRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on valid logout, got %d (%s)", goodRec.Code, goodRec.Body.String())
	}
}

func TestLegacyLocalAndCompatRoutesRemoved(t *testing.T) {
	cfg := config.Config{
		ListenAddr:    "127.0.0.1:0",
		StateDir:      t.TempDir(),
		SessionSecret: "legacy-removal-secret",
	}
	srv := New(
		cfg,
		slog.Default(),
		miruro.NewClient("", "", "", nil),
		anilist.NewClient("", nil),
		aniskip.NewClient("", nil),
		web.Assets(),
	)

	routes := []struct {
		method string
		path   string
		body   string
	}{
		{http.MethodGet, "/api/history", ""},
		{http.MethodPost, "/api/history", `{"anilist_id":"1","episode":"1"}`},
		{http.MethodDelete, "/api/history/1", ""},
		{http.MethodPost, "/api/player/external", `{"url":"https://example.com/v.mp4"}`},
		{http.MethodGet, "/meta/anilist/trending", ""},
		{http.MethodGet, "/meta/anilist/watch/0", ""},
		{http.MethodGet, "/_vercel/insights/script.js", ""},
	}

	for _, tc := range routes {
		var bodyReader *strings.Reader
		if tc.body != "" {
			bodyReader = strings.NewReader(tc.body)
		} else {
			bodyReader = strings.NewReader("")
		}
		req := httptest.NewRequest(tc.method, tc.path, bodyReader)
		req.RemoteAddr = "127.0.0.1:41234"
		if tc.body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s %s expected 404, got %d (%s)", tc.method, tc.path, rec.Code, rec.Body.String())
		}
	}

	// /api/health omits legacy server_history and external_player fields.
	healthReq := httptest.NewRequest(http.MethodGet, "/api/health", nil)
	healthRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(healthRec, healthReq)
	var hp map[string]any
	if err := json.Unmarshal(healthRec.Body.Bytes(), &hp); err != nil {
		t.Fatalf("decode health: %v", err)
	}
	_, hasHist := hp["server_history"]
	_, hasExt := hp["external_player"]
	if hasHist || hasExt {
		t.Fatalf("expected /api/health to omit server_history and external_player, got %+v", hp)
	}
}

func TestProxyURLSigningAndASSToVTT(t *testing.T) {
	srv := newTestServer(t)

	// Unsigned URL passes validateUpstreamURL, then fails signature check with 403.
	unsignedReq := httptest.NewRequest(http.MethodGet, "/api/proxy/stream?url=https://example.com/video.mp4", nil)
	unsignedRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(unsignedRec, unsignedReq)
	if unsignedRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for unsigned proxy url, got %d", unsignedRec.Code)
	}

	// Signed URL verifies cleanly, while tampered target fails.
	signed := srv.signProxyURL("/api/proxy/stream", "https://example.com/video.mp4", "https://example.com/", "")
	signedReq := httptest.NewRequest(http.MethodGet, signed, nil)
	if !srv.verifyProxySignature(signedReq, "/api/proxy/stream") {
		t.Fatal("expected valid signed proxy url to verify")
	}
	tampered := strings.Replace(signed, "video.mp4", "other.mp4", 1)
	tamperedReq := httptest.NewRequest(http.MethodGet, tampered, nil)
	if srv.verifyProxySignature(tamperedReq, "/api/proxy/stream") {
		t.Fatal("expected tampered signed proxy url to fail verification")
	}

	// ASS/SSA conversion strips override tags, converts centiseconds & \N, outputs WebVTT.
	assSample := strings.Join([]string{
		"[Script Info]",
		"Title: Test",
		"[Events]",
		"Format: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text",
		`Dialogue: 0,0:01:02.34,0:01:05.50,Default,,0,0,0,,{\pos(320,240)}Hello\NWorld`,
	}, "\n")
	vtt := string(NormalizeSubtitleToVTT([]byte(assSample)))
	if !bytes.HasPrefix([]byte(vtt), []byte("WEBVTT\n")) {
		t.Fatalf("expected WEBVTT header, got %q", vtt)
	}
	if !strings.Contains(vtt, "00:01:02.340 --> 00:01:05.500") {
		t.Fatalf("expected converted timestamp, got %q", vtt)
	}
	if !strings.Contains(vtt, "Hello\nWorld") || strings.Contains(vtt, `\pos`) {
		t.Fatalf("expected cleaned cue text without ASS tags, got %q", vtt)
	}

	// HLS subtitle URI attributes must route to /api/proxy/subtitle while audio M3U8 routes to /api/proxy/hls.
	playlist := "#EXTM3U\n#EXT-X-MEDIA:URI=\"snd/a.m3u8\",TYPE=AUDIO,GROUP-ID=\"audio\"\n#EXT-X-MEDIA:URI=\"s/en.vtt\",TYPE=SUBTITLES,GROUP-ID=\"subs\",LANGUAGE=\"en\"\n"
	rewritten := srv.rewriteM3U8Signed(playlist, "https://octopusmanifest.org/id1/playlist.m3u8", "https://hentaihaven.xxx/", "")
	if !strings.Contains(rewritten, `/api/proxy/hls?`) || !strings.Contains(rewritten, `/api/proxy/subtitle?`) {
		t.Fatalf("expected audio to route to /api/proxy/hls and VTT subtitles to /api/proxy/subtitle, got:\n%s", rewritten)
	}
}

func TestIPRateLimiter(t *testing.T) {
	lim := newIPRateLimiter(1, 2)
	if !lim.allow("203.0.113.10") || !lim.allow("203.0.113.10") {
		t.Fatal("expected first two burst requests to succeed")
	}
	if lim.allow("203.0.113.10") {
		t.Fatal("expected 3rd immediate request beyond burst to be rejected")
	}
	if !lim.allow("203.0.113.11") {
		t.Fatal("expected distinct IP bucket to succeed")
	}
}

func TestReverseProxyAndCloudflareTrust(t *testing.T) {
	cfg := config.Config{
		ListenAddr:       "127.0.0.1:0",
		SessionSecret:    "proxy-test-secret",
		TrustedProxies:   []string{"10.0.0.0/8"},
		BehindCloudflare: true,
	}
	srv := New(
		cfg,
		slog.Default(),
		miruro.NewClient("", "", "", nil),
		anilist.NewClient("", nil),
		aniskip.NewClient("", nil),
		nil,
	)

	// Untrusted peer must ignore spoofed forwarding headers.
	req := httptest.NewRequest(http.MethodGet, "http://internal.local/api/health", nil)
	req.RemoteAddr = "198.51.100.77:54321"
	req.Header.Set("X-Forwarded-For", "203.0.113.5")
	req.Header.Set("CF-Connecting-IP", "203.0.113.9")
	req.Header.Set("X-Forwarded-Proto", "https")
	req.Header.Set("X-Forwarded-Host", "evil.example")
	if got := srv.realClientIP(req); got != "198.51.100.77" {
		t.Fatalf("expected untrusted peer IP 198.51.100.77, got %q", got)
	}
	if got := srv.effectiveScheme(req); got != "http" {
		t.Fatalf("expected untrusted scheme http, got %q", got)
	}
	if got := srv.effectiveHost(req); got != "internal.local" {
		t.Fatalf("expected untrusted host internal.local, got %q", got)
	}

	// Trusted internal proxy walks X-Forwarded-For right-to-left skipping trusted hops.
	req2 := httptest.NewRequest(http.MethodGet, "http://10.0.0.2:8080/api/health", nil)
	req2.RemoteAddr = "10.0.0.2:41234"
	req2.Header.Set("X-Forwarded-For", "192.0.2.99, 203.0.113.44, 10.2.3.4")
	req2.Header.Set("X-Forwarded-Proto", "https")
	req2.Header.Set("X-Forwarded-Host", "ani.example.com")
	if got := srv.realClientIP(req2); got != "203.0.113.44" {
		t.Fatalf("expected right-to-left real client IP 203.0.113.44, got %q", got)
	}
	if got := srv.effectiveScheme(req2); got != "https" {
		t.Fatalf("expected forwarded scheme https, got %q", got)
	}
	if got := srv.effectiveHost(req2); got != "ani.example.com" {
		t.Fatalf("expected forwarded host ani.example.com, got %q", got)
	}

	// Cloudflare edge CIDR trusts CF-Connecting-IP and CF-Visitor scheme.
	req3 := httptest.NewRequest(http.MethodGet, "http://origin.local/api/health", nil)
	req3.RemoteAddr = "173.245.48.10:443"
	req3.Header.Set("CF-Connecting-IP", "198.51.100.12")
	req3.Header.Set("CF-Visitor", `{"scheme":"https"}`)
	if got := srv.realClientIP(req3); got != "198.51.100.12" {
		t.Fatalf("expected CF-Connecting-IP 198.51.100.12, got %q", got)
	}
	if got := srv.effectiveScheme(req3); got != "https" {
		t.Fatalf("expected CF-Visitor scheme https, got %q", got)
	}
}

func TestAgeSignalDetectionAndMinorRestriction(t *testing.T) {
	srv := newTestServer(t)

	cases := []struct {
		name   string
		header string
		value  string
		want   string
	}{
		{"minor bracket", "X-Age-Range", "16-17", "minor"},
		{"minor sec-ch", "Sec-CH-Age-Bracket", "13-15", "minor"},
		{"minor numeric", "X-User-Age", "17", "minor"},
		{"adult bracket", "Sec-CH-Age-Bracket", "18+", "adult"},
		{"adult range", "CF-Age-Range", "21-24", "adult"},
		{"adult bool", "X-Age-Verified", "true", "adult"},
		{"unknown", "X-Age-Range", "unrecognized", "unknown"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/api/health", nil)
			if tc.header != "" {
				req.Header.Set(tc.header, tc.value)
			}
			sig := detectAgeSignal(req)
			if sig.Status != tc.want {
				t.Fatalf("%s: expected status %q, got %q (%+v)", tc.name, tc.want, sig.Status, sig)
			}
		})
	}

	// Minor signal must block allowNSFW even with ?nsfw=1 and expose age_signal in /api/health.
	minorReq := httptest.NewRequest(http.MethodGet, "/api/health?nsfw=1", nil)
	minorReq.Header.Set("X-Age-Range", "16-17")
	if srv.allowNSFW(minorReq) {
		t.Fatal("expected allowNSFW=false when minor age header is present")
	}
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, minorReq)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on /api/health, got %d", rec.Code)
	}
	var health map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &health); err != nil {
		t.Fatalf("decode /api/health: %v", err)
	}
	if health["age_signal"] != "minor" {
		t.Fatalf("expected age_signal=minor in health, got %v", health["age_signal"])
	}

	// Minor must be blocked with 403 when trying to access an adult extension source.
	nsfwReq := httptest.NewRequest(http.MethodGet, "/api/anime/watchhentai:test-show", nil)
	nsfwReq.Header.Set("Sec-CH-Age-Bracket", "13-17")
	nsfwRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(nsfwRec, nsfwReq)
	if nsfwRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for minor requesting adult anime source, got %d (%s)", nsfwRec.Code, nsfwRec.Body.String())
	}
}

func TestPowGateFlowAndWebBypass(t *testing.T) {
	cfg := config.Config{
		ListenAddr:    "127.0.0.1:0",
		SessionSecret: "pow-test-secret",
		PoWEnabled:    true,
		PoWDifficulty: 10,
	}
	srv := New(
		cfg,
		slog.Default(),
		miruro.NewClient("", "", "", nil),
		anilist.NewClient("", nil),
		aniskip.NewClient("", nil),
		web.Assets(),
	)
	handler := srv.Handler()

	const ua = "Mozilla/5.0 AniWebTestBrowser"

	// Missing PoW clearance on guarded API returns 428 with JSON challenge.
	req := httptest.NewRequest(http.MethodGet, "/api/home", nil)
	req.RemoteAddr = "198.51.100.20:50000"
	req.Header.Set("User-Agent", ua)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusPreconditionRequired {
		t.Fatalf("expected 428 Precondition Required without PoW clearance, got %d (%s)", rec.Code, rec.Body.String())
	}
	var payload struct {
		PowRequired bool         `json:"pow_required"`
		Challenge   powChallenge `json:"challenge"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode PoW challenge: %v", err)
	}
	ch := payload.Challenge
	if !payload.PowRequired || ch.Challenge == "" || ch.Difficulty != 10 || ch.Sig == "" {
		t.Fatalf("unexpected PoW challenge payload: %+v", payload)
	}

	// Solve the SHA-256 Hashcash challenge cleanly in Go.
	var nonce string
	for i := 0; i < 200000; i++ {
		cand := strconv.Itoa(i)
		sum := sha256.Sum256([]byte(ch.Challenge + ":" + cand))
		if leadingZeroBits(sum[:]) >= ch.Difficulty {
			nonce = cand
			break
		}
	}
	if nonce == "" {
		t.Fatal("failed to find PoW nonce within iteration cap")
	}

	verifyBody, _ := json.Marshal(map[string]any{
		"challenge":  ch.Challenge,
		"nonce":      nonce,
		"difficulty": ch.Difficulty,
		"expires":    ch.Expires,
		"sig":        ch.Sig,
	})
	verifyReq := httptest.NewRequest(http.MethodPost, "/api/pow/verify", bytes.NewReader(verifyBody))
	verifyReq.RemoteAddr = "198.51.100.20:50000"
	verifyReq.Header.Set("User-Agent", ua)
	verifyReq.Header.Set("Content-Type", "application/json")
	verifyRec := httptest.NewRecorder()
	handler.ServeHTTP(verifyRec, verifyReq)
	if verifyRec.Code != http.StatusOK {
		t.Fatalf("expected 200 from /api/pow/verify, got %d (%s)", verifyRec.Code, verifyRec.Body.String())
	}
	cookies := verifyRec.Result().Cookies()
	var clearance *http.Cookie
	for _, c := range cookies {
		if c.Name == powCookieName {
			clearance = c
			break
		}
	}
	if clearance == nil || !clearance.HttpOnly || clearance.Value == "" {
		t.Fatalf("expected HttpOnly %s cookie, got %+v", powCookieName, cookies)
	}

	// Same client + UA with clearance passes PoW middleware and reaches handleResolve (400 due to missing params).
	okReq := httptest.NewRequest(http.MethodGet, "/api/resolve", nil)
	okReq.RemoteAddr = "198.51.100.20:50001"
	okReq.Header.Set("User-Agent", ua)
	okReq.AddCookie(clearance)
	okRec := httptest.NewRecorder()
	handler.ServeHTTP(okRec, okReq)
	if okRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 (past PoW gate) with valid PoW cookie on /api/resolve, got %d (%s)", okRec.Code, okRec.Body.String())
	}

	// Different User-Agent reusing the stolen cookie must be rejected with 428.
	stolenReq := httptest.NewRequest(http.MethodGet, "/api/resolve", nil)
	stolenReq.RemoteAddr = "198.51.100.20:50002"
	stolenReq.Header.Set("User-Agent", "curl/8.0-scraper")
	stolenReq.AddCookie(clearance)
	stolenRec := httptest.NewRecorder()
	handler.ServeHTTP(stolenRec, stolenReq)
	if stolenRec.Code != http.StatusPreconditionRequired {
		t.Fatalf("expected 428 when PoW cookie is reused with different User-Agent, got %d", stolenRec.Code)
	}

	// Confirm SHA-256 digest helper sanity check.
	if h := sha256.Sum256([]byte(ch.Challenge + ":" + nonce)); hex.EncodeToString(h[:]) == "" {
		t.Fatal("unreachable")
	}

	// Cloudflare internal /cdn-cgi/* path must return 404 instead of SPA index.html.
	cdnReq := httptest.NewRequest(http.MethodGet, "/cdn-cgi/trace", nil)
	cdnRec := httptest.NewRecorder()
	handler.ServeHTTP(cdnRec, cdnReq)
	if cdnRec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 on /cdn-cgi/trace even with SPA fallback, got %d", cdnRec.Code)
	}
}

func TestCrossDeviceSyncEndpointsAndBrowseAdultOnly(t *testing.T) {
	var seenAdultQuery string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var payload struct {
			Query string `json:"query"`
		}
		_ = json.Unmarshal(body, &payload)
		seenAdultQuery = payload.Query
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"data":{"Page":{"pageInfo":{"currentPage":1,"hasNextPage":false},"media":[]}}}`)
	}))
	defer upstream.Close()

	dir := t.TempDir()
	cfg := config.Config{
		ListenAddr:    "127.0.0.1:0",
		StateDir:      dir,
		AniListURL:    upstream.URL,
		SessionSecret: "sync-test-secret",
		AllowNSFW:     true,
	}
	srv := New(
		cfg,
		slog.Default(),
		miruro.NewClient("", "", "", nil),
		anilist.NewClient(upstream.URL, upstream.Client()),
		aniskip.NewClient("", nil),
		nil,
	)

	// 1. Unauthenticated sync requests return 401.
	for _, tc := range []struct{ method, path string }{
		{http.MethodGet, "/api/sync/progress"},
		{http.MethodPost, "/api/sync/progress"},
		{http.MethodDelete, "/api/sync/progress/154587"},
	} {
		req := httptest.NewRequest(tc.method, tc.path, nil)
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("%s %s expected 401 without session, got %d", tc.method, tc.path, rec.Code)
		}
	}

	// 2. Cookie session without CSRF token fails POST with 403.
	sealedA, err := srv.sealSession(sessionPayload{
		AccessToken: "token-a",
		CSRFToken:   "csrf-a",
		UserID:      1001,
		IssuedAt:    time.Now().Unix(),
	})
	if err != nil {
		t.Fatalf("sealSession A: %v", err)
	}
	cookieA := &http.Cookie{Name: sessionCookieName, Value: sealedA}

	noCSRF := httptest.NewRequest(http.MethodPost, "/api/sync/progress", strings.NewReader(`{"anilist_id":"154587","episode":"2","position_sec":1020}`))
	noCSRF.Header.Set("Content-Type", "application/json")
	noCSRF.AddCookie(cookieA)
	noCSRFRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(noCSRFRec, noCSRF)
	if noCSRFRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for sync POST without CSRF token, got %d", noCSRFRec.Code)
	}

	// 3. Valid POST + GET + DELETE with CSRF token persists per user and isolates user B.
	postReq := httptest.NewRequest(http.MethodPost, "/api/sync/progress", strings.NewReader(`{"anilist_id":"154587","episode":"2","position_sec":1020,"duration_sec":1440,"updated_at":1700000000}`))
	postReq.Header.Set("Content-Type", "application/json")
	postReq.Header.Set("X-CSRF-Token", "csrf-a")
	postReq.AddCookie(cookieA)
	postRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(postRec, postReq)
	if postRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on sync POST, got %d (%s)", postRec.Code, postRec.Body.String())
	}

	getA := httptest.NewRequest(http.MethodGet, "/api/sync/progress", nil)
	getA.AddCookie(cookieA)
	getARec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(getARec, getA)
	if getARec.Code != http.StatusOK || !strings.Contains(getARec.Body.String(), `"position_sec":1020`) {
		t.Fatalf("expected user A synced progress, got %d (%s)", getARec.Code, getARec.Body.String())
	}

	sealedB, _ := srv.sealSession(sessionPayload{
		AccessToken: "token-b",
		CSRFToken:   "csrf-b",
		UserID:      2002,
		IssuedAt:    time.Now().Unix(),
	})
	getB := httptest.NewRequest(http.MethodGet, "/api/sync/progress", nil)
	getB.AddCookie(&http.Cookie{Name: sessionCookieName, Value: sealedB})
	getBRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(getBRec, getB)
	if getBRec.Code != http.StatusOK || strings.Contains(getBRec.Body.String(), "154587") {
		t.Fatalf("expected user B isolated from user A, got %d (%s)", getBRec.Code, getBRec.Body.String())
	}

	delA := httptest.NewRequest(http.MethodDelete, "/api/sync/progress/154587", nil)
	delA.Header.Set("X-CSRF-Token", "csrf-a")
	delA.AddCookie(cookieA)
	delARec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(delARec, delA)
	if delARec.Code != http.StatusOK {
		t.Fatalf("expected 200 on sync DELETE, got %d (%s)", delARec.Code, delARec.Body.String())
	}

	// 4. /api/browse?nsfw=1&adult_only=1 passes isAdult: true to AniList.
	browseReq := httptest.NewRequest(http.MethodGet, "/api/browse?nsfw=1&adult_only=1", nil)
	browseRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(browseRec, browseReq)
	if browseRec.Code != http.StatusOK || !strings.Contains(seenAdultQuery, "isAdult: true") {
		t.Fatalf("expected 200 and isAdult: true query, code=%d query=%q", browseRec.Code, seenAdultQuery)
	}

	// 5. /api/sync/events requires auth and fans out live sync events only to the same user.
	unauthEvents := httptest.NewRequest(http.MethodGet, "/api/sync/events", nil)
	unauthEventsRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(unauthEventsRec, unauthEvents)
	if unauthEventsRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on unauthenticated /api/sync/events, got %d", unauthEventsRec.Code)
	}

	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	sseReq, _ := http.NewRequestWithContext(ctx, http.MethodGet, ts.URL+"/api/sync/events", nil)
	sseReq.AddCookie(cookieA)
	sseResp, err := ts.Client().Do(sseReq)
	if err != nil {
		t.Fatalf("connect /api/sync/events: %v", err)
	}
	defer func() { _ = sseResp.Body.Close() }()
	if sseResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 from /api/sync/events, got %d", sseResp.StatusCode)
	}

	reader := bufio.NewReader(sseResp.Body)
	waitForLine := func(substr string) bool {
		for {
			line, readErr := reader.ReadString('\n')
			if strings.Contains(line, substr) {
				return true
			}
			if readErr != nil {
				return false
			}
		}
	}
	if !waitForLine("event: ready") {
		t.Fatal("expected initial ready event on SSE stream")
	}

	// User B's update must NOT appear on User A's stream.
	upB, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/sync/progress", strings.NewReader(`{"anilist_id":"999","episode":"1","position_sec":99}`))
	upB.Header.Set("Content-Type", "application/json")
	upB.Header.Set("X-CSRF-Token", "csrf-b")
	upB.Header.Set("X-Client-ID", "other-user-tab")
	upB.AddCookie(&http.Cookie{Name: sessionCookieName, Value: sealedB})
	respB, err := ts.Client().Do(upB)
	if err != nil {
		t.Fatalf("user B sync POST: %v", err)
	}
	_ = respB.Body.Close()

	// User A's second device update MUST appear with origin_client=device-2.
	upA2, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/sync/progress", strings.NewReader(`{"anilist_id":"154587","episode":"3","position_sec":777}`))
	upA2.Header.Set("Content-Type", "application/json")
	upA2.Header.Set("X-CSRF-Token", "csrf-a")
	upA2.Header.Set("X-Client-ID", "device-2")
	upA2.AddCookie(cookieA)
	respA2, err := ts.Client().Do(upA2)
	if err != nil {
		t.Fatalf("user A device-2 sync POST: %v", err)
	}
	_ = respA2.Body.Close()

	if !waitForLine(`"origin_client":"device-2"`) {
		t.Fatal("expected user A SSE stream to receive device-2 progress sync event")
	}
}

func TestWriteAniListErrorClearsCookieOnlyOnUnauthorized(t *testing.T) {
	dir := t.TempDir()
	srv := New(
		config.Config{
			ListenAddr:    "127.0.0.1:0",
			StateDir:      dir,
			SessionSecret: "err-test-secret",
		},
		slog.Default(),
		miruro.NewClient("", "", "", nil),
		anilist.NewClient("", nil),
		aniskip.NewClient("", nil),
		nil,
	)

	// 401 unauthorized from AniList must clear the session cookie (Max-Age=-1 / <0).
	req401 := httptest.NewRequest(http.MethodGet, "/api/profile", nil)
	rec401 := httptest.NewRecorder()
	srv.writeAniListError(rec401, req401, anilist.ErrUnauthorized)
	if rec401.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on ErrUnauthorized, got %d", rec401.Code)
	}
	var cleared *http.Cookie
	for _, c := range rec401.Result().Cookies() {
		if c.Name == sessionCookieName {
			cleared = c
			break
		}
	}
	if cleared == nil || cleared.MaxAge >= 0 {
		t.Fatalf("expected session cookie cleared (MaxAge < 0) on 401, got %+v", cleared)
	}

	// Transient 502 error must NOT clear the session cookie.
	req502 := httptest.NewRequest(http.MethodGet, "/api/profile", nil)
	rec502 := httptest.NewRecorder()
	srv.writeAniListError(rec502, req502, errors.New("upstream timeout"))
	if rec502.Code != http.StatusBadGateway {
		t.Fatalf("expected 502 on upstream error, got %d", rec502.Code)
	}
	for _, c := range rec502.Result().Cookies() {
		if c.Name == sessionCookieName {
			t.Fatalf("did not expect session cookie to be cleared on transient 502, got %+v", c)
		}
	}
}

func TestPoWReplayRejected(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	srv := New(
		config.Config{
			ListenAddr:    "127.0.0.1:0",
			StateDir:      dir,
			SessionSecret: "pow-replay-secret",
			PoWEnabled:    true,
			PoWDifficulty: 10,
		},
		slog.Default(),
		miruro.NewClient("", "", "", nil),
		anilist.NewClient("", nil),
		aniskip.NewClient("", nil),
		nil,
	)
	handler := srv.Handler()
	const ua = "Mozilla/5.0 ReplayTest"

	chReq := httptest.NewRequest(http.MethodGet, "/api/home", nil)
	chReq.RemoteAddr = "198.51.100.30:50000"
	chReq.Header.Set("User-Agent", ua)
	chRec := httptest.NewRecorder()
	handler.ServeHTTP(chRec, chReq)
	if chRec.Code != http.StatusPreconditionRequired {
		t.Fatalf("expected 428 challenge, got %d", chRec.Code)
	}
	var payload struct {
		Challenge powChallenge `json:"challenge"`
	}
	if err := json.Unmarshal(chRec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode challenge: %v", err)
	}
	ch := payload.Challenge
	var nonce string
	for i := 0; i < 200000; i++ {
		cand := strconv.Itoa(i)
		sum := sha256.Sum256([]byte(ch.Challenge + ":" + cand))
		if leadingZeroBits(sum[:]) >= ch.Difficulty {
			nonce = cand
			break
		}
	}
	if nonce == "" {
		t.Fatal("failed to find PoW nonce")
	}

	verifyBody, _ := json.Marshal(map[string]any{
		"challenge":  ch.Challenge,
		"nonce":      nonce,
		"difficulty": ch.Difficulty,
		"expires":    ch.Expires,
		"sig":        ch.Sig,
	})

	req1 := httptest.NewRequest(http.MethodPost, "/api/pow/verify", bytes.NewReader(verifyBody))
	req1.RemoteAddr = "198.51.100.30:50000"
	req1.Header.Set("User-Agent", ua)
	req1.Header.Set("Content-Type", "application/json")
	rec1 := httptest.NewRecorder()
	handler.ServeHTTP(rec1, req1)
	if rec1.Code != http.StatusOK {
		t.Fatalf("first verify status = %d (%s)", rec1.Code, rec1.Body.String())
	}

	req2 := httptest.NewRequest(http.MethodPost, "/api/pow/verify", bytes.NewReader(verifyBody))
	req2.RemoteAddr = "198.51.100.30:50000"
	req2.Header.Set("User-Agent", ua)
	req2.Header.Set("Content-Type", "application/json")
	rec2 := httptest.NewRecorder()
	handler.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusForbidden {
		t.Fatalf("expected replayed PoW challenge to return 403, got %d", rec2.Code)
	}
}

func TestAgeSignalFailClosedAndRangeParsing(t *testing.T) {
	t.Parallel()

	// Conflicting headers: minor overrides adult regardless of header order.
	rConflict := httptest.NewRequest(http.MethodGet, "/api/home", nil)
	rConflict.Header.Set("X-Age-Verified", "true")
	rConflict.Header.Set("Sec-CH-Age-Bracket", "13-17")
	if got := detectAgeSignal(rConflict).Status; got != ageStatusMinor {
		t.Fatalf("expected minor to win over adult, got %q", got)
	}

	// Crossing range 16-24 must fail closed to minor.
	rCross := httptest.NewRequest(http.MethodGet, "/api/home", nil)
	rCross.Header.Set("X-Age-Range", "16-24")
	if got := detectAgeSignal(rCross).Status; got != ageStatusMinor {
		t.Fatalf("expected 16-24 range -> minor, got %q", got)
	}

	// Double-dot adult range 18..99 is recognized as adult.
	rDot := httptest.NewRequest(http.MethodGet, "/api/home", nil)
	rDot.Header.Set("CF-Age-Range", "18..99")
	if got := detectAgeSignal(rDot).Status; got != ageStatusAdult {
		t.Fatalf("expected 18..99 range -> adult, got %q", got)
	}
}

func TestEffectiveHostRightmostAndLogoutRevocation(t *testing.T) {
	t.Parallel()

	srv := newTestServer(t)
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "127.0.0.1:4444"
	req.Host = "internal.local"
	req.Header.Set("X-Forwarded-Host", "spoofed.example, edge.ani.example")
	if got := srv.effectiveHost(req); got != "edge.ani.example" {
		t.Fatalf("effectiveHost = %q, want rightmost %q", got, "edge.ani.example")
	}

	sealed, err := srv.sealSession(sessionPayload{
		AccessToken: "logout-tok",
		CSRFToken:   "logout-csrf",
		UserID:      42,
		IssuedAt:    time.Now().Unix(),
	})
	if err != nil {
		t.Fatalf("sealSession: %v", err)
	}
	logoutReq := httptest.NewRequest(http.MethodPost, "/api/auth/logout", nil)
	logoutReq.AddCookie(&http.Cookie{Name: sessionCookieName, Value: sealed})
	logoutReq.Header.Set("X-CSRF-Token", "logout-csrf")
	logoutRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(logoutRec, logoutReq)
	if logoutRec.Code != http.StatusOK {
		t.Fatalf("logout status = %d", logoutRec.Code)
	}
	if _, ok := srv.unsealSession(sealed); ok {
		t.Fatal("expected logged-out session cookie to be rejected after revocation")
	}
}

func TestWatchlistRequiresAuthAndMaxBytes413(t *testing.T) {
	t.Parallel()

	srv := newTestServer(t)
	handler := srv.Handler()

	for _, tc := range []struct {
		method string
		path   string
		body   string
	}{
		{http.MethodGet, "/api/watchlist", ""},
		{http.MethodGet, "/api/watchlist?source=local", ""},
		{http.MethodPost, "/api/watchlist?source=local", `{"media_id":1}`},
	} {
		req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
		req.RemoteAddr = "127.0.0.1:41234"
		if tc.body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401 on unauthenticated %s %s, got %d (%s)", tc.method, tc.path, rec.Code, rec.Body.String())
		}
	}

	oversized := `{"challenge":"` + strings.Repeat("a", 20000) + `"}`
	reqBig := httptest.NewRequest(http.MethodPost, "/api/pow/verify", strings.NewReader(oversized))
	reqBig.Header.Set("Content-Type", "application/json")
	recBig := httptest.NewRecorder()
	handler.ServeHTTP(recBig, reqBig)
	if recBig.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected 413 on oversized PoW JSON body, got %d", recBig.Code)
	}
}

func TestProxySandboxHeaders(t *testing.T) {
	t.Parallel()

	rec := httptest.NewRecorder()
	setProxySandboxHeaders(rec, true)
	if csp := rec.Header().Get("Content-Security-Policy"); csp != "default-src 'none'; sandbox" {
		t.Fatalf("unexpected sandbox CSP: %q", csp)
	}
	if cd := rec.Header().Get("Content-Disposition"); cd != "attachment" {
		t.Fatalf("unexpected Content-Disposition: %q", cd)
	}
	if got := sanitizeProxyContentType("text/html; charset=utf-8"); got != "application/octet-stream" {
		t.Fatalf("sanitizeProxyContentType(text/html) = %q, want application/octet-stream", got)
	}
}

func TestHybridAuthStatusCrossSiteSyncNotifyAndOfflineOutageFallback(t *testing.T) {
	t.Parallel()

	// Mock AniList upstream returning 503 on every request to simulate an AniList outage.
	alDown := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer alDown.Close()

	dir := t.TempDir()
	srv := New(
		config.Config{
			ListenAddr:          "127.0.0.1:0",
			StateDir:            dir,
			SessionSecret:       "hybrid-offline-secret",
			AniListURL:          alDown.URL,
			AniListClientID:     "cid",
			AniListClientSecret: "csec",
		},
		slog.Default(),
		miruro.NewClient("", "", "", nil),
		anilist.NewClient(alDown.URL, alDown.Client()),
		aniskip.NewClient("", nil),
		nil,
	)

	db := offlinedb.NewStore(offlinedb.Config{})
	db.LoadFromRecords([]offlinedb.Record{
		{
			AniListID:    154587,
			MALID:        52991,
			Title:        "Frieren: Beyond Journey's End",
			Format:       "TV",
			Status:       "FINISHED",
			Episodes:     28,
			Season:       "FALL",
			SeasonYear:   2023,
			AverageScore: 91,
			PosterURL:    "https://cdn.example/frieren.jpg",
			Tags:         []string{"Adventure", "Fantasy"},
		},
	}, "2026-07-04")
	srv.SetOfflineDB(db)

	handler := srv.Handler()

	// 1. Cross-site /api/auth/status must be rejected with 403.
	csReq := httptest.NewRequest(http.MethodGet, "/api/auth/status", nil)
	csReq.Header.Set("Sec-Fetch-Site", "cross-site")
	csRec := httptest.NewRecorder()
	handler.ServeHTTP(csRec, csReq)
	if csRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 on cross-site /api/auth/status, got %d", csRec.Code)
	}

	// 2. Sealed session returns anilist_token on same-origin /api/auth/status.
	sealed, err := srv.sealSession(sessionPayload{
		AccessToken: "user-bearer-xyz",
		CSRFToken:   "csrf-123",
		UserID:      9001,
		IssuedAt:    time.Now().Unix(),
	})
	if err != nil {
		t.Fatalf("sealSession: %v", err)
	}
	stReq := httptest.NewRequest(http.MethodGet, "/api/auth/status", nil)
	stReq.AddCookie(&http.Cookie{Name: sessionCookieName, Value: sealed})
	stRec := httptest.NewRecorder()
	handler.ServeHTTP(stRec, stReq)
	if stRec.Code != http.StatusOK || !strings.Contains(stRec.Body.String(), `"anilist_token":"user-bearer-xyz"`) {
		t.Fatalf("expected token in auth status, got %d (%s)", stRec.Code, stRec.Body.String())
	}

	// 3. /api/sync/notify requires CSRF and returns 200 with valid cookie+CSRF.
	notifyBad := httptest.NewRequest(http.MethodPost, "/api/sync/notify", strings.NewReader(`{"type":"list"}`))
	notifyBad.AddCookie(&http.Cookie{Name: sessionCookieName, Value: sealed})
	notifyBad.Header.Set("Content-Type", "application/json")
	notifyBadRec := httptest.NewRecorder()
	handler.ServeHTTP(notifyBadRec, notifyBad)
	if notifyBadRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 without CSRF on /api/sync/notify, got %d", notifyBadRec.Code)
	}

	notifyOK := httptest.NewRequest(http.MethodPost, "/api/sync/notify", strings.NewReader(`{"type":"list"}`))
	notifyOK.AddCookie(&http.Cookie{Name: sessionCookieName, Value: sealed})
	notifyOK.Header.Set("Content-Type", "application/json")
	notifyOK.Header.Set("X-CSRF-Token", "csrf-123")
	notifyOKRec := httptest.NewRecorder()
	handler.ServeHTTP(notifyOKRec, notifyOK)
	if notifyOKRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on /api/sync/notify, got %d (%s)", notifyOKRec.Code, notifyOKRec.Body.String())
	}

	// 4. Even while upstream AniList returns 503, /api/home, /api/browse, and
	// /api/anilist/media/{id} succeed using the offline database!
	homeRec := httptest.NewRecorder()
	handler.ServeHTTP(homeRec, httptest.NewRequest(http.MethodGet, "/api/home", nil))
	if homeRec.Code != http.StatusOK || !strings.Contains(homeRec.Body.String(), "Frieren") {
		t.Fatalf("expected offline /api/home fallback 200 with Frieren, got %d (%s)", homeRec.Code, homeRec.Body.String())
	}

	browseRec := httptest.NewRecorder()
	handler.ServeHTTP(browseRec, httptest.NewRequest(http.MethodGet, "/api/browse?q=Frieren", nil))
	if browseRec.Code != http.StatusOK || !strings.Contains(browseRec.Body.String(), `"id":154587`) {
		t.Fatalf("expected offline /api/browse fallback 200 with Frieren, got %d (%s)", browseRec.Code, browseRec.Body.String())
	}

	detailRec := httptest.NewRecorder()
	handler.ServeHTTP(detailRec, httptest.NewRequest(http.MethodGet, "/api/anilist/media/154587", nil))
	if detailRec.Code != http.StatusOK || !strings.Contains(detailRec.Body.String(), `"id_mal":52991`) {
		t.Fatalf("expected offline /api/anilist/media/154587 fallback 200, got %d (%s)", detailRec.Code, detailRec.Body.String())
	}
}
