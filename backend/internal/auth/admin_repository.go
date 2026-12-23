package auth

import (
	"context"
	"crypto/subtle"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"pes/backend/internal/audit"
)

type rowScanner interface {
	Scan(dest ...any) error
}

func scanInvitation(row rowScanner) (*Invitation, error) {
	var invitation Invitation
	var redeemedAt sql.NullString
	var revokedAt sql.NullString

	err := row.Scan(
		&invitation.ID,
		&invitation.UserID,
		&invitation.TokenHash,
		&invitation.CreatedBy,
		&invitation.ExpiresAt,
		&redeemedAt,
		&revokedAt,
		&invitation.CreatedAt,
	)
	if err != nil {
		return nil, err
	}

	invitation.RedeemedAt = redeemedAt.String
	invitation.RevokedAt = revokedAt.String

	return &invitation, nil
}

func scanUser(row rowScanner) (*User, error) {
	var user User

	err := row.Scan(
		&user.ID,
		&user.Username,
		&user.PasswordHash,
		&user.PasswordSalt,
		&user.Role,
		&user.Status,
		&user.DisabledAt,
		&user.CreatedAt,
		&user.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}

	return &user, nil
}

func ensureAdminTx(
	ctx context.Context,
	tx *sql.Tx,
	actorUserID string,
) error {
	if strings.TrimSpace(actorUserID) == "" {
		return ErrAdminRequired
	}

	var role string
	var status string

	err := tx.QueryRowContext(ctx, `
		SELECT role, status
		FROM users
		WHERE id = ?
	`, actorUserID).Scan(&role, &status)

	if errors.Is(err, sql.ErrNoRows) {
		return ErrAdminRequired
	}
	if err != nil {
		return fmt.Errorf("check acting administrator: %w", err)
	}

	if role != "ADMIN" || status != "ACTIVE" {
		return ErrAdminRequired
	}

	return nil
}

// CreateManagedUser atomically creates one PENDING USER account.
// The caller cannot supply role, status, or credentials through this path.
func (r *Repository) CreateManagedUser(
	ctx context.Context,
	actorUserID string,
	user User,
) (*User, error) {
	if user.ID == "" || validateUsername(user.Username) != nil {
		return nil, ErrInvalidUsername
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin create user transaction: %w", err)
	}
	defer tx.Rollback()

	if err := ensureAdminTx(ctx, tx, actorUserID); err != nil {
		return nil, err
	}

	_, err = tx.ExecContext(ctx, `
		INSERT INTO users (
			id,
			username,
			password_hash,
			password_salt,
			role,
			status,
			disabled_at
		)
		VALUES (?, ?, '', ?, 'USER', 'PENDING', NULL)
	`,
		user.ID,
		user.Username,
		[]byte{},
	)
	if err != nil {
		if isUniqueConstraintOn(err, "users.username") {
			return nil, ErrUsernameTaken
		}
		return nil, fmt.Errorf("create user account: %w", err)
	}

	created, err := scanUser(tx.QueryRowContext(ctx, `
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
	`, user.ID))
	if err != nil {
		return nil, fmt.Errorf("read created user: %w", err)
	}

	err = audit.Write(ctx, tx, audit.Entry{
		ActorUserID:  &actorUserID,
		TargetUserID: &created.ID,
		Action:       "user.create",
		ResourceType: "user",
		ResourceID:   created.ID,
		Details: map[string]any{
			"username": created.Username,
			"role":     created.Role,
			"status":   created.Status,
		},
	})
	if err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit create user transaction: %w", err)
	}

	return created, nil
}

// CreateInvitation atomically creates an invitation for one PENDING USER.
func (r *Repository) CreateInvitation(
	ctx context.Context,
	actorUserID string,
	invitation Invitation,
) (*Invitation, error) {
	if invitation.ID == "" ||
		invitation.UserID == "" ||
		invitation.TokenHash == "" ||
		invitation.ExpiresAt == "" {
		return nil, errors.New("invalid invitation data")
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin create invitation transaction: %w", err)
	}
	defer tx.Rollback()

	if err := ensureAdminTx(ctx, tx, actorUserID); err != nil {
		return nil, err
	}

	var targetStatus string
	err = tx.QueryRowContext(ctx, `
		SELECT status
		FROM users
		WHERE id = ?
	`, invitation.UserID).Scan(&targetStatus)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrUserNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("check invitation user: %w", err)
	}
	if targetStatus != "PENDING" {
		return nil, ErrTargetUserNotPending
	}

	var existing bool
	err = tx.QueryRowContext(ctx, `
		SELECT EXISTS (
			SELECT 1
			FROM invitations
			WHERE user_id = ?
				AND redeemed_at IS NULL
				AND revoked_at IS NULL
		)
	`, invitation.UserID).Scan(&existing)
	if err != nil {
		return nil, fmt.Errorf("check outstanding invitation: %w", err)
	}
	if existing {
		return nil, ErrInvitationExists
	}

	_, err = tx.ExecContext(ctx, `
		INSERT INTO invitations (
			id,
			user_id,
			token_hash,
			created_by,
			expires_at
		)
		VALUES (?, ?, ?, ?, ?)
	`,
		invitation.ID,
		invitation.UserID,
		invitation.TokenHash,
		actorUserID,
		invitation.ExpiresAt,
	)
	if err != nil {
		if isUniqueConstraintOn(err, "invitations.user_id") {
			return nil, ErrInvitationExists
		}
		return nil, fmt.Errorf("create invitation: %w", err)
	}

	created, err := scanInvitation(tx.QueryRowContext(ctx, `
		SELECT
			id,
			user_id,
			token_hash,
			created_by,
			expires_at,
			redeemed_at,
			revoked_at,
			created_at
		FROM invitations
		WHERE id = ?
	`, invitation.ID))
	if err != nil {
		return nil, fmt.Errorf("read created invitation: %w", err)
	}

	err = audit.Write(ctx, tx, audit.Entry{
		ActorUserID:  &actorUserID,
		TargetUserID: &created.UserID,
		Action:       "invitation.create",
		ResourceType: "invitation",
		ResourceID:   created.ID,
		Details: map[string]any{
			"expires_at": created.ExpiresAt,
		},
	})
	if err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit create invitation transaction: %w", err)
	}

	return created, nil
}

// GetInvitationByTokenHash retrieves one invitation by its stored token hash.
func (r *Repository) GetInvitationByTokenHash(
	ctx context.Context,
	tokenHash string,
) (*Invitation, error) {
	if tokenHash == "" {
		return nil, ErrInvitationNotFound
	}

	invitation, err := scanInvitation(r.db.QueryRowContext(ctx, `
		SELECT
			id,
			user_id,
			token_hash,
			created_by,
			expires_at,
			redeemed_at,
			revoked_at,
			created_at
		FROM invitations
		WHERE token_hash = ?
	`, tokenHash))

	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrInvitationNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get invitation by token hash: %w", err)
	}

	return invitation, nil
}

// ListInvitationsForUser returns invitation metadata for one USER.
func (r *Repository) ListInvitationsForUser(
	ctx context.Context,
	actorUserID string,
	userID string,
) ([]Invitation, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin list invitations transaction: %w", err)
	}
	defer tx.Rollback()

	if err := ensureAdminTx(ctx, tx, actorUserID); err != nil {
		return nil, err
	}

	var exists bool
	if err := tx.QueryRowContext(ctx, `
		SELECT EXISTS (SELECT 1 FROM users WHERE id = ?)
	`, userID).Scan(&exists); err != nil {
		return nil, fmt.Errorf("check invitation user: %w", err)
	}
	if !exists {
		return nil, ErrUserNotFound
	}

	rows, err := tx.QueryContext(ctx, `
		SELECT
			id,
			user_id,
			token_hash,
			created_by,
			expires_at,
			redeemed_at,
			revoked_at,
			created_at
		FROM invitations
		WHERE user_id = ?
		ORDER BY created_at DESC, id DESC
	`, userID)
	if err != nil {
		return nil, fmt.Errorf("list invitations: %w", err)
	}
	defer rows.Close()

	invitations := make([]Invitation, 0)

	for rows.Next() {
		invitation, err := scanInvitation(rows)
		if err != nil {
			return nil, fmt.Errorf("scan invitation: %w", err)
		}
		invitations = append(invitations, *invitation)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate invitations: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit list invitations transaction: %w", err)
	}

	return invitations, nil
}

// RevokeInvitation revokes one outstanding invitation without deleting it.
func (r *Repository) RevokeInvitation(
	ctx context.Context,
	actorUserID string,
	invitationID string,
) (*Invitation, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin revoke invitation transaction: %w", err)
	}
	defer tx.Rollback()

	if err := ensureAdminTx(ctx, tx, actorUserID); err != nil {
		return nil, err
	}

	invitation, err := scanInvitation(tx.QueryRowContext(ctx, `
		SELECT
			id,
			user_id,
			token_hash,
			created_by,
			expires_at,
			redeemed_at,
			revoked_at,
			created_at
		FROM invitations
		WHERE id = ?
	`, invitationID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrInvitationNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get invitation for revocation: %w", err)
	}

	if invitation.RedeemedAt != "" || invitation.RevokedAt != "" {
		return nil, ErrInvitationNotOutstanding
	}

	result, err := tx.ExecContext(ctx, `
		UPDATE invitations
		SET revoked_at = CURRENT_TIMESTAMP
		WHERE id = ?
			AND redeemed_at IS NULL
			AND revoked_at IS NULL
	`, invitationID)
	if err != nil {
		return nil, fmt.Errorf("revoke invitation: %w", err)
	}

	rows, err := result.RowsAffected()
	if err != nil {
		return nil, fmt.Errorf("check invitation revocation: %w", err)
	}
	if rows != 1 {
		return nil, ErrInvitationNotOutstanding
	}

	updated, err := scanInvitation(tx.QueryRowContext(ctx, `
		SELECT
			id,
			user_id,
			token_hash,
			created_by,
			expires_at,
			redeemed_at,
			revoked_at,
			created_at
		FROM invitations
		WHERE id = ?
	`, invitationID))
	if err != nil {
		return nil, fmt.Errorf("read revoked invitation: %w", err)
	}

	err = audit.Write(ctx, tx, audit.Entry{
		ActorUserID:  &actorUserID,
		TargetUserID: &updated.UserID,
		Action:       "invitation.revoke",
		ResourceType: "invitation",
		ResourceID:   updated.ID,
		Details:      map[string]any{},
	})
	if err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit revoke invitation transaction: %w", err)
	}

	return updated, nil
}

// ActivateUser atomically consumes an invitation, activates the USER, stores
// the password verifier, and inserts independent per-user Vault metadata.
func (r *Repository) ActivateUser(
	ctx context.Context,
	record ActivationRecord,
) (*User, error) {
	if record.InvitationID == "" ||
		record.TokenHash == "" ||
		record.UserID == "" ||
		record.PasswordHash == "" ||
		len(record.PasswordSalt) == 0 {
		return nil, ErrInvalidActivationInput
	}

	if len(record.Metadata.EncryptedMasterKey) == 0 ||
		len(record.Metadata.MasterKeyNonce) == 0 ||
		len(record.Metadata.KDFSalt) == 0 ||
		len(record.Metadata.RecoveryEncryptedMasterKey) == 0 ||
		len(record.Metadata.RecoveryNonce) == 0 ||
		len(record.Metadata.RecoverySalt) == 0 ||
		record.Metadata.RecoveryKDFMemory == 0 ||
		record.Metadata.RecoveryKDFIterations == 0 ||
		record.Metadata.RecoveryKDFParallelism == 0 {
		return nil, errors.New("invalid Vault metadata")
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin activation transaction: %w", err)
	}
	defer tx.Rollback()

	invitation, err := scanInvitation(tx.QueryRowContext(ctx, `
		SELECT
			id,
			user_id,
			token_hash,
			created_by,
			expires_at,
			redeemed_at,
			revoked_at,
			created_at
		FROM invitations
		WHERE id = ?
	`, record.InvitationID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrInvitationNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("check activation invitation: %w", err)
	}

	if subtle.ConstantTimeCompare(
		[]byte(invitation.TokenHash),
		[]byte(record.TokenHash),
	) != 1 {
		return nil, ErrInvitationNotFound
	}

	if invitation.UserID != record.UserID {
		return nil, ErrInvitationNotFound
	}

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
		return nil, ErrInvitationUserNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("check activation user: %w", err)
	}

	if err := validateInvitationState(invitation, user, time.Now().UTC()); err != nil {
		return nil, err
	}

	var vaultExists bool
	if err := tx.QueryRowContext(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM vault_metadata WHERE user_id = ?
		)
	`, record.UserID).Scan(&vaultExists); err != nil {
		return nil, fmt.Errorf("check existing user Vault: %w", err)
	}
	if vaultExists {
		return nil, ErrVaultAlreadyExists
	}

	result, err := tx.ExecContext(ctx, `
		UPDATE users
		SET
			password_hash = ?,
			password_salt = ?,
			status = 'ACTIVE',
			disabled_at = NULL,
			updated_at = CURRENT_TIMESTAMP
		WHERE id = ?
			AND role = 'USER'
			AND status = 'PENDING'
	`,
		record.PasswordHash,
		record.PasswordSalt,
		record.UserID,
	)
	if err != nil {
		return nil, fmt.Errorf("activate user account: %w", err)
	}

	rows, err := result.RowsAffected()
	if err != nil {
		return nil, fmt.Errorf("check user activation: %w", err)
	}
	if rows != 1 {
		return nil, ErrInvitationUserNotPending
	}

	_, err = tx.ExecContext(ctx, `
		INSERT INTO vault_metadata (
			user_id,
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
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`,
		record.UserID,
		record.Metadata.EncryptedMasterKey,
		record.Metadata.MasterKeyNonce,
		record.Metadata.KDFAlgorithm,
		record.Metadata.KDFSalt,
		record.Metadata.KDFMemory,
		record.Metadata.KDFIterations,
		record.Metadata.KDFParallelism,
		record.Metadata.KeyVersion,
		record.Metadata.RecoveryEncryptedMasterKey,
		record.Metadata.RecoveryNonce,
		record.Metadata.RecoverySalt,
		record.Metadata.RecoveryKDFMemory,
		record.Metadata.RecoveryKDFIterations,
		record.Metadata.RecoveryKDFParallelism,
	)
	if err != nil {
		return nil, fmt.Errorf("initialize user Vault metadata: %w", err)
	}

	result, err = tx.ExecContext(ctx, `
		UPDATE invitations
		SET redeemed_at = CURRENT_TIMESTAMP
		WHERE id = ?
			AND user_id = ?
			AND redeemed_at IS NULL
			AND revoked_at IS NULL
			AND expires_at > CURRENT_TIMESTAMP
	`,
		record.InvitationID,
		record.UserID,
	)
	if err != nil {
		return nil, fmt.Errorf("redeem invitation: %w", err)
	}

	rows, err = result.RowsAffected()
	if err != nil {
		return nil, fmt.Errorf("check invitation redemption: %w", err)
	}
	if rows != 1 {
		return nil, ErrInvitationNotOutstanding
	}

	err = audit.Write(ctx, tx, audit.Entry{
		ActorUserID:  &record.UserID,
		TargetUserID: &record.UserID,
		Action:       "invitation.redeem",
		ResourceType: "invitation",
		ResourceID:   record.InvitationID,
		Details:      map[string]any{},
	})
	if err != nil {
		return nil, err
	}

	err = audit.Write(ctx, tx, audit.Entry{
		ActorUserID:  &record.UserID,
		TargetUserID: &record.UserID,
		Action:       "user.activate",
		ResourceType: "user",
		ResourceID:   record.UserID,
		Details: map[string]any{
			"role":   "USER",
			"status": "ACTIVE",
		},
	})
	if err != nil {
		return nil, err
	}

	activated, err := scanUser(tx.QueryRowContext(ctx, `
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
	if err != nil {
		return nil, fmt.Errorf("read activated user: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit activation transaction: %w", err)
	}

	return activated, nil
}

// RecordAudit writes one audit event using the existing audit_logs table.
func (r *Repository) RecordAudit(
	ctx context.Context,
	entry audit.Entry,
) error {
	return audit.Write(ctx, r.db, entry)
}

func isUniqueConstraintOn(err error, column string) bool {
	if err == nil {
		return false
	}

	message := strings.ToLower(err.Error())
	return strings.Contains(message, "unique constraint failed") &&
		strings.Contains(message, strings.ToLower(column))
}
