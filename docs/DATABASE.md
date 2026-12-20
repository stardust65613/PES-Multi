# PES Database Design

**Project:** Personal Encrypted Storage (PES)  
**Architecture baseline:** Multi-user MVP  
**Status:** Target schema and migration design  
**Authority:** This document implements the database requirements in `SPEC.md` v2.0.1. If a schema detail changes, update `SPEC.md` and this document in the same change.

---

## 1. Purpose and status conventions

This document defines the target SQLite data model, integrity constraints, indexes, transaction boundaries, and the migration path from the existing Single-user database.

The current database is **not yet the target Multi-user schema**. Migrations `001`–`004` are the Single-user baseline with partial ownership metadata. The Multi-user schema below is a target design, not a claim that the migration or all tables have already been implemented.

Status labels:

- **Current:** present in the existing Single-user migrations/code as reviewed.
- **Target:** required by the Multi-user MVP.
- **Migration requirement:** must be performed by a new forward-only migration; never edit an applied migration.

## 2. Database engine and global rules

- Engine: SQLite.
- Database file: `/data/database/pes.db`.
- Ciphertext objects: `/data/storage/objects/`.
- Enable `PRAGMA foreign_keys = ON` for every database connection.
- Use transactions for all multi-row state transitions.
- WAL mode and a configured `busy_timeout` are recommended for the single-host deployment.
- Store timestamps in one consistent UTC representation. The application must parse and write them consistently.
- Use opaque text IDs (UUIDs or another cryptographically random identifier) for user-owned entities. Do not expose integer row IDs as authorization tokens.
- Never store plaintext passwords, session tokens, invitation tokens, recovery keys, KEKs, Master Keys, DEKs, or plaintext file contents.
- The database stores metadata and wrapped key material. The object directory stores ciphertext only.
- Do not use `ON DELETE CASCADE` for user-owned file/Vault data. Disabling an account is not deletion.

## 3. Current schema: Single-user migrations 001–004

This section records the current baseline so the migration is explicit.

### 3.1 Migration 001 — initial schema

- `users`: integer primary key, unique username, password hash, timestamps.
- `vault_metadata`: singleton row (`id = 1`) containing encrypted Master Key and salt.
- `folders`: integer ID, name, `parent_folder_id`, self-reference.
- `files`: integer ID, original filename, unique storage key, MIME type, plaintext size, optional folder ID.
- `sessions`: integer ID and unique token hash/expiry.
- `audit_logs`: integer ID, action, actor, resource ID, details JSON, timestamp.

### 3.2 Migration 002 — authentication and Vault metadata

- Rebuilds `users` with a text primary key and `password_salt`.
- Adds `idx_users_single_admin` as a unique expression index on a constant. This allows at most one row and is a **Single-user constraint**, not the Multi-user Admin constraint.
- Rebuilds `vault_metadata` but retains the singleton `id = 1` model. It adds encrypted Master Key nonce, KDF metadata, key version, and recovery fields.
- Rebuilds sessions with text IDs, `user_id`, token hash, expiry, activity, and revocation fields. Existing sessions are intentionally invalidated.

### 3.3 Migration 003 — recovery KDF

Adds recovery KDF memory, iteration, and parallelism parameters.

### 3.4 Migration 004 — file storage metadata

- Adds `user_id` to files and folders and assigns existing rows to the existing user.
- Adds a random `file_id` to file records.
- Adds wrapped-DEK and encryption-format metadata, including `wrapped_dek`, `dek_nonce`, `format_version`, and `dek_wrap_version`.
- Adds ownership indexes and triggers requiring non-null ownership on inserts/updates.

### 3.5 Known gaps in the current schema

The current schema remains Single-user because it has a one-row users constraint and singleton Vault metadata. It does not yet provide the target roles/status lifecycle, invitation records, per-user Vault rows, complete composite owner constraints, or the target audit actor/target model. A `user_id` column on files/folders alone does not establish complete Multi-user isolation.

## 4. Target entity model

| Table | One row represents | Ownership / relationship |
|---|---|---|
| `users` | One account | Self-reference for `created_by` |
| `vault_metadata` | One user's wrapped Vault keys | Exactly one per activated user |
| `sessions` | One browser/device session | Belongs to one user |
| `invitations` | One invitation token | Belongs to one pending user and one creating Admin |
| `folders` | One folder | Belongs to one owner; parent must have same owner |
| `files` | One encrypted file | Belongs to one owner; folder must have same owner |
| `audit_logs` | One security/admin event | Actor and optional target user |

The physical object namespace is shared. The database owner relationship and backend authorization are the security boundary; directory names are not.

## 5. Target schema

The following DDL is the normative Multi-user schema baseline. Migration implementation may split table rebuilds into multiple statements, but must preserve these semantics.

### 5.1 `users`

```sql
CREATE TABLE users (
    id TEXT PRIMARY KEY,
    username TEXT NOT NULL UNIQUE,
    password_hash TEXT,
    password_salt BLOB,
    role TEXT NOT NULL CHECK (role IN ('ADMIN', 'USER')),
    status TEXT NOT NULL CHECK (status IN ('PENDING', 'ACTIVE', 'DISABLED')),
    created_by TEXT,
    created_at DATETIME NOT NULL,
    updated_at DATETIME NOT NULL,
    FOREIGN KEY (created_by) REFERENCES users(id) ON DELETE RESTRICT,
    CHECK (
      (status = 'PENDING' AND password_hash IS NULL AND password_salt IS NULL)
      OR
      (status IN ('ACTIVE', 'DISABLED') AND password_hash IS NOT NULL AND password_salt IS NOT NULL)
    )
);

CREATE UNIQUE INDEX idx_users_single_admin
    ON users(role) WHERE role = 'ADMIN';
CREATE INDEX idx_users_status_created
    ON users(status, created_at);
```

Rules:

- The partial unique index enforces at most one Admin. Application setup creates exactly one Bootstrap Admin.
- `PENDING` users have no usable password credentials and no usable Vault until activation completes.
- `password_hash` stores the encoded Argon2id password-verification output; `password_salt` is the independent authentication salt used to derive it. Authentication Argon2id parameters are versioned in backend configuration. On successful login, a verifier can be upgraded when the configured parameters change.
- The authentication salt and Vault KEK salt are independent. Do not reuse a verifier as a KEK or reuse the same salt for both purposes.
- Do not expose a user-management API to promote a USER to ADMIN.
- The Bootstrap Admin cannot be disabled/deleted through ordinary user-management operations.

### 5.2 `vault_metadata`

```sql
CREATE TABLE vault_metadata (
    user_id TEXT PRIMARY KEY,
    encrypted_master_key BLOB NOT NULL,
    master_key_nonce BLOB NOT NULL,
    kdf_algorithm TEXT NOT NULL,
    kdf_salt BLOB NOT NULL,
    kdf_memory INTEGER NOT NULL,
    kdf_iterations INTEGER NOT NULL,
    kdf_parallelism INTEGER NOT NULL,
    key_version INTEGER NOT NULL,
    recovery_encrypted_key BLOB NOT NULL,
    recovery_key_nonce BLOB NOT NULL,
    recovery_kdf_salt BLOB NOT NULL,
    recovery_kdf_memory INTEGER NOT NULL,
    recovery_kdf_iterations INTEGER NOT NULL,
    recovery_kdf_parallelism INTEGER NOT NULL,
    created_at DATETIME NOT NULL,
    updated_at DATETIME NOT NULL,
    FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE RESTRICT
);
```

Rules:

- Exactly one Vault metadata row exists for each activated user.
- There is no global/singleton Vault row in the Multi-user schema.
- Each row contains only that user's wrapped Master Key and protected recovery material.
- The Admin's Vault is not shared with or used to initialize another account.
- No plaintext key is stored in this table.

### 5.3 `sessions`

```sql
CREATE TABLE sessions (
    id TEXT PRIMARY KEY,
    user_id TEXT NOT NULL,
    token_hash BLOB NOT NULL UNIQUE,
    expires_at DATETIME NOT NULL,
    created_at DATETIME NOT NULL,
    last_activity_at DATETIME NOT NULL,
    revoked_at DATETIME,
    FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE RESTRICT
);

CREATE INDEX idx_sessions_user_active
    ON sessions(user_id, revoked_at, expires_at);
```

Rules:

- Store only a cryptographic hash of the random session token.
- A non-null `revoked_at` revokes the session.
- Sessions are independent per device/browser. Multiple active sessions per user are allowed.
- Application restart invalidates persisted sessions; startup must revoke them before serving authenticated requests.

### 5.4 `invitations`

```sql
CREATE TABLE invitations (
    id TEXT PRIMARY KEY,
    user_id TEXT NOT NULL,
    token_hash BLOB NOT NULL UNIQUE,
    created_by TEXT NOT NULL,
    expires_at DATETIME NOT NULL,
    used_at DATETIME,
    created_at DATETIME NOT NULL,
    FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE RESTRICT,
    FOREIGN KEY (created_by) REFERENCES users(id) ON DELETE RESTRICT
);

CREATE INDEX idx_invitations_user_expiry
    ON invitations(user_id, expires_at);
CREATE UNIQUE INDEX idx_invitations_one_unused_per_user
    ON invitations(user_id) WHERE used_at IS NULL;
```

Rules:

- Generate high-entropy random tokens and store only their cryptographic hashes.
- The token is one-time and expires.
- Reissuing an invitation invalidates the previous unused invitation in the same transaction before inserting the new one. The prior invitation row may be deleted; the reissue action must be audited.
- Activation must atomically consume the invitation, set credentials, create Vault metadata, and transition the account to `ACTIVE`.

### 5.5 `folders`

```sql
CREATE TABLE folders (
    id TEXT PRIMARY KEY,
    owner_id TEXT NOT NULL,
    name TEXT NOT NULL,
    parent_id TEXT,
    created_at DATETIME NOT NULL,
    updated_at DATETIME NOT NULL,
    UNIQUE (owner_id, id),
    FOREIGN KEY (owner_id) REFERENCES users(id) ON DELETE RESTRICT,
    FOREIGN KEY (owner_id, parent_id) REFERENCES folders(owner_id, id)
);

CREATE INDEX idx_folders_owner_parent
    ON folders(owner_id, parent_id);
```

Rules:

- `owner_id` is always derived from authenticated server-side context.
- A parent folder must belong to the same owner.
- Root folders use `NULL` for `parent_id`.
- Folder deletion must reject non-empty folders unless a separately specified move/delete operation has safely handled all children and files. No cascading deletion is implied.

### 5.6 `files`

```sql
CREATE TABLE files (
    id TEXT PRIMARY KEY,
    owner_id TEXT NOT NULL,
    name TEXT NOT NULL,
    storage_key TEXT NOT NULL UNIQUE,
    folder_id TEXT,
    mime_type TEXT NOT NULL,
    size INTEGER NOT NULL CHECK (size >= 0),
    encrypted_size INTEGER NOT NULL CHECK (encrypted_size >= 0),
    wrapped_dek BLOB NOT NULL,
    wrap_nonce BLOB NOT NULL,
    wrap_version INTEGER NOT NULL,
    encryption_version INTEGER NOT NULL,
    created_at DATETIME NOT NULL,
    updated_at DATETIME NOT NULL,
    FOREIGN KEY (owner_id) REFERENCES users(id) ON DELETE RESTRICT,
    FOREIGN KEY (owner_id, folder_id) REFERENCES folders(owner_id, id)
);

CREATE INDEX idx_files_owner_created
    ON files(owner_id, created_at);
CREATE INDEX idx_files_owner_folder
    ON files(owner_id, folder_id);
```

Rules:

- `id` is the opaque logical file ID exposed by the API.
- `storage_key` is generated by the backend and maps to an opaque encrypted object. Never derive it from a user filename or accept it from the client.
- `wrapped_dek` is the file's DEK encrypted under the owning user's Master Key. `wrap_nonce` is its AES-GCM nonce.
- `encryption_version` identifies the ciphertext/file encryption format and its AAD contract. `wrap_version` identifies the DEK-wrapping format. Both are required for version-aware decryption.
- The composite foreign key prevents a file from referencing another user's folder.
- Root-level files use `NULL` for `folder_id`.

### 5.7 `audit_logs`

```sql
CREATE TABLE audit_logs (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    actor_user_id TEXT,
    target_user_id TEXT,
    action TEXT NOT NULL,
    resource_type TEXT,
    resource_id TEXT,
    status TEXT NOT NULL,
    ip_address TEXT,
    details_json TEXT,
    created_at DATETIME NOT NULL,
    FOREIGN KEY (actor_user_id) REFERENCES users(id) ON DELETE SET NULL,
    FOREIGN KEY (target_user_id) REFERENCES users(id) ON DELETE SET NULL
);

CREATE INDEX idx_audit_created
    ON audit_logs(created_at);
CREATE INDEX idx_audit_actor_created
    ON audit_logs(actor_user_id, created_at);
CREATE INDEX idx_audit_target_created
    ON audit_logs(target_user_id, created_at);
```

Rules:

- Record actor, optional target, action, resource, outcome, and timestamp.
- `details_json` may contain non-secret operational context only. It must never contain credentials, tokens, recovery material, keys, plaintext content, or sensitive request bodies.
- Deleting an account through the separate approved deletion workflow may leave audit events with null actor/target references; audit history must not be silently cascaded away.

## 6. Transaction boundaries

The following state changes must be atomic:

| Operation | Transaction contents |
|---|---|
| Bootstrap setup | Create the one Admin, password verifier, Vault metadata, and setup-complete state |
| Create USER | Create `PENDING` account and invitation record |
| Reissue invitation | Invalidate prior unused invitation and insert replacement |
| Activate account | Consume invitation, set password verifier, insert per-user Vault metadata, set `ACTIVE` |
| Login | Validate account and credentials, unwrap Vault key in memory, then persist session only after authentication succeeds |
| Logout | Revoke only the current session |
| Disable account | Set `DISABLED`, revoke all sessions, record audit event; preserve data |
| Re-enable account | Set `ACTIVE`; do not restore revoked sessions |
| Password change | Replace password verifier and wrapped Master Key/KDF metadata, revoke that user's sessions |
| Upload | Commit encrypted object and file metadata with cleanup/compensation on failure |
| Delete file | Coordinate object deletion, metadata finalization, and audit result; never report success before completion |

Filesystem operations cannot participate in a SQLite transaction. Upload/delete flows therefore require explicit temporary-object states or compensating cleanup so the database never falsely represents an incomplete operation as complete.

## 7. Ownership and query rules

- Resolve `owner_id` only from the authenticated session context.
- Every file/folder query must include `owner_id = current_user_id`.
- A client-supplied `owner_id`, `user_id`, role, or Vault ID is not authorization.
- Every folder parent lookup must include the same owner.
- Every file-folder relationship must be checked by the composite FK and service authorization.
- Admin user-management queries may read account-management fields only. They must not expose filenames, file metadata, Vault metadata, recovery material, or file contents of other users.
- Return a non-disclosing `404` for cross-user resource IDs where practical.

## 8. Migration from Single-user to Multi-user

### 8.1 Preconditions

1. Stop writes or enter maintenance mode.
2. Create a consistent backup of `pes.db` and the entire encrypted object directory.
3. Restore that backup into an isolated test environment and verify it before migration.
4. Confirm exactly one existing user and one usable Vault record.
5. Confirm every existing file/folder has been assigned to that user by migration 004.
6. Verify the existing Master Key can still be unwrapped and representative files can be decrypted before attempting migration.

Never run the Multi-user migration first against the only production copy.

### 8.2 Forward-only migration requirements

The next migration (proposed `005_multiuser_schema.sql`; the filename is not yet an implemented migration) must:

1. Remove the Single-user constant unique index and any obsolete singleton constraints/triggers only as part of a controlled table rebuild.
2. Rebuild `users` with `role` and `status`; preserve the existing user ID and username; set that existing account to `ADMIN` and `ACTIVE`; preserve its password verifier and authentication salt.
3. Rebuild `vault_metadata` from singleton `id = 1` to `user_id`; associate the existing wrapped Master Key, nonce, KDF parameters, key version, and recovery metadata with the existing user's ID. Do not derive a new Master Key.
4. Rebuild `sessions` using the target schema and revoke every pre-migration session. Existing session tokens must not remain valid.
5. Rebuild `folders` and `files` with text IDs and non-null owner IDs. Assign every existing record to the Bootstrap Admin.
6. Preserve existing file identifiers where possible. Use the existing `file_id` as the target logical `files.id` if it is unique and valid; otherwise create a stable mapping table during migration and update all references.
7. Preserve `storage_key` values and ciphertext objects byte-for-byte.
8. Preserve wrapped DEKs and their nonce/version metadata. Map legacy `dek_nonce` to the target wrap nonce, `format_version` to `encryption_version`, and `dek_wrap_version` to `wrap_version`. Preserve all values exactly. If a legacy record cannot be mapped without loss, abort migration rather than silently discard it.
9. Preserve plaintext size, MIME type, names, folder relationships, and timestamps. Derive `encrypted_size` from the actual encrypted object size; if an object is missing or unreadable, record the inconsistency and abort the migration rather than inventing a value.
10. Rebuild audit logs, preserving legacy action/resource/details/timestamps. Map a legacy actor to the Bootstrap Admin only when the old actor value unambiguously identifies that user; otherwise retain a null actor and mark legacy status as unknown.
11. Add the partial unique Admin index, ownership indexes, composite folder constraints, and invitation table.
12. Run `PRAGMA foreign_key_check` and application-level consistency checks before marking the migration complete.

### 8.3 Data preservation matrix

| Existing data | Migration result |
|---|---|
| Existing user | Becomes the Bootstrap Admin; same identity retained |
| Password verifier and salt | Preserved; no password reset solely because of migration |
| Wrapped Master Key and nonce | Preserved byte-for-byte where compatible |
| Master Key KDF parameters | Preserved |
| Recovery metadata | Preserved, including recovery KDF parameters |
| Existing sessions | Revoked; users log in again |
| Folders | Assigned to Bootstrap Admin; names/parent hierarchy preserved |
| File metadata | Assigned to Bootstrap Admin; metadata preserved |
| Wrapped DEKs | Preserved; no rewrapping unless compatibility testing proves it necessary |
| Ciphertext objects | Preserved byte-for-byte; no bulk re-encryption |
| Storage keys | Preserved |
| Audit history | Preserved where representable; ambiguous legacy actor is null/unknown |

### 8.4 Post-migration acceptance

- Existing Admin can log in and unlock the same Vault.
- Existing files decrypt and preview/download correctly.
- Existing ciphertext object hashes remain unchanged.
- All existing files/folders are owned by the Bootstrap Admin.
- Existing sessions are rejected.
- A newly activated USER has a separate Vault and no access to the Admin's objects.
- Disabling a USER preserves its encrypted objects and metadata.
- `PRAGMA foreign_key_check` returns no violations.
- Rollback is performed by restoring the pre-migration database and object backup, not by reverse SQL migration.

## 9. Retention and deletion

- `DISABLED` is a reversible account status, not a deletion state.
- No file, folder, Vault, or ciphertext row/object is deleted when disabling an account.
- Permanent deletion is outside the current MVP workflow and requires a separately approved retention, backup, audit, and object-deletion policy.
- The Bootstrap Admin cannot be deleted through ordinary account-management endpoints.

## 10. Database verification checklist

- [ ] Foreign keys are enabled on every connection.
- [ ] Exactly one Bootstrap Admin exists.
- [ ] Pending users cannot authenticate and have no Vault metadata.
- [ ] Each activated user has exactly one Vault metadata row.
- [ ] Session token hashes are unique; raw tokens are absent.
- [ ] Invitation token hashes are unique; tokens are one-time and expiring.
- [ ] Folder parent ownership is enforced.
- [ ] File-folder ownership is enforced.
- [ ] Every file and folder has a non-null owner.
- [ ] User disable does not delete user data.
- [ ] Admin queries cannot expose private file/Vault data.
- [ ] Migration preserves the original Vault and ciphertext.
- [ ] `PRAGMA foreign_key_check` passes after migration.

---

**End of DATABASE.md.**
