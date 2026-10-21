package httpapi

import (
	"context"
	"net"
	"net/http"
)

type User struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Type string `json:"type"`
}

const userContextKey ctxKey = 100

func userFromContext(ctx context.Context) (User, bool) {
	u, ok := ctx.Value(userContextKey).(User)
	return u, ok
}

func identityMiddleware(dev bool) middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/api/v1/health" {
				next.ServeHTTP(w, r)
				return
			}
			if !isLoopback(r.RemoteAddr) {
				writeError(w, http.StatusForbidden, "E_FORBIDDEN", "仅允许本机访问")
				return
			}
			idValues := r.Header.Values("Ugreen-User-ID")
			if dev && len(idValues) == 0 {
				idValues = r.Header.Values("X-Debug-User-ID")
			}
			if len(idValues) != 1 || idValues[0] == "" {
				writeError(w, http.StatusForbidden, "E_FORBIDDEN", "身份不可信")
				return
			}
			u := User{
				ID:   idValues[0],
				Name: r.Header.Get("Ugreen-User-Name"),
				Type: r.Header.Get("Ugreen-User-Type"),
			}
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), userContextKey, u)))
		})
	}
}

func isLoopback(remote string) bool {
	host, _, err := net.SplitHostPort(remote)
	if err != nil {
		return false
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
