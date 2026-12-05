package httpapi

// BoardLine is one row of GET /v1/rates/board.
type BoardLine struct {
	Base   string `json:"base"`
	Quote  string `json:"quote"`
	Price  string `json:"price,omitempty"`
	Source string `json:"source,omitempty"`
	Status string `json:"status"`
}
