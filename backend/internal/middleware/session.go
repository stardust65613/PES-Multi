package middleware

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"
	"time"

	"pes/backend/internal/auth"
	"pes/backend/internal/vault"
)

type SessionRepository interface {
	GetActiveSession(
		ctx context.Context,
		tokenHash string,
	) (*auth.Session, error)

	GetUserByID(
		ctx context.Context,
		userID string,
	) (*auth.User, error)

	UpdateSessionActivity(
		ctx context.Context,
		tokenHash string,
	) error
}

type contextKey string

const (
	UserContextKey    contextKey = "pes_user"
	SessionContextKey contextKey = "pes_session"
)

type SessionMiddleware struct {
	repo       SessionRepository
	vault      *vault.Manager
	cookieName string
}

func NewSessionMiddleware(
	repo SessionRepository,
	vaultManager *vault.Manager,
	cookieName string,
) *SessionMiddleware {
	if cookieName == "" {
		cookieName = "pes_session"
	}

	return &SessionMiddleware{
		repo:       repo,
		vault:      vaultManager,
		cookieName: cookieName,
	}
}

func (m *SessionMiddleware) RequireSession(
	next http.Handler,
) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if m.repo == nil || m.vault == nil {
			http.Error(w, "Internal server error", http.StatusInternalServerError)
			return
		}

		cookie, err := r.Cookie(m.cookieName)
		if err != nil || strings.TrimSpace(cookie.Value) == "" {
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
			return
		}

		hash := sha256.Sum256([]byte(cookie.Value))
		tokenHash := hex.EncodeToString(hash[:])

		session, err := m.repo.GetActiveSession(r.Context(), tokenHash)
		if errors.Is(err, auth.ErrSessionNotFound) {
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
			return
		}
		if err != nil {
			http.Error(w, "Internal server error", http.StatusInternalServerError)
			return
		}

		user, err := m.repo.GetUserByID(r.Context(), session.UserID)
		if errors.Is(err, auth.ErrUserNotFound) {
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
			return
		}
		if err != nil {
			http.Error(w, "Internal server error", http.StatusInternalServerError)
			return
		}

		if err := m.repo.UpdateSessionActivity(r.Context(), tokenHash); err != nil {
			if errors.Is(err, auth.ErrSessionNotFound) {
				http.Error(w, "Unauthorized", http.StatusUnauthorized)
				return
			}
			http.Error(w, "Internal server error", http.StatusInternalServerError)
			return
		}

		// Apply idle timeout only to the authenticated user's Vault.
		m.vault.LockUserIfIdle(user.ID, time.Now().UTC())

		// Refresh activity only for this user's unlocked Vault.
		if m.vault.IsUnlockedForUser(user.ID) {
			m.vault.TouchUser(user.ID)
		}

		ctx := context.WithValue(r.Context(), UserContextKey, user)
		ctx = context.WithValue(ctx, SessionContextKey, session)

		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// RequireVault must be nested inside RequireSession.
// It protects endpoints that need the authenticated user's Master Key.
func (m *SessionMiddleware) RequireVault(
	next http.Handler,
) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if m.vault == nil {
			http.Error(w, "Internal server error", http.StatusInternalServerError)
			return
		}

		user, ok := UserFromContext(r.Context())
		if !ok || user == nil || user.ID == "" {
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
			return
		}

		if !m.vault.IsUnlockedForUser(user.ID) {
			http.Error(w, "Vault is locked", http.StatusLocked)
			return
		}

		next.ServeHTTP(w, r)
	})
}

func UserFromContext(ctx context.Context) (*auth.User, bool) {
	user, ok := ctx.Value(UserContextKey).(*auth.User)
	return user, ok
}

func SessionFromContext(ctx context.Context) (*auth.Session, bool) {
	session, ok := ctx.Value(SessionContextKey).(*auth.Session)
	return session, ok
}
