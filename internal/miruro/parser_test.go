// SPDX-FileCopyrightText: 2026 ani-web contributors
// SPDX-License-Identifier: GPL-3.0-or-later

package miruro_test

import (
	"bytes"
	"compress/gzip"
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/Cat-Ling/ani-web/internal/miruro"
)

func TestParseSearchPage(t *testing.T) {
	t.Parallel()

	sample := `<script>items:[{id:"mir-101",external_ids:{mal:["5114"],anilist:["5114"]},title:{english:"Fullmetal Alchemist: Brotherhood",romaji:"Hagane no Renkinjutsushi"},format:"TV"},{id:"mir-202",external_ids:{anilist:["154587"]},title:{romaji:"Sousou no Frieren"},format:"TV"}],entityItems:[]</script>`
	got := miruro.ParseSearchPage(sample)
	if len(got) != 2 {
		t.Fatalf("got %d results, want 2: %+v", len(got), got)
	}
	if got[0].MiruroID != "mir-101" || got[0].AniListID != "5114" || got[0].MALID != "5114" || got[0].Title != "Fullmetal Alchemist: Brotherhood" {
		t.Fatalf("unexpected first result: %+v", got[0])
	}
	if got[1].MiruroID != "mir-202" || got[1].Title != "Sousou no Frieren" {
		t.Fatalf("unexpected second result: %+v", got[1])
	}
}

func TestParseEpisodesPage(t *testing.T) {
	t.Parallel()

	sample := `episodes:[{number:12},{number:1},{number:12.5},{number:2},{number:1}];ep.number=3;`
	got := miruro.ParseEpisodesPage(sample)
	want := []string{"1", "2", "3", "12", "12.5"}
	if !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestParseTracksPage(t *testing.T) {
	t.Parallel()

	sample := `a[0]={language:"en",default:true,file:"https://cdn.example/sub.vtt"};tracks:[{track:"ssub",providers:[{provider:"kiwi",subtitles:a,servers:[{server:"hd-1",Referer:"https://player.example/embed",streams:[{url:"https://cdn.example/master.m3u8",format:"hls"}]}]}]},{track:"dub",providers:[{provider:"kiwi",servers:[{server:"hd-2",Referer:"https://player.example/embed",streams:[{url:"https://cdn.example/dub.mp4",format:"mp4",quality:"1080p"}]}]}]}],config:{}`

	subStreams := miruro.ParseTracksPage(sample, "sub")
	if len(subStreams) != 1 {
		t.Fatalf("got %d sub streams, want 1", len(subStreams))
	}
	if !subStreams[0].HLS || subStreams[0].SubtitleURL != "https://cdn.example/sub.vtt" || subStreams[0].Origin != "https://player.example" {
		t.Fatalf("unexpected sub stream: %+v", subStreams[0])
	}

	dubStreams := miruro.ParseTracksPage(sample, "dub")
	if len(dubStreams) != 1 || dubStreams[0].HLS || dubStreams[0].Quality != "1080p" {
		t.Fatalf("unexpected dub streams: %+v", dubStreams)
	}
}

func TestParseM3U8(t *testing.T) {
	t.Parallel()

	playlist := `#EXTM3U
#EXT-X-MEDIA:TYPE=AUDIO,GROUP-ID="aud",DEFAULT=YES,URI="audio/eng.m3u8"
#EXT-X-STREAM-INF:BANDWIDTH=1200000,RESOLUTION=1280x720
720/index.m3u8
#EXT-X-STREAM-INF:BANDWIDTH=2800000,RESOLUTION=1920x1080
/streams/1080/index.m3u8
`
	variants, audio := miruro.ParseM3U8(playlist, "https://media.example/v1/master.m3u8")
	if audio != "https://media.example/v1/audio/eng.m3u8" {
		t.Fatalf("unexpected audio url: %q", audio)
	}
	if len(variants) != 2 {
		t.Fatalf("got %d variants, want 2", len(variants))
	}
	if variants[0].Quality != "1080p" || variants[0].URL != "https://media.example/streams/1080/index.m3u8" {
		t.Fatalf("unexpected top variant: %+v", variants[0])
	}
	if variants[1].Quality != "720p" || variants[1].URL != "https://media.example/v1/720/index.m3u8" {
		t.Fatalf("unexpected second variant: %+v", variants[1])
	}
}

func FuzzParseSearchPage(f *testing.F) {
	f.Add(`items:[{id:"a",external_ids:{anilist:["1"]},title:{english:"Test"},format:"TV"}],entityItems:[]`)
	f.Fuzz(func(_ *testing.T, input string) {
		_ = miruro.ParseSearchPage(input)
	})
}

func FuzzParseM3U8(f *testing.F) {
	f.Add("#EXTM3U\n#EXT-X-STREAM-INF:RESOLUTION=1920x1080\nindex.m3u8\n")
	f.Fuzz(func(_ *testing.T, input string) {
		_, _ = miruro.ParseM3U8(input, "https://media.example/master.m3u8")
	})
}

func maskMiruroCatalogPayload(t *testing.T, rawJSON string) []byte {
	t.Helper()
	var gz bytes.Buffer
	gw := gzip.NewWriter(&gz)
	if _, err := gw.Write([]byte(rawJSON)); err != nil {
		t.Fatalf("gzip write: %v", err)
	}
	if err := gw.Close(); err != nil {
		t.Fatalf("gzip close: %v", err)
	}
	raw := gz.Bytes()
	key := []byte("miruro/catalog")
	masked := make([]byte, len(raw))
	for i := range raw {
		masked[i] = raw[i] ^ key[i%len(key)]
	}
	return masked
}

func TestMiruroHostPair(t *testing.T) {
	t.Parallel()

	cases := []struct {
		in       string
		wantAPI  string
		wantHTML string
	}{
		{"https://www.miruro.cx", "https://www.miruro.cx", "https://miruro.cx"},
		{"https://miruro.cx/", "https://www.miruro.cx", "https://miruro.cx"},
		{"https://miruro.tv", "https://www.miruro.tv", "https://miruro.tv"},
		{"https://www.miruro.bz", "https://www.miruro.bz", "https://miruro.bz"},
		{"http://127.0.0.1:9999/", "http://127.0.0.1:9999", "http://127.0.0.1:9999"},
	}
	for _, tc := range cases {
		api, html := miruro.HostPair(tc.in)
		if api != tc.wantAPI || html != tc.wantHTML {
			t.Errorf("HostPair(%q) = (%q, %q), want (%q, %q)", tc.in, api, html, tc.wantAPI, tc.wantHTML)
		}
	}
}

func TestMiruroMirrorFailover(t *testing.T) {
	t.Parallel()

	badSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer badSrv.Close()

	masked := maskMiruroCatalogPayload(t, `{"data":[{"id":"mir-1","external_ids":{"anilist":["154587"],"mal":["52991"]},"title":{"english":"Frieren","romaji":"Sousou no Frieren"},"format":"TV"}]}`)
	goodSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/anime" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		_, _ = w.Write(masked)
	}))
	defer goodSrv.Close()

	c := miruro.NewClient("", "", "", nil)
	c.SetMirrors("", []string{badSrv.URL, goodSrv.URL})

	res, err := c.Search(context.Background(), "frieren")
	if err != nil {
		t.Fatalf("Search failover failed: %v", err)
	}
	if len(res) != 1 || res[0].MiruroID != "mir-1" {
		t.Fatalf("unexpected Search result: %+v", res)
	}
	if c.ActiveBase() != goodSrv.URL {
		t.Fatalf("ActiveBase = %q, want %q", c.ActiveBase(), goodSrv.URL)
	}
}

func TestResolveActiveDomain(t *testing.T) {
	t.Parallel()

	masked := maskMiruroCatalogPayload(t, `{"data":[{"id":"mir-1","title":{"english":"Frieren"}}]}`)
	apiSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/anime" {
			w.Header().Set("Content-Type", "application/octet-stream")
			_, _ = w.Write(masked)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer apiSrv.Close()

	entranceSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, apiSrv.URL+"/", http.StatusMovedPermanently)
	}))
	defer entranceSrv.Close()

	deadSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer deadSrv.Close()

	c := miruro.NewClient("", "", "", nil)
	c.SetMirrors(entranceSrv.URL, []string{deadSrv.URL})

	active, err := c.ResolveActiveDomain(context.Background())
	if err != nil {
		t.Fatalf("ResolveActiveDomain failed: %v", err)
	}
	if active != apiSrv.URL || c.ActiveBase() != apiSrv.URL {
		t.Fatalf("resolved base = %q (active=%q), want %q", active, c.ActiveBase(), apiSrv.URL)
	}
}
