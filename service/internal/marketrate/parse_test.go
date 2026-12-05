package marketrate_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/shopspring/decimal"

	"github.com/thanh-tan-mit/hi-golang-template/service/internal/marketrate"
	"github.com/thanh-tan-mit/hi-golang-template/service/internal/marketrate/coinbase"
	"github.com/thanh-tan-mit/hi-golang-template/service/internal/marketrate/constants"
	"github.com/thanh-tan-mit/hi-golang-template/service/internal/marketrate/erapi"
	"github.com/thanh-tan-mit/hi-golang-template/service/internal/marketrate/frankfurter"
)

func TestParsersAcceptFixtures(t *testing.T) {
	coinbaseBody := `{"data":{"amount":"64123.45","base":"BTC","currency":"USD"}}`
	httpClient := scripted(http.StatusOK, coinbaseBody)
	price, err := coinbase.GetSpot(context.Background(), httpClient, "BTC", "USD")
	if err != nil || !price.Equal(decimal.RequireFromString("64123.45")) {
		t.Fatalf("coinbase %s %v", price, err)
	}
	quote, err := coinbase.New(httpClient).Quote(context.Background(), marketrate.Pair{Base: "BTC", Quote: "USD"})
	if err != nil || !quote.Price.Equal(price) || quote.Source != constants.ProviderCoinbase {
		t.Fatalf("coinbase quote %+v %v", quote, err)
	}
	if _, err := coinbase.GetSpot(context.Background(), httpClient, "USD", "VND"); !errors.Is(err, marketrate.ErrUnsupported) {
		t.Fatalf("coinbase pair = %v", err)
	}

	erBody := `{"result":"success","base_code":"USD","rates":{"VND":"25430.5","EUR":"0.92"}}`
	httpClient = scripted(http.StatusOK, erBody)
	price, err = erapi.GetRate(context.Background(), httpClient, "USD", "VND")
	if err != nil || !price.Equal(decimal.RequireFromString("25430.5")) {
		t.Fatalf("erapi %s %v", price, err)
	}
	quote, err = erapi.New(httpClient).Quote(context.Background(), marketrate.Pair{Base: "USD", Quote: "VND"})
	if err != nil || !quote.Price.Equal(price) || quote.Source != constants.ProviderERAPI {
		t.Fatalf("erapi quote %+v %v", quote, err)
	}

	frankBody := `{"amount":1.0,"base":"USD","date":"2026-12-04","rates":{"EUR":0.92,"VND":25000}}`
	httpClient = scripted(http.StatusOK, frankBody)
	price, err = frankfurter.GetRate(context.Background(), httpClient, "USD", "VND")
	if err != nil || !price.Equal(decimal.RequireFromString("25000")) {
		t.Fatalf("frankfurter %s %v", price, err)
	}
	quote, err = frankfurter.New(httpClient).Quote(context.Background(), marketrate.Pair{Base: "USD", Quote: "VND"})
	if err != nil || !quote.Price.Equal(price) || quote.Source != constants.ProviderFrankfurter {
		t.Fatalf("frankfurter quote %+v %v", quote, err)
	}
}

func TestParsersRejectBadPayloads(t *testing.T) {
	if _, err := coinbase.GetSpot(context.Background(), scripted(http.StatusOK, `{"data":{"amount":"0","base":"BTC","currency":"USD"}}`), "BTC", "USD"); err == nil {
		t.Fatal("zero price accepted")
	}
	if _, err := erapi.GetRate(context.Background(), scripted(http.StatusBadGateway, `{}`), "USD", "VND"); err == nil {
		t.Fatal("bad status accepted")
	}
	if _, err := frankfurter.GetRate(context.Background(), scripted(http.StatusOK, `{"base":"USD","rates":{}}`), "USD", "VND"); !errors.Is(err, marketrate.ErrUnsupported) {
		t.Fatalf("missing quote = %v", err)
	}
}

func scripted(status int, body string) *http.Client {
	return &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: status,
			Body:       io.NopCloser(strings.NewReader(body)),
			Header:     make(http.Header),
			Request:    r,
		}, nil
	})}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
