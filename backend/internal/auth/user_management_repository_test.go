package auth

import (
	"context"
	"errors"
	"testing"
)

func TestUserManagementRepositoryAuthorizationAndErrors(t *testing.T) {
	ctx := context.Background()
	service, repo, _, _, admin, _ := setupAdminForLifecycleTest(t)

	alice, _ := activateUserForTest(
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
	charlie := createPendingUserForTest(t, service, admin.ID, "charlie")

	if _, _, err := repo.ListUsers(
		ctx,
		alice.ID,
		10,
		0,
	); !errors.Is(err, ErrAdminRequired) {
		t.Fatalf("non-admin repository ListUsers error = %v", err)
	}
	if _, err := repo.GetManagedUser(
		ctx,
		alice.ID,
		bob.ID,
	); !errors.Is(err, ErrAdminRequired) {
		t.Fatalf("non-admin repository GetManagedUser error = %v", err)
	}
	if _, err := repo.GetManagedUser(
		ctx,
		admin.ID,
		"missing-user",
	); !errors.Is(err, ErrUserNotFound) {
		t.Fatalf("missing repository GetManagedUser error = %v", err)
	}
	if _, err := repo.UpdateUserStatus(
		ctx,
		alice.ID,
		bob.ID,
		"DISABLED",
	); !errors.Is(err, ErrAdminRequired) {
		t.Fatalf("non-admin repository UpdateUserStatus error = %v", err)
	}
	if _, err := repo.UpdateUserStatus(
		ctx,
		admin.ID,
		admin.ID,
		"DISABLED",
	); !errors.Is(err, ErrCannotModifyAdmin) {
		t.Fatalf("repository admin target error = %v", err)
	}
	if _, err := repo.RevokeSessionsForUser(
		ctx,
		alice.ID,
		bob.ID,
	); !errors.Is(err, ErrAdminRequired) {
		t.Fatalf("non-admin repository RevokeSessionsForUser error = %v", err)
	}
	if _, err := repo.RevokeSessionsForUser(
		ctx,
		admin.ID,
		admin.ID,
	); !errors.Is(err, ErrCannotModifyAdmin) {
		t.Fatalf("repository admin revoke target error = %v", err)
	}

	// A USER repository query is scoped to events where they are actor or
	// target, even when called directly without the service wrapper.
	events, total, err := repo.ListAuditEvents(ctx, alice.ID, 100, 0)
	if err != nil {
		t.Fatalf("repository user audit: %v", err)
	}
	if total == 0 || len(events) == 0 {
		t.Fatal("expected own audit events for Alice")
	}
	for _, event := range events {
		if (event.ActorUserID == nil || *event.ActorUserID != alice.ID) &&
			(event.TargetUserID == nil || *event.TargetUserID != alice.ID) {
			t.Fatalf("repository user audit leaked unrelated event: %+v", event)
		}
		if event.TargetUserID != nil && *event.TargetUserID == charlie.ID {
			t.Fatalf("repository user audit leaked Charlie event: %+v", event)
		}
	}

	if _, _, err := repo.ListAuditEvents(
		ctx,
		"missing-user",
		10,
		0,
	); !errors.Is(err, ErrUserNotActive) {
		t.Fatalf("missing actor repository audit error = %v", err)
	}

	// Regression: a missing user must map to ErrUserNotFound (not a generic
	// scan error) when the password-change transaction revalidates the target.
	err = repo.UpdatePasswordAfterChange(ctx, PasswordChangeRecord{
		UserID:               "missing-user",
		ExpectedPasswordHash: "old",
		PasswordHash:         "new",
		PasswordSalt:         []byte{1},
		Metadata: VaultMetadata{
			EncryptedMasterKey: []byte{1},
			MasterKeyNonce:     []byte{2},
			KDFAlgorithm:       "argon2id",
			KDFSalt:            []byte{3},
			KDFMemory:          1,
			KDFIterations:      1,
			KDFParallelism:     1,
		},
	})
	if !errors.Is(err, ErrUserNotFound) {
		t.Fatalf("missing password-change user error = %v", err)
	}
}
