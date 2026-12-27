package nepse

import "context"

// The top lists below come from NEPSE's "top ten" endpoints with all=true,
// so they rank every security traded on the latest business day, best first.

// TopMover is an entry in the top gainers or losers list.
type TopMover struct {
	SecurityID       uint32  `json:"securityId"`
	Symbol           string  `json:"symbol"`
	SecurityName     string  `json:"securityName"`
	LastTradedPrice  float64 `json:"ltp"`
	ClosePrice       float64 `json:"cp"`
	PointChange      float64 `json:"pointChange"`
	PercentageChange float64 `json:"percentageChange"`
}

// TopTurnover is an entry in the top turnover list.
type TopTurnover struct {
	SecurityID   uint32  `json:"securityId"`
	Symbol       string  `json:"symbol"`
	SecurityName string  `json:"securityName"`
	Turnover     float64 `json:"turnover"`
	ClosingPrice float64 `json:"closingPrice"`
}

// TopTradedShares is an entry in the top traded shares list.
type TopTradedShares struct {
	SecurityID   uint32  `json:"securityId"`
	Symbol       string  `json:"symbol"`
	SecurityName string  `json:"securityName"`
	SharesTraded uint64  `json:"shareTraded"`
	ClosingPrice float64 `json:"closingPrice"`
}

// TopTransactions is an entry in the top transactions list.
type TopTransactions struct {
	SecurityID      uint32  `json:"securityId"`
	Symbol          string  `json:"symbol"`
	SecurityName    string  `json:"securityName"`
	TotalTrades     uint64  `json:"totalTrades"`
	LastTradedPrice float64 `json:"lastTradedPrice"`
}

// GetTopGainers returns the securities that rose, largest percentage gain first.
func (c *Client) GetTopGainers(ctx context.Context) ([]*TopMover, error) {
	return getJSON[[]*TopMover](ctx, c, "/api/nots/top-ten/top-gainer?all=true")
}

// GetTopLosers returns the securities that fell, largest percentage loss first.
func (c *Client) GetTopLosers(ctx context.Context) ([]*TopMover, error) {
	return getJSON[[]*TopMover](ctx, c, "/api/nots/top-ten/top-loser?all=true")
}

// GetTopTurnover returns the traded securities, highest turnover first.
func (c *Client) GetTopTurnover(ctx context.Context) ([]*TopTurnover, error) {
	return getJSON[[]*TopTurnover](ctx, c, "/api/nots/top-ten/turnover?all=true")
}

// GetTopTradedShares returns the traded securities, most shares traded first.
func (c *Client) GetTopTradedShares(ctx context.Context) ([]*TopTradedShares, error) {
	return getJSON[[]*TopTradedShares](ctx, c, "/api/nots/top-ten/trade?all=true")
}

// GetTopTransactions returns the traded securities, most transactions first.
func (c *Client) GetTopTransactions(ctx context.Context) ([]*TopTransactions, error) {
	return getJSON[[]*TopTransactions](ctx, c, "/api/nots/top-ten/transaction?all=true")
}
