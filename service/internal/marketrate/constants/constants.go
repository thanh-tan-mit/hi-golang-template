// Package constants names the outbound rate providers and the board pairs.
package constants

import "time"

const (
	ProviderCoinbase    = "coinbase"
	ProviderERAPI       = "erapi"
	ProviderFrankfurter = "frankfurter"

	HostCoinbase    = "api.coinbase.com"
	HostERAPI       = "open.er-api.com"
	HostFrankfurter = "api.frankfurter.dev"

	CoinbaseSpotURL     = "https://api.coinbase.com/v2/prices/BTC-USD/spot"
	ERAPILatestURL      = "https://open.er-api.com/v6/latest/USD"
	FrankfurterLatest   = "https://api.frankfurter.dev/v1/latest?base=USD"
	MaxResponseBytes    = 1 << 20
	DefaultFanoutLimit  = 2
	DefaultFetchTimeout = 5 * time.Second
)
