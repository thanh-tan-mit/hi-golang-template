// Package httpjson reads and writes JSON the same way in every service, and is
// the single place where apperr kinds become HTTP statuses.
package httpjson

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"

	"github.com/thanh-tan-mit/hi-golang-template/kit/apperr"
)

var statusByKind = map[apperr.Kind]int{
	apperr.KindInternal:        http.StatusInternalServerError,
	apperr.KindInvalid:         http.StatusBadRequest,
	apperr.KindUnauthenticated: http.StatusUnauthorized,
	apperr.KindForbidden:       http.StatusForbidden,
	apperr.KindNotFound:        http.StatusNotFound,
	apperr.KindConflict:        http.StatusConflict,
	apperr.KindPrecondition:    http.StatusUnprocessableEntity,
	apperr.KindRateLimited:     http.StatusTooManyRequests,
	apperr.KindUnavailable:     http.StatusServiceUnavailable,
	apperr.KindTimeout:         http.StatusGatewayTimeout,
}

// StatusOf returns the HTTP status of err.
func StatusOf(err error) int {
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		return http.StatusRequestEntityTooLarge
	}
	appErr := apperr.ParseError(err)
	if appErr.Code == codeUnsupportedMedia {
		return http.StatusUnsupportedMediaType
	}
	if appErr.Code == codeBodyTooLarge {
		return http.StatusRequestEntityTooLarge
	}
	return statusByKind[appErr.Kind]
}

// WriteJSON writes value with status.
func WriteJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", contentTypeJSON)
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value) // the status line is already sent
}

// WriteError logs the cause and sends only the safe message to the client.
func WriteError(w http.ResponseWriter, r *http.Request, log *slog.Logger, err error) {
	appErr := apperr.ParseError(err)
	status := StatusOf(err)
	level := slog.LevelInfo
	if status >= http.StatusInternalServerError {
		level = slog.LevelError
	}
	log.Log(r.Context(), level, "request failed", "status", status, "code", appErr.Code, "error", err.Error())

	if status == http.StatusUnauthorized {
		w.Header().Set("WWW-Authenticate", "Bearer")
	}
	w.Header().Set("Content-Type", contentTypeProblem)
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(Problem{
		Title:     http.StatusText(status),
		Status:    status,
		Code:      appErr.Code,
		Detail:    appErr.Message,
		RequestID: w.Header().Get(HeaderRequestID),
	})
}

// DecodeJSON strictly reads one JSON object: JSON content type, no unknown
// fields, no trailing data and at most limit bytes.
func DecodeJSON(w http.ResponseWriter, r *http.Request, limit int64, target any) error {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != contentTypeJSON {
		return apperr.NewError(apperr.KindInvalid, codeUnsupportedMedia, "content type must be application/json")
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return parseDecodeError(err)
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return parseDecodeError(err)
	}
	return nil
}

func parseDecodeError(err error) error {
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		return apperr.NewError(apperr.KindInvalid, codeBodyTooLarge, "request body is too large").WithCause(err)
	}
	return apperr.NewError(apperr.KindInvalid, codeInvalidBody, "request body is not valid").WithCause(err)
}
