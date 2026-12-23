package file

import (
	"context"
	"errors"
	"strings"
	"testing"
)

const (
	isolationUserA = "user-001"
	isolationUserB = "user-002"
)

func createIsolationFile(
	t *testing.T,
	env *testEnvironment,
	fileID string,
	userID string,
	folderID *int64,
) {
	t.Helper()

	input := validCreateInput()
	input.FileID = fileID
	input.UserID = userID
	input.StorageKey = "storage-key-" + fileID
	input.FolderID = folderID
	input.OriginalName = fileID + ".txt"

	if err := env.repo.Create(context.Background(), input); err != nil {
		t.Fatalf("create file %s for %s: %v", fileID, userID, err)
	}
}

func createIsolationFolder(
	t *testing.T,
	env *testEnvironment,
	userID string,
	name string,
	parentID *int64,
) *Folder {
	t.Helper()

	folder, err := env.repo.CreateFolder(context.Background(), CreateFolderInput{
		UserID:         userID,
		Name:           name,
		ParentFolderID: parentID,
	})
	if err != nil {
		t.Fatalf("create folder %q for %s: %v", name, userID, err)
	}

	return folder
}

func TestRepository_CrossUserFileAndFolderIsolation(t *testing.T) {
	env := newTestEnvironment(t)
	ctx := context.Background()
	env.createUser(t, isolationUserB, "user002")

	folderA := createIsolationFolder(t, env, isolationUserA, "Folder A", nil)
	folderB := createIsolationFolder(t, env, isolationUserB, "Folder B", nil)

	createIsolationFile(t, env, "file-a", isolationUserA, nil)
	createIsolationFile(t, env, "file-b", isolationUserB, &folderB.ID)

	// Metadata and listings are scoped to the authenticated owner.
	if _, err := env.repo.GetMetadataByFileID(ctx, isolationUserB, "file-a"); !errors.Is(err, ErrFileNotFound) {
		t.Fatalf("user B reading user A file metadata = %v, want ErrFileNotFound", err)
	}
	if _, err := env.repo.GetMetadataByFileID(ctx, isolationUserA, "file-b"); !errors.Is(err, ErrFileNotFound) {
		t.Fatalf("user A reading user B file metadata = %v, want ErrFileNotFound", err)
	}

	metadataA, err := env.repo.ListFileMetadata(ctx, isolationUserA)
	if err != nil {
		t.Fatal(err)
	}
	if len(metadataA) != 1 || metadataA[0].FileID != "file-a" {
		t.Fatalf("user A file list = %+v, want only file-a", metadataA)
	}

	metadataB, err := env.repo.ListFileMetadata(ctx, isolationUserB)
	if err != nil {
		t.Fatal(err)
	}
	if len(metadataB) != 1 || metadataB[0].FileID != "file-b" {
		t.Fatalf("user B file list = %+v, want only file-b", metadataB)
	}

	// User B cannot rename or move User A's file.
	newName := "stolen.txt"
	if _, err := env.repo.UpdateFile(ctx, UpdateFileInput{
		UserID: isolationUserB,
		FileID: "file-a",
		Name:   &newName,
	}); !errors.Is(err, ErrFileNotFound) {
		t.Fatalf("cross-user rename error = %v, want ErrFileNotFound", err)
	}
	if _, err := env.repo.UpdateFile(ctx, UpdateFileInput{
		UserID:    isolationUserB,
		FileID:    "file-a",
		SetFolder: true,
		FolderID:  &folderB.ID,
	}); !errors.Is(err, ErrFileNotFound) {
		t.Fatalf("cross-user move error = %v, want ErrFileNotFound", err)
	}

	// User A can rename and move their own file within their own folder.
	if _, err := env.repo.UpdateFile(ctx, UpdateFileInput{
		UserID:    isolationUserA,
		FileID:    "file-a",
		Name:      &newName,
		SetFolder: true,
		FolderID:  &folderA.ID,
	}); err != nil {
		t.Fatalf("owner update file: %v", err)
	}
	updated, err := env.repo.GetMetadataByFileID(ctx, isolationUserA, "file-a")
	if err != nil {
		t.Fatal(err)
	}
	if updated.OriginalName != newName ||
		updated.FolderID == nil ||
		*updated.FolderID != folderA.ID {
		t.Fatalf("owner update result = %+v", updated)
	}

	// User A cannot move their file into User B's folder.
	if _, err := env.repo.UpdateFile(ctx, UpdateFileInput{
		UserID:    isolationUserA,
		FileID:    "file-a",
		SetFolder: true,
		FolderID:  &folderB.ID,
	}); !errors.Is(err, ErrFolderNotFound) {
		t.Fatalf("move into other user's folder error = %v, want ErrFolderNotFound", err)
	}
	unchanged, err := env.repo.GetMetadataByFileID(ctx, isolationUserA, "file-a")
	if err != nil {
		t.Fatal(err)
	}
	if unchanged.FolderID == nil || *unchanged.FolderID != folderA.ID {
		t.Fatalf("failed cross-folder move changed file: %+v", unchanged)
	}

	// User B cannot delete User A's file.
	if err := env.repo.DeleteByFileID(ctx, isolationUserB, "file-a"); !errors.Is(err, ErrFileNotFound) {
		t.Fatalf("cross-user delete error = %v, want ErrFileNotFound", err)
	}
	if _, err := env.repo.GetMetadataByFileID(ctx, isolationUserA, "file-a"); err != nil {
		t.Fatalf("owner file disappeared after cross-user delete attempt: %v", err)
	}

	// Folder reads, updates, deletes, lists, and parent selection are owner-scoped.
	if _, err := env.repo.GetFolderByID(ctx, isolationUserB, folderA.ID); !errors.Is(err, ErrFolderNotFound) {
		t.Fatalf("cross-user get folder error = %v, want ErrFolderNotFound", err)
	}

	foldersB, err := env.repo.ListFolders(ctx, isolationUserB)
	if err != nil {
		t.Fatal(err)
	}
	if len(foldersB) != 1 || foldersB[0].ID != folderB.ID {
		t.Fatalf("user B folder list = %+v, want only folder B", foldersB)
	}

	renamedFolder := "Hijacked"
	if _, err := env.repo.UpdateFolder(ctx, UpdateFolderInput{
		UserID:   isolationUserB,
		FolderID: folderA.ID,
		Name:     &renamedFolder,
	}); !errors.Is(err, ErrFolderNotFound) {
		t.Fatalf("cross-user folder rename error = %v, want ErrFolderNotFound", err)
	}
	if _, err := env.repo.UpdateFolder(ctx, UpdateFolderInput{
		UserID:         isolationUserA,
		FolderID:       folderA.ID,
		SetParent:      true,
		ParentFolderID: &folderB.ID,
	}); !errors.Is(err, ErrFolderNotFound) {
		t.Fatalf("cross-user folder move error = %v, want ErrFolderNotFound", err)
	}
	if _, err := env.repo.CreateFolder(ctx, CreateFolderInput{
		UserID:         isolationUserA,
		Name:           "Child",
		ParentFolderID: &folderB.ID,
	}); !errors.Is(err, ErrFolderNotFound) {
		t.Fatalf("cross-user parent folder error = %v, want ErrFolderNotFound", err)
	}
	if err := env.repo.DeleteFolder(ctx, isolationUserB, folderA.ID); !errors.Is(err, ErrFolderNotFound) {
		t.Fatalf("cross-user folder delete error = %v, want ErrFolderNotFound", err)
	}
	if _, err := env.repo.GetFolderByID(ctx, isolationUserA, folderA.ID); err != nil {
		t.Fatalf("owner folder disappeared after cross-user delete attempt: %v", err)
	}
}

func TestRepository_DatabaseEnforcesImmutableSameOwnerLinks(t *testing.T) {
	env := newTestEnvironment(t)
	ctx := context.Background()
	env.createUser(t, isolationUserB, "user002")

	folderA := createIsolationFolder(t, env, isolationUserA, "Folder A", nil)
	folderB := createIsolationFolder(t, env, isolationUserB, "Folder B", nil)
	createIsolationFile(t, env, "file-root", isolationUserA, nil)
	createIsolationFile(t, env, "file-a", isolationUserA, &folderA.ID)

	expectErrorContaining := func(name string, err error, fragment string) {
		t.Helper()
		if err == nil {
			t.Fatalf("%s: expected error", name)
		}
		if !strings.Contains(err.Error(), fragment) {
			t.Fatalf("%s: error = %v, want containing %q", name, err, fragment)
		}
	}

	_, err := env.db.ExecContext(ctx, `
		UPDATE files SET user_id = ? WHERE file_id = 'file-root'
	`, isolationUserB)
	expectErrorContaining("file owner change", err, "file ownership cannot be changed")

	_, err = env.db.ExecContext(ctx, `
		UPDATE folders SET user_id = ? WHERE id = ?
	`, isolationUserB, folderA.ID)
	expectErrorContaining("folder owner change", err, "folder ownership cannot be changed")

	_, err = env.db.ExecContext(ctx, `
		UPDATE files SET folder_id = ? WHERE file_id = 'file-a'
	`, folderB.ID)
	expectErrorContaining("cross-user file folder link", err, "folder must belong to the same user")

	_, err = env.db.ExecContext(ctx, `
		UPDATE folders SET parent_folder_id = ? WHERE id = ?
	`, folderA.ID, folderB.ID)
	expectErrorContaining("cross-user folder parent link", err, "parent folder must belong to the same user")

	_, err = env.db.ExecContext(ctx, `
		INSERT INTO files (
			user_id,
			file_id,
			original_name,
			storage_key,
			size_bytes,
			folder_id,
			wrapped_dek,
			dek_nonce,
			format_version,
			dek_wrap_version
		) VALUES (?, 'file-cross', 'cross.txt', 'storage-cross', 1, ?, ?, ?, 1, 1)
	`, isolationUserA, folderB.ID, []byte("dek"), []byte("nonce"))
	expectErrorContaining("cross-user insert file folder link", err, "folder must belong to the same user")

	_, err = env.db.ExecContext(ctx, `
		INSERT INTO folders (user_id, name, parent_folder_id)
		VALUES (?, 'Cross Child', ?)
	`, isolationUserA, folderB.ID)
	expectErrorContaining("cross-user insert folder parent link", err, "parent folder must belong to the same user")
}
