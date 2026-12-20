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

// Khai báo interface ở đây.
type AuthRepository interface {
	SetupRepository

	GetUserByUsername(ctx context.Context, username string) (*User, error)
	GetUserByID(ctx context.Context, userID string) (*User, error)
	GetVaultMetadata(ctx context.Context) (*VaultMetadata, error)

	CreateSession(ctx context.Context, session Session) error
	GetActiveSession(ctx context.Context, tokenHash string) (*Session, error)
	RevokeSession(ctx context.Context, tokenHash string) error
	CountActiveSessions(ctx context.Context) (int, error)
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
	Token     string
	ExpiresAt time.Time
}

type MeResult struct {
	UserID        string
	Username      string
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

	// Password verifier parameters are fixed by the Setup implementation.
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

	metadata, err := repo.GetVaultMetadata(ctx)
	if err != nil {
		return nil, fmt.Errorf("get Vault metadata: %w", err)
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

	// Generate a cryptographically random session token.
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

	if err := repo.CreateSession(ctx, session); err != nil {
		return nil, fmt.Errorf("create session: %w", err)
	}

	// Unlock only after the session has been persisted.
	if err := s.vault.Unlock(masterKey); err != nil {
		_ = repo.RevokeSession(ctx, tokenHash)
		return nil, fmt.Errorf("unlock Vault: %w", err)
	}

	return &LoginResult{
		UserID:    user.ID,
		Username:  user.Username,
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

	return &MeResult{
		UserID:        user.ID,
		Username:      user.Username,
		ExpiresAt:     session.ExpiresAt,
		VaultUnlocked: s.vault.IsUnlocked(),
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

	repo, err := s.authRepository()
	if err != nil {
		return err
	}

	tokenHashBytes := sha256.Sum256([]byte(token))
	tokenHash := hex.EncodeToString(tokenHashBytes[:])

	if err := repo.RevokeSession(ctx, tokenHash); err != nil {
		return err
	}

	activeSessions, err := repo.CountActiveSessions(ctx)
	if err != nil {
		return fmt.Errorf("count active sessions: %w", err)
	}

	if activeSessions == 0 {
		s.vault.Lock()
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

	// 1. Find the administrator.
	user, err := repo.GetUserByUsername(ctx, username)
	if errors.Is(err, ErrUserNotFound) {
		return ErrInvalidRecoveryCredentials
	}
	if err != nil {
		return fmt.Errorf("get recovery user: %w", err)
	}

	// 2. Load the existing Vault metadata.
	metadata, err := repo.GetVaultMetadata(ctx)
	if err != nil {
		return fmt.Errorf("get recovery Vault metadata: %w", err)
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

	// 9. Atomically update credentials and revoke all sessions.
	if err := repo.UpdateCredentialsAfterRecovery(
		ctx,
		user.ID,
		passwordHash,
		passwordSalt,
		updatedMetadata,
	); err != nil {
		return fmt.Errorf("persist recovered credentials: %w", err)
	}

	// 10. Lock the Vault after successful recovery.
	// All previously active sessions have been revoked.
	s.vault.Lock()

	return nil
}
