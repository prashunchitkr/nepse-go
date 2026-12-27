package nepse

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestGetMarketStatus(t *testing.T) {
	c := newTestClient(t, map[string]string{
		"/api/nots/nepse-data/market-open": `{"isOpen":"CLOSE","asOf":"2026-12-23T15:00:00","id":80}`,
	})

	s, err := c.GetMarketStatus(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if s.State != "CLOSE" || s.AsOf != "2026-12-23T15:00:00" || s.IsOpen() {
		t.Errorf("unexpected status: %+v", s)
	}
	if !(&MarketStatus{State: "OPEN"}).IsOpen() {
		t.Error(`expected "OPEN" to be open`)
	}
}

const securityDetailJSON = `{"securityMcsData":{"securityId":"131","openPrice":551.0000,"highPrice":555.0000,"lowPrice":550.0000,"totalTradeQuantity":38719,"totalTrades":274,"lastTradedPrice":555.0000,"previousClose":551.5000,"businessDate":"2026-12-23","closePrice":555.0000,"fiftyTwoWeekHigh":581.0000,"fiftyTwoWeekLow":485.0000,"lastUpdatedDateTime":"2026-12-23T14:59:58.899918"},"securityData":{"id":131,"symbol":"NABIL","securityName":"Nabil Bank Limited","activeStatus":"A","permittedToTrade":"Y","email":"company.affairs@nabilbank.com","sector":"Commercial Banks"}}`

const securitiesJSON = `[{"id":131,"symbol":"NABIL","securityName":"Nabil Bank Limited","name":"(NABIL) Nabil Bank Limited","activeStatus":"A"},null]`

func checkNabil(t *testing.T, d *SecurityDetail) {
	t.Helper()
	if d.Info.ID != 131 || d.Info.Symbol != "NABIL" || d.Info.Sector != "Commercial Banks" || d.Info.PermittedToTrade != "Y" {
		t.Errorf("unexpected info: %+v", d.Info)
	}
	if d.Trade.SecurityID != 131 || d.Trade.LastTradedPrice != 555 || d.Trade.PreviousClose != 551.5 ||
		d.Trade.TotalTrades != 274 || d.Trade.BusinessDate != "2026-12-23" {
		t.Errorf("unexpected trade: %+v", d.Trade)
	}
}

func TestGetSecurity(t *testing.T) {
	c := newTestClient(t, map[string]string{"/api/nots/security/131": securityDetailJSON})

	d, err := c.GetSecurity(context.Background(), 131)
	if err != nil {
		t.Fatal(err)
	}
	checkNabil(t, d)
}

func TestGetSecurityBySymbolCachesLookup(t *testing.T) {
	c, hits := newCountingTestClient(t, map[string]string{
		"/api/nots/security":     securitiesJSON,
		"/api/nots/security/131": securityDetailJSON,
	})
	ctx := context.Background()

	for _, sym := range []string{"nabil", " NABIL "} {
		d, err := c.GetSecurityBySymbol(ctx, sym)
		if err != nil {
			t.Fatal(err)
		}
		checkNabil(t, d)
	}

	// An unknown symbol right after a load is answered from the cache.
	if _, err := c.GetSecurityBySymbol(ctx, "NOPE"); !errors.Is(err, ErrSymbolNotFound) {
		t.Errorf("expected ErrSymbolNotFound, got %v", err)
	}
	if n := hits("/api/nots/security"); n != 1 {
		t.Errorf("expected the securities list to be fetched once, got %d", n)
	}
}

func TestSymbolCacheRefresh(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	s := newSymbolCache()
	s.now = func() time.Time { return now }

	loads := 0
	table := map[string]uint32{"NABIL": 131}
	load := func(context.Context) (map[string]uint32, error) {
		loads++
		return table, nil
	}
	failing := func(context.Context) (map[string]uint32, error) {
		loads++
		return nil, errors.New("down")
	}
	ctx := context.Background()

	if id, err := s.lookup(ctx, "NABIL", load); err != nil || id != 131 || loads != 1 {
		t.Fatalf("first lookup: id=%d err=%v loads=%d", id, err, loads)
	}

	// A new listing is picked up once the table is older than symbolMissRefresh.
	table = map[string]uint32{"NABIL": 131, "NEW": 9999}
	if _, err := s.lookup(ctx, "NEW", load); !errors.Is(err, ErrSymbolNotFound) || loads != 1 {
		t.Fatalf("fresh miss should not reload: err=%v loads=%d", err, loads)
	}
	now = now.Add(symbolMissRefresh)
	if id, err := s.lookup(ctx, "NEW", load); err != nil || id != 9999 || loads != 2 {
		t.Fatalf("stale miss should reload: id=%d err=%v loads=%d", id, err, loads)
	}

	// After the TTL a known symbol triggers a reload, but survives a failed one.
	now = now.Add(symbolCacheTTL)
	if id, err := s.lookup(ctx, "NABIL", failing); err != nil || id != 131 || loads != 3 {
		t.Fatalf("expected stale ID on failed reload: id=%d err=%v loads=%d", id, err, loads)
	}

	// A cancelled caller does not wait behind a running load.
	s.sem <- struct{}{}
	cctx, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := s.lookup(cctx, "NABIL", load); !errors.Is(err, context.Canceled) {
		t.Errorf("expected context.Canceled, got %v", err)
	}
	<-s.sem
}

func TestGetCompanies(t *testing.T) {
	c := newTestClient(t, map[string]string{
		"/api/nots/company/list": `[{"id":131,"companyName":"Nabil Bank Limited","symbol":"NABIL","securityName":"Nabil Bank Limited","status":"A","companyEmail":"company.affairs@nabilbank.com","website":"www.nabilbank.com","sectorName":"Commercial Banks","regulatoryBody":"Nepal Rastra Bank","instrumentType":"Equity"}]`,
	})

	companies, err := c.GetCompanies(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	want := Company{
		ID: 131, Symbol: "NABIL", CompanyName: "Nabil Bank Limited", SecurityName: "Nabil Bank Limited",
		Status: "A", Email: "company.affairs@nabilbank.com", Website: "www.nabilbank.com",
		Sector: "Commercial Banks", RegulatoryBody: "Nepal Rastra Bank", InstrumentType: "Equity",
	}
	if len(companies) != 1 || *companies[0] != want {
		t.Errorf("got %+v, want %+v", companies, want)
	}
}
