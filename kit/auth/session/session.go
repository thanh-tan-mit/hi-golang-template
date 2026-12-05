// Package session implements server side browser sessions. Cookie based auth
// needs CSRF protection as well: wrap the router with httpsec.NewCSRFProtection.
package session

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/thanh-tan-mit/hi-golang-template/kit/auth"
)

type Manager struct {
	cfg   Config
	store Store
	now   func() time.Time
}

// NewManager manages sessions kept in store.
func NewManager(cfg Config, store Store) *Manager {
	if cfg.IdleTimeout <= 0 {
		cfg.IdleTimeout = defaultIdleTimeout
	}
	if cfg.AbsoluteTimeout <= 0 {
		cfg.AbsoluteTimeout = defaultAbsoluteTimeout
	}
	return &Manager{cfg: cfg, store: store, now: time.Now}
}

// Start creates a new session after a successful login. Any session already on
// the request is destroyed, which prevents session fixation.
func (m *Manager) Start(w http.ResponseWriter, r *http.Request, principal auth.Principal) error {
	if err := m.deleteCurrent(r); err != nil {
		return err
	}
	raw := make([]byte, tokenBytes)
	_, _ = rand.Read(raw) // documented to never fail
	token := base64.RawURLEncoding.EncodeToString(raw)

	now := m.now()
	if principal.Issuer == "" {
		principal.Issuer = auth.IssuerSession
	}
	principal.Method = auth.MethodSession
	if _, err := principal.CallerID(); err != nil {
		return err
	}
	record := Session{IDHash: hashToken(token), Principal: principal, CreatedAt: now, LastSeenAt: now}
	if err := m.store.Create(r.Context(), record); err != nil {
		return fmt.Errorf("create session: %w", err)
	}
	http.SetCookie(w, buildCookie(token, int(m.cfg.AbsoluteTimeout.Seconds())))
	return nil
}

// Authenticate implements auth.Authenticator.
func (m *Manager) Authenticate(r *http.Request) (auth.Principal, error) {
	cookie, err := r.Cookie(cookieName)
	if err != nil {
		return auth.Principal{}, auth.ErrNoCredentials
	}
	idHash := hashToken(cookie.Value)
	record, err := m.store.FindByHash(r.Context(), idHash)
	if errors.Is(err, ErrNotFound) {
		return auth.Principal{}, auth.ErrUnauthenticated.WithCause(err)
	}
	if err != nil {
		return auth.Principal{}, auth.ErrUnavailable.WithCause(err)
	}
	now := m.now()
	if now.Sub(record.LastSeenAt) >= m.cfg.IdleTimeout || now.Sub(record.CreatedAt) >= m.cfg.AbsoluteTimeout {
		_ = m.store.Delete(context.WithoutCancel(r.Context()), idHash)
		return auth.Principal{}, auth.ErrUnauthenticated.WithCause(errors.New("session expired"))
	}
	if err := m.store.Touch(r.Context(), idHash, now); err != nil {
		return auth.Principal{}, auth.ErrUnavailable.WithCause(err)
	}
	principal := record.Principal
	if principal.Issuer == "" {
		principal.Issuer = auth.IssuerSession
	}
	if _, err := principal.CallerID(); err != nil {
		return auth.Principal{}, auth.ErrUnauthenticated.WithCause(err)
	}
	return principal, nil
}

// Destroy logs the caller out on both sides.
func (m *Manager) Destroy(w http.ResponseWriter, r *http.Request) error {
	http.SetCookie(w, buildCookie("", -1))
	return m.deleteCurrent(r)
}

func (m *Manager) deleteCurrent(r *http.Request) error {
	cookie, err := r.Cookie(cookieName)
	if err != nil {
		return nil
	}
	if err := m.store.Delete(r.Context(), hashToken(cookie.Value)); err != nil {
		return fmt.Errorf("delete session: %w", err)
	}
	return nil
}

func buildCookie(value string, maxAge int) *http.Cookie {
	return &http.Cookie{
		Name:     cookieName,
		Value:    value,
		Path:     "/",
		MaxAge:   maxAge,
		Secure:   true,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	}
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
