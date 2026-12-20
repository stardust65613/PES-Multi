-- ============================================
-- PES Migration 002: Authentication and Vault
-- ============================================

-- 1. Rebuild users with TEXT primary key.
CREATE TABLE users_new (
    id TEXT PRIMARY KEY,
    username TEXT NOT NULL UNIQUE,
    password_hash TEXT NOT NULL,
    password_salt BLOB,
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);

INSERT INTO users_new (
    id,
    username,
    password_hash,
    password_salt,
    created_at,
    updated_at
)
SELECT
    CAST(id AS TEXT),
    username,
    password_hash,
    NULL,
    created_at,
    updated_at
FROM users;

DROP TABLE users;
ALTER TABLE users_new RENAME TO users;

-- Only one administrator is allowed in MVP.
CREATE UNIQUE INDEX idx_users_single_admin
ON users ((1));


-- 2. Rebuild vault_metadata.
-- Legacy salt is retained as kdf_salt.
-- Legacy records without a nonce cannot be unlocked;
-- they must not be treated as valid initialized vaults.

CREATE TABLE vault_metadata_new (
    id INTEGER PRIMARY KEY CHECK (id = 1),

    encrypted_master_key BLOB NOT NULL,
    master_key_nonce BLOB NOT NULL,

    kdf_algorithm TEXT NOT NULL,
    kdf_salt BLOB NOT NULL,
    kdf_memory INTEGER NOT NULL,
    kdf_iterations INTEGER NOT NULL,
    kdf_parallelism INTEGER NOT NULL,

    key_version INTEGER NOT NULL DEFAULT 1,

    recovery_encrypted_master_key BLOB NOT NULL,
    recovery_nonce BLOB NOT NULL,
    recovery_salt BLOB NOT NULL,

    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);

INSERT INTO vault_metadata_new (
    id,
    encrypted_master_key,
    master_key_nonce,
    kdf_algorithm,
    kdf_salt,
    kdf_memory,
    kdf_iterations,
    kdf_parallelism,
    key_version,
    recovery_encrypted_master_key,
    recovery_nonce,
    recovery_salt,
    created_at,
    updated_at
)
SELECT
    id,
    COALESCE(encrypted_master_key, X''),
    X'',
    'argon2id',
    COALESCE(salt, X''),
    65536,
    3,
    4,
    1,
    X'',
    X'',
    X'',
    created_at,
    updated_at
FROM vault_metadata;

DROP TABLE vault_metadata;
ALTER TABLE vault_metadata_new RENAME TO vault_metadata;


-- 3. Recreate sessions.
-- Old sessions are intentionally invalidated because
-- they are not associated with an authenticated user.

DROP TABLE sessions;

CREATE TABLE sessions (
    id TEXT PRIMARY KEY,
    user_id TEXT NOT NULL,
    token_hash TEXT NOT NULL UNIQUE,

    expires_at TEXT NOT NULL,
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    last_activity_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    revoked_at TEXT,

    FOREIGN KEY (user_id)
        REFERENCES users(id)
        ON DELETE CASCADE
);

CREATE INDEX idx_sessions_user_id
ON sessions(user_id);

CREATE INDEX idx_sessions_active
ON sessions(user_id, expires_at)
WHERE revoked_at IS NULL;
