package nepse

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// liveMarketJSON is a trimmed real /api/nots/lives-market response.
const liveMarketJSON = `[null,{"securityId":"9301","securityName":"Shreenagar Agritech Industries Limited","symbol":"SAIL","indexId":58,"openPrice":793.00,"highPrice":804.00,"lowPrice":770.00,"totalTradeQuantity":10636,"totalTradeValue":8325026.90,"lastTradedPrice":783.00,"percentageChange":-1.26,"lastUpdatedDateTime":"2026-12-23 14:59:59.977475","lastTradedVolume":10,"previousClose":793.00,"averageTradedPrice":782.72}]`

// newTestClient serves the prove endpoint plus the given API routes.
func newTestClient(t *testing.T, routes map[string]string) *Client {
	t.Helper()
	c, _ := newCountingTestClient(t, routes)
	return c
}

// newCountingTestClient is newTestClient that also reports how many times
// each API path was requested.
func newCountingTestClient(t *testing.T, routes map[string]string) (*Client, func(path string) int) {
	t.Helper()

	var mu sync.Mutex
	hits := map[string]int{}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/authenticate/prove" {
			_, _ = w.Write([]byte(`{"accessToken":"` + strings.Repeat("abcdefghij", 15) + `","salt2":456}`))
			return
		}
		if !strings.HasPrefix(r.Header.Get("Authorization"), "Salter ") {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		mu.Lock()
		hits[r.URL.Path]++
		mu.Unlock()
		body, ok := routes[r.URL.Path]
		if !ok {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)

	c, err := NewClient(WithBaseURL(srv.URL))
	if err != nil {
		t.Fatal(err)
	}
	return c, func(path string) int {
		mu.Lock()
		defer mu.Unlock()
		return hits[path]
	}
}

func TestGetLivePrice(t *testing.T) {
	c := newTestClient(t, map[string]string{"/api/nots/lives-market": liveMarketJSON})

	p, err := c.GetLivePrice(context.Background(), "sail")
	if err != nil {
		t.Fatal(err)
	}
	if p.SecurityID != 9301 || p.Symbol != "SAIL" || p.LastTradedPrice != 783.00 ||
		p.PercentageChange != -1.26 || p.TotalTradeQuantity != 10636 || p.TotalTradeValue != 8325026.90 {
		t.Errorf("unexpected live price: %+v", p)
	}
}

func TestGetLivePriceNotFound(t *testing.T) {
	c := newTestClient(t, map[string]string{"/api/nots/lives-market": liveMarketJSON})

	if _, err := c.GetLivePrice(context.Background(), "NABIL"); !errors.Is(err, ErrSymbolNotFound) {
		t.Errorf("expected ErrSymbolNotFound, got %v", err)
	}
}

func TestAPIError(t *testing.T) {
	c := newTestClient(t, nil)

	_, err := c.GetNepseIndex(context.Background())
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusNotFound {
		t.Errorf("expected 404 APIError, got %v", err)
	}
}

func TestGetSecurities(t *testing.T) {
	c := newTestClient(t, map[string]string{
		"/api/nots/security": `[{"id":2790,"symbol":"ACLBSL","securityName":"Aarambha","name":"(ACLBSL) Aarambha","activeStatus":"A"}]`,
	})

	s, err := c.GetSecurities(context.Background(), true)
	if err != nil {
		t.Fatal(err)
	}
	if len(s) != 1 || s[0].ID != 2790 || s[0].Symbol != "ACLBSL" {
		t.Errorf("unexpected securities: %+v", s)
	}
}

func TestNewClientRejectsBadBaseURL(t *testing.T) {
	if _, err := NewClient(WithBaseURL("not a url")); err == nil {
		t.Error("expected error for invalid base URL")
	}
}

func TestLivePriceSecurityIDForms(t *testing.T) {
	for _, in := range []string{`{"securityId":"9301"}`, `{"securityId":9301}`} {
		var p LivePrice
		if err := json.Unmarshal([]byte(in), &p); err != nil || p.SecurityID != 9301 {
			t.Errorf("%s: got %d, %v", in, p.SecurityID, err)
		}
	}

	var p LivePrice
	if err := json.Unmarshal([]byte(`{"securityId":"abc"}`), &p); err == nil {
		t.Error("expected error for non-numeric securityId")
	}
}
