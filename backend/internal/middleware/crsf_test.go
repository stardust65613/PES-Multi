package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func newCSRFProtectedHandler() http.Handler {
	middleware, err := NewCSRFMiddleware(
		"https://pes.example.test",
		"https://admin.pes.example.test",
	)
	if err != nil {
		panic(err)
	}

	return middleware.Protect(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
}

func TestCSRFAllowsConfiguredAppAndAdminOrigins(t *testing.T) {
	handler := newCSRFProtectedHandler()

	for _, origin := range []string{
		"https://pes.example.test",
		"https://admin.pes.example.test",
	} {
		t.Run(origin, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/api/auth/change-password", nil)
			req.Header.Set("Origin", origin)
			req.Header.Set("X-PES-Request", "1")
			req.Header.Set("Sec-Fetch-Site", "same-origin")
			rec := httptest.NewRecorder()

			handler.ServeHTTP(rec, req)
			if rec.Code != http.StatusNoContent {
				t.Fatalf("status = %d, want %d", rec.Code, http.StatusNoContent)
			}
		})
	}
}

func TestCSRFRejectsUnconfiguredOrigin(t *testing.T) {
	handler := newCSRFProtectedHandler()

	req := httptest.NewRequest(http.MethodPost, "/api/auth/change-password", nil)
	req.Header.Set("Origin", "https://evil.example.test")
	req.Header.Set("X-PES-Request", "1")
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusForbidden)
	}
}

func TestCSRFRejectsCrossSiteAndMissingHeader(t *testing.T) {
	handler := newCSRFProtectedHandler()

	tests := []struct {
		name   string
		origin string
		header string
		site   string
	}{
		{
			name:   "missing origin",
			header: "1",
			site:   "same-origin",
		},
		{
			name:   "missing request header",
			origin: "https://pes.example.test",
			site:   "same-origin",
		},
		{
			name:   "cross-site fetch",
			origin: "https://pes.example.test",
			header: "1",
			site:   "cross-site",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/api/auth/login", nil)
			if tt.origin != "" {
				req.Header.Set("Origin", tt.origin)
			}
			if tt.header != "" {
				req.Header.Set("X-PES-Request", tt.header)
			}
			if tt.site != "" {
				req.Header.Set("Sec-Fetch-Site", tt.site)
			}
			rec := httptest.NewRecorder()

			handler.ServeHTTP(rec, req)
			if rec.Code != http.StatusForbidden {
				t.Fatalf("status = %d, want %d", rec.Code, http.StatusForbidden)
			}
		})
	}
}

func TestCSRFAllowsSafeMethodsWithoutOrigin(t *testing.T) {
	handler := newCSRFProtectedHandler()

	req := httptest.NewRequest(http.MethodGet, "/api/audit", nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusNoContent)
	}
}

func TestNewCSRFMiddlewareRejectsInvalidOrigins(t *testing.T) {
	if _, err := NewCSRFMiddleware(); err == nil {
		t.Fatal("expected error with no origins")
	}
	if _, err := NewCSRFMiddleware("https://pes.example.test/path"); err == nil {
		t.Fatal("expected error for origin with path")
	}
	if _, err := NewCSRFMiddleware("ftp://pes.example.test"); err == nil {
		t.Fatal("expected error for unsupported scheme")
	}
}
