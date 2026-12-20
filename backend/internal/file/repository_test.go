package file

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"

	"pes/backend/internal/database"
)

type testEnvironment struct {
	db   *sql.DB
	repo *Repository
}

func newTestEnvironment(t *testing.T) *testEnvironment {
	t.Helper()

	dbPath := filepath.Join(t.TempDir(), "test.db")

	db, err := database.Open(dbPath)
	if err != nil {
		t.Fatalf("open database: %v", err)
	}

	t.Cleanup(func() {
		_ = db.Close()
	})

	ctx := context.Background()

	if err := database.Migrate(ctx, db); err != nil {
		t.Fatalf("run migrations: %v", err)
	}

	env := &testEnvironment{
		db:   db,
		repo: NewRepository(db),
	}

	env.createUser(t, "user-001", "user001")

	return env
}

func (e *testEnvironment) createUser(t *testing.T, id, username string) {
	t.Helper()

	_, err := e.db.Exec(`
		INSERT INTO users (
			id,
			username,
			password_hash,
			password_salt,
			created_at,
			updated_at
		) VALUES (?, ?, ?, ?, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
	`,
		id,
		username,
		"test-password-hash",
		[]byte("test-salt"),
	)

	if err != nil {
		t.Fatalf("create test user: %v", err)
	}
}

func (e *testEnvironment) createFolder(
	t *testing.T,
	id int64,
	userID string,
) {
	t.Helper()

	_, err := e.db.Exec(`
		INSERT INTO folders (
			id,
			name,
			parent_folder_id,
			created_at,
			user_id
		) VALUES (?, ?, NULL, CURRENT_TIMESTAMP, ?)
	`, id, "Test folder", userID)

	if err != nil {
		t.Fatalf("create test folder: %v", err)
	}
}

func validCreateInput() CreateInput {
	return CreateInput{
		FileID:         "file-001",
		UserID:         "user-001",
		OriginalName:   "document.pdf",
		StorageKey:     "storage-key-001",
		MimeType:       "application/pdf",
		SizeBytes:      1024,
		WrappedDEK:     []byte("wrapped-dek"),
		DEKNonce:       []byte("dek-nonce"),
		FormatVersion:  1,
		DEKWrapVersion: 1,
	}
}

func TestRepository_CreateAndGetByFileID(t *testing.T) {
	env := newTestEnvironment(t)
	ctx := context.Background()

	input := validCreateInput()

	if err := env.repo.Create(ctx, input); err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	got, err := env.repo.GetByFileID(ctx, input.UserID, input.FileID)
	if err != nil {
		t.Fatalf("GetByFileID() error = %v", err)
	}

	if got.FileID != input.FileID {
		t.Errorf("FileID = %q, want %q", got.FileID, input.FileID)
	}

	if got.UserID != input.UserID {
		t.Errorf("UserID = %q, want %q", got.UserID, input.UserID)
	}

	if got.OriginalName != input.OriginalName {
		t.Errorf("OriginalName = %q, want %q", got.OriginalName, input.OriginalName)
	}

	if got.StorageKey != input.StorageKey {
		t.Errorf("StorageKey = %q, want %q", got.StorageKey, input.StorageKey)
	}

	if got.SizeBytes != input.SizeBytes {
		t.Errorf("SizeBytes = %d, want %d", got.SizeBytes, input.SizeBytes)
	}

	if got.FormatVersion != input.FormatVersion {
		t.Errorf("FormatVersion = %d, want %d", got.FormatVersion, input.FormatVersion)
	}

	if got.DEKWrapVersion != input.DEKWrapVersion {
		t.Errorf("DEKWrapVersion = %d, want %d", got.DEKWrapVersion, input.DEKWrapVersion)
	}

	if string(got.WrappedDEK) != string(input.WrappedDEK) {
		t.Error("WrappedDEK does not match")
	}

	if string(got.DEKNonce) != string(input.DEKNonce) {
		t.Error("DEKNonce does not match")
	}
}

func TestRepository_GetByFileID_OtherUserCannotAccess(t *testing.T) {
	env := newTestEnvironment(t)
	ctx := context.Background()

	input := validCreateInput()

	if err := env.repo.Create(ctx, input); err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	// Simulate a request from another user.
	_, err := env.repo.GetByFileID(ctx, "nonexistent-user", input.FileID)

	if !errors.Is(err, ErrFileNotFound) {
		t.Errorf("GetByFileID() error = %v, want ErrFileNotFound", err)
	}
}

func TestRepository_CreateWithFolder(t *testing.T) {
	env := newTestEnvironment(t)
	ctx := context.Background()

	env.createFolder(t, 1, "user-001")

	input := validCreateInput()
	folderID := int64(1)
	input.FolderID = &folderID

	if err := env.repo.Create(ctx, input); err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	got, err := env.repo.GetByFileID(ctx, input.UserID, input.FileID)
	if err != nil {
		t.Fatalf("GetByFileID() error = %v", err)
	}

	if !got.FolderID.Valid || got.FolderID.Int64 != folderID {
		t.Errorf("FolderID = %+v, want %d", got.FolderID, folderID)
	}
}

func TestRepository_CreateWithInvalidFolder(t *testing.T) {
	env := newTestEnvironment(t)
	ctx := context.Background()

	// Folder này thuộc user-001.
	env.createFolder(t, 2, "user-001")

	tests := []struct {
		name     string
		folderID int64
		userID   string
	}{
		{
			name:     "folder does not exist",
			folderID: 999,
			userID:   "user-001",
		},
		{
			name:     "folder belongs to another user",
			folderID: 2,
			userID:   "nonexistent-user",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			input := validCreateInput()
			input.FileID = "file-" + tt.name
			input.UserID = tt.userID

			folderID := tt.folderID
			input.FolderID = &folderID

			err := env.repo.Create(ctx, input)

			if !errors.Is(err, ErrFolderNotFound) {
				t.Errorf(
					"Create() error = %v, want ErrFolderNotFound",
					err,
				)
			}
		})
	}
}

func TestRepository_CreateRejectsInvalidMetadata(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*CreateInput)
	}{
		{
			name: "missing file ID",
			mutate: func(in *CreateInput) {
				in.FileID = ""
			},
		},
		{
			name: "missing user ID",
			mutate: func(in *CreateInput) {
				in.UserID = ""
			},
		},
		{
			name: "missing original name",
			mutate: func(in *CreateInput) {
				in.OriginalName = ""
			},
		},
		{
			name: "missing storage key",
			mutate: func(in *CreateInput) {
				in.StorageKey = ""
			},
		},
		{
			name: "negative file size",
			mutate: func(in *CreateInput) {
				in.SizeBytes = -1
			},
		},
		{
			name: "missing wrapped DEK",
			mutate: func(in *CreateInput) {
				in.WrappedDEK = nil
			},
		},
		{
			name: "missing DEK nonce",
			mutate: func(in *CreateInput) {
				in.DEKNonce = nil
			},
		},
		{
			name: "invalid format version",
			mutate: func(in *CreateInput) {
				in.FormatVersion = 0
			},
		},
		{
			name: "invalid DEK wrap version",
			mutate: func(in *CreateInput) {
				in.DEKWrapVersion = 0
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env := newTestEnvironment(t)

			input := validCreateInput()
			tt.mutate(&input)

			err := env.repo.Create(context.Background(), input)

			if !errors.Is(err, ErrInvalidFileMetadata) {
				t.Errorf("Create() error = %v, want ErrInvalidFileMetadata", err)
			}
		})
	}
}

func TestRepository_CreateRollbackOnInsertFailure(t *testing.T) {
	env := newTestEnvironment(t)
	ctx := context.Background()

	first := validCreateInput()

	if err := env.repo.Create(ctx, first); err != nil {
		t.Fatalf("first Create() error = %v", err)
	}

	// Reuse the unique storage key to force an INSERT failure.
	second := validCreateInput()
	second.FileID = "file-002"
	second.OriginalName = "another.pdf"

	err := env.repo.Create(ctx, second)
	if err == nil {
		t.Fatal("Create() expected an error for duplicate storage key")
	}

	// The failed insert must not leave a partial file record.
	_, err = env.repo.GetByFileID(ctx, second.UserID, second.FileID)

	if !errors.Is(err, ErrFileNotFound) {
		t.Errorf("GetByFileID() error = %v, want ErrFileNotFound", err)
	}

	var count int

	err = env.db.QueryRow(`
		SELECT COUNT(*) FROM files WHERE user_id = ?
	`, "user-001").Scan(&count)

	if err != nil {
		t.Fatalf("count files: %v", err)
	}

	if count != 1 {
		t.Errorf("file count = %d, want 1", count)
	}
}

func TestRepository_DeleteByFileID(t *testing.T) {
	env := newTestEnvironment(t)
	ctx := context.Background()

	input := validCreateInput()

	if err := env.repo.Create(ctx, input); err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	err := env.repo.DeleteByFileID(ctx, input.UserID, input.FileID)
	if err != nil {
		t.Fatalf("DeleteByFileID() error = %v", err)
	}

	_, err = env.repo.GetByFileID(ctx, input.UserID, input.FileID)

	if !errors.Is(err, ErrFileNotFound) {
		t.Errorf(
			"GetByFileID() error = %v, want ErrFileNotFound",
			err,
		)
	}
}

func TestRepository_DeleteByFileID_OtherUserCannotDelete(t *testing.T) {
	env := newTestEnvironment(t)
	ctx := context.Background()

	input := validCreateInput()

	if err := env.repo.Create(ctx, input); err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	err := env.repo.DeleteByFileID(
		ctx,
		"another-user",
		input.FileID,
	)

	if !errors.Is(err, ErrFileNotFound) {
		t.Errorf(
			"DeleteByFileID() error = %v, want ErrFileNotFound",
			err,
		)
	}

	// Original owner must still be able to access the file.
	got, err := env.repo.GetByFileID(ctx, input.UserID, input.FileID)
	if err != nil {
		t.Fatalf("GetByFileID() after unauthorized delete: %v", err)
	}

	if got.FileID != input.FileID {
		t.Errorf("FileID = %q, want %q", got.FileID, input.FileID)
	}
}

func TestRepository_DeleteByFileID_NotFound(t *testing.T) {
	env := newTestEnvironment(t)

	err := env.repo.DeleteByFileID(
		context.Background(),
		"user-001",
		"nonexistent-file",
	)

	if !errors.Is(err, ErrFileNotFound) {
		t.Errorf(
			"DeleteByFileID() error = %v, want ErrFileNotFound",
			err,
		)
	}
}

func TestRepository_DeleteByFileID_RejectsInvalidInput(t *testing.T) {
	env := newTestEnvironment(t)

	tests := []struct {
		name   string
		userID string
		fileID string
	}{
		{
			name:   "missing user ID",
			userID: "",
			fileID: "file-001",
		},
		{
			name:   "missing file ID",
			userID: "user-001",
			fileID: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := env.repo.DeleteByFileID(
				context.Background(),
				tt.userID,
				tt.fileID,
			)

			if !errors.Is(err, ErrInvalidFileMetadata) {
				t.Errorf(
					"DeleteByFileID() error = %v, want ErrInvalidFileMetadata",
					err,
				)
			}
		})
	}
}
