package main

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/prashunchitkr/nepse-go/pkg/nepse"
)

// upstream fakes NEPSE: the prove endpoint plus fixed responses per path.
type upstream struct {
	mu     sync.Mutex
	routes map[string]string // path -> body; missing paths return 404
	status map[string]int    // path -> non-200 status
	hits   map[string]int
}

func (u *upstream) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/api/authenticate/prove" {
		_, _ = w.Write([]byte(`{"accessToken":"` + strings.Repeat("abcdefghij", 15) + `","salt2":456}`))
		return
	}
	u.mu.Lock()
	u.hits[r.URL.Path]++
	body, ok := u.routes[r.URL.Path]
	status := u.status[r.URL.Path]
	u.mu.Unlock()

	switch {
	case status != 0:
		w.WriteHeader(status)
	case !ok:
		w.WriteHeader(http.StatusNotFound)
	default:
		_, _ = w.Write([]byte(body))
	}
}

func (u *upstream) hitCount(path string) int {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.hits[path]
}

// newTestAPI starts the web API in front of a fake NEPSE.
func newTestAPI(t *testing.T, routes map[string]string) (*httptest.Server, *upstream) {
	t.Helper()

	up := &upstream{routes: routes, status: map[string]int{}, hits: map[string]int{}}
	upSrv := httptest.NewServer(up)
	t.Cleanup(upSrv.Close)

	client, err := nepse.NewClient(nepse.WithBaseURL(upSrv.URL), nepse.WithRetries(1))
	if err != nil {
		t.Fatal(err)
	}
	api := httptest.NewServer(newServer(client, slog.New(slog.NewTextHandler(io.Discard, nil))).routes())
	t.Cleanup(api.Close)
	return api, up
}

// getJSON fetches path from the API and decodes the body into a generic value.
func getJSON(t *testing.T, api *httptest.Server, path string) (int, any) {
	t.Helper()
	resp, err := http.Get(api.URL + path)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if ct := resp.Header.Get("Content-Type"); ct != "application/json" {
		t.Errorf("%s: Content-Type %q", path, ct)
	}
	var v any
	if err := json.NewDecoder(resp.Body).Decode(&v); err != nil {
		t.Fatalf("%s: decode: %v", path, err)
	}
	return resp.StatusCode, v
}

const (
	liveJSON    = `[{"securityId":"131","symbol":"NABIL","lastTradedPrice":555},{"securityId":"9999","symbol":"GBILD86/87","lastTradedPrice":1184.5}]`
	gainersJSON = `[{"symbol":"BGWT","ltp":467,"cp":467,"pointChange":27.1,"percentageChange":6.16,"securityName":"Bhagawati","securityId":9214},{"symbol":"LSH12","ltp":9.38,"cp":9.38,"pointChange":0.33,"percentageChange":3.65,"securityName":"L","securityId":2}]`
)

func TestMarketStatus(t *testing.T) {
	api, _ := newTestAPI(t, map[string]string{
		"/api/nots/nepse-data/market-open": `{"isOpen":"CLOSE","asOf":"2026-12-23T15:00:00","id":80}`,
	})

	status, body := getJSON(t, api, "/api/v1/market/status")
	want := map[string]any{"state": "CLOSE", "isOpen": false, "asOf": "2026-12-23T15:00:00"}
	if status != 200 || !equalJSON(body, want) {
		t.Errorf("got %d %v, want %v", status, body, want)
	}
}

func TestLivePriceSharesOneUpstreamFetch(t *testing.T) {
	api, up := newTestAPI(t, map[string]string{"/api/nots/lives-market": liveJSON})

	for _, sym := range []string{"nabil", "GBILD86/87"} {
		status, body := getJSON(t, api, "/api/v1/live/"+sym)
		if status != 200 || body.(map[string]any)["symbol"] != strings.ToUpper(sym) {
			t.Errorf("%s: got %d %v", sym, status, body)
		}
	}
	if status, _ := getJSON(t, api, "/api/v1/live/NOPE"); status != 404 {
		t.Errorf("unknown symbol: got %d, want 404", status)
	}

	if n := up.hitCount("/api/nots/lives-market"); n != 1 {
		t.Errorf("expected one upstream fetch for all symbols, got %d", n)
	}
}

func TestTopListsRenameAndLimit(t *testing.T) {
	api, _ := newTestAPI(t, map[string]string{"/api/nots/top-ten/top-gainer": gainersJSON})

	status, body := getJSON(t, api, "/api/v1/top/gainers?limit=1")
	list, _ := body.([]any)
	if status != 200 || len(list) != 1 {
		t.Fatalf("got %d %v", status, body)
	}
	g := list[0].(map[string]any)
	if g["symbol"] != "BGWT" || g["lastTradedPrice"] != 467.0 || g["closePrice"] != 467.0 {
		t.Errorf("unexpected entry: %v", g)
	}

	if status, _ := getJSON(t, api, "/api/v1/top/nope"); status != 404 {
		t.Errorf("unknown list: got %d, want 404", status)
	}
	if status, _ := getJSON(t, api, "/api/v1/top/gainers?limit=abc"); status != 400 {
		t.Errorf("bad limit: got %d, want 400", status)
	}
}

func TestSecurity(t *testing.T) {
	api, _ := newTestAPI(t, map[string]string{
		"/api/nots/security":     `[{"id":131,"symbol":"NABIL"}]`,
		"/api/nots/security/131": `{"securityMcsData":{"securityId":"131","lastTradedPrice":555},"securityData":{"id":131,"symbol":"NABIL","sector":"Commercial Banks"}}`,
	})

	status, body := getJSON(t, api, "/api/v1/securities/nabil")
	m, _ := body.(map[string]any)
	info, _ := m["info"].(map[string]any)
	trade, _ := m["trade"].(map[string]any)
	if status != 200 || info["sector"] != "Commercial Banks" || trade["lastTradedPrice"] != 555.0 {
		t.Errorf("got %d %v", status, body)
	}

	if status, _ := getJSON(t, api, "/api/v1/securities/NOPE"); status != 404 {
		t.Errorf("unknown symbol: got %d, want 404", status)
	}
	if status, _ := getJSON(t, api, "/api/v1/securities/bad%20symbol!"); status != 400 {
		t.Errorf("invalid symbol: got %d, want 400", status)
	}
}

func TestIndexHistoryValidation(t *testing.T) {
	api, _ := newTestAPI(t, map[string]string{
		"/api/nots/index/history/58": `{"content":[{"businessDate":"2026-12-23","closingIndex":2573.58}],"number":0,"size":1,"totalPages":231,"last":false}`,
	})

	status, body := getJSON(t, api, "/api/v1/indices/58/history?size=1")
	if status != 200 || body.(map[string]any)["totalPages"] != 231.0 {
		t.Errorf("got %d %v", status, body)
	}
	for _, q := range []string{"/api/v1/indices/abc/history", "/api/v1/indices/58/history?size=0", "/api/v1/indices/58/history?page=-1"} {
		if status, _ := getJSON(t, api, q); status != 400 {
			t.Errorf("%s: got %d, want 400", q, status)
		}
	}
}

func TestUpstreamErrorsMapToGatewayStatus(t *testing.T) {
	api, up := newTestAPI(t, map[string]string{"/api/nots/nepse-index": `[]`})
	up.status["/api/nots/nepse-index"] = http.StatusInternalServerError

	status, body := getJSON(t, api, "/api/v1/indices")
	if status != http.StatusBadGateway || body.(map[string]any)["error"] != "NEPSE returned status 500" {
		t.Errorf("got %d %v", status, body)
	}

	// Errors are not cached: once NEPSE recovers, the next request succeeds.
	up.mu.Lock()
	delete(up.status, "/api/nots/nepse-index")
	up.mu.Unlock()
	if status, _ := getJSON(t, api, "/api/v1/indices"); status != 200 {
		t.Errorf("after recovery: got %d, want 200", status)
	}
}

func TestUnknownRouteAndHealth(t *testing.T) {
	api, _ := newTestAPI(t, nil)

	if status, _ := getJSON(t, api, "/nope"); status != 404 {
		t.Errorf("unknown route: got %d, want 404", status)
	}
	if status, body := getJSON(t, api, "/healthz"); status != 200 || body.(map[string]any)["status"] != "ok" {
		t.Errorf("health: got %d %v", status, body)
	}
}

func equalJSON(a, b any) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return string(x) == string(y)
}
