package order

import (
	"context"
	"errors"
	"testing"

	"github.com/shopspring/decimal"

	"github.com/thanh-tan-mit/hi-golang-template/kit/apperr"
	"github.com/thanh-tan-mit/hi-golang-template/kit/auth"
	"github.com/thanh-tan-mit/hi-golang-template/service/internal/order/domain"
)

func TestGetOrderRejectsAnotherCaller(t *testing.T) {
	owner := auth.Principal{Issuer: "test", Subject: "owner"}
	ownerID, err := owner.CallerID()
	if err != nil {
		t.Fatal(err)
	}
	use := GetOrder{Orders: fakeReader{order: sampleOrder(ownerID)}}
	ctx := auth.WithPrincipal(context.Background(), auth.Principal{Issuer: "test", Subject: "other"})
	_, err = use.Execute(ctx, "o1")
	if !apperr.IsKind(err, apperr.KindNotFound) {
		t.Fatalf("err = %v", err)
	}
}

func TestGetOrderIsolatesIssuer(t *testing.T) {
	jwt := auth.Principal{Issuer: "https://orders.local", Subject: "alice"}
	ownerID, err := jwt.CallerID()
	if err != nil {
		t.Fatal(err)
	}
	use := GetOrder{Orders: fakeReader{order: sampleOrder(ownerID)}}
	api := auth.WithPrincipal(context.Background(), auth.Principal{Issuer: auth.IssuerAPIKey, Subject: "alice"})
	if _, err := use.Execute(api, "o1"); !apperr.IsKind(err, apperr.KindNotFound) {
		t.Fatalf("err = %v", err)
	}
	if _, err := use.Execute(auth.WithPrincipal(context.Background(), jwt), "o1"); err != nil {
		t.Fatal(err)
	}
}

func TestGetOrderReturnsOwner(t *testing.T) {
	owner := auth.Principal{Issuer: "test", Subject: "owner"}
	ownerID, err := owner.CallerID()
	if err != nil {
		t.Fatal(err)
	}
	use := GetOrder{Orders: fakeReader{order: sampleOrder(ownerID)}}
	got, err := use.Execute(auth.WithPrincipal(context.Background(), owner), "o1")
	if err != nil || got.ID != "o1" {
		t.Fatalf("got %+v err %v", got, err)
	}
}

func TestGetOrderRequiresCaller(t *testing.T) {
	_, err := (GetOrder{Orders: fakeReader{}}).Execute(context.Background(), "o1")
	if !errors.Is(err, auth.ErrUnauthenticated) {
		t.Fatalf("err = %v", err)
	}
	_, err = (GetOrder{Orders: fakeReader{}}).Execute(auth.WithPrincipal(context.Background(), auth.Principal{Subject: "owner"}), "o1")
	if !errors.Is(err, auth.ErrUnauthenticated) {
		t.Fatalf("missing issuer: %v", err)
	}
}

func sampleOrder(ownerID string) domain.Order {
	return domain.Order{
		ID: "o1", OwnerID: ownerID, BaseCurrency: "USD", QuoteCurrency: "VND",
		AmountBase: decimal.NewFromInt(1), Rate: decimal.NewFromInt(2), AmountQuote: decimal.NewFromInt(2),
		RateSource: "fake", Status: domain.StatusCreated,
	}
}

type fakeReader struct {
	order domain.Order
	err   error
}

func (f fakeReader) FindOrder(context.Context, string) (domain.Order, error) {
	if f.err != nil {
		return domain.Order{}, f.err
	}
	return f.order, nil
}
