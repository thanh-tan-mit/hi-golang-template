package session

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/thanh-tan-mit/hi-golang-template/kit/auth"
)

func login(t *testing.T, m *Manager, previous *http.Cookie) *http.Cookie {
	t.Helper()
	request := httptest.NewRequest(http.MethodPost, "/login", nil)
	if previous != nil {
		request.AddCookie(previous)
	}
	response := httptest.NewRecorder()
	if err := m.Start(response, request, auth.Principal{Subject: "u1"}); err != nil {
		t.Fatal(err)
	}
	return response.Result().Cookies()[0]
}

func with(cookie *http.Cookie) *http.Request {
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.AddCookie(cookie)
	return request
}

func TestCookieIsHardened(t *testing.T) {
	cookie := login(t, NewManager(Config{}, NewMemoryStore()), nil)

	if !cookie.Secure || !cookie.HttpOnly || cookie.SameSite != http.SameSiteLaxMode ||
		cookie.Path != "/" || cookie.Domain != "" || cookie.Name != cookieName {
		t.Fatalf("%+v", cookie)
	}
}

func TestLoginRotatesAndLogoutRevokes(t *testing.T) {
	manager := NewManager(Config{}, NewMemoryStore())
	first := login(t, manager, nil)
	second := login(t, manager, first)

	if _, err := manager.Authenticate(with(first)); !errors.Is(err, auth.ErrUnauthenticated) {
		t.Fatalf("old session still valid: %v", err)
	}
	principal, err := manager.Authenticate(with(second))
	if err != nil || principal.Subject != "u1" || principal.Method != auth.MethodSession {
		t.Fatalf("%+v %v", principal, err)
	}
	if err := manager.Destroy(httptest.NewRecorder(), with(second)); err != nil {
		t.Fatal(err)
	}
	if _, err := manager.Authenticate(with(second)); !errors.Is(err, auth.ErrUnauthenticated) {
		t.Fatalf("session survived logout: %v", err)
	}
}

func TestSessionsExpire(t *testing.T) {
	for name, offset := range map[string]time.Duration{"idle": 31 * time.Minute, "absolute": 9 * time.Hour} {
		manager := NewManager(Config{}, NewMemoryStore())
		cookie := login(t, manager, nil)
		manager.now = func() time.Time { return time.Now().Add(offset) }

		if _, err := manager.Authenticate(with(cookie)); !errors.Is(err, auth.ErrUnauthenticated) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}
