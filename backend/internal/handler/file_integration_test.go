package handler

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"pes/backend/internal/auth"
	"pes/backend/internal/database"
	"pes/backend/internal/file"
	"pes/backend/internal/middleware"
	"pes/backend/internal/storage"
	"pes/backend/internal/vault"
)

const (
	integrationUserID = "user-001"
	integrationToken  = "valid-session-token"
	integrationCookie = "pes_session"
)

var integrationMasterKey = bytes.Repeat([]byte{0x42}, 32)

type integrationSessionRepository struct {
	user    *auth.User
	session *auth.Session
}

func (r *integrationSessionRepository) GetActiveSession(
	ctx context.Context,
	tokenHash string,
) (*auth.Session, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	if r.session == nil || r.session.TokenHash != tokenHash {
		return nil, auth.ErrSessionNotFound
	}

	return r.session, nil
}

func (r *integrationSessionRepository) GetUserByID(
	ctx context.Context,
	userID string,
) (*auth.User, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	if r.user == nil || r.user.ID != userID {
		return nil, auth.ErrUserNotFound
	}

	return r.user, nil
}

func (r *integrationSessionRepository) UpdateSessionActivity(
	ctx context.Context,
	tokenHash string,
) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	if r.session == nil || r.session.TokenHash != tokenHash {
		return auth.ErrSessionNotFound
	}

	return nil
}

type fileAPITestEnvironment struct {
	db          *sql.DB
	repository  *file.Repository
	storageRoot string
	service     *file.Service
	vault       *vault.Manager
	handler     http.Handler
}

func newFileAPITestEnvironment(
	t *testing.T,
	unlockVault bool,
) *fileAPITestEnvironment {
	t.Helper()

	ctx := context.Background()

	dbPath := filepath.Join(t.TempDir(), "test.db")

	db, err := database.Open(dbPath)
	if err != nil {
		t.Fatalf("open database: %v", err)
	}

	t.Cleanup(func() {
		_ = db.Close()
	})

	if err := database.Migrate(ctx, db); err != nil {
		t.Fatalf("run migrations: %v", err)
	}

	_, err = db.Exec(`
		INSERT INTO users (
			id,
			username,
			password_hash,
			password_salt,
			created_at,
			updated_at
		) VALUES (?, ?, ?, ?, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
	`,
		integrationUserID,
		"user001",
		"test-password-hash",
		[]byte("test-salt"),
	)
	if err != nil {
		t.Fatalf("create test user: %v", err)
	}

	repository := file.NewRepository(db)

	storageRoot := filepath.Join(t.TempDir(), "objects")

	objectStorage, err := storage.NewFilesystem(storageRoot)
	if err != nil {
		t.Fatalf("create filesystem storage: %v", err)
	}

	vaultManager, err := vault.NewManager(time.Minute)
	if err != nil {
		t.Fatalf("create vault manager: %v", err)
	}

	if unlockVault {
		if err := vaultManager.UnlockForUser(
			integrationUserID,
			integrationMasterKey,
		); err != nil {
			t.Fatalf("unlock user Vault: %v", err)
		}
	}

	t.Cleanup(func() {
		vaultManager.LockAll()
	})

	fileService := file.NewService(
		repository,
		objectStorage,
		vaultManager,
	)

	fileHandler := NewFileHandler(fileService)

	tokenHashBytes := sha256.Sum256([]byte(integrationToken))
	tokenHash := hex.EncodeToString(tokenHashBytes[:])

	sessionRepository := &integrationSessionRepository{
		user: &auth.User{
			ID:       integrationUserID,
			Username: "user001",
		},
		session: &auth.Session{
			ID:        "session-001",
			UserID:    integrationUserID,
			TokenHash: tokenHash,
			ExpiresAt: time.Now().Add(time.Hour).UTC().Format(time.RFC3339Nano),
		},
	}

	sessionMiddleware := middleware.NewSessionMiddleware(
		sessionRepository,
		vaultManager,
		integrationCookie,
	)

	mux := http.NewServeMux()

	mux.Handle(
		"POST /api/files",
		sessionMiddleware.RequireSession(
			sessionMiddleware.RequireVault(
				http.HandlerFunc(fileHandler.Upload),
			),
		),
	)

	mux.Handle(
		"GET /api/files/{fileID}/download",
		sessionMiddleware.RequireSession(
			sessionMiddleware.RequireVault(
				http.HandlerFunc(fileHandler.Download),
			),
		),
	)

	mux.Handle(
		"GET /api/files/{fileID}/preview",
		sessionMiddleware.RequireSession(
			sessionMiddleware.RequireVault(
				http.HandlerFunc(fileHandler.Preview),
			),
		),
	)

	return &fileAPITestEnvironment{
		db:          db,
		repository:  repository,
		storageRoot: storageRoot,
		service:     fileService,
		vault:       vaultManager,
		handler:     mux,
	}
}

func (env *fileAPITestEnvironment) createFile(
	t *testing.T,
) string {
	t.Helper()

	fileID, err := env.service.Upload(
		context.Background(),
		file.UploadInput{
			UserID:       integrationUserID,
			OriginalName: "document.txt",
			MimeType:     "text/plain",
			Source:       bytes.NewReader([]byte("PES integration test content")),
		},
	)
	if err != nil {
		t.Fatalf("create test file: %v", err)
	}

	return fileID
}

func performFileAPIRequest(
	t *testing.T,
	env *fileAPITestEnvironment,
	method string,
	target string,
	body *bytes.Buffer,
	contentType string,
) *httptest.ResponseRecorder {
	t.Helper()

	var request *http.Request

	if body == nil {
		request = httptest.NewRequest(method, target, nil)
	} else {
		request = httptest.NewRequest(method, target, body)
	}

	if contentType != "" {
		request.Header.Set("Content-Type", contentType)
	}

	request.AddCookie(&http.Cookie{
		Name:  integrationCookie,
		Value: integrationToken,
	})

	recorder := httptest.NewRecorder()
	env.handler.ServeHTTP(recorder, request)

	return recorder
}

func createMultipartUpload(
	t *testing.T,
	content string,
) (*bytes.Buffer, string) {
	t.Helper()

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)

	part, err := writer.CreateFormFile("file", "document.txt")
	if err != nil {
		t.Fatalf("create multipart file: %v", err)
	}

	if _, err := part.Write([]byte(content)); err != nil {
		t.Fatalf("write multipart content: %v", err)
	}

	if err := writer.Close(); err != nil {
		t.Fatalf("close multipart writer: %v", err)
	}

	return &body, writer.FormDataContentType()
}

func TestFileAPI_VaultLocked(t *testing.T) {
	tests := []struct {
		name   string
		method string
		target func(fileID string) string
	}{
		{
			name:   "Upload",
			method: http.MethodPost,
			target: func(string) string {
				return "/api/files"
			},
		},
		{
			name:   "Download",
			method: http.MethodGet,
			target: func(fileID string) string {
				return "/api/files/" + fileID + "/download"
			},
		},
		{
			name:   "Preview",
			method: http.MethodGet,
			target: func(fileID string) string {
				return "/api/files/" + fileID + "/preview"
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env := newFileAPITestEnvironment(t, true)

			var fileID string

			if tt.name != "Upload" {
				fileID = env.createFile(t)
			}

			// Simulate the Vault being locked after login/session creation.
			env.vault.LockUser(integrationUserID)

			var body *bytes.Buffer
			var contentType string

			if tt.name == "Upload" {
				body, contentType = createMultipartUpload(
					t,
					"content while vault is locked",
				)
			}

			response := performFileAPIRequest(
				t,
				env,
				tt.method,
				tt.target(fileID),
				body,
				contentType,
			)

			if response.Code != http.StatusLocked {
				t.Fatalf(
					"status = %d, want %d; body = %s",
					response.Code,
					http.StatusLocked,
					response.Body.String(),
				)
			}
		})
	}
}

func TestFileAPI_VaultUnlocked(t *testing.T) {
	env := newFileAPITestEnvironment(t, true)

	const originalContent = "PES integration test content"

	// Upload through the actual HTTP API.
	body, contentType := createMultipartUpload(t, originalContent)

	uploadResponse := performFileAPIRequest(
		t,
		env,
		http.MethodPost,
		"/api/files",
		body,
		contentType,
	)

	if uploadResponse.Code != http.StatusCreated {
		t.Fatalf(
			"upload status = %d, want %d; body = %s",
			uploadResponse.Code,
			http.StatusCreated,
			uploadResponse.Body.String(),
		)
	}

	var uploadResult struct {
		FileID string `json:"file_id"`
	}

	if err := json.Unmarshal(uploadResponse.Body.Bytes(), &uploadResult); err != nil {
		t.Fatalf("decode upload response: %v", err)
	}

	if uploadResult.FileID == "" {
		t.Fatal("upload response contains empty file_id")
	}

	// Download through the actual HTTP API.
	downloadResponse := performFileAPIRequest(
		t,
		env,
		http.MethodGet,
		"/api/files/"+uploadResult.FileID+"/download",
		nil,
		"",
	)

	if downloadResponse.Code != http.StatusOK {
		t.Fatalf(
			"download status = %d, want %d; body = %s",
			downloadResponse.Code,
			http.StatusOK,
			downloadResponse.Body.String(),
		)
	}

	if got := downloadResponse.Body.String(); got != originalContent {
		t.Fatalf("download content = %q, want %q", got, originalContent)
	}

	// Preview through the actual HTTP API.
	previewResponse := performFileAPIRequest(
		t,
		env,
		http.MethodGet,
		"/api/files/"+uploadResult.FileID+"/preview",
		nil,
		"",
	)

	if previewResponse.Code != http.StatusOK {
		t.Fatalf(
			"preview status = %d, want %d; body = %s",
			previewResponse.Code,
			http.StatusOK,
			previewResponse.Body.String(),
		)
	}

	if got := previewResponse.Body.String(); got != originalContent {
		t.Fatalf("preview content = %q, want %q", got, originalContent)
	}

	if got := previewResponse.Header().Get("Content-Type"); got != "text/plain; charset=utf-8" {
		t.Fatalf(
			"preview Content-Type = %q, want %q",
			got,
			"text/plain; charset=utf-8",
		)
	}
}

// TestFileAPI_NoSession verifies that requests without a session cookie
// are rejected before reaching the file handler.
func TestFileAPI_NoSession(t *testing.T) {
	env := newFileAPITestEnvironment(t, true)

	request := httptest.NewRequest(
		http.MethodGet,
		"/api/files/nonexistent-file/download",
		nil,
	)

	response := httptest.NewRecorder()
	env.handler.ServeHTTP(response, request)

	if response.Code != http.StatusUnauthorized {
		t.Fatalf(
			"status = %d, want %d; body = %s",
			response.Code,
			http.StatusUnauthorized,
			response.Body.String(),
		)
	}
}

// TestFileAPI_CannotAccessAnotherUsersFile verifies that a valid session
// belonging to User B cannot download a file owned by User A.
func TestFileAPI_CannotAccessAnotherUsersFile(t *testing.T) {
	env := newFileAPITestEnvironment(t, true)

	// Create a file owned by User A.
	fileID := env.createFile(t)

	// Mock a valid session belonging to User B.
	// No database user is inserted because the database enforces
	// a single-admin constraint through idx_users_single_admin.
	const userBID = "user-002"
	const tokenB = "user-b-session-token"

	userBMasterKey := bytes.Repeat([]byte{0x24}, 32)

	if err := env.vault.UnlockForUser(userBID, userBMasterKey); err != nil {
		t.Fatalf("unlock User B Vault: %v", err)
	}

	tokenHashBytes := sha256.Sum256([]byte(tokenB))
	tokenHash := hex.EncodeToString(tokenHashBytes[:])

	sessionRepository := &integrationSessionRepository{
		user: &auth.User{
			ID:       userBID,
			Username: "user002",
		},
		session: &auth.Session{
			ID:        "session-user-b",
			UserID:    userBID,
			TokenHash: tokenHash,
			ExpiresAt: time.Now().Add(time.Hour).UTC().Format(time.RFC3339Nano),
		},
	}

	sessionMiddleware := middleware.NewSessionMiddleware(
		sessionRepository,
		env.vault,
		integrationCookie,
	)

	fileHandler := NewFileHandler(env.service)

	mux := http.NewServeMux()

	mux.Handle(
		"GET /api/files/{fileID}/download",
		sessionMiddleware.RequireSession(
			sessionMiddleware.RequireVault(
				http.HandlerFunc(fileHandler.Download),
			),
		),
	)

	request := httptest.NewRequest(
		http.MethodGet,
		"/api/files/"+fileID+"/download",
		nil,
	)

	request.AddCookie(&http.Cookie{
		Name:  integrationCookie,
		Value: tokenB,
	})

	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)

	if response.Code != http.StatusNotFound {
		t.Fatalf(
			"status = %d, want %d; body = %s",
			response.Code,
			http.StatusNotFound,
			response.Body.String(),
		)
	}
}

// TestFileAPI_StoredObjectIsEncrypted verifies that the object stored
// on the filesystem does not contain the original plaintext content.
func TestFileAPI_StoredObjectIsEncrypted(t *testing.T) {
	env := newFileAPITestEnvironment(t, true)

	const originalContent = "PES integration test content"

	fileID := env.createFile(t)

	metadata, err := env.repository.GetByFileID(
		context.Background(),
		integrationUserID,
		fileID,
	)
	if err != nil {
		t.Fatalf("get file metadata: %v", err)
	}

	objectPath := filepath.Join(env.storageRoot, metadata.StorageKey)

	storedData, err := os.ReadFile(objectPath)
	if err != nil {
		t.Fatalf("read stored object: %v", err)
	}

	if len(storedData) == 0 {
		t.Fatal("stored object is empty")
	}

	if bytes.Contains(storedData, []byte(originalContent)) {
		t.Fatal("stored object contains original plaintext content")
	}
}

// TestFileAPI_TamperedCiphertext verifies that modifying the encrypted
// object causes the download operation to fail.
func TestFileAPI_TamperedCiphertext(t *testing.T) {
	env := newFileAPITestEnvironment(t, true)

	const originalContent = "PES integration test content"

	fileID := env.createFile(t)

	metadata, err := env.repository.GetByFileID(
		context.Background(),
		integrationUserID,
		fileID,
	)
	if err != nil {
		t.Fatalf("get file metadata: %v", err)
	}

	objectPath := filepath.Join(env.storageRoot, metadata.StorageKey)

	encryptedData, err := os.ReadFile(objectPath)
	if err != nil {
		t.Fatalf("read encrypted object: %v", err)
	}

	if len(encryptedData) == 0 {
		t.Fatal("encrypted object is empty")
	}

	// Modify the ciphertext so authenticated decryption should fail.
	encryptedData[len(encryptedData)-1] ^= 0x01

	if err := os.WriteFile(objectPath, encryptedData, 0600); err != nil {
		t.Fatalf("write tampered object: %v", err)
	}

	response := performFileAPIRequest(
		t,
		env,
		http.MethodGet,
		"/api/files/"+fileID+"/download",
		nil,
		"",
	)

	if response.Code != http.StatusInternalServerError {
		t.Fatalf(
			"status = %d, want %d; body = %s",
			response.Code,
			http.StatusInternalServerError,
			response.Body.String(),
		)
	}

	if bytes.Contains(response.Body.Bytes(), []byte(originalContent)) {
		t.Fatal("response unexpectedly contains original plaintext content")
	}
}
