package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// doCSV 以 text/csv 发送原始请求体，走完整中间件链。
func doCSV(t *testing.T, h *testHTTP, path, body, userID, csrf string) *httptest.ResponseRecorder {
	t.Helper()
	req, _ := http.NewRequest(http.MethodPost, h.ts.URL+path, strings.NewReader(body))
	req.RemoteAddr = "127.0.0.1:1234"
	req.Header.Set("Ugreen-User-ID", userID)
	req.Header.Set("Content-Type", "text/csv; charset=utf-8")
	if csrf != "" {
		req.Header.Set("X-CSRF-Token", csrf)
		req.AddCookie(&http.Cookie{Name: csrfCookieName(userID), Value: csrf})
	}
	rec := httptest.NewRecorder()
	h.ts.Config.Handler.ServeHTTP(rec, req)
	return rec
}

func TestCSVExportAPI(t *testing.T) {
	ts := newTestHTTP(t)
	token := ts.context(t, "u1")
	createVault(t, ts, "u1", token)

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
		"notes":     "note",
	}, "u1", token)
	if rec.Code != http.StatusOK {
		t.Fatalf("create entry status=%d body=%s", rec.Code, rec.Body.String())
	}

	rec = ts.do(t, http.MethodGet, "/api/v1/export/csv?includePassword=1", nil, "u1", token)
	if rec.Code != http.StatusOK {
		t.Fatalf("export status=%d body=%s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/csv") {
		t.Fatalf("content-type = %q", ct)
	}
	if cd := rec.Header().Get("Content-Disposition"); !strings.Contains(cd, "vault-") || !strings.HasSuffix(cd, `.csv"`) {
		t.Fatalf("content-disposition = %q", cd)
	}
	body := rec.Body.String()
	if !strings.HasPrefix(body, "title,username,url,password,notes,group\n") {
		t.Fatalf("body = %q", body)
	}
	if !strings.Contains(body, "GitHub,alice,https://github.com,s3cret,note,Work") {
		t.Fatalf("body = %q", body)
	}

	// 缺省不导出密码。
	rec = ts.do(t, http.MethodGet, "/api/v1/export/csv", nil, "u1", token)
	if strings.Contains(rec.Body.String(), "s3cret") {
		t.Fatalf("password leaked without flag: %q", rec.Body.String())
	}
}

func TestCSVExportRequiresUnlock(t *testing.T) {
	ts := newTestHTTP(t)
	token := ts.context(t, "u1")
	createVault(t, ts, "u1", token)
	ts.do(t, http.MethodPost, "/api/v1/vault/lock", nil, "u1", token)
	rec := ts.do(t, http.MethodGet, "/api/v1/export/csv", nil, "u1", token)
	if rec.Code != http.StatusLocked {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	assertErrorJSON(t, rec, "E_VAULT_LOCKED")
}

func TestCSVImportAPI(t *testing.T) {
	ts := newTestHTTP(t)
	token := ts.context(t, "u1")
	createVault(t, ts, "u1", token)

	body := "title,username,url,password,notes,group\n" +
		"Mail,alice,https://mail,mpw,mnote,Work/Email\n" +
		"Home,carol,https://home,hpw,hnote,\n"
	rec := doCSV(t, ts, "/api/v1/import/csv?strategy=skip", body, "u1", token)
	if rec.Code != http.StatusOK {
		t.Fatalf("import status=%d body=%s", rec.Code, rec.Body.String())
	}
	var result struct {
		Imported      int `json:"imported"`
		Skipped       int `json:"skipped"`
		Failed        int `json:"failed"`
		CreatedGroups int `json:"createdGroups"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode: %v body=%s", err, rec.Body.String())
	}
	if result.Imported != 2 || result.Skipped != 0 || result.Failed != 0 || result.CreatedGroups != 2 {
		t.Fatalf("result = %+v", result)
	}

	// 导入结果可通过条目接口读回。
	rec = ts.do(t, http.MethodGet, "/api/v1/entries?query=mail", nil, "u1", token)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"title":"Mail"`) {
		t.Fatalf("list status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestCSVImportRequiresCSRF(t *testing.T) {
	ts := newTestHTTP(t)
	token := ts.context(t, "u1")
	createVault(t, ts, "u1", token)
	rec := doCSV(t, ts, "/api/v1/import/csv", "title\nx\n", "u1", "")
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	assertErrorJSON(t, rec, "E_CSRF")
}

func TestCSVImportRequiresUnlock(t *testing.T) {
	ts := newTestHTTP(t)
	token := ts.context(t, "u1")
	rec := doCSV(t, ts, "/api/v1/import/csv", "title\nx\n", "u1", token)
	if rec.Code != http.StatusLocked {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	assertErrorJSON(t, rec, "E_VAULT_LOCKED")
}

func TestCSVImportInvalidBody(t *testing.T) {
	ts := newTestHTTP(t)
	token := ts.context(t, "u1")
	createVault(t, ts, "u1", token)
	rec := doCSV(t, ts, "/api/v1/import/csv", "title\n\"unterminated\n", "u1", token)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	assertErrorJSON(t, rec, "E_VALIDATION")
}
