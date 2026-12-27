// Package transport sets the browser-like headers NEPSE expects on every request.
package transport

import "net/http"

const (
	userAgent = "Mozilla/5.0 (X11; Linux x86_64; rv:149.0) Gecko/20100101 Firefox/149.0"
	referer   = "https://nepalstock.com.np/"
	accept    = "application/json"
)

// Headers wraps base so every request carries the headers NEPSE expects.
type Headers struct {
	Base http.RoundTripper
}

func (t *Headers) RoundTrip(req *http.Request) (*http.Response, error) {
	// A RoundTripper must not modify the caller's request.
	r := req.Clone(req.Context())
	r.Header.Set("User-Agent", userAgent)
	r.Header.Set("Referer", referer)
	r.Header.Set("Accept", accept)

	return t.Base.RoundTrip(r)
}
