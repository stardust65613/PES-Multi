package auth

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"pes/backend/internal/audit"
)

// UpdatePasswordAfterChange atomically replaces the password verifier and
// password-derived Vault wrapping, revokes every session for that user, and
// records a non-secret audit event. Recovery material is left untouched.
func (r *Repository) UpdatePasswordAfterChange(
	ctx context.Context,
	record PasswordChangeRecord,
) error {
	if record.UserID == "" ||
		record.PasswordHash == "" ||
		len(record.PasswordSalt) == 0 {
		return ErrInvalidPasswordChangeInput
	}

	if len(record.Metadata.EncryptedMasterKey) == 0 ||
		len(record.Metadata.MasterKeyNonce) == 0 ||
		record.Metadata.KDFAlgorithm == "" ||
		len(record.Metadata.KDFSalt) == 0 ||
		record.Metadata.KDFMemory == 0 ||
		record.Metadata.KDFIterations == 0 ||
		record.Metadata.KDFParallelism == 0 {
		return errors.New("invalid changed password Vault metadata")
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin password change transaction: %w", err)
	}
	defer tx.Rollback()

	user, err := scanUser(tx.QueryRowContext(ctx, `
		SELECT
			id,
			username,
			password_hash,
			password_salt,
			role,
			status,
			disabled_at,
			created_at,
			updated_at
		FROM users
		WHERE id = ?
	`, record.UserID))
	if errors.Is(err, sql.ErrNoRows) {
		return ErrUserNotFound
	}
	if err != nil {
		return fmt.Errorf("check password change user: %w", err)
	}

	if user.Status != "ACTIVE" {
		return ErrUserNotActive
	}
	if record.ExpectedPasswordHash != "" &&
		user.PasswordHash != record.ExpectedPasswordHash {
		return ErrInvalidCurrentPassword
	}

	result, err := tx.ExecContext(ctx, `
		UPDATE users
		SET
			password_hash = ?,
			password_salt = ?,
			updated_at = CURRENT_TIMESTAMP
		WHERE id = ?
			AND status = 'ACTIVE'
			AND password_hash = ?
	`,
		record.PasswordHash,
		record.PasswordSalt,
		record.UserID,
		user.PasswordHash,
	)
	if err != nil {
		return fmt.Errorf("update changed password: %w", err)
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("check password update: %w", err)
	}
	if rows != 1 {
		return ErrInvalidCurrentPassword
	}

	result, err = tx.ExecContext(ctx, `
		UPDATE vault_metadata
		SET
			encrypted_master_key = ?,
			master_key_nonce = ?,
			kdf_algorithm = ?,
			kdf_salt = ?,
			kdf_memory = ?,
			kdf_iterations = ?,
			kdf_parallelism = ?,
			updated_at = CURRENT_TIMESTAMP
		WHERE user_id = ?
	`,
		record.Metadata.EncryptedMasterKey,
		record.Metadata.MasterKeyNonce,
		record.Metadata.KDFAlgorithm,
		record.Metadata.KDFSalt,
		record.Metadata.KDFMemory,
		record.Metadata.KDFIterations,
		record.Metadata.KDFParallelism,
		record.UserID,
	)
	if err != nil {
		return fmt.Errorf("update changed password Vault metadata: %w", err)
	}
	rows, err = result.RowsAffected()
	if err != nil {
		return fmt.Errorf("check changed Vault metadata update: %w", err)
	}
	if rows != 1 {
		return ErrNotInitialized
	}

	result, err = tx.ExecContext(ctx, `
		UPDATE sessions
		SET revoked_at = CURRENT_TIMESTAMP
		WHERE user_id = ?
			AND revoked_at IS NULL
	`, record.UserID)
	if err != nil {
		return fmt.Errorf("revoke sessions after password change: %w", err)
	}
	revoked, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("check password change session revocation: %w", err)
	}

	err = audit.Write(ctx, tx, audit.Entry{
		ActorUserID:  &record.UserID,
		TargetUserID: &record.UserID,
		Action:       "user.password_change",
		ResourceType: "user",
		ResourceID:   record.UserID,
		Details: map[string]any{
			"revoked_sessions": revoked,
		},
	})
	if err != nil {
		return err
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit password change transaction: %w", err)
	}

	return nil
}
