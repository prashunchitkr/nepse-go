package nepse

import (
	"context"
	"errors"
	"net/url"
	"strconv"
	"strings"
)

// ErrSymbolNotFound is returned by GetLivePrice when the symbol is not in the
// live market data, e.g. because it has not traded today.
var ErrSymbolNotFound = errors.New("nepse: symbol not found in live market")

// GetMarketStatus returns whether the market is open.
func (c *Client) GetMarketStatus(ctx context.Context) (*MarketStatus, error) {
	return getJSON[*MarketStatus](ctx, c, "/api/nots/nepse-data/market-open")
}

// GetNepseIndex returns the current values of NEPSE's main indices.
func (c *Client) GetNepseIndex(ctx context.Context) ([]*NepseIndex, error) {
	return getJSON[[]*NepseIndex](ctx, c, "/api/nots/nepse-index")
}

// GetSecurities returns the listed securities. If nonDelisted is true,
// delisted securities are left out.
func (c *Client) GetSecurities(ctx context.Context, nonDelisted bool) ([]*Security, error) {
	query := url.Values{"nonDelisted": {strconv.FormatBool(nonDelisted)}}
	return getJSON[[]*Security](ctx, c, "/api/nots/security?"+query.Encode())
}

// GetLiveMarket returns the live trading snapshot of every security traded today.
func (c *Client) GetLiveMarket(ctx context.Context) ([]*LivePrice, error) {
	return getJSON[[]*LivePrice](ctx, c, "/api/nots/lives-market")
}

// GetLivePrice returns the live trading snapshot of one security by symbol
// (case-insensitive). NEPSE has no per-symbol GET endpoint, so this fetches
// the whole live market and picks the symbol out of it.
func (c *Client) GetLivePrice(ctx context.Context, symbol string) (*LivePrice, error) {
	market, err := c.GetLiveMarket(ctx)
	if err != nil {
		return nil, err
	}

	for _, p := range market {
		if p != nil && strings.EqualFold(p.Symbol, symbol) {
			return p, nil
		}
	}

	return nil, ErrSymbolNotFound
}
