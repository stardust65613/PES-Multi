
# PES - Initial Setup Flow

## 1. Overview

Initial Setup creates the first administrator and initializes
the encrypted Vault.

The operation is allowed only once.

## 2. Sequence Diagram

```mermaid
sequenceDiagram
    autonumber

    actor User
    participant Handler
    participant Service
    participant Crypto
    participant Repository
    participant DB as SQLite
    participant Vault as Vault Manager

    User->>Handler: POST /api/setup
    Handler->>Service: Setup(input)

    Service->>Service: Validate username/password
    Service->>Repository: IsInitialized()

    Repository->>DB: Check users and vault_metadata
    DB-->>Repository: Initialization status
    Repository-->>Service: false

    Service->>Crypto: Generate password salt
    Crypto-->>Service: Password salt

    Service->>Crypto: HashPassword()
    Crypto-->>Service: Password hash

    Service->>Crypto: Generate KEK salt
    Crypto-->>Service: KEK salt

    Service->>Crypto: DeriveKEK()
    Crypto-->>Service: KEK

    Service->>Crypto: GenerateMasterKey()
    Crypto-->>Service: Master Key

    Service->>Crypto: WrapMasterKey()
    Crypto-->>Service: Ciphertext + nonce

    Service->>Crypto: GenerateRecoveryKey()
    Crypto-->>Service: Recovery Key

    Service->>Crypto: WrapMasterKeyForRecovery()
    Crypto-->>Service: Recovery ciphertext + nonce + salt

    Service->>Repository: CreateInitialAdmin(user, metadata)

    Repository->>DB: BEGIN TRANSACTION
    Repository->>DB: INSERT users
    Repository->>DB: INSERT vault_metadata
    Repository->>DB: COMMIT

    DB-->>Repository: Success
    Repository-->>Service: Success

    Service->>Vault: Unlock(Master Key)
    Vault-->>Service: Unlocked

    Service-->>Handler: SetupResult
    Handler-->>User: Success + Recovery Key (once)
```

## 3. Key Hierarchy

```mermaid
flowchart TD
    A["Administrator Password"] --> B["Argon2id"]
    B --> C["KEK"]

    C --> D["Decrypt / Encrypt Master Key"]
    E["Random Master Key"] --> F["Wrapped Master Key"]
    D --> F

    E --> G["Wrap Master Key for Recovery"]
    H["Random Recovery Key"] --> I["Argon2id"]
    I --> J["Recovery KEK"]
    J --> G

    E --> K["Vault Manager - RAM"]
```

## 4. Database Records

### users

- id
- username
- password_hash
- password_salt
- created_at
- updated_at

### vault_metadata

- encrypted_master_key
- master_key_nonce
- kdf_algorithm
- kdf_salt
- kdf_memory
- kdf_iterations
- kdf_parallelism
- key_version
- recovery_encrypted_master_key
- recovery_nonce
- recovery_salt

Plaintext Master Key, KEK and Recovery Key are not persisted.

## 5. Security Rules

1. Initial Setup can only run once.
2. Password salt and KEK salt must be independent.
3. Recovery Key must be generated independently.
4. Master Key must be encrypted before database persistence.
5. Administrator and Vault metadata must be persisted atomically.
6. Vault is unlocked only after successful persistence.
7. Recovery Key is returned only once and must not be logged.
8. Vault starts LOCKED after server restart.
9. Setup failures must not silently generate a replacement Master Key.

## 6. Failure Handling

| Failure | Expected behavior |
|---|---|
| Invalid input | Reject request |
| Already initialized | Reject request |
| Password hashing failure | Abort setup |
| KEK derivation failure | Abort setup |
| Master Key wrapping failure | Abort setup |
| Recovery wrapping failure | Abort setup |
| Database transaction failure | Rollback and keep Vault locked |
| Vault unlock failure after commit | Return error; do not initialize again |
