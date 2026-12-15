// SPDX-FileCopyrightText: 2026 ani-web contributors
// SPDX-License-Identifier: GPL-3.0-or-later

package builtin

import (
	"cmp"
	"context"
	"encoding/json"
	"html"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Cat-Ling/ani-web/internal/extensions"
)

func init() {
	extensions.Register(func() extensions.StreamingExtension { return NewHentaiMama() })
}

const hentaiMamaBase = "https://hentaimama.io"

var (
	hmCardRe       = regexp.MustCompile(`(?is)<article\b[^>]*class=["'][^"']*\bseries-card\b[^"']*["'][^>]*>.*?</article>`)
	hmTitleLinkRe  = regexp.MustCompile(`(?is)<h3[^>]*class=["'][^"']*\bsc-title\b[^"']*["'][^>]*>.*?<a[^>]+href=["']([^"']+)["'][^>]*>(.*?)</a>`)
	hmPosterLinkRe = regexp.MustCompile(`(?is)<a[^>]+class=["'][^"']*\bsc-poster\b[^"']*["'][^>]*href=["']([^"']+)["']`)
	hmAltTitleRe   = regexp.MustCompile(`(?is)<div[^>]*class=["'][^"']*\bsc-alt\b[^"']*["'][^>]*>(.*?)</div>`)
	hmPosterImgRe  = regexp.MustCompile(`(?is)<img[^>]+src=["']([^"']+)["']`)
	hmTagRe        = regexp.MustCompile(`(?is)<span[^>]*class=["'][^"']*\bsc-tag\b[^"']*["'][^>]*>(.*?)</span>`)
	hmYearRe       = regexp.MustCompile(`^(19\d{2}|20\d{2})$`)
	hmEpCountRe    = regexp.MustCompile(`(?i)\b(\d+)\s+Episodes?\b`)

	hmEpItemRe  = regexp.MustCompile(`(?is)<a\b[^>]*class=["'][^"']*\bdt-se-item\b[^"']*["'][^>]*>.*?</a>`)
	hmHrefRe    = regexp.MustCompile(`(?i)\bhref=["']([^"']+)["']`)
	hmEpNumRe   = regexp.MustCompile(`(?is)<b[^>]*class=["'][^"']*\bdt-se-num\b[^"']*["'][^>]*>(.*?)</b>`)
	hmEpTitleRe = regexp.MustCompile(`(?is)<b[^>]*class=["'][^"']*\bdt-se-title\b[^"']*["'][^>]*>(.*?)</b>`)
	hmEpDateRe  = regexp.MustCompile(`(?is)<span[^>]*class=["'][^"']*\bdt-se-date\b[^"']*["'][^>]*>(.*?)</span>`)
	hmNumValRe  = regexp.MustCompile(`\d+(?:\.\d+)?`)
	hmSlugEpRe  = regexp.MustCompile(`(?i)-episode-(\d+(?:\.\d+)?)`)

	hmAjaxIDRe     = regexp.MustCompile(`action:\s*['"]get_player_contents['"]\s*,\s*a:\s*['"](\d+)['"]`)
	hmDataPostRe   = regexp.MustCompile(`(?i)\bdata-post=["'](\d+)["']`)
	hmTabsBlockRe  = regexp.MustCompile(`(?is)<ul[^>]*class=["'][^"']*\bdt-mi-tabs\b[^"']*["'][^>]*>(.*?)</ul>`)
	hmTabOptionRe  = regexp.MustCompile(`href=["']#option-(\d+)["']`)
	hmIframeSrcRe  = regexp.MustCompile(`(?i)\bsrc=["']([^"']+)["']`)
	hmJWSourcesRe  = regexp.MustCompile(`(?is)\bsources\s*:\s*(\[.*?\])`)
	hmJWTracksRe   = regexp.MustCompile(`(?is)\btracks\s*:\s*(\[.*?\])`)
	hmObjBraceRe   = regexp.MustCompile(`\{[^{}]*\}`)
	hmJSFileRe     = regexp.MustCompile(`(?i)(?:file|src)["']?\s*:\s*["']([^"']+)["']`)
	hmJSTypeRe     = regexp.MustCompile(`(?i)type["']?\s*:\s*["']([^"']+)["']`)
	hmJSLabelRe    = regexp.MustCompile(`(?i)label["']?\s*:\s*["']([^"']+)["']`)
	hmJSKindRe     = regexp.MustCompile(`(?i)kind["']?\s*:\s*["']([^"']+)["']`)
	hmJSSrcLangRe  = regexp.MustCompile(`(?i)srclang["']?\s*:\s*["']([^"']+)["']`)
	hmResInURLRe   = regexp.MustCompile(`(?i)/(\d{3,4}p|4k)/|-\d+-(\d{3,4}p)\.mp4`)
)

// HentaiMama implements native Go streaming extraction for hentaimama.io.
type HentaiMama struct{}

// NewHentaiMama creates a HentaiMama extension instance.
func NewHentaiMama() *HentaiMama {
	return &HentaiMama{}
}

func (h *HentaiMama) Manifest() extensions.Manifest {
	return extensions.Manifest{
		ID:           "hentaimama",
		Name:         "HentaiMama",
		Version:      "1.0.0",
		Kind:         extensions.KindStreaming,
		Language:     "en",
		Rating:       extensions.RatingAdult,
		Priority:     25,
		BaseURL:      hentaiMamaBase,
		Capabilities: []extensions.Capability{extensions.CapSearch, extensions.CapEpisodes, extensions.CapStreams, extensions.CapSubtitles, extensions.CapHLS, extensions.CapDirectMP4},
		Servers:      []string{"HentaiMama R2", "HentaiMama HLS", "HentaiMama HD", "HentaiMama MP4"},
		SupportsDub:  false,
	}
}

func (h *HentaiMama) Search(ctx context.Context, rt *extensions.Runtime, q extensions.SearchQuery) ([]extensions.MediaMatch, error) {
	query := strings.Join(strings.Fields(q.Query), " ")
	var matches []extensions.MediaMatch
	for attempt := 0; attempt < 3 && query != ""; attempt++ {
		searchURL := hentaiMamaBase + "/?s=" + url.QueryEscape(query)
		page, err := rt.FetchText(ctx, searchURL, map[string]string{
			"Referer": hentaiMamaBase + "/",
		})
		if err != nil {
			return nil, err
		}
		matches = parseHentaiMamaSearch(page)
		if len(matches) > 0 {
			return matches, nil
		}
		parts := strings.Fields(query)
		if len(parts) <= 1 {
			break
		}
		query = strings.Join(parts[:len(parts)-1], " ")
	}
	return matches, nil
}

func parseHentaiMamaSearch(page string) []extensions.MediaMatch {
	cards := hmCardRe.FindAllString(page, -1)
	out := make([]extensions.MediaMatch, 0, len(cards))
	seen := make(map[string]struct{}, len(cards))

	for _, card := range cards {
		var showURL, title string
		if tm := hmTitleLinkRe.FindStringSubmatch(card); len(tm) == 3 {
			showURL = extensions.ResolveURL(hentaiMamaBase, html.UnescapeString(tm[1]))
			title = extensions.StripHTML(tm[2])
		}
		if showURL == "" {
			if pm := hmPosterLinkRe.FindStringSubmatch(card); len(pm) == 2 {
				showURL = extensions.ResolveURL(hentaiMamaBase, html.UnescapeString(pm[1]))
			}
		}
		if showURL == "" || title == "" {
			continue
		}
		if !strings.Contains(showURL, "/tvshows/") && !strings.Contains(showURL, "/movies/") {
			continue
		}
		if _, dup := seen[showURL]; dup {
			continue
		}
		seen[showURL] = struct{}{}

		var alts []string
		if am := hmAltTitleRe.FindStringSubmatch(card); len(am) == 2 {
			alt := extensions.StripHTML(am[1])
			if alt != "" && !strings.EqualFold(alt, title) {
				alts = []string{alt}
			}
		}

		poster := ""
		if im := hmPosterImgRe.FindStringSubmatch(card); len(im) == 2 {
			poster = extensions.ResolveURL(hentaiMamaBase, html.UnescapeString(im[1]))
		}

		var year, epCount int
		for _, tm := range hmTagRe.FindAllStringSubmatch(card, -1) {
			txt := extensions.StripHTML(tm[1])
			if year == 0 && hmYearRe.MatchString(txt) {
				year, _ = strconv.Atoi(txt)
			}
			if epCount == 0 {
				if em := hmEpCountRe.FindStringSubmatch(txt); len(em) == 2 {
					epCount, _ = strconv.Atoi(em[1])
				}
			}
		}

		out = append(out, extensions.MediaMatch{
			ID:           showURL,
			Title:        title,
			AltTitles:    alts,
			URL:          showURL,
			PosterURL:    poster,
			Episodes:     epCount,
			Year:         year,
			SubAvailable: true,
			Adult:        true,
		})
	}
	return out
}

func (h *HentaiMama) Episodes(ctx context.Context, rt *extensions.Runtime, showID string) ([]extensions.Episode, error) {
	showURL := extensions.ResolveURL(hentaiMamaBase, showID)
	if err := extensions.ValidateAllowedHost(showURL, "hentaimama.io"); err != nil {
		return nil, err
	}
	page, err := rt.FetchText(ctx, showURL, map[string]string{
		"Referer": hentaiMamaBase + "/",
	})
	if err != nil {
		return nil, err
	}
	return parseHentaiMamaEpisodes(page, showURL), nil
}

func parseHentaiMamaEpisodes(page, showURL string) []extensions.Episode {
	items := hmEpItemRe.FindAllString(page, -1)
	out := make([]extensions.Episode, 0, len(items))
	seen := make(map[string]struct{}, len(items))

	for i, item := range items {
		hm := hmHrefRe.FindStringSubmatch(item)
		if len(hm) != 2 {
			continue
		}
		epURL := extensions.ResolveURL(hentaiMamaBase, html.UnescapeString(hm[1]))
		if epURL == "" {
			continue
		}
		if _, dup := seen[epURL]; dup {
			continue
		}
		seen[epURL] = struct{}{}

		numStr := ""
		if nm := hmEpNumRe.FindStringSubmatch(item); len(nm) == 2 {
			numStr = hmNumValRe.FindString(extensions.StripHTML(nm[1]))
		}
		if numStr == "" {
			if sm := hmSlugEpRe.FindStringSubmatch(epURL); len(sm) == 2 {
				numStr = sm[1]
			}
		}
		if numStr == "" {
			numStr = strconv.Itoa(i + 1)
		}

		sortOrd, err := strconv.ParseFloat(numStr, 64)
		if err != nil || sortOrd <= 0 {
			sortOrd = float64(i + 1)
		}

		epTitle := ""
		if tm := hmEpTitleRe.FindStringSubmatch(item); len(tm) == 2 {
			epTitle = extensions.StripHTML(tm[1])
		}
		if epTitle == "" {
			epTitle = "Episode " + numStr
		}

		airedOn := ""
		if dm := hmEpDateRe.FindStringSubmatch(item); len(dm) == 2 {
			airedOn = extensions.StripHTML(dm[1])
		}

		thumb := ""
		if im := hmPosterImgRe.FindStringSubmatch(item); len(im) == 2 {
			thumb = extensions.ResolveURL(hentaiMamaBase, html.UnescapeString(im[1]))
		}

		out = append(out, extensions.Episode{
			ID:        epURL,
			Number:    numStr,
			SortOrder: sortOrd,
			Title:     epTitle,
			URL:       epURL,
			AiredOn:   airedOn,
			Thumbnail: thumb,
		})
	}

	if len(out) > 0 {
		slices.SortStableFunc(out, func(a, b extensions.Episode) int {
			return cmp.Compare(a.SortOrder, b.SortOrder)
		})
		return out
	}

	// Single-episode / movie page fallback if player markup is embedded directly.
	if extractHentaiMamaPostID(page) != "" {
		return []extensions.Episode{{
			ID:        showURL,
			Number:    "1",
			SortOrder: 1,
			Title:     "Episode 1",
			URL:       showURL,
		}}
	}
	return nil
}

func (h *HentaiMama) Streams(ctx context.Context, rt *extensions.Runtime, showID string, ep extensions.Episode, mode string) ([]extensions.VideoSource, error) {
	epURL := strings.TrimSpace(ep.URL)
	if epURL == "" {
		eps, err := h.Episodes(ctx, rt, showID)
		if err != nil {
			return nil, err
		}
		for _, candidate := range eps {
			if candidate.Number == ep.Number || candidate.ID == ep.ID {
				epURL = candidate.URL
				break
			}
		}
		if epURL == "" && len(eps) > 0 {
			epURL = eps[0].URL
		}
	}
	if epURL == "" {
		return nil, nil
	}
	if err := extensions.ValidateAllowedHost(epURL, "hentaimama.io"); err != nil {
		return nil, err
	}

	epPage, err := rt.FetchText(ctx, epURL, map[string]string{
		"Referer": extensions.ResolveURL(hentaiMamaBase, showID),
	})
	if err != nil {
		return nil, err
	}

	postID := extractHentaiMamaPostID(epPage)
	if postID == "" {
		return nil, nil
	}

	form := url.Values{
		"action": {"get_player_contents"},
		"a":      {postID},
	}
	ajaxRaw, err := rt.PostFormText(ctx, hentaiMamaBase+"/wp-admin/admin-ajax.php", form, map[string]string{
		"Referer":          epURL,
		"Origin":           hentaiMamaBase,
		"X-Requested-With": "XMLHttpRequest",
	})
	if err != nil {
		return nil, err
	}

	var iframeHTMLs []string
	if err := json.Unmarshal([]byte(ajaxRaw), &iframeHTMLs); err != nil {
		return nil, err
	}

	mirrors := selectHentaiMamaMirrors(epPage, iframeHTMLs)
	if len(mirrors) == 0 {
		return nil, nil
	}

	results := make([][]extensions.VideoSource, len(mirrors))
	var wg sync.WaitGroup
	for idx, iframeURL := range mirrors {
		wg.Add(1)
		go func(i int, target string) {
			defer wg.Done()
			fetchCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
			defer cancel()
			embedPage, fetchErr := rt.FetchText(fetchCtx, target, map[string]string{
				"Referer": epURL,
			})
			if fetchErr != nil {
				return
			}
			results[i] = parseHentaiMamaEmbed(embedPage, target)
		}(idx, iframeURL)
	}
	wg.Wait()

	out := make([]extensions.VideoSource, 0, len(mirrors)*2)
	seenURL := make(map[string]struct{})
	for _, list := range results {
		for _, src := range list {
			if src.URL == "" {
				continue
			}
			if _, dup := seenURL[src.URL]; dup {
				continue
			}
			seenURL[src.URL] = struct{}{}
			out = append(out, src)
		}
	}
	return out, nil
}

func extractHentaiMamaPostID(page string) string {
	if m := hmAjaxIDRe.FindStringSubmatch(page); len(m) == 2 {
		return m[1]
	}
	if m := hmDataPostRe.FindStringSubmatch(page); len(m) == 2 {
		return m[1]
	}
	return ""
}

func selectHentaiMamaMirrors(epPage string, iframeHTMLs []string) []string {
	parsed := make([]string, len(iframeHTMLs))
	hasDtEmbed := false
	for i, rawHTML := range iframeHTMLs {
		sm := hmIframeSrcRe.FindStringSubmatch(rawHTML)
		if len(sm) != 2 {
			continue
		}
		u := extensions.ResolveURL(hentaiMamaBase, html.UnescapeString(sm[1]))
		if u == "" {
			continue
		}
		parsed[i] = u
		if strings.Contains(u, "dt_embed=") {
			hasDtEmbed = true
		}
	}

	ordered := make([]string, 0, len(parsed))
	seen := make(map[string]struct{}, len(parsed))
	appendURL := func(u string) {
		if u == "" {
			return
		}
		if hasDtEmbed && strings.Contains(u, "newjav.php") {
			return
		}
		if _, dup := seen[u]; dup {
			return
		}
		seen[u] = struct{}{}
		ordered = append(ordered, u)
	}

	if tm := hmTabsBlockRe.FindStringSubmatch(epPage); len(tm) == 2 {
		for _, om := range hmTabOptionRe.FindAllStringSubmatch(tm[1], -1) {
			n, err := strconv.Atoi(om[1])
			if err != nil || n < 1 || n > len(parsed) {
				continue
			}
			appendURL(parsed[n-1])
		}
	}

	for _, u := range parsed {
		appendURL(u)
	}
	return ordered
}

func parseHentaiMamaEmbed(embedHTML, iframeURL string) []extensions.VideoSource {
	rawSources := parseHentaiMamaSources(embedHTML)
	if len(rawSources) == 0 {
		return nil
	}

	subs := parseHentaiMamaSubtitles(embedHTML, iframeURL)
	serverName := serverLabelForEmbed(iframeURL)
	headers := map[string]string{
		"Referer": iframeURL,
		"Origin":  hentaiMamaBase,
	}

	out := make([]extensions.VideoSource, 0, len(rawSources))
	for _, s := range rawSources {
		mediaURL := strings.ReplaceAll(strings.TrimSpace(s.file), `\/`, `/`)
		mediaURL = extensions.ResolveURL(iframeURL, mediaURL)
		if mediaURL == "" {
			continue
		}
		isHLS := strings.EqualFold(s.typ, "hls") || strings.Contains(strings.ToLower(mediaURL), ".m3u8")
		format := "mp4"
		if isHLS {
			format = "hls"
		}
		quality := strings.TrimSpace(s.label)
		if quality == "" {
			quality = inferQualityFromURL(mediaURL)
		}
		if quality == "" {
			if isHLS {
				quality = "Auto"
			} else {
				quality = "HD"
			}
		}

		out = append(out, extensions.VideoSource{
			URL:       mediaURL,
			Quality:   quality,
			Server:    serverName,
			Format:    format,
			Track:     "sub",
			Headers:   headers,
			Subtitles: subs,
		})
	}
	return out
}

type hmJWSource struct {
	file  string
	typ   string
	label string
}

func parseHentaiMamaSources(embedHTML string) []hmJWSource {
	m := hmJWSourcesRe.FindStringSubmatch(embedHTML)
	if len(m) != 2 {
		return nil
	}
	block := strings.ReplaceAll(m[1], `\/`, `/`)

	var jsonItems []struct {
		File  string `json:"file"`
		Type  string `json:"type"`
		Label string `json:"label"`
	}
	if err := json.Unmarshal([]byte(block), &jsonItems); err == nil && len(jsonItems) > 0 {
		out := make([]hmJWSource, 0, len(jsonItems))
		for _, item := range jsonItems {
			if strings.TrimSpace(item.File) == "" {
				continue
			}
			out = append(out, hmJWSource{
				file:  item.File,
				typ:   item.Type,
				label: item.Label,
			})
		}
		if len(out) > 0 {
			return out
		}
	}

	objs := hmObjBraceRe.FindAllString(block, -1)
	out := make([]hmJWSource, 0, len(objs))
	for _, obj := range objs {
		fm := hmJSFileRe.FindStringSubmatch(obj)
		if len(fm) != 2 {
			continue
		}
		var typ, lbl string
		if tm := hmJSTypeRe.FindStringSubmatch(obj); len(tm) == 2 {
			typ = tm[1]
		}
		if lm := hmJSLabelRe.FindStringSubmatch(obj); len(lm) == 2 {
			lbl = lm[1]
		}
		out = append(out, hmJWSource{
			file:  fm[1],
			typ:   typ,
			label: lbl,
		})
	}
	return out
}

func parseHentaiMamaSubtitles(embedHTML, iframeURL string) []extensions.Subtitle {
	m := hmJWTracksRe.FindStringSubmatch(embedHTML)
	if len(m) != 2 {
		return nil
	}
	block := strings.ReplaceAll(m[1], `\/`, `/`)
	objs := hmObjBraceRe.FindAllString(block, -1)
	out := make([]extensions.Subtitle, 0, len(objs))
	for _, obj := range objs {
		kind := ""
		if km := hmJSKindRe.FindStringSubmatch(obj); len(km) == 2 {
			kind = strings.ToLower(strings.TrimSpace(km[1]))
		}
		if kind == "thumbnails" || kind == "chapters" {
			continue
		}
		fm := hmJSFileRe.FindStringSubmatch(obj)
		if len(fm) != 2 {
			continue
		}
		subURL := extensions.ResolveURL(iframeURL, strings.TrimSpace(fm[1]))
		if subURL == "" || strings.Contains(strings.ToLower(subURL), "thumbnail") {
			continue
		}
		label := "English"
		if lm := hmJSLabelRe.FindStringSubmatch(obj); len(lm) == 2 && strings.TrimSpace(lm[1]) != "" {
			label = strings.TrimSpace(lm[1])
		}
		lang := "en"
		if sm := hmJSSrcLangRe.FindStringSubmatch(obj); len(sm) == 2 && strings.TrimSpace(sm[1]) != "" {
			lang = strings.TrimSpace(sm[1])
		}
		out = append(out, extensions.Subtitle{
			URL:      subURL,
			Language: lang,
			Label:    label,
			Format:   "vtt",
			Default:  strings.EqualFold(lang, "en"),
		})
	}
	return out
}

func serverLabelForEmbed(iframeURL string) string {
	u, err := url.Parse(iframeURL)
	if err != nil {
		return "HentaiMama"
	}
	switch strings.ToLower(strings.TrimSpace(u.Query().Get("dt_embed"))) {
	case "r2-mp4":
		return "HentaiMama R2"
	case "hls":
		return "HentaiMama HLS"
	case "hls-mp4":
		return "HentaiMama HD"
	case "rtmp":
		return "HentaiMama MP4"
	default:
		return "HentaiMama"
	}
}

func inferQualityFromURL(rawURL string) string {
	m := hmResInURLRe.FindStringSubmatch(rawURL)
	if len(m) == 3 {
		if m[1] != "" {
			return strings.ToUpper(m[1])
		}
		if m[2] != "" {
			return strings.ToLower(m[2])
		}
	}
	return ""
}
