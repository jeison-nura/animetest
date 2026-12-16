package http

import (
	"net"
	"net/http"

	"mnglib/auth/internal/app"
)

// ClientIPMiddleware takes the client address the gateway resolved. Auth is only
// reachable through the gateway, which overwrites whatever the client sent.
func ClientIPMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ip := r.Header.Get("X-Client-IP")
		if ip == "" {
			host, _, err := net.SplitHostPort(r.RemoteAddr)
			if err != nil {
				host = r.RemoteAddr
			}
			ip = host
		}
		next.ServeHTTP(w, r.WithContext(app.WithClientIP(r.Context(), ip)))
	})
}

func clientIP(r *http.Request) string { return app.ClientIP(r.Context()) }
