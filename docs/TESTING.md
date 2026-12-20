# PES Testing and Acceptance

## 1. Testing goals

Testing must verify functional behavior and security properties. A successful build or a healthy container does not prove that encryption, authorization, or recovery is correct.

## 2. Backend unit tests

### Authentication and sessions
- Correct password accepted.
- Incorrect password rejected.
- Session identifier is unpredictable.
- Invalid and revoked sessions rejected.
- Logout revokes the current session.
- Restart invalidates sessions if that is the configured policy.

### Key management
- Master Key initialization.
- KEK derivation with stored KDF parameters.
- Correct password unwraps the Master Key.
- Incorrect password fails to unwrap.
- Password change preserves the same Master Key.
- Recovery flow succeeds and rejects invalid recovery material.

### Encryption
- Encrypt/decrypt small files.
- Encrypt/decrypt large files.
- Different files receive different DEKs.
- GCM authentication-tag failure is rejected.
- Modified ciphertext is rejected.
- Missing or reordered chunks are rejected.
- Unsupported format versions are rejected.
- Nonce uniqueness rules are tested.

## 3. Integration tests

- Initial setup followed by login.
- Login followed by Vault unlock.
- Upload followed by download.
- Upload followed by preview.
- Rename and move file.
- Create and manage folders.
- Delete file.
- Logout followed by unauthorized request.
- Vault lock followed by file request.
- Database failure during upload.
- Storage failure during upload.
- Restart followed by login and file retrieval.

## 4. Security tests

| Test | Expected result |
|---|---|
| Access without login | Rejected |
| Access after logout | Rejected |
| Invalid session | Rejected |
| File operation while Vault locked | Rejected |
| Modified ciphertext | Decryption rejected |
| Modified GCM tag | Decryption rejected |
| Inspect object storage | Original plaintext absent |
| Path traversal attempt | Rejected |
| Unexpected origin / CSRF attempt | Rejected according to deployment policy |
| Request from outside allowed network | Blocked by firewall |

## 5. End-to-end scenario

1. Open PES from a second LAN device.
2. Complete login.
3. Create a folder.
4. Upload a test PDF.
5. Inspect the stored object and verify it is ciphertext.
6. Preview the PDF.
7. Download the original.
8. Compare downloaded bytes with the uploaded source.
9. Log out.
10. Attempt to access the file again.
11. Verify access is denied.

## 6. MVP acceptance checklist

- [ ] Application runs on Linux.
- [ ] Application starts through Docker Compose.
- [ ] User can log in from another LAN device.
- [ ] HTTPS works correctly.
- [ ] Vault starts locked after server restart.
- [ ] Successful login unlocks the Vault.
- [ ] User can upload files.
- [ ] Uploaded files are encrypted before persistent storage.
- [ ] Each file has an independent DEK.
- [ ] DEKs are stored only in wrapped form.
- [ ] User can download original files.
- [ ] User can preview supported formats.
- [ ] User can create and manage folders.
- [ ] User can rename and delete files.
- [ ] Invalid sessions cannot access stored files.
- [ ] Corrupted ciphertext is rejected.
- [ ] Logout revokes the current session.
- [ ] No plaintext files remain in persistent storage or temporary upload directories.
- [ ] Backup and restore procedures work.
- [ ] Recovery mechanism is tested.

## 7. Reporting

For every test run, record:
- Commit or version.
- Host OS and relevant runtime versions.
- Test command.
- Pass/fail result.
- Relevant sanitized logs.
- Known environmental limitations.

Never attach passwords, cookies, recovery secrets, or private keys to test reports.
