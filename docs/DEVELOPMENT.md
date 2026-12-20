# PES Development Guide

## 1. Development principles

- Keep the project single-user for the MVP.
- Preserve the modular-monolith boundary.
- Keep cryptographic logic separate from HTTP handlers.
- Make security-sensitive behavior testable.
- Do not mark a feature complete without tests.
- Keep `.env`, runtime data, databases, and key material out of Git and Docker build context.
- Update documentation when architecture or security decisions change.

## 2. Repository layout

Expected top-level directories:

```text
pes/
├── backend/
├── frontend/
├── deploy/
├── docs/
├── scripts/
├── docker-compose.yml
├── Makefile
├── .env.example
├── .gitignore
├── .dockerignore
└── README.md
```

Backend database migrations are located at:

```text
backend/internal/database/migrations/
```

Known migration files:
- `001_initial_schema.sql`
- `002_auth_vault_schema.sql`
- `003_recovery_kdf.sql`

Use the repository's actual source tree when locating packages; this outline is not a replacement for `tree`.

## 3. Backend

The backend is a Go module. Before building, inspect:

```bash
cd backend
cat go.mod
go version
```

The installed Go toolchain must satisfy the `go` directive in `go.mod`.

Common checks:

```bash
go mod download
go test ./...
go vet ./...
go build ./...
```

Run these from `backend/` unless the repository scripts specify otherwise.

## 4. Frontend

The frontend uses Vue 3, TypeScript, and Vite.

```bash
cd frontend
npm install
npm run
```

Use the scripts listed by `npm run`; do not assume script names beyond those defined in `package.json`.

Typical checks, if available:

```bash
npm run lint
npm run type-check
npm run build
```

## 5. Database migrations

Migrations are versioned SQL files under `backend/internal/database/migrations/`.

Rules:
- Never edit an already-applied migration to change an existing database.
- Add a new migration for schema changes.
- Test migration from an empty database.
- Test upgrade from the previous schema version.
- Keep migrations transactional where supported and safe.
- Back up persistent data before applying migrations to valuable data.
- Confirm the recorded migration version after startup.

## 6. Environment and secret hygiene

- `.env` is local-only and must remain ignored.
- `.env.example` contains placeholders, never real credentials.
- `.dockerignore` must exclude `.git`, environment files, local databases, runtime data, `node_modules`, and build artifacts where appropriate.
- Do not print secrets in debug logs.
- Do not paste recovery secrets, session cookies, or private key material into issues or chat.

## 7. Recommended implementation order

### Phase 1 — Foundation
- Repository skeleton.
- Go backend and health endpoint.
- Vue frontend and API connection.
- SQLite and migrations.
- Docker Compose foundation.

### Phase 2 — Authentication and Vault
- Initial setup.
- Password hashing/verification.
- Argon2id KEK derivation.
- Master Key wrapping and unwrapping.
- Session creation, validation, and revocation.
- Shared Vault state and idle timeout.
- Password change.
- Recovery flow.

### Phase 3 — Encryption engine
- AES-256-GCM primitives.
- Per-file DEK generation.
- DEK wrapping.
- Chunked encryption format.
- Streaming decryption.
- Integrity and format validation.

### Phase 4 — Storage and file API
- Encrypted object persistence.
- Upload/download.
- Preview.
- Metadata and folders.
- Rename, move, and deletion.

### Phase 5 — Frontend
- Login and setup.
- File manager.
- Upload progress.
- Preview.
- Security settings and Vault state.

### Phase 6 — Security and release
- HTTPS and LAN firewall review.
- Audit logging and rate limiting.
- Backup and recovery verification.
- Integration and security tests.
- Deployment documentation.

## 8. Pull request / change checklist

- [ ] Scope remains consistent with the single-user MVP.
- [ ] No secrets or runtime files are committed.
- [ ] Input validation is present.
- [ ] Authorization is enforced on the backend.
- [ ] Errors do not leak secrets.
- [ ] Tests cover success and failure paths.
- [ ] Migrations are forward-compatible and tested.
- [ ] Documentation is updated.
