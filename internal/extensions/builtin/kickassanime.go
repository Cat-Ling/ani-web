// SPDX-FileCopyrightText: 2026 ani-web contributors
// SPDX-License-Identifier: GPL-3.0-or-later

package builtin

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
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
	extensions.Register(func() extensions.StreamingExtension { return NewKickAssAnime() })
}

const (
	kaaBase          = "https://kaa.lt"
	kaaKrussdomiOrig = "https://krussdomi.com"
)

var (
	kaaM3U8Re    = regexp.MustCompile(`https?://[^\s"'<>\\]+\.m3u8(?:[^\s"'<>\\]*)`)
	kaaSubItemRe = regexp.MustCompile(`"language"\s*:\s*\[\s*0\s*,\s*"([^"]+)"\s*\]\s*,\s*"name"\s*:\s*\[\s*0\s*,\s*"([^"]+)"\s*\]\s*,\s*"src"\s*:\s*\[\s*0\s*,\s*"(https?://[^"]+\.vtt(?:[^"]*)?)"\s*\]`)
)

// KickAssAnime implements native Go streaming extraction for kaa.lt.
type KickAssAnime struct{}

// NewKickAssAnime creates a KickAssAnime extension instance.
func NewKickAssAnime() *KickAssAnime {
	return &KickAssAnime{}
}

func (k *KickAssAnime) Manifest() extensions.Manifest {
	return extensions.Manifest{
		ID:           "kickassanime",
		Name:         "KickAssAnime",
		Version:      "1.0.0",
		Kind:         extensions.KindStreaming,
		Language:     "en",
		Rating:       extensions.RatingSFW,
		Priority:     6,
		BaseURL:      kaaBase,
		Capabilities: []extensions.Capability{extensions.CapSearch, extensions.CapEpisodes, extensions.CapStreams, extensions.CapDub, extensions.CapSubtitles, extensions.CapHLS},
		Servers:      []string{"VidStreaming", "BirdStream"},
		SupportsDub:  true,
	}
}

func (k *KickAssAnime) Search(ctx context.Context, rt *extensions.Runtime, q extensions.SearchQuery) ([]extensions.MediaMatch, error) {
	query := strings.TrimSpace(q.Query)
	if query == "" {
		return nil, nil
	}

	var items []struct {
		Slug    string `json:"slug"`
		Title   string `json:"title"`
		TitleEN string `json:"title_en"`
		Type    string `json:"type"`
		Year    int    `json:"year"`
		Poster  struct {
			HQ string `json:"hq"`
			SM string `json:"sm"`
		} `json:"poster"`
	}
	err := rt.PostJSON(ctx, kaaBase+"/api/search", map[string]string{"query": query}, map[string]string{
		"Referer": kaaBase + "/",
		"Origin":  kaaBase,
	}, &items)
	if err != nil {
		return nil, err
	}

	out := make([]extensions.MediaMatch, 0, len(items))
	for _, it := range items {
		if it.Slug == "" {
			continue
		}
		title := strings.TrimSpace(it.TitleEN)
		var alts []string
		romaji := strings.TrimSpace(it.Title)
		if title == "" {
			title = romaji
		} else if romaji != "" && !strings.EqualFold(romaji, title) {
			alts = append(alts, romaji)
		}
		if title == "" {
			continue
		}
		poster := ""
		if p := strings.TrimSpace(it.Poster.HQ); p != "" {
			poster = kaaBase + "/image/poster/" + p + ".webp"
		} else if p := strings.TrimSpace(it.Poster.SM); p != "" {
			poster = kaaBase + "/image/poster/" + p + ".webp"
		}
		out = append(out, extensions.MediaMatch{
			ID:           it.Slug,
			Title:        title,
			AltTitles:    alts,
			URL:          kaaBase + "/anime/" + it.Slug,
			PosterURL:    poster,
			Format:       strings.ToUpper(strings.TrimSpace(it.Type)),
			Year:         it.Year,
			SubAvailable: true,
			DubAvailable: true,
			Adult:        false,
		})
	}
	return out, nil
}

type kaaEpisodesResp struct {
	CurrentPage int `json:"current_page"`
	Pages       []struct {
		Number int `json:"number"`
	} `json:"pages"`
	Result []kaaEpisodeItem `json:"result"`
}

type kaaEpisodeItem struct {
	Slug          string  `json:"slug"`
	Title         string  `json:"title"`
	DurationMS    float64 `json:"duration_ms"`
	EpisodeNumber float64 `json:"episode_number"`
	EpisodeString string  `json:"episode_string"`
}

func (k *KickAssAnime) Episodes(ctx context.Context, rt *extensions.Runtime, showID string) ([]extensions.Episode, error) {
	slug := strings.TrimSpace(showID)
	if slug == "" {
		return nil, nil
	}

	lang := "ja-JP"
	first, err := k.fetchEpisodesPage(ctx, rt, slug, 1, lang)
	if err != nil || len(first.Result) == 0 {
		lang = "en-US"
		first, err = k.fetchEpisodesPage(ctx, rt, slug, 1, lang)
		if err != nil {
			return nil, err
		}
	}

	allItems := make([]kaaEpisodeItem, 0, len(first.Result)*max(1, len(first.Pages)))
	allItems = append(allItems, first.Result...)

	if len(first.Pages) > 1 {
		pageNums := make([]int, 0, len(first.Pages)-1)
		for _, p := range first.Pages {
			if p.Number > 1 && len(pageNums) < 39 {
				pageNums = append(pageNums, p.Number)
			}
		}
		pageResults := make([][]kaaEpisodeItem, len(pageNums))
		var wg sync.WaitGroup
		sem := make(chan struct{}, 6)
		for idx, pNum := range pageNums {
			wg.Add(1)
			go func(i, page int) {
				defer wg.Done()
				sem <- struct{}{}
				defer func() { <-sem }()
				pageCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
				defer cancel()
				if resp, pErr := k.fetchEpisodesPage(pageCtx, rt, slug, page, lang); pErr == nil {
					pageResults[i] = resp.Result
				}
			}(idx, pNum)
		}
		wg.Wait()
		for _, res := range pageResults {
			allItems = append(allItems, res...)
		}
	}

	out := make([]extensions.Episode, 0, len(allItems))
	seen := make(map[string]struct{}, len(allItems))
	for i, it := range allItems {
		if it.Slug == "" {
			continue
		}
		numStr := strings.TrimSpace(it.EpisodeString)
		if numStr == "" && it.EpisodeNumber > 0 {
			numStr = strconv.FormatFloat(it.EpisodeNumber, 'f', -1, 64)
		}
		if numStr == "" {
			numStr = strconv.Itoa(i + 1)
		}
		if _, dup := seen[numStr]; dup {
			continue
		}
		seen[numStr] = struct{}{}

		sortOrd := it.EpisodeNumber
		if sortOrd <= 0 {
			if parsed, pErr := strconv.ParseFloat(numStr, 64); pErr == nil && parsed > 0 {
				sortOrd = parsed
			} else {
				sortOrd = float64(i + 1)
			}
		}
		title := strings.TrimSpace(it.Title)
		if title == "" {
			title = "Episode " + numStr
		}
		out = append(out, extensions.Episode{
			ID:        it.Slug,
			Number:    numStr,
			SortOrder: sortOrd,
			Title:     title,
			Duration:  it.DurationMS / 1000.0,
		})
	}
	slices.SortStableFunc(out, func(a, b extensions.Episode) int {
		return cmp.Compare(a.SortOrder, b.SortOrder)
	})
	return out, nil
}

func (k *KickAssAnime) fetchEpisodesPage(ctx context.Context, rt *extensions.Runtime, slug string, page int, lang string) (kaaEpisodesResp, error) {
	var resp kaaEpisodesResp
	epURL := fmt.Sprintf("%s/api/show/%s/episodes?page=%d&lang=%s", kaaBase, url.PathEscape(slug), page, url.QueryEscape(lang))
	if err := rt.FetchJSON(ctx, epURL, map[string]string{"Referer": kaaBase + "/"}, &resp); err != nil {
		return kaaEpisodesResp{}, err
	}
	return resp, nil
}

func (k *KickAssAnime) Streams(ctx context.Context, rt *extensions.Runtime, showID string, ep extensions.Episode, mode string) ([]extensions.VideoSource, error) {
	slug := strings.TrimSpace(showID)
	epNum := strings.TrimSpace(ep.Number)
	if slug == "" || epNum == "" {
		return nil, nil
	}

	lang := "ja-JP"
	track := "sub"
	if strings.EqualFold(strings.TrimSpace(mode), "dub") {
		lang = "en-US"
		track = "dub"
	}

	epSlug, epStr, err := k.findEpisodeSlugForLang(ctx, rt, slug, epNum, lang)
	if err != nil {
		return nil, err
	}
	if epSlug == "" && track == "sub" {
		epSlug = ep.ID
		epStr = epNum
	}
	if epSlug == "" {
		return nil, nil
	}

	var epDetail struct {
		Servers []struct {
			Name      string `json:"name"`
			ShortName string `json:"shortName"`
			Src       string `json:"src"`
		} `json:"servers"`
	}
	detailURL := fmt.Sprintf("%s/api/show/%s/episode/ep-%s-%s", kaaBase, url.PathEscape(slug), url.PathEscape(epStr), url.PathEscape(epSlug))
	if err := rt.FetchJSON(ctx, detailURL, map[string]string{"Referer": kaaBase + "/"}, &epDetail); err != nil {
		return nil, err
	}
	if len(epDetail.Servers) == 0 {
		return nil, nil
	}

	type serverJob struct {
		name string
		src  string
	}
	hasHLS := false
	for _, s := range epDetail.Servers {
		if s.Src != "" && !strings.Contains(strings.ToLower(s.Src), "type=dash") {
			hasHLS = true
			break
		}
	}
	jobs := make([]serverJob, 0, len(epDetail.Servers))
	for _, s := range epDetail.Servers {
		if strings.TrimSpace(s.Src) == "" {
			continue
		}
		if hasHLS && strings.Contains(strings.ToLower(s.Src), "type=dash") {
			continue
		}
		name := strings.TrimSpace(s.Name)
		if name == "" {
			name = strings.TrimSpace(s.ShortName)
		}
		if name == "" {
			name = "KickAssAnime"
		}
		jobs = append(jobs, serverJob{name: name, src: strings.TrimSpace(s.Src)})
	}
	if len(jobs) == 0 {
		return nil, nil
	}

	results := make([][]extensions.VideoSource, len(jobs))
	var wg sync.WaitGroup
	for idx, job := range jobs {
		wg.Add(1)
		go func(i int, j serverJob) {
			defer wg.Done()
			fetchCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
			defer cancel()
			playerHTML, fetchErr := rt.FetchText(fetchCtx, j.src, map[string]string{
				"Referer": kaaBase + "/",
			})
			if fetchErr != nil {
				return
			}
			results[i] = parseKAAPlayer(playerHTML, j.src, j.name, track)
		}(idx, job)
	}
	wg.Wait()

	out := make([]extensions.VideoSource, 0, len(jobs))
	seen := make(map[string]struct{})
	for _, list := range results {
		for _, src := range list {
			if _, dup := seen[src.URL]; dup {
				continue
			}
			seen[src.URL] = struct{}{}
			out = append(out, src)
		}
	}
	return out, nil
}

func (k *KickAssAnime) findEpisodeSlugForLang(ctx context.Context, rt *extensions.Runtime, slug, epNum, lang string) (epSlug, epStr string, err error) {
	var resp kaaEpisodesResp
	qURL := fmt.Sprintf("%s/api/show/%s/episodes?ep=%s&lang=%s", kaaBase, url.PathEscape(slug), url.QueryEscape(epNum), url.QueryEscape(lang))
	if err := rt.FetchJSON(ctx, qURL, map[string]string{"Referer": kaaBase + "/"}, &resp); err != nil {
		return "", "", err
	}
	for _, item := range resp.Result {
		s := strings.TrimSpace(item.EpisodeString)
		if s == epNum || (item.EpisodeNumber > 0 && strconv.FormatFloat(item.EpisodeNumber, 'f', -1, 64) == epNum) {
			if s == "" {
				s = epNum
			}
			return item.Slug, s, nil
		}
	}
	return "", "", nil
}

func parseKAAPlayer(rawHTML, playerURL, serverName, track string) []extensions.VideoSource {
	decoded := html.UnescapeString(rawHTML)
	m3u8Matches := kaaM3U8Re.FindAllString(decoded, -1)
	if len(m3u8Matches) == 0 {
		return nil
	}

	subs := make([]extensions.Subtitle, 0, 8)
	seenSub := make(map[string]struct{})
	for _, sm := range kaaSubItemRe.FindAllStringSubmatch(decoded, -1) {
		lang := strings.TrimSpace(sm[1])
		label := strings.TrimSpace(sm[2])
		subURL := strings.ReplaceAll(strings.TrimSpace(sm[3]), `\/`, `/`)
		if subURL == "" || strings.Contains(strings.ToLower(subURL), "preview-") {
			continue
		}
		if _, dup := seenSub[subURL]; dup {
			continue
		}
		seenSub[subURL] = struct{}{}
		lowLang := strings.ToLower(lang)
		subs = append(subs, extensions.Subtitle{
			URL:      subURL,
			Language: lang,
			Label:    label,
			Format:   "vtt",
			Default:  lowLang == "en" || lowLang == "en-us",
		})
	}

	origin := extensions.OriginFromURL(playerURL)
	if origin == "" {
		origin = kaaKrussdomiOrig
	}
	headers := map[string]string{
		"Referer": origin + "/",
		"Origin":  origin,
	}

	out := make([]extensions.VideoSource, 0, len(m3u8Matches))
	seenURL := make(map[string]struct{})
	for _, u := range m3u8Matches {
		clean := strings.ReplaceAll(strings.TrimSpace(u), `\/`, `/`)
		if clean == "" {
			continue
		}
		if _, dup := seenURL[clean]; dup {
			continue
		}
		seenURL[clean] = struct{}{}
		out = append(out, extensions.VideoSource{
			URL:       clean,
			Quality:   "Auto",
			Server:    serverName,
			Format:    "hls",
			Track:     track,
			Headers:   headers,
			Subtitles: subs,
		})
	}
	return out
}

// Ensure json import is retained if future structured KAA parsing is added.
var _ = json.Valid
