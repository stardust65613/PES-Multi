package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"pes/backend/internal/auth"
)

func TestRequireAdmin(t *testing.T) {
	manager := newTestVault(t, time.Minute, true)

	tests := []struct {
		name       string
		role       string
		status     string
		wantStatus int
	}{
		{name: "admin allowed", role: "ADMIN", status: "ACTIVE", wantStatus: http.StatusNoContent},
		{name: "admin with unset fake status allowed", role: "ADMIN", status: "", wantStatus: http.StatusNoContent},
		{name: "disabled admin forbidden", role: "ADMIN", status: "DISABLED", wantStatus: http.StatusForbidden},
		{name: "user forbidden", role: "USER", status: "ACTIVE", wantStatus: http.StatusForbidden},
		{name: "empty role forbidden", role: "", status: "ACTIVE", wantStatus: http.StatusForbidden},
		{name: "unknown role forbidden", role: "SUPERADMIN", status: "ACTIVE", wantStatus: http.StatusForbidden},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := newTestRepository()
			repo.user.Role = tt.role
			repo.user.Status = tt.status

			middleware := NewSessionMiddleware(repo, manager, testCookieName)
			handler := middleware.RequireSession(
				middleware.RequireAdmin(newTestHandler()),
			)

			response := performRequest(handler, testToken)
			if response.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d", response.Code, tt.wantStatus)
			}
		})
	}
}

func TestRequireAdminWithoutSessionContextIsUnauthorized(t *testing.T) {
	middleware := NewSessionMiddleware(newTestRepository(), newTestVault(t, time.Minute, true), testCookieName)
	handler := middleware.RequireAdmin(newTestHandler())

	response := performRequest(handler, testToken)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusUnauthorized)
	}
}

func TestRequireAdminUsesTrustedSessionUserRole(t *testing.T) {
	// A request cannot supply its role through headers or context values.
	middleware := NewSessionMiddleware(newTestRepository(), newTestVault(t, time.Minute, true), testCookieName)

	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("forbidden request reached protected handler")
	})
	handler := middleware.RequireSession(middleware.RequireAdmin(next))

	req := httptest.NewRequest(http.MethodPost, "/api/admin/users", nil)
	req.Header.Set("X-Role", "ADMIN")
	req.Header.Set("X-User-Role", "ADMIN")
	req = req.WithContext(context.WithValue(req.Context(), "role", "ADMIN"))
	req.AddCookie(&http.Cookie{Name: testCookieName, Value: testToken})

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, req)
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusForbidden)
	}
}

func TestRequireAdminRequiresUserID(t *testing.T) {
	middleware := NewSessionMiddleware(newTestRepository(), newTestVault(t, time.Minute, true), testCookieName)

	ctx := context.WithValue(
		context.Background(),
		UserContextKey,
		&auth.User{Role: "ADMIN"},
	)
	req := httptest.NewRequest(http.MethodPost, "/api/admin/users", nil).WithContext(ctx)
	recorder := httptest.NewRecorder()

	middleware.RequireAdmin(newTestHandler()).ServeHTTP(recorder, req)
	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusUnauthorized)
	}
}
