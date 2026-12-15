// SPDX-FileCopyrightText: 2026 ani-web contributors
// SPDX-License-Identifier: GPL-3.0-or-later

package builtin

import (
	"context"
	"encoding/json"
	"fmt"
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
	extensions.Register(func() extensions.StreamingExtension { return NewOppaiStream() })
}

const oppaiBase = "https://oppai.stream"

var (
	oppaiSearchAnchorRe = regexp.MustCompile(`(?is)<a\b[^>]*\bclass=["'][^"']*\bepisode\b[^"']*["'][^>]*>[\s\S]*?</a>`)
	oppaiHrefRe         = regexp.MustCompile(`(?i)\bhref=["']([^"']+)["']`)
	oppaiSrcAttrRe      = regexp.MustCompile(`(?i)\bsrc=["']([^"']+)["']`)
	oppaiEpIDAttrRe     = regexp.MustCompile(`(?i)\bepid=["'](\d+)["']`)
	oppaiCoverImgRe     = regexp.MustCompile(`(?is)<img\b[^>]*class=["'][^"']*\bcover\b[^"']*["'][^>]*>`)
	oppaiCardTitleRe    = regexp.MustCompile(`(?is)class=["'][^"']*episode-title[^"']*["'][^>]*>(.*?)</`)
	oppaiCardEpNumRe    = regexp.MustCompile(`(?is)class=["'][^"']*episode-number[^"']*["'][^>]*>(.*?)</`)
	oppaiTrailEpRe      = regexp.MustCompile(`-(\d+)(?:/from/[^"']*)?$`)
	oppaiOtherLoadedRe  = regexp.MustCompile(`(?is)id=["']other-episodes-loaded["'][\s\S]*$`)
	oppaiMoreSecRe      = regexp.MustCompile(`(?is)class=["'][^"']*more-same-eps[^"']*["'][\s\S]*$`)
	oppaiTitleEpRe      = regexp.MustCompile(`(?is)class=["'][^"']*title-ep[^"']*["'][^>]*>(.*?)</`)
	oppaiEpNumRe        = regexp.MustCompile(`(?is)<h5[^>]*>.*?class=["'][^"']*\bep\b[^"']*["'][^>]*>(.*?)<`)
	oppaiEpTitleRe      = regexp.MustCompile(`(?is)<h5[^>]*>.*?class=["'][^"']*\btitle\b[^"']*["'][^>]*>(.*?)<`)

	oppaiVarStrRe       = func(name string) *regexp.Regexp { return regexp.MustCompile(`\bvar\s+` + name + `\s*=\s*"([^"]*)"`) }
	oppaiFolderRe       = oppaiVarStrRe("folder")
	oppaiStorageBaseRe  = oppaiVarStrRe("storageBase")
	oppaiVarEpRe        = oppaiVarStrRe("ep")
	oppaiVarResRe       = oppaiVarStrRe("res")
	oppaiLockedResRe    = oppaiVarStrRe("lockedRes")
	oppaiLayoutRe       = regexp.MustCompile(`\bvar\s+layout\s*=\s*(\d+)`)
	oppaiResListRe      = regexp.MustCompile(`\bvar\s+resList\s*=\s*(\[[^\]]*\])`)
	oppaiContentURLRe   = regexp.MustCompile(`"contentUrl"\s*:\s*"(https?:[^"]+)"`)

	oppaiScriptRe   = regexp.MustCompile(`(?is)<script[^>]*>([\s\S]*?)</script>`)
	oppaiM3U8Re     = regexp.MustCompile(`https?://[^\s'"<>]+\.m3u8(?:[^\s'"<>]*)`)
	oppaiMP4Re      = regexp.MustCompile(`https?://[^\s'"<>]+\.mp4(?:[^\s'"<>]*)`)
	oppaiTrackRe    = regexp.MustCompile(`(?is)<track[^>]*src=["']([^"']+\.vtt(?:\?[^"']*)?)["'][^>]*>`)
	oppaiVTTRe      = regexp.MustCompile(`https?://[^\s'"<>]+\.vtt(?:\?[^\s'"<>]*)?`)
	oppaiLangAttrRe = regexp.MustCompile(`(?i)(?:label|srclang)=["']?([a-zA-Z\-]{2,})["']?`)
	oppaiResPathRe  = regexp.MustCompile(`/(\d{3,4}p?|4[kK])/`)
)

var oppaiLangNames = map[string]string{
	"en": "English", "eng": "English",
	"es": "Spanish", "spa": "Spanish",
	"fr": "French", "it": "Italian",
	"ja": "Japanese", "jp": "Japanese",
	"de": "German", "pt": "Portuguese",
}

// OppaiStream implements native streaming extraction for oppai.stream.
type OppaiStream struct{}

// NewOppaiStream creates an OppaiStream extension instance.
func NewOppaiStream() *OppaiStream {
	return &OppaiStream{}
}

func (o *OppaiStream) Manifest() extensions.Manifest {
	return extensions.Manifest{
		ID:           "oppai-stream",
		Name:         "Oppai Stream",
		Version:      "1.1.0",
		Kind:         extensions.KindStreaming,
		Language:     "en",
		Rating:       extensions.RatingAdult,
		Priority:     20,
		BaseURL:      oppaiBase,
		Capabilities: []extensions.Capability{extensions.CapSearch, extensions.CapEpisodes, extensions.CapStreams, extensions.CapSubtitles, extensions.CapHLS, extensions.CapDirectMP4},
		Servers:      []string{"oppai.stream"},
		SupportsDub:  false,
	}
}

func (o *OppaiStream) Search(ctx context.Context, rt *extensions.Runtime, q extensions.SearchQuery) ([]extensions.MediaMatch, error) {
	query := strings.TrimSpace(q.Query)
	for attempt := 0; attempt < 3 && query != ""; attempt++ {
		form := url.Values{
			"text":              {query},
			"tags":              {""},
			"blacklist":         {""},
			"studios":           {""},
			"order":             {"recent"},
			"limit":             {"35"},
			"page":              {"1"},
			"classes":           {"smaller-episode-gap"},
			"character_filters": {"[]"},
		}
		page, err := rt.PostFormText(ctx, oppaiBase+"/api/search.php", form, map[string]string{
			"Referer":          oppaiBase + "/search",
			"Origin":           oppaiBase,
			"X-Requested-With": "XMLHttpRequest",
		})
		if err == nil {
			if matches := parseOppaiSearchCards(page); len(matches) > 0 {
				return matches, nil
			}
		}

		parts := strings.Fields(query)
		if len(parts) <= 1 {
			if err != nil {
				return nil, err
			}
			break
		}
		query = strings.Join(parts[:len(parts)-1], " ")
	}
	return nil, nil
}

func parseOppaiSearchCards(page string) []extensions.MediaMatch {
	cards := oppaiSearchAnchorRe.FindAllString(page, -1)
	type picked struct {
		match extensions.MediaMatch
		epNum int
	}
	bySeries := make(map[string]picked, len(cards))
	order := make([]string, 0, len(cards))

	for _, c := range cards {
		hm := oppaiHrefRe.FindStringSubmatch(c)
		tm := oppaiCardTitleRe.FindStringSubmatch(c)
		if len(hm) != 2 || len(tm) != 2 {
			continue
		}
		title := extensions.StripHTML(tm[1])
		showURL := stripOppaiFromPath(extensions.ResolveURL(oppaiBase, html.UnescapeString(hm[1])))
		if title == "" || showURL == "" {
			continue
		}
		poster := ""
		if im := oppaiCoverImgRe.FindString(c); im != "" {
			if sm := oppaiSrcAttrRe.FindStringSubmatch(im); len(sm) == 2 {
				poster = extensions.ResolveURL(oppaiBase, html.UnescapeString(sm[1]))
			}
		}
		epNum := parseOppaiEpNum(c, showURL, 9999)
		key := strings.ToLower(strings.TrimSpace(title))
		if prev, exists := bySeries[key]; exists {
			if epNum < prev.epNum {
				bySeries[key] = picked{
					match: extensions.MediaMatch{
						ID:           showURL,
						Title:        title,
						URL:          showURL,
						PosterURL:    poster,
						SubAvailable: true,
						Adult:        true,
					},
					epNum: epNum,
				}
			}
			continue
		}
		order = append(order, key)
		bySeries[key] = picked{
			match: extensions.MediaMatch{
				ID:           showURL,
				Title:        title,
				URL:          showURL,
				PosterURL:    poster,
				SubAvailable: true,
				Adult:        true,
			},
			epNum: epNum,
		}
	}

	out := make([]extensions.MediaMatch, 0, len(order))
	for _, key := range order {
		out = append(out, bySeries[key].match)
	}
	return out
}

func (o *OppaiStream) Episodes(ctx context.Context, rt *extensions.Runtime, showID string) ([]extensions.Episode, error) {
	if err := extensions.ValidateAllowedHost(showID, "oppai.stream"); err != nil {
		return nil, err
	}
	page, err := rt.FetchText(ctx, showID, map[string]string{"Referer": oppaiBase + "/"})
	if err != nil {
		return nil, err
	}

	section := page
	if loc := oppaiOtherLoadedRe.FindStringIndex(page); loc != nil {
		section = page[loc[0]:]
	}

	anchors := oppaiSearchAnchorRe.FindAllString(section, -1)
	seen := make(map[string]struct{}, len(anchors)+1)
	out := make([]extensions.Episode, 0, len(anchors)+1)

	addEp := func(epURL string, num int, epTitle string) {
		epURL = stripOppaiFromPath(epURL)
		if epURL == "" || num <= 0 {
			return
		}
		numStr := strconv.Itoa(num)
		if _, dup := seen[numStr]; dup {
			return
		}
		seen[numStr] = struct{}{}
		epTitle = strings.TrimSpace(epTitle)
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

	for i, a := range anchors {
		hm := oppaiHrefRe.FindStringSubmatch(a)
		if len(hm) != 2 {
			continue
		}
		epURL := extensions.ResolveURL(oppaiBase, html.UnescapeString(hm[1]))
		num := parseOppaiEpNum(a, epURL, i+1)
		addEp(epURL, num, "Episode "+strconv.Itoa(num))
	}

	// Ensure current watch page episode itself is always included.
	curNum := parseOppaiPageEpNum(page, showID)
	addEp(showID, curNum, "Episode "+strconv.Itoa(curNum))

	if len(out) > 0 {
		return out, nil
	}

	// Legacy more-same-eps grid fallback.
	legacySec := page
	if loc := oppaiMoreSecRe.FindStringIndex(page); loc != nil {
		legacySec = page[loc[0]:]
	}
	for i, g := range splitOppaiGrids(legacySec) {
		hm := oppaiHrefRe.FindStringSubmatch(g)
		if len(hm) != 2 {
			continue
		}
		epURL := strings.ReplaceAll(extensions.ResolveURL(oppaiBase, html.UnescapeString(hm[1])), "&for=episode-more", "")
		num := i + 1
		if nm := oppaiEpNumRe.FindStringSubmatch(g); len(nm) == 2 {
			if parsed, convErr := strconv.Atoi(strings.TrimSpace(extensions.StripHTML(nm[1]))); convErr == nil && parsed > 0 {
				num = parsed
			}
		}
		epTitle := ""
		if tm := oppaiEpTitleRe.FindStringSubmatch(g); len(tm) == 2 {
			epTitle = extensions.StripHTML(tm[1])
		}
		if epTitle == "" {
			epTitle = "Episode " + strconv.Itoa(num)
		}
		addEp(epURL, num, epTitle)
	}
	if len(out) == 0 && len(anchors) == 0 {
		if tm := oppaiTitleEpRe.FindStringSubmatch(page); len(tm) == 2 {
			addEp(showID, 1, extensions.StripHTML(tm[1]))
		}
	}
	return out, nil
}

func (o *OppaiStream) Streams(ctx context.Context, rt *extensions.Runtime, _ string, ep extensions.Episode, mode string) ([]extensions.VideoSource, error) {
	if err := extensions.ValidateAllowedHost(ep.URL, "oppai.stream"); err != nil {
		return nil, err
	}
	page, err := rt.FetchText(ctx, ep.URL, map[string]string{"Referer": oppaiBase + "/"})
	if err != nil {
		return nil, err
	}

	subs := filterReachableSubs(ctx, rt, extractOppaiSubtitles(page, ep.URL), oppaiBase+"/")
	headers := map[string]string{"Referer": oppaiBase + "/"}

	if srcs := extractOppaiStructuredSources(ctx, rt, page, ep, mode, headers, subs); len(srcs) > 0 {
		return srcs, nil
	}

	// Fallback: inline script / Dean Edwards packed script regex scan.
	var unpackedBuf strings.Builder
	for _, m := range oppaiScriptRe.FindAllStringSubmatch(page, -1) {
		if len(m) == 2 && strings.Contains(m[1], "eval(function(p,a,c,k,e,d)") {
			if dec, ok := extensions.UnpackDeanEdwards(m[1]); ok {
				unpackedBuf.WriteString(dec)
				unpackedBuf.WriteByte('\n')
			}
		}
	}
	combined := page + "\n" + unpackedBuf.String()

	var sources []extensions.VideoSource
	for _, u := range oppaiM3U8Re.FindAllString(combined, -1) {
		sources = append(sources, extensions.VideoSource{
			URL:       html.UnescapeString(u),
			Quality:   oppaiQualityFromURL(u),
			Server:    "oppai.stream",
			Format:    "hls",
			Track:     mode,
			Headers:   headers,
			Subtitles: subs,
		})
	}
	for _, u := range oppaiMP4Re.FindAllString(combined, -1) {
		sources = append(sources, extensions.VideoSource{
			URL:       html.UnescapeString(u),
			Quality:   oppaiQualityFromURL(u),
			Server:    "oppai.stream",
			Format:    "mp4",
			Track:     mode,
			Headers:   headers,
			Subtitles: subs,
		})
	}
	return sources, nil
}

func extractOppaiStructuredSources(ctx context.Context, rt *extensions.Runtime, page string, ep extensions.Episode, mode string, headers map[string]string, subs []extensions.Subtitle) []extensions.VideoSource {
	storageBase := unescapeOppaiVar(oppaiStorageBaseRe, page)
	folder := unescapeOppaiVar(oppaiFolderRe, page)
	if storageBase == "" || folder == "" {
		return nil
	}
	basePath := strings.TrimRight(storageBase, "/") + "/" + encodeOppaiPath(folder)
	epNum := parseOppaiPageEpNum(page, ep.URL)
	paddedEp := fmt.Sprintf("%02d", epNum)

	layout := 1
	if lm := oppaiLayoutRe.FindStringSubmatch(page); len(lm) == 2 {
		if parsed, err := strconv.Atoi(lm[1]); err == nil {
			layout = parsed
		}
	}
	lockedRes := unescapeOppaiVar(oppaiLockedResRe, page)

	type cand struct {
		url     string
		quality string
		format  string
	}
	var cands []cand

	if layout == 2 {
		var resList []string
		if rm := oppaiResListRe.FindStringSubmatch(page); len(rm) == 2 {
			if err := json.Unmarshal([]byte(rm[1]), &resList); err != nil {
				resList = nil
			}
		}
		if len(resList) == 0 {
			resList = []string{"1080", "720"}
		}
		for _, r := range resList {
			r = strings.TrimSpace(r)
			if r == "" || (lockedRes != "" && strings.EqualFold(r, lockedRes)) {
				continue
			}
			rf := r + "p"
			if strings.EqualFold(r, "4k") {
				rf = "4K"
			}
			cands = append(cands, cand{
				url:     basePath + "/" + rf + "/dash" + paddedEp + "/master.m3u8",
				quality: rf,
				format:  "hls",
			})
		}
	}

	if layout != 2 {
		resSpec := unescapeOppaiVar(oppaiVarResRe, page)
		ext := "mp4"
		quality := "4K"
		for _, pair := range strings.Split(resSpec, ",") {
			name, code, ok := strings.Cut(strings.TrimSpace(pair), "-")
			if !ok {
				continue
			}
			if strings.EqualFold(name, "4k") {
				quality = "4K"
			} else if name != "" {
				quality = name + "p"
			}
			if code == "2" {
				ext = "webm"
			} else {
				ext = "mp4"
			}
			cands = append(cands, cand{
				url:     basePath + "/ep." + ext,
				quality: quality,
				format:  "mp4",
			})
		}
		if cm := oppaiContentURLRe.FindStringSubmatch(page); len(cm) == 2 {
			cu := strings.ReplaceAll(strings.TrimSpace(cm[1]), `\/`, "/")
			if strings.HasPrefix(strings.ToLower(cu), "http") {
				cands = append(cands, cand{url: cu, quality: "Auto", format: "mp4"})
			}
		}
		if len(cands) == 0 {
			cands = append(cands,
				cand{url: basePath + "/ep.mp4", quality: "Auto", format: "mp4"},
				cand{url: basePath + "/ep.webm", quality: "Auto", format: "mp4"},
			)
		}
	}

	if len(cands) == 0 {
		return nil
	}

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
		out = append(out, extensions.VideoSource{
			URL:       c.url,
			Quality:   c.quality,
			Server:    "oppai.stream",
			Format:    c.format,
			Track:     mode,
			Headers:   headers,
			Subtitles: subs,
		})
	}
	return out
}

func filterReachableSubs(ctx context.Context, rt *extensions.Runtime, subs []extensions.Subtitle, referer string) []extensions.Subtitle {
	if len(subs) == 0 {
		return nil
	}
	probeCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	headers := map[string]string{"Referer": referer}
	okFlags := make([]bool, len(subs))
	var wg sync.WaitGroup
	for i, sub := range subs {
		wg.Add(1)
		go func(idx int, u string) {
			defer wg.Done()
			okFlags[idx] = rt.HeadOK(probeCtx, u, headers)
		}(i, sub.URL)
	}
	wg.Wait()

	out := make([]extensions.Subtitle, 0, len(subs))
	for i, sub := range subs {
		if okFlags[i] {
			out = append(out, sub)
		}
	}
	return out
}

func unescapeOppaiVar(re *regexp.Regexp, page string) string {
	m := re.FindStringSubmatch(page)
	if len(m) != 2 {
		return ""
	}
	return strings.TrimSpace(strings.ReplaceAll(m[1], `\/`, "/"))
}

func encodeOppaiPath(folder string) string {
	segs := strings.Split(strings.Trim(folder, "/"), "/")
	for i, s := range segs {
		segs[i] = strings.ReplaceAll(url.PathEscape(s), "+", "%20")
	}
	return strings.Join(segs, "/")
}

func stripOppaiFromPath(rawURL string) string {
	u := strings.TrimSpace(strings.ReplaceAll(rawURL, "&for=search", ""))
	if idx := strings.Index(u, "/from/"); idx >= 0 {
		u = u[:idx]
	}
	return strings.TrimRight(u, "/")
}

func parseOppaiEpNum(cardHTML, epURL string, fallback int) int {
	if m := oppaiCardEpNumRe.FindStringSubmatch(cardHTML); len(m) == 2 {
		if n, err := strconv.Atoi(strings.TrimSpace(extensions.StripHTML(m[1]))); err == nil && n > 0 {
			return n
		}
	}
	if m := oppaiEpIDAttrRe.FindStringSubmatch(cardHTML); len(m) == 2 {
		if n, err := strconv.Atoi(m[1]); err == nil && n > 0 {
			return n
		}
	}
	if m := oppaiTrailEpRe.FindStringSubmatch(strings.TrimRight(epURL, "/")); len(m) == 2 {
		if n, err := strconv.Atoi(m[1]); err == nil && n > 0 {
			return n
		}
	}
	return fallback
}

func parseOppaiPageEpNum(page, rawURL string) int {
	if epStr := unescapeOppaiVar(oppaiVarEpRe, page); epStr != "" {
		if n, err := strconv.Atoi(epStr); err == nil && n > 0 {
			return n
		}
	}
	if m := oppaiTrailEpRe.FindStringSubmatch(strings.TrimRight(rawURL, "/")); len(m) == 2 {
		if n, err := strconv.Atoi(m[1]); err == nil && n > 0 {
			return n
		}
	}
	return 1
}

func splitOppaiGrids(htmlStr string) []string {
	parts := strings.Split(htmlStr, `class="in-grid episode-shown`)
	if len(parts) <= 1 {
		parts = strings.Split(htmlStr, `class='in-grid episode-shown`)
	}
	if len(parts) <= 1 {
		return nil
	}
	out := make([]string, 0, len(parts)-1)
	for _, p := range parts[1:] {
		if len(p) > 2000 {
			p = p[:2000]
		}
		out = append(out, p)
	}
	return out
}

func extractOppaiSubtitles(body, baseURL string) []extensions.Subtitle {
	var subs []extensions.Subtitle
	for _, m := range oppaiTrackRe.FindAllStringSubmatch(body, -1) {
		if len(m) != 2 {
			continue
		}
		fullTag := m[0]
		subURL := extensions.ResolveURL(baseURL, html.UnescapeString(m[1]))
		langCode := ""
		if lm := oppaiLangAttrRe.FindStringSubmatch(fullTag); len(lm) == 2 {
			langCode = strings.ToLower(lm[1])
		}
		label := oppaiLangNames[langCode]
		if label == "" {
			label = langCode
		}
		if label == "" {
			label = "English"
		}
		subs = append(subs, extensions.Subtitle{
			URL:      subURL,
			Language: langCode,
			Label:    label,
			Format:   "vtt",
			Default:  strings.Contains(strings.ToLower(fullTag), "default") || langCode == "en" || len(subs) == 0,
		})
	}
	if len(subs) == 0 {
		for i, raw := range oppaiVTTRe.FindAllString(body, -1) {
			subs = append(subs, extensions.Subtitle{
				URL:      html.UnescapeString(raw),
				Language: "en",
				Label:    "English",
				Format:   "vtt",
				Default:  i == 0,
			})
		}
	}
	return subs
}

func oppaiQualityFromURL(raw string) string {
	if m := oppaiResPathRe.FindStringSubmatch(raw); len(m) == 2 {
		q := m[1]
		if !strings.HasSuffix(strings.ToLower(q), "p") && !strings.EqualFold(q, "4k") {
			q += "p"
		}
		return q
	}
	return "Auto"
}
