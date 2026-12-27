// Package nepse is a client for the Nepal Stock Exchange (NEPSE) web API.
package nepse

import (
	"crypto/tls"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/prashunchitkr/nepse-go/internal/auth"
	"github.com/prashunchitkr/nepse-go/internal/transport"
)

const (
	defaultBaseURL = "https://nepalstock.com.np"
	defaultTimeout = 30 * time.Second

	// NEPSE answers most requests in milliseconds but occasionally never
	// answers one at all, so attempts are cut short and retried.
	defaultAttempts       = 3
	defaultAttemptTimeout = 8 * time.Second
	retryBackoff          = 250 * time.Millisecond
)

// Client is a NEPSE API client. It is safe for concurrent use. It caches
// its auth token and the symbol-to-ID table, so create one and share it.
type Client struct {
	httpClient *http.Client
	baseURL    string
	symbols    *symbolCache
}

type config struct {
	baseURL        string
	timeout        time.Duration
	attempts       int
	attemptTimeout time.Duration
	transport      http.RoundTripper
	insecureTLS    bool
}

// Option configures a Client.
type Option func(*config)

// WithBaseURL sets the API base URL, e.g. to point the client at a test server.
func WithBaseURL(baseURL string) Option {
	return func(c *config) { c.baseURL = baseURL }
}

// WithTimeout sets the time limit for each call, retries included. The
// default is 30s.
func WithTimeout(d time.Duration) Option {
	return func(c *config) { c.timeout = d }
}

// WithRetries sets how many times a call is tried in all when NEPSE drops a
// request or does not start answering within the attempt timeout. The
// default is 3; 1 disables retries.
func WithRetries(attempts int) Option {
	return func(c *config) { c.attempts = attempts }
}

// WithAttemptTimeout sets how long one attempt may wait for NEPSE to start
// answering before it is abandoned and retried. The default is 8s. Keep
// attempts × attempt timeout within the timeout set by WithTimeout.
func WithAttemptTimeout(d time.Duration) Option {
	return func(c *config) { c.attemptTimeout = d }
}

// WithTransport sets the underlying HTTP transport. The client wraps it to add
// NEPSE's headers and authentication.
func WithTransport(rt http.RoundTripper) Option {
	return func(c *config) { c.transport = rt }
}

// WithInsecureTLS disables TLS certificate verification. Use it only if
// NEPSE's certificate fails to verify on your system. It is ignored when
// WithTransport is given.
func WithInsecureTLS() Option {
	return func(c *config) { c.insecureTLS = true }
}

// NewClient returns a Client configured by the given options.
func NewClient(options ...Option) (*Client, error) {
	cfg := config{
		baseURL:        defaultBaseURL,
		timeout:        defaultTimeout,
		attempts:       defaultAttempts,
		attemptTimeout: defaultAttemptTimeout,
	}
	for _, opt := range options {
		opt(&cfg)
	}

	u, err := url.Parse(cfg.baseURL)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return nil, fmt.Errorf("nepse: invalid base URL %q", cfg.baseURL)
	}
	baseURL := strings.TrimRight(cfg.baseURL, "/")

	base := cfg.transport
	if base == nil {
		tr := http.DefaultTransport.(*http.Transport).Clone()
		if cfg.insecureTLS {
			tr.TLSClientConfig = &tls.Config{InsecureSkipVerify: true} //nolint:gosec // opt-in
		}
		base = tr
	}
	retrying := &transport.Retry{
		Base:           base,
		Attempts:       cfg.attempts,
		AttemptTimeout: cfg.attemptTimeout,
		Backoff:        retryBackoff,
	}
	withHeaders := &transport.Headers{Base: retrying}

	authenticator := auth.New(&http.Client{Timeout: cfg.timeout, Transport: withHeaders}, baseURL)

	return &Client{
		httpClient: &http.Client{
			Timeout:   cfg.timeout,
			Transport: &auth.Transport{Base: withHeaders, Auth: authenticator},
		},
		baseURL: baseURL,
		symbols: newSymbolCache(),
	}, nil
}
