package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/prashunchitkr/nepse-go/pkg/nepse"
)

// How long each kind of data is cached. NEPSE updates live data every few
// seconds during trading; reference data changes rarely.
const (
	liveTTL      = 5 * time.Second
	marketTTL    = 10 * time.Second
	historyTTL   = 5 * time.Minute
	companiesTTL = time.Hour
)

// symbolPattern matches NEPSE symbols, which can contain "/" (e.g. GBILD86/87).
var symbolPattern = regexp.MustCompile(`^[A-Za-z0-9/]{1,24}$`)

type server struct {
	nepse  *nepse.Client
	cache  *cache
	logger *slog.Logger
}

func newServer(client *nepse.Client, logger *slog.Logger) *server {
	return &server{nepse: client, cache: newCache(), logger: logger}
}

func (s *server) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.health)
	mux.HandleFunc("GET /api/v1/market/status", s.marketStatus)
	mux.HandleFunc("GET /api/v1/market/summary", s.marketSummary)
	mux.HandleFunc("GET /api/v1/indices", s.indices)
	mux.HandleFunc("GET /api/v1/indices/{id}/history", s.indexHistory)
	mux.HandleFunc("GET /api/v1/top/{list}", s.top)
	mux.HandleFunc("GET /api/v1/live", s.liveMarket)
	mux.HandleFunc("GET /api/v1/live/{symbol...}", s.livePrice)
	mux.HandleFunc("GET /api/v1/securities/{symbol...}", s.security)
	mux.HandleFunc("GET /api/v1/companies", s.companies)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		writeError(w, http.StatusNotFound, "no such endpoint")
	})
	return s.logRequests(mux)
}

func (s *server) health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 0, map[string]string{"status": "ok"})
}

// marketStatusResponse renames NEPSE's confusingly named "isOpen" string.
type marketStatusResponse struct {
	State  string `json:"state"`
	IsOpen bool   `json:"isOpen"`
	AsOf   string `json:"asOf"`
}

func (s *server) marketStatus(w http.ResponseWriter, r *http.Request) {
	st, err := cached(r.Context(), s.cache, "status", marketTTL, s.nepse.GetMarketStatus)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, marketTTL, marketStatusResponse{State: st.State, IsOpen: st.IsOpen(), AsOf: st.AsOf})
}

type marketSummaryResponse struct {
	TotalTurnover             float64 `json:"totalTurnover"`
	TotalTradedShares         uint64  `json:"totalTradedShares"`
	TotalTransactions         uint64  `json:"totalTransactions"`
	TotalScripsTraded         uint64  `json:"totalScripsTraded"`
	MarketCapitalization      float64 `json:"marketCapitalization"`
	FloatMarketCapitalization float64 `json:"floatMarketCapitalization"`
}

func (s *server) marketSummary(w http.ResponseWriter, r *http.Request) {
	sum, err := cached(r.Context(), s.cache, "summary", marketTTL, s.nepse.GetMarketSummary)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, marketTTL, marketSummaryResponse(*sum))
}

func (s *server) indices(w http.ResponseWriter, r *http.Request) {
	idx, err := cached(r.Context(), s.cache, "indices", marketTTL, s.nepse.GetNepseIndex)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, marketTTL, idx)
}

func (s *server) indexHistory(w http.ResponseWriter, r *http.Request) {
	id, err1 := strconv.ParseUint(r.PathValue("id"), 10, 32)
	page, err2 := queryInt(r, "page", 0)
	size, err3 := queryInt(r, "size", 20)
	if err := errors.Join(err1, err2, err3); err != nil || page < 0 || size < 1 || size > 500 {
		writeError(w, http.StatusBadRequest, "id must be an index ID, page >= 0, 1 <= size <= 500")
		return
	}

	key := fmt.Sprintf("history/%d/%d/%d", id, page, size)
	hist, err := cached(r.Context(), s.cache, key, historyTTL, func(ctx context.Context) (*nepse.Page[*nepse.IndexDay], error) {
		return s.nepse.GetIndexHistory(ctx, uint32(id), page, size)
	})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, historyTTL, hist)
}

// topMoverResponse spells out NEPSE's "ltp" and "cp".
type topMoverResponse struct {
	SecurityID       uint32  `json:"securityId"`
	Symbol           string  `json:"symbol"`
	SecurityName     string  `json:"securityName"`
	LastTradedPrice  float64 `json:"lastTradedPrice"`
	ClosePrice       float64 `json:"closePrice"`
	PointChange      float64 `json:"pointChange"`
	PercentageChange float64 `json:"percentageChange"`
}

func toMovers(ms []*nepse.TopMover) []topMoverResponse {
	out := make([]topMoverResponse, 0, len(ms))
	for _, m := range ms {
		if m != nil {
			out = append(out, topMoverResponse(*m))
		}
	}
	return out
}

func (s *server) top(w http.ResponseWriter, r *http.Request) {
	list := r.PathValue("list")
	limit, err := queryInt(r, "limit", 10)
	if err != nil || limit < 1 {
		writeError(w, http.StatusBadRequest, "limit must be a positive integer")
		return
	}

	var data any
	ctx, key := r.Context(), "top/"+list
	switch list {
	case "gainers":
		var v []*nepse.TopMover
		v, err = cached(ctx, s.cache, key, marketTTL, s.nepse.GetTopGainers)
		data = toMovers(first(v, limit))
	case "losers":
		var v []*nepse.TopMover
		v, err = cached(ctx, s.cache, key, marketTTL, s.nepse.GetTopLosers)
		data = toMovers(first(v, limit))
	case "turnover":
		var v []*nepse.TopTurnover
		v, err = cached(ctx, s.cache, key, marketTTL, s.nepse.GetTopTurnover)
		data = first(v, limit)
	case "shares":
		var v []*nepse.TopTradedShares
		v, err = cached(ctx, s.cache, key, marketTTL, s.nepse.GetTopTradedShares)
		data = first(v, limit)
	case "transactions":
		var v []*nepse.TopTransactions
		v, err = cached(ctx, s.cache, key, marketTTL, s.nepse.GetTopTransactions)
		data = first(v, limit)
	default:
		writeError(w, http.StatusNotFound, "list must be one of gainers, losers, turnover, shares, transactions")
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, marketTTL, data)
}

func (s *server) liveMarket(w http.ResponseWriter, r *http.Request) {
	live, err := cached(r.Context(), s.cache, "live", liveTTL, s.nepse.GetLiveMarket)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, liveTTL, live)
}

// livePrice picks the symbol out of the cached live market, so per-symbol
// requests share one upstream fetch instead of making one each.
func (s *server) livePrice(w http.ResponseWriter, r *http.Request) {
	symbol, ok := pathSymbol(w, r)
	if !ok {
		return
	}

	live, err := cached(r.Context(), s.cache, "live", liveTTL, s.nepse.GetLiveMarket)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	for _, p := range live {
		if p != nil && strings.EqualFold(p.Symbol, symbol) {
			writeJSON(w, liveTTL, p)
			return
		}
	}
	writeError(w, http.StatusNotFound, "no live data for "+symbol+" (unknown, or not traded today)")
}

type securityResponse struct {
	Info  nepse.SecurityInfo  `json:"info"`
	Trade nepse.SecurityTrade `json:"trade"`
}

func (s *server) security(w http.ResponseWriter, r *http.Request) {
	symbol, ok := pathSymbol(w, r)
	if !ok {
		return
	}

	d, err := cached(r.Context(), s.cache, "security/"+symbol, marketTTL, func(ctx context.Context) (*nepse.SecurityDetail, error) {
		return s.nepse.GetSecurityBySymbol(ctx, symbol)
	})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, marketTTL, securityResponse{Info: d.Info, Trade: d.Trade})
}

func (s *server) companies(w http.ResponseWriter, r *http.Request) {
	cs, err := cached(r.Context(), s.cache, "companies", companiesTTL, s.nepse.GetCompanies)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, companiesTTL, cs)
}

// pathSymbol validates and upper-cases the {symbol} path value.
func pathSymbol(w http.ResponseWriter, r *http.Request) (string, bool) {
	symbol := r.PathValue("symbol")
	if !symbolPattern.MatchString(symbol) {
		writeError(w, http.StatusBadRequest, "invalid symbol")
		return "", false
	}
	return strings.ToUpper(symbol), true
}

// fail maps an error to a status code. Upstream details are logged, not sent.
func (s *server) fail(w http.ResponseWriter, r *http.Request, err error) {
	var apiErr *nepse.APIError
	switch {
	case errors.Is(err, nepse.ErrSymbolNotFound):
		writeError(w, http.StatusNotFound, "unknown symbol")
		return
	case errors.Is(err, context.Canceled):
		return // the client went away; nobody to answer
	case errors.Is(err, context.DeadlineExceeded):
		writeError(w, http.StatusGatewayTimeout, "NEPSE did not respond in time")
	case errors.As(err, &apiErr):
		writeError(w, http.StatusBadGateway, fmt.Sprintf("NEPSE returned status %d", apiErr.StatusCode))
	default:
		writeError(w, http.StatusBadGateway, "NEPSE is unavailable")
	}
	s.logger.Warn("upstream error", "path", r.URL.Path, "err", err)
}

func writeJSON(w http.ResponseWriter, maxAge time.Duration, v any) {
	w.Header().Set("Content-Type", "application/json")
	if maxAge > 0 {
		w.Header().Set("Cache-Control", fmt.Sprintf("public, max-age=%d", int(maxAge.Seconds())))
	}
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": msg})
}

func queryInt(r *http.Request, name string, def int) (int, error) {
	v := r.URL.Query().Get(name)
	if v == "" {
		return def, nil
	}
	return strconv.Atoi(v)
}

func first[T any](items []T, n int) []T {
	return items[:min(n, len(items))]
}

// statusRecorder captures the status code for logging.
type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

func (s *server) logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		s.logger.Info("request", "method", r.Method, "path", r.URL.Path,
			"status", rec.status, "duration", time.Since(start).Round(time.Microsecond))
	})
}
