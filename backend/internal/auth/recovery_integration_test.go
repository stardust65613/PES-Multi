package auth

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"
	"time"

	pescrypto "pes/backend/internal/crypto"
	"pes/backend/internal/database"
	"pes/backend/internal/vault"
)

func newRecoveryIntegrationFixture(t *testing.T) (
	*Service,
	*Repository,
	*sql.DB,
	*vault.Manager,
) {
	t.Helper()

	ctx := context.Background()

	db, err := database.Open(filepath.Join(t.TempDir(), "pes-test.db"))
	if err != nil {
		t.Fatalf("open test database: %v", err)
	}

	t.Cleanup(func() {
		_ = db.Close()
	})

	if err := database.Migrate(ctx, db); err != nil {
		t.Fatalf("run migrations: %v", err)
	}

	repo := NewRepository(db)

	vaultManager, err := vault.NewManager(15 * time.Minute)
	if err != nil {
		t.Fatalf("create Vault manager: %v", err)
	}

	service := NewService(repo, vaultManager)

	return service, repo, db, vaultManager
}

func unwrapMasterKeyForTest(
	t *testing.T,
	metadata *VaultMetadata,
	password string,
) []byte {
	t.Helper()

	params := pescrypto.Argon2Params{
		Memory:      metadata.KDFMemory,
		Iterations:  metadata.KDFIterations,
		Parallelism: metadata.KDFParallelism,
		KeyLength:   pescrypto.KeySize,
	}

	kek, err := pescrypto.DeriveKEK(
		[]byte(password),
		metadata.KDFSalt,
		params,
	)
	if err != nil {
		t.Fatalf("derive KEK: %v", err)
	}
	defer clearBytes(kek)

	masterKey, err := pescrypto.UnwrapMasterKey(
		metadata.EncryptedMasterKey,
		metadata.MasterKeyNonce,
		kek,
	)
	if err != nil {
		t.Fatalf("unwrap Master Key: %v", err)
	}

	return masterKey
}

func TestRecoveryIntegration(t *testing.T) {
	ctx := context.Background()

	service, repo, _, vaultManager := newRecoveryIntegrationFixture(t)

	const (
		username    = "admin"
		oldPassword = "OldPassword123!"
		newPassword = "NewPassword456!"
	)

	// 1. Initialize a real Vault and administrator.
	setupResult, err := service.Setup(ctx, SetupInput{
		Username: username,
		Password: oldPassword,
	})
	if err != nil {
		t.Fatalf("setup: %v", err)
	}

	if setupResult.RecoveryKey == "" {
		t.Fatal("setup returned an empty Recovery Key")
	}

	user, err := repo.GetUserByUsername(ctx, username)
	if err != nil {
		t.Fatalf("get initialized user: %v", err)
	}

	userID := user.ID

	// 2. Login twice to create two independent sessions.
	login1, err := service.Login(ctx, LoginInput{
		Username: username,
		Password: oldPassword,
	})
	if err != nil {
		t.Fatalf("first login: %v", err)
	}

	login2, err := service.Login(ctx, LoginInput{
		Username: username,
		Password: oldPassword,
	})
	if err != nil {
		t.Fatalf("second login: %v", err)
	}

	if !vaultManager.IsUnlockedForUser(userID) {
		t.Fatal("user Vault should be unlocked after login")
	}

	// 3. Capture the original Master Key and recovery metadata.
	before, err := repo.GetVaultMetadataForUser(ctx, userID)
	if err != nil {
		t.Fatalf("get original metadata: %v", err)
	}

	originalMasterKey := unwrapMasterKeyForTest(t, before, oldPassword)
	defer clearBytes(originalMasterKey)

	originalRecoveryCiphertext := append(
		[]byte(nil),
		before.RecoveryEncryptedMasterKey...,
	)
	originalRecoveryNonce := append(
		[]byte(nil),
		before.RecoveryNonce...,
	)
	originalRecoverySalt := append(
		[]byte(nil),
		before.RecoverySalt...,
	)

	// 4. An invalid Recovery Key must not modify credentials or sessions.
	err = service.Recover(ctx, RecoveryInput{
		Username:    username,
		RecoveryKey: "invalid-recovery-key",
		NewPassword: newPassword,
	})
	if !errors.Is(err, ErrInvalidRecoveryCredentials) {
		t.Fatalf("expected invalid recovery credentials, got: %v", err)
	}

	if _, err := service.GetMe(ctx, login1.Token); err != nil {
		t.Fatalf("first session should remain active after failed recovery: %v", err)
	}

	if !vaultManager.IsUnlockedForUser(userID) {
		t.Fatal("user Vault should remain unlocked after failed recovery")
	}

	// 5. Recover using the valid Recovery Key.
	err = service.Recover(ctx, RecoveryInput{
		Username:    username,
		RecoveryKey: setupResult.RecoveryKey,
		NewPassword: newPassword,
	})
	if err != nil {
		t.Fatalf("recover Vault: %v", err)
	}

	// 6. Recovery must lock this user's Vault.
	if vaultManager.IsUnlockedForUser(userID) {
		t.Fatal("user Vault should be locked after successful recovery")
	}

	// 7. Every previous session must be revoked.
	for name, token := range map[string]string{
		"first":  login1.Token,
		"second": login2.Token,
	} {
		_, err := service.GetMe(ctx, token)
		if !errors.Is(err, ErrInvalidSession) {
			t.Errorf("%s session should be revoked, got: %v", name, err)
		}
	}

	activeSessions, err := repo.CountActiveSessionsForUser(ctx, userID)
	if err != nil {
		t.Fatalf("count active sessions: %v", err)
	}
	if activeSessions != 0 {
		t.Fatalf("expected 0 active sessions, got %d", activeSessions)
	}

	// 8. The old password must no longer work.
	_, err = service.Login(ctx, LoginInput{
		Username: username,
		Password: oldPassword,
	})
	if !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("expected old password to be rejected, got: %v", err)
	}

	// 9. The new password must work.
	newLogin, err := service.Login(ctx, LoginInput{
		Username: username,
		Password: newPassword,
	})
	if err != nil {
		t.Fatalf("login with new password: %v", err)
	}

	if !vaultManager.IsUnlockedForUser(userID) {
		t.Fatal("user Vault should be unlocked after new login")
	}

	// 10. The Master Key must remain exactly the same.
	after, err := repo.GetVaultMetadataForUser(ctx, userID)
	if err != nil {
		t.Fatalf("get recovered metadata: %v", err)
	}

	recoveredMasterKey := unwrapMasterKeyForTest(t, after, newPassword)
	defer clearBytes(recoveredMasterKey)

	if !bytes.Equal(originalMasterKey, recoveredMasterKey) {
		t.Fatal("Master Key changed during recovery")
	}

	// 11. Recovery metadata must remain unchanged.
	if !bytes.Equal(originalRecoveryCiphertext, after.RecoveryEncryptedMasterKey) {
		t.Error("Recovery ciphertext unexpectedly changed")
	}
	if !bytes.Equal(originalRecoveryNonce, after.RecoveryNonce) {
		t.Error("Recovery nonce unexpectedly changed")
	}
	if !bytes.Equal(originalRecoverySalt, after.RecoverySalt) {
		t.Error("Recovery salt unexpectedly changed")
	}

	if before.RecoveryKDFMemory != after.RecoveryKDFMemory ||
		before.RecoveryKDFIterations != after.RecoveryKDFIterations ||
		before.RecoveryKDFParallelism != after.RecoveryKDFParallelism {
		t.Error("Recovery KDF parameters unexpectedly changed")
	}

	// 12. The newly created session must be active.
	if _, err := service.GetMe(ctx, newLogin.Token); err != nil {
		t.Errorf("new session should be active: %v", err)
	}
}

func prepareRecoveryTransactionTest(t *testing.T) (
	*Repository,
	*sql.DB,
	*User,
	*VaultMetadata,
) {
	t.Helper()

	ctx := context.Background()
	service, repo, db, _ := newRecoveryIntegrationFixture(t)

	_, err := service.Setup(ctx, SetupInput{
		Username: "admin",
		Password: "OldPassword123!",
	})
	if err != nil {
		t.Fatalf("setup: %v", err)
	}

	_, err = service.Login(ctx, LoginInput{
		Username: "admin",
		Password: "OldPassword123!",
	})
	if err != nil {
		t.Fatalf("login: %v", err)
	}

	user, err := repo.GetUserByUsername(ctx, "admin")
	if err != nil {
		t.Fatalf("get user: %v", err)
	}

	metadata, err := repo.GetVaultMetadataForUser(ctx, user.ID)
	if err != nil {
		t.Fatalf("get metadata: %v", err)
	}

	return repo, db, user, metadata
}

func assertRecoveryTransactionRolledBack(
	t *testing.T,
	repo *Repository,
	beforeUser *User,
	beforeMetadata *VaultMetadata,
) {
	t.Helper()

	ctx := context.Background()

	afterUser, err := repo.GetUserByID(ctx, beforeUser.ID)
	if err != nil {
		t.Fatalf("get user after rollback: %v", err)
	}

	if afterUser.PasswordHash != beforeUser.PasswordHash {
		t.Error("password hash changed despite transaction rollback")
	}

	if !bytes.Equal(afterUser.PasswordSalt, beforeUser.PasswordSalt) {
		t.Error("password salt changed despite transaction rollback")
	}

	afterMetadata, err := repo.GetVaultMetadataForUser(ctx, beforeUser.ID)
	if err != nil {
		t.Fatalf("get metadata after rollback: %v", err)
	}

	if !bytes.Equal(
		afterMetadata.EncryptedMasterKey,
		beforeMetadata.EncryptedMasterKey,
	) {
		t.Error("encrypted Master Key changed despite transaction rollback")
	}

	if !bytes.Equal(
		afterMetadata.MasterKeyNonce,
		beforeMetadata.MasterKeyNonce,
	) {
		t.Error("Master Key nonce changed despite transaction rollback")
	}

	if !bytes.Equal(afterMetadata.KDFSalt, beforeMetadata.KDFSalt) {
		t.Error("KDF salt changed despite transaction rollback")
	}

	activeSessions, err := repo.CountActiveSessionsForUser(ctx, beforeUser.ID)
	if err != nil {
		t.Fatalf("count active sessions: %v", err)
	}

	if activeSessions != 1 {
		t.Errorf("expected 1 active session after rollback, got %d", activeSessions)
	}
}

func TestUpdateCredentialsAfterRecoveryRollbackOnVaultUpdateFailure(t *testing.T) {
	repo, db, user, metadata := prepareRecoveryTransactionTest(t)

	// Force the Vault metadata UPDATE to fail.
	_, err := db.Exec(`
		CREATE TRIGGER fail_vault_update
		BEFORE UPDATE ON vault_metadata
		BEGIN
			SELECT RAISE(ABORT, 'forced Vault update failure');
		END;
	`)
	if err != nil {
		t.Fatalf("create test trigger: %v", err)
	}

	err = repo.UpdateCredentialsAfterRecovery(
		context.Background(),
		user.ID,
		"new-password-hash",
		[]byte("new-password-salt"),
		VaultMetadata{
			EncryptedMasterKey: []byte("new-ciphertext"),
			MasterKeyNonce:     []byte("new-nonce"),
			KDFAlgorithm:       "argon2id",
			KDFSalt:            []byte("new-kdf-salt"),
			KDFMemory:          65536,
			KDFIterations:      3,
			KDFParallelism:     4,
		},
	)

	if err == nil {
		t.Fatal("expected Vault metadata update to fail")
	}

	assertRecoveryTransactionRolledBack(t, repo, user, metadata)
}

func TestUpdateCredentialsAfterRecoveryRollbackOnSessionRevokeFailure(t *testing.T) {
	repo, db, user, metadata := prepareRecoveryTransactionTest(t)

	// Allow password and Vault updates, but force session revocation to fail.
	_, err := db.Exec(`
		CREATE TRIGGER fail_session_revoke
		BEFORE UPDATE ON sessions
		BEGIN
			SELECT RAISE(ABORT, 'forced session revoke failure');
		END;
	`)
	if err != nil {
		t.Fatalf("create test trigger: %v", err)
	}

	err = repo.UpdateCredentialsAfterRecovery(
		context.Background(),
		user.ID,
		"new-password-hash",
		[]byte("new-password-salt"),
		VaultMetadata{
			EncryptedMasterKey: []byte("new-ciphertext"),
			MasterKeyNonce:     []byte("new-nonce"),
			KDFAlgorithm:       "argon2id",
			KDFSalt:            []byte("new-kdf-salt"),
			KDFMemory:          65536,
			KDFIterations:      3,
			KDFParallelism:     4,
		},
	)

	if err == nil {
		t.Fatal("expected session revocation to fail")
	}

	assertRecoveryTransactionRolledBack(t, repo, user, metadata)
}
