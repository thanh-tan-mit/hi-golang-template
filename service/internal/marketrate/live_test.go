//go:build live

package marketrate_test

import (
	"context"
	"testing"
	"time"

	"github.com/thanh-tan-mit/hi-golang-template/kit/httpclient"
	"github.com/thanh-tan-mit/hi-golang-template/service/internal/marketrate/coinbase"
	"github.com/thanh-tan-mit/hi-golang-template/service/internal/marketrate/erapi"
	"github.com/thanh-tan-mit/hi-golang-template/service/internal/marketrate/frankfurter"
)

func TestLivePublicRates(t *testing.T) {
	client := httpclient.New(httpclient.Config{
		Timeout:                 10 * time.Second,
		MaxRetries:              2,
		IsPrivateNetworkBlocked: true,
	})
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	btc, err := coinbase.GetSpot(ctx, client, "BTC", "USD")
	if err != nil || !btc.IsPositive() {
		t.Fatalf("coinbase %s %v", btc, err)
	}
	vnd, err := erapi.GetRate(ctx, client, "USD", "VND")
	if err != nil || !vnd.IsPositive() {
		t.Fatalf("erapi %s %v", vnd, err)
	}
	eur, err := frankfurter.GetRate(ctx, client, "USD", "EUR")
	if err != nil || !eur.IsPositive() {
		t.Fatalf("frankfurter %s %v", eur, err)
	}
	t.Logf("BTC-USD %s USD-VND %s USD-EUR %s", btc, vnd, eur)
}
