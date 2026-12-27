package main

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestCachedSharesOneFetchConcurrently(t *testing.T) {
	c := newCache()
	var calls atomic.Int32
	release := make(chan struct{})
	fetch := func(context.Context) (int, error) {
		calls.Add(1)
		<-release
		return 42, nil
	}

	var wg sync.WaitGroup
	for range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if v, err := cached(context.Background(), c, "k", time.Minute, fetch); err != nil || v != 42 {
				t.Errorf("got %d %v", v, err)
			}
		}()
	}
	time.Sleep(10 * time.Millisecond) // let the callers queue up
	close(release)
	wg.Wait()

	if n := calls.Load(); n != 1 {
		t.Errorf("expected 1 fetch, got %d", n)
	}
}

func TestCachedExpires(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	c := newCache()
	c.now = func() time.Time { return now }
	calls := 0
	fetch := func(context.Context) (int, error) { calls++; return calls, nil }
	ctx := context.Background()

	v1, _ := cached(ctx, c, "k", time.Second, fetch)
	v2, _ := cached(ctx, c, "k", time.Second, fetch)
	now = now.Add(time.Second)
	v3, _ := cached(ctx, c, "k", time.Second, fetch)

	if v1 != 1 || v2 != 1 || v3 != 2 {
		t.Errorf("got %d, %d, %d; want 1, 1, 2", v1, v2, v3)
	}
}

func TestCachedDoesNotCacheErrors(t *testing.T) {
	c := newCache()
	fail := true
	fetch := func(context.Context) (string, error) {
		if fail {
			return "", errors.New("down")
		}
		return "ok", nil
	}
	ctx := context.Background()

	if _, err := cached(ctx, c, "k", time.Minute, fetch); err == nil {
		t.Fatal("expected error")
	}
	fail = false
	if v, err := cached(ctx, c, "k", time.Minute, fetch); err != nil || v != "ok" {
		t.Errorf("got %q %v after recovery", v, err)
	}
}

func TestCachedCallerCancelDoesNotAbortFetch(t *testing.T) {
	c := newCache()
	release := make(chan struct{})
	var fetchErr atomic.Value
	fetch := func(ctx context.Context) (int, error) {
		<-release
		if err := ctx.Err(); err != nil {
			fetchErr.Store(err)
		}
		return 7, nil
	}

	ctx, cancel := context.WithCancel(context.Background())
	errc := make(chan error, 1)
	go func() {
		_, err := cached(ctx, c, "k", time.Minute, fetch)
		errc <- err
	}()
	time.Sleep(10 * time.Millisecond)
	cancel()
	if err := <-errc; !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}

	close(release)
	if v, err := cached(context.Background(), c, "k", time.Minute, fetch); err != nil || v != 7 {
		t.Errorf("got %d %v", v, err)
	}
	if err := fetchErr.Load(); err != nil {
		t.Errorf("fetch saw a cancelled context: %v", err)
	}
}

func TestCacheSweepsExpiredEntries(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	c := newCache()
	c.now = func() time.Time { return now }
	fetch := func(context.Context) (int, error) { return 1, nil }

	for i := range maxEntries {
		_, _ = cached(context.Background(), c, fmt.Sprint(i), time.Second, fetch)
	}
	now = now.Add(time.Second)
	_, _ = cached(context.Background(), c, "new", time.Second, fetch)

	c.mu.Lock()
	n := len(c.entries)
	c.mu.Unlock()
	if n != 1 {
		t.Errorf("expected expired entries to be swept, %d remain", n)
	}
}
