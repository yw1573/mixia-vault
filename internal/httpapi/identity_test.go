package httpapi

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestIdentityRequiresLoopback(t *testing.T) {
	h := identityMiddleware()(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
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
	h := identityMiddleware()(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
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
	h := identityMiddleware()(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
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

func TestIdentityHealthBypassesAuth(t *testing.T) {
	h := identityMiddleware()(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
	}))
	req := httptest.NewRequest(http.MethodGet, "/api/v1/health", nil)
	req.RemoteAddr = "192.0.2.10:1234"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("status = %d", rec.Code)
	}
}

// TestIdentityRejectsDebugHeader 断言不存在任何调试身份头后门：
// 仅带 X-Debug-User-ID（即使来自回环）也必须被拒绝。
func TestIdentityRejectsDebugHeader(t *testing.T) {
	h := identityMiddleware()(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("handler must not be reached")
	}))
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "127.0.0.1:1234"
	req.Header.Set("X-Debug-User-ID", "dbg1")
	req.Header.Set("Ugreen-User-Name", "bob")
	req.Header.Set("Ugreen-User-Type", "admin")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", rec.Code)
	}
	assertErrorJSON(t, rec, "E_FORBIDDEN")
}

func TestIdentityRejectsEmptyID(t *testing.T) {
	h := identityMiddleware()(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
	}))
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "127.0.0.1:1234"
	req.Header.Set("Ugreen-User-ID", "")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d", rec.Code)
	}
}

func TestUserFromContextMissing(t *testing.T) {
	if _, found := userFromContext(httptest.NewRequest(http.MethodGet, "/", nil).Context()); found {
		t.Fatal("found user in empty context")
	}
}

func TestIsLoopback(t *testing.T) {
	for _, tc := range []struct {
		remote string
		want   bool
	}{
		{"127.0.0.1:1234", true},
		{"[::1]:1234", true},
		{"192.0.2.10:1234", false},
		{"127.0.0.1", false},
		{"not-an-ip:1234", false},
	} {
		if got := isLoopback(tc.remote); got != tc.want {
			t.Errorf("isLoopback(%q) = %v, want %v", tc.remote, got, tc.want)
		}
	}
}
