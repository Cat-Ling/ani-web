// SPDX-FileCopyrightText: 2026 ani-web contributors
// SPDX-License-Identifier: GPL-3.0-or-later

package httpx_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Cat-Ling/ani-web/internal/httpx"
)

func TestCacheLRUAndTTL(t *testing.T) {
	t.Parallel()

	c := httpx.NewCache[string](2)
	c.Set("a", "1", time.Minute)
	c.Set("b", "2", time.Minute)

	// Touch "a" so "b" becomes least recently used.
	if v, ok := c.Get("a"); !ok || v != "1" {
		t.Fatalf("expected hit for a, got %q (%v)", v, ok)
	}

	// Inserting "c" must evict "b".
	c.Set("c", "3", time.Minute)
	if _, ok := c.Get("b"); ok {
		t.Fatalf("expected b to be evicted")
	}
	if c.Len() != 2 {
		t.Fatalf("len = %d, want 2", c.Len())
	}

	// Expired entry must miss.
	c.Set("short", "x", 5*time.Millisecond)
	time.Sleep(15 * time.Millisecond)
	if _, ok := c.Get("short"); ok {
		t.Fatalf("expected short entry to expire")
	}
}

func TestDoWithRetryRecoversTransient503(t *testing.T) {
	t.Parallel()

	var attempts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		n := attempts.Add(1)
		if n < 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()

	policy := httpx.RetryPolicy{
		MaxAttempts: 3,
		BaseDelay:   10 * time.Millisecond,
		MaxDelay:    50 * time.Millisecond,
	}

	resp, err := httpx.DoWithRetry(context.Background(), srv.Client(), policy, func(ctx context.Context) (*http.Request, error) {
		return http.NewRequestWithContext(ctx, http.MethodGet, srv.URL, nil)
	})
	if err != nil {
		t.Fatalf("DoWithRetry failed: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	if attempts.Load() != 3 {
		t.Fatalf("attempts = %d, want 3", attempts.Load())
	}
}

func TestCacheStaleWhileRevalidate(t *testing.T) {
	t.Parallel()

	c := httpx.NewCache[string](8)
	var g httpx.Group[string]

	var calls atomic.Int32
	v1, err := httpx.GetOrFetchSWR(context.Background(), c, &g, "k1", 25*time.Millisecond, 150*time.Millisecond, func(context.Context) (string, error) {
		calls.Add(1)
		return "v1", nil
	})
	if err != nil || v1 != "v1" {
		t.Fatalf("initial fetch: v=%q err=%v", v1, err)
	}

	// Fresh hit does not call fetcher.
	vFresh, err := httpx.GetOrFetchSWR(context.Background(), c, &g, "k1", 25*time.Millisecond, 150*time.Millisecond, func(context.Context) (string, error) {
		calls.Add(1)
		return "unexpected", nil
	})
	if err != nil || vFresh != "v1" || calls.Load() != 1 {
		t.Fatalf("fresh hit mismatch: v=%q calls=%d err=%v", vFresh, calls.Load(), err)
	}

	// Wait past freshTTL (25ms) while still inside stale window:
	// returns stale immediately while firing one background refresh.
	time.Sleep(40 * time.Millisecond)
	refreshed := make(chan struct{})
	var bgStarted atomic.Bool
	for range 5 {
		vStale, err := httpx.GetOrFetchSWR(context.Background(), c, &g, "k1", 50*time.Millisecond, 150*time.Millisecond, func(context.Context) (string, error) {
			calls.Add(1)
			if bgStarted.CompareAndSwap(false, true) {
				close(refreshed)
			}
			return "v2", nil
		})
		if err != nil || vStale != "v1" {
			t.Fatalf("expected immediate stale v1, got %q (err=%v)", vStale, err)
		}
	}

	select {
	case <-refreshed:
	case <-time.After(time.Second):
		t.Fatal("background SWR refresh did not run")
	}
	time.Sleep(25 * time.Millisecond)
	if calls.Load() != 2 {
		t.Fatalf("expected single background refresh (total calls=2), got %d", calls.Load())
	}

	// Next read receives refreshed v2.
	vNew, err := httpx.GetOrFetchSWR(context.Background(), c, &g, "k1", 50*time.Millisecond, 150*time.Millisecond, func(context.Context) (string, error) {
		calls.Add(1)
		return "v3", nil
	})
	if err != nil || vNew != "v2" {
		t.Fatalf("expected refreshed v2, got %q (err=%v)", vNew, err)
	}

	// If background refresh fails, stale entry remains servable until staleUntil.
	c.SetWithStale("k2", "ok-stale", 15*time.Millisecond, 200*time.Millisecond)
	time.Sleep(25 * time.Millisecond)
	vKeep, err := httpx.GetOrFetchSWR(context.Background(), c, &g, "k2", 15*time.Millisecond, 200*time.Millisecond, func(context.Context) (string, error) {
		return "", errors.New("upstream 503")
	})
	if err != nil || vKeep != "ok-stale" {
		t.Fatalf("expected stale retention on upstream error, got %q (%v)", vKeep, err)
	}
	time.Sleep(25 * time.Millisecond)
	if _, _, stillThere := c.GetStale("k2"); !stillThere {
		t.Fatalf("expected k2 stale entry to survive failed refresh")
	}
}

func TestDetectCurlBinExplicitOverride(t *testing.T) {
	t.Parallel()

	if got := httpx.DetectCurlBin("  /custom/curl_chrome136  "); got != "/custom/curl_chrome136" {
		t.Fatalf("DetectCurlBin explicit = %q, want /custom/curl_chrome136", got)
	}
}

func TestIsBlockedIPAndValidatePublicURL(t *testing.T) {
	t.Parallel()

	blocked := []string{
		"127.0.0.1",
		"::1",
		"10.0.0.1",
		"192.168.1.1",
		"169.254.169.254",
		"fc00::1",
		"::ffff:127.0.0.1",
	}
	for _, s := range blocked {
		ip, err := netip.ParseAddr(s)
		if err != nil {
			t.Fatalf("parse %q: %v", s, err)
		}
		if !httpx.IsBlockedIP(ip) {
			t.Fatalf("expected IP %q to be blocked", s)
		}
	}

	for _, s := range []string{"1.1.1.1", "2606:4700:4700::1111"} {
		ip, err := netip.ParseAddr(s)
		if err != nil {
			t.Fatalf("parse %q: %v", s, err)
		}
		if httpx.IsBlockedIP(ip) {
			t.Fatalf("expected public IP %q to be allowed", s)
		}
	}

	for _, raw := range []string{"file:///etc/passwd", "gopher://127.0.0.1:70/", "http://127.0.0.1:8080/", "http://169.254.169.254/latest"} {
		if err := httpx.ValidatePublicURL(raw); err == nil {
			t.Fatalf("expected ValidatePublicURL(%q) error", raw)
		}
	}
	if err := httpx.ValidatePublicURL("https://1.1.1.1/video.m3u8"); err != nil {
		t.Fatalf("expected public IP URL allowed, got %v", err)
	}
}

func TestGroupDoPanicRecoveryAndLeaderCancel(t *testing.T) {
	t.Parallel()

	var g httpx.Group[string]
	_, err := g.Do(context.Background(), "panic-key", func(context.Context) (string, error) {
		panic("boom")
	})
	if err == nil {
		t.Fatal("expected error from panicking singleflight fn")
	}

	started := make(chan struct{})
	release := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(2)

	leaderCtx, cancelLeader := context.WithCancel(context.Background())
	var leaderErr error
	go func() {
		defer wg.Done()
		_, leaderErr = g.Do(leaderCtx, "slow-key", func(context.Context) (string, error) {
			close(started)
			<-release
			return "ok", nil
		})
	}()

	<-started
	var followerVal string
	var followerErr error
	go func() {
		defer wg.Done()
		followerVal, followerErr = g.Do(context.Background(), "slow-key", func(context.Context) (string, error) {
			return "unexpected", nil
		})
	}()
	time.Sleep(15 * time.Millisecond)
	cancelLeader()
	time.Sleep(15 * time.Millisecond)
	close(release)
	wg.Wait()

	if !errors.Is(leaderErr, context.Canceled) {
		t.Fatalf("expected leader context.Canceled, got %v", leaderErr)
	}
	if followerErr != nil || followerVal != "ok" {
		t.Fatalf("expected follower to succeed with %q, got %q (%v)", "ok", followerVal, followerErr)
	}
}

func TestDoWithRetryFinalAttemptReturnsResponse(t *testing.T) {
	t.Parallel()

	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte("busy"))
	}))
	defer srv.Close()

	policy := httpx.RetryPolicy{
		MaxAttempts: 2,
		BaseDelay:   5 * time.Millisecond,
		MaxDelay:    10 * time.Millisecond,
	}
	resp, err := httpx.DoWithRetry(context.Background(), srv.Client(), policy, func(ctx context.Context) (*http.Request, error) {
		return http.NewRequestWithContext(ctx, http.MethodGet, srv.URL, nil)
	})
	if err != nil {
		t.Fatalf("expected final response on retry exhaustion, got err: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusServiceUnavailable || calls.Load() != 2 {
		t.Fatalf("unexpected status=%d calls=%d", resp.StatusCode, calls.Load())
	}
}
