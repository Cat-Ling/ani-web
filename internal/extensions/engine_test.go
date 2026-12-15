// SPDX-FileCopyrightText: 2026 ani-web contributors
// SPDX-License-Identifier: GPL-3.0-or-later

package extensions_test

import (
	"context"
	"encoding/base64"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/Cat-Ling/ani-web/internal/extensions"
	"github.com/Cat-Ling/ani-web/internal/extensions/builtin"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func httpResp(status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}

func encodeHHToken(rawJSON string) string {
	cur := rawJSON
	for i := 0; i < 3; i++ {
		cur = extensions.ROT13(base64.StdEncoding.EncodeToString([]byte(cur)))
	}
	return "sha512-" + cur
}

func TestHelpersAndManifestValidation(t *testing.T) {
	rawID := "https://watchhentai.net/videos/test-show/?a=1&b=2"
	enc := extensions.EncodeShowRef(rawID)
	if strings.ContainsAny(enc, "/:?&#") {
		t.Fatalf("EncodeShowRef left unsafe path chars in %q", enc)
	}
	if got := extensions.DecodeShowRef(enc); got != rawID {
		t.Fatalf("DecodeShowRef(%q) = %q, want %q", enc, got, rawID)
	}

	packed := `eval(function(p,a,c,k,e,d){while(c--)if(k[c])p=p.replace(new RegExp('\\b'+c.toString(a)+'\\b','g'),k[c]);return p}('1 0="2://3.4/5.6";',7,7,'src|const|https|cdn|example|video|m3u8'.split('|'),0,{}))`
	unpacked, ok := extensions.UnpackDeanEdwards(packed)
	if !ok || !strings.Contains(unpacked, "https://cdn.example/video.m3u8") {
		t.Fatalf("UnpackDeanEdwards failed: ok=%v out=%q", ok, unpacked)
	}

	tokJSON := `{"en":"encVal","iv":"ivVal","uri":"https://hentaihaven.xxx/api/"}`
	encoded := encodeHHToken(tokJSON)
	trimmed := strings.TrimPrefix(encoded, "sha512-")
	cur := trimmed
	for i := 0; i < 3; i++ {
		cur = extensions.ROT13(cur)
		dec, err := extensions.DecodeBase64Flexible(cur)
		if err != nil {
			t.Fatalf("DecodeBase64Flexible step %d failed: %v", i, err)
		}
		cur = dec
	}
	if cur != tokJSON {
		t.Fatalf("ROT13/Base64 round-trip mismatch: got %q, want %q", cur, tokJSON)
	}

	eng := extensions.NewDefaultEngine(extensions.NewRuntime(nil, "", nil))
	manifests := eng.Manifests()
	if len(manifests) != 8 {
		t.Fatalf("expected 8 default extensions registered (3 SFW + 5 adult), got %d", len(manifests))
	}
	provs := eng.Providers()
	if len(provs) != 8 {
		t.Fatalf("expected 8 provider adapters, got %d", len(provs))
	}
	wantAdult := make(map[string]bool, len(manifests))
	for _, mf := range manifests {
		wantAdult[mf.ID] = mf.Rating == extensions.RatingAdult
	}
	for _, p := range provs {
		if p.Adult() != wantAdult[p.ID()] {
			t.Errorf("provider %q Adult() = %v, want %v", p.ID(), p.Adult(), wantAdult[p.ID()])
		}
	}
}

func TestBuiltinAdultExtensionsEndToEnd(t *testing.T) {
	ctx := context.Background()
	hhTok := encodeHHToken(`{"en":"abc","iv":"def","uri":"https://hentaihaven.xxx/player/"}`)

	mockClient := &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			u := r.URL.String()
			switch {
			// WatchHentai
			case u == "https://watchhentai.net":
				return httpResp(200, `<script>var x={"nonce":"wh999"};</script>`), nil
			case strings.HasPrefix(u, "https://watchhentai.net/wp-json/dooplay/search/"):
				return httpResp(200, `{"1":{"title":"WH Sample","url":"https://watchhentai.net/videos/wh-sample/"}}`), nil
			case u == "https://watchhentai.net/videos/wh-sample/":
				return httpResp(200, `<ul><li><span class="numerando">1 - 1</span><span class="episodiotitle"><a href="https://watchhentai.net/episodes/wh-sample-1/">Episode 1</a></span></li></ul>`), nil
			case u == "https://watchhentai.net/episodes/wh-sample-1/":
				return httpResp(200, `<iframe id="search_iframe" data-litespeed-src="https://watchhentai.net/jw/?source=https%3A%2F%2Fcdn.example%2Fwh%2Fvideo.mp4&quality=1080p"></iframe>`), nil

			// OppaiStream (API search + modern layout=2 HLS)
			case u == "https://oppai.stream/api/search.php":
				return httpResp(200, `<a href="https://oppai.stream/watch/Oppai-Sample-1/from/search" class="episode " epid="1"><img class="cover" src="https://cdn.example/op.png"><p class="episode-title">Oppai Sample</p><p class="episode-number">1</p></a>`), nil
			case u == "https://oppai.stream/watch/Oppai-Sample-1":
				body := `<script>var folder="oppai-sample";var storageBase="https:\/\/cdn.example";var layout=2;var resList=["1080","720"];var ep="1";var lockedRes="";</script>` +
					`<track src="/subs/op-en.vtt" srclang="en" label="English">` +
					`<div id="other-episodes-loaded"><a href="https://oppai.stream/watch/Oppai-Sample-1/from/other-episodes" class="episode other-episodes" epid="1"><p class="episode-title">Oppai Sample</p></a></div>`
				return httpResp(200, body), nil

			// HentaiHaven (CMS search + Next.js episode + legacy embed token fallback)
			case strings.HasPrefix(u, "https://cms.hentaihaven.xxx/wp-json/wp/v2/search"):
				return httpResp(200, `[{"title":"HH Sample Hentai","url":"https:\/\/cms.hentaihaven.xxx\/watch\/hh-sample\/"}]`), nil
			case u == "https://hentaihaven.xxx/watch/hh-sample/":
				return httpResp(200, `<a href="/watch/hh-sample/episode-1/">Episode 1</a>`), nil
			case u == "https://hentaihaven.xxx/watch/hh-sample/episode-1/":
				return httpResp(200, `<iframe src="https://hentaihaven.xxx/embed/1"></iframe>`), nil
			case u == "https://hentaihaven.xxx/embed/1":
				return httpResp(200, `<meta name="x-secure-token" content="`+hhTok+`">`), nil
			case u == "https://hentaihaven.xxx/player/api.php":
				return httpResp(200, `{"status":true,"data":{"id":"subid99","sources":[{"id":"1","src":"https://octopusmanifest.org/subid99/master.m3u8","label":"1080p"}]}}`), nil
			case u == "https://octopusmanifest.org/subid99/s/en.vtt":
				return httpResp(200, ""), nil
			case strings.HasPrefix(u, "https://octopusmanifest.org/subid99/s/"):
				return httpResp(404, ""), nil

			// Hanime
			case u == "https://search.htv-services.com/":
				return httpResp(200, `{"nbHits":1,"hits":"[{\"id\":7,\"name\":\"Hanime Sample 1\",\"slug\":\"hanime-sample-1\"}]"}`), nil
			case u == "https://hanime.tv/api/v8/video?id=hanime-sample-1":
				return httpResp(200, `{"hentai_franchise":{"id":7,"name":"Hanime Sample","slug":"hanime-sample"},"hentai_franchise_hentai_videos":[{"id":7,"name":"Hanime Sample 1","slug":"hanime-sample-1"}],"videos_manifest":{"servers":[{"name":"Shiva","streams":[{"url":"https://cdn.example/hanime.m3u8","height":"1080","is_guest_allowed":true}]}]}}`), nil

			// HentaiMama
			case u == "https://hentaimama.io/?s=sample":
				return httpResp(200, `<div id="dt-search-grid"><article class="series-card"><div class="sc-left"><a class="sc-poster" href="https://hentaimama.io/tvshows/hm-sample/"><img src="https://hentaimama.io/wp-content/uploads/hm.webp" alt="HM Sample"></a></div><div class="sc-body"><h3 class="sc-title"><a href="https://hentaimama.io/tvshows/hm-sample/">HM Sample</a></h3><div class="sc-alt">HM Alt</div><div class="sc-meta"><span class="sc-tag">2024</span><span class="sc-tag">2 Episodes</span></div></div></article></div>`), nil
			case u == "https://hentaimama.io/tvshows/hm-sample/":
				return httpResp(200, `<a class="dt-se-item" href="https://hentaimama.io/episodes/hm-sample-episode-1/"><span class="dt-se-thumb"><img src="https://hentaimama.io/ep1.webp"><b class="dt-se-num">EP 1</b></span><span class="dt-se-body"><b class="dt-se-title">Episode 1</b><span class="dt-se-date">Jan 07, 2024</span></span></a>`), nil
			case u == "https://hentaimama.io/episodes/hm-sample-episode-1/":
				return httpResp(200, `<ul class="dt-mi-tabs"><li><a href="#option-3">mi-1</a></li><li><a href="#option-2">mi-2</a></li></ul><script>$.post("https://hentaimama.io/wp-admin/admin-ajax.php", {action: 'get_player_contents',a: '7360',i: n});</script>`), nil
			case u == "https://hentaimama.io/wp-admin/admin-ajax.php":
				return httpResp(200, `["<iframe src=\"https:\/\/hentaimama.io\/newjav.php?p=dead\"></iframe>","<iframe src=\"https:\/\/hentaimama.io\/?dt_embed=hls&#038;p=abc&#038;ep=7360\"></iframe>","<iframe src=\"https:\/\/hentaimama.io\/?dt_embed=r2-mp4&#038;p=def&#038;ep=7360\"></iframe>"]`), nil
			case u == "https://hentaimama.io/?dt_embed=r2-mp4&p=def&ep=7360":
				return httpResp(200, `<script>jwplayer('p').setup({sources: [{"file":"https:\/\/cdn.example\/hm\/1080p\/ep1-1080p.mp4","label":"1080p","type":"mp4"}],tracks: [{file: "https:\/\/cdn.example\/hm\/thumbnail.vtt",kind: "thumbnails"}]});</script>`), nil
			case u == "https://hentaimama.io/?dt_embed=hls&p=abc&ep=7360":
				return httpResp(200, `<script>jwplayer('p').setup({sources: [{"file":"https:\/\/cdn.example\/hm\/master.m3u8","type":"hls"}],tracks: [{file: "https:\/\/cdn.example\/hm\/thumbnail.vtt",kind: "thumbnails"},{file: "https:\/\/cdn.example\/hm\/en.vtt",kind: "captions",label: "English",srclang: "en"}]});</script>`), nil

			default:
				if r.Method == http.MethodHead && (strings.Contains(u, "cdn.example") || strings.Contains(u, "/subs/op-en.vtt")) {
					return httpResp(200, ""), nil
				}
				return httpResp(404, "not mocked: "+u), nil
			}
		}),
	}

	rt := extensions.NewRuntime(mockClient, "", nil)
	eng := extensions.NewEngine(rt)
	exts := []extensions.StreamingExtension{
		builtin.NewWatchHentai(),
		builtin.NewOppaiStream(),
		builtin.NewHentaiHaven(),
		builtin.NewHanime(),
		builtin.NewHentaiMama(),
	}
	for _, ext := range exts {
		if err := eng.RegisterExtension(ext); err != nil {
			t.Fatalf("RegisterExtension(%s): %v", ext.Manifest().ID, err)
		}
	}

	provs := eng.Providers()
	if len(provs) != 5 {
		t.Fatalf("expected 5 provider adapters, got %d", len(provs))
	}

	for _, p := range provs {
		results, err := p.Search(ctx, "sample")
		if err != nil {
			t.Fatalf("%s Search error: %v", p.ID(), err)
		}
		if len(results) == 0 {
			t.Fatalf("%s Search returned 0 matches", p.ID())
		}
		eps, err := p.Episodes(ctx, results[0].ID)
		if err != nil || len(eps) == 0 {
			t.Fatalf("%s Episodes error=%v count=%d", p.ID(), err, len(eps))
		}
		streams, err := p.Streams(ctx, results[0].ID, eps[0].Number, "sub")
		if err != nil || len(streams) == 0 {
			t.Fatalf("%s Streams error=%v count=%d", p.ID(), err, len(streams))
		}
		if streams[0].URL == "" {
			t.Fatalf("%s returned stream with empty URL", p.ID())
		}
	}
}

func encodeWatchHentaiTestURL(raw string) string {
	b1 := base64.StdEncoding.EncodeToString([]byte(raw))
	rev := make([]byte, len(b1))
	for i := 0; i < len(b1); i++ {
		rev[i] = b1[len(b1)-1-i] ^ byte((13+i%17)&0xff)
	}
	return strings.TrimRight(base64.URLEncoding.EncodeToString(rev), "=")
}

func TestModernExtensionExtractors(t *testing.T) {
	ctx := context.Background()
	encodedWH := encodeWatchHentaiTestURL("https://cdn.example/tsugunai-episode-1_1080p.mp4")

	mockClient := &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			u := r.URL.String()
			switch {
			// WatchHentai modern card markup + whJwSources
			case u == "https://watchhentai.net/series/tsugunai-id-01/":
				return httpResp(200, `<ul class="episodios"><li class='mark-1'><a class='tv-ep-card-link' href='https://watchhentai.net/videos/tsugunai-episode-1-id-01/' title='Episode 1 Watch Hentai'><div class='episodiotitle'><span class='eptitle'>Episode 1</span></div></a></li></ul>`), nil
			case u == "https://watchhentai.net/videos/tsugunai-episode-1-id-01/":
				return httpResp(200, `<iframe id="search_iframe" data-primary-player-url="https://watchhentai.net/player/1423/1/mp4/"></iframe>`), nil
			case u == "https://watchhentai.net/player/1423/1/mp4/":
				return httpResp(200, `<script>var whJwSources = [{"file":"`+encodedWH+`","type":"video\/mp4","label":"1080p"}];</script>`), nil

			// OppaiStream layout=1 webm direct + missing 404 vtt skipped
			case u == "https://oppai.stream/watch/Overflow-8":
				return httpResp(200, `<script>var folder="Overflow-8";var storageBase="https:\/\/cdn.example";var layout=1;var resList=["4k"];var ep="8";var res="4k-2";</script><track src="https://cdn.example/Overflow-8/sub_en.vtt" srclang="en" label="EN">`), nil

			// HentaiHaven Next.js -hentai slug retry + direct octopusmanifest HLS + VTT parsing
			case u == "https://hentaihaven.xxx/watch/overflow-hentai/":
				return httpResp(200, `<html>next shell without links</html>`), nil
			case u == "https://hentaihaven.xxx/watch/overflow/":
				return httpResp(200, `<a href="/watch/overflow/episode-1/">Ep 1</a>`), nil
			case u == "https://hentaihaven.xxx/watch/overflow/episode-1/":
				return httpResp(200, `<video><source src="https://octopusmanifest.org/uuid-123/playlist.m3u8" type="application/vnd.apple.mpegurl"/></video>`), nil
			case u == "https://octopusmanifest.org/uuid-123/playlist.m3u8":
				return httpResp(200, "#EXTM3U\n#EXT-X-MEDIA:URI=\"s/en.vtt\",TYPE=SUBTITLES,GROUP-ID=\"subs\",LANGUAGE=\"en\",NAME=\"English\",DEFAULT=YES\n#EXT-X-STREAM-INF:BANDWIDTH=1000\n720/v.m3u8\n"), nil

			default:
				if r.Method == http.MethodHead && strings.Contains(u, "tsugunai-episode-1_1080p.mp4") {
					return httpResp(200, ""), nil
				}
				if r.Method == http.MethodHead && strings.Contains(u, "/Overflow-8/ep.webm") {
					return httpResp(200, ""), nil
				}
				if r.Method == http.MethodHead && strings.Contains(u, "/Overflow-8/sub_en.vtt") {
					return httpResp(404, ""), nil
				}
				return httpResp(404, "not mocked: "+u), nil
			}
		}),
	}

	rt := extensions.NewRuntime(mockClient, "", nil)
	eng := extensions.NewEngine(rt)

	// WatchHentai
	wh := builtin.NewWatchHentai()
	eps, err := eng.Episodes(ctx, wh, "https://watchhentai.net/series/tsugunai-id-01/")
	if err != nil || len(eps) != 1 || eps[0].Number != "1" {
		t.Fatalf("WatchHentai modern episodes mismatch: len=%d err=%v eps=%+v", len(eps), err, eps)
	}
	srcs, err := eng.Streams(ctx, wh, "https://watchhentai.net/series/tsugunai-id-01/", "1", "sub")
	if err != nil || len(srcs) != 1 || srcs[0].URL != "https://cdn.example/tsugunai-episode-1_1080p.mp4" {
		t.Fatalf("WatchHentai modern streams mismatch: srcs=%+v err=%v", srcs, err)
	}

	// OppaiStream layout=1 + filtered 404 vtt
	op := builtin.NewOppaiStream()
	opSrcs, err := eng.Streams(ctx, op, "https://oppai.stream/watch/Overflow-8", "8", "sub")
	if err != nil || len(opSrcs) != 1 || !strings.HasSuffix(opSrcs[0].URL, "/Overflow-8/ep.webm") || len(opSrcs[0].Subtitles) != 0 {
		t.Fatalf("OppaiStream layout=1 streams mismatch: srcs=%+v err=%v", opSrcs, err)
	}

	// HentaiHaven -hentai slug retry + HLS playlist subtitle discovery
	hh := builtin.NewHentaiHaven()
	hhEps, err := eng.Episodes(ctx, hh, "overflow-hentai")
	if err != nil || len(hhEps) != 1 || hhEps[0].URL != "https://hentaihaven.xxx/watch/overflow/episode-1/" {
		t.Fatalf("HentaiHaven modern episodes mismatch: eps=%+v err=%v", hhEps, err)
	}
	hhSrcs, err := eng.Streams(ctx, hh, "overflow-hentai", "1", "sub")
	if err != nil || len(hhSrcs) != 1 || len(hhSrcs[0].Subtitles) != 1 || hhSrcs[0].Subtitles[0].URL != "https://octopusmanifest.org/uuid-123/s/en.vtt" {
		t.Fatalf("HentaiHaven modern streams mismatch: srcs=%+v err=%v", hhSrcs, err)
	}
}

func TestWatchHentaiNonceRefreshOnFailure(t *testing.T) {
	ctx := context.Background()
	homeCalls := 0
	mockClient := &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			u := r.URL.String()
			switch {
			case u == "https://watchhentai.net":
				homeCalls++
				if homeCalls == 1 {
					return httpResp(200, `<script>var x={"nonce":"stale1"};</script>`), nil
				}
				return httpResp(200, `<script>var x={"nonce":"fresh2"};</script>`), nil
			case strings.Contains(u, "nonce=stale1"):
				return httpResp(200, `{"1":{"title":"First","url":"https://watchhentai.net/videos/first/"}}`), nil
			case strings.Contains(u, "nonce=fresh2"):
				return httpResp(200, `{"2":{"title":"Refreshed","url":"https://watchhentai.net/videos/refreshed/"}}`), nil
			default:
				return httpResp(404, "bad nonce"), nil
			}
		}),
	}

	rt := extensions.NewRuntime(mockClient, "", nil)
	wh := builtin.NewWatchHentai()

	// Warm cached nonce ("stale1").
	res1, err := wh.Search(ctx, rt, extensions.SearchQuery{Query: "a"})
	if err != nil || len(res1) != 1 || res1[0].Title != "First" {
		t.Fatalf("initial search mismatch: res=%+v err=%v", res1, err)
	}

	// Simulate stale nonce error on search: switch transport so stale1 returns 403/400.
	mockClient.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		u := r.URL.String()
		switch {
		case u == "https://watchhentai.net":
			homeCalls++
			return httpResp(200, `<script>var x={"nonce":"fresh2"};</script>`), nil
		case strings.Contains(u, "nonce=stale1"):
			return httpResp(400, "invalid nonce"), nil
		case strings.Contains(u, "nonce=fresh2"):
			return httpResp(200, `{"2":{"title":"Refreshed","url":"https://watchhentai.net/videos/refreshed/"}}`), nil
		default:
			return httpResp(404, "unexpected"), nil
		}
	})

	res2, err := wh.Search(ctx, rt, extensions.SearchQuery{Query: "b"})
	if err != nil || len(res2) != 1 || res2[0].Title != "Refreshed" {
		t.Fatalf("nonce refresh search mismatch: res=%+v err=%v", res2, err)
	}
	if homeCalls != 2 {
		t.Fatalf("homeCalls = %d, want 2", homeCalls)
	}
}

func TestHentaiMamaExtractorDetails(t *testing.T) {
	ctx := context.Background()
	mockClient := &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			u := r.URL.String()
			switch {
			case u == "https://hentaimama.io/?s=overflow":
				return httpResp(200, `<article class="series-card"><a class="sc-poster" href="https://hentaimama.io/tvshows/overflow/"><img src="https://hentaimama.io/p.webp"></a><h3 class="sc-title"><a href="https://hentaimama.io/tvshows/overflow/">Overflow</a></h3><div class="sc-alt">Overflow Alt</div><span class="sc-tag">2020</span><span class="sc-tag">8 Episodes</span></article>`), nil
			case u == "https://hentaimama.io/tvshows/overflow/":
				return httpResp(200, `<a class="dt-se-item" href="https://hentaimama.io/episodes/overflow-episode-2/"><b class="dt-se-num">EP 2</b><b class="dt-se-title">Episode 2</b></a><a class="dt-se-item" href="https://hentaimama.io/episodes/overflow-episode-1/"><b class="dt-se-num">EP 1</b><b class="dt-se-title">Episode 1</b></a>`), nil
			case u == "https://hentaimama.io/episodes/overflow-episode-1/":
				return httpResp(200, `<ul class="dt-mi-tabs"><li><a href="#option-3">mi-1</a></li><li><a href="#option-2">mi-2</a></li></ul><div data-post="7360"></div>`), nil
			case u == "https://hentaimama.io/wp-admin/admin-ajax.php":
				return httpResp(200, `["<iframe src=\"https:\/\/hentaimama.io\/newjav.php?p=skip\"></iframe>","<iframe src=\"https:\/\/hentaimama.io\/?dt_embed=hls&#038;p=hls1&#038;ep=7360\"></iframe>","<iframe src=\"https:\/\/hentaimama.io\/?dt_embed=r2-mp4&#038;p=r21&#038;ep=7360\"></iframe>"]`), nil
			case u == "https://hentaimama.io/?dt_embed=r2-mp4&p=r21&ep=7360":
				return httpResp(200, `<script>jwplayer('p').setup({sources: [{"file":"https:\/\/gdvid.info\/ep1-1080p.mp4","label":"1080p","type":"mp4"}],tracks: [{file: "https:\/\/gdvid.info\/thumbnail.vtt",kind: "thumbnails"}]});</script>`), nil
			case u == "https://hentaimama.io/?dt_embed=hls&p=hls1&ep=7360":
				return httpResp(200, `<script>jwplayer('p').setup({sources: [{"file":"https:\/\/hentaidoge.org\/master.m3u8","type":"hls"}],tracks: [{file: "https:\/\/hentaidoge.org\/thumbnail.vtt",kind: "thumbnails"},{file: "https:\/\/hentaidoge.org\/en.vtt",kind: "captions",label: "English",srclang: "en"}]});</script>`), nil
			default:
				if r.Method == http.MethodHead && strings.HasSuffix(u, "/en.vtt") {
					return httpResp(200, ""), nil
				}
				return httpResp(404, "unexpected: "+u), nil
			}
		}),
	}

	rt := extensions.NewRuntime(mockClient, "", nil)
	eng := extensions.NewEngine(rt)
	hm := builtin.NewHentaiMama()

	matches, err := eng.Search(ctx, hm, extensions.SearchQuery{Query: "overflow"})
	if err != nil || len(matches) != 1 || matches[0].Year != 2020 || matches[0].Episodes != 8 {
		t.Fatalf("HentaiMama Search mismatch: matches=%+v err=%v", matches, err)
	}
	eps, err := eng.Episodes(ctx, hm, matches[0].ID)
	if err != nil || len(eps) != 2 || eps[0].Number != "1" || eps[1].Number != "2" {
		t.Fatalf("HentaiMama Episodes sorting mismatch: eps=%+v err=%v", eps, err)
	}
	srcs, err := eng.Streams(ctx, hm, matches[0].ID, "1", "sub")
	if err != nil || len(srcs) != 2 {
		t.Fatalf("HentaiMama Streams mismatch: srcs=%+v err=%v", srcs, err)
	}
	if srcs[0].Server != "HentaiMama HLS" || srcs[0].Format != "hls" || len(srcs[0].Subtitles) != 1 || srcs[0].Subtitles[0].URL != "https://hentaidoge.org/en.vtt" {
		t.Fatalf("expected HentaiMama HLS with English VTT and no thumbnail.vtt, got %+v", srcs[0])
	}
	if srcs[1].Server != "HentaiMama R2" || srcs[1].Quality != "1080p" || len(srcs[1].Subtitles) != 0 {
		t.Fatalf("expected HentaiMama R2 1080p without thumbnail.vtt, got %+v", srcs[1])
	}
}

func TestBuiltinSFWExtensionsEndToEnd(t *testing.T) {
	ctx := context.Background()
	mockClient := &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			u := r.URL.String()
			switch {
			// UniqueStream (multi-season + sub/dub)
			case u == "https://anime.uniquestream.net/api/v1/search?query=frieren":
				return httpResp(200, `{"series":[{"content_id":"ser1","title":"Frieren: Beyond Journey's End","image":"https://media.uniquestream.net/p.webp","subbed":true,"dubbed":true}]}`), nil
			case u == "https://anime.uniquestream.net/api/v1/series/ser1":
				return httpResp(200, `{"content_id":"ser1","title":"Frieren: Beyond Journey's End","seasons":[{"content_id":"sea1","title":"Season 1","season_number":1,"episode_count":28,"mal_id":"52991"},{"content_id":"sea2","title":"Season 2","season_number":2,"episode_count":10,"mal_id":"59978"}]}`), nil
			case strings.HasPrefix(u, "https://anime.uniquestream.net/api/v1/season/sea1/episodes"):
				return httpResp(200, `[{"content_id":"ep1","title":"The Journey's End","episode":"1","episode_number":1.0,"duration_ms":1440000,"is_clip":false},{"content_id":"clip0","title":"PV","episode":"0","episode_number":0,"is_clip":true}]`), nil
			case u == "https://anime.uniquestream.net/api/v1/episode/ep1/media/hls/ja-JP":
				return httpResp(200, `{"hls":{"locale":"ja-JP","playlist":"https://get4.mediacache.cc/ja/master.m3u8","subtitles":[{"language":"en-US","url":"https://media.uniquestream.net/en.vtt","mimeType":"text/vtt"}]}}`), nil
			case u == "https://anime.uniquestream.net/api/v1/episode/ep1/media/hls/en-US":
				return httpResp(200, `{"hls":{"locale":"en-US","playlist":"https://get4.mediacache.cc/en/master.m3u8","subtitles":[]}}`), nil

			// KickAssAnime (search + episodes + sub/dub + escaped krussdomi player)
			case u == "https://kaa.lt/api/search":
				return httpResp(200, `[{"slug":"frieren-slug","title":"Sousou no Frieren","title_en":"Frieren: Beyond Journey's End","type":"tv","year":2023,"poster":{"hq":"frieren-hq"}}]`), nil
			case strings.HasPrefix(u, "https://kaa.lt/api/show/frieren-slug/episodes") && strings.Contains(u, "lang=ja-JP"):
				return httpResp(200, `{"current_page":1,"pages":[{"number":1}],"result":[{"slug":"sub123","title":"The Journey's End","duration_ms":1440000,"episode_number":1,"episode_string":"1"}]}`), nil
			case strings.HasPrefix(u, "https://kaa.lt/api/show/frieren-slug/episodes") && strings.Contains(u, "lang=en-US"):
				return httpResp(200, `{"current_page":1,"pages":[{"number":1}],"result":[{"slug":"dub456","title":"The Journey's End","duration_ms":1440000,"episode_number":1,"episode_string":"1"}]}`), nil
			case u == "https://kaa.lt/api/show/frieren-slug/episode/ep-1-sub123":
				return httpResp(200, `{"servers":[{"name":"VidStreaming","shortName":"Vid","src":"https://krussdomi.com/cat-player/player?id=sub123&source=vidstream"},{"name":"BirdStream","shortName":"Bird","src":"https://krussdomi.com/cat-player/player?id=bird1&type=dash"}]}`), nil
			case u == "https://kaa.lt/api/show/frieren-slug/episode/ep-1-dub456":
				return httpResp(200, `{"servers":[{"name":"VidStreaming","shortName":"Vid","src":"https://krussdomi.com/cat-player/player?id=dub456&source=vidstream"}]}`), nil
			case u == "https://krussdomi.com/cat-player/player?id=sub123&source=vidstream":
				return httpResp(200, `<script>props="&quot;https://hls.krussdomi.com/manifest/sub123/master.m3u8&quot;],&quot;subtitles&quot;:[1,[[0,{&quot;language&quot;:[0,&quot;en&quot;],&quot;name&quot;:[0,&quot;English&quot;],&quot;src&quot;:[0,&quot;https://subst.krussdomi.com/sub123/en.vtt&quot;]}]]]";</script>`), nil
			case u == "https://krussdomi.com/cat-player/player?id=dub456&source=vidstream":
				return httpResp(200, `<script>props="&quot;https://hls.krussdomi.com/manifest/dub456/master.m3u8&quot;";</script>`), nil

			// AniZone (search + show + episode JSON.parse + .ass subtitles)
			case u == "https://anizone.to/anime?search=frieren":
				return httpResp(200, `<script>items: JSON.parse('[{\u0022slug\u0022:\u0022az1\u0022,\u0022cover\u0022:\u0022https:\\\/\\\/anizone.to\\\/c.jpg\u0022,\u0022main_title\u0022:\u0022Sousou no Frieren\u0022,\u0022title_list\u0022:{\u00221\u0022:\u0022Frieren: Beyond Journey`+"`"+`s End\u0022,\u00228\u0022:\u0022\\u846c\\u9001\u0022}}]')</script>`), nil
			case u == "https://anizone.to/anime/az1":
				return httpResp(200, `<script>items: JSON.parse('[{\u0022slug\u0022:\u00221\u0022,\u0022title_list\u0022:{\u00221\u0022:\u0022The Journey\u0027s End\u0022}}]')</script>`), nil
			case u == "https://anizone.to/anime/az1/1":
				return httpResp(200, `<div x-data="vidstackPlayer(JSON.parse('{\u0022src\u0022:\u0022https:\\\/\\\/seiryuu.vid-cdn.xyz\\\/v1\\\/master.m3u8\u0022,\u0022subtitles\u0022:[{\u0022title\u0022:\u0022English\u0022,\u0022format\u0022:\u0022ass\u0022,\u0022language\u0022:\u0022en\u0022,\u0022forced\u0022:\u0022no\u0022,\u0022file\u0022:\u0022https:\\\/\\\/seiryuu.vid-cdn.xyz\\\/v1\\\/en.ass\u0022}]}'))"></div>`), nil

			default:
				return httpResp(404, "unexpected: "+u), nil
			}
		}),
	}

	rt := extensions.NewRuntime(mockClient, "", nil)
	eng := extensions.NewEngine(rt)
	for _, ext := range []extensions.StreamingExtension{
		builtin.NewUniqueStream(),
		builtin.NewKickAssAnime(),
		builtin.NewAniZone(),
	} {
		if err := eng.RegisterExtension(ext); err != nil {
			t.Fatalf("RegisterExtension(%s): %v", ext.Manifest().ID, err)
		}
	}

	provs := eng.Providers()
	if len(provs) != 3 {
		t.Fatalf("expected 3 SFW providers, got %d", len(provs))
	}
	for _, p := range provs {
		if p.Adult() {
			t.Fatalf("expected %s to report Adult()=false", p.ID())
		}
	}

	// UniqueStream multi-season check
	usMatches, err := eng.Search(ctx, builtin.NewUniqueStream(), extensions.SearchQuery{Query: "frieren"})
	if err != nil || len(usMatches) != 2 || usMatches[0].ID != "ser1~sea1" || usMatches[1].ID != "ser1~sea2" || usMatches[1].MALID != "59978" {
		t.Fatalf("UniqueStream multi-season mismatch: matches=%+v err=%v", usMatches, err)
	}
	usEps, err := eng.Episodes(ctx, builtin.NewUniqueStream(), "ser1~sea1")
	if err != nil || len(usEps) != 1 || usEps[0].Number != "1" {
		t.Fatalf("UniqueStream episodes mismatch: eps=%+v err=%v", usEps, err)
	}
	usSub, err := eng.Streams(ctx, builtin.NewUniqueStream(), "ser1~sea1", "1", "sub")
	if err != nil || len(usSub) != 1 || usSub[0].URL != "https://get4.mediacache.cc/ja/master.m3u8" || len(usSub[0].Subtitles) != 1 {
		t.Fatalf("UniqueStream sub mismatch: srcs=%+v err=%v", usSub, err)
	}
	usDub, err := eng.Streams(ctx, builtin.NewUniqueStream(), "ser1~sea1", "1", "dub")
	if err != nil || len(usDub) != 1 || usDub[0].URL != "https://get4.mediacache.cc/en/master.m3u8" {
		t.Fatalf("UniqueStream dub mismatch: srcs=%+v err=%v", usDub, err)
	}

	// KickAssAnime sub + dub
	kaa := builtin.NewKickAssAnime()
	kaaMatches, err := eng.Search(ctx, kaa, extensions.SearchQuery{Query: "frieren"})
	if err != nil || len(kaaMatches) != 1 || kaaMatches[0].ID != "frieren-slug" {
		t.Fatalf("KickAssAnime search mismatch: matches=%+v err=%v", kaaMatches, err)
	}
	kaaEps, err := eng.Episodes(ctx, kaa, "frieren-slug")
	if err != nil || len(kaaEps) != 1 || kaaEps[0].ID != "sub123" {
		t.Fatalf("KickAssAnime episodes mismatch: eps=%+v err=%v", kaaEps, err)
	}
	kaaSub, err := eng.Streams(ctx, kaa, "frieren-slug", "1", "sub")
	if err != nil || len(kaaSub) != 1 || kaaSub[0].URL != "https://hls.krussdomi.com/manifest/sub123/master.m3u8" || len(kaaSub[0].Subtitles) != 1 {
		t.Fatalf("KickAssAnime sub mismatch: srcs=%+v err=%v", kaaSub, err)
	}
	kaaDub, err := eng.Streams(ctx, kaa, "frieren-slug", "1", "dub")
	if err != nil || len(kaaDub) != 1 || kaaDub[0].URL != "https://hls.krussdomi.com/manifest/dub456/master.m3u8" {
		t.Fatalf("KickAssAnime dub mismatch: srcs=%+v err=%v", kaaDub, err)
	}

	// AniZone JSON.parse + .ass subtitles + dub empty
	az := builtin.NewAniZone()
	azMatches, err := eng.Search(ctx, az, extensions.SearchQuery{Query: "frieren"})
	if err != nil || len(azMatches) != 1 || azMatches[0].ID != "az1" {
		t.Fatalf("AniZone search mismatch: matches=%+v err=%v", azMatches, err)
	}
	azEps, err := eng.Episodes(ctx, az, "az1")
	if err != nil || len(azEps) != 1 || azEps[0].Number != "1" {
		t.Fatalf("AniZone episodes mismatch: eps=%+v err=%v", azEps, err)
	}
	azSub, err := eng.Streams(ctx, az, "az1", "1", "sub")
	if err != nil || len(azSub) != 1 || azSub[0].URL != "https://seiryuu.vid-cdn.xyz/v1/master.m3u8" || len(azSub[0].Subtitles) != 1 || azSub[0].Subtitles[0].Format != "ass" {
		t.Fatalf("AniZone sub mismatch: srcs=%+v err=%v", azSub, err)
	}
}

func TestValidateAllowedHostAndUnpackBounds(t *testing.T) {
	t.Parallel()

	if err := extensions.ValidateAllowedHost("https://sub.oppai.stream/watch/1", "oppai.stream"); err != nil {
		t.Fatalf("expected subdomain allowed, got %v", err)
	}
	for _, bad := range []string{
		"https://evil-oppai.stream/watch/1",
		"http://127.0.0.1/watch/1",
		"https://oppai.stream.evil.com/watch/1",
		"ftp://oppai.stream/file",
	} {
		if err := extensions.ValidateAllowedHost(bad, "oppai.stream"); err == nil {
			t.Fatalf("expected ValidateAllowedHost(%q) error", bad)
		}
	}

	// UnpackDeanEdwards must cap huge count values without panicking and preserve '+' characters.
	packed := `eval(function(p,a,c,k,e,d){return p}('0+1',10,99999999,'alpha|beta'.split('|'),0,{}))`
	out, ok := extensions.UnpackDeanEdwards(packed)
	if !ok || out != "alpha+beta" {
		t.Fatalf("UnpackDeanEdwards = (%q, %v), want (%q, true)", out, ok, "alpha+beta")
	}
}
