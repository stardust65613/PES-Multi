ALTER TABLE vault_metadata
ADD COLUMN recovery_kdf_memory INTEGER NOT NULL DEFAULT 65536;

ALTER TABLE vault_metadata
ADD COLUMN recovery_kdf_iterations INTEGER NOT NULL DEFAULT 3;

ALTER TABLE vault_metadata
ADD COLUMN recovery_kdf_parallelism INTEGER NOT NULL DEFAULT 4;