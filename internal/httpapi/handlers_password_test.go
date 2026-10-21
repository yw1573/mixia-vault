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
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(body.Password) != 20 {
		t.Fatalf("password len=%d", len(body.Password))
	}
}

func TestPasswordGenerateValidation(t *testing.T) {
	ts := newTestHTTP(t)
	token := ts.context(t, "u1")

	// 长度越界
	rec := ts.do(t, http.MethodPost, "/api/v1/password/generate", map[string]any{
		"length": 5, "lower": true,
	}, "u1", token)
	if rec.Code != 400 {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var body struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body.Error.Code != "E_VALIDATION" {
		t.Fatalf("code=%s", body.Error.Code)
	}

	// 未选任何字符类
	rec = ts.do(t, http.MethodPost, "/api/v1/password/generate", map[string]any{
		"length": 16,
	}, "u1", token)
	if rec.Code != 400 {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestPasswordGenerateBadJSON(t *testing.T) {
	ts := newTestHTTP(t)
	token := ts.context(t, "u1")

	rec := ts.doRaw(t, http.MethodPost, "/api/v1/password/generate", []byte("{"), "u1", token)
	if rec.Code != 400 {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}
