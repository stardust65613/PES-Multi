package database

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"testing"
)

func newMigration005TestDB(t *testing.T) *sql.DB {
	t.Helper()

	db, err := Open(filepath.Join(t.TempDir(), "migration-005.db"))
	if err != nil {
		t.Fatalf("open test database: %v", err)
	}

	t.Cleanup(func() {
		_ = db.Close()
	})

	return db
}

// applyMigrationForTest applies one embedded migration in a transaction.
func applyMigrationForTest(
	t *testing.T,
	db *sql.DB,
	filename string,
) {
	t.Helper()

	ctx := context.Background()

	query, err := migrationFS.ReadFile("migrations/" + filename)
	if err != nil {
		t.Fatalf("read migration %s: %v", filename, err)
	}

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("begin migration %s: %v", filename, err)
	}

	if _, err := tx.ExecContext(ctx, string(query)); err != nil {
		_ = tx.Rollback()
		t.Fatalf("execute migration %s: %v", filename, err)
	}

	if err := tx.Commit(); err != nil {
		t.Fatalf("commit migration %s: %v", filename, err)
	}
}

// prepareSchemaBefore005 applies migrations 001-004.
func prepareSchemaBefore005(t *testing.T, db *sql.DB) {
	t.Helper()

	for _, filename := range []string{
		"001_initial_schema.sql",
		"002_auth_vault_schema.sql",
		"003_recovery_kdf.sql",
		"004_file_storage.sql",
	} {
		applyMigrationForTest(t, db, filename)
	}
}

func applyMigration005(t *testing.T, db *sql.DB) {
	t.Helper()
	applyMigrationForTest(t, db, "005_multi_user_schema.sql")
}

func seedLegacySingleUserData(t *testing.T, db *sql.DB) {
	t.Helper()

	ctx := context.Background()

	_, err := db.ExecContext(ctx, `
		INSERT INTO users (
			id,
			username,
			password_hash,
			password_salt
		)
		VALUES (?, ?, ?, ?)
	`,
		"legacy-admin",
		"admin",
		"legacy-password-hash",
		[]byte("legacy-password-salt"),
	)
	if err != nil {
		t.Fatalf("insert legacy user: %v", err)
	}

	_, err = db.ExecContext(ctx, `
		INSERT INTO vault_metadata (
			id,
			encrypted_master_key,
			master_key_nonce,
			kdf_algorithm,
			kdf_salt,
			kdf_memory,
			kdf_iterations,
			kdf_parallelism,
			key_version,
			recovery_encrypted_master_key,
			recovery_nonce,
			recovery_salt,
			recovery_kdf_memory,
			recovery_kdf_iterations,
			recovery_kdf_parallelism
		)
		VALUES (
			1,
			?,
			?,
			'argon2id',
			?,
			65536,
			3,
			4,
			1,
			?,
			?,
			?,
			65536,
			3,
			4
		)
	`,
		[]byte("legacy-master-key-ciphertext"),
		[]byte("legacy-master-key-nonce"),
		[]byte("legacy-kdf-salt"),
		[]byte("legacy-recovery-ciphertext"),
		[]byte("legacy-recovery-nonce"),
		[]byte("legacy-recovery-salt"),
	)
	if err != nil {
		t.Fatalf("insert legacy Vault metadata: %v", err)
	}

	_, err = db.ExecContext(ctx, `
		INSERT INTO folders (
			name,
			parent_folder_id,
			user_id
		)
		VALUES (?, NULL, ?)
	`,
		"Documents",
		"legacy-admin",
	)
	if err != nil {
		t.Fatalf("insert legacy folder: %v", err)
	}

	_, err = db.ExecContext(ctx, `
		INSERT INTO files (
			original_name,
			storage_key,
			mime_type,
			size_bytes,
			folder_id,
			user_id,
			file_id,
			wrapped_dek,
			dek_nonce,
			format_version,
			dek_wrap_version
		)
		VALUES (
			?,
			?,
			?,
			?,
			1,
			?,
			?,
			?,
			?,
			?,
			?
		)
	`,
		"document.pdf",
		"opaque-storage-key",
		"application/pdf",
		1024,
		"legacy-admin",
		"legacy-file-id",
		[]byte("legacy-wrapped-dek"),
		[]byte("legacy-dek-nonce"),
		1,
		1,
	)
	if err != nil {
		t.Fatalf("insert legacy file: %v", err)
	}

	_, err = db.ExecContext(ctx, `
		INSERT INTO sessions (
			id,
			user_id,
			token_hash,
			expires_at
		)
		VALUES (?, ?, ?, datetime('now', '+1 day'))
	`,
		"legacy-session",
		"legacy-admin",
		"legacy-session-token-hash",
	)
	if err != nil {
		t.Fatalf("insert legacy session: %v", err)
	}
}

func TestMigration005FreshInstallation(t *testing.T) {
	db := newMigration005TestDB(t)

	prepareSchemaBefore005(t, db)
	applyMigration005(t, db)

	var userCount int
	if err := db.QueryRow(
		`SELECT COUNT(*) FROM users`,
	).Scan(&userCount); err != nil {
		t.Fatal(err)
	}

	if userCount != 0 {
		t.Fatalf("expected zero users, got %d", userCount)
	}

	var vaultCount int
	if err := db.QueryRow(
		`SELECT COUNT(*) FROM vault_metadata`,
	).Scan(&vaultCount); err != nil {
		t.Fatal(err)
	}

	if vaultCount != 0 {
		t.Fatalf("expected zero Vault records, got %d", vaultCount)
	}

	// Verify that the new schema accepts a USER account.
	_, err := db.Exec(`
		INSERT INTO users (
			id,
			username,
			password_hash,
			password_salt
		)
		VALUES (?, ?, ?, ?)
	`,
		"user-1",
		"user1",
		"password-hash",
		[]byte("password-salt"),
	)
	if err != nil {
		t.Fatalf("insert new user: %v", err)
	}

	var role string
	var status string

	if err := db.QueryRow(`
		SELECT role, status
		FROM users
		WHERE id = ?
	`, "user-1").Scan(&role, &status); err != nil {
		t.Fatal(err)
	}

	if role != "USER" {
		t.Fatalf("expected default role USER, got %q", role)
	}

	if status != "PENDING" {
		t.Fatalf("expected default status PENDING, got %q", status)
	}

	if err := checkForeignKeys(t, db); err != nil {
		t.Fatal(err)
	}
}

func TestMigration005PreservesLegacyData(t *testing.T) {
	db := newMigration005TestDB(t)

	prepareSchemaBefore005(t, db)
	seedLegacySingleUserData(t, db)

	applyMigration005(t, db)

	// Existing user must become Bootstrap Admin.
	var role string
	var status string

	err := db.QueryRow(`
		SELECT role, status
		FROM users
		WHERE id = ?
	`, "legacy-admin").Scan(&role, &status)
	if err != nil {
		t.Fatalf("get migrated user: %v", err)
	}

	if role != "ADMIN" {
		t.Fatalf("expected ADMIN, got %q", role)
	}

	if status != "ACTIVE" {
		t.Fatalf("expected ACTIVE, got %q", status)
	}

	// Vault encrypted material must remain unchanged.
	var userID string
	var encryptedMasterKey []byte
	var masterKeyNonce []byte
	var kdfSalt []byte
	var recoveryCiphertext []byte
	var recoveryNonce []byte
	var recoverySalt []byte

	err = db.QueryRow(`
		SELECT
			user_id,
			encrypted_master_key,
			master_key_nonce,
			kdf_salt,
			recovery_encrypted_master_key,
			recovery_nonce,
			recovery_salt
		FROM vault_metadata
	`).Scan(
		&userID,
		&encryptedMasterKey,
		&masterKeyNonce,
		&kdfSalt,
		&recoveryCiphertext,
		&recoveryNonce,
		&recoverySalt,
	)
	if err != nil {
		t.Fatalf("get migrated Vault metadata: %v", err)
	}

	if userID != "legacy-admin" {
		t.Fatalf("unexpected Vault owner: %q", userID)
	}

	assertBytesEqual(
		t,
		encryptedMasterKey,
		[]byte("legacy-master-key-ciphertext"),
		"encrypted Master Key",
	)

	assertBytesEqual(
		t,
		masterKeyNonce,
		[]byte("legacy-master-key-nonce"),
		"Master Key nonce",
	)

	assertBytesEqual(
		t,
		kdfSalt,
		[]byte("legacy-kdf-salt"),
		"KDF salt",
	)

	assertBytesEqual(
		t,
		recoveryCiphertext,
		[]byte("legacy-recovery-ciphertext"),
		"recovery ciphertext",
	)

	assertBytesEqual(
		t,
		recoveryNonce,
		[]byte("legacy-recovery-nonce"),
		"recovery nonce",
	)

	assertBytesEqual(
		t,
		recoverySalt,
		[]byte("legacy-recovery-salt"),
		"recovery salt",
	)

	// File encryption metadata must remain unchanged.
	var storageKey string
	var wrappedDEK []byte
	var dekNonce []byte
	var fileOwner string

	err = db.QueryRow(`
		SELECT
			storage_key,
			wrapped_dek,
			dek_nonce,
			user_id
		FROM files
		WHERE file_id = ?
	`, "legacy-file-id").Scan(
		&storageKey,
		&wrappedDEK,
		&dekNonce,
		&fileOwner,
	)
	if err != nil {
		t.Fatalf("get migrated file: %v", err)
	}

	if storageKey != "opaque-storage-key" {
		t.Fatalf("storage key changed: %q", storageKey)
	}

	if fileOwner != "legacy-admin" {
		t.Fatalf("unexpected file owner: %q", fileOwner)
	}

	assertBytesEqual(
		t,
		wrappedDEK,
		[]byte("legacy-wrapped-dek"),
		"wrapped DEK",
	)

	assertBytesEqual(
		t,
		dekNonce,
		[]byte("legacy-dek-nonce"),
		"DEK nonce",
	)

	// Existing folder ownership must remain unchanged.
	var folderOwner string

	err = db.QueryRow(`
		SELECT user_id
		FROM folders
		WHERE id = 1
	`).Scan(&folderOwner)
	if err != nil {
		t.Fatalf("get migrated folder: %v", err)
	}

	if folderOwner != "legacy-admin" {
		t.Fatalf("unexpected folder owner: %q", folderOwner)
	}

	// Existing sessions must be revoked.
	var revokedAt sql.NullString

	err = db.QueryRow(`
		SELECT revoked_at
		FROM sessions
		WHERE id = ?
	`, "legacy-session").Scan(&revokedAt)
	if err != nil {
		t.Fatalf("get migrated session: %v", err)
	}

	if !revokedAt.Valid {
		t.Fatal("legacy session was not revoked")
	}

	if err := checkForeignKeys(t, db); err != nil {
		t.Fatal(err)
	}
}

func TestMigration005RejectsSecondAdmin(t *testing.T) {
	db := newMigration005TestDB(t)

	prepareSchemaBefore005(t, db)
	seedLegacySingleUserData(t, db)
	applyMigration005(t, db)

	_, err := db.Exec(`
		INSERT INTO users (
			id,
			username,
			password_hash,
			password_salt,
			role,
			status
		)
		VALUES (?, ?, ?, ?, 'ADMIN', 'ACTIVE')
	`,
		"admin-2",
		"admin2",
		"hash",
		[]byte("salt"),
	)

	if err == nil {
		t.Fatal("expected database to reject a second ADMIN")
	}
}

func TestMigration005EnforcesOwnership(t *testing.T) {
	db := newMigration005TestDB(t)

	prepareSchemaBefore005(t, db)
	seedLegacySingleUserData(t, db)
	applyMigration005(t, db)

	// Create a second USER.
	_, err := db.Exec(`
		INSERT INTO users (
			id,
			username,
			password_hash,
			password_salt
		)
		VALUES (?, ?, ?, ?)
	`,
		"user-b",
		"userb",
		"hash",
		[]byte("salt"),
	)
	if err != nil {
		t.Fatalf("insert second user: %v", err)
	}

	// Create a root folder owned by User B.
	_, err = db.Exec(`
		INSERT INTO folders (
			name,
			user_id
		)
		VALUES (?, ?)
	`,
		"User B Documents",
		"user-b",
	)
	if err != nil {
		t.Fatalf("insert User B folder: %v", err)
	}

	// User A cannot create a child folder under User B's folder.
	_, err = db.Exec(`
		INSERT INTO folders (
			name,
			parent_folder_id,
			user_id
		)
		VALUES (?, ?, ?)
	`,
		"Cross-owner folder",
		2,
		"legacy-admin",
	)
	if err == nil {
		t.Fatal("expected cross-owner parent folder insert to fail")
	}

	// Folder ownership cannot be changed.
	_, err = db.Exec(`
		UPDATE folders
		SET user_id = ?
		WHERE id = 1
	`, "user-b")
	if err == nil {
		t.Fatal("expected folder ownership update to fail")
	}

	// File ownership cannot be changed.
	_, err = db.Exec(`
		UPDATE files
		SET user_id = ?
		WHERE file_id = ?
	`, "user-b", "legacy-file-id")
	if err == nil {
		t.Fatal("expected file ownership update to fail")
	}

	// User A cannot attach a file to User B's folder.
	_, err = db.Exec(`
		INSERT INTO files (
			original_name,
			storage_key,
			folder_id,
			user_id
		)
		VALUES (?, ?, ?, ?)
	`,
		"cross-owner.txt",
		"cross-owner-storage-key",
		2,
		"legacy-admin",
	)
	if err == nil {
		t.Fatal("expected cross-owner file insert to fail")
	}
}

func TestMigration005RejectsInconsistentLegacyState(t *testing.T) {
	db := newMigration005TestDB(t)

	prepareSchemaBefore005(t, db)

	// A user without a Vault is not a valid legacy initialized state.
	_, err := db.Exec(`
		INSERT INTO users (
			id,
			username,
			password_hash,
			password_salt
		)
		VALUES (?, ?, ?, ?)
	`,
		"orphan-user",
		"orphan",
		"hash",
		[]byte("salt"),
	)
	if err != nil {
		t.Fatal(err)
	}

	query, err := migrationFS.ReadFile(
		"migrations/005_multi_user_schema.sql",
	)
	if err != nil {
		t.Fatal(err)
	}

	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}

	_, execErr := tx.Exec(string(query))
	_ = tx.Rollback()

	if execErr == nil {
		t.Fatal("expected migration to reject inconsistent legacy state")
	}
}

func checkForeignKeys(t *testing.T, db *sql.DB) error {
	t.Helper()

	rows, err := db.Query(`PRAGMA foreign_key_check`)
	if err != nil {
		return fmt.Errorf("run foreign key check: %w", err)
	}
	defer rows.Close()

	if rows.Next() {
		var table string
		var rowID sql.NullInt64
		var parent string
		var fkID int

		if err := rows.Scan(&table, &rowID, &parent, &fkID); err != nil {
			return err
		}

		return fmt.Errorf(
			"foreign key violation: table=%s row=%v parent=%s fk=%d",
			table,
			rowID,
			parent,
			fkID,
		)
	}

	if err := rows.Err(); err != nil {
		return err
	}

	return nil
}

func assertBytesEqual(
	t *testing.T,
	got []byte,
	want []byte,
	field string,
) {
	t.Helper()

	if !bytes.Equal(got, want) {
		t.Errorf("%s changed: got %x, want %x", field, got, want)
	}
}

// Keep errors imported for compile-time readability in migration tests.
var _ = errors.Is
