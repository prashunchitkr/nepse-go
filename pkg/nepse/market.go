package nepse

import (
	"context"
	"errors"
	"net/url"
	"strconv"
	"strings"
)

// ErrSymbolNotFound is returned when a symbol is unknown, or, from
// GetLivePrice, when it has not traded today.
var ErrSymbolNotFound = errors.New("nepse: symbol not found")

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

// GetCompanies returns every listed company, delisted included, with its
// sector and contact details.
func (c *Client) GetCompanies(ctx context.Context) ([]*Company, error) {
	return getJSON[[]*Company](ctx, c, "/api/nots/company/list")
}

// GetSecurity returns the detail page data of the security with the given ID,
// as found in Security.ID.
func (c *Client) GetSecurity(ctx context.Context, id uint32) (*SecurityDetail, error) {
	return getJSON[*SecurityDetail](ctx, c, "/api/nots/security/"+strconv.FormatUint(uint64(id), 10))
}

// GetSecurityBySymbol is GetSecurity by symbol (case-insensitive). The
// symbol-to-ID table is fetched once and cached; see Client.
func (c *Client) GetSecurityBySymbol(ctx context.Context, symbol string) (*SecurityDetail, error) {
	id, err := c.symbols.lookup(ctx, symbol, c.loadSymbolIDs)
	if err != nil {
		return nil, err
	}
	return c.GetSecurity(ctx, id)
}

// GetLiveMarket returns the live trading snapshot of every security traded today.
func (c *Client) GetLiveMarket(ctx context.Context) ([]*LivePrice, error) {
	return getJSON[[]*LivePrice](ctx, c, "/api/nots/lives-market")
}

// GetLivePrice returns the live trading snapshot of one security by symbol
// (case-insensitive). It fetches the whole live market and picks the symbol
// out of it; GetSecurityBySymbol is lighter but returns fewer fields.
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
