package httpapi

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"net/http"
	"os"
	"strings"

	"github.com/yw1573/mixia-vault/internal/config"
	"github.com/yw1573/mixia-vault/internal/users"
)

const csrfCookieName = "mixia_csrf"

type VaultStatus struct {
	Exists     bool `json:"exists"`
	Unlocked   bool `json:"unlocked"`
	EntryCount int  `json:"entryCount"`
	GroupCount int  `json:"groupCount"`
}

type vaultStatusProvider interface {
	Status(userID string) VaultStatus
}

func csrfMiddleware(cfg config.Config) middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodGet || r.Method == http.MethodHead || r.URL.Path == "/api/v1/health" {
				next.ServeHTTP(w, r)
				return
			}
			c, err := r.Cookie(csrfCookieName)
			if err != nil || c.Value == "" {
				writeError(w, http.StatusForbidden, "E_CSRF", "CSRF 校验失败")
				return
			}
			h := r.Header.Get("X-CSRF-Token")
			if subtle.ConstantTimeCompare([]byte(h), []byte(c.Value)) != 1 {
				writeError(w, http.StatusForbidden, "E_CSRF", "CSRF 校验失败")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func issueCSRF(w http.ResponseWriter, r *http.Request, cfg config.Config) string {
	if c, err := r.Cookie(csrfCookieName); err == nil && len(c.Value) >= 32 {
		return c.Value
	}
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	token := base64.RawURLEncoding.EncodeToString(b)
	http.SetCookie(w, &http.Cookie{
		Name:     csrfCookieName,
		Value:    token,
		Path:     "/",
		Secure:   secureCookie(cfg, r),
		SameSite: http.SameSiteStrictMode,
	})
	return token
}

// secureCookie 仅在实际使用 HTTPS 时设置 Secure 标志。
// UGOS 可能通过 HTTP 提供应用页面，此时 Secure Cookie 会被浏览器丢弃，
// 导致 CSRF 双提交失败；HTTPS（直连 TLS 或网关转发 X-Forwarded-Proto）时保持 Secure。
func secureCookie(cfg config.Config, r *http.Request) bool {
	if !cfg.CookieSecure {
		return false
	}
	if r.TLS != nil {
		return true
	}
	return strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}

// vaultFileExists 按 users.VaultPath 推导库文件并检查存在性。
func vaultFileExists(dataDir, uid string) bool {
	path, err := users.VaultPath(dataDir, uid)
	if err != nil {
		return false
	}
	_, err = os.Stat(path)
	return err == nil
}
