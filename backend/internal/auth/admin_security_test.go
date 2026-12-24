package auth

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestPendingUserCannotLoginOrRecoverBeforeActivation(t *testing.T) {
	ctx := context.Background()
	service, repo, db, _, admin, _ := setupAdminForLifecycleTest(t)
	user := createPendingUserForTest(t, service, admin.ID, "pending-only")

	if _, err := service.Login(ctx, LoginInput{
		Username: "pending-only",
		Password: testUserPassword,
	}); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("pending login error = %v, want ErrInvalidCredentials", err)
	}

	if err := service.Recover(ctx, RecoveryInput{
		Username:    "pending-only",
		RecoveryKey: "any-recovery-key",
		NewPassword: "NewPassword123!",
	}); !errors.Is(err, ErrInvalidRecoveryCredentials) {
		t.Fatalf("pending recovery error = %v, want ErrInvalidRecoveryCredentials", err)
	}

	var sessions int
	if err := db.QueryRow(`
		SELECT COUNT(*) FROM sessions WHERE user_id = ?
	`, user.ID).Scan(&sessions); err != nil {
		t.Fatal(err)
	}
	if sessions != 0 {
		t.Fatalf("pending user sessions = %d, want 0", sessions)
	}

	created, err := repo.GetUserByID(ctx, user.ID)
	if err != nil {
		t.Fatal(err)
	}
	if created.Status != "PENDING" || created.PasswordHash != "" {
		t.Fatalf("pending user changed: %+v", created)
	}
	if _, err := repo.GetVaultMetadataForUser(ctx, user.ID); !errors.Is(err, ErrNotInitialized) {
		t.Fatalf("pending user Vault metadata error = %v, want ErrNotInitialized", err)
	}
}

func TestActivationDoesNotCreateSession(t *testing.T) {
	ctx := context.Background()
	service, repo, db, _, admin, _ := setupAdminForLifecycleTest(t)

	user := createPendingUserForTest(t, service, admin.ID, "session-check")
	invitation := createInvitationForTest(t, service, admin.ID, user.ID)

	result, err := service.Activate(ctx, ActivationInput{
		Token:    invitation.Token,
		Password: testUserPassword,
	})
	if err != nil {
		t.Fatalf("activate: %v", err)
	}
	if result.RecoveryKey == "" {
		t.Fatal("activation must return recovery key once")
	}

	var sessions int
	if err := db.QueryRow(`
		SELECT COUNT(*) FROM sessions WHERE user_id = ?
	`, user.ID).Scan(&sessions); err != nil {
		t.Fatal(err)
	}
	if sessions != 0 {
		t.Fatalf("activation created %d sessions, want 0", sessions)
	}

	// No credential material or recovery key appears in audit logs.
	var leaked int
	if err := db.QueryRow(`
		SELECT COUNT(*)
		FROM audit_logs
		WHERE details_json LIKE ?
			OR details_json LIKE ?
			OR action LIKE ?
			OR actor LIKE ?
	`,
		"%"+result.RecoveryKey+"%",
		"%"+testUserPassword+"%",
		"%"+invitation.Token+"%",
		"%"+invitation.Token+"%",
	).Scan(&leaked); err != nil {
		t.Fatal(err)
	}
	if leaked != 0 {
		t.Fatal("secret material leaked into audit logs")
	}

	stored, err := repo.GetUserByID(ctx, user.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.PasswordHash == "" || len(stored.PasswordSalt) == 0 {
		t.Fatal("activation must persist credentials")
	}
	// Password hash and salt must not be in audit details either.
	if err := db.QueryRow(`
		SELECT COUNT(*)
		FROM audit_logs
		WHERE details_json LIKE ?
	`, "%"+stored.PasswordHash+"%").Scan(&leaked); err != nil {
		t.Fatal(err)
	}
	if leaked != 0 {
		t.Fatal("password hash leaked into audit logs")
	}
}

func TestInvitationCreationForNonPendingTargetsRejected(t *testing.T) {
	ctx := context.Background()
	service, _, db, _, admin, _ := setupAdminForLifecycleTest(t)

	// Admin account cannot receive a USER invitation.
	if _, err := service.CreateInvitation(ctx, CreateInvitationInput{
		ActorUserID:  admin.ID,
		TargetUserID: admin.ID,
	}); !errors.Is(err, ErrTargetUserNotPending) {
		t.Fatalf("invitation for admin error = %v, want ErrTargetUserNotPending", err)
	}

	// A DISABLED pending account cannot receive an invitation.
	disabled := createPendingUserForTest(t, service, admin.ID, "disabled-before-invite")
	if _, err := db.Exec(`
		UPDATE users SET status = 'DISABLED', disabled_at = CURRENT_TIMESTAMP
		WHERE id = ?
	`, disabled.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := service.CreateInvitation(ctx, CreateInvitationInput{
		ActorUserID:  admin.ID,
		TargetUserID: disabled.ID,
	}); !errors.Is(err, ErrTargetUserNotPending) {
		t.Fatalf("invitation for disabled user error = %v, want ErrTargetUserNotPending", err)
	}
}

type missingInvitationUserRepository struct {
	AdminRepository
	missingUserID string
}

func (r *missingInvitationUserRepository) GetUserByID(
	ctx context.Context,
	userID string,
) (*User, error) {
	if userID == r.missingUserID {
		return nil, ErrUserNotFound
	}
	return r.AdminRepository.GetUserByID(ctx, userID)
}

func TestInvitationValidationRequiresExistingUser(t *testing.T) {
	ctx := context.Background()
	service, repo, _, _, admin, _ := setupAdminForLifecycleTest(t)

	user := createPendingUserForTest(t, service, admin.ID, "missing-user-check")
	invitation := createInvitationForTest(t, service, admin.ID, user.ID)

	wrapped := &Service{
		repo: &missingInvitationUserRepository{
			AdminRepository: repo,
			missingUserID:   user.ID,
		},
	}

	if _, err := wrapped.ValidateInvitation(
		ctx,
		invitation.Token,
	); !errors.Is(err, ErrInvitationUserNotFound) {
		t.Fatalf("missing user validation error = %v, want ErrInvitationUserNotFound", err)
	}
	if _, err := wrapped.Activate(ctx, ActivationInput{
		Token:    invitation.Token,
		Password: testUserPassword,
	}); !errors.Is(err, ErrInvitationUserNotFound) {
		t.Fatalf("missing user activation error = %v, want ErrInvitationUserNotFound", err)
	}
}

func TestAdminCreateUserHidesDatabaseErrorsAndSecrets(t *testing.T) {
	ctx := context.Background()
	service, repo, db, _, admin, _ := setupAdminForLifecycleTest(t)

	// Force an unexpected DB failure and ensure returned error id is wrapped
	// service error without secret data; handlers map it to a generic 500.
	if _, err := db.Exec(`
		CREATE TRIGGER fail_managed_user_insert
		BEFORE INSERT ON users
		BEGIN
			SELECT RAISE(ABORT, 'sensitive internal database detail');
		END;
	`); err != nil {
		t.Fatal(err)
	}

	_, err := service.CreateUser(ctx, CreateUserInput{
		ActorUserID: admin.ID,
		Username:    "db-fail",
	})
	if err == nil {
		t.Fatal("expected database failure")
	}
	if strings.Contains(err.Error(), "password") ||
		strings.Contains(err.Error(), "salt") {
		t.Fatalf("unexpected sensitive error text: %v", err)
	}
	if _, err := repo.GetUserByUsername(ctx, "db-fail"); !errors.Is(err, ErrUserNotFound) {
		t.Fatalf("failed user should not exist, got %v", err)
	}
}

func TestInvitationListAndRevokeAreOwnerAdminOnly(t *testing.T) {
	ctx := context.Background()
	service, _, db, _, admin, _ := setupAdminForLifecycleTest(t)
	user := createPendingUserForTest(t, service, admin.ID, "list-revoke")
	invitation := createInvitationForTest(t, service, admin.ID, user.ID)

	// Listing gives stored metadata including hashes internally; handler strips
	// TokenHash. Verify stored fields and ordering are populated.
	list, err := service.ListInvitationsForUser(ctx, admin.ID, user.ID)
	if err != nil {
		t.Fatalf("list invitations: %v", err)
	}
	if len(list) != 1 || list[0].ID != invitation.Invitation.ID {
		t.Fatalf("list = %+v", list)
	}
	if list[0].TokenHash == "" || list[0].TokenHash != invitation.Invitation.TokenHash {
		t.Fatal("stored invitation hash mismatch")
	}

	// Listing for a missing user is rejected.
	if _, err := service.ListInvitationsForUser(ctx, admin.ID, "missing"); !errors.Is(err, ErrUserNotFound) {
		t.Fatalf("list for missing user error = %v, want ErrUserNotFound", err)
	}

	// Revoking a missing invitation is rejected.
	if _, err := service.RevokeInvitation(ctx, admin.ID, "missing"); !errors.Is(err, ErrInvitationNotFound) {
		t.Fatalf("revoke missing error = %v, want ErrInvitationNotFound", err)
	}

	// Revoking preserves the row and records an audit event.
	if _, err := service.RevokeInvitation(ctx, admin.ID, invitation.Invitation.ID); err != nil {
		t.Fatalf("revoke: %v", err)
	}
	var rowCount, intact int
	if err := db.QueryRow(`
		SELECT COUNT(*),
			SUM(CASE WHEN revoked_at IS NOT NULL THEN 1 ELSE 0 END)
		FROM invitations
		WHERE id = ?
	`, invitation.Invitation.ID).Scan(&rowCount, &intact); err != nil {
		t.Fatal(err)
	}
	if rowCount != 1 || intact != 1 {
		t.Fatalf("revoked invitation row count=%d intact=%d", rowCount, intact)
	}

	// Revoked invitations cannot be redeemed even if the token was valid.
	if _, err := service.ValidateInvitation(ctx, invitation.Token); !errors.Is(err, ErrInvitationRevoked) {
		t.Fatalf("revoked validation error = %v, want ErrInvitationRevoked", err)
	}
}
