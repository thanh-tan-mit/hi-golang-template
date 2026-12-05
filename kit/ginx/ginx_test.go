package ginx

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/thanh-tan-mit/hi-golang-template/kit/auth"
)

func TestProtectedRouteNeverRunsWithoutPermission(t *testing.T) {
	log := slog.New(slog.DiscardHandler)
	engine, err := NewEngine(log)
	if err != nil {
		t.Fatal(err)
	}
	authenticator := auth.AuthenticatorFunc(func(r *http.Request) (auth.Principal, error) {
		role := r.Header.Get("Role")
		if role == "" {
			return auth.Principal{}, auth.ErrUnauthenticated
		}
		return auth.Principal{Issuer: "test", Subject: "u", Roles: []string{role}}, nil
	})
	runs := 0
	group := engine.Group("/", RequireAuth(log, authenticator))
	group.GET("/admin", RequirePolicy(log, auth.RequireAnyRole("admin")), func(c *gin.Context) {
		runs++
		c.Status(http.StatusOK)
	})

	for role, want := range map[string]int{"": 401, "viewer": 403, "admin": 200} {
		request := httptest.NewRequest(http.MethodGet, "/admin", nil)
		request.Header.Set("Role", role)
		response := httptest.NewRecorder()
		engine.ServeHTTP(response, request)
		if response.Code != want {
			t.Errorf("role %q: %d, want %d", role, response.Code, want)
		}
	}
	if runs != 1 {
		t.Errorf("handler ran %d times", runs)
	}
}
