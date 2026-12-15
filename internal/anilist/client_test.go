// SPDX-FileCopyrightText: 2026 ani-web contributors
// SPDX-License-Identifier: GPL-3.0-or-later

package anilist

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestNormalizeFiltersNonAnimeRelationsAndRecommendations(t *testing.T) {
	var raw rawMedia
	raw.ID = 207329
	raw.Title.English = "The Laid-Off Cheat-Granting Mage Enjoys a Second Lease on Life"
	raw.Format = "TV"

	raw.Relations.Edges = []struct {
		RelationType string        `json:"relationType"`
		Node         rawShortMedia `json:"node"`
	}{
		{
			RelationType: "ALTERNATIVE",
			Node: rawShortMedia{
				ID:     207330,
				Type:   "MANGA",
				Format: "NOVEL",
			},
		},
		{
			RelationType: "ADAPTATION",
			Node: rawShortMedia{
				ID:     161741,
				Type:   "MANGA",
				Format: "MANGA",
			},
		},
		{
			RelationType: "SEQUEL",
			Node: rawShortMedia{
				ID:     999999,
				Type:   "ANIME",
				Format: "TV",
			},
		},
	}

	raw.Recommendations.Nodes = []struct {
		MediaRecommendation *rawShortMedia `json:"mediaRecommendation"`
	}{
		{
			MediaRecommendation: &rawShortMedia{
				ID:     111,
				Type:   "MANGA",
				Format: "ONE_SHOT",
			},
		},
		{
			MediaRecommendation: &rawShortMedia{
				ID:     222,
				Type:   "ANIME",
				Format: "TV",
			},
		},
	}

	norm := raw.normalize()
	if len(norm.Relations) != 1 || norm.Relations[0].ID != 999999 {
		t.Fatalf("expected only ANIME relation 999999, got %+v", norm.Relations)
	}
	if len(norm.Recommendations) != 1 || norm.Recommendations[0].ID != 222 {
		t.Fatalf("expected only ANIME recommendation 222, got %+v", norm.Recommendations)
	}
}

func TestMediaTagsFilteringAndAdvancedSearchTags(t *testing.T) {
	var hits atomic.Int32
	var lastQuery string
	var lastTags []any

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var payload struct {
			Query     string         `json:"query"`
			Variables map[string]any `json:"variables"`
		}
		_ = json.Unmarshal(body, &payload)
		lastQuery = payload.Query
		w.Header().Set("Content-Type", "application/json")
		if strings.Contains(payload.Query, "MediaTagCollection") {
			hits.Add(1)
			_, _ = io.WriteString(w, `{"data":{"MediaTagCollection":[
				{"name":"Isekai","category":"Theme-Fantasy","description":"Reincarnated","isAdult":false},
				{"name":"Explicit","category":"Sexual Content","description":"NSFW","isAdult":true}
			]}}`)
			return
		}
		if tags, ok := payload.Variables["tags"].([]any); ok {
			lastTags = tags
		}
		_, _ = io.WriteString(w, `{"data":{"Page":{"pageInfo":{"currentPage":1,"hasNextPage":false},"media":[]}}}`)
	}))
	defer srv.Close()

	client := NewClient(srv.URL, srv.Client())
	ctx := context.Background()

	sfwTags, err := client.MediaTags(ctx, false)
	if err != nil {
		t.Fatalf("MediaTags(false): %v", err)
	}
	if len(sfwTags) != 1 || sfwTags[0].Name != "Isekai" {
		t.Fatalf("expected only non-adult tag Isekai, got %+v", sfwTags)
	}

	allTags, err := client.MediaTags(ctx, true)
	if err != nil {
		t.Fatalf("MediaTags(true): %v", err)
	}
	if len(allTags) != 2 || hits.Load() != 1 {
		t.Fatalf("expected 2 cached tags with 1 upstream call, got len=%d hits=%d", len(allTags), hits.Load())
	}

	if _, err := client.AdvancedSearch(ctx, SearchFilter{Tags: []string{"Isekai", "Time Loop"}}); err != nil {
		t.Fatalf("AdvancedSearch with tags: %v", err)
	}
	if !strings.Contains(lastQuery, "tag_in: $tags") || len(lastTags) != 2 {
		t.Fatalf("expected tag_in query variable sent, query=%q vars=%+v", lastQuery, lastTags)
	}

	// AdultOnly=true with AllowNSFW=true filters isAdult: true; AllowNSFW=false enforces isAdult: false.
	if _, err := client.AdvancedSearch(ctx, SearchFilter{AllowNSFW: true, AdultOnly: true}); err != nil {
		t.Fatalf("AdvancedSearch(AllowNSFW=true, AdultOnly=true): %v", err)
	}
	if !strings.Contains(lastQuery, "isAdult: true") {
		t.Fatalf("expected isAdult: true when AllowNSFW && AdultOnly, got query=%q", lastQuery)
	}

	if _, err := client.AdvancedSearch(ctx, SearchFilter{AllowNSFW: false, AdultOnly: true}); err != nil {
		t.Fatalf("AdvancedSearch(AllowNSFW=false, AdultOnly=true): %v", err)
	}
	if !strings.Contains(lastQuery, "isAdult: false") || strings.Contains(lastQuery, "isAdult: true") {
		t.Fatalf("expected isAdult: false enforced when AllowNSFW=false, got query=%q", lastQuery)
	}
}

func TestUserMediaListsChunkedAndExtendedFields(t *testing.T) {
	t.Parallel()

	var chunkCalls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var req struct {
			Variables map[string]any `json:"variables"`
		}
		_ = json.Unmarshal(body, &req)
		chunk := int(req.Variables["chunk"].(float64))
		chunkCalls.Add(1)

		w.Header().Set("Content-Type", "application/json")
		if chunk == 1 {
			_, _ = io.WriteString(w, `{"data":{"MediaListCollection":{"hasNextChunk":true,"lists":[{"name":"Watching","status":"CURRENT","isCustomList":false,"entries":[{"id":1,"mediaId":10,"status":"CURRENT","progress":3,"score":8.5,"repeat":1,"priority":4,"private":true,"hiddenFromStatusLists":true,"customLists":{"FavoritesPlus":true},"startedAt":{"year":2026,"month":1,"day":2},"notes":"peak","createdAt":100,"updatedAt":200,"media":{"id":10,"title":{"romaji":"Show A","english":"Show A"},"format":"TV","status":"RELEASING","episodes":12}}]}]}}}`)
			return
		}
		_, _ = io.WriteString(w, `{"data":{"MediaListCollection":{"hasNextChunk":false,"lists":[{"name":"Watching","status":"CURRENT","isCustomList":false,"entries":[{"id":2,"mediaId":20,"status":"CURRENT","progress":1,"score":9,"repeat":0,"completedAt":{"year":2026,"month":2,"day":3},"media":{"id":20,"title":{"romaji":"Show B","english":"Show B"},"format":"TV","status":"FINISHED","episodes":1}}]}]}}}`)
	}))
	defer srv.Close()

	client := NewClient(srv.URL, srv.Client())
	groups, err := client.UserMediaLists(context.Background(), "tok", 42, "")
	if err != nil {
		t.Fatalf("UserMediaLists: %v", err)
	}
	if chunkCalls.Load() != 2 {
		t.Fatalf("chunkCalls = %d, want 2", chunkCalls.Load())
	}
	if len(groups) != 1 || len(groups[0].Entries) != 2 {
		t.Fatalf("expected 1 merged group with 2 entries, got %+v", groups)
	}
	first := groups[0].Entries[0]
	if !first.Private || !first.HiddenFromStatusLists || first.Priority != 4 || !first.CustomLists["FavoritesPlus"] {
		t.Fatalf("extended entry fields not decoded: %+v", first)
	}
	if first.StartedAt == nil || first.StartedAt.Year != 2026 || first.StartedAt.Month != 1 || first.StartedAt.Day != 2 {
		t.Fatalf("startedAt mismatch: %+v", first.StartedAt)
	}
}

func TestSaveMediaListEntryRoundingAndExtendedFields(t *testing.T) {
	t.Parallel()

	var capturedVars map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var req struct {
			Variables map[string]any `json:"variables"`
		}
		_ = json.Unmarshal(body, &req)
		capturedVars = req.Variables
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"data":{"SaveMediaListEntry":{"id":5,"mediaId":100,"status":"COMPLETED","progress":12,"score":8.2,"repeat":1,"priority":5,"private":true,"hiddenFromStatusLists":true,"customLists":{"Top":true},"startedAt":{"year":2026,"month":1,"day":5},"completedAt":{"year":2026,"month":2,"day":10},"notes":"done","createdAt":10,"updatedAt":20,"media":{"id":100,"title":{"english":"Tested"}}}}} `)
	}))
	defer srv.Close()

	client := NewClient(srv.URL, srv.Client())
	score := 8.2
	priv := true
	hidden := true
	prio := 5
	custom := []string{"Top"}
	entry, err := client.SaveMediaListEntry(context.Background(), "tok", SaveListInput{
		MediaID:               100,
		Status:                "COMPLETED",
		Score:                 &score,
		Priority:              &prio,
		Private:               &priv,
		HiddenFromStatusLists: &hidden,
		CustomLists:           &custom,
		StartedAt:             &FuzzyDate{Year: 2026, Month: 1, Day: 5},
		CompletedAt:           &FuzzyDate{Year: 2026, Month: 2, Day: 10},
	})
	if err != nil {
		t.Fatalf("SaveMediaListEntry 8.2: %v", err)
	}
	if int(capturedVars["scoreRaw"].(float64)) != 82 {
		t.Fatalf("scoreRaw for 8.2 = %v, want 82", capturedVars["scoreRaw"])
	}
	if capturedVars["private"] != true || capturedVars["hiddenFromStatusLists"] != true || int(capturedVars["priority"].(float64)) != 5 {
		t.Fatalf("missing extended save variables: %+v", capturedVars)
	}
	if !entry.Private || entry.Priority != 5 {
		t.Fatalf("unexpected decoded entry: %+v", entry)
	}

	score = 8.9
	if _, err := client.SaveMediaListEntry(context.Background(), "tok", SaveListInput{MediaID: 100, Score: &score}); err != nil {
		t.Fatalf("SaveMediaListEntry 8.9: %v", err)
	}
	if int(capturedVars["scoreRaw"].(float64)) != 89 {
		t.Fatalf("scoreRaw for 8.9 = %v, want 89", capturedVars["scoreRaw"])
	}
}

func TestUserActivitiesAndDeleteMediaActivities(t *testing.T) {
	t.Parallel()

	var deleteQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var req struct {
			Query string `json:"query"`
		}
		_ = json.Unmarshal(body, &req)
		w.Header().Set("Content-Type", "application/json")
		if strings.Contains(req.Query, "activities(") {
			_, _ = io.WriteString(w, `{"data":{"Page":{"pageInfo":{"hasNextPage":false},"activities":[{"id":101,"status":"watched episode","progress":"3","createdAt":1700000000,"siteUrl":"https://anilist.co/activity/101","media":{"id":999,"title":{"english":"Sample"},"format":"TV"}},{"id":102,"status":"planned to watch","progress":"","createdAt":1699990000,"siteUrl":"https://anilist.co/activity/102","media":{"id":999,"title":{"english":"Sample"},"format":"TV"}}]}}}`)
			return
		}
		if strings.Contains(req.Query, "DeleteActivity") {
			deleteQuery = req.Query
			_, _ = io.WriteString(w, `{"data":{"a0":{"deleted":true},"a1":{"deleted":true}}}`)
			return
		}
		t.Fatalf("unexpected GraphQL query: %s", req.Query)
	}))
	defer srv.Close()

	client := NewClient(srv.URL, srv.Client())
	acts, hasNext, err := client.UserActivities(context.Background(), "tok", 42, 999, 1, 25)
	if err != nil {
		t.Fatalf("UserActivities: %v", err)
	}
	if hasNext || len(acts) != 2 || acts[0].ID != 101 {
		t.Fatalf("unexpected activities: hasNext=%v acts=%+v", hasNext, acts)
	}

	deletedCount, err := client.DeleteMediaActivities(context.Background(), "tok", 42, 999)
	if err != nil {
		t.Fatalf("DeleteMediaActivities: %v", err)
	}
	if deletedCount != 2 {
		t.Fatalf("deletedCount = %d, want 2", deletedCount)
	}
	if !strings.Contains(deleteQuery, "DeleteActivity(id: 101)") || !strings.Contains(deleteQuery, "DeleteActivity(id: 102)") {
		t.Fatalf("expected batched DeleteActivity mutation, got %s", deleteQuery)
	}
}

func TestAniListRateLimit429(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = io.WriteString(w, `{"errors":[{"message":"Too Many Requests."}]}`)
	}))
	defer srv.Close()

	client := NewClient(srv.URL, srv.Client())
	_, err := client.Viewer(context.Background(), "tok")
	if !errors.Is(err, ErrRateLimited) {
		t.Fatalf("expected ErrRateLimited on 429, got %v", err)
	}
}
