package nepse

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
)

// Index IDs as used in NepseIndex.ID and LivePrice.IndexID.
const (
	SensitiveIndexID      = 57
	NepseIndexID          = 58
	FloatIndexID          = 62
	FloatSensitiveIndexID = 63
)

// NepseIndex is the current state of one NEPSE index.
type NepseIndex struct {
	ID               uint32  `json:"id"`
	Index            string  `json:"index"`
	GeneratedTime    string  `json:"generatedTime"` // often empty
	Close            float64 `json:"close"`
	High             float64 `json:"high"`
	Low              float64 `json:"low"`
	PreviousClose    float64 `json:"previousClose"`
	Change           float64 `json:"change"`
	PerChange        float64 `json:"perChange"`
	FiftyTwoWeekHigh float64 `json:"fiftyTwoWeekHigh"`
	FiftyTwoWeekLow  float64 `json:"fiftyTwoWeekLow"`
	CurrentValue     float64 `json:"currentValue"`
}

// Security is a listed security (scrip).
type Security struct {
	ID           uint32 `json:"id"`
	Symbol       string `json:"symbol"`
	SecurityName string `json:"securityName"`
	Name         string `json:"name"`
	ActiveStatus string `json:"activeStatus"`
}

// MarketStatus says whether the market is open.
type MarketStatus struct {
	// State is NEPSE's raw status, e.g. "OPEN" or "CLOSE".
	State string `json:"isOpen"`
	// AsOf is when the status was last set, in Nepal time (no zone), e.g. "2026-12-23T15:00:00".
	AsOf string `json:"asOf"`
}

// IsOpen reports whether the market is open for trading.
func (s *MarketStatus) IsOpen() bool {
	return s.State == "OPEN"
}

// LivePrice is the live trading snapshot of one security.
type LivePrice struct {
	SecurityID          uint32  `json:"securityId"`
	SecurityName        string  `json:"securityName"`
	Symbol              string  `json:"symbol"`
	IndexID             uint32  `json:"indexId"`
	OpenPrice           float64 `json:"openPrice"`
	HighPrice           float64 `json:"highPrice"`
	LowPrice            float64 `json:"lowPrice"`
	TotalTradeQuantity  uint64  `json:"totalTradeQuantity"`
	TotalTradeValue     float64 `json:"totalTradeValue"`
	LastTradedPrice     float64 `json:"lastTradedPrice"`
	PercentageChange    float64 `json:"percentageChange"`
	LastUpdatedDateTime string  `json:"lastUpdatedDateTime"`
	LastTradedVolume    uint64  `json:"lastTradedVolume"`
	PreviousClose       float64 `json:"previousClose"`
	AverageTradedPrice  float64 `json:"averageTradedPrice"`
}

// UnmarshalJSON accepts securityId as either a JSON string ("9301") or a number (9301).
func (p *LivePrice) UnmarshalJSON(data []byte) error {
	type alias LivePrice
	aux := struct {
		*alias
		SecurityID json.RawMessage `json:"securityId"`
	}{alias: (*alias)(p)}

	if err := json.Unmarshal(data, &aux); err != nil {
		return err
	}

	raw := bytes.Trim(aux.SecurityID, `"`)
	if len(raw) == 0 || bytes.Equal(raw, []byte("null")) {
		return nil
	}

	id, err := strconv.ParseUint(string(raw), 10, 32)
	if err != nil {
		return fmt.Errorf("nepse: invalid securityId %s: %w", aux.SecurityID, err)
	}
	p.SecurityID = uint32(id)

	return nil
}
