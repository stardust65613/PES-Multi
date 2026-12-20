# PES Security Model

## 1. Security objectives

PES aims to provide:

- Confidentiality of file contents at rest.
- Integrity and authenticity checks for encrypted file data.
- Authentication before protected operations.
- A controlled Vault lifecycle.
- Separation between user authentication and encryption-key storage.
- No plaintext file persistence in the object-storage directory.

PES does not claim protection against a compromised Linux host, malicious root user, compromised browser, or an attacker controlling the running backend.

## 2. Threat model

### In scope

- Unauthorized LAN clients attempting to access the application.
- Stolen or invalid application sessions.
- Offline access to copied storage files and database data.
- Accidental or malicious ciphertext modification.
- Path traversal and unsafe file-path handling.
- Exposure of secrets through repository files, logs, or Docker build context.

### Out of scope / residual risks

- Full compromise of the host OS or Docker daemon.
- Malware running as the same user or with root privileges.
- Key extraction from a compromised running process.
- Physical attacks against an unlocked machine.
- Denial of service and physical destruction of storage.
- Vulnerabilities in browsers or third-party dependencies.

## 3. Cryptographic primitives

| Purpose | Primitive |
|---|---|
| Password-based key derivation | Argon2id |
| File encryption | AES-256-GCM |
| Master Key and DEK wrapping | AES-256-GCM |
| Random key/salt/nonce generation | Go `crypto/rand` |

AES-GCM provides authenticated encryption. Decryption must reject invalid authentication tags. Nonces must never be reused with the same AES-GCM key.

## 4. Key hierarchy

```text
                         User password
                               |
                               v
                         Argon2id KDF
                         + unique salt
                               |
                               v
                              KEK
                               |
                   unwrap encrypted Master Key
                               |
                               v
                          Master Key
                               |
                     unwrap each file DEK
                               |
               +---------------+---------------+
               |               |               |
              DEK A           DEK B           DEK C
               |               |               |
             File A          File B          File C
```

### 4.1 Key Encryption Key (KEK)

- Derived from the user's password using Argon2id.
- Uses a stored salt and stored KDF parameters.
- Used to encrypt/decrypt the wrapped Master Key.
- Must not be persisted in plaintext.
- Exists only as long as required for the relevant operation.

Initial Argon2id parameters from the design are:

| Parameter | Initial value |
|---|---:|
| Memory | 64 MiB |
| Iterations | 3 |
| Parallelism | 4 |
| Output length | 32 bytes |
| Salt | At least 16 bytes |

These are starting parameters. Benchmark and review them on the target host. Store algorithm identifiers and parameters so they can be upgraded.

### 4.2 Master Key

- 256-bit random key generated with a cryptographically secure random source.
- Never stored in plaintext on persistent storage.
- Wrapped by the KEK.
- Held in backend memory while the Vault is unlocked.
- Used to wrap and unwrap per-file DEKs.

### 4.3 Data Encryption Key (DEK)

- A new independent 256-bit random key for each file.
- Encrypts that file's content.
- Stored only in wrapped form, protected by the Master Key.
- Must not be reused across files.

## 5. Initial Vault setup

Target flow:

1. Accept the initial account password over HTTPS.
2. Generate a random Master Key.
3. Generate a cryptographically random KDF salt.
4. Derive a KEK using Argon2id.
5. Generate a fresh nonce for Master Key wrapping.
6. Encrypt the Master Key with AES-256-GCM.
7. Persist the wrapped Master Key, nonce, salt, KDF identifier, and parameters.
8. Discard temporary plaintext key material as far as practical.
9. Mark setup complete only after all required database writes succeed.

The Master Key must not be derived deterministically from the password.

## 6. Login and Vault unlock

Authentication and Vault unlock are related but distinct responsibilities.

1. Validate the account password using the password-verification mechanism.
2. Derive the KEK using the stored KDF salt and parameters.
3. Attempt to unwrap the Master Key.
4. If unwrap/authentication fails, reject the unlock.
5. If successful, place the Master Key in the shared backend Vault.
6. Create an authenticated session according to the session policy.

The exact ordering and error responses must avoid leaking whether a particular cryptographic field or account state was valid.

## 7. Vault state and sessions

The backend Vault has two states:

| State | Meaning |
|---|---|
| `LOCKED` | Master Key is unavailable for file operations |
| `UNLOCKED` | Master Key is available in backend memory |

Target behavior:

- Backend restart always returns the Vault to `LOCKED`.
- A successful password verification and Master Key unwrap unlocks the Vault.
- The Vault is shared across sessions/devices.
- Logging out one device must not lock the Vault while another valid session remains.
- The Vault locks when no valid authenticated session remains.
- A shared idle timeout is measured across activity from all valid sessions.
- When the Vault locks due to idle timeout, sessions may remain authenticated, but file operations remain unavailable until re-unlock.
- Application restart invalidates existing sessions; users must authenticate again.

The session cookie should be configured with appropriate `HttpOnly`, `Secure`, and `SameSite` attributes for the deployment. Session identifiers must be unpredictable, stored/validated securely, and revoked on logout.

## 8. Password change

Target requirements:

1. Require the current password and verify it.
2. Unwrap the existing Master Key.
3. Derive a new KEK using a new random salt and current KDF parameters.
4. Re-wrap the same Master Key with a fresh nonce.
5. Atomically update the wrapped Master Key and KDF metadata.
6. Do not re-encrypt every file; the Master Key and file DEKs remain unchanged.
7. Revoke or rotate sessions according to the final session policy.

A password change must not make existing encrypted files unrecoverable.

## 9. Recovery

The recovery design uses separately protected recovery material. The recovery key must not be stored in plaintext beside the encrypted Master Key.

The implementation must define and test:
- Recovery secret generation and display.
- Recovery KDF and salt.
- Recovery-key wrapping of the Master Key.
- One-time or repeatable recovery semantics.
- Recovery-secret rotation/regeneration.
- Failure behavior and rate limiting.
- Backup requirements for recovery metadata.

Do not claim recovery is operational until the complete flow and restore tests pass. A lost password and lost recovery secret may make data permanently unrecoverable by design.

## 10. File encryption

Target upload flow:

1. Validate session, Vault state, and file operation.
2. Generate a random DEK for the file.
3. Generate fresh nonce material according to the selected file/chunk format.
4. Encrypt the file using AES-256-GCM.
5. Wrap the DEK using the Master Key with a fresh wrapping nonce.
6. Persist ciphertext and wrapped-key metadata.
7. Commit metadata only when the encrypted object is safely stored.
8. Remove temporary plaintext data on success and failure, to the extent possible.

Large-file/chunked encryption must define nonce uniqueness, chunk ordering, per-chunk authentication, final-chunk handling, and format versioning. Never improvise nonce construction in individual handlers.

## 11. Passwords, secrets, and logs

- Never log passwords, session tokens, KEKs, Master Keys, DEKs, recovery secrets, or plaintext file contents.
- Never commit `.env` or private TLS key files.
- Keep secrets out of Docker build context using `.dockerignore`.
- Use a password-verification design with a unique salt and a suitable password KDF.
- Apply rate limiting to authentication and recovery endpoints.
- Avoid returning detailed cryptographic failure information to unauthenticated clients.
- Do not put sensitive filenames or metadata into logs unless explicitly required and reviewed.

## 12. Memory handling

Go's garbage collector and runtime do not provide a general guarantee of complete secret-memory zeroization. PES should minimize key copies, keep key material alive for the shortest practical duration, avoid unnecessary serialization, and clear mutable byte buffers where feasible. Documentation must not claim guaranteed erasure.

## 13. Backup and restore

A backup may contain both ciphertext and wrapped key metadata. Treat it as sensitive.

- Back up SQLite and encrypted object storage consistently.
- Preserve recovery metadata.
- Protect backup access and transport.
- Test restoration on an isolated environment.
- Confirm that restored files decrypt only after valid authentication and Vault unlock.
- Do not assume a backup is usable until restore has been tested.

## 14. Security verification checklist

- [ ] Unauthenticated file requests are rejected.
- [ ] Revoked sessions are rejected.
- [ ] Vault-locked file requests are rejected.
- [ ] Invalid GCM tags cause decryption failure.
- [ ] Modified ciphertext is rejected.
- [ ] Nonces are unique for each use under a given key.
- [ ] Each file has an independent DEK.
- [ ] DEKs are persisted only wrapped.
- [ ] Master Key is never persisted in plaintext.
- [ ] Plaintext uploads are not left in persistent temporary directories.
- [ ] Path traversal is rejected.
- [ ] Recovery works after a clean restore.
- [ ] Secrets are absent from logs and source control.
