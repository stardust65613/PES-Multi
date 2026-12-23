package middleware

import (
	"net/http"
	"net/url"
	"strings"
)

type CSRFMiddleware struct {
	allowedOrigins map[string]struct{}
}

func NewCSRFMiddleware(origins ...string) (*CSRFMiddleware, error) {
	if len(origins) == 0 {
		return nil, http.ErrNotSupported
	}

	allowedOrigins := make(map[string]struct{}, len(origins))
	for _, origin := range origins {
		parsed, err := url.Parse(origin)
		if err != nil {
			return nil, err
		}

		if (parsed.Scheme != "https" && parsed.Scheme != "http") ||
			parsed.Host == "" ||
			parsed.User != nil ||
			(parsed.Path != "" && parsed.Path != "/") ||
			parsed.RawQuery != "" ||
			parsed.Fragment != "" {
			return nil, http.ErrNotSupported
		}

		allowedOrigins[parsed.Scheme+"://"+parsed.Host] = struct{}{}
	}

	return &CSRFMiddleware{
		allowedOrigins: allowedOrigins,
	}, nil
}

func (m *CSRFMiddleware) Protect(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
			next.ServeHTTP(w, r)
			return
		}

		origin := strings.TrimSpace(r.Header.Get("Origin"))
		if _, ok := m.allowedOrigins[origin]; origin == "" || !ok {
			http.Error(w, "Forbidden: invalid origin", http.StatusForbidden)
			return
		}

		if r.Header.Get("X-PES-Request") != "1" {
			http.Error(w, "Forbidden: missing request header", http.StatusForbidden)
			return
		}

		if strings.EqualFold(r.Header.Get("Sec-Fetch-Site"), "cross-site") {
			http.Error(w, "Forbidden: cross-site request", http.StatusForbidden)
			return
		}

		next.ServeHTTP(w, r)
	})
}
