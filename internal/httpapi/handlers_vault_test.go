package httpapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/yw1573/mixia-vault/internal/session"
	"github.com/yw1573/mixia-vault/internal/users"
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
	if cd := rec.Header().Get("Content-Disposition"); !strings.HasPrefix(cd, `attachment; filename="vault-`) || !strings.HasSuffix(cd, `.kdbx"`) {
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
	assertErrorJSON(t, rec, "E_INVALID_FORMAT")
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
	assertErrorJSON(t, rec, "E_INVALID_FORMAT")
}

// TestVaultUnlockRateLimitedByHandler 通过 handler 真实走 Open 失败路径，
// 确保限速接线（Fail 调用）存在，而不是只依赖直接调用 Limiter。
func TestVaultUnlockRateLimitedByHandler(t *testing.T) {
	ts := newTestHTTP(t)
	token := ts.context(t, "u1")
	rec := ts.do(t, http.MethodPost, "/api/v1/vault/create", map[string]any{
		"masterPassword": testPassword,
		"kdfParams":      map[string]any{"iterations": 2, "memoryMiB": 64, "parallelism": 1},
	}, "u1", token)
	if rec.Code != http.StatusOK {
		t.Fatalf("create status=%d body=%s", rec.Code, rec.Body.String())
	}
	ts.do(t, http.MethodPost, "/api/v1/vault/lock", nil, "u1", token)

	for i := 0; i < 5; i++ {
		rec := ts.do(t, http.MethodPost, "/api/v1/vault/unlock",
			map[string]any{"masterPassword": "wrong password"}, "u1", token)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("attempt %d status=%d body=%s", i+1, rec.Code, rec.Body.String())
		}
	}
	rec = ts.do(t, http.MethodPost, "/api/v1/vault/unlock",
		map[string]any{"masterPassword": testPassword}, "u1", token)
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	assertErrorJSON(t, rec, "E_RATE_LIMITED")
	if got := rec.Header().Get("Retry-After"); got != "1" {
		t.Fatalf("Retry-After = %q, want 1", got)
	}
}

// TestVaultUnlockStructuralErrorNotCounted 断言结构性错误不消耗尝试次数。
func TestVaultUnlockStructuralErrorNotCounted(t *testing.T) {
	ts := newTestHTTP(t)
	token := ts.context(t, "u1")
	path, err := users.VaultPath(ts.s.cfg.DataDir, "u1")
	if err != nil {
		t.Fatal(err)
	}
	if err := users.EnsureUserDir(path); err != nil {
		t.Fatal(err)
	}
	// 合法 KDBX 4 签名 + Argon2id UUID → InspectKDBX 返回 ErrUnsupportedKDF。
	header := []byte{0x03, 0xD9, 0xA2, 0x9A, 0x67, 0xFB, 0x4B, 0xB5, 0x00, 0x00, 0x04, 0x00}
	header = append(header, []byte{0x9E, 0x29, 0x8B, 0x19, 0x56, 0xDB, 0x47, 0x73, 0xB2, 0x3D, 0xFC, 0x3E, 0xC6, 0xF0, 0xA1, 0xE6}...)
	if err := os.WriteFile(path, header, 0o600); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 6; i++ {
		rec := ts.do(t, http.MethodPost, "/api/v1/vault/unlock",
			map[string]any{"masterPassword": testPassword}, "u1", token)
		if rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("attempt %d status=%d body=%s", i+1, rec.Code, rec.Body.String())
		}
		assertErrorJSON(t, rec, "E_UNSUPPORTED_KDF")
	}
}

// TestVaultCreatePasswordRunes 校验按字符（rune）计数及上限。
func TestVaultCreatePasswordRunes(t *testing.T) {
	ts := newTestHTTP(t)
	token := ts.context(t, "u1")

	rec := ts.do(t, http.MethodPost, "/api/v1/vault/create",
		map[string]any{"masterPassword": strings.Repeat("a", 1025)}, "u1", token)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("long password status=%d body=%s", rec.Code, rec.Body.String())
	}
	assertErrorJSON(t, rec, "E_VALIDATION")

	// 8 个中文字符 = 24 字节，按 rune 计数应通过长度校验。
	token2 := ts.context(t, "u2")
	rec = ts.do(t, http.MethodPost, "/api/v1/vault/create",
		map[string]any{"masterPassword": "密码密码密码密码"}, "u2", token2)
	if rec.Code != http.StatusOK {
		t.Fatalf("multibyte password status=%d body=%s", rec.Code, rec.Body.String())
	}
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
		{vault.ErrInvalidFormat, http.StatusUnprocessableEntity, "E_INVALID_FORMAT"},
		{vault.ErrCorrupt, http.StatusUnprocessableEntity, "E_FILE_CORRUPT"},
		{vault.ErrBackupNotFound, http.StatusNotFound, "E_BACKUP_NOT_FOUND"},
		{vault.ErrBackupUnusable, http.StatusUnprocessableEntity, "E_BACKUP_UNUSABLE"},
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

// TestWriteSaveErrorMapping 断言写库路径未识别错误映射为 E_SAVE_FAILED，
// 已知哨兵仍按表映射；writeVaultError 默认保持 E_INTERNAL。
func TestWriteSaveErrorMapping(t *testing.T) {
	rec := httptest.NewRecorder()
	writeSaveError(rec, errors.New("disk full"))
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
	assertErrorJSON(t, rec, "E_SAVE_FAILED")

	rec = httptest.NewRecorder()
	writeSaveError(rec, vault.ErrConflict)
	if rec.Code != http.StatusConflict {
		t.Fatalf("conflict status = %d, want 409", rec.Code)
	}
	assertErrorJSON(t, rec, "E_CONFLICT")

	rec = httptest.NewRecorder()
	writeVaultError(rec, errors.New("boom"))
	assertErrorJSON(t, rec, "E_INTERNAL")
}

// TestRequestBodyTooLarge 非导入端点请求体超过 1 MiB 返回 413 而非 400（设计 7.1）。
func TestRequestBodyTooLarge(t *testing.T) {
	ts := newTestHTTP(t)
	token := ts.context(t, "u1")
	body := []byte(`{"masterPassword":"` + strings.Repeat("a", 1<<20) + `"}`)
	for _, path := range []string{"/api/v1/vault/create", "/api/v1/entries"} {
		rec := ts.doRaw(t, http.MethodPost, path, body, "u1", token)
		if rec.Code != http.StatusRequestEntityTooLarge {
			t.Fatalf("%s status=%d body=%s", path, rec.Code, rec.Body.String())
		}
		assertErrorJSON(t, rec, "E_VALIDATION")
	}
}

// TestExportFilenameFormat 锚定导出文件名 vault-<UTC 时间戳>.kdbx（设计 8.5）。
func TestExportFilenameFormat(t *testing.T) {
	got := exportFilename(time.Date(2026, 10, 21, 8, 9, 10, 0, time.UTC))
	if want := "vault-20261021T080910Z.kdbx"; got != want {
		t.Fatalf("exportFilename = %q, want %q", got, want)
	}
	// 非 UTC 输入必须先转 UTC。
	got = exportFilename(time.Date(2026, 10, 21, 23, 0, 0, 0, time.FixedZone("CST", 8*3600)))
	if want := "vault-20261021T150000Z.kdbx"; got != want {
		t.Fatalf("exportFilename cst = %q, want %q", got, want)
	}
}

// fillKDFSlots 占满 Server 的 KDF 闸门槽位；容量必须为 2（设计 §7.2）。
func fillKDFSlots(t *testing.T, ts *testHTTP) {
	t.Helper()
	if got := cap(ts.s.kdfSlots); got != 2 {
		t.Fatalf("kdfSlots capacity = %d, want 2", got)
	}
	for i := 0; i < 2; i++ {
		select {
		case ts.s.kdfSlots <- struct{}{}:
		case <-time.After(time.Second):
			t.Fatalf("占位 %d 超时：KDF 闸门缺失或容量不足", i+1)
		}
	}
}

// drainKDFSlots 释放 fillKDFSlots 占用的两个槽位。
func drainKDFSlots(ts *testHTTP) {
	<-ts.s.kdfSlots
	<-ts.s.kdfSlots
}

// TestVaultKDFQueueBeyondTwoSlots 断言闸门满时第三个 KDF 请求排队而非并行，
// 即在途 KDF 始终 ≤2（设计 §7.2 防止 Argon2 内存叠加 OOM）。
func TestVaultKDFQueueBeyondTwoSlots(t *testing.T) {
	ts := newTestHTTP(t)
	token := ts.context(t, "u1")
	createVault(t, ts, "u1", token)
	ts.do(t, http.MethodPost, "/api/v1/vault/lock", nil, "u1", token)

	// 阶段一：unlock 在闸门满时必须排队。
	fillKDFSlots(t, ts)
	unlockDone := make(chan *httptest.ResponseRecorder, 1)
	go func() {
		unlockDone <- ts.do(t, http.MethodPost, "/api/v1/vault/unlock",
			map[string]any{"masterPassword": testPassword}, "u1", token)
	}()
	select {
	case <-unlockDone:
		t.Fatal("闸门已满，unlock 未排队直接执行")
	case <-time.After(150 * time.Millisecond):
	}
	drainKDFSlots(ts)
	select {
	case rec := <-unlockDone:
		if rec.Code != http.StatusOK {
			t.Fatalf("unlock status=%d body=%s", rec.Code, rec.Body.String())
		}
	case <-time.After(10 * time.Second):
		t.Fatal("unlock 在闸门释放后仍未完成")
	}

	// 阶段二：create 同样受闸门约束。
	token2 := ts.context(t, "u2")
	fillKDFSlots(t, ts)
	createDone := make(chan *httptest.ResponseRecorder, 1)
	go func() {
		createDone <- ts.do(t, http.MethodPost, "/api/v1/vault/create",
			map[string]any{"masterPassword": testPassword}, "u2", token2)
	}()
	select {
	case <-createDone:
		t.Fatal("闸门已满，create 未排队直接执行")
	case <-time.After(150 * time.Millisecond):
	}
	drainKDFSlots(ts)
	select {
	case rec := <-createDone:
		if rec.Code != http.StatusOK {
			t.Fatalf("create status=%d body=%s", rec.Code, rec.Body.String())
		}
	case <-time.After(10 * time.Second):
		t.Fatal("create 在闸门释放后仍未完成")
	}
}

// corruptVaultFile 翻转磁盘上 vault.kdbx 的一个字节，使其无法通过头部校验。
func corruptVaultFile(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	corrupted := append([]byte(nil), data...)
	corrupted[len(corrupted)/2] ^= 0xFF
	if err := os.WriteFile(path, corrupted, 0o600); err != nil {
		t.Fatal(err)
	}
	return corrupted
}

// seedVaultWithBackup 创建库并新建分组与条目：每次保存都会把上一版复制为 vault.kdbx.bak。
func seedVaultWithBackup(t *testing.T, ts *testHTTP, token, userID string) string {
	t.Helper()
	createVault(t, ts, userID, token)
	rec := ts.do(t, http.MethodPost, "/api/v1/groups", map[string]any{"name": "Work"}, userID, token)
	if rec.Code != http.StatusOK {
		t.Fatalf("create group status=%d body=%s", rec.Code, rec.Body.String())
	}
	var g vault.Group
	if err := json.Unmarshal(rec.Body.Bytes(), &g); err != nil {
		t.Fatal(err)
	}
	rec = ts.do(t, http.MethodPost, "/api/v1/entries",
		map[string]any{"groupUuid": g.UUID, "title": "GitHub", "password": "s3cret"}, userID, token)
	if rec.Code != http.StatusOK {
		t.Fatalf("create entry status=%d body=%s", rec.Code, rec.Body.String())
	}
	rec = ts.do(t, http.MethodPost, "/api/v1/entries",
		map[string]any{"groupUuid": g.UUID, "title": "GitLab"}, userID, token)
	if rec.Code != http.StatusOK {
		t.Fatalf("create entry 2 status=%d body=%s", rec.Code, rec.Body.String())
	}
	rec = ts.do(t, http.MethodPost, "/api/v1/vault/lock", nil, userID, token)
	if rec.Code != http.StatusOK {
		t.Fatalf("lock status=%d body=%s", rec.Code, rec.Body.String())
	}
	path, err := users.VaultPath(ts.s.cfg.DataDir, userID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path + ".bak"); err != nil {
		t.Fatalf("backup not created: %v", err)
	}
	return path
}

type errorBody struct {
	Error apiError `json:"error"`
}

func decodeErrorBody(t *testing.T, rec *httptest.ResponseRecorder) apiError {
	t.Helper()
	var body errorBody
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode error body %q: %v", rec.Body.String(), err)
	}
	return body.Error
}

// TestVaultUnlockCorruptReportsBackupAvailable 断言损坏的库被明确报为 E_FILE_CORRUPT，
// 并在存在 .bak 时通过 details.backupAvailable 告知前端可以恢复（不自动恢复）。
func TestVaultUnlockCorruptReportsBackupAvailable(t *testing.T) {
	ts := newTestHTTP(t)
	token := ts.context(t, "u1")
	path := seedVaultWithBackup(t, ts, token, "u1")
	corruptVaultFile(t, path)

	rec := ts.do(t, http.MethodPost, "/api/v1/vault/unlock",
		map[string]any{"masterPassword": testPassword}, "u1", token)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	apiErr := decodeErrorBody(t, rec)
	if apiErr.Code != "E_FILE_CORRUPT" {
		t.Fatalf("code = %q, want E_FILE_CORRUPT", apiErr.Code)
	}
	details, ok := apiErr.Details.(map[string]any)
	if !ok || details["backupAvailable"] != true {
		t.Fatalf("details = %#v, want backupAvailable=true", apiErr.Details)
	}
	if !strings.Contains(apiErr.Message, "备份") {
		t.Fatalf("message = %q, want hint about backup", apiErr.Message)
	}
	// 恢复必须经用户同意：解锁失败不得改动磁盘上的任何文件。
	if _, err := os.Stat(path + ".corrupt"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("unlock must not restore automatically, stat .corrupt err = %v", err)
	}
	if got := vaultContext(t, ts, "u1", token).Vault; got.Unlocked {
		t.Fatal("vault must stay locked after corrupt error")
	}
}

// TestVaultUnlockCorruptWithoutBackup 没有备份时不提供恢复入口，提示没有可用备份。
func TestVaultUnlockCorruptWithoutBackup(t *testing.T) {
	ts := newTestHTTP(t)
	token := ts.context(t, "u1")
	createVault(t, ts, "u1", token)
	ts.do(t, http.MethodPost, "/api/v1/vault/lock", nil, "u1", token)
	path, err := users.VaultPath(ts.s.cfg.DataDir, "u1")
	if err != nil {
		t.Fatal(err)
	}
	corruptVaultFile(t, path)

	rec := ts.do(t, http.MethodPost, "/api/v1/vault/unlock",
		map[string]any{"masterPassword": testPassword}, "u1", token)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	apiErr := decodeErrorBody(t, rec)
	if apiErr.Code != "E_FILE_CORRUPT" {
		t.Fatalf("code = %q, want E_FILE_CORRUPT", apiErr.Code)
	}
	if apiErr.Details != nil {
		t.Fatalf("details = %#v, want nil", apiErr.Details)
	}
	if !strings.Contains(apiErr.Message, "没有可用的备份") {
		t.Fatalf("message = %q, want no-backup hint", apiErr.Message)
	}
}

// TestVaultRestoreBackupRequiresConfirm 恢复必须带显式 confirm=true。
func TestVaultRestoreBackupRequiresConfirm(t *testing.T) {
	ts := newTestHTTP(t)
	token := ts.context(t, "u1")
	path := seedVaultWithBackup(t, ts, token, "u1")
	corrupted := corruptVaultFile(t, path)

	rec := ts.do(t, http.MethodPost, "/api/v1/vault/restore-backup",
		map[string]any{"masterPassword": testPassword}, "u1", token)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	assertErrorJSON(t, rec, "E_VALIDATION")
	// 未同意时文件原样保留。
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, corrupted) {
		t.Fatal("vault file changed without confirmation")
	}
}

// TestVaultRestoreBackupFlow 完整流程：损坏 → 解锁报损坏 → 同意后恢复 → 自动解锁且数据为备份版本。
func TestVaultRestoreBackupFlow(t *testing.T) {
	ts := newTestHTTP(t)
	token := ts.context(t, "u1")
	path := seedVaultWithBackup(t, ts, token, "u1")
	bak, err := os.ReadFile(path + ".bak")
	if err != nil {
		t.Fatal(err)
	}
	corrupted := corruptVaultFile(t, path)

	rec := ts.do(t, http.MethodPost, "/api/v1/vault/restore-backup",
		map[string]any{"masterPassword": "wrong password", "confirm": true}, "u1", token)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("wrong password status=%d body=%s", rec.Code, rec.Body.String())
	}
	assertErrorJSON(t, rec, "E_INVALID_PASSWORD")

	rec = ts.do(t, http.MethodPost, "/api/v1/vault/restore-backup",
		map[string]any{"masterPassword": testPassword, "confirm": true}, "u1", token)
	if rec.Code != http.StatusOK {
		t.Fatalf("restore status=%d body=%s", rec.Code, rec.Body.String())
	}
	if got := vaultContext(t, ts, "u1", token).Vault; !got.Unlocked {
		t.Fatal("vault should be unlocked after successful restore")
	}
	// 恢复出来的是备份版本：只有 GitHub（最后一次保存前的版本），没有 GitLab。
	rec = ts.do(t, http.MethodGet, "/api/v1/entries?query=github", nil, "u1", token)
	if rec.Code != http.StatusOK {
		t.Fatalf("entries status=%d body=%s", rec.Code, rec.Body.String())
	}
	var list struct {
		Entries []vault.EntrySummary `json:"entries"`
		Total   int                  `json:"total"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	if list.Total != 1 || list.Entries[0].Title != "GitHub" {
		t.Fatalf("restored entries = %+v total=%d, want only GitHub", list.Entries, list.Total)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, bak) {
		t.Fatal("vault.kdbx should equal backup content")
	}
	kept, err := os.ReadFile(path + ".corrupt")
	if err != nil {
		t.Fatalf("corrupt vault not preserved: %v", err)
	}
	if !bytes.Equal(kept, corrupted) {
		t.Fatal("vault.kdbx.corrupt content mismatch")
	}
}

// TestVaultRestoreBackupRejectsUnlocked 已解锁时拒绝恢复，避免覆盖活动会话。
func TestVaultRestoreBackupRejectsUnlocked(t *testing.T) {
	ts := newTestHTTP(t)
	token := ts.context(t, "u1")
	createVault(t, ts, "u1", token)
	rec := ts.do(t, http.MethodPost, "/api/v1/vault/restore-backup",
		map[string]any{"masterPassword": testPassword, "confirm": true}, "u1", token)
	if rec.Code != http.StatusConflict {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	assertErrorJSON(t, rec, "E_VAULT_UNLOCKED")
}

// TestVaultRestoreBackupErrors 备份缺失/不可用返回对应错误码，且不改动库文件。
func TestVaultRestoreBackupErrors(t *testing.T) {
	ts := newTestHTTP(t)
	token := ts.context(t, "u1")
	path := seedVaultWithBackup(t, ts, token, "u1")
	corrupted := corruptVaultFile(t, path)

	token2 := ts.context(t, "u2")
	rec := ts.do(t, http.MethodPost, "/api/v1/vault/restore-backup",
		map[string]any{"masterPassword": testPassword, "confirm": true}, "u2", token2)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("no backup status=%d body=%s", rec.Code, rec.Body.String())
	}
	assertErrorJSON(t, rec, "E_BACKUP_NOT_FOUND")

	if err := os.WriteFile(path+".bak", []byte("not a kdbx"), 0o600); err != nil {
		t.Fatal(err)
	}
	rec = ts.do(t, http.MethodPost, "/api/v1/vault/restore-backup",
		map[string]any{"masterPassword": testPassword, "confirm": true}, "u1", token)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("unusable backup status=%d body=%s", rec.Code, rec.Body.String())
	}
	assertErrorJSON(t, rec, "E_BACKUP_UNUSABLE")
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, corrupted) {
		t.Fatal("vault file must not change when backup is unusable")
	}
}

// TestVaultRestoreBackupRateLimited 恢复接口验证主密码，必须与解锁共用限速，
// 否则可通过它绕过退避进行口令尝试。
func TestVaultRestoreBackupRateLimited(t *testing.T) {
	ts := newTestHTTP(t)
	token := ts.context(t, "u1")
	path := seedVaultWithBackup(t, ts, token, "u1")
	corruptVaultFile(t, path)

	for i := 0; i < 5; i++ {
		rec := ts.do(t, http.MethodPost, "/api/v1/vault/restore-backup",
			map[string]any{"masterPassword": "wrong password", "confirm": true}, "u1", token)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("attempt %d status=%d body=%s", i+1, rec.Code, rec.Body.String())
		}
	}
	rec := ts.do(t, http.MethodPost, "/api/v1/vault/restore-backup",
		map[string]any{"masterPassword": testPassword, "confirm": true}, "u1", token)
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	assertErrorJSON(t, rec, "E_RATE_LIMITED")
}
