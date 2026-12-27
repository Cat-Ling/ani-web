// SPDX-FileCopyrightText: 2026 ani-web contributors
// SPDX-License-Identifier: GPL-3.0-or-later

package server_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Cat-Ling/ani-web/internal/anilist"
	"github.com/Cat-Ling/ani-web/internal/aniskip"
	"github.com/Cat-Ling/ani-web/internal/config"
	"github.com/Cat-Ling/ani-web/internal/miruro"
	"github.com/Cat-Ling/ani-web/internal/server"
	"github.com/Cat-Ling/ani-web/web"
)

func TestServerHealthAndSSRFBlock(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	cfg := config.Config{
		ListenAddr: "127.0.0.1:0",
		Mode:       "sub",
		Quality:    "best",
		StateDir:   dir,
	}

	srv := server.New(
		cfg,
		nil,
		miruro.NewClient("", "", "", nil),
		anilist.NewClient("", nil),
		aniskip.NewClient("", nil),
		web.Assets(),
	)

	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/api/health")
	if err != nil {
		t.Fatalf("GET /api/health: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}

	blocked := []string{
		ts.URL + "/api/proxy/stream?url=http://127.0.0.1:8080/secret",
		ts.URL + "/api/proxy/hls?url=http://169.254.169.254/latest/meta-data/",
		ts.URL + "/api/proxy/subtitle?url=file:///etc/passwd",
	}
	for _, u := range blocked {
		r, err := http.Get(u)
		if err != nil {
			t.Fatalf("GET %s: %v", u, err)
		}
		_ = r.Body.Close()
		if r.StatusCode != http.StatusBadRequest {
			t.Fatalf("expected 400 for %s, got %d", u, r.StatusCode)
		}
	}

	body, _ := json.Marshal(map[string]any{
		"anilist_id": "154587",
		"title":      "Frieren",
	})
	postResp, err := http.Post(ts.URL+"/api/watchlist", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatalf("POST /api/watchlist: %v", err)
	}
	_ = postResp.Body.Close()
	if postResp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("POST /api/watchlist status = %d, want 401", postResp.StatusCode)
	}
}

func TestRewriteM3U8PreservesDemuxedAudio(t *testing.T) {
	t.Parallel()

	master := `#EXTM3U
#EXT-X-MEDIA:TYPE=AUDIO,GROUP-ID="aud",NAME="Japanese",DEFAULT=YES,URI="audio/jpn_playlist"
#EXT-X-STREAM-INF:BANDWIDTH=2800000,RESOLUTION=1920x1080,AUDIO="aud"
video/1080_variant
`
	rewritten := server.RewriteM3U8(master, "https://cdn.example/v1/master.m3u8", "https://ref.example", "https://ref.example")
	if !strings.Contains(rewritten, `URI="/api/proxy/hls?`) {
		t.Fatalf("expected EXT-X-MEDIA audio URI routed to /api/proxy/hls, got:\n%s", rewritten)
	}
	if !strings.Contains(rewritten, "\n/api/proxy/hls?") {
		t.Fatalf("expected EXT-X-STREAM-INF variant routed to /api/proxy/hls even without .m3u8 extension, got:\n%s", rewritten)
	}
}

func TestNormalizeSubtitleToVTT(t *testing.T) {
	t.Parallel()

	srt := "1\r\n00:01:02,345 --> 00:01:05,678\r\n{\\an8}Hello\\Nworld\\nagain<br/>done\r\n\r\n2\r\n00:01:06,000 --> 00:01:08,000\r\nLine 1 /n line 2/NLine 3 yes/no https://example.com/new\r\n"
	vtt := string(server.NormalizeSubtitleToVTT([]byte(srt)))
	if !strings.HasPrefix(vtt, "WEBVTT\n\n") {
		t.Fatalf("missing WEBVTT header: %q", vtt)
	}
	if !strings.Contains(vtt, "00:01:02.345 --> 00:01:05.678") {
		t.Fatalf("SRT timestamps not converted to VTT dots: %q", vtt)
	}
	if !strings.Contains(vtt, "Hello\nworld\nagain\ndone") {
		t.Fatalf("expected escaped breaks and <br/> normalized in SRT: %q", vtt)
	}
	if !strings.Contains(vtt, "Line 1\nline 2\nLine 3 yes/no https://example.com/new") {
		t.Fatalf("expected safe /n normalization preserving yes/no and URL: %q", vtt)
	}

	rawVTT := "WEBVTT\n\nNOTE ignore\\nthis\n\n00:00:01.000 --> 00:00:03.000\n{\\an8}A\\\\nB\\h/n C\n"
	normVTT := string(server.NormalizeSubtitleToVTT([]byte(rawVTT)))
	if !strings.Contains(normVTT, "NOTE ignore\\nthis") {
		t.Fatalf("expected NOTE block preserved: %q", normVTT)
	}
	if !strings.Contains(normVTT, "A\nB\nC") {
		t.Fatalf("expected WEBVTT cue escapes normalized: %q", normVTT)
	}
}

func TestSPARouteFallback(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	cfg := config.Config{
		ListenAddr: "127.0.0.1:0",
		Mode:       "sub",
		Quality:    "best",
		StateDir:   dir,
	}
	srv := server.New(
		cfg,
		nil,
		miruro.NewClient("", "", "", nil),
		anilist.NewClient("", nil),
		aniskip.NewClient("", nil),
		web.Assets(),
	)

	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	for _, spaPath := range []string{"/watch/miruro:123/12.5", "/anime/hanime:foo.bar"} {
		resp, err := http.Get(ts.URL + spaPath)
		if err != nil {
			t.Fatalf("GET %s: %v", spaPath, err)
		}
		body, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusOK || !strings.Contains(strings.ToLower(string(body)), "<!doctype html") {
			t.Fatalf("expected 200 HTML fallback for %s, got status=%d ct=%q", spaPath, resp.StatusCode, resp.Header.Get("Content-Type"))
		}
	}

	miss, err := http.Get(ts.URL + "/missing.png")
	if err != nil {
		t.Fatalf("GET /missing.png: %v", err)
	}
	_ = miss.Body.Close()
	if miss.StatusCode != http.StatusNotFound {
		t.Fatalf("GET /missing.png status = %d, want 404", miss.StatusCode)
	}
}

func TestWatchlistRemoveDeletesActivities(t *testing.T) {
	t.Parallel()

	var deletedEntry atomic.Bool
	var deletedActivities atomic.Bool
	alMock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var req struct {
			Query string `json:"query"`
		}
		_ = json.Unmarshal(body, &req)
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.Contains(req.Query, "DeleteMediaListEntry"):
			deletedEntry.Store(true)
			_, _ = io.WriteString(w, `{"data":{"DeleteMediaListEntry":{"deleted":true}}}`)
		case strings.Contains(req.Query, "Viewer"):
			_, _ = io.WriteString(w, `{"data":{"Viewer":{"id":42,"name":"Tester"}}}`)
		case strings.Contains(req.Query, "activities("):
			_, _ = io.WriteString(w, `{"data":{"Page":{"pageInfo":{"hasNextPage":false},"activities":[{"id":101,"status":"watched episode","progress":"1","media":{"id":999,"title":{"english":"Sample"},"format":"TV"}},{"id":102,"status":"plans to watch","media":{"id":999,"title":{"english":"Sample"},"format":"TV"}}]}}}`)
		case strings.Contains(req.Query, "DeleteActivity"):
			deletedActivities.Store(true)
			_, _ = io.WriteString(w, `{"data":{"a0":{"deleted":true},"a1":{"deleted":true}}}`)
		default:
			t.Fatalf("unexpected AniList query: %s", req.Query)
		}
	}))
	defer alMock.Close()

	dir := t.TempDir()
	cfg := config.Config{
		ListenAddr: "127.0.0.1:0",
		Mode:       "sub",
		Quality:    "best",
		StateDir:   dir,
	}
	srv := server.New(
		cfg,
		nil,
		miruro.NewClient("", "", "", nil),
		anilist.NewClient(alMock.URL, alMock.Client()),
		aniskip.NewClient("", nil),
		web.Assets(),
	)

	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	req, err := http.NewRequest(http.MethodDelete, ts.URL+"/api/watchlist/777?media_id=999", nil)
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	req.Header.Set("Authorization", "Bearer test-token")

	resp, err := ts.Client().Do(req)
	if err != nil {
		t.Fatalf("DELETE /api/watchlist/777: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(resp.Body)
		t.Fatalf("status = %d, body = %s", resp.StatusCode, string(raw))
	}

	var got struct {
		Deleted           bool `json:"deleted"`
		ActivitiesDeleted int  `json:"activities_deleted"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&got); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if !got.Deleted || got.ActivitiesDeleted != 2 {
		t.Fatalf("unexpected response: %+v", got)
	}
	if !deletedEntry.Load() || !deletedActivities.Load() {
		t.Fatalf("expected both DeleteMediaListEntry (%v) and DeleteActivity (%v) to run", deletedEntry.Load(), deletedActivities.Load())
	}
}

func TestAnimeDetailEpisodeReleaseAnnotation(t *testing.T) {
	t.Parallel()

	futureAirAt := time.Now().Add(72 * time.Hour).Unix()

	mirMock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"data":[
			{"episode_number":10,"kind":"sub","title":"Ep 10","aired_on":"2020-01-01"},
			{"episode_number":11,"kind":"sub","title":"Ep 11","aired_on":"2099-01-01"},
			{"episode_number":12,"kind":"sub","title":"Ep 12","aired_on":"2099-01-08"},
			{"episode_number":13,"kind":"sub","title":"Ep 13","aired_on":"2099-01-15"}
		]}`)
	}))
	defer mirMock.Close()

	alMock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var req struct {
			Variables struct {
				ID int `json:"id"`
			} `json:"variables"`
		}
		_ = json.Unmarshal(body, &req)
		w.Header().Set("Content-Type", "application/json")
		switch req.Variables.ID {
		case 10:
			_, _ = io.WriteString(w, fmt.Sprintf(`{"data":{"Media":{"id":10,"title":{"english":"NotYetAired"},"status":"NOT_YET_RELEASED","nextAiringEpisode":{"episode":1,"airingAt":%d,"timeUntilAiring":259200}}}}`, futureAirAt))
		case 20:
			_, _ = io.WriteString(w, fmt.Sprintf(`{"data":{"Media":{"id":20,"title":{"english":"ReleasingShow"},"status":"RELEASING","episodes":13,"nextAiringEpisode":{"episode":12,"airingAt":%d,"timeUntilAiring":259200}}}}`, futureAirAt))
		case 30:
			_, _ = io.WriteString(w, `{"data":{"Media":{"id":30,"title":{"english":"FinishedShow"},"status":"FINISHED","episodes":13}}}`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer alMock.Close()

	dir := t.TempDir()
	cfg := config.Config{
		ListenAddr: "127.0.0.1:0",
		Mode:       "sub",
		Quality:    "best",
		StateDir:   dir,
	}
	srv := server.New(
		cfg,
		nil,
		miruro.NewClient(mirMock.URL, "", "", mirMock.Client()),
		anilist.NewClient(alMock.URL, alMock.Client()),
		aniskip.NewClient("", nil),
		web.Assets(),
	)

	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	fetchDetails := func(showID, alID string) []miruro.EpisodeInfo {
		t.Helper()
		u := fmt.Sprintf("%s/api/anime/%s", ts.URL, showID)
		if alID != "" {
			u += "?anilist_id=" + alID
		}
		resp, err := http.Get(u)
		if err != nil {
			t.Fatalf("GET %s: %v", u, err)
		}
		defer func() { _ = resp.Body.Close() }()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("GET %s status = %d", u, resp.StatusCode)
		}
		var payload struct {
			EpisodeDetails []miruro.EpisodeInfo `json:"episode_details"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
			t.Fatalf("decode %s: %v", u, err)
		}
		return payload.EpisodeDetails
	}

	// 1. NOT_YET_RELEASED marks all episodes unreleased.
	notYet := fetchDetails("shared-show", "10")
	for _, ep := range notYet {
		if !ep.Unreleased {
			t.Fatalf("NOT_YET_RELEASED ep %s Unreleased = false, want true", ep.Number)
		}
	}

	// 2. RELEASING with next_airing=12 marks <12 released (overriding ep 11's stale 2099 aired_on)
	// and >=12 unreleased (with airing_at attached to ep 12), without inheriting mutations from step 1.
	rel := fetchDetails("shared-show", "20")
	if len(rel) != 4 {
		t.Fatalf("len(rel) = %d, want 4", len(rel))
	}
	if rel[0].Unreleased || rel[1].Unreleased {
		t.Fatalf("expected ep 10 and ep 11 released under next_airing=12, got %+v", rel[:2])
	}
	if !rel[2].Unreleased || rel[2].AiringAt != futureAirAt {
		t.Fatalf("expected ep 12 unreleased with AiringAt=%d, got %+v", futureAirAt, rel[2])
	}
	if !rel[3].Unreleased || rel[3].AiringAt != 0 {
		t.Fatalf("expected ep 13 unreleased with AiringAt=0, got %+v", rel[3])
	}

	// 3. FINISHED show overrides any future aired_on placeholders.
	fin := fetchDetails("shared-show", "30")
	for _, ep := range fin {
		if ep.Unreleased || ep.AiringAt != 0 {
			t.Fatalf("FINISHED ep %s unexpectedly unreleased/airing: %+v", ep.Number, ep)
		}
	}

	// 4. Without AniList metadata, future aired_on (>24h) falls back to unreleased.
	fb := fetchDetails("shared-show", "")
	if fb[0].Unreleased || !fb[1].Unreleased || !fb[2].Unreleased || !fb[3].Unreleased {
		t.Fatalf("fallback aired_on classification mismatch: %+v", fb)
	}
}

func TestEmbeddedWebAssetsCompleteness(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	srv := server.New(
		config.Config{ListenAddr: "127.0.0.1:0", StateDir: dir},
		nil,
		miruro.NewClient("", "", "", nil),
		anilist.NewClient("", nil),
		aniskip.NewClient("", nil),
		web.Assets(),
	)
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	assets := []struct {
		path   string
		substr string
	}{
		{"/anilist-client.js", "AniListClient"},
		{"/aniskip-client.js", "AniSkipClient"},
		{"/player.js", "AniPlayer"},
		{"/app.js", "AniWebTestHooks"},
		{"/pow-worker.js", "SHA-256"},
		{"/styles.css", "skip-overlay-wrap"},
		{"/sw.js", "ASSET_VER"},
		{"/manifest.webmanifest", "ani-web"},
	}

	for _, tc := range assets {
		resp, err := http.Get(ts.URL + tc.path)
		if err != nil {
			t.Fatalf("GET %s: %v", tc.path, err)
		}
		body, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("GET %s status = %d, want 200", tc.path, resp.StatusCode)
		}
		if strings.HasSuffix(tc.path, ".js") {
			ct := resp.Header.Get("Content-Type")
			if !strings.Contains(ct, "javascript") {
				t.Fatalf("GET %s Content-Type = %q, want javascript", tc.path, ct)
			}
		}
		if !strings.Contains(string(body), tc.substr) {
			t.Fatalf("GET %s body missing %q", tc.path, tc.substr)
		}
	}
}

func TestSkipCacheHeadersAndInvalidate(t *testing.T) {
	t.Parallel()

	var hasSegs atomic.Bool
	skipUp := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if hasSegs.Load() {
			_, _ = w.Write([]byte(`{"found":true,"results":[{"skipId":"57ab3301-eb8a-490c-8b9e-d1bea5191572","interval":{"startTime":36.3,"endTime":124.3},"skipType":"op","episodeLength":1420}]}`))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer skipUp.Close()

	srv := server.New(
		config.Config{ListenAddr: "127.0.0.1:0", StateDir: t.TempDir()},
		nil,
		miruro.NewClient("", "", "", nil),
		anilist.NewClient("", nil),
		aniskip.NewClient(skipUp.URL, skipUp.Client()),
		web.Assets(),
	)
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	// 1. Miss uses no-store.
	rMiss, err := http.Get(ts.URL + "/api/skip/61549/12?length=1420")
	if err != nil {
		t.Fatalf("GET skip miss: %v", err)
	}
	_ = rMiss.Body.Close()
	if cc := rMiss.Header.Get("Cache-Control"); cc != "no-store" {
		t.Fatalf("miss Cache-Control = %q, want no-store", cc)
	}

	// 2. Invalid non-numeric episode returns 400.
	badInv, err := http.Post(ts.URL+"/api/skip/61549/abc/invalidate", "application/json", nil)
	if err != nil {
		t.Fatalf("POST invalid invalidate: %v", err)
	}
	_ = badInv.Body.Close()
	if badInv.StatusCode != http.StatusBadRequest {
		t.Fatalf("POST invalid invalidate status = %d, want 400", badInv.StatusCode)
	}

	// 3. Upstream now has skip; invalidate busts cached miss immediately.
	hasSegs.Store(true)
	invResp, err := http.Post(ts.URL+"/api/skip/61549/12/invalidate", "application/json", nil)
	if err != nil {
		t.Fatalf("POST invalidate: %v", err)
	}
	_ = invResp.Body.Close()
	if invResp.StatusCode != http.StatusOK {
		t.Fatalf("POST invalidate status = %d, want 200", invResp.StatusCode)
	}

	rHit, err := http.Get(ts.URL + "/api/skip/61549/12?length=1420")
	if err != nil {
		t.Fatalf("GET skip hit: %v", err)
	}
	defer func() { _ = rHit.Body.Close() }()
	if cc := rHit.Header.Get("Cache-Control"); !strings.Contains(cc, "max-age=300") {
		t.Fatalf("hit Cache-Control = %q, want max-age=300...", cc)
	}
	var payload struct {
		Found    bool              `json:"found"`
		Segments []aniskip.Segment `json:"segments"`
	}
	if err := json.NewDecoder(rHit.Body).Decode(&payload); err != nil {
		t.Fatalf("decode skip hit: %v", err)
	}
	if !payload.Found || len(payload.Segments) != 1 || payload.Segments[0].SkipID != "57ab3301-eb8a-490c-8b9e-d1bea5191572" {
		t.Fatalf("expected fresh segment after invalidate, got %+v", payload)
	}
}
