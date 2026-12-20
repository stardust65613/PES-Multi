package file

import (
	"bufio"
	"context"
	"errors"
	"io"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

var (
	ErrUnsupportedPreview = errors.New("unsupported preview format")
	ErrPreviewTooLarge    = errors.New("file exceeds preview size limit")
	ErrInvalidPreview     = errors.New("invalid preview content")
)

const (
	MaxDocumentPreviewSize int64 = 100 << 20 // 100 MiB
	MaxVideoPreviewSize    int64 = 1 << 30   // 1 GiB
)

type PreviewType string

const (
	PreviewImage    PreviewType = "image"
	PreviewPDF      PreviewType = "pdf"
	PreviewText     PreviewType = "text"
	PreviewMarkdown PreviewType = "markdown"
	PreviewVideo    PreviewType = "video"
)

type PreviewFile struct {
	Metadata    *File
	Content     io.ReadSeekCloser
	ContentType string
	Type        PreviewType
	Size        int64
}

func (p *PreviewFile) Close() error {
	if p == nil || p.Content == nil {
		return nil
	}

	return p.Content.Close()
}

func (s *Service) Preview(
	ctx context.Context,
	userID string,
	fileID string,
) (*PreviewFile, error) {
	if s == nil || s.repo == nil || s.storage == nil || s.vault == nil {
		return nil, ErrInvalidPreview
	}

	if userID == "" || fileID == "" {
		return nil, ErrInvalidPreview
	}

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	// Retrieve metadata and enforce ownership.
	metadata, err := s.repo.GetByFileID(ctx, userID, fileID)
	if err != nil {
		return nil, err
	}

	if metadata == nil || metadata.SizeBytes < 0 {
		return nil, ErrInvalidPreview
	}

	if metadata.SizeBytes > MaxVideoPreviewSize {
		return nil, ErrPreviewTooLarge
	}

	// Early size check for non-video extensions.
	ext := strings.ToLower(filepath.Ext(metadata.OriginalName))
	if metadata.SizeBytes > MaxDocumentPreviewSize &&
		ext != ".mp4" && ext != ".webm" {
		return nil, ErrPreviewTooLarge
	}

	// Download decrypts and authenticates the entire encrypted object.
	downloaded, err := s.Download(ctx, userID, fileID)
	if err != nil {
		return nil, err
	}

	if downloaded == nil ||
		downloaded.Metadata == nil ||
		downloaded.Content == nil {
		if downloaded != nil && downloaded.Content != nil {
			_ = downloaded.Content.Close()
		}
		return nil, ErrInvalidPreview
	}

	content, ok := downloaded.Content.(io.ReadSeekCloser)
	if !ok {
		_ = downloaded.Content.Close()
		return nil, ErrInvalidPreview
	}

	fail := func(err error) (*PreviewFile, error) {
		_ = content.Close()
		return nil, err
	}

	if err := ctx.Err(); err != nil {
		return fail(err)
	}

	previewType, contentType, err := detectPreviewType(
		content,
		downloaded.Metadata.OriginalName,
	)
	if err != nil {
		return fail(err)
	}

	size := downloaded.Metadata.SizeBytes

	maxSize := MaxDocumentPreviewSize
	if previewType == PreviewVideo {
		maxSize = MaxVideoPreviewSize
	}

	if size > maxSize {
		return fail(ErrPreviewTooLarge)
	}

	if err := ctx.Err(); err != nil {
		return fail(err)
	}

	return &PreviewFile{
		Metadata:    downloaded.Metadata,
		Content:     content,
		ContentType: contentType,
		Type:        previewType,
		Size:        size,
	}, nil
}

func detectPreviewType(
	content io.ReadSeekCloser,
	filename string,
) (PreviewType, string, error) {
	if _, err := content.Seek(0, io.SeekStart); err != nil {
		return "", "", err
	}

	header := make([]byte, 512)
	n, err := io.ReadFull(content, header)

	if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
		return "", "", err
	}

	header = header[:n]

	if _, err := content.Seek(0, io.SeekStart); err != nil {
		return "", "", err
	}

	// JPEG
	if len(header) >= 3 &&
		header[0] == 0xFF &&
		header[1] == 0xD8 &&
		header[2] == 0xFF {
		return PreviewImage, "image/jpeg", nil
	}

	// PNG
	if len(header) >= 8 &&
		string(header[:8]) == "\x89PNG\r\n\x1a\n" {
		return PreviewImage, "image/png", nil
	}

	// WebP
	if len(header) >= 12 &&
		string(header[:4]) == "RIFF" &&
		string(header[8:12]) == "WEBP" {
		return PreviewImage, "image/webp", nil
	}

	// PDF
	if len(header) >= 5 &&
		string(header[:5]) == "%PDF-" {
		return PreviewPDF, "application/pdf", nil
	}

	// MP4
	if len(header) >= 8 &&
		string(header[4:8]) == "ftyp" {
		return PreviewVideo, "video/mp4", nil
	}

	// WebM
	if len(header) >= 4 &&
		string(header[:4]) == "\x1A\x45\xDF\xA3" {
		return PreviewVideo, "video/webm", nil
	}

	// TXT and Markdown
	ext := strings.ToLower(filepath.Ext(filename))

	var previewType PreviewType
	var contentType string

	switch ext {
	case ".txt":
		previewType = PreviewText
		contentType = "text/plain; charset=utf-8"

	case ".md", ".markdown":
		previewType = PreviewMarkdown
		contentType = "text/markdown; charset=utf-8"

	default:
		return "", "", ErrUnsupportedPreview
	}

	if err := validateUTF8Text(content); err != nil {
		return "", "", err
	}

	return previewType, contentType, nil
}

// Validate the entire text file without loading it into memory.
func validateUTF8Text(content io.ReadSeeker) error {
	if _, err := content.Seek(0, io.SeekStart); err != nil {
		return err
	}

	reader := bufio.NewReader(content)

	for {
		r, size, err := reader.ReadRune()

		if err == io.EOF {
			break
		}

		if err != nil {
			return err
		}

		// RuneError with size 1 indicates invalid UTF-8.
		// A valid U+FFFD character occupies 3 bytes.
		if (r == utf8.RuneError && size == 1) || r == 0 {
			return ErrInvalidPreview
		}
	}

	_, err := content.Seek(0, io.SeekStart)
	return err
}
