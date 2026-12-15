// SPDX-FileCopyrightText: 2026 ani-web contributors
// SPDX-License-Identifier: GPL-3.0-or-later

// Package builtin registers all native Go streaming extensions compiled into ani-web.
package builtin

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"html"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Cat-Ling/ani-web/internal/extensions"
)

func init() {
	extensions.Register(func() extensions.StreamingExtension { return NewWatchHentai() })
}

const (
	watchHentaiBase     = "https://watchhentai.net"
	watchHentaiNonceTTL = 6 * time.Hour
)

var (
	whNonceRe          = regexp.MustCompile(`"nonce":"([^"]+)"`)
	whEpBlockRe        = regexp.MustCompile(`(?is)<li[^>]*>.*?</li>`)
	whMarkNumRe        = regexp.MustCompile(`(?i)\bmark-(\d+)\b`)
	whCardAnchorRe     = regexp.MustCompile(`(?is)<a[^>]+class=["'][^"']*tv-ep-card-link[^"']*["'][^>]*>`)
	whHrefAttrRe       = regexp.MustCompile(`(?i)\bhref=["']([^"']+)["']`)
	whTitleAttrAttrRe  = regexp.MustCompile(`(?i)\btitle=["']([^"']+)["']`)
	whEpSpanTitleRe    = regexp.MustCompile(`(?is)<span[^>]+class=["'][^"']*eptitle[^"']*["'][^>]*>(.*?)</span>`)
	whURLSlugEpRe      = regexp.MustCompile(`(?i)episode-(\d+)`)
	whNumerandoRe      = regexp.MustCompile(`(?is)class=["'][^"']*numerando[^"']*["'][^>]*>(.*?)<`)
	whEpTitleRe        = regexp.MustCompile(`(?is)class=["'][^"']*episodiotitle[^"']*["'][^>]*>.*?<a[^>]+href=["']([^"']+)["'][^>]*>(.*?)</a>`)
	whDigitsRe         = regexp.MustCompile(`\d+`)
	whIframeRe         = regexp.MustCompile(`(?is)<iframe[^>]+id=["']search_iframe["'][^>]*>`)
	whPrimaryPlayerRe  = regexp.MustCompile(`(?i)\bdata-primary-player-url=["']([^"']+)["']`)
	whAltPlayerRe      = regexp.MustCompile(`(?i)\bdata-alternate-player-url=["']([^"']+)["']`)
	whJwSourcesRe      = regexp.MustCompile(`(?s)\bvar\s+whJwSources\s*=\s*(\[[^\n;]+\])`)
	whContentURLRe     = regexp.MustCompile(`"contentUrl"\s*:\s*"(https?:[^"]+)"`)
	whDataSrcRe        = regexp.MustCompile(`(?i)data-litespeed-src=["']([^"']+)["']`)
	whSrcRe            = regexp.MustCompile(`(?i)\bsrc=["']([^"']+)["']`)
)

// WatchHentai implements native streaming extraction for watchhentai.net.
type WatchHentai struct {
	mu      sync.Mutex
	nonce   string
	nonceAt time.Time
}

// NewWatchHentai creates a WatchHentai extension instance.
func NewWatchHentai() *WatchHentai {
	return &WatchHentai{}
}

func (w *WatchHentai) Manifest() extensions.Manifest {
	return extensions.Manifest{
		ID:           "watchhentai",
		Name:         "WatchHentai",
		Version:      "1.0.2",
		Kind:         extensions.KindStreaming,
		Language:     "en",
		Rating:       extensions.RatingAdult,
		Priority:     10,
		BaseURL:      watchHentaiBase,
		Capabilities: []extensions.Capability{extensions.CapSearch, extensions.CapEpisodes, extensions.CapStreams, extensions.CapHLS, extensions.CapDirectMP4},
		Servers:      []string{"WatchHentai"},
		SupportsDub:  false,
	}
}

func (w *WatchHentai) getNonce(ctx context.Context, rt *extensions.Runtime) (string, bool, error) {
	w.mu.Lock()
	cached := w.nonce
	fresh := cached != "" && time.Since(w.nonceAt) < watchHentaiNonceTTL
	w.mu.Unlock()
	if fresh {
		return cached, true, nil
	}
	page, err := rt.FetchText(ctx, watchHentaiBase, nil)
	if err != nil {
		return "", false, err
	}
	m := whNonceRe.FindStringSubmatch(page)
	if len(m) != 2 {
		return "", false, nil
	}
	w.mu.Lock()
	w.nonce = m[1]
	w.nonceAt = time.Now()
	w.mu.Unlock()
	return m[1], false, nil
}

func (w *WatchHentai) invalidateNonce() {
	w.mu.Lock()
	w.nonce = ""
	w.nonceAt = time.Time{}
	w.mu.Unlock()
}

func (w *WatchHentai) Search(ctx context.Context, rt *extensions.Runtime, q extensions.SearchQuery) ([]extensions.MediaMatch, error) {
	var rawMap map[string]struct {
		Title string `json:"title"`
		URL   string `json:"url"`
	}
	for attempt := 0; attempt < 2; attempt++ {
		nonce, fromCache, err := w.getNonce(ctx, rt)
		if err != nil {
			return nil, err
		}
		searchURL := watchHentaiBase + "/wp-json/dooplay/search/?keyword=" + url.QueryEscape(q.Query) + "&nonce=" + url.QueryEscape(nonce)
		rawBody, err := rt.FetchText(ctx, searchURL, map[string]string{"Referer": watchHentaiBase + "/"})
		if err != nil {
			if fromCache && attempt == 0 {
				w.invalidateNonce()
				continue
			}
			return nil, err
		}
		if err := json.Unmarshal([]byte(rawBody), &rawMap); err != nil {
			if fromCache && attempt == 0 {
				w.invalidateNonce()
				continue
			}
			return nil, nil
		}
		break
	}
	out := make([]extensions.MediaMatch, 0, len(rawMap))
	for _, item := range rawMap {
		title := html.UnescapeString(strings.TrimSpace(item.Title))
		showURL := strings.TrimSpace(item.URL)
		if title == "" || showURL == "" {
			continue
		}
		out = append(out, extensions.MediaMatch{
			ID:           showURL,
			Title:        title,
			URL:          showURL,
			SubAvailable: true,
			Adult:        true,
		})
	}
	return out, nil
}

func (w *WatchHentai) Episodes(ctx context.Context, rt *extensions.Runtime, showID string) ([]extensions.Episode, error) {
	if err := extensions.ValidateAllowedHost(showID, "watchhentai.net"); err != nil {
		return nil, err
	}
	page, err := rt.FetchText(ctx, showID, map[string]string{"Referer": watchHentaiBase + "/"})
	if err != nil {
		return nil, err
	}
	blocks := whEpBlockRe.FindAllString(page, -1)

	// Primary parser: current WatchHentai tv-ep-card-link <li> layout.
	out := make([]extensions.Episode, 0, len(blocks))
	seenURL := make(map[string]struct{}, len(blocks))
	for _, blk := range blocks {
		anchorTag := whCardAnchorRe.FindString(blk)
		if anchorTag == "" {
			continue
		}
		hm := whHrefAttrRe.FindStringSubmatch(anchorTag)
		if len(hm) != 2 {
			continue
		}
		epURL := extensions.ResolveURL(watchHentaiBase, html.UnescapeString(hm[1]))
		if epURL == "" {
			continue
		}
		if _, dup := seenURL[epURL]; dup {
			continue
		}
		seenURL[epURL] = struct{}{}

		epTitle := ""
		if sm := whEpSpanTitleRe.FindStringSubmatch(blk); len(sm) == 2 {
			epTitle = extensions.StripHTML(sm[1])
		}
		if epTitle == "" {
			if tm := whTitleAttrAttrRe.FindStringSubmatch(anchorTag); len(tm) == 2 {
				epTitle = strings.TrimSpace(strings.TrimSuffix(html.UnescapeString(tm[1]), "Watch Hentai"))
			}
		}

		num := parseWatchHentaiEpNum(blk, epTitle, epURL, len(out)+1)
		numStr := strconv.Itoa(num)
		if epTitle == "" {
			epTitle = "Episode " + numStr
		}
		out = append(out, extensions.Episode{
			ID:        epURL,
			Number:    numStr,
			SortOrder: float64(num),
			Title:     epTitle,
			URL:       epURL,
		})
	}
	if len(out) > 0 {
		return out, nil
	}

	// Legacy DooPlay fallback.
	for i, blk := range blocks {
		tm := whEpTitleRe.FindStringSubmatch(blk)
		if len(tm) != 3 {
			continue
		}
		epURL := extensions.ResolveURL(watchHentaiBase, tm[1])
		epTitle := extensions.StripHTML(tm[2])
		num := i + 1
		if nm := whNumerandoRe.FindStringSubmatch(blk); len(nm) == 2 {
			nums := whDigitsRe.FindAllString(extensions.StripHTML(nm[1]), -1)
			if len(nums) > 0 {
				if parsed, convErr := strconv.Atoi(nums[len(nums)-1]); convErr == nil && parsed > 0 {
					num = parsed
				}
			}
		}
		numStr := strconv.Itoa(num)
		if epTitle == "" {
			epTitle = "Episode " + numStr
		}
		out = append(out, extensions.Episode{
			ID:        epURL,
			Number:    numStr,
			SortOrder: float64(num),
			Title:     epTitle,
			URL:       epURL,
		})
	}
	return out, nil
}

func parseWatchHentaiEpNum(blk, epTitle, epURL string, fallback int) int {
	if m := whMarkNumRe.FindStringSubmatch(blk); len(m) == 2 {
		if n, err := strconv.Atoi(m[1]); err == nil && n > 0 {
			return n
		}
	}
	if m := whURLSlugEpRe.FindStringSubmatch(epURL); len(m) == 2 {
		if n, err := strconv.Atoi(m[1]); err == nil && n > 0 {
			return n
		}
	}
	if nums := whDigitsRe.FindAllString(epTitle, -1); len(nums) > 0 {
		if n, err := strconv.Atoi(nums[0]); err == nil && n > 0 {
			return n
		}
	}
	return fallback
}

type whCand struct {
	url     string
	quality string
}

func (w *WatchHentai) Streams(ctx context.Context, rt *extensions.Runtime, _ string, ep extensions.Episode, mode string) ([]extensions.VideoSource, error) {
	if err := extensions.ValidateAllowedHost(ep.URL, "watchhentai.net"); err != nil {
		return nil, err
	}
	page, err := rt.FetchText(ctx, ep.URL, map[string]string{"Referer": watchHentaiBase + "/"})
	if err != nil {
		return nil, err
	}
	iframeTag := whIframeRe.FindString(page)
	if iframeTag == "" {
		return nil, nil
	}

	var cands []whCand
	var playerURLs []string
	if m := whPrimaryPlayerRe.FindStringSubmatch(iframeTag); len(m) == 2 {
		playerURLs = append(playerURLs, extensions.ResolveURL(ep.URL, html.UnescapeString(m[1])))
	}
	if m := whAltPlayerRe.FindStringSubmatch(iframeTag); len(m) == 2 {
		playerURLs = append(playerURLs, extensions.ResolveURL(ep.URL, html.UnescapeString(m[1])))
	}
	for _, pURL := range playerURLs {
		if pURL == "" {
			continue
		}
		playerPage, pErr := rt.FetchText(ctx, pURL, map[string]string{"Referer": ep.URL})
		if pErr != nil {
			continue
		}
		if extracted := extractWatchHentaiPlayerCands(playerPage); len(extracted) > 0 {
			cands = extracted
			break
		}
	}

	// Legacy iframe ?source=...&quality=... fallback.
	if len(cands) == 0 {
		cands = extractWatchHentaiLegacyCands(iframeTag, ep.URL)
	}
	if len(cands) == 0 {
		return nil, nil
	}

	headers := map[string]string{"Referer": watchHentaiBase + "/"}
	headCtx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()

	okFlags := make([]bool, len(cands))
	var wg sync.WaitGroup
	for i, c := range cands {
		wg.Add(1)
		go func(idx int, target string) {
			defer wg.Done()
			okFlags[idx] = rt.HeadOK(headCtx, target, headers)
		}(i, c.url)
	}
	wg.Wait()

	out := make([]extensions.VideoSource, 0, len(cands))
	for i, c := range cands {
		if !okFlags[i] {
			continue
		}
		out = append(out, buildWatchHentaiSource(c.url, c.quality, mode, headers))
	}
	if len(out) == 0 {
		for _, c := range cands {
			out = append(out, buildWatchHentaiSource(c.url, c.quality, mode, headers))
		}
	}
	return out, nil
}

func buildWatchHentaiSource(rawURL, quality, mode string, headers map[string]string) extensions.VideoSource {
	fmtType := "mp4"
	if strings.Contains(strings.ToLower(rawURL), ".m3u8") {
		fmtType = "hls"
	}
	if strings.TrimSpace(quality) == "" {
		quality = "Auto"
	}
	return extensions.VideoSource{
		URL:     rawURL,
		Quality: quality,
		Server:  "WatchHentai",
		Format:  fmtType,
		Track:   mode,
		Headers: headers,
	}
}

func extractWatchHentaiPlayerCands(playerPage string) []whCand {
	var cands []whCand
	if sm := whJwSourcesRe.FindStringSubmatch(playerPage); len(sm) == 2 {
		var items []struct {
			File  string `json:"file"`
			Label string `json:"label"`
			Type  string `json:"type"`
		}
		if json.Unmarshal([]byte(sm[1]), &items) == nil {
			for _, it := range items {
				dec := decodeWatchHentaiMediaURL(it.File)
				if strings.HasPrefix(strings.ToLower(dec), "http") {
					q := strings.TrimSpace(it.Label)
					if q == "" {
						q = "Auto"
					}
					cands = append(cands, whCand{url: dec, quality: q})
				}
			}
		}
	}
	if len(cands) == 0 {
		if cm := whContentURLRe.FindStringSubmatch(playerPage); len(cm) == 2 {
			u := strings.ReplaceAll(strings.TrimSpace(cm[1]), `\/`, "/")
			if strings.HasPrefix(strings.ToLower(u), "http") {
				cands = append(cands, whCand{url: u, quality: "Auto"})
			}
		}
	}
	return cands
}

func extractWatchHentaiLegacyCands(iframeTag, epURL string) []whCand {
	iframeSrc := ""
	if m := whDataSrcRe.FindStringSubmatch(iframeTag); len(m) == 2 {
		iframeSrc = m[1]
	} else if m := whSrcRe.FindStringSubmatch(iframeTag); len(m) == 2 {
		iframeSrc = m[1]
	}
	if iframeSrc == "" || iframeSrc == "about:blank" {
		return nil
	}
	parsed, err := url.Parse(extensions.ResolveURL(epURL, html.UnescapeString(iframeSrc)))
	if err != nil {
		return nil
	}
	qp := parsed.Query()
	rawSource := strings.TrimSpace(qp.Get("source"))
	if rawSource == "" {
		return nil
	}
	baseVideoURL := rawSource
	if !strings.HasPrefix(strings.ToLower(rawSource), "http") {
		if dec, decErr := extensions.DecodeBase64Flexible(rawSource); decErr == nil && dec != "" {
			baseVideoURL = dec
		}
	}
	baseVideoURL = strings.TrimSpace(baseVideoURL)
	if !strings.HasPrefix(strings.ToLower(baseVideoURL), "http") {
		return nil
	}
	var cands []whCand
	if rawQuals := strings.TrimSpace(qp.Get("quality")); rawQuals != "" {
		for _, q := range strings.Split(rawQuals, ",") {
			q = strings.TrimSpace(q)
			if q == "" {
				continue
			}
			cands = append(cands, whCand{url: watchHentaiQualityURL(baseVideoURL, q), quality: q})
		}
	}
	return append(cands, whCand{url: baseVideoURL, quality: "Auto"})
}

// decodeWatchHentaiMediaURL decodes the obfuscated whJwSources file token:
// base64url -> XOR with (13 + i%17) -> reverse bytes -> base64 decode.
func decodeWatchHentaiMediaURL(encoded string) string {
	s := strings.TrimSpace(encoded)
	if s == "" {
		return ""
	}
	if strings.HasPrefix(strings.ToLower(s), "http") {
		return s
	}
	s = strings.NewReplacer("-", "+", "_", "/").Replace(s)
	if mod := len(s) % 4; mod != 0 {
		s += strings.Repeat("=", 4-mod)
	}
	raw, err := base64.StdEncoding.DecodeString(s)
	if err != nil || len(raw) == 0 {
		return ""
	}
	xored := make([]byte, len(raw))
	for i, b := range raw {
		xored[len(raw)-1-i] = b ^ byte((13+i%17)&0xff)
	}
	dec, err := extensions.DecodeBase64Flexible(string(xored))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(dec)
}

func watchHentaiQualityURL(baseURL, q string) string {
	if q == "default" || strings.Contains(strings.ToLower(baseURL), ".m3u8") {
		return baseURL
	}
	dot := strings.LastIndex(baseURL, ".")
	if dot <= strings.LastIndex(baseURL, "/") {
		return baseURL
	}
	return baseURL[:dot] + "_" + q + baseURL[dot:]
}
