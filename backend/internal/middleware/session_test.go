package middleware

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"pes/backend/internal/auth"
	"pes/backend/internal/vault"
)

const (
	testCookieName = "pes_session"
	testToken      = "valid-session-token"
)

type mockSessionRepository struct {
	session *auth.Session
	user    *auth.User
	err     error
}

func (m *mockSessionRepository) GetActiveSession(
	_ context.Context,
	tokenHash string,
) (*auth.Session, error) {
	if m.err != nil {
		return nil, m.err
	}

	if m.session == nil || m.session.TokenHash != tokenHash {
		return nil, auth.ErrSessionNotFound
	}

	return m.session, nil
}

func (m *mockSessionRepository) GetUserByID(
	_ context.Context,
	userID string,
) (*auth.User, error) {
	if m.err != nil {
		return nil, m.err
	}

	if m.user == nil || m.user.ID != userID {
		return nil, auth.ErrUserNotFound
	}

	return m.user, nil
}

func (m *mockSessionRepository) UpdateSessionActivity(
	_ context.Context,
	_ string,
) error {
	return nil
}

func newTestRepository() *mockSessionRepository {
	tokenHash := sha256.Sum256([]byte(testToken))

	return &mockSessionRepository{
		session: &auth.Session{
			ID:        "session-001",
			UserID:    "user-001",
			TokenHash: hex.EncodeToString(tokenHash[:]),
		},
		user: &auth.User{
			ID:       "user-001",
			Username: "admin",
		},
	}
}

func newTestVault(t *testing.T, idleTimeout time.Duration, unlocked bool) *vault.Manager {
	t.Helper()

	manager, err := vault.NewManager(idleTimeout)
	if err != nil {
		t.Fatalf("create vault manager: %v", err)
	}

	if unlocked {
		masterKey := make([]byte, 32)

		if err := manager.UnlockForUser("user-001", masterKey); err != nil {
			t.Fatalf("unlock user Vault: %v", err)
		}
	}

	t.Cleanup(func() {
		manager.LockAll()
	})

	return manager
}

func newTestHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
}

func performRequest(handler http.Handler, token string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, "/api/test", nil)

	if token != "" {
		req.AddCookie(&http.Cookie{
			Name:  testCookieName,
			Value: token,
		})
	}

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, req)

	return recorder
}

// 1. Missing cookie must return 401.
func TestRequireSession_MissingCookie(t *testing.T) {
	repo := newTestRepository()
	manager := newTestVault(t, time.Minute, true)
	middleware := NewSessionMiddleware(repo, manager, testCookieName)

	handler := middleware.RequireSession(
		middleware.RequireVault(newTestHandler()),
	)

	response := performRequest(handler, "")

	if response.Code != http.StatusUnauthorized {
		t.Fatalf("expected status %d, got %d",
			http.StatusUnauthorized, response.Code)
	}
}

// 2. Invalid cookie must return 401.
func TestRequireSession_InvalidCookie(t *testing.T) {
	repo := newTestRepository()
	manager := newTestVault(t, time.Minute, true)
	middleware := NewSessionMiddleware(repo, manager, testCookieName)

	handler := middleware.RequireSession(
		middleware.RequireVault(newTestHandler()),
	)

	response := performRequest(handler, "invalid-token")

	if response.Code != http.StatusUnauthorized {
		t.Fatalf("expected status %d, got %d",
			http.StatusUnauthorized, response.Code)
	}
}

// 3. Valid session and unlocked vault must continue to the handler.
func TestRequireSession_ValidSession(t *testing.T) {
	repo := newTestRepository()
	manager := newTestVault(t, time.Minute, true)
	middleware := NewSessionMiddleware(repo, manager, testCookieName)

	handler := middleware.RequireSession(
		middleware.RequireVault(newTestHandler()),
	)

	response := performRequest(handler, testToken)

	if response.Code != http.StatusNoContent {
		t.Fatalf("expected status %d, got %d",
			http.StatusNoContent, response.Code)
	}
}

// 4. A valid session must not bypass a locked vault.
func TestRequireVault_Locked(t *testing.T) {
	repo := newTestRepository()
	manager := newTestVault(t, time.Minute, false)
	middleware := NewSessionMiddleware(repo, manager, testCookieName)

	handler := middleware.RequireSession(
		middleware.RequireVault(newTestHandler()),
	)

	response := performRequest(handler, testToken)

	if response.Code != http.StatusLocked {
		t.Fatalf("expected status %d, got %d",
			http.StatusLocked, response.Code)
	}
}

// 5. An idle vault must lock before the protected handler executes.
func TestRequireSession_VaultIdleTimeout(t *testing.T) {
	repo := newTestRepository()
	manager := newTestVault(t, 20*time.Millisecond, true)
	middleware := NewSessionMiddleware(repo, manager, testCookieName)

	time.Sleep(40 * time.Millisecond)

	handler := middleware.RequireSession(
		middleware.RequireVault(newTestHandler()),
	)

	response := performRequest(handler, testToken)

	if response.Code != http.StatusLocked {
		t.Fatalf("expected status %d after idle timeout, got %d",
			http.StatusLocked, response.Code)
	}

	if manager.IsUnlockedForUser("user-001") {
		t.Fatal("expected user Vault to be locked after idle timeout")
	}
}

// Ensure repository errors do not allow requests through.
func TestRequireSession_RepositoryError(t *testing.T) {
	repo := newTestRepository()
	repo.err = errors.New("database unavailable")

	manager := newTestVault(t, time.Minute, true)
	middleware := NewSessionMiddleware(repo, manager, testCookieName)

	handler := middleware.RequireSession(
		middleware.RequireVault(newTestHandler()),
	)

	response := performRequest(handler, testToken)

	if response.Code != http.StatusInternalServerError {
		t.Fatalf("expected status %d, got %d",
			http.StatusInternalServerError, response.Code)
	}
}

func TestRequireSession_RefreshesVaultActivity(t *testing.T) {
	repo := newTestRepository()
	manager := newTestVault(t, time.Minute, true)
	middleware := NewSessionMiddleware(repo, manager, testCookieName)

	before := manager.LastActivityForUser("user-001")

	handler := middleware.RequireSession(
		middleware.RequireVault(newTestHandler()),
	)

	response := performRequest(handler, testToken)

	if response.Code != http.StatusNoContent {
		t.Fatalf("expected status %d, got %d",
			http.StatusNoContent, response.Code)
	}

	after := manager.LastActivityForUser("user-001")

	if !after.After(before) {
		t.Fatal("authenticated request should refresh Vault activity")
	}

	if !manager.IsUnlockedForUser("user-001") {
		t.Fatal("user Vault should remain unlocked after active request")
	}
}

func TestRequireSession_DoesNotAffectOtherUserVault(t *testing.T) {
	repo := newTestRepository()
	manager := newTestVault(t, time.Minute, true)

	otherMasterKey := make([]byte, 32)
	otherMasterKey[0] = 0x42

	if err := manager.UnlockForUser("user-002", otherMasterKey); err != nil {
		t.Fatalf("unlock other user Vault: %v", err)
	}

	middleware := NewSessionMiddleware(repo, manager, testCookieName)

	handler := middleware.RequireSession(
		middleware.RequireVault(newTestHandler()),
	)

	response := performRequest(handler, testToken)

	if response.Code != http.StatusNoContent {
		t.Fatalf("expected status %d, got %d",
			http.StatusNoContent, response.Code)
	}

	if !manager.IsUnlockedForUser("user-001") {
		t.Fatal("User A Vault should remain unlocked")
	}

	if !manager.IsUnlockedForUser("user-002") {
		t.Fatal("User B Vault should remain unlocked")
	}
}
