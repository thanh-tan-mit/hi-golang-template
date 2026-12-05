// Command callapi calls a running API with a JWT, an API key and an HMAC signature.
package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"

	"github.com/thanh-tan-mit/hi-golang-template/kit/auth/signature"
	"github.com/thanh-tan-mit/hi-golang-template/kit/httpclient"
)

func main() {
	base := env("API_URL")
	token := env("TOKEN")
	apiKey := env("API_KEY")
	client := httpclient.New(httpclient.Config{Timeout: 15 * time.Second, MaxRetries: 1})
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	body := []byte(`{"base_currency":"USD","quote_currency":"VND","amount":"10"}`)
	key := os.Getenv("IDEMPOTENCY_KEY")
	if key == "" {
		key = "example-key-1"
	}
	status, resp, err := call(ctx, client, http.MethodPost, base+"/v1/orders", body, func(r *http.Request) {
		r.Header.Set("Authorization", "Bearer "+token)
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Idempotency-Key", key)
	})
	exitIf(err)
	fmt.Printf("create %d %s\n", status, resp)

	status, resp, err = call(ctx, client, http.MethodPost, base+"/v1/orders", body, func(r *http.Request) {
		r.Header.Set("Authorization", "Bearer "+token)
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Idempotency-Key", key)
	})
	exitIf(err)
	fmt.Printf("replay %d %s\n", status, resp)

	orderID := os.Getenv("ORDER_ID")
	if orderID == "" {
		orderID = extractID(resp)
	}
	// The JWT subject owns the order. The API key is a different caller, so it
	// must not be able to read this id. The key is used for the board below.
	status, resp, err = call(ctx, client, http.MethodGet, base+"/v1/orders/"+orderID, nil, func(r *http.Request) {
		r.Header.Set("Authorization", "Bearer "+token)
	})
	exitIf(err)
	fmt.Printf("get %d %s\n", status, resp)

	status, resp, err = call(ctx, client, http.MethodPost, base+"/v1/orders/"+orderID+"/cancel", []byte(`{}`), func(r *http.Request) {
		r.Header.Set("Authorization", "Bearer "+token)
		r.Header.Set("Content-Type", "application/json")
	})
	exitIf(err)
	fmt.Printf("cancel %d %s\n", status, resp)

	status, resp, err = call(ctx, client, http.MethodGet, base+"/v1/rates/board", nil, func(r *http.Request) {
		r.Header.Set("X-API-Key", apiKey)
	})
	exitIf(err)
	fmt.Printf("board %d %s\n", status, resp)

	hookBody := []byte(`{"event":"ping"}`)
	status, resp, err = call(ctx, client, http.MethodPost, base+"/v1/webhooks/events", hookBody, func(r *http.Request) {
		r.Header.Set("Content-Type", "application/json")
		exitIf(signature.SignRequest(r, signature.Credential{
			KeyID:    env("WEBHOOK_KEY_ID"),
			Secret:   []byte(env("WEBHOOK_SECRET")),
			Audience: env("WEBHOOK_AUDIENCE"),
		}))
	})
	exitIf(err)
	fmt.Printf("webhook %d %s\n", status, resp)
}

func call(ctx context.Context, client *http.Client, method, url string, body []byte, set func(*http.Request)) (int, string, error) {
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	request, err := http.NewRequestWithContext(ctx, method, url, reader)
	if err != nil {
		return 0, "", err
	}
	if body != nil {
		request.GetBody = func() (io.ReadCloser, error) {
			return io.NopCloser(bytes.NewReader(body)), nil
		}
	}
	set(request)
	response, err := client.Do(request)
	if err != nil {
		return 0, "", err
	}
	defer func() { _ = response.Body.Close() }()
	payload, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return response.StatusCode, "", err
	}
	return response.StatusCode, string(payload), nil
}

func extractID(body string) string {
	const marker = `"id":"`
	start := index(body, marker)
	if start < 0 {
		return ""
	}
	rest := body[start+len(marker):]
	end := index(rest, `"`)
	if end < 0 {
		return ""
	}
	return rest[:end]
}

func index(s, part string) int {
	for i := 0; i+len(part) <= len(s); i++ {
		if s[i:i+len(part)] == part {
			return i
		}
	}
	return -1
}

func env(name string) string {
	value := os.Getenv(name)
	if value == "" {
		fmt.Fprintf(os.Stderr, "%s is required\n", name)
		os.Exit(1)
	}
	return value
}

func exitIf(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
