package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"pes/backend/internal/auth"
	"pes/backend/internal/database"
	"pes/backend/internal/file"
	"pes/backend/internal/middleware"
	"pes/backend/internal/storage"
	"pes/backend/internal/vault"
)

type multiuserIsolationEnv struct {
	handler     http.Handler
	adminCookie *http.Cookie
	adminID     string
	vault       *vault.Manager
}

func newMultiuserIsolationEnv(t *testing.T) *multiuserIsolationEnv {
	t.Helper()

	ctx := context.Background()

	db, err := database.Open(filepath.Join(t.TempDir(), "isolation-api.db"))
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	if err := database.Migrate(ctx, db); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	authRepo := auth.NewRepository(db)
	vaultManager, err := vault.NewManager(15 * time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(vaultManager.LockAll)

	authService := auth.NewService(authRepo, vaultManager)
	if _, err := authService.Setup(ctx, auth.SetupInput{
		Username: apiAdminUsername,
		Password: apiAdminPassword,
	}); err != nil {
		t.Fatalf("setup admin: %v", err)
	}
	admin, err := authRepo.GetUserByUsername(ctx, apiAdminUsername)
	if err != nil {
		t.Fatal(err)
	}

	objectStorage, err := storage.NewFilesystem(filepath.Join(t.TempDir(), "objects"))
	if err != nil {
		t.Fatal(err)
	}
	fileService := file.NewService(file.NewRepository(db), objectStorage, vaultManager)
	authHandler := NewAuthHandler(authService)
	activationHandler := NewActivationHandler(authService)
	adminHandler := NewAdminHandler(authService)
	fileHandler := NewFileHandler(fileService)
	managementHandler := NewManagementHandler(fileService)
	sessionMiddleware := middleware.NewSessionMiddleware(authRepo, vaultManager, sessionCookieName)

	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/auth/login", authHandler.Login)
	mux.HandleFunc("POST /api/auth/invitations/validate", activationHandler.ValidateInvitation)
	mux.HandleFunc("POST /api/auth/activate", activationHandler.Activate)
	mux.Handle(
		"POST /api/admin/users",
		sessionMiddleware.RequireSession(
			sessionMiddleware.RequireAdmin(http.HandlerFunc(adminHandler.CreateUser)),
		),
	)
	mux.Handle(
		"POST /api/admin/users/{userID}/invitations",
		sessionMiddleware.RequireSession(
			sessionMiddleware.RequireAdmin(http.HandlerFunc(adminHandler.CreateInvitation)),
		),
	)
	mux.Handle(
		"POST /api/files",
		sessionMiddleware.RequireSession(
			sessionMiddleware.RequireVault(http.HandlerFunc(fileHandler.Upload)),
		),
	)
	mux.Handle(
		"GET /api/files/{fileID}/download",
		sessionMiddleware.RequireSession(
			sessionMiddleware.RequireVault(http.HandlerFunc(fileHandler.Download)),
		),
	)
	mux.Handle(
		"GET /api/files",
		sessionMiddleware.RequireSession(http.HandlerFunc(managementHandler.ListFiles)),
	)
	mux.Handle(
		"GET /api/files/{fileID}",
		sessionMiddleware.RequireSession(http.HandlerFunc(managementHandler.GetFileMetadata)),
	)
	mux.Handle(
		"PATCH /api/files/{fileID}",
		sessionMiddleware.RequireSession(http.HandlerFunc(managementHandler.UpdateFile)),
	)
	mux.Handle(
		"POST /api/folders",
		sessionMiddleware.RequireSession(http.HandlerFunc(managementHandler.CreateFolder)),
	)
	mux.Handle(
		"GET /api/folders",
		sessionMiddleware.RequireSession(http.HandlerFunc(managementHandler.ListFolders)),
	)
	mux.Handle(
		"PATCH /api/folders/{folderID}",
		sessionMiddleware.RequireSession(http.HandlerFunc(managementHandler.UpdateFolder)),
	)
	mux.Handle(
		"DELETE /api/folders/{folderID}",
		sessionMiddleware.RequireSession(http.HandlerFunc(managementHandler.DeleteFolder)),
	)

	env := &multiuserIsolationEnv{
		handler: mux,
		adminID: admin.ID,
		vault:   vaultManager,
	}
	env.adminCookie = env.login(t, apiAdminUsername, apiAdminPassword)
	return env
}

func (e *multiuserIsolationEnv) request(
	t *testing.T,
	method string,
	path string,
	body io.Reader,
	contentType string,
	cookie *http.Cookie,
) *httptest.ResponseRecorder {
	t.Helper()

	req := httptest.NewRequest(method, path, body)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if cookie != nil {
		req.AddCookie(cookie)
	}
	rec := httptest.NewRecorder()
	e.handler.ServeHTTP(rec, req)
	return rec
}

func (e *multiuserIsolationEnv) jsonRequest(
	t *testing.T,
	method string,
	path string,
	body string,
	cookie *http.Cookie,
) *httptest.ResponseRecorder {
	t.Helper()

	var reader io.Reader
	contentType := ""
	if body != "" {
		reader = strings.NewReader(body)
		contentType = "application/json"
	}
	return e.request(t, method, path, reader, contentType, cookie)
}

func (e *multiuserIsolationEnv) login(
	t *testing.T,
	username string,
	password string,
) *http.Cookie {
	t.Helper()

	body, _ := json.Marshal(map[string]string{
		"username": username,
		"password": password,
	})
	rec := e.jsonRequest(t, http.MethodPost, "/api/auth/login", string(body), nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("login %s status=%d body=%s", username, rec.Code, rec.Body.String())
	}
	for _, cookie := range rec.Result().Cookies() {
		if cookie.Name == sessionCookieName {
			return cookie
		}
	}
	t.Fatalf("login %s did not set cookie", username)
	return nil
}

func (e *multiuserIsolationEnv) createAndActivateUser(
	t *testing.T,
	username string,
	password string,
) (*http.Cookie, string) {
	t.Helper()

	rec := e.jsonRequest(
		t,
		http.MethodPost,
		"/api/admin/users",
		`{"username":"`+username+`"}`,
		e.adminCookie,
	)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create user %s status=%d body=%s", username, rec.Code, rec.Body.String())
	}
	var created map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	userID, _ := created["id"].(string)

	rec = e.request(
		t,
		http.MethodPost,
		"/api/admin/users/"+userID+"/invitations",
		nil,
		"",
		e.adminCookie,
	)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create invitation status=%d body=%s", rec.Code, rec.Body.String())
	}
	var invitation map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &invitation); err != nil {
		t.Fatal(err)
	}
	token, _ := invitation["token"].(string)

	rec = e.jsonRequest(
		t,
		http.MethodPost,
		"/api/auth/activate",
		`{"token":"`+token+`","password":"`+password+`"}`,
		nil,
	)
	if rec.Code != http.StatusCreated {
		t.Fatalf("activate user status=%d body=%s", rec.Code, rec.Body.String())
	}
	if len(rec.Result().Cookies()) != 0 {
		t.Fatal("activation must not create a session cookie")
	}

	return e.login(t, username, password), userID
}

func (e *multiuserIsolationEnv) uploadFile(
	t *testing.T,
	cookie *http.Cookie,
	filename string,
	content string,
) string {
	t.Helper()

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("file", filename)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(part, content); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	rec := e.request(
		t,
		http.MethodPost,
		"/api/files",
		&body,
		writer.FormDataContentType(),
		cookie,
	)
	if rec.Code != http.StatusCreated {
		t.Fatalf("upload %s status=%d body=%s", filename, rec.Code, rec.Body.String())
	}
	var response map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if response["file_id"] == "" {
		t.Fatalf("upload response missing file_id: %v", response)
	}
	return response["file_id"]
}

func (e *multiuserIsolationEnv) createFolder(
	t *testing.T,
	cookie *http.Cookie,
	name string,
) int64 {
	t.Helper()

	rec := e.jsonRequest(
		t,
		http.MethodPost,
		"/api/folders",
		`{"name":"`+name+`"}`,
		cookie,
	)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create folder %s status=%d body=%s", name, rec.Code, rec.Body.String())
	}
	var response map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	id, _ := response["id"].(float64)
	return int64(id)
}

func TestMultiuserHTTPIsolationBetweenAdminAndUser(t *testing.T) {
	env := newMultiuserIsolationEnv(t)

	userCookie, userID := env.createAndActivateUser(t, "alice", "AlicePassword123!")

	adminFileID := env.uploadFile(t, env.adminCookie, "admin.txt", "admin private content")
	userFileID := env.uploadFile(t, userCookie, "alice.txt", "alice private content")

	adminFolderID := env.createFolder(t, env.adminCookie, "Admin Folder")
	userFolderID := env.createFolder(t, userCookie, "Alice Folder")

	// Listing files/folders returns only the authenticated owner's records.
	rec := env.jsonRequest(t, http.MethodGet, "/api/files", "", env.adminCookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("admin list files status=%d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), adminFileID) ||
		strings.Contains(rec.Body.String(), userFileID) {
		t.Fatalf("admin list leaked another user's file: %s", rec.Body.String())
	}

	rec = env.jsonRequest(t, http.MethodGet, "/api/files", "", userCookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("user list files status=%d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), userFileID) ||
		strings.Contains(rec.Body.String(), adminFileID) {
		t.Fatalf("user list leaked admin file: %s", rec.Body.String())
	}

	rec = env.jsonRequest(t, http.MethodGet, "/api/folders", "", env.adminCookie)
	if rec.Code != http.StatusOK ||
		!strings.Contains(rec.Body.String(), "Admin Folder") ||
		strings.Contains(rec.Body.String(), "Alice Folder") {
		t.Fatalf("admin folder list = %d %s", rec.Code, rec.Body.String())
	}

	// Admin cannot read another user's file metadata or content.
	for _, path := range []string{
		"/api/files/" + userFileID,
		"/api/files/" + userFileID + "/download",
	} {
		rec := env.jsonRequest(t, http.MethodGet, path, "", env.adminCookie)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("admin GET %s status=%d body=%s, want 404", path, rec.Code, rec.Body.String())
		}
		if strings.Contains(rec.Body.String(), "alice private content") {
			t.Fatalf("admin response leaked user content: %s", rec.Body.String())
		}
	}

	// User cannot read Admin's file metadata or content either.
	for _, path := range []string{
		"/api/files/" + adminFileID,
		"/api/files/" + adminFileID + "/download",
	} {
		rec := env.jsonRequest(t, http.MethodGet, path, "", userCookie)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("user GET %s status=%d body=%s, want 404", path, rec.Code, rec.Body.String())
		}
	}

	// User cannot rename Admin's file or move their own file into Admin's folder.
	rec = env.jsonRequest(
		t,
		http.MethodPatch,
		"/api/files/"+adminFileID,
		`{"name":"stolen.txt"}`,
		userCookie,
	)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("cross-user rename status=%d body=%s", rec.Code, rec.Body.String())
	}
	rec = env.jsonRequest(
		t,
		http.MethodPatch,
		"/api/files/"+userFileID,
		`{"folder_id":`+jsonNumber(adminFolderID)+`}`,
		userCookie,
	)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("cross-user folder move status=%d body=%s", rec.Code, rec.Body.String())
	}

	// User can update their own file and move it within their own folder.
	rec = env.jsonRequest(
		t,
		http.MethodPatch,
		"/api/files/"+userFileID,
		`{"name":"renamed.txt","folder_id":`+jsonNumber(userFolderID)+`}`,
		userCookie,
	)
	if rec.Code != http.StatusOK {
		t.Fatalf("owner file update status=%d body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "renamed.txt") {
		t.Fatalf("owner update response = %s", rec.Body.String())
	}

	// User cannot update or delete Admin's folder.
	rec = env.jsonRequest(
		t,
		http.MethodPatch,
		"/api/folders/"+jsonNumber(adminFolderID),
		`{"name":"hijacked"}`,
		userCookie,
	)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("cross-user folder rename status=%d body=%s", rec.Code, rec.Body.String())
	}
	rec = env.jsonRequest(
		t,
		http.MethodDelete,
		"/api/folders/"+jsonNumber(adminFolderID),
		"",
		userCookie,
	)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("cross-user folder delete status=%d body=%s", rec.Code, rec.Body.String())
	}

	// Vaults are independent: each user's Master Key is distinct and held only
	// in that user's Vault state.
	adminKey, err := env.vault.MasterKeyForUser(env.adminID)
	if err != nil {
		t.Fatalf("admin Vault key: %v", err)
	}
	userKey, err := env.vault.MasterKeyForUser(userID)
	if err != nil {
		t.Fatalf("user Vault key: %v", err)
	}
	if bytes.Equal(adminKey, userKey) {
		t.Fatal("admin and user must not share a Master Key")
	}

	rec = env.jsonRequest(t, http.MethodGet, "/api/files/"+adminFileID+"/download", "", env.adminCookie)
	if rec.Code != http.StatusOK || rec.Body.String() != "admin private content" {
		t.Fatalf("admin download own file = %d %q", rec.Code, rec.Body.String())
	}
	rec = env.jsonRequest(t, http.MethodGet, "/api/files/"+userFileID+"/download", "", userCookie)
	if rec.Code != http.StatusOK || rec.Body.String() != "alice private content" {
		t.Fatalf("user download own file = %d %q", rec.Code, rec.Body.String())
	}
}

func jsonNumber(value int64) string {
	data, _ := json.Marshal(value)
	return string(data)
}
