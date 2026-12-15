// SPDX-FileCopyrightText: 2026 ani-web contributors
// SPDX-License-Identifier: GPL-3.0-or-later

package anilist

import (
	"container/heap"
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Priority controls queue ordering for server-side AniList requests.
type Priority uint8

const (
	PriorityLow    Priority = 0 // Background warmups / prefetches
	PriorityNormal Priority = 1 // Standard catalog / browse requests
	PriorityHigh   Priority = 2 // Interactive anime detail / user resolution
)

type priorityCtxKey struct{}

// WithPriority attaches an AniList scheduler priority to ctx.
func WithPriority(ctx context.Context, p Priority) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, priorityCtxKey{}, p)
}

// PriorityFromContext extracts scheduler priority from ctx, defaulting to PriorityNormal.
func PriorityFromContext(ctx context.Context) Priority {
	if ctx == nil {
		return PriorityNormal
	}
	if p, ok := ctx.Value(priorityCtxKey{}).(Priority); ok {
		return p
	}
	return PriorityNormal
}

var (
	// ErrCircuitOpen is returned fast when AniList is experiencing sustained failures.
	ErrCircuitOpen = errors.New("anilist circuit breaker open")
	// ErrBacklogFull is returned when too many requests are already queued waiting on quota.
	ErrBacklogFull = errors.New("anilist request backlog full")
)

const (
	defaultAniListRPM      = 60.0
	defaultLimiterBurst    = 10.0
	maxLimiterQueueDepth   = 64
	circuitFailureLimit    = 3
	circuitBaseCooldown    = 30 * time.Second
	circuitMaxCooldown     = 5 * time.Minute
	maxObservedRateBackoff = 2 * time.Minute
)

// LimiterStats summarizes scheduler health for telemetry/health checks.
type LimiterStats struct {
	QueueDepth          int    `json:"queue_depth"`
	Remaining           int    `json:"remaining"`
	RatePerMin          int    `json:"rate_per_min"`
	CircuitOpen         bool   `json:"circuit_open"`
	ConsecutiveFailures int    `json:"consecutive_failures"`
	BlockedUntilUnix    int64  `json:"blocked_until,omitempty"`
	CircuitUntilUnix    int64  `json:"circuit_until,omitempty"`
}

type queuedWaiter struct {
	prio  Priority
	seq   uint64
	index int
	ready chan struct{}
	done  bool
}

type waiterHeap []*queuedWaiter

func (h waiterHeap) Len() int { return len(h) }
func (h waiterHeap) Less(i, j int) bool {
	if h[i].prio != h[j].prio {
		return h[i].prio > h[j].prio // Higher priority first
	}
	return h[i].seq < h[j].seq // FIFO within same priority
}
func (h waiterHeap) Swap(i, j int) {
	h[i], h[j] = h[j], h[i]
	h[i].index = i
	h[j].index = j
}
func (h *waiterHeap) Push(x any) {
	w := x.(*queuedWaiter)
	w.index = len(*h)
	*h = append(*h, w)
}
func (h *waiterHeap) Pop() any {
	old := *h
	n := len(old)
	w := old[n-1]
	old[n-1] = nil
	w.index = -1
	*h = old[:n-1]
	return w
}

// RateScheduler coordinates server-side AniList requests with adaptive rate limits,
// prioritized queueing/backlog shedding, Retry-After backoff, and circuit breaking.
type RateScheduler struct {
	mu                  sync.Mutex
	ratePerSec          float64
	burst               float64
	tokens              float64
	lastRefill          time.Time
	lastRemaining       int
	blockedUntil        time.Time
	consecutiveFailures int
	tripCount           int
	circuitOpenUntil    time.Time
	probeInFlight       bool
	queue               waiterHeap
	maxQueue            int
	nextSeq             uint64
	timer               *time.Timer
	nowFn               func() time.Time
}

// NewRateScheduler constructs an adaptive priority scheduler.
func NewRateScheduler(requestsPerMin, burst float64) *RateScheduler {
	if requestsPerMin <= 0 {
		requestsPerMin = defaultAniListRPM
	}
	if burst < 1 {
		burst = defaultLimiterBurst
	}
	now := time.Now()
	s := &RateScheduler{
		ratePerSec:    requestsPerMin / 60.0,
		burst:         burst,
		tokens:        burst,
		lastRefill:    now,
		lastRemaining: int(requestsPerMin),
		maxQueue:      maxLimiterQueueDepth,
		nowFn:         time.Now,
	}
	heap.Init(&s.queue)
	return s
}

// Acquire blocks until a request slot is available according to priority,
// failing fast when the circuit breaker is open or the queue backlog is saturated.
func (s *RateScheduler) Acquire(ctx context.Context, prio Priority) error {
	if s == nil {
		return nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return err
	}

	s.mu.Lock()
	now := s.nowFn()
	if s.circuitRejectedLocked(now) {
		s.mu.Unlock()
		return ErrCircuitOpen
	}

	s.refillLocked(now)

	// Fast path: empty queue, unblocked, and token available.
	if len(s.queue) == 0 && !now.Before(s.blockedUntil) && s.tokens >= 1.0 {
		s.tokens -= 1.0
		if !s.circuitOpenUntil.IsZero() && !now.Before(s.circuitOpenUntil) {
			s.probeInFlight = true
		}
		s.mu.Unlock()
		return nil
	}

	if s.queue.Len() >= s.maxQueue {
		if prio == PriorityLow || !s.evictOneLowLocked() {
			s.mu.Unlock()
			return ErrBacklogFull
		}
	}

	s.nextSeq++
	w := &queuedWaiter{
		prio:  prio,
		seq:   s.nextSeq,
		ready: make(chan struct{}, 1),
	}
	heap.Push(&s.queue, w)
	s.scheduleTimerLocked(now)
	s.mu.Unlock()

	select {
	case <-w.ready:
		s.mu.Lock()
		evicted := !w.done
		s.mu.Unlock()
		if evicted {
			return ErrBacklogFull
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		return nil
	case <-ctx.Done():
		s.mu.Lock()
		if !w.done && w.index >= 0 {
			heap.Remove(&s.queue, w.index)
			w.done = true
		}
		s.mu.Unlock()
		return ctx.Err()
	}
}

// ObserveResponse updates rate limit pacing and circuit breaker state from an HTTP response.
func (s *RateScheduler) ObserveResponse(resp *http.Response) {
	if s == nil || resp == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	now := s.nowFn()
	s.probeInFlight = false

	if rawLim := strings.TrimSpace(resp.Header.Get("X-RateLimit-Limit")); rawLim != "" {
		if lim, err := strconv.Atoi(rawLim); err == nil && lim >= 15 && lim <= 600 {
			s.ratePerSec = float64(lim) / 60.0
			if s.burst > float64(lim) {
				s.burst = float64(lim)
			}
		}
	}

	if rawRem := strings.TrimSpace(resp.Header.Get("X-RateLimit-Remaining")); rawRem != "" {
		if rem, err := strconv.Atoi(rawRem); err == nil && rem >= 0 {
			s.lastRemaining = rem
			// Gently tighten available tokens when shared quota runs low.
			if rem == 0 {
				s.tokens = 0
				if resetAt := parseResetHeader(resp.Header.Get("X-RateLimit-Reset"), now); !resetAt.IsZero() && resetAt.After(s.blockedUntil) {
					if resetAt.Sub(now) > maxObservedRateBackoff {
						resetAt = now.Add(maxObservedRateBackoff)
					}
					s.blockedUntil = resetAt
				}
			} else if float64(rem) < s.tokens {
				s.tokens = float64(rem)
			}
		}
	}

	switch {
	case resp.StatusCode == http.StatusTooManyRequests:
		delay := parseRetryDelay(resp.Header.Get("Retry-After"), resp.Header.Get("X-RateLimit-Reset"), now)
		if delay <= 0 {
			delay = 5 * time.Second
		}
		if delay > maxObservedRateBackoff {
			delay = maxObservedRateBackoff
		}
		until := now.Add(delay)
		if until.After(s.blockedUntil) {
			s.blockedUntil = until
		}
		s.tokens = 0
		s.scheduleTimerLocked(now)
	case resp.StatusCode >= 500:
		s.recordFailureLocked(now)
	default:
		// 2xx or deterministic 4xx (other than 429) proves upstream is reachable.
		s.consecutiveFailures = 0
		s.tripCount = 0
		s.circuitOpenUntil = time.Time{}
	}
}

// ObserveError records a transport/timeout failure against the circuit breaker.
func (s *RateScheduler) ObserveError(err error) {
	if s == nil || err == nil || errors.Is(err, context.Canceled) {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.probeInFlight = false
	s.recordFailureLocked(s.nowFn())
}

// Stats returns a snapshot of current scheduler state.
func (s *RateScheduler) Stats() LimiterStats {
	if s == nil {
		return LimiterStats{}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.nowFn()
	circuitOpen := !s.circuitOpenUntil.IsZero() && now.Before(s.circuitOpenUntil)
	var blockedUnix, circuitUnix int64
	if s.blockedUntil.After(now) {
		blockedUnix = s.blockedUntil.Unix()
	}
	if circuitOpen {
		circuitUnix = s.circuitOpenUntil.Unix()
	}
	return LimiterStats{
		QueueDepth:          s.queue.Len(),
		Remaining:           s.lastRemaining,
		RatePerMin:          int(s.ratePerSec * 60.0),
		CircuitOpen:         circuitOpen,
		ConsecutiveFailures: s.consecutiveFailures,
		BlockedUntilUnix:    blockedUnix,
		CircuitUntilUnix:    circuitUnix,
	}
}

func (s *RateScheduler) circuitRejectedLocked(now time.Time) bool {
	if s.circuitOpenUntil.IsZero() {
		return false
	}
	if now.Before(s.circuitOpenUntil) {
		return true
	}
	// Cooldown elapsed: allow a single half-open probe at a time.
	return s.probeInFlight
}

func (s *RateScheduler) recordFailureLocked(now time.Time) {
	s.consecutiveFailures++
	if s.consecutiveFailures >= circuitFailureLimit {
		s.tripCount++
		shift := min(s.tripCount-1, 4)
		cooldown := circuitBaseCooldown << shift
		if cooldown > circuitMaxCooldown {
			cooldown = circuitMaxCooldown
		}
		s.circuitOpenUntil = now.Add(cooldown)
	}
}

func (s *RateScheduler) refillLocked(now time.Time) {
	if now.After(s.lastRefill) {
		elapsed := now.Sub(s.lastRefill).Seconds()
		s.lastRefill = now
		if now.Before(s.blockedUntil) {
			return
		}
		s.tokens += elapsed * s.ratePerSec
		if s.tokens > s.burst {
			s.tokens = s.burst
		}
	}
}

func (s *RateScheduler) evictOneLowLocked() bool {
	for i := len(s.queue) - 1; i >= 0; i-- {
		if s.queue[i].prio == PriorityLow {
			w := heap.Remove(&s.queue, i).(*queuedWaiter)
			w.done = false
			select {
			case w.ready <- struct{}{}:
			default:
			}
			return true
		}
	}
	return false
}

func (s *RateScheduler) dispatchLocked(now time.Time) {
	s.refillLocked(now)
	for len(s.queue) > 0 && !now.Before(s.blockedUntil) && s.tokens >= 1.0 && !s.circuitRejectedLocked(now) {
		w := heap.Pop(&s.queue).(*queuedWaiter)
		s.tokens -= 1.0
		w.done = true
		if !s.circuitOpenUntil.IsZero() && !now.Before(s.circuitOpenUntil) {
			s.probeInFlight = true
		}
		select {
		case w.ready <- struct{}{}:
		default:
		}
	}
	if len(s.queue) > 0 {
		s.scheduleTimerLocked(now)
	}
}

func (s *RateScheduler) scheduleTimerLocked(now time.Time) {
	if s.timer != nil {
		s.timer.Stop()
		s.timer = nil
	}
	if len(s.queue) == 0 {
		return
	}
	wait := time.Duration(0)
	if s.blockedUntil.After(now) {
		wait = s.blockedUntil.Sub(now)
	} else if s.tokens < 1.0 && s.ratePerSec > 0 {
		sec := (1.0 - s.tokens) / s.ratePerSec
		wait = time.Duration(sec*float64(time.Second)) + 5*time.Millisecond
	}
	if !s.circuitOpenUntil.IsZero() && s.circuitOpenUntil.After(now) {
		cWait := s.circuitOpenUntil.Sub(now)
		if cWait > wait {
			wait = cWait
		}
	}
	if wait < 5*time.Millisecond {
		wait = 5 * time.Millisecond
	}
	s.timer = time.AfterFunc(wait, func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.timer = nil
		s.dispatchLocked(s.nowFn())
	})
}

func parseRetryDelay(retryAfterHdr, resetHdr string, now time.Time) time.Duration {
	if ra := strings.TrimSpace(retryAfterHdr); ra != "" {
		if secs, err := strconv.Atoi(ra); err == nil && secs > 0 {
			return time.Duration(secs) * time.Second
		}
		if t, err := http.ParseTime(ra); err == nil {
			if d := t.Sub(now); d > 0 {
				return d
			}
		}
	}
	if resetAt := parseResetHeader(resetHdr, now); !resetAt.IsZero() && resetAt.After(now) {
		return resetAt.Sub(now)
	}
	return 0
}

func parseResetHeader(raw string, now time.Time) time.Time {
	s := strings.TrimSpace(raw)
	if s == "" {
		return time.Time{}
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil || n <= 0 {
		return time.Time{}
	}
	if n > 1_000_000_000 { // Unix timestamp
		return time.Unix(n, 0)
	}
	return now.Add(time.Duration(n) * time.Second)
}
