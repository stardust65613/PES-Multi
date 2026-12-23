package handler

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"pes/backend/internal/auth"
	"pes/backend/internal/database"
	"pes/backend/internal/middleware"
	"pes/backend/internal/vault"
)

type multiUserAPITestEnv struct {
	db          *sql.DB
	repo        *auth.Repository
	service     *auth.Service
	manager     *vault.Manager
	handler     http.Handler
	adminID     string
	adminCookie *http.Cookie
}

const (
	apiAdminUsername = "admin"
	apiAdminPassword = "AdminPassword123!"
)

func newMultiUserAPITestEnv(t *testing.T) *multiUserAPITestEnv {
	t.Helper()

	ctx := context.Background()

	db, err := database.Open(filepath.Join(t.TempDir(), "api-test.db"))
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	if err := database.Migrate(ctx, db); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	repo := auth.NewRepository(db)
	manager, err := vault.NewManager(15 * time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	service := auth.NewService(repo, manager)

	if _, err := service.Setup(ctx, auth.SetupInput{
		Username: apiAdminUsername,
		Password: apiAdminPassword,
	}); err != nil {
		t.Fatalf("setup admin: %v", err)
	}

	admin, err := repo.GetUserByUsername(ctx, apiAdminUsername)
	if err != nil {
		t.Fatal(err)
	}

	authHandler := NewAuthHandler(service)
	activationHandler := NewActivationHandler(service)
	adminHandler := NewAdminHandler(service)
	auditHandler := NewAuditHandler(service)
	sessionMiddleware := middleware.NewSessionMiddleware(repo, manager, sessionCookieName)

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
		"GET /api/admin/users",
		sessionMiddleware.RequireSession(
			sessionMiddleware.RequireAdmin(http.HandlerFunc(adminHandler.ListUsers)),
		),
	)
	mux.Handle(
		"GET /api/admin/users/{userID}",
		sessionMiddleware.RequireSession(
			sessionMiddleware.RequireAdmin(http.HandlerFunc(adminHandler.GetUser)),
		),
	)
	mux.Handle(
		"PATCH /api/admin/users/{userID}/status",
		sessionMiddleware.RequireSession(
			sessionMiddleware.RequireAdmin(http.HandlerFunc(adminHandler.UpdateUserStatus)),
		),
	)
	mux.Handle(
		"POST /api/admin/users/{userID}/revoke-sessions",
		sessionMiddleware.RequireSession(
			sessionMiddleware.RequireAdmin(http.HandlerFunc(adminHandler.RevokeSessions)),
		),
	)
	mux.Handle(
		"POST /api/admin/users/{userID}/invitations",
		sessionMiddleware.RequireSession(
			sessionMiddleware.RequireAdmin(http.HandlerFunc(adminHandler.CreateInvitation)),
		),
	)
	mux.Handle(
		"GET /api/admin/users/{userID}/invitations",
		sessionMiddleware.RequireSession(
			sessionMiddleware.RequireAdmin(http.HandlerFunc(adminHandler.ListInvitations)),
		),
	)
	mux.Handle(
		"POST /api/admin/invitations/{invitationID}/revoke",
		sessionMiddleware.RequireSession(
			sessionMiddleware.RequireAdmin(http.HandlerFunc(adminHandler.RevokeInvitation)),
		),
	)
	mux.Handle(
		"POST /api/auth/logout",
		sessionMiddleware.RequireSession(http.HandlerFunc(authHandler.Logout)),
	)
	mux.Handle(
		"POST /api/auth/change-password",
		sessionMiddleware.RequireSession(http.HandlerFunc(authHandler.ChangePassword)),
	)
	mux.Handle(
		"GET /api/audit",
		sessionMiddleware.RequireSession(http.HandlerFunc(auditHandler.ListAudit)),
	)
	mux.Handle(
		"GET /api/auth/protected",
		sessionMiddleware.RequireSession(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusNoContent)
		})),
	)

	env := &multiUserAPITestEnv{
		db:      db,
		repo:    repo,
		service: service,
		manager: manager,
		handler: mux,
		adminID: admin.ID,
	}

	env.adminCookie = env.login(t, apiAdminUsername, apiAdminPassword)
	return env
}

func (e *multiUserAPITestEnv) request(
	method string,
	path string,
	body string,
	cookie *http.Cookie,
) *httptest.ResponseRecorder {
	var reader *strings.Reader
	if body == "" {
		reader = strings.NewReader("")
	} else {
		reader = strings.NewReader(body)
	}

	req := httptest.NewRequest(method, path, reader)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if cookie != nil {
		req.AddCookie(cookie)
	}

	rec := httptest.NewRecorder()
	e.handler.ServeHTTP(rec, req)
	return rec
}

func (e *multiUserAPITestEnv) login(
	t *testing.T,
	username string,
	password string,
) *http.Cookie {
	t.Helper()

	body, _ := json.Marshal(map[string]string{
		"username": username,
		"password": password,
	})
	rec := e.request(http.MethodPost, "/api/auth/login", string(body), nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("login %s status=%d body=%s", username, rec.Code, rec.Body.String())
	}

	for _, cookie := range rec.Result().Cookies() {
		if cookie.Name == sessionCookieName {
			return cookie
		}
	}
	t.Fatalf("login %s did not set session cookie", username)
	return nil
}

func decodeResponseMap(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()

	var result map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode response %q: %v", rec.Body.String(), err)
	}
	return result
}

func TestAdminAndActivationAPIFlow(t *testing.T) {
	env := newMultiUserAPITestEnv(t)

	// Missing and invalid sessions are rejected on admin endpoints.
	if rec := env.request(http.MethodPost, "/api/admin/users", `{"username":"alice"}`, nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("missing session status = %d", rec.Code)
	}
	if rec := env.request(
		http.MethodPost,
		"/api/admin/users",
		`{"username":"alice"}`,
		&http.Cookie{Name: sessionCookieName, Value: "invalid-session"},
	); rec.Code != http.StatusUnauthorized {
		t.Fatalf("invalid session status = %d", rec.Code)
	}

	// Client cannot supply role/status fields.
	rec := env.request(
		http.MethodPost,
		"/api/admin/users",
		`{"username":"alice","role":"ADMIN","status":"ACTIVE"}`,
		env.adminCookie,
	)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("role injection status = %d body=%s", rec.Code, rec.Body.String())
	}

	// ADMIN creates PENDING USER.
	rec = env.request(
		http.MethodPost,
		"/api/admin/users",
		`{"username":"alice"}`,
		env.adminCookie,
	)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create user status = %d body=%s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "password") ||
		strings.Contains(rec.Body.String(), "token_hash") ||
		strings.Contains(rec.Body.String(), "master_key") ||
		strings.Contains(rec.Body.String(), "recovery") {
		t.Fatalf("create user response leaked sensitive fields: %s", rec.Body.String())
	}

	created := decodeResponseMap(t, rec)
	aliceID, _ := created["id"].(string)
	username, _ := created["username"].(string)
	role, _ := created["role"].(string)
	status, _ := created["status"].(string)
	if aliceID == "" || username != "alice" || role != "USER" || status != "PENDING" {
		t.Fatalf("unexpected create user response: %v", created)
	}

	// Duplicate username rejected.
	rec = env.request(
		http.MethodPost,
		"/api/admin/users",
		`{"username":"alice"}`,
		env.adminCookie,
	)
	if rec.Code != http.StatusConflict {
		t.Fatalf("duplicate user status = %d", rec.Code)
	}

	// Admin creates invitation; plaintext token returned once, hash not exposed.
	rec = env.request(
		http.MethodPost,
		"/api/admin/users/"+aliceID+"/invitations",
		"",
		env.adminCookie,
	)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create invitation status = %d body=%s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "token_hash") {
		t.Fatalf("invitation response leaked token_hash: %s", rec.Body.String())
	}
	inviteResponse := decodeResponseMap(t, rec)
	token, _ := inviteResponse["token"].(string)
	invitationID, _ := inviteResponse["id"].(string)
	if token == "" || invitationID == "" {
		t.Fatalf("missing token or invitation id: %v", inviteResponse)
	}

	var storedHash string
	if err := env.db.QueryRow(`
		SELECT token_hash FROM invitations WHERE id = ?
	`, invitationID).Scan(&storedHash); err != nil {
		t.Fatal(err)
	}
	if storedHash == token || storedHash == "" {
		t.Fatal("only invitation token hash must be persisted")
	}

	// Duplicate outstanding invitation rejected.
	rec = env.request(
		http.MethodPost,
		"/api/admin/users/"+aliceID+"/invitations",
		"",
		env.adminCookie,
	)
	if rec.Code != http.StatusConflict {
		t.Fatalf("duplicate invitation status = %d", rec.Code)
	}

	// List invitations does not expose token hash or raw token.
	rec = env.request(
		http.MethodGet,
		"/api/admin/users/"+aliceID+"/invitations",
		"",
		env.adminCookie,
	)
	if rec.Code != http.StatusOK {
		t.Fatalf("list invitations status = %d body=%s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "token_hash") ||
		strings.Contains(rec.Body.String(), token) {
		t.Fatalf("invitation list leaked token material: %s", rec.Body.String())
	}

	// Public validation endpoint.
	rec = env.request(
		http.MethodPost,
		"/api/auth/invitations/validate",
		`{"token":"`+token+`"}`,
		nil,
	)
	if rec.Code != http.StatusOK || decodeResponseMap(t, rec)["valid"] != true {
		t.Fatalf("validate valid token status=%d body=%s", rec.Code, rec.Body.String())
	}
	rec = env.request(
		http.MethodPost,
		"/api/auth/invitations/validate",
		`{"token":"invalid"}`,
		nil,
	)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("validate invalid token status = %d", rec.Code)
	}

	// Activation rejects bad input and bad token.
	rec = env.request(
		http.MethodPost,
		"/api/auth/activate",
		`{"token":"`+token+`","password":"short"}`,
		nil,
	)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("short activation password status = %d", rec.Code)
	}
	rec = env.request(
		http.MethodPost,
		"/api/auth/activate",
		`{"token":"invalid","password":"ValidPassword123!"}`,
		nil,
	)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid activation token status = %d", rec.Code)
	}

	// Activation succeeds and returns recovery key only once.
	rec = env.request(
		http.MethodPost,
		"/api/auth/activate",
		`{"token":"`+token+`","password":"AlicePassword123!"}`,
		nil,
	)
	if rec.Code != http.StatusCreated {
		t.Fatalf("activate status = %d body=%s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "token_hash") {
		t.Fatalf("activation response leaked token hash: %s", rec.Body.String())
	}
	activation := decodeResponseMap(t, rec)
	if activation["role"] != "USER" || activation["status"] != "ACTIVE" ||
		activation["recovery_key"] == "" {
		t.Fatalf("unexpected activation response: %v", activation)
	}

	// Replay rejected.
	rec = env.request(
		http.MethodPost,
		"/api/auth/activate",
		`{"token":"`+token+`","password":"OtherPassword123!"}`,
		nil,
	)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("replay activation status = %d", rec.Code)
	}

	// Activated user can log in.
	aliceCookie := env.login(t, "alice", "AlicePassword123!")

	// USER cannot access any admin endpoint.
	adminEndpoints := []struct {
		method string
		path   string
		body   string
	}{
		{http.MethodPost, "/api/admin/users", `{"username":"eve"}`},
		{http.MethodPost, "/api/admin/users/" + aliceID + "/invitations", ""},
		{http.MethodGet, "/api/admin/users/" + aliceID + "/invitations", ""},
		{http.MethodPost, "/api/admin/invitations/" + invitationID + "/revoke", ""},
	}
	for _, endpoint := range adminEndpoints {
		rec := env.request(endpoint.method, endpoint.path, endpoint.body, aliceCookie)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("USER %s %s status=%d, want 403", endpoint.method, endpoint.path, rec.Code)
		}
	}

	// Admin can create and revoke another invitation through the API.
	rec = env.request(
		http.MethodPost,
		"/api/admin/users",
		`{"username":"bob"}`,
		env.adminCookie,
	)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create bob status = %d", rec.Code)
	}
	bobID, _ := decodeResponseMap(t, rec)["id"].(string)

	rec = env.request(
		http.MethodPost,
		"/api/admin/users/"+bobID+"/invitations",
		"",
		env.adminCookie,
	)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create bob invitation status = %d", rec.Code)
	}
	bobInvite := decodeResponseMap(t, rec)
	bobInvitationID, _ := bobInvite["id"].(string)

	rec = env.request(
		http.MethodPost,
		"/api/admin/invitations/"+bobInvitationID+"/revoke",
		"",
		env.adminCookie,
	)
	if rec.Code != http.StatusOK {
		t.Fatalf("revoke invitation status = %d body=%s", rec.Code, rec.Body.String())
	}
	if decodeResponseMap(t, rec)["revoked_at"] == nil {
		t.Fatal("revoked_at must be set")
	}

	// Revoked USER session cannot access protected endpoints.
	if rec := env.request(http.MethodGet, "/api/auth/protected", "", aliceCookie); rec.Code != http.StatusNoContent {
		t.Fatalf("active session protected status = %d", rec.Code)
	}
	rec = env.request(http.MethodPost, "/api/auth/logout", "", aliceCookie)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("logout status = %d", rec.Code)
	}
	if rec := env.request(http.MethodGet, "/api/auth/protected", "", aliceCookie); rec.Code != http.StatusUnauthorized {
		t.Fatalf("revoked session protected status = %d", rec.Code)
	}

	// Disabling a user prevents login and rejects an existing session.
	aliceCookie2 := env.login(t, "alice", "AlicePassword123!")
	if _, err := env.db.Exec(`
		UPDATE users SET status = 'DISABLED', disabled_at = CURRENT_TIMESTAMP
		WHERE id = ?
	`, aliceID); err != nil {
		t.Fatal(err)
	}
	rec = env.request(
		http.MethodPost,
		"/api/auth/login",
		`{"username":"alice","password":"AlicePassword123!"}`,
		nil,
	)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("disabled login status = %d", rec.Code)
	}
	if rec := env.request(http.MethodGet, "/api/auth/protected", "", aliceCookie2); rec.Code != http.StatusUnauthorized {
		t.Fatalf("disabled session protected status = %d", rec.Code)
	}
}

func TestAdminResponseDoesNotExposePasswordMaterial(t *testing.T) {
	env := newMultiUserAPITestEnv(t)
	rec := env.request(
		http.MethodPost,
		"/api/admin/users",
		`{"username":"privacy"}`,
		env.adminCookie,
	)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create user status=%d", rec.Code)
	}

	body := strings.ToLower(rec.Body.String())
	for _, forbidden := range []string{
		"password_hash",
		"password_salt",
		"token_hash",
		"encrypted_master_key",
		"master_key_nonce",
		"kdf_salt",
		"recovery",
	} {
		if strings.Contains(body, forbidden) {
			t.Fatalf("response contains forbidden field %q: %s", forbidden, rec.Body.String())
		}
	}

	var id string
	created := decodeResponseMap(t, rec)
	id, _ = created["id"].(string)

	rec = env.request(
		http.MethodPost,
		"/api/admin/users/"+id+"/invitations",
		"",
		env.adminCookie,
	)
	if rec.Code != http.StatusCreated {
		t.Fatalf("invite status=%d", rec.Code)
	}
	body = strings.ToLower(rec.Body.String())
	for _, forbidden := range []string{
		"password_hash",
		"password_salt",
		"token_hash",
		"encrypted_master_key",
		"kdf_salt",
	} {
		if strings.Contains(body, forbidden) {
			t.Fatalf("invite response contains forbidden field %q: %s", forbidden, rec.Body.String())
		}
	}

}
