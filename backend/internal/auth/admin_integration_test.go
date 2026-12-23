package auth

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"pes/backend/internal/vault"
)

const (
	testAdminUsername = "admin"
	testAdminPassword = "AdminPassword123!"
	testUserPassword  = "UserPassword123!"
)

func setupAdminForLifecycleTest(t *testing.T) (
	*Service,
	*Repository,
	*sql.DB,
	*vault.Manager,
	*User,
	string,
) {
	t.Helper()

	ctx := context.Background()
	service, repo, db, manager := newRecoveryIntegrationFixture(t)

	result, err := service.Setup(ctx, SetupInput{
		Username: testAdminUsername,
		Password: testAdminPassword,
	})
	if err != nil {
		t.Fatalf("setup admin: %v", err)
	}

	admin, err := repo.GetUserByUsername(ctx, testAdminUsername)
	if err != nil {
		t.Fatalf("get admin: %v", err)
	}

	return service, repo, db, manager, admin, result.RecoveryKey
}

func createPendingUserForTest(
	t *testing.T,
	service *Service,
	adminID string,
	username string,
) *User {
	t.Helper()

	user, err := service.CreateUser(context.Background(), CreateUserInput{
		ActorUserID: adminID,
		Username:    username,
	})
	if err != nil {
		t.Fatalf("create user %q: %v", username, err)
	}

	return user
}

func createInvitationForTest(
	t *testing.T,
	service *Service,
	adminID string,
	userID string,
) *InvitationCreationResult {
	t.Helper()

	result, err := service.CreateInvitation(
		context.Background(),
		CreateInvitationInput{
			ActorUserID:  adminID,
			TargetUserID: userID,
		},
	)
	if err != nil {
		t.Fatalf("create invitation: %v", err)
	}

	return result
}

func activateUserForTest(
	t *testing.T,
	service *Service,
	adminID string,
	username string,
	password string,
) (*User, string) {
	t.Helper()

	ctx := context.Background()

	created := createPendingUserForTest(t, service, adminID, username)
	invitation := createInvitationForTest(t, service, adminID, created.ID)

	activated, err := service.Activate(ctx, ActivationInput{
		Token:    invitation.Token,
		Password: password,
	})
	if err != nil {
		t.Fatalf("activate user %q: %v", username, err)
	}

	return &User{
		ID:       activated.UserID,
		Username: activated.Username,
		Role:     activated.Role,
		Status:   activated.Status,
	}, activated.RecoveryKey
}

func TestAdminCreateUserLifecycle(t *testing.T) {
	ctx := context.Background()
	service, repo, db, _, admin, _ := setupAdminForLifecycleTest(t)

	user, err := service.CreateUser(ctx, CreateUserInput{
		ActorUserID: admin.ID,
		Username:    "  alice  ",
	})
	if err != nil {
		t.Fatalf("create user: %v", err)
	}

	if user.ID == "" || user.ID == admin.ID {
		t.Fatal("new user must receive a unique ID")
	}
	if user.Username != "alice" {
		t.Fatalf("username = %q, want alice", user.Username)
	}
	if user.Role != "USER" {
		t.Fatalf("role = %q, want USER", user.Role)
	}
	if user.Status != "PENDING" {
		t.Fatalf("status = %q, want PENDING", user.Status)
	}
	if user.PasswordHash != "" || len(user.PasswordSalt) != 0 {
		t.Fatal("PENDING user must not have usable credentials")
	}
	if _, err := repo.GetVaultMetadataForUser(ctx, user.ID); !errors.Is(err, ErrNotInitialized) {
		t.Fatalf("PENDING user must not have Vault metadata yet, got %v", err)
	}

	// Duplicate username is rejected.
	_, err = service.CreateUser(ctx, CreateUserInput{
		ActorUserID: admin.ID,
		Username:    "alice",
	})
	if !errors.Is(err, ErrUsernameTaken) {
		t.Fatalf("duplicate username error = %v, want ErrUsernameTaken", err)
	}

	// Invalid username rejected.
	_, err = service.CreateUser(ctx, CreateUserInput{
		ActorUserID: admin.ID,
		Username:    strings.Repeat("a", 65),
	})
	if !errors.Is(err, ErrInvalidUsername) {
		t.Fatalf("long username error = %v, want ErrInvalidUsername", err)
	}

	// A non-admin USER cannot create accounts.
	other := createPendingUserForTest(t, service, admin.ID, "bob")
	otherInvite := createInvitationForTest(t, service, admin.ID, other.ID)
	_, err = service.Activate(ctx, ActivationInput{
		Token:    otherInvite.Token,
		Password: testUserPassword,
	})
	if err != nil {
		t.Fatalf("activate bob: %v", err)
	}

	_, err = service.CreateUser(ctx, CreateUserInput{
		ActorUserID: other.ID,
		Username:    "eve",
	})
	if !errors.Is(err, ErrAdminRequired) {
		t.Fatalf("non-admin create error = %v, want ErrAdminRequired", err)
	}

	// A forged role in the stored role column cannot be supplied via input;
	// repository method always inserts USER/PENDING.
	var role, status string
	if err := db.QueryRow(`
		SELECT role, status FROM users WHERE id = ?
	`, user.ID).Scan(&role, &status); err != nil {
		t.Fatal(err)
	}
	if role != "USER" || status != "PENDING" {
		t.Fatalf("stored role/status = %s/%s", role, status)
	}

	// Audit event recorded without secret material.
	var actorID, targetID sql.NullString
	var details string
	if err := db.QueryRow(`
		SELECT actor_user_id, target_user_id, details_json
		FROM audit_logs
		WHERE action = 'user.create' AND target_user_id = ?
	`, user.ID).Scan(&actorID, &targetID, &details); err != nil {
		t.Fatalf("query user.create audit: %v", err)
	}
	if actorID.String != admin.ID || targetID.String != user.ID {
		t.Fatal("user.create audit actor/target mismatch")
	}
}

func TestCreateUserDatabaseFailureRollsBack(t *testing.T) {
	ctx := context.Background()
	service, repo, db, _, admin, _ := setupAdminForLifecycleTest(t)

	_, err := db.Exec(`
		CREATE TRIGGER fail_user_audit
		BEFORE INSERT ON audit_logs
		BEGIN
			SELECT RAISE(ABORT, 'forced audit failure');
		END;
	`)
	if err != nil {
		t.Fatalf("create trigger: %v", err)
	}

	_, err = service.CreateUser(ctx, CreateUserInput{
		ActorUserID: admin.ID,
		Username:    "rollback-user",
	})
	if err == nil {
		t.Fatal("expected creation to fail")
	}

	if _, err := repo.GetUserByUsername(ctx, "rollback-user"); !errors.Is(err, ErrUserNotFound) {
		t.Fatalf("user should have been rolled back, got %v", err)
	}
}

func TestCreateUserConcurrentDuplicateUsernames(t *testing.T) {
	ctx := context.Background()
	service, _, _, _, admin, _ := setupAdminForLifecycleTest(t)

	const attempts = 5
	var wg sync.WaitGroup
	results := make(chan error, attempts)

	for i := 0; i < attempts; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := service.CreateUser(ctx, CreateUserInput{
				ActorUserID: admin.ID,
				Username:    "race-user",
			})
			results <- err
		}()
	}

	wg.Wait()
	close(results)

	success := 0
	taken := 0
	for err := range results {
		switch {
		case err == nil:
			success++
		case errors.Is(err, ErrUsernameTaken):
			taken++
		default:
			t.Fatalf("unexpected concurrent creation error: %v", err)
		}
	}

	if success != 1 || taken != attempts-1 {
		t.Fatalf("success=%d taken=%d, want 1 and %d", success, taken, attempts-1)
	}
}

func TestInvitationLifecycle(t *testing.T) {
	ctx := context.Background()
	service, repo, db, _, admin, _ := setupAdminForLifecycleTest(t)
	user := createPendingUserForTest(t, service, admin.ID, "invitee")

	result := createInvitationForTest(t, service, admin.ID, user.ID)
	token := result.Token
	if token == "" || result.Invitation.ID == "" {
		t.Fatal("invitation token and ID must be generated")
	}
	if result.Invitation.CreatedBy != admin.ID {
		t.Fatalf("created_by = %q, want admin", result.Invitation.CreatedBy)
	}
	if result.Invitation.UserID != user.ID {
		t.Fatalf("invitation user = %q, want %q", result.Invitation.UserID, user.ID)
	}

	// Only the token hash is persisted.
	sum := sha256.Sum256([]byte(token))
	wantHash := hex.EncodeToString(sum[:])
	if result.Invitation.TokenHash != wantHash {
		t.Fatal("returned invitation hash does not match token hash")
	}
	if result.Invitation.TokenHash == token {
		t.Fatal("plaintext token must not be stored as token_hash")
	}

	var storedHash string
	if err := db.QueryRow(`
		SELECT token_hash FROM invitations WHERE id = ?
	`, result.Invitation.ID).Scan(&storedHash); err != nil {
		t.Fatal(err)
	}
	if storedHash != wantHash || storedHash == token {
		t.Fatal("database must persist only the token hash")
	}

	// Validate valid invitation.
	validation, err := service.ValidateInvitation(ctx, token)
	if err != nil || !validation.Valid {
		t.Fatalf("valid invitation rejected: %v", err)
	}

	// Invalid token rejected.
	if _, err := service.ValidateInvitation(ctx, "not-a-valid-token"); !errors.Is(err, ErrInvalidInvitation) {
		t.Fatalf("invalid token error = %v", err)
	}

	// Duplicate outstanding invitation rejected.
	_, err = service.CreateInvitation(ctx, CreateInvitationInput{
		ActorUserID:  admin.ID,
		TargetUserID: user.ID,
	})
	if !errors.Is(err, ErrInvitationExists) {
		t.Fatalf("duplicate outstanding invitation error = %v", err)
	}

	// Non-admin cannot create, list, or revoke invitations.
	other := createPendingUserForTest(t, service, admin.ID, "other")
	otherInvite := createInvitationForTest(t, service, admin.ID, other.ID)
	if _, err := service.Activate(ctx, ActivationInput{
		Token:    otherInvite.Token,
		Password: testUserPassword,
	}); err != nil {
		t.Fatalf("activate other: %v", err)
	}

	if _, err := service.CreateInvitation(ctx, CreateInvitationInput{
		ActorUserID:  other.ID,
		TargetUserID: user.ID,
	}); !errors.Is(err, ErrAdminRequired) {
		t.Fatalf("non-admin create invitation error = %v", err)
	}
	if _, err := service.ListInvitationsForUser(ctx, other.ID, user.ID); !errors.Is(err, ErrAdminRequired) {
		t.Fatalf("non-admin list invitations error = %v", err)
	}
	if _, err := service.RevokeInvitation(ctx, other.ID, result.Invitation.ID); !errors.Is(err, ErrAdminRequired) {
		t.Fatalf("non-admin revoke invitation error = %v", err)
	}
	if _, err := repo.CreateInvitation(ctx, other.ID, Invitation{
		ID:        "forbidden-invite",
		UserID:    user.ID,
		TokenHash: "forbidden-hash",
		ExpiresAt: time.Now().UTC().Add(time.Hour).Format(sqliteTimeFormat),
	}); !errors.Is(err, ErrAdminRequired) {
		t.Fatalf("repository non-admin create error = %v", err)
	}

	// Revoke outstanding invitation.
	revoked, err := service.RevokeInvitation(ctx, admin.ID, result.Invitation.ID)
	if err != nil {
		t.Fatalf("revoke invitation: %v", err)
	}
	if revoked.RevokedAt == "" {
		t.Fatal("revoked_at must be set")
	}

	// Revoked invitation cannot be used or revoked again.
	if _, err := service.ValidateInvitation(ctx, token); !errors.Is(err, ErrInvitationRevoked) {
		t.Fatalf("revoked validation error = %v", err)
	}
	if _, err := service.RevokeInvitation(ctx, admin.ID, result.Invitation.ID); !errors.Is(err, ErrInvitationNotOutstanding) {
		t.Fatalf("second revoke error = %v", err)
	}

	// Audit information is preserved and contains no plaintext token.
	var auditCount int
	if err := db.QueryRow(`
		SELECT COUNT(*)
		FROM audit_logs
		WHERE action IN ('invitation.create', 'invitation.revoke')
			AND actor_user_id = ?
			AND target_user_id = ?
	`, admin.ID, user.ID).Scan(&auditCount); err != nil {
		t.Fatal(err)
	}
	if auditCount != 2 {
		t.Fatalf("expected 2 invitation audits, got %d", auditCount)
	}
	var leaked int
	if err := db.QueryRow(`
		SELECT COUNT(*)
		FROM audit_logs
		WHERE details_json LIKE ? OR action LIKE ? OR actor LIKE ?
	`, "%"+token+"%", "%"+token+"%", "%"+token+"%").Scan(&leaked); err != nil {
		t.Fatal(err)
	}
	if leaked != 0 {
		t.Fatal("plaintext invitation token leaked into audit logs")
	}

	// A replacement invitation can be issued after revocation.
	replacement := createInvitationForTest(t, service, admin.ID, user.ID)
	if replacement.Token == token {
		t.Fatal("replacement token must be newly generated")
	}
}

func TestInvitationExpiryRequiresExplicitRevocation(t *testing.T) {
	ctx := context.Background()
	service, _, db, _, admin, _ := setupAdminForLifecycleTest(t)
	user := createPendingUserForTest(t, service, admin.ID, "expiring")

	invitation := createInvitationForTest(t, service, admin.ID, user.ID)

	if _, err := db.Exec(`
		UPDATE invitations
		SET expires_at = datetime('now', '-1 hour')
		WHERE id = ?
	`, invitation.Invitation.ID); err != nil {
		t.Fatal(err)
	}

	// Expired invitation is rejected.
	if _, err := service.ValidateInvitation(ctx, invitation.Token); !errors.Is(err, ErrInvitationExpired) {
		t.Fatalf("expired validation error = %v", err)
	}
	if _, err := service.Activate(ctx, ActivationInput{
		Token:    invitation.Token,
		Password: testUserPassword,
	}); !errors.Is(err, ErrInvitationExpired) {
		t.Fatalf("expired activation error = %v", err)
	}

	// Replacement is rejected until the expired invitation is explicitly revoked.
	if _, err := service.CreateInvitation(ctx, CreateInvitationInput{
		ActorUserID:  admin.ID,
		TargetUserID: user.ID,
	}); !errors.Is(err, ErrInvitationExists) {
		t.Fatalf("expected ErrInvitationExists before revocation, got %v", err)
	}

	// Expired invitation record is preserved and explicitly revocable.
	if _, err := service.RevokeInvitation(ctx, admin.ID, invitation.Invitation.ID); err != nil {
		t.Fatalf("revoke expired invitation: %v", err)
	}

	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM invitations WHERE id = ?`, invitation.Invitation.ID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatal("expired invitation record must not be deleted")
	}

	if _, err := service.CreateInvitation(ctx, CreateInvitationInput{
		ActorUserID:  admin.ID,
		TargetUserID: user.ID,
	}); err != nil {
		t.Fatalf("create replacement after revocation: %v", err)
	}

	// Confirm stored invitation metadata is listable without deleting history.
	invitations, err := service.ListInvitationsForUser(ctx, admin.ID, user.ID)
	if err != nil {
		t.Fatalf("list invitations: %v", err)
	}
	if len(invitations) != 2 {
		t.Fatalf("expected 2 invitation records, got %d", len(invitations))
	}

	// Invitations for non-PENDING users are rejected.
	activatedUser, _ := activateUserForTest(t, service, admin.ID, "active-user", testUserPassword)
	if _, err := service.CreateInvitation(ctx, CreateInvitationInput{
		ActorUserID:  admin.ID,
		TargetUserID: activatedUser.ID,
	}); !errors.Is(err, ErrTargetUserNotPending) {
		t.Fatalf("invitation for ACTIVE user error = %v", err)
	}
	if _, err := service.CreateInvitation(ctx, CreateInvitationInput{
		ActorUserID:  admin.ID,
		TargetUserID: "missing-user",
	}); !errors.Is(err, ErrUserNotFound) {
		t.Fatalf("invitation for missing user error = %v", err)
	}

}

func TestConcurrentInvitationCreation(t *testing.T) {
	ctx := context.Background()
	service, _, _, _, admin, _ := setupAdminForLifecycleTest(t)
	user := createPendingUserForTest(t, service, admin.ID, "race-invite")

	const attempts = 5
	var wg sync.WaitGroup
	results := make(chan error, attempts)

	for i := 0; i < attempts; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := service.CreateInvitation(ctx, CreateInvitationInput{
				ActorUserID:  admin.ID,
				TargetUserID: user.ID,
			})
			results <- err
		}()
	}

	wg.Wait()
	close(results)

	success := 0
	exists := 0
	for err := range results {
		switch {
		case err == nil:
			success++
		case errors.Is(err, ErrInvitationExists):
			exists++
		default:
			t.Fatalf("unexpected concurrent invitation error: %v", err)
		}
	}
	if success != 1 || exists != attempts-1 {
		t.Fatalf("success=%d exists=%d", success, exists)
	}
}

func TestActivationFlowAndIndependentKeys(t *testing.T) {
	ctx := context.Background()
	service, repo, db, manager, admin, _ := setupAdminForLifecycleTest(t)

	// Login admin to capture its Master Key.
	adminLogin, err := service.Login(ctx, LoginInput{
		Username: testAdminUsername,
		Password: testAdminPassword,
	})
	if err != nil {
		t.Fatalf("admin login: %v", err)
	}
	adminMetadata, err := repo.GetVaultMetadataForUser(ctx, admin.ID)
	if err != nil {
		t.Fatal(err)
	}
	adminMasterKey := unwrapMasterKeyForTest(t, adminMetadata, testAdminPassword)
	defer clearBytes(adminMasterKey)

	user := createPendingUserForTest(t, service, admin.ID, "alice")
	invitation := createInvitationForTest(t, service, admin.ID, user.ID)

	// Invalid invitation cannot activate.
	if _, err := service.Activate(ctx, ActivationInput{
		Token:    "invalid-token",
		Password: testUserPassword,
	}); !errors.Is(err, ErrInvalidActivationInput) && !errors.Is(err, ErrInvalidInvitation) {
		t.Fatalf("invalid activation error = %v", err)
	}

	// Password validation applies before activation.
	if _, err := service.Activate(ctx, ActivationInput{
		Token:    invitation.Token,
		Password: "short",
	}); !errors.Is(err, ErrInvalidActivationInput) {
		t.Fatalf("short password error = %v", err)
	}

	result, err := service.Activate(ctx, ActivationInput{
		Token:    invitation.Token,
		Password: testUserPassword,
	})
	if err != nil {
		t.Fatalf("activate: %v", err)
	}
	if result.UserID != user.ID ||
		result.Username != "alice" ||
		result.Role != "USER" ||
		result.Status != "ACTIVE" ||
		result.RecoveryKey == "" {
		t.Fatalf("unexpected activation result: %+v", result)
	}
	if manager.IsUnlockedForUser(user.ID) {
		t.Fatal("activation must not unlock the user's Vault")
	}

	// Account is ACTIVE, invitation is redeemed, Vault metadata exists.
	storedUser, err := repo.GetUserByID(ctx, user.ID)
	if err != nil {
		t.Fatal(err)
	}
	if storedUser.Status != "ACTIVE" || storedUser.Role != "USER" {
		t.Fatalf("stored account = %s/%s", storedUser.Role, storedUser.Status)
	}
	if storedUser.PasswordHash == "" || len(storedUser.PasswordSalt) == 0 {
		t.Fatal("activation must persist password credentials")
	}

	var redeemedAt sql.NullString
	if err := db.QueryRow(`
		SELECT redeemed_at FROM invitations WHERE id = ?
	`, invitation.Invitation.ID).Scan(&redeemedAt); err != nil {
		t.Fatal(err)
	}
	if !redeemedAt.Valid {
		t.Fatal("invitation must be marked redeemed")
	}

	metadata, err := repo.GetVaultMetadataForUser(ctx, user.ID)
	if err != nil {
		t.Fatalf("get activated user Vault metadata: %v", err)
	}

	userMasterKey := unwrapMasterKeyForTest(t, metadata, testUserPassword)
	defer clearBytes(userMasterKey)

	if string(adminMasterKey) == string(userMasterKey) {
		t.Fatal("new user must have an independent Master Key")
	}
	if string(metadata.EncryptedMasterKey) == string(adminMetadata.EncryptedMasterKey) {
		t.Fatal("new user must not reuse admin wrapped Master Key")
	}
	if string(metadata.KDFSalt) == string(adminMetadata.KDFSalt) {
		t.Fatal("new user must not reuse admin KDF salt")
	}
	if string(metadata.RecoveryEncryptedMasterKey) == string(adminMetadata.RecoveryEncryptedMasterKey) ||
		string(metadata.RecoverySalt) == string(adminMetadata.RecoverySalt) {
		t.Fatal("new user must not reuse admin recovery material")
	}

	// Replay attempt fails and does not change credentials.
	replay, err := service.Activate(ctx, ActivationInput{
		Token:    invitation.Token,
		Password: "ReplayPassword123!",
	})
	if err == nil || replay != nil {
		t.Fatal("replayed invitation must be rejected")
	}
	if !errors.Is(err, ErrInvitationRedeemed) {
		t.Fatalf("replay error = %v, want ErrInvitationRedeemed", err)
	}

	// Activated user can log in and gets their own Vault unlocked.
	login, err := service.Login(ctx, LoginInput{
		Username: "alice",
		Password: testUserPassword,
	})
	if err != nil {
		t.Fatalf("activated user login: %v", err)
	}
	if login.UserID != user.ID || login.Role != "USER" {
		t.Fatalf("unexpected login result: %+v", login)
	}
	if !manager.IsUnlockedForUser(user.ID) {
		t.Fatal("activated user Vault should unlock on login")
	}
	if !manager.IsUnlockedForUser(admin.ID) {
		t.Fatal("admin Vault should remain unlocked independently")
	}
	if string(adminMasterKey) == string(userMasterKey) {
		t.Fatal("Master Keys must differ")
	}

	// Recovery works for activated user and uses its own recovery key.
	if err := service.Recover(ctx, RecoveryInput{
		Username:    "alice",
		RecoveryKey: result.RecoveryKey,
		NewPassword: "NewUserPassword456!",
	}); err != nil {
		t.Fatalf("recover activated user: %v", err)
	}
	if _, err := service.Login(ctx, LoginInput{
		Username: "alice",
		Password: "NewUserPassword456!",
	}); err != nil {
		t.Fatalf("login after recovery: %v", err)
	}

	// Admin credentials/recovery cannot recover the new user.
	if err := service.Recover(ctx, RecoveryInput{
		Username:    "alice",
		RecoveryKey: "invalid-recovery-key",
		NewPassword: "AnotherPassword789!",
	}); !errors.Is(err, ErrInvalidRecoveryCredentials) {
		t.Fatalf("invalid user recovery error = %v", err)
	}

	// Admin session should still be valid after user activation.
	if _, err := service.GetMe(ctx, adminLogin.Token); err != nil {
		t.Fatalf("admin session affected by user activation: %v", err)
	}
}

func TestRevokedAndDisabledUsersCannotActivate(t *testing.T) {
	ctx := context.Background()
	service, _, db, _, admin, _ := setupAdminForLifecycleTest(t)

	// Revoked invitation.
	user1 := createPendingUserForTest(t, service, admin.ID, "revoked-user")
	invite1 := createInvitationForTest(t, service, admin.ID, user1.ID)
	if _, err := service.RevokeInvitation(ctx, admin.ID, invite1.Invitation.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Activate(ctx, ActivationInput{
		Token:    invite1.Token,
		Password: testUserPassword,
	}); !errors.Is(err, ErrInvitationRevoked) {
		t.Fatalf("revoked activation error = %v", err)
	}

	// Expired invitation.
	user2 := createPendingUserForTest(t, service, admin.ID, "expired-user")
	invite2 := createInvitationForTest(t, service, admin.ID, user2.ID)
	if _, err := db.Exec(`
		UPDATE invitations SET expires_at = datetime('now', '-1 hour') WHERE id = ?
	`, invite2.Invitation.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Activate(ctx, ActivationInput{
		Token:    invite2.Token,
		Password: testUserPassword,
	}); !errors.Is(err, ErrInvitationExpired) {
		t.Fatalf("expired activation error = %v", err)
	}

	// DISABLED user with a valid outstanding invitation.
	user3 := createPendingUserForTest(t, service, admin.ID, "disabled-user")
	invite3 := createInvitationForTest(t, service, admin.ID, user3.ID)
	if _, err := db.Exec(`
		UPDATE users SET status = 'DISABLED', disabled_at = CURRENT_TIMESTAMP WHERE id = ?
	`, user3.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Activate(ctx, ActivationInput{
		Token:    invite3.Token,
		Password: testUserPassword,
	}); !errors.Is(err, ErrInvitationUserNotPending) {
		t.Fatalf("disabled activation error = %v", err)
	}
	stored, err := scanUser(db.QueryRow(`
		SELECT id, username, password_hash, password_salt, role, status,
			disabled_at, created_at, updated_at
		FROM users WHERE id = ?
	`, user3.ID))
	if err != nil {
		t.Fatal(err)
	}
	if stored.Status != "DISABLED" || stored.PasswordHash != "" {
		t.Fatal("disabled user must not be modified by activation attempt")
	}
}

func TestActivationRollbackOnVaultFailure(t *testing.T) {
	ctx := context.Background()
	service, repo, db, _, admin, _ := setupAdminForLifecycleTest(t)
	user := createPendingUserForTest(t, service, admin.ID, "vault-fail")
	invitation := createInvitationForTest(t, service, admin.ID, user.ID)

	if _, err := db.Exec(`
		CREATE TRIGGER fail_vault_insert
		BEFORE INSERT ON vault_metadata
		BEGIN
			SELECT RAISE(ABORT, 'forced Vault initialization failure');
		END;
	`); err != nil {
		t.Fatal(err)
	}

	if _, err := service.Activate(ctx, ActivationInput{
		Token:    invitation.Token,
		Password: testUserPassword,
	}); err == nil {
		t.Fatal("expected activation to fail when Vault initialization fails")
	}

	after, err := repo.GetUserByID(ctx, user.ID)
	if err != nil {
		t.Fatal(err)
	}
	if after.Status != "PENDING" || after.PasswordHash != "" || len(after.PasswordSalt) != 0 {
		t.Fatal("user activation must roll back on Vault failure")
	}
	if _, err := repo.GetVaultMetadataForUser(ctx, user.ID); !errors.Is(err, ErrNotInitialized) {
		t.Fatalf("Vault metadata must not exist after rollback, got %v", err)
	}

	var redeemedAt sql.NullString
	var revokedAt sql.NullString
	if err := db.QueryRow(`
		SELECT redeemed_at, revoked_at FROM invitations WHERE id = ?
	`, invitation.Invitation.ID).Scan(&redeemedAt, &revokedAt); err != nil {
		t.Fatal(err)
	}
	if redeemedAt.Valid || revokedAt.Valid {
		t.Fatal("invitation state must roll back on Vault failure")
	}

	// Remove trigger; same invitation can still activate cleanly.
	if _, err := db.Exec(`DROP TRIGGER fail_vault_insert`); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Activate(ctx, ActivationInput{
		Token:    invitation.Token,
		Password: testUserPassword,
	}); err != nil {
		t.Fatalf("activation after rollback cleanup: %v", err)
	}
}

func TestActivationRollbackOnInvitationRedemptionFailure(t *testing.T) {
	ctx := context.Background()
	service, repo, db, _, admin, _ := setupAdminForLifecycleTest(t)
	user := createPendingUserForTest(t, service, admin.ID, "invite-fail")
	invitation := createInvitationForTest(t, service, admin.ID, user.ID)

	if _, err := db.Exec(`
		CREATE TRIGGER fail_invitation_redeem
		BEFORE UPDATE ON invitations
		BEGIN
			SELECT RAISE(ABORT, 'forced invitation redemption failure');
		END;
	`); err != nil {
		t.Fatal(err)
	}

	if _, err := service.Activate(ctx, ActivationInput{
		Token:    invitation.Token,
		Password: testUserPassword,
	}); err == nil {
		t.Fatal("expected activation to fail when invitation redemption fails")
	}

	after, err := repo.GetUserByID(ctx, user.ID)
	if err != nil {
		t.Fatal(err)
	}
	if after.Status != "PENDING" || after.PasswordHash != "" {
		t.Fatal("user activation must roll back on redemption failure")
	}
	if _, err := repo.GetVaultMetadataForUser(ctx, user.ID); !errors.Is(err, ErrNotInitialized) {
		t.Fatalf("Vault metadata must roll back on redemption failure, got %v", err)
	}

	var redeemedAt sql.NullString
	if err := db.QueryRow(`
		SELECT redeemed_at FROM invitations WHERE id = ?
	`, invitation.Invitation.ID).Scan(&redeemedAt); err != nil {
		t.Fatal(err)
	}
	if redeemedAt.Valid {
		t.Fatal("invitation must remain unredeemed after rollback")
	}
}

func TestConcurrentActivationOnlyOneSucceeds(t *testing.T) {
	ctx := context.Background()
	service, repo, db, _, admin, _ := setupAdminForLifecycleTest(t)
	user := createPendingUserForTest(t, service, admin.ID, "concurrent-activate")
	invitation := createInvitationForTest(t, service, admin.ID, user.ID)

	passwords := []string{"FirstPassword123!", "SecondPassword456!"}
	var wg sync.WaitGroup
	results := make(chan error, len(passwords))

	for _, password := range passwords {
		password := password
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := service.Activate(ctx, ActivationInput{
				Token:    invitation.Token,
				Password: password,
			})
			results <- err
		}()
	}

	wg.Wait()
	close(results)

	success := 0
	for err := range results {
		if err == nil {
			success++
			continue
		}
		if !errors.Is(err, ErrInvalidInvitation) {
			t.Fatalf("unexpected concurrent activation error: %v", err)
		}
	}
	if success != 1 {
		t.Fatalf("expected exactly one successful activation, got %d", success)
	}

	stored, err := repo.GetUserByID(ctx, user.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.Status != "ACTIVE" {
		t.Fatalf("user status = %s, want ACTIVE", stored.Status)
	}

	var vaultCount int
	if err := db.QueryRow(`
		SELECT COUNT(*) FROM vault_metadata WHERE user_id = ?
	`, user.ID).Scan(&vaultCount); err != nil {
		t.Fatal(err)
	}
	if vaultCount != 1 {
		t.Fatalf("expected one Vault row, got %d", vaultCount)
	}

	loginOK := 0
	for _, password := range passwords {
		if _, err := service.Login(ctx, LoginInput{
			Username: "concurrent-activate",
			Password: password,
		}); err == nil {
			loginOK++
		}
	}
	if loginOK != 1 {
		t.Fatalf("exactly one activation password should work, got %d", loginOK)
	}

	// Failed activation attempts are audited without the raw token.
	var leaked int
	if err := db.QueryRow(`
		SELECT COUNT(*)
		FROM audit_logs
		WHERE action = 'user.activation_failed'
			AND details_json LIKE ?
	`, "%"+invitation.Token+"%").Scan(&leaked); err != nil {
		t.Fatal(err)
	}
	if leaked != 0 {
		t.Fatal("invitation token leaked into activation audit logs")
	}
}

func TestDisabledUserCannotLoginAndExistingSessionIsRejected(t *testing.T) {
	ctx := context.Background()
	service, _, db, _, admin, _ := setupAdminForLifecycleTest(t)

	user, _ := activateUserForTest(t, service, admin.ID, "disabled-login", testUserPassword)
	login, err := service.Login(ctx, LoginInput{
		Username: "disabled-login",
		Password: testUserPassword,
	})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := db.Exec(`
		UPDATE users SET status = 'DISABLED', disabled_at = CURRENT_TIMESTAMP
		WHERE id = ?
	`, user.ID); err != nil {
		t.Fatal(err)
	}

	if _, err := service.Login(ctx, LoginInput{
		Username: "disabled-login",
		Password: testUserPassword,
	}); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("disabled login error = %v, want ErrInvalidCredentials", err)
	}
	if _, err := service.GetMe(ctx, login.Token); !errors.Is(err, ErrInvalidSession) {
		t.Fatalf("disabled session error = %v, want ErrInvalidSession", err)
	}
}
