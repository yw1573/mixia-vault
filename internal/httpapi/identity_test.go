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

func TestIdentityHealthBypassesAuth(t *testing.T) {
	h := identityMiddleware(false)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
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

func TestIdentityDevDebugHeader(t *testing.T) {
	ok := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, found := userFromContext(r.Context())
		if !found || u.ID != "dbg1" || u.Name != "bob" || u.Type != "admin" {
			t.Fatalf("user = %+v found=%v", u, found)
		}
		w.WriteHeader(200)
	})
	for _, tc := range []struct {
		name string
		dev  bool
		want int
	}{
		{"dev allows debug header", true, 200},
		{"prod rejects debug header", false, http.StatusForbidden},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.RemoteAddr = "127.0.0.1:1234"
			req.Header.Set("X-Debug-User-ID", "dbg1")
			req.Header.Set("Ugreen-User-Name", "bob")
			req.Header.Set("Ugreen-User-Type", "admin")
			rec := httptest.NewRecorder()
			identityMiddleware(tc.dev)(ok).ServeHTTP(rec, req)
			if rec.Code != tc.want {
				t.Fatalf("status = %d, want %d", rec.Code, tc.want)
			}
		})
	}
}

func TestIdentityRejectsEmptyID(t *testing.T) {
	h := identityMiddleware(false)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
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
