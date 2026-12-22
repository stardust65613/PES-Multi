package vault

import (
	"errors"
	"sync"
	"time"

	"pes/backend/internal/crypto"
)

type State string

const (
	StateLocked   State = "LOCKED"
	StateUnlocked State = "UNLOCKED"

	// legacyUserID isolates the deprecated single-user API from per-user Vaults.
	// It is retained temporarily so callers can migrate in later batches without
	// making this batch change files outside the approved scope.
	legacyUserID = "__pes_legacy_single_user__"
)

var (
	ErrVaultLocked       = errors.New("vault is locked")
	ErrInvalidMasterKey  = errors.New("Master Key must be 32 bytes")
	ErrInvalidIdlePeriod = errors.New("idle timeout must be positive")
	ErrInvalidUserID     = errors.New("user ID must not be empty")
)

type userVault struct {
	state        State
	masterKey    []byte
	lastActivity time.Time
}

// Manager safely manages each user's Master Key in application memory.
// A user's Vault state is independent from every other user's Vault.
type Manager struct {
	mu          sync.RWMutex
	vaults      map[string]*userVault
	idleTimeout time.Duration
}

// NewManager creates a Vault Manager. Every Vault starts LOCKED.
func NewManager(idleTimeout time.Duration) (*Manager, error) {
	if idleTimeout <= 0 {
		return nil, ErrInvalidIdlePeriod
	}

	return &Manager{
		vaults:      make(map[string]*userVault),
		idleTimeout: idleTimeout,
	}, nil
}

// UnlockForUser stores a copy of the Master Key and opens the specified user's Vault.
func (m *Manager) UnlockForUser(userID string, masterKey []byte) error {
	if userID == "" {
		return ErrInvalidUserID
	}
	if len(masterKey) != crypto.KeySize {
		return ErrInvalidMasterKey
	}

	keyCopy := append([]byte(nil), masterKey...)

	m.mu.Lock()
	defer m.mu.Unlock()

	v := m.getOrCreateLocked(userID)
	clearKey(v.masterKey)
	v.masterKey = keyCopy
	v.state = StateUnlocked
	v.lastActivity = time.Now()

	return nil
}

// LockUser clears the specified user's in-memory Master Key and locks their Vault.
func (m *Manager) LockUser(userID string) error {
	if userID == "" {
		return ErrInvalidUserID
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	if v := m.vaults[userID]; v != nil {
		m.lockVaultLocked(v)
	}

	return nil
}

// StateForUser returns the specified user's Vault state.
// Unknown users are considered LOCKED.
func (m *Manager) StateForUser(userID string) State {
	if userID == "" {
		return StateLocked
	}

	m.mu.RLock()
	defer m.mu.RUnlock()

	if v := m.vaults[userID]; v != nil {
		return v.state
	}

	return StateLocked
}

// IsUnlockedForUser reports whether the specified user's Vault is unlocked.
func (m *Manager) IsUnlockedForUser(userID string) bool {
	return m.StateForUser(userID) == StateUnlocked
}

// MasterKeyForUser returns a copy of the specified user's Master Key.
// The caller is responsible for clearing the returned copy when finished.
func (m *Manager) MasterKeyForUser(userID string) ([]byte, error) {
	if userID == "" {
		return nil, ErrInvalidUserID
	}

	m.mu.RLock()
	defer m.mu.RUnlock()

	v := m.vaults[userID]
	if v == nil || v.state != StateUnlocked || len(v.masterKey) != crypto.KeySize {
		return nil, ErrVaultLocked
	}

	return append([]byte(nil), v.masterKey...), nil
}

// TouchUser updates the specified user's Vault activity timestamp.
func (m *Manager) TouchUser(userID string) error {
	if userID == "" {
		return ErrInvalidUserID
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	v := m.vaults[userID]
	if v == nil || v.state != StateUnlocked {
		return ErrVaultLocked
	}

	v.lastActivity = time.Now()
	return nil
}

// LastActivityForUser returns the specified user's last Vault activity time.
func (m *Manager) LastActivityForUser(userID string) time.Time {
	if userID == "" {
		return time.Time{}
	}

	m.mu.RLock()
	defer m.mu.RUnlock()

	if v := m.vaults[userID]; v != nil {
		return v.lastActivity
	}

	return time.Time{}
}

// LockUserIfIdle locks one user's Vault when their idle timeout has elapsed.
// Returns true only if this call locked the Vault.
func (m *Manager) LockUserIfIdle(userID string, now time.Time) bool {
	if userID == "" {
		return false
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	v := m.vaults[userID]
	if v == nil || v.state != StateUnlocked || v.lastActivity.IsZero() {
		return false
	}

	if now.Sub(v.lastActivity) < m.idleTimeout {
		return false
	}

	m.lockVaultLocked(v)
	return true
}

// LockAll clears all in-memory Master Keys and locks every user's Vault.
func (m *Manager) LockAll() {
	m.mu.Lock()
	defer m.mu.Unlock()

	for _, v := range m.vaults {
		m.lockVaultLocked(v)
	}
}

// Deprecated single-user compatibility API.
// New callers must use the per-user methods.
func (m *Manager) Unlock(masterKey []byte) error {
	return m.UnlockForUser(legacyUserID, masterKey)
}

func (m *Manager) Lock() {
	_ = m.LockUser(legacyUserID)
}

func (m *Manager) State() State {
	return m.StateForUser(legacyUserID)
}

func (m *Manager) IsUnlocked() bool {
	return m.IsUnlockedForUser(legacyUserID)
}

func (m *Manager) MasterKey() ([]byte, error) {
	return m.MasterKeyForUser(legacyUserID)
}

func (m *Manager) Touch() error {
	return m.TouchUser(legacyUserID)
}

func (m *Manager) LastActivity() time.Time {
	return m.LastActivityForUser(legacyUserID)
}

func (m *Manager) LockIfIdle(now time.Time) bool {
	return m.LockUserIfIdle(legacyUserID, now)
}

func (m *Manager) getOrCreateLocked(userID string) *userVault {
	v := m.vaults[userID]
	if v == nil {
		v = &userVault{state: StateLocked}
		m.vaults[userID] = v
	}

	return v
}

func (m *Manager) lockVaultLocked(v *userVault) {
	clearKey(v.masterKey)
	v.masterKey = nil
	v.state = StateLocked
	v.lastActivity = time.Time{}
}

func clearKey(key []byte) {
	for i := range key {
		key[i] = 0
	}
}
