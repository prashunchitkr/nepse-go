package nepse

import (
	"context"
	"testing"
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
