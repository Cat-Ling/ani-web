// SPDX-FileCopyrightText: 2026 ani-web contributors
// SPDX-License-Identifier: GPL-3.0-or-later

package builtin

import (
	"context"
	"encoding/json"
	"errors"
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
	extensions.Register(func() extensions.StreamingExtension { return NewHentaiHaven() })
}

const (
	hentaiHavenBase    = "https://hentaihaven.xxx"
	hentaiHavenCMSBase = "https://cms.hentaihaven.xxx"
)

var (
	hhWordAndRe     = regexp.MustCompile(`\b[Aa]nd\b`)
	hhSuffixHentai  = regexp.MustCompile(`(?i)\s+hentai\s*$`)
	hhOctopusM3U8Re = regexp.MustCompile(`https://octopusmanifest\.org/[^"'\\<>\s]+/playlist\.m3u8`)
	hhM3U8AttrRe    = regexp.MustCompile(`([A-Z-]+)=("(?:[^"]*)"|[^,]*)`)
	hhIframeRe      = regexp.MustCompile(`(?i)<iframe[^>]+src=["']([^"']+)["']`)
	hhSecureTokenRe = regexp.MustCompile(`(?i)<meta[^>]+name=["']x-secure-token["'][^>]+content=["']([^"']+)["']`)
	hhOctopusIDRe   = regexp.MustCompile(`octopusmanifest\.org/([^/]+)`)
)

var hhSubLangs = []struct {
	code string
	name string
}{
	{"en", "English"},
	{"es", "Spanish"},
	{"fr", "French"},
	{"de", "German"},
	{"pt", "Portuguese"},
	{"it", "Italian"},
	{"ru", "Russian"},
	{"id", "Indonesian"},
	{"ar", "Arabic"},
	{"ja", "Japanese"},
	{"zh", "Chinese"},
	{"ko", "Korean"},
}

// HentaiHaven implements native streaming extraction for hentaihaven.xxx.
type HentaiHaven struct{}

// NewHentaiHaven creates a HentaiHaven extension instance.
func NewHentaiHaven() *HentaiHaven {
	return &HentaiHaven{}
}

func (h *HentaiHaven) Manifest() extensions.Manifest {
	return extensions.Manifest{
		ID:           "hentaihaven",
		Name:         "HentaiHaven",
		Version:      "1.2.0",
		Kind:         extensions.KindStreaming,
		Language:     "en",
		Rating:       extensions.RatingAdult,
		Priority:     30,
		BaseURL:      hentaiHavenBase,
		Capabilities: []extensions.Capability{extensions.CapSearch, extensions.CapEpisodes, extensions.CapStreams, extensions.CapSubtitles, extensions.CapHLS, extensions.CapDirectMP4},
		Servers:      []string{"HentaiHaven"},
		SupportsDub:  false,
	}
}

func (h *HentaiHaven) Search(ctx context.Context, rt *extensions.Runtime, q extensions.SearchQuery) ([]extensions.MediaMatch, error) {
	cleaned := hhWordAndRe.ReplaceAllString(strings.Join(strings.Fields(q.Query), " "), "&")
	searchURL := hentaiHavenCMSBase + "/wp-json/wp/v2/search?search=" + url.QueryEscape(cleaned) + "&subtype=wp-manga&per_page=20"
	var items []struct {
		Title string `json:"title"`
		URL   string `json:"url"`
	}
	if err := rt.FetchJSON(ctx, searchURL, map[string]string{
		"Referer": hentaiHavenBase + "/",
	}, &items); err != nil {
		return nil, err
	}

	seen := make(map[string]struct{}, len(items))
	out := make([]extensions.MediaMatch, 0, len(items))
	for _, item := range items {
		slug := extractHHSlug(item.URL)
		if slug == "" {
			continue
		}
		if _, dup := seen[slug]; dup {
			continue
		}
		rawTitle := html.UnescapeString(strings.TrimSpace(item.Title))
		displayTitle := strings.TrimSpace(hhSuffixHentai.ReplaceAllString(rawTitle, ""))
		if displayTitle == "" {
			displayTitle = rawTitle
		}
		if displayTitle == "" {
			continue
		}
		var alts []string
		if rawTitle != "" && rawTitle != displayTitle {
			alts = []string{rawTitle}
		}
		seen[slug] = struct{}{}
		out = append(out, extensions.MediaMatch{
			ID:           slug,
			Title:        displayTitle,
			AltTitles:    alts,
			URL:          hentaiHavenBase + "/watch/" + slug + "/",
			SubAvailable: true,
			Adult:        true,
		})
	}
	return out, nil
}

func (h *HentaiHaven) Episodes(ctx context.Context, rt *extensions.Runtime, showID string) ([]extensions.Episode, error) {
	slug := strings.Trim(strings.TrimSpace(showID), "/")
	if slug == "" {
		return nil, nil
	}
	eps, err := fetchHHEpisodesForSlug(ctx, rt, slug)
	if len(eps) == 0 && strings.HasSuffix(slug, "-hentai") {
		altSlug := strings.TrimSuffix(slug, "-hentai")
		if altEps, altErr := fetchHHEpisodesForSlug(ctx, rt, altSlug); altErr == nil && len(altEps) > 0 {
			return altEps, nil
		}
	}
	return eps, err
}

func fetchHHEpisodesForSlug(ctx context.Context, rt *extensions.Runtime, slug string) ([]extensions.Episode, error) {
	if slug == "" || strings.Contains(slug, "..") || strings.ContainsAny(slug, "/?#\\") {
		return nil, errors.New("invalid hentaihaven slug")
	}
	escapedSlug := url.PathEscape(slug)
	showURL := hentaiHavenBase + "/watch/" + escapedSlug + "/"
	page, err := rt.FetchText(ctx, showURL, map[string]string{"Referer": hentaiHavenBase + "/"})
	if err != nil {
		return nil, err
	}
	re := regexp.MustCompile(`/watch/` + regexp.QuoteMeta(escapedSlug) + `/episode-([a-zA-Z0-9._-]+)`)
	matches := re.FindAllStringSubmatch(page, -1)

	seen := make(map[string]struct{}, len(matches))
	out := make([]extensions.Episode, 0, len(matches))
	var bonus []extensions.Episode

	for _, m := range matches {
		if len(m) != 2 {
			continue
		}
		epPart := strings.TrimSpace(m[1])
		epURL := hentaiHavenBase + "/watch/" + escapedSlug + "/episode-" + url.PathEscape(epPart) + "/"
		if _, dup := seen[epURL]; dup {
			continue
		}
		seen[epURL] = struct{}{}

		if num, parseErr := strconv.ParseFloat(epPart, 64); parseErr == nil && num > 0 {
			numStr := strconv.FormatFloat(num, 'f', -1, 64)
			out = append(out, extensions.Episode{
				ID:        numStr,
				Number:    numStr,
				SortOrder: num,
				Title:     "Episode " + numStr,
				URL:       epURL,
			})
		} else {
			label := strings.ToUpper(epPart[:1]) + epPart[1:]
			bonus = append(bonus, extensions.Episode{
				ID:        epPart,
				Number:    epPart,
				SortOrder: float64(1000 + len(bonus) + 1),
				Title:     "Episode " + label,
				URL:       epURL,
			})
		}
	}
	if len(out) == 0 && len(bonus) > 0 {
		return bonus, nil
	}
	return out, nil
}

func (h *HentaiHaven) Streams(ctx context.Context, rt *extensions.Runtime, _ string, ep extensions.Episode, mode string) ([]extensions.VideoSource, error) {
	epPage, err := rt.FetchText(ctx, ep.URL, map[string]string{"Referer": hentaiHavenBase + "/"})
	if err != nil {
		return nil, err
	}

	headers := map[string]string{
		"Referer": hentaiHavenBase + "/",
		"Origin":  hentaiHavenBase,
	}

	// Primary path: direct Next.js embedded octopusmanifest.org HLS master playlist.
	if m3u8URL := hhOctopusM3U8Re.FindString(epPage); m3u8URL != "" {
		subs := parseHHPlaylistSubtitles(ctx, rt, m3u8URL, headers)
		return []extensions.VideoSource{{
			URL:       m3u8URL,
			Quality:   "Auto",
			Server:    "HentaiHaven",
			Format:    "hls",
			Track:     mode,
			Headers:   headers,
			Subtitles: subs,
		}}, nil
	}

	// Legacy WordPress player iframe + zarat_get_data_player_ajax fallback.
	im := hhIframeRe.FindStringSubmatch(epPage)
	if len(im) != 2 {
		return nil, nil
	}
	playerURL := extensions.ResolveURL(ep.URL, html.UnescapeString(im[1]))
	playerPage, err := rt.FetchText(ctx, playerURL, map[string]string{"Referer": ep.URL})
	if err != nil {
		return nil, err
	}
	tm := hhSecureTokenRe.FindStringSubmatch(playerPage)
	if len(tm) != 2 {
		return nil, nil
	}

	cfg, ok := decodeHHToken(tm[1])
	if !ok || cfg.En == "" || cfg.IV == "" || cfg.URI == "" {
		return nil, nil
	}
	baseURI := extensions.ResolveURL(hentaiHavenBase, cfg.URI)
	apiURL := strings.TrimRight(baseURI, "/") + "/api.php"

	form := url.Values{
		"action": {"zarat_get_data_player_ajax"},
		"a":      {cfg.En},
		"b":      {cfg.IV},
	}
	var apiResp struct {
		Status bool `json:"status"`
		Data   struct {
			ID      string `json:"id"`
			Sources []struct {
				ID    string `json:"id"`
				Src   string `json:"src"`
				Label string `json:"label"`
			} `json:"sources"`
		} `json:"data"`
	}
	if err := rt.PostFormJSON(ctx, apiURL, form, map[string]string{
		"Referer": playerURL,
		"Origin":  hentaiHavenBase,
	}, &apiResp); err != nil {
		return nil, err
	}
	if !apiResp.Status || len(apiResp.Data.Sources) == 0 {
		return nil, nil
	}

	var subs []extensions.Subtitle
	subID := apiResp.Data.ID
	if subID == "" {
		for _, s := range apiResp.Data.Sources {
			if m := hhOctopusIDRe.FindStringSubmatch(s.Src); len(m) == 2 {
				subID = m[1]
				break
			}
		}
	}
	if subID != "" {
		subs = probeHHSubtitles(ctx, rt, subID)
	}

	out := make([]extensions.VideoSource, 0, len(apiResp.Data.Sources))
	for _, s := range apiResp.Data.Sources {
		if strings.TrimSpace(s.Src) == "" {
			continue
		}
		fmtType := "mp4"
		if strings.Contains(strings.ToLower(s.Src), ".m3u8") {
			fmtType = "hls"
		}
		out = append(out, extensions.VideoSource{
			URL:       s.Src,
			Quality:   s.Label,
			Server:    "HentaiHaven",
			Format:    fmtType,
			Track:     mode,
			Headers:   headers,
			Subtitles: subs,
		})
	}
	return out, nil
}

func parseHHPlaylistSubtitles(ctx context.Context, rt *extensions.Runtime, m3u8URL string, headers map[string]string) []extensions.Subtitle {
	body, err := rt.FetchText(ctx, m3u8URL, headers)
	if err != nil {
		return nil
	}
	return parseHLSSubtitleLines(body, m3u8URL)
}

func parseHLSSubtitleLines(playlist, baseURL string) []extensions.Subtitle {
	var subs []extensions.Subtitle
	seen := make(map[string]struct{})
	for _, line := range strings.Split(strings.ReplaceAll(playlist, "\r\n", "\n"), "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "#EXT-X-MEDIA:") || !strings.Contains(line, "TYPE=SUBTITLES") {
			continue
		}
		attrs := make(map[string]string)
		for _, m := range hhM3U8AttrRe.FindAllStringSubmatch(line[len("#EXT-X-MEDIA:"):], -1) {
			if len(m) == 3 {
				attrs[m[1]] = strings.Trim(m[2], `"`)
			}
		}
		rawURI := strings.TrimSpace(attrs["URI"])
		if rawURI == "" {
			continue
		}
		subURL := extensions.ResolveURL(baseURL, rawURI)
		if _, dup := seen[subURL]; dup {
			continue
		}
		seen[subURL] = struct{}{}
		lang := strings.ToLower(strings.TrimSpace(attrs["LANGUAGE"]))
		label := strings.TrimSpace(attrs["NAME"])
		if label == "" || strings.EqualFold(label, lang) {
			for _, known := range hhSubLangs {
				if known.code == lang {
					label = known.name
					break
				}
			}
		}
		if label == "" {
			label = "Subtitles"
		}
		subs = append(subs, extensions.Subtitle{
			URL:      subURL,
			Language: lang,
			Label:    label,
			Format:   "vtt",
			Default:  strings.EqualFold(attrs["DEFAULT"], "YES") || lang == "en",
		})
	}
	return subs
}

type hhTokenConfig struct {
	En  string `json:"en"`
	IV  string `json:"iv"`
	URI string `json:"uri"`
}

func decodeHHToken(token string) (hhTokenConfig, bool) {
	cur := strings.TrimPrefix(strings.TrimSpace(token), "sha512-")
	for i := 0; i < 3; i++ {
		cur = extensions.ROT13(cur)
		dec, err := extensions.DecodeBase64Flexible(cur)
		if err != nil {
			return hhTokenConfig{}, false
		}
		cur = dec
	}
	var cfg hhTokenConfig
	if err := json.Unmarshal([]byte(cur), &cfg); err != nil {
		return hhTokenConfig{}, false
	}
	return cfg, true
}

func probeHHSubtitles(ctx context.Context, rt *extensions.Runtime, subID string) []extensions.Subtitle {
	probeCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()

	results := make([]*extensions.Subtitle, len(hhSubLangs))
	var wg sync.WaitGroup
	for i, lang := range hhSubLangs {
		wg.Add(1)
		go func(idx int, code, name string) {
			defer wg.Done()
			base := "https://octopusmanifest.org/" + url.PathEscape(subID) + "/s/" + code
			if rt.HeadOK(probeCtx, base+".vtt", nil) {
				results[idx] = &extensions.Subtitle{
					URL:      base + ".vtt",
					Language: code,
					Label:    name,
					Format:   "vtt",
					Default:  code == "en",
				}
				return
			}
			if rt.HeadOK(probeCtx, base+".ass", nil) {
				results[idx] = &extensions.Subtitle{
					URL:      base + ".ass",
					Language: code,
					Label:    name,
					Format:   "ass",
					Default:  code == "en",
				}
			}
		}(i, lang.code, lang.name)
	}
	wg.Wait()

	out := make([]extensions.Subtitle, 0, len(hhSubLangs))
	for _, r := range results {
		if r != nil {
			out = append(out, *r)
		}
	}
	return out
}

func extractHHSlug(rawURL string) string {
	idx := strings.Index(rawURL, "/watch/")
	if idx < 0 {
		return ""
	}
	rest := strings.Trim(rawURL[idx+len("/watch/"):], "/")
	if slash := strings.IndexByte(rest, '/'); slash >= 0 {
		rest = rest[:slash]
	}
	return rest
}
