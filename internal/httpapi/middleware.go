package httpapi

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"net/http"
	"runtime/debug"
	"strconv"
	"time"
)

type middleware func(http.Handler) http.Handler

func chain(h http.Handler, ms ...middleware) http.Handler {
	for i := len(ms) - 1; i >= 0; i-- {
		h = ms[i](h)
	}
	return h
}

type ctxKey int

const requestIDKey ctxKey = iota

func requestIDMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b := make([]byte, 8)
		var id string
		if _, err := rand.Read(b); err != nil {
			id = strconv.FormatInt(time.Now().UnixNano(), 16)
		} else {
			id = hex.EncodeToString(b)
		}
		w.Header().Set("X-Request-ID", id)
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), requestIDKey, id)))
	})
}

func recoverMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if err := recover(); err != nil {
				slog.Error("panic", "path", r.URL.Path, "err", err, "stack", string(debug.Stack()))
				writeError(w, http.StatusInternalServerError, "E_INTERNAL", "内部错误")
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func maxBodyMiddleware(n int64) middleware { return bodyLimitMiddleware(n, n) }

// bodyLimitMiddleware 对一般请求使用 defaultLimit，对库导入使用 importLimit
// （导入文件上限 64 MiB，不能被通用的 1 MiB 限制拦截）。
func bodyLimitMiddleware(defaultLimit, importLimit int64) middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			limit := defaultLimit
			if r.Method == http.MethodPost {
				switch r.URL.Path {
				case "/api/v1/vault/import":
					limit = importLimit
				case "/api/v1/import/csv":
					limit = maxCSVImportBytes
				}
			}
			r.Body = http.MaxBytesReader(w, r.Body, limit)
			next.ServeHTTP(w, r)
		})
	}
}

func securityHeadersMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy",
			"default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; connect-src 'self'; base-uri 'self'")
		next.ServeHTTP(w, r)
	})
}
