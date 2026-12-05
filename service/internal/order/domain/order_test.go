package domain

import (
	"errors"
	"testing"
	"time"

	"github.com/shopspring/decimal"
)

func TestNewOrderQuotesAndCancel(t *testing.T) {
	now := time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)
	amount := decimal.RequireFromString("10.5")
	rate := decimal.RequireFromString("25000.125")
	order, err := NewOrder("id-1", "user-1", "USD", "VND", amount, rate, "erapi", now)
	if err != nil {
		t.Fatal(err)
	}
	if order.Status != StatusCreated {
		t.Fatalf("status = %s", order.Status)
	}
	want := amount.Mul(rate).Round(quoteScale)
	if !order.AmountQuote.Equal(want) {
		t.Fatalf("quote = %s", order.AmountQuote)
	}
	if err := order.Cancel(now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if order.Status != StatusCancelled {
		t.Fatalf("status = %s", order.Status)
	}
	if err := order.Cancel(now.Add(2 * time.Minute)); !errors.Is(err, ErrCannotCancel) {
		t.Fatalf("second cancel = %v", err)
	}
}

func TestNewOrderRejectsBadMoney(t *testing.T) {
	now := time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)
	cases := []struct {
		base, quote, amount, rate string
	}{
		{"usd", "VND", "1", "1"},
		{"U$", "VND", "1", "1"},
		{"USD", "USD", "1", "1"},
		{"USD", "VND", "0", "1"},
		{"USD", "VND", "-1", "1"},
		{"USD", "VND", "1", "0"},
		{"USD", "VND", "1.123456789", "1"},
	}
	for _, tc := range cases {
		_, err := NewOrder("id", "user", tc.base, tc.quote, decimal.RequireFromString(tc.amount), decimal.RequireFromString(tc.rate), "src", now)
		if err == nil {
			t.Fatalf("accepted %+v", tc)
		}
	}
}
