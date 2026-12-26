# Personal Encrypted Storage (PES)

> A self-hosted, LAN-accessible file storage application that encrypts files on the server before they are written to persistent storage.

**Project status:** MVP under development  
**Deployment target:** Personal Linux machine or single-node K3s cluster  
**Network scope:** Local Area Network (LAN)  
**Architecture:** Modular monolith  
**License:** Not specified yet

## Table of contents

- [Overview](#overview)
- [Goals](#goals)
- [Scope](#scope)
- [Architecture](#architecture)
- [Technology stack](#technology-stack)
- [Security model](#security-model)
- [Repository structure](#repository-structure)
- [Requirements](#requirements)
- [Run locally](#run-locally)
- [Run with Docker Compose](#run-with-docker-compose)
- [Deploy on K3s](#deploy-on-k3s)
- [LAN and HTTPS access](#lan-and-https-access)
- [Configuration](#configuration)
- [Data and persistence](#data-and-persistence)
- [Development status](#development-status)
- [Documentation](#documentation)
- [Security notes](#security-notes)
- [Limitations](#limitations)
- [Roadmap](#roadmap)

## Overview

Personal Encrypted Storage (PES) is a self-hosted personal file-storage system. It runs on a Linux computer and exposes a web application to devices on the same local network.

A user accesses PES through a browser, authenticates, unlocks the Vault, and then performs file operations. File contents are encrypted by the backend before being persisted to the storage directory. The frontend must never receive encryption keys.

The current backend implements a **Multi-user MVP**: one Bootstrap Admin manages USER accounts and invitations, and each activated user has an independent Vault and owner-scoped files/folders. PES is not a public cloud-storage service and does not provide public file sharing.

## Goals

- Keep personal files on infrastructure controlled by the owner.
- Access files from multiple devices on the same LAN using a browser.
- Encrypt file contents before persistent storage.
- Protect file-encryption keys with a documented key hierarchy.
- Require authentication and an unlocked Vault for protected file operations.
- Support a maintainable, testable Go backend and Vue frontend.
- Deploy the application using Docker Compose or a single-node K3s cluster with Argo CD.

## Scope

### Included in the MVP

- Bootstrap Admin setup and authentication.
- Admin-managed USER accounts, one-time expiring invitations, activation, disable/re-enable, and session revocation.
- Self-service password change with same-Master-Key re-wrapping and session revocation.
- Independent sessions for authenticated devices.
- Independent per-user Vault state and Master Key lifecycle.
- Role-scoped audit listing with secret/private-metadata filtering.
- Owner-scoped files and folders with Admin isolation.
- Server-side authenticated file encryption.
- AES-256-GCM encryption.
- Argon2id-based key derivation.
- Master Key and per-file Data Encryption Keys (DEKs).
- Local filesystem object storage.
- File and folder management.
- File upload, download, and supported-format preview.
- LAN access over HTTPS.
- SQLite metadata storage.
- Docker Compose deployment.
- Single-node K3s deployment with a shared Helm chart and Argo CD.

### Explicitly excluded from the MVP

- Additional Admins or role promotion.
- Account deletion.
- Public or externally accessible file sharing.
- Internet-facing deployment.
- Distributed or multi-server storage.
- Native mobile applications.
- File synchronization between servers.
- File versioning and deduplication.
- WebDAV.
- Full-text file indexing.

These exclusions are deliberate scope constraints, not promises that the features already exist.

## Architecture

PES uses a modular-monolith backend. The Go application owns authentication, Vault state, encryption, metadata, and file operations. Two separately built Vue applications are delivered through Caddy, which also reverse-proxies same-origin `/api` requests to the backend:

- **User site** at `https://<PES_HOST>` — storage, account, recovery, activation, and personal activity.
- **Admin site** at `https://admin.<PES_HOST>` — account management, one-time invitations, and the full safe audit ledger. It has its own host-scoped session cookie.

```text
+----------------------+       HTTPS / LAN       +----------------------+
| Laptop / Desktop /   | ----------------------> | Caddy                |
| Mobile browser       |                         | TLS + reverse proxy  |
+----------------------+                         +----------+-----------+
                                                            |
                                      +---------------------+------------------+
                                      |                                        |
                                      v                                        v
                              +---------------+                        +---------------+
                              | Vue frontend  |                        | Go backend    |
                              | Web UI        | <------ API ----------> | Modular       |
                              +---------------+                        | monolith      |
                                                                       +-------+-------+
                                                                               |
                                                   +---------------------------+------------------+
                                                   |                                              |
                                                   v                                              v
                                           +---------------+                              +---------------+
                                           | SQLite        |                              | Local file    |
                                           | Metadata      |                              | storage       |
                                           +---------------+                              +---------------+
```

### Main components

| Component | Responsibility |
|---|---|
| User Site | User login, activation, recovery, encrypted files/folders, account, and personal activity |
| Admin Site | Separately hosted Admin SPA for accounts, one-time invitations, and safe audit ledger |
| Caddy | HTTPS termination, dual static frontend delivery, same-origin `/api` reverse proxy |
| Go backend | Authentication, sessions, per-user Vault lifecycle, encryption, Admin/account management, audit, and file APIs |
| SQLite | User, Vault, file, folder, and related metadata |
| Local filesystem | Encrypted file objects and application data |
| Docker Compose | Local service orchestration |
| K3s / Helm / Argo CD | Single-node Kubernetes deployment and GitOps sync |

The diagram describes the intended architecture. Check the implementation status before assuming every feature is complete.

## Technology stack

| Area | Technology |
|---|---|
| Backend | Go |
| Frontend | Vue 3, TypeScript, Vite |
| Database | SQLite |
| Password-based KDF | Argon2id |
| File encryption | AES-256-GCM |
| Reverse proxy / HTTPS | Caddy |
| Container orchestration | Docker Compose or K3s (single node) |
| K3s deployment tooling | Helm chart + Argo CD |
| Deployment OS | Linux |

Exact dependency versions should be taken from the repository's `go.mod`, frontend lockfile, and container configuration rather than copied from this overview.

## Security model

PES uses a layered key hierarchy:

```text
User password
     |
     v
 Argon2id + salt
     |
     v
    KEK
     |
     | decrypts wrapped Master Key
     v
  Master Key
     |
     | unwraps per-file DEKs
     +---------------------+
     |          |          |
    DEK A      DEK B      DEK C
     |          |          |
   File A     File B     File C
```

- **KEK (Key Encryption Key):** Derived from the user's password with Argon2id. It protects the Master Key.
- **Master Key:** Randomly generated key held in backend memory only while the Vault is unlocked. It protects individual DEKs.
- **DEK (Data Encryption Key):** Independently generated for each file. It encrypts that file's content and is persisted only in wrapped form.

The backend must not persist plaintext Master Keys or DEKs. The frontend must not receive key material. AES-GCM authentication failures must cause decryption to fail.

See [Security Model](docs/SECURITY.md) for lifecycle and operational details.

## Repository structure

The following is the intended high-level layout. Use the actual repository tree as the source of truth if paths have changed.

```text
pes/
├── backend/
│   ├── cmd/
│   ├── internal/
│   │   └── database/
│   │       └── migrations/
│   │           ├── 001_initial_schema.sql
│   │           ├── 002_auth_vault_schema.sql
│   │           ├── 003_recovery_kdf.sql
│   │           ├── 004_file_storage.sql
│   │           └── 005_multi_user_schema.sql
│   ├── go.mod
│   └── ...
├── frontend/
│   ├── src/            # User site SPA
│   ├── admin/src/      # Admin SPA (built to dist-admin/)
│   ├── shared/         # Design tokens, shared styles, icons, formatting
│   ├── package.json
│   └── ...
├── deploy/
│   ├── caddy/
│   └── k8s/
│       ├── chart/        # Shared Helm chart for dev, staging, prod
│       ├── argocd/       # AppProjects, Applications, per-environment values
│       └── scripts/      # bootstrap.sh, ops.sh
├── docs/
├── scripts/
├── .dockerignore
├── .env.example
├── .gitignore
├── DESIGN.md
├── PRODUCT.md
├── docker-compose.yml
├── Makefile
└── README.md
```

Database migrations are located at `backend/internal/database/migrations/`.

## Requirements

- A Linux host.
- Docker Engine and Docker Compose plugin for the containerized setup.
- LAN connectivity between the host and client devices.
- Sufficient disk space for encrypted objects, SQLite metadata, and backups.
- A browser on each client device.

For the single-node K3s deployment, also see the prerequisites in [Deploy on K3s](#deploy-on-k3s).

For development without containers, install a Go version satisfying `backend/go.mod`, plus a compatible Node.js/npm version satisfying the frontend project configuration.

## Run locally

The exact commands depend on the current Makefile and package scripts. A typical development workflow is:

```bash
# Backend
cd backend
go mod download
go test ./...
```

In another terminal:

```bash
# Frontend (user site on http://localhost:5173)
cd frontend
npm install
npm run dev
```

In a third terminal, start the Admin site on `http://localhost:5174`:

```bash
cd frontend
npm run dev:admin
```

Both Vite dev servers proxy `/api` to `http://localhost:8080`. For local non-container development, set `PES_APP_ORIGIN=http://localhost:5173` and `PES_ADMIN_ORIGIN=http://localhost:5174` for the backend. When `PES_ADMIN_ORIGIN` is omitted, the backend derives `admin.<PES_APP_ORIGIN host>` as the allowed Admin origin.

Check the backend and frontend configuration for their actual ports and environment-variable requirements. Do not assume the example commands configure production HTTPS.

## Run with Docker Compose

From the repository root:

```bash
docker compose config
docker compose up -d --build
docker compose ps
```

Inspect logs:

```bash
docker compose logs -f
```

Stop services:

```bash
docker compose down
```

Do not add `-v` unless you intentionally want to remove named volumes. Before destructive operations, verify where the database and encrypted files are mounted.

## Deploy on K3s

For a single-node K3s cluster, the repository provides a shared Helm chart and Argo CD definitions under `deploy/k8s/`. The same chart is deployed into three isolated namespaces: `pes-dev`, `pes-staging`, and `pes-prod`.

- **Helm chart:** `deploy/k8s/chart/`
- **Per-environment values:** `deploy/k8s/argocd/values/pes-<env>.yaml`
- **Argo CD projects and applications:** `deploy/k8s/argocd/projects/` and `deploy/k8s/argocd/apps/`
- **Bootstrap and operations scripts:** `deploy/k8s/scripts/`

The K3s manifests assume the default K3s `local-path` StorageClass for the SQLite PVC and the bundled Traefik ingress controller. Staging is scaled to `0` by default (`backend.replicaCount: 0`, `web.replicaCount: 0`); dev and prod run one replica each. Argo CD auto-sync/self-heal is not enabled, so deployments are synced manually.

Prerequisites:

- A working single-node K3s cluster with Traefik and `local-path` available.
- `kubectl` configured against the cluster.
- Argo CD installed in the `argocd` namespace.
- Pull access to the container images referenced in each environment's values file.

Bootstrap namespaces and Argo CD applications from the repository root:

```bash
bash deploy/k8s/scripts/bootstrap.sh
```

Then update image tags and hostnames in `deploy/k8s/argocd/values/pes-<env>.yaml` as needed and sync the `pes-dev`, `pes-staging`, and `pes-prod` Applications manually in Argo CD.

Scale an environment up or down when needed (safe only while Argo CD auto-sync/self-heal is disabled):

```bash
./deploy/k8s/scripts/ops.sh up dev
./deploy/k8s/scripts/ops.sh down staging
./deploy/k8s/scripts/ops.sh status
```

Configure local DNS or hosts entries for the environment hostnames defined in the values files (by default `pes-dev.home.arpa`, `pes-staging.home.arpa`, and `pes-multi.home.arpa`) so they resolve to the K3s node. The default values expose the Caddy web service through Traefik Ingress over HTTP without TLS; configure TLS before exposing an environment beyond the local network.

See [K3s Deployment](docs/K3S_DEPLOYMENT.md) for the full architecture, namespace layout, storage details, and resource sizing.

## LAN and HTTPS access

Caddy is configured as the HTTPS entry point and reverse proxy for both the user site (`https://<PES_HOST>`) and the Admin site (`https://admin.<PES_HOST>`), using an internal TLS certificate for private-network access. Configure local DNS or hosts entries for both hostnames; both must resolve to the PES host.

A private/internal CA certificate is not automatically trusted by every client device. Each client must trust the relevant CA certificate before browsers will accept the certificate without warnings. Keep the CA private key secret; never distribute it to client devices.

Use the hostname and LAN address configured in the deployment. Do not expose PES directly to the public Internet as part of this MVP.

## Configuration

Start from `.env.example` and create the local `.env` file if the Compose configuration requires it.

```bash
cp .env.example .env
```

Review every variable before starting the stack. Never commit `.env`, passwords, session secrets, recovery secrets, private TLS keys, or database contents.

The exact variable names and defaults are defined by `.env.example`, Compose files, and application configuration. This README intentionally does not invent a configuration table.

## Data and persistence

PES separates metadata from file objects:

- SQLite stores application metadata.
- The file-storage directory stores encrypted objects.
- Runtime directories and secrets must not be included in the Docker build context.
- Persistent data must be backed up according to a documented, tested procedure.

Do not manually edit the SQLite database while the application is running. Do not delete database or storage files to troubleshoot without first making a consistent backup.

## Development status

Status is intentionally separated from the target design.

| Area | Known status |
|---|---|
| Repository skeleton | Completed |
| Go backend health endpoint | Implemented |
| Vue frontend and backend health connection | Implemented |
| SQLite and migrations 001–005 | Implemented |
| Docker Compose foundation | Implemented |
| K3s deployment (Helm chart + Argo CD) | Manifests present for dev, staging, and prod; cluster validation pending |
| Caddy LAN HTTPS routing | Configured and tested in the development environment |
| Authentication, sessions, recovery, and per-user Vault | Backend implemented and tested; Recovery Key rotation and explicit Vault lock/unlock APIs are future items |
| Multi-user Admin, invitations, password change, audit | Backend implemented and tested; frozen contract in `docs/API.md` |
| Encryption engine and owner-scoped file/folder APIs | Backend implemented and tested |
| Multi-user frontend experience | User site and separately hosted Admin SPA integrated with the frozen API contract |
| Frontend unit/component tests | Implemented with Vitest, `@vue/test-utils`, and jsdom for both apps |
| Full security/release validation | Pending |

A planned feature must not be described as implemented until its code and tests exist.

## Documentation

- [Design System](DESIGN.md)
- [Architecture](docs/ARCHITECTURE.md)
- [Security Model](docs/SECURITY.md)
- [Deployment Guide](docs/DEPLOYMENT.md)
- [K3s Deployment Guide](docs/K3S_DEPLOYMENT.md)
- [Development Guide](docs/DEVELOPMENT.md)
- [API Design](docs/API.md)
- [Database Design](docs/DATABASE.md)
- [Testing and Acceptance](docs/TESTING.md)
- [Known Limitations](docs/LIMITATIONS.md)

## Security notes

- Do not expose PES to the public Internet.
- Do not commit `.env` or private key material.
- Keep the host, Docker Engine, and dependencies updated.
- Use HTTPS even on the LAN.
- Restrict host firewall access to trusted LAN devices.
- Treat backups as sensitive data.
- Test restore procedures, not just backup creation.
- Never claim that Go guarantees complete zeroization of secret bytes. Minimize key copies and lifetime instead.

If you discover a vulnerability, do not publish credentials, private keys, or exploitable personal data in an issue.

## Limitations

PES is an evolving personal project and is not yet a security-audited product. The architecture and security requirements in the documentation are design targets; actual guarantees depend on implementation, tests, deployment configuration, and operational practices.

See [Limitations](docs/LIMITATIONS.md).

## Roadmap

1. Extend backend event coverage and add remaining Vault lifecycle controls (recovery-key rotation, explicit lock/unlock APIs).
2. Continue accessibility and browser verification with committed end-to-end tests.
3. Perform full security, integration, backup, and restore validation.
4. Prepare an MVP release and deployment documentation.
