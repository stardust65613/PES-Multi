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

	if manager.State() != StateLocked {
		t.Fatalf("expected LOCKED, got %s", manager.State())
	}

	if manager.IsUnlocked() {
		t.Fatal("new Vault must be locked")
	}
}

func TestUnlockAndReadMasterKey(t *testing.T) {
	manager, _ := NewManager(15 * time.Minute)

	masterKey, _ := crypto.GenerateMasterKey()

	if err := manager.Unlock(masterKey); err != nil {
		t.Fatal(err)
	}

	if manager.State() != StateUnlocked {
		t.Fatal("expected UNLOCKED")
	}

	actual, err := manager.MasterKey()
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(actual, masterKey) {
		t.Fatal("Master Key does not match")
	}
}

func TestMasterKeyReturnsCopy(t *testing.T) {
	manager, _ := NewManager(15 * time.Minute)

	masterKey, _ := crypto.GenerateMasterKey()
	if err := manager.Unlock(masterKey); err != nil {
		t.Fatal(err)
	}

	copyKey, err := manager.MasterKey()
	if err != nil {
		t.Fatal(err)
	}

	copyKey[0] ^= 0xff

	actual, err := manager.MasterKey()
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(actual, masterKey) {
		t.Fatal("modifying returned key must not modify Vault key")
	}
}

func TestLockClearsVault(t *testing.T) {
	manager, _ := NewManager(15 * time.Minute)

	masterKey, _ := crypto.GenerateMasterKey()
	_ = manager.Unlock(masterKey)

	manager.Lock()

	if manager.State() != StateLocked {
		t.Fatal("expected LOCKED")
	}

	if _, err := manager.MasterKey(); err != ErrVaultLocked {
		t.Fatalf("expected ErrVaultLocked, got %v", err)
	}
}

func TestLockIfIdle(t *testing.T) {
	manager, _ := NewManager(15 * time.Minute)

	masterKey, _ := crypto.GenerateMasterKey()
	_ = manager.Unlock(masterKey)

	lastActivity := manager.LastActivity()

	// Before timeout: should remain unlocked.
	if manager.LockIfIdle(lastActivity.Add(14 * time.Minute)) {
		t.Fatal("Vault should not lock before timeout")
	}

	if !manager.IsUnlocked() {
		t.Fatal("Vault should remain unlocked")
	}

	// At timeout: should lock.
	if !manager.LockIfIdle(lastActivity.Add(15 * time.Minute)) {
		t.Fatal("Vault should lock at timeout")
	}

	if manager.IsUnlocked() {
		t.Fatal("Vault should be locked")
	}
}

func TestTouchUpdatesActivity(t *testing.T) {
	manager, _ := NewManager(15 * time.Minute)

	masterKey, _ := crypto.GenerateMasterKey()
	_ = manager.Unlock(masterKey)

	before := manager.LastActivity()

	time.Sleep(2 * time.Millisecond)

	if err := manager.Touch(); err != nil {
		t.Fatal(err)
	}

	after := manager.LastActivity()

	if !after.After(before) {
		t.Fatal("Touch should update last activity")
	}
}

func TestUnlockRejectsInvalidKey(t *testing.T) {
	manager, _ := NewManager(15 * time.Minute)

	err := manager.Unlock([]byte("short"))
	if err != ErrInvalidMasterKey {
		t.Fatalf("expected ErrInvalidMasterKey, got %v", err)
	}
}

func TestTouchRejectsLockedVault(t *testing.T) {
	manager, _ := NewManager(15 * time.Minute)

	if err := manager.Touch(); err != ErrVaultLocked {
		t.Fatalf("expected ErrVaultLocked, got %v", err)
	}
}
