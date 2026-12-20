package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"path"
	"strconv"
	"strings"

	"pes/backend/internal/file"
	"pes/backend/internal/middleware"
	"pes/backend/internal/vault"
)

const (
	MaxUploadSize int64 = 100 << 20 // 100 MiB
	maxMemory           = 10 << 20  // 10 MiB
)

type FileService interface {
	Upload(ctx context.Context, input file.UploadInput) (string, error)

	Download(
		ctx context.Context,
		userID string,
		fileID string,
	) (*file.DownloadedFile, error)

	Preview(
		ctx context.Context,
		userID string,
		fileID string,
	) (*file.PreviewFile, error)

	Delete(
		ctx context.Context,
		userID string,
		fileID string,
	) error
}

type FileHandler struct {
	service FileService
}

func NewFileHandler(service FileService) *FileHandler {
	return &FileHandler{service: service}
}

// RegisterRoutes registers file endpoints.
// Authentication and Vault middleware are applied in main.go.
func (h *FileHandler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/files", h.Upload)
	mux.HandleFunc("GET /api/files/{fileID}/download", h.Download)
	mux.HandleFunc("GET /api/files/{fileID}/preview", h.Preview)
	mux.HandleFunc("DELETE /api/files/{fileID}", h.Delete)
}

func (h *FileHandler) Upload(w http.ResponseWriter, r *http.Request) {
	user, ok := middleware.UserFromContext(r.Context())
	if !ok || user == nil {
		writeFileError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	if h.service == nil {
		writeFileError(w, http.StatusInternalServerError, "internal server error")
		return
	}

	// Limit the entire multipart request body.
	r.Body = http.MaxBytesReader(w, r.Body, MaxUploadSize)

	if err := r.ParseMultipartForm(maxMemory); err != nil {
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) {
			writeFileError(w, http.StatusRequestEntityTooLarge, "upload exceeds size limit")
			return
		}

		writeFileError(w, http.StatusBadRequest, "invalid multipart request")
		return
	}

	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}

	source, header, err := r.FormFile("file")
	if err != nil {
		writeFileError(w, http.StatusBadRequest, "file field is required")
		return
	}
	defer source.Close()

	// Extract a safe basename. Never use a client-supplied path.
	originalName := path.Base(
		strings.ReplaceAll(header.Filename, "\\", "/"),
	)

	originalName = strings.TrimSpace(originalName)

	if originalName == "" ||
		originalName == "." ||
		originalName == "/" ||
		strings.ContainsAny(originalName, "\x00\r\n") ||
		len(originalName) > 255 {
		writeFileError(w, http.StatusBadRequest, "invalid filename")
		return
	}

	// Detect MIME type from file content instead of trusting the client.
	var folderID *int64

	folderValue := strings.TrimSpace(r.FormValue("folder_id"))
	if folderValue != "" {
		id, err := strconv.ParseInt(folderValue, 10, 64)
		if err != nil || id <= 0 {
			writeFileError(w, http.StatusBadRequest, "invalid folder_id")
			return
		}
		folderID = &id
	}

	headerBytes := make([]byte, 512)
	n, readErr := io.ReadFull(source, headerBytes)

	if readErr != nil &&
		readErr != io.EOF &&
		readErr != io.ErrUnexpectedEOF {
		writeFileError(w, http.StatusBadRequest, "cannot read uploaded file")
		return
	}

	headerBytes = headerBytes[:n]
	contentType := http.DetectContentType(headerBytes)

	fileID, err := h.service.Upload(r.Context(), file.UploadInput{
		UserID:       user.ID,
		OriginalName: originalName,
		MimeType:     contentType,
		FolderID:     folderID,
		Source:       io.MultiReader(bytes.NewReader(headerBytes), source),
	})
	if err != nil {
		writeUploadError(w, err)
		return
	}

	writeFileJSON(w, http.StatusCreated, map[string]string{
		"file_id": fileID,
		"message": "file uploaded successfully",
	})
}

func (h *FileHandler) Download(w http.ResponseWriter, r *http.Request) {
	user, ok := middleware.UserFromContext(r.Context())
	if !ok || user == nil {
		writeFileError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	if h.service == nil {
		writeFileError(w, http.StatusInternalServerError, "internal server error")
		return
	}

	fileID := r.PathValue("fileID")
	if fileID == "" {
		writeFileError(w, http.StatusBadRequest, "file_id is required")
		return
	}

	downloaded, err := h.service.Download(r.Context(), user.ID, fileID)
	if err != nil {
		writeDownloadError(w, err)
		return
	}

	if downloaded == nil ||
		downloaded.Metadata == nil ||
		downloaded.Content == nil {
		if downloaded != nil && downloaded.Content != nil {
			_ = downloaded.Content.Close()
		}
		writeFileError(w, http.StatusInternalServerError, "invalid download result")
		return
	}

	defer downloaded.Content.Close()

	filename := mime.FormatMediaType("attachment", map[string]string{
		"filename": downloaded.Metadata.OriginalName,
	})

	w.Header().Set("Content-Disposition", filename)
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")

	if downloaded.Metadata.SizeBytes >= 0 {
		w.Header().Set("Content-Length", strconv.FormatInt(
			downloaded.Metadata.SizeBytes,
			10,
		))
	}

	w.WriteHeader(http.StatusOK)

	if _, err := io.Copy(w, downloaded.Content); err != nil {
		// Headers may already have been sent. Log this at the server level
		// if structured logging is added later.
		return
	}
}

func (h *FileHandler) Preview(w http.ResponseWriter, r *http.Request) {
	user, ok := middleware.UserFromContext(r.Context())
	if !ok || user == nil {
		writeFileError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	if h.service == nil {
		writeFileError(w, http.StatusInternalServerError, "internal server error")
		return
	}

	fileID := r.PathValue("fileID")
	if fileID == "" {
		writeFileError(w, http.StatusBadRequest, "file_id is required")
		return
	}

	preview, err := h.service.Preview(r.Context(), user.ID, fileID)
	if err != nil {
		writePreviewError(w, err)
		return
	}

	if preview == nil ||
		preview.Metadata == nil ||
		preview.Content == nil {
		if preview != nil {
			_ = preview.Close()
		}
		writeFileError(w, http.StatusInternalServerError, "invalid preview result")
		return
	}

	defer preview.Close()

	filename := mime.FormatMediaType("inline", map[string]string{
		"filename": preview.Metadata.OriginalName,
	})

	w.Header().Set("Content-Disposition", filename)
	w.Header().Set("Content-Type", preview.ContentType)
	w.Header().Set("Content-Length", strconv.FormatInt(preview.Size, 10))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")

	w.WriteHeader(http.StatusOK)

	if _, err := io.Copy(w, preview.Content); err != nil {
		return
	}
}

func (h *FileHandler) Delete(w http.ResponseWriter, r *http.Request) {
	user, ok := middleware.UserFromContext(r.Context())
	if !ok || user == nil {
		writeFileError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	if h.service == nil {
		writeFileError(w, http.StatusInternalServerError, "internal server error")
		return
	}

	fileID := r.PathValue("fileID")
	if fileID == "" {
		writeFileError(w, http.StatusBadRequest, "file_id is required")
		return
	}

	if err := h.service.Delete(r.Context(), user.ID, fileID); err != nil {
		writeDeleteError(w, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// Error mapping

func writeUploadError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, file.ErrInvalidUpload):
		writeFileError(w, http.StatusBadRequest, "invalid upload")
	case errors.Is(err, vault.ErrVaultLocked):
		writeFileError(w, http.StatusLocked, "vault is locked")
	default:
		writeFileError(w, http.StatusInternalServerError, "upload failed")
	}
}

func writeDownloadError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, file.ErrFileNotFound):
		writeFileError(w, http.StatusNotFound, "file not found")
	case errors.Is(err, file.ErrInvalidDownload):
		writeFileError(w, http.StatusBadRequest, "invalid download")
	case errors.Is(err, vault.ErrVaultLocked):
		writeFileError(w, http.StatusLocked, "vault is locked")
	default:
		writeFileError(w, http.StatusInternalServerError, "download failed")
	}
}

func writePreviewError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, file.ErrFileNotFound):
		writeFileError(w, http.StatusNotFound, "file not found")
	case errors.Is(err, file.ErrUnsupportedPreview):
		writeFileError(w, http.StatusUnsupportedMediaType, "unsupported preview format")
	case errors.Is(err, file.ErrPreviewTooLarge):
		writeFileError(w, http.StatusRequestEntityTooLarge, "file exceeds preview size limit")
	case errors.Is(err, file.ErrInvalidPreview):
		writeFileError(w, http.StatusUnprocessableEntity, "invalid preview content")
	case errors.Is(err, vault.ErrVaultLocked):
		writeFileError(w, http.StatusLocked, "vault is locked")
	default:
		writeFileError(w, http.StatusInternalServerError, "preview failed")
	}
}

func writeDeleteError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, file.ErrFileNotFound):
		writeFileError(w, http.StatusNotFound, "file not found")
	case errors.Is(err, file.ErrInvalidDelete):
		writeFileError(w, http.StatusBadRequest, "invalid delete")
	default:
		writeFileError(w, http.StatusInternalServerError, "delete failed")
	}
}

func writeFileError(w http.ResponseWriter, status int, message string) {
	writeFileJSON(w, status, map[string]string{
		"error": message,
	})
}

func writeFileJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)

	if err := json.NewEncoder(w).Encode(value); err != nil {
		// The response may already be committed.
		_ = fmt.Errorf("encode JSON response: %w", err)
	}
}
