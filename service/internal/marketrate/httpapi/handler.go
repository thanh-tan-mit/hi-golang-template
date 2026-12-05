// Package httpapi serves the rate board.
package httpapi

import (
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/thanh-tan-mit/hi-golang-template/kit/ginx"
	"github.com/thanh-tan-mit/hi-golang-template/service/internal/marketrate"
)

// Handler calls the quote fan-out.
type Handler struct {
	Log    *slog.Logger
	Quotes marketrate.Quotes
}

// ServeBoard handles GET /v1/rates/board.
func (h Handler) ServeBoard() gin.HandlerFunc {
	return ginx.Handler(h.Log, http.StatusOK, h.board)
}

func (h Handler) board(c *gin.Context) (any, error) {
	pairs := []marketrate.Pair{{Base: "BTC", Quote: "USD"}, {Base: "USD", Quote: "VND"}}
	results := h.Quotes.Board(c.Request.Context(), pairs)
	lines := make([]BoardLine, 0, len(results))
	for _, result := range results {
		line := BoardLine{Base: result.Pair.Base, Quote: result.Pair.Quote, Status: "ok"}
		if result.Err != nil {
			h.Log.WarnContext(c.Request.Context(), "rate board", "base", result.Pair.Base, "quote", result.Pair.Quote, "error", result.Err)
			line.Status = "unavailable"
		} else {
			line.Price = result.Quote.Price.String()
			line.Source = result.Quote.Source
		}
		lines = append(lines, line)
	}
	return lines, nil
}
