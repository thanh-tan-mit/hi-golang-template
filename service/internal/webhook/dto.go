package webhook

// EventRequest is the signed body of POST /v1/webhooks/events.
type EventRequest struct {
	Event string `json:"event"`
}

// EventResponse tells the caller which key signed the request.
type EventResponse struct {
	Status string `json:"status"`
	KeyID  string `json:"key_id"`
}
