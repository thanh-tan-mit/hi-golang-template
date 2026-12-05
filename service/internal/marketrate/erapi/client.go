// Package erapi reads USD rates from https://open.er-api.com/v6/latest/USD.
package erapi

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

// New returns the ER-API source. The feed's base is USD.
func New(httpClient *http.Client) marketrate.Source {
	return source{http: httpClient}
}

func (s source) Quote(ctx context.Context, pair marketrate.Pair) (marketrate.Quote, error) {
	price, err := GetRate(ctx, s.http, pair.Base, pair.Quote)
	if err != nil {
		return marketrate.Quote{}, err
	}
	return marketrate.Quote{Pair: pair, Price: price, Source: constants.ProviderERAPI}, nil
}

// GetRate returns the USD price of quote. The feed's base is USD.
func GetRate(ctx context.Context, client *http.Client, base, quote string) (decimal.Decimal, error) {
	if base != "USD" {
		return decimal.Decimal{}, marketrate.ErrUnsupported
	}
	var payload struct {
		Result   string                 `json:"result"`
		BaseCode string                 `json:"base_code"`
		Rates    map[string]json.Number `json:"rates"`
	}
	if err := remote.GetJSON(ctx, client, constants.ERAPILatestURL, &payload); err != nil {
		return decimal.Decimal{}, err
	}
	if payload.Result != "success" || payload.BaseCode != "USD" {
		return decimal.Decimal{}, errors.New("erapi: unexpected payload")
	}
	return priceFrom(payload.Rates, quote)
}

func priceFrom(rates map[string]json.Number, quote string) (decimal.Decimal, error) {
	raw, ok := rates[quote]
	if !ok {
		return decimal.Decimal{}, marketrate.ErrUnsupported
	}
	price, err := decimal.NewFromString(raw.String())
	if err != nil || !price.IsPositive() {
		return decimal.Decimal{}, errors.New("erapi: rate is not a positive decimal")
	}
	return price, nil
}
