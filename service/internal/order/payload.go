package order

import (
	"encoding/json"

	"github.com/thanh-tan-mit/hi-golang-template/kit/idempotency"
	"github.com/thanh-tan-mit/hi-golang-template/service/internal/order/domain"
)

func viewFrom(order domain.Order) OrderView {
	return OrderView{
		ID:            order.ID,
		OwnerID:       order.OwnerID,
		BaseCurrency:  order.BaseCurrency,
		QuoteCurrency: order.QuoteCurrency,
		AmountBase:    order.AmountBase.String(),
		Rate:          order.Rate.String(),
		AmountQuote:   order.AmountQuote.String(),
		RateSource:    order.RateSource,
		Status:        string(order.Status),
	}
}

func documentFrom(view OrderView) orderDocument {
	return orderDocument(view)
}

func encodeOrder(order domain.Order) ([]byte, error) {
	return json.Marshal(documentFrom(viewFrom(order)))
}

func decodeView(body []byte) (OrderView, error) {
	var document orderDocument
	if err := json.Unmarshal(body, &document); err != nil {
		return OrderView{}, err
	}
	return OrderView(document), nil
}

// CanonicalCommand is the JSON hashed for an idempotency key.
func CanonicalCommand(cmd CreateCommand) ([]byte, error) {
	return json.Marshal(commandDocument{
		Amount:        cmd.Amount,
		BaseCurrency:  cmd.BaseCurrency,
		QuoteCurrency: cmd.QuoteCurrency,
	})
}

func hashCommand(cmd CreateCommand) ([]byte, error) {
	raw, err := CanonicalCommand(cmd)
	if err != nil {
		return nil, err
	}
	return idempotency.HashBody(raw), nil
}
