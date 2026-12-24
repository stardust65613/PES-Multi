package auth

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

var (
	ErrAlreadyInitialized = errors.New("PES is already initialized")
	ErrNotInitialized     = errors.New("PES is not initialized")
	ErrUserNotFound       = errors.New("user not found")
	ErrUserNotActive      = errors.New("user account is not active")
	ErrSessionNotFound    = errors.New("session not found")
)

type Repository struct {
	db *sql.DB
}

func NewRepository(db *sql.DB) *Repository {
	return &Repository{db: db}
}

type Session struct {
	ID             string
	UserID         string
	TokenHash      string
	ExpiresAt      string
	CreatedAt      string
	LastActivityAt string
	RevokedAt      sql.NullString
}

type User struct {
	ID           string
	Username     string
	PasswordHash string
	PasswordSalt []byte

	Role       string
	Status     string
	DisabledAt sql.NullString

	CreatedAt string
	UpdatedAt string
}

type VaultMetadata struct {
	UserID string

	EncryptedMasterKey []byte
	MasterKeyNonce     []byte
	KDFAlgorithm       string
	KDFSalt            []byte
	KDFMemory          uint32
	KDFIterations      uint32
	KDFParallelism     uint8
	KeyVersion         int

	RecoveryEncryptedMasterKey []byte
	RecoveryNonce              []byte
	RecoverySalt               []byte

	RecoveryKDFMemory      uint32
	RecoveryKDFIterations  uint32
	RecoveryKDFParallelism uint8

	CreatedAt string
	UpdatedAt string
}

// IsInitialized reports whether an administrator or Vault already exists.
func (r *Repository) IsInitialized(
	ctx context.Context,
) (bool, error) {
	var initialized bool

	err := r.db.QueryRowContext(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM users
		) OR EXISTS (
			SELECT 1 FROM vault_metadata
		)
	`).Scan(&initialized)

	if err != nil {
		return false, fmt.Errorf("check initialization: %w", err)
	}

	return initialized, nil
}

// CreateInitialAdmin atomically creates the Bootstrap Admin
// and its initial per-user Vault metadata.
func (r *Repository) CreateInitialAdmin(
	ctx context.Context,
	user User,
	metadata VaultMetadata,
) error {
	if user.ID == "" ||
		user.Username == "" ||
		user.PasswordHash == "" ||
		len(user.PasswordSalt) == 0 {
		return errors.New("invalid initial administrator data")
	}

	if len(metadata.EncryptedMasterKey) == 0 ||
		len(metadata.MasterKeyNonce) == 0 ||
		len(metadata.KDFSalt) == 0 ||
		len(metadata.RecoveryEncryptedMasterKey) == 0 ||
		len(metadata.RecoveryNonce) == 0 ||
		len(metadata.RecoverySalt) == 0 ||
		metadata.RecoveryKDFMemory == 0 ||
		metadata.RecoveryKDFIterations == 0 ||
		metadata.RecoveryKDFParallelism == 0 {
		return errors.New("invalid Vault metadata")
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin initialization transaction: %w", err)
	}
	defer tx.Rollback()

	var initialized bool

	err = tx.QueryRowContext(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM users
		) OR EXISTS (
			SELECT 1 FROM vault_metadata
		)
	`).Scan(&initialized)

	if err != nil {
		return fmt.Errorf("check existing initialization: %w", err)
	}

	if initialized {
		return ErrAlreadyInitialized
	}

	_, err = tx.ExecContext(ctx, `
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
		user.ID,
		user.Username,
		user.PasswordHash,
		user.PasswordSalt,
	)
	if err != nil {
		return fmt.Errorf("create administrator: %w", err)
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
		user.ID,
		metadata.EncryptedMasterKey,
		metadata.MasterKeyNonce,
		metadata.KDFAlgorithm,
		metadata.KDFSalt,
		metadata.KDFMemory,
		metadata.KDFIterations,
		metadata.KDFParallelism,
		metadata.KeyVersion,
		metadata.RecoveryEncryptedMasterKey,
		metadata.RecoveryNonce,
		metadata.RecoverySalt,
		metadata.RecoveryKDFMemory,
		metadata.RecoveryKDFIterations,
		metadata.RecoveryKDFParallelism,
	)
	if err != nil {
		return fmt.Errorf("create Vault metadata: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit initialization: %w", err)
	}

	return nil
}

// GetUserByUsername retrieves a user by username.
func (r *Repository) GetUserByUsername(
	ctx context.Context,
	username string,
) (*User, error) {
	var user User

	err := r.db.QueryRowContext(ctx, `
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
		WHERE username = ?
	`, username).Scan(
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

	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrUserNotFound
	}

	if err != nil {
		return nil, fmt.Errorf("get user: %w", err)
	}

	return &user, nil
}

// GetUserByID retrieves a user by ID.
func (r *Repository) GetUserByID(
	ctx context.Context,
	userID string,
) (*User, error) {
	var user User

	err := r.db.QueryRowContext(ctx, `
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
	`, userID).Scan(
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

	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrUserNotFound
	}

	if err != nil {
		return nil, fmt.Errorf("get user by ID: %w", err)
	}

	return &user, nil
}

// GetVaultMetadata is retained temporarily for existing
// single-Admin authentication and recovery flows.
//
// IMPORTANT:
// Multi-user authentication must use GetVaultMetadataForUser.
// This compatibility method always resolves the Bootstrap Admin Vault.
func (r *Repository) GetVaultMetadata(
	ctx context.Context,
) (*VaultMetadata, error) {
	var adminID string

	err := r.db.QueryRowContext(ctx, `
		SELECT id
		FROM users
		WHERE role = 'ADMIN'
		LIMIT 1
	`).Scan(&adminID)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotInitialized
	}

	if err != nil {
		return nil, fmt.Errorf("get Bootstrap Admin ID: %w", err)
	}

	return r.GetVaultMetadataForUser(ctx, adminID)
}

// GetVaultMetadataForUser retrieves the Vault metadata
// belonging to exactly one user.
func (r *Repository) GetVaultMetadataForUser(
	ctx context.Context,
	userID string,
) (*VaultMetadata, error) {
	if userID == "" {
		return nil, errors.New("user ID is required")
	}

	var metadata VaultMetadata
	metadata.UserID = userID

	err := r.db.QueryRowContext(ctx, `
		SELECT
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
			recovery_kdf_parallelism,
			created_at,
			updated_at
		FROM vault_metadata
		WHERE user_id = ?
	`, userID).Scan(
		&metadata.UserID,
		&metadata.EncryptedMasterKey,
		&metadata.MasterKeyNonce,
		&metadata.KDFAlgorithm,
		&metadata.KDFSalt,
		&metadata.KDFMemory,
		&metadata.KDFIterations,
		&metadata.KDFParallelism,
		&metadata.KeyVersion,
		&metadata.RecoveryEncryptedMasterKey,
		&metadata.RecoveryNonce,
		&metadata.RecoverySalt,
		&metadata.RecoveryKDFMemory,
		&metadata.RecoveryKDFIterations,
		&metadata.RecoveryKDFParallelism,
		&metadata.CreatedAt,
		&metadata.UpdatedAt,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotInitialized
	}

	if err != nil {
		return nil, fmt.Errorf("get Vault metadata for user: %w", err)
	}

	return &metadata, nil
}

// CreateSession creates a session only for an ACTIVE user.
func (r *Repository) CreateSession(
	ctx context.Context,
	session Session,
) error {
	if session.ID == "" ||
		session.UserID == "" ||
		session.TokenHash == "" ||
		session.ExpiresAt == "" {
		return errors.New("invalid session data")
	}

	result, err := r.db.ExecContext(ctx, `
		INSERT INTO sessions (
			id,
			user_id,
			token_hash,
			expires_at
		)
		SELECT ?, u.id, ?, ?
		FROM users u
		WHERE u.id = ?
			AND u.status = 'ACTIVE'
	`,
		session.ID,
		session.TokenHash,
		session.ExpiresAt,
		session.UserID,
	)

	if err != nil {
		return fmt.Errorf("create session: %w", err)
	}

	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("check session creation: %w", err)
	}

	if rows != 1 {
		return ErrUserNotActive
	}

	return nil
}

// GetActiveSession retrieves a valid session belonging to an ACTIVE user.
func (r *Repository) GetActiveSession(
	ctx context.Context,
	tokenHash string,
) (*Session, error) {
	var session Session

	err := r.db.QueryRowContext(ctx, `
		SELECT
			s.id,
			s.user_id,
			s.token_hash,
			s.expires_at,
			s.created_at,
			s.last_activity_at,
			s.revoked_at
		FROM sessions s
		INNER JOIN users u
			ON u.id = s.user_id
		WHERE s.token_hash = ?
			AND s.revoked_at IS NULL
			AND s.expires_at > CURRENT_TIMESTAMP
			AND u.status = 'ACTIVE'
	`, tokenHash).Scan(
		&session.ID,
		&session.UserID,
		&session.TokenHash,
		&session.ExpiresAt,
		&session.CreatedAt,
		&session.LastActivityAt,
		&session.RevokedAt,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrSessionNotFound
	}

	if err != nil {
		return nil, fmt.Errorf("get active session: %w", err)
	}

	return &session, nil
}

// RevokeSession revokes one session using its token hash.
func (r *Repository) RevokeSession(
	ctx context.Context,
	tokenHash string,
) error {
	_, err := r.db.ExecContext(ctx, `
		UPDATE sessions
		SET revoked_at = CURRENT_TIMESTAMP
		WHERE token_hash = ?
			AND revoked_at IS NULL
	`, tokenHash)

	if err != nil {
		return fmt.Errorf("revoke session: %w", err)
	}

	return nil
}

// CountActiveSessions counts all valid sessions.
func (r *Repository) CountActiveSessions(
	ctx context.Context,
) (int, error) {
	var count int

	err := r.db.QueryRowContext(ctx, `
		SELECT COUNT(*)
		FROM sessions s
		INNER JOIN users u
			ON u.id = s.user_id
		WHERE s.revoked_at IS NULL
			AND s.expires_at > CURRENT_TIMESTAMP
			AND u.status = 'ACTIVE'
	`).Scan(&count)

	if err != nil {
		return 0, fmt.Errorf("count active sessions: %w", err)
	}

	return count, nil
}

// CountActiveSessionsForUser counts valid sessions belonging
// to exactly one ACTIVE user.
func (r *Repository) CountActiveSessionsForUser(
	ctx context.Context,
	userID string,
) (int, error) {
	if userID == "" {
		return 0, errors.New("user ID is required")
	}

	var count int

	err := r.db.QueryRowContext(ctx, `
		SELECT COUNT(*)
		FROM sessions s
		INNER JOIN users u
			ON u.id = s.user_id
		WHERE s.user_id = ?
			AND s.revoked_at IS NULL
			AND s.expires_at > CURRENT_TIMESTAMP
			AND u.status = 'ACTIVE'
	`, userID).Scan(&count)

	if err != nil {
		return 0, fmt.Errorf(
			"count active sessions for user: %w",
			err,
		)
	}

	return count, nil
}

// RevokeAllSessions revokes every session.
func (r *Repository) RevokeAllSessions(
	ctx context.Context,
) error {
	_, err := r.db.ExecContext(ctx, `
		UPDATE sessions
		SET revoked_at = CURRENT_TIMESTAMP
		WHERE revoked_at IS NULL
	`)

	if err != nil {
		return fmt.Errorf("revoke all sessions: %w", err)
	}

	return nil
}

// UpdateSessionActivity updates the last activity timestamp.
func (r *Repository) UpdateSessionActivity(
	ctx context.Context,
	tokenHash string,
) error {
	result, err := r.db.ExecContext(ctx, `
		UPDATE sessions
		SET last_activity_at = CURRENT_TIMESTAMP
		WHERE token_hash = ?
			AND revoked_at IS NULL
			AND expires_at > CURRENT_TIMESTAMP
			AND EXISTS (
				SELECT 1
				FROM users u
				WHERE u.id = sessions.user_id
					AND u.status = 'ACTIVE'
			)
	`, tokenHash)

	if err != nil {
		return fmt.Errorf("update session activity: %w", err)
	}

	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("check session activity update: %w", err)
	}

	if rows == 0 {
		return ErrSessionNotFound
	}

	return nil
}

// UpdateCredentialsAfterRecovery atomically updates the password,
// re-wraps the same Master Key, and revokes all active sessions.
//
// The Vault update is scoped to userID.
func (r *Repository) UpdateCredentialsAfterRecovery(
	ctx context.Context,
	userID string,
	passwordHash string,
	passwordSalt []byte,
	metadata VaultMetadata,
) error {
	if userID == "" ||
		passwordHash == "" ||
		len(passwordSalt) == 0 {
		return errors.New("invalid recovery credentials")
	}

	if len(metadata.EncryptedMasterKey) == 0 ||
		len(metadata.MasterKeyNonce) == 0 ||
		len(metadata.KDFSalt) == 0 {
		return errors.New("invalid recovered Vault metadata")
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin recovery transaction: %w", err)
	}
	defer tx.Rollback()

	// 0. Verify that the account is still ACTIVE inside the transaction.
	var status string

	err = tx.QueryRowContext(ctx, `
		SELECT status
		FROM users
		WHERE id = ?
	`, userID).Scan(&status)

	if errors.Is(err, sql.ErrNoRows) {
		return ErrUserNotFound
	}
	if err != nil {
		return fmt.Errorf("check recovery account status: %w", err)
	}
	if status != "ACTIVE" {
		return ErrUserNotActive
	}

	// 1. Update password verifier.
	// Keep the status condition in the UPDATE as an additional safeguard.
	result, err := tx.ExecContext(ctx, `
		UPDATE users
		SET
			password_hash = ?,
			password_salt = ?,
			updated_at = CURRENT_TIMESTAMP
		WHERE id = ?
			AND status = 'ACTIVE'
	`,
		passwordHash,
		passwordSalt,
		userID,
	)
	if err != nil {
		return fmt.Errorf("update recovered password: %w", err)
	}

	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("check password update: %w", err)
	}

	if rows != 1 {
		return ErrUserNotActive
	}

	// 2. Re-wrap the same Master Key for this user only.
	// Recovery metadata remains unchanged.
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
		metadata.EncryptedMasterKey,
		metadata.MasterKeyNonce,
		metadata.KDFAlgorithm,
		metadata.KDFSalt,
		metadata.KDFMemory,
		metadata.KDFIterations,
		metadata.KDFParallelism,
		userID,
	)
	if err != nil {
		return fmt.Errorf("update recovered Vault metadata: %w", err)
	}

	rows, err = result.RowsAffected()
	if err != nil {
		return fmt.Errorf("check Vault metadata update: %w", err)
	}

	if rows != 1 {
		return ErrNotInitialized
	}

	// 3. Revoke all sessions belonging to this user.
	_, err = tx.ExecContext(ctx, `
		UPDATE sessions
		SET revoked_at = CURRENT_TIMESTAMP
		WHERE user_id = ?
			AND revoked_at IS NULL
	`, userID)
	if err != nil {
		return fmt.Errorf("revoke sessions after recovery: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit recovery transaction: %w", err)
	}

	return nil
}
