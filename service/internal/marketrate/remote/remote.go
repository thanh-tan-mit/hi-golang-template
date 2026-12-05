// Package remote reads a small JSON document from an allow-listed HTTPS host.
package remote

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"

	"github.com/thanh-tan-mit/hi-golang-template/service/internal/marketrate/constants"
)

// GetJSON GETs rawURL and decodes one JSON document. Numbers stay json.Number
// so money is not parsed as float64.
func GetJSON(ctx context.Context, client *http.Client, rawURL string, dest any) error {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return fmt.Errorf("remote: url: %w", err)
	}
	if parsed.Scheme != "https" || !isAllowed(parsed.Hostname()) {
		return errors.New("remote: host is not allowed")
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return fmt.Errorf("remote: request: %w", err)
	}
	request.Header.Set("Accept", "application/json")
	response, err := client.Do(request)
	if err != nil {
		return fmt.Errorf("remote: do: %w", err)
	}
	defer func() { _ = response.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(response.Body, constants.MaxResponseBytes+1))
	if err != nil {
		return fmt.Errorf("remote: read: %w", err)
	}
	if len(body) > constants.MaxResponseBytes {
		return errors.New("remote: response is too large")
	}
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("remote: status %d", response.StatusCode)
	}
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.UseNumber()
	if err := decoder.Decode(dest); err != nil {
		return fmt.Errorf("remote: decode: %w", err)
	}
	return nil
}

func isAllowed(host string) bool {
	switch host {
	case constants.HostCoinbase, constants.HostERAPI, constants.HostFrankfurter:
		return true
	default:
		return false
	}
}
