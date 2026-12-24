package handler

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func (e *multiUserAPITestEnv) createActiveUser(
	t *testing.T,
	username string,
	password string,
) (string, string) {
	t.Helper()

	rec := e.request(
		http.MethodPost,
		"/api/admin/users",
		`{"username":"`+username+`"}`,
		e.adminCookie,
	)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create user %s status=%d body=%s", username, rec.Code, rec.Body.String())
	}
	userID, _ := decodeResponseMap(t, rec)["id"].(string)
	if userID == "" {
		t.Fatal("create user did not return id")
	}

	rec = e.request(
		http.MethodPost,
		"/api/admin/users/"+userID+"/invitations",
		"",
		e.adminCookie,
	)
	if rec.Code != http.StatusCreated {
		t.Fatalf("invite user %s status=%d body=%s", username, rec.Code, rec.Body.String())
	}
	token, _ := decodeResponseMap(t, rec)["token"].(string)
	if token == "" {
		t.Fatal("invite did not return token")
	}

	body, _ := json.Marshal(map[string]string{
		"token":    token,
		"password": password,
	})
	rec = e.request(http.MethodPost, "/api/auth/activate", string(body), nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("activate user %s status=%d body=%s", username, rec.Code, rec.Body.String())
	}
	recoveryKey, _ := decodeResponseMap(t, rec)["recovery_key"].(string)
	return userID, recoveryKey
}

func assertNoForbiddenAdminFields(t *testing.T, body string) {
	t.Helper()

	lower := strings.ToLower(body)
	for _, forbidden := range []string{
		"password_hash",
		"password_salt",
		"current_password",
		"new_password",
		"token_hash",
		"encrypted_master_key",
		"master_key_nonce",
		"kdf_salt",
		"recovery_encrypted_master_key",
		"recovery_key",
		"storage_key",
		"wrapped_dek",
	} {
		if strings.Contains(lower, forbidden) {
			t.Fatalf("response contains forbidden field/value %q: %s", forbidden, body)
		}
	}
}

func TestAdminUserManagementHTTPContract(t *testing.T) {
	env := newMultiUserAPITestEnv(t)
	aliceID, _ := env.createActiveUser(t, "alice", "AlicePassword123!")
	aliceCookie := env.login(t, "alice", "AlicePassword123!")

	rec := env.request(
		http.MethodPost,
		"/api/admin/users",
		`{"username":"charlie"}`,
		env.adminCookie,
	)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create pending charlie status=%d body=%s", rec.Code, rec.Body.String())
	}
	charlieID, _ := decodeResponseMap(t, rec)["id"].(string)
	if charlieID == "" {
		t.Fatal("create pending charlie did not return id")
	}

	// Authentication and ADMIN authorization.
	if rec := env.request(http.MethodGet, "/api/admin/users", "", nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated list users status = %d", rec.Code)
	}
	for _, endpoint := range []struct {
		method string
		path   string
		body   string
	}{
		{http.MethodGet, "/api/admin/users", ""},
		{http.MethodGet, "/api/admin/users/" + aliceID, ""},
		{http.MethodPatch, "/api/admin/users/" + aliceID + "/status", `{"status":"DISABLED"}`},
		{http.MethodPost, "/api/admin/users/" + aliceID + "/revoke-sessions", ""},
	} {
		rec := env.request(endpoint.method, endpoint.path, endpoint.body, aliceCookie)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("USER %s %s status=%d, want 403", endpoint.method, endpoint.path, rec.Code)
		}
	}

	// Default list pagination metadata.
	rec = env.request(
		http.MethodGet,
		"/api/admin/users",
		"",
		env.adminCookie,
	)
	if rec.Code != http.StatusOK {
		t.Fatalf("default list users status=%d body=%s", rec.Code, rec.Body.String())
	}
	defaultList := decodeResponseMap(t, rec)
	if defaultList["limit"] != float64(20) || defaultList["offset"] != float64(0) {
		t.Fatalf("unexpected default pagination metadata: %v", defaultList)
	}
	assertNoForbiddenAdminFields(t, rec.Body.String())

	// List with bounded pagination and safe account metadata only.
	rec = env.request(
		http.MethodGet,
		"/api/admin/users?limit=1&offset=0",
		"",
		env.adminCookie,
	)
	if rec.Code != http.StatusOK {
		t.Fatalf("list users status=%d body=%s", rec.Code, rec.Body.String())
	}
	assertNoForbiddenAdminFields(t, rec.Body.String())
	list := decodeResponseMap(t, rec)
	if list["limit"] != float64(1) || list["offset"] != float64(0) {
		t.Fatalf("unexpected pagination metadata: %v", list)
	}
	if total, _ := list["total"].(float64); total < 2 {
		t.Fatalf("list total = %v, want >=2", list["total"])
	}
	users, ok := list["users"].([]any)
	if !ok || len(users) != 1 {
		t.Fatalf("list users payload = %v", list["users"])
	}
	listed, _ := users[0].(map[string]any)
	for _, field := range []string{
		"id",
		"username",
		"role",
		"status",
		"disabled_at",
		"created_at",
		"updated_at",
	} {
		if _, exists := listed[field]; !exists {
			t.Fatalf("list user missing field %q: %v", field, listed)
		}
	}
	if strings.Contains(rec.Body.String(), "password") ||
		strings.Contains(rec.Body.String(), "salt") {
		t.Fatalf("list users leaked credential fields: %s", rec.Body.String())
	}

	for _, query := range []string{
		"?limit=0",
		"?limit=101",
		"?limit=abc",
		"?offset=-1",
		"?offset=abc",
	} {
		rec := env.request(http.MethodGet, "/api/admin/users"+query, "", env.adminCookie)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("invalid pagination %q status=%d", query, rec.Code)
		}
	}

	// Detail endpoint.
	rec = env.request(
		http.MethodGet,
		"/api/admin/users/"+aliceID,
		"",
		env.adminCookie,
	)
	if rec.Code != http.StatusOK {
		t.Fatalf("get user status=%d body=%s", rec.Code, rec.Body.String())
	}
	assertNoForbiddenAdminFields(t, rec.Body.String())
	detail := decodeResponseMap(t, rec)
	if detail["id"] != aliceID || detail["role"] != "USER" || detail["status"] != "ACTIVE" {
		t.Fatalf("unexpected user detail: %v", detail)
	}
	if detail["disabled_at"] != nil {
		t.Fatalf("active user disabled_at = %v", detail["disabled_at"])
	}
	if rec := env.request(
		http.MethodGet,
		"/api/admin/users/missing",
		"",
		env.adminCookie,
	); rec.Code != http.StatusNotFound {
		t.Fatalf("missing user detail status = %d", rec.Code)
	}
	rec = env.request(
		http.MethodGet,
		"/api/admin/users/"+env.adminID,
		"",
		env.adminCookie,
	)
	if rec.Code != http.StatusOK {
		t.Fatalf("Admin detail status=%d body=%s", rec.Code, rec.Body.String())
	}
	adminDetail := decodeResponseMap(t, rec)
	if adminDetail["id"] != env.adminID ||
		adminDetail["role"] != "ADMIN" ||
		adminDetail["status"] != "ACTIVE" {
		t.Fatalf("unexpected Admin detail: %v", adminDetail)
	}
	assertNoForbiddenAdminFields(t, rec.Body.String())

	// PENDING -> ACTIVE is rejected unless activation completes through an
	// invitation.
	rec = env.request(
		http.MethodPatch,
		"/api/admin/users/"+charlieID+"/status",
		`{"status":"ACTIVE"}`,
		env.adminCookie,
	)
	if rec.Code != http.StatusConflict {
		t.Fatalf(
			"PENDING -> ACTIVE status=%d body=%s",
			rec.Code,
			rec.Body.String(),
		)
	}

	// Status validation, Admin protection, and invalid transitions.
	for _, body := range []string{
		`{"status":"PENDING"}`,
		`{"status":""}`,
		`{"status":"DISABLED","role":"ADMIN"}`,
		`not-json`,
	} {
		rec := env.request(
			http.MethodPatch,
			"/api/admin/users/"+aliceID+"/status",
			body,
			env.adminCookie,
		)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("invalid status body %q status=%d", body, rec.Code)
		}
	}
	rec = env.request(
		http.MethodPatch,
		"/api/admin/users/"+env.adminID+"/status",
		`{"status":"DISABLED"}`,
		env.adminCookie,
	)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("disable Admin status = %d body=%s", rec.Code, rec.Body.String())
	}
	rec = env.request(
		http.MethodPost,
		"/api/admin/users/"+env.adminID+"/revoke-sessions",
		"",
		env.adminCookie,
	)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("revoke Admin sessions status = %d body=%s", rec.Code, rec.Body.String())
	}

	// Disable Alice: revokes sessions, sets disabled_at, locks her Vault only.
	rec = env.request(
		http.MethodPatch,
		"/api/admin/users/"+aliceID+"/status",
		`{"status":"DISABLED"}`,
		env.adminCookie,
	)
	if rec.Code != http.StatusOK {
		t.Fatalf("disable alice status=%d body=%s", rec.Code, rec.Body.String())
	}
	assertNoForbiddenAdminFields(t, rec.Body.String())
	disabled := decodeResponseMap(t, rec)
	if disabled["status"] != "DISABLED" || disabled["disabled_at"] == nil {
		t.Fatalf("unexpected disabled response: %v", disabled)
	}
	if revoked, _ := disabled["revoked_sessions"].(float64); revoked < 1 {
		t.Fatalf("disable revoked_sessions = %v", disabled["revoked_sessions"])
	}
	if rec := env.request(http.MethodGet, "/api/auth/protected", "", aliceCookie); rec.Code != http.StatusUnauthorized {
		t.Fatalf("disabled Alice session status = %d", rec.Code)
	}
	if rec := env.request(
		http.MethodPost,
		"/api/auth/login",
		`{"username":"alice","password":"AlicePassword123!"}`,
		nil,
	); rec.Code != http.StatusUnauthorized {
		t.Fatalf("disabled Alice login status = %d", rec.Code)
	}
	if rec := env.request(http.MethodGet, "/api/admin/users", "", env.adminCookie); rec.Code != http.StatusOK {
		t.Fatalf("Admin session affected by disabling Alice: %d", rec.Code)
	}

	// Re-enable Alice: old session stays revoked, fresh login is allowed.
	rec = env.request(
		http.MethodPatch,
		"/api/admin/users/"+aliceID+"/status",
		`{"status":"ACTIVE"}`,
		env.adminCookie,
	)
	if rec.Code != http.StatusOK {
		t.Fatalf("enable alice status=%d body=%s", rec.Code, rec.Body.String())
	}
	enabled := decodeResponseMap(t, rec)
	if enabled["status"] != "ACTIVE" || enabled["disabled_at"] != nil {
		t.Fatalf("unexpected enabled response: %v", enabled)
	}
	if rec := env.request(http.MethodGet, "/api/auth/protected", "", aliceCookie); rec.Code != http.StatusUnauthorized {
		t.Fatalf("old Alice session restored after enable: %d", rec.Code)
	}
	aliceCookie = env.login(t, "alice", "AlicePassword123!")
	aliceCookie2 := env.login(t, "alice", "AlicePassword123!")

	// Revoke all Alice sessions; Admin session remains valid. An empty JSON
	// object is accepted, while malformed JSON is rejected.
	rec = env.request(
		http.MethodPost,
		"/api/admin/users/"+aliceID+"/revoke-sessions",
		`not-json`,
		env.adminCookie,
	)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf(
			"malformed revoke body status=%d body=%s",
			rec.Code,
			rec.Body.String(),
		)
	}
	rec = env.request(
		http.MethodPost,
		"/api/admin/users/"+aliceID+"/revoke-sessions",
		`{}`,
		env.adminCookie,
	)
	if rec.Code != http.StatusOK {
		t.Fatalf("revoke sessions status=%d body=%s", rec.Code, rec.Body.String())
	}
	revoked := decodeResponseMap(t, rec)
	if revoked["user_id"] != aliceID {
		t.Fatalf("revoke user_id = %v", revoked["user_id"])
	}
	if count, _ := revoked["revoked_sessions"].(float64); count < 2 {
		t.Fatalf("revoke count = %v, want >=2", revoked["revoked_sessions"])
	}
	if rec := env.request(http.MethodGet, "/api/auth/protected", "", aliceCookie); rec.Code != http.StatusUnauthorized {
		t.Fatalf("Alice session 1 after revoke status = %d", rec.Code)
	}
	if rec := env.request(http.MethodGet, "/api/auth/protected", "", aliceCookie2); rec.Code != http.StatusUnauthorized {
		t.Fatalf("Alice session 2 after revoke status = %d", rec.Code)
	}
	if rec := env.request(http.MethodGet, "/api/admin/users", "", env.adminCookie); rec.Code != http.StatusOK {
		t.Fatalf("Admin session after target revoke status = %d", rec.Code)
	}
	if rec := env.request(
		http.MethodPost,
		"/api/admin/users/missing/revoke-sessions",
		"",
		env.adminCookie,
	); rec.Code != http.StatusNotFound {
		t.Fatalf("revoke missing user status = %d", rec.Code)
	}
}

func TestChangePasswordHTTPContractAndCookieExpiry(t *testing.T) {
	env := newMultiUserAPITestEnv(t)
	aliceID, _ := env.createActiveUser(t, "alice", "AlicePassword123!")
	aliceCookie1 := env.login(t, "alice", "AlicePassword123!")
	aliceCookie2 := env.login(t, "alice", "AlicePassword123!")

	if rec := env.request(
		http.MethodPost,
		"/api/auth/change-password",
		`{"current_password":"AlicePassword123!","new_password":"AliceNewPassword123!"}`,
		nil,
	); rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated change-password status = %d", rec.Code)
	}

	// The server derives the target user from the session; client-supplied
	// user_id is rejected as an unknown field.
	for _, body := range []string{
		`{"current_password":"AlicePassword123!","new_password":"short"}`,
		`{"current_password":"","new_password":"AliceNewPassword123!"}`,
		`{"current_password":"AlicePassword123!","new_password":"AliceNewPassword123!","user_id":"` + env.adminID + `"}`,
		`not-json`,
	} {
		rec := env.request(
			http.MethodPost,
			"/api/auth/change-password",
			body,
			aliceCookie1,
		)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("invalid change-password body %q status=%d", body, rec.Code)
		}
	}

	rec := env.request(
		http.MethodPost,
		"/api/auth/change-password",
		`{"current_password":"WrongPassword123!","new_password":"AliceNewPassword123!"}`,
		aliceCookie1,
	)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("wrong current password status=%d body=%s", rec.Code, rec.Body.String())
	}
	if rec := env.request(http.MethodGet, "/api/auth/protected", "", aliceCookie1); rec.Code != http.StatusNoContent {
		t.Fatalf("failed change-password revoked session: %d", rec.Code)
	}

	rec = env.request(
		http.MethodPost,
		"/api/auth/change-password",
		`{"current_password":"AlicePassword123!","new_password":"AliceNewPassword123!"}`,
		aliceCookie1,
	)
	if rec.Code != http.StatusOK {
		t.Fatalf("change-password status=%d body=%s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("change-password Cache-Control = %q", rec.Header().Get("Cache-Control"))
	}
	assertNoForbiddenAdminFields(t, rec.Body.String())

	var expired *http.Cookie
	for _, cookie := range rec.Result().Cookies() {
		if cookie.Name == sessionCookieName {
			expired = cookie
		}
	}
	if expired == nil || expired.Value != "" || expired.MaxAge >= 0 {
		t.Fatalf("change-password did not expire session cookie: %+v", expired)
	}

	if rec := env.request(http.MethodGet, "/api/auth/protected", "", aliceCookie1); rec.Code != http.StatusUnauthorized {
		t.Fatalf("session 1 after password change status = %d", rec.Code)
	}
	if rec := env.request(http.MethodGet, "/api/auth/protected", "", aliceCookie2); rec.Code != http.StatusUnauthorized {
		t.Fatalf("session 2 after password change status = %d", rec.Code)
	}
	if rec := env.request(http.MethodGet, "/api/admin/users", "", env.adminCookie); rec.Code != http.StatusOK {
		t.Fatalf("Admin session affected by Alice password change: %d", rec.Code)
	}
	if rec := env.request(
		http.MethodPost,
		"/api/auth/login",
		`{"username":"alice","password":"AlicePassword123!"}`,
		nil,
	); rec.Code != http.StatusUnauthorized {
		t.Fatalf("old password login status = %d", rec.Code)
	}
	newCookie := env.login(t, "alice", "AliceNewPassword123!")
	if rec := env.request(http.MethodGet, "/api/auth/protected", "", newCookie); rec.Code != http.StatusNoContent {
		t.Fatalf("new password session status = %d", rec.Code)
	}

	// Audit event is visible to Admin and to the owning user.
	rec = env.request(http.MethodGet, "/api/audit?limit=100", "", env.adminCookie)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "user.password_change") {
		t.Fatalf("admin audit missing password change: status=%d body=%s", rec.Code, rec.Body.String())
	}
	rec = env.request(http.MethodGet, "/api/audit?limit=100", "", newCookie)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "user.password_change") {
		t.Fatalf("user audit missing own password change: status=%d body=%s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "AlicePassword123!") ||
		strings.Contains(rec.Body.String(), "AliceNewPassword123!") {
		t.Fatalf("audit response leaked passwords: %s", rec.Body.String())
	}

	var stored struct {
		status string
	}
	if err := env.db.QueryRow(`
		SELECT status FROM users WHERE id = ?
	`, aliceID).Scan(&stored.status); err != nil {
		t.Fatal(err)
	}
	if stored.status != "ACTIVE" {
		t.Fatalf("Alice status after password change = %q", stored.status)
	}
}

func TestAuditHTTPVisibilityAndSecrecy(t *testing.T) {
	env := newMultiUserAPITestEnv(t)
	aliceID, _ := env.createActiveUser(t, "alice", "AlicePassword123!")
	aliceCookie := env.login(t, "alice", "AlicePassword123!")

	rec := env.request(
		http.MethodPost,
		"/api/admin/users",
		`{"username":"charlie"}`,
		env.adminCookie,
	)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create charlie status=%d", rec.Code)
	}
	charlieID, _ := decodeResponseMap(t, rec)["id"].(string)

	const (
		privateName    = "private-report.pdf"
		privateContent = "confidential plaintext"
		privateSecret  = "SuperSecretPassword123!"
		privateToken   = "raw-session-token"
	)
	if _, err := env.db.Exec(`
		INSERT INTO audit_logs (
			action,
			actor,
			details_json,
			actor_user_id,
			target_user_id
		)
		VALUES (?, ?, ?, ?, ?)
	`,
		"file.download",
		aliceID,
		`{
			"resource_type": "file",
			"resource_id": "opaque-file-id",
			"status": "ok",
			"revoked_sessions": 1,
			"name": "`+privateName+`",
			"filename": "`+privateName+`",
			"content": "`+privateContent+`",
			"password": "`+privateSecret+`",
			"token": "`+privateToken+`"
		}`,
		aliceID,
		aliceID,
	); err != nil {
		t.Fatal(err)
	}

	if rec := env.request(http.MethodGet, "/api/audit", "", nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated audit status = %d", rec.Code)
	}
	if rec := env.request(http.MethodGet, "/api/audit?limit=0", "", env.adminCookie); rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid audit limit status = %d", rec.Code)
	}
	if rec := env.request(http.MethodGet, "/api/audit?limit=101", "", env.adminCookie); rec.Code != http.StatusBadRequest {
		t.Fatalf("oversized audit limit status = %d", rec.Code)
	}

	rec = env.request(http.MethodGet, "/api/audit?limit=100", "", env.adminCookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("Admin audit status=%d body=%s", rec.Code, rec.Body.String())
	}
	adminBody := rec.Body.String()
	for _, forbidden := range []string{
		privateName,
		privateContent,
		privateSecret,
		privateToken,
		"password_hash",
		privateName,
		"octet-stream",
		"storage_key",
		"wrapped_dek",
	} {
		if strings.Contains(adminBody, forbidden) {
			t.Fatalf("Admin audit leaked %q: %s", forbidden, adminBody)
		}
	}
	if !strings.Contains(adminBody, "file.download") ||
		!strings.Contains(adminBody, "opaque-file-id") {
		t.Fatalf("Admin audit missing safe crafted event metadata: %s", adminBody)
	}

	rec = env.request(http.MethodGet, "/api/audit?limit=100", "", aliceCookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("USER audit status=%d body=%s", rec.Code, rec.Body.String())
	}
	userBody := rec.Body.String()
	for _, forbidden := range []string{
		privateName,
		privateContent,
		privateSecret,
		privateToken,
		charlieID,
		"charlie",
	} {
		if strings.Contains(userBody, forbidden) {
			t.Fatalf("USER audit leaked %q: %s", forbidden, userBody)
		}
	}
	var auditPage struct {
		Events []struct {
			Action       string         `json:"action"`
			ActorUserID  *string        `json:"actor_user_id"`
			TargetUserID *string        `json:"target_user_id"`
			Details      map[string]any `json:"details"`
		} `json:"events"`
		Limit  int `json:"limit"`
		Offset int `json:"offset"`
		Total  int `json:"total"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &auditPage); err != nil {
		t.Fatalf("decode USER audit: %v", err)
	}
	if auditPage.Limit != 100 || auditPage.Offset != 0 || auditPage.Total == 0 {
		t.Fatalf("unexpected USER audit pagination: %+v", auditPage)
	}
	for _, event := range auditPage.Events {
		if (event.ActorUserID == nil || *event.ActorUserID != aliceID) &&
			(event.TargetUserID == nil || *event.TargetUserID != aliceID) {
			t.Fatalf("USER saw unrelated audit event: %+v", event)
		}
		if event.Action == "file.download" {
			if event.Details["status"] != "ok" ||
				event.Details["revoked_sessions"] != float64(1) {
				t.Fatalf("safe details missing: %+v", event.Details)
			}
			for _, forbidden := range []string{
				"name",
				"filename",
				"content",
				"password",
				"token",
			} {
				if _, exists := event.Details[forbidden]; exists {
					t.Fatalf("USER audit leaked detail %q: %+v", forbidden, event.Details)
				}
			}
		}
	}
}

func TestAdminDisableHTTPRollbackAndGenericError(t *testing.T) {
	env := newMultiUserAPITestEnv(t)
	aliceID, _ := env.createActiveUser(t, "alice", "AlicePassword123!")
	aliceCookie := env.login(t, "alice", "AlicePassword123!")

	if _, err := env.db.Exec(`
		CREATE TRIGGER fail_disable_audit_http
		BEFORE INSERT ON audit_logs
		WHEN NEW.action = 'user.disable'
		BEGIN
			SELECT RAISE(ABORT, 'forced internal audit failure');
		END;
	`); err != nil {
		t.Fatal(err)
	}

	rec := env.request(
		http.MethodPatch,
		"/api/admin/users/"+aliceID+"/status",
		`{"status":"DISABLED"}`,
		env.adminCookie,
	)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("disable rollback status=%d body=%s", rec.Code, rec.Body.String())
	}
	lowerBody := strings.ToLower(rec.Body.String())
	for _, leaked := range []string{
		"forced",
		"trigger",
		"audit",
		"sqlite",
		"alicepassword",
	} {
		if strings.Contains(lowerBody, leaked) {
			t.Fatalf("error response leaked %q: %s", leaked, rec.Body.String())
		}
	}

	var status string
	var disabledAt string
	if err := env.db.QueryRow(`
		SELECT status, COALESCE(disabled_at, '') FROM users WHERE id = ?
	`, aliceID).Scan(&status, &disabledAt); err != nil {
		t.Fatal(err)
	}
	if status != "ACTIVE" || disabledAt != "" {
		t.Fatalf("failed disable changed account status=%q disabled_at=%q", status, disabledAt)
	}
	if rec := env.request(http.MethodGet, "/api/auth/protected", "", aliceCookie); rec.Code != http.StatusNoContent {
		t.Fatalf("failed disable revoked Alice session: %d", rec.Code)
	}
	var auditCount int
	if err := env.db.QueryRow(`
		SELECT COUNT(*) FROM audit_logs
		WHERE action = 'user.disable' AND target_user_id = ?
	`, aliceID).Scan(&auditCount); err != nil {
		t.Fatal(err)
	}
	if auditCount != 0 {
		t.Fatalf("failed disable wrote audit rows: %d", auditCount)
	}
}

func TestChangePasswordHTTPRollbackAndGenericError(t *testing.T) {
	env := newMultiUserAPITestEnv(t)
	aliceID, _ := env.createActiveUser(t, "alice", "AlicePassword123!")
	aliceCookie := env.login(t, "alice", "AlicePassword123!")

	var passwordHashBefore string
	if err := env.db.QueryRow(`
		SELECT password_hash FROM users WHERE id = ?
	`, aliceID).Scan(&passwordHashBefore); err != nil {
		t.Fatal(err)
	}

	if _, err := env.db.Exec(`
		CREATE TRIGGER fail_password_change_http
		BEFORE UPDATE ON vault_metadata
		WHEN NEW.user_id = '` + aliceID + `'
		BEGIN
			SELECT RAISE(ABORT, 'forced internal vault failure');
		END;
	`); err != nil {
		t.Fatal(err)
	}

	rec := env.request(
		http.MethodPost,
		"/api/auth/change-password",
		`{"current_password":"AlicePassword123!","new_password":"AliceNewPassword123!"}`,
		aliceCookie,
	)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("password change rollback status=%d body=%s", rec.Code, rec.Body.String())
	}
	lowerBody := strings.ToLower(rec.Body.String())
	for _, leaked := range []string{
		"forced",
		"trigger",
		"vault_metadata",
		"sqlite",
		"alicepassword",
		"alicenewpassword",
	} {
		if strings.Contains(lowerBody, leaked) {
			t.Fatalf("error response leaked %q: %s", leaked, rec.Body.String())
		}
	}
	if setCookie := rec.Header().Get("Set-Cookie"); setCookie != "" {
		t.Fatalf("failed password change set cookie: %s", setCookie)
	}
	if rec := env.request(http.MethodGet, "/api/auth/protected", "", aliceCookie); rec.Code != http.StatusNoContent {
		t.Fatalf("failed password change revoked session: %d", rec.Code)
	}

	var passwordHashAfter string
	if err := env.db.QueryRow(`
		SELECT password_hash FROM users WHERE id = ?
	`, aliceID).Scan(&passwordHashAfter); err != nil {
		t.Fatal(err)
	}
	if passwordHashAfter != passwordHashBefore {
		t.Fatal("failed password change did not roll back password verifier")
	}
	if rec := env.request(
		http.MethodPost,
		"/api/auth/login",
		`{"username":"alice","password":"AlicePassword123!"}`,
		nil,
	); rec.Code != http.StatusOK {
		t.Fatalf("old password login after failed change status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestPendingUserStatusHTTPConflictAndIdempotentStatus(t *testing.T) {
	env := newMultiUserAPITestEnv(t)
	rec := env.request(
		http.MethodPost,
		"/api/admin/users",
		`{"username":"pending-user"}`,
		env.adminCookie,
	)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create pending status=%d body=%s", rec.Code, rec.Body.String())
	}
	pendingID, _ := decodeResponseMap(t, rec)["id"].(string)

	// PENDING -> ACTIVE is rejected; DISABLED -> ACTIVE for a never-activated
	// account returns it to PENDING.
	if rec := env.request(
		http.MethodPatch,
		"/api/admin/users/"+pendingID+"/status",
		`{"status":"ACTIVE"}`,
		env.adminCookie,
	); rec.Code != http.StatusConflict {
		t.Fatalf("pending -> active status=%d body=%s", rec.Code, rec.Body.String())
	}
	rec = env.request(
		http.MethodPatch,
		"/api/admin/users/"+pendingID+"/status",
		`{"status":"DISABLED"}`,
		env.adminCookie,
	)
	if rec.Code != http.StatusOK {
		t.Fatalf("pending -> disabled status=%d body=%s", rec.Code, rec.Body.String())
	}
	disabled := decodeResponseMap(t, rec)
	disabledAt, _ := disabled["disabled_at"].(string)
	if disabled["status"] != "DISABLED" || disabledAt == "" {
		t.Fatalf("unexpected pending disable response: %v", disabled)
	}

	// Repeating the same status is idempotent.
	rec = env.request(
		http.MethodPatch,
		"/api/admin/users/"+pendingID+"/status",
		`{"status":"DISABLED"}`,
		env.adminCookie,
	)
	if rec.Code != http.StatusOK {
		t.Fatalf("idempotent disable status=%d body=%s", rec.Code, rec.Body.String())
	}
	repeated := decodeResponseMap(t, rec)
	if repeated["disabled_at"] != disabledAt || repeated["revoked_sessions"] != float64(0) {
		t.Fatalf("idempotent disable response changed: %v", repeated)
	}
	var disableAuditCount int
	if err := env.db.QueryRow(`
		SELECT COUNT(*) FROM audit_logs
		WHERE action = 'user.disable' AND target_user_id = ?
	`, pendingID).Scan(&disableAuditCount); err != nil {
		t.Fatal(err)
	}
	if disableAuditCount != 1 {
		t.Fatalf("idempotent disable audit count = %d, want 1", disableAuditCount)
	}

	rec = env.request(
		http.MethodPatch,
		"/api/admin/users/"+pendingID+"/status",
		`{"status":"ACTIVE"}`,
		env.adminCookie,
	)
	if rec.Code != http.StatusOK {
		t.Fatalf("disabled pending -> active status=%d body=%s", rec.Code, rec.Body.String())
	}
	enabled := decodeResponseMap(t, rec)
	if enabled["status"] != "PENDING" || enabled["disabled_at"] != nil {
		t.Fatalf("unexpected pending re-enable response: %v", enabled)
	}
}
