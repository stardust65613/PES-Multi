# PES API Reference and Contract

**Project:** Personal Encrypted Storage (PES)  
**Architecture baseline:** Multi-user MVP  
**Contract status:** Frozen to the implemented backend routes and behavior  
**Base path:** `/api`  
**Authority:** This document is the API contract for the current implementation. `SPEC.md` remains the target specification; where this document and an older target section differ, this document describes what the backend currently implements.

---

## 1. Scope and conventions

The backend currently implements:

- Initial setup of the single Bootstrap Admin.
- Session authentication, logout, current-user lookup, password change, and recovery.
- ADMIN account management for USER accounts and invitations.
- Public invitation validation and activation.
- Per-user Vault isolation and owner-scoped file/folder operations.
- Role-filtered audit listing.

The following target routes in `SPEC.md` are **not implemented** and are not part of this frozen contract:

- `/api/auth/setup` and `/api/auth/setup/status` (use `/api/setup` and `/api/setup/status`).
- `/api/vault/status`, `/api/vault/unlock`, and `/api/vault/lock`.
- `/api/admin/system` and `/api/system/*`.
- `/api/files/{id}/content` (the implemented preview route is `/api/files/{id}/preview`).

General rules:

- Base path: `/api`.
- Requests and responses are JSON unless an endpoint returns file bytes, and file upload is `multipart/form-data`.
- Lifecycle, authentication, file, folder, and audit JSON responses use `Cache-Control: no-store` unless noted otherwise.
- The server derives the acting user ID and role from the authenticated session. Client-supplied `user_id`, `owner_id`, role, Vault ID, or filesystem path is never authorization data.
- Endpoints that accept JSON reject unknown fields and trailing JSON values.
- Error responses use the flat envelope below. There is currently no separate machine-readable error-code field; the `error` string is the stable error identifier.
- Never return session tokens in JSON, passwords, password hashes or salts, invitation token hashes, KEKs, Master Keys, DEKs, recovery keys (except once on setup/activation), session token hashes, wrapped key material, internal storage paths, or private file metadata/content through Admin or audit APIs.
- In production all non-GET/HEAD/OPTIONS requests pass through the CSRF middleware, which requires the configured `Origin`, `X-PES-Request: 1`, and a same-origin `Sec-Fetch-Site` value.

Error response:

```json
{
  "error": "human-readable message"
}
```

HTTP status conventions:

| Condition | Status |
|---|---:|
| Missing, invalid, expired, or revoked session | `401 Unauthorized` |
| Authenticated but role or operation not allowed | `403 Forbidden` |
| Resource absent or owned by another user | `404 Not Found` where non-disclosure is appropriate |
| Invalid JSON, input, pagination, or status value | `400 Bad Request` |
| Setup already complete or state conflict | `409 Conflict` |
| Request body/upload too large | `413 Request Entity Too Large` |
| Too many login/recovery attempts | `429 Too Many Requests` |
| Vault locked where required | `423 Locked` |
| Unexpected server/database failure | `500 Internal Server Error` with a generic message |

---

## 2. Authentication and account lifecycle

### 2.1 Initial setup

| Method | Route | Access | Success |
|---|---|---|---|
| GET | `/api/setup/status` | Public | `200` `{"initialized": bool}` |
| POST | `/api/setup` | Public, before initialization only | `201` |

`POST /api/setup` requires `Content-Type: application/json`, a maximum body of 4 KiB, and strict JSON:

```json
{
  "username": "admin",
  "password": "strong-password"
}
```

Success:

```json
{
  "message": "PES initialized successfully",
  "username": "admin",
  "recovery_key": "one-time-recovery-key"
}
```

- Creates exactly one `ADMIN` account and its independent Vault atomically.
- Password must be 8–1024 bytes; username must be 1–64 bytes after trimming.
- Does not create a session or unlock the Vault.
- The Recovery Key is returned only once. The old Vault starts `LOCKED`.
- Already initialized: `409 Conflict`. Invalid input: `400 Bad Request`; oversized body: `413`.

### 2.2 Session authentication

| Method | Route | Access | Success |
|---|---|---|---|
| POST | `/api/auth/login` | Public | `200` + session cookie |
| POST | `/api/auth/logout` | Authenticated | `204 No Content` |
| GET | `/api/auth/me` | Authenticated | `200` |
| POST | `/api/auth/change-password` | Authenticated | `200` + expired cookie |

**POST `/api/auth/login`**

Request:

```json
{
  "username": "account-name",
  "password": "account-password"
}
```

Success:

```json
{
  "user_id": "user-id",
  "username": "account-name",
  "role": "USER",
  "status": "ACTIVE",
  "expires_at": "2026-12-21T10:00:00Z"
}
```

- Only `ACTIVE` accounts may authenticate. `PENDING` and `DISABLED` accounts receive the same generic `401` as invalid credentials.
- Verifies the password, unwraps that user's existing Master Key, persists a session, then unlocks only that user's Vault in memory.
- Sets cookie `pes_session` with `HttpOnly`, `Secure`, `SameSite=Strict`, `Path=/`, and the session lifetime expiry.
- Session lifetime is 24 hours. Multiple independent sessions per user are allowed.
- Login rate limiting applies per IP and per IP+username (`429` with `Retry-After`).

**POST `/api/auth/logout`**

- No body.
- Revokes only the current session and expires the `pes_session` cookie.
- Locks that user's Vault when the user has no remaining active sessions. Other users' sessions and Vaults are untouched.

**GET `/api/auth/me`**

Success:

```json
{
  "user_id": "user-id",
  "username": "account-name",
  "role": "USER",
  "status": "ACTIVE",
  "expires_at": "2026-12-21T10:00:00Z",
  "vault_unlocked": true
}
```

`vault_unlocked` reports only the authenticated user's in-memory Vault state.

**POST `/api/auth/change-password`**

Request (strict JSON; the target user is always the session user):

```json
{
  "current_password": "current-password",
  "new_password": "new-password"
}
```

Success:

```json
{
  "message": "password changed; please login again"
}
```

Behavior:

- Verifies the current password and unwraps the existing Master Key using the user's stored password-derived Vault metadata.
- Generates a new password verifier salt and verifier, a new KEK salt, and re-wraps the same Master Key under a new password-derived KEK.
- Preserves the existing Master Key and recovery metadata. Recovery Key rotation is not performed by this endpoint.
- Atomically updates the user credential rows, Vault metadata, revokes every session belonging to that user, and records `user.password_change` audit metadata.
- Locks only that user's Vault and expires `pes_session` in the response. All sessions, including the caller's, must sign in again.
- New password must be 8–1024 bytes and the current password must be non-empty; otherwise `400`.
- Incorrect current password or corrupted wrapping returns `400` with `invalid current password` and is audited as `user.password_change_failed` without revoking sessions or locking the Vault.
- Does not require the Vault to already be unlocked in memory.
- Client-supplied `user_id` is rejected as an unknown JSON field.

### 2.3 Public recovery

**POST `/api/auth/recovery`**

Access: public with valid recovery material; rate-limited; strict JSON body limited to 4 KiB; requires `application/json`.

Request:

```json
{
  "username": "account-name",
  "recovery_key": "recovery-key",
  "new_password": "new-password"
}
```

Success (`200`):

```json
{
  "message": "account recovered; please login with your new password"
}
```

Behavior:

- Allowed only for `ACTIVE` accounts.
- Derives the recovery KEK from the supplied Recovery Key and that user's stored recovery metadata, unwraps the existing Master Key, and re-wraps the same Master Key under a new password-derived KEK.
- Updates password verifier and password-derived Vault wrapping atomically and revokes all sessions for that user.
- Locks the user's Vault and does not create a session.
- **Current limitation:** recovery metadata and the Recovery Key are preserved; the old Recovery Key remains valid after recovery. The response does not return a replacement Recovery Key.
- Invalid input: `400`; invalid recovery credentials: `401`; rate limit: `429`.

### 2.4 Invitation validation and activation

| Method | Route | Access | Success |
|---|---|---|---|
| POST | `/api/auth/invitations/validate` | Public | `200` |
| POST | `/api/auth/activate` | Public with valid invitation token | `201` |

**POST `/api/auth/invitations/validate`**

Request:

```json
{
  "token": "one-time-invitation-token"
}
```

Success:

```json
{
  "valid": true,
  "expires_at": "2026-12-23T10:00:00Z"
}
```

Invalid, expired, revoked, redeemed, or non-PENDING target tokens return `400` with `invalid or expired invitation` so token state is not disclosed.

**POST `/api/auth/activate`**

Request:

```json
{
  "token": "one-time-invitation-token",
  "password": "new-user-password"
}
```

Success:

```json
{
  "user_id": "user-id",
  "username": "new-user",
  "role": "USER",
  "status": "ACTIVE",
  "created_at": "2026-12-22 10:00:00",
  "recovery_key": "one-time-recovery-key"
}
```

Behavior:

- Atomically validates and consumes the invitation, stores the password verifier, inserts an independent per-user Vault, and sets the account `ACTIVE`.
- Password must be 8–1024 bytes.
- Returns the Recovery Key once. Does not create a session and does not unlock the Vault.
- Invalid token/input: `400`; existing Vault conflict: `409`; replay or expired/revoked/used token: `400`.

---

## 3. Admin user management

All routes in this section require a valid `ACTIVE` `ADMIN` session (`RequireSession` then `RequireAdmin`). USER sessions receive `403`. There is no API to create another ADMIN or promote a USER. Admin is not a superuser for files, folders, or other users' Vaults.

### 3.1 User summary shape

All Admin user responses return only this account metadata:

```json
{
  "id": "user-id",
  "username": "account-name",
  "role": "USER",
  "status": "PENDING",
  "disabled_at": null,
  "created_at": "2026-12-22 10:00:00",
  "updated_at": "2026-12-22 10:00:00"
}
```

- `role` is `ADMIN` or `USER`.
- `status` is `PENDING`, `ACTIVE`, or `DISABLED`.
- `disabled_at` is `null` unless the account is disabled.
- Responses never include password hashes/salts, Vault metadata, keys, recovery data, invitations, files, filenames, or private file metadata.

### 3.2 User listing and detail

| Method | Route | Purpose |
|---|---|---|
| POST | `/api/admin/users` | Create a `PENDING` USER account |
| GET | `/api/admin/users` | List user accounts with bounded pagination |
| GET | `/api/admin/users/{userID}` | Read permitted account metadata |
| PATCH | `/api/admin/users/{userID}/status` | Disable or re-enable a USER |
| POST | `/api/admin/users/{userID}/revoke-sessions` | Revoke all sessions for a USER |

**POST `/api/admin/users`**

Request (strict JSON):

```json
{
  "username": "new-user"
}
```

Success (`201 Created`): user summary with `role: "USER"`, `status: "PENDING"`, `disabled_at: null`.

- Creates only the PENDING account. It does **not** create or return an invitation token. Call `POST /api/admin/users/{userID}/invitations` separately.
- Duplicate username: `409`; invalid username: `400`; role/status fields supplied by client: `400`.
- Records `user.create` audit metadata.

**GET `/api/admin/users`**

Query parameters:

- `limit`: optional, default `20`, allowed `1`–`100`.
- `offset`: optional, default `0`, allowed `>= 0`.

Ordering is stable: newest `created_at` first, then `id` descending.

Success (`200`):

```json
{
  "users": [
    {
      "id": "user-id",
      "username": "account-name",
      "role": "USER",
      "status": "PENDING",
      "disabled_at": null,
      "created_at": "2026-12-22 10:00:00",
      "updated_at": "2026-12-22 10:00:00"
    }
  ],
  "limit": 20,
  "offset": 0,
  "total": 1
}
```

Invalid `limit`/`offset` values return `400` with `invalid pagination`.

**GET `/api/admin/users/{userID}`**

Success (`200`): user summary. Unknown id: `404`.

**PATCH `/api/admin/users/{userID}/status`**

Request (strict JSON):

```json
{
  "status": "DISABLED"
}
```

Allowed target values: `ACTIVE` or `DISABLED`. Only `USER` accounts may be targeted; the Bootstrap Admin target returns `403`. Missing user returns `404`; invalid status value returns `400`.

Status rules:

- `PENDING` -> `DISABLED`: allowed; revokes any sessions (normally zero), sets `disabled_at`, locks any Vault state for that user.
- `ACTIVE` -> `DISABLED`: allowed; atomically sets status/disabled timestamp, revokes every session for that user, and locks only that user's Vault after commit. Preserves all data.
- `DISABLED` -> `DISABLED`: idempotent; no timestamp/session/audit change.
- `DISABLED` -> `ACTIVE`: returns the account to `ACTIVE` only if password credentials and Vault metadata exist; otherwise returns it to `PENDING` (a disabled pre-activation account). Never restores previously revoked sessions; any remaining sessions are revoked; `disabled_at` becomes `null`.
- `ACTIVE` -> `ACTIVE`: idempotent; no timestamp/session/audit change.
- `PENDING` -> `ACTIVE`: rejected with `409 Conflict` (must activate through an invitation).
- Admin sessions/Vault and other users' sessions/Vaults are never affected.

Success (`200`): user summary fields plus the number of sessions revoked by this request:

```json
{
  "id": "user-id",
  "username": "account-name",
  "role": "USER",
  "status": "DISABLED",
  "disabled_at": "2026-12-22 10:05:00",
  "created_at": "2026-12-22 10:00:00",
  "updated_at": "2026-12-22 10:05:00",
  "revoked_sessions": 2
}
```

Actual changes record `user.disable` or `user.enable` audit metadata.

**POST `/api/admin/users/{userID}/revoke-sessions`**

Request body: none (an empty JSON body `{}` is also accepted).

Success (`200`):

```json
{
  "user_id": "user-id",
  "revoked_sessions": 3
}
```

- Targets only `USER` accounts; targeting the Bootstrap Admin returns `403`; unknown user returns `404`.
- Revokes every unrevoked session belonging to the target and locks only that target's Vault.
- Does not change account status and does not affect the Admin's own session/Vault.
- Counts only sessions revoked by this request; a repeated call returns `0`.
- Records `session.revoke_all` audit metadata.

### 3.3 Invitation management

| Method | Route | Purpose |
|---|---|---|
| POST | `/api/admin/users/{userID}/invitations` | Create a one-time invitation |
| GET | `/api/admin/users/{userID}/invitations` | List invitation metadata |
| POST | `/api/admin/invitations/{invitationID}/revoke` | Revoke an outstanding invitation |

Invitation metadata response:

```json
{
  "id": "invitation-id",
  "user_id": "user-id",
  "created_by": "admin-id",
  "expires_at": "2026-12-23 10:00:00",
  "redeemed_at": null,
  "revoked_at": null,
  "created_at": "2026-12-22 10:00:00"
}
```

**POST `/api/admin/users/{userID}/invitations`**

- Request body: none (an empty `{}` body is accepted).
- Target must exist (`404`) and be `PENDING` (`409` otherwise).
- Exactly one outstanding (unredeemed and unrevoked) invitation may exist per user. An existing outstanding invitation blocks creation with `409`, **including an expired invitation**; revoke it explicitly before issuing a replacement. Reissue does not automatically revoke the prior invitation.
- Invitations expire 24 hours after creation.
- The raw token is returned only once in this response (`201 Created`):

```json
{
  "id": "invitation-id",
  "user_id": "user-id",
  "created_by": "admin-id",
  "expires_at": "2026-12-23 10:00:00",
  "redeemed_at": null,
  "revoked_at": null,
  "created_at": "2026-12-22 10:00:00",
  "token": "one-time-invitation-token"
}
```

- Only a SHA-256 token hash is stored. Never return `token_hash` from list/other responses.

**GET `/api/admin/users/{userID}/invitations`**

- Success (`200`): JSON array of invitation metadata, newest first, without raw token or token hash.
- Unknown target user: `404`.

**POST `/api/admin/invitations/{invitationID}/revoke`**

- Request body: none.
- Success (`200`): updated invitation metadata with `revoked_at` set.
- Already revoked/redeemed: `409 Conflict`; unknown id: `404`.
- Records `invitation.revoke` audit metadata.

---

## 4. Audit API

### 4.1 GET `/api/audit`

Access: authenticated (`RequireSession`), any `ACTIVE` role. There is no CSRF requirement for GET.

Query parameters:

- `limit`: optional, default `20`, allowed `1`–`100`.
- `offset`: optional, default `0`, allowed `>= 0`.

Ordering is stable: newest `created_at` first, then `id` descending.

Response (`200`):

```json
{
  "events": [
    {
      "id": 12,
      "action": "user.disable",
      "actor_user_id": "admin-id",
      "target_user_id": "user-id",
      "resource_type": "user",
      "resource_id": "user-id",
      "details": {
        "status": "DISABLED",
        "previous_status": "ACTIVE",
        "revoked_sessions": 2
      },
      "created_at": "2026-12-22 10:05:00"
    }
  ],
  "limit": 20,
  "offset": 0,
  "total": 1
}
```

Visibility policy (frozen):

- `ADMIN` sees all audit events.
- `USER` sees only events where `actor_user_id` or `target_user_id` equals the requesting user.
- Authentication is always required; the endpoint never returns another user's unrelated events to a USER.
- Invalid pagination: `400`; missing/invalid session: `401`; unexpected failure: generic `500`.

Sanitization policy:

- `details` is a **strict allowlist projection**. Only these optional scalar keys are returned: `status`, `previous_status`, `revoked_sessions`, `reason`, `role`, `username`, `expires_at`.
- All other keys and nested values stored in `details_json` are dropped, including filenames, file names, paths, content, request bodies, hashes, tokens, passwords, keys, and recovery material.
- `resource_type` and `resource_id` are opaque identifiers only (for example `user` and a user id, or `invitation` and an invitation id). They never include a filename, plaintext, or storage path.
- Even if a legacy or malformed row contains secret/private fields in `details_json`, the API must not expose them.

### 4.2 Audit actions currently emitted

The backend currently records non-secret audit metadata for:

- `user.create`
- `invitation.create`
- `invitation.revoke`
- `invitation.redeem`
- `user.activate`
- `user.activation_failed`
- `user.disable`
- `user.enable`
- `session.revoke_all`
- `user.password_change`
- `user.password_change_failed`

Audit rows are written to the existing `audit_logs` table. Actions not listed here (for example login/logout/file operations) are not currently written by the backend.

---

## 5. File API

All routes require an authenticated `ACTIVE` user. Ownership is always resolved from the session; cross-user file/folder IDs are treated as not found. `ADMIN` has no bypass.

| Method | Route | Vault requirement | Purpose |
|---|---|---|---|
| POST | `/api/files` | Unlocked user Vault | Upload encrypted file owned by current user |
| GET | `/api/files` | None (metadata only) | List only current user's file metadata |
| GET | `/api/files/{fileID}` | None (metadata only) | Get metadata for an owned file |
| PATCH | `/api/files/{fileID}` | None (metadata only) | Rename/move an owned file |
| GET | `/api/files/{fileID}/download` | Unlocked user Vault | Download/decrypt an owned file |
| GET | `/api/files/{fileID}/preview` | Unlocked user Vault | Preview an owned file |
| DELETE | `/api/files/{fileID}` | None | Delete an owned file |

### 5.1 File metadata shape

```json
{
  "file_id": "opaque-file-id",
  "original_name": "document.pdf",
  "mime_type": "application/pdf",
  "size_bytes": 12345,
  "folder_id": null,
  "created_at": "2026-12-22 10:00:00",
  "updated_at": "2026-12-22 10:00:00"
}
```

Never include `storage_key`, physical paths, wrapped DEKs, nonce values, or key material in metadata responses.

### 5.2 Upload

- `Content-Type: multipart/form-data`.
- Required multipart field: `file`.
- Optional multipart field: `folder_id` (positive integer owned by the current user; cross-owner/missing folder returns `404`).
- Maximum request/upload size: 100 MiB (`413` when exceeded).
- The server generates the file ID, storage key, DEK, and nonce material; client-supplied physical paths are rejected/stripped to a safe basename.
- Success (`201`):

```json
{
  "file_id": "opaque-file-id",
  "message": "file uploaded successfully"
}
```

- Missing/invalid multipart or filename: `400`; locked Vault: `423`.

### 5.3 Download and preview

- Both require an unlocked Vault for the owning user.
- Download returns decrypted bytes for the owned file with attachment headers; preview returns the supported decrypted preview content. Never report corrupted/tampered data as a successful download.
- File not owned/not found: `404`; locked Vault: `423`.

### 5.4 Delete and metadata update

- `DELETE /api/files/{fileID}` deletes only an owned file and returns `204 No Content`. Cross-owner/unknown: `404`.
- `PATCH /api/files/{fileID}` accepts a strict JSON object with one or both of:
  - `name`: validated file name.
  - `folder_id`: `null` (root) or a positive folder id owned by the same user.
- Success (`200`): updated file metadata. Invalid metadata/body: `400`; unknown file or cross-owner/missing folder: `404`.

---

## 6. Folder API

All routes require an authenticated `ACTIVE` user. Folder operations are metadata-only and do not require an unlocked Vault. Ownership is always resolved from the session; cross-user folder IDs are treated as not found.

| Method | Route | Success | Purpose |
|---|---|---|---|
| POST | `/api/folders` | `201` | Create a folder owned by current user |
| GET | `/api/folders` | `200` | List only current user's folders |
| GET | `/api/folders/{folderID}` | `200` | Get an owned folder |
| PATCH | `/api/folders/{folderID}` | `200` | Rename/move an owned folder |
| DELETE | `/api/folders/{folderID}` | `204` | Delete an owned empty folder |

Folder response:

```json
{
  "id": 1,
  "name": "Folder name",
  "parent_folder_id": null,
  "created_at": "2026-12-22 10:00:00"
}
```

**POST `/api/folders`**

Request:

```json
{
  "name": "Folder name",
  "parent_folder_id": null
}
```

The parent, if supplied, must belong to the current user (`404` otherwise).

**PATCH `/api/folders/{folderID}`**

Request supports `name` and/or `parent_folder_id` (`null` moves to root). A parent must belong to the same user; moves that create cycles are rejected with `409 Conflict`.

**DELETE `/api/folders/{folderID}`**

Rejects deletion while the folder contains child folders or files (`409 Conflict`). Never cascade-deletes files or child folders.

Folder errors: invalid id/name/body `400`; unknown or cross-owner folder/parent `404`; non-empty folder or cycle `409`.

---

## 7. Authorization matrix

| Endpoint group | Public | Authenticated USER | ADMIN | Vault unlocked |
|---|---:|---:|---:|---:|
| Setup status / initial setup | Yes (setup only before initialization) | No special access | No special access | No |
| Login / recovery | Yes | No special access | No special access | Login unlocks that user's Vault |
| Invitation validate / activate | Valid invitation token only | No special access | No special access | No (activation initializes Vault metadata only) |
| Logout / me / change-password | No | Yes (own account/session) | Yes (own account/session) | No (change-password unwraps using current password) |
| Admin user management | No | Forbidden (`403`) | Yes | No |
| Audit listing | No | Own actor/target events only | All permitted safe events | No |
| File upload/download/preview | No | Own files only | No bypass | Yes |
| File metadata/update/delete and folders | No | Own resources only | No bypass | No |

Rules:

- `RequireSession` validates the session against an `ACTIVE` user and updates activity only for that user's Vault.
- `RequireAdmin` trusts the role loaded by the session middleware and rejects non-`ACTIVE` stored admins. Client headers cannot supply roles.
- Admin endpoints reject targeting the Bootstrap Admin for status or session-revocation operations.
- No role may bypass ownership checks for files or folders.

---

## 8. Current contract boundaries and non-goals

- Role model is fixed at one Bootstrap `ADMIN` plus any number of `USER` accounts; there is no promote/create-admin endpoint.
- Account deletion is not implemented; `DISABLED` is a status that preserves all data.
- Invitation reissue does not auto-invalidate an earlier invitation; the admin must revoke it first, even after expiry.
- Recovery does not rotate the Recovery Key; the same Recovery Key remains valid after recovery.
- Password change re-wraps the same Master Key and also preserves recovery metadata (Recovery Key remains valid).
- File/folder metadata lists are not paginated in the current implementation; Admin user and audit lists use bounded `limit`/`offset` pagination.
- `/api/setup*` are the current setup route names; `/api/auth/setup*` target aliases are not registered.
- Current preview route is `/api/files/{fileID}/preview`; `/content` is a target name and is not registered.

---

**End of API.md.**
