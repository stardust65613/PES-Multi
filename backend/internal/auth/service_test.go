package auth

import (
	"context"
	"errors"
	"testing"
	"time"

	"pes/backend/internal/vault"
)

type fakeSetupRepository struct {
	initialized bool
	checkErr    error
	createErr   error

	createCalls int
	createdUser User
	createdMeta VaultMetadata
}

func (f *fakeSetupRepository) IsInitialized(
	ctx context.Context,
) (bool, error) {
	return f.initialized, f.checkErr
}

func (f *fakeSetupRepository) CreateInitialAdmin(
	ctx context.Context,
	user User,
	metadata VaultMetadata,
) error {
	f.createCalls++

	if f.createErr != nil {
		return f.createErr
	}

	if f.initialized {
		return ErrAlreadyInitialized
	}

	f.createdUser = user
	f.createdMeta = metadata
	f.initialized = true

	return nil
}

func newTestService(t *testing.T, repo SetupRepository) (*Service, *vault.Manager) {
	t.Helper()

	manager, err := vault.NewManager(15 * time.Minute)
	if err != nil {
		t.Fatal(err)
	}

	return NewService(repo, manager), manager
}

func TestSetupSuccess(t *testing.T) {
	repo := &fakeSetupRepository{}
	service, manager := newTestService(t, repo)

	result, err := service.Setup(
		context.Background(),
		SetupInput{
			Username: "admin",
			Password: "TestPassword@123",
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	if result.Username != "admin" {
		t.Fatalf("unexpected username: %s", result.Username)
	}

	if result.RecoveryKey == "" {
		t.Fatal("Recovery Key must be returned")
	}

	if repo.createCalls != 1 {
		t.Fatalf("expected one repository call, got %d", repo.createCalls)
	}

	if repo.createdUser.ID == "" {
		t.Fatal("user ID must be generated")
	}

	if repo.createdUser.PasswordHash == "" {
		t.Fatal("password hash must be stored")
	}

	if len(repo.createdUser.PasswordSalt) < 16 {
		t.Fatal("password salt must be generated")
	}

	if repo.createdMeta.KDFAlgorithm != "argon2id" {
		t.Fatal("expected argon2id")
	}

	if len(repo.createdMeta.EncryptedMasterKey) == 0 {
		t.Fatal("wrapped Master Key is missing")
	}

	if len(repo.createdMeta.RecoveryEncryptedMasterKey) == 0 {
		t.Fatal("recovery ciphertext is missing")
	}

	if manager.IsUnlocked() {
		t.Fatal("Vault should remain locked after setup")
	}
}

func TestSetupRejectsSecondInitialization(t *testing.T) {
	repo := &fakeSetupRepository{
		initialized: true,
	}
	service, manager := newTestService(t, repo)

	_, err := service.Setup(
		context.Background(),
		SetupInput{
			Username: "admin",
			Password: "TestPassword@123",
		},
	)

	if !errors.Is(err, ErrAlreadyInitialized) {
		t.Fatalf("expected ErrAlreadyInitialized, got %v", err)
	}

	if repo.createCalls != 0 {
		t.Fatal("repository must not create another administrator")
	}

	if manager.IsUnlocked() {
		t.Fatal("Vault should remain locked")
	}
}

func TestSetupRejectsInvalidInput(t *testing.T) {
	repo := &fakeSetupRepository{}
	service, _ := newTestService(t, repo)

	tests := []SetupInput{
		{
			Username: "",
			Password: "TestPassword@123",
		},
		{
			Username: "admin",
			Password: "short",
		},
	}

	for _, input := range tests {
		_, err := service.Setup(context.Background(), input)

		if !errors.Is(err, ErrInvalidSetupInput) {
			t.Fatalf("expected ErrInvalidSetupInput, got %v", err)
		}
	}

	if repo.createCalls != 0 {
		t.Fatal("invalid input must not reach repository")
	}
}

func TestSetupRejectsRepositoryError(t *testing.T) {
	repo := &fakeSetupRepository{
		createErr: errors.New("database unavailable"),
	}
	service, manager := newTestService(t, repo)

	_, err := service.Setup(
		context.Background(),
		SetupInput{
			Username: "admin",
			Password: "TestPassword@123",
		},
	)

	if err == nil {
		t.Fatal("expected repository error")
	}

	if manager.IsUnlocked() {
		t.Fatal("Vault must remain locked when persistence fails")
	}
}

func TestSetupRejectsAlreadyUnlockedVault(t *testing.T) {
	repo := &fakeSetupRepository{}
	service, manager := newTestService(t, repo)

	key := make([]byte, 32)
	if err := manager.Unlock(key); err != nil {
		t.Fatal(err)
	}

	_, err := service.Setup(
		context.Background(),
		SetupInput{
			Username: "admin",
			Password: "TestPassword@123",
		},
	)

	if !errors.Is(err, ErrVaultAlreadyOpen) {
		t.Fatalf("expected ErrVaultAlreadyOpen, got %v", err)
	}

	if repo.createCalls != 0 {
		t.Fatal("repository must not be called")
	}
}
