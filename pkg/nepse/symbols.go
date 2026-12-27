package nepse

import (
	"context"
	"strings"
	"time"
)

const (
	// symbolCacheTTL is how long the symbol-to-ID table is trusted.
	symbolCacheTTL = 24 * time.Hour
	// symbolMissRefresh is how old the table must be before an unknown
	// symbol triggers a reload, e.g. to pick up a new listing.
	symbolMissRefresh = time.Hour
)

// symbolCache maps symbols to security IDs. It is safe for concurrent use.
type symbolCache struct {
	sem      chan struct{} // capacity 1; guards the fields below
	ids      map[string]uint32
	loadedAt time.Time
	now      func() time.Time
}

func newSymbolCache() *symbolCache {
	return &symbolCache{sem: make(chan struct{}, 1), now: time.Now}
}

// lookup returns the ID for symbol, calling load to (re)fill the table when
// it is missing, older than symbolCacheTTL, or older than symbolMissRefresh
// and lacking the symbol. A known ID is still returned if a reload fails.
func (s *symbolCache) lookup(ctx context.Context, symbol string, load func(context.Context) (map[string]uint32, error)) (uint32, error) {
	// A channel instead of a mutex lets waiters give up when ctx ends.
	select {
	case s.sem <- struct{}{}:
	case <-ctx.Done():
		return 0, ctx.Err()
	}
	defer func() { <-s.sem }()

	key := strings.ToUpper(strings.TrimSpace(symbol))
	age := s.now().Sub(s.loadedAt)
	id, known := s.ids[key]

	switch {
	case known && age < symbolCacheTTL:
		return id, nil
	case !known && s.ids != nil && age < symbolMissRefresh:
		return 0, ErrSymbolNotFound
	}

	ids, err := load(ctx)
	if err != nil {
		if known {
			return id, nil
		}
		return 0, err
	}
	s.ids, s.loadedAt = ids, s.now()

	if id, ok := s.ids[key]; ok {
		return id, nil
	}
	return 0, ErrSymbolNotFound
}

// loadSymbolIDs fetches every security, delisted included, keyed by symbol.
func (c *Client) loadSymbolIDs(ctx context.Context) (map[string]uint32, error) {
	securities, err := c.GetSecurities(ctx, false)
	if err != nil {
		return nil, err
	}

	ids := make(map[string]uint32, len(securities))
	for _, sec := range securities {
		if sec != nil {
			ids[strings.ToUpper(sec.Symbol)] = sec.ID
		}
	}
	return ids, nil
}
