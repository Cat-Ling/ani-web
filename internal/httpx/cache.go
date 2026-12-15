// SPDX-FileCopyrightText: 2026 ani-web contributors
// SPDX-License-Identifier: GPL-3.0-or-later

// Package httpx provides bounded LRU/TTL caching, singleflight request
// deduplication, tuned HTTP transports, and exponential backoff with jitter.
package httpx

import (
	"container/list"
	"context"
	"fmt"
	"strings"
	"sync"
	"time"
)

type cacheItem[V any] struct {
	key        string
	value      V
	expires    time.Time
	staleUntil time.Time
}

// Cache is a concurrency-safe, bounded LRU cache with per-entry TTL and optional
// stale-while-revalidate (SWR) expiration.
type Cache[V any] struct {
	mu      sync.Mutex
	maxSize int
	list    *list.List
	items   map[string]*list.Element
}

// NewCache creates a bounded LRU/TTL cache holding at most maxSize entries.
func NewCache[V any](maxSize int) *Cache[V] {
	if maxSize <= 0 {
		maxSize = 256
	}
	return &Cache[V]{
		maxSize: maxSize,
		list:    list.New(),
		items:   make(map[string]*list.Element, maxSize),
	}
}

// Get retrieves key if present and unexpired, promoting it to most-recently-used.
func (c *Cache[V]) Get(key string) (V, bool) {
	val, fresh, ok := c.GetStale(key)
	if !ok || !fresh {
		var zero V
		return zero, false
	}
	return val, true
}

// GetStale retrieves key if present within its fresh or stale window.
// When fresh is false and ok is true, the caller may serve val immediately and
// trigger an asynchronous refresh.
func (c *Cache[V]) GetStale(key string) (V, bool, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()

	var zero V
	elem, ok := c.items[key]
	if !ok {
		return zero, false, false
	}
	entry := elem.Value.(*cacheItem[V])
	now := time.Now()
	if now.After(entry.staleUntil) {
		c.list.Remove(elem)
		delete(c.items, key)
		return zero, false, false
	}
	c.list.MoveToFront(elem)
	return entry.value, !now.After(entry.expires), true
}

// Set stores key with the given TTL, evicting the least-recently-used entry if full.
func (c *Cache[V]) Set(key string, value V, ttl time.Duration) {
	c.SetWithStale(key, value, ttl, 0)
}

// SetWithStale stores key with a fresh TTL followed by an additional staleTTL window
// during which GetStale returns the value while triggering background revalidation.
func (c *Cache[V]) SetWithStale(key string, value V, freshTTL, staleTTL time.Duration) {
	if freshTTL <= 0 && staleTTL <= 0 {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()

	now := time.Now()
	exp := now.Add(freshTTL)
	staleUntil := exp
	if staleTTL > 0 {
		staleUntil = exp.Add(staleTTL)
	}
	if elem, ok := c.items[key]; ok {
		entry := elem.Value.(*cacheItem[V])
		entry.value = value
		entry.expires = exp
		entry.staleUntil = staleUntil
		c.list.MoveToFront(elem)
		return
	}

	if c.list.Len() >= c.maxSize {
		oldest := c.list.Back()
		if oldest != nil {
			oldEntry := oldest.Value.(*cacheItem[V])
			c.list.Remove(oldest)
			delete(c.items, oldEntry.key)
		}
	}

	elem := c.list.PushFront(&cacheItem[V]{
		key:        key,
		value:      value,
		expires:    exp,
		staleUntil: staleUntil,
	})
	c.items[key] = elem
}

// Delete removes key from the cache if present.
func (c *Cache[V]) Delete(key string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if elem, ok := c.items[key]; ok {
		c.list.Remove(elem)
		delete(c.items, key)
	}
}

// DeletePrefix removes all keys matching prefix from the cache.
func (c *Cache[V]) DeletePrefix(prefix string) {
	if prefix == "" {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for k, elem := range c.items {
		if strings.HasPrefix(k, prefix) {
			c.list.Remove(elem)
			delete(c.items, k)
		}
	}
}

// Len returns the current number of stored entries.
func (c *Cache[V]) Len() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.list.Len()
}

type flightCall[V any] struct {
	done chan struct{}
	val  V
	err  error
}

// Group deduplicates concurrent in-flight requests for the same key.
type Group[V any] struct {
	mu    sync.Mutex
	calls map[string]*flightCall[V]
}

// Do executes fn once per key across concurrent callers, sharing the result
// while still respecting each caller's ctx cancellation.
func (g *Group[V]) Do(ctx context.Context, key string, fn func(context.Context) (V, error)) (V, error) {
	g.mu.Lock()
	if g.calls == nil {
		g.calls = map[string]*flightCall[V]{}
	}
	if call, ok := g.calls[key]; ok {
		g.mu.Unlock()
		select {
		case <-call.done:
			return call.val, call.err
		case <-ctx.Done():
			var zero V
			return zero, ctx.Err()
		}
	}

	call := &flightCall[V]{done: make(chan struct{})}
	g.calls[key] = call
	g.mu.Unlock()

	go func() {
		// Decouple shared work from any single caller's cancellation while bounding lifetime.
		sharedCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
		defer cancel()
		defer func() {
			if rec := recover(); rec != nil {
				call.err = fmt.Errorf("singleflight panic: %v", rec)
			}
			g.mu.Lock()
			delete(g.calls, key)
			g.mu.Unlock()
			close(call.done)
		}()

		call.val, call.err = fn(sharedCtx)
	}()

	select {
	case <-call.done:
		return call.val, call.err
	case <-ctx.Done():
		var zero V
		return zero, ctx.Err()
	}
}

// DoAsync launches fn in a background goroutine for key if one is not already
// running, deduplicating concurrent background refreshes without blocking callers.
func (g *Group[V]) DoAsync(key string, timeout time.Duration, fn func(context.Context) (V, error)) {
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	g.mu.Lock()
	if g.calls == nil {
		g.calls = map[string]*flightCall[V]{}
	}
	if _, ok := g.calls[key]; ok {
		g.mu.Unlock()
		return
	}
	call := &flightCall[V]{done: make(chan struct{})}
	g.calls[key] = call
	g.mu.Unlock()

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		defer func() {
			if rec := recover(); rec != nil {
				call.err = fmt.Errorf("singleflight async panic: %v", rec)
			}
			g.mu.Lock()
			delete(g.calls, key)
			g.mu.Unlock()
			close(call.done)
		}()
		call.val, call.err = fn(ctx)
	}()
}

// GetOrFetchSWR serves cached entries immediately when fresh, serves stale entries
// while triggering a singleflight background refresh, and falls back to synchronous
// singleflight execution on a cold cache miss.
func GetOrFetchSWR[V any](
	ctx context.Context,
	cache *Cache[V],
	group *Group[V],
	key string,
	freshTTL, staleTTL time.Duration,
	fn func(context.Context) (V, error),
) (V, error) {
	if cache != nil {
		if val, fresh, ok := cache.GetStale(key); ok {
			if !fresh && group != nil {
				group.DoAsync("swr:"+key, 30*time.Second, func(bgCtx context.Context) (V, error) {
					v, err := fn(bgCtx)
					if err == nil {
						cache.SetWithStale(key, v, freshTTL, staleTTL)
					}
					return v, err
				})
			}
			return val, nil
		}
	}

	if group != nil {
		return group.Do(ctx, key, func(callCtx context.Context) (V, error) {
			if cache != nil {
				if val, _, ok := cache.GetStale(key); ok {
					return val, nil
				}
			}
			v, err := fn(callCtx)
			if err == nil && cache != nil {
				cache.SetWithStale(key, v, freshTTL, staleTTL)
			}
			return v, err
		})
	}

	v, err := fn(ctx)
	if err == nil && cache != nil {
		cache.SetWithStale(key, v, freshTTL, staleTTL)
	}
	return v, err
}
