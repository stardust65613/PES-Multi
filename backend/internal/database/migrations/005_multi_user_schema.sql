
-- ============================================================
-- PES Migration 005: Multi-user Database Foundation
-- ============================================================
--
-- Purpose:
--   1. Introduce user roles and account statuses.
--   2. Convert singleton Vault metadata to per-user Vault.
--   3. Add invitation management.
--   4. Add audit actor/target relationships.
--   5. Enforce immutable resource ownership.
--   6. Enforce same-owner folder relationships.
--   7. Revoke existing sessions.
--
-- Compatibility:
--   - Fresh installation: zero users and zero Vault records.
--   - Existing installation: exactly one user and one Vault.
--
-- Existing user becomes Bootstrap Admin.
-- Existing encrypted key material is copied without modification.
--
-- IMPORTANT:
--   This migration must run inside the transaction provided
--   by the existing database migration runner.
--
-- ============================================================


-- ============================================================
-- 0. VALIDATE EXISTING DATABASE STATE
-- ============================================================
--
-- Migration 002 enforces at most one user.
-- Migration 001/002 creates the Vault table.
--
-- We support:
--   - 0 users + 0 Vault records (fresh installation)
--   - 1 user  + 1 Vault record  (existing installation)
--
-- Any inconsistent state aborts the migration.
--

CREATE TEMP TABLE migration_005_guard (
    valid INTEGER NOT NULL CHECK (valid = 1)
);

INSERT INTO migration_005_guard (valid)
SELECT CASE
    WHEN
        (SELECT COUNT(*) FROM users) IN (0, 1)
        AND
        (SELECT COUNT(*) FROM vault_metadata) IN (0, 1)
        AND
        (SELECT COUNT(*) FROM users) =
        (SELECT COUNT(*) FROM vault_metadata)
    THEN 1
    ELSE 0
END;

DROP TABLE migration_005_guard;


-- ============================================================
-- 1. USER ROLE AND ACCOUNT STATUS
-- ============================================================

-- New users default to USER.
ALTER TABLE users
ADD COLUMN role TEXT NOT NULL DEFAULT 'USER'
CHECK (role IN ('ADMIN', 'USER'));

-- New accounts default to PENDING.
ALTER TABLE users
ADD COLUMN status TEXT NOT NULL DEFAULT 'PENDING'
CHECK (status IN ('PENDING', 'ACTIVE', 'DISABLED'));

ALTER TABLE users
ADD COLUMN disabled_at TEXT;

-- Existing user becomes Bootstrap Admin.
UPDATE users
SET
    role = 'ADMIN',
    status = 'ACTIVE',
    disabled_at = NULL;

-- Remove the old one-user restriction.
DROP INDEX IF EXISTS idx_users_single_admin;

-- At most one ADMIN is allowed.
CREATE UNIQUE INDEX idx_users_one_admin
ON users(role)
WHERE role = 'ADMIN';

CREATE INDEX idx_users_status
ON users(status);


-- ============================================================
-- 2. PER-USER VAULT METADATA
-- ============================================================
--
-- Old schema:
--   vault_metadata(id = 1)
--
-- New schema:
--   vault_metadata(user_id PRIMARY KEY)
--
-- Every user owns exactly one Vault.
--
-- No encrypted material is decrypted or re-encrypted here.
-- All existing encrypted values are copied as-is.
--

CREATE TABLE vault_metadata_new (
    user_id TEXT PRIMARY KEY NOT NULL,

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

    recovery_kdf_memory INTEGER NOT NULL DEFAULT 65536,
    recovery_kdf_iterations INTEGER NOT NULL DEFAULT 3,
    recovery_kdf_parallelism INTEGER NOT NULL DEFAULT 4,

    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,

    FOREIGN KEY (user_id)
        REFERENCES users(id)
        ON UPDATE RESTRICT
        ON DELETE RESTRICT
);

-- Migrate the existing Vault to the existing user.
-- The validation in section 0 guarantees that if a Vault
-- exists, exactly one user exists.

INSERT INTO vault_metadata_new (
    user_id,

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

    recovery_kdf_memory,
    recovery_kdf_iterations,
    recovery_kdf_parallelism,

    created_at,
    updated_at
)
SELECT
    (SELECT id FROM users LIMIT 1),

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

    recovery_kdf_memory,
    recovery_kdf_iterations,
    recovery_kdf_parallelism,

    created_at,
    updated_at

FROM vault_metadata;

DROP TABLE vault_metadata;

ALTER TABLE vault_metadata_new
RENAME TO vault_metadata;


-- ============================================================
-- 3. INVITATIONS
-- ============================================================
--
-- Only token_hash is stored.
-- Plaintext invitation tokens must never be persisted.
--

CREATE TABLE invitations (
    id TEXT PRIMARY KEY NOT NULL,

    user_id TEXT NOT NULL,

    token_hash TEXT NOT NULL UNIQUE,

    created_by TEXT NOT NULL,

    expires_at TEXT NOT NULL,

    redeemed_at TEXT,
    revoked_at TEXT,

    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,

    FOREIGN KEY (user_id)
        REFERENCES users(id)
        ON UPDATE RESTRICT
        ON DELETE RESTRICT,

    FOREIGN KEY (created_by)
        REFERENCES users(id)
        ON UPDATE RESTRICT
        ON DELETE RESTRICT,

    CHECK (
        redeemed_at IS NULL
        OR revoked_at IS NULL
    )
);

CREATE INDEX idx_invitations_user_id
ON invitations(user_id);

-- One outstanding invitation per account.
--
-- Expired invitations must be explicitly revoked before
-- issuing a replacement invitation.

CREATE UNIQUE INDEX idx_invitations_one_pending_per_user
ON invitations(user_id)
WHERE redeemed_at IS NULL
  AND revoked_at IS NULL;

CREATE INDEX idx_invitations_active_token
ON invitations(token_hash, expires_at)
WHERE redeemed_at IS NULL
  AND revoked_at IS NULL;


-- ============================================================
-- 4. AUDIT LOG ACTOR AND TARGET
-- ============================================================
--
-- actor_user_id:
--   User who performed the action.
--
-- target_user_id:
--   User affected by the action.
--
-- Legacy audit records are preserved.
-- Their actor/target identity remains NULL because the old
-- actor field cannot safely establish a user relationship.
--

ALTER TABLE audit_logs
ADD COLUMN actor_user_id TEXT
REFERENCES users(id)
ON DELETE SET NULL;

ALTER TABLE audit_logs
ADD COLUMN target_user_id TEXT
REFERENCES users(id)
ON DELETE SET NULL;

CREATE INDEX idx_audit_logs_actor_user_id
ON audit_logs(actor_user_id);

CREATE INDEX idx_audit_logs_target_user_id
ON audit_logs(target_user_id);


-- ============================================================
-- 5. FOLDER OWNERSHIP
-- ============================================================
--
-- Existing migration 004 already created:
--   folders_require_user_id
--   folders_prevent_null_user_id
--
-- Do not recreate those triggers.
--
-- New rules:
--   - Folder ownership cannot change after creation.
--   - Parent and child folders must belong to the same user.
--

CREATE TRIGGER folders_prevent_owner_change
BEFORE UPDATE OF user_id ON folders

WHEN NEW.user_id <> OLD.user_id

BEGIN
    SELECT RAISE(
        ABORT,
        'folder ownership cannot be changed'
    );
END;


CREATE TRIGGER folders_parent_owner_insert
BEFORE INSERT ON folders

WHEN NEW.parent_folder_id IS NOT NULL
 AND NOT EXISTS (
    SELECT 1
    FROM folders parent
    WHERE parent.id = NEW.parent_folder_id
      AND parent.user_id = NEW.user_id
 )

BEGIN
    SELECT RAISE(
        ABORT,
        'parent folder must belong to the same user'
    );
END;


CREATE TRIGGER folders_parent_owner_update
BEFORE UPDATE OF parent_folder_id, user_id ON folders

WHEN NEW.parent_folder_id IS NOT NULL
 AND NOT EXISTS (
    SELECT 1
    FROM folders parent
    WHERE parent.id = NEW.parent_folder_id
      AND parent.user_id = NEW.user_id
 )

BEGIN
    SELECT RAISE(
        ABORT,
        'parent folder must belong to the same user'
    );
END;


-- ============================================================
-- 6. FILE OWNERSHIP
-- ============================================================
--
-- Existing migration 004 already created:
--   files_require_user_id
--   files_prevent_null_user_id
--
-- New rules:
--   - File ownership cannot change after creation.
--   - File and its parent folder must have the same owner.
--

CREATE TRIGGER files_prevent_owner_change
BEFORE UPDATE OF user_id ON files

WHEN NEW.user_id <> OLD.user_id

BEGIN
    SELECT RAISE(
        ABORT,
        'file ownership cannot be changed'
    );
END;


CREATE TRIGGER files_folder_owner_insert
BEFORE INSERT ON files

WHEN NEW.folder_id IS NOT NULL
 AND NOT EXISTS (
    SELECT 1
    FROM folders folder
    WHERE folder.id = NEW.folder_id
      AND folder.user_id = NEW.user_id
 )

BEGIN
    SELECT RAISE(
        ABORT,
        'folder must belong to the same user'
    );
END;


CREATE TRIGGER files_folder_owner_update
BEFORE UPDATE OF folder_id, user_id ON files

WHEN NEW.folder_id IS NOT NULL
 AND NOT EXISTS (
    SELECT 1
    FROM folders folder
    WHERE folder.id = NEW.folder_id
      AND folder.user_id = NEW.user_id
 )

BEGIN
    SELECT RAISE(
        ABORT,
        'folder must belong to the same user'
    );
END;


-- ============================================================
-- 7. REVOKE EXISTING SESSIONS
-- ============================================================
--
-- Existing sessions must not remain valid after migration.
-- Each user must authenticate again.
--

UPDATE sessions
SET revoked_at = CURRENT_TIMESTAMP
WHERE revoked_at IS NULL;


-- ============================================================
-- END OF MIGRATION 005
-- ============================================================
