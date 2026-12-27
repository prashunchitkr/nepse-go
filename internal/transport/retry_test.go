package transport

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// newRetryClient returns a client whose transport retries quickly.
func newRetryClient() *http.Client {
	return &http.Client{Transport: &Retry{
		Base:           http.DefaultTransport.(*http.Transport).Clone(),
		Attempts:       3,
		AttemptTimeout: 100 * time.Millisecond,
		Backoff:        time.Millisecond,
	}}
}

// get performs a GET and returns the status and body.
func get(t *testing.T, c *http.Client, ctx context.Context, url string) (int, string, error) {
	t.Helper()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, url, http.NoBody)
	resp, err := c.Do(req)
	if err != nil {
		return 0, "", err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	return resp.StatusCode, string(body), err
}

func TestRetryAfterStalledAttempt(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			<-r.Context().Done() // never answer the first attempt
			return
		}
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()

	start := time.Now()
	status, body, err := get(t, newRetryClient(), context.Background(), srv.URL)
	if err != nil || status != 200 || body != "ok" {
		t.Fatalf("got %d %q %v", status, body, err)
	}
	if calls.Load() != 2 {
		t.Errorf("expected 2 attempts, got %d", calls.Load())
	}
	if d := time.Since(start); d > time.Second {
		t.Errorf("stalled attempt was not cut short: took %s", d)
	}
}

func TestRetryAfterDroppedConnection(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			conn, _, _ := w.(http.Hijacker).Hijack()
			conn.Close() // close without answering, as NEPSE does
			return
		}
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()

	if status, body, err := get(t, newRetryClient(), context.Background(), srv.URL); err != nil || status != 200 || body != "ok" {
		t.Fatalf("got %d %q %v", status, body, err)
	}
}

func TestRetryOnGatewayErrorButNot500(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := calls.Add(1)
		switch {
		case r.URL.Path == "/500":
			w.WriteHeader(http.StatusInternalServerError)
		case n == 1:
			w.WriteHeader(http.StatusServiceUnavailable)
		default:
			_, _ = w.Write([]byte("ok"))
		}
	}))
	defer srv.Close()
	c := newRetryClient()

	if status, _, err := get(t, c, context.Background(), srv.URL); err != nil || status != 200 {
		t.Fatalf("expected 503 to be retried: %d %v", status, err)
	}

	calls.Store(0)
	if status, _, _ := get(t, c, context.Background(), srv.URL+"/500"); status != 500 || calls.Load() != 1 {
		t.Errorf("expected one attempt returning 500, got %d after %d", status, calls.Load())
	}
}

func TestRetryGivesUpAfterAttempts(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		<-r.Context().Done()
	}))
	defer srv.Close()

	_, _, err := get(t, newRetryClient(), context.Background(), srv.URL)
	if err == nil || !strings.Contains(err.Error(), "gave up after 3 attempts") || !errors.Is(err, errAttemptTimeout) {
		t.Errorf("unexpected error: %v", err)
	}
	if calls.Load() != 3 {
		t.Errorf("expected 3 attempts, got %d", calls.Load())
	}
}

func TestRetryStopsWhenCallerCancels(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		<-r.Context().Done()
	}))
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()

	_, _, err := get(t, newRetryClient(), ctx, srv.URL)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("expected the caller's deadline, got %v", err)
	}
	if calls.Load() != 1 {
		t.Errorf("expected no retry after the caller's deadline, got %d attempts", calls.Load())
	}
}

func TestRetrySlowBodyIsNotCutOff(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.(http.Flusher).Flush()
		time.Sleep(300 * time.Millisecond) // longer than the attempt timeout
		_, _ = w.Write([]byte("late body"))
	}))
	defer srv.Close()

	if status, body, err := get(t, newRetryClient(), context.Background(), srv.URL); err != nil || status != 200 || body != "late body" {
		t.Fatalf("got %d %q %v", status, body, err)
	}
}

func TestRetrySkipsNonIdempotentRequests(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer srv.Close()

	resp, err := newRetryClient().Post(srv.URL, "text/plain", strings.NewReader("x"))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if calls.Load() != 1 {
		t.Errorf("expected a POST to be sent once, got %d", calls.Load())
	}
}
