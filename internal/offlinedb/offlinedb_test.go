// SPDX-FileCopyrightText: 2026 ani-web contributors
// SPDX-License-Identifier: GPL-3.0-or-later

package offlinedb_test

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Cat-Ling/ani-web/internal/offlinedb"
	"github.com/klauspost/compress/zstd"
)

const sampleJSONL = `{"lastUpdate":"2026-07-04"}
{"sources":["https://anilist.co/anime/154587","https://myanimelist.net/anime/52991"],"title":"Frieren: Beyond Journey's End","type":"TV","episodes":28,"status":"FINISHED","animeSeason":{"season":"FALL","year":2023},"picture":"https://cdn.example/frieren.jpg","thumbnail":"https://cdn.example/frieren-t.jpg","duration":{"value":1440,"unit":"SECONDS"},"score":{"arithmeticGeometricMean":9.1},"synonyms":["Sousou no Frieren"],"studios":["madhouse"],"tags":["adventure","fantasy"],"relatedAnime":["https://myanimelist.net/anime/59978"]}
{"sources":["https://anilist.co/anime/182255","https://myanimelist.net/anime/59978"],"title":"Frieren Season 2","type":"TV","episodes":10,"status":"UPCOMING","animeSeason":{"season":"WINTER","year":2026},"picture":"https://cdn.example/frieren2.jpg","duration":{"value":1440,"unit":"SECONDS"},"score":{"arithmeticMean":8.7},"synonyms":["Sousou no Frieren 2nd Season"],"studios":["madhouse"],"tags":["adventure"],"relatedAnime":["https://anilist.co/anime/154587"]}
{"sources":["https://anilist.co/anime/999001","https://myanimelist.net/anime/999001"],"title":"Adult Example","type":"OVA","episodes":2,"status":"FINISHED","animeSeason":{"season":"SPRING","year":2024},"picture":"https://cdn.example/nsfw.jpg","duration":{"value":1200,"unit":"SECONDS"},"score":{"median":6.5},"synonyms":["Restricted OVA"],"studios":["studio x"],"tags":["hentai","adult audience only"],"relatedAnime":[]}
`

const sampleMinifiedJSON = `{"lastUpdate":"2026-07-05","data":[` +
	`{"sources":["https://anilist.co/anime/21","https://myanimelist.net/anime/21"],"title":"One Piece","type":"TV","episodes":1100,"status":"ONGOING","animeSeason":{"season":"FALL","year":1999},"picture":"https://cdn.example/op.jpg","duration":{"value":24,"unit":"MINUTES"},"score":{"arithmeticMean":8.7},"synonyms":["ONE PIECE"],"studios":["toei animation"],"tags":["action","adventure"],"relatedAnime":[]}` +
	`]}`

func compressZstd(t *testing.T, data []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw, err := zstd.NewWriter(&buf)
	if err != nil {
		t.Fatalf("zstd.NewWriter: %v", err)
	}
	if _, err := zw.Write(data); err != nil {
		t.Fatalf("zstd write: %v", err)
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("zstd close: %v", err)
	}
	return buf.Bytes()
}

func TestParseStreamJSONLZstdAndFullJSON(t *testing.T) {
	t.Parallel()

	zstPayload := compressZstd(t, []byte(sampleJSONL))
	recs, lastUpd, err := offlinedb.ParseStream(bytes.NewReader(zstPayload))
	if err != nil {
		t.Fatalf("ParseStream(zstd jsonl): %v", err)
	}
	if lastUpd != "2026-07-04" || len(recs) != 3 {
		t.Fatalf("unexpected ParseStream result: lastUpd=%q len=%d", lastUpd, len(recs))
	}
	if recs[0].AniListID != 154587 || recs[0].MALID != 52991 || recs[0].DurationMin != 24 || recs[0].AverageScore != 91 {
		t.Fatalf("unexpected first record: %+v", recs[0])
	}
	// Cross-referenced relatedAnime via MAL URL resolves to AniList ID 182255.
	if len(recs[0].RelatedAniListIDs) != 1 || recs[0].RelatedAniListIDs[0] != 182255 {
		t.Fatalf("expected cross-referenced RelatedAniListIDs=[182255], got %+v", recs[0].RelatedAniListIDs)
	}
	if !recs[2].IsAdult || recs[0].IsAdult {
		t.Fatalf("adult classification mismatch: sfw=%v adult=%v", recs[0].IsAdult, recs[2].IsAdult)
	}

	jsonRecs, jsonUpd, err := offlinedb.ParseStream(strings.NewReader(sampleMinifiedJSON))
	if err != nil || jsonUpd != "2026-07-05" || len(jsonRecs) != 1 || jsonRecs[0].Status != "RELEASING" {
		t.Fatalf("ParseStream(minified json) failed: recs=%+v upd=%q err=%v", jsonRecs, jsonUpd, err)
	}
}

func TestStoreIndexSearchPersistAndConditionalUpdate(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	var version atomic.Int32
	version.Store(1)
	v1Bytes := compressZstd(t, []byte(sampleJSONL))
	v2Bytes := compressZstd(t, []byte(sampleMinifiedJSON))

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if version.Load() == 1 {
			if r.Header.Get("If-None-Match") == `"v1"` {
				w.WriteHeader(http.StatusNotModified)
				return
			}
			w.Header().Set("ETag", `"v1"`)
			_, _ = w.Write(v1Bytes)
			return
		}
		if r.Header.Get("If-None-Match") == `"v2"` {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("ETag", `"v2"`)
		_, _ = w.Write(v2Bytes)
	}))
	defer srv.Close()

	store := offlinedb.NewStore(offlinedb.Config{
		CacheDir:       dir,
		SourceURL:      srv.URL + "/anime-offline-database.jsonl.zst",
		UpdateInterval: time.Hour,
		MinRecords:     1,
		HTTPClient:     srv.Client(),
	})

	updated, err := store.CheckAndUpdate(context.Background())
	if err != nil || !updated {
		t.Fatalf("initial CheckAndUpdate = (%v, %v), want (true, nil)", updated, err)
	}

	// Second check returns 304 Not Modified without rewriting index.
	updated2, err := store.CheckAndUpdate(context.Background())
	if err != nil || updated2 {
		t.Fatalf("conditional 304 CheckAndUpdate = (%v, %v), want (false, nil)", updated2, err)
	}

	// O(1) lookup, related lookup, NSFW isolation, and token search.
	rec, ok := store.ByAniListID(154587)
	if !ok || rec.Title != "Frieren: Beyond Journey's End" {
		t.Fatalf("ByAniListID(154587) = (%+v, %v)", rec, ok)
	}
	if _, okMal := store.ByMALID(52991); !okMal {
		t.Fatal("expected ByMALID(52991) hit")
	}
	if rel := store.RelatedByAniListID(154587, false, 5); len(rel) != 1 || rel[0].AniListID != 182255 {
		t.Fatalf("RelatedByAniListID mismatch: %+v", rel)
	}

	sfwSearch := store.Search(offlinedb.SearchFilter{Query: "Restricted", AllowNSFW: false})
	if len(sfwSearch.Records) != 0 {
		t.Fatalf("expected adult entry hidden when AllowNSFW=false, got %+v", sfwSearch.Records)
	}
	nsfwSearch := store.Search(offlinedb.SearchFilter{Query: "Restricted", AllowNSFW: true, AdultOnly: true})
	if len(nsfwSearch.Records) != 1 || nsfwSearch.Records[0].AniListID != 999001 {
		t.Fatalf("expected adult entry when AllowNSFW+AdultOnly, got %+v", nsfwSearch.Records)
	}

	synSearch := store.Search(offlinedb.SearchFilter{Query: "Sousou Frieren", AllowNSFW: false})
	if len(synSearch.Records) == 0 || synSearch.Records[0].AniListID != 154587 {
		t.Fatalf("expected synonym token search to rank Frieren first, got %+v", synSearch.Records)
	}

	// Reload from compiled index.gob.zst on disk with zero network.
	reloaded := offlinedb.NewStore(offlinedb.Config{
		CacheDir: dir,
	})
	if err := reloaded.LoadLocal(); err != nil || !reloaded.Ready() {
		t.Fatalf("reloaded LoadLocal failed: ready=%v err=%v", reloaded.Ready(), err)
	}
	if r2, ok2 := reloaded.ByAniListID(154587); !ok2 || r2.MALID != 52991 {
		t.Fatalf("reloaded index lookup mismatch: %+v (%v)", r2, ok2)
	}

	// Concurrent reads while hot-swapping snapshot to v2 under -race.
	version.Store(2)
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 20; j++ {
				_ = store.Search(offlinedb.SearchFilter{Query: "Frieren"})
				_, _ = store.ByAniListID(154587)
				_ = store.Status()
			}
		}()
	}
	updated3, err := store.CheckAndUpdate(context.Background())
	wg.Wait()
	if err != nil || !updated3 {
		t.Fatalf("v2 CheckAndUpdate = (%v, %v), want (true, nil)", updated3, err)
	}
	if op, ok := store.ByAniListID(21); !ok || op.Title != "One Piece" {
		t.Fatalf("expected hot-swapped v2 One Piece record, got (%+v, %v)", op, ok)
	}
}

func TestSmokeRealOfflineDB(t *testing.T) {
	seed := os.Getenv("ANI_WEB_SMOKE_OFFLINEDB")
	if seed == "" {
		t.Skip("set ANI_WEB_SMOKE_OFFLINEDB to run real release smoke test")
	}
	dir := t.TempDir()
	st := offlinedb.NewStore(offlinedb.Config{
		CacheDir:  dir,
		SeedPaths: []string{seed},
	})
	t0 := time.Now()
	if err := st.LoadLocal(); err != nil {
		t.Fatalf("LoadLocal seed: %v", err)
	}
	compileDur := time.Since(t0)

	info := st.Status()
	idxPath := filepath.Join(dir, "offlinedb", "index.gob.zst")
	fi, err := os.Stat(idxPath)
	if err != nil {
		t.Fatalf("stat compiled index: %v", err)
	}

	st2 := offlinedb.NewStore(offlinedb.Config{CacheDir: dir})
	t1 := time.Now()
	if err := st2.LoadLocal(); err != nil {
		t.Fatalf("reload compiled index: %v", err)
	}
	reloadDur := time.Since(t1)

	t2 := time.Now()
	rec, ok := st2.ByAniListID(154587)
	idDur := time.Since(t2)
	if !ok || !strings.Contains(strings.ToLower(rec.Title), "frieren") {
		t.Fatalf("ByAniListID(154587) = (%+v, %v)", rec, ok)
	}

	t3 := time.Now()
	sres := st2.Search(offlinedb.SearchFilter{Query: "Frieren", PerPage: 10})
	searchDur := time.Since(t3)
	if len(sres.Records) == 0 {
		t.Fatalf("expected search hits for Frieren")
	}

	t.Logf("records=%d last_update=%s compiled_bytes=%d compile=%s reload=%s id_lookup=%s search=%s top_hit=%q",
		info.Records, info.LastUpdate, fi.Size(), compileDur, reloadDur, idDur, searchDur, sres.Records[0].Title)
}
