package auth

import (
	"bytes"
	"context"
	"errors"
	"testing"
)

func TestMultiUserIsolation_VaultsSessionsAndRecovery(t *testing.T) {
	ctx := context.Background()
	service, repo, _, manager, admin, adminRecoveryKey := setupAdminForLifecycleTest(t)

	// Admin logs in.
	adminLogin, err := service.Login(ctx, LoginInput{
		Username: testAdminUsername,
		Password: testAdminPassword,
	})
	if err != nil {
		t.Fatalf("admin login: %v", err)
	}

	// Create and activate a second USER.
	userB, userBRecoveryKey := activateUserForTest(
		t,
		service,
		admin.ID,
		"userb",
		"UserBPassword123!",
	)

	loginB, err := service.Login(ctx, LoginInput{
		Username: "userb",
		Password: "UserBPassword123!",
	})
	if err != nil {
		t.Fatalf("user B login: %v", err)
	}

	if !manager.IsUnlockedForUser(admin.ID) ||
		!manager.IsUnlockedForUser(userB.ID) {
		t.Fatal("both users should have independently unlocked Vaults")
	}

	keyAdmin, err := manager.MasterKeyForUser(admin.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer clearBytes(keyAdmin)

	keyB, err := manager.MasterKeyForUser(userB.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer clearBytes(keyB)

	if bytes.Equal(keyAdmin, keyB) {
		t.Fatal("users must not share Master Keys")
	}

	// Logging out User A must not affect User B's session or Vault.
	if err := service.Logout(ctx, adminLogin.Token); err != nil {
		t.Fatalf("admin logout: %v", err)
	}

	if _, err := service.GetMe(ctx, adminLogin.Token); !errors.Is(err, ErrInvalidSession) {
		t.Fatalf("admin session should be revoked, got %v", err)
	}
	if _, err := service.GetMe(ctx, loginB.Token); err != nil {
		t.Fatalf("user B session must remain valid: %v", err)
	}
	if manager.IsUnlockedForUser(admin.ID) {
		t.Fatal("admin Vault should lock after last session logs out")
	}
	if !manager.IsUnlockedForUser(userB.ID) {
		t.Fatal("user B Vault must remain unlocked after admin logout")
	}

	// Login admin again, then recover admin. User B must be unaffected.
	adminLogin2, err := service.Login(ctx, LoginInput{
		Username: testAdminUsername,
		Password: testAdminPassword,
	})
	if err != nil {
		t.Fatalf("admin second login: %v", err)
	}

	beforeB, err := repo.GetVaultMetadataForUser(ctx, userB.ID)
	if err != nil {
		t.Fatal(err)
	}
	beforeBEncrypted := append([]byte(nil), beforeB.EncryptedMasterKey...)
	beforeBNonce := append([]byte(nil), beforeB.MasterKeyNonce...)
	beforeBKDFSalt := append([]byte(nil), beforeB.KDFSalt...)
	beforeBRecovery := append([]byte(nil), beforeB.RecoveryEncryptedMasterKey...)

	keyBBeforeRecovery, err := manager.MasterKeyForUser(userB.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer clearBytes(keyBBeforeRecovery)

	if err := service.Recover(ctx, RecoveryInput{
		Username:    testAdminUsername,
		RecoveryKey: adminRecoveryKey,
		NewPassword: "AdminRecovered123!",
	}); err != nil {
		t.Fatalf("recover admin: %v", err)
	}

	// Admin's own session revoked and Vault locked.
	if _, err := service.GetMe(ctx, adminLogin2.Token); !errors.Is(err, ErrInvalidSession) {
		t.Fatalf("admin session should be revoked after recovery, got %v", err)
	}
	if manager.IsUnlockedForUser(admin.ID) {
		t.Fatal("admin Vault should be locked after admin recovery")
	}

	// User B's session, Vault, Master Key, and metadata remain unchanged.
	if _, err := service.GetMe(ctx, loginB.Token); err != nil {
		t.Fatalf("user B session must survive admin recovery: %v", err)
	}
	if !manager.IsUnlockedForUser(userB.ID) {
		t.Fatal("user B Vault must remain unlocked after admin recovery")
	}
	keyBAfterRecovery, err := manager.MasterKeyForUser(userB.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer clearBytes(keyBAfterRecovery)
	if !bytes.Equal(keyBBeforeRecovery, keyBAfterRecovery) {
		t.Fatal("user B Master Key changed after admin recovery")
	}

	afterB, err := repo.GetVaultMetadataForUser(ctx, userB.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(beforeBEncrypted, afterB.EncryptedMasterKey) ||
		!bytes.Equal(beforeBNonce, afterB.MasterKeyNonce) ||
		!bytes.Equal(beforeBKDFSalt, afterB.KDFSalt) ||
		!bytes.Equal(beforeBRecovery, afterB.RecoveryEncryptedMasterKey) {
		t.Fatal("user B Vault metadata changed after admin recovery")
	}

	// User A's recovery key cannot be used for User B.
	if err := service.Recover(ctx, RecoveryInput{
		Username:    "userb",
		RecoveryKey: adminRecoveryKey,
		NewPassword: "ShouldNotWork123!",
	}); !errors.Is(err, ErrInvalidRecoveryCredentials) {
		t.Fatalf("cross-user recovery key error = %v", err)
	}

	// Recovering User B does not affect admin.
	adminLogin3, err := service.Login(ctx, LoginInput{
		Username: testAdminUsername,
		Password: "AdminRecovered123!",
	})
	if err != nil {
		t.Fatalf("admin login after recovery: %v", err)
	}
	if err := service.Recover(ctx, RecoveryInput{
		Username:    "userb",
		RecoveryKey: userBRecoveryKey,
		NewPassword: "UserBRecovered123!",
	}); err != nil {
		t.Fatalf("recover user B: %v", err)
	}
	if _, err := service.GetMe(ctx, adminLogin3.Token); err != nil {
		t.Fatalf("admin session affected by user B recovery: %v", err)
	}
	if !manager.IsUnlockedForUser(admin.ID) {
		t.Fatal("admin Vault should remain unlocked after user B recovery")
	}
	if manager.IsUnlockedForUser(userB.ID) {
		t.Fatal("user B Vault should be locked after user B recovery")
	}
}

func TestUserCannotOpenAnotherUsersVault(t *testing.T) {
	ctx := context.Background()
	service, _, _, manager, admin, _ := setupAdminForLifecycleTest(t)

	userB, _ := activateUserForTest(t, service, admin.ID, "vaultb", "UserBPassword123!")

	// Only admin has logged in; User B's Vault must remain locked.
	if _, err := manager.MasterKeyForUser(userB.ID); err == nil {
		t.Fatal("unlocked admin Vault must not expose user B's Master Key")
	}
	if manager.IsUnlockedForUser(userB.ID) {
		t.Fatal("user B Vault should be locked before its own login")
	}

	if _, err := service.Login(ctx, LoginInput{
		Username: testAdminUsername,
		Password: testAdminPassword,
	}); err != nil {
		t.Fatal(err)
	}

	if _, err := service.Login(ctx, LoginInput{
		Username: "vaultb",
		Password: "UserBPassword123!",
	}); err != nil {
		t.Fatal(err)
	}

	keyAdmin, err := manager.MasterKeyForUser(admin.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer clearBytes(keyAdmin)
	keyB, err := manager.MasterKeyForUser(userB.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer clearBytes(keyB)
	if bytes.Equal(keyAdmin, keyB) {
		t.Fatal("separate users must have separate Master Keys")
	}
}
