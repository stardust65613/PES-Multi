package auth

import (
	"context"
	"errors"
	"pes/backend/internal/vault"
	"testing"
	"time"
)

const (
	sessionTestUsername = "admin"
	sessionTestPassword = "TestPassword@123"
)

func newInitializedSessionTestService(
	t *testing.T,
) (*Service, *Repository, *vault.Manager) {
	t.Helper()

	service, repo, _, manager := newRecoveryIntegrationFixture(t)

	_, err := service.Setup(context.Background(), SetupInput{
		Username: sessionTestUsername,
		Password: sessionTestPassword,
	})
	if err != nil {
		t.Fatalf("setup: %v", err)
	}

	return service, repo, manager
}

func TestLoginSuccess(t *testing.T) {
	ctx := context.Background()

	service, repo, manager := newInitializedSessionTestService(t)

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

	if result.Token == "" {
		t.Fatal("session token must not be empty")
	}

	if result.Username != sessionTestUsername {
		t.Fatalf("unexpected username: %s", result.Username)
	}

	if result.ExpiresAt.IsZero() {
		t.Fatal("session expiration must be set")
	}

	if !manager.IsUnlocked() {
		t.Fatal("Vault should be unlocked after successful login")
	}

	count, err := repo.CountActiveSessions(ctx)
	if err != nil {
		t.Fatalf("count active sessions: %v", err)
	}

	if count != 1 {
		t.Fatalf("expected 1 active session, got %d", count)
	}

	// Verify that the newly created session is usable.
	me, err := service.GetMe(ctx, result.Token)
	if err != nil {
		t.Fatalf("get current user: %v", err)
	}

	if me.UserID != result.UserID {
		t.Fatal("session user ID does not match login result")
	}

	if !me.VaultUnlocked {
		t.Fatal("GetMe should report Vault as unlocked")
	}
}

func TestLoginRejectsInvalidPassword(t *testing.T) {
	ctx := context.Background()

	service, repo, manager := newInitializedSessionTestService(t)

	_, err := service.Login(ctx, LoginInput{
		Username: sessionTestUsername,
		Password: "WrongPassword123!",
	})

	if !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("expected ErrInvalidCredentials, got %v", err)
	}

	count, err := repo.CountActiveSessions(ctx)
	if err != nil {
		t.Fatalf("count active sessions: %v", err)
	}

	if count != 0 {
		t.Fatalf("expected no active sessions, got %d", count)
	}

	if manager.IsUnlocked() {
		t.Fatal("Vault must remain locked after failed login")
	}
}

func TestLoginRejectsUnknownUsername(t *testing.T) {
	ctx := context.Background()

	service, repo, manager := newInitializedSessionTestService(t)

	_, err := service.Login(ctx, LoginInput{
		Username: "unknown-user",
		Password: sessionTestPassword,
	})

	if !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("expected ErrInvalidCredentials, got %v", err)
	}

	count, err := repo.CountActiveSessions(ctx)
	if err != nil {
		t.Fatalf("count active sessions: %v", err)
	}

	if count != 0 {
		t.Fatalf("expected no active sessions, got %d", count)
	}

	if manager.IsUnlocked() {
		t.Fatal("Vault must remain locked after failed login")
	}
}

func TestLogoutLocksVaultWhenLastSession(t *testing.T) {
	ctx := context.Background()

	service, repo, manager := newInitializedSessionTestService(t)

	result, err := service.Login(ctx, LoginInput{
		Username: sessionTestUsername,
		Password: sessionTestPassword,
	})
	if err != nil {
		t.Fatalf("login: %v", err)
	}

	if !manager.IsUnlocked() {
		t.Fatal("Vault should be unlocked after login")
	}

	if err := service.Logout(ctx, result.Token); err != nil {
		t.Fatalf("logout: %v", err)
	}

	if manager.IsUnlocked() {
		t.Fatal("Vault should be locked after the last session logs out")
	}

	count, err := repo.CountActiveSessions(ctx)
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

	service, repo, manager := newInitializedSessionTestService(t)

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

	if !manager.IsUnlocked() {
		t.Fatal("Vault should remain unlocked while another session exists")
	}

	count, err := repo.CountActiveSessions(ctx)
	if err != nil {
		t.Fatalf("count active sessions: %v", err)
	}

	if count != 1 {
		t.Fatalf("expected 1 active session, got %d", count)
	}

	_, err = service.GetMe(ctx, second.Token)
	if err != nil {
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
	service1, repo, vault1 := newInitializedSessionTestService(t)

	login, err := service1.Login(ctx, LoginInput{
		Username: sessionTestUsername,
		Password: sessionTestPassword,
	})
	if err != nil {
		t.Fatalf("first server login: %v", err)
	}

	if !vault1.IsUnlocked() {
		t.Fatal("Vault should be unlocked on first server")
	}

	count, err := repo.CountActiveSessions(ctx)
	if err != nil {
		t.Fatalf("count sessions before restart: %v", err)
	}
	if count != 1 {
		t.Fatalf("expected 1 active session before restart, got %d", count)
	}

	// Simulate the old server process stopping.
	vault1.Lock()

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
	if vault2.IsUnlocked() {
		t.Fatal("Vault must be locked after server restart")
	}

	// All sessions from the previous server must be revoked.
	count, err = repo.CountActiveSessions(ctx)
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

	if !vault2.IsUnlocked() {
		t.Fatal("Vault should be unlocked after new login")
	}
}
