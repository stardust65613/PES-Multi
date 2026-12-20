package crypto

import (
	"bytes"
	"testing"
)

func TestPasswordHashAndVerify(t *testing.T) {
	password := []byte("TestPassword@123")
	salt, err := GeneratePasswordSalt()
	if err != nil {
		t.Fatal(err)
	}

	params := testArgon2Params()

	hash, err := HashPassword(password, salt, params)
	if err != nil {
		t.Fatal(err)
	}

	valid, err := VerifyPassword(password, salt, hash, params)
	if err != nil {
		t.Fatal(err)
	}
	if !valid {
		t.Fatal("expected password to be valid")
	}

	valid, err = VerifyPassword(
		[]byte("WrongPassword"),
		salt,
		hash,
		params,
	)
	if err != nil {
		t.Fatal(err)
	}
	if valid {
		t.Fatal("expected wrong password to be rejected")
	}
}

func TestAESGCMEncryptDecrypt(t *testing.T) {
	key, err := RandomBytes(KeySize)
	if err != nil {
		t.Fatal(err)
	}

	plaintext := []byte("PES test content")
	additionalData := []byte("PES:test:v1")

	ciphertext, nonce, err := EncryptAESGCM(
		key,
		plaintext,
		additionalData,
	)
	if err != nil {
		t.Fatal(err)
	}

	decrypted, err := DecryptAESGCM(
		key,
		ciphertext,
		nonce,
		additionalData,
	)
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(decrypted, plaintext) {
		t.Fatal("decrypted content does not match")
	}
}

func TestAESGCMRejectsTamperedCiphertext(t *testing.T) {
	key, _ := RandomBytes(KeySize)

	ciphertext, nonce, err := EncryptAESGCM(
		key,
		[]byte("secret"),
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}

	ciphertext[0] ^= 0xff

	_, err = DecryptAESGCM(key, ciphertext, nonce, nil)
	if err == nil {
		t.Fatal("expected authentication failure")
	}
}

func TestMasterKeyWrapAndUnwrap(t *testing.T) {
	masterKey, err := GenerateMasterKey()
	if err != nil {
		t.Fatal(err)
	}

	kek, err := RandomBytes(KeySize)
	if err != nil {
		t.Fatal(err)
	}

	ciphertext, nonce, err := WrapMasterKey(masterKey, kek)
	if err != nil {
		t.Fatal(err)
	}

	unwrapped, err := UnwrapMasterKey(ciphertext, nonce, kek)
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(unwrapped, masterKey) {
		t.Fatal("unwrapped Master Key does not match")
	}
}

func TestRecoveryKeyWrapAndRecover(t *testing.T) {
	params := testArgon2Params()

	masterKey, err := GenerateMasterKey()
	if err != nil {
		t.Fatal(err)
	}

	recoveryKey, err := GenerateRecoveryKey()
	if err != nil {
		t.Fatal(err)
	}

	ciphertext, nonce, salt, err := WrapMasterKeyForRecovery(
		masterKey,
		recoveryKey,
		params,
	)
	if err != nil {
		t.Fatal(err)
	}

	recovered, err := RecoverMasterKey(
		ciphertext,
		nonce,
		salt,
		recoveryKey,
		params,
	)
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(recovered, masterKey) {
		t.Fatal("recovered Master Key does not match")
	}
}

func TestRecoveryRejectsWrongKey(t *testing.T) {
	params := testArgon2Params()

	masterKey, _ := GenerateMasterKey()
	recoveryKey, _ := GenerateRecoveryKey()

	ciphertext, nonce, salt, err := WrapMasterKeyForRecovery(
		masterKey,
		recoveryKey,
		params,
	)
	if err != nil {
		t.Fatal(err)
	}

	_, err = RecoverMasterKey(
		ciphertext,
		nonce,
		salt,
		"INVALID-RECOVERY-KEY",
		params,
	)
	if err == nil {
		t.Fatal("expected recovery to fail")
	}
}
