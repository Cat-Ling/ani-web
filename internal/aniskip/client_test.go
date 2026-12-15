// SPDX-FileCopyrightText: 2026 ani-web contributors
// SPDX-License-Identifier: GPL-3.0-or-later

package aniskip_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/Cat-Ling/ani-web/internal/aniskip"
)

func TestSkipTimes(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v2/skip-times/52991/1" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"found":true,"results":[{"skipId":"c2cacbe5-4247-4ed7-bb64-28e780daf975","interval":{"startTime":85.5,"endTime":175.5},"skipType":"op","episodeLength":1440},{"skipId":"92965d0e-bd0f-4753-a520-c2d6f2dffc47","interval":{"startTime":1320.0,"endTime":1410.0},"skipType":"ed","episodeLength":1440}]}`))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	client := aniskip.NewClient(srv.URL, srv.Client())

	segs, err := client.SkipTimes(context.Background(), 52991, "1", 1440)
	if err != nil {
		t.Fatalf("SkipTimes: %v", err)
	}
	if len(segs) != 2 || segs[0].Type != "op" || segs[0].Label != "Skip Intro" || segs[0].SkipID != "c2cacbe5-4247-4ed7-bb64-28e780daf975" || segs[1].Type != "ed" {
		t.Fatalf("unexpected segments: %+v", segs)
	}

	empty, err := client.SkipTimes(context.Background(), 999999, "1", 0)
	if err != nil {
		t.Fatalf("expected nil error on 404, got %v", err)
	}
	if len(empty) != 0 {
		t.Fatalf("expected empty slice on 404, got %+v", empty)
	}
}

func TestSkipTimesValidationBucketsNegativeCacheAndOverlap(t *testing.T) {
	t.Parallel()

	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/v2/skip-times/100/2" {
			_, _ = w.Write([]byte(`{"found":true,"results":[{"interval":{"startTime":10,"endTime":95},"skipType":"op","episodeLength":1440},{"interval":{"startTime":12,"endTime":92},"skipType":"mixed-op","episodeLength":999},{"interval":{"startTime":1300,"endTime":1390},"skipType":"ed","episodeLength":1440}]}`))
			return
		}
		_, _ = w.Write([]byte(`{"found":false,"results":[]}`))
	}))
	defer srv.Close()

	client := aniskip.NewClient(srv.URL, srv.Client())

	// Non-numeric episode rejects locally without upstream request.
	ovaSegs, err := client.SkipTimes(context.Background(), 100, "ova", 1440)
	if err != nil || len(ovaSegs) != 0 || hits.Load() != 0 {
		t.Fatalf("expected non-numeric episode skipped cleanly, got segs=%+v err=%v hits=%d", ovaSegs, err, hits.Load())
	}

	// Overlapping OP segments deduplicate to closest episodeLength (1440 over 999).
	segs1, err := client.SkipTimes(context.Background(), 100, "2", 1440)
	if err != nil {
		t.Fatalf("SkipTimes ep 2 (1440): %v", err)
	}
	if len(segs1) != 2 || segs1[0].StartTime != 10 {
		t.Fatalf("expected closest overlapping op StartTime=10, got %+v", segs1)
	}
	beforeBucket2 := hits.Load()

	// Different episode length bucket must miss cache and query upstream separately.
	_, err = client.SkipTimes(context.Background(), 100, "2", 2880)
	if err != nil {
		t.Fatalf("SkipTimes ep 2 (2880): %v", err)
	}
	if hits.Load() <= beforeBucket2 {
		t.Fatalf("expected distinct length bucket to bypass 1440 cache")
	}

	// Negative result is cached on subsequent identical queries.
	_, _ = client.SkipTimes(context.Background(), 999, "1", 0)
	afterNeg1 := hits.Load()
	_, _ = client.SkipTimes(context.Background(), 999, "1", 0)
	if hits.Load() != afterNeg1 {
		t.Fatalf("expected negative response to be cached (hits before=%d after=%d)", afterNeg1, hits.Load())
	}
}

func TestRelationRulesFallback(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v2/skip-times/100/13":
			w.WriteHeader(http.StatusNotFound)
		case "/v2/relation-rules/100":
			_, _ = w.Write([]byte(`{"found":true,"rules":[{"from":{"start":13,"end":24},"to":{"start":1,"end":12,"malId":200}}]}`))
		case "/v2/skip-times/200/1":
			_, _ = w.Write([]byte(`{"found":true,"results":[{"skipId":"6d856a3b-5363-41bf-8e92-69c6df57e936","interval":{"startTime":72.0,"endTime":162.0},"skipType":"op","episodeLength":1440}]}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	client := aniskip.NewClient(srv.URL, srv.Client())
	segs, err := client.SkipTimes(context.Background(), 100, "13", 1440)
	if err != nil {
		t.Fatalf("SkipTimes with relation fallback: %v", err)
	}
	if len(segs) != 1 || segs[0].SkipID != "6d856a3b-5363-41bf-8e92-69c6df57e936" || segs[0].StartTime != 72.0 {
		t.Fatalf("unexpected fallback segments: %+v", segs)
	}
}

func TestSkipTimesInvalidate(t *testing.T) {
	t.Parallel()

	var hasSegs atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if hasSegs.Load() {
			_, _ = w.Write([]byte(`{"found":true,"results":[{"skipId":"57ab3301-eb8a-490c-8b9e-d1bea5191572","interval":{"startTime":36.3,"endTime":124.3},"skipType":"op","episodeLength":1420}]}`))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	client := aniskip.NewClient(srv.URL, srv.Client())
	for _, length := range []float64{0, 1420} {
		segs, err := client.SkipTimes(context.Background(), 61549, "12", length)
		if err != nil || len(segs) != 0 {
			t.Fatalf("expected initial miss for len=%v, got %+v err=%v", length, segs, err)
		}
	}

	hasSegs.Store(true)
	// Before invalidation, cached miss persists.
	if cachedMiss, _ := client.SkipTimes(context.Background(), 61549, "12", 1420); len(cachedMiss) != 0 {
		t.Fatalf("expected cached miss before invalidate, got %+v", cachedMiss)
	}

	// After Invalidate, all length buckets for (61549, "12") must re-fetch immediately.
	client.Invalidate(61549, "12")
	for _, length := range []float64{0, 1420} {
		segs, err := client.SkipTimes(context.Background(), 61549, "12", length)
		if err != nil || len(segs) != 1 || segs[0].StartTime != 36.3 {
			t.Fatalf("expected fresh segment after Invalidate for len=%v, got %+v err=%v", length, segs, err)
		}
	}
}
