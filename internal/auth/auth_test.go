package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// fakeClock is a manually advanced clock, safe for concurrent use.
type fakeClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

// proveStub serves the prove endpoint. Each successful response carries a
// distinct access token, so tests can tell fetches apart.
type proveStub struct {
	calls atomic.Int32
	fail  atomic.Bool
	gate  chan struct{} // if set, each request waits for a receive
}

// accessToken returns a token long enough for any salts (max index 128).
func accessToken(n int32) string {
	return fmt.Sprintf("%03d", n) + strings.Repeat("abcdefghij", 15)
}

func (s *proveStub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	n := s.calls.Add(1)
	if s.gate != nil {
		select {
		case <-s.gate:
		case <-r.Context().Done():
			return
		}
	}
	if s.fail.Load() {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	_ = json.NewEncoder(w).Encode(prove{AccessToken: accessToken(n), Salt2: 456})
}

func newTestAuth(t *testing.T, stub http.Handler) (*Authenticator, *fakeClock) {
	t.Helper()
	srv := httptest.NewServer(stub)
	t.Cleanup(srv.Close)

	clock := &fakeClock{t: time.Unix(1_800_000_000, 0)}
	a := New(srv.Client(), srv.URL)
	a.now = clock.Now
	return a, clock
}

// waitFor polls cond until it holds or a second passes.
func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatal("condition not met in time")
		}
		time.Sleep(time.Millisecond)
	}
}

func mustToken(t *testing.T, a *Authenticator) string {
	t.Helper()
	tok, err := a.Token(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return tok
}

func TestDeriveSalterTokenRemovesFiveChars(t *testing.T) {
	p := &prove{AccessToken: accessToken(1), Salt1: 123, Salt2: 456, Salt3: 789, Salt4: 321, Salt5: 654}

	got, err := deriveSalterToken(p)
	if err != nil {
		t.Fatalf("derive: %v", err)
	}
	if len(got) != len(p.AccessToken)-5 {
		t.Errorf("expected length %d, got %d", len(p.AccessToken)-5, len(got))
	}
}

func TestDeriveSalterTokenRejectsBadInput(t *testing.T) {
	if _, err := deriveSalterToken(&prove{AccessToken: "short", Salt2: 999}); err == nil {
		t.Error("expected error for short token")
	}
	if _, err := deriveSalterToken(&prove{AccessToken: accessToken(1), Salt2: -456}); err == nil {
		t.Error("expected error for negative salt")
	}
}

func TestTokenFetchesOnceConcurrently(t *testing.T) {
	stub := &proveStub{}
	a, _ := newTestAuth(t, stub)

	var wg sync.WaitGroup
	for range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := a.Token(context.Background()); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()

	if n := stub.calls.Load(); n != 1 {
		t.Errorf("expected 1 prove call, got %d", n)
	}
}

func TestTokenCachedWhileFresh(t *testing.T) {
	stub := &proveStub{}
	a, clock := newTestAuth(t, stub)

	first := mustToken(t, a)
	clock.Advance(a.refreshAfter - time.Second)

	if mustToken(t, a) != first || stub.calls.Load() != 1 {
		t.Error("expected the cached token to be reused")
	}
}

func TestTokenRefreshesInBackgroundBeforeExpiry(t *testing.T) {
	stub := &proveStub{}
	a, clock := newTestAuth(t, stub)

	first := mustToken(t, a)
	clock.Advance(a.refreshAfter + time.Second)

	// The caller gets the still-valid token without waiting...
	if got := mustToken(t, a); got != first {
		t.Error("expected the current token while refreshing")
	}
	// ...and a background fetch replaces it.
	waitFor(t, func() bool { return stub.calls.Load() == 2 })
	waitFor(t, func() bool { return mustToken(t, a) != first })

	if n := stub.calls.Load(); n != 2 {
		t.Errorf("expected exactly 2 prove calls, got %d", n)
	}
}

func TestTokenWaitsForNewTokenAfterExpiry(t *testing.T) {
	stub := &proveStub{}
	a, clock := newTestAuth(t, stub)

	first := mustToken(t, a)
	clock.Advance(a.maxAge)

	if mustToken(t, a) == first {
		t.Error("expected a new token after maxAge")
	}
}

func TestTokenCallerCancelDoesNotAbortFetch(t *testing.T) {
	stub := &proveStub{gate: make(chan struct{})}
	a, _ := newTestAuth(t, stub)

	ctx, cancel := context.WithCancel(context.Background())
	errc := make(chan error, 1)
	go func() {
		_, err := a.Token(ctx)
		errc <- err
	}()
	waitFor(t, func() bool { return stub.calls.Load() == 1 })

	// The cancelled caller returns promptly, without waiting for the fetch.
	cancel()
	if err := <-errc; !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}

	// The same fetch then completes for another caller.
	close(stub.gate)
	mustToken(t, a)
	if n := stub.calls.Load(); n != 1 {
		t.Errorf("expected the original fetch to be reused, got %d prove calls", n)
	}
}

func TestTokenBacksOffAfterFailure(t *testing.T) {
	stub := &proveStub{}
	stub.fail.Store(true)
	a, clock := newTestAuth(t, stub)

	if _, err := a.Token(context.Background()); err == nil {
		t.Fatal("expected first fetch to fail")
	}

	// During backoff, callers fail fast without calling prove.
	for range 5 {
		if _, err := a.Token(context.Background()); err == nil {
			t.Fatal("expected error during backoff")
		}
	}
	if n := stub.calls.Load(); n != 1 {
		t.Fatalf("expected 1 prove call during backoff, got %d", n)
	}

	// After the backoff, a fetch is tried again and succeeds.
	stub.fail.Store(false)
	clock.Advance(minBackoff)
	mustToken(t, a)
	if n := stub.calls.Load(); n != 2 {
		t.Errorf("expected a retry after backoff, got %d prove calls", n)
	}
}

func TestFailedBackgroundRefreshKeepsServingToken(t *testing.T) {
	stub := &proveStub{}
	a, clock := newTestAuth(t, stub)

	first := mustToken(t, a)
	stub.fail.Store(true)
	clock.Advance(a.refreshAfter + time.Second)

	mustToken(t, a) // triggers the background refresh, which fails
	waitFor(t, func() bool {
		a.mu.Lock()
		defer a.mu.Unlock()
		return a.failures == 1
	})

	if got := mustToken(t, a); got != first {
		t.Error("expected the still-valid token after a failed refresh")
	}
	if n := stub.calls.Load(); n != 2 {
		t.Errorf("expected no extra fetch during backoff, got %d prove calls", n)
	}
}

func TestBackoffGrowsAndCaps(t *testing.T) {
	for failures, want := range map[int]time.Duration{1: time.Second, 2: 2 * time.Second, 3: 4 * time.Second, 10: maxBackoff, 100: maxBackoff} {
		if got := backoff(failures); got != want {
			t.Errorf("backoff(%d) = %s, want %s", failures, got, want)
		}
	}
}

func TestInvalidateIgnoresNewerToken(t *testing.T) {
	stub := &proveStub{}
	a, _ := newTestAuth(t, stub)

	tok := mustToken(t, a)
	a.Invalidate("some-older-token")
	if mustToken(t, a) != tok || stub.calls.Load() != 1 {
		t.Error("expected the cached token to survive")
	}

	a.Invalidate(tok)
	if mustToken(t, a) == tok {
		t.Error("expected a new token after invalidating the current one")
	}
}

func TestTransportRetriesOnceAfter401(t *testing.T) {
	stub := &proveStub{}
	var apiCalls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == provePath {
			stub.ServeHTTP(w, r)
			return
		}
		if apiCalls.Add(1) == 1 {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if !strings.HasPrefix(r.Header.Get("Authorization"), "Salter ") {
			t.Errorf("missing Salter header: %q", r.Header.Get("Authorization"))
		}
	}))
	defer srv.Close()

	a := New(srv.Client(), srv.URL)
	c := &http.Client{Transport: &Transport{Base: http.DefaultTransport, Auth: a}}

	req, _ := http.NewRequest(http.MethodGet, srv.URL+"/api/nots/x", http.NoBody)
	resp, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Errorf("expected 200 after retry, got %d", resp.StatusCode)
	}
	if req.Header.Get("Authorization") != "" {
		t.Error("transport modified the caller's request")
	}
	if p, api := stub.calls.Load(), apiCalls.Load(); p != 2 || api != 2 {
		t.Errorf("expected 2 prove and 2 api calls, got %d and %d", p, api)
	}
}
