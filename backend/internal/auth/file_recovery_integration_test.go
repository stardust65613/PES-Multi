package auth

import (
	"bytes"
	"context"
	"io"
	"path/filepath"
	"testing"

	pesfile "pes/backend/internal/file"
	"pes/backend/internal/storage"
)

func TestFileRecoveryIntegration_PreservedFiles(t *testing.T) {
	ctx := context.Background()

	// 1. Reuse the existing Auth integration fixture.
	service, _, db, vaultManager := newRecoveryIntegrationFixture(t)

	// 2. Initialize the administrator and Vault.
	const (
		username     = "admin"
		oldPassword  = "old-password-123"
		newPassword  = "new-password-456"
		originalName = "important-document.txt"
	)

	setupResult, err := service.Setup(ctx, SetupInput{
		Username: username,
		Password: oldPassword,
	})
	if err != nil {
		t.Fatalf("Setup() error = %v", err)
	}

	if setupResult.RecoveryKey == "" {
		t.Fatal("Setup() returned an empty Recovery Key")
	}

	// 3. Login to unlock the user's Vault.
	loginResult, err := service.Login(ctx, LoginInput{
		Username: username,
		Password: oldPassword,
	})
	if err != nil {
		t.Fatalf("Login() error = %v", err)
	}

	userID := loginResult.UserID

	if !vaultManager.IsUnlockedForUser(userID) {
		t.Fatal("user Vault should be unlocked after Login")
	}

	// 4. Create a real filesystem storage and File Service.
	storageRoot := filepath.Join(t.TempDir(), "objects")

	objectStorage, err := storage.NewFilesystem(storageRoot)
	if err != nil {
		t.Fatalf("create filesystem storage: %v", err)
	}

	fileService := pesfile.NewService(
		pesfile.NewRepository(db),
		objectStorage,
		vaultManager,
	)

	// 5. Upload a file before Recovery.
	originalContent := []byte(
		"This document must remain readable after password recovery.",
	)

	fileID, err := fileService.Upload(ctx, pesfile.UploadInput{
		UserID:       userID,
		OriginalName: originalName,
		MimeType:     "text/plain",
		Source:       bytes.NewReader(originalContent),
	})
	if err != nil {
		t.Fatalf("Upload() error = %v", err)
	}

	// 6. Recover the account using the original Recovery Key.
	err = service.Recover(ctx, RecoveryInput{
		Username:    username,
		RecoveryKey: setupResult.RecoveryKey,
		NewPassword: newPassword,
	})
	if err != nil {
		t.Fatalf("Recover() error = %v", err)
	}

	if vaultManager.IsUnlockedForUser(userID) {
		t.Fatal("user Vault should be locked after Recovery")
	}

	// 7. Login with the new password.
	newLogin, err := service.Login(ctx, LoginInput{
		Username: username,
		Password: newPassword,
	})
	if err != nil {
		t.Fatalf("Login() with new password error = %v", err)
	}

	if newLogin.UserID != userID {
		t.Fatal("User ID changed after Recovery")
	}

	if !vaultManager.IsUnlockedForUser(userID) {
		t.Fatal("user Vault should be unlocked after new Login")
	}

	// 8. Download the file uploaded before Recovery.
	downloaded, err := fileService.Download(
		ctx,
		newLogin.UserID,
		fileID,
	)
	if err != nil {
		t.Fatalf("Download() after Recovery error = %v", err)
	}
	defer downloaded.Content.Close()

	// 9. Verify the original plaintext is preserved.
	actualContent, err := io.ReadAll(downloaded.Content)
	if err != nil {
		t.Fatalf("read downloaded content: %v", err)
	}

	if !bytes.Equal(actualContent, originalContent) {
		t.Fatalf(
			"downloaded content does not match original\nwant: %q\ngot:  %q",
			originalContent,
			actualContent,
		)
	}

	if downloaded.Metadata.OriginalName != originalName {
		t.Errorf(
			"OriginalName = %q, want %q",
			downloaded.Metadata.OriginalName,
			originalName,
		)
	}
}
