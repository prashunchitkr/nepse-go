package nepse

import (
	"context"
	"net/url"
	"strconv"
)

// Page is one page of a paginated NEPSE response. Pages are numbered from 0.
type Page[T any] struct {
	Items         []T  `json:"content"`
	Number        int  `json:"number"`
	Size          int  `json:"size"`
	TotalPages    int  `json:"totalPages"`
	TotalElements int  `json:"totalElements"`
	Last          bool `json:"last"`
}

// IndexDay is one business day of an index's history.
type IndexDay struct {
	BusinessDate      string  `json:"businessDate"` // e.g. "2026-12-23"
	IndexID           uint32  `json:"exchangeIndexId"`
	Open              float64 `json:"openIndex"`
	High              float64 `json:"highIndex"`
	Low               float64 `json:"lowIndex"`
	Close             float64 `json:"closingIndex"`
	Change            float64 `json:"absChange"`
	PercentageChange  float64 `json:"percentageChange"`
	FiftyTwoWeekHigh  float64 `json:"fiftyTwoWeekHigh"`
	FiftyTwoWeekLow   float64 `json:"fiftyTwoWeekLow"`
	TurnoverValue     float64 `json:"turnoverValue"`
	TurnoverVolume    uint64  `json:"turnoverVolume"`
	TotalTransactions uint64  `json:"totalTransaction"`
}

// GetIndexHistory returns one page of an index's daily history, newest day
// first. indexID is one of the *IndexID constants; page counts from 0. If
// size is 0 or less, NEPSE's default page size is used.
func (c *Client) GetIndexHistory(ctx context.Context, indexID uint32, page, size int) (*Page[*IndexDay], error) {
	query := url.Values{"page": {strconv.Itoa(page)}}
	if size > 0 {
		query.Set("size", strconv.Itoa(size))
	}
	path := "/api/nots/index/history/" + strconv.FormatUint(uint64(indexID), 10) + "?" + query.Encode()
	return getJSON[*Page[*IndexDay]](ctx, c, path)
}
