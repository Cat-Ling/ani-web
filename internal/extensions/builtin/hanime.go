// SPDX-FileCopyrightText: 2026 ani-web contributors
// SPDX-License-Identifier: GPL-3.0-or-later

package builtin

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/Cat-Ling/ani-web/internal/extensions"
)

func init() {
	extensions.Register(func() extensions.StreamingExtension { return NewHanime() })
}

const (
	hanimeSearchURL = "https://search.htv-services.com/"
	hanimeVideoAPI  = "https://hanime.tv/api/v8/video?id="
	hanimeReferer   = "https://player.hanime.tv/"
)

var (
	hanimeWordAndRe  = regexp.MustCompile(`\b[Aa]nd\b`)
	hanimeTrailNumRe = regexp.MustCompile(`\s*\d+\s*$`)
	hanimeSlugTailRe = regexp.MustCompile(`-\d+$`)
)

// Hanime implements native streaming extraction for hanime.tv.
type Hanime struct{}

// NewHanime creates a Hanime extension instance.
func NewHanime() *Hanime {
	return &Hanime{}
}

func (h *Hanime) Manifest() extensions.Manifest {
	return extensions.Manifest{
		ID:           "hanime",
		Name:         "Hanime",
		Version:      "1.2.6",
		Kind:         extensions.KindStreaming,
		Language:     "en",
		Rating:       extensions.RatingAdult,
		Priority:     40,
		BaseURL:      "https://hanime.tv",
		Capabilities: []extensions.Capability{extensions.CapSearch, extensions.CapEpisodes, extensions.CapStreams, extensions.CapHLS},
		Servers:      []string{"Shiva", "Golem"},
		SupportsDub:  false,
	}
}

func (h *Hanime) Search(ctx context.Context, rt *extensions.Runtime, q extensions.SearchQuery) ([]extensions.MediaMatch, error) {
	query := hanimeWordAndRe.ReplaceAllString(strings.TrimSpace(q.Query), "&")
	var hits []hanimeHit
	for attempt := 0; attempt < 3 && query != ""; attempt++ {
		var resp struct {
			NbHits int    `json:"nbHits"`
			Hits   string `json:"hits"`
		}
		payload := struct {
			Blacklist  []string `json:"blacklist"`
			Brands     []string `json:"brands"`
			OrderBy    string   `json:"order_by"`
			Page       int      `json:"page"`
			Tags       []string `json:"tags"`
			SearchText string   `json:"search_text"`
			TagsMode   string   `json:"tags_mode"`
		}{
			Blacklist:  []string{},
			Brands:     []string{},
			OrderBy:    "created_at_unix",
			Page:       0,
			Tags:       []string{},
			SearchText: query,
			TagsMode:   "AND",
		}
		if err := rt.PostJSON(ctx, hanimeSearchURL, payload, map[string]string{
			"Cookie": "__ddg1_=;__ddg2_=;",
		}, &resp); err != nil {
			return nil, err
		}
		if resp.Hits != "" {
			if err := json.Unmarshal([]byte(resp.Hits), &hits); err != nil {
				return nil, fmt.Errorf("hanime decode search hits: %w", err)
			}
		}
		if len(hits) > 0 {
			break
		}
		parts := strings.Fields(query)
		if len(parts) <= 2 {
			break
		}
		query = strings.Join(parts[:len(parts)-1], " ")
	}

	seenBase := make(map[string]struct{}, len(hits))
	out := make([]extensions.MediaMatch, 0, len(hits))
	for _, hit := range hits {
		if hit.Slug == "" || hit.Name == "" {
			continue
		}
		baseSlug := hanimeSlugTailRe.ReplaceAllString(hit.Slug, "")
		if _, dup := seenBase[baseSlug]; dup {
			continue
		}
		seenBase[baseSlug] = struct{}{}
		title := strings.TrimSpace(hanimeTrailNumRe.ReplaceAllString(hit.Name, ""))
		if title == "" {
			title = hit.Name
		}
		out = append(out, extensions.MediaMatch{
			ID:           hit.Slug,
			Title:        title,
			AltTitles:    hit.Titles,
			PosterURL:    hit.CoverURL,
			SubAvailable: true,
			DubAvailable: hit.Dub,
			Adult:        true,
		})
	}
	return out, nil
}

func (h *Hanime) Episodes(ctx context.Context, rt *extensions.Runtime, showID string) ([]extensions.Episode, error) {
	var data struct {
		Franchise struct {
			Name string `json:"name"`
		} `json:"hentai_franchise"`
		Videos []struct {
			ID   int    `json:"id"`
			Name string `json:"name"`
			Slug string `json:"slug"`
		} `json:"hentai_franchise_hentai_videos"`
		MainVideo struct {
			ID   int    `json:"id"`
			Name string `json:"name"`
			Slug string `json:"slug"`
		} `json:"hentai_video"`
	}
	if err := rt.FetchJSON(ctx, hanimeVideoAPI+url.QueryEscape(showID), map[string]string{
		"Referer": "https://hanime.tv/",
		"Origin":  "https://hanime.tv",
	}, &data); err != nil {
		return nil, err
	}

	out := make([]extensions.Episode, 0, len(data.Videos))
	for i, v := range data.Videos {
		if v.Slug == "" {
			continue
		}
		epNum := strconv.Itoa(i + 1)
		title := strings.TrimSpace(v.Name)
		if title == "" {
			title = data.Franchise.Name
		}
		out = append(out, extensions.Episode{
			ID:        v.Slug,
			Number:    epNum,
			SortOrder: float64(i + 1),
			Title:     title,
			URL:       hanimeVideoAPI + url.QueryEscape(v.Slug),
		})
	}
	if len(out) == 0 && data.MainVideo.Slug != "" {
		out = append(out, extensions.Episode{
			ID:        data.MainVideo.Slug,
			Number:    "1",
			SortOrder: 1,
			Title:     data.MainVideo.Name,
			URL:       hanimeVideoAPI + url.QueryEscape(data.MainVideo.Slug),
		})
	}
	return out, nil
}

func (h *Hanime) Streams(ctx context.Context, rt *extensions.Runtime, _ string, ep extensions.Episode, mode string) ([]extensions.VideoSource, error) {
	var data struct {
		Manifest struct {
			Servers []struct {
				Name    string `json:"name"`
				Streams []struct {
					URL           string `json:"url"`
					Height        string `json:"height"`
					IsGuestAllowed bool  `json:"is_guest_allowed"`
				} `json:"streams"`
			} `json:"servers"`
		} `json:"videos_manifest"`
	}
	if err := rt.FetchJSON(ctx, ep.URL, map[string]string{
		"Referer": "https://hanime.tv/",
		"Origin":  "https://hanime.tv",
	}, &data); err != nil {
		return nil, err
	}

	headers := map[string]string{"Referer": hanimeReferer}
	var out []extensions.VideoSource
	for _, srv := range data.Manifest.Servers {
		for _, st := range srv.Streams {
			if !st.IsGuestAllowed || strings.TrimSpace(st.URL) == "" {
				continue
			}
			q := strings.TrimSpace(st.Height)
			if q != "" && !strings.HasSuffix(strings.ToLower(q), "p") {
				q += "p"
			}
			if q == "" {
				q = "Auto"
			}
			out = append(out, extensions.VideoSource{
				URL:     st.URL,
				Quality: q,
				Server:  srv.Name,
				Format:  "hls",
				Track:   mode,
				Headers: headers,
			})
		}
	}
	return out, nil
}

type hanimeHit struct {
	ID       int      `json:"id"`
	Name     string   `json:"name"`
	Titles   []string `json:"titles"`
	Slug     string   `json:"slug"`
	CoverURL string   `json:"cover_url"`
	Dub      bool     `json:"dub"`
}
