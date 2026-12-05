package httpclient

import (
	"errors"
	"io"
	"math/rand/v2"
	"net/http"
	"strconv"
	"time"
)

type retryTransport struct {
	next       http.RoundTripper
	maxRetries int
}

// RoundTrip retries only requests that are safe to send twice.
func (t *retryTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	attempt := r
	for retry := 0; ; retry++ {
		response, err := t.next.RoundTrip(attempt)
		if retry >= t.maxRetries || !isRetryable(r, response, err) {
			return response, err
		}
		delay, isWithinLimit := computeDelay(retry, response)
		if !isWithinLimit {
			return response, err
		}
		next := r.Clone(r.Context())
		if r.GetBody != nil {
			body, bodyErr := r.GetBody()
			if bodyErr != nil {
				return response, err
			}
			next.Body = body
		}
		if response != nil {
			_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, maxDrainBytes))
			_ = response.Body.Close()
		}
		// NewTimer, not time.After: a cancelled request must not leave a timer
		// running for the rest of the backoff.
		timer := time.NewTimer(delay)
		select {
		case <-r.Context().Done():
			timer.Stop()
			return nil, r.Context().Err()
		case <-timer.C:
		}
		attempt = next
	}
}

// isRetryable allows reads, and writes only when the caller sent an idempotency
// key that the server deduplicates on.
func isRetryable(r *http.Request, response *http.Response, err error) bool {
	isRead := r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodOptions
	if !isRead && r.Header.Get(HeaderIdempotencyKey) == "" {
		return false
	}
	if r.Body != nil && r.Body != http.NoBody && r.GetBody == nil {
		return false
	}
	if err != nil {
		return r.Context().Err() == nil && !errors.Is(err, ErrBlockedAddress)
	}
	switch response.StatusCode {
	case http.StatusTooManyRequests, http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return true
	default:
		return false
	}
}

// computeDelay uses full jitter backoff, or Retry-After when the server sent a
// value we are willing to wait for.
func computeDelay(retry int, response *http.Response) (time.Duration, bool) {
	if response != nil {
		if seconds, err := strconv.Atoi(response.Header.Get("Retry-After")); err == nil && seconds >= 0 {
			delay := time.Duration(seconds) * time.Second
			return delay, delay <= maxBackoff
		}
	}
	ceiling := min(baseBackoff<<min(retry, 10), maxBackoff)
	return rand.N(ceiling) + 1, true
}
