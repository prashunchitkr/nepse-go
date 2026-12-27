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

// Company is a listed company with its sector. Company.ID is the same as
// Security.ID for the company's security.
type Company struct {
	ID             uint32 `json:"id"`
	Symbol         string `json:"symbol"`
	CompanyName    string `json:"companyName"`
	SecurityName   string `json:"securityName"`
	Status         string `json:"status"` // "A", "D" or "S" (active, delisted, suspended)
	Email          string `json:"companyEmail"`
	Website        string `json:"website"`
	Sector         string `json:"sectorName"`     // e.g. "Commercial Banks"
	RegulatoryBody string `json:"regulatoryBody"` // e.g. "Nepal Rastra Bank"
	InstrumentType string `json:"instrumentType"` // e.g. "Equity", "Mutual Funds"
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

	id, err := parseSecurityID(aux.SecurityID)
	p.SecurityID = id
	return err
}

// SecurityDetail is the detail page data of one security.
type SecurityDetail struct {
	Info  SecurityInfo  `json:"securityData"`
	Trade SecurityTrade `json:"securityMcsData"`
}

// SecurityInfo describes a security.
type SecurityInfo struct {
	ID               uint32 `json:"id"`
	Symbol           string `json:"symbol"`
	SecurityName     string `json:"securityName"`
	ActiveStatus     string `json:"activeStatus"`
	PermittedToTrade string `json:"permittedToTrade"` // "Y" or "N"
	Email            string `json:"email"`
	Sector           string `json:"sector"`
}

// SecurityTrade is a security's trading data for its latest business day.
type SecurityTrade struct {
	SecurityID          uint32  `json:"securityId"`
	BusinessDate        string  `json:"businessDate"` // e.g. "2026-12-23"
	OpenPrice           float64 `json:"openPrice"`
	HighPrice           float64 `json:"highPrice"`
	LowPrice            float64 `json:"lowPrice"`
	ClosePrice          float64 `json:"closePrice"`
	LastTradedPrice     float64 `json:"lastTradedPrice"`
	PreviousClose       float64 `json:"previousClose"`
	TotalTradeQuantity  uint64  `json:"totalTradeQuantity"`
	TotalTrades         uint64  `json:"totalTrades"`
	FiftyTwoWeekHigh    float64 `json:"fiftyTwoWeekHigh"`
	FiftyTwoWeekLow     float64 `json:"fiftyTwoWeekLow"`
	LastUpdatedDateTime string  `json:"lastUpdatedDateTime"`
}

// UnmarshalJSON accepts securityId as either a JSON string ("131") or a number (131).
func (t *SecurityTrade) UnmarshalJSON(data []byte) error {
	type alias SecurityTrade
	aux := struct {
		*alias
		SecurityID json.RawMessage `json:"securityId"`
	}{alias: (*alias)(t)}

	if err := json.Unmarshal(data, &aux); err != nil {
		return err
	}

	id, err := parseSecurityID(aux.SecurityID)
	t.SecurityID = id
	return err
}

// parseSecurityID parses a security ID sent as a JSON string or number.
// A missing or null ID gives 0.
func parseSecurityID(raw json.RawMessage) (uint32, error) {
	s := bytes.Trim(raw, `"`)
	if len(s) == 0 || bytes.Equal(s, []byte("null")) {
		return 0, nil
	}

	id, err := strconv.ParseUint(string(s), 10, 32)
	if err != nil {
		return 0, fmt.Errorf("nepse: invalid securityId %s: %w", raw, err)
	}
	return uint32(id), nil
}
