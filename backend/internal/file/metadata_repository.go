package file

import (
	"context"
	"database/sql"
	"fmt"
)

type FileMetadata struct {
	FileID       string `json:"file_id"`
	OriginalName string `json:"original_name"`
	MimeType     string `json:"mime_type"`
	SizeBytes    int64  `json:"size_bytes"`
	FolderID     *int64 `json:"folder_id"`
	CreatedAt    string `json:"created_at"`
	UpdatedAt    string `json:"updated_at"`
}

func (r *Repository) GetMetadataByFileID(
	ctx context.Context,
	userID string,
	fileID string,
) (*FileMetadata, error) {
	if userID == "" || fileID == "" {
		return nil, ErrInvalidFileMetadata
	}

	var result FileMetadata
	var mimeType sql.NullString
	var folderID sql.NullInt64

	err := r.db.QueryRowContext(ctx, `
		SELECT
			file_id,
			original_name,
			mime_type,
			size_bytes,
			folder_id,
			created_at,
			updated_at
		FROM files
		WHERE file_id = ? AND user_id = ?
	`, fileID, userID).Scan(
		&result.FileID,
		&result.OriginalName,
		&mimeType,
		&result.SizeBytes,
		&folderID,
		&result.CreatedAt,
		&result.UpdatedAt,
	)

	if err == sql.ErrNoRows {
		return nil, ErrFileNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get public file metadata: %w", err)
	}

	result.MimeType = mimeType.String
	if folderID.Valid {
		id := folderID.Int64
		result.FolderID = &id
	}

	return &result, nil
}

func (r *Repository) ListFileMetadata(
	ctx context.Context,
	userID string,
) ([]FileMetadata, error) {
	if userID == "" {
		return nil, ErrInvalidFileMetadata
	}

	rows, err := r.db.QueryContext(ctx, `
		SELECT
			file_id,
			original_name,
			mime_type,
			size_bytes,
			folder_id,
			created_at,
			updated_at
		FROM files
		WHERE user_id = ?
		ORDER BY created_at DESC, id DESC
	`, userID)
	if err != nil {
		return nil, fmt.Errorf("list file metadata: %w", err)
	}
	defer rows.Close()

	result := make([]FileMetadata, 0)

	for rows.Next() {
		var item FileMetadata
		var mimeType sql.NullString
		var folderID sql.NullInt64

		if err := rows.Scan(
			&item.FileID,
			&item.OriginalName,
			&mimeType,
			&item.SizeBytes,
			&folderID,
			&item.CreatedAt,
			&item.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan file metadata: %w", err)
		}

		item.MimeType = mimeType.String
		if folderID.Valid {
			id := folderID.Int64
			item.FolderID = &id
		}

		result = append(result, item)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate file metadata: %w", err)
	}

	return result, nil
}
