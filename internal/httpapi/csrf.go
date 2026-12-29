package httpapi

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"net/http"
	"os"
	"strings"

	"github.com/yw1573/mixia-vault/internal/config"
	"github.com/yw1573/mixia-vault/internal/users"
)

const csrfCookiePrefix = "mixia_csrf"

// csrfCookieName 返回按用户区分的 Cookie 名（mixia_csrf_<sha256(uid) 前 8 位十六进制>）。
// 同一浏览器切换不同用户时各用户的 Cookie 互不覆盖；用户 ID 本身不进入名字。
func csrfCookieName(userID string) string {
	sum := sha256.Sum256([]byte(userID))
	return csrfCookiePrefix + "_" + hex.EncodeToString(sum[:4])
}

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
			u, ok := userFromContext(r.Context())
			if !ok {
				writeError(w, http.StatusForbidden, "E_CSRF", "CSRF 校验失败")
				return
			}
			h := r.Header.Get("X-CSRF-Token")
			if h == "" {
				writeError(w, http.StatusForbidden, "E_CSRF", "CSRF 校验失败")
				return
			}
			// 令牌必须是本服务签发给当前用户的：其他用户的令牌一律无效，
			// 不因缺少 Cookie（WebView/宿主不转发 Cookie 的场景）而放宽。
			if !issuedTokens.Valid(h, u.ID) {
				writeError(w, http.StatusForbidden, "E_CSRF", "CSRF 校验失败")
				return
			}
			// 双提交：该用户的 Cookie 存在时还要求与请求头一致，作为额外的同源约束。
			if c, err := r.Cookie(csrfCookieName(u.ID)); err == nil && c.Value != "" {
				if subtle.ConstantTimeCompare([]byte(h), []byte(c.Value)) != 1 {
					writeError(w, http.StatusForbidden, "E_CSRF", "CSRF 校验失败")
					return
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}

func issueCSRF(w http.ResponseWriter, r *http.Request, cfg config.Config) string {
	u, _ := userFromContext(r.Context())
	name := csrfCookieName(u.ID)
	// 复用本用户已签发且在有效期内的令牌（不轮换，避免多标签页互相失效）。
	if c, err := r.Cookie(name); err == nil && issuedTokens.Valid(c.Value, u.ID) {
		return c.Value
	}
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	token := base64.RawURLEncoding.EncodeToString(b)
	issuedTokens.Add(token, u.ID)
	http.SetCookie(w, &http.Cookie{
		Name:     name,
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
