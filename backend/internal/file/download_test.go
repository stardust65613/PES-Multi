package file

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"testing"

	"pes/backend/internal/vault"
)

// uploadDownloadFixture creates a real encrypted object and its metadata.
func uploadDownloadFixture(
	t *testing.T,
	plaintext []byte,
) (*Service, *testEnvironment, *memoryStorage, string) {
	t.Helper()

	service, env, objectStorage, _ :=
		newUploadTestService(t, true)

	fileID, err := service.Upload(context.Background(), UploadInput{
		UserID:       "user-001",
		OriginalName: "document.txt",
		MimeType:     "text/plain",
		Source:       bytes.NewReader(plaintext),
	})
	if err != nil {
		t.Fatalf("Upload() error = %v", err)
	}

	return service, env, objectStorage, fileID
}

// replaceStoredObject replaces an encrypted object in memory storage.
func replaceStoredObject(
	t *testing.T,
	objectStorage *memoryStorage,
	storageKey string,
	data []byte,
) {
	t.Helper()

	objectStorage.mu.Lock()
	defer objectStorage.mu.Unlock()

	objectStorage.objects[storageKey] = bytes.Clone(data)
}

func readStoredObject(
	t *testing.T,
	objectStorage *memoryStorage,
	storageKey string,
) []byte {
	t.Helper()

	objectStorage.mu.Lock()
	defer objectStorage.mu.Unlock()

	data, ok := objectStorage.objects[storageKey]
	if !ok {
		t.Fatal("encrypted object does not exist")
	}

	return bytes.Clone(data)
}

func TestService_DownloadSuccess(t *testing.T) {
	ctx := context.Background()
	plaintext := []byte("This is a test file for PES download.")

	service, _, _, fileID :=
		uploadDownloadFixture(t, plaintext)

	download, err := service.Download(ctx, "user-001", fileID)
	if err != nil {
		t.Fatalf("Download() error = %v", err)
	}

	if download == nil {
		t.Fatal("Download() returned nil result")
	}

	defer download.Content.Close()

	if download.Metadata.FileID != fileID {
		t.Errorf(
			"FileID = %q, want %q",
			download.Metadata.FileID,
			fileID,
		)
	}

	if download.Metadata.OriginalName != "document.txt" {
		t.Errorf(
			"OriginalName = %q, want %q",
			download.Metadata.OriginalName,
			"document.txt",
		)
	}

	if download.Metadata.MimeType.String != "text/plain" {
		t.Errorf(
			"MimeType = %q, want %q",
			download.Metadata.MimeType.String,
			"text/plain",
		)
	}

	got, err := io.ReadAll(download.Content)
	if err != nil {
		t.Fatalf("read downloaded content: %v", err)
	}

	if !bytes.Equal(got, plaintext) {
		t.Errorf(
			"downloaded content = %q, want %q",
			got,
			plaintext,
		)
	}
}

func TestService_DownloadOtherUserCannotAccess(t *testing.T) {
	service, _, _, fileID :=
		uploadDownloadFixture(t, []byte("private content"))

	_, err := service.Download(
		context.Background(),
		"another-user",
		fileID,
	)

	if !errors.Is(err, ErrFileNotFound) {
		t.Errorf(
			"Download() error = %v, want ErrFileNotFound",
			err,
		)
	}
}

func TestService_DownloadVaultLocked(t *testing.T) {
	service, _, _, fileID :=
		uploadDownloadFixture(t, []byte("private content"))

	service.vault.LockUser("user-001")

	_, err := service.Download(
		context.Background(),
		"user-001",
		fileID,
	)

	if !errors.Is(err, vault.ErrVaultLocked) {
		t.Errorf(
			"Download() error = %v, want vault.ErrVaultLocked",
			err,
		)
	}
}

func TestService_DownloadObjectNotFound(t *testing.T) {
	service, _, objectStorage, fileID :=
		uploadDownloadFixture(t, []byte("private content"))

	metadata, err := service.repo.GetByFileID(
		context.Background(),
		"user-001",
		fileID,
	)
	if err != nil {
		t.Fatalf("GetByFileID() error = %v", err)
	}

	if err := objectStorage.Delete(
		context.Background(),
		metadata.StorageKey,
	); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}

	_, err = service.Download(
		context.Background(),
		"user-001",
		fileID,
	)

	if !errors.Is(err, ErrDownloadFailed) {
		t.Errorf(
			"Download() error = %v, want ErrDownloadFailed",
			err,
		)
	}
}

func TestService_DownloadRejectsInvalidCiphertext(t *testing.T) {
	tests := []struct {
		name   string
		mutate func([]byte) []byte
	}{
		{
			name: "corrupted authentication tag",
			mutate: func(data []byte) []byte {
				result := bytes.Clone(data)
				result[len(result)-1] ^= 0xFF
				return result
			},
		},
		{
			name: "missing EOF record",
			mutate: func(data []byte) []byte {
				// An EOF record consists of a 9-byte header
				// and a 16-byte GCM authentication tag.
				return bytes.Clone(data[:len(data)-25])
			},
		},
		{
			name: "trailing data",
			mutate: func(data []byte) []byte {
				return append(
					bytes.Clone(data),
					[]byte("unexpected trailing data")...,
				)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			service, env, objectStorage, fileID :=
				uploadDownloadFixture(t, []byte("private content"))

			metadata, err := env.repo.GetByFileID(
				context.Background(),
				"user-001",
				fileID,
			)
			if err != nil {
				t.Fatalf("GetByFileID() error = %v", err)
			}

			ciphertext := readStoredObject(
				t,
				objectStorage,
				metadata.StorageKey,
			)

			if len(ciphertext) <= 25 {
				t.Fatal("encrypted object is unexpectedly short")
			}

			replaceStoredObject(
				t,
				objectStorage,
				metadata.StorageKey,
				tt.mutate(ciphertext),
			)

			download, err := service.Download(
				context.Background(),
				"user-001",
				fileID,
			)

			if !errors.Is(err, ErrDownloadFailed) {
				if download != nil {
					_ = download.Content.Close()
				}

				t.Errorf(
					"Download() error = %v, want ErrDownloadFailed",
					err,
				)
			}

			if download != nil {
				t.Error("Download() returned plaintext for invalid ciphertext")
				_ = download.Content.Close()
			}
		})
	}
}

func TestService_DownloadHeaderFileIDMismatch(t *testing.T) {
	service, env, _, fileID :=
		uploadDownloadFixture(t, []byte("private content"))

	// Change the database FileID while retaining the original encrypted object.
	// Download should reject the mismatch before attempting DEK unwrapping.
	newFileID := fileID + "-changed"

	_, err := env.db.Exec(
		"UPDATE files SET file_id = ? WHERE file_id = ?",
		newFileID,
		fileID,
	)
	if err != nil {
		t.Fatalf("update file ID: %v", err)
	}

	download, err := service.Download(
		context.Background(),
		"user-001",
		newFileID,
	)

	if !errors.Is(err, ErrDownloadFailed) {
		if download != nil {
			_ = download.Content.Close()
		}

		t.Errorf(
			"Download() error = %v, want ErrDownloadFailed",
			err,
		)
	}

	if download != nil {
		t.Error("Download() accepted a mismatched FileID")
		_ = download.Content.Close()
	}
}

func TestService_DownloadPlaintextSizeMismatch(t *testing.T) {
	service, env, _, fileID :=
		uploadDownloadFixture(t, []byte("private content"))

	// Alter the persisted plaintext size.
	_, err := env.db.Exec(
		"UPDATE files SET size_bytes = size_bytes + 1 WHERE file_id = ?",
		fileID,
	)
	if err != nil {
		t.Fatalf("update file size: %v", err)
	}

	download, err := service.Download(
		context.Background(),
		"user-001",
		fileID,
	)

	if !errors.Is(err, ErrDownloadFailed) {
		if download != nil {
			_ = download.Content.Close()
		}

		t.Errorf(
			"Download() error = %v, want ErrDownloadFailed",
			err,
		)
	}

	if download != nil {
		t.Error("Download() accepted mismatched plaintext size")
		_ = download.Content.Close()
	}
}

func TestService_DownloadRemovesTemporaryFileOnClose(t *testing.T) {
	service, _, _, fileID :=
		uploadDownloadFixture(t, []byte("temporary plaintext"))

	download, err := service.Download(
		context.Background(),
		"user-001",
		fileID,
	)
	if err != nil {
		t.Fatalf("Download() error = %v", err)
	}

	tempReader, ok := download.Content.(*temporaryFileReader)
	if !ok {
		t.Fatalf(
			"Content type = %T, want *temporaryFileReader",
			download.Content,
		)
	}

	tempPath := tempReader.path

	if _, err := os.Stat(tempPath); err != nil {
		t.Fatalf("temporary file should exist before Close(): %v", err)
	}

	if err := download.Content.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}

	if _, err := os.Stat(tempPath); !errors.Is(err, os.ErrNotExist) {
		t.Errorf(
			"temporary file still exists or unexpected stat error: %v",
			err,
		)
	}
}

func TestService_DownloadUserVaultIsolation(t *testing.T) {
	service, _, _, fileID :=
		uploadDownloadFixture(t, []byte("User A private content"))

	userBKey := bytes.Repeat([]byte{0x24}, 32)

	if err := service.vault.UnlockForUser("user-002", userBKey); err != nil {
		t.Fatalf("unlock User B Vault: %v", err)
	}

	// User B must not access User A's file.
	_, err := service.Download(
		context.Background(),
		"user-002",
		fileID,
	)

	if !errors.Is(err, ErrFileNotFound) {
		t.Fatalf("User B Download() error = %v, want ErrFileNotFound", err)
	}

	// Locking User A's Vault must not lock User B's Vault.
	service.vault.LockUser("user-001")

	if service.vault.IsUnlockedForUser("user-001") {
		t.Fatal("User A Vault should be locked")
	}

	if !service.vault.IsUnlockedForUser("user-002") {
		t.Fatal("User B Vault should remain unlocked")
	}

	// User A can no longer decrypt the file while their Vault is locked.
	_, err = service.Download(
		context.Background(),
		"user-001",
		fileID,
	)

	if !errors.Is(err, vault.ErrVaultLocked) {
		t.Fatalf("User A Download() error = %v, want vault.ErrVaultLocked", err)
	}
}
