package httpapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/yw1573/mixia-vault/internal/session"
	"github.com/yw1573/mixia-vault/internal/vault"
)

const testPassword = "correct horse battery staple"

func createVault(t *testing.T, h *testHTTP, userID, token string) {
	t.Helper()
	rec := h.do(t, http.MethodPost, "/api/v1/vault/create",
		map[string]any{"masterPassword": testPassword}, userID, token)
	if rec.Code != http.StatusOK {
		t.Fatalf("create status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func exportVault(t *testing.T, h *testHTTP, userID, token string) []byte {
	t.Helper()
	rec := h.do(t, http.MethodPost, "/api/v1/vault/export", nil, userID, token)
	if rec.Code != http.StatusOK {
		t.Fatalf("export status=%d body=%s", rec.Code, rec.Body.String())
	}
	return rec.Body.Bytes()
}

type vaultContextBody struct {
	Vault struct {
		Exists   bool `json:"exists"`
		Unlocked bool `json:"unlocked"`
	} `json:"vault"`
}

func vaultContext(t *testing.T, h *testHTTP, userID, token string) vaultContextBody {
	t.Helper()
	rec := h.do(t, http.MethodGet, "/api/v1/context", nil, userID, token)
	if rec.Code != http.StatusOK {
		t.Fatalf("context status=%d body=%s", rec.Code, rec.Body.String())
	}
	var got vaultContextBody
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode context: %v", err)
	}
	return got
}

func TestVaultLifecycle(t *testing.T) {
	ts := newTestHTTP(t)
	token := ts.context(t, "u1")
	createVault(t, ts, "u1", token)
	if got := vaultContext(t, ts, "u1", token).Vault; !got.Exists || !got.Unlocked {
		t.Fatalf("vault after create = %+v", got)
	}

	rec := ts.do(t, http.MethodPost, "/api/v1/vault/lock", nil, "u1", token)
	if rec.Code != http.StatusOK {
		t.Fatalf("lock status=%d body=%s", rec.Code, rec.Body.String())
	}
	if got := vaultContext(t, ts, "u1", token).Vault; !got.Exists || got.Unlocked {
		t.Fatalf("vault after lock = %+v", got)
	}
}

func TestVaultCreateRejectsShortPassword(t *testing.T) {
	ts := newTestHTTP(t)
	token := ts.context(t, "u1")
	rec := ts.do(t, http.MethodPost, "/api/v1/vault/create",
		map[string]any{"masterPassword": "short"}, "u1", token)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	assertErrorJSON(t, rec, "E_VALIDATION")
}

func TestVaultCreateConflict(t *testing.T) {
	ts := newTestHTTP(t)
	token := ts.context(t, "u1")
	createVault(t, ts, "u1", token)
	rec := ts.do(t, http.MethodPost, "/api/v1/vault/create",
		map[string]any{"masterPassword": testPassword}, "u1", token)
	if rec.Code != http.StatusConflict {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	assertErrorJSON(t, rec, "E_VAULT_EXISTS")
}

func TestVaultUnlockWrongPassword(t *testing.T) {
	ts := newTestHTTP(t)
	token := ts.context(t, "u1")
	createVault(t, ts, "u1", token)
	ts.do(t, http.MethodPost, "/api/v1/vault/lock", nil, "u1", token)
	rec := ts.do(t, http.MethodPost, "/api/v1/vault/unlock",
		map[string]any{"masterPassword": "wrong password"}, "u1", token)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	assertErrorJSON(t, rec, "E_INVALID_PASSWORD")
	if got := vaultContext(t, ts, "u1", token).Vault; got.Unlocked {
		t.Fatal("vault must stay locked after wrong password")
	}
}

func TestVaultUnlockSuccess(t *testing.T) {
	ts := newTestHTTP(t)
	token := ts.context(t, "u1")
	createVault(t, ts, "u1", token)
	ts.do(t, http.MethodPost, "/api/v1/vault/lock", nil, "u1", token)

	rec := ts.do(t, http.MethodPost, "/api/v1/vault/unlock",
		map[string]any{"masterPassword": testPassword}, "u1", token)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if got := vaultContext(t, ts, "u1", token).Vault; !got.Unlocked {
		t.Fatalf("vault after unlock = %+v", got)
	}
}

func TestVaultUnlockNotFound(t *testing.T) {
	ts := newTestHTTP(t)
	token := ts.context(t, "u1")
	rec := ts.do(t, http.MethodPost, "/api/v1/vault/unlock",
		map[string]any{"masterPassword": testPassword}, "u1", token)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	assertErrorJSON(t, rec, "E_VAULT_NOT_FOUND")
}

func TestVaultLockIdempotent(t *testing.T) {
	ts := newTestHTTP(t)
	token := ts.context(t, "u1")
	for i := 0; i < 2; i++ {
		rec := ts.do(t, http.MethodPost, "/api/v1/vault/lock", nil, "u1", token)
		if rec.Code != http.StatusOK {
			t.Fatalf("lock #%d status=%d body=%s", i, rec.Code, rec.Body.String())
		}
	}
}

func TestVaultExportRequiresUnlock(t *testing.T) {
	ts := newTestHTTP(t)
	token := ts.context(t, "u1")
	createVault(t, ts, "u1", token)
	ts.do(t, http.MethodPost, "/api/v1/vault/lock", nil, "u1", token)
	rec := ts.do(t, http.MethodPost, "/api/v1/vault/export", nil, "u1", token)
	if rec.Code != http.StatusLocked {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	assertErrorJSON(t, rec, "E_VAULT_LOCKED")
}

func TestVaultExportReturnsRawKDBX(t *testing.T) {
	ts := newTestHTTP(t)
	token := ts.context(t, "u1")
	createVault(t, ts, "u1", token)
	rec := ts.do(t, http.MethodPost, "/api/v1/vault/export", nil, "u1", token)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/octet-stream" {
		t.Fatalf("Content-Type = %q", ct)
	}
	if cd := rec.Header().Get("Content-Disposition"); !strings.Contains(cd, "vault.kdbx") {
		t.Fatalf("Content-Disposition = %q", cd)
	}
	want := []byte{0x03, 0xD9, 0xA2, 0x9A}
	if !bytes.HasPrefix(rec.Body.Bytes(), want) {
		t.Fatalf("body does not start with kdbx signature: %x", rec.Body.Bytes()[:min(8, rec.Body.Len())])
	}
}

func TestVaultImportThenUnlock(t *testing.T) {
	ts := newTestHTTP(t)
	srcToken := ts.context(t, "u1")
	createVault(t, ts, "u1", srcToken)
	data := exportVault(t, ts, "u1", srcToken)

	dstToken := ts.context(t, "u2")
	rec := ts.doRaw(t, http.MethodPost, "/api/v1/vault/import", data, "u2", dstToken)
	if rec.Code != http.StatusOK {
		t.Fatalf("import status=%d body=%s", rec.Code, rec.Body.String())
	}
	if got := vaultContext(t, ts, "u2", dstToken).Vault; !got.Exists || got.Unlocked {
		t.Fatalf("vault after import = %+v", got)
	}
	rec = ts.do(t, http.MethodPost, "/api/v1/vault/unlock",
		map[string]any{"masterPassword": testPassword}, "u2", dstToken)
	if rec.Code != http.StatusOK {
		t.Fatalf("unlock status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestVaultImportConflictAndReplace(t *testing.T) {
	ts := newTestHTTP(t)
	token := ts.context(t, "u1")
	createVault(t, ts, "u1", token)
	data := exportVault(t, ts, "u1", token)

	rec := ts.doRaw(t, http.MethodPost, "/api/v1/vault/import", data, "u1", token)
	if rec.Code != http.StatusConflict {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	assertErrorJSON(t, rec, "E_VAULT_EXISTS")

	rec = ts.doRaw(t, http.MethodPost, "/api/v1/vault/import?replace=true", data, "u1", token)
	if rec.Code != http.StatusOK {
		t.Fatalf("replace status=%d body=%s", rec.Code, rec.Body.String())
	}
	// 导入替换磁盘文件后，旧内存会话必须失效，避免使用过期基线。
	if got := vaultContext(t, ts, "u1", token).Vault; got.Unlocked {
		t.Fatalf("vault after replace import = %+v", got)
	}
}

func TestVaultImportInvalidFormat(t *testing.T) {
	ts := newTestHTTP(t)
	token := ts.context(t, "u1")
	rec := ts.doRaw(t, http.MethodPost, "/api/v1/vault/import", []byte("not a kdbx"), "u1", token)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	assertErrorJSON(t, rec, "E_FILE_CORRUPT")
}

// TestVaultImportAcceptsMultiMiBBody 验证导入路径放宽到 64 MiB，
// 而不是被通用 1 MiB 请求体上限拦截。
func TestVaultImportAcceptsMultiMiBBody(t *testing.T) {
	ts := newTestHTTP(t)
	token := ts.context(t, "u1")
	body := bytes.Repeat([]byte{0}, 2<<20)
	rec := ts.doRaw(t, http.MethodPost, "/api/v1/vault/import", body, "u1", token)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	assertErrorJSON(t, rec, "E_FILE_CORRUPT")
}

func TestVaultUnlockRateLimited(t *testing.T) {
	ts := newTestHTTP(t)
	token := ts.context(t, "u1")
	createVault(t, ts, "u1", token)
	ts.do(t, http.MethodPost, "/api/v1/vault/lock", nil, "u1", token)

	for i := 0; i < 5; i++ {
		ts.s.limiter.Fail("u1")
	}
	rec := ts.do(t, http.MethodPost, "/api/v1/vault/unlock",
		map[string]any{"masterPassword": testPassword}, "u1", token)
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	assertErrorJSON(t, rec, "E_RATE_LIMITED")
	if got := rec.Header().Get("Retry-After"); got != "1" {
		t.Fatalf("Retry-After = %q, want 1", got)
	}
}

func TestCreateOptionsDefaultsAndClamps(t *testing.T) {
	def := createOptions(createRequest{})
	if def.KDBXVersion != "4.0" || def.Cipher != "aes256" {
		t.Fatalf("defaults = %+v", def)
	}
	if def.Iterations != 3 || def.MemoryBytes != 64<<20 || def.Parallelism != 2 {
		t.Fatalf("default KDF = %+v", def)
	}

	got := createOptions(createRequest{
		KDBXVersion: "4.1",
		Cipher:      "chacha20",
		KDFParams:   &kdfParams{Iterations: 10, MemoryMiB: 256, Parallelism: 4},
	})
	if got.KDBXVersion != "4.1" || got.Cipher != "chacha20" {
		t.Fatalf("version/cipher = %+v", got)
	}
	if got.Iterations != 10 || got.MemoryBytes != 256<<20 || got.Parallelism != 4 {
		t.Fatalf("kdf = %+v", got)
	}

	// 非法值回落到默认值，不进入 KDF。
	got = createOptions(createRequest{
		KDBXVersion: "3.1",
		Cipher:      "des",
		KDFParams:   &kdfParams{Iterations: 100, MemoryMiB: 1, Parallelism: 9},
	})
	if got != def {
		t.Fatalf("invalid options = %+v, want defaults", got)
	}
}

func TestWriteVaultErrorMapping(t *testing.T) {
	tests := []struct {
		err    error
		status int
		code   string
	}{
		{vault.ErrUnsupportedKDF, http.StatusUnprocessableEntity, "E_UNSUPPORTED_KDF"},
		{vault.ErrInvalidFormat, http.StatusUnprocessableEntity, "E_FILE_CORRUPT"},
		{vault.ErrCorrupt, http.StatusUnprocessableEntity, "E_FILE_CORRUPT"},
		{vault.ErrUnsupportedContent, http.StatusUnprocessableEntity, "E_UNSUPPORTED_CONTENT"},
		{vault.ErrConflict, http.StatusConflict, "E_CONFLICT"},
		{vault.ErrVaultExists, http.StatusConflict, "E_VAULT_EXISTS"},
		{vault.ErrTooLarge, http.StatusRequestEntityTooLarge, "E_VALIDATION"},
		{vault.ErrInvalidKDFParams, http.StatusBadRequest, "E_VALIDATION"},
		{vault.ErrInvalidOption, http.StatusBadRequest, "E_VALIDATION"},
		{vault.ErrWrongPassword, http.StatusUnauthorized, "E_INVALID_PASSWORD"},
		{vault.ErrLocked, http.StatusLocked, "E_VAULT_LOCKED"},
		{session.ErrLocked, http.StatusLocked, "E_VAULT_LOCKED"},
		{errors.New("boom"), http.StatusInternalServerError, "E_INTERNAL"},
	}
	for _, tc := range tests {
		rec := httptest.NewRecorder()
		writeVaultError(rec, tc.err)
		if rec.Code != tc.status {
			t.Errorf("%v: status=%d, want %d", tc.err, rec.Code, tc.status)
			continue
		}
		var body struct {
			Error apiError `json:"error"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Errorf("%v: decode %q: %v", tc.err, rec.Body.String(), err)
			continue
		}
		if body.Error.Code != tc.code {
			t.Errorf("%v: code=%q, want %q", tc.err, body.Error.Code, tc.code)
		}
	}
}
