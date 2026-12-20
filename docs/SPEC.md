# Personal Encrypted Storage (PES)
## Technical Specification – MVP

**Project:** Personal Encrypted Storage  
**Version:** 2.0.1  
**Status:** Architecture Baseline – Multi-user MVP  
**Platform:** Linux  
**Deployment:** Docker Compose  
**Network:** Local Area Network (LAN)  
**Architecture:** Modular Monolith

> **Architecture baseline:** Multi-user MVP. This specification supersedes the previous Single-user scope. Detailed migration SQL and implementation-specific API schemas must be reviewed before implementation.

---

# 1. Overview

## 1.1. Project Description

Personal Encrypted Storage (PES) is a self-hosted file storage system running on a personal Linux computer.

The system provides a web interface that allows users to authenticate from other devices within the same LAN, upload files, manage folders, preview files, and download stored files.

All files must be encrypted on the server before being written to persistent storage.

The system must never store original plaintext files in the storage directory.

## 1.2. Objectives

The primary objectives are:

- Provide centralized personal file storage.
- Allow access from multiple devices through a web browser.
- Encrypt files before persistent storage.
- Protect encryption keys using a secure key hierarchy.
- Authenticate users before granting access to stored files.
- Support file upload, download, preview, and management.
- Operate entirely on a personal Linux machine.
- Avoid dependencies on third-party cloud storage services.

## 1.3. Scope

### In Scope

- Multi-user authentication with Admin-managed account creation.
- One Bootstrap Admin account in MVP; no Admin creation or promotion through the UI.
- Two roles: `ADMIN` and `USER`.
- Account lifecycle: `PENDING`, `ACTIVE`, and `DISABLED`.
- Invitation-based account activation using one-time, expiring tokens.
- Independent sessions per user and per device/browser.
- One independent Vault and Master Key per user.
- Shared Vault state across that user's valid sessions.
- Vault lock and unlock.
- Server-side file encryption.
- AES-256-GCM authenticated encryption.
- Per-file Data Encryption Keys (DEK).
- Master Key and KEK management.
- Private file and folder ownership.
- File preview, download, rename, move, and deletion.
- Admin account and system management.
- Audit logging for security-sensitive actions.
- LAN-only network access.
- Docker Compose deployment.

### Out of Scope

- Public registration.
- Multiple Admin accounts or Admin role promotion through the UI.
- File sharing between users.
- Admin access to another user's files, plaintext, Vault, or encryption keys.
- Cross-user search or shared folders.
- External Internet access.
- Mobile native applications.
- Distributed storage.
- File synchronization between servers.
- File versioning.
- Deduplication.
- WebDAV.
- Full-text indexing.

### MVP Account and Access Rules

- The initial setup creates exactly one Bootstrap Admin.
- The Admin creates USER accounts and issues activation invitations.
- A newly created account remains `PENDING` until the invitation is redeemed.
- Each user owns an isolated namespace of files, folders, sessions, and Vault metadata.
- The backend derives the acting user identity from the authenticated session. Client-supplied owner IDs must never be treated as authorization.
- Admin privileges are limited to account and system management. Admin status does not bypass file ownership or Vault isolation.
- Disabling an account revokes its sessions and prevents further access but does not immediately delete its encrypted objects or metadata.
- Account and data deletion is a separate, explicit workflow.
- If a user loses both their password and recovery key, their existing Vault is unrecoverable. There is no encryption bypass.

---

# 2. System Architecture

## 2.1. Architecture Overview

PES follows a Modular Monolith architecture.

All backend modules run inside one Go application. The frontend is a separate Vue application served through a reverse proxy.

```text
+------------------------------------------------------+
|                  Client Devices                      |
|                                                      |
|       Laptop       Desktop       Mobile              |
|                         |                            |
|                    Web Browser                       |
+-------------------------+----------------------------+
                          |
                          | HTTPS / LAN
                          |
+-------------------------v----------------------------+
|                  Linux Host                          |
|                                                      |
|  +------------------------------------------------+  |
|  |                    Caddy                        |  |
|  |              Reverse Proxy / TLS                |  |
|  +-------------------------+----------------------+  |
|                            |                         |
|             +--------------+--------------+          |
|             |                             |          |
|  +----------v-----------+      +----------v--------+ |
|  |    Vue Frontend      |      |    Go Backend     | |
|  |                      |      |                    | |
|  |  File Manager        |      | Authentication     | |
|  |  Upload Interface    |      | Vault Manager      | |
|  |  File Preview        |      | File Service       | |
|  |  Storage Dashboard   |      | Encryption Engine  | |
|  +----------------------+      | Storage Service    | |
|                                | Audit Service       | |
|                                +----------+---------+ |
|                                           |           |
|                              +------------+---------+ |
|                              |                      | |
|                     +--------v------+    +----------v--+
|                     | SQLite        |    | File Storage|
|                     |               |    |             |
|                     | Metadata      |    | Ciphertext  |
|                     | Sessions      |    | Objects     |
|                     | Audit Logs    |    |             |
|                     +---------------+    +-------------+
+------------------------------------------------------+
```

## 2.2. Component Responsibilities

| Component | Responsibility |
|---|---|
| Caddy | HTTPS termination and reverse proxy |
| Frontend | Login, invitation activation, file management, and Admin UI |
| Backend API | Request handling, authentication middleware, authorization, and ownership enforcement |
| Authentication | Password verification, invitation activation, and session lifecycle |
| User Management | Admin-managed account lifecycle, status changes, and session revocation |
| Authorization | Role checks and resource ownership checks |
| Vault Manager | Per-user Master Key lifecycle and shared per-user Vault state |
| Encryption Engine | File encryption/decryption, DEK generation, and key wrapping |
| File Service | User-owned file and folder operations |
| Storage Service | Opaque encrypted-object filesystem operations |
| Database | User, Vault, session, invitation, file, folder, and audit metadata |
| Audit Service | Security and administrative event recording |

## 2.3. Architectural Principles

1. The backend is the only component allowed to access persistent file storage.
2. The frontend must never access the host filesystem.
3. Files must be encrypted before being committed to persistent storage.
4. Encryption keys must never be returned to the frontend.
5. Every protected operation must require a valid authenticated session.
6. Every file and folder operation must enforce ownership on the backend.
7. The authenticated user ID must come from trusted session context, never from a client-supplied owner ID.
8. Admin role grants account/system management only; it does not grant access to another user's files or Vault.
9. Every user has an independent Vault and Master Key.
10. Vault state is shared across valid sessions belonging to the same user, but never shared across different users.
11. Encryption and storage operations must be independent modules.
12. Persistent storage must contain ciphertext, not plaintext.
13. Disabling an account must not implicitly delete its stored data.
14. No recovery or administrative bypass may decrypt a user's Vault without the required recovery material.

---

# 3. Technology Stack

| Layer | Technology |
|---|---|
| Backend | Go |
| Frontend | Vue 3 |
| Language | TypeScript |
| UI | Tailwind CSS |
| Database | SQLite |
| Database Access | database/sql or sqlc |
| Encryption | Go crypto/aes |
| Key Derivation | Argon2id |
| Authentication | Secure Cookie Session |
| Reverse Proxy | Caddy |
| Deployment | Docker Compose |
| Backend Testing | Go Test |
| Frontend Testing | Vitest |
| E2E Testing | Playwright |

## 3.1. Dependencies

Backend dependencies should be kept minimal.

Required cryptographic dependencies:

- Go standard library crypto/aes.
- Go standard library crypto/cipher.
- Go standard library crypto/rand.
- `golang.org/x/crypto/argon2`.

All cryptographic operations must use established libraries and secure random number generation.

Do not implement custom cryptographic algorithms.

---

# 4. Security Architecture

## 4.1. Threat Model

PES primarily protects against:

- Unauthorized users accessing the web interface.
- Unauthorized access to stored files.
- Theft of the storage disk or offline storage snapshots.
- Accidental or malicious modification of encrypted files.
- Unauthorized access through network connections outside the LAN.

PES does not guarantee protection against:

- Root-level compromise of the running Linux server.
- Malware with sufficient privileges to access application memory.
- Physical attacks against an unlocked server.
- A compromised authenticated browser.
- Complete destruction of the storage disk without backup.

Server-side encryption means the server possesses the ability to decrypt files.

## 4.2. Authentication and Account Lifecycle

PES supports two roles in MVP:

| Role | Permissions |
|---|---|
| `ADMIN` | Create and manage user accounts, issue/reissue invitations, disable accounts, revoke sessions, and view permitted system-level status |
| `USER` | Manage only their own Vault, files, folders, sessions, and personal security settings |

There is exactly one Bootstrap Admin in MVP. The application must not expose an operation to create another Admin or promote a USER to ADMIN.

### 4.2.1. Initial Setup

Initial setup is permitted only while no user account exists.

1. Client requests setup availability.
2. Backend confirms that no Admin or user account has been initialized.
3. Client submits the initial Admin username and password over HTTPS.
4. Backend creates the Admin password verifier using Argon2id with an authentication-specific salt and derivation context.
5. Backend generates a random 256-bit Master Key for the Admin.
6. Backend generates a separate random salt and derives the Admin's KEK using Argon2id with encryption-specific parameters and derivation context.
7. Backend wraps the Admin's Master Key using AES-256-GCM and persists the wrapped key and KDF metadata in the Admin's Vault record.
8. Backend creates and presents the Admin recovery key once; the Admin must store it separately from the server.
9. Backend marks initial setup complete. Further setup attempts must be rejected.

Setup must be atomic. Partial initialization must not leave the application in a state that permits another Bootstrap Admin to be created. Concurrent setup requests must not create multiple Admin accounts.

### 4.2.2. Admin-created User and Invitation Activation

1. An authenticated Admin submits a request to create a USER account.
2. Backend validates the username and creates a `PENDING` user record with role `USER`.
3. Backend generates a cryptographically random, one-time invitation token with an expiry time.
4. Only a cryptographic hash of the invitation token is persisted.
5. The invitation token is presented to the Admin for delivery to the intended user. It must not be written to application logs.
6. The invited user opens the activation flow and submits the invitation token, a new password, and the required Vault initialization inputs.
7. Backend validates that the token exists, has not expired, has not been used, and belongs to a `PENDING` account.
8. Backend creates the user's password verifier, generates a new independent Master Key, derives a KEK, wraps the Master Key, and creates recovery material.
9. Backend atomically marks the invitation as used and the account as `ACTIVE`.
10. The new user receives their recovery key once and must store it separately from the server.

Each user must receive a new independent Vault. The Admin's Master Key must never be reused for another user.

### 4.2.3. Login

1. Client submits username and password over HTTPS.
2. Backend applies login rate limiting and retrieves the user record.
3. Backend rejects accounts that are not `ACTIVE`.
4. Backend verifies the password using the authentication password verifier.
5. Backend derives the user's encryption KEK from the submitted password using the independent KDF salt and parameters stored in that user's `vault_metadata`.
6. Backend attempts to unwrap that user's encrypted Master Key.
7. If password verification or Master Key unwrapping fails, login fails and no authenticated session is created.
8. After both checks succeed, backend makes the Master Key available to that user's Vault Manager entry and creates an independent session.
9. Backend stores only a cryptographic hash of the random session token and returns the token through a secure cookie.

A successful password check alone is not sufficient to establish a successful login. The Master Key must also be unwrapped successfully.

### 4.2.4. Authenticated Requests

1. Backend reads the session cookie and hashes its token.
2. Backend looks up the corresponding session record and associated user.
3. Backend rejects missing, expired, revoked, or disabled-user sessions.
4. Backend derives the current user identity and role from trusted server-side session data.
5. Backend updates that session's `last_activity_at` according to the idle-timeout policy.
6. Admin endpoints additionally require the `ADMIN` role.
7. File operations require an unlocked Vault for the authenticated user and must enforce that the requested resource belongs to that same user.

The backend must never trust `user_id`, `owner_id`, role, or Vault identity supplied by the frontend as proof of authorization.

### 4.2.5. Logout

1. Backend identifies the current session from the cookie.
2. Backend marks only that session as revoked.
3. Backend expires the session cookie in the response.
4. Other valid sessions belonging to the same user remain active.
5. The user's Vault remains UNLOCKED while at least one valid session remains and that user's shared Vault idle timeout has not elapsed.
6. If no valid session remains, the user's Vault locks and its in-memory key material is cleared as far as the Go runtime permits.

### 4.2.6. Password Change

Password change follows Section 5.9. It applies only to the authenticated user's account. After a successful password change, all sessions belonging to that user are revoked and the user must log in again on each device. Other users' sessions and Vaults are unaffected.

### 4.2.7. Account Disable and Deletion

- Only the Admin may disable a USER account.
- The Bootstrap Admin account cannot be disabled or deleted through ordinary user-management operations in MVP.
- Disabling an account changes its status to `DISABLED`, revokes all its sessions, locks its Vault, and prevents future authentication and file operations.
- Disabling does not delete the account's Vault metadata, file metadata, folders, or encrypted objects.
- Re-enabling an account is an explicit Admin action and does not restore revoked sessions; the user must log in again.
- Permanent account/data deletion is a separate workflow, outside the immediate disable operation. It requires explicit confirmation and a defined deletion/retention procedure.
- The system must not silently delete encrypted data as a side effect of disabling an account.

## 4.3. Session Management

Session cookies must use:

```text
HttpOnly
Secure
SameSite=Strict
Path=/
```

Requirements:

- Session IDs must contain sufficient cryptographic entropy.
- Session IDs must be regenerated after successful authentication.
- Session expiration must be configurable.
- Session tokens must be stored only as cryptographic hashes, never as raw bearer tokens.
- Sessions are independent per user and per device/browser.
- Multiple sessions may be active concurrently for one user.
- A session must be revocable independently of other sessions.
- Admin-initiated account disable must revoke all sessions belonging to the affected user.
- Session validation must check token hash, expiration, revocation, and account status on every authenticated request.
- Session identifiers and invitation tokens must never appear in application logs.
- State-changing requests must have CSRF protection.

### 4.3.1. Per-user Multi-session Policy

PES uses independent per-device sessions and one shared Vault per user:

- Logging out or expiring one session does not revoke other sessions.
- Each user's Vault remains UNLOCKED while at least one valid session for that user remains and the aggregate Vault idle timeout has not elapsed.
- Activity from any valid session belonging to that user updates that user's per-user shared Vault activity timestamp.
- A user's Vault locks when no valid session for that user remains or when that user's shared Vault idle timeout elapses.
- Locking one user's Vault must not lock or unlock another user's Vault.
- After idle lock, existing sessions may remain authenticated, but that user's file operations are denied until the Vault is unlocked again through successful re-authentication.
- Disabling a user revokes all their sessions and locks only that user's Vault.

On application restart, all Vaults must start LOCKED and all previously persisted sessions must be invalidated. Users must log in again.

## 4.4. Vault State and Isolation

Each user has exactly one independent Vault in MVP.

| State | Description |
|---|---|
| LOCKED | That user's Master Key is unavailable for file operations |
| UNLOCKED | That user's Master Key is available in backend memory |

Requirements:

- Every Vault is identified internally by the authenticated user's ID.
- The Vault Manager must maintain independent state and key material per user.
- A user's Master Key must never be used to unwrap another user's DEK.
- A user's Vault state is shared across that user's valid sessions, not across all application users.
- Successful login must verify the password and successfully unwrap that user's Master Key before making the Vault available.
- A Vault must start LOCKED after application restart.
- A Vault must lock when no valid session remains, the shared per-user idle timeout expires, or the account is disabled.
- Locking one Vault must not affect another user's Vault.
- Key material should be cleared from memory when no longer required.
- Admin role must not provide a mechanism to unlock, inspect, or bypass another user's Vault.

Implementation note: Go does not guarantee complete memory zeroization because of garbage collection and runtime behavior. Minimize key copies and lifetime rather than claiming guaranteed memory erasure.

### 4.4.1. Authorization Order

Protected file operations must follow this logical order:

1. Validate session and account status.
2. Apply role authorization where the endpoint is Admin-only.
3. Resolve the authenticated user ID from server-side session context.
4. Verify the requested file or folder belongs to that user.
5. Verify that user's Vault is UNLOCKED.
6. Perform the requested operation.

The exact internal ordering may be optimized, but no step may be omitted. Resource lookup should avoid disclosing whether another user's resource exists; inaccessible resources may be returned as not found.

---

# 5. Encryption Specification

## 5.1. Encryption Algorithm

PES uses AES-256-GCM.

| Property | Value |
|---|---|
| Algorithm | AES |
| Key size | 256 bits |
| Mode | GCM |
| Nonce size | 96 bits |
| Authentication tag | 128 bits |
| Encryption scope | Per file, per chunk |

AES-GCM provides confidentiality and integrity authentication.

## 5.2. Key Hierarchy

PES uses three key levels:

### Master Key

- Generated randomly using `crypto/rand`.
- Contains 256 bits of entropy.
- Never stored in plaintext on persistent storage.
- Used to protect individual DEKs.

### Data Encryption Key (DEK)

- Generated independently for each file.
- Contains 256 bits of entropy.
- Used to encrypt the corresponding file.
- Stored only in wrapped form.

### Key Encryption Key (KEK)

- Derived from the user's password using Argon2id.
- Used to encrypt and decrypt the Master Key.
- Never stored in plaintext.

Key hierarchy:

```text
                 User Password
                       |
                       v
                    Argon2id
                       |
                       v
                      KEK
                       |
                       v
              Encrypted Master Key
                       |
                       v
                  Master Key
                       |
             +---------+---------+
             |         |         |
             v         v         v
            DEK-1     DEK-2     DEK-3
             |         |         |
             v         v         v
           File-1    File-2    File-3
```

## 5.3. Master Key Initialization

During first-time setup:

1. Generate a random Master Key.
2. Generate independent random salts.
3. Derive the KEK using Argon2id.
4. Encrypt the Master Key using AES-256-GCM.
5. Persist the encrypted Master Key and derivation parameters.
6. Discard temporary plaintext key material where possible.

The Master Key must never be generated deterministically from the password.

## 5.4. Argon2id Parameters

Initial parameters:

| Parameter | Initial Value |
|---|---|
| Algorithm | Argon2id |
| Memory | 64 MiB |
| Iterations | 3 |
| Parallelism | 4 |
| Output length | 32 bytes |
| Salt | 16 bytes minimum |

These are initial configuration values, not universal security constants. Benchmark on the target Linux machine and adjust according to available memory and acceptable login latency.

The algorithm identifier and parameters must be stored alongside the encrypted Master Key to support future upgrades.

## 5.5. Per-file Encryption

For each uploaded file:

1. Generate a new random DEK.
2. Generate a random nonce prefix for chunk encryption.
3. Encrypt the file using AES-256-GCM.
4. Wrap the DEK using the Master Key.
5. Persist ciphertext.
6. Persist wrapped DEK and encryption metadata in SQLite.

The Master Key must never encrypt the file content directly.

## 5.6. Chunked Encryption

Large files must be processed in chunks.

Initial configuration:

```text
CHUNK_SIZE = 4 MiB
NONCE_PREFIX_SIZE = 8 bytes
NONCE_COUNTER_SIZE = 4 bytes
NONCE_SIZE = 12 bytes
TAG_SIZE = 16 bytes
```

Each chunk uses a unique nonce:

```text
nonce = random_prefix || uint32_be(chunk_index)
```

The random prefix must be generated independently for each file.

Chunk index must never repeat for the same DEK.

Each chunk must authenticate:

- File identifier.
- Encryption format version.
- Chunk index.
- Plaintext length.
- Final-chunk indicator.

The final chunk must contain an authenticated end-of-file indicator.

This allows the system to detect truncated, reordered, duplicated, or modified chunks.

The encryption format must support files larger than available system memory.

## 5.7. Ciphertext File Format

Initial format:

```text
+------------------------------+
| Magic Bytes                  |
+------------------------------+
| Format Version               |
+------------------------------+
| File ID                      |
+------------------------------+
| Chunk Size                   |
+------------------------------+
| Random Nonce Prefix          |
+------------------------------+
| Chunk 0                      |
|   Index                      |
|   Plaintext Length            |
|   Ciphertext                 |
|   Authentication Tag         |
+------------------------------+
| Chunk 1                      |
|   Index                      |
|   Plaintext Length            |
|   Ciphertext                 |
|   Authentication Tag         |
+------------------------------+
| ...                          |
+------------------------------+
| Final Chunk / EOF Marker     |
+------------------------------+
```

All lengths and integer fields must use a defined byte order and fixed-width encoding.

The header must be authenticated as Additional Authenticated Data (AAD).

The implementation must reject:

- Unsupported versions.
- Invalid chunk indices.
- Invalid lengths.
- Missing final markers.
- Invalid authentication tags.
- Unexpected trailing data.

## 5.8. DEK Wrapping

Each DEK must be encrypted using AES-256-GCM with the Master Key.

Metadata:

```text
wrapped_dek
wrap_nonce
wrap_version
```

The file ID and encryption version must be included in AAD.

## 5.9. Password Changes

Password changes must not require re-encrypting every file.

Procedure:

1. Authenticate the current password.
2. Derive the current KEK.
3. Unlock the Master Key.
4. Derive a new KEK using a new random salt.
5. Encrypt the existing Master Key using the new KEK.
6. Persist the updated wrapped Master Key.
7. Invalidate existing sessions.
8. Require login again.

## 5.10. Account Recovery

MVP must provide a recovery mechanism.

A random recovery key must be generated during initialization.

The recovery key must be shown to the user once and must be stored separately from the server.

It must provide an independent way to recover the existing Master Key.

The recovery operation accepts the account identifier, recovery key, and a new password over HTTPS. The backend derives the recovery key-encryption key using that user's stored recovery KDF parameters, unwraps the existing Master Key, derives a new password KEK, and re-wraps the same Master Key. It updates the password verifier and Vault wrapping metadata atomically, revokes all sessions for that user, and rotates the recovery key. The replacement recovery key is shown once and must be stored separately from the server. The recovery request does not create an authenticated session; the user must log in with the new password.

Password reset without the current password or valid recovery key must not silently generate a new Master Key while preserving access to old files. Losing both the password and current recovery key means losing the ability to decrypt existing files.

## 5.11. Key Lifecycle

This section summarizes the lifecycle of the keys defined in Sections 5.2–5.10.

| Key | Creation | Persistent Protection | Runtime Use | Retirement / Rotation |
|---|---|---|---|---|
| KEK | Derived from the user's password with Argon2id when needed | Never persisted in plaintext | Wraps or unwraps the Master Key | Discarded after the operation; a new KEK is derived after password change |
| Master Key | Generated randomly during initial setup | Wrapped by the KEK; only the wrapped form is persisted | Held in backend memory while the Vault is UNLOCKED; wraps and unwraps DEKs | Removed from active use when the Vault locks; re-unwrapped after successful authentication or recovery |
| DEK | Generated randomly and independently for each file | Wrapped by the Master Key; only the wrapped form is persisted | Used to encrypt or decrypt its corresponding file | Discarded from active use after the file operation; replaced when file re-encryption requires a new DEK |

Lifecycle rules:

1. Generate keys using a cryptographically secure random number generator where applicable.
2. Never persist KEK, plaintext Master Key, or plaintext DEK.
3. Persist only the wrapped Master Key and wrapped DEKs, together with the metadata required to unwrap them.
4. The KEK exists only while deriving or unwrapping the Master Key and must not be retained longer than necessary.
5. The Master Key is available in backend memory only while the Vault is UNLOCKED.
6. Locking the Vault must make the Master Key unavailable to file operations and clear key material from memory where possible. Go cannot guarantee complete zeroization.
7. DEKs must be unwrapped only for the corresponding file operation and discarded as soon as practical.
8. Password changes re-wrap the same Master Key with a newly derived KEK; existing file contents and DEKs do not need to be re-encrypted.
9. Recovery uses the independent recovery mechanism to regain access to the existing Master Key; it must not silently replace the Master Key.

---

# 6. File Storage Specification

## 6.1. Storage Structure

```text
/data/
├── storage/
│   └── objects/
│       ├── 01/
│       │   └── <random-object-id>.enc
│       ├── 02/
│       │   └── <random-object-id>.enc
│       └── ...
└── database/
    └── pes.db
```

The object namespace is physically shared by the application, but every object is referenced by metadata containing an owner ID. Physical path separation is not an authorization boundary.

Per-user wrapped Master Key, KDF metadata, recovery metadata, file metadata, and ownership relationships are stored in SQLite. Plaintext keys must not be stored in the database or filesystem.

The recovery key is presented to the user once and must be stored separately from the server. The server stores only the protected recovery material required by the recovery design; it must not store the user's plaintext recovery key.

---

## 6.2. Object Naming

- Every stored object must have a random UUID.
- Original filenames must never be used as physical object names.
- Object paths must be generated by the backend.
- User-supplied paths must never be accepted as filesystem paths.

## 6.3. File Upload

Upload flow:

```text
Browser
   |
   v
Authentication
   |
   v
File Validation
   |
   v
Generate DEK
   |
   v
Encrypt Stream
   |
   v
Temporary Ciphertext
   |
   v
Atomic Storage Commit
   |
   v
Database Metadata Commit
   |
   v
Upload Complete
```

Requirements:

- Validate file size.
- Validate filename.
- Generate object ID server-side.
- Stream incoming data.
- Encrypt before persistent storage.
- Never write plaintext to disk.
- Use temporary ciphertext files.
- Atomically move completed ciphertext into the object directory.
- Handle database and filesystem failures consistently.
- Clean up incomplete uploads.

An interrupted upload must never be presented as a valid completed file.

## 6.4. File Download

Download flow:

```text
Authenticated Request
        |
        v
Permission Validation
        |
        v
Load File Metadata
        |
        v
Read Ciphertext
        |
        v
Unwrap DEK
        |
        v
Decrypt and Verify Chunks
        |
        v
Stream Plaintext to Client
```

Requirements:

- Only authenticated users can download files.
- File ownership must be validated.
- Authentication failure must not reveal file metadata.
- Corrupted ciphertext must be rejected.
- Content-Disposition must be configured safely.
- No public file URL is allowed.

## 6.5. File Preview

MVP preview support:

| Format | Preview |
|---|---|
| PDF | PDF Viewer |
| PNG | Image Viewer |
| JPEG | Image Viewer |
| WebP | Image Viewer |
| TXT | Text Viewer |
| MP4 | Basic Video Player, if supported |

Preview must use authenticated API endpoints.

For untrusted documents, the browser must not automatically execute active content.

Use safe Content-Type handling and appropriate Content-Security-Policy headers.

HTML and SVG must not be rendered as trusted application content.

## 6.6. File Deletion

Deletion procedure:

1. Validate session.
2. Validate file ownership.
3. Mark file as pending deletion.
4. Delete the encrypted object.
5. Remove or finalize database metadata.
6. Record audit event.

A failed filesystem operation must not leave the database reporting a successfully deleted file.

MVP does not guarantee forensic secure erasure from SSDs, filesystem snapshots, or backups.

---

# 7. Database Specification

Database: SQLite.

All user-owned tables must carry an owner/user relationship that is enforced by backend authorization and, where practical, database constraints. Enable SQLite foreign-key enforcement on every connection.

## 7.1. Users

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

Design notes:

- The Bootstrap Admin is created during initial setup and is the only Admin in MVP.
- Pending users do not have usable credentials until invitation activation completes.
- `password_hash` stores the password-verification output and `password_salt` stores the independent authentication salt. Authentication Argon2id parameters are versioned in backend configuration; a successful login may upgrade the verifier when parameters change.
- Authentication password-verifier derivation and Vault KEK derivation must use independent salts and derivation contexts.
- The partial unique index `idx_users_single_admin` enforces a maximum of one `ADMIN`.
- Application logic must prevent deletion or disabling of the Bootstrap Admin through ordinary Admin user-management endpoints.

## 7.2. Vault Metadata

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

There must be exactly one Vault metadata record for each activated user and no shared Vault record between users. Recovery columns may be adjusted to match the final recovery-key construction, but must remain associated with the owning user.

## 7.3. Sessions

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

Store a cryptographic hash of the session token rather than the raw bearer token. A non-NULL `revoked_at` marks the session as revoked.

## 7.4. Invitations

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

Invitation tokens must be random, one-time, expiring, and stored only as hashes. Reissuing an invitation must invalidate any prior unused invitation for the same pending account before inserting the replacement.

## 7.5. Folders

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

A folder's parent must belong to the same owner. Root folders use `NULL` for `parent_id`.

## 7.6. Files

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

The composite foreign key prevents a file from referencing a folder owned by another user. Root-level files use `NULL` for `folder_id`. `encryption_version` identifies the ciphertext/file encryption format and its AAD contract. `wrap_version` identifies the DEK-wrapping format. Both values must be preserved during migration and checked by the corresponding decryption code.

## 7.7. Audit Logs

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

CREATE INDEX idx_audit_created ON audit_logs(created_at);
CREATE INDEX idx_audit_actor_created ON audit_logs(actor_user_id, created_at);
CREATE INDEX idx_audit_target_created ON audit_logs(target_user_id, created_at);
```

`details_json` may contain non-secret operational context only. Audit events must identify the actor and, where relevant, the target account/resource. Never log passwords, session tokens, invitation tokens, recovery keys, KEKs, Master Keys, DEKs, or plaintext file contents.

## 7.8. Database Constraints and Lifecycle

- Enable SQLite foreign-key enforcement.
- Use transactions for account activation, invitation redemption, session revocation, and metadata changes.
- Use WAL mode where appropriate.
- Configure a reasonable busy timeout.
- Apply schema migrations using new versioned migration files; never edit migrations already applied to a deployed database.
- A single-Admin constraint must be enforced by the database as well as application logic.
- `DISABLED` is a status, not a deletion operation.
- Account deletion must be a separate workflow with explicit confirmation and a defined policy for encrypted objects, metadata, audit history, and backups.
- Do not cascade-delete user files or Vault metadata as a side effect of disabling an account.
- Preserve referential integrity when deleting accounts; the final deletion workflow must explicitly handle all dependent records and objects.

---

# 8. REST API Specification

Base path:

```text
/api
```

Health checks and initial setup status are public. All other endpoints require authentication unless explicitly stated.

## 8.1. Authentication and Account Activation

| Method | Endpoint | Description | Access |
|---|---|---|---|
| GET | /auth/setup/status | Check whether initial setup is available | Public |
| POST | /auth/setup | Create the Bootstrap Admin and initialize the Admin Vault | Public, only before setup |
| POST | /auth/activate | Redeem invitation, set password, and initialize the user's Vault | Public with valid invitation |
| POST | /auth/login | Authenticate an ACTIVE user, unwrap their Master Key, and create a session | Public |
| POST | /auth/logout | Revoke the current session only | Authenticated |
| GET | /auth/me | Get current user and session information | Authenticated |
| POST | /auth/change-password | Change current user's password and revoke that user's sessions | Authenticated |
| POST | /auth/recovery | Recover the existing Master Key using the user's recovery key and establish new password wrapping | Public with valid recovery material |

## 8.2. Admin User Management

| Method | Endpoint | Description | Access |
|---|---|---|---|
| POST | /admin/users | Create a PENDING USER and issue an invitation | ADMIN |
| GET | /admin/users | List user accounts and permitted account metadata | ADMIN |
| GET | /admin/users/:id | Get account status and permitted management metadata | ADMIN |
| PATCH | /admin/users/:id/status | Disable or re-enable a USER | ADMIN |
| POST | /admin/users/:id/invitations | Issue or reissue an activation invitation | ADMIN |
| POST | /admin/users/:id/revoke-sessions | Revoke all sessions for a USER | ADMIN |
| GET | /admin/system | Get permitted system-level status | ADMIN |

Admin endpoints must not return file contents, filenames, Vault keys, recovery material, or private file metadata belonging to another user. Admin must not be able to promote another account to ADMIN.

## 8.3. Vault

| Method | Endpoint | Description | Access |
|---|---|---|---|
| GET | /vault/status | Get current user's Vault state | Authenticated |
| POST | /vault/unlock | Unlock current user's Vault after successful password/recovery verification | Authenticated |
| POST | /vault/lock | Lock current user's Vault | Authenticated |

Vault endpoints always operate on the authenticated user's Vault. They must not accept a target `user_id` from the client.

## 8.4. File Management

| Method | Endpoint | Description |
|---|---|---|
| POST | /files | Upload a file owned by the current user |
| GET | /files | List only the current user's files |
| GET | /files/:id | Get metadata only if the file belongs to the current user |
| GET | /files/:id/content | Preview an owned file |
| GET | /files/:id/download | Download an owned file |
| PATCH | /files/:id | Rename or move an owned file |
| DELETE | /files/:id | Delete an owned file |

## 8.5. Folder Management

| Method | Endpoint | Description |
|---|---|---|
| POST | /folders | Create a folder for the current user |
| GET | /folders | List only the current user's folders |
| PATCH | /folders/:id | Rename or move an owned folder |
| DELETE | /folders/:id | Delete an owned folder, subject to child/file rules |

## 8.6. System and Audit

| Method | Endpoint | Description | Access |
|---|---|---|---|
| GET | /system/health | Health check | Public or internal |
| GET | /system/storage | System storage usage, without exposing other users' private file metadata | Authenticated/Admin as defined |
| GET | /audit | Audit events visible to the requesting role under the audit policy | Authenticated/Admin as defined |

## 8.7. API Requirements

- Use JSON for metadata requests.
- Use multipart/form-data for file uploads.
- Return consistent error structures.
- Validate all request parameters.
- Apply request size limits.
- Apply authentication middleware.
- Apply role authorization to Admin endpoints.
- Apply ownership checks to every file and folder operation.
- Derive owner identity from the authenticated session; ignore client-supplied ownership fields.
- Use pagination for file and Admin user listings.
- Never expose internal filesystem paths.
- Avoid resource enumeration; a resource owned by another user should not be distinguishable from a nonexistent resource where practical.
- Apply CSRF protection to state-changing cookie-authenticated requests.

Example error response:

```json
{
  "error": {
    "code": "FILE_NOT_FOUND",
    "message": "The requested file does not exist."
  }
}
```

---

# 9. Frontend Specification

The application uses one Vue frontend with role-aware navigation. Frontend route guards improve user experience but are not security boundaries; the backend remains authoritative.

## 9.1. Public Pages

### Initial Setup Page

- Available only before the Bootstrap Admin has been created.
- Create the initial Admin account.
- Display the recovery key once after Vault initialization.

### Login Page

- Username input.
- Password input.
- Login button.
- Clear handling for invalid credentials, disabled accounts, and locked/unavailable services.

### Invitation Activation Page

- Accept invitation token.
- Allow the invited user to set a password.
- Initialize the user's independent Vault.
- Present the recovery key once with a clear instruction to store it separately.

## 9.2. Authenticated User Pages

### Dashboard

- Current user's total file count.
- Current user's storage usage.
- Recent files owned by the current user.
- Quick upload.
- Current user's Vault status.

### File Manager

- List only the current user's files.
- Folder navigation.
- File search by name within the current user's namespace.
- Upload, download, preview, rename, move, and delete.
- Never display another user's files or folders.

### Security Settings

- Change password.
- Current user's session information.
- Vault timeout/status.
- Recovery guidance; never reveal stored recovery material.

## 9.3. Admin Pages

### User Management

- Create USER accounts.
- View account status and permitted account metadata.
- Issue or reissue activation invitations.
- Disable and re-enable USER accounts.
- Revoke a user's sessions.
- Do not expose another user's filenames, file contents, Vault state details beyond permitted operational status, or encryption keys.

### System Dashboard

- Application health.
- Aggregate storage usage where appropriate.
- Service status and permitted operational metrics.

## 9.4. Audit Log

- Display security and administrative events according to role-based visibility.
- Show timestamp, action, actor/target where permitted, and status.
- Never display secrets or plaintext file contents.

## 9.5. UI Requirements

- Responsive layout.
- Support desktop and mobile browsers.
- Show upload progress and errors.
- Show storage usage with clearly defined scope (personal or aggregate).
- Provide confirmation before destructive actions.
- Provide explicit confirmation for account disable.
- Distinguish disabling an account from permanent account/data deletion.
- Display file type and size.
- Never expose encryption keys, raw session tokens, or invitation tokens after their one-time presentation.

---

# 10. Network and Deployment

## 10.1. Network Requirements

The application must be accessible only through the local network.

Example:

```text
Server IP: 192.168.1.100
HTTPS Port: 443
URL: https://192.168.1.100
```

Requirements:

- Bind public-facing services to the LAN interface or use firewall restrictions.
- Do not expose the backend port directly.
- Do not expose SQLite or storage directories.
- Do not configure router port forwarding.
- Use HTTPS for all application traffic.
- Use Caddy internal CA or another trusted local certificate authority.
- Configure firewall rules to deny access from non-LAN networks.

## 10.2. Docker Services

Required services:

| Service | Purpose |
|---|---|
| caddy | HTTPS and reverse proxy |
| frontend | Vue web application |
| backend | Go API and encryption |

SQLite and encrypted objects must be persisted using Docker volumes or controlled host directories.

## 10.3. Container Security

- Run containers as non-root users.
- Use read-only root filesystems where practical.
- Drop unnecessary Linux capabilities.
- Avoid privileged containers.
- Restrict writable volumes.
- Do not expose unnecessary ports.
- Use health checks.
- Pin production image versions.

## 10.4. Backup

Backup must include:

- Encrypted file objects.
- SQLite database.
- Encrypted Master Key.
- Recovery-related metadata.
- Required application configuration.

Backups must be stored separately from the primary storage disk.

Backup and restore procedures must be tested.

---

# 11. Non-Functional Requirements

## 11.1. Performance

- Upload and download must use streaming.
- Memory usage must not grow proportionally to file size.
- Support concurrent upload requests.
- Support configurable maximum file size.
- Avoid loading entire files into memory.
- Support large files through chunked encryption.

## 11.2. Reliability

- Incomplete uploads must be recoverable or safely removable.
- Database failures must not produce false success responses.
- Corrupted files must not be silently returned.
- Application restart must not invalidate stored encrypted objects.
- Backup restoration must preserve file accessibility.

## 11.3. Security

- AES-256-GCM authenticated encryption.
- Argon2id password hashing and key derivation.
- Secure random generation.
- Secure cookie sessions.
- CSRF protection.
- Login rate limiting.
- File ownership validation.
- Safe HTTP response headers.
- No plaintext file persistence.
- No sensitive data in logs.

---

# 12. Testing Specification

## 12.1. Unit Tests

### Authentication and Account Lifecycle

- Bootstrap Admin setup succeeds once.
- Concurrent setup attempts cannot create multiple Admins.
- Admin cannot create or promote another Admin.
- Valid and invalid password verification.
- Pending account cannot log in.
- Disabled account cannot log in.
- Invitation is one-time and expires correctly.
- Reissued invitation invalidates the prior unused invitation.
- Session token hash validation.
- Expired and revoked sessions are rejected.
- Disabling an account revokes all its sessions.

### Vault Isolation

- Each activated user receives a distinct Master Key.
- Each user has exactly one Vault metadata record.
- User A cannot unlock or use User B's Vault.
- Locking User A's Vault does not affect User B.
- Vault starts locked after application restart.
- Password change re-wraps the same user's Master Key and revokes only that user's sessions.
- Losing both password and recovery key does not permit recovery or bypass.

### Encryption

- Encrypt and decrypt small files.
- Encrypt and decrypt large files.
- Different DEKs for different files.
- Different nonces for separate chunks.
- Invalid authentication tags.
- Modified ciphertext.
- Missing final chunk.
- Reordered chunks.
- Unsupported encryption version.

### Key Management

- Master Key initialization per user.
- Master Key unlock per user.
- Incorrect password.
- Password change.
- Recovery procedure.
- Invalid wrapped Master Key.
- DEK wrapping and unwrapping with the correct user's Master Key only.

## 12.2. Integration Tests

- Admin creates a USER and invitation.
- User activates invitation and initializes a Vault.
- User login from multiple devices creates independent sessions.
- Logout revokes only the current session.
- Account disable revokes all sessions and locks that user's Vault.
- Re-enable requires a fresh login.
- User A uploads, previews, downloads, renames, moves, and deletes their own files.
- User B cannot list, read, preview, download, rename, move, or delete User A's files.
- User A cannot access User B's folders.
- Admin cannot access another user's files or Vault.
- Vault lock denies file operations while allowing the session to remain authenticated if policy permits.
- Database failure during upload.
- Storage failure during upload.
- Application restart followed by login and file retrieval.
- Disable does not delete ciphertext or file metadata.

## 12.3. Security Tests

| Test | Expected Result |
|---|---|
| Access without login | HTTP 401 |
| Access after logout | HTTP 401 |
| Invalid session | HTTP 401 |
| Pending or disabled user login | Rejected |
| USER calls Admin endpoint | HTTP 403 |
| USER attempts to create/promote Admin | Rejected |
| User A accesses User B's file ID | HTTP 404 or equivalent non-disclosing response |
| User A accesses User B's folder ID | HTTP 404 or equivalent non-disclosing response |
| Admin accesses another user's file content | Denied |
| User A attempts to unlock User B's Vault | Denied |
| Modified ciphertext | Decryption rejected |
| Modified authentication tag | Decryption rejected |
| Plaintext inspection of storage | Original content absent |
| Path traversal attempt | Rejected |
| Invitation token replay | Rejected |
| Expired invitation token | Rejected |
| Disabled user's existing session | HTTP 401 |
| Request outside LAN | Blocked by firewall |

## 12.4. Migration and Recovery Tests

- Take a consistent pre-migration SQLite and encrypted-object backup.
- Restore the backup into an isolated test environment.
- Convert the existing single user into the Bootstrap Admin.
- Convert the singleton Vault metadata into a Vault record owned by the Bootstrap Admin.
- Preserve existing wrapped Master Key, nonce, KDF parameters, recovery metadata, wrapped DEKs, ciphertext, storage keys, and file contents where compatible.
- Assign existing files and folders to the Bootstrap Admin.
- Revoke all pre-migration sessions.
- Verify the existing Admin can log in and unlock the migrated Vault.
- Verify pre-existing files can still be previewed and downloaded correctly.
- Verify a newly activated user receives an empty, independent Vault and storage namespace.
- Verify rollback procedure against a pre-migration backup.

## 12.5. End-to-End Tests

1. Complete initial setup and create the Bootstrap Admin.
2. Log in as Admin.
3. Create a USER account and issue an invitation.
4. Activate the invitation from a second browser/device.
5. Initialize and unlock the new user's Vault.
6. Upload a file and create a folder.
7. Verify encrypted storage.
8. Preview and download the file.
9. Log in as a different user and verify the first user's resources are inaccessible.
10. Verify Admin can manage the account but cannot access its files or Vault.
11. Disable the USER account and verify all its sessions are rejected.
12. Verify disabling did not delete the user's ciphertext or metadata.

---

# 13. MVP Acceptance Criteria

The Multi-user MVP is considered complete when all the following conditions are satisfied:

- [ ] Application runs on Linux and starts through Docker Compose.
- [ ] HTTPS works correctly and the application is LAN-only.
- [ ] Initial setup creates exactly one Bootstrap Admin.
- [ ] A second Admin cannot be created through the application.
- [ ] Admin can create USER accounts and issue one-time expiring invitations.
- [ ] Invited users can activate accounts and initialize independent Vaults.
- [ ] Pending and disabled accounts cannot authenticate.
- [ ] Each user has an independent Vault and Master Key.
- [ ] Vaults start locked after server restart.
- [ ] Successful login unlocks only the authenticated user's Vault.
- [ ] Multiple device sessions work independently for each user.
- [ ] Logging out one device revokes only that session.
- [ ] Disabling an account revokes all its sessions and locks its Vault.
- [ ] Disabling an account does not delete its encrypted objects or metadata.
- [ ] Admin can manage accounts but cannot access other users' files or Vaults.
- [ ] Users can access only their own files and folders.
- [ ] Cross-user file and folder access is denied server-side.
- [ ] Uploaded files are encrypted before persistent storage.
- [ ] Each file has an independent DEK, stored only in wrapped form.
- [ ] Users can download original files and preview supported formats.
- [ ] Corrupted ciphertext is rejected.
- [ ] No plaintext files remain in persistent storage or temporary upload directories.
- [ ] Recovery works with the recovery key.
- [ ] Losing both password and recovery key does not permit Vault recovery.
- [ ] Single-user-to-Multi-user migration preserves existing data and Vault access.
- [ ] Backup and restore procedures are tested.

---

# 14. Development Roadmap

## Phase 1 – Foundation (Completed)

- Initialize repository.
- Configure Go backend.
- Configure Vue frontend.
- Configure SQLite.
- Implement initial database migrations.
- Create Docker Compose configuration.
- Verify frontend-to-backend connectivity.

**Deliverable:** Running application skeleton.

## Phase 2A – Multi-user Database and Account Management

- Inspect the actual deployed schema and migration history.
- Design and review the forward-only migration from the current single-user schema.
- Add user roles and account statuses.
- Add invitations.
- Add per-user Vault metadata relationship.
- Add owner IDs to files and folders.
- Add sessions and audit actor/target relationships.
- Implement Admin account-management operations.
- Enforce one Bootstrap Admin at the database and application layers.

**Deliverable:** Multi-user database model and Admin-managed account lifecycle.

## Phase 2B – Authentication and Sessions

- Implement Bootstrap Admin setup compatibility.
- Implement invitation activation.
- Implement Argon2id password verification.
- Implement login/logout.
- Implement independent per-device sessions.
- Implement session revocation and account-status checks.
- Implement password change and session invalidation.

**Deliverable:** Secure Multi-user authentication.

## Phase 2C – Per-user Vault

- Implement per-user Master Key initialization.
- Implement per-user KEK derivation and Master Key wrapping.
- Implement per-user Vault Manager state.
- Implement Vault unlock/lock and shared per-user idle timeout.
- Implement recovery for each user's Vault.
- Ensure one user's Vault operations cannot affect another user's Vault.

**Deliverable:** Isolated per-user Vault lifecycle.

## Phase 2D – Ownership and Authorization

- Add authenticated owner context.
- Enforce file and folder ownership on every operation.
- Enforce Admin-only account management.
- Ensure Admin cannot access user file contents or Vault keys.
- Add cross-user authorization tests.

**Deliverable:** Server-enforced user isolation.

## Phase 3 – Encryption Engine

- Implement AES-256-GCM.
- Implement per-file DEK generation.
- Implement DEK wrapping.
- Implement chunked encryption.
- Implement streaming decryption.
- Implement integrity verification.
- Implement encryption format versioning.

**Deliverable:** Independently tested encryption module.

## Phase 4 – Storage and File API

- Implement object storage.
- Implement upload and download.
- Implement preview.
- Implement file metadata.
- Implement folder management.
- Implement deletion.
- Ensure all operations are scoped to the authenticated owner.

**Deliverable:** Functional private encrypted file storage.

## Phase 5 – Frontend

- Implement setup and login pages.
- Implement invitation activation.
- Implement user dashboard and file manager.
- Implement Admin user-management pages.
- Implement upload and preview interfaces.
- Implement security settings and audit views.

**Deliverable:** Functional Multi-user web application.

## Phase 6 – Migration, Security, and Release

- Back up the current database and encrypted objects.
- Test migration on a copy of production data.
- Verify existing Admin Vault and files after migration.
- Configure Caddy and HTTPS.
- Configure LAN firewall.
- Add audit logging and rate limiting.
- Test backup and restore.
- Run integration, migration, and security tests.
- Document deployment and recovery.

**Deliverable:** Multi-user PES MVP release.

---

# 15. Future Enhancements

Potential future features:

- Multiple Admin accounts, if a separate governance design is approved.
- File sharing with explicit security and key-sharing design.
- Public registration, if required.
- File versioning.
- Recycle Bin.
- Remote access through WireGuard or Tailscale.
- WebDAV support.
- Mobile application.
- Encrypted backup automation.
- Storage integrity auditing.
- File deduplication.
- Multiple storage disks.

These features are not part of the MVP. They must not compromise user isolation or the security properties of the existing encryption architecture.

---

# 16. Final Architecture Decisions

The following decisions are fixed for the Multi-user MVP:

| Decision | Selected Design |
|---|---|
| Project | Personal Encrypted Storage |
| Deployment | Self-hosted |
| Operating System | Linux |
| Network | LAN only |
| Architecture | Modular Monolith |
| Backend | Go |
| Frontend | Vue 3 + TypeScript |
| Database | SQLite |
| Account Model | Multi-user |
| Registration | Admin-created accounts with invitation activation |
| Roles | `ADMIN`, `USER` |
| Admin Count | Exactly one Bootstrap Admin in MVP |
| Admin Privileges | Account and system management only |
| File Sharing | Not supported |
| User Isolation | Private per-user files, folders, sessions, and Vault |
| Account Disable | Revoke sessions and lock Vault; retain data |
| Account Deletion | Separate explicit workflow |
| Encryption | Server-side |
| File Encryption | AES-256-GCM |
| Key Derivation | Argon2id |
| Key Hierarchy | Per-user Master Key + per-file DEK + per-user KEK |
| Authentication | Username / Password |
| Session Policy | Independent per-device sessions per user |
| Vault Unlock | Successful password verification and that user's Master Key unwrap |
| Vault State | Shared across one user's valid sessions; isolated from other users |
| Storage | Local filesystem with opaque encrypted object names |
| Reverse Proxy | Caddy |
| Containerization | Docker Compose |
| Recovery | Independent recovery key; no bypass if password and recovery key are both lost |

### Core Security Requirements

PES must encrypt every file before persistent storage. Only the authenticated backend, with the owning user's Vault unlocked and a valid ownership check, may decrypt a stored object. Encryption keys must never be exposed to the frontend or persisted in plaintext.

The Admin role must not bypass file ownership, Vault isolation, or encryption. Disabling an account must revoke its sessions and lock its Vault without immediately deleting its encrypted data. If a user loses both their password and recovery key, their existing Vault cannot be recovered.

The existing single-user installation must be migrated through a new forward-only migration after a verified backup. The existing user becomes the Bootstrap Admin; existing Vault metadata, file metadata, wrapped DEKs, ciphertext, and storage objects must be preserved where compatible. Existing sessions must be revoked during cutover.

---

**End of Specification.**
