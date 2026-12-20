# PES Security Architecture

**Project:** Personal Encrypted Storage (PES)  
**Architecture baseline:** Multi-user MVP  
**Status:** Target security design with explicit Single-user implementation notes  
**Authority:** `SPEC.md` is normative for scope and architecture. This document defines the security controls that implement it.

---

## 1. Document status and terminology

This document distinguishes three states:

- **Implemented — Single-user baseline:** behavior present in the current application, but not necessarily isolated per user.
- **Target — Multi-user MVP:** required behavior from `SPEC.md`; not a claim that it is already implemented.
- **Required verification:** must be demonstrated by automated tests or deployment checks before release.

The current application is a Single-user baseline. In particular, the current Vault metadata and in-memory Vault Manager are global/singleton. Existing authentication, recovery, and file APIs must not be interpreted as proof of per-user Vault isolation. Multi-user release is blocked until the target controls below are implemented and tested.

## 2. Security objectives

PES aims to provide:

- Confidentiality of file contents at rest through server-side encryption.
- Integrity and authenticity of encrypted file data.
- Authentication before protected operations.
- Per-user separation of files, folders, sessions, Vault metadata, and key material.
- A controlled Vault lifecycle shared only among the same user's valid sessions.
- Separation between password verification and encryption-key derivation.
- No plaintext file persistence in the object-storage directory.
- No Admin bypass of user ownership or Vault isolation.
- Safe handling of secrets in memory, logs, source control, containers, and backups.

PES is server-side encrypted storage, not end-to-end encryption. The running backend must be able to decrypt a file during an authorized operation.

## 3. Threat model

### 3.1 In scope

- Unauthorized LAN clients attempting to access the application.
- Missing, stolen, expired, or revoked application sessions.
- Attempts to access another user's files/folders by guessing IDs.
- USER attempts to call Admin endpoints.
- Admin attempts to access another user's file contents or Vault keys.
- Offline access to copied storage files and database data.
- Accidental or malicious modification, truncation, reordering, or substitution of ciphertext chunks.
- Path traversal and unsafe filesystem-path handling.
- Invitation replay or use after expiry.
- CSRF against cookie-authenticated state-changing requests.
- Exposure of secrets through logs, repository files, `.env`, Docker build context, or backups.

### 3.2 Out of scope / residual risks

- Root-level compromise of the Linux host or Docker daemon.
- Malware running with privileges sufficient to inspect backend memory.
- Key extraction from a compromised running process.
- Physical attacks against an unlocked machine.
- A compromised authenticated browser or endpoint.
- Denial of service and physical destruction of storage.
- Vulnerabilities in browsers, the OS, or third-party dependencies.
- Forensic recovery of deleted data from SSDs, snapshots, or backups.

A host/root compromise can potentially access the backend process, plaintext during operations, and key material in memory. The system must not claim protection against that threat.

## 4. Roles, account lifecycle, and privilege boundaries

### 4.1 Roles

| Role | Allowed | Explicitly not allowed |
|---|---|---|
| `ADMIN` | Create/manage USER accounts, issue/reissue invitations, disable/re-enable USER accounts, revoke USER sessions, view permitted system status and permitted audit events | Read another user's file contents/private file metadata, unlock or inspect another user's Vault, obtain keys/recovery material, promote another account to ADMIN |
| `USER` | Manage their own Vault, files, folders, sessions, and personal security settings | Manage accounts or access another user's resources |

Exactly one Bootstrap Admin exists in MVP. No public registration, second Admin creation, or role-promotion endpoint is allowed.

### 4.2 Account states

| State | Meaning | Access |
|---|---|---|
| `PENDING` | Admin created the account; invitation not redeemed | Cannot log in; no usable Vault |
| `ACTIVE` | Invitation redeemed and account initialized | May authenticate and use own resources subject to session/Vault state |
| `DISABLED` | Admin disabled the account | Cannot authenticate or use resources; all sessions revoked and Vault locked; data retained |

Re-enabling an account does not restore revoked sessions. The user must log in again.

### 4.3 Admin isolation

Admin is an account-management role, not a storage superuser. Admin authorization must not bypass the same ownership and Vault checks used by USER operations. Admin endpoints return only account-management fields and permitted system-level aggregates. They must not return filenames, private file metadata, ciphertext paths, Vault metadata, wrapped keys, recovery material, or plaintext belonging to another user.

## 5. Cryptographic primitives and key hierarchy

| Purpose | Primitive |
|---|---|
| Password verification | Argon2id |
| Password-to-KEK derivation | Argon2id with independent salt and parameters |
| File encryption | AES-256-GCM |
| Master Key wrapping | AES-256-GCM |
| DEK wrapping | AES-256-GCM |
| Random keys/salts/nonces/tokens | Go `crypto/rand` |

Use established cryptographic libraries. Do not implement custom cryptographic algorithms.

### 5.1 Key hierarchy

```text
User Password
    |
    +--> Authentication Argon2id + auth salt
    |        -> password verifier (stored)
    |
    +--> Vault Argon2id + independent Vault KDF salt
             -> KEK (not stored)
                  |
                  +--> unwrap that user's encrypted Master Key
                            -> Master Key (backend memory only while Vault UNLOCKED)
                                  |
                                  +--> unwrap per-file DEK
                                            -> decrypt that file only
```

Each user has an independent Master Key. Each file has a new independent DEK. No Admin or user Master Key is shared with another user.

### 5.2 KEK

- Derived from the user's password with Argon2id.
- Uses a Vault-specific random salt and stored KDF parameters.
- Used only to wrap/unwrap that user's Master Key.
- Never persisted in plaintext.
- Authentication password-verifier derivation uses a separate salt and derivation context. Never reuse the password verifier as the KEK.

Initial Vault KDF parameters:

| Parameter | Initial value |
|---|---:|
| Algorithm | Argon2id |
| Memory | 64 MiB |
| Iterations | 3 |
| Parallelism | 4 |
| Output length | 32 bytes |
| Salt | At least 16 bytes |

These are initial values and must be benchmarked on the target host. Store algorithm and parameters with each user's wrapped Master Key so they can be upgraded.

### 5.3 Master Key

- Random 256-bit key generated using `crypto/rand` during initial setup or activation.
- Never generated deterministically from a password.
- Never persisted in plaintext.
- Wrapped by the user's KEK; the wrapped value and nonce are stored in that user's `vault_metadata` row.
- Held in backend memory only while that user's Vault is `UNLOCKED`.

### 5.4 DEK

- New independent random 256-bit key per file.
- Encrypts only that file's content.
- Wrapped by the owning user's Master Key.
- Persisted only in wrapped form with the wrapping nonce and version metadata.
- Unwrapped only for the corresponding file operation and discarded as soon as practical.

## 6. Initial setup and invitation activation

### 6.1 Bootstrap setup — Target

1. Permit setup only when no user exists.
2. Serialize concurrent setup requests and perform the operation atomically.
3. Create the one Bootstrap Admin and password verifier.
4. Generate a random Admin Master Key.
5. Derive the Admin KEK using an independent Vault salt and Argon2id parameters.
6. Wrap the Master Key using AES-256-GCM with a fresh nonce.
7. Create protected recovery material.
8. Commit the account and Vault metadata together; do not mark setup complete on partial failure.
9. Present the recovery key once and instruct the Admin to store it separately from the server.

### 6.2 Admin-created USER — Target

1. Admin creates a `PENDING` USER.
2. Backend generates a high-entropy one-time invitation token with an expiry.
3. Persist only a cryptographic hash of the token.
4. Present the raw token to Admin for secure delivery; never log it.
5. On activation, validate token hash, expiry, unused state, and `PENDING` account status.
6. Create the user's independent password verifier, random Master Key, Vault KEK wrapping, and recovery material.
7. Atomically consume the invitation, insert that user's Vault metadata, and set status to `ACTIVE`.

An Admin must never initialize or reuse the Admin's Master Key for another user.

## 7. Authentication and session security

### 7.1 Login — Target

1. Apply rate limiting.
2. Validate the account exists and is `ACTIVE` without exposing unnecessary account-state details.
3. Verify the submitted password using the authentication-specific Argon2id verifier.
4. Independently derive the Vault KEK from the submitted password using the Vault salt and parameters.
5. Attempt to unwrap the user's Master Key. If verification or unwrap fails, do not create a session.
6. Place the Master Key into that user's Vault Manager entry.
7. Generate an unpredictable session token, persist only its cryptographic hash, and return it in a secure cookie.

Successful login unlocks only the authenticated user's Vault. The explicit Vault unlock API is used after an idle/manual lock while the session remains authenticated; it must require password re-authentication again. Recovery is a separate account-recovery operation that resets password wrapping, rotates the recovery key, revokes sessions, and requires a fresh login.

### 7.2 Session cookie and persistence

Cookie attributes:

```text
HttpOnly
Secure
SameSite=Strict
Path=/
```

Requirements:

- Use high-entropy unpredictable session tokens.
- Store only a cryptographic hash of the token.
- Rotate/regenerate tokens after authentication.
- Configure expiry; the current Single-user implementation uses a 24-hour session lifetime, while the Multi-user target remains configurable.
- Validate token hash, expiry, revocation, and account status on every authenticated request.
- Never log session IDs/tokens.
- State-changing cookie-authenticated requests require CSRF protection.

### 7.3 Multi-session Vault policy — Target

- Each device/browser has an independent session.
- A user has one shared Vault state across that user's valid sessions.
- Activity from any valid session updates the same user's aggregate Vault idle timestamp.
- Logging out one session revokes only that session. Other sessions remain valid.
- The Vault remains unlocked while at least one valid session remains and the shared idle timeout has not elapsed.
- If no valid session remains, lock that user's Vault.
- Idle lock may leave sessions authenticated, but file operations are denied until re-unlock.
- Manual lock locks the shared Vault for that user, so all of that user's sessions lose file-operation access until re-unlock.
- Locking/disabling one user must not affect any other user's Vault.
- On application restart, all Vaults start `LOCKED` and persisted sessions are invalidated before serving traffic.

### 7.4 Logout, password change, and disable

- Logout revokes the current session only; expire its cookie.
- Password change re-wraps the same Master Key with a new KEK derived from the new password and fresh salt/nonce. Do not re-encrypt file contents or DEKs. Revoke all sessions belonging to that user.
- Disabling a USER sets `DISABLED`, revokes all their sessions, locks their Vault, blocks future auth/file operations, and retains all data/ciphertext.
- Re-enable is explicit and requires a fresh login.
- Bootstrap Admin cannot be disabled/deleted through ordinary user-management operations.

## 8. Vault state and authorization

### 8.1 Vault states

| State | Meaning |
|---|---|
| `LOCKED` | That user's Master Key is unavailable for file operations |
| `UNLOCKED` | That user's Master Key is available in backend memory |

The Vault Manager must be keyed by authenticated user ID and maintain independent state/key material per user. Never maintain a single global Master Key for all accounts in the Multi-user implementation.

### 8.2 Authorization order

For protected file/folder operations:

1. Validate session and account status.
2. Apply role authorization for Admin-only endpoints.
3. Resolve user ID from trusted server-side session context.
4. Query the requested resource with that owner ID and verify ownership.
5. Verify that user's Vault is `UNLOCKED` when the operation requires decryption.
6. Perform the operation.

The frontend must never choose the owner or Vault identity. Cross-user resource IDs should return a non-disclosing `404` where practical. A valid session without an unlocked Vault may access permitted account/session metadata, but cannot read, preview, download, or modify encrypted file content.

## 9. File encryption and storage security

### 9.1 AES-256-GCM

| Property | Value |
|---|---|
| Key size | 256 bits |
| Nonce size | 96 bits |
| Authentication tag | 128 bits |
| Scope | Per file chunk |

A nonce must never be reused with the same AES-GCM key. Invalid authentication tags must cause decryption failure; corrupted plaintext must never be returned as successful output.

### 9.2 Chunked encryption

Initial design:

```text
CHUNK_SIZE = 4 MiB
NONCE_PREFIX_SIZE = 8 bytes
NONCE_COUNTER_SIZE = 4 bytes
NONCE_SIZE = 12 bytes
TAG_SIZE = 16 bytes
nonce = random_prefix || uint32_be(chunk_index)
```

The random prefix is generated independently per file/DEK. Chunk index must not repeat for a DEK. Authenticate file ID, format version, chunk index, plaintext length, and final-chunk indicator as AAD. An authenticated final marker is required to detect truncation. Reject unsupported versions, invalid indices/lengths, missing final markers, invalid tags, and trailing data.

### 9.3 Upload and download

Upload:

1. Validate session, owner, Vault state, request size, and metadata.
2. Generate random DEK and nonce material.
3. Stream input through encryption; never persist plaintext.
4. Write temporary ciphertext, then atomically move to its opaque object key.
5. Persist metadata and wrapped DEK.
6. Clean incomplete ciphertext and temporary data on failure.

Download/preview:

1. Validate session, owner, and unlocked Vault.
2. Load only that owner's file metadata.
3. Unwrap the DEK using that user's Master Key.
4. Authenticate/decrypt chunks and stream plaintext.
5. Reject corruption; do not return unauthenticated partial output as success.

The physical object namespace is shared, but object paths are generated by the backend. Original filenames are metadata only and never physical paths. HTML/SVG are not trusted preview content; use safe Content-Type and Content-Security-Policy behavior. Preview endpoints must be authenticated.

## 10. Password change and recovery

### 10.1 Password change

- Require current password and verify it.
- Unwrap the existing Master Key.
- Derive a new KEK with a fresh salt and current KDF parameters.
- Re-wrap the same Master Key with a fresh AES-GCM nonce.
- Atomically update password verifier/salt and Vault wrapping metadata.
- Revoke all sessions for that user.
- Do not change file DEKs or re-encrypt ciphertext.

### 10.2 Recovery

- Generate an independent high-entropy recovery key during setup/activation.
- Show it once; user stores it separately from the server.
- Store only protected recovery material and KDF metadata on the server.
- Recovery accepts the account identifier, recovery key, and new password over HTTPS.
- Derive the recovery KEK using the user's stored recovery KDF parameters and unwrap the existing Master Key.
- Derive a new password KEK, re-wrap the same Master Key, update the password verifier, and rotate the recovery key atomically.
- Show the replacement recovery key once; do not create a session as part of recovery. Revoke all existing sessions and require a fresh login.
- Apply rate limiting and `Cache-Control: no-store`; never log the recovery secret.
- A lost password and current recovery key means the Vault is unrecoverable. There is no Admin reset/bypass.
- The existing Single-user recovery endpoint/metadata does not establish per-user recovery; Multi-user recovery is not complete until each user's recovery metadata and Vault operations are isolated.

## 11. CSRF, request validation, and HTTP controls

### 11.1 Current Single-user CSRF behavior

The current backend middleware uses an Origin-based check for non-GET/HEAD/OPTIONS requests, requires the `X-PES-Request: 1` header, rejects `Sec-Fetch-Site: cross-site`, and compares the request Origin with `PES_APP_ORIGIN`. This is the current implementation behavior, not proof that every future route is correctly wrapped.

### 11.2 Target requirements

- Apply CSRF protection to every state-changing cookie-authenticated endpoint.
- Validate request Origin against the configured application origin.
- Require the application-specific request header used by the frontend.
- Reject cross-site fetch metadata.
- Validate content type, body size, identifiers, filenames, and pagination values.
- Do not accept filesystem paths or owner IDs from clients.
- Set safe content-disposition and content-type headers for previews/downloads.
- Do not expose stack traces, SQL errors, filesystem paths, key bytes, or detailed cryptographic failure reasons.

## 12. Passwords, secrets, logs, and deployment

- Never log passwords, session tokens, invitation tokens, recovery keys, KEKs, Master Keys, DEKs, or plaintext file contents.
- Do not log sensitive filenames or private metadata unless specifically required and reviewed.
- Never commit `.env`, private TLS keys, or runtime database/storage data.
- Keep secrets out of Docker build context using `.dockerignore`.
- Do not expose backend, SQLite, or storage ports/directories to the LAN directly; access through Caddy HTTPS.
- Keep the deployment LAN-only; no router port forwarding.
- Run containers as non-root, drop unnecessary capabilities, avoid privileged mode, restrict writable volumes, and use health checks.

## 13. Memory handling

Go's garbage collector and runtime do not guarantee complete secret-memory zeroization. PES must minimize key copies and lifetime, avoid unnecessary serialization, clear mutable byte buffers where feasible, and prevent key material from entering logs or errors. Documentation must not claim guaranteed erasure.

When a Vault locks, remove its Master Key from active Vault state and clear mutable buffers best-effort. DEKs and KEKs should live only as long as needed for the operation.

## 14. Backup and restore

Backups contain ciphertext plus wrapped key/recovery metadata and must be treated as sensitive.

- Back up SQLite and encrypted object storage consistently.
- Include wrapped Master Key, wrapped DEKs, KDF parameters, recovery metadata, and required non-secret application configuration.
- Protect backup access and transport.
- Store backups separately from the primary disk.
- Test restore in an isolated environment.
- Confirm that a restored file decrypts only after valid authentication, correct Vault unlock, ownership validation, and successful AEAD verification.
- Never claim a backup is usable until restore is tested.

## 15. Security event audit

At minimum, audit successful/failed authentication outcomes, setup, invitation create/reissue/activation/failure, password change, recovery, session revocation, account disable/re-enable, Vault lock/unlock, file upload/download/preview/delete, authorization denials, and relevant system actions.

Audit records must not contain secrets or plaintext. Admin may view only the audit fields allowed by policy; audit access must not become a path to private file metadata or content.

## 16. Security verification checklist

### Authentication and account lifecycle

- [ ] Bootstrap setup succeeds once, including concurrent attempts.
- [ ] No second Admin can be created or promoted.
- [ ] PENDING and DISABLED accounts cannot authenticate.
- [ ] Invitation tokens are random, hashed at rest, one-time, and expiring.
- [ ] Reissued invitation invalidates the prior token.
- [ ] Password verifier and Vault KEK use independent salts/derivation contexts.
- [ ] Raw session tokens are never persisted.
- [ ] Expired/revoked sessions and disabled-user sessions are rejected.
- [ ] Application restart invalidates persisted sessions.

### Vault and authorization isolation

- [ ] Every activated user has a distinct Master Key and Vault record.
- [ ] User A cannot unlock/use User B's Vault.
- [ ] Locking/disabling User A does not affect User B.
- [ ] Multiple sessions share only their own user's Vault state.
- [ ] Admin cannot access user files, plaintext, Vault keys, or recovery material.
- [ ] Cross-user file/folder IDs are denied without resource enumeration.

### Encryption and storage

- [ ] Each file has a unique random DEK.
- [ ] DEKs are stored only wrapped.
- [ ] Master Keys and KEKs are never persisted in plaintext.
- [ ] GCM nonces do not repeat under a given key.
- [ ] Invalid tags, modified ciphertext, reordered/truncated chunks, and missing final markers are rejected.
- [ ] Plaintext is not written to persistent storage or temporary upload directories.
- [ ] Object names are opaque and generated by the backend.
- [ ] Path traversal is rejected.

### Operations and deployment

- [ ] CSRF middleware covers all state-changing cookie-authenticated routes.
- [ ] Authentication/recovery endpoints are rate-limited.
- [ ] Secrets are absent from logs, source control, and Docker build context.
- [ ] HTTPS and LAN firewall restrictions are verified.
- [ ] Backup restore is tested.
- [ ] Migration preserves existing Vault access and ciphertext.

---

**End of SECURITY.md.**
