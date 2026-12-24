package file

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"

	pescrypto "pes/backend/internal/crypto"
	"pes/backend/internal/storage"
	"pes/backend/internal/vault"

	"github.com/google/uuid"
)

var (
	ErrInvalidUpload   = errors.New("invalid upload")
	ErrUploadFailed    = errors.New("file upload failed")
	ErrInvalidDownload = errors.New("invalid download")
	ErrDownloadFailed  = errors.New("file download failed")
	ErrInvalidDelete   = errors.New("invalid delete")
	ErrDeleteFailed    = errors.New("file deletion failed")
)

type Service struct {
	repo    *Repository
	storage storage.ObjectStorage
	vault   *vault.Manager
}

func NewService(
	repo *Repository,
	objectStorage storage.ObjectStorage,
	vaultManager *vault.Manager,
) *Service {
	return &Service{
		repo:    repo,
		storage: objectStorage,
		vault:   vaultManager,
	}
}

type UploadInput struct {
	UserID       string
	OriginalName string
	MimeType     string
	FolderID     *int64
	Source       io.Reader
}

// Upload encrypts a file, stores its ciphertext, and persists its metadata.
//
// Only encrypted data is written to the temporary file and object storage.
// The caller retains ownership of Source.
func (s *Service) Upload(
	ctx context.Context,
	input UploadInput,
) (string, error) {
	if s.repo == nil || s.storage == nil || s.vault == nil {
		return "", fmt.Errorf("%w: service dependencies are required", ErrInvalidUpload)
	}

	if input.UserID == "" ||
		input.OriginalName == "" ||
		input.Source == nil {
		return "", ErrInvalidUpload
	}

	if err := ctx.Err(); err != nil {
		return "", err
	}

	// Validate folder ownership before accessing the user's Vault.
	if input.FolderID != nil {
		if err := s.repo.ValidateFolderOwnership(
			ctx,
			input.UserID,
			*input.FolderID,
		); err != nil {
			return "", fmt.Errorf("validate folder: %w", err)
		}
	}

	// Get a temporary copy of the user's Master Key.
	masterKey, err := s.vault.MasterKeyForUser(input.UserID)
	if err != nil {
		return "", fmt.Errorf("get Master Key: %w", err)
	}
	defer clearBytes(masterKey)

	// Generate an independent File ID and DEK for this file.
	fileID := uuid.NewString()

	dek, err := pescrypto.GenerateDEK()
	if err != nil {
		return "", fmt.Errorf("generate DEK: %w", err)
	}
	defer clearBytes(dek)

	// Wrap the DEK with the Master Key.
	wrappedDEK, dekNonce, err := pescrypto.WrapDEK(
		dek,
		masterKey,
		fileID,
		pescrypto.CurrentFormatVersion,
	)
	if err != nil {
		return "", fmt.Errorf("wrap DEK: %w", err)
	}
	defer clearBytes(wrappedDEK)

	// Create a temporary file containing ciphertext only.
	tempFile, err := os.CreateTemp("", "pes-encrypted-upload-*")
	if err != nil {
		return "", fmt.Errorf("create encrypted temporary file: %w", err)
	}

	tempPath := tempFile.Name()
	defer os.Remove(tempPath)

	// Count plaintext bytes while streaming them into the encryptor.
	counter := &countingWriter{}
	plaintextReader := io.TeeReader(input.Source, counter)

	if err := pescrypto.EncryptFile(
		plaintextReader,
		tempFile,
		fileID,
		dek,
	); err != nil {
		_ = tempFile.Close()
		return "", fmt.Errorf("%w: encrypt file: %w", ErrUploadFailed, err)
	}

	if err := tempFile.Sync(); err != nil {
		_ = tempFile.Close()
		return "", fmt.Errorf("sync encrypted temporary file: %w", err)
	}

	if _, err := tempFile.Seek(0, io.SeekStart); err != nil {
		_ = tempFile.Close()
		return "", fmt.Errorf("rewind encrypted temporary file: %w", err)
	}

	// Store ciphertext in object storage.
	storageKey, _, err := s.storage.Put(ctx, tempFile)
	closeErr := tempFile.Close()

	if err != nil {
		return "", fmt.Errorf("%w: store encrypted object: %w", ErrUploadFailed, err)
	}

	if closeErr != nil {
		_ = s.storage.Delete(context.WithoutCancel(ctx), storageKey)
		return "", fmt.Errorf("close encrypted temporary file: %w", closeErr)
	}

	// Persist metadata only after the encrypted object is stored.
	createInput := CreateInput{
		FileID:         fileID,
		UserID:         input.UserID,
		OriginalName:   input.OriginalName,
		StorageKey:     storageKey,
		MimeType:       input.MimeType,
		SizeBytes:      counter.count,
		FolderID:       input.FolderID,
		WrappedDEK:     wrappedDEK,
		DEKNonce:       dekNonce,
		FormatVersion:  pescrypto.CurrentFormatVersion,
		DEKWrapVersion: pescrypto.DEKWrapVersion,
	}

	if err := s.repo.Create(ctx, createInput); err != nil {
		// Avoid leaving an orphaned encrypted object.
		cleanupErr := s.storage.Delete(
			context.WithoutCancel(ctx),
			storageKey,
		)

		if cleanupErr != nil {
			return "", fmt.Errorf(
				"save file metadata: %w; cleanup encrypted object: %v",
				err,
				cleanupErr,
			)
		}

		return "", fmt.Errorf("save file metadata: %w", err)
	}

	return fileID, nil
}

type countingWriter struct {
	count int64
}

func (w *countingWriter) Write(p []byte) (int, error) {
	if int64(len(p)) > int64(^uint64(0)>>1)-w.count {
		return 0, errors.New("file size exceeds int64 limit")
	}

	w.count += int64(len(p))
	return len(p), nil
}

func clearBytes(data []byte) {
	for i := range data {
		data[i] = 0
	}
}

// DownloadedFile contains authenticated plaintext and its metadata.
// The caller must close Content to remove the temporary plaintext file.
type DownloadedFile struct {
	Metadata *File
	Content  io.ReadCloser
}

// Download retrieves and decrypts a file belonging to the specified user.
//
// Plaintext is written to a temporary file and is not exposed to the caller
// until the entire encrypted object has been authenticated successfully.
func (s *Service) Download(
	ctx context.Context,
	userID string,
	fileID string,
) (*DownloadedFile, error) {
	if s.repo == nil || s.storage == nil || s.vault == nil {
		return nil, fmt.Errorf(
			"%w: service dependencies are required",
			ErrInvalidDownload,
		)
	}

	if userID == "" || fileID == "" {
		return nil, ErrInvalidDownload
	}

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	// Retrieve metadata with user ownership enforcement.
	metadata, err := s.repo.GetByFileID(ctx, userID, fileID)
	if err != nil {
		return nil, fmt.Errorf("get file metadata: %w", err)
	}

	// Retrieve the encrypted object.
	encryptedReader, err := s.storage.Open(ctx, metadata.StorageKey)
	if err != nil {
		return nil, fmt.Errorf(
			"%w: open encrypted object: %w",
			ErrDownloadFailed,
			err,
		)
	}

	// Parse the header before decryption.
	header, headerBytes, err := pescrypto.ParseFileHeader(encryptedReader)
	if err != nil {
		_ = encryptedReader.Close()
		return nil, fmt.Errorf(
			"%w: parse file header: %w",
			ErrDownloadFailed,
			err,
		)
	}

	// Ensure the encrypted object belongs to the requested file.
	if header.FileID != metadata.FileID {
		_ = encryptedReader.Close()
		return nil, fmt.Errorf(
			"%w: encrypted File ID does not match metadata",
			ErrDownloadFailed,
		)
	}

	if header.Version != metadata.FormatVersion {
		_ = encryptedReader.Close()
		return nil, fmt.Errorf(
			"%w: encryption format version mismatch",
			ErrDownloadFailed,
		)
	}

	// Retrieve a temporary copy of the user's Master Key.
	masterKey, err := s.vault.MasterKeyForUser(userID)
	if err != nil {
		_ = encryptedReader.Close()
		return nil, fmt.Errorf("get Master Key: %w", err)
	}
	defer clearBytes(masterKey)

	// Unwrap the file-specific DEK.
	dek, err := pescrypto.UnwrapDEK(
		metadata.WrappedDEK,
		metadata.DEKNonce,
		masterKey,
		metadata.FileID,
		metadata.FormatVersion,
		metadata.DEKWrapVersion,
	)
	if err != nil {
		_ = encryptedReader.Close()
		return nil, fmt.Errorf(
			"%w: unwrap DEK: %w",
			ErrDownloadFailed,
			err,
		)
	}
	defer clearBytes(dek)

	// Create a temporary file for plaintext.
	tempFile, err := os.CreateTemp("", "pes-decrypted-download-*")
	if err != nil {
		_ = encryptedReader.Close()
		return nil, fmt.Errorf("create temporary file: %w", err)
	}

	tempPath := tempFile.Name()

	cleanup := func() {
		_ = tempFile.Close()
		_ = os.Remove(tempPath)
	}

	// Restore the parsed header because DecryptFile expects the full
	// encrypted container starting from its first byte.
	fullReader := io.MultiReader(
		bytes.NewReader(headerBytes),
		contextReader{ctx: ctx, r: encryptedReader},
	)

	// DecryptFile authenticates every record, EOF and trailing data.
	if err := pescrypto.DecryptFile(
		fullReader,
		tempFile,
		dek,
	); err != nil {
		_ = encryptedReader.Close()
		cleanup()

		return nil, fmt.Errorf(
			"%w: decrypt encrypted object: %w",
			ErrDownloadFailed,
			err,
		)
	}

	if err := encryptedReader.Close(); err != nil {
		cleanup()
		return nil, fmt.Errorf(
			"%w: close encrypted object: %w",
			ErrDownloadFailed,
			err,
		)
	}

	if err := ctx.Err(); err != nil {
		cleanup()
		return nil, err
	}

	// Verify the decrypted size against persisted metadata.
	info, err := tempFile.Stat()
	if err != nil {
		cleanup()
		return nil, fmt.Errorf("stat decrypted file: %w", err)
	}

	if info.Size() != metadata.SizeBytes {
		cleanup()
		return nil, fmt.Errorf(
			"%w: plaintext size mismatch",
			ErrDownloadFailed,
		)
	}

	if err := tempFile.Sync(); err != nil {
		cleanup()
		return nil, fmt.Errorf("sync decrypted file: %w", err)
	}

	if _, err := tempFile.Seek(0, io.SeekStart); err != nil {
		cleanup()
		return nil, fmt.Errorf("rewind decrypted file: %w", err)
	}

	return &DownloadedFile{
		Metadata: metadata,
		Content: &temporaryFileReader{
			File: tempFile,
			path: tempPath,
		},
	}, nil
}

// contextReader checks cancellation between reads.
type contextReader struct {
	ctx context.Context
	r   io.Reader
}

func (r contextReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}

	return r.r.Read(p)
}

// temporaryFileReader removes the plaintext temporary file when closed.
type temporaryFileReader struct {
	*os.File
	path string
}

func (r *temporaryFileReader) Close() error {
	closeErr := r.File.Close()
	removeErr := os.Remove(r.path)

	if closeErr != nil {
		return closeErr
	}

	if removeErr != nil && !errors.Is(removeErr, os.ErrNotExist) {
		return removeErr
	}

	return nil
}

func (s *Service) Delete(
	ctx context.Context,
	userID string,
	fileID string,
) error {
	if s == nil || s.repo == nil || s.storage == nil {
		return fmt.Errorf("%w: dependencies required", ErrInvalidDelete)
	}

	if userID == "" || fileID == "" {
		return ErrInvalidDelete
	}

	if err := ctx.Err(); err != nil {
		return err
	}

	// 1. Retrieve metadata and verify file ownership.
	metadata, err := s.repo.GetByFileID(ctx, userID, fileID)
	if err != nil {
		return fmt.Errorf("get file metadata: %w", err)
	}

	// 2. Delete encrypted object.
	err = s.storage.Delete(ctx, metadata.StorageKey)
	if err != nil && !errors.Is(err, storage.ErrObjectNotFound) {
		return fmt.Errorf(
			"%w: delete encrypted object: %w",
			ErrDeleteFailed,
			err,
		)
	}

	// 3. Delete database metadata.
	// If this fails, metadata remains so the operation can be retried.
	if err := s.repo.DeleteByFileID(ctx, userID, fileID); err != nil {
		return fmt.Errorf(
			"%w: delete file metadata: %w",
			ErrDeleteFailed,
			err,
		)
	}

	return nil
}
