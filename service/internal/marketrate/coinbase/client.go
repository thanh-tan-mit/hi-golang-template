// Package coinbase reads the Coinbase spot price. The documented call is
// https://api.coinbase.com/v2/prices/BTC-USD/spot.
package coinbase

import (
	"context"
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

// New returns the Coinbase spot source.
func New(httpClient *http.Client) marketrate.Source {
	return source{http: httpClient}
}

func (s source) Quote(ctx context.Context, pair marketrate.Pair) (marketrate.Quote, error) {
	price, err := GetSpot(ctx, s.http, pair.Base, pair.Quote)
	if err != nil {
		return marketrate.Quote{}, err
	}
	return marketrate.Quote{Pair: pair, Price: price, Source: constants.ProviderCoinbase}, nil
}

// GetSpot returns the BTC-USD spot price. Any other pair is unsupported.
func GetSpot(ctx context.Context, client *http.Client, base, quote string) (decimal.Decimal, error) {
	if base != "BTC" || quote != "USD" {
		return decimal.Decimal{}, marketrate.ErrUnsupported
	}
	var payload struct {
		Data struct {
			Amount   string `json:"amount"`
			Base     string `json:"base"`
			Currency string `json:"currency"`
		} `json:"data"`
	}
	if err := remote.GetJSON(ctx, client, constants.CoinbaseSpotURL, &payload); err != nil {
		return decimal.Decimal{}, err
	}
	if payload.Data.Base != base || payload.Data.Currency != quote {
		return decimal.Decimal{}, errors.New("coinbase: pair mismatch")
	}
	return parsePrice(payload.Data.Amount)
}

func parsePrice(raw string) (decimal.Decimal, error) {
	price, err := decimal.NewFromString(raw)
	if err != nil || !price.IsPositive() {
		return decimal.Decimal{}, errors.New("coinbase: amount is not a positive decimal")
	}
	return price, nil
}
