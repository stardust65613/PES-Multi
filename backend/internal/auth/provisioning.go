package auth

import (
	"fmt"

	pescrypto "pes/backend/internal/crypto"
)

// NewAccountMaterial contains freshly generated, independent credentials and
// Vault key material for a new account. It is used by both Bootstrap Admin
// setup and invited USER activation.
type NewAccountMaterial struct {
	PasswordHash string
	PasswordSalt []byte

	Vault VaultMetadata

	RecoveryKey string
}

// Clear overwrites best-effort copies of sensitive byte slices held by the
// material. Salts remain available to callers until they are no longer needed.
func (m *NewAccountMaterial) ClearKeys() {
	if m == nil {
		return
	}

	clearBytes(m.PasswordSalt)
	m.PasswordSalt = nil
}

// generateNewAccountMaterial creates an independent password verifier, Master
// Key, Vault KEK wrapping, and Recovery Key for one password.
func generateNewAccountMaterial(
	password string,
) (*NewAccountMaterial, error) {
	params := pescrypto.DefaultArgon2Params()

	// 1. Generate a dedicated password verifier salt.
	passwordSalt, err := pescrypto.GeneratePasswordSalt()
	if err != nil {
		return nil, fmt.Errorf("generate password salt: %w", err)
	}

	// 2. Hash the account password.
	passwordHash, err := pescrypto.HashPassword(
		[]byte(password),
		passwordSalt,
		params,
	)
	if err != nil {
		clearBytes(passwordSalt)
		return nil, fmt.Errorf("hash password: %w", err)
	}

	// 3. Generate an independent salt for KEK derivation.
	kdfSalt, err := pescrypto.GenerateSalt()
	if err != nil {
		clearBytes(passwordSalt)
		return nil, fmt.Errorf("generate KEK salt: %w", err)
	}

	// 4. Derive the KEK from the password.
	kek, err := pescrypto.DeriveKEK(
		[]byte(password),
		kdfSalt,
		params,
	)
	if err != nil {
		clearBytes(kdfSalt)
		clearBytes(passwordSalt)
		return nil, fmt.Errorf("derive KEK: %w", err)
	}
	defer clearBytes(kek)

	// 5. Generate this account's independent Master Key.
	masterKey, err := pescrypto.GenerateMasterKey()
	if err != nil {
		clearBytes(kdfSalt)
		clearBytes(passwordSalt)
		return nil, fmt.Errorf("generate Master Key: %w", err)
	}
	defer clearBytes(masterKey)

	// 6. Wrap the Master Key using the password-derived KEK.
	encryptedMasterKey, masterKeyNonce, err :=
		pescrypto.WrapMasterKey(masterKey, kek)
	if err != nil {
		clearBytes(kdfSalt)
		clearBytes(passwordSalt)
		return nil, fmt.Errorf("wrap Master Key: %w", err)
	}

	// 7. Generate an independent Recovery Key.
	recoveryKey, err := pescrypto.GenerateRecoveryKey()
	if err != nil {
		clearBytes(kdfSalt)
		clearBytes(passwordSalt)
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
		clearBytes(kdfSalt)
		clearBytes(passwordSalt)
		return nil, fmt.Errorf("wrap Master Key for recovery: %w", err)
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

	return &NewAccountMaterial{
		PasswordHash: passwordHash,
		PasswordSalt: passwordSalt,
		Vault:        metadata,
		RecoveryKey:  recoveryKey,
	}, nil
}
