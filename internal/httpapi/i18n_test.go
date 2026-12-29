package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestParseAcceptLanguage(t *testing.T) {
	cases := []struct {
		header string
		want   string
	}{
		{"", langZhCN},
		{"zh-CN", langZhCN},
		{"zh-TW,zh;q=0.9", langZhCN},
		{"en-US", langEnUS},
		{"en-US,en;q=0.9,zh-CN;q=0.8", langEnUS},
		{"fr-FR,en;q=0.5", langEnUS},
		{"ja-JP", langZhCN},
		{"de-DE,zh-CN;q=0.3", langZhCN},
	}
	for _, tc := range cases {
		if got := parseAcceptLanguage(tc.header); got != tc.want {
			t.Errorf("parseAcceptLanguage(%q) = %q, want %q", tc.header, got, tc.want)
		}
	}
}

// doWithLang 发送带 Accept-Language 的已认证 JSON 请求（同时带 CSRF 头与 Cookie）。
func doWithLang(t *testing.T, h *testHTTP, method, path, userID, csrf, lang string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatalf("encode body: %v", err)
		}
	}
	req, _ := http.NewRequest(method, h.ts.URL+path, &buf)
	req.RemoteAddr = "127.0.0.1:1234"
	req.Header.Set("Ugreen-User-ID", userID)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept-Language", lang)
	if csrf != "" {
		req.Header.Set("X-CSRF-Token", csrf)
		req.AddCookie(&http.Cookie{Name: csrfCookieName(userID), Value: csrf})
	}
	rec := httptest.NewRecorder()
	h.ts.Config.Handler.ServeHTTP(rec, req)
	return rec
}

func TestUnlockErrorLocalizedByAcceptLanguage(t *testing.T) {
	ts := newTestHTTP(t)
	token := ts.context(t, "u1")
	createVault(t, ts, "u1", token)
	ts.do(t, http.MethodPost, "/api/v1/vault/lock", nil, "u1", token)

	cases := []struct {
		lang string
		want string
	}{
		{"en-US", "Incorrect master password"},
		{"en-US,en;q=0.9", "Incorrect master password"},
		{"zh-CN", "主密码不正确"},
		{"", "主密码不正确"},
	}
	for _, tc := range cases {
		rec := doWithLang(t, ts, http.MethodPost, "/api/v1/vault/unlock", "u1", token, tc.lang,
			map[string]any{"masterPassword": "wrong password"})
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("lang=%q status=%d body=%s", tc.lang, rec.Code, rec.Body.String())
		}
		apiErr := decodeErrorBody(t, rec)
		if apiErr.Message != tc.want {
			t.Errorf("lang=%q message = %q, want %q", tc.lang, apiErr.Message, tc.want)
		}
	}
}

func TestCorruptVaultUnlockLocalized(t *testing.T) {
	ts := newTestHTTP(t)
	token := ts.context(t, "u1")
	path := seedVaultWithBackup(t, ts, token, "u1")
	corruptVaultFile(t, path)

	rec := doWithLang(t, ts, http.MethodPost, "/api/v1/vault/unlock", "u1", token, "en-US",
		map[string]any{"masterPassword": testPassword})
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	apiErr := decodeErrorBody(t, rec)
	if apiErr.Code != "E_FILE_CORRUPT" {
		t.Fatalf("code = %q", apiErr.Code)
	}
	if apiErr.Message != "The database file is damaged. You can try restoring from backup." {
		t.Fatalf("message = %q", apiErr.Message)
	}
	if details, ok := apiErr.Details.(map[string]any); !ok || details["backupAvailable"] != true {
		t.Fatalf("details = %#v", apiErr.Details)
	}
}

func TestPasswordGenerateErrorLocalized(t *testing.T) {
	ts := newTestHTTP(t)
	token := ts.context(t, "u1")

	for _, tc := range []struct {
		lang string
		want string
	}{
		{"en-US", "Password length must be 8 to 128"},
		{"zh-CN", "密码长度需为 8 到 128 位"},
	} {
		rec := doWithLang(t, ts, http.MethodPost, "/api/v1/password/generate", "u1", token, tc.lang,
			map[string]any{"length": 5, "lower": true})
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("lang=%q status=%d body=%s", tc.lang, rec.Code, rec.Body.String())
		}
		apiErr := decodeErrorBody(t, rec)
		if apiErr.Message != tc.want {
			t.Errorf("lang=%q message = %q, want %q", tc.lang, apiErr.Message, tc.want)
		}
	}
}
