package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/thanh-tan-mit/hi-golang-template/kit/httpclient"
	"github.com/thanh-tan-mit/hi-golang-template/kit/telemetry"
	"github.com/thanh-tan-mit/hi-golang-template/service/internal/config"
	"github.com/thanh-tan-mit/hi-golang-template/service/internal/marketrate"
	"github.com/thanh-tan-mit/hi-golang-template/service/internal/marketrate/coinbase"
	"github.com/thanh-tan-mit/hi-golang-template/service/internal/marketrate/constants"
	"github.com/thanh-tan-mit/hi-golang-template/service/internal/marketrate/erapi"
	"github.com/thanh-tan-mit/hi-golang-template/service/internal/marketrate/frankfurter"
	"github.com/thanh-tan-mit/hi-golang-template/service/internal/order"
)

func newRates(settings config.Settings, log *slog.Logger) (order.RateSource, *marketrate.Quotes, error) {
	client := httpclient.New(httpclient.Config{
		Timeout:                 settings.RateTimeout,
		MaxRetries:              2,
		IsPrivateNetworkBlocked: true,
	})
	client = telemetry.InstrumentClient(client)
	providers, err := newProviders(settings.RateProviderOrder, client)
	if err != nil {
		return nil, nil, err
	}
	quotes, err := marketrate.NewQuotes(marketrate.Config{
		CacheTTL:     settings.RateCacheTTL,
		FetchTimeout: settings.RateTimeout,
	}, log, providers)
	if err != nil {
		return nil, nil, err
	}
	return rateAdapter{quotes: quotes}, &quotes, nil
}

// newProviders builds one source per configured name. The slice order is the
// fallback order.
func newProviders(names []string, client *http.Client) ([]marketrate.Provider, error) {
	if client == nil {
		return nil, errors.New("marketrate: client is required")
	}
	providers := make([]marketrate.Provider, 0, len(names))
	for _, name := range names {
		source, err := newSource(name, client)
		if err != nil {
			return nil, err
		}
		providers = append(providers, marketrate.Provider{Name: name, Source: source})
	}
	return providers, nil
}

func newSource(name string, client *http.Client) (marketrate.Source, error) {
	switch name {
	case constants.ProviderCoinbase:
		return coinbase.New(client), nil
	case constants.ProviderERAPI:
		return erapi.New(client), nil
	case constants.ProviderFrankfurter:
		return frankfurter.New(client), nil
	default:
		return nil, fmt.Errorf("marketrate: unknown provider %q", name)
	}
}

// rateAdapter is the only place that turns a marketrate quote into the port
// the order use case declared.
type rateAdapter struct {
	quotes marketrate.Quotes
}

func (a rateAdapter) Quote(ctx context.Context, base, quote string) (order.RateQuote, error) {
	got, err := a.quotes.Quote(ctx, marketrate.Pair{Base: base, Quote: quote})
	if err != nil {
		return order.RateQuote{}, err
	}
	return order.RateQuote{Base: got.Pair.Base, Quote: got.Pair.Quote, Price: got.Price, Source: got.Source}, nil
}
