// SPDX-FileCopyrightText: 2026 ani-web contributors
// SPDX-License-Identifier: GPL-3.0-or-later

package providers_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Cat-Ling/ani-web/internal/anilist"
	"github.com/Cat-Ling/ani-web/internal/miruro"
	"github.com/Cat-Ling/ani-web/internal/offlinedb"
	"github.com/Cat-Ling/ani-web/internal/providers"
)

type mockProvider struct {
	id      string
	name    string
	adult   bool
	results []providers.SearchResult
	called  bool
}

func (m *mockProvider) ID() string   { return m.id }
func (m *mockProvider) Name() string { return m.name }
func (m *mockProvider) Adult() bool  { return m.adult }
func (m *mockProvider) Search(_ context.Context, _ string) ([]providers.SearchResult, error) {
	m.called = true
	return m.results, nil
}
func (m *mockProvider) Episodes(_ context.Context, _ string) ([]miruro.EpisodeInfo, error) {
	return nil, nil
}
func (m *mockProvider) Streams(_ context.Context, _, _, _ string) ([]miruro.Stream, error) {
	return nil, nil
}

func TestParseAndFormatShowID(t *testing.T) {
	pid, raw := providers.ParseShowID("abc123")
	if pid != "miruro" || raw != "abc123" {
		t.Fatalf("expected miruro/abc123, got %s/%s", pid, raw)
	}
	pid, raw = providers.ParseShowID("custom18:slug-99")
	if pid != "custom18" || raw != "slug-99" {
		t.Fatalf("expected custom18/slug-99, got %s/%s", pid, raw)
	}
	if got := providers.FormatShowID("miruro", "abc123"); got != "abc123" {
		t.Fatalf("expected bare miruro id, got %s", got)
	}
	if got := providers.FormatShowID("custom18", "slug-99"); got != "custom18:slug-99" {
		t.Fatalf("expected prefixed id, got %s", got)
	}
}

func TestResolverRejectsFalsePositivesAndIsolatesAdult(t *testing.T) {
	sfw := &mockProvider{
		id:    "miruro",
		name:  "Miruro",
		adult: false,
		results: []providers.SearchResult{
			{ID: "wrong-1", Title: "Completely Unrelated Popular Shonen"},
		},
	}
	reg := providers.NewRegistry(sfw)
	res := providers.NewResolver(reg, nil)

	// 1. SFW unrelated hit must be rejected (no false positive).
	_, err := res.Resolve(context.Background(), providers.ResolveRequest{Title: "Frieren: Beyond Journey's End"})
	if !errors.Is(err, providers.ErrNotFound) {
		t.Fatalf("expected ErrNotFound for unrelated SFW hit, got %v", err)
	}

	// 2. Adult title must NEVER touch SFW provider.
	sfw.called = false
	adultTrue := true
	out, err := res.Resolve(context.Background(), providers.ResolveRequest{Title: "Adult OVA Title", IsAdult: &adultTrue})
	if !errors.Is(err, providers.ErrNotFound) {
		t.Fatalf("expected ErrNotFound when no adult provider registered, got %v", err)
	}
	if sfw.called {
		t.Fatalf("adult resolution must never query SFW providers")
	}
	if len(out.ProvidersChecked) != 0 {
		t.Fatalf("expected 0 providers checked, got %v", out.ProvidersChecked)
	}

	// 3. Registered adult provider resolves cleanly with prefixed ID.
	adultProv := &mockProvider{
		id:    "custom18",
		name:  "Custom 18+",
		adult: true,
		results: []providers.SearchResult{
			{ID: "ova-1", Title: "Adult OVA Title"},
		},
	}
	reg.Register(adultProv)
	matched, err := res.Resolve(context.Background(), providers.ResolveRequest{Title: "Adult OVA Title", IsAdult: &adultTrue})
	if err != nil {
		t.Fatalf("unexpected error resolving adult title: %v", err)
	}
	if matched.ShowID != "custom18:ova-1" || matched.ProviderID != "custom18" {
		t.Fatalf("unexpected match: %+v", matched)
	}
}

type slowCountProvider struct {
	searches atomic.Int32
	results  []providers.SearchResult
}

func (p *slowCountProvider) ID() string   { return "miruro" }
func (p *slowCountProvider) Name() string { return "Miruro" }
func (p *slowCountProvider) Adult() bool  { return false }
func (p *slowCountProvider) Search(context.Context, string) ([]providers.SearchResult, error) {
	p.searches.Add(1)
	time.Sleep(25 * time.Millisecond)
	return p.results, nil
}
func (p *slowCountProvider) Episodes(context.Context, string) ([]miruro.EpisodeInfo, error) {
	return nil, nil
}
func (p *slowCountProvider) Streams(context.Context, string, string, string) ([]miruro.Stream, error) {
	return nil, nil
}

func TestResolverCachesHitsAndDeduplicatesConcurrentLookups(t *testing.T) {
	t.Parallel()

	prov := &slowCountProvider{
		results: []providers.SearchResult{
			{ID: "show-99", AniListID: "99", Title: "Sample Show"},
		},
	}
	reg := providers.NewRegistry(prov)
	res := providers.NewResolver(reg, nil)

	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			got, err := res.Resolve(context.Background(), providers.ResolveRequest{
				AniListID: "99",
				Title:     "Sample Show",
			})
			if err != nil || got.ShowID != "show-99" {
				t.Errorf("concurrent resolve unexpected result: %+v err=%v", got, err)
			}
		}()
	}
	wg.Wait()

	if prov.searches.Load() != 1 {
		t.Fatalf("expected 1 singleflight search across 8 concurrent callers, got %d", prov.searches.Load())
	}

	// Sequential cached repeat must not call provider again.
	got2, err := res.Resolve(context.Background(), providers.ResolveRequest{
		AniListID: "99",
		Title:     "Sample Show",
	})
	if err != nil || got2.ShowID != "show-99" || prov.searches.Load() != 1 {
		t.Fatalf("expected cached hit without extra search, got searches=%d err=%v", prov.searches.Load(), err)
	}
}

func TestResolverUsesOfflineDBWithoutAniListCalls(t *testing.T) {
	t.Parallel()

	alSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected AniList HTTP request when offlineDB has record")
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer alSrv.Close()

	adultProv := &mockProvider{
		id:    "adultp",
		name:  "AdultP",
		adult: true,
		results: []providers.SearchResult{
			{ID: "ad-55", Title: "Secret OVA Alias", Adult: true},
		},
	}
	reg := providers.NewRegistry(adultProv)
	alClient := anilist.NewClient(alSrv.URL, alSrv.Client())
	res := providers.NewResolver(reg, alClient)

	db := offlinedb.NewStore(offlinedb.Config{})
	db.LoadFromRecords([]offlinedb.Record{
		{
			AniListID: 55501,
			Title:     "Official Display Name",
			Synonyms:  []string{"Secret OVA Alias"},
			IsAdult:   true,
		},
	}, "2026-07-04")
	res.SetOfflineDB(db)

	got, err := res.Resolve(context.Background(), providers.ResolveRequest{
		AniListID: "55501",
		Title:     "Official Display Name",
	})
	if err != nil {
		t.Fatalf("Resolve failed: %v", err)
	}
	if got.ShowID != "adultp:ad-55" || !adultProv.called {
		t.Fatalf("expected adultp match via offlineDB synonym with zero AniList hits, got %+v", got)
	}
}
