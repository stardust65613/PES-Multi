# PES Known Limitations and Non-Goals

## 1. Project maturity

PES is an evolving personal project. It is not a security-audited commercial product. Architecture documents describe intended behavior; implementation and test evidence determine what is actually delivered.

## 2. Current MVP constraints

- One Bootstrap Admin plus multiple USER accounts, with independent per-user Vaults and owner-scoped files/folders.
- LAN access only.
- One Linux host.
- Local filesystem object storage.
- No public file sharing.
- Role model is fixed: no endpoint creates additional Admins or promotes a USER to Admin.
- Account deletion is not implemented; disabling is reversible and preserves data.
- Password change and recovery preserve the existing Recovery Key; recovery-key rotation is not implemented.
- There is no explicit Vault lock/unlock API; login unlocks a user's Vault, logout/disable/session-revocation/password-change lock it, and idle timeout applies per user.
- File/folder metadata lists are not paginated; Admin user and audit lists use bounded `limit`/`offset` pagination.
- Audit events are currently emitted for account, invitation, activation, status, password-change, and session-revocation actions; login/logout/file events are not yet recorded.
- Recovery returns only a success message and does not issue a replacement Recovery Key.

## 3. Security limitations

- A compromised host or Docker daemon can compromise application data and in-memory keys.
- A compromised browser or client device can access files legitimately returned to that device.
- LAN-only deployment does not remove the need for HTTPS, authentication, and firewall controls.
- Internal TLS certificates require client trust configuration.
- Go does not guarantee complete secret-memory zeroization.
- Backups contain sensitive ciphertext and key metadata and require protection.
- Recovery is only useful if recovery material is retained safely and the restore flow is tested.
- Admin is an account-management role only; Admin cannot read another user's files, file metadata, or Vault keys.

## 4. Functional non-goals for MVP

The following are not part of the current MVP:
- Public links or expiring shares.
- Internet-facing access.
- Native mobile apps.
- Distributed storage.
- Multi-server synchronization.
- File versioning.
- Deduplication.
- WebDAV.
- Full-text indexing.
- Additional Admin accounts or role promotion.
- Account deletion or data retention automation.

## 5. Future possibilities

Potential later work may include file versioning, recycle bin, remote access through a private VPN, encrypted backup automation, storage integrity auditing, multiple disks, and native clients. Any future feature must preserve the security properties of the existing key hierarchy and access-control model.

## 6. Documentation maintenance

Update this document whenever a non-goal becomes part of the approved scope or a new limitation is discovered. Do not silently convert future ideas into current product promises.
