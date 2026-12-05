// Package apperr defines the error contract shared by use cases and transports.
//
// Code is a stable, machine readable identifier. Message is safe to show to a
// client. The wrapped cause is for logs only and never leaves the process.
package apperr

import (
	"errors"
	"fmt"
)

type Error struct {
	Kind    Kind
	Code    string
	Message string
	cause   error
}

// NewError returns an Error that can be declared once and compared with errors.Is.
func NewError(kind Kind, code, message string) *Error {
	return &Error{Kind: kind, Code: code, Message: message}
}

func (e *Error) Error() string {
	if e.cause != nil {
		return fmt.Sprintf("%s: %s: %v", e.Code, e.Message, e.cause)
	}
	return e.Code + ": " + e.Message
}

func (e *Error) Unwrap() error { return e.cause }

// Is matches on Kind and Code so that a wrapped copy still equals its sentinel.
func (e *Error) Is(target error) bool {
	other, ok := target.(*Error)
	return ok && e.Kind == other.Kind && e.Code == other.Code
}

// WithCause returns a copy carrying cause. The receiver is not modified.
func (e *Error) WithCause(cause error) *Error {
	clone := *e
	clone.cause = cause
	return &clone
}

// WithMessage returns a copy with a more specific client message.
func (e *Error) WithMessage(format string, args ...any) *Error {
	clone := *e
	clone.Message = fmt.Sprintf(format, args...)
	return &clone
}

// ParseError turns any error into an Error. Unknown errors become KindInternal
// with a generic message so internals are never exposed by accident.
func ParseError(err error) *Error {
	var appErr *Error
	if errors.As(err, &appErr) {
		return appErr
	}
	return &Error{Kind: KindInternal, Code: CodeInternal, Message: messageInternal, cause: err}
}

// IsKind reports whether err carries the given kind.
func IsKind(err error, kind Kind) bool {
	return err != nil && ParseError(err).Kind == kind
}
