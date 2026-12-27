package nepse

import (
	"context"
	"errors"
	"strings"
)

// MarketSummary is the market-wide totals for the latest business day.
type MarketSummary struct {
	TotalTurnover             float64 // Rs.
	TotalTradedShares         uint64
	TotalTransactions         uint64
	TotalScripsTraded         uint64
	MarketCapitalization      float64 // Rs.
	FloatMarketCapitalization float64 // Rs.
}

// summaryItem is one {detail, value} pair as NEPSE sends the summary.
type summaryItem struct {
	Detail string  `json:"detail"`
	Value  float64 `json:"value"`
}

// GetMarketSummary returns the market-wide totals for the latest business day.
func (c *Client) GetMarketSummary(ctx context.Context) (*MarketSummary, error) {
	items, err := getJSON[[]summaryItem](ctx, c, "/api/nots/market-summary/")
	if err != nil {
		return nil, err
	}
	return parseMarketSummary(items)
}

// parseMarketSummary maps NEPSE's labels, e.g. "Total Turnover Rs:", to
// fields. Unknown labels are ignored; it fails only if none are recognised.
func parseMarketSummary(items []summaryItem) (*MarketSummary, error) {
	var s MarketSummary
	matched := 0

	for _, it := range items {
		label := strings.ToLower(it.Detail)
		label = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(label), "rs:"))

		switch label {
		case "total turnover":
			s.TotalTurnover = it.Value
		case "total traded shares":
			s.TotalTradedShares = uint64(it.Value)
		case "total transactions":
			s.TotalTransactions = uint64(it.Value)
		case "total scrips traded":
			s.TotalScripsTraded = uint64(it.Value)
		case "total market capitalization":
			s.MarketCapitalization = it.Value
		case "total float market capitalization":
			s.FloatMarketCapitalization = it.Value
		default:
			continue
		}
		matched++
	}

	if matched == 0 {
		return nil, errors.New("nepse: market summary: no recognised fields")
	}
	return &s, nil
}
