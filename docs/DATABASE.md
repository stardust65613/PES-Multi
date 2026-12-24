# PES Database Design

**Project:** Personal Encrypted Storage (PES)  
**Architecture baseline:** Multi-user MVP  
**Status:** Implemented schema through migration `005_multi_user_schema.sql`  
**Authority:** `SPEC.md` is normative for scope and architecture. This document records the implemented SQLite schema, transaction boundaries, and known differences from the target DDL. `docs/API.md` is the frozen contract for API behavior.

---

## 1. Purpose and status

This document describes the SQLite data model used by the current backend. The database is migrated forward-only by the ordered SQL files in `backend/internal/database/migrations/`:

- `001_initial_schema.sql`
- `002_auth_vault_schema.sql`
- `003_recovery_kdf.sql`
- `004_file_storage.sql`
- `005_multi_user_schema.sql`

Migration `005` introduces user roles/statuses, per-user Vault metadata, invitations, audit actor/target links, immutable ownership triggers, and session revocation. No additional migration is required for the currently implemented Admin user-management, password-change, session-revocation, or audit API behavior.

**Schema note:** Some target DDL details in `SPEC.md` (for example nullable credential columns on `users`, text folder/file IDs, composite folder/file foreign keys, and separate audit status/resource columns) differ from the implemented migration `005` shape. Where they differ, this document describes the columns and constraints actually present in the migrated database. Application services enforce the remaining invariants and ownership rules.

## 2. Engine and global rules

- Engine: SQLite.
- Database file: configured by `PES_DATABASE_PATH` (deployed path `/data/database/pes.db`).
- Ciphertext objects: configured by `PES_STORAGE_PATH` (deployed path `/data/storage/objects/`).
- Enable `PRAGMA foreign_keys = ON` for every connection.
- Use a single database connection (`MaxOpenConns = 1`) with a configured `busy_timeout`.
- Use transactions for all multi-row state transitions.
- Store timestamps using the application's consistent SQLite text timestamp format (`CURRENT_TIMESTAMP` / `YYYY-MM-DD HH:MM:SS`).
- Use opaque random IDs for users, sessions, invitations, and file IDs. Folder IDs remain positive integers in the current implementation and are always scoped by owner.
- Never store plaintext passwords, session tokens, invitation tokens, recovery keys, KEKs, Master Keys, DEKs, or plaintext file contents.
- Do not use `ON DELETE CASCADE` for user-owned file/Vault data. Disabling an account is not deletion; no account-deletion endpoint is currently implemented.

## 3. Migration summary

### 3.1 Migration 001 — initial schema

- Created legacy `users`, singleton `vault_metadata`, `folders`, `files`, `sessions`, and `audit_logs` tables.

### 3.2 Migration 002 — authentication and Vault metadata

- Rebuilt `users` with text primary key, password verifier, authentication salt, and timestamps. Added the Single-user one-row index `idx_users_single_admin`.
- Rebuilt `vault_metadata` with singleton `id = 1`, wrapped Master Key, nonce, KDF parameters, key version, and recovery fields.
- Rebuilt `sessions` with text IDs, `user_id`, unique token hash, expiry, activity, and revocation fields. Existing sessions were invalidated.
- Legacy records with missing Vault nonce are not valid initialized Vaults.

### 3.3 Migration 003 — recovery KDF

- Added `recovery_kdf_memory`, `recovery_kdf_iterations`, and `recovery_kdf_parallelism` to `vault_metadata`.

### 3.4 Migration 004 — file storage metadata

- Added `user_id` to files and folders and assigned existing rows to the existing user.
- Added unique `file_id`, wrapped-DEK metadata (`wrapped_dek`, `dek_nonce`, `format_version`, `dek_wrap_version`), and ownership indexes.
- Added triggers requiring non-null `user_id` on insert/update.

### 3.5 Migration 005 — multi-user foundation

- Validated that the database contained either zero users/zero Vaults or one user/one Vault.
- Added `role`, `status`, and `disabled_at` to `users`; converted the existing user to `ADMIN`/`ACTIVE`; replaced the Single-user index with the partial unique Admin index.
- Rebuilt `vault_metadata` keyed by `user_id` and copied existing encrypted material unchanged.
- Created `invitations` with hashed tokens, expiry, redemption/revocation timestamps, and one-outstanding-invitation enforcement.
- Added `actor_user_id` and `target_user_id` to `audit_logs` while preserving legacy columns/rows.
- Added ownership immutability and same-owner parent/folder triggers for folders and files.
- Revoked all pre-migration sessions.

## 4. Implemented entity model

| Table | One row represents | Ownership / relationship |
|---|---|---|
| `users` | One account | Exactly one `ADMIN` via partial unique index; any number of `USER` accounts |
| `vault_metadata` | One user's wrapped Vault keys | Exactly one per activated user; `user_id` foreign key to `users` |
| `sessions` | One browser/device session | Belongs to one user; token stored only as hash |
| `invitations` | One activation invitation | Belongs to one `PENDING` user and one creating Admin |
| `folders` | One folder | Belongs to one owner; parent must have the same owner |
| `files` | One encrypted file | Belongs to one owner; folder must have the same owner |
| `audit_logs` | One security/admin event | Actor and optional target user, with legacy columns retained |

The physical object namespace is shared. The database owner relationship and backend authorization are the security boundary; directory names are not.

## 5. Implemented tables

### 5.1 `users`

Implemented shape after migration `005`:

```sql
CREATE TABLE users (
    id TEXT PRIMARY KEY,
    username TEXT NOT NULL UNIQUE,
    password_hash TEXT NOT NULL,
    password_salt BLOB,
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    role TEXT NOT NULL DEFAULT 'USER' CHECK (role IN ('ADMIN', 'USER')),
    status TEXT NOT NULL DEFAULT 'PENDING'
        CHECK (status IN ('PENDING', 'ACTIVE', 'DISABLED')),
    disabled_at TEXT
);

CREATE UNIQUE INDEX idx_users_one_admin
    ON users(role) WHERE role = 'ADMIN';
CREATE INDEX idx_users_status ON users(status);
```

Rules and application-enforced invariants:

- At most one `ADMIN` exists; setup creates the Bootstrap Admin. There is no promote-to-ADMIN endpoint.
- `PENDING` accounts are created with empty verifier/salt values and no `vault_metadata` row; activation replaces them with real password credentials and Vault metadata and sets `ACTIVE`.
- Because migration `005` did not rebuild `users`, the database columns are not nullable and there is no DB-level `CHECK` tying credential emptiness to `PENDING`. Services enforce that PENDING accounts cannot authenticate and have no usable Vault.
- `DISABLED` accounts preserve all data. Re-enabling an activated account returns it to `ACTIVE`; re-enabling a disabled pre-activation account returns it to `PENDING`. Revoked sessions are never restored.
- The Bootstrap Admin cannot be disabled, session-revoked, or deleted through Admin user-management operations.

### 5.2 `vault_metadata`

Implemented shape after migration `005`:

```sql
CREATE TABLE vault_metadata (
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
    FOREIGN KEY (user_id) REFERENCES users(id)
        ON UPDATE RESTRICT ON DELETE RESTRICT
);
```

Rules:

- Exactly one Vault metadata row exists for each activated user; `PENDING` users have none.
- Each row contains only that user's wrapped Master Key, password-derived KDF metadata, and protected recovery material.
- No plaintext key is stored in this table.
- Password change and recovery re-wrap the same Master Key under a new password-derived KEK and update the password-derived columns only; recovery metadata and the Recovery Key are preserved in the current implementation.
- The Admin's Vault is independent and is never used to initialize another account.

### 5.3 `sessions`

Implemented shape:

```sql
CREATE TABLE sessions (
    id TEXT PRIMARY KEY,
    user_id TEXT NOT NULL,
    token_hash TEXT NOT NULL UNIQUE,
    expires_at TEXT NOT NULL,
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    last_activity_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    revoked_at TEXT,
    FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
);

CREATE INDEX idx_sessions_user_id ON sessions(user_id);
CREATE INDEX idx_sessions_active
    ON sessions(user_id, expires_at) WHERE revoked_at IS NULL;
```

Rules:

- Store only a cryptographic hash of the random session token.
- A non-null `revoked_at` revokes the session.
- Multiple active sessions per user are allowed; sessions are independent per browser/device.
- Disabling a user, changing that user's password, or explicitly revoking that user's sessions sets `revoked_at` on all unrevoked sessions for that user. Other users' sessions are unaffected.
- Application restart revokes persisted sessions before serving traffic.

### 5.4 `invitations`

Implemented shape:

```sql
CREATE TABLE invitations (
    id TEXT PRIMARY KEY NOT NULL,
    user_id TEXT NOT NULL,
    token_hash TEXT NOT NULL UNIQUE,
    created_by TEXT NOT NULL,
    expires_at TEXT NOT NULL,
    redeemed_at TEXT,
    revoked_at TEXT,
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    FOREIGN KEY (user_id) REFERENCES users(id)
        ON UPDATE RESTRICT ON DELETE RESTRICT,
    FOREIGN KEY (created_by) REFERENCES users(id)
        ON UPDATE RESTRICT ON DELETE RESTRICT,
    CHECK (redeemed_at IS NULL OR revoked_at IS NULL)
);

CREATE INDEX idx_invitations_user_id ON invitations(user_id);
CREATE UNIQUE INDEX idx_invitations_one_pending_per_user
    ON invitations(user_id)
    WHERE redeemed_at IS NULL AND revoked_at IS NULL;
CREATE INDEX idx_invitations_active_token
    ON invitations(token_hash, expires_at)
    WHERE redeemed_at IS NULL AND revoked_at IS NULL;
```

Rules:

- Raw invitation tokens are returned only once at creation; only the token hash is stored.
- Invitations expire 24 hours after creation.
- An outstanding invitation is one with `redeemed_at IS NULL AND revoked_at IS NULL`. The unique partial index enforces at most one per user, **including expired but unrevoked invitations**. Reissue requires explicitly revoking the outstanding invitation first; it does not auto-revoke the prior invitation.
- Activation atomically revalidates token hash, expiry, unredeemed/unrevoked state, and `PENDING` user status, then marks the invitation redeemed and activates the user.
- Redemption and revocation are mutually exclusive (`redeemed_at` or `revoked_at`, not both).

### 5.5 `folders`

Implemented shape after migrations `001`, `004`, and `005`:

```sql
-- Core columns from migration 001 plus migration 004 ownership.
CREATE TABLE folders (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    name TEXT NOT NULL,
    parent_folder_id INTEGER,
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    user_id TEXT REFERENCES users(id) ON DELETE CASCADE,
    FOREIGN KEY (parent_folder_id) REFERENCES folders(id) ON DELETE CASCADE
);

CREATE INDEX idx_folders_user_id ON folders(user_id);
```

Triggers from migrations `004` and `005` enforce:

- `user_id` is required on insert and cannot become null on update.
- Folder ownership (`user_id`) cannot change after creation.
- A non-null parent folder must belong to the same user on insert and update.

Application rules:

- Folder IDs are positive integers; all queries include the session user's `user_id`.
- Folder deletion is rejected by the service while the folder contains child folders or files; no cascade deletion is exposed through the API.

### 5.6 `files`

Implemented shape after migrations `001`, `004`, and `005`:

```sql
-- Core columns from migration 001 plus migration 004 encryption/ownership columns.
CREATE TABLE files (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    original_name TEXT NOT NULL,
    storage_key TEXT NOT NULL UNIQUE,
    mime_type TEXT,
    size_bytes INTEGER NOT NULL DEFAULT 0,
    folder_id INTEGER,
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    user_id TEXT REFERENCES users(id) ON DELETE CASCADE,
    file_id TEXT,
    wrapped_dek BLOB,
    dek_nonce BLOB,
    format_version INTEGER,
    dek_wrap_version INTEGER,
    FOREIGN KEY (folder_id) REFERENCES folders(id) ON DELETE SET NULL
);

CREATE UNIQUE INDEX idx_files_file_id ON files(file_id);
CREATE INDEX idx_files_user_id ON files(user_id);
```

Rules and triggers:

- `file_id` is the opaque logical file identifier exposed by the API.
- `storage_key` is generated by the backend and maps to an opaque encrypted object. It is never derived from a filename or accepted from the client.
- `wrapped_dek` is the file's DEK encrypted under the owning user's Master Key; `dek_nonce`, `format_version`, and `dek_wrap_version` describe wrapping/encryption metadata.
- `user_id` is required, immutable, and every file/folder relationship is checked so the folder has the same owner as the file.
- File metadata API responses never include `storage_key`, wrapped DEKs, nonces, or internal paths.

### 5.7 `audit_logs`

Implemented shape after migrations `001` and `005`:

```sql
CREATE TABLE audit_logs (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    action TEXT NOT NULL,
    actor TEXT,
    resource_id INTEGER,
    details_json TEXT,
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    actor_user_id TEXT REFERENCES users(id) ON DELETE SET NULL,
    target_user_id TEXT REFERENCES users(id) ON DELETE SET NULL
);

CREATE INDEX idx_audit_logs_actor_user_id ON audit_logs(actor_user_id);
CREATE INDEX idx_audit_logs_target_user_id ON audit_logs(target_user_id);
```

Rules:

- `action`, `actor`, `resource_id`, and `details_json` are legacy columns retained for compatibility.
- `actor_user_id` and `target_user_id` record account relationships used for role-scoped audit visibility.
- `audit.Write` stores operational `resource_type` and opaque `resource_id` inside `details_json`; `details_json` must contain only non-secret operational context and must never contain credentials, tokens, recovery material, hashes, keys, plaintext content, filenames, or private file metadata.
- `GET /api/audit` enforces role-based visibility (`ADMIN` all; `USER` only rows where they are actor or target) and projects a strict allowlist of safe scalar detail keys (`status`, `previous_status`, `revoked_sessions`, `reason`, `role`, `username`, `expires_at`). See `docs/API.md`.
- Legacy rows may have null actor/target relationships; they remain visible only to Admin and are sanitized through the same projection.

## 6. Transaction boundaries

Multi-row state changes are atomic:

| Operation | Transaction contents |
|---|---|
| Bootstrap setup | Create one `ADMIN`, password verifier, and `vault_metadata` row |
| Create USER | Insert `PENDING` user and `user.create` audit row |
| Create invitation | Validate target/outstanding state, insert invitation hash, write `invitation.create` audit row |
| Revoke invitation | Mark invitation revoked and write `invitation.revoke` audit row |
| Activate account | Revalidate invitation/user, consume invitation, set credentials/status `ACTIVE`, insert per-user Vault metadata, write `invitation.redeem`/`user.activate` audit rows |
| Disable/re-enable account | Update status/disabled timestamp, revoke unrevoked sessions, write `user.disable`/`user.enable` audit row; lock target Vault after commit |
| Revoke user sessions | Revoke unrevoked sessions for target user and write `session.revoke_all` audit row; lock target Vault after commit |
| Password change | Revalidate user/expected verifier, replace password verifier and password-derived Vault metadata, revoke all sessions for that user, write `user.password_change` audit row; lock user's Vault after commit |
| Login | Validate account/credentials, unwrap key in memory, persist session, unlock only that user's Vault |
| Logout | Revoke current session; lock user's Vault only when no active sessions remain |
| Upload | Persist encrypted object and metadata with cleanup/compensation on failure |
| Delete file | Coordinate object deletion and metadata deletion; never report success before completion |

Crypto preparation for activation and password change (Argon2id derivation, key wrapping) occurs outside the database transaction; the transaction revalidates account/invitation state and commits all database mutations together. Filesystem operations cannot participate in a SQLite transaction, so file flows use explicit cleanup/compensation.

## 7. Ownership and query rules

- Resolve `user_id` only from the authenticated session context.
- Every file/folder query includes `user_id = current_user_id`.
- A client-supplied `owner_id`, `user_id`, role, or Vault ID is not authorization data.
- Every folder parent lookup includes the same owner.
- Every file-folder relationship is checked by the same-owner triggers and service authorization.
- Admin user-management queries read account metadata only. They never expose filenames, private file metadata, Vault metadata, recovery material, wrapped keys, or file contents.
- Return a non-disclosing `404` for cross-user resource IDs.

## 8. Migration from Single-user to Multi-user

Migration `005_multi_user_schema.sql` is implemented and forward-only:

1. It aborts unless existing counts are 0/0 or 1 user/1 Vault.
2. It preserves the existing user's ID, username, password verifier/salt, and timestamps; the user becomes the sole `ADMIN`/`ACTIVE`.
3. It copies existing wrapped Master Key, nonce, KDF parameters, key version, recovery material, and timestamps into the per-user `vault_metadata` row without decrypting or re-encrypting.
4. It creates the invitation, audit-link, and ownership-control structures.
5. It revokes every pre-migration session.
6. It runs inside the migration runner transaction, so validation or DDL failure aborts the migration.

Migration `005` does not rebuild folder/file tables into the target text-ID/composite-FK shape or rebuild `users` into the target nullable-credential CHECK shape; equivalent ownership and lifecycle rules are enforced by the existing columns, triggers, and services described above. Rollback for a production migration is restore from the pre-migration database and object backup, not reverse SQL.

## 9. Retention and deletion

- `DISABLED` is a reversible status, not a deletion state.
- No file, folder, Vault, or ciphertext row/object is deleted when disabling an account or revoking sessions.
- Permanent account deletion is outside the current backend workflow.
- The Bootstrap Admin cannot be disabled, session-revoked, or deleted through ordinary user-management endpoints.

## 10. Verification checklist

- [ ] Foreign keys are enabled on every connection.
- [x] Exactly one Bootstrap Admin exists.
- [x] Pending users cannot authenticate and have no Vault metadata.
- [x] Each activated user has exactly one Vault metadata row.
- [x] Session token hashes are unique; raw tokens are absent.
- [x] Invitation token hashes are unique; one outstanding invitation per user; expired invitations require explicit revoke.
- [x] Folder parent ownership is enforced.
- [x] File-folder ownership is enforced.
- [x] Every file and folder has non-null, immutable ownership.
- [x] User disable/revoke preserves user data and locks only the target Vault.
- [x] Admin user/audit APIs cannot expose private file/Vault data or secrets.
- [x] Migration preserves the original Vault and ciphertext.

---

**End of DATABASE.md.**
