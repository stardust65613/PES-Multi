package auth

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"pes/backend/internal/vault"
	"sync"
	"testing"
	"time"
)

const (
	sessionTestUsername = "admin"
	sessionTestPassword = "TestPassword@123"
)

func hashSessionToken(token string) string {
	hash := sha256.Sum256([]byte(token))
	return hex.EncodeToString(hash[:])
}

type countFailAuthRepository struct {
	AuthRepository
	err error
}

func (r countFailAuthRepository) CountActiveSessionsForUser(
	ctx context.Context,
	userID string,
) (int, error) {
	return 0, r.err
}

func newInitializedSessionTestService(
	t *testing.T,
) (*Service, *Repository, *vault.Manager, *User) {
	t.Helper()

	ctx := context.Background()

	service, repo, _, manager := newRecoveryIntegrationFixture(t)

	_, err := service.Setup(ctx, SetupInput{
		Username: sessionTestUsername,
		Password: sessionTestPassword,
	})
	if err != nil {
		t.Fatalf("setup: %v", err)
	}

	user, err := repo.GetUserByUsername(ctx, sessionTestUsername)
	if err != nil {
		t.Fatalf("get initialized user: %v", err)
	}

	return service, repo, manager, user
}

func TestLoginSuccess(t *testing.T) {
	ctx := context.Background()

	service, repo, manager, user := newInitializedSessionTestService(t)

	result, err := service.Login(ctx, LoginInput{
		Username: sessionTestUsername,
		Password: sessionTestPassword,
	})
	if err != nil {
		t.Fatalf("login: %v", err)
	}

	if result == nil {
		t.Fatal("login result must not be nil")
	}

	if result.UserID == "" {
		t.Fatal("user ID must not be empty")
	}

	if result.UserID != user.ID {
		t.Fatalf("unexpected user ID: got %q, want %q", result.UserID, user.ID)
	}

	if result.Token == "" {
		t.Fatal("session token must not be empty")
	}

	if result.Username != sessionTestUsername {
		t.Fatalf("unexpected username: %s", result.Username)
	}

	if result.ExpiresAt.IsZero() {
		t.Fatal("session expiration must be set")
	}

	if !manager.IsUnlockedForUser(user.ID) {
		t.Fatal("user Vault should be unlocked after successful login")
	}

	count, err := repo.CountActiveSessionsForUser(ctx, user.ID)
	if err != nil {
		t.Fatalf("count active sessions: %v", err)
	}

	if count != 1 {
		t.Fatalf("expected 1 active session for user, got %d", count)
	}

	me, err := service.GetMe(ctx, result.Token)
	if err != nil {
		t.Fatalf("get current user: %v", err)
	}

	if me.UserID != result.UserID {
		t.Fatal("session user ID does not match login result")
	}

	if !me.VaultUnlocked {
		t.Fatal("GetMe should report the user's Vault as unlocked")
	}
}

func TestLoginRejectsInvalidPassword(t *testing.T) {
	ctx := context.Background()

	service, repo, manager, user := newInitializedSessionTestService(t)

	_, err := service.Login(ctx, LoginInput{
		Username: sessionTestUsername,
		Password: "WrongPassword123!",
	})

	if !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("expected ErrInvalidCredentials, got %v", err)
	}

	count, err := repo.CountActiveSessionsForUser(ctx, user.ID)
	if err != nil {
		t.Fatalf("count active sessions: %v", err)
	}

	if count != 0 {
		t.Fatalf("expected no active sessions, got %d", count)
	}

	if manager.IsUnlockedForUser(user.ID) {
		t.Fatal("user Vault must remain locked after failed login")
	}
}

func TestLoginRejectsUnknownUsername(t *testing.T) {
	ctx := context.Background()

	service, repo, manager, user := newInitializedSessionTestService(t)

	_, err := service.Login(ctx, LoginInput{
		Username: "unknown-user",
		Password: sessionTestPassword,
	})

	if !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("expected ErrInvalidCredentials, got %v", err)
	}

	count, err := repo.CountActiveSessionsForUser(ctx, user.ID)
	if err != nil {
		t.Fatalf("count active sessions: %v", err)
	}

	if count != 0 {
		t.Fatalf("expected no active sessions, got %d", count)
	}

	if manager.IsUnlockedForUser(user.ID) {
		t.Fatal("user Vault must remain locked after failed login")
	}
}

func TestLogoutLocksVaultWhenLastSession(t *testing.T) {
	ctx := context.Background()

	service, repo, manager, user := newInitializedSessionTestService(t)

	result, err := service.Login(ctx, LoginInput{
		Username: sessionTestUsername,
		Password: sessionTestPassword,
	})
	if err != nil {
		t.Fatalf("login: %v", err)
	}

	if !manager.IsUnlockedForUser(user.ID) {
		t.Fatal("user Vault should be unlocked after login")
	}

	if err := service.Logout(ctx, result.Token); err != nil {
		t.Fatalf("logout: %v", err)
	}

	if manager.IsUnlockedForUser(user.ID) {
		t.Fatal("user Vault should be locked after the last session logs out")
	}

	count, err := repo.CountActiveSessionsForUser(ctx, user.ID)
	if err != nil {
		t.Fatalf("count active sessions: %v", err)
	}

	if count != 0 {
		t.Fatalf("expected no active sessions, got %d", count)
	}

	_, err = service.GetMe(ctx, result.Token)
	if !errors.Is(err, ErrInvalidSession) {
		t.Fatalf("expected ErrInvalidSession after logout, got %v", err)
	}
}

func TestLogoutKeepsVaultOpenWhenOtherSessionExists(t *testing.T) {
	ctx := context.Background()

	service, repo, manager, user := newInitializedSessionTestService(t)

	first, err := service.Login(ctx, LoginInput{
		Username: sessionTestUsername,
		Password: sessionTestPassword,
	})
	if err != nil {
		t.Fatalf("first login: %v", err)
	}

	second, err := service.Login(ctx, LoginInput{
		Username: sessionTestUsername,
		Password: sessionTestPassword,
	})
	if err != nil {
		t.Fatalf("second login: %v", err)
	}

	if err := service.Logout(ctx, first.Token); err != nil {
		t.Fatalf("logout first session: %v", err)
	}

	if !manager.IsUnlockedForUser(user.ID) {
		t.Fatal("user Vault should remain unlocked while another session exists")
	}

	count, err := repo.CountActiveSessionsForUser(ctx, user.ID)
	if err != nil {
		t.Fatalf("count active sessions: %v", err)
	}

	if count != 1 {
		t.Fatalf("expected 1 active session, got %d", count)
	}

	if _, err := service.GetMe(ctx, second.Token); err != nil {
		t.Fatalf("second session should remain valid: %v", err)
	}

	_, err = service.GetMe(ctx, first.Token)
	if !errors.Is(err, ErrInvalidSession) {
		t.Fatalf("first session should be invalid, got %v", err)
	}
}

func TestSessionRevokedAfterServerRestart(t *testing.T) {
	ctx := context.Background()

	// First server instance.
	service1, repo, vault1, user := newInitializedSessionTestService(t)

	login, err := service1.Login(ctx, LoginInput{
		Username: sessionTestUsername,
		Password: sessionTestPassword,
	})
	if err != nil {
		t.Fatalf("first server login: %v", err)
	}

	if !vault1.IsUnlockedForUser(user.ID) {
		t.Fatal("user Vault should be unlocked on first server")
	}

	count, err := repo.CountActiveSessionsForUser(ctx, user.ID)
	if err != nil {
		t.Fatalf("count sessions before restart: %v", err)
	}
	if count != 1 {
		t.Fatalf("expected 1 active session before restart, got %d", count)
	}

	// Simulate the old server process stopping.
	vault1.LockUser(user.ID)

	// Second server instance: new VaultManager, same persistent database.
	vault2, err := vault.NewManager(15 * time.Minute)
	if err != nil {
		t.Fatalf("create second Vault manager: %v", err)
	}

	service2 := NewService(repo, vault2)

	// This is the same operation performed by main.go at startup.
	if err := repo.RevokeAllSessions(ctx); err != nil {
		t.Fatalf("revoke previous sessions: %v", err)
	}

	// The new VaultManager must start locked.
	if vault2.IsUnlockedForUser(user.ID) {
		t.Fatal("user Vault must be locked after server restart")
	}

	// All sessions from the previous server must be revoked.
	count, err = repo.CountActiveSessionsForUser(ctx, user.ID)
	if err != nil {
		t.Fatalf("count sessions after restart: %v", err)
	}
	if count != 0 {
		t.Fatalf("expected 0 active sessions after restart, got %d", count)
	}

	// The old session token must no longer authenticate.
	_, err = service2.GetMe(ctx, login.Token)
	if !errors.Is(err, ErrInvalidSession) {
		t.Fatalf("expected ErrInvalidSession for old token, got %v", err)
	}

	// User credentials and Vault metadata must remain usable.
	newLogin, err := service2.Login(ctx, LoginInput{
		Username: sessionTestUsername,
		Password: sessionTestPassword,
	})
	if err != nil {
		t.Fatalf("login after restart: %v", err)
	}

	if newLogin.Token == login.Token {
		t.Fatal("new login must issue a different session token")
	}

	if !vault2.IsUnlockedForUser(user.ID) {
		t.Fatal("user Vault should be unlocked after new login")
	}
}

func TestGetMeRejectsExpiredSession(t *testing.T) {
	ctx := context.Background()

	service, repo, _, user := newInitializedSessionTestService(t)

	const token = "expired-session-token"

	session := Session{
		ID:        "expired-session-id",
		UserID:    user.ID,
		TokenHash: hashSessionToken(token),
		ExpiresAt: time.Now().UTC().
			Add(-time.Hour).
			Format(sqliteTimeFormat),
	}

	if err := repo.CreateSession(ctx, session); err != nil {
		t.Fatalf("create expired session: %v", err)
	}

	_, err := service.GetMe(ctx, token)

	if !errors.Is(err, ErrInvalidSession) {
		t.Fatalf("expected ErrInvalidSession, got %v", err)
	}
}

func TestLoginRejectsDisabledUser(t *testing.T) {
	ctx := context.Background()

	service, repo, manager, user := newInitializedSessionTestService(t)

	_, err := repo.db.ExecContext(ctx, `
		UPDATE users
		SET status = 'DISABLED',
		    disabled_at = CURRENT_TIMESTAMP
		WHERE id = ?
	`, user.ID)
	if err != nil {
		t.Fatalf("disable user: %v", err)
	}

	_, err = service.Login(ctx, LoginInput{
		Username: sessionTestUsername,
		Password: sessionTestPassword,
	})

	if !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("expected ErrInvalidCredentials, got %v", err)
	}

	count, err := repo.CountActiveSessionsForUser(ctx, user.ID)
	if err != nil {
		t.Fatalf("count active sessions: %v", err)
	}

	if count != 0 {
		t.Fatalf("expected no active sessions, got %d", count)
	}

	if manager.IsUnlockedForUser(user.ID) {
		t.Fatal("expected disabled user's Vault to remain locked")
	}
}

func TestLogoutHandlesSessionCountError(t *testing.T) {
	ctx := context.Background()

	service, repo, manager, user := newInitializedSessionTestService(t)

	login, err := service.Login(ctx, LoginInput{
		Username: sessionTestUsername,
		Password: sessionTestPassword,
	})
	if err != nil {
		t.Fatalf("login: %v", err)
	}

	injectedErr := errors.New("injected session count failure")

	wrappedRepo := countFailAuthRepository{
		AuthRepository: repo,
		err:            injectedErr,
	}

	wrappedService := NewService(wrappedRepo, manager)

	err = wrappedService.Logout(ctx, login.Token)

	if !errors.Is(err, injectedErr) {
		t.Fatalf("expected injected error, got %v", err)
	}

	// Logout must have revoked the session before the count failed.
	_, err = service.GetMe(ctx, login.Token)
	if !errors.Is(err, ErrInvalidSession) {
		t.Fatalf("expected revoked session, got %v", err)
	}

	// Current implementation leaves the Vault unlocked because
	// it cannot safely determine whether other sessions remain.
	if !manager.IsUnlockedForUser(user.ID) {
		t.Fatal("expected Vault to remain unlocked after count failure")
	}
}

func TestConcurrentLoginCreatesIndependentSessions(t *testing.T) {
	ctx := context.Background()

	service, repo, manager, user := newInitializedSessionTestService(t)

	const concurrentLogins = 5

	type loginResult struct {
		result *LoginResult
		err    error
	}

	results := make(chan loginResult, concurrentLogins)

	var wg sync.WaitGroup
	wg.Add(concurrentLogins)

	// Start all Login requests concurrently.
	for i := 0; i < concurrentLogins; i++ {
		go func() {
			defer wg.Done()

			result, err := service.Login(ctx, LoginInput{
				Username: sessionTestUsername,
				Password: sessionTestPassword,
			})

			results <- loginResult{
				result: result,
				err:    err,
			}
		}()
	}

	wg.Wait()
	close(results)

	// Collect and validate Login results.
	tokens := make(map[string]struct{})

	for result := range results {
		if result.err != nil {
			t.Errorf("concurrent login failed: %v", result.err)
			continue
		}

		if result.result == nil {
			t.Error("expected LoginResult, got nil")
			continue
		}

		if result.result.UserID != user.ID {
			t.Errorf(
				"expected user ID %q, got %q",
				user.ID,
				result.result.UserID,
			)
		}

		if result.result.Token == "" {
			t.Error("expected non-empty session token")
			continue
		}

		if _, exists := tokens[result.result.Token]; exists {
			t.Errorf("duplicate session token: %q", result.result.Token)
		}

		tokens[result.result.Token] = struct{}{}
	}

	if len(tokens) != concurrentLogins {
		t.Fatalf(
			"expected %d unique tokens, got %d",
			concurrentLogins,
			len(tokens),
		)
	}

	// Verify the number of active sessions.
	activeSessions, err := repo.CountActiveSessionsForUser(ctx, user.ID)
	if err != nil {
		t.Fatalf("count active sessions: %v", err)
	}

	if activeSessions != concurrentLogins {
		t.Fatalf(
			"expected %d active sessions, got %d",
			concurrentLogins,
			activeSessions,
		)
	}

	// Verify that every token can authenticate independently.
	for token := range tokens {
		me, err := service.GetMe(ctx, token)
		if err != nil {
			t.Errorf("GetMe failed for a valid token: %v", err)
			continue
		}

		if me.UserID != user.ID {
			t.Errorf(
				"expected user ID %q, got %q",
				user.ID,
				me.UserID,
			)
		}

		if !me.VaultUnlocked {
			t.Error("expected user's Vault to remain unlocked")
		}
	}

	// Verify the user's Vault remains unlocked after all logins.
	if !manager.IsUnlockedForUser(user.ID) {
		t.Fatal("expected user's Vault to remain unlocked")
	}
}
