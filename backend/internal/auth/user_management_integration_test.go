package auth

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"strings"
	"sync"
	"testing"
)

func sessionCountForUser(t *testing.T, db *sql.DB, userID string) (active int, revoked int) {
	t.Helper()

	if err := db.QueryRow(`
		SELECT
			COALESCE(SUM(CASE WHEN revoked_at IS NULL THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN revoked_at IS NOT NULL THEN 1 ELSE 0 END), 0)
		FROM sessions
		WHERE user_id = ?
	`, userID).Scan(&active, &revoked); err != nil {
		t.Fatalf("count sessions for %s: %v", userID, err)
	}
	return active, revoked
}

func assertNoSecretInAuditJSON(t *testing.T, db *sql.DB, secrets ...string) {
	t.Helper()

	rows, err := db.Query(`
		SELECT action, COALESCE(actor, ''), COALESCE(details_json, '')
		FROM audit_logs
	`)
	if err != nil {
		t.Fatalf("query audit logs: %v", err)
	}
	defer rows.Close()

	for rows.Next() {
		var action, actor, details string
		if err := rows.Scan(&action, &actor, &details); err != nil {
			t.Fatal(err)
		}
		combined := action + " " + actor + " " + details
		for _, secret := range secrets {
			if secret != "" && strings.Contains(combined, secret) {
				t.Fatalf("audit row leaked secret %q: %s", secret, combined)
			}
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
}

func TestAdminUserListDetailStatusAndRevokeSessions(t *testing.T) {
	ctx := context.Background()
	service, _, db, manager, admin, _ := setupAdminForLifecycleTest(t)

	alice, aliceRecoveryKey := activateUserForTest(
		t,
		service,
		admin.ID,
		"alice",
		testUserPassword,
	)
	bob, _ := activateUserForTest(
		t,
		service,
		admin.ID,
		"bob",
		"BobPassword123!",
	)
	pending := createPendingUserForTest(t, service, admin.ID, "charlie")

	// Bounded pagination and stable ordering.
	page1, err := service.ListUsers(ctx, admin.ID, 2, 0)
	if err != nil {
		t.Fatalf("list users page 1: %v", err)
	}
	page2, err := service.ListUsers(ctx, admin.ID, 2, 2)
	if err != nil {
		t.Fatalf("list users page 2: %v", err)
	}
	if page1.Total != 4 || page2.Total != 4 {
		t.Fatalf("user totals = %d/%d, want 4", page1.Total, page2.Total)
	}
	if len(page1.Users) != 2 || len(page2.Users) != 2 {
		t.Fatalf("page sizes = %d/%d, want 2", len(page1.Users), len(page2.Users))
	}
	seen := map[string]bool{}
	for _, user := range append(page1.Users, page2.Users...) {
		if seen[user.ID] {
			t.Fatalf("user %s appeared twice across stable pages", user.ID)
		}
		seen[user.ID] = true
	}
	if len(seen) != 4 {
		t.Fatalf("unique users across pages = %d, want 4", len(seen))
	}

	for _, pagination := range []struct {
		limit  int
		offset int
	}{
		{limit: 0, offset: 0},
		{limit: MaxUsersPageLimit + 1, offset: 0},
		{limit: 10, offset: -1},
	} {
		if _, err := service.ListUsers(
			ctx,
			admin.ID,
			pagination.limit,
			pagination.offset,
		); !errors.Is(err, ErrInvalidPagination) {
			t.Fatalf("pagination %+v error = %v", pagination, err)
		}
	}

	if _, err := service.ListUsers(ctx, alice.ID, 10, 0); !errors.Is(err, ErrAdminRequired) {
		t.Fatalf("non-admin list users error = %v", err)
	}

	managed, err := service.GetManagedUser(ctx, admin.ID, alice.ID)
	if err != nil || managed.ID != alice.ID || managed.Role != "USER" {
		t.Fatalf("get managed user = %+v, %v", managed, err)
	}
	if _, err := service.GetManagedUser(ctx, admin.ID, "missing"); !errors.Is(err, ErrUserNotFound) {
		t.Fatalf("missing managed user error = %v", err)
	}
	if _, err := service.GetManagedUser(ctx, alice.ID, bob.ID); !errors.Is(err, ErrAdminRequired) {
		t.Fatalf("non-admin get managed user error = %v", err)
	}

	// Admin cannot be targeted by ordinary status/revoke operations.
	if _, err := service.UpdateUserStatus(
		ctx,
		admin.ID,
		admin.ID,
		"DISABLED",
	); !errors.Is(err, ErrCannotModifyAdmin) {
		t.Fatalf("disable admin error = %v", err)
	}
	if _, err := service.RevokeUserSessions(
		ctx,
		admin.ID,
		admin.ID,
	); !errors.Is(err, ErrCannotModifyAdmin) {
		t.Fatalf("revoke admin sessions error = %v", err)
	}
	if _, err := service.UpdateUserStatus(
		ctx,
		admin.ID,
		alice.ID,
		"LOCKED",
	); !errors.Is(err, ErrInvalidUserStatus) {
		t.Fatalf("invalid status error = %v", err)
	}
	if _, err := service.UpdateUserStatus(
		ctx,
		admin.ID,
		pending.ID,
		"ACTIVE",
	); !errors.Is(err, ErrInvalidStatusTransition) {
		t.Fatalf("pending -> active error = %v", err)
	}

	// Start active sessions for both Admin and Alice.
	adminLogin, err := service.Login(ctx, LoginInput{
		Username: testAdminUsername,
		Password: testAdminPassword,
	})
	if err != nil {
		t.Fatalf("admin login: %v", err)
	}
	aliceLogin1, err := service.Login(ctx, LoginInput{
		Username: "alice",
		Password: testUserPassword,
	})
	if err != nil {
		t.Fatalf("alice login 1: %v", err)
	}
	aliceLogin2, err := service.Login(ctx, LoginInput{
		Username: "alice",
		Password: testUserPassword,
	})
	if err != nil {
		t.Fatalf("alice login 2: %v", err)
	}
	if !manager.IsUnlockedForUser(alice.ID) || !manager.IsUnlockedForUser(admin.ID) {
		t.Fatal("expected Alice and Admin Vaults unlocked after login")
	}

	// Disabling Alice revokes Alice sessions and locks only Alice's Vault.
	disabled, err := service.UpdateUserStatus(
		ctx,
		admin.ID,
		alice.ID,
		"DISABLED",
	)
	if err != nil {
		t.Fatalf("disable alice: %v", err)
	}
	if disabled.User.Status != "DISABLED" ||
		!disabled.User.DisabledAt.Valid ||
		disabled.RevokedSessions != 2 {
		t.Fatalf("unexpected disable result: %+v", disabled)
	}
	if manager.IsUnlockedForUser(alice.ID) {
		t.Fatal("disabled Alice Vault must be locked")
	}
	if !manager.IsUnlockedForUser(admin.ID) {
		t.Fatal("disabling Alice must not lock Admin Vault")
	}
	if _, err := service.GetMe(ctx, aliceLogin1.Token); !errors.Is(err, ErrInvalidSession) {
		t.Fatalf("revoked alice session 1 error = %v", err)
	}
	if _, err := service.GetMe(ctx, aliceLogin2.Token); !errors.Is(err, ErrInvalidSession) {
		t.Fatalf("revoked alice session 2 error = %v", err)
	}
	if _, err := service.GetMe(ctx, adminLogin.Token); err != nil {
		t.Fatalf("admin session should remain active: %v", err)
	}
	if _, err := service.Login(ctx, LoginInput{
		Username: "alice",
		Password: testUserPassword,
	}); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("disabled login error = %v", err)
	}

	disabledAt := disabled.User.DisabledAt.String
	disabledAgain, err := service.UpdateUserStatus(
		ctx,
		admin.ID,
		alice.ID,
		"DISABLED",
	)
	if err != nil || disabledAgain.RevokedSessions != 0 ||
		disabledAgain.User.DisabledAt.String != disabledAt {
		t.Fatalf("idempotent disable = %+v, %v", disabledAgain, err)
	}

	// Re-enabling restores ACTIVE for an activated user without restoring old
	// sessions. Admin session and Vault remain untouched.
	enabled, err := service.UpdateUserStatus(
		ctx,
		admin.ID,
		alice.ID,
		"ACTIVE",
	)
	if err != nil {
		t.Fatalf("enable alice: %v", err)
	}
	if enabled.User.Status != "ACTIVE" ||
		enabled.User.DisabledAt.Valid ||
		enabled.RevokedSessions != 0 {
		t.Fatalf("unexpected enable result: %+v", enabled)
	}
	if _, err := service.GetMe(ctx, aliceLogin1.Token); !errors.Is(err, ErrInvalidSession) {
		t.Fatalf("old session restored after re-enable")
	}
	if !manager.IsUnlockedForUser(admin.ID) {
		t.Fatal("re-enabling Alice must not lock Admin Vault")
	}
	if _, err := service.GetMe(ctx, adminLogin.Token); err != nil {
		t.Fatalf("admin session lost after re-enable: %v", err)
	}
	enabledAgain, err := service.UpdateUserStatus(
		ctx,
		admin.ID,
		alice.ID,
		"ACTIVE",
	)
	if err != nil || enabledAgain.User.Status != "ACTIVE" ||
		enabledAgain.RevokedSessions != 0 {
		t.Fatalf("idempotent enable = %+v, %v", enabledAgain, err)
	}

	// A pending account can be disabled and re-enabled back to PENDING.
	pendingDisabled, err := service.UpdateUserStatus(
		ctx,
		admin.ID,
		pending.ID,
		"DISABLED",
	)
	if err != nil || pendingDisabled.User.Status != "DISABLED" {
		t.Fatalf("disable pending = %+v, %v", pendingDisabled, err)
	}
	pendingEnabled, err := service.UpdateUserStatus(
		ctx,
		admin.ID,
		pending.ID,
		"ACTIVE",
	)
	if err != nil || pendingEnabled.User.Status != "PENDING" {
		t.Fatalf("enable pending = %+v, %v", pendingEnabled, err)
	}

	// Re-login Alice with two sessions, then revoke only Alice's sessions.
	aliceLogin3, err := service.Login(ctx, LoginInput{
		Username: "alice",
		Password: testUserPassword,
	})
	if err != nil {
		t.Fatalf("alice login 3: %v", err)
	}
	aliceLogin4, err := service.Login(ctx, LoginInput{
		Username: "alice",
		Password: testUserPassword,
	})
	if err != nil {
		t.Fatalf("alice login 4: %v", err)
	}
	revoked, err := service.RevokeUserSessions(ctx, admin.ID, alice.ID)
	if err != nil {
		t.Fatalf("revoke alice sessions: %v", err)
	}
	if revoked.UserID != alice.ID || revoked.RevokedSessions != 2 {
		t.Fatalf("unexpected revoke result: %+v", revoked)
	}
	if manager.IsUnlockedForUser(alice.ID) {
		t.Fatal("revoking Alice sessions must lock Alice Vault")
	}
	if !manager.IsUnlockedForUser(admin.ID) || manager.StateForUser(admin.ID) != "UNLOCKED" {
		t.Fatal("revoking Alice sessions must not affect Admin Vault")
	}
	if _, err := service.GetMe(ctx, aliceLogin3.Token); !errors.Is(err, ErrInvalidSession) {
		t.Fatalf("revoked alice session 3 error = %v", err)
	}
	if _, err := service.GetMe(ctx, aliceLogin4.Token); !errors.Is(err, ErrInvalidSession) {
		t.Fatalf("revoked alice session 4 error = %v", err)
	}
	if _, err := service.GetMe(ctx, adminLogin.Token); err != nil {
		t.Fatalf("admin session affected by target revoke: %v", err)
	}
	// Already revoked sessions are not double-counted.
	revokedAgain, err := service.RevokeUserSessions(ctx, admin.ID, alice.ID)
	if err != nil || revokedAgain.RevokedSessions != 0 {
		t.Fatalf("idempotent revoke = %+v, %v", revokedAgain, err)
	}
	if _, err := service.RevokeUserSessions(ctx, admin.ID, "missing"); !errors.Is(err, ErrUserNotFound) {
		t.Fatalf("revoke missing user error = %v", err)
	}
	if _, err := service.RevokeUserSessions(ctx, alice.ID, bob.ID); !errors.Is(err, ErrAdminRequired) {
		t.Fatalf("non-admin revoke error = %v", err)
	}

	activeSessions, revokedSessions := sessionCountForUser(t, db, alice.ID)
	if activeSessions != 0 || revokedSessions < 4 {
		t.Fatalf("alice session counts active=%d revoked=%d", activeSessions, revokedSessions)
	}

	var actionCount int
	for _, action := range []string{
		"user.disable",
		"user.enable",
		"session.revoke_all",
	} {
		if err := db.QueryRow(`
			SELECT COUNT(*) FROM audit_logs WHERE action = ? AND target_user_id = ?
		`, action, alice.ID).Scan(&actionCount); err != nil {
			t.Fatal(err)
		}
		want := 1
		if action == "session.revoke_all" {
			// The idempotent second revoke call is also audited with 0 revoked.
			want = 2
		}
		if actionCount != want {
			t.Fatalf(
				"audit event %s count = %d, want %d",
				action,
				actionCount,
				want,
			)
		}
	}
	assertNoSecretInAuditJSON(
		t,
		db,
		testAdminPassword,
		testUserPassword,
		adminLogin.Token,
		aliceLogin1.Token,
		aliceRecoveryKey,
	)
}

func TestChangePasswordRewrapsSameMasterKeyAndRevokesSessions(t *testing.T) {
	ctx := context.Background()
	service, repo, db, manager, admin, _ := setupAdminForLifecycleTest(t)

	alice, recoveryKey := activateUserForTest(
		t,
		service,
		admin.ID,
		"alice",
		testUserPassword,
	)

	aliceSession1, err := service.Login(ctx, LoginInput{
		Username: "alice",
		Password: testUserPassword,
	})
	if err != nil {
		t.Fatal(err)
	}
	aliceSession2, err := service.Login(ctx, LoginInput{
		Username: "alice",
		Password: testUserPassword,
	})
	if err != nil {
		t.Fatal(err)
	}
	adminSession, err := service.Login(ctx, LoginInput{
		Username: testAdminUsername,
		Password: testAdminPassword,
	})
	if err != nil {
		t.Fatal(err)
	}

	masterKeyBefore, err := manager.MasterKeyForUser(alice.ID)
	if err != nil {
		t.Fatalf("read Alice master key: %v", err)
	}
	defer clearBytes(masterKeyBefore)

	before, err := repo.GetUserByID(ctx, alice.ID)
	if err != nil {
		t.Fatal(err)
	}
	beforeMetadata, err := repo.GetVaultMetadataForUser(ctx, alice.ID)
	if err != nil {
		t.Fatal(err)
	}

	// Wrong current password fails without revoking sessions or locking Vault.
	err = service.ChangePassword(ctx, ChangePasswordInput{
		UserID:          alice.ID,
		CurrentPassword: "WrongPassword123!",
		NewPassword:     "AliceNewPassword123!",
	})
	if !errors.Is(err, ErrInvalidCurrentPassword) {
		t.Fatalf("wrong current password error = %v", err)
	}
	if !manager.IsUnlockedForUser(alice.ID) {
		t.Fatal("failed password change must not lock Alice Vault")
	}
	if _, err := service.GetMe(ctx, aliceSession1.Token); err != nil {
		t.Fatalf("failed change revoked session: %v", err)
	}
	if err := service.ChangePassword(ctx, ChangePasswordInput{
		UserID:          alice.ID,
		CurrentPassword: testUserPassword,
		NewPassword:     "short",
	}); !errors.Is(err, ErrInvalidPasswordChangeInput) {
		t.Fatalf("short new password error = %v", err)
	}

	const newPassword = "AliceNewPassword123!"
	if err := service.ChangePassword(ctx, ChangePasswordInput{
		UserID:          alice.ID,
		CurrentPassword: testUserPassword,
		NewPassword:     newPassword,
	}); err != nil {
		t.Fatalf("change password: %v", err)
	}

	if manager.IsUnlockedForUser(alice.ID) {
		t.Fatal("Alice Vault must be locked after password change")
	}
	if !manager.IsUnlockedForUser(admin.ID) {
		t.Fatal("Alice password change must not lock Admin Vault")
	}
	if _, err := service.GetMe(ctx, adminSession.Token); err != nil {
		t.Fatalf("Alice password change affected Admin session: %v", err)
	}
	if _, err := service.GetMe(ctx, aliceSession1.Token); !errors.Is(err, ErrInvalidSession) {
		t.Fatal("Alice session 1 must be revoked after password change")
	}
	if _, err := service.GetMe(ctx, aliceSession2.Token); !errors.Is(err, ErrInvalidSession) {
		t.Fatal("Alice session 2 must be revoked after password change")
	}

	after, err := repo.GetUserByID(ctx, alice.ID)
	if err != nil {
		t.Fatal(err)
	}
	afterMetadata, err := repo.GetVaultMetadataForUser(ctx, alice.ID)
	if err != nil {
		t.Fatal(err)
	}

	if after.PasswordHash == before.PasswordHash ||
		bytes.Equal(after.PasswordSalt, before.PasswordSalt) {
		t.Fatal("password verifier or password salt was not replaced")
	}
	if bytes.Equal(afterMetadata.EncryptedMasterKey, beforeMetadata.EncryptedMasterKey) ||
		bytes.Equal(afterMetadata.MasterKeyNonce, beforeMetadata.MasterKeyNonce) ||
		bytes.Equal(afterMetadata.KDFSalt, beforeMetadata.KDFSalt) {
		t.Fatal("password-derived Master Key wrapping/KDF salt was not replaced")
	}
	if !bytes.Equal(
		afterMetadata.RecoveryEncryptedMasterKey,
		beforeMetadata.RecoveryEncryptedMasterKey,
	) ||
		!bytes.Equal(afterMetadata.RecoveryNonce, beforeMetadata.RecoveryNonce) ||
		!bytes.Equal(afterMetadata.RecoverySalt, beforeMetadata.RecoverySalt) {
		t.Fatal("recovery metadata must be preserved by password change")
	}

	if _, err := service.Login(ctx, LoginInput{
		Username: "alice",
		Password: testUserPassword,
	}); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("old password login error = %v", err)
	}
	newLogin, err := service.Login(ctx, LoginInput{
		Username: "alice",
		Password: newPassword,
	})
	if err != nil {
		t.Fatalf("new password login: %v", err)
	}
	masterKeyAfter, err := manager.MasterKeyForUser(alice.ID)
	if err != nil {
		t.Fatalf("read Alice master key after change: %v", err)
	}
	defer clearBytes(masterKeyAfter)
	if !bytes.Equal(masterKeyBefore, masterKeyAfter) {
		t.Fatal("password change must preserve the same Master Key")
	}
	if _, err := service.GetMe(ctx, newLogin.Token); err != nil {
		t.Fatalf("new session after password change invalid: %v", err)
	}

	var auditCount int
	if err := db.QueryRow(`
		SELECT COUNT(*) FROM audit_logs
		WHERE action = 'user.password_change'
			AND actor_user_id = ?
			AND target_user_id = ?
	`, alice.ID, alice.ID).Scan(&auditCount); err != nil {
		t.Fatal(err)
	}
	if auditCount != 1 {
		t.Fatalf("password change audit count = %d, want 1", auditCount)
	}
	if err := db.QueryRow(`
		SELECT COUNT(*) FROM audit_logs
		WHERE action = 'user.password_change_failed'
			AND actor_user_id = ?
	`, alice.ID).Scan(&auditCount); err != nil {
		t.Fatal(err)
	}
	if auditCount == 0 {
		t.Fatal("failed password change was not audited")
	}
	assertNoSecretInAuditJSON(
		t,
		db,
		testUserPassword,
		newPassword,
		recoveryKey,
		before.PasswordHash,
		after.PasswordHash,
		aliceSession1.Token,
		aliceSession2.Token,
	)
}

func TestChangePasswordRollbackOnDatabaseFailure(t *testing.T) {
	ctx := context.Background()
	service, repo, db, manager, admin, _ := setupAdminForLifecycleTest(t)

	alice, _ := activateUserForTest(
		t,
		service,
		admin.ID,
		"alice",
		testUserPassword,
	)
	aliceLogin, err := service.Login(ctx, LoginInput{
		Username: "alice",
		Password: testUserPassword,
	})
	if err != nil {
		t.Fatal(err)
	}

	before, err := repo.GetUserByID(ctx, alice.ID)
	if err != nil {
		t.Fatal(err)
	}
	beforeMetadata, err := repo.GetVaultMetadataForUser(ctx, alice.ID)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := db.Exec(`
		CREATE TRIGGER fail_password_change_vault_update
		BEFORE UPDATE ON vault_metadata
		WHEN NEW.user_id = '` + alice.ID + `'
		BEGIN
			SELECT RAISE(ABORT, 'forced vault update failure');
		END;
	`); err != nil {
		t.Fatal(err)
	}

	err = service.ChangePassword(ctx, ChangePasswordInput{
		UserID:          alice.ID,
		CurrentPassword: testUserPassword,
		NewPassword:     "AliceNewPassword123!",
	})
	if err == nil {
		t.Fatal("expected password change to fail")
	}

	after, err := repo.GetUserByID(ctx, alice.ID)
	if err != nil {
		t.Fatal(err)
	}
	afterMetadata, err := repo.GetVaultMetadataForUser(ctx, alice.ID)
	if err != nil {
		t.Fatal(err)
	}
	if after.PasswordHash != before.PasswordHash ||
		!bytes.Equal(after.PasswordSalt, before.PasswordSalt) {
		t.Fatal("failed password change did not roll back password verifier")
	}
	if !bytes.Equal(afterMetadata.EncryptedMasterKey, beforeMetadata.EncryptedMasterKey) ||
		!bytes.Equal(afterMetadata.MasterKeyNonce, beforeMetadata.MasterKeyNonce) ||
		!bytes.Equal(afterMetadata.KDFSalt, beforeMetadata.KDFSalt) {
		t.Fatal("failed password change did not roll back Vault metadata")
	}
	if _, err := service.GetMe(ctx, aliceLogin.Token); err != nil {
		t.Fatalf("failed password change revoked session: %v", err)
	}
	if !manager.IsUnlockedForUser(alice.ID) {
		t.Fatal("failed password change locked Alice Vault")
	}
}

func TestUpdateUserStatusRollbackOnAuditFailure(t *testing.T) {
	ctx := context.Background()
	service, repo, db, manager, admin, _ := setupAdminForLifecycleTest(t)

	alice, _ := activateUserForTest(
		t,
		service,
		admin.ID,
		"alice",
		testUserPassword,
	)
	aliceLogin, err := service.Login(ctx, LoginInput{
		Username: "alice",
		Password: testUserPassword,
	})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := db.Exec(`
		CREATE TRIGGER fail_disable_audit
		BEFORE INSERT ON audit_logs
		WHEN NEW.action = 'user.disable'
		BEGIN
			SELECT RAISE(ABORT, 'forced audit failure');
		END;
	`); err != nil {
		t.Fatal(err)
	}

	if _, err := service.UpdateUserStatus(
		ctx,
		admin.ID,
		alice.ID,
		"DISABLED",
	); err == nil {
		t.Fatal("expected status update to fail")
	}

	stored, err := repo.GetUserByID(ctx, alice.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.Status != "ACTIVE" || stored.DisabledAt.Valid {
		t.Fatalf("failed disable changed user state: %+v", stored)
	}
	if _, err := service.GetMe(ctx, aliceLogin.Token); err != nil {
		t.Fatalf("failed disable revoked session: %v", err)
	}
	if !manager.IsUnlockedForUser(alice.ID) {
		t.Fatal("failed disable locked Alice Vault")
	}
}

func TestAuditVisibilityAndSanitization(t *testing.T) {
	ctx := context.Background()
	service, _, db, _, admin, _ := setupAdminForLifecycleTest(t)

	alice, _ := activateUserForTest(
		t,
		service,
		admin.ID,
		"alice",
		testUserPassword,
	)
	charlie := createPendingUserForTest(t, service, admin.ID, "charlie")

	// Insert a legacy/crafted audit event with secret and private file fields
	// to prove the audit projection only exposes allowlisted metadata.
	actorID := alice.ID
	targetID := alice.ID
	if _, err := db.Exec(`
		INSERT INTO audit_logs (
			action,
			actor,
			details_json,
			actor_user_id,
			target_user_id
		)
		VALUES (?, ?, ?, ?, ?)
	`,
		"file.download",
		alice.ID,
		`{
			"resource_type": "file",
			"resource_id": "opaque-file-id",
			"status": "ok",
			"revoked_sessions": 2,
			"name": "private-report.pdf",
			"filename": "private-report.pdf",
			"content": "confidential plaintext",
			"password": "SuperSecretPassword123!",
			"token": "raw-session-token",
			"nested": {"secret": "nested-secret"}
		}`,
		actorID,
		targetID,
	); err != nil {
		t.Fatal(err)
	}

	page, err := service.ListAuditEvents(ctx, admin.ID, 100, 0)
	if err != nil {
		t.Fatalf("admin list audit: %v", err)
	}
	if page.Total == 0 || len(page.Events) == 0 {
		t.Fatal("expected audit events for Admin")
	}
	craftedFound := false
	for _, event := range page.Events {
		if event.Action == "file.download" {
			craftedFound = true
			if event.ResourceType != "file" || event.ResourceID != "opaque-file-id" {
				t.Fatalf("audit resource projection = %+v", event)
			}
			if event.Details["status"] != "ok" ||
				event.Details["revoked_sessions"] != float64(2) {
				t.Fatalf("allowlisted details missing: %+v", event.Details)
			}
			for _, forbidden := range []string{
				"name",
				"filename",
				"content",
				"password",
				"token",
				"nested",
			} {
				if _, exists := event.Details[forbidden]; exists {
					t.Fatalf("audit leaked forbidden detail %q: %+v", forbidden, event.Details)
				}
			}
		}
	}
	if !craftedFound {
		t.Fatal("Admin did not see crafted audit event")
	}

	var charlieCreateID int64
	if err := db.QueryRow(`
		SELECT id FROM audit_logs
		WHERE action = 'user.create' AND target_user_id = ?
	`, charlie.ID).Scan(&charlieCreateID); err != nil {
		t.Fatal(err)
	}

	// USER Alice sees only events where she is actor or target.
	userPage, err := service.ListAuditEvents(ctx, alice.ID, 100, 0)
	if err != nil {
		t.Fatalf("user list audit: %v", err)
	}
	if userPage.Total == 0 || len(userPage.Events) == 0 {
		t.Fatal("expected own audit events for Alice")
	}
	for _, event := range userPage.Events {
		if (event.ActorUserID == nil || *event.ActorUserID != alice.ID) &&
			(event.TargetUserID == nil || *event.TargetUserID != alice.ID) {
			t.Fatalf("USER saw unrelated audit event: %+v", event)
		}
		if event.ID == charlieCreateID {
			t.Fatal("USER saw another user's create event")
		}
		for _, forbidden := range []string{
			"name",
			"filename",
			"content",
			"password",
			"token",
			"nested",
		} {
			if _, exists := event.Details[forbidden]; exists {
				t.Fatalf("USER audit leaked forbidden detail %q", forbidden)
			}
		}
	}

	if _, err := service.ListAuditEvents(
		ctx,
		admin.ID,
		MaxAuditPageLimit+1,
		0,
	); !errors.Is(err, ErrInvalidPagination) {
		t.Fatalf("invalid audit pagination error = %v", err)
	}
	if _, err := service.ListAuditEvents(
		ctx,
		"missing-user",
		10,
		0,
	); !errors.Is(err, ErrUserNotActive) {
		t.Fatalf("missing actor audit error = %v", err)
	}
	if _, err := service.ListAuditEvents(ctx, admin.ID, 1, 0); err != nil {
		t.Fatalf("bounded audit page: %v", err)
	}
	if _, err := service.ListAuditEvents(ctx, alice.ID, 1, 0); err != nil {
		t.Fatalf("bounded own audit page: %v", err)
	}
	if admin.ID == alice.ID {
		t.Fatal("test fixture invariant failed")
	}
}

func TestConcurrentDisableAndLoginsLeaveAccountLocked(t *testing.T) {
	ctx := context.Background()
	service, _, db, manager, admin, _ := setupAdminForLifecycleTest(t)

	alice, _ := activateUserForTest(
		t,
		service,
		admin.ID,
		"alice",
		testUserPassword,
	)
	adminLogin, err := service.Login(ctx, LoginInput{
		Username: testAdminUsername,
		Password: testAdminPassword,
	})
	if err != nil {
		t.Fatalf("admin login: %v", err)
	}

	const attempts = 8
	type loginOutcome struct {
		result *LoginResult
		err    error
	}
	outcomes := make([]loginOutcome, attempts)
	start := make(chan struct{})
	var wg sync.WaitGroup

	for i := 0; i < attempts; i++ {
		index := i
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			outcomes[index].result, outcomes[index].err = service.Login(
				ctx,
				LoginInput{Username: "alice", Password: testUserPassword},
			)
		}()
	}

	var disableResult *UserStatusUpdateResult
	var disableErr error
	wg.Add(1)
	go func() {
		defer wg.Done()
		<-start
		disableResult, disableErr = service.UpdateUserStatus(
			ctx,
			admin.ID,
			alice.ID,
			"DISABLED",
		)
	}()

	close(start)
	wg.Wait()

	if disableErr != nil {
		t.Fatalf("concurrent disable: %v", disableErr)
	}
	if disableResult == nil || disableResult.User.Status != "DISABLED" {
		t.Fatalf("unexpected disable result: %+v", disableResult)
	}
	if manager.IsUnlockedForUser(alice.ID) {
		t.Fatal("Vault unlocked after concurrent disable")
	}
	if !manager.IsUnlockedForUser(admin.ID) {
		t.Fatal("concurrent disable locked Admin Vault")
	}

	active, _ := sessionCountForUser(t, db, alice.ID)
	if active != 0 {
		t.Fatalf("active Alice sessions after concurrent disable = %d", active)
	}
	for i, outcome := range outcomes {
		if outcome.err != nil {
			if !errors.Is(outcome.err, ErrInvalidCredentials) {
				t.Fatalf("login %d unexpected error: %v", i, outcome.err)
			}
			continue
		}
		if _, err := service.GetMe(
			ctx,
			outcome.result.Token,
		); !errors.Is(err, ErrInvalidSession) {
			t.Fatalf("login %d session survived disable: %v", i, err)
		}
	}
	if _, err := service.GetMe(ctx, adminLogin.Token); err != nil {
		t.Fatalf("Admin session affected by concurrent disable: %v", err)
	}

	stored, err := NewRepository(db).GetUserByID(ctx, alice.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.Status != "DISABLED" || !stored.DisabledAt.Valid {
		t.Fatalf("stored Alice status after concurrent disable: %+v", stored)
	}
}

func TestConcurrentPasswordChangeAndLoginsRevokeAllSessions(t *testing.T) {
	ctx := context.Background()
	service, _, db, manager, admin, _ := setupAdminForLifecycleTest(t)

	alice, _ := activateUserForTest(
		t,
		service,
		admin.ID,
		"alice",
		testUserPassword,
	)
	initialLogin, err := service.Login(ctx, LoginInput{
		Username: "alice",
		Password: testUserPassword,
	})
	if err != nil {
		t.Fatalf("initial Alice login: %v", err)
	}
	masterKeyBefore, err := manager.MasterKeyForUser(alice.ID)
	if err != nil {
		t.Fatalf("read Alice Master Key before change: %v", err)
	}
	defer clearBytes(masterKeyBefore)
	if _, err := service.GetMe(ctx, initialLogin.Token); err != nil {
		t.Fatalf("initial Alice session invalid: %v", err)
	}

	const (
		attempts    = 6
		newPassword = "AliceNewPassword123!"
	)
	type loginOutcome struct {
		result *LoginResult
		err    error
	}
	outcomes := make([]loginOutcome, attempts)
	start := make(chan struct{})
	var wg sync.WaitGroup

	for i := 0; i < attempts; i++ {
		index := i
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			outcomes[index].result, outcomes[index].err = service.Login(
				ctx,
				LoginInput{Username: "alice", Password: testUserPassword},
			)
		}()
	}

	var changeErr error
	wg.Add(1)
	go func() {
		defer wg.Done()
		<-start
		changeErr = service.ChangePassword(ctx, ChangePasswordInput{
			UserID:          alice.ID,
			CurrentPassword: testUserPassword,
			NewPassword:     newPassword,
		})
	}()

	close(start)
	wg.Wait()

	if changeErr != nil {
		t.Fatalf("concurrent password change: %v", changeErr)
	}
	if manager.IsUnlockedForUser(alice.ID) {
		t.Fatal("Vault unlocked after concurrent password change")
	}
	active, _ := sessionCountForUser(t, db, alice.ID)
	if active != 0 {
		t.Fatalf("active Alice sessions after password change = %d", active)
	}
	for i, outcome := range outcomes {
		if outcome.err != nil {
			if !errors.Is(outcome.err, ErrInvalidCredentials) {
				t.Fatalf("old-password login %d unexpected error: %v", i, outcome.err)
			}
			continue
		}
		if _, err := service.GetMe(
			ctx,
			outcome.result.Token,
		); !errors.Is(err, ErrInvalidSession) {
			t.Fatalf("login %d session survived password change: %v", i, err)
		}
	}

	if _, err := service.Login(ctx, LoginInput{
		Username: "alice",
		Password: testUserPassword,
	}); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("old password login after change error = %v", err)
	}
	newLogin, err := service.Login(ctx, LoginInput{
		Username: "alice",
		Password: newPassword,
	})
	if err != nil {
		t.Fatalf("new password login after concurrent change: %v", err)
	}
	masterKeyAfter, err := manager.MasterKeyForUser(alice.ID)
	if err != nil {
		t.Fatalf("read Alice Master Key after change: %v", err)
	}
	defer clearBytes(masterKeyAfter)
	if !bytes.Equal(masterKeyBefore, masterKeyAfter) {
		t.Fatal("concurrent password change altered the Master Key")
	}
	if _, err := service.GetMe(ctx, newLogin.Token); err != nil {
		t.Fatalf("new session after password change invalid: %v", err)
	}
}
