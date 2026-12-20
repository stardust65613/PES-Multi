package file

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

var (
	ErrInvalidFolder  = errors.New("invalid folder")
	ErrFolderNotEmpty = errors.New("folder is not empty")
	ErrFolderCycle    = errors.New("folder move would create a cycle")
)

type Folder struct {
	ID             int64
	UserID         string
	Name           string
	ParentFolderID sql.NullInt64
	CreatedAt      string
}

type CreateFolderInput struct {
	UserID         string
	Name           string
	ParentFolderID *int64
}

type UpdateFolderInput struct {
	UserID         string
	FolderID       int64
	Name           *string
	SetParent      bool
	ParentFolderID *int64
}

func validateFolderName(name string) bool {
	name = strings.TrimSpace(name)
	return name != "" &&
		utf8.ValidString(name) &&
		utf8.RuneCountInString(name) <= 255 &&
		!strings.ContainsAny(name, "\x00\r\n")
}

func (r *Repository) CreateFolder(
	ctx context.Context,
	input CreateFolderInput,
) (*Folder, error) {
	input.Name = strings.TrimSpace(input.Name)

	if input.UserID == "" || !validateFolderName(input.Name) {
		return nil, ErrInvalidFolder
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin create folder transaction: %w", err)
	}
	defer tx.Rollback()

	var parentID any
	if input.ParentFolderID != nil {
		var id int64
		err := tx.QueryRowContext(ctx, `
			SELECT id FROM folders
			WHERE id = ? AND user_id = ?
		`, *input.ParentFolderID, input.UserID).Scan(&id)

		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrFolderNotFound
		}
		if err != nil {
			return nil, fmt.Errorf("check parent folder: %w", err)
		}
		parentID = id
	}

	result, err := tx.ExecContext(ctx, `
		INSERT INTO folders (user_id, name, parent_folder_id)
		VALUES (?, ?, ?)
	`, input.UserID, input.Name, parentID)
	if err != nil {
		return nil, fmt.Errorf("insert folder: %w", err)
	}

	id, err := result.LastInsertId()
	if err != nil {
		return nil, fmt.Errorf("get created folder ID: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit create folder: %w", err)
	}

	return r.GetFolderByID(ctx, input.UserID, id)
}

func (r *Repository) ListFolders(
	ctx context.Context,
	userID string,
) ([]Folder, error) {
	if userID == "" {
		return nil, ErrInvalidFolder
	}

	rows, err := r.db.QueryContext(ctx, `
		SELECT id, user_id, name, parent_folder_id, created_at
		FROM folders
		WHERE user_id = ?
		ORDER BY name COLLATE NOCASE, id
	`, userID)
	if err != nil {
		return nil, fmt.Errorf("list folders: %w", err)
	}
	defer rows.Close()

	folders := make([]Folder, 0)
	for rows.Next() {
		var folder Folder
		if err := rows.Scan(
			&folder.ID,
			&folder.UserID,
			&folder.Name,
			&folder.ParentFolderID,
			&folder.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan folder: %w", err)
		}
		folders = append(folders, folder)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate folders: %w", err)
	}

	return folders, nil
}

func (r *Repository) GetFolderByID(
	ctx context.Context,
	userID string,
	folderID int64,
) (*Folder, error) {
	if userID == "" || folderID <= 0 {
		return nil, ErrInvalidFolder
	}

	var folder Folder
	err := r.db.QueryRowContext(ctx, `
		SELECT id, user_id, name, parent_folder_id, created_at
		FROM folders
		WHERE id = ? AND user_id = ?
	`, folderID, userID).Scan(
		&folder.ID,
		&folder.UserID,
		&folder.Name,
		&folder.ParentFolderID,
		&folder.CreatedAt,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrFolderNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get folder: %w", err)
	}

	return &folder, nil
}

func (r *Repository) UpdateFolder(
	ctx context.Context,
	input UpdateFolderInput,
) (*Folder, error) {
	if input.UserID == "" || input.FolderID <= 0 ||
		(input.Name == nil && !input.SetParent) {
		return nil, ErrInvalidFolder
	}

	if input.Name != nil {
		*input.Name = strings.TrimSpace(*input.Name)
		if !validateFolderName(*input.Name) {
			return nil, ErrInvalidFolder
		}
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin update folder transaction: %w", err)
	}
	defer tx.Rollback()

	var currentID int64
	err = tx.QueryRowContext(ctx, `
		SELECT id FROM folders
		WHERE id = ? AND user_id = ?
	`, input.FolderID, input.UserID).Scan(&currentID)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrFolderNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("check folder ownership: %w", err)
	}

	var parentID any
	if input.SetParent && input.ParentFolderID != nil {
		if *input.ParentFolderID <= 0 {
			return nil, ErrInvalidFolder
		}

		var id int64
		err := tx.QueryRowContext(ctx, `
			SELECT id FROM folders
			WHERE id = ? AND user_id = ?
		`, *input.ParentFolderID, input.UserID).Scan(&id)

		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrFolderNotFound
		}
		if err != nil {
			return nil, fmt.Errorf("check destination folder: %w", err)
		}

		// The destination cannot be this folder or one of its descendants.
		var createsCycle bool
		err = tx.QueryRowContext(ctx, `
			WITH RECURSIVE subtree(id) AS (
				SELECT id
				FROM folders
				WHERE id = ? AND user_id = ?

				UNION ALL

				SELECT f.id
				FROM folders f
				JOIN subtree s ON f.parent_folder_id = s.id
				WHERE f.user_id = ?
			)
			SELECT EXISTS (
				SELECT 1 FROM subtree WHERE id = ?
			)
		`, input.FolderID, input.UserID, input.UserID, id).Scan(&createsCycle)

		if err != nil {
			return nil, fmt.Errorf("check folder hierarchy: %w", err)
		}
		if createsCycle {
			return nil, ErrFolderCycle
		}

		parentID = id
	}

	if input.Name != nil && input.SetParent {
		_, err = tx.ExecContext(ctx, `
			UPDATE folders
			SET name = ?, parent_folder_id = ?
			WHERE id = ? AND user_id = ?
		`, *input.Name, parentID, input.FolderID, input.UserID)
	} else if input.Name != nil {
		_, err = tx.ExecContext(ctx, `
			UPDATE folders SET name = ?
			WHERE id = ? AND user_id = ?
		`, *input.Name, input.FolderID, input.UserID)
	} else {
		_, err = tx.ExecContext(ctx, `
			UPDATE folders SET parent_folder_id = ?
			WHERE id = ? AND user_id = ?
		`, parentID, input.FolderID, input.UserID)
	}

	if err != nil {
		return nil, fmt.Errorf("update folder: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit update folder: %w", err)
	}

	return r.GetFolderByID(ctx, input.UserID, input.FolderID)
}

func (r *Repository) DeleteFolder(
	ctx context.Context,
	userID string,
	folderID int64,
) error {
	if userID == "" || folderID <= 0 {
		return ErrInvalidFolder
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin delete folder transaction: %w", err)
	}
	defer tx.Rollback()

	var exists bool
	err = tx.QueryRowContext(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM folders
			WHERE id = ? AND user_id = ?
		)
	`, folderID, userID).Scan(&exists)
	if err != nil {
		return fmt.Errorf("check folder: %w", err)
	}
	if !exists {
		return ErrFolderNotFound
	}

	var fileCount, childCount int
	if err := tx.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM files
		WHERE folder_id = ? AND user_id = ?
	`, folderID, userID).Scan(&fileCount); err != nil {
		return fmt.Errorf("count files in folder: %w", err)
	}

	if err := tx.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM folders
		WHERE parent_folder_id = ? AND user_id = ?
	`, folderID, userID).Scan(&childCount); err != nil {
		return fmt.Errorf("count child folders: %w", err)
	}

	if fileCount > 0 || childCount > 0 {
		return ErrFolderNotEmpty
	}

	_, err = tx.ExecContext(ctx, `
		DELETE FROM folders
		WHERE id = ? AND user_id = ?
	`, folderID, userID)
	if err != nil {
		return fmt.Errorf("delete folder: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit delete folder: %w", err)
	}

	return nil
}
