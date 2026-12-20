package handler

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"pes/backend/internal/auth"
)

type mockAuthService struct {
	recoverErr error
	recoverIn  auth.RecoveryInput
	recoverHit int
}

func (m *mockAuthService) Login(
	ctx context.Context,
	input auth.LoginInput,
) (*auth.LoginResult, error) {
	return nil, nil
}

func (m *mockAuthService) Logout(ctx context.Context, token string) error {
	return nil
}

func (m *mockAuthService) GetMe(
	ctx context.Context,
	token string,
) (*auth.MeResult, error) {
	return nil, nil
}

func (m *mockAuthService) Recover(
	ctx context.Context,
	input auth.RecoveryInput,
) error {
	m.recoverHit++
	m.recoverIn = input
	return m.recoverErr
}

func newRecoveryRequest(body string) *http.Request {
	req := httptest.NewRequest(
		http.MethodPost,
		"/api/auth/recovery",
		strings.NewReader(body),
	)
	req.Header.Set("Content-Type", "application/json")
	req.RemoteAddr = "192.168.1.10:12345"
	return req
}

func TestRecoveryHandlerSuccess(t *testing.T) {
	service := &mockAuthService{}
	handler := NewAuthHandler(service)

	req := newRecoveryRequest(
		`{"username":"admin","recovery_key":"test-key","new_password":"NewPassword123"}`,
	)
	rec := httptest.NewRecorder()

	handler.Recover(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", rec.Code, rec.Body.String())
	}

	if service.recoverHit != 1 {
		t.Fatalf("expected Recover to be called once, got %d", service.recoverHit)
	}

	if service.recoverIn.Username != "admin" {
		t.Fatalf("unexpected username: %s", service.recoverIn.Username)
	}

	if service.recoverIn.RecoveryKey != "test-key" {
		t.Fatal("recovery key was not passed to service")
	}

	if service.recoverIn.NewPassword != "NewPassword123" {
		t.Fatal("new password was not passed to service")
	}

	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("expected Cache-Control: no-store")
	}
}

func TestRecoveryHandlerInvalidCredentials(t *testing.T) {
	service := &mockAuthService{
		recoverErr: auth.ErrInvalidRecoveryCredentials,
	}
	handler := NewAuthHandler(service)

	req := newRecoveryRequest(
		`{"username":"admin","recovery_key":"wrong","new_password":"NewPassword123"}`,
	)
	rec := httptest.NewRecorder()

	handler.Recover(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected status 401, got %d", rec.Code)
	}
}

func TestRecoveryHandlerInvalidInput(t *testing.T) {
	service := &mockAuthService{
		recoverErr: auth.ErrInvalidRecoveryInput,
	}
	handler := NewAuthHandler(service)

	req := newRecoveryRequest(
		`{"username":"admin","recovery_key":"","new_password":"short"}`,
	)
	rec := httptest.NewRecorder()

	handler.Recover(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d", rec.Code)
	}
}

func TestRecoveryHandlerInternalError(t *testing.T) {
	service := &mockAuthService{
		recoverErr: errors.New("database failure"),
	}
	handler := NewAuthHandler(service)

	req := newRecoveryRequest(
		`{"username":"admin","recovery_key":"test-key","new_password":"NewPassword123"}`,
	)
	rec := httptest.NewRecorder()

	handler.Recover(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected status 500, got %d", rec.Code)
	}
}

func TestRecoveryHandlerRejectsInvalidJSON(t *testing.T) {
	service := &mockAuthService{}
	handler := NewAuthHandler(service)

	req := newRecoveryRequest(`{"username":`)
	rec := httptest.NewRecorder()

	handler.Recover(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d", rec.Code)
	}

	if service.recoverHit != 0 {
		t.Fatal("service should not be called for invalid JSON")
	}
}

func TestRecoveryHandlerRejectsUnknownFields(t *testing.T) {
	service := &mockAuthService{}
	handler := NewAuthHandler(service)

	req := newRecoveryRequest(
		`{"username":"admin","recovery_key":"key","new_password":"NewPassword123","extra":"value"}`,
	)
	rec := httptest.NewRecorder()

	handler.Recover(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d", rec.Code)
	}

	if service.recoverHit != 0 {
		t.Fatal("service should not be called for unknown fields")
	}
}

func TestRecoveryHandlerRejectsMultipleJSONValues(t *testing.T) {
	service := &mockAuthService{}
	handler := NewAuthHandler(service)

	req := newRecoveryRequest(
		`{"username":"admin","recovery_key":"key","new_password":"NewPassword123"} {}`,
	)
	rec := httptest.NewRecorder()

	handler.Recover(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d", rec.Code)
	}
}

func TestRecoveryHandlerRejectsWrongContentType(t *testing.T) {
	service := &mockAuthService{}
	handler := NewAuthHandler(service)

	req := newRecoveryRequest(
		`{"username":"admin","recovery_key":"key","new_password":"NewPassword123"}`,
	)
	req.Header.Set("Content-Type", "text/plain")

	rec := httptest.NewRecorder()
	handler.Recover(rec, req)

	if rec.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("expected status 415, got %d", rec.Code)
	}

	if service.recoverHit != 0 {
		t.Fatal("service should not be called for unsupported content type")
	}
}

func TestRecoveryHandlerRejectsOversizedBody(t *testing.T) {
	service := &mockAuthService{}
	handler := NewAuthHandler(service)

	body := `{"username":"admin","recovery_key":"` +
		strings.Repeat("a", 5000) +
		`","new_password":"NewPassword123"}`

	req := newRecoveryRequest(body)
	rec := httptest.NewRecorder()

	handler.Recover(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d", rec.Code)
	}

	if service.recoverHit != 0 {
		t.Fatal("service should not be called for oversized body")
	}
}

func TestRecoveryHandlerMethodNotAllowed(t *testing.T) {
	service := &mockAuthService{}
	handler := NewAuthHandler(service)

	req := httptest.NewRequest(http.MethodGet, "/api/auth/recovery", nil)
	rec := httptest.NewRecorder()

	handler.Recover(rec, req)

	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected status 405, got %d", rec.Code)
	}
}

func TestRecoveryHandlerRateLimit(t *testing.T) {
	service := &mockAuthService{}
	handler := NewAuthHandler(service)

	for i := 0; i < 5; i++ {
		req := newRecoveryRequest(
			`{"username":"admin","recovery_key":"key","new_password":"NewPassword123"}`,
		)
		rec := httptest.NewRecorder()

		handler.Recover(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("attempt %d: expected status 200, got %d", i+1, rec.Code)
		}
	}

	req := newRecoveryRequest(
		`{"username":"admin","recovery_key":"key","new_password":"NewPassword123"}`,
	)
	rec := httptest.NewRecorder()

	handler.Recover(rec, req)

	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("expected status 429, got %d", rec.Code)
	}

	if rec.Header().Get("Retry-After") == "" {
		t.Fatal("expected Retry-After header")
	}

	if service.recoverHit != 5 {
		t.Fatalf("expected 5 service calls, got %d", service.recoverHit)
	}
}

func TestRecoveryHandlerRateLimitDifferentIPs(t *testing.T) {
	service := &mockAuthService{}
	handler := NewAuthHandler(service)

	for i := 0; i < 5; i++ {
		req := newRecoveryRequest(
			`{"username":"admin","recovery_key":"key","new_password":"NewPassword123"}`,
		)
		req.RemoteAddr = "192.168.1.10:" + strconv.Itoa(1000+i)

		rec := httptest.NewRecorder()
		handler.Recover(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("attempt %d: expected status 200, got %d", i+1, rec.Code)
		}
	}

	req := newRecoveryRequest(
		`{"username":"admin","recovery_key":"key","new_password":"NewPassword123"}`,
	)
	req.RemoteAddr = "192.168.1.11:2000"

	rec := httptest.NewRecorder()
	handler.Recover(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("different IP should be allowed, got %d", rec.Code)
	}
}

func TestRecoveryRateLimiterIPLimit(t *testing.T) {
	limiter := NewRecoveryRateLimiter()

	for i := 0; i < 10; i++ {
		allowed, _ := limiter.Allow(
			"192.168.1.10",
			"user"+strconv.Itoa(i),
		)

		if !allowed {
			t.Fatalf("attempt %d should be allowed", i+1)
		}
	}

	allowed, retry := limiter.Allow("192.168.1.10", "another-user")

	if allowed {
		t.Fatal("11th request from the same IP should be limited")
	}

	if retry <= 0 {
		t.Fatal("retry duration should be positive")
	}
}

func TestRecoveryRateLimiterIdentityLimit(t *testing.T) {
	limiter := NewRecoveryRateLimiter()

	for i := 0; i < 5; i++ {
		allowed, _ := limiter.Allow("192.168.1.10", "admin")

		if !allowed {
			t.Fatalf("attempt %d should be allowed", i+1)
		}
	}

	allowed, _ := limiter.Allow("192.168.1.10", "admin")

	if allowed {
		t.Fatal("6th request for the same identity should be limited")
	}
}

func TestRecoveryRateLimiterDifferentIPs(t *testing.T) {
	limiter := NewRecoveryRateLimiter()

	for i := 0; i < 5; i++ {
		allowed, _ := limiter.Allow("192.168.1.10", "admin")
		if !allowed {
			t.Fatal("request should be allowed")
		}
	}

	allowed, _ := limiter.Allow("192.168.1.11", "admin")

	if !allowed {
		t.Fatal("different IP should have an independent identity limit")
	}
}

func TestRecoveryRateLimiterWindowReset(t *testing.T) {
	limiter := NewRecoveryRateLimiter()
	limiter.ipWindow = time.Millisecond
	limiter.identityWindow = time.Millisecond

	for i := 0; i < 5; i++ {
		limiter.Allow("192.168.1.10", "admin")
	}

	time.Sleep(5 * time.Millisecond)

	allowed, _ := limiter.Allow("192.168.1.10", "admin")

	if !allowed {
		t.Fatal("request should be allowed after the rate limit window expires")
	}
}
