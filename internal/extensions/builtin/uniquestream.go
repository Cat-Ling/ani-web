// SPDX-FileCopyrightText: 2026 ani-web contributors
// SPDX-License-Identifier: GPL-3.0-or-later

package builtin

import (
	"cmp"
	"context"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Cat-Ling/ani-web/internal/extensions"
)

func init() {
	extensions.Register(func() extensions.StreamingExtension { return NewUniqueStream() })
}

const uniqueStreamBase = "https://anime.uniquestream.net"

var usLangNames = map[string]string{
	"en-us": "English",
	"en":    "English",
	"es-419": "Spanish (Latin America)",
	"es-es": "Spanish (Spain)",
	"pt-br": "Portuguese (Brazil)",
	"fr-fr": "French",
	"de-de": "German",
	"it-it": "Italian",
	"ar-sa": "Arabic",
	"ru-ru": "Russian",
	"zh-hk": "Chinese (Traditional)",
	"zh-cn": "Chinese (Simplified)",
	"th-th": "Thai",
	"id-id": "Indonesian",
	"vi-vn": "Vietnamese",
	"ms-my": "Malay",
	"hi-in": "Hindi",
	"ta-in": "Tamil",
	"te-in": "Telugu",
	"ja-jp": "Japanese",
}

// UniqueStream implements native Go streaming extraction for anime.uniquestream.net.
type UniqueStream struct{}

// NewUniqueStream creates a UniqueStream extension instance.
func NewUniqueStream() *UniqueStream {
	return &UniqueStream{}
}

func (u *UniqueStream) Manifest() extensions.Manifest {
	return extensions.Manifest{
		ID:           "uniquestream",
		Name:         "UniqueStream",
		Version:      "1.0.0",
		Kind:         extensions.KindStreaming,
		Language:     "en",
		Rating:       extensions.RatingSFW,
		Priority:     5,
		BaseURL:      uniqueStreamBase,
		Capabilities: []extensions.Capability{extensions.CapSearch, extensions.CapEpisodes, extensions.CapStreams, extensions.CapDub, extensions.CapSubtitles, extensions.CapHLS},
		Servers:      []string{"UniqueStream"},
		SupportsDub:  true,
	}
}

type usSearchSeries struct {
	ContentID string `json:"content_id"`
	Title     string `json:"title"`
	Image     string `json:"image"`
	Subbed    bool   `json:"subbed"`
	Dubbed    bool   `json:"dubbed"`
}

type usSeason struct {
	ContentID    string `json:"content_id"`
	Title        string `json:"title"`
	SeasonNumber int    `json:"season_number"`
	EpisodeCount int    `json:"episode_count"`
	MALID        string `json:"mal_id"`
}

type usSeriesDetail struct {
	ContentID string     `json:"content_id"`
	Title     string     `json:"title"`
	Seasons   []usSeason `json:"seasons"`
}

func (u *UniqueStream) Search(ctx context.Context, rt *extensions.Runtime, q extensions.SearchQuery) ([]extensions.MediaMatch, error) {
	query := strings.TrimSpace(q.Query)
	if query == "" {
		return nil, nil
	}

	var payload struct {
		Series []usSearchSeries `json:"series"`
	}
	searchURL := uniqueStreamBase + "/api/v1/search?query=" + url.QueryEscape(query)
	if err := rt.FetchJSON(ctx, searchURL, map[string]string{"Referer": uniqueStreamBase + "/"}, &payload); err != nil {
		return nil, err
	}
	if len(payload.Series) == 0 {
		return nil, nil
	}

	limit := min(len(payload.Series), 4)
	perSeries := make([][]extensions.MediaMatch, limit)
	var wg sync.WaitGroup
	for i := 0; i < limit; i++ {
		wg.Add(1)
		go func(idx int, s usSearchSeries) {
			defer wg.Done()
			if s.ContentID == "" || s.Title == "" {
				return
			}
			detCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
			defer cancel()
			var detail usSeriesDetail
			detailURL := uniqueStreamBase + "/api/v1/series/" + url.PathEscape(s.ContentID)
			if err := rt.FetchJSON(detCtx, detailURL, map[string]string{"Referer": uniqueStreamBase + "/"}, &detail); err != nil || len(detail.Seasons) == 0 {
				perSeries[idx] = []extensions.MediaMatch{{
					ID:           s.ContentID,
					Title:        s.Title,
					PosterURL:    s.Image,
					SubAvailable: true,
					DubAvailable: s.Dubbed,
					Adult:        false,
				}}
				return
			}

			matches := make([]extensions.MediaMatch, 0, len(detail.Seasons))
			for sIdx, sea := range detail.Seasons {
				if sea.ContentID == "" {
					continue
				}
				title := s.Title
				var alts []string
				seaTitle := strings.TrimSpace(sea.Title)
				if len(detail.Seasons) > 1 && (sea.SeasonNumber > 1 || sIdx > 0) && seaTitle != "" {
					if !strings.Contains(strings.ToLower(title), strings.ToLower(seaTitle)) {
						title = strings.TrimSpace(title + " " + seaTitle)
					}
					alts = append(alts, s.Title)
				} else if seaTitle != "" && !strings.EqualFold(seaTitle, title) {
					alts = append(alts, seaTitle)
				}

				malID := ""
				if m := strings.TrimSpace(sea.MALID); m != "" && !strings.EqualFold(m, "none") {
					if _, err := strconv.Atoi(m); err == nil {
						malID = m
					}
				}
				matches = append(matches, extensions.MediaMatch{
					ID:           s.ContentID + "~" + sea.ContentID,
					Title:        title,
					AltTitles:    alts,
					PosterURL:    s.Image,
					MALID:        malID,
					Episodes:     sea.EpisodeCount,
					SubAvailable: true,
					DubAvailable: s.Dubbed,
					Adult:        false,
				})
			}
			perSeries[idx] = matches
		}(i, payload.Series[i])
	}
	wg.Wait()

	out := make([]extensions.MediaMatch, 0, limit*2)
	for _, list := range perSeries {
		out = append(out, list...)
	}
	return out, nil
}

func (u *UniqueStream) Episodes(ctx context.Context, rt *extensions.Runtime, showID string) ([]extensions.Episode, error) {
	seriesID, seasonID, hasSeason := strings.Cut(strings.TrimSpace(showID), "~")
	if !hasSeason || seasonID == "" {
		var detail usSeriesDetail
		detailURL := uniqueStreamBase + "/api/v1/series/" + url.PathEscape(seriesID)
		if err := rt.FetchJSON(ctx, detailURL, map[string]string{"Referer": uniqueStreamBase + "/"}, &detail); err != nil {
			return nil, err
		}
		if len(detail.Seasons) == 0 || detail.Seasons[0].ContentID == "" {
			return nil, nil
		}
		seasonID = detail.Seasons[0].ContentID
	}

	type usEpisodeItem struct {
		ContentID     string  `json:"content_id"`
		Title         string  `json:"title"`
		Episode       string  `json:"episode"`
		EpisodeNumber float64 `json:"episode_number"`
		DurationMS    float64 `json:"duration_ms"`
		Image         string  `json:"image"`
		IsClip        bool    `json:"is_clip"`
	}

	const pageLimit = 20
	epList := make([]usEpisodeItem, 0, pageLimit)
	for page := 1; page <= 50; page++ {
		var chunk []usEpisodeItem
		epURL := fmt.Sprintf("%s/api/v1/season/%s/episodes?limit=%d&page=%d", uniqueStreamBase, url.PathEscape(seasonID), pageLimit, page)
		if err := rt.FetchJSON(ctx, epURL, map[string]string{"Referer": uniqueStreamBase + "/"}, &chunk); err != nil {
			if page == 1 {
				return nil, err
			}
			break
		}
		epList = append(epList, chunk...)
		if len(chunk) < pageLimit {
			break
		}
	}

	out := make([]extensions.Episode, 0, len(epList))
	seen := make(map[string]struct{}, len(epList))
	for i, item := range epList {
		if item.IsClip || item.ContentID == "" {
			continue
		}
		if _, dup := seen[item.ContentID]; dup {
			continue
		}
		seen[item.ContentID] = struct{}{}
		numStr := strings.TrimSpace(item.Episode)
		if numStr == "" && item.EpisodeNumber > 0 {
			numStr = strconv.FormatFloat(item.EpisodeNumber, 'f', -1, 64)
		}
		if numStr == "" {
			numStr = strconv.Itoa(i + 1)
		}
		sortOrd := item.EpisodeNumber
		if sortOrd <= 0 {
			if parsed, err := strconv.ParseFloat(numStr, 64); err == nil && parsed > 0 {
				sortOrd = parsed
			} else {
				sortOrd = float64(i + 1)
			}
		}
		title := strings.TrimSpace(item.Title)
		if title == "" {
			title = "Episode " + numStr
		}
		out = append(out, extensions.Episode{
			ID:        item.ContentID,
			Number:    numStr,
			SortOrder: sortOrd,
			Title:     title,
			Duration:  item.DurationMS / 1000.0,
			Thumbnail: item.Image,
		})
	}
	slices.SortStableFunc(out, func(a, b extensions.Episode) int {
		return cmp.Compare(a.SortOrder, b.SortOrder)
	})
	return out, nil
}

func (u *UniqueStream) Streams(ctx context.Context, rt *extensions.Runtime, showID string, ep extensions.Episode, mode string) ([]extensions.VideoSource, error) {
	epID := strings.TrimSpace(ep.ID)
	if epID == "" {
		eps, err := u.Episodes(ctx, rt, showID)
		if err != nil {
			return nil, err
		}
		for _, candidate := range eps {
			if candidate.Number == ep.Number || candidate.ID == ep.ID {
				epID = candidate.ID
				break
			}
		}
	}
	if epID == "" {
		return nil, nil
	}

	locale := "ja-JP"
	track := "sub"
	if strings.EqualFold(strings.TrimSpace(mode), "dub") {
		locale = "en-US"
		track = "dub"
	}

	var media struct {
		HLS *struct {
			Locale    string `json:"locale"`
			Playlist  string `json:"playlist"`
			Subtitles []struct {
				Language string `json:"language"`
				URL      string `json:"url"`
				MimeType string `json:"mimeType"`
			} `json:"subtitles"`
		} `json:"hls"`
	}
	mediaURL := fmt.Sprintf("%s/api/v1/episode/%s/media/hls/%s", uniqueStreamBase, url.PathEscape(epID), url.PathEscape(locale))
	if err := rt.FetchJSON(ctx, mediaURL, map[string]string{"Referer": uniqueStreamBase + "/"}, &media); err != nil {
		return nil, err
	}
	if media.HLS == nil || strings.TrimSpace(media.HLS.Playlist) == "" {
		return nil, nil
	}

	subs := make([]extensions.Subtitle, 0, len(media.HLS.Subtitles))
	for _, s := range media.HLS.Subtitles {
		subURL := strings.TrimSpace(s.URL)
		if subURL == "" {
			continue
		}
		lang := strings.TrimSpace(s.Language)
		lowLang := strings.ToLower(lang)
		label := usLangNames[lowLang]
		if label == "" {
			if lang != "" {
				label = lang
			} else {
				label = "Subtitles"
			}
		}
		isDef := lowLang == "en-us" || lowLang == "en"
		subs = append(subs, extensions.Subtitle{
			URL:      subURL,
			Language: lang,
			Label:    label,
			Format:   "vtt",
			Default:  isDef,
		})
	}

	return []extensions.VideoSource{{
		URL:     strings.TrimSpace(media.HLS.Playlist),
		Quality: "Auto",
		Server:  "UniqueStream",
		Format:  "hls",
		Track:   track,
		Headers: map[string]string{
			"Referer": uniqueStreamBase + "/",
			"Origin":  uniqueStreamBase,
		},
		Subtitles: subs,
	}}, nil
}
