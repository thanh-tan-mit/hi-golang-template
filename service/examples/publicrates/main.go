// Command publicrates calls the three public rate APIs and prints decimal prices.
package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/thanh-tan-mit/hi-golang-template/kit/httpclient"
	"github.com/thanh-tan-mit/hi-golang-template/service/internal/marketrate/coinbase"
	"github.com/thanh-tan-mit/hi-golang-template/service/internal/marketrate/erapi"
	"github.com/thanh-tan-mit/hi-golang-template/service/internal/marketrate/frankfurter"
)

func main() {
	client := httpclient.New(httpclient.Config{
		Timeout:                 10 * time.Second,
		MaxRetries:              2,
		IsPrivateNetworkBlocked: true,
	})
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	btc, err := coinbase.GetSpot(ctx, client, "BTC", "USD")
	if err != nil {
		fmt.Fprintf(os.Stderr, "coinbase: %v\n", err)
		os.Exit(1)
	}
	vnd, err := erapi.GetRate(ctx, client, "USD", "VND")
	if err != nil {
		fmt.Fprintf(os.Stderr, "er-api: %v\n", err)
		os.Exit(1)
	}
	eur, err := frankfurter.GetRate(ctx, client, "USD", "EUR")
	if err != nil {
		fmt.Fprintf(os.Stderr, "frankfurter: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("BTC-USD %s\nUSD-VND %s\nUSD-EUR %s\n", btc.String(), vnd.String(), eur.String())
}
