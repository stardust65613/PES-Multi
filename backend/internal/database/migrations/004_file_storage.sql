-- Associate existing folders with the initial administrator.
ALTER TABLE folders
ADD COLUMN user_id TEXT REFERENCES users(id) ON DELETE CASCADE;

UPDATE folders
SET user_id = (
    SELECT id FROM users ORDER BY created_at LIMIT 1
)
WHERE user_id IS NULL;

-- Associate existing files with the initial administrator.
ALTER TABLE files
ADD COLUMN user_id TEXT REFERENCES users(id) ON DELETE CASCADE;

UPDATE files
SET user_id = (
    SELECT id FROM users ORDER BY created_at LIMIT 1
)
WHERE user_id IS NULL;

-- Stable UUID-like identifier used by the encryption format.
ALTER TABLE files ADD COLUMN file_id TEXT;

UPDATE files
SET file_id = lower(hex(randomblob(16)))
WHERE file_id IS NULL;

CREATE UNIQUE INDEX idx_files_file_id
ON files(file_id);

-- Per-file encryption metadata.
ALTER TABLE files ADD COLUMN wrapped_dek BLOB;
ALTER TABLE files ADD COLUMN dek_nonce BLOB;
ALTER TABLE files ADD COLUMN format_version INTEGER;
ALTER TABLE files ADD COLUMN dek_wrap_version INTEGER;

-- Ownership lookup indexes.
CREATE INDEX idx_files_user_id
ON files(user_id);

CREATE INDEX idx_folders_user_id
ON folders(user_id);

-- Require ownership for new records.
CREATE TRIGGER folders_require_user_id
BEFORE INSERT ON folders
WHEN NEW.user_id IS NULL
BEGIN
    SELECT RAISE(ABORT, 'folder user_id is required');
END;

CREATE TRIGGER files_require_user_id
BEFORE INSERT ON files
WHEN NEW.user_id IS NULL
BEGIN
    SELECT RAISE(ABORT, 'file user_id is required');
END;

CREATE TRIGGER folders_prevent_null_user_id
BEFORE UPDATE OF user_id ON folders
WHEN NEW.user_id IS NULL
BEGIN
    SELECT RAISE(ABORT, 'folder user_id is required');
END;

CREATE TRIGGER files_prevent_null_user_id
BEFORE UPDATE OF user_id ON files
WHEN NEW.user_id IS NULL
BEGIN
    SELECT RAISE(ABORT, 'file user_id is required');
END;
