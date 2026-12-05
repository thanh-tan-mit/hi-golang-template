// Package frankfurter reads USD rates from
// https://api.frankfurter.dev/v1/latest?base=USD.
package frankfurter

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/shopspring/decimal"

	"github.com/thanh-tan-mit/hi-golang-template/service/internal/marketrate"
	"github.com/thanh-tan-mit/hi-golang-template/service/internal/marketrate/constants"
	"github.com/thanh-tan-mit/hi-golang-template/service/internal/marketrate/remote"
)

type source struct {
	http *http.Client
}

// New returns the Frankfurter source.
func New(httpClient *http.Client) marketrate.Source {
	return source{http: httpClient}
}

func (s source) Quote(ctx context.Context, pair marketrate.Pair) (marketrate.Quote, error) {
	price, err := GetRate(ctx, s.http, pair.Base, pair.Quote)
	if err != nil {
		return marketrate.Quote{}, err
	}
	return marketrate.Quote{Pair: pair, Price: price, Source: constants.ProviderFrankfurter}, nil
}

// GetRate returns the USD price of quote when the feed publishes it.
func GetRate(ctx context.Context, client *http.Client, base, quote string) (decimal.Decimal, error) {
	if base != "USD" {
		return decimal.Decimal{}, marketrate.ErrUnsupported
	}
	var payload struct {
		Base  string                 `json:"base"`
		Rates map[string]json.Number `json:"rates"`
	}
	if err := remote.GetJSON(ctx, client, constants.FrankfurterLatest, &payload); err != nil {
		return decimal.Decimal{}, err
	}
	if payload.Base != "USD" {
		return decimal.Decimal{}, errors.New("frankfurter: unexpected base")
	}
	raw, ok := payload.Rates[quote]
	if !ok {
		return decimal.Decimal{}, marketrate.ErrUnsupported
	}
	price, err := decimal.NewFromString(raw.String())
	if err != nil || !price.IsPositive() {
		return decimal.Decimal{}, errors.New("frankfurter: rate is not a positive decimal")
	}
	return price, nil
}
