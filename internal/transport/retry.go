package transport

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

// Retry retries requests that NEPSE drops or leaves hanging.
//
// NEPSE sometimes never answers a request at all, or closes the connection
// right after receiving it, while the requests around it succeed in
// milliseconds. So each attempt gets AttemptTimeout to start answering
// (receive headers), and a failed attempt is retried on a new connection.
//
// Only GET and HEAD requests without a body are retried. The caller's
// context still bounds the whole call, retries included.
type Retry struct {
	Base http.RoundTripper
	// Attempts is the maximum number of tries, including the first.
	Attempts int
	// AttemptTimeout is how long one attempt may wait for response headers.
	// Reading the body is not limited by it. Zero or less means no limit.
	AttemptTimeout time.Duration
	// Backoff is the wait before the second attempt; it doubles after that.
	Backoff time.Duration
}

// errAttemptTimeout reports an attempt that got no response headers in time.
var errAttemptTimeout = errors.New("no response headers within attempt timeout")

func (t *Retry) RoundTrip(req *http.Request) (*http.Response, error) {
	if !retryable(req) || t.Attempts <= 1 {
		return t.Base.RoundTrip(req)
	}

	wait := t.Backoff
	for attempt := 1; ; attempt++ {
		resp, err := t.try(req)
		if !shouldRetry(resp, err) || req.Context().Err() != nil {
			return resp, err
		}
		if attempt == t.Attempts {
			if err != nil {
				return nil, fmt.Errorf("gave up after %d attempts: %w", attempt, err)
			}
			return resp, nil
		}

		if resp != nil {
			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
			resp.Body.Close()
		}

		select {
		case <-time.After(wait):
			wait *= 2
		case <-req.Context().Done():
			return nil, req.Context().Err()
		}
	}
}

// try makes one attempt, cancelling it if no headers arrive within
// AttemptTimeout. The attempt's context stays alive until the body is closed.
func (t *Retry) try(req *http.Request) (*http.Response, error) {
	if t.AttemptTimeout <= 0 {
		return t.Base.RoundTrip(req)
	}

	ctx, cancel := context.WithCancel(req.Context())
	timedOut := make(chan struct{})
	timer := time.AfterFunc(t.AttemptTimeout, func() {
		close(timedOut)
		cancel()
	})

	resp, err := t.Base.RoundTrip(req.Clone(ctx))
	if !timer.Stop() {
		// The timer fired: whatever came back belongs to a cancelled attempt.
		<-timedOut
		if resp != nil {
			resp.Body.Close()
		}
		cancel()
		if req.Context().Err() != nil {
			return nil, req.Context().Err()
		}
		return nil, errAttemptTimeout
	}
	if err != nil {
		cancel()
		return nil, err
	}

	resp.Body = &cancelOnClose{ReadCloser: resp.Body, cancel: cancel}
	return resp, nil
}

// retryable reports whether req can safely be sent again.
func retryable(req *http.Request) bool {
	if req.Method != http.MethodGet && req.Method != http.MethodHead {
		return false
	}
	return req.Body == nil || req.Body == http.NoBody
}

// shouldRetry reports whether an attempt's outcome is worth retrying: a
// transport error (dropped connection, attempt timeout) or a gateway error.
func shouldRetry(resp *http.Response, err error) bool {
	if err != nil {
		return true
	}
	switch resp.StatusCode {
	case http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return true
	}
	return false
}

// cancelOnClose releases an attempt's context once its body is closed.
type cancelOnClose struct {
	io.ReadCloser
	cancel context.CancelFunc
}

func (b *cancelOnClose) Close() error {
	err := b.ReadCloser.Close()
	b.cancel()
	return err
}
