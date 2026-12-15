// SPDX-FileCopyrightText: 2026 ani-web contributors
// SPDX-License-Identifier: GPL-3.0-or-later

package builtin

import (
	"cmp"
	"context"
	"encoding/json"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/Cat-Ling/ani-web/internal/extensions"
)

func init() {
	extensions.Register(func() extensions.StreamingExtension { return NewAniZone() })
}

const aniZoneBase = "https://anizone.to"

// AniZone implements native Go streaming extraction for anizone.to.
type AniZone struct{}

// NewAniZone creates an AniZone extension instance.
func NewAniZone() *AniZone {
	return &AniZone{}
}

func (a *AniZone) Manifest() extensions.Manifest {
	return extensions.Manifest{
		ID:           "anizone",
		Name:         "AniZone",
		Version:      "1.0.0",
		Kind:         extensions.KindStreaming,
		Language:     "en",
		Rating:       extensions.RatingSFW,
		Priority:     7,
		BaseURL:      aniZoneBase,
		Capabilities: []extensions.Capability{extensions.CapSearch, extensions.CapEpisodes, extensions.CapStreams, extensions.CapSubtitles, extensions.CapHLS},
		Servers:      []string{"AniZone"},
		SupportsDub:  false,
	}
}

type azSearchItem struct {
	Slug      string            `json:"slug"`
	URL       string            `json:"url"`
	Cover     string            `json:"cover"`
	MainTitle string            `json:"main_title"`
	TitleList map[string]string `json:"title_list"`
}

func (a *AniZone) Search(ctx context.Context, rt *extensions.Runtime, q extensions.SearchQuery) ([]extensions.MediaMatch, error) {
	query := strings.TrimSpace(q.Query)
	if query == "" {
		return nil, nil
	}
	searchURL := aniZoneBase + "/anime?search=" + url.QueryEscape(query)
	page, err := rt.FetchText(ctx, searchURL, map[string]string{"Referer": aniZoneBase + "/"})
	if err != nil {
		return nil, err
	}

	rawJSON, ok := extractJSONParseArg(page, "items: JSON.parse('")
	if !ok {
		return nil, nil
	}
	var items []azSearchItem
	if err := json.Unmarshal([]byte(rawJSON), &items); err != nil {
		return nil, nil
	}

	out := make([]extensions.MediaMatch, 0, len(items))
	for _, it := range items {
		slug := strings.TrimSpace(it.Slug)
		if slug == "" {
			continue
		}
		title := strings.TrimSpace(it.MainTitle)
		if title == "" {
			title = strings.TrimSpace(it.TitleList["1"])
		}
		if title == "" {
			title = strings.TrimSpace(it.TitleList["5"])
		}
		if title == "" {
			continue
		}

		var alts []string
		seenAlt := map[string]struct{}{strings.ToLower(title): {}}
		for _, k := range []string{"1", "5", "2", "8", "10"} {
			if v := strings.TrimSpace(it.TitleList[k]); v != "" {
				low := strings.ToLower(v)
				if _, dup := seenAlt[low]; !dup {
					seenAlt[low] = struct{}{}
					alts = append(alts, v)
				}
			}
		}

		out = append(out, extensions.MediaMatch{
			ID:           slug,
			Title:        title,
			AltTitles:    alts,
			URL:          aniZoneBase + "/anime/" + slug,
			PosterURL:    strings.TrimSpace(it.Cover),
			SubAvailable: true,
			Adult:        false,
		})
	}
	return out, nil
}

func (a *AniZone) Episodes(ctx context.Context, rt *extensions.Runtime, showID string) ([]extensions.Episode, error) {
	slug := strings.TrimSpace(showID)
	if slug == "" {
		return nil, nil
	}
	showURL := aniZoneBase + "/anime/" + url.PathEscape(slug)
	page, err := rt.FetchText(ctx, showURL, map[string]string{"Referer": aniZoneBase + "/"})
	if err != nil {
		return nil, err
	}

	rawJSON, ok := extractJSONParseArg(page, "items: JSON.parse('")
	if !ok {
		return nil, nil
	}
	var items []struct {
		Slug      string            `json:"slug"`
		URL       string            `json:"url"`
		TitleList map[string]string `json:"title_list"`
	}
	if err := json.Unmarshal([]byte(rawJSON), &items); err != nil {
		return nil, nil
	}

	out := make([]extensions.Episode, 0, len(items))
	for i, it := range items {
		numStr := strings.TrimSpace(it.Slug)
		if numStr == "" {
			continue
		}
		sortOrd, err := strconv.ParseFloat(numStr, 64)
		if err != nil || sortOrd <= 0 {
			sortOrd = float64(i + 1)
		}
		title := strings.TrimSpace(it.TitleList["1"])
		if title == "" {
			title = strings.TrimSpace(it.TitleList["5"])
		}
		if title == "" {
			title = "Episode " + numStr
		}
		epURL := aniZoneBase + "/anime/" + url.PathEscape(slug) + "/" + url.PathEscape(numStr)
		out = append(out, extensions.Episode{
			ID:        numStr,
			Number:    numStr,
			SortOrder: sortOrd,
			Title:     title,
			URL:       epURL,
		})
	}
	slices.SortStableFunc(out, func(x, y extensions.Episode) int {
		return cmp.Compare(x.SortOrder, y.SortOrder)
	})
	return out, nil
}

func (a *AniZone) Streams(ctx context.Context, rt *extensions.Runtime, showID string, ep extensions.Episode, mode string) ([]extensions.VideoSource, error) {
	if strings.EqualFold(strings.TrimSpace(mode), "dub") {
		return nil, nil
	}
	slug := strings.TrimSpace(showID)
	epNum := strings.TrimSpace(ep.Number)
	if epNum == "" {
		epNum = strings.TrimSpace(ep.ID)
	}
	if slug == "" || epNum == "" {
		return nil, nil
	}

	epURL := aniZoneBase + "/anime/" + url.PathEscape(slug) + "/" + url.PathEscape(epNum)
	page, err := rt.FetchText(ctx, epURL, map[string]string{"Referer": aniZoneBase + "/anime/" + url.PathEscape(slug)})
	if err != nil {
		return nil, err
	}

	const marker = "vidstackPlayer(JSON.parse('"
	var out []extensions.VideoSource
	seenSrc := make(map[string]struct{})
	pos := 0
	for {
		idx := strings.Index(page[pos:], marker)
		if idx < 0 {
			break
		}
		start := pos + idx
		rawJSON, ok := extractJSONParseArg(page[start:], marker)
		pos = start + len(marker)
		if !ok {
			continue
		}

		var player struct {
			Src       string `json:"src"`
			Subtitles []struct {
				Title    string `json:"title"`
				Format   string `json:"format"`
				Language string `json:"language"`
				Default  bool   `json:"default"`
				Forced   string `json:"forced"`
				File     string `json:"file"`
			} `json:"subtitles"`
		}
		if err := json.Unmarshal([]byte(rawJSON), &player); err != nil {
			continue
		}
		streamURL := strings.TrimSpace(player.Src)
		if streamURL == "" {
			continue
		}
		if _, dup := seenSrc[streamURL]; dup {
			continue
		}
		seenSrc[streamURL] = struct{}{}

		subs := make([]extensions.Subtitle, 0, len(player.Subtitles))
		seenSub := make(map[string]struct{})
		hasNonForcedEnglish := false
		for _, s := range player.Subtitles {
			subURL := strings.TrimSpace(s.File)
			if subURL == "" {
				continue
			}
			if _, dup := seenSub[subURL]; dup {
				continue
			}
			seenSub[subURL] = struct{}{}
			lowLang := strings.ToLower(strings.TrimSpace(s.Language))
			isEng := lowLang == "en" || strings.HasPrefix(lowLang, "en-")
			isForced := strings.EqualFold(strings.TrimSpace(s.Forced), "yes")
			isDef := false
			if isEng && !isForced && !hasNonForcedEnglish {
				isDef = true
				hasNonForcedEnglish = true
			}
			label := strings.TrimSpace(s.Title)
			if label == "" {
				label = s.Language
			}
			subs = append(subs, extensions.Subtitle{
				URL:      subURL,
				Language: strings.TrimSpace(s.Language),
				Label:    label,
				Format:   strings.ToLower(strings.TrimSpace(s.Format)),
				Default:  isDef,
			})
		}

		serverName := "AniZone"
		if len(out) > 0 {
			serverName = "AniZone " + strconv.Itoa(len(out)+1)
		}
		out = append(out, extensions.VideoSource{
			URL:     streamURL,
			Quality: "Auto",
			Server:  serverName,
			Format:  "hls",
			Track:   "sub",
			Headers: map[string]string{
				"Referer": aniZoneBase + "/",
				"Origin":  aniZoneBase,
			},
			Subtitles: subs,
		})
	}
	return out, nil
}

// extractJSONParseArg extracts and decodes a single-quoted JS string passed to
// JSON.parse('...') starting at prefix.
func extractJSONParseArg(page, prefix string) (string, bool) {
	idx := strings.Index(page, prefix)
	if idx < 0 {
		return "", false
	}
	rest := page[idx+len(prefix):]

	var jsBuf strings.Builder
	jsBuf.WriteByte('"')
	escaped := false
	closed := false
	for i := 0; i < len(rest); i++ {
		ch := rest[i]
		if escaped {
			escaped = false
			if ch == '\'' {
				jsBuf.WriteByte('\'')
			} else {
				jsBuf.WriteByte('\\')
				jsBuf.WriteByte(ch)
			}
			continue
		}
		if ch == '\\' {
			escaped = true
			continue
		}
		if ch == '\'' {
			closed = true
			break
		}
		if ch == '"' {
			jsBuf.WriteString(`\"`)
			continue
		}
		jsBuf.WriteByte(ch)
	}
	if !closed {
		return "", false
	}
	jsBuf.WriteByte('"')

	var decoded string
	if err := json.Unmarshal([]byte(jsBuf.String()), &decoded); err != nil {
		return "", false
	}
	return decoded, true
}
