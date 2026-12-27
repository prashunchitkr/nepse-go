package main

import (
	"context"
	"sync"
	"time"
)

// maxEntries is the size above which expired entries are swept on insert.
// Keys include client input (symbols, pages), so the map must not grow forever.
const maxEntries = 1024

// cache holds upstream responses for a short time. Concurrent requests for a
// key that is missing or expired share one fetch. Failed fetches are not
// cached, so the next request tries again.
type cache struct {
	mu      sync.Mutex
	entries map[string]*cacheEntry
	now     func() time.Time
}

type cacheEntry struct {
	done    chan struct{} // closed once val/err/expires are set
	val     any
	err     error
	expires time.Time
}

func newCache() *cache {
	return &cache{entries: map[string]*cacheEntry{}, now: time.Now}
}

// cached returns the value cached under key, or calls fetch to get it and
// keeps it for ttl. The fetch is detached from ctx, so a client that goes
// away does not fail it for others waiting on the same key; ctx only limits
// how long this caller waits.
func cached[T any](ctx context.Context, c *cache, key string, ttl time.Duration, fetch func(context.Context) (T, error)) (T, error) {
	c.mu.Lock()
	e := c.entries[key]
	if e != nil {
		select {
		case <-e.done:
			if e.err == nil && c.now().Before(e.expires) {
				c.mu.Unlock()
				return e.val.(T), nil
			}
			e = nil // expired: fetch again
		default:
			// A fetch is in flight: wait for it below.
		}
	}
	if e == nil {
		e = &cacheEntry{done: make(chan struct{})}
		c.sweepLocked()
		c.entries[key] = e
		go c.fill(context.WithoutCancel(ctx), key, e, ttl, func(ctx context.Context) (any, error) {
			return fetch(ctx)
		})
	}
	c.mu.Unlock()

	select {
	case <-e.done:
		if e.err != nil {
			var zero T
			return zero, e.err
		}
		return e.val.(T), nil
	case <-ctx.Done():
		var zero T
		return zero, ctx.Err()
	}
}

func (c *cache) fill(ctx context.Context, key string, e *cacheEntry, ttl time.Duration, fetch func(context.Context) (any, error)) {
	val, err := fetch(ctx)

	c.mu.Lock()
	e.val, e.err, e.expires = val, err, c.now().Add(ttl)
	if err != nil && c.entries[key] == e {
		delete(c.entries, key)
	}
	c.mu.Unlock()

	close(e.done)
}

// sweepLocked drops expired entries once the map is large. c.mu must be held.
func (c *cache) sweepLocked() {
	if len(c.entries) < maxEntries {
		return
	}
	now := c.now()
	for k, e := range c.entries {
		select {
		case <-e.done:
			if !now.Before(e.expires) {
				delete(c.entries, k)
			}
		default:
		}
	}
}
