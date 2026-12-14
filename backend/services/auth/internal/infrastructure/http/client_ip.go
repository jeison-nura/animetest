package http

import (
	"net"
	"net/http"
	"strings"

	"mnglib/auth/internal/app"
)

// ClientIPMiddleware takes the address the gateway appended to X-Forwarded-For.
// Auth is only reachable through the gateway, so the last entry is its peer.
// shortcut: behind one more proxy every client shares that proxy's address; read one hop further then.
func ClientIPMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ip, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil {
			ip = r.RemoteAddr
		}
		if forwarded := r.Header.Get("X-Forwarded-For"); forwarded != "" {
			hops := strings.Split(forwarded, ",")
			ip = strings.TrimSpace(hops[len(hops)-1])
		}
		next.ServeHTTP(w, r.WithContext(app.WithClientIP(r.Context(), ip)))
	})
}

func clientIP(r *http.Request) string { return app.ClientIP(r.Context()) }
