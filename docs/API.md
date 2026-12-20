# PES API Reference and Contract

**Project:** Personal Encrypted Storage (PES)  
**Architecture baseline:** Multi-user MVP  
**Status:** Current Single-user routes plus target Multi-user API contract  
**Base path:** `/api`  
**Authority:** `SPEC.md` defines the target endpoint groups. This document distinguishes existing routes from target routes so that legacy implementation is not mistaken for completed Multi-user functionality.

---

## 1. Status and scope

This API document uses the following labels:

- **Implemented — Single-user:** route/behavior exists in the current Single-user baseline as reviewed. It is not proof of per-user isolation.
- **Target — Multi-user:** required by `SPEC.md` but not yet implemented in the current baseline.
- **Compatibility mapping:** a current route that should be migrated to the canonical target route or retained temporarily as an alias.

The current backend still has a global/singleton Vault manager and Single-user recovery flow. Current file/folder ownership fields do not by themselves make the API Multi-user safe. Do not expose target Admin, activation, or per-user Vault functionality until backend authorization and database migrations are complete.

## 2. General conventions

- Base path: `/api`.
- Transport: HTTPS in the LAN deployment through Caddy.
- JSON for metadata requests/responses unless the endpoint transfers file bytes.
- Multipart upload for file content.
- All inputs must be validated server-side.
- The server derives the acting user ID and role from the authenticated session.
- Ignore/reject client-supplied `user_id`, `owner_id`, role, Vault ID, or filesystem path as authorization data.
- Never return session tokens in JSON, passwords, KEKs, Master Keys, DEKs, recovery keys, invitation token hashes, or internal filesystem paths.
- Use consistent error objects and stable machine-readable error codes.
- Paginate list endpoints; impose request and upload limits.

## 3. Authentication and account lifecycle

### 3.1 Current Single-user routes

| Method | Current route | Status | Notes |
|---|---|---|---|
| GET | `/api/setup/status` | Implemented — Single-user | Checks whether initial setup is available. |
| POST | `/api/setup` | Implemented — Single-user | Creates the initial account and initializes the existing singleton Vault. |
| POST | `/api/auth/login` | Implemented — Single-user | Verifies credentials, unlocks the global Vault, and creates a session. Current session lifetime is 24 hours. |
| POST | `/api/auth/logout` | Implemented — Single-user | Revokes the current session; current global Vault locks when no active sessions remain. |
| GET | `/api/auth/me` | Implemented — Single-user | Returns current user/session information and global `vault_unlocked` state. |
| POST | `/api/auth/recovery` | Implemented — Single-user | Existing Single-user recovery flow; strict JSON, 4 KiB body limit, rate-limited, and `Cache-Control: no-store`; not per-user Multi-user recovery. |

### 3.2 Target canonical routes

| Method | Target route | Access | Vault requirement | Purpose |
|---|---|---|---|---|
| GET | `/api/auth/setup/status` | Public | No | Check whether Bootstrap setup is available. |
| POST | `/api/auth/setup` | Public, setup only | Initializes Admin Vault | Create exactly one Bootstrap Admin and initialize its Vault. |
| POST | `/api/auth/activate` | Public with valid invitation | Initializes new user's Vault | Redeem invitation, set password, create independent Vault, activate account. |
| POST | `/api/auth/login` | Public | Unlocks user's Vault | Authenticate ACTIVE user, unwrap that user's Master Key, create session. |
| POST | `/api/auth/logout` | Authenticated | No | Revoke current session only. |
| GET | `/api/auth/me` | Authenticated | No | Return current user/session and that user's Vault state. |
| POST | `/api/auth/change-password` | Authenticated | Yes; current key must be unwrapped | Re-wrap the same Master Key and revoke all sessions for that user. |
| POST | `/api/auth/recovery` | Public with valid recovery material | Recovers the current user's existing Master Key | Recover/re-wrap the existing Master Key using recovery material; never generate a replacement Master Key. |

**Compatibility mapping:** the current `GET /api/setup/status` and `POST /api/setup` should be migrated to the canonical `/api/auth/...` paths. A temporary alias may be retained during frontend migration, but both paths must call the same service and enforce the same one-time setup guard. The legacy global-Vault semantics must not be carried into Multi-user implementation.

### 3.3 Target Admin user-management routes

| Method | Target route | Access | Purpose |
|---|---|---|---|
| POST | `/api/admin/users` | ADMIN | Create a PENDING USER and issue an invitation. |
| GET | `/api/admin/users` | ADMIN | Paginated list of permitted account metadata. |
| GET | `/api/admin/users/:id` | ADMIN | Read permitted account-management metadata. |
| PATCH | `/api/admin/users/:id/status` | ADMIN | Disable or re-enable a USER. |
| POST | `/api/admin/users/:id/invitations` | ADMIN | Issue/reissue a one-time invitation. |
| POST | `/api/admin/users/:id/revoke-sessions` | ADMIN | Revoke every session belonging to a USER. |
| GET | `/api/admin/system` | ADMIN | Read permitted system-level status. |

Admin endpoints must reject attempts to target the Bootstrap Admin for ordinary disable/delete operations. There is no endpoint to create another Admin or promote a USER. Responses must not include private file metadata, filenames, Vault metadata, recovery data, or keys.

## 4. Vault API — target

| Method | Target route | Access | Purpose |
|---|---|---|---|
| GET | `/api/vault/status` | Authenticated | Return the current user's Vault state only. |
| POST | `/api/vault/unlock` | Authenticated | Re-authenticate with password and unlock the current user's Vault. Recovery is handled by `/api/auth/recovery`. |
| POST | `/api/vault/lock` | Authenticated | Lock the current user's shared Vault across that user's sessions. |

Rules:

- These endpoints operate only on the user resolved from the session.
- Do not accept a target `user_id` in the request.
- Login already unwraps the user's Master Key and unlocks that user's Vault. `/vault/unlock` is for re-unlocking after manual/idle lock while an authenticated session remains and requires password re-authentication.
- Manual lock affects all sessions of the same user because Vault state is shared per user. It must not affect another user.
- Vault state is not persisted as UNLOCKED in SQLite. On restart all Vaults are LOCKED.

### 4.1 Recovery contract — target

`POST /api/auth/recovery` is public only in the sense that it does not require an active session; it requires valid recovery material and is rate-limited.

Request (`application/json`):

```json
{
  "username": "account-name",
  "recovery_key": "user-supplied-recovery-secret",
  "new_password": "new-password"
}
```

The backend derives the recovery KEK using that user's stored recovery KDF parameters, unwraps the existing Master Key, derives a new password KEK, and re-wraps the same Master Key. It updates the password verifier and Vault wrapping metadata atomically, rotates the recovery key, and revokes all sessions for that user. It must not generate a replacement Master Key or delete existing file data. Recovery does not create a session; the user must log in again.

Success (`200 OK`, `Cache-Control: no-store`):

```json
{
  "message": "Account recovery completed. Sign in with your new password.",
  "recovery_key": "new-one-time-recovery-secret"
}
```

The replacement recovery key is shown once. The old recovery key becomes invalid after the transaction commits. The recovery secret must never appear in logs or error details.

## 5. File API

### 5.1 Current Single-user routes

| Method | Current route | Status | Notes |
|---|---|---|---|
| POST | `/api/files` | Implemented — Single-user | Multipart upload; field name `file`; current maximum upload size is 100 MiB. |
| GET | `/api/files` | Implemented — Single-user | List file metadata. |
| GET | `/api/files/{fileID}` | Implemented — Single-user | Get file metadata. |
| GET | `/api/files/{fileID}/download` | Implemented — Single-user | Download/decrypt file. |
| GET | `/api/files/{fileID}/preview` | Implemented — Single-user | Preview/decrypt supported file. |
| DELETE | `/api/files/{fileID}` | Implemented — Single-user | Delete file. |
| PATCH | `/api/files/{fileID}` | Target | Rename/move file; not part of the reviewed current route set. |

Current file routes are Single-user behavior. Multi-user release requires every query and storage operation to be scoped to the session owner and that user's unlocked Vault.

### 5.2 Target canonical file routes

| Method | Target route | Access | Vault requirement | Purpose |
|---|---|---|---|---|
| POST | `/api/files` | Authenticated USER | Unlocked | Upload encrypted file owned by current user. |
| GET | `/api/files` | Authenticated USER | Unlocked | List only current user's files. |
| GET | `/api/files/:id` | Authenticated USER | Unlocked | Read metadata only for an owned file. |
| GET | `/api/files/:id/content` | Authenticated USER | Unlocked | Preview an owned file. |
| GET | `/api/files/:id/download` | Authenticated USER | Unlocked | Download an owned file. |
| PATCH | `/api/files/:id` | Authenticated USER | Unlocked | Rename or move an owned file. |
| DELETE | `/api/files/:id` | Authenticated USER | Unlocked | Delete an owned file. |

**Compatibility mapping:** current `/preview` maps to target `/content`. The frontend may temporarily call `/preview` through a compatibility alias, but `/content` is the canonical route in the Multi-user API. Do not expose both paths with different authorization behavior.

### 5.3 Upload contract

- Content-Type: `multipart/form-data`.
- Required multipart field: `file`.
- Optional metadata such as folder ID must be validated and resolved under the authenticated owner.
- The server generates the file ID, storage key, DEK, and nonce material.
- The client never supplies a physical storage path or owner ID.
- Current implementation limit: 100 MiB. The target specification requires configurable maximum size and streaming/chunked processing; the configured target limit must be documented in deployment configuration and enforced before/during streaming.
- Success response returns file metadata only; never return DEK or key material.

### 5.4 Download and preview contract

- Both endpoints require a valid session, ownership, and the current user's unlocked Vault.
- Decrypt and authenticate data on the server, then stream plaintext to the authenticated client.
- Use safe `Content-Type`, `Content-Disposition`, and CSP headers.
- Do not render HTML/SVG as trusted application content.
- Invalid authentication tags or malformed chunks must fail the operation; do not report corrupted output as successful.
- No public or unauthenticated file URL is permitted.

## 6. Folder API

### 6.1 Current Single-user routes

| Method | Current route | Status |
|---|---|---|
| POST | `/api/folders` | Implemented — Single-user |
| GET | `/api/folders` | Implemented — Single-user |
| GET | `/api/folders/{folderID}` | Implemented — Single-user |
| PATCH | `/api/folders/{folderID}` | Implemented — Single-user |
| DELETE | `/api/folders/{folderID}` | Implemented — Single-user |

Current folder handlers obtain the user ID from session context, but this is not sufficient proof of complete Multi-user isolation while the global Vault and Single-user schema constraints remain.

### 6.2 Target canonical routes

| Method | Target route | Access | Vault requirement | Purpose |
|---|---|---|---|---|
| POST | `/api/folders` | Authenticated USER | No for metadata-only operation | Create a folder owned by current user. |
| GET | `/api/folders` | Authenticated USER | No for metadata-only operation | List only current user's folders. |
| PATCH | `/api/folders/:id` | Authenticated USER | No for metadata-only operation | Rename or move an owned folder. |
| DELETE | `/api/folders/:id` | Authenticated USER | No for metadata-only operation | Delete an owned folder subject to child/file rules. |

The existing `GET /api/folders/{folderID}` may remain as an implementation-specific metadata route if it is retained in the router; if retained, it must enforce ownership and be documented as a supported extension. A folder's parent must belong to the same owner. Folder deletion must not cascade-delete files or child folders silently.

## 7. System and audit API — target

| Method | Target route | Access | Purpose |
|---|---|---|---|
| GET | `/api/system/health` | Public or internal | Health check; disclose no secrets or internal paths. |
| GET | `/api/system/storage` | Authenticated/Admin as defined by policy | Return permitted storage usage without leaking another user's private file metadata. |
| GET | `/api/audit` | Authenticated/Admin as defined by policy | Return only audit events visible to the requesting role. |

Audit visibility policy must be explicit before implementation. Admin audit visibility must not reveal file content, private filenames, Vault metadata, or recovery material.

## 8. Endpoint contracts and response conventions

The schemas below are the target contract. They must be implemented and tested as written, or the docs and `SPEC.md` must be updated together. Never infer a response schema from a frontend type alone.

### 8.1 Authentication request/response schemas

**POST `/api/auth/setup`**

Request:

```json
{ "username": "admin", "password": "strong-password" }
```

Success: `201 Created`; create the Bootstrap Admin and Admin Vault atomically. Return the user summary and the recovery key once. Do not create a session as a side effect; the Admin signs in through `/api/auth/login` after saving the recovery key.

**POST `/api/auth/activate`**

Request:

```json
{ "token": "one-time-invitation-token", "password": "new-user-password" }
```

Success: `201 Created`; consume the invitation, create credentials and the independent Vault, set the account to `ACTIVE`, and return the user summary plus the recovery key once. Do not create a session as a side effect; the user signs in through `/api/auth/login`. The invitation token is never returned.

**POST `/api/auth/login`**

Request:

```json
{ "username": "account-name", "password": "account-password" }
```

Success: `200 OK`; set the `pes_session` cookie with `HttpOnly`, `Secure`, `SameSite=Strict`, `Path=/`, and the configured expiry. Current Single-user JSON fields are `user_id`, `username`, and `expires_at`; the Multi-user target additionally returns `role` and `status`. The Master Key must already have been successfully unwrapped and the user's Vault unlocked before the session is issued.

**POST `/api/auth/logout`**

Request body: none. Success: `200 OK`; revoke only the current session and expire the cookie. Do not revoke other sessions for that user.

**GET `/api/auth/me`**

Current Single-user response includes the global `vault_unlocked` field. Target Multi-user success is `200 OK`; return the current user's public account summary, current session expiry, and that user's Vault state. Never return token hashes or key metadata.

**POST `/api/auth/change-password`**

Request:

```json
{ "current_password": "old-password", "new_password": "new-password" }
```

Success: `200 OK`; re-wrap the same Master Key, update password verifier and KDF salt, revoke all sessions for that user, and expire the current cookie. Require a fresh login.

**POST `/api/auth/recovery`**

Request and success response are defined in Section 4.1. This endpoint is rate-limited and returns `Cache-Control: no-store`.

### 8.2 Admin request/response schemas

**POST `/api/admin/users`**

Request:

```json
{ "username": "new-user" }
```

Success: `201 Created`; return the created account summary (`id`, `username`, `role`, `status`, `created_at`) and the raw invitation token once so the Admin can deliver it. Persist only the token hash. Do not return password or Vault fields.

**GET `/api/admin/users`**

Query: bounded `limit` and `cursor` (or a documented page/offset scheme). Success: `200 OK`; return account summaries only. Do not return files, filenames, Vault metadata, keys, or recovery information.

**GET `/api/admin/users/:id`**

Success: `200 OK`; return the same permitted account-management fields as the list endpoint.

**PATCH `/api/admin/users/:id/status`**

Request:

```json
{ "status": "DISABLED" }
```

Allowed target states: `ACTIVE` or `DISABLED`, only for USER accounts. Success: `200 OK`; return updated account status. A transition to `DISABLED` revokes all sessions and locks that user's Vault in the same logical operation. Re-enabling does not restore sessions.

**POST `/api/admin/users/:id/invitations`**

Request body: none. Success: `201 Created`; invalidate any previous unused invitation, create a new expiring token, return the raw token once, and audit the reissue.

**POST `/api/admin/users/:id/revoke-sessions`**

Request body: none. Success: `200 OK`; revoke all sessions for the targeted USER, lock that user's Vault, and return a count of revoked sessions. The Admin's own sessions are not affected.

### 8.3 Vault request/response schemas

**GET `/api/vault/status`**

Success: `200 OK` with `{ "state": "LOCKED" }` or `{ "state": "UNLOCKED" }` for the authenticated user only.

**POST `/api/vault/unlock`**

Request:

```json
{ "password": "account-password" }
```

Success: `200 OK` with `{ "state": "UNLOCKED" }`. Re-verify the password and unwrap the existing Master Key. Do not accept a `user_id`.

**POST `/api/vault/lock`**

Request body: none. Success: `200 OK` with `{ "state": "LOCKED" }`. This locks the shared Vault for the authenticated user across that user's sessions; it does not log out or revoke sessions.

### 8.4 File and folder metadata schemas

File metadata responses may contain only fields needed by the owner-facing file manager, for example:

```json
{
  "id": "opaque-file-id",
  "name": "document.pdf",
  "folder_id": null,
  "mime_type": "application/pdf",
  "size": 12345,
  "created_at": "2026-12-20T10:00:00Z",
  "updated_at": "2026-12-20T10:00:00Z"
}
```

Never include `storage_key`, physical paths, wrapped DEKs, nonce values, or key material in ordinary file metadata responses.

**PATCH `/api/files/:id`**

Request supports a validated `name`, `folder_id`, or both. If `folder_id` is non-null, it must identify a folder owned by the same authenticated user. Cross-owner folder IDs are rejected as not found.

**POST `/api/folders`**

Request:

```json
{ "name": "Folder name", "parent_id": null }
```

The parent, if supplied, must belong to the authenticated user.

**PATCH `/api/folders/:id`**

Request supports a validated `name` and/or `parent_id`. Reject moves that create cycles or cross-owner parent relationships.

**DELETE `/api/folders/:id`**

Reject deletion while the folder contains child folders or files unless a separate explicit move/delete operation has completed. Never cascade-delete content silently.

### 8.5 System and audit responses

System and audit responses must expose only the fields permitted by the role policy. Storage usage may include aggregate totals but must not reveal another user's filenames or private metadata. Audit records must not contain secrets or plaintext.

### 8.6 Error envelope

```json
{
  "error": {
    "code": "FILE_NOT_FOUND",
    "message": "The requested file does not exist."
  }
}
```

Do not expose stack traces, SQL errors, filesystem paths, cryptographic internals, or secrets.

### 8.7 Expected HTTP classes

| Condition | HTTP status |
|---|---:|
| Missing/invalid/expired/revoked authentication | 401 |
| Authenticated but role/operation not allowed | 403 |
| Resource absent or owned by another user | 404 where non-disclosure is appropriate |
| Invalid request data | 400 |
| Request body/file too large | 413 |
| State conflict (setup already complete, invitation consumed, etc.) | 409 |
| Rate limit exceeded | 429 |
| Unexpected server failure | 500 |
| Vault locked | 423 Locked; use consistently across handlers and tests |

### 8.8 Pagination

List endpoints must support bounded pagination with a stable ordering and maximum page size. Do not accept arbitrary SQL ordering expressions or raw filter fragments.

### 8.9 CSRF

All state-changing cookie-authenticated requests require the configured CSRF controls. Current middleware requires a matching `Origin`, `X-PES-Request: 1`, and rejects `Sec-Fetch-Site: cross-site` for non-GET/HEAD/OPTIONS requests. New routes must be registered behind the same middleware policy.

## 9. Authentication and authorization matrix

| Endpoint group | Public | Authenticated | ADMIN | Vault unlocked |
|---|---:|---:|---:|---:|
| Setup status | Yes | No | No | No |
| Initial setup | Only before setup | No | No | Initializes Admin Vault |
| Activation | Valid invitation only | No | No | Initializes new Vault |
| Login | Yes | No | No | Unlocks that user's Vault |
| Recovery | With valid recovery material | No | No | Recovers existing Vault key |
| Logout / me | No | Yes | No | No |
| Password change | No | Yes | No | Yes |
| Admin user management | No | Yes | Yes | No |
| Vault status/unlock/lock | No | Yes | No | Operation-specific |
| File operations | No | Yes | No bypass | Yes |
| Folder metadata operations | No | Yes | No bypass | No, unless operation decrypts file content |
| System/audit | Health may be public/internal | Policy-defined | Policy-defined | No by default |

Admin is not a superuser for file or Vault access. No role may bypass ownership checks.

## 10. API verification checklist

- [ ] Every registered route is listed with exact method and path.
- [ ] Current legacy paths and target canonical paths are distinguished.
- [ ] Request/response schemas match handlers and tests.
- [ ] Auth middleware is applied to every protected route.
- [ ] Admin role middleware is applied to every Admin route.
- [ ] Ownership is enforced in the service/database query, not only in frontend guards.
- [ ] File operations require the owning user's Vault to be unlocked.
- [ ] Folder metadata operations follow the stated Vault policy.
- [ ] All state-changing routes use CSRF middleware.
- [ ] Rate limits and body/file size limits are enforced.
- [ ] Cross-user resource IDs do not reveal resource existence.
- [ ] No response includes secrets or internal filesystem paths.
- [ ] Error codes/statuses match tests.
- [ ] API documentation is updated in the same change as route registration or contract changes.

---

**End of API.md.**
