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

// testHTTP 构造真实 Server + session.Manager + 临时 DataDir。
// Server 以 httptest.Server 启动，请求走完整 Handler 链。
type testHTTP struct {
	ts  *httptest.Server
	s   *Server
	mgr *session.Manager
}

func newTestHTTP(t *testing.T) *testHTTP {
	t.Helper()
	cfg := config.Config{
		DataDir:            t.TempDir(),
		CookieSecure:       false,
		DevInsecureHeaders: true,
		IdleTimeout:        10 * time.Minute,
	}
	mgr := session.NewManager(cfg.IdleTimeout, time.Now)
	s := New(cfg)
	s.SetSessionManager(mgr)
	ts := httptest.NewServer(s.Handler())
	t.Cleanup(ts.Close)
	return &testHTTP{ts: ts, s: s, mgr: mgr}
}

// context 调用 /api/v1/context 取 CSRF 令牌。
func (h *testHTTP) context(t *testing.T, userID string) string {
	t.Helper()
	req, _ := http.NewRequest(http.MethodGet, h.ts.URL+"/api/v1/context", nil)
	req.RemoteAddr = "127.0.0.1:1234"
	req.Header.Set("X-Debug-User-ID", userID)
	rec := httptest.NewRecorder()
	h.ts.Config.Handler.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("context status=%d body=%s", rec.Code, rec.Body.String())
	}
	var body struct {
		CSRF string `json:"csrfToken"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode context: %v", err)
	}
	return body.CSRF
}

// do 发送 JSON 请求；csrf 同时作为 Cookie 与 X-CSRF-Token 头发送。
func (h *testHTTP) do(t *testing.T, method, path string, body any, userID, csrf string) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatalf("encode body: %v", err)
		}
	}
	return h.doRaw(t, method, path, buf.Bytes(), userID, csrf)
}

// doRaw 发送原始字节请求，供导入二进制库使用。
func (h *testHTTP) doRaw(t *testing.T, method, path string, body []byte, userID, csrf string) *httptest.ResponseRecorder {
	t.Helper()
	req, _ := http.NewRequest(method, h.ts.URL+path, bytes.NewReader(body))
	req.RemoteAddr = "127.0.0.1:1234"
	req.Header.Set("X-Debug-User-ID", userID)
	req.Header.Set("Content-Type", "application/json")
	if csrf != "" {
		req.Header.Set("X-CSRF-Token", csrf)
		req.AddCookie(&http.Cookie{Name: csrfCookieName, Value: csrf})
	}
	rec := httptest.NewRecorder()
	h.ts.Config.Handler.ServeHTTP(rec, req)
	return rec
}
