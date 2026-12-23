package handler

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"

	"pes/backend/internal/file"
	"pes/backend/internal/middleware"
)

type ManagementService interface {
	GetMetadata(ctx context.Context, userID, fileID string) (*file.FileMetadata, error)
	ListMetadata(ctx context.Context, userID string) ([]file.FileMetadata, error)
	UpdateFile(ctx context.Context, input file.UpdateFileInput) (*file.FileMetadata, error)

	CreateFolder(ctx context.Context, input file.CreateFolderInput) (*file.Folder, error)
	ListFolders(ctx context.Context, userID string) ([]file.Folder, error)
	GetFolder(ctx context.Context, userID string, folderID int64) (*file.Folder, error)
	UpdateFolder(ctx context.Context, input file.UpdateFolderInput) (*file.Folder, error)
	DeleteFolder(ctx context.Context, userID string, folderID int64) error
}

type ManagementHandler struct {
	service ManagementService
}

func NewManagementHandler(service ManagementService) *ManagementHandler {
	return &ManagementHandler{service: service}
}

type folderResponse struct {
	ID             int64  `json:"id"`
	Name           string `json:"name"`
	ParentFolderID *int64 `json:"parent_folder_id"`
	CreatedAt      string `json:"created_at"`
}

func toFolderResponse(folder *file.Folder) folderResponse {
	result := folderResponse{
		ID:        folder.ID,
		Name:      folder.Name,
		CreatedAt: folder.CreatedAt,
	}

	if folder.ParentFolderID.Valid {
		id := folder.ParentFolderID.Int64
		result.ParentFolderID = &id
	}

	return result
}

func decodeManagementJSON(
	w http.ResponseWriter,
	r *http.Request,
	dst any,
) error {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(dst); err != nil {
		return err
	}

	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		return errors.New("request must contain one JSON object")
	}

	return nil
}

func (h *ManagementHandler) ListFiles(w http.ResponseWriter, r *http.Request) {
	user, ok := middleware.UserFromContext(r.Context())
	if !ok || user == nil {
		writeFileError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	result, err := h.service.ListMetadata(r.Context(), user.ID)
	if err != nil {
		writeFileError(w, http.StatusInternalServerError, "cannot list files")
		return
	}

	writeFileJSON(w, http.StatusOK, result)
}

func (h *ManagementHandler) GetFileMetadata(w http.ResponseWriter, r *http.Request) {
	user, ok := middleware.UserFromContext(r.Context())
	if !ok || user == nil {
		writeFileError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	fileID := r.PathValue("fileID")
	if fileID == "" {
		writeFileError(w, http.StatusBadRequest, "file_id is required")
		return
	}

	result, err := h.service.GetMetadata(r.Context(), user.ID, fileID)
	switch {
	case errors.Is(err, file.ErrFileNotFound):
		writeFileError(w, http.StatusNotFound, "file not found")
	case err != nil:
		writeFileError(w, http.StatusInternalServerError, "cannot get file metadata")
	default:
		writeFileJSON(w, http.StatusOK, result)
	}
}

func (h *ManagementHandler) UpdateFile(w http.ResponseWriter, r *http.Request) {
	user, ok := middleware.UserFromContext(r.Context())
	if !ok || user == nil {
		writeFileError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	fileID := r.PathValue("fileID")
	if fileID == "" {
		writeFileError(w, http.StatusBadRequest, "file_id is required")
		return
	}

	var body struct {
		Name     *string         `json:"name"`
		FolderID json.RawMessage `json:"folder_id"`
	}

	if err := decodeManagementJSON(w, r, &body); err != nil {
		writeFileError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}

	input := file.UpdateFileInput{
		UserID:    user.ID,
		FileID:    fileID,
		Name:      body.Name,
		SetFolder: body.FolderID != nil,
	}

	if input.Name == nil && !input.SetFolder {
		writeFileError(w, http.StatusBadRequest, "invalid file metadata")
		return
	}

	if input.SetFolder && string(body.FolderID) != "null" {
		var folderID int64
		if err := json.Unmarshal(body.FolderID, &folderID); err != nil || folderID <= 0 {
			writeFileError(w, http.StatusBadRequest, "invalid folder_id")
			return
		}
		input.FolderID = &folderID
	}

	result, err := h.service.UpdateFile(r.Context(), input)
	switch {
	case errors.Is(err, file.ErrInvalidFileMetadata):
		writeFileError(w, http.StatusBadRequest, "invalid file metadata")
	case errors.Is(err, file.ErrFileNotFound):
		writeFileError(w, http.StatusNotFound, "file not found")
	case errors.Is(err, file.ErrFolderNotFound):
		writeFileError(w, http.StatusNotFound, "folder not found")
	case err != nil:
		writeFileError(w, http.StatusInternalServerError, "cannot update file metadata")
	default:
		writeFileJSON(w, http.StatusOK, result)
	}
}

func (h *ManagementHandler) CreateFolder(w http.ResponseWriter, r *http.Request) {
	user, ok := middleware.UserFromContext(r.Context())
	if !ok || user == nil {
		writeFileError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	var body struct {
		Name           string `json:"name"`
		ParentFolderID *int64 `json:"parent_folder_id"`
	}

	if err := decodeManagementJSON(w, r, &body); err != nil {
		writeFileError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}

	result, err := h.service.CreateFolder(r.Context(), file.CreateFolderInput{
		UserID:         user.ID,
		Name:           body.Name,
		ParentFolderID: body.ParentFolderID,
	})
	if err != nil {
		writeFolderError(w, err)
		return
	}

	writeFileJSON(w, http.StatusCreated, toFolderResponse(result))
}

func (h *ManagementHandler) ListFolders(w http.ResponseWriter, r *http.Request) {
	user, ok := middleware.UserFromContext(r.Context())
	if !ok || user == nil {
		writeFileError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	folders, err := h.service.ListFolders(r.Context(), user.ID)
	if err != nil {
		writeFileError(w, http.StatusInternalServerError, "cannot list folders")
		return
	}

	result := make([]folderResponse, 0, len(folders))
	for i := range folders {
		result = append(result, toFolderResponse(&folders[i]))
	}

	writeFileJSON(w, http.StatusOK, result)
}

func (h *ManagementHandler) GetFolder(w http.ResponseWriter, r *http.Request) {
	user, ok := middleware.UserFromContext(r.Context())
	if !ok || user == nil {
		writeFileError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	folderID, err := strconv.ParseInt(r.PathValue("folderID"), 10, 64)
	if err != nil || folderID <= 0 {
		writeFileError(w, http.StatusBadRequest, "invalid folder_id")
		return
	}

	result, err := h.service.GetFolder(r.Context(), user.ID, folderID)
	if err != nil {
		writeFolderError(w, err)
		return
	}

	writeFileJSON(w, http.StatusOK, toFolderResponse(result))
}

func (h *ManagementHandler) UpdateFolder(w http.ResponseWriter, r *http.Request) {
	user, ok := middleware.UserFromContext(r.Context())
	if !ok || user == nil {
		writeFileError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	folderID, err := strconv.ParseInt(r.PathValue("folderID"), 10, 64)
	if err != nil || folderID <= 0 {
		writeFileError(w, http.StatusBadRequest, "invalid folder_id")
		return
	}

	var body struct {
		Name           *string         `json:"name"`
		ParentFolderID json.RawMessage `json:"parent_folder_id"`
	}

	if err := decodeManagementJSON(w, r, &body); err != nil {
		writeFileError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}

	input := file.UpdateFolderInput{
		UserID:    user.ID,
		FolderID:  folderID,
		Name:      body.Name,
		SetParent: body.ParentFolderID != nil,
	}

	if input.SetParent && string(body.ParentFolderID) != "null" {
		var parentID int64
		if err := json.Unmarshal(body.ParentFolderID, &parentID); err != nil || parentID <= 0 {
			writeFileError(w, http.StatusBadRequest, "invalid parent_folder_id")
			return
		}
		input.ParentFolderID = &parentID
	}

	result, err := h.service.UpdateFolder(r.Context(), input)
	if err != nil {
		writeFolderError(w, err)
		return
	}

	writeFileJSON(w, http.StatusOK, toFolderResponse(result))
}

func (h *ManagementHandler) DeleteFolder(w http.ResponseWriter, r *http.Request) {
	user, ok := middleware.UserFromContext(r.Context())
	if !ok || user == nil {
		writeFileError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	folderID, err := strconv.ParseInt(r.PathValue("folderID"), 10, 64)
	if err != nil || folderID <= 0 {
		writeFileError(w, http.StatusBadRequest, "invalid folder_id")
		return
	}

	if err := h.service.DeleteFolder(r.Context(), user.ID, folderID); err != nil {
		writeFolderError(w, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func writeFolderError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, file.ErrInvalidFolder):
		writeFileError(w, http.StatusBadRequest, "invalid folder")
	case errors.Is(err, file.ErrFolderNotFound):
		writeFileError(w, http.StatusNotFound, "folder not found")
	case errors.Is(err, file.ErrFolderNotEmpty):
		writeFileError(w, http.StatusConflict, "folder is not empty")
	case errors.Is(err, file.ErrFolderCycle):
		writeFileError(w, http.StatusConflict, "folder move would create a cycle")
	default:
		writeFileError(w, http.StatusInternalServerError, "folder operation failed")
	}
}
