package middleware

import "net/http"

// RequireAdmin authorizes ADMIN-only endpoints using the trusted user record
// loaded by RequireSession. It must be nested inside RequireSession.
func (m *SessionMiddleware) RequireAdmin(
	next http.Handler,
) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, ok := UserFromContext(r.Context())
		if !ok || user == nil || user.ID == "" {
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
			return
		}

		if user.Role != "ADMIN" {
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		}

		// RequireSession already rejects non-ACTIVE stored users through its
		// session query. Keep this guard for callers that construct users
		// directly while still accepting tests/fakes with an unset status.
		if user.Status != "" && user.Status != "ACTIVE" {
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		}

		next.ServeHTTP(w, r)
	})
}
