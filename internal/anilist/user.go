// SPDX-FileCopyrightText: 2026 ani-web contributors
// SPDX-License-Identifier: GPL-3.0-or-later

package anilist

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"strings"

	"github.com/Cat-Ling/ani-web/internal/httpx"
)

// ErrUnauthorized is returned when AniList rejects an OAuth bearer token.
var ErrUnauthorized = errors.New("anilist unauthorized")

// ErrRateLimited is returned when AniList responds with HTTP 429.
var ErrRateLimited = errors.New("anilist rate limited")

// FuzzyDate represents AniList's partial calendar date (year/month/day).
type FuzzyDate struct {
	Year  int `json:"year,omitempty"`
	Month int `json:"month,omitempty"`
	Day   int `json:"day,omitempty"`
}

// IsZero reports whether all date components are unset.
func (d FuzzyDate) IsZero() bool {
	return d.Year == 0 && d.Month == 0 && d.Day == 0
}

// UserOptions holds AniList user display preferences.
type UserOptions struct {
	TitleLanguage       string `json:"title_language,omitempty"`
	DisplayAdultContent bool   `json:"display_adult_content,omitempty"`
	ProfileColor        string `json:"profile_color,omitempty"`
}

// MediaListTypeOptions holds AniList anime list configuration options.
type MediaListTypeOptions struct {
	CustomLists            []string `json:"custom_lists,omitempty"`
	SectionOrder           []string `json:"section_order,omitempty"`
	SplitCompletedByFormat bool     `json:"split_completed_by_format,omitempty"`
}

// MediaListOptions holds the user's AniList list and scoring configuration.
type MediaListOptions struct {
	ScoreFormat string               `json:"score_format,omitempty"`
	AnimeList   MediaListTypeOptions `json:"anime_list"`
}

// ListActivity represents an AniList ANIME_LIST activity item on a user's feed.
type ListActivity struct {
	ID        int    `json:"id"`
	Status    string `json:"status,omitempty"`
	Progress  string `json:"progress,omitempty"`
	CreatedAt int64  `json:"created_at,omitempty"`
	SiteURL   string `json:"site_url,omitempty"`
	Media     *Media `json:"media,omitempty"`
}

// GenreStat summarizes a user's watch count and minutes for one genre.
type GenreStat struct {
	Genre          string  `json:"genre"`
	Count          int     `json:"count"`
	MeanScore      float64 `json:"mean_score"`
	MinutesWatched int     `json:"minutes_watched"`
}

// StatusStat summarizes a user's anime count for one list status.
type StatusStat struct {
	Status string `json:"status"`
	Count  int    `json:"count"`
}

// ViewerStats holds aggregate anime statistics for an authenticated AniList user.
type ViewerStats struct {
	Count           int          `json:"count"`
	EpisodesWatched int          `json:"episodes_watched"`
	MinutesWatched  int          `json:"minutes_watched"`
	MeanScore       float64      `json:"mean_score"`
	Genres          []GenreStat  `json:"genres"`
	Statuses        []StatusStat `json:"statuses"`
}

// ViewerProfile holds the authenticated AniList user's profile, stats, and favorites.
type ViewerProfile struct {
	ID               int              `json:"id"`
	Name             string           `json:"name"`
	About            string           `json:"about,omitempty"`
	AvatarLarge      string           `json:"avatar_large,omitempty"`
	AvatarMedium     string           `json:"avatar_medium,omitempty"`
	BannerImage      string           `json:"banner_image,omitempty"`
	SiteURL          string           `json:"site_url,omitempty"`
	CreatedAt        int64            `json:"created_at,omitempty"`
	Options          UserOptions      `json:"options"`
	MediaListOptions MediaListOptions `json:"media_list_options"`
	Stats            ViewerStats      `json:"stats"`
	Favourites       []Media          `json:"favourites"`
}

// MediaListEntry represents a single entry on an AniList user's anime list.
type MediaListEntry struct {
	ID                    int             `json:"id"`
	MediaID               int             `json:"media_id"`
	Status                string          `json:"status"`
	Progress              int             `json:"progress"`
	Score                 float64         `json:"score"`
	Repeat                int             `json:"repeat"`
	Priority              int             `json:"priority,omitempty"`
	Private               bool            `json:"private,omitempty"`
	HiddenFromStatusLists bool            `json:"hidden_from_status_lists,omitempty"`
	CustomLists           map[string]bool `json:"custom_lists,omitempty"`
	StartedAt             *FuzzyDate      `json:"started_at,omitempty"`
	CompletedAt           *FuzzyDate      `json:"completed_at,omitempty"`
	Notes                 string          `json:"notes,omitempty"`
	CreatedAt             int64           `json:"created_at,omitempty"`
	UpdatedAt             int64           `json:"updated_at,omitempty"`
	Media                 *Media          `json:"media,omitempty"`
}

// MediaListGroup represents one status or custom group in MediaListCollection.
type MediaListGroup struct {
	Name         string           `json:"name"`
	Status       string           `json:"status"`
	IsCustomList bool             `json:"is_custom_list"`
	Entries      []MediaListEntry `json:"entries"`
}

// SaveListInput carries fields to create or update an AniList MediaListEntry.
type SaveListInput struct {
	MediaID               int        `json:"media_id"`
	Status                string     `json:"status,omitempty"`
	Progress              *int       `json:"progress,omitempty"`
	Score                 *float64   `json:"score,omitempty"`
	Repeat                *int       `json:"repeat,omitempty"`
	Priority              *int       `json:"priority,omitempty"`
	Private               *bool      `json:"private,omitempty"`
	HiddenFromStatusLists *bool      `json:"hidden_from_status_lists,omitempty"`
	CustomLists           *[]string  `json:"custom_lists,omitempty"`
	StartedAt             *FuzzyDate `json:"started_at,omitempty"`
	CompletedAt           *FuzzyDate `json:"completed_at,omitempty"`
	Notes                 *string    `json:"notes,omitempty"`
}

// UserMediaState holds authenticated per-anime state (favorite + list entry).
type UserMediaState struct {
	IsFavourite    bool            `json:"is_favourite"`
	MediaListEntry *MediaListEntry `json:"media_list_entry,omitempty"`
}

var validListStatuses = map[string]bool{
	"CURRENT":   true,
	"PLANNING":  true,
	"COMPLETED": true,
	"DROPPED":   true,
	"PAUSED":    true,
	"REPEATING": true,
}

// IsValidListStatus reports whether s is a recognized AniList MediaListStatus.
func IsValidListStatus(s string) bool {
	return validListStatuses[strings.ToUpper(strings.TrimSpace(s))]
}

// Viewer fetches the authenticated user's profile, anime statistics, and favorites.
// Authenticated responses are never cached in the shared client cache.
func (c *Client) Viewer(ctx context.Context, token string) (ViewerProfile, error) {
	if strings.TrimSpace(token) == "" {
		return ViewerProfile{}, ErrUnauthorized
	}

	const query = `query ViewerProfile {
		Viewer {
			id
			name
			about(asHtml: false)
			avatar { large medium }
			bannerImage
			siteUrl
			createdAt
			options {
				titleLanguage
				displayAdultContent
				profileColor
			}
			mediaListOptions {
				scoreFormat
				animeList {
					customLists
					sectionOrder
					splitCompletedSectionByFormat
				}
			}
			statistics {
				anime {
					count
					meanScore
					minutesWatched
					episodesWatched
					genres(limit: 10, sort: [COUNT_DESC]) {
						genre
						count
						meanScore
						minutesWatched
					}
					statuses {
						status
						count
					}
				}
			}
			favourites {
				anime(page: 1, perPage: 25) {
					pageInfo { hasNextPage }
					nodes {
						id
						idMal
						title { english romaji native }
						format
						status
						episodes
						averageScore
						seasonYear
						isAdult
						coverImage { extraLarge large color }
						bannerImage
					}
				}
			}
		}
	}`

	var resp struct {
		Data struct {
			Viewer *struct {
				ID          int    `json:"id"`
				Name        string `json:"name"`
				About       string `json:"about"`
				BannerImage string `json:"bannerImage"`
				SiteURL     string `json:"siteUrl"`
				CreatedAt   int64  `json:"createdAt"`
				Avatar      struct {
					Large  string `json:"large"`
					Medium string `json:"medium"`
				} `json:"avatar"`
				Options struct {
					TitleLanguage       string `json:"titleLanguage"`
					DisplayAdultContent bool   `json:"displayAdultContent"`
					ProfileColor        string `json:"profileColor"`
				} `json:"options"`
				MediaListOptions struct {
					ScoreFormat string `json:"scoreFormat"`
					AnimeList   struct {
						CustomLists                   []string `json:"customLists"`
						SectionOrder                  []string `json:"sectionOrder"`
						SplitCompletedSectionByFormat bool     `json:"splitCompletedSectionByFormat"`
					} `json:"animeList"`
				} `json:"mediaListOptions"`
				Statistics struct {
					Anime struct {
						Count           int     `json:"count"`
						MeanScore       float64 `json:"meanScore"`
						MinutesWatched  int     `json:"minutesWatched"`
						EpisodesWatched int     `json:"episodesWatched"`
						Genres          []struct {
							Genre          string  `json:"genre"`
							Count          int     `json:"count"`
							MeanScore      float64 `json:"meanScore"`
							MinutesWatched int     `json:"minutesWatched"`
						} `json:"genres"`
						Statuses []struct {
							Status string `json:"status"`
							Count  int    `json:"count"`
						} `json:"statuses"`
					} `json:"anime"`
				} `json:"statistics"`
				Favourites struct {
					Anime struct {
						PageInfo struct {
							HasNextPage bool `json:"hasNextPage"`
						} `json:"pageInfo"`
						Nodes []rawMedia `json:"nodes"`
					} `json:"anime"`
				} `json:"favourites"`
			} `json:"Viewer"`
		} `json:"data"`
	}

	if err := c.doAuthQuery(ctx, token, query, nil, &resp); err != nil {
		return ViewerProfile{}, err
	}
	v := resp.Data.Viewer
	if v == nil || v.ID == 0 {
		return ViewerProfile{}, ErrUnauthorized
	}

	genres := make([]GenreStat, 0, len(v.Statistics.Anime.Genres))
	for _, g := range v.Statistics.Anime.Genres {
		genres = append(genres, GenreStat{
			Genre:          g.Genre,
			Count:          g.Count,
			MeanScore:      g.MeanScore,
			MinutesWatched: g.MinutesWatched,
		})
	}
	statuses := make([]StatusStat, 0, len(v.Statistics.Anime.Statuses))
	for _, st := range v.Statistics.Anime.Statuses {
		statuses = append(statuses, StatusStat{Status: st.Status, Count: st.Count})
	}

	favs := normalizeMediaSlice(v.Favourites.Anime.Nodes)
	hasNextFav := v.Favourites.Anime.PageInfo.HasNextPage
	for p := 2; hasNextFav && p <= 10; p++ {
		const pageQuery = `query ($page: Int) {
			Viewer {
				favourites {
					anime(page: $page, perPage: 25) {
						pageInfo { hasNextPage }
						nodes {
							id
							idMal
							title { english romaji native }
							format
							status
							episodes
							averageScore
							seasonYear
							isAdult
							coverImage { extraLarge large color }
							bannerImage
						}
					}
				}
			}
		}`
		var pageResp struct {
			Data struct {
				Viewer *struct {
					Favourites struct {
						Anime struct {
							PageInfo struct {
								HasNextPage bool `json:"hasNextPage"`
							} `json:"pageInfo"`
							Nodes []rawMedia `json:"nodes"`
						} `json:"anime"`
					} `json:"favourites"`
				} `json:"Viewer"`
			} `json:"data"`
		}
		if err := c.doAuthQuery(ctx, token, pageQuery, map[string]any{"page": p}, &pageResp); err != nil {
			break
		}
		if pageResp.Data.Viewer == nil {
			break
		}
		favs = append(favs, normalizeMediaSlice(pageResp.Data.Viewer.Favourites.Anime.Nodes)...)
		hasNextFav = pageResp.Data.Viewer.Favourites.Anime.PageInfo.HasNextPage
	}

	return ViewerProfile{
		ID:           v.ID,
		Name:         v.Name,
		About:        stripHTMLTags(v.About),
		AvatarLarge:  v.Avatar.Large,
		AvatarMedium: v.Avatar.Medium,
		BannerImage:  v.BannerImage,
		SiteURL:      v.SiteURL,
		CreatedAt:    v.CreatedAt,
		Options: UserOptions{
			TitleLanguage:       v.Options.TitleLanguage,
			DisplayAdultContent: v.Options.DisplayAdultContent,
			ProfileColor:        v.Options.ProfileColor,
		},
		MediaListOptions: MediaListOptions{
			ScoreFormat: v.MediaListOptions.ScoreFormat,
			AnimeList: MediaListTypeOptions{
				CustomLists:            v.MediaListOptions.AnimeList.CustomLists,
				SectionOrder:           v.MediaListOptions.AnimeList.SectionOrder,
				SplitCompletedByFormat: v.MediaListOptions.AnimeList.SplitCompletedSectionByFormat,
			},
		},
		Stats: ViewerStats{
			Count:           v.Statistics.Anime.Count,
			EpisodesWatched: v.Statistics.Anime.EpisodesWatched,
			MinutesWatched:  v.Statistics.Anime.MinutesWatched,
			MeanScore:       v.Statistics.Anime.MeanScore,
			Genres:          genres,
			Statuses:        statuses,
		},
		Favourites: favs,
	}, nil
}

// ViewerID returns the authenticated AniList viewer's numeric user ID.
func (c *Client) ViewerID(ctx context.Context, token string) (int, error) {
	if strings.TrimSpace(token) == "" {
		return 0, ErrUnauthorized
	}
	var idResp struct {
		Data struct {
			Viewer *struct {
				ID int `json:"id"`
			} `json:"Viewer"`
		} `json:"data"`
	}
	if err := c.doAuthQuery(ctx, token, `query { Viewer { id } }`, nil, &idResp); err != nil {
		return 0, err
	}
	if idResp.Data.Viewer == nil || idResp.Data.Viewer.ID == 0 {
		return 0, ErrUnauthorized
	}
	return idResp.Data.Viewer.ID, nil
}

type rawFuzzyDate struct {
	Year  int `json:"year"`
	Month int `json:"month"`
	Day   int `json:"day"`
}

func normalizeFuzzyDate(d *rawFuzzyDate) *FuzzyDate {
	if d == nil || (d.Year == 0 && d.Month == 0 && d.Day == 0) {
		return nil
	}
	return &FuzzyDate{Year: d.Year, Month: d.Month, Day: d.Day}
}

func fuzzyDateInput(d *FuzzyDate) map[string]any {
	if d == nil || d.IsZero() {
		return map[string]any{"year": nil, "month": nil, "day": nil}
	}
	out := map[string]any{}
	if d.Year > 0 {
		out["year"] = d.Year
	} else {
		out["year"] = nil
	}
	if d.Month > 0 {
		out["month"] = d.Month
	} else {
		out["month"] = nil
	}
	if d.Day > 0 {
		out["day"] = d.Day
	} else {
		out["day"] = nil
	}
	return out
}

func parseCustomLists(raw json.RawMessage) map[string]bool {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return nil
	}
	var obj map[string]bool
	if json.Unmarshal(raw, &obj) == nil && len(obj) > 0 {
		return obj
	}
	var list []struct {
		Name    string `json:"name"`
		Enabled bool   `json:"enabled"`
	}
	if json.Unmarshal(raw, &list) == nil && len(list) > 0 {
		out := make(map[string]bool, len(list))
		for _, item := range list {
			if item.Name != "" {
				out[item.Name] = item.Enabled
			}
		}
		if len(out) > 0 {
			return out
		}
	}
	return nil
}

type rawMediaListEntry struct {
	ID                    int             `json:"id"`
	MediaID               int             `json:"mediaId"`
	Status                string          `json:"status"`
	Progress              int             `json:"progress"`
	Score                 float64         `json:"score"`
	Repeat                int             `json:"repeat"`
	Priority              int             `json:"priority"`
	Private               bool            `json:"private"`
	HiddenFromStatusLists bool            `json:"hiddenFromStatusLists"`
	CustomLists           json.RawMessage `json:"customLists"`
	StartedAt             *rawFuzzyDate   `json:"startedAt"`
	CompletedAt           *rawFuzzyDate   `json:"completedAt"`
	Notes                 string          `json:"notes"`
	CreatedAt             int64           `json:"createdAt"`
	UpdatedAt             int64           `json:"updatedAt"`
	Media                 *rawMedia       `json:"media"`
}

func (e rawMediaListEntry) normalize() MediaListEntry {
	var m *Media
	if e.Media != nil && e.Media.ID > 0 {
		norm := e.Media.normalize()
		m = &norm
	}
	return MediaListEntry{
		ID:                    e.ID,
		MediaID:               e.MediaID,
		Status:                e.Status,
		Progress:              e.Progress,
		Score:                 e.Score,
		Repeat:                e.Repeat,
		Priority:              e.Priority,
		Private:               e.Private,
		HiddenFromStatusLists: e.HiddenFromStatusLists,
		CustomLists:           parseCustomLists(e.CustomLists),
		StartedAt:             normalizeFuzzyDate(e.StartedAt),
		CompletedAt:           normalizeFuzzyDate(e.CompletedAt),
		Notes:                 e.Notes,
		CreatedAt:             e.CreatedAt,
		UpdatedAt:             e.UpdatedAt,
		Media:                 m,
	}
}

// UserMediaLists fetches the authenticated user's MediaListCollection for ANIME.
// When status is empty, all standard status groups and custom lists are returned across chunks.
func (c *Client) UserMediaLists(ctx context.Context, token string, userID int, status string) ([]MediaListGroup, error) {
	if strings.TrimSpace(token) == "" {
		return nil, ErrUnauthorized
	}
	if userID <= 0 {
		uid, err := c.ViewerID(ctx, token)
		if err != nil {
			return nil, err
		}
		userID = uid
	}

	varDefs := "$userId: Int, $chunk: Int, $perChunk: Int"
	collArgs := "userId: $userId, type: ANIME, sort: UPDATED_TIME_DESC, chunk: $chunk, perChunk: $perChunk"
	var normStatus string
	if st := strings.ToUpper(strings.TrimSpace(status)); st != "" {
		if !validListStatuses[st] {
			return nil, fmt.Errorf("invalid list status %q", status)
		}
		varDefs += ", $status: MediaListStatus"
		collArgs += ", status: $status"
		normStatus = st
	}

	query := fmt.Sprintf(`query (%s) {
		MediaListCollection(%s) {
			hasNextChunk
			lists {
				name
				isCustomList
				status
				entries {
					id
					mediaId
					status
					progress
					score(format: POINT_10_DECIMAL)
					repeat
					priority
					private
					hiddenFromStatusLists
					customLists
					startedAt { year month day }
					completedAt { year month day }
					notes
					createdAt
					updatedAt
					media {
						id
						idMal
						title { english romaji native }
						format
						status
						episodes
						duration
						season
						seasonYear
						averageScore
						isAdult
						coverImage { extraLarge large color }
						bannerImage
						nextAiringEpisode { episode airingAt timeUntilAiring }
					}
				}
			}
		}
	}`, varDefs, collArgs)

	type groupKey struct {
		Name     string
		Status   string
		IsCustom bool
	}
	groupOrder := []groupKey{}
	groupMap := map[groupKey]*MediaListGroup{}

	for chunk := 1; chunk <= 10; chunk++ {
		vars := map[string]any{"userId": userID, "chunk": chunk, "perChunk": 500}
		if normStatus != "" {
			vars["status"] = normStatus
		}

		var resp struct {
			Data struct {
				MediaListCollection struct {
					HasNextChunk bool `json:"hasNextChunk"`
					Lists        []struct {
						Name         string              `json:"name"`
						IsCustomList bool                `json:"isCustomList"`
						Status       string              `json:"status"`
						Entries      []rawMediaListEntry `json:"entries"`
					} `json:"lists"`
				} `json:"MediaListCollection"`
			} `json:"data"`
		}

		if err := c.doAuthQuery(ctx, token, query, vars, &resp); err != nil {
			return nil, err
		}

		for _, l := range resp.Data.MediaListCollection.Lists {
			k := groupKey{Name: l.Name, Status: l.Status, IsCustom: l.IsCustomList}
			grp, ok := groupMap[k]
			if !ok {
				grp = &MediaListGroup{
					Name:         l.Name,
					Status:       l.Status,
					IsCustomList: l.IsCustomList,
					Entries:      make([]MediaListEntry, 0, len(l.Entries)),
				}
				groupMap[k] = grp
				groupOrder = append(groupOrder, k)
			}
			for _, e := range l.Entries {
				grp.Entries = append(grp.Entries, e.normalize())
			}
		}

		if !resp.Data.MediaListCollection.HasNextChunk {
			break
		}
	}

	groups := make([]MediaListGroup, 0, len(groupOrder))
	for _, k := range groupOrder {
		groups = append(groups, *groupMap[k])
	}
	return groups, nil
}

// SaveMediaListEntry creates or updates an entry on the user's AniList.
func (c *Client) SaveMediaListEntry(ctx context.Context, token string, in SaveListInput) (MediaListEntry, error) {
	if strings.TrimSpace(token) == "" {
		return MediaListEntry{}, ErrUnauthorized
	}
	if in.MediaID <= 0 {
		return MediaListEntry{}, errors.New("media_id is required")
	}

	vars := map[string]any{"mediaId": in.MediaID}
	varDefs := []string{"$mediaId: Int"}
	args := []string{"mediaId: $mediaId"}

	if st := strings.ToUpper(strings.TrimSpace(in.Status)); st != "" {
		if !validListStatuses[st] {
			return MediaListEntry{}, fmt.Errorf("invalid list status %q", in.Status)
		}
		varDefs = append(varDefs, "$status: MediaListStatus")
		args = append(args, "status: $status")
		vars["status"] = st
	}
	if in.Progress != nil && *in.Progress >= 0 {
		varDefs = append(varDefs, "$progress: Int")
		args = append(args, "progress: $progress")
		vars["progress"] = *in.Progress
	}
	if in.Score != nil && *in.Score >= 0 {
		// Use scoreRaw (0-100) when score is on 0-10 scale so it works regardless
		// of the user's AniList ScoreFormat setting.
		rawScore := int(math.Round(*in.Score * 10))
		if rawScore > 100 {
			rawScore = 100
		}
		varDefs = append(varDefs, "$scoreRaw: Int")
		args = append(args, "scoreRaw: $scoreRaw")
		vars["scoreRaw"] = rawScore
	}
	if in.Repeat != nil && *in.Repeat >= 0 {
		varDefs = append(varDefs, "$repeat: Int")
		args = append(args, "repeat: $repeat")
		vars["repeat"] = *in.Repeat
	}
	if in.Priority != nil && *in.Priority >= 0 {
		varDefs = append(varDefs, "$priority: Int")
		args = append(args, "priority: $priority")
		vars["priority"] = *in.Priority
	}
	if in.Private != nil {
		varDefs = append(varDefs, "$private: Boolean")
		args = append(args, "private: $private")
		vars["private"] = *in.Private
	}
	if in.HiddenFromStatusLists != nil {
		varDefs = append(varDefs, "$hiddenFromStatusLists: Boolean")
		args = append(args, "hiddenFromStatusLists: $hiddenFromStatusLists")
		vars["hiddenFromStatusLists"] = *in.HiddenFromStatusLists
	}
	if in.CustomLists != nil {
		varDefs = append(varDefs, "$customLists: [String]")
		args = append(args, "customLists: $customLists")
		vars["customLists"] = *in.CustomLists
	}
	if in.StartedAt != nil {
		varDefs = append(varDefs, "$startedAt: FuzzyDateInput")
		args = append(args, "startedAt: $startedAt")
		vars["startedAt"] = fuzzyDateInput(in.StartedAt)
	}
	if in.CompletedAt != nil {
		varDefs = append(varDefs, "$completedAt: FuzzyDateInput")
		args = append(args, "completedAt: $completedAt")
		vars["completedAt"] = fuzzyDateInput(in.CompletedAt)
	}
	if in.Notes != nil {
		varDefs = append(varDefs, "$notes: String")
		args = append(args, "notes: $notes")
		vars["notes"] = *in.Notes
	}

	mutation := fmt.Sprintf(`mutation (%s) {
		SaveMediaListEntry(%s) {
			id
			mediaId
			status
			progress
			score(format: POINT_10_DECIMAL)
			repeat
			priority
			private
			hiddenFromStatusLists
			customLists
			startedAt { year month day }
			completedAt { year month day }
			notes
			createdAt
			updatedAt
		}
	}`, strings.Join(varDefs, ", "), strings.Join(args, ", "))

	var resp struct {
		Data struct {
			Entry rawMediaListEntry `json:"SaveMediaListEntry"`
		} `json:"data"`
	}

	if err := c.doAuthMutation(ctx, token, mutation, vars, &resp); err != nil {
		return MediaListEntry{}, err
	}
	return resp.Data.Entry.normalize(), nil
}

// MediaListEntryByID fetches a single AniList list entry by its entry ID.
func (c *Client) MediaListEntryByID(ctx context.Context, token string, entryID int) (MediaListEntry, bool, error) {
	if strings.TrimSpace(token) == "" {
		return MediaListEntry{}, false, ErrUnauthorized
	}
	if entryID <= 0 {
		return MediaListEntry{}, false, nil
	}

	const query = `query ($id: Int) {
		MediaList(id: $id) {
			id
			mediaId
			status
			progress
		}
	}`
	var resp struct {
		Data struct {
			MediaList *rawMediaListEntry `json:"MediaList"`
		} `json:"data"`
	}
	if err := c.doAuthQuery(ctx, token, query, map[string]any{"id": entryID}, &resp); err != nil {
		return MediaListEntry{}, false, err
	}
	if resp.Data.MediaList == nil || resp.Data.MediaList.ID == 0 {
		return MediaListEntry{}, false, nil
	}
	return resp.Data.MediaList.normalize(), true, nil
}

// DeleteMediaListEntry removes a list entry by its AniList entry ID.
func (c *Client) DeleteMediaListEntry(ctx context.Context, token string, entryID int) (bool, error) {
	if strings.TrimSpace(token) == "" {
		return false, ErrUnauthorized
	}
	if entryID <= 0 {
		return false, errors.New("valid entry id is required")
	}

	const mutation = `mutation ($id: Int) {
		DeleteMediaListEntry(id: $id) {
			deleted
		}
	}`
	var resp struct {
		Data struct {
			Del struct {
				Deleted bool `json:"deleted"`
			} `json:"DeleteMediaListEntry"`
		} `json:"data"`
	}
	if err := c.doAuthMutation(ctx, token, mutation, map[string]any{"id": entryID}, &resp); err != nil {
		return false, err
	}
	return resp.Data.Del.Deleted, nil
}

// ToggleFavourite toggles the favorite state of an anime for the authenticated user.
// Mutations are never retried to prevent accidental double-toggles.
func (c *Client) ToggleFavourite(ctx context.Context, token string, animeID int) (bool, error) {
	if strings.TrimSpace(token) == "" {
		return false, ErrUnauthorized
	}
	if animeID <= 0 {
		return false, errors.New("valid anime_id is required")
	}

	const mutation = `mutation ($animeId: Int) {
		ToggleFavourite(animeId: $animeId) {
			anime(page: 1, perPage: 25) {
				nodes { id }
			}
		}
	}`
	var resp struct {
		Data struct {
			ToggleFavourite struct {
				Anime struct {
					Nodes []struct {
						ID int `json:"id"`
					} `json:"nodes"`
				} `json:"anime"`
			} `json:"ToggleFavourite"`
		} `json:"data"`
	}
	if err := c.doAuthMutation(ctx, token, mutation, map[string]any{"animeId": animeID}, &resp); err != nil {
		return false, err
	}
	for _, n := range resp.Data.ToggleFavourite.Anime.Nodes {
		if n.ID == animeID {
			return true, nil
		}
	}
	// If user has >25 favorites, confirm exact state with a fast read.
	if len(resp.Data.ToggleFavourite.Anime.Nodes) >= 25 {
		if st, err := c.UserMediaStateByID(ctx, token, animeID); err == nil {
			return st.IsFavourite, nil
		}
	}
	return false, nil
}

// UserActivities fetches paginated ANIME_LIST activity entries for a user,
// optionally filtered to a single mediaID.
func (c *Client) UserActivities(ctx context.Context, token string, userID, mediaID, page, perPage int) ([]ListActivity, bool, error) {
	if strings.TrimSpace(token) == "" {
		return nil, false, ErrUnauthorized
	}
	if userID <= 0 {
		uid, err := c.ViewerID(ctx, token)
		if err != nil {
			return nil, false, err
		}
		userID = uid
	}
	if page <= 0 {
		page = 1
	}
	if perPage <= 0 || perPage > 50 {
		perPage = 25
	}

	vars := map[string]any{
		"userId":  userID,
		"page":    page,
		"perPage": perPage,
	}
	varDefs := "$userId: Int, $page: Int, $perPage: Int"
	actArgs := "userId: $userId, type: ANIME_LIST, sort: ID_DESC"
	if mediaID > 0 {
		varDefs += ", $mediaId: Int"
		actArgs += ", mediaId: $mediaId"
		vars["mediaId"] = mediaID
	}

	query := fmt.Sprintf(`query (%s) {
		Page(page: $page, perPage: $perPage) {
			pageInfo { hasNextPage }
			activities(%s) {
				... on ListActivity {
					id
					status
					progress
					createdAt
					siteUrl
					media {
						id
						idMal
						title { english romaji native }
						format
						episodes
						isAdult
						coverImage { extraLarge large color }
						bannerImage
					}
				}
			}
		}
	}`, varDefs, actArgs)

	var resp struct {
		Data struct {
			Page struct {
				PageInfo struct {
					HasNextPage bool `json:"hasNextPage"`
				} `json:"pageInfo"`
				Activities []struct {
					ID        int       `json:"id"`
					Status    string    `json:"status"`
					Progress  string    `json:"progress"`
					CreatedAt int64     `json:"createdAt"`
					SiteURL   string    `json:"siteUrl"`
					Media     *rawMedia `json:"media"`
				} `json:"activities"`
			} `json:"Page"`
		} `json:"data"`
	}

	if err := c.doAuthQuery(ctx, token, query, vars, &resp); err != nil {
		return nil, false, err
	}

	out := make([]ListActivity, 0, len(resp.Data.Page.Activities))
	for _, a := range resp.Data.Page.Activities {
		if a.ID <= 0 {
			continue
		}
		var m *Media
		if a.Media != nil && a.Media.ID > 0 {
			norm := a.Media.normalize()
			m = &norm
		}
		out = append(out, ListActivity{
			ID:        a.ID,
			Status:    a.Status,
			Progress:  a.Progress,
			CreatedAt: a.CreatedAt,
			SiteURL:   a.SiteURL,
			Media:     m,
		})
	}
	return out, resp.Data.Page.PageInfo.HasNextPage, nil
}

// DeleteActivity deletes a single AniList activity entry by ID.
func (c *Client) DeleteActivity(ctx context.Context, token string, activityID int) (bool, error) {
	if strings.TrimSpace(token) == "" {
		return false, ErrUnauthorized
	}
	if activityID <= 0 {
		return false, errors.New("valid activity id is required")
	}

	const mutation = `mutation ($id: Int) {
		DeleteActivity(id: $id) {
			deleted
		}
	}`
	var resp struct {
		Data struct {
			Del struct {
				Deleted bool `json:"deleted"`
			} `json:"DeleteActivity"`
		} `json:"data"`
	}
	if err := c.doAuthMutation(ctx, token, mutation, map[string]any{"id": activityID}, &resp); err != nil {
		return false, err
	}
	return resp.Data.Del.Deleted, nil
}

// DeleteMediaActivities deletes all ANIME_LIST activities for (userID, mediaID)
// using aliased GraphQL mutation batches so AniList's profile feed is cleaned too.
func (c *Client) DeleteMediaActivities(ctx context.Context, token string, userID, mediaID int) (int, error) {
	if strings.TrimSpace(token) == "" {
		return 0, ErrUnauthorized
	}
	if mediaID <= 0 {
		return 0, nil
	}
	if userID <= 0 {
		uid, err := c.ViewerID(ctx, token)
		if err != nil {
			return 0, err
		}
		userID = uid
	}

	var ids []int
	for page := 1; page <= 5; page++ {
		acts, hasNext, err := c.UserActivities(ctx, token, userID, mediaID, page, 50)
		if err != nil {
			return 0, err
		}
		for _, a := range acts {
			if a.ID > 0 {
				ids = append(ids, a.ID)
			}
		}
		if !hasNext || len(acts) == 0 {
			break
		}
	}
	if len(ids) == 0 {
		return 0, nil
	}

	const batchSize = 15
	deletedCount := 0
	for start := 0; start < len(ids); start += batchSize {
		end := min(start+batchSize, len(ids))
		batch := ids[start:end]

		var b strings.Builder
		b.WriteString("mutation {\n")
		for i, id := range batch {
			fmt.Fprintf(&b, "  d%d: DeleteActivity(id: %d) { deleted }\n", i, id)
		}
		b.WriteString("}")

		var resp struct {
			Data map[string]struct {
				Deleted bool `json:"deleted"`
			} `json:"data"`
		}
		if err := c.doAuthMutation(ctx, token, b.String(), nil, &resp); err != nil {
			// Fallback to individual deletes if a batch fails partially or is rejected.
			for _, id := range batch {
				if ok, dErr := c.DeleteActivity(ctx, token, id); dErr == nil && ok {
					deletedCount++
				} else if dErr != nil && deletedCount == 0 {
					return deletedCount, dErr
				}
			}
			continue
		}
		for _, res := range resp.Data {
			if res.Deleted {
				deletedCount++
			}
		}
	}
	return deletedCount, nil
}

// UserMediaStateByID fetches the authenticated user's favorite flag and list entry for one anime.
func (c *Client) UserMediaStateByID(ctx context.Context, token string, mediaID int) (UserMediaState, error) {
	if strings.TrimSpace(token) == "" {
		return UserMediaState{}, ErrUnauthorized
	}
	if mediaID <= 0 {
		return UserMediaState{}, nil
	}

	const query = `query ($id: Int) {
		Media(id: $id, type: ANIME) {
			isFavourite
			mediaListEntry {
				id
				mediaId
				status
				progress
				score(format: POINT_10_DECIMAL)
				repeat
				priority
				private
				hiddenFromStatusLists
				customLists
				startedAt { year month day }
				completedAt { year month day }
				notes
				createdAt
				updatedAt
			}
		}
	}`
	var resp struct {
		Data struct {
			Media *struct {
				IsFavourite    bool               `json:"isFavourite"`
				MediaListEntry *rawMediaListEntry `json:"mediaListEntry"`
			} `json:"Media"`
		} `json:"data"`
	}
	if err := c.doAuthQuery(ctx, token, query, map[string]any{"id": mediaID}, &resp); err != nil {
		return UserMediaState{}, err
	}
	if resp.Data.Media == nil {
		return UserMediaState{}, nil
	}
	st := UserMediaState{IsFavourite: resp.Data.Media.IsFavourite}
	if e := resp.Data.Media.MediaListEntry; e != nil && e.ID > 0 {
		norm := e.normalize()
		st.MediaListEntry = &norm
	}
	return st, nil
}

func (c *Client) doAuthQuery(ctx context.Context, token, query string, vars map[string]any, dst any) error {
	bodyBytes, err := json.Marshal(gqlRequest{
		Query:     query,
		Variables: vars,
	})
	if err != nil {
		return fmt.Errorf("marshal anilist query: %w", err)
	}

	resp, err := httpx.DoWithRetry(ctx, c.httpClient, c.retry, func(reqCtx context.Context) (*http.Request, error) {
		req, reqErr := http.NewRequestWithContext(reqCtx, http.MethodPost, c.endpoint, bytes.NewReader(bodyBytes))
		if reqErr != nil {
			return nil, fmt.Errorf("build anilist request: %w", reqErr)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json")
		req.Header.Set("Authorization", "Bearer "+token)
		return req, nil
	})
	if err != nil {
		if strings.Contains(err.Error(), "status 429") {
			return ErrRateLimited
		}
		return fmt.Errorf("anilist auth request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	return decodeAniListResponse(resp, dst)
}

func (c *Client) doAuthMutation(ctx context.Context, token, query string, vars map[string]any, dst any) error {
	bodyBytes, err := json.Marshal(gqlRequest{
		Query:     query,
		Variables: vars,
	})
	if err != nil {
		return fmt.Errorf("marshal anilist mutation: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(bodyBytes))
	if err != nil {
		return fmt.Errorf("build anilist mutation: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("anilist mutation request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	return decodeAniListResponse(resp, dst)
}

func decodeAniListResponse(resp *http.Response, dst any) error {
	if resp.StatusCode == http.StatusUnauthorized {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return ErrUnauthorized
	}
	if resp.StatusCode == http.StatusTooManyRequests {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return ErrRateLimited
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxRespBytes+1))
	if err != nil {
		return fmt.Errorf("read anilist response: %w", err)
	}
	if len(data) > maxRespBytes {
		return fmt.Errorf("anilist response exceeds %d bytes", maxRespBytes)
	}
	var gqlErr struct {
		Errors []struct {
			Message string `json:"message"`
			Status  int    `json:"status"`
		} `json:"errors"`
	}
	if json.Unmarshal(data, &gqlErr) == nil && len(gqlErr.Errors) > 0 {
		if gqlErr.Errors[0].Status == http.StatusUnauthorized {
			return ErrUnauthorized
		}
		if gqlErr.Errors[0].Status == http.StatusTooManyRequests {
			return ErrRateLimited
		}
		return fmt.Errorf("anilist graphql error: %s", gqlErr.Errors[0].Message)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("anilist HTTP %d", resp.StatusCode)
	}
	if err := json.Unmarshal(data, dst); err != nil {
		return fmt.Errorf("decode anilist response: %w", err)
	}
	return nil
}
