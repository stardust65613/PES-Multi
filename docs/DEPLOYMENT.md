# PES Deployment Guide

## 1. Deployment target

PES is intended to run on a personal Linux machine and be accessed from trusted devices on the same LAN. The reference deployment uses Docker Compose and Caddy.

Do not expose the application to the public Internet as part of the MVP.

## 2. Prerequisites

- Linux host.
- Docker Engine.
- Docker Compose plugin (`docker compose`).
- LAN connectivity.
- Available disk space for database, encrypted objects, and backups.
- A browser on the client device.

Check Docker:

```bash
docker --version
docker compose version
```

## 3. Prepare configuration

From the repository root:

```bash
cp .env.example .env
```

Edit `.env` and set required values. The authoritative list of variable names is `.env.example` and the Compose/application configuration. Key host settings:

- `PES_HOST`: base hostname (for example `pes-multi.home.arpa`). Caddy serves the user site at `https://<PES_HOST>` and the Admin site at `https://admin.<PES_HOST>`.
- `PES_APP_ORIGIN`: full user-site HTTPS origin (for example `https://pes-multi.home.arpa`).
- `PES_ADMIN_ORIGIN`: optional full Admin-site origin (for example `https://admin.pes-multi.home.arpa`). If left empty, the backend derives `https://admin.<PES_APP_ORIGIN host>` automatically.

Protect the file:

```bash
chmod 600 .env
```

Never commit `.env`.

## 4. Validate and start

```bash
docker compose config
docker compose up -d --build
docker compose ps
```

Follow logs:

```bash
docker compose logs -f
```

Check backend health using the health endpoint configured by the current application. Do not assume a path or port if the deployment configuration has changed.

## 5. Caddy and HTTPS

Caddy is the HTTPS entry point. In the current development deployment, Caddy uses an internal certificate authority.

Important:
- A client browser must trust the internal CA to avoid certificate warnings.
- Install only the public root CA certificate on client devices.
- Never copy or distribute the CA private key.
- Keep the configured hostname consistent with the certificate and internal DNS/hosts configuration.
- Ensure the Caddy admin endpoint is not exposed to untrusted LAN clients.

If using an internal hostname, configure local DNS or the client device's hosts file to resolve both `<PES_HOST>` and `admin.<PES_HOST>` to the Linux host's LAN address. The Admin site keeps its own host-scoped session cookie at its hostname; sign in separately there with the Bootstrap Admin account.

## 6. Firewall

Allow only the ports required by the deployment from trusted LAN devices. Do not open backend container ports directly to the wider network unless the architecture explicitly requires it.

The reverse proxy should be the client-facing entry point. Confirm actual host port mappings with:

```bash
docker compose ps
```

## 7. Persistent data

Identify the exact volume or bind-mount locations from `docker-compose.yml` before backing up or changing data.

At minimum, preserve:
- SQLite database and its consistent state.
- Encrypted file-object directory.
- Recovery metadata and required configuration.
- Any required TLS/CA material, stored separately and securely.

Do not assume that deleting containers deletes or preserves data; inspect volume definitions.

## 8. Backup

A safe backup procedure should:
1. Put the application into a known safe state or use a database-consistent backup mechanism.
2. Capture SQLite metadata consistently.
3. Capture encrypted object storage.
4. Protect the backup as sensitive information.
5. Record the backup timestamp and application version.
6. Verify that the backup can be restored.

The exact automated backup command is not defined here; it must be added after the repository's volume layout and backup implementation are finalized.

## 9. Update

Before updating:
1. Read release notes and migration changes.
2. Make and verify a backup.
3. Pull or check out the intended source revision.
4. Rebuild and start services.
5. Check container health and logs.
6. Verify login, Vault unlock, and file access.
7. Keep a tested rollback/restore path.

Database migrations should be applied by the application migration mechanism. Do not manually rerun migration SQL against a database that already records the migration.

## 10. Stop and remove

Stop containers while preserving volumes:

```bash
docker compose down
```

The following command can remove Compose-managed volumes and cause data loss:

```bash
docker compose down -v
```

Use it only when intentionally destroying the environment and after confirming that no data is needed.

## 11. Troubleshooting

### Container is unhealthy

```bash
docker compose ps
docker compose logs --tail=200 backend
```

Use the actual service name from Compose if it differs.

### HTTPS certificate warning

Check:
- Hostname resolution.
- Caddy certificate configuration.
- Whether the client trusts the correct public root CA.
- Whether the certificate matches the hostname.

### Client cannot reach PES

Check:
- Host LAN IP.
- Client and server network connectivity.
- Host firewall.
- Compose port mappings.
- Caddy logs and backend health.

### Database or storage issue

Stop and back up the environment before attempting repair. Do not delete SQLite WAL/SHM files or encrypted objects while the application is running.
