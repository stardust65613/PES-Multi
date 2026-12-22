package vault

import (
	"bytes"
	"testing"
	"time"

	"pes/backend/internal/crypto"
)

func TestNewManagerStartsLocked(t *testing.T) {
	manager, err := NewManager(15 * time.Minute)
	if err != nil {
		t.Fatal(err)
	}

	if manager.StateForUser("user-a") != StateLocked {
		t.Fatal("new user's Vault must be locked")
	}

	if manager.IsUnlockedForUser("user-a") {
		t.Fatal("new Vault must not be unlocked")
	}
}

func TestUnlockAndReadMasterKeyForUser(t *testing.T) {
	manager := newTestManager(t)
	masterKey := generateTestKey(t)

	if err := manager.UnlockForUser("user-a", masterKey); err != nil {
		t.Fatal(err)
	}

	if manager.StateForUser("user-a") != StateUnlocked {
		t.Fatal("expected user's Vault to be UNLOCKED")
	}

	actual, err := manager.MasterKeyForUser("user-a")
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(actual, masterKey) {
		t.Fatal("Master Key does not match")
	}
}

func TestUsersHaveIndependentVaultsAndMasterKeys(t *testing.T) {
	manager := newTestManager(t)
	keyA := generateTestKey(t)
	keyB := generateTestKey(t)

	if err := manager.UnlockForUser("user-a", keyA); err != nil {
		t.Fatal(err)
	}

	if err := manager.UnlockForUser("user-b", keyB); err != nil {
		t.Fatal(err)
	}

	gotA, err := manager.MasterKeyForUser("user-a")
	if err != nil {
		t.Fatal(err)
	}

	gotB, err := manager.MasterKeyForUser("user-b")
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(gotA, keyA) || !bytes.Equal(gotB, keyB) {
		t.Fatal("each user must receive only their own Master Key")
	}

	if bytes.Equal(gotA, gotB) {
		t.Fatal("test keys should be different")
	}
}

func TestLockUserDoesNotAffectOtherUsers(t *testing.T) {
	manager := newTestManager(t)
	keyA := generateTestKey(t)
	keyB := generateTestKey(t)

	_ = manager.UnlockForUser("user-a", keyA)
	_ = manager.UnlockForUser("user-b", keyB)

	if err := manager.LockUser("user-a"); err != nil {
		t.Fatal(err)
	}

	if manager.IsUnlockedForUser("user-a") {
		t.Fatal("user A's Vault should be locked")
	}

	if !manager.IsUnlockedForUser("user-b") {
		t.Fatal("locking user A must not lock user B")
	}

	if _, err := manager.MasterKeyForUser("user-a"); err != ErrVaultLocked {
		t.Fatalf("expected user A's Vault to be locked, got %v", err)
	}

	gotB, err := manager.MasterKeyForUser("user-b")
	if err != nil || !bytes.Equal(gotB, keyB) {
		t.Fatal("user B's Master Key must remain available")
	}
}

func TestMasterKeyForUserReturnsCopy(t *testing.T) {
	manager := newTestManager(t)
	masterKey := generateTestKey(t)

	if err := manager.UnlockForUser("user-a", masterKey); err != nil {
		t.Fatal(err)
	}

	copyKey, err := manager.MasterKeyForUser("user-a")
	if err != nil {
		t.Fatal(err)
	}

	copyKey[0] ^= 0xff

	actual, err := manager.MasterKeyForUser("user-a")
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(actual, masterKey) {
		t.Fatal("modifying returned key must not modify Vault key")
	}
}

func TestLockUserIfIdleIsIndependent(t *testing.T) {
	manager := newTestManager(t)

	_ = manager.UnlockForUser("user-a", generateTestKey(t))
	_ = manager.UnlockForUser("user-b", generateTestKey(t))

	lastA := manager.LastActivityForUser("user-a")
	lastB := manager.LastActivityForUser("user-b")

	if manager.LockUserIfIdle("user-a", lastA.Add(14*time.Minute)) {
		t.Fatal("user A should not lock before timeout")
	}

	if !manager.LockUserIfIdle("user-a", lastA.Add(15*time.Minute)) {
		t.Fatal("user A should lock at timeout")
	}

	if manager.IsUnlockedForUser("user-a") {
		t.Fatal("user A should be locked")
	}

	if !manager.IsUnlockedForUser("user-b") {
		t.Fatal("user A's idle timeout must not lock user B")
	}

	if manager.LockUserIfIdle("user-b", lastB.Add(14*time.Minute)) {
		t.Fatal("user B should not lock before its own timeout")
	}
}

func TestTouchUserUpdatesOnlyItsActivity(t *testing.T) {
	manager := newTestManager(t)

	_ = manager.UnlockForUser("user-a", generateTestKey(t))
	_ = manager.UnlockForUser("user-b", generateTestKey(t))

	beforeA := manager.LastActivityForUser("user-a")
	beforeB := manager.LastActivityForUser("user-b")

	time.Sleep(2 * time.Millisecond)

	if err := manager.TouchUser("user-a"); err != nil {
		t.Fatal(err)
	}

	if !manager.LastActivityForUser("user-a").After(beforeA) {
		t.Fatal("TouchUser should update user A's activity")
	}

	if !manager.LastActivityForUser("user-b").Equal(beforeB) {
		t.Fatal("TouchUser for user A must not update user B's activity")
	}
}

func TestLockAllLocksEveryUsersVault(t *testing.T) {
	manager := newTestManager(t)

	_ = manager.UnlockForUser("user-a", generateTestKey(t))
	_ = manager.UnlockForUser("user-b", generateTestKey(t))

	manager.LockAll()

	if manager.IsUnlockedForUser("user-a") || manager.IsUnlockedForUser("user-b") {
		t.Fatal("LockAll must lock every Vault")
	}
}

func TestPerUserMethodsRejectEmptyUserID(t *testing.T) {
	manager := newTestManager(t)
	key := generateTestKey(t)

	if err := manager.UnlockForUser("", key); err != ErrInvalidUserID {
		t.Fatalf("expected ErrInvalidUserID from UnlockForUser, got %v", err)
	}

	if err := manager.LockUser(""); err != ErrInvalidUserID {
		t.Fatalf("expected ErrInvalidUserID from LockUser, got %v", err)
	}

	if _, err := manager.MasterKeyForUser(""); err != ErrInvalidUserID {
		t.Fatalf("expected ErrInvalidUserID from MasterKeyForUser, got %v", err)
	}

	if err := manager.TouchUser(""); err != ErrInvalidUserID {
		t.Fatalf("expected ErrInvalidUserID from TouchUser, got %v", err)
	}
}

func TestUnlockRejectsInvalidKey(t *testing.T) {
	manager := newTestManager(t)

	if err := manager.UnlockForUser("user-a", []byte("short")); err != ErrInvalidMasterKey {
		t.Fatalf("expected ErrInvalidMasterKey, got %v", err)
	}
}

func TestTouchRejectsLockedVault(t *testing.T) {
	manager := newTestManager(t)

	if err := manager.TouchUser("user-a"); err != ErrVaultLocked {
		t.Fatalf("expected ErrVaultLocked, got %v", err)
	}
}

func TestLegacyAPIIsIsolatedFromPerUserVaults(t *testing.T) {
	manager := newTestManager(t)
	legacyKey := generateTestKey(t)
	userKey := generateTestKey(t)

	if err := manager.Unlock(legacyKey); err != nil {
		t.Fatal(err)
	}

	if err := manager.UnlockForUser("user-a", userKey); err != nil {
		t.Fatal(err)
	}

	if !manager.IsUnlocked() || !manager.IsUnlockedForUser("user-a") {
		t.Fatal("legacy and per-user Vaults should be independently unlocked")
	}

	manager.Lock()

	if manager.IsUnlocked() {
		t.Fatal("legacy Lock must lock legacy Vault")
	}

	if !manager.IsUnlockedForUser("user-a") {
		t.Fatal("legacy Lock must not affect user A")
	}
}

func newTestManager(t *testing.T) *Manager {
	t.Helper()

	manager, err := NewManager(15 * time.Minute)
	if err != nil {
		t.Fatal(err)
	}

	return manager
}

func generateTestKey(t *testing.T) []byte {
	t.Helper()

	key, err := crypto.GenerateMasterKey()
	if err != nil {
		t.Fatal(err)
	}

	return key
}
