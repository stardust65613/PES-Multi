# PES Architecture

## 1. Purpose

This document describes the architecture of Personal Encrypted Storage (PES), a self-hosted, multi-user file-storage application deployed on a Linux machine and accessed from the local network. The backend implements the Multi-user MVP contract frozen in `docs/API.md`; frontend scope is tracked separately.

## 2. Architectural style

PES follows a **modular monolith** approach:

- One Go backend process contains the application modules.
- The frontend is a separate Vue 3 application.
- Caddy serves the frontend and reverse-proxies API traffic.
- SQLite stores metadata.
- The local filesystem stores encrypted file objects.

The modular-monolith approach keeps deployment simple while allowing clear boundaries between authentication, Vault, cryptography, storage, and file-management logic.

## 3. Logical modules

| Module | Responsibilities |
|---|---|
| Authentication | Initial setup, password verification, invitation activation, password change/recovery, session creation and revocation |
| Account management | Admin user listing/status changes, revocation, and invitation lifecycle |
| Vault | Per-user LOCKED/UNLOCKED state and Master Key lifecycle |
| Cryptography | KDF, key wrapping, file encryption/decryption, integrity validation |
| File management | File metadata, folder operations, rename, move, delete |
| Object storage | Safe filesystem paths and encrypted object I/O |
| Database | SQLite connection, migrations, repositories, transactions |
| Audit | Security-relevant account/invitation/status/password/session event records and role-scoped safe listing |
| HTTP/API | Routing, validation, middleware, request/response handling |

Modules should depend on interfaces where doing so prevents unnecessary coupling. HTTP handlers should not implement cryptographic operations directly.

## 4. Runtime topology

```text
Client browser
    |
    | HTTPS over LAN
    v
Caddy
    |-- serves Vue static assets
    |
    `-- /api/* reverse proxy
             |
             v
        Go backend
          |     |
          |     +---- SQLite metadata
          |
          +---------- encrypted file objects
```

The frontend communicates with the backend through HTTP APIs. Encryption and decryption remain backend responsibilities.

## 5. Trust boundaries

1. **Client device:** Considered untrusted. It receives UI data and file contents only after authorization; it must never receive KEK, Master Key, or DEK values.
2. **Network:** Use HTTPS. LAN-only routing is a deployment restriction, not a replacement for authentication.
3. **Reverse proxy:** Caddy terminates TLS and forwards API requests to the backend.
4. **Backend:** Trusted application boundary. It validates sessions, checks Vault state, authorizes file operations, and performs cryptography.
5. **Persistent storage:** Treat database and object files as sensitive. File objects must be ciphertext; wrapped keys and metadata remain sensitive.
6. **Host administrator:** A person with host/root access can potentially inspect process memory and application data. PES does not protect against a fully compromised host.

## 6. Request flow

A protected file request should follow this order:

1. Receive the request over HTTPS.
2. Validate the session.
3. Verify that the Vault is unlocked.
4. Validate the requested resource and operation.
5. Read metadata and encrypted object data.
6. Unwrap the file DEK using the in-memory Master Key.
7. Decrypt/authenticate the content.
8. Return the permitted result.
9. Record a security audit event where implemented.

The handler must fail closed if authentication, Vault state, authorization, key unwrapping, or ciphertext authentication fails.

## 7. Deployment and failure behavior

- After backend restart, the Vault must start locked.
- Persisted sessions must not remain valid across a restart unless a later design explicitly changes this requirement.
- Database or storage failures must not cause plaintext data to be written as a fallback.
- A partially completed upload must not be exposed as a valid file.
- A corrupted or incomplete encrypted object must fail integrity validation.

## 8. Design constraints

- Multi-user MVP with one Bootstrap Admin and independent USER accounts; there is no role-promotion or additional-Admin path.
- Admin is an account-management role, not a storage superuser; per-user Vault and ownership isolation always apply.
- No public sharing.
- No public Internet exposure.
- No plaintext Master Key or DEK persistence.
- Do not make the frontend responsible for cryptographic key management.
- Keep implementation status separate from architecture targets.
