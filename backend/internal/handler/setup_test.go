package handler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"pes/backend/internal/auth"
)

type fakeSetupService struct {
	initialized bool
	statusErr   error
	setupErr    error
	result      *auth.SetupResult
	setupCalls  int
}

func (f *fakeSetupService) SetupStatus(
	ctx context.Context,
) (bool, error) {
	return f.initialized, f.statusErr
}

func (f *fakeSetupService) Setup(
	ctx context.Context,
	input auth.SetupInput,
) (*auth.SetupResult, error) {
	f.setupCalls++

	if f.setupErr != nil {
		return nil, f.setupErr
	}

	f.initialized = true
	return f.result, nil
}

func TestSetupStatus(t *testing.T) {
	service := &fakeSetupService{}
	h := NewSetupHandler(service)

	req := httptest.NewRequest(
		http.MethodGet,
		"/api/setup/status",
		nil,
	)
	rec := httptest.NewRecorder()

	h.Status(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}

	var response setupStatusResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}

	if response.Initialized {
		t.Fatal("expected initialized=false")
	}
}

func TestSetupSuccess(t *testing.T) {
	service := &fakeSetupService{
		result: &auth.SetupResult{
			Username:    "admin",
			RecoveryKey: "TEST-RECOVERY-KEY",
		},
	}
	h := NewSetupHandler(service)

	body := `{"username":"admin","password":"TestPassword@123"}`

	req := httptest.NewRequest(
		http.MethodPost,
		"/api/setup",
		strings.NewReader(body),
	)
	req.Header.Set("Content-Type", "application/json")

	rec := httptest.NewRecorder()
	h.Setup(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
	}

	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("expected Cache-Control: no-store")
	}

	var response setupResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}

	if response.RecoveryKey != "TEST-RECOVERY-KEY" {
		t.Fatal("Recovery Key missing from response")
	}

	if service.setupCalls != 1 {
		t.Fatalf("expected one Setup call, got %d", service.setupCalls)
	}
}

func TestSetupAlreadyInitialized(t *testing.T) {
	service := &fakeSetupService{
		setupErr: auth.ErrAlreadyInitialized,
	}
	h := NewSetupHandler(service)

	req := httptest.NewRequest(
		http.MethodPost,
		"/api/setup",
		strings.NewReader(
			`{"username":"admin","password":"TestPassword@123"}`,
		),
	)
	req.Header.Set("Content-Type", "application/json")

	rec := httptest.NewRecorder()
	h.Setup(rec, req)

	if rec.Code != http.StatusConflict {
		t.Fatalf("expected 409, got %d", rec.Code)
	}
}

func TestSetupRejectsInvalidJSON(t *testing.T) {
	service := &fakeSetupService{}
	h := NewSetupHandler(service)

	req := httptest.NewRequest(
		http.MethodPost,
		"/api/setup",
		strings.NewReader(`{"username":`),
	)
	req.Header.Set("Content-Type", "application/json")

	rec := httptest.NewRecorder()
	h.Setup(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}

	if service.setupCalls != 0 {
		t.Fatal("invalid JSON must not reach Service")
	}
}

func TestSetupRejectsUnknownFields(t *testing.T) {
	service := &fakeSetupService{}
	h := NewSetupHandler(service)

	req := httptest.NewRequest(
		http.MethodPost,
		"/api/setup",
		strings.NewReader(
			`{"username":"admin","password":"TestPassword@123","role":"admin"}`,
		),
	)
	req.Header.Set("Content-Type", "application/json")

	rec := httptest.NewRecorder()
	h.Setup(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}
}

func TestSetupRejectsWrongContentType(t *testing.T) {
	service := &fakeSetupService{}
	h := NewSetupHandler(service)

	req := httptest.NewRequest(
		http.MethodPost,
		"/api/setup",
		strings.NewReader(`username=admin`),
	)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	rec := httptest.NewRecorder()
	h.Setup(rec, req)

	if rec.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("expected 415, got %d", rec.Code)
	}
}

func TestSetupHidesInternalErrors(t *testing.T) {
	service := &fakeSetupService{
		setupErr: errors.New("database password or internal detail"),
	}
	h := NewSetupHandler(service)

	req := httptest.NewRequest(
		http.MethodPost,
		"/api/setup",
		strings.NewReader(
			`{"username":"admin","password":"TestPassword@123"}`,
		),
	)
	req.Header.Set("Content-Type", "application/json")

	rec := httptest.NewRecorder()
	h.Setup(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", rec.Code)
	}

	if strings.Contains(rec.Body.String(), "database password") {
		t.Fatal("internal error must not be exposed")
	}
}
