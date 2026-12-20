package auth

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"

	pescrypto "pes/backend/internal/crypto"
	"pes/backend/internal/vault"

	"github.com/google/uuid"
)

var (
	ErrInvalidSetupInput = errors.New("invalid setup input")
	ErrVaultAlreadyOpen  = errors.New("Vault is already unlocked")
	ErrSetupFailed       = errors.New("initial setup failed")
)

// SetupRepository defines the repository operations required by Initial Setup.
type SetupRepository interface {
	IsInitialized(ctx context.Context) (bool, error)

	CreateInitialAdmin(
		ctx context.Context,
		user User,
		metadata VaultMetadata,
	) error
}

// SetupInput contains the first administrator credentials.
type SetupInput struct {
	Username string
	Password string
}

// SetupResult contains information shown after successful initialization.
// RecoveryKey must be displayed only once.
type SetupResult struct {
	Username    string
	RecoveryKey string
}

// Service coordinates Initial Setup.
type Service struct {
	repo  SetupRepository
	vault *vault.Manager

	setupMu sync.Mutex
	authMu  sync.Mutex
}

func NewService(
	repo SetupRepository,
	vaultManager *vault.Manager,
) *Service {
	return &Service{
		repo:  repo,
		vault: vaultManager,
	}
}

// Setup creates the first administrator and initializes the Vault.
func (s *Service) Setup(
	ctx context.Context,
	input SetupInput,
) (*SetupResult, error) {
	s.setupMu.Lock()
	defer s.setupMu.Unlock()

	if s.repo == nil || s.vault == nil {
		return nil, fmt.Errorf("%w: missing service dependency", ErrSetupFailed)
	}

	username := strings.TrimSpace(input.Username)

	if err := validateSetupInput(username, input.Password); err != nil {
		return nil, err
	}

	if s.vault.IsUnlocked() {
		return nil, ErrVaultAlreadyOpen
	}

	initialized, err := s.repo.IsInitialized(ctx)
	if err != nil {
		return nil, fmt.Errorf("check initialization: %w", err)
	}

	if initialized {
		return nil, ErrAlreadyInitialized
	}

	params := pescrypto.DefaultArgon2Params()

	// 1. Generate a dedicated password verifier salt.
	passwordSalt, err := pescrypto.GeneratePasswordSalt()
	if err != nil {
		return nil, fmt.Errorf("generate password salt: %w", err)
	}
	defer clearBytes(passwordSalt)

	// 2. Hash the administrator password.
	passwordHash, err := pescrypto.HashPassword(
		[]byte(input.Password),
		passwordSalt,
		params,
	)
	if err != nil {
		return nil, fmt.Errorf("hash password: %w", err)
	}

	// 3. Generate an independent salt for KEK derivation.
	kdfSalt, err := pescrypto.GenerateSalt()
	if err != nil {
		return nil, fmt.Errorf("generate KEK salt: %w", err)
	}
	defer clearBytes(kdfSalt)

	// 4. Derive the KEK from the password.
	kek, err := pescrypto.DeriveKEK(
		[]byte(input.Password),
		kdfSalt,
		params,
	)
	if err != nil {
		return nil, fmt.Errorf("derive KEK: %w", err)
	}
	defer clearBytes(kek)

	// 5. Generate the Master Key.
	masterKey, err := pescrypto.GenerateMasterKey()
	if err != nil {
		return nil, fmt.Errorf("generate Master Key: %w", err)
	}
	defer clearBytes(masterKey)

	// 6. Wrap the Master Key using the password-derived KEK.
	encryptedMasterKey, masterKeyNonce, err :=
		pescrypto.WrapMasterKey(masterKey, kek)
	if err != nil {
		return nil, fmt.Errorf("wrap Master Key: %w", err)
	}

	// 7. Generate an independent Recovery Key.
	recoveryKey, err := pescrypto.GenerateRecoveryKey()
	if err != nil {
		return nil, fmt.Errorf("generate Recovery Key: %w", err)
	}

	// 8. Wrap the same Master Key using a recovery-derived KEK.
	recoveryCiphertext, recoveryNonce, recoverySalt, err :=
		pescrypto.WrapMasterKeyForRecovery(
			masterKey,
			recoveryKey,
			params,
		)
	if err != nil {
		return nil, fmt.Errorf("wrap Master Key for recovery: %w", err)
	}
	defer clearBytes(recoverySalt)

	// 9. Prepare database records.
	user := User{
		ID:           uuid.NewString(),
		Username:     username,
		PasswordHash: passwordHash,
		PasswordSalt: passwordSalt,
	}

	metadata := VaultMetadata{
		EncryptedMasterKey:         encryptedMasterKey,
		MasterKeyNonce:             masterKeyNonce,
		KDFAlgorithm:               pescrypto.KDFAlgorithmArgon2id,
		KDFSalt:                    kdfSalt,
		KDFMemory:                  params.Memory,
		KDFIterations:              params.Iterations,
		KDFParallelism:             params.Parallelism,
		KeyVersion:                 1,
		RecoveryEncryptedMasterKey: recoveryCiphertext,
		RecoveryNonce:              recoveryNonce,
		RecoverySalt:               recoverySalt,
		RecoveryKDFMemory:          params.Memory,
		RecoveryKDFIterations:      params.Iterations,
		RecoveryKDFParallelism:     params.Parallelism,
	}

	// 10. Persist administrator and Vault metadata atomically.
	if err := s.repo.CreateInitialAdmin(ctx, user, metadata); err != nil {
		if errors.Is(err, ErrAlreadyInitialized) {
			return nil, ErrAlreadyInitialized
		}

		return nil, fmt.Errorf("save initial administrator: %w", err)
	}

	// 11. Unlock the Vault only after the database transaction succeeds.
	// if err := s.vault.Unlock(masterKey); err != nil {
	// The database is initialized at this point.
	// Do not silently create another Master Key.
	//return nil, fmt.Errorf("unlock Vault after setup: %w", err)
	//}

	// 12. Return the Recovery Key once.
	return &SetupResult{
		Username:    username,
		RecoveryKey: recoveryKey,
	}, nil
}

func validateSetupInput(username, password string) error {
	if username == "" || len(username) > 64 {
		return fmt.Errorf("%w: username must be 1-64 bytes", ErrInvalidSetupInput)
	}

	if len(password) < 8 || len(password) > 1024 {
		return fmt.Errorf("%w: password must be 8-1024 bytes", ErrInvalidSetupInput)
	}

	return nil
}

// SetupStatus reports whether the first administrator and Vault exist.
func (s *Service) SetupStatus(ctx context.Context) (bool, error) {
	if s.repo == nil {
		return false, fmt.Errorf("%w: missing repository", ErrSetupFailed)
	}

	return s.repo.IsInitialized(ctx)
}

// Best-effort overwrite of sensitive byte slices.
func clearBytes(value []byte) {
	for i := range value {
		value[i] = 0
	}
}
