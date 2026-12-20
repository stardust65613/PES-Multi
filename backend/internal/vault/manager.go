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
)

var (
	ErrVaultLocked       = errors.New("vault is locked")
	ErrInvalidMasterKey  = errors.New("Master Key must be 32 bytes")
	ErrInvalidIdlePeriod = errors.New("idle timeout must be positive")
)

// Manager safely manages the Master Key in application memory.
type Manager struct {
	mu sync.RWMutex

	state        State
	masterKey    []byte
	lastActivity time.Time
	idleTimeout  time.Duration
}

// NewManager creates a Vault Manager.
// The Vault always starts LOCKED.
func NewManager(idleTimeout time.Duration) (*Manager, error) {
	if idleTimeout <= 0 {
		return nil, ErrInvalidIdlePeriod
	}

	return &Manager{
		state:       StateLocked,
		idleTimeout: idleTimeout,
	}, nil
}

// Unlock stores a copy of the Master Key and opens the Vault.
func (m *Manager) Unlock(masterKey []byte) error {
	if len(masterKey) != crypto.KeySize {
		return ErrInvalidMasterKey
	}

	keyCopy := append([]byte(nil), masterKey...)

	m.mu.Lock()
	defer m.mu.Unlock()

	m.clearMasterKeyLocked()

	m.masterKey = keyCopy
	m.state = StateUnlocked
	m.lastActivity = time.Now()

	return nil
}

// Lock clears the in-memory Master Key and locks the Vault.
func (m *Manager) Lock() {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.clearMasterKeyLocked()
	m.state = StateLocked
	m.lastActivity = time.Time{}
}

// State returns the current Vault state.
func (m *Manager) State() State {
	m.mu.RLock()
	defer m.mu.RUnlock()

	return m.state
}

// IsUnlocked reports whether the Vault is currently unlocked.
func (m *Manager) IsUnlocked() bool {
	return m.State() == StateUnlocked
}

// MasterKey returns a copy of the Master Key.
// The caller is responsible for clearing the returned copy when finished.
func (m *Manager) MasterKey() ([]byte, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	if m.state != StateUnlocked || len(m.masterKey) != crypto.KeySize {
		return nil, ErrVaultLocked
	}

	return append([]byte(nil), m.masterKey...), nil
}

// Touch updates the shared Vault activity timestamp.
func (m *Manager) Touch() error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.state != StateUnlocked {
		return ErrVaultLocked
	}

	m.lastActivity = time.Now()
	return nil
}

// LastActivity returns the most recent Vault activity timestamp.
func (m *Manager) LastActivity() time.Time {
	m.mu.RLock()
	defer m.mu.RUnlock()

	return m.lastActivity
}

// LockIfIdle locks the Vault when the shared idle timeout has elapsed.
// Returns true if the Vault was locked by this call.
func (m *Manager) LockIfIdle(now time.Time) bool {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.state != StateUnlocked {
		return false
	}

	if m.lastActivity.IsZero() {
		return false
	}

	if now.Sub(m.lastActivity) < m.idleTimeout {
		return false
	}

	m.clearMasterKeyLocked()
	m.state = StateLocked
	m.lastActivity = time.Time{}

	return true
}

// clearMasterKeyLocked overwrites the current key before releasing its slice.
// Caller must hold m.mu.
func (m *Manager) clearMasterKeyLocked() {
	for i := range m.masterKey {
		m.masterKey[i] = 0
	}

	m.masterKey = nil
}
