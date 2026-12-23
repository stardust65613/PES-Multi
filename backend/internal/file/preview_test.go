package file

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"testing"
)

func uploadPreviewFixture(
	t *testing.T,
	service *Service,
	filename string,
	content []byte,
) string {
	t.Helper()

	fileID, err := service.Upload(context.Background(), UploadInput{
		UserID:       "user-001",
		OriginalName: filename,
		MimeType:     "application/octet-stream",
		Source:       bytes.NewReader(content),
	})
	if err != nil {
		t.Fatalf("Upload() error: %v", err)
	}

	return fileID
}

func TestService_PreviewSupportedFormats(t *testing.T) {
	tests := []struct {
		name        string
		filename    string
		content     []byte
		wantType    PreviewType
		wantContent string
	}{
		{
			name:        "JPEG",
			filename:    "photo.jpg",
			content:     []byte{0xFF, 0xD8, 0xFF, 0xE0},
			wantType:    PreviewImage,
			wantContent: "image/jpeg",
		},
		{
			name:        "PNG",
			filename:    "photo.png",
			content:     []byte("\x89PNG\r\n\x1a\n"),
			wantType:    PreviewImage,
			wantContent: "image/png",
		},
		{
			name:        "WebP",
			filename:    "photo.webp",
			content:     []byte("RIFF\x00\x00\x00\x00WEBP"),
			wantType:    PreviewImage,
			wantContent: "image/webp",
		},
		{
			name:        "PDF",
			filename:    "document.pdf",
			content:     []byte("%PDF-1.7\n"),
			wantType:    PreviewPDF,
			wantContent: "application/pdf",
		},
		{
			name:        "Text",
			filename:    "document.txt",
			content:     []byte("Hello, xin chào!"),
			wantType:    PreviewText,
			wantContent: "text/plain; charset=utf-8",
		},
		{
			name:        "Markdown",
			filename:    "document.md",
			content:     []byte("# Hello\n\nMarkdown content."),
			wantType:    PreviewMarkdown,
			wantContent: "text/markdown; charset=utf-8",
		},
		{
			name:        "MP4",
			filename:    "video.mp4",
			content:     []byte{0, 0, 0, 24, 'f', 't', 'y', 'p', 'i', 's', 'o', 'm'},
			wantType:    PreviewVideo,
			wantContent: "video/mp4",
		},
		{
			name:        "WebM",
			filename:    "video.webm",
			content:     []byte{0x1A, 0x45, 0xDF, 0xA3, 0x93},
			wantType:    PreviewVideo,
			wantContent: "video/webm",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			service, _, _, _ := newUploadTestService(t, true)

			fileID := uploadPreviewFixture(
				t,
				service,
				tt.filename,
				tt.content,
			)

			preview, err := service.Preview(
				context.Background(),
				"user-001",
				fileID,
			)
			if err != nil {
				t.Fatalf("Preview() error: %v", err)
			}
			defer preview.Close()

			if preview.Type != tt.wantType {
				t.Errorf(
					"Type = %q, want %q",
					preview.Type,
					tt.wantType,
				)
			}

			if preview.ContentType != tt.wantContent {
				t.Errorf(
					"ContentType = %q, want %q",
					preview.ContentType,
					tt.wantContent,
				)
			}

			if preview.Size != int64(len(tt.content)) {
				t.Errorf(
					"Size = %d, want %d",
					preview.Size,
					len(tt.content),
				)
			}

			got, err := io.ReadAll(preview.Content)
			if err != nil {
				t.Fatalf("Read preview content: %v", err)
			}

			if !bytes.Equal(got, tt.content) {
				t.Error("preview content does not match original content")
			}
		})
	}
}

func TestService_PreviewUnsupportedFormat(t *testing.T) {
	service, _, _, _ := newUploadTestService(t, true)

	fileID := uploadPreviewFixture(
		t,
		service,
		"program.exe",
		[]byte("unsupported content"),
	)

	preview, err := service.Preview(
		context.Background(),
		"user-001",
		fileID,
	)

	if preview != nil {
		preview.Close()
		t.Fatal("expected nil preview for unsupported format")
	}

	if !errors.Is(err, ErrUnsupportedPreview) {
		t.Fatalf(
			"expected ErrUnsupportedPreview, got %v",
			err,
		)
	}
}

func TestService_PreviewInvalidUTF8(t *testing.T) {
	service, _, _, _ := newUploadTestService(t, true)

	fileID := uploadPreviewFixture(
		t,
		service,
		"invalid.txt",
		[]byte{0xFF, 0xFE, 0xFD},
	)

	preview, err := service.Preview(
		context.Background(),
		"user-001",
		fileID,
	)

	if preview != nil {
		preview.Close()
		t.Fatal("expected nil preview for invalid UTF-8")
	}

	if !errors.Is(err, ErrInvalidPreview) {
		t.Fatalf(
			"expected ErrInvalidPreview, got %v",
			err,
		)
	}
}

func TestService_PreviewRejectsOversizedFiles(t *testing.T) {
	tests := []struct {
		name     string
		filename string
		limit    int64
	}{
		{
			name:     "document exceeds 100 MiB",
			filename: "document.txt",
			limit:    MaxDocumentPreviewSize,
		},
		{
			name:     "video exceeds 1 GiB",
			filename: "video.mp4",
			limit:    MaxVideoPreviewSize,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			service, env, _, _ := newUploadTestService(t, true)

			fileID := uploadPreviewFixture(
				t,
				service,
				tt.filename,
				[]byte("small content"),
			)

			// Simulate oversized metadata without creating a huge file.
			_, err := env.db.Exec(
				"UPDATE files SET size_bytes = ? WHERE file_id = ?",
				tt.limit+1,
				fileID,
			)
			if err != nil {
				t.Fatalf("update file size: %v", err)
			}

			preview, err := service.Preview(
				context.Background(),
				"user-001",
				fileID,
			)

			if preview != nil {
				preview.Close()
				t.Fatal("expected nil preview for oversized file")
			}

			if !errors.Is(err, ErrPreviewTooLarge) {
				t.Fatalf(
					"expected ErrPreviewTooLarge, got %v",
					err,
				)
			}
		})
	}
}

func TestService_PreviewOtherUserCannotAccess(t *testing.T) {
	service, _, _, _ := newUploadTestService(t, true)

	fileID := uploadPreviewFixture(
		t,
		service,
		"document.txt",
		[]byte("private content"),
	)

	preview, err := service.Preview(
		context.Background(),
		"user-002",
		fileID,
	)

	if preview != nil {
		preview.Close()
		t.Fatal("expected nil preview for unauthorized user")
	}

	if !errors.Is(err, ErrFileNotFound) {
		t.Fatalf(
			"expected ErrFileNotFound, got %v",
			err,
		)
	}
}

func TestService_PreviewVaultLocked(t *testing.T) {
	service, _, _, _ := newUploadTestService(t, true)

	fileID := uploadPreviewFixture(
		t,
		service,
		"document.txt",
		[]byte("private content"),
	)

	service.vault.LockUser("user-001")

	preview, err := service.Preview(
		context.Background(),
		"user-001",
		fileID,
	)

	if preview != nil {
		preview.Close()
		t.Fatal("expected nil preview when vault is locked")
	}

	if err == nil {
		t.Fatal("expected error when vault is locked")
	}
}

func TestService_PreviewRejectsCorruptedCiphertext(t *testing.T) {
	service, _, objectStorage, _ := newUploadTestService(t, true)

	fileID := uploadPreviewFixture(
		t,
		service,
		"document.txt",
		[]byte("private content"),
	)

	metadata, err := service.repo.GetByFileID(
		context.Background(),
		"user-001",
		fileID,
	)
	if err != nil {
		t.Fatalf("GetByFileID() error: %v", err)
	}

	// Corrupt the final byte of the encrypted object.
	objectStorage.mu.Lock()

	object, exists := objectStorage.objects[metadata.StorageKey]
	if !exists {
		objectStorage.mu.Unlock()
		t.Fatal("encrypted object not found")
	}

	if len(object) == 0 {
		objectStorage.mu.Unlock()
		t.Fatal("encrypted object is empty")
	}

	object[len(object)-1] ^= 0xFF
	objectStorage.objects[metadata.StorageKey] = object

	objectStorage.mu.Unlock()

	preview, err := service.Preview(
		context.Background(),
		"user-001",
		fileID,
	)

	if preview != nil {
		preview.Close()
		t.Fatal("expected nil preview for corrupted ciphertext")
	}

	if err == nil {
		t.Fatal("expected error for corrupted ciphertext")
	}
}

func TestService_PreviewRemovesTemporaryFileOnClose(t *testing.T) {
	service, _, _, _ := newUploadTestService(t, true)

	fileID := uploadPreviewFixture(
		t,
		service,
		"document.txt",
		[]byte("temporary preview content"),
	)

	preview, err := service.Preview(
		context.Background(),
		"user-001",
		fileID,
	)
	if err != nil {
		t.Fatalf("Preview() error: %v", err)
	}

	tempReader, ok := preview.Content.(*temporaryFileReader)
	if !ok {
		preview.Close()
		t.Fatal("preview content is not a temporaryFileReader")
	}

	tempPath := tempReader.path

	if _, err := os.Stat(tempPath); err != nil {
		preview.Close()
		t.Fatalf("temporary file should exist before Close(): %v", err)
	}

	if err := preview.Close(); err != nil {
		t.Fatalf("PreviewFile.Close() error: %v", err)
	}

	if _, err := os.Stat(tempPath); !os.IsNotExist(err) {
		t.Errorf(
			"expected temporary file to be removed, stat error: %v",
			err,
		)
	}
}
