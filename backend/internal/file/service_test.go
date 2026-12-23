package file

import (
	"bytes"
	"context"
	"errors"
	"io"
	"sync"
	"testing"
	"time"

	pescrypto "pes/backend/internal/crypto"
	"pes/backend/internal/storage"
	"pes/backend/internal/vault"
)

// memoryStorage implements storage.ObjectStorage for tests.
type memoryStorage struct {
	mu        sync.Mutex
	objects   map[string][]byte
	deleteErr error
}

func newMemoryStorage() *memoryStorage {
	return &memoryStorage{
		objects: make(map[string][]byte),
	}
}

func (s *memoryStorage) Put(
	ctx context.Context,
	src io.Reader,
) (string, int64, error) {
	if err := ctx.Err(); err != nil {
		return "", 0, err
	}

	data, err := io.ReadAll(src)
	if err != nil {
		return "", 0, err
	}

	const key = "test-storage-key"

	s.mu.Lock()
	defer s.mu.Unlock()

	s.objects[key] = data

	return key, int64(len(data)), nil
}

func (s *memoryStorage) Open(
	ctx context.Context,
	key string,
) (io.ReadCloser, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	data, ok := s.objects[key]
	if !ok {
		return nil, errors.New("object not found")
	}

	return io.NopCloser(bytes.NewReader(data)), nil
}

func (s *memoryStorage) Delete(
	ctx context.Context,
	key string,
) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.deleteErr != nil {
		return s.deleteErr
	}

	if _, ok := s.objects[key]; !ok {
		return storage.ErrObjectNotFound
	}

	delete(s.objects, key)
	return nil
}

func (s *memoryStorage) Count() int {
	s.mu.Lock()
	defer s.mu.Unlock()

	return len(s.objects)
}

func newUploadTestService(
	t *testing.T,
	unlockVault bool,
) (*Service, *testEnvironment, *memoryStorage, []byte) {
	t.Helper()

	env := newTestEnvironment(t)
	objectStorage := newMemoryStorage()
	vaultManager, err := vault.NewManager(time.Minute)
	if err != nil {
		t.Fatalf("create vault manager: %v", err)
	}

	masterKey := bytes.Repeat([]byte{0x42}, 32)

	if unlockVault {
		if err := vaultManager.UnlockForUser("user-001", masterKey); err != nil {
			t.Fatalf("unlock user Vault: %v", err)
		}
	}

	t.Cleanup(func() {
		vaultManager.LockAll()
	})

	service := NewService(
		env.repo,
		objectStorage,
		vaultManager,
	)

	return service, env, objectStorage, masterKey
}

func createFileForDeleteTest(
	t *testing.T,
	service *Service,
) string {
	t.Helper()

	fileID, err := service.Upload(
		context.Background(),
		UploadInput{
			UserID:       "user-001",
			OriginalName: "delete-test.txt",
			MimeType:     "text/plain",
			Source:       bytes.NewReader([]byte("delete test content")),
		},
	)
	if err != nil {
		t.Fatalf("Upload() error = %v", err)
	}

	return fileID
}

type failingReader struct{}

func (failingReader) Read([]byte) (int, error) {
	return 0, errors.New("simulated source read failure")
}

func TestService_UploadSuccess(t *testing.T) {
	service, env, objectStorage, masterKey :=
		newUploadTestService(t, true)

	ctx := context.Background()
	plaintext := []byte("This is a test file for PES encrypted storage.")

	fileID, err := service.Upload(ctx, UploadInput{
		UserID:       "user-001",
		OriginalName: "document.txt",
		MimeType:     "text/plain",
		Source:       bytes.NewReader(plaintext),
	})
	if err != nil {
		t.Fatalf("Upload() error = %v", err)
	}

	if fileID == "" {
		t.Fatal("Upload() returned an empty file ID")
	}

	// Verify metadata was persisted.
	metadata, err := env.repo.GetByFileID(ctx, "user-001", fileID)
	if err != nil {
		t.Fatalf("GetByFileID() error = %v", err)
	}

	if metadata.OriginalName != "document.txt" {
		t.Errorf(
			"OriginalName = %q, want %q",
			metadata.OriginalName,
			"document.txt",
		)
	}

	if metadata.SizeBytes != int64(len(plaintext)) {
		t.Errorf(
			"SizeBytes = %d, want %d",
			metadata.SizeBytes,
			len(plaintext),
		)
	}

	if metadata.FormatVersion != pescrypto.CurrentFormatVersion {
		t.Errorf(
			"FormatVersion = %d, want %d",
			metadata.FormatVersion,
			pescrypto.CurrentFormatVersion,
		)
	}

	if metadata.DEKWrapVersion != pescrypto.DEKWrapVersion {
		t.Errorf(
			"DEKWrapVersion = %d, want %d",
			metadata.DEKWrapVersion,
			pescrypto.DEKWrapVersion,
		)
	}

	if objectStorage.Count() != 1 {
		t.Fatalf(
			"stored object count = %d, want 1",
			objectStorage.Count(),
		)
	}

	// Read the stored encrypted object.
	encryptedObject, err := objectStorage.Open(ctx, metadata.StorageKey)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	defer encryptedObject.Close()

	ciphertext, err := io.ReadAll(encryptedObject)
	if err != nil {
		t.Fatalf("read encrypted object: %v", err)
	}

	if bytes.Contains(ciphertext, plaintext) {
		t.Fatal("stored object contains the original plaintext")
	}

	// Unwrap the DEK and decrypt the stored object.
	dek, err := pescrypto.UnwrapDEK(
		metadata.WrappedDEK,
		metadata.DEKNonce,
		masterKey,
		fileID,
		metadata.FormatVersion,
		metadata.DEKWrapVersion,
	)
	if err != nil {
		t.Fatalf("UnwrapDEK() error = %v", err)
	}
	defer clearBytes(dek)

	var decrypted bytes.Buffer

	if err := pescrypto.DecryptFile(
		bytes.NewReader(ciphertext),
		&decrypted,
		dek,
	); err != nil {
		t.Fatalf("DecryptFile() error = %v", err)
	}

	if !bytes.Equal(decrypted.Bytes(), plaintext) {
		t.Fatal("decrypted content does not match original plaintext")
	}
}

func TestService_UploadVaultLocked(t *testing.T) {
	service, env, objectStorage, _ :=
		newUploadTestService(t, false)

	_, err := service.Upload(context.Background(), UploadInput{
		UserID:       "user-001",
		OriginalName: "document.txt",
		Source:       bytes.NewReader([]byte("test")),
	})

	if !errors.Is(err, vault.ErrVaultLocked) {
		t.Errorf(
			"Upload() error = %v, want vault.ErrVaultLocked",
			err,
		)
	}

	if objectStorage.Count() != 0 {
		t.Errorf("stored object count = %d, want 0", objectStorage.Count())
	}

	// No metadata should have been created.
	var count int
	if err := env.db.QueryRow(
		"SELECT COUNT(*) FROM files",
	).Scan(&count); err != nil {
		t.Fatalf("count files: %v", err)
	}

	if count != 0 {
		t.Errorf("file metadata count = %d, want 0", count)
	}
}

func TestService_UploadInvalidFolderCleansUpObject(t *testing.T) {
	service, env, objectStorage, _ :=
		newUploadTestService(t, true)

	env.createFolder(t, 1, "user-001")

	folderID := int64(1)

	_, err := service.Upload(context.Background(), UploadInput{
		UserID:       "nonexistent-user",
		OriginalName: "document.txt",
		FolderID:     &folderID,
		Source:       bytes.NewReader([]byte("test content")),
	})

	if !errors.Is(err, ErrFolderNotFound) {
		t.Errorf(
			"Upload() error = %v, want ErrFolderNotFound",
			err,
		)
	}

	if objectStorage.Count() != 0 {
		t.Errorf(
			"stored object count = %d, want 0 after cleanup",
			objectStorage.Count(),
		)
	}
}

func TestService_UploadReaderFailure(t *testing.T) {
	service, env, objectStorage, _ :=
		newUploadTestService(t, true)

	_, err := service.Upload(context.Background(), UploadInput{
		UserID:       "user-001",
		OriginalName: "broken.txt",
		Source:       failingReader{},
	})

	if err == nil {
		t.Fatal("Upload() expected an error from the source reader")
	}

	if objectStorage.Count() != 0 {
		t.Errorf("stored object count = %d, want 0", objectStorage.Count())
	}

	var count int
	if err := env.db.QueryRow(
		"SELECT COUNT(*) FROM files",
	).Scan(&count); err != nil {
		t.Fatalf("count files: %v", err)
	}

	if count != 0 {
		t.Errorf("file metadata count = %d, want 0", count)
	}
}

func TestService_UploadMetadataFailureCleansUpObject(t *testing.T) {
	service, env, objectStorage, _ :=
		newUploadTestService(t, true)

	// The user does not exist, so the database insert must fail.
	_, err := service.Upload(context.Background(), UploadInput{
		UserID:       "nonexistent-user",
		OriginalName: "document.txt",
		Source:       bytes.NewReader([]byte("test content")),
	})

	if err == nil {
		t.Fatal("Upload() expected a metadata persistence error")
	}

	if objectStorage.Count() != 0 {
		t.Errorf(
			"stored object count = %d, want 0 after cleanup",
			objectStorage.Count(),
		)
	}

	var count int
	if err := env.db.QueryRow(
		"SELECT COUNT(*) FROM files",
	).Scan(&count); err != nil {
		t.Fatalf("count files: %v", err)
	}

	if count != 0 {
		t.Errorf("file metadata count = %d, want 0", count)
	}
}

func TestService_DeleteSuccess(t *testing.T) {
	service, env, objectStorage, _ :=
		newUploadTestService(t, true)

	ctx := context.Background()
	fileID := createFileForDeleteTest(t, service)

	if objectStorage.Count() != 1 {
		t.Fatalf("object count = %d, want 1", objectStorage.Count())
	}

	if err := service.Delete(ctx, "user-001", fileID); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}

	if objectStorage.Count() != 0 {
		t.Errorf("object count = %d, want 0", objectStorage.Count())
	}

	_, err := env.repo.GetByFileID(ctx, "user-001", fileID)
	if !errors.Is(err, ErrFileNotFound) {
		t.Errorf("GetByFileID() error = %v, want ErrFileNotFound", err)
	}
}

func TestService_DeleteOtherUserCannotAccess(t *testing.T) {
	service, env, objectStorage, _ :=
		newUploadTestService(t, true)

	ctx := context.Background()
	fileID := createFileForDeleteTest(t, service)

	err := service.Delete(ctx, "other-user", fileID)

	if !errors.Is(err, ErrFileNotFound) {
		t.Errorf("Delete() error = %v, want ErrFileNotFound", err)
	}

	if objectStorage.Count() != 1 {
		t.Errorf("object count = %d, want 1", objectStorage.Count())
	}

	if _, err := env.repo.GetByFileID(ctx, "user-001", fileID); err != nil {
		t.Errorf("owner should still access metadata: %v", err)
	}
}

func TestService_DeleteNotFound(t *testing.T) {
	service, _, objectStorage, _ :=
		newUploadTestService(t, true)

	err := service.Delete(
		context.Background(),
		"user-001",
		"nonexistent-file",
	)

	if !errors.Is(err, ErrFileNotFound) {
		t.Errorf("Delete() error = %v, want ErrFileNotFound", err)
	}

	if objectStorage.Count() != 0 {
		t.Errorf("object count = %d, want 0", objectStorage.Count())
	}
}

func TestService_DeleteObjectNotFound(t *testing.T) {
	service, env, objectStorage, _ :=
		newUploadTestService(t, true)

	ctx := context.Background()
	fileID := createFileForDeleteTest(t, service)

	metadata, err := env.repo.GetByFileID(ctx, "user-001", fileID)
	if err != nil {
		t.Fatalf("GetByFileID() error = %v", err)
	}

	// Simulate an object that was already deleted.
	if err := objectStorage.Delete(ctx, metadata.StorageKey); err != nil {
		t.Fatalf("storage Delete() error = %v", err)
	}

	if err := service.Delete(ctx, "user-001", fileID); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}

	if objectStorage.Count() != 0 {
		t.Errorf("object count = %d, want 0", objectStorage.Count())
	}

	_, err = env.repo.GetByFileID(ctx, "user-001", fileID)
	if !errors.Is(err, ErrFileNotFound) {
		t.Errorf("GetByFileID() error = %v, want ErrFileNotFound", err)
	}
}

func TestService_DeleteStorageFailure(t *testing.T) {
	service, env, objectStorage, _ :=
		newUploadTestService(t, true)

	ctx := context.Background()
	fileID := createFileForDeleteTest(t, service)

	storageErr := errors.New("simulated storage failure")

	objectStorage.mu.Lock()
	objectStorage.deleteErr = storageErr
	objectStorage.mu.Unlock()

	err := service.Delete(ctx, "user-001", fileID)

	if !errors.Is(err, ErrDeleteFailed) {
		t.Errorf("Delete() error = %v, want ErrDeleteFailed", err)
	}

	if !errors.Is(err, storageErr) {
		t.Errorf("Delete() error should wrap storage error: %v", err)
	}

	if objectStorage.Count() != 1 {
		t.Errorf("object count = %d, want 1", objectStorage.Count())
	}

	if _, err := env.repo.GetByFileID(ctx, "user-001", fileID); err != nil {
		t.Errorf("metadata should remain: %v", err)
	}
}

func TestService_DeleteMetadataFailure(t *testing.T) {
	service, env, objectStorage, _ :=
		newUploadTestService(t, true)

	ctx := context.Background()
	fileID := createFileForDeleteTest(t, service)

	// Simulate a database failure when deleting metadata.
	_, err := env.db.Exec(`
        CREATE TRIGGER prevent_file_delete
        BEFORE DELETE ON files
        BEGIN
            SELECT RAISE(ABORT, 'simulated metadata delete failure');
        END;
    `)
	if err != nil {
		t.Fatalf("create trigger: %v", err)
	}

	err = service.Delete(ctx, "user-001", fileID)

	if !errors.Is(err, ErrDeleteFailed) {
		t.Errorf("Delete() error = %v, want ErrDeleteFailed", err)
	}

	// The encrypted object was deleted first.
	if objectStorage.Count() != 0 {
		t.Errorf("object count = %d, want 0", objectStorage.Count())
	}

	// Metadata must remain for a retry.
	if _, err := env.repo.GetByFileID(ctx, "user-001", fileID); err != nil {
		t.Errorf("metadata should remain after failure: %v", err)
	}
}

func TestService_DeleteRetryAfterMetadataFailure(t *testing.T) {
	service, env, objectStorage, _ :=
		newUploadTestService(t, true)

	ctx := context.Background()
	fileID := createFileForDeleteTest(t, service)

	_, err := env.db.Exec(`
        CREATE TRIGGER prevent_file_delete
        BEFORE DELETE ON files
        BEGIN
            SELECT RAISE(ABORT, 'simulated metadata delete failure');
        END;
    `)
	if err != nil {
		t.Fatalf("create trigger: %v", err)
	}

	// First attempt: object is deleted, metadata deletion fails.
	err = service.Delete(ctx, "user-001", fileID)
	if !errors.Is(err, ErrDeleteFailed) {
		t.Fatalf("first Delete() error = %v, want ErrDeleteFailed", err)
	}

	if objectStorage.Count() != 0 {
		t.Fatalf("object count = %d, want 0", objectStorage.Count())
	}

	// Allow metadata deletion.
	_, err = env.db.Exec(`DROP TRIGGER prevent_file_delete`)
	if err != nil {
		t.Fatalf("drop trigger: %v", err)
	}

	// Second attempt: storage returns ErrObjectNotFound.
	// Service should continue and delete the metadata.
	if err := service.Delete(ctx, "user-001", fileID); err != nil {
		t.Fatalf("retry Delete() error = %v", err)
	}

	_, err = env.repo.GetByFileID(ctx, "user-001", fileID)
	if !errors.Is(err, ErrFileNotFound) {
		t.Errorf("GetByFileID() error = %v, want ErrFileNotFound", err)
	}

	if objectStorage.Count() != 0 {
		t.Errorf("object count = %d, want 0", objectStorage.Count())
	}
}

func TestService_DeleteInvalidInput(t *testing.T) {
	service, _, objectStorage, _ :=
		newUploadTestService(t, true)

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
			err := service.Delete(
				context.Background(),
				tt.userID,
				tt.fileID,
			)

			if !errors.Is(err, ErrInvalidDelete) {
				t.Errorf(
					"Delete() error = %v, want ErrInvalidDelete",
					err,
				)
			}
		})
	}

	if objectStorage.Count() != 0 {
		t.Errorf("object count = %d, want 0", objectStorage.Count())
	}
}
