# PES Known Limitations and Non-Goals

## 1. Project maturity

PES is an evolving personal project. It is not a security-audited commercial product. Architecture documents describe intended behavior; implementation and test evidence determine what is actually delivered.

## 2. Current MVP constraints

- One local user only.
- LAN access only.
- One Linux host.
- Local filesystem object storage.
- One backend Vault shared across authenticated sessions.
- No public file sharing.
- No multi-user roles or permissions.

## 3. Security limitations

- A compromised host or Docker daemon can compromise application data and in-memory keys.
- A compromised browser or client device can access files legitimately returned to that device.
- LAN-only deployment does not remove the need for HTTPS, authentication, and firewall controls.
- Internal TLS certificates require client trust configuration.
- Go does not guarantee complete secret-memory zeroization.
- Backups contain sensitive ciphertext and key metadata and require protection.
- Recovery is only useful if recovery material is retained safely and the restore flow is tested.

## 4. Functional non-goals for MVP

The following are not part of the current MVP:
- Multi-user accounts.
- Role-based access control.
- Public links or expiring shares.
- Internet-facing access.
- Native mobile apps.
- Distributed storage.
- Multi-server synchronization.
- File versioning.
- Deduplication.
- WebDAV.
- Full-text indexing.

## 5. Future possibilities

Potential later work may include file versioning, recycle bin, remote access through a private VPN, encrypted backup automation, storage integrity auditing, multiple disks, and native clients. Any future feature must preserve the security properties of the existing key hierarchy and access-control model.

## 6. Documentation maintenance

Update this document whenever a non-goal becomes part of the approved scope or a new limitation is discovered. Do not silently convert future ideas into current product promises.
