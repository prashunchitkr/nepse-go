// Package auth obtains and caches the "Salter" token NEPSE requires on its
// /api/nots endpoints, and provides a RoundTripper that attaches it.
//
// NEPSE tokens are encrypted (no readable expiry) and were measured to stay
// valid for 45-60 seconds, so the Authenticator tracks token age itself:
//
//   - A token younger than refreshAfter is served from cache.
//   - Between refreshAfter and maxAge it is still served, while a single
//     background fetch replaces it, so callers never wait on a routine refresh.
//   - Past maxAge (or after Invalidate) callers wait for a fresh token.
//
// Only one fetch runs at a time and every waiter shares its result. The fetch
// is detached from any caller's context, so a cancelled caller neither aborts
// it for others nor has to wait for it. After a failed fetch, further fetches
// are held off with exponential backoff, so an outage does not turn into one
// prove request per API call.
package auth

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"
)

const (
	provePath = "/api/authenticate/prove"

	defaultMaxAge       = 40 * time.Second
	defaultRefreshAfter = 30 * time.Second
	defaultFetchTimeout = 30 * time.Second
	minBackoff          = 1 * time.Second
	maxBackoff          = 30 * time.Second
)

// prove is the response of the prove endpoint.
type prove struct {
	AccessToken string `json:"accessToken"`
	Salt1       int32  `json:"salt1"`
	Salt2       int32  `json:"salt2"`
	Salt3       int32  `json:"salt3"`
	Salt4       int32  `json:"salt4"`
	Salt5       int32  `json:"salt5"`
}

// flight is one in-progress token fetch shared by all callers waiting on it.
type flight struct {
	done  chan struct{} // closed when token and err are set
	token string
	err   error
}

// Authenticator fetches and caches the Salter token. It is safe for
// concurrent use and should be shared: one per Client.
type Authenticator struct {
	httpClient *http.Client
	baseURL    string

	// Fixed after New; tests override them.
	maxAge       time.Duration
	refreshAfter time.Duration
	fetchTimeout time.Duration
	now          func() time.Time

	mu        sync.Mutex
	token     string
	fetchedAt time.Time // when the fetch that produced token started
	inflight  *flight
	failures  int       // consecutive failed fetches
	lastErr   error     // error of the last failed fetch
	retryAt   time.Time // no new fetch before this time after a failure
}

// New returns an Authenticator that calls the prove endpoint under baseURL
// using httpClient, which must not itself use the Authenticator's transport.
func New(httpClient *http.Client, baseURL string) *Authenticator {
	return &Authenticator{
		httpClient:   httpClient,
		baseURL:      baseURL,
		maxAge:       defaultMaxAge,
		refreshAfter: defaultRefreshAfter,
		fetchTimeout: defaultFetchTimeout,
		now:          time.Now,
	}
}

// Token returns a valid token, fetching one if needed. It returns early with
// ctx's error if ctx ends first; the fetch carries on for other callers.
func (a *Authenticator) Token(ctx context.Context) (string, error) {
	a.mu.Lock()
	now := a.now()

	if a.token != "" {
		age := now.Sub(a.fetchedAt)
		if age < a.maxAge {
			if age >= a.refreshAfter && a.inflight == nil && !now.Before(a.retryAt) {
				a.startFetch()
			}
			token := a.token
			a.mu.Unlock()
			return token, nil
		}
	}

	f := a.inflight
	if f == nil {
		if now.Before(a.retryAt) {
			err := fmt.Errorf("auth: no token, next attempt in %s: %w",
				a.retryAt.Sub(now).Round(time.Millisecond), a.lastErr)
			a.mu.Unlock()
			return "", err
		}
		f = a.startFetch()
	}
	a.mu.Unlock()

	select {
	case <-f.done:
		return f.token, f.err
	case <-ctx.Done():
		return "", ctx.Err()
	}
}

// Invalidate drops the cached token if it is still the one given. Passing
// the token the server rejected keeps a caller from discarding a newer token
// that another caller has just fetched.
func (a *Authenticator) Invalidate(stale string) {
	a.mu.Lock()
	defer a.mu.Unlock()

	if a.token == stale {
		a.token = ""
	}
}

// startFetch starts a background fetch. a.mu must be held.
func (a *Authenticator) startFetch() *flight {
	f := &flight{done: make(chan struct{})}
	a.inflight = f
	started := a.now()

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), a.fetchTimeout)
		token, err := a.fetch(ctx)
		cancel()

		a.mu.Lock()
		a.inflight = nil
		if err != nil {
			a.failures++
			a.lastErr = err
			a.retryAt = a.now().Add(backoff(a.failures))
		} else {
			a.token = token
			a.fetchedAt = started
			a.failures = 0
			a.lastErr = nil
			a.retryAt = time.Time{}
		}
		f.token, f.err = token, err
		a.mu.Unlock()

		close(f.done)
	}()

	return f
}

// backoff returns the wait after the given number of consecutive failures:
// 1s, 2s, 4s, ... capped at maxBackoff.
func backoff(failures int) time.Duration {
	d := minBackoff
	for i := 1; i < failures && d < maxBackoff; i++ {
		d *= 2
	}
	return min(d, maxBackoff)
}

func (a *Authenticator) fetch(ctx context.Context) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, a.baseURL+provePath, http.NoBody)
	if err != nil {
		return "", fmt.Errorf("auth: %w", err)
	}

	resp, err := a.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("auth: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("auth: prove: unexpected status %s", resp.Status)
	}

	var p prove
	if err := json.NewDecoder(resp.Body).Decode(&p); err != nil {
		return "", fmt.Errorf("auth: prove: decode: %w", err)
	}

	return deriveSalterToken(&p)
}

// deriveSalterToken removes five characters from the access token, at
// positions computed from the salts, to produce the Salter token.
func deriveSalterToken(p *prove) (string, error) {
	s1, s2, s3, s4, s5 := p.Salt1, p.Salt2, p.Salt3, p.Salt4, p.Salt5
	if s1 < 0 || s2 < 0 || s3 < 0 || s4 < 0 || s5 < 0 {
		// Negative digits would index outside lookupTable.
		return "", fmt.Errorf("auth: negative salt in prove response")
	}

	// The indexes are strictly increasing; the last is at most 128.
	idxs := [...]int32{
		cdx(s1, s2, s3, s4, s5),
		rdx(s1, s2, s3, s4, s5),
		bdx(s1, s2, s3, s4, s5),
		ndx(s1, s2, s3, s4, s5),
		mdx(s1, s2, s3, s4, s5),
	}

	token := p.AccessToken
	if last := idxs[len(idxs)-1]; int(last) >= len(token) {
		return "", fmt.Errorf("auth: access token too short (%d chars, need more than %d)", len(token), last)
	}

	var b strings.Builder
	b.Grow(len(token) - len(idxs))

	prev := int32(-1)
	for _, idx := range idxs {
		b.WriteString(token[prev+1 : idx])
		prev = idx
	}
	b.WriteString(token[prev+1:])

	return b.String(), nil
}
