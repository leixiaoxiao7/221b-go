package server

import (
	"net/http"
	"slices"
	"strings"
)

var devCORSOrigins = []string{
	"http://127.0.0.1:5173",
	"http://localhost:5173",
}

// DevCORSFilter allows browser calls from the Vite dev server.
func DevCORSFilter() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			origin := r.Header.Get("Origin")
			if origin != "" && slices.Contains(devCORSOrigins, origin) {
				w.Header().Set("Access-Control-Allow-Origin", origin)
				w.Header().Set("Vary", "Origin")
				w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
				w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, Accept")
			}
			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// IsDevCORSOrigin reports whether origin is allowed for CORS.
func IsDevCORSOrigin(origin string) bool {
	return slices.Contains(devCORSOrigins, strings.TrimSpace(origin))
}
