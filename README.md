# Personal Encrypted Storage (PES)

> A self-hosted, LAN-accessible file storage application that encrypts files on the server before they are written to persistent storage.

**Project status:** MVP under development  
**Deployment target:** Personal Linux machine  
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

PES is designed as a **single-user system** for its MVP. It is not a public cloud-storage service and does not provide public file sharing.

## Goals

- Keep personal files on infrastructure controlled by the owner.
- Access files from multiple devices on the same LAN using a browser.
- Encrypt file contents before persistent storage.
- Protect file-encryption keys with a documented key hierarchy.
- Require authentication and an unlocked Vault for protected file operations.
- Support a maintainable, testable Go backend and Vue frontend.
- Deploy the application using Docker Compose.

## Scope

### Included in the MVP

- Single-user initial setup and authentication.
- Independent sessions for authenticated devices.
- Shared backend Vault state.
- Vault lock and unlock lifecycle.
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

### Explicitly excluded from the MVP

- Multi-user accounts and role-based access control.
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

PES uses a modular-monolith backend. The Go application owns authentication, Vault state, encryption, metadata, and file operations. The Vue application is delivered through Caddy, which also reverse-proxies API requests to the backend.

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
| Vue frontend | Login and file-management user interface |
| Caddy | HTTPS termination, static frontend delivery, API reverse proxy |
| Go backend | Authentication, sessions, Vault lifecycle, encryption, file APIs |
| SQLite | User, Vault, file, folder, and related metadata |
| Local filesystem | Encrypted file objects and application data |
| Docker Compose | Local service orchestration |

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
| Container orchestration | Docker Compose |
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
│   │           └── 003_recovery_kdf.sql
│   ├── go.mod
│   └── ...
├── frontend/
│   ├── src/
│   ├── package.json
│   └── ...
├── deploy/
├── docs/
├── scripts/
├── .dockerignore
├── .env.example
├── .gitignore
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
# Frontend
cd frontend
npm install
npm run dev
```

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

## LAN and HTTPS access

Caddy is configured as the HTTPS entry point and reverse proxy. The deployment has used an internal TLS certificate for private-network access.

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
| SQLite and initial migration | Implemented |
| Docker Compose foundation | Implemented |
| Caddy LAN HTTPS routing | Configured and tested in the development environment |
| Authentication and Vault | Phase 2 implementation in progress |
| Encryption engine | Planned after Phase 2 |
| File storage API and preview | Planned |
| Full security/release validation | Pending |

A planned feature must not be described as implemented until its code and tests exist.

## Documentation

- [Architecture](docs/ARCHITECTURE.md)
- [Security Model](docs/SECURITY.md)
- [Deployment Guide](docs/DEPLOYMENT.md)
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

1. Complete authentication, session management, recovery, and Vault lifecycle.
2. Implement and test the AES-256-GCM encryption engine and key wrapping.
3. Implement encrypted object storage and file APIs.
4. Complete the frontend file-management experience.
5. Perform security, integration, backup, and restore testing.
6. Prepare an MVP release and deployment documentation.
