package auth

import (
	"io"
	"net/http"
)

// Transport adds the Salter Authorization header to each request. On a 401 it
// drops the token, fetches a new one and retries once.
type Transport struct {
	Base http.RoundTripper
	Auth *Authenticator
}

func (t *Transport) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, token, err := t.do(req)
	if err != nil || resp.StatusCode != http.StatusUnauthorized {
		return resp, err
	}

	// Only retry requests whose body can be replayed.
	if req.Body != nil && req.Body != http.NoBody && req.GetBody == nil {
		return resp, nil
	}

	_, _ = io.Copy(io.Discard, resp.Body)
	resp.Body.Close()

	t.Auth.Invalidate(token)

	resp, _, err = t.do(req)
	return resp, err
}

func (t *Transport) do(req *http.Request) (*http.Response, string, error) {
	token, err := t.Auth.Token(req.Context())
	if err != nil {
		return nil, "", err
	}

	// A RoundTripper must not modify the caller's request.
	r := req.Clone(req.Context())
	if req.GetBody != nil {
		if r.Body, err = req.GetBody(); err != nil {
			return nil, "", err
		}
	}
	r.Header.Set("Authorization", "Salter "+token)

	resp, err := t.Base.RoundTrip(r)
	return resp, token, err
}
