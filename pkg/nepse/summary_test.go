package nepse

import (
	"context"
	"testing"
)

// marketSummaryJSON is a real /api/nots/market-summary/ response.
const marketSummaryJSON = `[{"detail":"Total Turnover Rs:","value":4313789305.02},{"detail":"Total Traded Shares","value":12607420.00},{"detail":"Total Transactions","value":42339.00},{"detail":"Total Scrips Traded","value":358.00},{"detail":"Total Market Capitalization Rs:","value":4437952610139.80},{"detail":"Total Float Market Capitalization Rs:","value":1530958657271.30}]`

func TestGetMarketSummary(t *testing.T) {
	c := newTestClient(t, map[string]string{"/api/nots/market-summary/": marketSummaryJSON})

	s, err := c.GetMarketSummary(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	want := MarketSummary{
		TotalTurnover:             4313789305.02,
		TotalTradedShares:         12607420,
		TotalTransactions:         42339,
		TotalScripsTraded:         358,
		MarketCapitalization:      4437952610139.80,
		FloatMarketCapitalization: 1530958657271.30,
	}
	if *s != want {
		t.Errorf("got %+v, want %+v", *s, want)
	}
}

func TestParseMarketSummaryUnrecognised(t *testing.T) {
	if _, err := parseMarketSummary([]summaryItem{{Detail: "Something New", Value: 1}}); err == nil {
		t.Error("expected error when no labels are recognised")
	}
}
