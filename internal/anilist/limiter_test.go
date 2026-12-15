// SPDX-FileCopyrightText: 2026 ani-web contributors
// SPDX-License-Identifier: GPL-3.0-or-later

package anilist_test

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
	"github.com/Cat-Ling/ani-web/internal/offlinedb"
)

func TestRateSchedulerPriorityCancelAndBacklog(t *testing.T) {
	t.Parallel()

	// Allow 1 immediate burst token and 1 token/50ms thereafter (~1200 rpm) so tests run fast.
	sched := anilist.NewRateScheduler(1200, 1)
	if err := sched.Acquire(context.Background(), anilist.PriorityNormal); err != nil {
		t.Fatalf("initial burst acquire failed: %v", err)
	}

	// Queue a Low priority waiter, then a High priority waiter: High must wake first.
	var mu sync.Mutex
	order := []string{}
	var wg sync.WaitGroup
	wg.Add(3)

	go func() {
		defer wg.Done()
		if err := sched.Acquire(context.Background(), anilist.PriorityLow); err == nil {
			mu.Lock()
			order = append(order, "low")
			mu.Unlock()
		}
	}()
	time.Sleep(5 * time.Millisecond)
	go func() {
		defer wg.Done()
		if err := sched.Acquire(context.Background(), anilist.PriorityHigh); err == nil {
			mu.Lock()
			order = append(order, "high")
			mu.Unlock()
		}
	}()

	cancelCtx, cancel := context.WithCancel(context.Background())
	go func() {
		defer wg.Done()
		err := sched.Acquire(cancelCtx, anilist.PriorityNormal)
		if !errors.Is(err, context.Canceled) {
			t.Errorf("expected context.Canceled for cancelled waiter, got %v", err)
		}
	}()
	time.Sleep(5 * time.Millisecond)
	cancel()
	wg.Wait()

	mu.Lock()
	defer mu.Unlock()
	if len(order) != 2 || order[0] != "high" || order[1] != "low" {
		t.Fatalf("expected priority order [high low], got %v", order)
	}
}

func TestRateScheduler429BackoffAndCircuitBreakerOfflineFallback(t *testing.T) {
	t.Parallel()

	var upstreamHits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		upstreamHits.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	client := anilist.NewClient(srv.URL, srv.Client())
	sched := anilist.NewRateScheduler(6000, 100)
	client.SetScheduler(sched)

	db := offlinedb.NewStore(offlinedb.Config{})
	db.LoadFromRecords([]offlinedb.Record{
		{
			AniListID:    154587,
			MALID:        52991,
			Title:        "Frieren: Beyond Journey's End",
			Format:       "TV",
			Status:       "FINISHED",
			Episodes:     28,
			AverageScore: 91,
			PosterURL:    "https://cdn.example/frieren.jpg",
			Tags:         []string{"Adventure", "Fantasy"},
		},
	}, "2026-07-04")
	client.SetOfflineDB(db)

	// Calling MediaDetailByID when AniList returns 500s falls back cleanly to offlineDB.
	m, ok, err := client.MediaDetailByID(context.Background(), 154587)
	if err != nil || !ok || m.ID != 154587 || m.IDMal != 52991 {
		t.Fatalf("expected offline fallback MediaDetailByID, got m=%+v ok=%v err=%v", m, ok, err)
	}

	// Circuit breaker should now be open after >=4 failed retry attempts, so subsequent
	// Trending/Search fallbacks do not even touch upstream.
	hitsAfterFirst := upstreamHits.Load()
	trending, tErr := client.Trending(context.Background(), 10, false)
	if tErr != nil || len(trending) != 1 || trending[0].ID != 154587 {
		t.Fatalf("expected offline fallback Trending, got %+v (err=%v)", trending, tErr)
	}
	if upstreamHits.Load() != hitsAfterFirst {
		t.Fatalf("expected open circuit breaker to short-circuit upstream hits (before=%d after=%d)", hitsAfterFirst, upstreamHits.Load())
	}
	if !client.SchedulerStats().CircuitOpen {
		t.Fatal("expected SchedulerStats().CircuitOpen == true")
	}

	// Verify Retry-After observation pauses future scheduler acquisition.
	r429 := &http.Response{
		StatusCode: http.StatusTooManyRequests,
		Header:     http.Header{"Retry-After": []string{"2"}, "X-RateLimit-Remaining": []string{"0"}},
	}
	sched.ObserveResponse(r429)
	if sched.Stats().BlockedUntilUnix == 0 {
		t.Fatal("expected BlockedUntilUnix set after 429 Retry-After")
	}
}
