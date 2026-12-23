package auth

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"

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

	// Generate independent credentials, Master Key, Vault wrapping,
	// and recovery material for the administrator.
	material, err := generateNewAccountMaterial(input.Password)
	if err != nil {
		return nil, fmt.Errorf("prepare administrator credentials: %w", err)
	}
	defer material.ClearKeys()

	// Prepare database records.
	user := User{
		ID:           uuid.NewString(),
		Username:     username,
		PasswordHash: material.PasswordHash,
		PasswordSalt: material.PasswordSalt,
	}

	metadata := material.Vault

	// Persist administrator and Vault metadata atomically.
	if err := s.repo.CreateInitialAdmin(ctx, user, metadata); err != nil {
		if errors.Is(err, ErrAlreadyInitialized) {
			return nil, ErrAlreadyInitialized
		}

		return nil, fmt.Errorf("save initial administrator: %w", err)
	}

	// Return the Recovery Key once.
	return &SetupResult{
		Username:    username,
		RecoveryKey: material.RecoveryKey,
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
