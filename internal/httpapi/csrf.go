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
			// 双提交：Cookie 与请求头一致即通过。Cookie 缺失时（某些宿主/WebView
			// 不转发 Cookie），退化为校验令牌由本服务签发且在有效期内。
			h := r.Header.Get("X-CSRF-Token")
			if h == "" {
				writeError(w, http.StatusForbidden, "E_CSRF", "CSRF 校验失败")
				return
			}
			if c, err := r.Cookie(csrfCookieName); err == nil && c.Value != "" {
				if subtle.ConstantTimeCompare([]byte(h), []byte(c.Value)) != 1 {
					writeError(w, http.StatusForbidden, "E_CSRF", "CSRF 校验失败")
					return
				}
			} else if !issuedTokens.Valid(h) {
				writeError(w, http.StatusForbidden, "E_CSRF", "CSRF 校验失败")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func issueCSRF(w http.ResponseWriter, r *http.Request, cfg config.Config) string {
	// 复用浏览器带来的令牌（不轮换，避免多标签页互相失效），并登记为已签发。
	if c, err := r.Cookie(csrfCookieName); err == nil && len(c.Value) >= 32 {
		issuedTokens.Add(c.Value)
		return c.Value
	}
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	token := base64.RawURLEncoding.EncodeToString(b)
	issuedTokens.Add(token)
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
