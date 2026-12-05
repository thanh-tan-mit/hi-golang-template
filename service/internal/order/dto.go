package order

import "github.com/shopspring/decimal"

// CreateCommand is the validated create request. The idempotency hash is the
// canonical encoding of these fields, not the raw HTTP bytes.
type CreateCommand struct {
	IdempotencyKey string
	BaseCurrency   string
	QuoteCurrency  string
	Amount         string
}

// OrderView is the order a use case returns. It has no HTTP encoding.
type OrderView struct {
	ID            string
	OwnerID       string
	BaseCurrency  string
	QuoteCurrency string
	AmountBase    string
	Rate          string
	AmountQuote   string
	RateSource    string
	Status        string
}

// CreateResult is a new order or the stored replay. Body is the canonical JSON
// of Order, so a replay writes the same bytes as the first response.
type CreateResult struct {
	Order    OrderView
	Body     []byte
	IsReplay bool
}

// RateQuote is what the order use case needs from a rate provider.
type RateQuote struct {
	Base   string
	Quote  string
	Price  decimal.Decimal
	Source string
}

// orderDocument is the canonical JSON of an order. Field order matches the
// HTTP response DTO so a replay is byte-identical.
type orderDocument struct {
	ID            string `json:"id"`
	OwnerID       string `json:"owner_id"`
	BaseCurrency  string `json:"base_currency"`
	QuoteCurrency string `json:"quote_currency"`
	AmountBase    string `json:"amount_base"`
	Rate          string `json:"rate"`
	AmountQuote   string `json:"amount_quote"`
	RateSource    string `json:"rate_source"`
	Status        string `json:"status"`
}

type commandDocument struct {
	Amount        string `json:"amount"`
	BaseCurrency  string `json:"base_currency"`
	QuoteCurrency string `json:"quote_currency"`
}
