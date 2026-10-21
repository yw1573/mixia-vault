# mixia-vault 后端实施计划

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 交付可在绿联 NAS 上运行的 Go 后端，支持多用户、KDBX 4.0 建库/开库/保存/锁定/导入/导出，并通过 `/api/v1` 提供分组、条目、搜索与密码生成 API。

**Architecture:** 单进程 Go HTTP 服务，只监听 `127.0.0.1:31573`；身份来自系统网关注入头；每个用户一份内存解锁态，库文件按用户哈希存放；KDBX 读写由 gokeepasslib 封装，保存采用原子写与 bak 备份。

**Tech Stack:** Go 1.25+、标准库 `net/http`、`gokeepasslib/v3 v3.7.0`、`log/slog`、Go `testing`。

**Spec:** `docs/superpowers/specs/2026-10-21-mixia-vault-design.md`

## Global Constraints

- 模块路径：`github.com/yw1573/mixia-vault`。
- 目标平台：Linux amd64 / arm64；`CGO_ENABLED=0`。
- V0.01 只支持 **Argon2d**；打开 Argon2id 库必须返回 `E_UNSUPPORTED_KDF`。
- 默认创建：KDBX **4.0** + Argon2d + **AES-256**；必须显式设置 `CipherID` 与 16 字节 IV。
- 服务只监听 `127.0.0.1`；身份头 `Ugreen-User-ID` 必须恰好出现一次。
- 所有 API 路径以 `/api/v1` 开头；错误响应统一为 `{"error":{"code":"E_XXX","message":"..."}}`。
- 日志禁止出现主密码、条目密码、备注、KDBX 密钥、KDF 输出、请求/响应体。
- 保存必须原子：备份 → 临时文件 → fsync → rename → fsync 目录。
- 测试覆盖率 ≥80%，所有测试必须可通过 `go test ./... -race`。
- 每个任务先写失败测试，再写最小实现，最后提交。

---

## 文件结构

```
go.mod
cmd/mixiavault/main.go
internal/config/config.go
internal/config/config_test.go
internal/httpapi/server.go
internal/httpapi/middleware.go
internal/httpapi/identity.go
internal/httpapi/csrf.go
internal/httpapi/handlers_vault.go
internal/httpapi/handlers_groups.go
internal/httpapi/handlers_entries.go
internal/httpapi/handlers_password.go
internal/httpapi/errors.go
internal/httpapi/testhelpers_test.go
internal/session/manager.go
internal/session/manager_test.go
internal/users/paths.go
internal/users/paths_test.go
internal/vault/kdbx.go
internal/vault/atomic.go
internal/vault/atomic_linux.go
internal/vault/atomic_other.go
internal/vault/kdbxheader.go
internal/vault/groups.go
internal/vault/entries.go
internal/vault/model.go
internal/vault/kdbx_test.go
internal/secure/generator.go
internal/secure/generator_test.go
internal/secure/zero.go
```

---

### Task 1: 项目骨架与配置

**Files:**
- Create: `go.mod`
- Create: `internal/config/config.go`
- Test: `internal/config/config_test.go`
- Create: `internal/secure/zero.go`
- Test: `internal/secure/zero_test.go`

**Interfaces:**
- Produces: `config.Config{Addr, DataDir, LogDir, IdleTimeout, CookieSecure, DevInsecureHeaders}`
- Produces: `config.Load() (Config, error)`

- [ ] **Step 1: 写失败测试**

`internal/config/config_test.go`：

```go
package config

import (
	"testing"
	"time"
)

func TestLoadDefaults(t *testing.T) {
	t.Setenv("UGAPP_DATA_DIR", t.TempDir())
	t.Setenv("UGAPP_LOG_DIR", "")
	t.Setenv("IDLE_TIMEOUT_SECONDS", "")
	t.Setenv("COOKIE_SECURE", "")

	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Addr != "127.0.0.1:31573" {
		t.Fatalf("addr = %q", cfg.Addr)
	}
	if cfg.IdleTimeout != 10*time.Minute {
		t.Fatalf("idle = %v", cfg.IdleTimeout)
	}
	if !cfg.CookieSecure {
		t.Fatal("cookie secure should default true")
	}
}

func TestLoadRejectsInvalidIdleTimeout(t *testing.T) {
	t.Setenv("UGAPP_DATA_DIR", t.TempDir())
	t.Setenv("IDLE_TIMEOUT_SECONDS", "abc")
	if _, err := Load(); err == nil {
		t.Fatal("expected error")
	}
}
```

- [ ] **Step 2: 运行测试确认失败**

Run: `go test ./internal/config -v`
Expected: FAIL，提示 `undefined: Load`。

- [ ] **Step 3: 写最小实现**

`go.mod`：

```go
module github.com/yw1573/mixia-vault

go 1.25.0

require github.com/tobischo/gokeepasslib/v3 v3.7.0
```

`internal/config/config.go`：

```go
package config

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

type Config struct {
	Addr               string
	DataDir            string
	LogDir             string
	IdleTimeout        time.Duration
	CookieSecure       bool
	DevInsecureHeaders bool
}

func Load() (Config, error) {
	cfg := Config{
		Addr:         "127.0.0.1:31573",
		DataDir:      os.Getenv("UGAPP_DATA_DIR"),
		LogDir:       os.Getenv("UGAPP_LOG_DIR"),
		IdleTimeout:  10 * time.Minute,
		CookieSecure: true,
	}
	if cfg.DataDir == "" {
		cfg.DataDir = "data"
	}
	if v := os.Getenv("IDLE_TIMEOUT_SECONDS"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 60 {
			return Config{}, fmt.Errorf("invalid IDLE_TIMEOUT_SECONDS %q", v)
		}
		cfg.IdleTimeout = time.Duration(n) * time.Second
	}
	if v := os.Getenv("COOKIE_SECURE"); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			return Config{}, fmt.Errorf("invalid COOKIE_SECURE %q", v)
		}
		cfg.CookieSecure = b
	}
	if v := os.Getenv("DEV_INSECURE_HEADERS"); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			return Config{}, fmt.Errorf("invalid DEV_INSECURE_HEADERS %q", v)
		}
		cfg.DevInsecureHeaders = b
	}
	return cfg, nil
}
```

`internal/secure/zero.go`：

```go
package secure

func Zero(b []byte) {
	for i := range b {
		b[i] = 0
	}
}
```

`internal/secure/zero_test.go`：

```go
package secure

import "testing"

func TestZero(t *testing.T) {
	b := []byte("secret")
	Zero(b)
	for _, c := range b {
		if c != 0 {
			t.Fatalf("not zeroed: %q", b)
		}
	}
}
```

- [ ] **Step 4: 运行测试确认通过**

Run: `go test ./internal/config ./internal/secure -v`
Expected: PASS。

- [ ] **Step 5: 提交**

```bash
git add go.mod internal/config internal/secure
git commit -m "feat(config): 添加后端配置、默认值与敏感字节清零"
```

---

### Task 2: HTTP 骨架、健康检查与优雅退出

**Files:**
- Create: `internal/httpapi/server.go`
- Create: `internal/httpapi/middleware.go`
- Create: `internal/httpapi/errors.go`
- Test: `internal/httpapi/server_test.go`
- Create: `cmd/mixiavault/main.go`
- Test: `cmd/mixiavault/main_test.go`

**Interfaces:**
- Consumes: `config.Config`
- Produces: `httpapi.New(cfg config.Config) *Server`
- Produces: `(*Server).Handler() http.Handler`
- Produces: `runServer(ctx context.Context, cfg config.Config) error`

- [ ] **Step 1: 写健康检查失败测试**

`internal/httpapi/server_test.go`：

```go
package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/yw1573/mixia-vault/internal/config"
)

func TestHealth(t *testing.T) {
	s := New(config.Config{DataDir: t.TempDir()})
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/health", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), `"ok"`) {
		t.Fatalf("body = %s", rec.Body.String())
	}
}
```

- [ ] **Step 2: 运行测试确认失败**

Run: `go test ./internal/httpapi -run TestHealth -v`
Expected: FAIL，`undefined: New`。

- [ ] **Step 3: 写最小实现**

`internal/httpapi/server.go`：

```go
package httpapi

import (
	"encoding/json"
	"net/http"

	"github.com/yw1573/mixia-vault/internal/config"
)

type Server struct {
	cfg config.Config
	mux *http.ServeMux
}

func New(cfg config.Config) *Server {
	s := &Server{cfg: cfg, mux: http.NewServeMux()}
	s.mux.HandleFunc("GET /api/v1/health", s.handleHealth)
	return s
}

func (s *Server) Handler() http.Handler {
	return chain(s.mux,
		recoverMiddleware,
		requestIDMiddleware,
		maxBodyMiddleware(1<<20),
		securityHeadersMiddleware,
	)
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
```

`internal/httpapi/errors.go`：

```go
package httpapi

import "net/http"

type apiError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]apiError{"error": {Code: code, Message: message}})
}
```

`internal/httpapi/middleware.go`：

```go
package httpapi

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/http"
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
		_, _ = rand.Read(b)
		id := hex.EncodeToString(b)
		w.Header().Set("X-Request-ID", id)
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), requestIDKey, id)))
	})
}

func recoverMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if recover() != nil {
				writeError(w, http.StatusInternalServerError, "E_INTERNAL", "内部错误")
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func maxBodyMiddleware(n int64) middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			r.Body = http.MaxBytesReader(w, r.Body, n)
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
```

`cmd/mixiavault/main.go`：

```go
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/yw1573/mixia-vault/internal/config"
	"github.com/yw1573/mixia-vault/internal/httpapi"
)

func main() {
	if err := runServer(context.Background(), mustConfig()); err != nil {
		slog.Error("server stopped", "error", err)
		os.Exit(1)
	}
}

func mustConfig() config.Config {
	cfg, err := config.Load()
	if err != nil {
		panic(err)
	}
	return cfg
}

func runServer(ctx context.Context, cfg config.Config) error {
	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           httpapi.New(cfg).Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	ctx, stop := signal.NotifyContext(ctx, syscall.SIGTERM, os.Interrupt)
	defer stop()

	errCh := make(chan error, 1)
	go func() { errCh <- srv.ListenAndServe() }()

	select {
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 9*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			return err
		}
		return nil
	case err := <-errCh:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	}
}
```

- [ ] **Step 4: 运行测试确认通过**

Run: `go test ./internal/httpapi ./cmd/mixiavault -v`
Expected: PASS。

- [ ] **Step 5: 提交**

```bash
git add internal/httpapi cmd/mixiavault
git commit -m "feat(http): 添加服务骨架、健康检查与优雅退出"
```

---

### Task 3: 网关身份中间件

**Files:**
- Create: `internal/httpapi/identity.go`
- Test: `internal/httpapi/identity_test.go`

**Interfaces:**
- Produces: `type User struct { ID, Name, Type string }`
- Produces: `identityMiddleware(dev bool) middleware`
- Produces: `userFromContext(ctx context.Context) (User, bool)`

- [ ] **Step 1: 写失败测试**

`internal/httpapi/identity_test.go`：

```go
package httpapi

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestIdentityRequiresLoopback(t *testing.T) {
	h := identityMiddleware(false)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, _ := userFromContext(r.Context())
		writeJSON(w, 200, u)
	}))
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "192.0.2.10:1234"
	req.Header.Set("Ugreen-User-ID", "u1")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d", rec.Code)
	}
}

func TestIdentityRejectsDuplicateHeaders(t *testing.T) {
	h := identityMiddleware(false)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
	}))
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "127.0.0.1:1234"
	req.Header.Add("Ugreen-User-ID", "u1")
	req.Header.Add("Ugreen-User-ID", "u2")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d", rec.Code)
	}
}

func TestIdentityAcceptsLoopback(t *testing.T) {
	h := identityMiddleware(false)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, _ := userFromContext(r.Context())
		writeJSON(w, 200, u)
	}))
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "127.0.0.1:1234"
	req.Header.Set("Ugreen-User-ID", "u1")
	req.Header.Set("Ugreen-User-Name", "alice")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
}
```

- [ ] **Step 2: 运行测试确认失败**

Run: `go test ./internal/httpapi -run TestIdentity -v`
Expected: FAIL，`undefined: identityMiddleware`。

- [ ] **Step 3: 写最小实现**

`internal/httpapi/identity.go`：

```go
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
```

- [ ] **Step 4: 运行测试确认通过**

Run: `go test ./internal/httpapi -run TestIdentity -v`
Expected: PASS。

- [ ] **Step 5: 提交**

```bash
git add internal/httpapi/identity.go internal/httpapi/identity_test.go
git commit -m "feat(http): 添加网关身份中间件与重复头拒绝"
```

---

### Task 4: CSRF 与 `/context`

**Files:**
- Create: `internal/httpapi/csrf.go`
- Modify: `internal/httpapi/server.go`
- Test: `internal/httpapi/csrf_test.go`

**Interfaces:**
- Produces: `csrfMiddleware(cfg config.Config) middleware`
- Produces: `GET /api/v1/context` → `{user, vault, csrfToken}`
- Produces: `vaultStatusProvider interface { Status(userID string) VaultStatus }`

- [ ] **Step 1: 写失败测试**

`internal/httpapi/csrf_test.go`：

```go
package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/yw1573/mixia-vault/internal/config"
)

type fakeStatus struct{}

func (fakeStatus) Status(string) VaultStatus { return VaultStatus{} }

func newCSRFTestServer() http.Handler {
	s := New(config.Config{DataDir: "x", CookieSecure: false, DevInsecureHeaders: true})
	s.SetStatusProvider(fakeStatus{})
	return s.Handler()
}

func TestContextIssuesCSRF(t *testing.T) {
	h := newCSRFTestServer()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/context", nil)
	req.RemoteAddr = "127.0.0.1:1234"
	req.Header.Set("X-Debug-User-ID", "u1")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	if len(rec.Result().Cookies()) == 0 {
		t.Fatal("missing csrf cookie")
	}
	if !strings.Contains(rec.Body.String(), "csrfToken") {
		t.Fatalf("body = %s", rec.Body.String())
	}
}

func TestWriteRequiresCSRF(t *testing.T) {
	h := newCSRFTestServer()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/vault/lock", nil)
	req.RemoteAddr = "127.0.0.1:1234"
	req.Header.Set("X-Debug-User-ID", "u1")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d", rec.Code)
	}
}
```

- [ ] **Step 2: 运行测试确认失败**

Run: `go test ./internal/httpapi -run 'TestContext|TestWrite' -v`
Expected: FAIL，`undefined: SetStatusProvider` / 404。

- [ ] **Step 3: 写最小实现**

`internal/httpapi/csrf.go`：

```go
package httpapi

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"net/http"

	"github.com/yw1573/mixia-vault/internal/config"
)

const csrfCookieName = "mixia_csrf"

type VaultStatus struct {
	Exists    bool `json:"exists"`
	Unlocked  bool `json:"unlocked"`
	EntryCount int  `json:"entryCount"`
	GroupCount int  `json:"groupCount"`
}

type vaultStatusProvider interface {
	Status(userID string) VaultStatus
}

func csrfMiddleware(cfg config.Config) middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodGet || r.Method == http.MethodHead {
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
```

在 `server.go` 中补充：

```go
type Server struct {
	cfg    config.Config
	mux    *http.ServeMux
	status vaultStatusProvider
}

func (s *Server) SetStatusProvider(p vaultStatusProvider) { s.status = p }

func (s *Server) handleContext(w http.ResponseWriter, r *http.Request) {
	u, _ := userFromContext(r.Context())
	token := issueCSRF(w, r, s.cfg)
	st := VaultStatus{}
	if s.status != nil {
		st = s.status.Status(u.ID)
	}
	if path, err := users.VaultPath(s.cfg.DataDir, u.ID); err == nil {
		if _, err := os.Stat(path); err == nil {
			st.Exists = true
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"user":               u,
		"vault":              st,
		"csrfToken":          token,
		"idleTimeoutSeconds": int(s.cfg.IdleTimeout.Seconds()),
	})
}
```

在 `New` 中注册：

```go
s.mux.HandleFunc("GET /api/v1/context", s.handleContext)
```

在 `Handler` 的中间件链中加入身份与 CSRF（顺序：恢复 → requestID → body → 安全头 → 身份 → CSRF）：

```go
func (s *Server) Handler() http.Handler {
	return chain(s.mux,
		recoverMiddleware,
		requestIDMiddleware,
		maxBodyMiddleware(1<<20),
		securityHeadersMiddleware,
		identityMiddleware(s.cfg.DevInsecureHeaders),
		csrfMiddleware(s.cfg),
	)
}
```

- [ ] **Step 4: 运行测试确认通过**

Run: `go test ./internal/httpapi -run 'TestContext|TestWrite' -v`
Expected: PASS。

- [ ] **Step 5: 提交**

```bash
git add internal/httpapi
git commit -m "feat(http): 添加 CSRF 与上下文接口"
```

---

### Task 5: 用户路径与目录权限

**Files:**
- Create: `internal/users/paths.go`
- Test: `internal/users/paths_test.go`

**Interfaces:**
- Produces: `users.HashID(uid string) string`
- Produces: `users.VaultPath(dataDir, uid string) (string, error)`
- Produces: `users.EnsureUserDir(vaultPath string) error`

- [ ] **Step 1: 写失败测试**

`internal/users/paths_test.go`：

```go
package users

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestVaultPathStaysUnderDataDir(t *testing.T) {
	dir := t.TempDir()
	for _, uid := range []string{"u1", "../../etc", `..\..\windows`, "/abs/path"} {
		p, err := VaultPath(dir, uid)
		if err != nil {
			t.Fatal(err)
		}
		abs, _ := filepath.Abs(p)
		base, _ := filepath.Abs(dir)
		if !strings.HasPrefix(abs, base) {
			t.Fatalf("path escaped: %s", abs)
		}
	}
}

func TestVaultPathRejectsEmptyUID(t *testing.T) {
	if _, err := VaultPath(t.TempDir(), ""); err == nil {
		t.Fatal("expected error")
	}
}
```

- [ ] **Step 2: 运行测试确认失败**

Run: `go test ./internal/users -v`
Expected: FAIL，`undefined: VaultPath`。

- [ ] **Step 3: 写最小实现**

`internal/users/paths.go`：

```go
package users

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
)

func HashID(uid string) string {
	sum := sha256.Sum256([]byte(uid))
	return hex.EncodeToString(sum[:])
}

func VaultPath(dataDir, uid string) (string, error) {
	if uid == "" {
		return "", errors.New("empty user id")
	}
	return filepath.Join(dataDir, "users", HashID(uid), "vault.kdbx"), nil
}

func EnsureUserDir(vaultPath string) error {
	return os.MkdirAll(filepath.Dir(vaultPath), 0o700)
}
```

- [ ] **Step 4: 运行测试确认通过**

Run: `go test ./internal/users -v`
Expected: PASS。

- [ ] **Step 5: 提交**

```bash
git add internal/users
git commit -m "feat(users): 添加用户库路径与目录创建"
```

---

### Task 6: Vault 核心（创建/打开/保存/备份/锁定）

**Files:**
- Create: `internal/vault/model.go`
- Create: `internal/vault/kdbx.go`
- Create: `internal/vault/atomic.go`
- Create: `internal/vault/atomic_linux.go`
- Create: `internal/vault/atomic_other.go`
- Test: `internal/vault/kdbx_test.go`

**Interfaces:**
- Produces: `vault.Create(path string, password []byte, opts CreateOptions) (*DB, error)`
- Produces: `vault.Open(path string, password []byte) (*DB, error)`
- Produces: `(*DB).Save() error`
- Produces: `(*DB).Lock()`
- Produces: `(*DB).Baseline() Baseline`

- [ ] **Step 1: 写失败测试**

`internal/vault/kdbx_test.go`：

```go
package vault

import (
	"os"
	"path/filepath"
	"testing"
)

func testOptions() CreateOptions {
	return CreateOptions{Iterations: 1, MemoryBytes: 1 << 20, Parallelism: 1}
}

func TestCreateOpenSaveAndBackup(t *testing.T) {
	path := filepath.Join(t.TempDir(), "vault.kdbx")
	if _, err := Create(path, []byte("correct horse battery staple"), testOptions()); err != nil {
		t.Fatal(err)
	}
	db, err := Open(path, []byte("correct horse battery staple"))
	if err != nil {
		t.Fatal(err)
	}
	if db == nil {
		t.Fatal("nil db")
	}
	if err := db.Save(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path + ".bak"); err != nil {
		t.Fatalf("backup missing: %v", err)
	}
	db.Lock()
}

func TestOpenWrongPassword(t *testing.T) {
	path := filepath.Join(t.TempDir(), "vault.kdbx")
	if _, err := Create(path, []byte("correct horse battery staple"), testOptions()); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(path, []byte("wrong password")); err == nil {
		t.Fatal("expected error")
	}
}

func TestCreateKDBX41ChaCha20(t *testing.T) {
	path := filepath.Join(t.TempDir(), "vault.kdbx")
	opts := testOptions()
	opts.KDBXVersion = "4.1"
	opts.Cipher = "chacha20"
	if _, err := Create(path, []byte("correct horse battery staple"), opts); err != nil {
		t.Fatal(err)
	}
	db, err := Open(path, []byte("correct horse battery staple"))
	if err != nil {
		t.Fatal(err)
	}
	db.Lock()
}

func TestSaveConflict(t *testing.T) {
	path := filepath.Join(t.TempDir(), "vault.kdbx")
	db, err := Create(path, []byte("correct horse battery staple"), testOptions())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("external change"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := db.Save(); err != ErrConflict {
		t.Fatalf("err = %v", err)
	}
	db.Lock()
}
```

- [ ] **Step 2: 运行测试确认失败**

Run: `go test ./internal/vault -v`
Expected: FAIL，`undefined: Create`。

- [ ] **Step 3: 写最小实现**

`internal/vault/model.go`：

```go
package vault

import (
	"errors"
	"time"
)

type CreateOptions struct {
	KDBXVersion string
	Cipher      string
	Iterations  uint64
	MemoryBytes uint64
	Parallelism uint32
}

func DefaultCreateOptions() CreateOptions {
	return CreateOptions{
		KDBXVersion: "4.0",
		Cipher:      "aes256",
		Iterations:  3,
		MemoryBytes: 64 << 20,
		Parallelism: 2,
	}
}

type Baseline struct {
	Size   int64
	SHA256 [32]byte
}

type Group struct {
	UUID       string `json:"uuid"`
	Name       string `json:"name"`
	ParentUUID string `json:"parentUuid,omitempty"`
	Notes      string `json:"notes,omitempty"`
	IconID     int64  `json:"iconId"`
	CreatedAt  string `json:"createdAt"`
	ModifiedAt string `json:"modifiedAt"`
}

type EntrySummary struct {
	UUID         string `json:"uuid"`
	Title        string `json:"title"`
	Username     string `json:"username"`
	URL          string `json:"url"`
	GroupUUID    string `json:"groupUuid"`
	CreatedAt    string `json:"createdAt"`
	ModifiedAt   string `json:"modifiedAt"`
	LastAccessed string `json:"lastAccessedAt,omitempty"`
}

type EntryDetail struct {
	EntrySummary
	Password string `json:"password"`
	Notes    string `json:"notes"`
}

var (
	ErrWrongPassword       = errors.New("wrong password")
	ErrCorrupt             = errors.New("corrupt kdbx")
	ErrUnsupportedKDF      = errors.New("unsupported kdf")
	ErrUnsupportedContent  = errors.New("unsupported content")
	ErrConflict            = errors.New("vault changed externally")
	ErrVaultExists         = errors.New("vault already exists")
	ErrInvalidFormat       = errors.New("invalid kdbx format")
	ErrTooLarge            = errors.New("file too large")
)

func formatTime(t time.Time) string { return t.UTC().Format(time.RFC3339) }
```

`internal/vault/atomic.go`：

```go
package vault

import (
	"crypto/sha256"
	"io"
	"os"
	"path/filepath"
)

func computeBaseline(path string) (Baseline, error) {
	f, err := os.Open(path)
	if err != nil {
		return Baseline{}, err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return Baseline{}, err
	}
	var b Baseline
	b.Size = n
	copy(b.SHA256[:], h.Sum(nil))
	return b, nil
}

func writeAtomic(path string, write func(io.Writer) error) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".vault-*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return err
	}
	if err := write(tmp); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(name, path); err != nil {
		return err
	}
	return syncDir(dir)
}

func backupFile(path string) error {
	src, err := os.Open(path)
	if err != nil {
		return err
	}
	defer src.Close()
	return writeAtomic(path+".bak", func(w io.Writer) error {
		_, err := io.Copy(w, src)
		return err
	})
}
```

`internal/vault/atomic_linux.go`：

```go
//go:build linux

package vault

import "os"

func syncDir(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return f.Sync()
}
```

`internal/vault/atomic_other.go`：

```go
//go:build !linux

package vault

func syncDir(string) error { return nil }
```

`internal/vault/kdbx.go`：

```go
package vault

import (
	"crypto/rand"
	"errors"
	"io"
	"os"

	"github.com/tobischo/gokeepasslib/v3"
)

type DB struct {
	inner    *gokeepasslib.Database
	path     string
	baseline Baseline
}

func Create(path string, password []byte, opts CreateOptions) (*DB, error) {
	var db *gokeepasslib.Database
	if opts.KDBXVersion == "4.1" {
		db = gokeepasslib.NewDatabase(gokeepasslib.WithDatabaseKDBXVersion41())
	} else {
		db = gokeepasslib.NewDatabase(gokeepasslib.WithDatabaseKDBXVersion40())
	}
	db.Credentials = gokeepasslib.NewPasswordCredentials(string(password))
	fh := db.Header.FileHeaders
	fh.KdfParameters.UUID = gokeepasslib.KdfArgon2
	fh.KdfParameters.Iterations = opts.Iterations
	fh.KdfParameters.Memory = opts.MemoryBytes
	fh.KdfParameters.Parallelism = opts.Parallelism
	fh.CompressionFlags = gokeepasslib.GzipCompressionFlag
	ivLen := 16
	if opts.Cipher == "chacha20" {
		fh.CipherID = gokeepasslib.CipherChaCha20
		ivLen = 12
	} else {
		fh.CipherID = gokeepasslib.CipherAES
	}
	iv := make([]byte, ivLen)
	if _, err := rand.Read(iv); err != nil {
		return nil, err
	}
	fh.EncryptionIV = iv

	root := gokeepasslib.NewGroup()
	root.Name = "Root"
	db.Content.Root = &gokeepasslib.RootData{Groups: []gokeepasslib.Group{root}}

	v := &DB{inner: db, path: path}
	if err := v.saveNew(); err != nil {
		return nil, err
	}
	return v, nil
}

func Open(path string, password []byte) (*DB, error) {
	if err := inspectKDBXFile(path); err != nil {
		return nil, err
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	db := gokeepasslib.NewDatabase()
	db.Credentials = gokeepasslib.NewPasswordCredentials(string(password))
	if err := gokeepasslib.NewDecoder(f).Decode(db); err != nil {
		return nil, ErrWrongPassword
	}
	db.UnlockProtectedEntries()
	base, err := computeBaseline(path)
	if err != nil {
		return nil, err
	}
	return &DB{inner: db, path: path, baseline: base}, nil
}

func (db *DB) saveNew() error {
	return db.write()
}

func (db *DB) Save() error {
	if err := db.checkBaseline(); err != nil {
		return err
	}
	if err := backupFile(db.path); err != nil {
		return err
	}
	return db.write()
}

func (db *DB) checkBaseline() error {
	cur, err := computeBaseline(db.path)
	if err != nil {
		return ErrConflict
	}
	if cur != db.baseline {
		return ErrConflict
	}
	return nil
}

func (db *DB) write() error {
	if err := writeAtomic(db.path, func(w io.Writer) error {
		db.inner.LockProtectedEntries()
		defer db.inner.UnlockProtectedEntries()
		return gokeepasslib.NewEncoder(w).Encode(db.inner)
	}); err != nil {
		return err
	}
	base, err := computeBaseline(db.path)
	if err != nil {
		return err
	}
	db.baseline = base
	return nil
}

func (db *DB) Lock() {
	if db.inner == nil {
		return
	}
	db.inner.LockProtectedEntries()
	db.inner = nil
}

func (db *DB) Baseline() Baseline { return db.baseline }

func (db *DB) Path() string { return db.path }

var _ = errors.Is
```

- [ ] **Step 4: 运行测试确认通过**

Run: `go test ./internal/vault -v`
Expected: PASS；若 KDF 参数或 Cipher/IV 字段名不符，先运行 `go doc github.com/tobischo/gokeepasslib/v3.FileHeaders` 核对后修正，再重跑。

- [ ] **Step 5: 提交**

```bash
git add internal/vault
git commit -m "feat(vault): 添加 KDBX 创建、打开、保存与备份"
```

---

### Task 7: 导入/导出与 Argon2id 拒绝

**Files:**
- Create: `internal/vault/kdbxheader.go`
- Create: `internal/vault/compat.go`
- Modify: `internal/vault/kdbx.go`
- Test: `internal/vault/import_test.go`
- Test: `internal/vault/compat_test.go`

**Interfaces:**
- Produces: `vault.InspectKDBX(data []byte) error`
- Produces: `vault.Import(path string, r io.Reader, replace bool) error`
- Produces: `vault.Export(path string, w io.Writer) error`

- [ ] **Step 1: 写失败测试**

`internal/vault/import_test.go`：

```go
package vault

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestInspectRejectsArgon2id(t *testing.T) {
	data := append(kdbxSignature(), 0, 0, 4, 0)
	data = append(data, kdfArgon2idUUID...)
	if err := InspectKDBX(data); err != ErrUnsupportedKDF {
		t.Fatalf("err = %v", err)
	}
}

func TestImportExportRoundTrip(t *testing.T) {
	src := filepath.Join(t.TempDir(), "src.kdbx")
	if _, err := Create(src, []byte("correct horse battery staple"), testOptions()); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(t.TempDir(), "dst.kdbx")
	if err := Import(dst, bytes.NewReader(raw), false); err != nil {
		t.Fatal(err)
	}
	db, err := Open(dst, []byte("correct horse battery staple"))
	if err != nil {
		t.Fatal(err)
	}
	db.Lock()
}
```

- [ ] **Step 2: 运行测试确认失败**

Run: `go test ./internal/vault -run 'TestInspect|TestImport' -v`
Expected: FAIL，`undefined: InspectKDBX`。

- [ ] **Step 3: 写最小实现**

`internal/vault/kdbxheader.go`：

```go
package vault

import (
	"bytes"
	"encoding/binary"
	"io"
	"os"
)

var argon2idUUID = []byte{0xEF, 0x63, 0x6D, 0xDF, 0x8C, 0x29, 0x44, 0x4B, 0x91, 0xF7, 0xA9, 0xA4, 0x03, 0xE3, 0x0A, 0x0C}

func kdbxSignature() []byte {
	return []byte{0x03, 0xD9, 0xA2, 0x9A, 0x67, 0xFB, 0x4B, 0xB5}
}

func InspectKDBX(data []byte) error {
	if len(data) < 12 {
		return ErrInvalidFormat
	}
	if !bytes.Equal(data[:8], kdbxSignature()) {
		return ErrInvalidFormat
	}
	version := binary.LittleEndian.Uint32(data[8:12])
	if version>>16 != 4 {
		return ErrInvalidFormat
	}
	head := data
	if len(head) > 8192 {
		head = head[:8192]
	}
	if bytes.Contains(head, argon2idUUID) {
		return ErrUnsupportedKDF
	}
	return nil
}

func inspectKDBXFile(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	head := make([]byte, 8192)
	n, err := io.ReadFull(f, head)
	if err != nil && err != io.ErrUnexpectedEOF && err != io.EOF {
		return err
	}
	return InspectKDBX(head[:n])
}

func Import(path string, r io.Reader, replace bool) error {
	const maxSize = 64 << 20
	data, err := io.ReadAll(io.LimitReader(r, maxSize+1))
	if err != nil {
		return err
	}
	if int64(len(data)) > maxSize {
		return ErrTooLarge
	}
	if err := InspectKDBX(data); err != nil {
		return err
	}
	if _, err := os.Stat(path); err == nil {
		if !replace {
			return ErrVaultExists
		}
		if err := backupFile(path); err != nil {
			return err
		}
	}
	return writeAtomic(path, func(w io.Writer) error {
		_, err := w.Write(data)
		return err
	})
}

func Export(path string, w io.Writer) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = io.Copy(w, f)
	return err
}
```

`internal/vault/compat.go`：

```go
package vault

import "github.com/tobischo/gokeepasslib/v3"

func checkCompatible(db *gokeepasslib.Database) error {
	bad := false
	var walk func(groups []gokeepasslib.Group)
	walk = func(groups []gokeepasslib.Group) {
		for _, g := range groups {
			for _, e := range g.Entries {
				if len(e.Binaries) > 0 {
					bad = true
				}
			}
			walk(g.Groups)
		}
	}
	walk(db.Content.Root.Groups)
	if bad {
		return ErrUnsupportedContent
	}
	return nil
}
```

在 `(*DB).write()` 的 `writeAtomic` 之前加入：

```go
if err := checkCompatible(db.inner); err != nil {
	return err
}
```

`internal/vault/compat_test.go`：

```go
package vault

import (
	"testing"

	"github.com/tobischo/gokeepasslib/v3"
)

func TestSaveRejectsAttachments(t *testing.T) {
	db := newTestDB(t)
	g := db.inner.Content.Root.Groups[0]
	e := gokeepasslib.NewEntry()
	e.Binaries = []gokeepasslib.BinaryReference{{}}
	g.Entries = append(g.Entries, e)
	if err := db.Save(); err != ErrUnsupportedContent {
		t.Fatalf("err = %v", err)
	}
}
```

所有会返回 `ErrUnsupportedContent` 的 handler 需映射为 `422 E_UNSUPPORTED_CONTENT`；`ErrConflict` 映射为 `409 E_CONFLICT`，`session.ErrLocked` 映射为 `423 E_VAULT_LOCKED`。

- [ ] **Step 4: 运行测试确认通过**

Run: `go test ./internal/vault -run 'TestInspect|TestImport' -v`
Expected: PASS。

- [ ] **Step 5: 提交**

```bash
git add internal/vault
git commit -m "feat(vault): 添加既有库导入、导出与 Argon2id 拒绝"
```

---

### Task 8: 会话管理器

**Files:**
- Create: `internal/session/manager.go`
- Test: `internal/session/manager_test.go`

**Interfaces:**
- Consumes: `*vault.DB`
- Produces: `session.NewManager(idle time.Duration, now func() time.Time) *Manager`
- Produces: `(*Manager).Adopt(userID string, db *vault.DB)`
- Produces: `(*Manager).WithVault(userID string, fn func(*vault.DB) error) error`
- Produces: `(*Manager).Lock(userID string)`
- Produces: `(*Manager).LockAll()`
- Produces: `(*Manager).Status(userID string) session.Status`
- Produces: `(*Manager).Start(ctx context.Context)`

- [ ] **Step 1: 写失败测试**

`internal/session/manager_test.go`：

```go
package session

import (
	"context"
	"testing"
	"time"
)

func TestIdleLock(t *testing.T) {
	now := time.Unix(0, 0)
	m := NewManager(time.Minute, func() time.Time { return now })
	m.Adopt("u1", nil)
	if !m.Status("u1").Unlocked {
		t.Fatal("should be unlocked")
	}
	now = now.Add(2 * time.Minute)
	m.sweep()
	if m.Status("u1").Unlocked {
		t.Fatal("should be locked")
	}
}

func TestWithVaultUnknownUser(t *testing.T) {
	m := NewManager(time.Minute, time.Now)
	err := m.WithVault("nobody", func(*vault.DB) error { return nil })
	if err != ErrLocked {
		t.Fatalf("err = %v", err)
	}
}

func TestStartStopsOnContext(t *testing.T) {
	m := NewManager(time.Minute, time.Now)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { m.Start(ctx); close(done) }()
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("Start did not stop")
	}
}
```

在文件顶部补充 import：`"github.com/yw1573/mixia-vault/internal/vault"`。

- [ ] **Step 2: 运行测试确认失败**

Run: `go test ./internal/session -v`
Expected: FAIL，`undefined: NewManager`。

- [ ] **Step 3: 写最小实现**

`internal/session/manager.go`：

```go
package session

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/yw1573/mixia-vault/internal/vault"
)

var ErrLocked = errors.New("vault locked")

type Status struct {
	Exists     bool
	Unlocked   bool
	EntryCount int
	GroupCount int
}

type userVault struct {
	mu           sync.Mutex
	db           *vault.DB
	lastActivity time.Time
}

type Manager struct {
	mu      sync.RWMutex
	vaults  map[string]*userVault
	idle    time.Duration
	now     func() time.Time
}

func NewManager(idle time.Duration, now func() time.Time) *Manager {
	return &Manager{vaults: make(map[string]*userVault), idle: idle, now: now}
}

func (m *Manager) Adopt(userID string, db *vault.DB) {
	m.mu.Lock()
	old := m.vaults[userID]
	m.vaults[userID] = &userVault{db: db, lastActivity: m.now()}
	m.mu.Unlock()
	if old != nil {
		old.mu.Lock()
		if old.db != nil {
			old.db.Lock()
		}
		old.mu.Unlock()
	}
}

func (m *Manager) WithVault(userID string, fn func(*vault.DB) error) error {
	m.mu.RLock()
	uv, ok := m.vaults[userID]
	m.mu.RUnlock()
	if !ok || uv == nil || uv.db == nil {
		return ErrLocked
	}
	uv.mu.Lock()
	defer uv.mu.Unlock()
	uv.lastActivity = m.now()
	return fn(uv.db)
}

func (m *Manager) Lock(userID string) {
	m.mu.Lock()
	uv, ok := m.vaults[userID]
	if ok {
		delete(m.vaults, userID)
	}
	m.mu.Unlock()
	if ok && uv != nil {
		uv.mu.Lock()
		if uv.db != nil {
			uv.db.Lock()
			uv.db = nil
		}
		uv.mu.Unlock()
	}
}

func (m *Manager) LockAll() {
	m.mu.RLock()
	ids := make([]string, 0, len(m.vaults))
	for id := range m.vaults {
		ids = append(ids, id)
	}
	m.mu.RUnlock()
	for _, id := range ids {
		m.Lock(id)
	}
}

func (m *Manager) Status(userID string) Status {
	m.mu.RLock()
	uv, ok := m.vaults[userID]
	m.mu.RUnlock()
	if !ok || uv == nil {
		return Status{}
	}
	return Status{Exists: true, Unlocked: true}
}

func (m *Manager) Start(ctx context.Context) {
	t := time.NewTicker(30 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			m.sweep()
		}
	}
}

func (m *Manager) sweep() {
	now := m.now()
	m.mu.RLock()
	ids := make([]string, 0, len(m.vaults))
	for id, uv := range m.vaults {
		uv.mu.Lock()
		expired := now.Sub(uv.lastActivity) >= m.idle
		uv.mu.Unlock()
		if expired {
			ids = append(ids, id)
		}
	}
	m.mu.RUnlock()
	for _, id := range ids {
		m.Lock(id)
	}
}
```

- [ ] **Step 4: 运行测试确认通过**

Run: `go test ./internal/session -race -v`
Expected: PASS。

- [ ] **Step 5: 提交**

```bash
git add internal/session
git commit -m "feat(session): 添加每用户解锁态与空闲锁定"
```

---

### Task 9: Vault 生命周期 API 与限速

**Files:**
- Create: `internal/httpapi/handlers_vault.go`
- Create: `internal/httpapi/ratelimit.go`
- Modify: `internal/httpapi/server.go`
- Test: `internal/httpapi/handlers_vault_test.go`

**Interfaces:**
- Consumes: `session.Manager`、`vault.*`、`users.*`
- Produces: `POST /api/v1/vault/create`、`unlock`、`lock`、`export`、`import`
- Produces: `ratelimit.Limiter`（按 userID 的指数退避）

- [ ] **Step 1: 写失败测试**

`internal/httpapi/handlers_vault_test.go`：

```go
package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestVaultLifecycle(t *testing.T) {
	ts := newTestHTTP(t)
	token := ts.context(t, "u1")
	body := map[string]any{"masterPassword": "correct horse battery staple"}
	rec := ts.do(t, http.MethodPost, "/api/v1/vault/create", body, "u1", token)
	if rec.Code != 200 {
		t.Fatalf("create status=%d body=%s", rec.Code, rec.Body.String())
	}
	rec = ts.do(t, http.MethodPost, "/api/v1/vault/lock", nil, "u1", token)
	if rec.Code != 200 {
		t.Fatalf("lock status=%d body=%s", rec.Code, rec.Body.String())
	}
	rec = ts.do(t, http.MethodGet, "/api/v1/context", nil, "u1", token)
	if rec.Code != 200 {
		t.Fatalf("context status=%d", rec.Code)
	}
	var got struct {
		Vault struct {
			Exists   bool `json:"exists"`
			Unlocked bool `json:"unlocked"`
		} `json:"vault"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &got)
	if !got.Vault.Exists || got.Vault.Unlocked {
		t.Fatalf("vault = %+v", got.Vault)
	}
}

func TestUnlockWrongPassword(t *testing.T) {
	ts := newTestHTTP(t)
	token := ts.context(t, "u1")
	ts.do(t, http.MethodPost, "/api/v1/vault/create", map[string]any{"masterPassword": "correct horse battery staple"}, "u1", token)
	ts.do(t, http.MethodPost, "/api/v1/vault/lock", nil, "u1", token)
	rec := ts.do(t, http.MethodPost, "/api/v1/vault/unlock", map[string]any{"masterPassword": "wrong password"}, "u1", token)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

var _ = bytes.NewReader
```

`internal/httpapi/testhelpers_test.go`：

```go
package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/yw1573/mixia-vault/internal/config"
	"github.com/yw1573/mixia-vault/internal/session"
)

type testHTTP struct {
	ts  *httptest.Server
	mgr *session.Manager
}

func newTestHTTP(t *testing.T) *testHTTP {
	t.Helper()
	cfg := config.Config{DataDir: t.TempDir(), CookieSecure: false, DevInsecureHeaders: true, IdleTimeout: 10 * time.Minute}
	mgr := session.NewManager(cfg.IdleTimeout, time.Now)
	s := New(cfg)
	s.SetSessionManager(mgr)
	ts := httptest.NewServer(s.Handler())
	t.Cleanup(ts.Close)
	return &testHTTP{ts: ts, mgr: mgr}
}

func (h *testHTTP) context(t *testing.T, userID string) string {
	t.Helper()
	req, _ := http.NewRequest(http.MethodGet, h.ts.URL+"/api/v1/context", nil)
	req.Header.Set("X-Debug-User-ID", userID)
	rec := httptest.NewRecorder()
	h.ts.Config.Handler.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("context status=%d body=%s", rec.Code, rec.Body.String())
	}
	var body struct {
		CSRF string `json:"csrfToken"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	return body.CSRF
}

func (h *testHTTP) do(t *testing.T, method, path string, body any, userID, csrf string) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	req, _ := http.NewRequest(method, h.ts.URL+path, &buf)
	req.Header.Set("X-Debug-User-ID", userID)
	req.Header.Set("X-CSRF-Token", csrf)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ts.Config.Handler.ServeHTTP(rec, req)
	return rec
}
```

- [ ] **Step 2: 运行测试确认失败**

Run: `go test ./internal/httpapi -run 'TestVault|TestUnlock' -v`
Expected: FAIL，`undefined: SetSessionManager` / 404。

- [ ] **Step 3: 写最小实现**

`internal/httpapi/ratelimit.go`：

```go
package httpapi

import (
	"sync"
	"time"
)

type limitState struct {
	fails     int
	nextAllow time.Time
}

type Limiter struct {
	mu    sync.Mutex
	state map[string]*limitState
	now   func() time.Time
}

func NewLimiter(now func() time.Time) *Limiter {
	return &Limiter{state: make(map[string]*limitState), now: now}
}

func (l *Limiter) Allow(userID string) (time.Duration, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	st := l.state[userID]
	if st == nil {
		return 0, true
	}
	if wait := st.nextAllow.Sub(l.now()); wait > 0 {
		return wait, false
	}
	return 0, true
}

func (l *Limiter) Fail(userID string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	st := l.state[userID]
	if st == nil {
		st = &limitState{}
		l.state[userID] = st
	}
	st.fails++
	if st.fails >= 5 {
		backoff := time.Second << uint(st.fails-5)
		if backoff > time.Minute {
			backoff = time.Minute
		}
		st.nextAllow = l.now().Add(backoff)
	}
}

func (l *Limiter) Success(userID string) {
	l.mu.Lock()
	delete(l.state, userID)
	l.mu.Unlock()
}
```

`internal/httpapi/handlers_vault.go`：

```go
package httpapi

import (
	"errors"
	"io"
	"net/http"
	"os"
	"time"

	"github.com/yw1573/mixia-vault/internal/session"
	"github.com/yw1573/mixia-vault/internal/users"
	"github.com/yw1573/mixia-vault/internal/vault"
)

type createRequest struct {
	MasterPassword string `json:"masterPassword"`
	KDBXVersion    string `json:"kdbxVersion"`
	Cipher         string `json:"cipher"`
	KDFParams      *struct {
		Iterations  uint64 `json:"iterations"`
		MemoryMiB   uint64 `json:"memoryMiB"`
		Parallelism uint32 `json:"parallelism"`
	} `json:"kdfParams"`
}

func createOptions(req createRequest) vault.CreateOptions {
	opts := vault.DefaultCreateOptions()
	if req.KDBXVersion == "4.1" {
		opts.KDBXVersion = "4.1"
	}
	if req.Cipher == "chacha20" {
		opts.Cipher = "chacha20"
	}
	if p := req.KDFParams; p != nil {
		if p.Iterations >= 2 && p.Iterations <= 10 {
			opts.Iterations = p.Iterations
		}
		if p.MemoryMiB >= 64 && p.MemoryMiB <= 256 {
			opts.MemoryBytes = p.MemoryMiB << 20
		}
		if p.Parallelism >= 1 && p.Parallelism <= 4 {
			opts.Parallelism = p.Parallelism
		}
	}
	return opts
}

func (s *Server) handleVaultCreate(w http.ResponseWriter, r *http.Request) {
	u, _ := userFromContext(r.Context())
	var req createRequest
	if err := decodeJSON(r, &req); err != nil || len(req.MasterPassword) < 8 {
		writeError(w, 400, "E_VALIDATION", "主密码至少 8 个字符")
		return
	}
	path, err := users.VaultPath(s.cfg.DataDir, u.ID)
	if err != nil {
		writeError(w, 400, "E_VALIDATION", "用户标识无效")
		return
	}
	if _, err := os.Stat(path); err == nil {
		writeError(w, 409, "E_VAULT_EXISTS", "密码库已存在")
		return
	}
	if err := users.EnsureUserDir(path); err != nil {
		writeError(w, 500, "E_INTERNAL", "创建目录失败")
		return
	}
	pw := []byte(req.MasterPassword)
	defer secure.Zero(pw)
	db, err := vault.Create(path, pw, createOptions(req))
	if err != nil {
		writeError(w, 500, "E_SAVE_FAILED", "创建密码库失败")
		return
	}
	s.sessions.Adopt(u.ID, db)
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) handleVaultUnlock(w http.ResponseWriter, r *http.Request) {
	u, _ := userFromContext(r.Context())
	var req createRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, 400, "E_VALIDATION", "请求无效")
		return
	}
	if wait, ok := s.limiter.Allow(u.ID); !ok {
		w.Header().Set("Retry-After", itoaSeconds(wait))
		writeError(w, 429, "E_RATE_LIMITED", "尝试过于频繁")
		return
	}
	path, err := users.VaultPath(s.cfg.DataDir, u.ID)
	if err != nil {
		writeError(w, 400, "E_VALIDATION", "用户标识无效")
		return
	}
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		writeError(w, 404, "E_VAULT_NOT_FOUND", "密码库不存在")
		return
	}
	pw := []byte(req.MasterPassword)
	defer secure.Zero(pw)
	db, err := vault.Open(path, pw)
	if err != nil {
		s.limiter.Fail(u.ID)
		switch {
		case errors.Is(err, vault.ErrUnsupportedKDF):
			writeError(w, 422, "E_UNSUPPORTED_KDF", "该数据库使用了暂不支持的 KDF")
		case errors.Is(err, vault.ErrInvalidFormat):
			writeError(w, 422, "E_FILE_CORRUPT", "数据库文件格式不支持")
		default:
			writeError(w, 401, "E_INVALID_PASSWORD", "主密码不正确")
		}
		return
	}
	s.limiter.Success(u.ID)
	s.sessions.Adopt(u.ID, db)
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) handleVaultLock(w http.ResponseWriter, r *http.Request) {
	u, _ := userFromContext(r.Context())
	s.sessions.Lock(u.ID)
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) handleVaultExport(w http.ResponseWriter, r *http.Request) {
	u, _ := userFromContext(r.Context())
	if !s.sessions.Status(u.ID).Unlocked {
		writeError(w, 423, "E_VAULT_LOCKED", "密码库已锁定")
		return
	}
	path, err := users.VaultPath(s.cfg.DataDir, u.ID)
	if err != nil {
		writeError(w, 400, "E_VALIDATION", "用户标识无效")
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", `attachment; filename="vault.kdbx"`)
	if err := vault.Export(path, w); err != nil {
		writeError(w, 500, "E_INTERNAL", "导出失败")
	}
}

func (s *Server) handleVaultImport(w http.ResponseWriter, r *http.Request) {
	u, _ := userFromContext(r.Context())
	path, err := users.VaultPath(s.cfg.DataDir, u.ID)
	if err != nil {
		writeError(w, 400, "E_VALIDATION", "用户标识无效")
		return
	}
	if err := users.EnsureUserDir(path); err != nil {
		writeError(w, 500, "E_INTERNAL", "创建目录失败")
		return
	}
	replace := r.URL.Query().Get("replace") == "true"
	if err := vault.Import(path, io.LimitReader(r.Body, 64<<20), replace); err != nil {
		switch {
		case errors.Is(err, vault.ErrVaultExists):
			writeError(w, 409, "E_VAULT_EXISTS", "密码库已存在")
		case errors.Is(err, vault.ErrUnsupportedKDF):
			writeError(w, 422, "E_UNSUPPORTED_KDF", "该数据库使用了暂不支持的 KDF")
		case errors.Is(err, vault.ErrTooLarge):
			writeError(w, 413, "E_VALIDATION", "文件超过 64 MiB")
		default:
			writeError(w, 422, "E_FILE_CORRUPT", "数据库文件无效")
		}
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func decodeJSON(r *http.Request, v any) error {
	dec := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	dec.DisallowUnknownFields()
	return dec.Decode(v)
}

func itoaSeconds(d time.Duration) string {
	return strconv.Itoa(int(d.Seconds()))
}

var _ = session.Status{}
```

在 `server.go` 中补充字段与注册：

```go
type Server struct {
	cfg      config.Config
	mux      *http.ServeMux
	status   vaultStatusProvider
	sessions *session.Manager
	limiter  *Limiter
}

func (s *Server) SetSessionManager(m *session.Manager) {
	s.sessions = m
	s.status = managerStatus{m}
}
```

`cmd/mixiavault/main.go` 中把 Server、Manager 与空闲锁定 goroutine 接起来：

```go
s := httpapi.New(cfg)
mgr := session.NewManager(cfg.IdleTimeout, time.Now)
s.SetSessionManager(mgr)
go mgr.Start(ctx)

srv := &http.Server{
	Addr:              cfg.Addr,
	Handler:           s.Handler(),
	ReadHeaderTimeout: 5 * time.Second,
	ReadTimeout:       30 * time.Second,
	WriteTimeout:      30 * time.Second,
	IdleTimeout:       60 * time.Second,
}
```

注册路由：

```go
s.mux.HandleFunc("POST /api/v1/vault/create", s.handleVaultCreate)
s.mux.HandleFunc("POST /api/v1/vault/unlock", s.handleVaultUnlock)
s.mux.HandleFunc("POST /api/v1/vault/lock", s.handleVaultLock)
s.mux.HandleFunc("POST /api/v1/vault/export", s.handleVaultExport)
s.mux.HandleFunc("POST /api/v1/vault/import", s.handleVaultImport)
s.limiter = NewLimiter(time.Now)
```

`managerStatus` 适配器：

```go
type managerStatus struct{ m *session.Manager }
func (s managerStatus) Status(userID string) VaultStatus {
	st := s.m.Status(userID)
	return VaultStatus{Exists: st.Exists, Unlocked: st.Unlocked}
}
```

- [ ] **Step 4: 运行测试确认通过**

Run: `go test ./internal/httpapi -run 'TestVault|TestUnlock' -race -v`
Expected: PASS。

- [ ] **Step 5: 提交**

```bash
git add internal/httpapi
git commit -m "feat(api): 添加密码库生命周期接口与解锁限速"
```

---

### Task 10: 分组 API

**Files:**
- Create: `internal/vault/groups.go`
- Create: `internal/httpapi/handlers_groups.go`
- Modify: `internal/httpapi/server.go`
- Test: `internal/vault/groups_test.go`
- Test: `internal/httpapi/handlers_groups_test.go`

**Interfaces:**
- Produces: `(*DB).Groups() []Group`
- Produces: `(*DB).CreateGroup(GroupInput) (Group, error)`
- Produces: `(*DB).UpdateGroup(uuid string, GroupPatch) (Group, error)`
- Produces: `(*DB).DeleteGroup(uuid string) (groups, entries int, err error)`
- Endpoints: `GET/POST /api/v1/groups`、`PATCH/DELETE /api/v1/groups/{uuid}`

- [ ] **Step 1: 写失败测试**

`internal/vault/groups_test.go`：

```go
package vault

import (
	"path/filepath"
	"testing"
)

func newTestDB(t *testing.T) *DB {
	t.Helper()
	path := filepath.Join(t.TempDir(), "vault.kdbx")
	db, err := Create(path, []byte("correct horse battery staple"), testOptions())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Lock)
	return db
}

func TestCreateRenameDeleteGroup(t *testing.T) {
	db := newTestDB(t)
	g, err := db.CreateGroup(GroupInput{Name: "Work"})
	if err != nil {
		t.Fatal(err)
	}
	if g.Name != "Work" {
		t.Fatalf("name = %q", g.Name)
	}
	updated, err := db.UpdateGroup(g.UUID, GroupPatch{Name: ptr("Office")})
	if err != nil {
		t.Fatal(err)
	}
	if updated.Name != "Office" {
		t.Fatalf("name = %q", updated.Name)
	}
	groups, entries, err := db.DeleteGroup(g.UUID)
	if err != nil {
		t.Fatal(err)
	}
	if groups != 1 || entries != 0 {
		t.Fatalf("counts = %d,%d", groups, entries)
	}
}

func ptr[T any](v T) *T { return &v }
```

`internal/httpapi/handlers_groups_test.go`：

```go
package httpapi

import (
	"encoding/json"
	"net/http"
	"testing"
)

func TestGroupsAPI(t *testing.T) {
	ts := newTestHTTP(t)
	token := ts.context(t, "u1")
	ts.do(t, http.MethodPost, "/api/v1/vault/create", map[string]any{"masterPassword": "correct horse battery staple"}, "u1", token)

	rec := ts.do(t, http.MethodPost, "/api/v1/groups", map[string]any{"name": "Work"}, "u1", token)
	if rec.Code != 200 {
		t.Fatalf("create status=%d body=%s", rec.Code, rec.Body.String())
	}
	var g struct {
		UUID string `json:"uuid"`
		Name string `json:"name"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &g)
	if g.UUID == "" || g.Name != "Work" {
		t.Fatalf("group = %+v", g)
	}

	rec = ts.do(t, http.MethodGet, "/api/v1/groups", nil, "u1", token)
	if rec.Code != 200 {
		t.Fatalf("list status=%d", rec.Code)
	}

	rec = ts.do(t, http.MethodPatch, "/api/v1/groups/"+g.UUID, map[string]any{"name": "Office"}, "u1", token)
	if rec.Code != 200 {
		t.Fatalf("patch status=%d body=%s", rec.Code, rec.Body.String())
	}

	rec = ts.do(t, http.MethodDelete, "/api/v1/groups/"+g.UUID, nil, "u1", token)
	if rec.Code != 200 {
		t.Fatalf("delete status=%d body=%s", rec.Code, rec.Body.String())
	}
}
```

在 `model.go` 中补齐 `GroupInput` / `GroupPatch`：

```go
type GroupInput struct {
	ParentUUID string `json:"parentUuid"`
	Name       string `json:"name"`
	Notes      string `json:"notes,omitempty"`
	IconID     int64  `json:"iconId,omitempty"`
}

type GroupPatch struct {
	Name   *string `json:"name,omitempty"`
	Notes  *string `json:"notes,omitempty"`
	IconID *int64  `json:"iconId,omitempty"`
}
```

- [ ] **Step 2: 运行测试确认失败**

Run: `go test ./internal/vault -run TestCreateRename -v`
Expected: FAIL，`undefined: CreateGroup`。

- [ ] **Step 3: 写最小实现**

`internal/vault/groups.go`：

```go
package vault

import (
	"errors"

	"github.com/tobischo/gokeepasslib/v3"
	w "github.com/tobischo/gokeepasslib/v3/wrappers"
)

var ErrNotFound = errors.New("not found")

func formatUUID(u gokeepasslib.UUID) string {
	return hex.EncodeToString(u[:])
}

func parseUUID(s string) (gokeepasslib.UUID, error) {
	b, err := hex.DecodeString(s)
	if err != nil || len(b) != 16 {
		return gokeepasslib.UUID{}, ErrNotFound
	}
	var u gokeepasslib.UUID
	copy(u[:], b)
	return u, nil
}

func nowPtr() *w.TimeWrapper {
	t := w.Now()
	return &t
}

func (db *DB) Groups() []Group {
	var out []Group
	var walk func(groups []gokeepasslib.Group, parent string)
	walk = func(groups []gokeepasslib.Group, parent string) {
		for _, g := range groups {
			out = append(out, Group{
				UUID:       formatUUID(g.UUID),
				Name:       g.Name,
				ParentUUID: parent,
				Notes:      g.Notes,
				IconID:     g.IconID,
				CreatedAt:  timeString(g.Times.CreationTime),
				ModifiedAt: timeString(g.Times.LastModificationTime),
			})
			walk(g.Groups, formatUUID(g.UUID))
		}
	}
	walk(db.inner.Content.Root.Groups, "")
	return out
}

func timeString(t *w.TimeWrapper) string {
	if t == nil {
		return ""
	}
	return formatTime(t.Time)
}

func findGroup(groups []gokeepasslib.Group, id gokeepasslib.UUID) *gokeepasslib.Group {
	for i := range groups {
		if groups[i].UUID == id {
			return &groups[i]
		}
		if g := findGroup(groups[i].Groups, id); g != nil {
			return g
		}
	}
	return nil
}

func (db *DB) CreateGroup(in GroupInput) (Group, error) {
	g := gokeepasslib.NewGroup()
	g.Name = in.Name
	g.Notes = in.Notes
	g.IconID = in.IconID
	parent := db.inner.Content.Root
	if in.ParentUUID == "" {
		parent.Groups = append(parent.Groups, g)
	} else {
		id, err := parseUUID(in.ParentUUID)
		if err != nil {
			return Group{}, err
		}
		p := findGroup(db.inner.Content.Root.Groups, id)
		if p == nil {
			return Group{}, ErrNotFound
		}
		p.Groups = append(p.Groups, g)
	}
	if err := db.Save(); err != nil {
		return Group{}, err
	}
	return Group{UUID: formatUUID(g.UUID), Name: g.Name, Notes: g.Notes, IconID: g.IconID}, nil
}

func (db *DB) UpdateGroup(uuid string, patch GroupPatch) (Group, error) {
	id, err := parseUUID(uuid)
	if err != nil {
		return Group{}, err
	}
	g := findGroup(db.inner.Content.Root.Groups, id)
	if g == nil {
		return Group{}, ErrNotFound
	}
	if patch.Name != nil {
		g.Name = *patch.Name
	}
	if patch.Notes != nil {
		g.Notes = *patch.Notes
	}
	if patch.IconID != nil {
		g.IconID = *patch.IconID
	}
	g.Times.LastModificationTime = nowPtr()
	if err := db.Save(); err != nil {
		return Group{}, err
	}
	return Group{UUID: uuid, Name: g.Name, Notes: g.Notes, IconID: g.IconID}, nil
}

func (db *DB) DeleteGroup(uuid string) (int, int, error) {
	id, err := parseUUID(uuid)
	if err != nil {
		return 0, 0, err
	}
	var removedGroups, removedEntries int
	var remove func(groups []gokeepasslib.Group) []gokeepasslib.Group
	remove = func(groups []gokeepasslib.Group) []gokeepasslib.Group {
		out := groups[:0]
		for _, g := range groups {
			if g.UUID == id {
				countGroup(g, &removedGroups, &removedEntries)
				continue
			}
			g.Groups = remove(g.Groups)
			out = append(out, g)
		}
		return out
	}
	db.inner.Content.Root.Groups = remove(db.inner.Content.Root.Groups)
	if removedGroups == 0 {
		return 0, 0, ErrNotFound
	}
	if err := db.Save(); err != nil {
		return 0, 0, err
	}
	return removedGroups, removedEntries, nil
}

func countGroup(g gokeepasslib.Group, groups, entries *int) {
	*groups = *groups + 1
	*entries += len(g.Entries)
	for _, sub := range g.Groups {
		countGroup(sub, groups, entries)
	}
}
```

需要补充 import：`encoding/hex`、`time`。

`handleContext` 需要额外 import：`os`、`github.com/yw1573/mixia-vault/internal/users`；`handlers_vault.go` 还需要 `encoding/json`、`strconv` 与 `internal/secure`。

`internal/httpapi/handlers_groups.go`：

```go
package httpapi

import (
	"errors"
	"net/http"

	"github.com/yw1573/mixia-vault/internal/vault"
)

func (s *Server) handleGroupsList(w http.ResponseWriter, r *http.Request) {
	u, _ := userFromContext(r.Context())
	var groups []vault.Group
	err := s.sessions.WithVault(u.ID, func(db *vault.DB) error {
		groups = db.Groups()
		return nil
	})
	if err != nil {
		writeError(w, 423, "E_VAULT_LOCKED", "密码库已锁定")
		return
	}
	writeJSON(w, 200, map[string]any{"groups": groups})
}

func (s *Server) handleGroupCreate(w http.ResponseWriter, r *http.Request) {
	u, _ := userFromContext(r.Context())
	var in vault.GroupInput
	if err := decodeJSON(r, &in); err != nil || in.Name == "" {
		writeError(w, 400, "E_VALIDATION", "分组名称不能为空")
		return
	}
	var out vault.Group
	err := s.sessions.WithVault(u.ID, func(db *vault.DB) error {
		var err error
		out, err = db.CreateGroup(in)
		return err
	})
	if err != nil {
		writeError(w, 423, "E_VAULT_LOCKED", "密码库已锁定")
		return
	}
	writeJSON(w, 200, out)
}

func (s *Server) handleGroupUpdate(w http.ResponseWriter, r *http.Request) {
	u, _ := userFromContext(r.Context())
	var patch vault.GroupPatch
	if err := decodeJSON(r, &patch); err != nil {
		writeError(w, 400, "E_VALIDATION", "请求无效")
		return
	}
	var out vault.Group
	err := s.sessions.WithVault(u.ID, func(db *vault.DB) error {
		var err error
		out, err = db.UpdateGroup(r.PathValue("uuid"), patch)
		return err
	})
	if errors.Is(err, vault.ErrNotFound) {
		writeError(w, 404, "E_NOT_FOUND", "分组不存在")
		return
	}
	if err != nil {
		writeError(w, 423, "E_VAULT_LOCKED", "密码库已锁定")
		return
	}
	writeJSON(w, 200, out)
}

func (s *Server) handleGroupDelete(w http.ResponseWriter, r *http.Request) {
	u, _ := userFromContext(r.Context())
	var groups, entries int
	err := s.sessions.WithVault(u.ID, func(db *vault.DB) error {
		var err error
		groups, entries, err = db.DeleteGroup(r.PathValue("uuid"))
		return err
	})
	if errors.Is(err, vault.ErrNotFound) {
		writeError(w, 404, "E_NOT_FOUND", "分组不存在")
		return
	}
	if err != nil {
		writeError(w, 423, "E_VAULT_LOCKED", "密码库已锁定")
		return
	}
	writeJSON(w, 200, map[string]int{"groups": groups, "entries": entries})
}
```

在 `server.go` 注册：

```go
s.mux.HandleFunc("GET /api/v1/groups", s.handleGroupsList)
s.mux.HandleFunc("POST /api/v1/groups", s.handleGroupCreate)
s.mux.HandleFunc("PATCH /api/v1/groups/{uuid}", s.handleGroupUpdate)
s.mux.HandleFunc("DELETE /api/v1/groups/{uuid}", s.handleGroupDelete)
```

- [ ] **Step 4: 运行测试确认通过**

Run: `go test ./internal/vault ./internal/httpapi -run 'TestCreateRename|TestGroup' -race -v`
Expected: PASS。

- [ ] **Step 5: 提交**

```bash
git add internal/vault internal/httpapi
git commit -m "feat(api): 添加分组树与增删改查接口"
```

---

### Task 11: 条目 API 与搜索

**Files:**
- Create: `internal/vault/entries.go`
- Create: `internal/httpapi/handlers_entries.go`
- Modify: `internal/httpapi/server.go`
- Modify: `internal/vault/model.go`
- Test: `internal/vault/entries_test.go`
- Test: `internal/httpapi/handlers_entries_test.go`

**Interfaces:**
- Produces: `(*DB).ListEntries(Query) ([]EntrySummary, int)`
- Produces: `(*DB).GetEntry(uuid string) (EntryDetail, error)`
- Produces: `(*DB).CreateEntry(EntryInput) (EntryDetail, error)`
- Produces: `(*DB).UpdateEntry(uuid string, EntryPatch) (EntryDetail, error)`
- Produces: `(*DB).DeleteEntry(uuid string) error`
- Endpoints: `GET/POST /api/v1/entries`、`GET/PATCH/DELETE /api/v1/entries/{uuid}`

- [ ] **Step 1: 写失败测试**

`internal/vault/entries_test.go`：

```go
package vault

import (
	"path/filepath"
	"testing"
)

func TestEntryCRUDAndSearch(t *testing.T) {
	db := newTestDB(t)
	g, err := db.CreateGroup(GroupInput{Name: "Work"})
	if err != nil {
		t.Fatal(err)
	}
	e, err := db.CreateEntry(EntryInput{
		GroupUUID: g.UUID,
		Title:     "GitHub",
		Username:  "alice",
		URL:       "https://github.com",
		Password:  "s3cret",
		Notes:     "work account",
	})
	if err != nil {
		t.Fatal(err)
	}
	list, total := db.ListEntries(Query{Text: "github"})
	if total != 1 || len(list) != 1 || list[0].Title != "GitHub" {
		t.Fatalf("list = %+v total=%d", list, total)
	}
	if list[0].UUID == "" {
		t.Fatal("missing uuid")
	}
	detail, err := db.GetEntry(e.UUID)
	if err != nil || detail.Password != "s3cret" {
		t.Fatalf("detail=%+v err=%v", detail, err)
	}
	newTitle := "GitHub Work"
	updated, err := db.UpdateEntry(e.UUID, EntryPatch{Title: &newTitle})
	if err != nil || updated.Title != newTitle {
		t.Fatalf("updated=%+v err=%v", updated, err)
	}
	if err := db.DeleteEntry(e.UUID); err != nil {
		t.Fatal(err)
	}
}

var _ = filepath.Join
```

`internal/httpapi/handlers_entries_test.go`：

```go
package httpapi

import (
	"encoding/json"
	"net/http"
	"testing"
)

func TestEntriesAPI(t *testing.T) {
	ts := newTestHTTP(t)
	token := ts.context(t, "u1")
	ts.do(t, http.MethodPost, "/api/v1/vault/create", map[string]any{"masterPassword": "correct horse battery staple"}, "u1", token)

	rec := ts.do(t, http.MethodPost, "/api/v1/groups", map[string]any{"name": "Work"}, "u1", token)
	var g struct {
		UUID string `json:"uuid"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &g)

	rec = ts.do(t, http.MethodPost, "/api/v1/entries", map[string]any{
		"groupUuid": g.UUID,
		"title":     "GitHub",
		"username":  "alice",
		"url":       "https://github.com",
		"password":  "s3cret",
		"notes":     "work account",
	}, "u1", token)
	if rec.Code != 200 {
		t.Fatalf("create status=%d body=%s", rec.Code, rec.Body.String())
	}
	var e struct {
		UUID string `json:"uuid"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &e)

	rec = ts.do(t, http.MethodGet, "/api/v1/entries?query=github", nil, "u1", token)
	if rec.Code != 200 {
		t.Fatalf("list status=%d", rec.Code)
	}
	var list struct {
		Entries []struct {
			Title string `json:"title"`
		} `json:"entries"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &list)
	if len(list.Entries) != 1 || list.Entries[0].Title != "GitHub" {
		t.Fatalf("entries = %+v", list.Entries)
	}

	rec = ts.do(t, http.MethodGet, "/api/v1/entries/"+e.UUID, nil, "u1", token)
	if rec.Code != 200 {
		t.Fatalf("get status=%d body=%s", rec.Code, rec.Body.String())
	}

	rec = ts.do(t, http.MethodDelete, "/api/v1/entries/"+e.UUID, nil, "u1", token)
	if rec.Code != 200 {
		t.Fatalf("delete status=%d body=%s", rec.Code, rec.Body.String())
	}
}
```

在 `model.go` 补：

```go
type Query struct {
	Text      string
	GroupUUID string
	Page      int
	PageSize  int
}

type EntryInput struct {
	GroupUUID string `json:"groupUuid"`
	Title     string `json:"title"`
	Username  string `json:"username"`
	URL       string `json:"url"`
	Password  string `json:"password"`
	Notes     string `json:"notes"`
}

type EntryPatch struct {
	GroupUUID *string `json:"groupUuid,omitempty"`
	Title     *string `json:"title,omitempty"`
	Username  *string `json:"username,omitempty"`
	URL       *string `json:"url,omitempty"`
	Password  *string `json:"password,omitempty"`
	Notes     *string `json:"notes,omitempty"`
}
```

- [ ] **Step 2: 运行测试确认失败**

Run: `go test ./internal/vault -run TestEntryCRUD -v`
Expected: FAIL，`undefined: CreateEntry`。

- [ ] **Step 3: 写最小实现**

`internal/vault/entries.go`：

```go
package vault

import (
	"strings"

	"github.com/tobischo/gokeepasslib/v3"
	w "github.com/tobischo/gokeepasslib/v3/wrappers"
)

func setContent(e *gokeepasslib.Entry, key, value string, protected bool) {
	if v := e.Get(key); v != nil {
		v.Value.Content = value
		v.Value.Protected = w.NewBoolWrapper(protected)
		return
	}
	e.Values = append(e.Values, gokeepasslib.ValueData{
		Key:   key,
		Value: gokeepasslib.V{Content: value, Protected: w.NewBoolWrapper(protected)},
	})
}

func summaryFrom(e gokeepasslib.Entry, groupUUID string) EntrySummary {
	return EntrySummary{
		UUID:         formatUUID(e.UUID),
		Title:        e.GetContent("Title"),
		Username:     e.GetContent("UserName"),
		URL:          e.GetContent("URL"),
		GroupUUID:    groupUUID,
		CreatedAt:    timeString(e.Times.CreationTime),
		ModifiedAt:   timeString(e.Times.LastModificationTime),
		LastAccessed: timeString(e.Times.LastAccessTime),
	}
}

func walkEntries(groups []gokeepasslib.Group, fn func(*gokeepasslib.Group, *gokeepasslib.Entry)) {
	for i := range groups {
		g := &groups[i]
		for j := range g.Entries {
			fn(g, &g.Entries[j])
		}
		walkEntries(g.Groups, fn)
	}
}

func (db *DB) ListEntries(q Query) ([]EntrySummary, int) {
	text := strings.ToLower(q.Text)
	var all []EntrySummary
	walkEntries(db.inner.Content.Root.Groups, func(g *gokeepasslib.Group, e *gokeepasslib.Entry) {
		s := summaryFrom(*e, formatUUID(g.UUID))
		if text != "" {
			hay := strings.ToLower(s.Title + "\n" + s.Username + "\n" + s.URL)
			if !strings.Contains(hay, text) {
				return
			}
		}
		if q.GroupUUID != "" && s.GroupUUID != q.GroupUUID {
			return
		}
		all = append(all, s)
	})
	total := len(all)
	if q.Page <= 0 {
		q.Page = 1
	}
	if q.PageSize <= 0 {
		q.PageSize = 100
	}
	start := (q.Page - 1) * q.PageSize
	if start < 0 || start >= total {
		return []EntrySummary{}, total
	}
	end := start + q.PageSize
	if end > total {
		end = total
	}
	return all[start:end], total
}

func (db *DB) findEntry(uuid string) (*gokeepasslib.Group, *gokeepasslib.Entry, error) {
	id, err := parseUUID(uuid)
	if err != nil {
		return nil, nil, ErrNotFound
	}
	var foundGroup *gokeepasslib.Group
	var foundEntry *gokeepasslib.Entry
	walkEntries(db.inner.Content.Root.Groups, func(g *gokeepasslib.Group, e *gokeepasslib.Entry) {
		if foundEntry == nil && e.UUID == id {
			foundGroup, foundEntry = g, e
		}
	})
	if foundEntry == nil {
		return nil, nil, ErrNotFound
	}
	return foundGroup, foundEntry, nil
}

func (db *DB) GetEntry(uuid string) (EntryDetail, error) {
	g, e, err := db.findEntry(uuid)
	if err != nil {
		return EntryDetail{}, err
	}
	d := EntryDetail{EntrySummary: summaryFrom(*e, formatUUID(g.UUID))}
	d.Password = e.GetPassword()
	d.Notes = e.GetContent("Notes")
	return d, nil
}

func (db *DB) CreateEntry(in EntryInput) (EntryDetail, error) {
	id, err := parseUUID(in.GroupUUID)
	if err != nil {
		return EntryDetail{}, ErrNotFound
	}
	g := findGroup(db.inner.Content.Root.Groups, id)
	if g == nil {
		return EntryDetail{}, ErrNotFound
	}
	e := gokeepasslib.NewEntry()
	setContent(&e, "Title", in.Title, false)
	setContent(&e, "UserName", in.Username, false)
	setContent(&e, "URL", in.URL, false)
	setContent(&e, "Password", in.Password, true)
	setContent(&e, "Notes", in.Notes, false)
	g.Entries = append(g.Entries, e)
	if err := db.Save(); err != nil {
		return EntryDetail{}, err
	}
	d := EntryDetail{EntrySummary: summaryFrom(e, in.GroupUUID)}
	d.Password, d.Notes = in.Password, in.Notes
	return d, nil
}

func (db *DB) UpdateEntry(uuid string, p EntryPatch) (EntryDetail, error) {
	g, e, err := db.findEntry(uuid)
	if err != nil {
		return EntryDetail{}, err
	}
	if p.Title != nil {
		setContent(e, "Title", *p.Title, false)
	}
	if p.Username != nil {
		setContent(e, "UserName", *p.Username, false)
	}
	if p.URL != nil {
		setContent(e, "URL", *p.URL, false)
	}
	if p.Password != nil {
		setContent(e, "Password", *p.Password, true)
	}
	if p.Notes != nil {
		setContent(e, "Notes", *p.Notes, false)
	}
	if p.GroupUUID != nil && *p.GroupUUID != formatUUID(g.UUID) {
		newID, err := parseUUID(*p.GroupUUID)
		if err != nil {
			return EntryDetail{}, ErrNotFound
		}
		dst := findGroup(db.inner.Content.Root.Groups, newID)
		if dst == nil {
			return EntryDetail{}, ErrNotFound
		}
		moved := *e
		for i := range g.Entries {
			if g.Entries[i].UUID == e.UUID {
				g.Entries = append(g.Entries[:i], g.Entries[i+1:]...)
				break
			}
		}
		dst.Entries = append(dst.Entries, moved)
		e = &dst.Entries[len(dst.Entries)-1]
		g = dst
	}
	e.Times.LastModificationTime = nowPtr()
	if err := db.Save(); err != nil {
		return EntryDetail{}, err
	}
	return db.GetEntry(formatUUID(e.UUID))
}

func (db *DB) DeleteEntry(uuid string) error {
	id, err := parseUUID(uuid)
	if err != nil {
		return ErrNotFound
	}
	var removed bool
	var walk func(groups []gokeepasslib.Group)
	walk = func(groups []gokeepasslib.Group) {
		for i := range groups {
			out := groups[i].Entries[:0]
			for _, e := range groups[i].Entries {
				if e.UUID == id {
					removed = true
					continue
				}
				out = append(out, e)
			}
			groups[i].Entries = out
			walk(groups[i].Groups)
		}
	}
	walk(db.inner.Content.Root.Groups)
	if !removed {
		return ErrNotFound
	}
	return db.Save()
}
```

`internal/httpapi/handlers_entries.go` 的列表与创建示意：

```go
func (s *Server) handleEntriesList(w http.ResponseWriter, r *http.Request) {
	u, _ := userFromContext(r.Context())
	q := vault.Query{
		Text:      r.URL.Query().Get("query"),
		GroupUUID: r.URL.Query().Get("groupUuid"),
		Page:      atoiDefault(r.URL.Query().Get("page"), 1),
		PageSize:  atoiDefault(r.URL.Query().Get("pageSize"), 100),
	}
	var list []vault.EntrySummary
	var total int
	err := s.sessions.WithVault(u.ID, func(db *vault.DB) error {
		list, total = db.ListEntries(q)
		return nil
	})
	if err != nil {
		writeError(w, 423, "E_VAULT_LOCKED", "密码库已锁定")
		return
	}
	writeJSON(w, 200, map[string]any{"entries": list, "total": total, "page": q.Page, "pageSize": q.PageSize})
}

func (s *Server) handleEntryCreate(w http.ResponseWriter, r *http.Request) {
	u, _ := userFromContext(r.Context())
	var in vault.EntryInput
	if err := decodeJSON(r, &in); err != nil || in.Title == "" || in.GroupUUID == "" {
		writeError(w, 400, "E_VALIDATION", "标题与分组不能为空")
		return
	}
	var out vault.EntryDetail
	err := s.sessions.WithVault(u.ID, func(db *vault.DB) error {
		var err error
		out, err = db.CreateEntry(in)
		return err
	})
	if err != nil {
		writeError(w, 423, "E_VAULT_LOCKED", "密码库已锁定")
		return
	}
	writeJSON(w, 200, out)
}
```

`GET/PATCH/DELETE /entries/{uuid}`：

```go
func (s *Server) handleEntryGet(w http.ResponseWriter, r *http.Request) {
	u, _ := userFromContext(r.Context())
	var out vault.EntryDetail
	err := s.sessions.WithVault(u.ID, func(db *vault.DB) error {
		var err error
		out, err = db.GetEntry(r.PathValue("uuid"))
		return err
	})
	writeEntryResult(w, out, err)
}

func (s *Server) handleEntryUpdate(w http.ResponseWriter, r *http.Request) {
	u, _ := userFromContext(r.Context())
	var patch vault.EntryPatch
	if err := decodeJSON(r, &patch); err != nil {
		writeError(w, 400, "E_VALIDATION", "请求无效")
		return
	}
	var out vault.EntryDetail
	err := s.sessions.WithVault(u.ID, func(db *vault.DB) error {
		var err error
		out, err = db.UpdateEntry(r.PathValue("uuid"), patch)
		return err
	})
	writeEntryResult(w, out, err)
}

func (s *Server) handleEntryDelete(w http.ResponseWriter, r *http.Request) {
	u, _ := userFromContext(r.Context())
	err := s.sessions.WithVault(u.ID, func(db *vault.DB) error {
		return db.DeleteEntry(r.PathValue("uuid"))
	})
	if errors.Is(err, vault.ErrNotFound) {
		writeError(w, 404, "E_NOT_FOUND", "条目不存在")
		return
	}
	if err != nil {
		writeError(w, 423, "E_VAULT_LOCKED", "密码库已锁定")
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func writeEntryResult(w http.ResponseWriter, out vault.EntryDetail, err error) {
	if errors.Is(err, vault.ErrNotFound) {
		writeError(w, 404, "E_NOT_FOUND", "条目不存在")
		return
	}
	if err != nil {
		writeError(w, 423, "E_VAULT_LOCKED", "密码库已锁定")
		return
	}
	writeJSON(w, 200, out)
}
```

在 `server.go` 注册：

```go
s.mux.HandleFunc("GET /api/v1/entries", s.handleEntriesList)
s.mux.HandleFunc("POST /api/v1/entries", s.handleEntryCreate)
s.mux.HandleFunc("GET /api/v1/entries/{uuid}", s.handleEntryGet)
s.mux.HandleFunc("PATCH /api/v1/entries/{uuid}", s.handleEntryUpdate)
s.mux.HandleFunc("DELETE /api/v1/entries/{uuid}", s.handleEntryDelete)
```

`atoiDefault`：

```go
func atoiDefault(s string, def int) int {
	if s == "" {
		return def
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < 0 {
		return def
	}
	return n
}
```

- [ ] **Step 4: 运行测试确认通过**

Run: `go test ./internal/vault ./internal/httpapi -run 'TestEntry' -race -v`
Expected: PASS。

- [ ] **Step 5: 提交**

```bash
git add internal/vault internal/httpapi
git commit -m "feat(api): 添加条目 CRUD、迁移与搜索"
```

---

### Task 12: 密码生成器 API

**Files:**
- Create: `internal/secure/generator.go`
- Test: `internal/secure/generator_test.go`
- Create: `internal/httpapi/handlers_password.go`
- Modify: `internal/httpapi/server.go`
- Test: `internal/httpapi/handlers_password_test.go`

**Interfaces:**
- Produces: `secure.Generate(Options) (string, error)`
- Endpoint: `POST /api/v1/password/generate`

- [ ] **Step 1: 写失败测试**

`internal/secure/generator_test.go`：

```go
package secure

import (
	"strings"
	"testing"
)

func TestGenerateHonorsEveryEnabledClass(t *testing.T) {
	pw, err := Generate(Options{Length: 16, Lower: true, Upper: true, Digits: true, Symbols: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(pw) != 16 {
		t.Fatalf("len = %d", len(pw))
	}
	if !strings.ContainsAny(pw, "abcdefghijklmnopqrstuvwxyz") ||
		!strings.ContainsAny(pw, "ABCDEFGHIJKLMNOPQRSTUVWXYZ") ||
		!strings.ContainsAny(pw, "0123456789") ||
		!strings.ContainsAny(pw, "!@#$%^&*()_+-=[]{}|;:,.<>?") {
		t.Fatalf("missing class: %s", pw)
	}
}

func TestGenerateRejectsNoCharsets(t *testing.T) {
	if _, err := Generate(Options{Length: 16}); err == nil {
		t.Fatal("expected error")
	}
}

func TestGenerateRejectsBadLength(t *testing.T) {
	if _, err := Generate(Options{Length: 7, Lower: true}); err == nil {
		t.Fatal("expected error")
	}
}
```

`internal/httpapi/handlers_password_test.go`：

```go
package httpapi

import (
	"encoding/json"
	"net/http"
	"testing"
)

func TestPasswordGenerateAPI(t *testing.T) {
	ts := newTestHTTP(t)
	token := ts.context(t, "u1")
	ts.do(t, http.MethodPost, "/api/v1/vault/create", map[string]any{"masterPassword": "correct horse battery staple"}, "u1", token)

	rec := ts.do(t, http.MethodPost, "/api/v1/password/generate", map[string]any{
		"length": 20, "lower": true, "upper": true, "digits": true, "symbols": true,
	}, "u1", token)
	if rec.Code != 200 {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var body struct {
		Password string `json:"password"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	if len(body.Password) != 20 {
		t.Fatalf("password len=%d", len(body.Password))
	}
}
```

- [ ] **Step 2: 运行测试确认失败**

Run: `go test ./internal/secure -v`
Expected: FAIL，`undefined: Generate`。

- [ ] **Step 3: 写最小实现**

`internal/secure/generator.go`：

```go
package secure

import (
	"crypto/rand"
	"errors"
	"math/big"
	"strings"
)

type Options struct {
	Length          int  `json:"length"`
	Lower           bool `json:"lower"`
	Upper           bool `json:"upper"`
	Digits          bool `json:"digits"`
	Symbols         bool `json:"symbols"`
	ExcludeAmbiguous bool `json:"excludeAmbiguous"`
	AvoidRepeats    bool `json:"avoidRepeats"`
}

const (
	lowerChars  = "abcdefghijklmnopqrstuvwxyz"
	upperChars  = "ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	digitChars  = "0123456789"
	symbolChars = "!@#$%^&*()_+-=[]{}|;:,.<>?"
)

func Generate(o Options) (string, error) {
	if o.Length < 8 || o.Length > 128 {
		return "", errors.New("length must be 8..128")
	}
	var sets []string
	if o.Lower {
		sets = append(sets, lowerChars)
	}
	if o.Upper {
		sets = append(sets, upperChars)
	}
	if o.Digits {
		sets = append(sets, digitChars)
	}
	if o.Symbols {
		sets = append(sets, symbolChars)
	}
	if len(sets) == 0 || o.Length < len(sets) {
		return "", errors.New("no character set selected")
	}
	if o.ExcludeAmbiguous {
		for i := range sets {
			sets[i] = strings.NewReplacer("0", "", "O", "", "1", "", "l", "", "I", "").Replace(sets[i])
		}
	}
	var out []byte
	for _, set := range sets {
		c, err := pick(set)
		if err != nil {
			return "", err
		}
		out = append(out, c)
	}
	all := strings.Join(sets, "")
	for len(out) < o.Length {
		c, err := pick(all)
		if err != nil {
			return "", err
		}
		if o.AvoidRepeats && len(out) > 0 && out[len(out)-1] == c {
			continue
		}
		out = append(out, c)
	}
	if err := shuffle(out); err != nil {
		return "", err
	}
	return string(out), nil
}

func pick(set string) (byte, error) {
	if set == "" {
		return 0, errors.New("empty charset")
	}
	n, err := rand.Int(rand.Reader, big.NewInt(int64(len(set))))
	if err != nil {
		return 0, err
	}
	return set[n.Int64()], nil
}

func shuffle(b []byte) error {
	for i := len(b) - 1; i > 0; i-- {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(i+1)))
		if err != nil {
			return err
		}
		j := int(n.Int64())
		b[i], b[j] = b[j], b[i]
	}
	return nil
}
```

`handlers_password.go`：

```go
func (s *Server) handleGeneratePassword(w http.ResponseWriter, r *http.Request) {
	var opts secure.Options
	if err := decodeJSON(r, &opts); err != nil {
		writeError(w, 400, "E_VALIDATION", "请求无效")
		return
	}
	pw, err := secure.Generate(opts)
	if err != nil {
		writeError(w, 400, "E_VALIDATION", err.Error())
		return
	}
	writeJSON(w, 200, map[string]string{"password": pw})
}
```

注册：

```go
s.mux.HandleFunc("POST /api/v1/password/generate", s.handleGeneratePassword)
```

- [ ] **Step 4: 运行测试确认通过**

Run: `go test ./internal/secure ./internal/httpapi -run 'TestGenerate|TestPassword' -race -v`
Expected: PASS。

- [ ] **Step 5: 提交**

```bash
git add internal/secure internal/httpapi
git commit -m "feat(api): 添加密码生成接口"
```

---

### Task 13: 后端打包骨架与配置修正

**Files:**
- Create: `Makefile`
- Modify: `mixiavault/project.yaml`

**Interfaces:**
- Produces: `make backend` 生成 `rootfs_amd64/bin/mixiavault` 与 `rootfs_arm64/bin/mixiavault`
- Produces: `make test` 运行全部 Go 测试

- [ ] **Step 1: 写失败检查**

```bash
test -x rootfs_amd64/bin/mixiavault && echo ok || echo missing
```
Expected: `missing`。

- [ ] **Step 2: 修改 `project.yaml`**

- `allow_add_access_path: false`
- `start_cmd: bin/mixiavault --port=31573`
- `proxy_path: api/v1`
- `version: 0.1.0`
- 保持 `supports: [pc]`、`open_type: inner`、`only_admin: false`。
- 删除 `depend_docker_version`（非 Docker 应用）。
- 合规链接改为仓库内文档：`privacy_policy_link` 指向 `DISCLAIMER.md` 的公开 URL，`license_agreement_link` 指向仓库 `LICENSE` 的公开 URL。
- 更新 `README.md`：删除“跨平台本地 KDBX4”表述，改为绿联 NAS 原生应用 + 浏览器/PC 客户端入口。

- [ ] **Step 3: 添加 Makefile**

```make
.PHONY: test backend frontend package

test:
	go test ./... -race -cover

backend:
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o mixiavault/rootfs_amd64/bin/mixiavault ./cmd/mixiavault
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -o mixiavault/rootfs_arm64/bin/mixiavault ./cmd/mixiavault
	chmod 0755 mixiavault/rootfs_amd64/bin/mixiavault mixiavault/rootfs_arm64/bin/mixiavault

frontend:
	cd web && npm ci && npm run build
	rm -rf mixiavault/rootfs_common/www/*
	cp -r web/dist/* mixiavault/rootfs_common/www/

package: backend frontend
	ugcli check
	ugcli pack --arch all --build 1
```

- [ ] **Step 4: 验证构建**

Run: `make backend`
Expected: 两个 ELF 文件存在；`file mixiavault/rootfs_amd64/bin/mixiavault` 显示 `ELF 64-bit LSB executable, x86-64`。

- [ ] **Step 5: 提交**

```bash
git add Makefile mixiavault/project.yaml
git commit -m "build: 添加后端交叉编译与打包配置修正"
```

---

### Task 14: KeePass 金样本兼容性测试

**Files:**
- Create: `internal/vault/testdata/*.kdbx`（提交到仓库）
- Create: `internal/vault/golden_test.go`
- Create: `internal/vault/testdata/README.md`

**Interfaces:**
- Consumes: `vault.Open`、`vault.CreateGroup`、`vault.Save`
- Produces: 兼容性回归测试，覆盖 4.0/4.1、AES/ChaCha20、Argon2d、历史记录、Unicode、自定义字段

- [ ] **Step 1: 生成并提交样本**

用 KeePassXC / KeePass 2.x 生成以下文件，统一主密码 `test-password`，放入 `internal/vault/testdata/`：

| 文件 | 版本 | KDF | 加密 | 内容 |
|---|---|---|---|---|
| kdbx40-aes-argon2d.kdbx | 4.0 | Argon2d | AES-256 | 根分组、2 个子分组、3 条条目、Unicode、自定义字段 |
| kdbx40-chacha-argon2d.kdbx | 4.0 | Argon2d | ChaCha20 | 同上 |
| kdbx41-aes-argon2d.kdbx | 4.1 | Argon2d | AES-256 | 含历史记录 |
| kdbx41-chacha-argon2d.kdbx | 4.1 | Argon2d | ChaCha20 | 含历史记录 |
| kdbx40-argon2id.kdbx | 4.0 | Argon2id | AES-256 | 仅用于验证明确拒绝 |
| kdbx31.kdbx | 3.1 | AES-KDF | AES-256 | 仅用于验证不支持提示 |

`testdata/README.md` 写明生成工具版本、主密码与每个样本的用途。

- [ ] **Step 2: 写测试**

`internal/vault/golden_test.go`：

```go
package vault

import (
	"os"
	"path/filepath"
	"testing"
)

func TestGoldenReadWriteReopen(t *testing.T) {
	files, err := filepath.Glob("testdata/kdbx4*-argon2d.kdbx")
	if err != nil || len(files) == 0 {
		t.Fatal("no golden samples")
	}
	for _, src := range files {
		t.Run(filepath.Base(src), func(t *testing.T) {
			raw, err := os.ReadFile(src)
			if err != nil {
				t.Fatal(err)
			}
			dst := filepath.Join(t.TempDir(), filepath.Base(src))
			if err := os.WriteFile(dst, raw, 0o600); err != nil {
				t.Fatal(err)
			}
			db, err := Open(dst, []byte("test-password"))
			if err != nil {
				t.Fatal(err)
			}
			before := db.Groups()
			if _, err := db.CreateGroup(GroupInput{Name: "golden-roundtrip"}); err != nil {
				t.Fatal(err)
			}
			db.Lock()

			db2, err := Open(dst, []byte("test-password"))
			if err != nil {
				t.Fatal(err)
			}
			after := db2.Groups()
			if len(after) != len(before)+1 {
				t.Fatalf("groups before=%d after=%d", len(before), len(after))
			}
			found := false
			for _, g := range after {
				if g.Name == "golden-roundtrip" {
					found = true
				}
			}
			if !found {
				t.Fatal("roundtrip group missing")
			}
			db2.Lock()
		})
	}
}

func TestGoldenArgon2idRejected(t *testing.T) {
	if _, err := Open("testdata/kdbx40-argon2id.kdbx", []byte("test-password")); err != ErrUnsupportedKDF {
		t.Fatalf("err = %v", err)
	}
}

func TestGoldenKDBX3Rejected(t *testing.T) {
	if _, err := Open("testdata/kdbx31.kdbx", []byte("test-password")); err == nil {
		t.Fatal("expected error")
	}
}
```

- [ ] **Step 3: 运行测试**

Run: `go test ./internal/vault -run TestGolden -v`
Expected: PASS；Argon2id 样本返回 `ErrUnsupportedKDF`，KDBX3 返回错误。

- [ ] **Step 4: 提交**

```bash
git add internal/vault/testdata internal/vault/golden_test.go
git commit -m "test(vault): 添加 KeePass 金样本兼容性回归"
```

---

## 自检清单

- [ ] 每个任务都有独立的测试与验证命令。
- [ ] Argon2id 在 `InspectKDBX` 中被拒绝，且有测试。
- [ ] 身份头重复被拒绝，且有测试。
- [ ] 会话管理器使用 `-race` 测试。
- [ ] 保存流程有 bak、baseline 与原子写测试。
- [ ] 所有 API 错误码与设计文档一致。
- [ ] 没有明文密码进入日志或 DTO 列表。

## 执行提示

- 每个任务开始前运行 `go test ./... -race` 确认基线。
- 若 gokeepasslib 的字段名与计划不符，以 `go doc` 为准并立即修正本计划对应代码。
- 前端与发布计划见 `docs/superpowers/plans/2026-10-21-mixia-vault-frontend.md`。
