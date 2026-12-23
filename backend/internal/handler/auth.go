package handler

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strconv"
	"time"

	"pes/backend/internal/auth"
	"pes/backend/internal/middleware"
)

const sessionCookieName = "pes_session"

type AuthService interface {
	Login(ctx context.Context, input auth.LoginInput) (*auth.LoginResult, error)
	Logout(ctx context.Context, token string) error
	GetMe(ctx context.Context, token string) (*auth.MeResult, error)
	Recover(ctx context.Context, input auth.RecoveryInput) error
}

type PasswordChangeService interface {
	ChangePassword(ctx context.Context, input auth.ChangePasswordInput) error
}

type AuthHandler struct {
	service         AuthService
	limiter         *LoginRateLimiter
	recoveryLimiter *RecoveryRateLimiter
}

func NewAuthHandler(service AuthService) *AuthHandler {
	return &AuthHandler{
		service:         service,
		limiter:         NewLoginRateLimiter(),
		recoveryLimiter: NewRecoveryRateLimiter(),
	}
}

type loginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type loginResponse struct {
	UserID    string `json:"user_id"`
	Username  string `json:"username"`
	Role      string `json:"role"`
	Status    string `json:"status"`
	ExpiresAt string `json:"expires_at"`
}

type meResponse struct {
	UserID        string `json:"user_id"`
	Username      string `json:"username"`
	Role          string `json:"role"`
	Status        string `json:"status"`
	ExpiresAt     string `json:"expires_at"`
	VaultUnlocked bool   `json:"vault_unlocked"`
}

func (h *AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{
			"error": "method not allowed",
		})
		return
	}

	var input loginRequest
	if err := decodeJSON(w, r, &input); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "invalid request",
		})
		return
	}

	allowed, retryAfter := h.limiter.Allow(
		clientIP(r),
		input.Username,
	)

	if !allowed {
		w.Header().Set(
			"Retry-After",
			strconv.Itoa(retryAfterSeconds(retryAfter)),
		)

		writeJSON(w, http.StatusTooManyRequests, map[string]string{
			"error": "too many login attempts; please try again later",
		})
		return
	}

	result, err := h.service.Login(r.Context(), auth.LoginInput{
		Username: input.Username,
		Password: input.Password,
	})

	if err != nil {
		if errors.Is(err, auth.ErrInvalidCredentials) {
			writeJSON(w, http.StatusUnauthorized, map[string]string{
				"error": "invalid username or password",
			})
			return
		}

		writeJSON(w, http.StatusInternalServerError, map[string]string{
			"error": "unable to login",
		})
		return
	}

	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    result.Token,
		Path:     "/",
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteStrictMode,
		MaxAge:   int(auth.SessionLifetime.Seconds()),
	})

	writeJSON(w, http.StatusOK, loginResponse{
		UserID:    result.UserID,
		Username:  result.Username,
		Role:      result.Role,
		Status:    result.Status,
		ExpiresAt: result.ExpiresAt.UTC().Format(time.RFC3339),
	})
}

func (h *AuthHandler) Logout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{
			"error": "method not allowed",
		})
		return
	}

	cookie, err := r.Cookie(sessionCookieName)
	if err == nil && cookie.Value != "" {
		err = h.service.Logout(r.Context(), cookie.Value)
		if err != nil && !errors.Is(err, auth.ErrInvalidSession) {
			writeJSON(w, http.StatusInternalServerError, map[string]string{
				"error": "unable to logout",
			})
			return
		}
	}

	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteStrictMode,
		MaxAge:   -1,
		Expires:  time.Unix(0, 0),
	})

	w.WriteHeader(http.StatusNoContent)
}

func (h *AuthHandler) Me(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{
			"error": "method not allowed",
		})
		return
	}

	cookie, err := r.Cookie(sessionCookieName)
	if err != nil || cookie.Value == "" {
		writeJSON(w, http.StatusUnauthorized, map[string]string{
			"error": "unauthorized",
		})
		return
	}

	result, err := h.service.GetMe(r.Context(), cookie.Value)
	if err != nil {
		if errors.Is(err, auth.ErrInvalidSession) {
			writeJSON(w, http.StatusUnauthorized, map[string]string{
				"error": "unauthorized",
			})
			return
		}

		writeJSON(w, http.StatusInternalServerError, map[string]string{
			"error": "unable to get session",
		})
		return
	}

	writeJSON(w, http.StatusOK, meResponse{
		UserID:        result.UserID,
		Username:      result.Username,
		Role:          result.Role,
		Status:        result.Status,
		ExpiresAt:     result.ExpiresAt,
		VaultUnlocked: result.VaultUnlocked,
	})
}

type changePasswordRequest struct {
	CurrentPassword string `json:"current_password"`
	NewPassword     string `json:"new_password"`
}

func (h *AuthHandler) ChangePassword(w http.ResponseWriter, r *http.Request) {
	setJSONHeaders(w)

	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{
			"error": "method not allowed",
		})
		return
	}

	actor, ok := middleware.UserFromContext(r.Context())
	if !ok || actor == nil || actor.ID == "" {
		writeJSON(w, http.StatusUnauthorized, map[string]string{
			"error": "unauthorized",
		})
		return
	}

	service, ok := h.service.(PasswordChangeService)
	if !ok || service == nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{
			"error": "unable to change password",
		})
		return
	}

	var input changePasswordRequest
	if err := decodeJSON(w, r, &input); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "invalid request",
		})
		return
	}

	err := service.ChangePassword(r.Context(), auth.ChangePasswordInput{
		UserID:          actor.ID,
		CurrentPassword: input.CurrentPassword,
		NewPassword:     input.NewPassword,
	})
	if err != nil {
		switch {
		case errors.Is(err, auth.ErrInvalidPasswordChangeInput):
			writeJSON(w, http.StatusBadRequest, map[string]string{
				"error": "invalid password change request",
			})
		case errors.Is(err, auth.ErrInvalidCurrentPassword):
			writeJSON(w, http.StatusBadRequest, map[string]string{
				"error": "invalid current password",
			})
		case errors.Is(err, auth.ErrUserNotActive),
			errors.Is(err, auth.ErrUserNotFound):
			writeJSON(w, http.StatusUnauthorized, map[string]string{
				"error": "unauthorized",
			})
		default:
			writeJSON(w, http.StatusInternalServerError, map[string]string{
				"error": "unable to change password",
			})
		}
		return
	}

	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteStrictMode,
		MaxAge:   -1,
		Expires:  time.Unix(0, 0),
	})

	writeJSON(w, http.StatusOK, map[string]string{
		"message": "password changed; please login again",
	})
}

func decodeJSON(w http.ResponseWriter, r *http.Request, destination any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	defer r.Body.Close()

	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(destination); err != nil {
		return err
	}

	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		return errors.New("request must contain only one JSON value")
	}

	return nil
}

type recoveryRequest struct {
	Username    string `json:"username"`
	RecoveryKey string `json:"recovery_key"`
	NewPassword string `json:"new_password"`
}

func (h *AuthHandler) Recover(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")

	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{
			"error": "method not allowed",
		})
		return
	}

	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		writeJSON(w, http.StatusUnsupportedMediaType, map[string]string{
			"error": "content type must be application/json",
		})
		return
	}

	var input recoveryRequest
	if err := decodeRecoveryJSON(w, r, &input); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "invalid request",
		})
		return
	}

	allowed, retryAfter := h.recoveryLimiter.Allow(
		clientIP(r),
		input.Username,
	)

	if !allowed {
		w.Header().Set(
			"Retry-After",
			strconv.Itoa(retryAfterSeconds(retryAfter)),
		)

		writeJSON(w, http.StatusTooManyRequests, map[string]string{
			"error": "too many recovery attempts; please try again later",
		})
		return
	}

	err = h.service.Recover(r.Context(), auth.RecoveryInput{
		Username:    input.Username,
		RecoveryKey: input.RecoveryKey,
		NewPassword: input.NewPassword,
	})

	if err != nil {
		switch {
		case errors.Is(err, auth.ErrInvalidRecoveryInput):
			writeJSON(w, http.StatusBadRequest, map[string]string{
				"error": "invalid recovery request",
			})
		case errors.Is(err, auth.ErrInvalidRecoveryCredentials):
			writeJSON(w, http.StatusUnauthorized, map[string]string{
				"error": "invalid recovery credentials",
			})
		default:
			writeJSON(w, http.StatusInternalServerError, map[string]string{
				"error": "unable to recover account",
			})
		}
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{
		"message": "account recovered; please login with your new password",
	})
}

func decodeRecoveryJSON(w http.ResponseWriter, r *http.Request, destination any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	defer r.Body.Close()

	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(destination); err != nil {
		return err
	}

	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		return errors.New("request must contain only one JSON value")
	}

	return nil
}
