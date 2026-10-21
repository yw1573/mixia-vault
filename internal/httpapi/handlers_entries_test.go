package httpapi

import (
	"encoding/json"
	"net/http"
	"strings"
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
		UUID  string `json:"uuid"`
		Title string `json:"title"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &e)
	if e.UUID == "" || e.Title != "GitHub" {
		t.Fatalf("created = %+v body=%s", e, rec.Body.String())
	}

	rec = ts.do(t, http.MethodGet, "/api/v1/entries?query=github", nil, "u1", token)
	if rec.Code != 200 {
		t.Fatalf("list status=%d", rec.Code)
	}
	var list struct {
		Entries []struct {
			Title    string `json:"title"`
			Password string `json:"password"`
			Notes    string `json:"notes"`
		} `json:"entries"`
		Total int `json:"total"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &list)
	if len(list.Entries) != 1 || list.Entries[0].Title != "GitHub" || list.Total != 1 {
		t.Fatalf("entries = %+v", list.Entries)
	}
	// 列表绝不返回密码或备注。
	if strings.Contains(rec.Body.String(), "s3cret") || strings.Contains(rec.Body.String(), "work account") {
		t.Fatalf("list leaked secret fields: %s", rec.Body.String())
	}

	rec = ts.do(t, http.MethodGet, "/api/v1/entries/"+e.UUID, nil, "u1", token)
	if rec.Code != 200 {
		t.Fatalf("get status=%d body=%s", rec.Code, rec.Body.String())
	}
	var detail struct {
		Password string `json:"password"`
		Notes    string `json:"notes"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &detail)
	if detail.Password != "s3cret" || detail.Notes != "work account" {
		t.Fatalf("detail = %+v", detail)
	}

	newTitle := "GitHub Work"
	rec = ts.do(t, http.MethodPatch, "/api/v1/entries/"+e.UUID, map[string]any{"title": newTitle}, "u1", token)
	if rec.Code != 200 {
		t.Fatalf("patch status=%d body=%s", rec.Code, rec.Body.String())
	}
	var updated struct {
		Title string `json:"title"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &updated)
	if updated.Title != newTitle {
		t.Fatalf("updated = %+v", updated)
	}

	rec = ts.do(t, http.MethodDelete, "/api/v1/entries/"+e.UUID, nil, "u1", token)
	if rec.Code != 200 {
		t.Fatalf("delete status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestEntryValidationAndErrors(t *testing.T) {
	ts := newTestHTTP(t)
	token := ts.context(t, "u1")
	ts.do(t, http.MethodPost, "/api/v1/vault/create", map[string]any{"masterPassword": "correct horse battery staple"}, "u1", token)
	rec := ts.do(t, http.MethodPost, "/api/v1/groups", map[string]any{"name": "Work"}, "u1", token)
	var g struct {
		UUID string `json:"uuid"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &g)

	// 标题为空 → 400。
	rec = ts.do(t, http.MethodPost, "/api/v1/entries", map[string]any{"groupUuid": g.UUID, "title": ""}, "u1", token)
	if rec.Code != 400 {
		t.Fatalf("empty title status=%d body=%s", rec.Code, rec.Body.String())
	}
	// 分组为空 → 400。
	rec = ts.do(t, http.MethodPost, "/api/v1/entries", map[string]any{"groupUuid": "", "title": "X"}, "u1", token)
	if rec.Code != 400 {
		t.Fatalf("empty group status=%d body=%s", rec.Code, rec.Body.String())
	}
	// 分组不存在 → 404。
	rec = ts.do(t, http.MethodPost, "/api/v1/entries", map[string]any{"groupUuid": "00112233445566778899aabbccddeeff", "title": "X"}, "u1", token)
	if rec.Code != 404 {
		t.Fatalf("unknown group status=%d body=%s", rec.Code, rec.Body.String())
	}
	// 条目不存在 → 404。
	unknown := "00112233445566778899aabbccddeeff"
	if rec = ts.do(t, http.MethodGet, "/api/v1/entries/"+unknown, nil, "u1", token); rec.Code != 404 {
		t.Fatalf("get unknown status=%d", rec.Code)
	}
	if rec = ts.do(t, http.MethodPatch, "/api/v1/entries/"+unknown, map[string]any{"title": "x"}, "u1", token); rec.Code != 404 {
		t.Fatalf("patch unknown status=%d", rec.Code)
	}
	if rec = ts.do(t, http.MethodDelete, "/api/v1/entries/"+unknown, nil, "u1", token); rec.Code != 404 {
		t.Fatalf("delete unknown status=%d", rec.Code)
	}

	// PATCH 标题为空 → 400。
	rec = ts.do(t, http.MethodPost, "/api/v1/entries", map[string]any{"groupUuid": g.UUID, "title": "Keep"}, "u1", token)
	var e struct {
		UUID string `json:"uuid"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &e)
	if rec = ts.do(t, http.MethodPatch, "/api/v1/entries/"+e.UUID, map[string]any{"title": ""}, "u1", token); rec.Code != 400 {
		t.Fatalf("patch empty title status=%d", rec.Code)
	}
}

// TestEntriesListPageSizeClamped 断言 pageSize 夹紧到 500（设计 7.1）。
func TestEntriesListPageSizeClamped(t *testing.T) {
	ts := newTestHTTP(t)
	token := ts.context(t, "u1")
	createVault(t, ts, "u1", token)

	rec := ts.do(t, http.MethodGet, "/api/v1/entries?pageSize=1000", nil, "u1", token)
	if rec.Code != 200 {
		t.Fatalf("list status=%d body=%s", rec.Code, rec.Body.String())
	}
	var body struct {
		PageSize int `json:"pageSize"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body.PageSize != 500 {
		t.Fatalf("pageSize = %d, want 500", body.PageSize)
	}
}
