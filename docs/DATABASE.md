# PES Database Design

## 1. Database

PES uses SQLite for application metadata. Encrypted file objects are stored separately on the local filesystem.

The database schema evolves through versioned SQL migrations in:

```text
backend/internal/database/migrations/
```

Known migration files:
- `001_initial_schema.sql`
- `002_auth_vault_schema.sql`
- `003_recovery_kdf.sql`

Always inspect the actual migration SQL for the authoritative column definitions.

## 2. Single-user constraint

The MVP is intentionally single-user. The schema includes a database-level constraint intended to permit only one administrator account. Do not interpret the presence of a `users` table as multi-user support.

The Vault metadata uses a singleton record (`id = 1`) in the current design.

## 3. Main data concepts

| Concept | Purpose |
|---|---|
| User | The single local account and password-verification metadata |
| Session | An authenticated browser/device session |
| Vault metadata | Wrapped Master Key, KDF settings, key version, and recovery metadata |
| File metadata | File identity, display metadata, storage reference, and wrapped DEK |
| Folder metadata | Logical folder hierarchy |
| Audit record | Security-relevant application events, if enabled |

This is a conceptual summary, not a complete SQL schema. Column names and constraints must be read from the migration files.

## 4. Vault metadata

The Vault record is expected to store encrypted key material and parameters, not plaintext Master Key bytes.

Relevant design fields include:
- Encrypted Master Key.
- Master Key wrapping nonce.
- KDF algorithm identifier.
- KDF salt and parameters.
- Key version.
- Recovery-encrypted key material and associated nonce/salt, as defined by the recovery migration.

Never store a plaintext KEK or Master Key.

## 5. Migration policy

- Migrations are ordered and versioned.
- Applied migrations must be treated as immutable.
- Add a new migration for schema changes.
- Test both fresh installation and upgrade paths.
- Verify migration records after startup.
- Back up before migration on valuable environments.

## 6. Data consistency

File upload spans filesystem and database operations. Since SQLite transactions cannot atomically commit a filesystem write, the implementation must define a safe staging/commit/cleanup strategy.

A file must not appear as a valid downloadable record until its encrypted object is complete and metadata is committed. Failure paths must clean up orphaned temporary objects where possible.

## 7. Backup consistency

Back up SQLite and encrypted object storage as one logical dataset. A database-only backup may reference missing objects; an object-only backup may lack the metadata and wrapped keys needed to locate/decrypt them.

Use a database-consistent backup process and test restoration.
