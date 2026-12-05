package bootstrap

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"net/http"
	"net/netip"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/thanh-tan-mit/hi-golang-template/kit/auth"
	"github.com/thanh-tan-mit/hi-golang-template/kit/ginx"
	"github.com/thanh-tan-mit/hi-golang-template/kit/httpsec"
	"github.com/thanh-tan-mit/hi-golang-template/kit/httpserver"
	"github.com/thanh-tan-mit/hi-golang-template/kit/telemetry"
	"github.com/thanh-tan-mit/hi-golang-template/service/internal/config"
	"github.com/thanh-tan-mit/hi-golang-template/service/internal/marketrate"
	marketratehttp "github.com/thanh-tan-mit/hi-golang-template/service/internal/marketrate/httpapi"
	"github.com/thanh-tan-mit/hi-golang-template/service/internal/order"
	"github.com/thanh-tan-mit/hi-golang-template/service/internal/order/constants"
	orderapi "github.com/thanh-tan-mit/hi-golang-template/service/internal/order/httpapi"
	webhookapi "github.com/thanh-tan-mit/hi-golang-template/service/internal/webhook/httpapi"
)

func newHandler(log *slog.Logger, db *sql.DB, settings config.Settings, authn authenticators, create order.CreateOrder, get order.GetOrder, cancel order.CancelOrder, quotes marketrate.Quotes) (http.Handler, error) {
	engine, err := ginx.NewEngine(log)
	if err != nil {
		return nil, err
	}
	live, ready := httpserver.NewHealthHandler(log, map[string]httpserver.Check{
		"mysql": func(ctx context.Context) error { return db.PingContext(ctx) },
	})
	engine.GET(httpserver.PathLive, gin.WrapF(live))
	engine.GET(httpserver.PathReady, gin.WrapF(ready))

	orders := orderapi.Handler{Log: log, Create: create, Get: get, Cancel: cancel}
	authed := engine.Group("/v1", ginx.RequireAuth(log, authn.callers, auth.RequireScopes(constants.ScopeOrdersRead)))
	authed.GET("/orders/:id", orders.GetOrder)
	authed.POST("/orders", ginx.RequirePolicy(log, auth.RequireScopes(constants.ScopeOrdersWrite)), orders.CreateOrder)
	authed.POST("/orders/:id/cancel",
		ginx.RequirePolicy(log, auth.RequireScopes(constants.ScopeOrdersWrite), auth.RequireAnyRole(constants.RoleCustomer)),
		orders.CancelOrder,
	)
	authed.GET("/rates/board", marketratehttp.Handler{Log: log, Quotes: quotes}.ServeBoard())

	signed := engine.Group("/v1", ginx.RequireAuth(log, authn.webhook))
	signed.POST("/webhooks/events", webhookapi.Handler{Log: log}.ServeAccept())

	proxies, err := parseProxies(settings.TrustedProxyCIDRs)
	if err != nil {
		return nil, err
	}
	limiter := httpsec.NewRateLimiter(httpsec.RateLimitConfig{
		PerSecond: settings.RateLimitPerSecond,
		Burst:     settings.RateLimitBurst,
		SkipPaths: []string{httpserver.PathLive, httpserver.PathReady},
	})
	secured := httpsec.Chain(engine,
		httpsec.SetSecurityHeaders,
		httpsec.AssignRequestID,
		httpsec.LogAccess(log),
		httpsec.LimitBody(maxBodyBytes),
		httpsec.LimitRate(log, limiter, httpsec.NewClientIPResolver(proxies...)),
	)
	return telemetry.InstrumentHandler(secured, settings.ServiceName), nil
}

func parseProxies(cidrs []string) ([]netip.Prefix, error) {
	var prefixes []netip.Prefix
	for _, cidr := range cidrs {
		cidr = strings.TrimSpace(cidr)
		if cidr == "" {
			continue
		}
		prefix, err := netip.ParsePrefix(cidr)
		if err != nil {
			return nil, fmt.Errorf("TRUSTED_PROXY_CIDRS: %w", err)
		}
		prefixes = append(prefixes, prefix)
	}
	return prefixes, nil
}
