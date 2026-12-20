package handler

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"pes/backend/internal/auth"
)

type SetupService interface {
	SetupStatus(ctx context.Context) (bool, error)
	Setup(ctx context.Context, input auth.SetupInput) (*auth.SetupResult, error)
}

type SetupHandler struct {
	service SetupService
}

func NewSetupHandler(service SetupService) *SetupHandler {
	return &SetupHandler{
		service: service,
	}
}

type setupRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type setupStatusResponse struct {
	Initialized bool `json:"initialized"`
}

type setupResponse struct {
	Message     string `json:"message"`
	Username    string `json:"username"`
	RecoveryKey string `json:"recovery_key"`
}

type errorResponse struct {
	Error string `json:"error"`
}

// RegisterRoutes registers the public Initial Setup endpoints.
func (h *SetupHandler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/setup/status", h.Status)
	mux.HandleFunc("POST /api/setup", h.Setup)
}

// Status returns whether PES has already been initialized.
func (h *SetupHandler) Status(w http.ResponseWriter, r *http.Request) {
	setJSONHeaders(w)

	initialized, err := h.service.SetupStatus(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError,
			"Unable to check setup status")
		return
	}

	writeJSON(w, http.StatusOK, setupStatusResponse{
		Initialized: initialized,
	})
}

// Setup creates the first administrator and initializes the Vault.
func (h *SetupHandler) Setup(w http.ResponseWriter, r *http.Request) {
	setJSONHeaders(w)

	if !strings.HasPrefix(
		strings.ToLower(r.Header.Get("Content-Type")),
		"application/json",
	) {
		writeError(w, http.StatusUnsupportedMediaType,
			"Content-Type must be application/json")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 4*1024)
	defer r.Body.Close()

	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	var request setupRequest

	if err := decoder.Decode(&request); err != nil {
		var maxBytesErr *http.MaxBytesError

		if errors.As(err, &maxBytesErr) {
			writeError(w, http.StatusRequestEntityTooLarge,
				"Request body is too large")
			return
		}

		writeError(w, http.StatusBadRequest,
			"Invalid JSON request")
		return
	}

	// Reject multiple JSON values in a single request.
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		writeError(w, http.StatusBadRequest,
			"Request must contain exactly one JSON object")
		return
	}

	result, err := h.service.Setup(
		r.Context(),
		auth.SetupInput{
			Username: request.Username,
			Password: request.Password,
		},
	)

	if err != nil {
		switch {
		case errors.Is(err, auth.ErrInvalidSetupInput):
			writeError(w, http.StatusBadRequest,
				"Invalid username or password")

		case errors.Is(err, auth.ErrAlreadyInitialized):
			writeError(w, http.StatusConflict,
				"PES has already been initialized")

		case errors.Is(err, auth.ErrVaultAlreadyOpen):
			writeError(w, http.StatusConflict,
				"Vault is already unlocked")

		default:
			writeError(w, http.StatusInternalServerError,
				"Unable to initialize PES")
		}

		return
	}

	writeJSON(w, http.StatusCreated, setupResponse{
		Message:     "PES initialized successfully",
		Username:    result.Username,
		RecoveryKey: result.RecoveryKey,
	})
}

func setJSONHeaders(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Pragma", "no-cache")
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, errorResponse{
		Error: message,
	})
}
