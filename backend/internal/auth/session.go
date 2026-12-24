package auth

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	pescrypto "pes/backend/internal/crypto"

	"github.com/google/uuid"
)

var (
	ErrInvalidCredentials         = errors.New("invalid username or password")
	ErrInvalidSession             = errors.New("invalid or expired session")
	ErrInvalidRecoveryCredentials = errors.New("invalid recovery credentials")
	ErrInvalidRecoveryInput       = errors.New("invalid recovery input")
)

const (
	SessionLifetime  = 24 * time.Hour
	sqliteTimeFormat = "2006-01-02 15:04:05"
)

type AuthRepository interface {
	SetupRepository

	GetUserByUsername(ctx context.Context, username string) (*User, error)
	GetUserByID(ctx context.Context, userID string) (*User, error)

	GetVaultMetadata(ctx context.Context) (*VaultMetadata, error)
	GetVaultMetadataForUser(
		ctx context.Context,
		userID string,
	) (*VaultMetadata, error)

	CreateSession(ctx context.Context, session Session) error
	GetActiveSession(ctx context.Context, tokenHash string) (*Session, error)
	RevokeSession(ctx context.Context, tokenHash string) error

	CountActiveSessions(ctx context.Context) (int, error)
	CountActiveSessionsForUser(ctx context.Context, userID string) (int, error)

	UpdateSessionActivity(ctx context.Context, tokenHash string) error
	UpdateCredentialsAfterRecovery(
		ctx context.Context,
		userID string,
		passwordHash string,
		passwordSalt []byte,
		metadata VaultMetadata,
	) error
}

type LoginInput struct {
	Username string
	Password string
}

type RecoveryInput struct {
	Username    string
	RecoveryKey string
	NewPassword string
}

// Token is internal data. The HTTP handler must set it as a cookie,
// never serialize LoginResult directly as JSON.
type LoginResult struct {
	UserID    string
	Username  string
	Role      string
	Status    string
	Token     string
	ExpiresAt time.Time
}

type MeResult struct {
	UserID        string
	Username      string
	Role          string
	Status        string
	ExpiresAt     string
	VaultUnlocked bool
}

func (s *Service) authRepository() (AuthRepository, error) {
	repo, ok := s.repo.(AuthRepository)
	if !ok {
		return nil, errors.New("repository does not support authentication")
	}

	return repo, nil
}

func (s *Service) Login(
	ctx context.Context,
	input LoginInput,
) (*LoginResult, error) {
	s.authMu.Lock()
	defer s.authMu.Unlock()

	if s.repo == nil || s.vault == nil {
		return nil, errors.New("authentication service unavailable")
	}

	username := input.Username
	if username == "" || input.Password == "" {
		return nil, ErrInvalidCredentials
	}

	repo, err := s.authRepository()
	if err != nil {
		return nil, err
	}

	user, err := repo.GetUserByUsername(ctx, username)
	if errors.Is(err, ErrUserNotFound) {
		return nil, ErrInvalidCredentials
	}
	if err != nil {
		return nil, fmt.Errorf("get login user: %w", err)
	}

	// Only ACTIVE accounts may authenticate.
	// Use a generic credential error to avoid exposing account status.
	if user.Status != "ACTIVE" {
		return nil, ErrInvalidCredentials
	}

	passwordParams := pescrypto.DefaultArgon2Params()

	valid, err := pescrypto.VerifyPassword(
		[]byte(input.Password),
		user.PasswordSalt,
		user.PasswordHash,
		passwordParams,
	)
	if err != nil {
		return nil, fmt.Errorf("verify password: %w", err)
	}
	if !valid {
		return nil, ErrInvalidCredentials
	}

	// Load the Vault belonging to this user only.
	metadata, err := repo.GetVaultMetadataForUser(ctx, user.ID)
	if err != nil {
		return nil, fmt.Errorf("get user Vault metadata: %w", err)
	}

	if metadata.KDFAlgorithm != pescrypto.KDFAlgorithmArgon2id {
		return nil, errors.New("unsupported Vault KDF algorithm")
	}

	kdfParams := pescrypto.Argon2Params{
		Memory:      metadata.KDFMemory,
		Iterations:  metadata.KDFIterations,
		Parallelism: metadata.KDFParallelism,
		KeyLength:   pescrypto.KeySize,
	}

	password := []byte(input.Password)
	defer clearBytes(password)

	kek, err := pescrypto.DeriveKEK(
		password,
		metadata.KDFSalt,
		kdfParams,
	)
	if err != nil {
		return nil, fmt.Errorf("derive KEK: %w", err)
	}
	defer clearBytes(kek)

	masterKey, err := pescrypto.UnwrapMasterKey(
		metadata.EncryptedMasterKey,
		metadata.MasterKeyNonce,
		kek,
	)
	if err != nil {
		return nil, ErrInvalidCredentials
	}
	defer clearBytes(masterKey)

	tokenBytes, err := pescrypto.RandomBytes(32)
	if err != nil {
		return nil, fmt.Errorf("generate session token: %w", err)
	}

	token := base64.RawURLEncoding.EncodeToString(tokenBytes)
	clearBytes(tokenBytes)

	tokenHashBytes := sha256.Sum256([]byte(token))
	tokenHash := hex.EncodeToString(tokenHashBytes[:])

	now := time.Now().UTC()
	expiresAt := now.Add(SessionLifetime)

	session := Session{
		ID:        uuid.NewString(),
		UserID:    user.ID,
		TokenHash: tokenHash,
		ExpiresAt: expiresAt.Format(sqliteTimeFormat),
	}

	// Repository enforces ACTIVE status when creating the session.
	if err := repo.CreateSession(ctx, session); err != nil {
		if errors.Is(err, ErrUserNotActive) {
			return nil, ErrInvalidCredentials
		}
		return nil, fmt.Errorf("create session: %w", err)
	}

	// Unlock only this user's Vault after the session is persisted.
	if err := s.vault.UnlockForUser(user.ID, masterKey); err != nil {
		_ = repo.RevokeSession(ctx, tokenHash)
		return nil, fmt.Errorf("unlock user Vault: %w", err)
	}

	return &LoginResult{
		UserID:    user.ID,
		Username:  user.Username,
		Role:      user.Role,
		Status:    user.Status,
		Token:     token,
		ExpiresAt: expiresAt,
	}, nil
}

func (s *Service) GetMe(
	ctx context.Context,
	token string,
) (*MeResult, error) {
	if token == "" {
		return nil, ErrInvalidSession
	}

	if s.repo == nil || s.vault == nil {
		return nil, errors.New("authentication service unavailable")
	}

	repo, err := s.authRepository()
	if err != nil {
		return nil, err
	}

	tokenHashBytes := sha256.Sum256([]byte(token))
	tokenHash := hex.EncodeToString(tokenHashBytes[:])

	session, err := repo.GetActiveSession(ctx, tokenHash)
	if errors.Is(err, ErrSessionNotFound) {
		return nil, ErrInvalidSession
	}
	if err != nil {
		return nil, fmt.Errorf("get active session: %w", err)
	}

	user, err := repo.GetUserByID(ctx, session.UserID)
	if err != nil {
		return nil, fmt.Errorf("get session user: %w", err)
	}

	// Report the Vault state belonging to the session owner.
	return &MeResult{
		UserID:        user.ID,
		Username:      user.Username,
		Role:          user.Role,
		Status:        user.Status,
		ExpiresAt:     session.ExpiresAt,
		VaultUnlocked: s.vault.IsUnlockedForUser(session.UserID),
	}, nil
}

func (s *Service) Logout(
	ctx context.Context,
	token string,
) error {
	s.authMu.Lock()
	defer s.authMu.Unlock()

	if token == "" {
		return nil
	}

	if s.repo == nil || s.vault == nil {
		return errors.New("authentication service unavailable")
	}

	repo, err := s.authRepository()
	if err != nil {
		return err
	}

	tokenHashBytes := sha256.Sum256([]byte(token))
	tokenHash := hex.EncodeToString(tokenHashBytes[:])

	// Resolve the session before revoking it so we know which
	// user's Vault may need to be locked.
	session, err := repo.GetActiveSession(ctx, tokenHash)
	if errors.Is(err, ErrSessionNotFound) {
		// Preserve idempotent logout behavior.
		return nil
	}
	if err != nil {
		return fmt.Errorf("get session before logout: %w", err)
	}

	if err := repo.RevokeSession(ctx, tokenHash); err != nil {
		return fmt.Errorf("revoke session: %w", err)
	}

	// Count only sessions belonging to the same user.
	activeSessions, err := repo.CountActiveSessionsForUser(
		ctx,
		session.UserID,
	)
	if err != nil {
		return fmt.Errorf("count user active sessions: %w", err)
	}

	// Do not affect any other user's Vault.
	if activeSessions == 0 {
		s.vault.LockUser(session.UserID)
	}

	return nil
}

func (s *Service) Recover(
	ctx context.Context,
	input RecoveryInput,
) error {
	s.authMu.Lock()
	defer s.authMu.Unlock()

	if s.repo == nil || s.vault == nil {
		return errors.New("recovery service unavailable")
	}

	username := strings.TrimSpace(input.Username)

	if username == "" ||
		input.RecoveryKey == "" ||
		len(input.NewPassword) < 8 ||
		len(input.NewPassword) > 1024 {
		return ErrInvalidRecoveryInput
	}

	repo, err := s.authRepository()
	if err != nil {
		return err
	}

	// 1. Find the account.
	user, err := repo.GetUserByUsername(ctx, username)
	if errors.Is(err, ErrUserNotFound) {
		return ErrInvalidRecoveryCredentials
	}
	if err != nil {
		return fmt.Errorf("get recovery user: %w", err)
	}

	// Recovery is allowed only for ACTIVE accounts.
	// PENDING and DISABLED accounts must use their respective
	// account-management workflows instead.
	if user.Status != "ACTIVE" {
		return ErrInvalidRecoveryCredentials
	}

	// 2. Load this user's Vault metadata only.
	metadata, err := repo.GetVaultMetadataForUser(ctx, user.ID)
	if err != nil {
		return fmt.Errorf("get user recovery Vault metadata: %w", err)
	}

	if metadata.KDFAlgorithm != pescrypto.KDFAlgorithmArgon2id {
		return errors.New("unsupported Vault KDF algorithm")
	}

	// 3. Recover the existing Master Key using the Recovery Key.
	recoveryParams := pescrypto.Argon2Params{
		Memory:      metadata.RecoveryKDFMemory,
		Iterations:  metadata.RecoveryKDFIterations,
		Parallelism: metadata.RecoveryKDFParallelism,
		KeyLength:   pescrypto.KeySize,
	}

	masterKey, err := pescrypto.RecoverMasterKey(
		metadata.RecoveryEncryptedMasterKey,
		metadata.RecoveryNonce,
		metadata.RecoverySalt,
		input.RecoveryKey,
		recoveryParams,
	)
	if err != nil {
		return ErrInvalidRecoveryCredentials
	}
	defer clearBytes(masterKey)

	// 4. Generate a new password verifier.
	password := []byte(input.NewPassword)
	defer clearBytes(password)

	passwordParams := pescrypto.DefaultArgon2Params()

	passwordSalt, err := pescrypto.GeneratePasswordSalt()
	if err != nil {
		return fmt.Errorf("generate new password salt: %w", err)
	}
	defer clearBytes(passwordSalt)

	passwordHash, err := pescrypto.HashPassword(
		password,
		passwordSalt,
		passwordParams,
	)
	if err != nil {
		return fmt.Errorf("hash new password: %w", err)
	}

	// 5. Generate a new KEK salt.
	kdfSalt, err := pescrypto.GenerateSalt()
	if err != nil {
		return fmt.Errorf("generate new KEK salt: %w", err)
	}
	defer clearBytes(kdfSalt)

	// 6. Derive a new KEK from the new password.
	newKEK, err := pescrypto.DeriveKEK(
		password,
		kdfSalt,
		passwordParams,
	)
	if err != nil {
		return fmt.Errorf("derive new KEK: %w", err)
	}
	defer clearBytes(newKEK)

	// 7. Re-wrap the same Master Key.
	encryptedMasterKey, masterKeyNonce, err :=
		pescrypto.WrapMasterKey(masterKey, newKEK)
	if err != nil {
		return fmt.Errorf("re-wrap Master Key: %w", err)
	}

	// 8. Prepare updated metadata.
	updatedMetadata := VaultMetadata{
		EncryptedMasterKey: encryptedMasterKey,
		MasterKeyNonce:     masterKeyNonce,
		KDFAlgorithm:       pescrypto.KDFAlgorithmArgon2id,
		KDFSalt:            kdfSalt,
		KDFMemory:          passwordParams.Memory,
		KDFIterations:      passwordParams.Iterations,
		KDFParallelism:     passwordParams.Parallelism,
		KeyVersion:         metadata.KeyVersion,
	}

	// 9. Atomically update credentials and revoke only this
	// user's sessions. Repository also enforces ACTIVE status
	// inside its transaction.
	if err := repo.UpdateCredentialsAfterRecovery(
		ctx,
		user.ID,
		passwordHash,
		passwordSalt,
		updatedMetadata,
	); err != nil {
		if errors.Is(err, ErrUserNotActive) {
			return ErrInvalidRecoveryCredentials
		}
		return fmt.Errorf("persist recovered credentials: %w", err)
	}

	// 10. Lock only this user's Vault after successful recovery.
	// Other users' Vaults remain unlocked.
	s.vault.LockUser(user.ID)

	return nil
}
