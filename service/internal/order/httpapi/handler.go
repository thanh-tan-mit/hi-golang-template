// Package httpapi is the Gin adapter for orders.
package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/thanh-tan-mit/hi-golang-template/kit/apperr"
	"github.com/thanh-tan-mit/hi-golang-template/kit/ginx"
	"github.com/thanh-tan-mit/hi-golang-template/kit/httpclient"
	"github.com/thanh-tan-mit/hi-golang-template/kit/httpjson"
	"github.com/thanh-tan-mit/hi-golang-template/service/internal/order"
	"github.com/thanh-tan-mit/hi-golang-template/service/internal/order/constants"
)

// Creator, Reader and Canceller are the use cases this adapter calls.
type Creator interface {
	Execute(ctx context.Context, cmd order.CreateCommand) (order.CreateResult, error)
}

// Reader loads one order.
type Reader interface {
	Execute(ctx context.Context, orderID string) (order.OrderView, error)
}

// Canceller cancels one order.
type Canceller interface {
	Execute(ctx context.Context, orderID string) (order.OrderView, error)
}

// Handler serves the order routes.
type Handler struct {
	Log    *slog.Logger
	Create Creator
	Get    Reader
	Cancel Canceller
}

// CreateOrder handles POST /v1/orders.
func (h Handler) CreateOrder(c *gin.Context) {
	body, err := io.ReadAll(io.LimitReader(c.Request.Body, constants.MaxRequestBytes+1))
	if err != nil {
		ginx.WriteError(c, h.Log, apperr.NewError(apperr.KindInvalid, constants.CodeInvalidBody, "request body is not valid").WithCause(err))
		return
	}
	if len(body) > constants.MaxRequestBytes {
		ginx.WriteError(c, h.Log, apperr.NewError(apperr.KindInvalid, constants.CodeBodyTooLarge, "request body is too large"))
		return
	}
	request, err := decodeCreate(body)
	if err != nil {
		ginx.WriteError(c, h.Log, err)
		return
	}
	result, err := h.Create.Execute(c.Request.Context(), order.CreateCommand{
		IdempotencyKey: c.GetHeader(httpclient.HeaderIdempotencyKey),
		BaseCurrency:   request.BaseCurrency,
		QuoteCurrency:  request.QuoteCurrency,
		Amount:         request.Amount,
	})
	if err != nil {
		ginx.WriteError(c, h.Log, err)
		return
	}
	if result.IsReplay {
		c.Header(headerReplayed, "true")
	}
	c.Data(http.StatusCreated, contentTypeJSON, result.Body)
}

// GetOrder handles GET /v1/orders/:id.
func (h Handler) GetOrder(c *gin.Context) {
	view, err := h.Get.Execute(c.Request.Context(), c.Param("id"))
	if err != nil {
		ginx.WriteError(c, h.Log, err)
		return
	}
	httpjson.WriteJSON(c.Writer, http.StatusOK, newOrderResponse(view))
}

// CancelOrder handles POST /v1/orders/:id/cancel.
func (h Handler) CancelOrder(c *gin.Context) {
	view, err := h.Cancel.Execute(c.Request.Context(), c.Param("id"))
	if err != nil {
		ginx.WriteError(c, h.Log, err)
		return
	}
	httpjson.WriteJSON(c.Writer, http.StatusOK, newOrderResponse(view))
}

func decodeCreate(body []byte) (CreateOrderRequest, error) {
	if len(body) == 0 {
		return CreateOrderRequest{}, invalidBody()
	}
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	var request CreateOrderRequest
	if err := decoder.Decode(&request); err != nil {
		return CreateOrderRequest{}, invalidBody()
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return CreateOrderRequest{}, invalidBody()
	}
	return request, nil
}

func invalidBody() error {
	return apperr.NewError(apperr.KindInvalid, constants.CodeInvalidBody, "request body is not valid")
}
