package auth

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"pes/backend/internal/audit"
	pescrypto "pes/backend/internal/crypto"
)

var (
	ErrInvalidPasswordChangeInput = errors.New("invalid password change input")
	ErrInvalidCurrentPassword     = errors.New("current password is incorrect")
)

type ChangePasswordInput struct {
	UserID          string
	CurrentPassword string
	NewPassword     string
}

type PasswordChangeRecord struct {
	UserID               string
	ExpectedPasswordHash string
	PasswordHash         string
	PasswordSalt         []byte
	Metadata             VaultMetadata
}

// ChangePassword verifies the current password, re-wraps the same Master Key
// under a KEK derived from the new password, and revokes every session for the
// authenticated user. The Recovery Key material is intentionally preserved.
func (s *Service) ChangePassword(
	ctx context.Context,
	input ChangePasswordInput,
) error {
	s.authMu.Lock()
	defer s.authMu.Unlock()

	if s.repo == nil || s.vault == nil {
		return errors.New("authentication service unavailable")
	}

	userID := strings.TrimSpace(input.UserID)
	if userID == "" {
		return ErrInvalidPasswordChangeInput
	}

	if input.CurrentPassword == "" ||
		len(input.NewPassword) < 8 ||
		len(input.NewPassword) > 1024 {
		return ErrInvalidPasswordChangeInput
	}

	repo, err := s.adminRepository()
	if err != nil {
		return err
	}

	user, err := repo.GetUserByID(ctx, userID)
	if errors.Is(err, ErrUserNotFound) {
		return ErrUserNotActive
	}
	if err != nil {
		return fmt.Errorf("get password change user: %w", err)
	}

	if user.Status != "ACTIVE" {
		return ErrUserNotActive
	}

	metadata, err := repo.GetVaultMetadataForUser(ctx, user.ID)
	if err != nil {
		return fmt.Errorf("get password change Vault metadata: %w", err)
	}

	if metadata.KDFAlgorithm != pescrypto.KDFAlgorithmArgon2id {
		return errors.New("unsupported Vault KDF algorithm")
	}

	passwordParams := pescrypto.DefaultArgon2Params()

	currentPassword := []byte(input.CurrentPassword)
	defer clearBytes(currentPassword)

	valid, err := pescrypto.VerifyPassword(
		currentPassword,
		user.PasswordSalt,
		user.PasswordHash,
		passwordParams,
	)
	if err != nil || !valid {
		s.recordFailedPasswordChange(
			ctx,
			repo,
			user.ID,
			"invalid_current_password",
		)
		return ErrInvalidCurrentPassword
	}

	kdfParams := pescrypto.Argon2Params{
		Memory:      metadata.KDFMemory,
		Iterations:  metadata.KDFIterations,
		Parallelism: metadata.KDFParallelism,
		KeyLength:   pescrypto.KeySize,
	}

	currentKEK, err := pescrypto.DeriveKEK(
		currentPassword,
		metadata.KDFSalt,
		kdfParams,
	)
	if err != nil {
		return fmt.Errorf("derive current KEK: %w", err)
	}
	defer clearBytes(currentKEK)

	masterKey, err := pescrypto.UnwrapMasterKey(
		metadata.EncryptedMasterKey,
		metadata.MasterKeyNonce,
		currentKEK,
	)
	if err != nil {
		s.recordFailedPasswordChange(
			ctx,
			repo,
			user.ID,
			"invalid_current_password",
		)
		return ErrInvalidCurrentPassword
	}
	defer clearBytes(masterKey)

	newPassword := []byte(input.NewPassword)
	defer clearBytes(newPassword)

	newPasswordSalt, err := pescrypto.GeneratePasswordSalt()
	if err != nil {
		return fmt.Errorf("generate new password salt: %w", err)
	}
	defer clearBytes(newPasswordSalt)

	newPasswordHash, err := pescrypto.HashPassword(
		newPassword,
		newPasswordSalt,
		passwordParams,
	)
	if err != nil {
		return fmt.Errorf("hash new password: %w", err)
	}

	newKDFSalt, err := pescrypto.GenerateSalt()
	if err != nil {
		return fmt.Errorf("generate new KEK salt: %w", err)
	}
	defer clearBytes(newKDFSalt)

	newKEK, err := pescrypto.DeriveKEK(
		newPassword,
		newKDFSalt,
		passwordParams,
	)
	if err != nil {
		return fmt.Errorf("derive new KEK: %w", err)
	}
	defer clearBytes(newKEK)

	encryptedMasterKey, masterKeyNonce, err :=
		pescrypto.WrapMasterKey(masterKey, newKEK)
	if err != nil {
		return fmt.Errorf("re-wrap Master Key: %w", err)
	}

	err = repo.UpdatePasswordAfterChange(ctx, PasswordChangeRecord{
		UserID:               user.ID,
		ExpectedPasswordHash: user.PasswordHash,
		PasswordHash:         newPasswordHash,
		PasswordSalt:         newPasswordSalt,
		Metadata: VaultMetadata{
			EncryptedMasterKey: encryptedMasterKey,
			MasterKeyNonce:     masterKeyNonce,
			KDFAlgorithm:       pescrypto.KDFAlgorithmArgon2id,
			KDFSalt:            newKDFSalt,
			KDFMemory:          passwordParams.Memory,
			KDFIterations:      passwordParams.Iterations,
			KDFParallelism:     passwordParams.Parallelism,
			KeyVersion:         metadata.KeyVersion,
		},
	})
	if err != nil {
		if errors.Is(err, ErrInvalidCurrentPassword) {
			s.recordFailedPasswordChange(
				ctx,
				repo,
				user.ID,
				"invalid_current_password",
			)
			return ErrInvalidCurrentPassword
		}
		if errors.Is(err, ErrUserNotActive) {
			return ErrUserNotActive
		}
		return fmt.Errorf("persist password change: %w", err)
	}

	// All sessions were revoked in the transaction. Lock only this user's Vault.
	_ = s.vault.LockUser(user.ID)

	return nil
}

func (s *Service) recordFailedPasswordChange(
	ctx context.Context,
	repo AdminRepository,
	userID string,
	reason string,
) {
	_ = repo.RecordAudit(ctx, audit.Entry{
		ActorUserID:  &userID,
		TargetUserID: &userID,
		Action:       "user.password_change_failed",
		ResourceType: "user",
		ResourceID:   userID,
		Details: map[string]any{
			"reason": reason,
		},
	})
}
