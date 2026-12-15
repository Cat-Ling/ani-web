// SPDX-FileCopyrightText: 2026 ani-web contributors
// SPDX-License-Identifier: GPL-3.0-or-later

package server_test

import (
	"compress/gzip"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Cat-Ling/ani-web/internal/anilist"
	"github.com/Cat-Ling/ani-web/internal/aniskip"
	"github.com/Cat-Ling/ani-web/internal/config"
	"github.com/Cat-Ling/ani-web/internal/miruro"
	"github.com/Cat-Ling/ani-web/internal/server"
	"github.com/Cat-Ling/ani-web/web"
)

func readMaybeGzip(t *testing.T, resp *http.Response) []byte {
	t.Helper()
	if strings.EqualFold(resp.Header.Get("Content-Encoding"), "gzip") {
		gr, err := gzip.NewReader(resp.Body)
		if err != nil {
			t.Fatalf("gzip.NewReader: %v", err)
		}
		defer func() { _ = gr.Close() }()
		b, err := io.ReadAll(gr)
		if err != nil {
			t.Fatalf("read gzip body: %v", err)
		}
		return b
	}
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	return b
}

func newTestPublicServer(t *testing.T, alURL, mirURL string) (*server.Server, *httptest.Server) {
	t.Helper()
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
		miruro.NewClient(mirURL, "", "", nil),
		anilist.NewClient(alURL, nil),
		aniskip.NewClient("", nil),
		web.Assets(),
	)
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	return srv, ts
}

func TestStaticPrecompressedGzipImmutableAndETag(t *testing.T) {
	t.Parallel()

	_, ts := newTestPublicServer(t, "", "")

	// 1. Versioned JS returns precompressed gzip, immutable Cache-Control, and ETag.
	req, _ := http.NewRequest(http.MethodGet, ts.URL+"/app.js?v=27", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	resp, err := (&http.Client{Transport: &http.Transport{DisableCompression: true}}).Do(req)
	if err != nil {
		t.Fatalf("GET /app.js: %v", err)
	}
	body := readMaybeGzip(t, resp)
	_ = resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	if resp.Header.Get("Content-Encoding") != "gzip" {
		t.Fatalf("Content-Encoding = %q, want gzip", resp.Header.Get("Content-Encoding"))
	}
	if !strings.Contains(resp.Header.Get("Cache-Control"), "immutable") {
		t.Fatalf("Cache-Control = %q, want immutable", resp.Header.Get("Cache-Control"))
	}
	if !strings.Contains(resp.Header.Get("Vary"), "Accept-Encoding") {
		t.Fatalf("Vary = %q, want Accept-Encoding", resp.Header.Get("Vary"))
	}
	if len(body) < 10000 || !strings.Contains(string(body), "AniWebTestHooks") {
		t.Fatalf("unexpected decoded app.js length=%d", len(body))
	}

	// 2. Conditional If-None-Match returns 304 Not Modified.
	etag := resp.Header.Get("ETag")
	req304, _ := http.NewRequest(http.MethodGet, ts.URL+"/app.js?v=27", nil)
	req304.Header.Set("Accept-Encoding", "gzip")
	req304.Header.Set("If-None-Match", etag)
	r304, err := ts.Client().Do(req304)
	if err != nil {
		t.Fatalf("304 request: %v", err)
	}
	_ = r304.Body.Close()
	if r304.StatusCode != http.StatusNotModified {
		t.Fatalf("304 status = %d, want 304 (etag=%s)", r304.StatusCode, etag)
	}

	// 3. HTML shell and Service Worker must stay Cache-Control: no-cache.
	for _, p := range []string{"/", "/sw.js"} {
		rh, err := http.Get(ts.URL + p)
		if err != nil {
			t.Fatalf("GET %s: %v", p, err)
		}
		_ = rh.Body.Close()
		if !strings.Contains(rh.Header.Get("Cache-Control"), "no-cache") {
			t.Fatalf("%s Cache-Control = %q, want no-cache", p, rh.Header.Get("Cache-Control"))
		}
	}
}

func TestAPICachingAndCompressionContracts(t *testing.T) {
	t.Parallel()

	alMock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var req struct {
			Query string `json:"query"`
		}
		_ = json.Unmarshal(body, &req)
		w.Header().Set("Content-Type", "application/json")
		if strings.Contains(req.Query, "airingSchedules") {
			_, _ = io.WriteString(w, `{"data":{"Page":{"pageInfo":{"currentPage":1,"hasNextPage":false},"airingSchedules":[]}}}`)
			return
		}
		_, _ = io.WriteString(w, `{"data":{"Page":{"pageInfo":{"currentPage":1,"hasNextPage":false},"media":[{"id":1,"title":{"english":"Catalog Show"},"format":"TV","status":"RELEASING","episodes":12,"bannerImage":"https://s4.anilist.co/b.jpg"}]}}}`)
	}))
	defer alMock.Close()

	_, ts := newTestPublicServer(t, alMock.URL, "")
	rawClient := &http.Client{Transport: &http.Transport{DisableCompression: true}}

	// Public /api/home supports gzip, public Cache-Control, ETag, and 304.
	req, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/home", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	resp, err := rawClient.Do(req)
	if err != nil {
		t.Fatalf("GET /api/home: %v", err)
	}
	payload := readMaybeGzip(t, resp)
	_ = resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("/api/home status = %d", resp.StatusCode)
	}
	if resp.Header.Get("Content-Encoding") != "gzip" {
		t.Fatalf("/api/home Content-Encoding = %q, want gzip", resp.Header.Get("Content-Encoding"))
	}
	cc := resp.Header.Get("Cache-Control")
	if !strings.Contains(cc, "public") || !strings.Contains(cc, "stale-while-revalidate") {
		t.Fatalf("/api/home Cache-Control = %q, want public SWR", cc)
	}
	if !strings.Contains(string(payload), "Catalog Show") {
		t.Fatalf("unexpected /api/home payload: %s", string(payload))
	}

	etag := resp.Header.Get("ETag")
	req304, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/home", nil)
	req304.Header.Set("If-None-Match", etag)
	r304, err := rawClient.Do(req304)
	if err != nil {
		t.Fatalf("/api/home 304: %v", err)
	}
	_ = r304.Body.Close()
	if r304.StatusCode != http.StatusNotModified {
		t.Fatalf("/api/home If-None-Match status = %d, want 304", r304.StatusCode)
	}

	// Auth endpoints must stay private, no-store.
	ra, err := http.Get(ts.URL + "/api/auth/status")
	if err != nil {
		t.Fatalf("GET /api/auth/status: %v", err)
	}
	_ = ra.Body.Close()
	if !strings.Contains(ra.Header.Get("Cache-Control"), "no-store") {
		t.Fatalf("/api/auth/status Cache-Control = %q, want no-store", ra.Header.Get("Cache-Control"))
	}
}

func TestResolveAndAnonymousAnimeDetailCacheContracts(t *testing.T) {
	t.Parallel()

	mirMock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.Contains(r.URL.Path, "/episodes") {
			_, _ = io.WriteString(w, `{"data":[{"episode_number":1,"kind":"sub","title":"Ep 1"}]}`)
			return
		}
		_, _ = io.WriteString(w, `{"data":[{"id":"show-1","anilistId":101,"title":{"english":"Resolved Show","romaji":"Resolved Show"},"format":"TV"}]}`)
	}))
	defer mirMock.Close()

	alMock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"data":{"Media":{"id":101,"title":{"english":"Resolved Show","romaji":"Resolved Show"},"format":"TV","status":"FINISHED","episodes":12}}}`)
	}))
	defer alMock.Close()

	_, ts := newTestPublicServer(t, alMock.URL, mirMock.URL)

	resResp, err := http.Get(ts.URL + "/api/resolve?anilist_id=101&title=Resolved+Show")
	if err != nil {
		t.Fatalf("GET /api/resolve: %v", err)
	}
	_ = resResp.Body.Close()
	if resResp.StatusCode != http.StatusOK {
		t.Fatalf("/api/resolve status = %d, want 200", resResp.StatusCode)
	}
	if cc := resResp.Header.Get("Cache-Control"); !strings.Contains(cc, "public") || !strings.Contains(cc, "max-age=600") {
		t.Fatalf("/api/resolve Cache-Control = %q, want public max-age=600", cc)
	}

	// Anonymous public /api/anime/{id} should be cacheable when server local store is disabled.
	detResp, err := http.Get(ts.URL + "/api/anime/miruro:show-1?anilist_id=101")
	if err != nil {
		t.Fatalf("GET /api/anime/miruro:show-1: %v", err)
	}
	_ = detResp.Body.Close()
	if detResp.StatusCode != http.StatusOK {
		t.Fatalf("/api/anime status = %d", detResp.StatusCode)
	}
	if cc := detResp.Header.Get("Cache-Control"); !strings.Contains(cc, "public") || !strings.Contains(cc, "stale-while-revalidate") {
		t.Fatalf("/api/anime anonymous Cache-Control = %q, want public SWR", cc)
	}
}

func FuzzRewriteM3U8(f *testing.F) {
	f.Add("#EXTM3U\n#EXT-X-VERSION:3\n#EXT-X-MEDIA:TYPE=AUDIO,URI=\"audio.m3u8\"\n#EXTINF:10.0,\nseg0.ts\n", "https://cdn.example.com/v1/master.m3u8")
	f.Add("#EXTM3U\n#EXT-X-KEY:METHOD=AES-128,URI=\"key.bin\"\n//other.example/seg.ts\n", "https://cdn.example.com/list.m3u8")
	f.Fuzz(func(t *testing.T, playlist, baseURL string) {
		_ = server.RewriteM3U8(playlist, baseURL, "https://ref.example", "https://orig.example")
	})
}

func FuzzNormalizeSubtitleToVTT(f *testing.F) {
	f.Add([]byte("1\n00:00:01,000 --> 00:00:02,500\nLine\n"))
	f.Add([]byte("[Events]\nFormat: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text\nDialogue: 0,0:00:01.00,0:00:03.00,Default,,0,0,0,,{\\an8}Hi\\NAll\n"))
	f.Fuzz(func(t *testing.T, data []byte) {
		out := server.NormalizeSubtitleToVTT(data)
		if !strings.HasPrefix(string(out), "WEBVTT") {
			t.Fatalf("output missing WEBVTT header: %q", string(out))
		}
	})
}

func BenchmarkHandleStaticGzip(b *testing.B) {
	dir := b.TempDir()
	srv := server.New(
		config.Config{ListenAddr: "127.0.0.1:0", StateDir: dir},
		nil,
		miruro.NewClient("", "", "", nil),
		anilist.NewClient("", nil),
		aniskip.NewClient("", nil),
		web.Assets(),
	)
	h := srv.Handler()
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		req := httptest.NewRequest(http.MethodGet, "/app.js?v=27", nil)
		req.Header.Set("Accept-Encoding", "gzip")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			b.Fatalf("status=%d", rec.Code)
		}
	}
}

func BenchmarkRewriteM3U8(b *testing.B) {
	var sb strings.Builder
	sb.WriteString("#EXTM3U\n#EXT-X-VERSION:3\n")
	for i := range 200 {
		sb.WriteString("#EXTINF:4.0,\nseg_")
		sb.WriteString(strings.Repeat("a", 8))
		sb.WriteByte(byte('0' + (i % 10)))
		sb.WriteString(".ts\n")
	}
	playlist := sb.String()
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		_ = server.RewriteM3U8(playlist, "https://cdn.example.com/hls/master.m3u8", "https://ref.example", "")
	}
}

func BenchmarkNormalizeSubtitleToVTT(b *testing.B) {
	var sb strings.Builder
	for i := 1; i <= 150; i++ {
		sb.WriteString("1\n00:01:00,000 --> 00:01:02,500\nSubtitle dialogue line example\n\n")
	}
	raw := []byte(sb.String())
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		_ = server.NormalizeSubtitleToVTT(raw)
	}
}
