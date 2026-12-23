# PES Development Guide

## 1. Development principles

- Keep the backend aligned with the Multi-user MVP contract in `docs/API.md` (one Bootstrap Admin plus USER accounts; per-user Vault and ownership isolation).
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
- `004_file_storage.sql`
- `005_multi_user_schema.sql`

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

The frontend uses Vue 3, TypeScript, and Vite, and builds two separate applications from one package:

- User site: `frontend/src/`, Vite root config `frontend/vite.config.ts`, output `frontend/dist/`, dev server on port `5173`.
- Admin SPA: `frontend/admin/src/`, Vite config `frontend/vite.admin.config.ts`, output `frontend/dist-admin/`, dev server on port `5174`.
- Shared design tokens/styles/components: `frontend/shared/`.
- Visual system, tokens, and component rules: root `DESIGN.md`.

```bash
cd frontend
npm install
npm run
```

Use the scripts listed by `npm run`; do not assume script names beyond those defined in `package.json`.

Common scripts:

```bash
npm run dev            # user site on :5173
npm run dev:admin      # Admin site on :5174
npm run type-check     # both TypeScript projects
npm run lint
npm test               # Vitest unit/component tests for both apps
npm run test:user      # user site and shared code only
npm run test:admin     # Admin SPA only
npm run build          # type-check, then build dist/ and dist-admin/
```

Unit and component tests use Vitest, `@vue/test-utils`, and jsdom. The user/shared and Admin suites use separate configs (`frontend/vitest.config.ts` and `frontend/vitest.admin.config.ts`) because both apps map `@` to their own source roots. Browser E2E tests are not committed yet.

For local backend development, set `PES_APP_ORIGIN=http://localhost:5173` and `PES_ADMIN_ORIGIN=http://localhost:5174`. Both dev servers proxy `/api` to `http://localhost:8080`. In container deployments, Caddy serves the user site at `<PES_HOST>` and the Admin site at `admin.<PES_HOST>`, both with same-origin `/api` proxying.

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

### Phase 2 — Authentication, Vault, and accounts
- Initial setup.
- Password hashing/verification.
- Argon2id KEK derivation.
- Master Key wrapping and unwrapping.
- Session creation, validation, and revocation.
- Per-user Vault state and idle timeout.
- Password change.
- Recovery flow (recovery-key rotation remains a documented limitation).
- Admin user management, invitation lifecycle, activation, status changes, and role-scoped audit.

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

- [ ] Scope remains consistent with the Multi-user MVP contract in `docs/API.md`.
- [ ] No secrets or runtime files are committed.
- [ ] Input validation is present.
- [ ] Authorization and owner/Vault isolation are enforced on the backend.
- [ ] Errors do not leak secrets or private file metadata.
- [ ] Tests cover success, authorization, error, rollback, and audit-secrecy paths.
- [ ] Migrations are forward-compatible and tested; do not edit applied migrations.
- [ ] Documentation is updated when routes or behavior change.
