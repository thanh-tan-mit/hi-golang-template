package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/thanh-tan-mit/hi-golang-template/kit/apperr"
	"github.com/thanh-tan-mit/hi-golang-template/service/internal/order"
	"github.com/thanh-tan-mit/hi-golang-template/service/internal/order/constants"
)

func TestCreateWritesStoredBody(t *testing.T) {
	gin.SetMode(gin.TestMode)
	var got order.CreateCommand
	handler := Handler{
		Log: slog.New(slog.DiscardHandler),
		Create: creatorFunc(func(_ context.Context, cmd order.CreateCommand) (order.CreateResult, error) {
			got = cmd
			return order.CreateResult{Body: []byte(`{"id":"o1"}`)}, nil
		}),
	}
	engine := gin.New()
	engine.POST("/orders", handler.CreateOrder)
	request := httptest.NewRequest(http.MethodPost, "/orders", strings.NewReader(`{"quote_currency":"VND","amount":"10","base_currency":"USD"}`))
	request.Header.Set("Idempotency-Key", "idem-1234")
	recorder := httptest.NewRecorder()
	engine.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusCreated || strings.TrimSpace(recorder.Body.String()) != `{"id":"o1"}` {
		t.Fatalf("response = %d %s", recorder.Code, recorder.Body.String())
	}
	if got.IdempotencyKey != "idem-1234" || got.BaseCurrency != "USD" || got.Amount != "10" {
		t.Fatalf("command = %+v", got)
	}
}

func TestStoredReplayMatchesDTO(t *testing.T) {
	view := order.OrderView{
		ID: "o1", OwnerID: "owner", BaseCurrency: "USD", QuoteCurrency: "VND",
		AmountBase: "10", Rate: "25000", AmountQuote: "250000", RateSource: "fake", Status: "created",
	}
	stored, err := json.Marshal(newOrderResponse(view))
	if err != nil {
		t.Fatal(err)
	}
	canonical, err := order.CanonicalCommand(order.CreateCommand{Amount: "10", BaseCurrency: "USD", QuoteCurrency: "VND"})
	if err != nil {
		t.Fatal(err)
	}
	reordered := []byte(`{"quote_currency":"VND","base_currency":"USD","amount":"10"}`)
	left := order.CreateCommand{Amount: "10", BaseCurrency: "USD", QuoteCurrency: "VND"}
	var decoded CreateOrderRequest
	if err := json.Unmarshal(reordered, &decoded); err != nil {
		t.Fatal(err)
	}
	right := order.CreateCommand{Amount: decoded.Amount, BaseCurrency: decoded.BaseCurrency, QuoteCurrency: decoded.QuoteCurrency}
	a, err := order.CanonicalCommand(left)
	if err != nil {
		t.Fatal(err)
	}
	b, err := order.CanonicalCommand(right)
	if err != nil || !bytes.Equal(a, b) || !bytes.Equal(a, canonical) {
		t.Fatalf("canonical %s %s", a, b)
	}
	again, err := json.Marshal(newOrderResponse(view))
	if err != nil || !bytes.Equal(stored, again) {
		t.Fatalf("replay bytes %s %s", stored, again)
	}
	if constants.ReplayStatus != http.StatusCreated {
		t.Fatalf("replay status %d", constants.ReplayStatus)
	}
}

func TestGetHidesOtherOwners(t *testing.T) {
	gin.SetMode(gin.TestMode)
	handler := Handler{
		Log: slog.New(slog.DiscardHandler),
		Get: readerFunc(func(context.Context, string) (order.OrderView, error) {
			return order.OrderView{}, apperr.NewError(apperr.KindNotFound, constants.CodeOrderNotFound, "order not found")
		}),
	}
	engine := gin.New()
	engine.GET("/orders/:id", handler.GetOrder)
	request := httptest.NewRequest(http.MethodGet, "/orders/missing", nil)
	recorder := httptest.NewRecorder()
	engine.ServeHTTP(recorder, request)
	response, _ := io.ReadAll(recorder.Body)
	if recorder.Code != http.StatusNotFound || !strings.Contains(string(response), constants.CodeOrderNotFound) {
		t.Fatalf("response = %d %s", recorder.Code, response)
	}
}

type creatorFunc func(context.Context, order.CreateCommand) (order.CreateResult, error)

func (f creatorFunc) Execute(ctx context.Context, cmd order.CreateCommand) (order.CreateResult, error) {
	return f(ctx, cmd)
}

type readerFunc func(context.Context, string) (order.OrderView, error)

func (f readerFunc) Execute(ctx context.Context, id string) (order.OrderView, error) {
	return f(ctx, id)
}
