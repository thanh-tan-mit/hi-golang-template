package httpapi

import "github.com/thanh-tan-mit/hi-golang-template/service/internal/order"

// CreateOrderRequest is the JSON body of POST /v1/orders.
type CreateOrderRequest struct {
	BaseCurrency  string `json:"base_currency"`
	QuoteCurrency string `json:"quote_currency"`
	Amount        string `json:"amount"`
}

// OrderResponse is the JSON body returned for an order.
type OrderResponse struct {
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

func newOrderResponse(view order.OrderView) OrderResponse {
	return OrderResponse{
		ID:            view.ID,
		OwnerID:       view.OwnerID,
		BaseCurrency:  view.BaseCurrency,
		QuoteCurrency: view.QuoteCurrency,
		AmountBase:    view.AmountBase,
		Rate:          view.Rate,
		AmountQuote:   view.AmountQuote,
		RateSource:    view.RateSource,
		Status:        view.Status,
	}
}
