package nepse

import (
	"context"
	"testing"
)

// Rows below are real responses, trimmed to one or two entries.
func TestTopLists(t *testing.T) {
	c := newTestClient(t, map[string]string{
		"/api/nots/top-ten/top-gainer":  `[{"symbol":"BGWT","ltp":467.00,"cp":467.0000,"pointChange":27.10,"percentageChange":6.16,"securityName":"Bhagawati Hydropower Development Company Limited","securityId":9214}]`,
		"/api/nots/top-ten/top-loser":   `[{"symbol":"SINDU","ltp":333.20,"cp":333.2000,"pointChange":-58.80,"percentageChange":-15.00,"securityName":"Sindhu Bikash Bank Ltd","securityId":561},{"symbol":"JFL","ltp":206.50,"cp":206.5000,"pointChange":-25.50,"percentageChange":-10.99,"securityName":"J. Financial Limited","securityId":1}]`,
		"/api/nots/top-ten/turnover":    `[{"symbol":"NIMB","turnover":271223426.80,"closingPrice":222.70,"securityName":"Nepal Investment Mega Bank Limited","securityId":132}]`,
		"/api/nots/top-ten/trade":       `[{"symbol":"NIMB","shareTraded":1216975,"closingPrice":222.70,"securityName":"Nepal Investment Mega Bank Limited","securityId":132}]`,
		"/api/nots/top-ten/transaction": `[{"securityId":8021,"totalTrades":1954,"lastTradedPrice":752.10,"securityName":"Sahas Urja Limited","symbol":"SAHAS"}]`,
	})
	ctx := context.Background()

	gainers, err := c.GetTopGainers(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if g := gainers[0]; len(gainers) != 1 || g.SecurityID != 9214 || g.Symbol != "BGWT" || g.LastTradedPrice != 467 ||
		g.ClosePrice != 467 || g.PointChange != 27.1 || g.PercentageChange != 6.16 {
		t.Errorf("unexpected gainers: %+v", gainers)
	}

	losers, err := c.GetTopLosers(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(losers) != 2 || losers[0].Symbol != "SINDU" || losers[0].PercentageChange != -15 {
		t.Errorf("unexpected losers: %+v", losers)
	}

	turnover, err := c.GetTopTurnover(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if v := turnover[0]; v.SecurityID != 132 || v.Turnover != 271223426.80 || v.ClosingPrice != 222.7 {
		t.Errorf("unexpected turnover: %+v", v)
	}

	shares, err := c.GetTopTradedShares(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if v := shares[0]; v.Symbol != "NIMB" || v.SharesTraded != 1216975 || v.ClosingPrice != 222.7 {
		t.Errorf("unexpected traded shares: %+v", v)
	}

	transactions, err := c.GetTopTransactions(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if v := transactions[0]; v.SecurityID != 8021 || v.TotalTrades != 1954 || v.LastTradedPrice != 752.1 {
		t.Errorf("unexpected transactions: %+v", v)
	}
}
