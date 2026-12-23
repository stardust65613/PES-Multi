package handler

import (
	"context"
	"errors"
	"net/http"

	"pes/backend/internal/auth"
)

type ActivationService interface {
	ValidateInvitation(
		ctx context.Context,
		token string,
	) (*auth.InvitationValidation, error)

	Activate(
		ctx context.Context,
		input auth.ActivationInput,
	) (*auth.ActivationResult, error)
}

type ActivationHandler struct {
	service ActivationService
}

func NewActivationHandler(service ActivationService) *ActivationHandler {
	return &ActivationHandler{service: service}
}

type activationRequest struct {
	Token    string `json:"token"`
	Password string `json:"password"`
}

type activationResponse struct {
	UserID      string `json:"user_id"`
	Username    string `json:"username"`
	Role        string `json:"role"`
	Status      string `json:"status"`
	CreatedAt   string `json:"created_at"`
	RecoveryKey string `json:"recovery_key"`
}

func (h *ActivationHandler) ValidateInvitation(
	w http.ResponseWriter,
	r *http.Request,
) {
	var body struct {
		Token string `json:"token"`
	}

	if err := decodeJSON(w, r, &body); err != nil {
		writeLifecycleJSON(w, http.StatusBadRequest, errorResponse{
			Error: "invalid request",
		})
		return
	}

	validation, err := h.service.ValidateInvitation(r.Context(), body.Token)
	if err != nil {
		if errors.Is(err, auth.ErrInvalidInvitation) {
			writeLifecycleJSON(w, http.StatusBadRequest, errorResponse{
				Error: "invalid or expired invitation",
			})
			return
		}

		writeLifecycleJSON(w, http.StatusInternalServerError, errorResponse{
			Error: "unable to validate invitation",
		})
		return
	}

	writeLifecycleJSON(w, http.StatusOK, map[string]any{
		"valid":      validation.Valid,
		"expires_at": validation.ExpiresAt,
	})
}

func (h *ActivationHandler) Activate(w http.ResponseWriter, r *http.Request) {
	var body activationRequest

	if err := decodeJSON(w, r, &body); err != nil {
		writeLifecycleJSON(w, http.StatusBadRequest, errorResponse{
			Error: "invalid request",
		})
		return
	}

	result, err := h.service.Activate(r.Context(), auth.ActivationInput{
		Token:    body.Token,
		Password: body.Password,
	})
	if err != nil {
		switch {
		case errors.Is(err, auth.ErrInvalidActivationInput):
			writeLifecycleJSON(w, http.StatusBadRequest, errorResponse{
				Error: "invalid activation request",
			})
		case errors.Is(err, auth.ErrInvalidInvitation):
			writeLifecycleJSON(w, http.StatusBadRequest, errorResponse{
				Error: "invalid or expired invitation",
			})
		case errors.Is(err, auth.ErrVaultAlreadyExists):
			writeLifecycleJSON(w, http.StatusConflict, errorResponse{
				Error: "account Vault is already initialized",
			})
		default:
			writeLifecycleJSON(w, http.StatusInternalServerError, errorResponse{
				Error: "unable to activate account",
			})
		}
		return
	}

	writeLifecycleJSON(w, http.StatusCreated, activationResponse{
		UserID:      result.UserID,
		Username:    result.Username,
		Role:        result.Role,
		Status:      result.Status,
		CreatedAt:   result.CreatedAt,
		RecoveryKey: result.RecoveryKey,
	})
}
