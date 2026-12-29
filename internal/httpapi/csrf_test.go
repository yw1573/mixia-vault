package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/yw1573/mixia-vault/internal/config"
	"github.com/yw1573/mixia-vault/internal/session"
	"github.com/yw1573/mixia-vault/internal/users"
)

type fakeStatus struct {
	st  VaultStatus
	got string
}

func (f *fakeStatus) Status(userID string) VaultStatus {
	f.got = userID
	return f.st
}

func newCSRFTestServer() http.Handler {
	s := New(config.Config{DataDir: "x", CookieSecure: false})
	s.SetStatusProvider(&fakeStatus{})
	return s.Handler()
}

func validToken() string {
	return strings.Repeat("t", 43)
}

// TestCSRFHeaderOnlyWhenCookieMissing 覆盖 WebView/宿主不转发 Cookie 的场景：
// 请求头携带 /context 签发过的令牌、但无 Cookie 时，写操作应当放行；
// 伪造令牌仍返回 403。
func TestCSRFHeaderOnlyWhenCookieMissing(t *testing.T) {
	h := newTestHTTP(t)
	csrf := h.context(t, "u1")
	if csrf == "" {
		t.Fatal("missing csrf token")
	}

	// 无 Cookie、头带已签发令牌 → 放行
	req, _ := http.NewRequest(http.MethodPost, h.ts.URL+"/api/v1/vault/lock", nil)
	req.RemoteAddr = "127.0.0.1:1234"
	req.Header.Set("Ugreen-User-ID", "u1")
	req.Header.Set("X-CSRF-Token", csrf)
	rec := httptest.NewRecorder()
	h.ts.Config.Handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("header-only token status = %d, body=%s", rec.Code, rec.Body.String())
	}

	// 伪造令牌 → 403
	req2, _ := http.NewRequest(http.MethodPost, h.ts.URL+"/api/v1/vault/lock", nil)
	req2.RemoteAddr = "127.0.0.1:1234"
	req2.Header.Set("Ugreen-User-ID", "u1")
	req2.Header.Set("X-CSRF-Token", strings.Repeat("x", 43))
	rec2 := httptest.NewRecorder()
	h.ts.Config.Handler.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusForbidden {
		t.Fatalf("forged token status = %d, want 403", rec2.Code)
	}
}

func contextRequest() *http.Request {
	req := httptest.NewRequest(http.MethodGet, "/api/v1/context", nil)
	req.RemoteAddr = "127.0.0.1:1234"
	req.Header.Set("Ugreen-User-ID", "u1")
	return req
}

type contextBody struct {
	User              User        `json:"user"`
	Vault             VaultStatus `json:"vault"`
	CSRFToken         string      `json:"csrfToken"`
	IdleTimeoutSecond int         `json:"idleTimeoutSeconds"`
}

func decodeContext(t *testing.T, rec *httptest.ResponseRecorder) contextBody {
	t.Helper()
	var body contextBody
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode body %q: %v", rec.Body.String(), err)
	}
	return body
}

func TestContextIssuesCSRF(t *testing.T) {
	h := newCSRFTestServer()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, contextRequest())
	if rec.Code != 200 {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	cookies := rec.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatal("missing csrf cookie")
	}
	c := cookies[0]
	if c.Name != csrfCookieName("u1") {
		t.Fatalf("cookie name = %q", c.Name)
	}
	if len(c.Value) < 32 {
		t.Fatalf("cookie value too short: %q", c.Value)
	}
	if c.Path != "/" {
		t.Fatalf("cookie path = %q", c.Path)
	}
	if c.SameSite != http.SameSiteStrictMode {
		t.Fatalf("cookie same-site = %v", c.SameSite)
	}
	body := decodeContext(t, rec)
	if body.CSRFToken != c.Value {
		t.Fatalf("body token = %q, cookie = %q", body.CSRFToken, c.Value)
	}
	if body.User.ID != "u1" {
		t.Fatalf("user = %+v", body.User)
	}
	if body.IdleTimeoutSecond != 0 {
		t.Fatalf("idle = %d", body.IdleTimeoutSecond)
	}
}

func TestContextIdleTimeout(t *testing.T) {
	s := New(config.Config{DataDir: "x", IdleTimeout: 90 * time.Second})
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, contextRequest())
	if body := decodeContext(t, rec); body.IdleTimeoutSecond != 90 {
		t.Fatalf("idle = %d, want 90", body.IdleTimeoutSecond)
	}
}

// TestContextIdleTimeoutFollowsSessionManager 断言 /context 返回当前生效的超时
// （设置页修改后的值），而不是环境变量初值。
func TestContextIdleTimeoutFollowsSessionManager(t *testing.T) {
	s := New(config.Config{DataDir: "x", IdleTimeout: 90 * time.Second})
	mgr := session.NewManager(90*time.Second, time.Now)
	s.SetSessionManager(mgr)
	mgr.SetIdle(300 * time.Second)
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, contextRequest())
	if body := decodeContext(t, rec); body.IdleTimeoutSecond != 300 {
		t.Fatalf("idle = %d, want 300", body.IdleTimeoutSecond)
	}
}

func TestContextReusesValidCookie(t *testing.T) {
	h := newCSRFTestServer()
	// 第一次 /context 为 u1 签发令牌（无 Cookie 进入）。
	first := httptest.NewRecorder()
	h.ServeHTTP(first, contextRequest())
	token := decodeContext(t, first).CSRFToken
	if token == "" {
		t.Fatal("missing issued token")
	}

	req := contextRequest()
	req.AddCookie(&http.Cookie{Name: csrfCookieName("u1"), Value: token})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if body := decodeContext(t, rec); body.CSRFToken != token {
		t.Fatalf("token rotated: %q", body.CSRFToken)
	}
	if len(rec.Result().Cookies()) != 0 {
		t.Fatalf("unexpected Set-Cookie: %v", rec.Result().Cookies())
	}
}

// TestContextDoesNotReuseUnissuedOrForeignCookie 断言浏览器自带的未签发的
// Cookie 值不会被登记复用，也会被轮换为新令牌。
func TestContextDoesNotReuseUnissuedOrForeignCookie(t *testing.T) {
	h := newCSRFTestServer()
	req := contextRequest()
	req.AddCookie(&http.Cookie{Name: csrfCookieName("u1"), Value: validToken()})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	body := decodeContext(t, rec)
	if body.CSRFToken == validToken() || len(body.CSRFToken) < 32 {
		t.Fatalf("token = %q", body.CSRFToken)
	}
	cookies := rec.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatal("missing rotated cookie")
	}
	if cookies[0].Value != body.CSRFToken {
		t.Fatalf("cookie = %q, body = %q", cookies[0].Value, body.CSRFToken)
	}
}

func TestContextRotatesShortCookie(t *testing.T) {
	h := newCSRFTestServer()
	req := contextRequest()
	req.AddCookie(&http.Cookie{Name: csrfCookieName("u1"), Value: "short"})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	body := decodeContext(t, rec)
	if body.CSRFToken == "short" || len(body.CSRFToken) < 32 {
		t.Fatalf("token = %q", body.CSRFToken)
	}
	cookies := rec.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatal("missing rotated cookie")
	}
	if cookies[0].Value != body.CSRFToken {
		t.Fatalf("cookie = %q, body = %q", cookies[0].Value, body.CSRFToken)
	}
}

// TestCSRFTokenBoundToUser 断言用户 A 的 CSRF 令牌不能用于用户 B 的写请求：
// 无论是否携带 Cookie（含伪造同名/同值 Cookie），都返回 403。
func TestCSRFTokenBoundToUser(t *testing.T) {
	h := newTestHTTP(t)
	tokenA := h.context(t, "u1")
	if tokenA == "" {
		t.Fatal("missing token for u1")
	}

	writeAs := func(userID string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/vault/lock", nil)
		req.RemoteAddr = "127.0.0.1:1234"
		req.Header.Set("Ugreen-User-ID", userID)
		req.Header.Set("X-CSRF-Token", tokenA)
		for _, c := range cookies {
			req.AddCookie(c)
		}
		rec := httptest.NewRecorder()
		h.ts.Config.Handler.ServeHTTP(rec, req)
		return rec
	}

	// u2 仅凭请求头使用 u1 的令牌 → 拒绝。
	if rec := writeAs("u2"); rec.Code != http.StatusForbidden {
		t.Fatalf("u2 header-only with u1 token: status=%d body=%s", rec.Code, rec.Body.String())
	}
	assertErrorJSON(t, writeAs("u2"), "E_CSRF")
	// u2 同时伪造同名 Cookie（值恰好等于 u1 令牌）→ 仍拒绝。
	if rec := writeAs("u2", &http.Cookie{Name: csrfCookieName("u2"), Value: tokenA}); rec.Code != http.StatusForbidden {
		t.Fatalf("u2 with matching fake cookie: status=%d body=%s", rec.Code, rec.Body.String())
	}
	// u1 自己使用仍然有效。
	if rec := writeAs("u1", &http.Cookie{Name: csrfCookieName("u1"), Value: tokenA}); rec.Code != http.StatusOK {
		t.Fatalf("u1 with own token: status=%d body=%s", rec.Code, rec.Body.String())
	}

	// u2 的 /context 即使带着与 u1 相同值的 Cookie 也不复用，签发给 u2 自己的新令牌。
	req := httptest.NewRequest(http.MethodGet, "/api/v1/context", nil)
	req.RemoteAddr = "127.0.0.1:1234"
	req.Header.Set("Ugreen-User-ID", "u2")
	req.AddCookie(&http.Cookie{Name: csrfCookieName("u2"), Value: tokenA})
	rec2 := httptest.NewRecorder()
	h.ts.Config.Handler.ServeHTTP(rec2, req)
	body := decodeContext(t, rec2)
	if body.CSRFToken == tokenA || body.CSRFToken == "" {
		t.Fatalf("u2 token = %q, must be a fresh token", body.CSRFToken)
	}
}

func TestContextCookieSecureFlag(t *testing.T) {
	t.Run("https request sets Secure", func(t *testing.T) {
		s := New(config.Config{DataDir: "x", CookieSecure: true})
		rec := httptest.NewRecorder()
		req := contextRequest()
		req.Header.Set("X-Forwarded-Proto", "https")
		s.Handler().ServeHTTP(rec, req)
		cookies := rec.Result().Cookies()
		if len(cookies) == 0 {
			t.Fatal("missing cookie")
		}
		if !cookies[0].Secure {
			t.Fatal("cookie should be Secure over HTTPS")
		}
		if cookies[0].HttpOnly {
			t.Fatal("cookie must be readable by JS")
		}
	})

	t.Run("plain http request omits Secure", func(t *testing.T) {
		s := New(config.Config{DataDir: "x", CookieSecure: true})
		rec := httptest.NewRecorder()
		s.Handler().ServeHTTP(rec, contextRequest())
		cookies := rec.Result().Cookies()
		if len(cookies) == 0 {
			t.Fatal("missing cookie")
		}
		if cookies[0].Secure {
			t.Fatal("cookie must not be Secure over plain HTTP, browsers would drop it")
		}
	})

	t.Run("explicit disable wins", func(t *testing.T) {
		s := New(config.Config{DataDir: "x", CookieSecure: false})
		rec := httptest.NewRecorder()
		req := contextRequest()
		req.Header.Set("X-Forwarded-Proto", "https")
		s.Handler().ServeHTTP(rec, req)
		cookies := rec.Result().Cookies()
		if len(cookies) == 0 {
			t.Fatal("missing cookie")
		}
		if cookies[0].Secure {
			t.Fatal("cookie should not be Secure when explicitly disabled")
		}
	})
}

func TestContextUsesStatusProvider(t *testing.T) {
	status := &fakeStatus{st: VaultStatus{Exists: true, Unlocked: true, EntryCount: 3, GroupCount: 2}}
	s := New(config.Config{DataDir: "x"})
	s.SetStatusProvider(status)
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, contextRequest())
	body := decodeContext(t, rec)
	if status.got != "u1" {
		t.Fatalf("provider user = %q", status.got)
	}
	if body.Vault != status.st {
		t.Fatalf("vault = %+v", body.Vault)
	}
}

func TestContextWithoutStatusProvider(t *testing.T) {
	s := New(config.Config{DataDir: "x"})
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, contextRequest())
	if body := decodeContext(t, rec); body.Vault != (VaultStatus{}) {
		t.Fatalf("vault = %+v", body.Vault)
	}
}

func TestContextDetectsVaultFile(t *testing.T) {
	dir := t.TempDir()
	uid := "u1"
	path, err := users.VaultPath(dir, uid)
	if err != nil {
		t.Fatal(err)
	}
	if err := users.EnsureUserDir(path); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("kdbx"), 0o600); err != nil {
		t.Fatal(err)
	}
	s := New(config.Config{DataDir: dir})
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, contextRequest())
	if body := decodeContext(t, rec); !body.Vault.Exists {
		t.Fatalf("vault = %+v, want exists", body.Vault)
	}
}

func TestContextRequiresIdentity(t *testing.T) {
	s := New(config.Config{DataDir: "x"})
	req := httptest.NewRequest(http.MethodGet, "/api/v1/context", nil)
	req.RemoteAddr = "192.0.2.10:1234"
	req.Header.Set("Ugreen-User-ID", "u1")
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d", rec.Code)
	}
	assertErrorJSON(t, rec, "E_FORBIDDEN")
}

func TestWriteRequiresCSRF(t *testing.T) {
	h := newCSRFTestServer()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/vault/lock", nil)
	req.RemoteAddr = "127.0.0.1:1234"
	req.Header.Set("Ugreen-User-ID", "u1")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d", rec.Code)
	}
	assertErrorJSON(t, rec, "E_CSRF")
}

func TestWriteRejectsMismatchedCSRF(t *testing.T) {
	h := newCSRFTestServer()
	token := validToken()
	issuedTokens.Add(token, "u1")
	req := httptest.NewRequest(http.MethodPost, "/api/v1/vault/lock", nil)
	req.RemoteAddr = "127.0.0.1:1234"
	req.Header.Set("Ugreen-User-ID", "u1")
	req.AddCookie(&http.Cookie{Name: csrfCookieName("u1"), Value: token})
	req.Header.Set("X-CSRF-Token", strings.Repeat("z", 43))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d", rec.Code)
	}
	assertErrorJSON(t, rec, "E_CSRF")
}

func TestWriteAcceptsMatchingCSRF(t *testing.T) {
	var reached bool
	h := chain(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		reached = true
		w.WriteHeader(http.StatusNoContent)
	}), identityMiddleware(), csrfMiddleware(config.Config{}))
	token := validToken()
	issuedTokens.Add(token, "u1")
	req := httptest.NewRequest(http.MethodPost, "/api/v1/vault/lock", nil)
	req.RemoteAddr = "127.0.0.1:1234"
	req.Header.Set("Ugreen-User-ID", "u1")
	req.AddCookie(&http.Cookie{Name: csrfCookieName("u1"), Value: token})
	req.Header.Set("X-CSRF-Token", token)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent || !reached {
		t.Fatalf("status = %d, reached = %v, body = %s", rec.Code, reached, rec.Body.String())
	}
}

func TestCSRFExemptsHealth(t *testing.T) {
	h := newCSRFTestServer()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/health", nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d", rec.Code)
	}
}

func TestCSRFAllowsGETWithoutToken(t *testing.T) {
	h := csrfMiddleware(config.Config{})(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodHead, "/anything", nil))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d", rec.Code)
	}
}

func TestCSRFEmptyCookieValue(t *testing.T) {
	h := csrfMiddleware(config.Config{})(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	req := httptest.NewRequest(http.MethodPost, "/anything", nil)
	req.AddCookie(&http.Cookie{Name: csrfCookieName("u1"), Value: ""})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d", rec.Code)
	}
}

func TestVaultFileExistsRejectsEmptyUID(t *testing.T) {
	if vaultFileExists(t.TempDir(), "") {
		t.Fatal("empty uid should not have a vault")
	}
}

// TestVaultFileExistsParityWithUsersPath 保证 httpapi 与 users 包的库路径规则一致。
func TestVaultFileExistsParityWithUsersPath(t *testing.T) {
	dir := t.TempDir()
	path, err := users.VaultPath(dir, "parity")
	if err != nil {
		t.Fatal(err)
	}
	if err := users.EnsureUserDir(path); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("kdbx"), 0o600); err != nil {
		t.Fatal(err)
	}
	if !vaultFileExists(dir, "parity") {
		t.Fatal("vaultFileExists did not find file created via users.VaultPath")
	}
	if vaultFileExists(dir, "other") {
		t.Fatal("vaultFileExists found unrelated user's vault")
	}
}
