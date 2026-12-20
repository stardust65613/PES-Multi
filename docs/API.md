# PES API Design

## 1. Status

This document defines API design rules and the intended endpoint groups. It is **not** a claim that every endpoint has already been implemented.

The exact route names, payload schemas, and status codes must be synchronized with the Go router and handler tests before this document is treated as a normative API reference.

## 2. General conventions

- Base path: `/api`
- Transport: HTTPS in the LAN deployment.
- Request and response bodies: JSON unless the endpoint transfers file bytes.
- Use consistent error response structures.
- Validate all user input on the backend.
- Do not trust client-supplied file paths or ownership identifiers.
- Do not expose cryptographic key material in responses.

## 3. Authentication

Intended operations:

| Operation | Purpose |
|---|---|
| Initial setup | Create the single local account and initialize Vault metadata |
| Login | Verify password, unlock Vault, and create a session |
| Logout | Revoke the current session |
| Session status | Return whether the current session is authenticated and relevant Vault state |
| Password change | Re-wrap the existing Master Key using a KEK derived from the new password |

The application is single-user. This does not imply multiple account-management endpoints.

## 4. Vault

Intended operations:

| Operation | Purpose |
|---|---|
| Get Vault status | Return `LOCKED` or `UNLOCKED` without exposing keys |
| Unlock | Re-authenticate and unwrap the Master Key |
| Lock | Lock the shared Vault according to the defined policy |
| Recovery | Recover or re-wrap the Master Key using recovery material |

The exact manual-lock behavior and endpoint contract must follow the implementation and final session policy.

## 5. Files and folders

Intended operation groups:

- List files and metadata.
- Upload a file.
- Download a file.
- Preview a supported file.
- Rename a file.
- Move a file.
- Delete a file.
- Create, list, rename, and delete folders.

All file operations must enforce session validity, Vault state, and resource validation on the backend.

## 6. Error handling

Expected semantic outcomes include:

| Condition | Expected HTTP class |
|---|---|
| Missing or invalid authentication | `401 Unauthorized` |
| Authenticated but operation not allowed | `403 Forbidden` |
| Resource does not exist | `404 Not Found` |
| Invalid request data | `400 Bad Request` |
| Conflict with current state | `409 Conflict` |
| Unexpected server failure | `500 Internal Server Error` |
| Vault locked | A documented authorization/state error; finalize consistently |

Do not return stack traces, SQL errors, filesystem paths, key bytes, or detailed cryptographic diagnostics to clients.

## 7. Endpoint specification template

For each implemented endpoint, document:

```text
### METHOD /api/path

Authentication: Required / Not required
Vault: Required / Not required

Request:
  Content-Type:
  Body / query / path parameters:

Success:
  HTTP status:
  Response:

Errors:
  HTTP status and stable error code:

Security:
  Validation:
  Authorization:
  Audit event:
```

## 8. API verification

The API reference is complete only when:
- Every registered route is listed.
- Request and response schemas match the code.
- Authentication and Vault middleware requirements are stated.
- Error codes and status codes match tests.
- File transfer behavior and size limits are documented.
