package file

import (
	"context"
	"fmt"
)

func (s *Service) GetMetadata(
	ctx context.Context,
	userID string,
	fileID string,
) (*FileMetadata, error) {
	if s == nil || s.repo == nil {
		return nil, ErrInvalidFileMetadata
	}

	if userID == "" || fileID == "" {
		return nil, ErrInvalidFileMetadata
	}

	return s.repo.GetMetadataByFileID(ctx, userID, fileID)
}

func (s *Service) ListMetadata(
	ctx context.Context,
	userID string,
) ([]FileMetadata, error) {
	if s == nil || s.repo == nil || userID == "" {
		return nil, ErrInvalidFileMetadata
	}

	return s.repo.ListFileMetadata(ctx, userID)
}

func (s *Service) UpdateFile(
	ctx context.Context,
	input UpdateFileInput,
) (*FileMetadata, error) {
	if s == nil || s.repo == nil {
		return nil, ErrInvalidFileMetadata
	}

	return s.repo.UpdateFile(ctx, input)
}

func (s *Service) CreateFolder(
	ctx context.Context,
	input CreateFolderInput,
) (*Folder, error) {
	if s == nil || s.repo == nil {
		return nil, ErrInvalidFolder
	}

	return s.repo.CreateFolder(ctx, input)
}

func (s *Service) ListFolders(
	ctx context.Context,
	userID string,
) ([]Folder, error) {
	if s == nil || s.repo == nil {
		return nil, ErrInvalidFolder
	}

	return s.repo.ListFolders(ctx, userID)
}

func (s *Service) GetFolder(
	ctx context.Context,
	userID string,
	folderID int64,
) (*Folder, error) {
	if s == nil || s.repo == nil {
		return nil, ErrInvalidFolder
	}

	return s.repo.GetFolderByID(ctx, userID, folderID)
}

func (s *Service) UpdateFolder(
	ctx context.Context,
	input UpdateFolderInput,
) (*Folder, error) {
	if s == nil || s.repo == nil {
		return nil, ErrInvalidFolder
	}

	return s.repo.UpdateFolder(ctx, input)
}

func (s *Service) DeleteFolder(
	ctx context.Context,
	userID string,
	folderID int64,
) error {
	if s == nil || s.repo == nil {
		return fmt.Errorf("%w: repository is required", ErrInvalidFolder)
	}

	return s.repo.DeleteFolder(ctx, userID, folderID)
}
