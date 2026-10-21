package httpapi

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"net/http"
	"os"
	"path/filepath"

	"github.com/yw1573/mixia-vault/internal/config"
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
		Secure:   cfg.CookieSecure,
		SameSite: http.SameSiteStrictMode,
	})
	return token
}

// vaultFileExists 按 dataDir/users/<sha256(uid)>/vault.kdbx 推导库文件并检查存在性。
// users 包尚未引入，Task 5 落地后改为调用 users.VaultPath。
func vaultFileExists(dataDir, uid string) bool {
	if uid == "" {
		return false
	}
	sum := sha256.Sum256([]byte(uid))
	path := filepath.Join(dataDir, "users", hex.EncodeToString(sum[:]), "vault.kdbx")
	_, err := os.Stat(path)
	return err == nil
}
