package file

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

var (
	ErrFileNotFound        = errors.New("file not found")
	ErrFolderNotFound      = errors.New("folder not found")
	ErrInvalidFileMetadata = errors.New("invalid file metadata")
)

type Repository struct {
	db *sql.DB
}

func NewRepository(db *sql.DB) *Repository {
	return &Repository{db: db}
}

// File contains persisted metadata for an encrypted file.
type File struct {
	ID             int64
	FileID         string
	UserID         string
	OriginalName   string
	StorageKey     string
	MimeType       sql.NullString
	SizeBytes      int64
	FolderID       sql.NullInt64
	WrappedDEK     []byte
	DEKNonce       []byte
	FormatVersion  uint16
	DEKWrapVersion uint16
	CreatedAt      string
	UpdatedAt      string
}

// CreateInput contains the metadata required to register an encrypted file.
type CreateInput struct {
	FileID         string
	UserID         string
	OriginalName   string
	StorageKey     string
	MimeType       string
	SizeBytes      int64
	FolderID       *int64
	WrappedDEK     []byte
	DEKNonce       []byte
	FormatVersion  uint16
	DEKWrapVersion uint16
}

// Create persists metadata after the encrypted object has been stored.
//
// If FolderID is provided, the folder must belong to the same user.
func (r *Repository) Create(
	ctx context.Context,
	input CreateInput,
) error {
	if input.FileID == "" ||
		input.UserID == "" ||
		input.OriginalName == "" ||
		input.StorageKey == "" ||
		input.SizeBytes < 0 ||
		len(input.WrappedDEK) == 0 ||
		len(input.DEKNonce) == 0 ||
		input.FormatVersion == 0 ||
		input.DEKWrapVersion == 0 {
		return ErrInvalidFileMetadata
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin create file transaction: %w", err)
	}
	defer tx.Rollback()

	if input.FolderID != nil {
		var folderID int64

		err := tx.QueryRowContext(ctx, `
			SELECT id
			FROM folders
			WHERE id = ?
			  AND user_id = ?
		`, *input.FolderID, input.UserID).Scan(&folderID)

		if errors.Is(err, sql.ErrNoRows) {
			return ErrFolderNotFound
		}
		if err != nil {
			return fmt.Errorf("check folder ownership: %w", err)
		}
	}

	var folderID any
	if input.FolderID != nil {
		folderID = *input.FolderID
	}

	_, err = tx.ExecContext(ctx, `
		INSERT INTO files (
			user_id,
			file_id,
			original_name,
			storage_key,
			mime_type,
			size_bytes,
			folder_id,
			wrapped_dek,
			dek_nonce,
			format_version,
			dek_wrap_version
		)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`,
		input.UserID,
		input.FileID,
		input.OriginalName,
		input.StorageKey,
		nullableString(input.MimeType),
		input.SizeBytes,
		folderID,
		input.WrappedDEK,
		input.DEKNonce,
		input.FormatVersion,
		input.DEKWrapVersion,
	)
	if err != nil {
		return fmt.Errorf("insert file metadata: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit create file transaction: %w", err)
	}

	return nil
}

// GetByFileID retrieves a file only if it belongs to the specified user.
func (r *Repository) GetByFileID(
	ctx context.Context,
	userID string,
	fileID string,
) (*File, error) {
	if userID == "" || fileID == "" {
		return nil, ErrInvalidFileMetadata
	}

	var result File

	err := r.db.QueryRowContext(ctx, `
		SELECT
			id,
			file_id,
			user_id,
			original_name,
			storage_key,
			mime_type,
			size_bytes,
			folder_id,
			wrapped_dek,
			dek_nonce,
			format_version,
			dek_wrap_version,
			created_at,
			updated_at
		FROM files
		WHERE file_id = ?
		  AND user_id = ?
	`, fileID, userID).Scan(
		&result.ID,
		&result.FileID,
		&result.UserID,
		&result.OriginalName,
		&result.StorageKey,
		&result.MimeType,
		&result.SizeBytes,
		&result.FolderID,
		&result.WrappedDEK,
		&result.DEKNonce,
		&result.FormatVersion,
		&result.DEKWrapVersion,
		&result.CreatedAt,
		&result.UpdatedAt,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrFileNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get file metadata: %w", err)
	}

	return &result, nil
}

func nullableString(value string) any {
	if value == "" {
		return nil
	}

	return value
}

// DeleteByFileID deletes file metadata only if the file belongs to the user.
//
// Object storage deletion must be handled by the Service before calling
// this method.
func (r *Repository) DeleteByFileID(
	ctx context.Context,
	userID string,
	fileID string,
) error {
	if userID == "" || fileID == "" {
		return ErrInvalidFileMetadata
	}

	result, err := r.db.ExecContext(ctx, `
		DELETE FROM files
		WHERE file_id = ?
		  AND user_id = ?
	`, fileID, userID)
	if err != nil {
		return fmt.Errorf("delete file metadata: %w", err)
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("get deleted file rows: %w", err)
	}

	if rowsAffected == 0 {
		return ErrFileNotFound
	}

	return nil
}
