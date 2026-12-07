package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/yw1573/mixia-vault/internal/settings"
)

type settingsBody struct {
	IdleTimeoutSeconds int `json:"idleTimeoutSeconds"`
}

func decodeSettings(t *testing.T, rec *httptest.ResponseRecorder) settingsBody {
	t.Helper()
	var body settingsBody
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode settings: %v", err)
	}
	return body
}

func TestSettingsGetDefault(t *testing.T) {
	h := newTestHTTP(t)
	rec := h.do(t, http.MethodGet, "/api/v1/settings", nil, "u1", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if body := decodeSettings(t, rec); body.IdleTimeoutSeconds != settings.DefaultIdleTimeoutSeconds {
		t.Fatalf("idle = %d, want %d", body.IdleTimeoutSeconds, settings.DefaultIdleTimeoutSeconds)
	}
}

func TestSettingsPutPersistsAndApplies(t *testing.T) {
	h := newTestHTTP(t)
	csrf := h.context(t, "u1")

	rec := h.do(t, http.MethodPut, "/api/v1/settings", settingsBody{IdleTimeoutSeconds: 120}, "u1", csrf)
	if rec.Code != http.StatusOK {
		t.Fatalf("put status=%d body=%s", rec.Code, rec.Body.String())
	}
	if got := h.mgr.Idle(); got != 120*time.Second {
		t.Fatalf("manager idle = %v, want 2m", got)
	}
	if got := settings.Load(h.s.cfg.DataDir); got.IdleTimeoutSeconds != 120 {
		t.Fatalf("persisted idle = %d, want 120", got.IdleTimeoutSeconds)
	}

	rec = h.do(t, http.MethodGet, "/api/v1/settings", nil, "u1", "")
	if body := decodeSettings(t, rec); body.IdleTimeoutSeconds != 120 {
		t.Fatalf("get after put = %d, want 120", body.IdleTimeoutSeconds)
	}
}

func TestSettingsPutRejectsOutOfRange(t *testing.T) {
	for _, n := range []int{29, 86401} {
		t.Run(itoaTest(n), func(t *testing.T) {
			h := newTestHTTP(t)
			csrf := h.context(t, "u1")

			rec := h.do(t, http.MethodPut, "/api/v1/settings", settingsBody{IdleTimeoutSeconds: n}, "u1", csrf)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
			}
			var body struct {
				Error apiError `json:"error"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatalf("decode error: %v", err)
			}
			if body.Error.Code != "E_VALIDATION" {
				t.Fatalf("code = %q, want E_VALIDATION", body.Error.Code)
			}
			if got := h.mgr.Idle(); got != 10*time.Minute {
				t.Fatalf("manager idle changed to %v", got)
			}
		})
	}
}

func itoaTest(n int) string {
	switch n {
	case 29:
		return "too-small"
	default:
		return "too-large"
	}
}