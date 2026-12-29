package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"time"
	"unicode/utf8"

	"github.com/yw1573/mixia-vault/internal/secure"
	"github.com/yw1573/mixia-vault/internal/session"
	"github.com/yw1573/mixia-vault/internal/users"
	"github.com/yw1573/mixia-vault/internal/vault"
)

const (
	minMasterPasswordRunes = 8
	maxMasterPasswordRunes = 1024
	// maxImportBytes 直接引用 vault 的导入上限，避免双份常量漂移。
	maxImportBytes = vault.MaxImportBytes
)

type kdfParams struct {
	Iterations  uint64 `json:"iterations"`
	MemoryMiB   uint64 `json:"memoryMiB"`
	Parallelism uint32 `json:"parallelism"`
}

type createRequest struct {
	MasterPassword string     `json:"masterPassword"`
	KDBXVersion    string     `json:"kdbxVersion"`
	Cipher         string     `json:"cipher"`
	KDFParams      *kdfParams `json:"kdfParams"`
}

// createOptions 将请求参数夹紧到支持范围，非法值回落到默认值。
func createOptions(req createRequest) vault.CreateOptions {
	opts := vault.DefaultCreateOptions()
	switch req.KDBXVersion {
	case "4.0", "4.1":
		opts.KDBXVersion = req.KDBXVersion
	}
	switch req.Cipher {
	case "aes256", "chacha20":
		opts.Cipher = req.Cipher
	}
	if p := req.KDFParams; p != nil {
		if p.Iterations >= 2 && p.Iterations <= 10 {
			opts.Iterations = p.Iterations
		}
		if p.MemoryMiB >= 64 && p.MemoryMiB <= 256 {
			opts.MemoryBytes = p.MemoryMiB << 20
		}
		if p.Parallelism >= 1 && p.Parallelism <= 4 {
			opts.Parallelism = p.Parallelism
		}
	}
	return opts
}

// vaultErrorOf 把已知 vault/session 哨兵错误映射为 (status, code, message)。
func vaultErrorOf(err error) (int, string, string, bool) {
	switch {
	// 备份相关哨兵优先于其内部原因（如 ErrBackupUnusable 包裹了 ErrInvalidFormat）。
	case errors.Is(err, vault.ErrBackupNotFound):
		return http.StatusNotFound, "E_BACKUP_NOT_FOUND", "备份文件不存在", true
	case errors.Is(err, vault.ErrBackupUnusable):
		return http.StatusUnprocessableEntity, "E_BACKUP_UNUSABLE", "备份文件不可用，无法恢复", true
	case errors.Is(err, session.ErrLocked), errors.Is(err, vault.ErrLocked):
		return http.StatusLocked, "E_VAULT_LOCKED", "密码库已锁定", true
	case errors.Is(err, vault.ErrUnsupportedKDF):
		return http.StatusUnprocessableEntity, "E_UNSUPPORTED_KDF", "该数据库使用了暂不支持的 KDF", true
	case errors.Is(err, vault.ErrUnsupportedContent):
		return http.StatusUnprocessableEntity, "E_UNSUPPORTED_CONTENT", "该数据库包含暂不支持的附件", true
	case errors.Is(err, vault.ErrInvalidFormat):
		return http.StatusUnprocessableEntity, "E_INVALID_FORMAT", "文件不是有效的 KDBX 数据库", true
	case errors.Is(err, vault.ErrCorrupt):
		return http.StatusUnprocessableEntity, "E_FILE_CORRUPT", "数据库文件损坏", true
	case errors.Is(err, vault.ErrConflict):
		return http.StatusConflict, "E_CONFLICT", "密码库已被外部修改", true
	case errors.Is(err, vault.ErrVaultExists):
		return http.StatusConflict, "E_VAULT_EXISTS", "密码库已存在", true
	case errors.Is(err, vault.ErrTooLarge):
		return http.StatusRequestEntityTooLarge, "E_VALIDATION", "文件超过 64 MiB", true
	case errors.Is(err, vault.ErrInvalidKDFParams), errors.Is(err, vault.ErrInvalidOption):
		return http.StatusBadRequest, "E_VALIDATION", "创建参数无效", true
	case errors.Is(err, vault.ErrWrongPassword):
		return http.StatusUnauthorized, "E_INVALID_PASSWORD", "主密码不正确", true
	}
	return 0, "", "", false
}

// writeVaultError 统一把 vault/session 哨兵错误映射为 API 错误码。
func writeVaultError(w http.ResponseWriter, err error) {
	if st, code, msg, ok := vaultErrorOf(err); ok {
		writeError(w, st, code, msg)
		return
	}
	writeError(w, http.StatusInternalServerError, "E_INTERNAL", "内部错误")
}

// writeSaveError 用于写库（Save）路径：哨兵按表映射，其余失败统一
// 归类为设计 7.3 的 E_SAVE_FAILED，而不是笼统的 E_INTERNAL。
func writeSaveError(w http.ResponseWriter, err error) {
	if st, code, msg, ok := vaultErrorOf(err); ok {
		writeError(w, st, code, msg)
		return
	}
	writeError(w, http.StatusInternalServerError, "E_SAVE_FAILED", "保存失败")
}

func (s *Server) handleVaultCreate(w http.ResponseWriter, r *http.Request) {
	u, _ := userFromContext(r.Context())
	var req createRequest
	if err := decodeJSON(r, &req); err != nil {
		writeDecodeError(w, err)
		return
	}
	if n := utf8.RuneCountInString(req.MasterPassword); n < minMasterPasswordRunes || n > maxMasterPasswordRunes {
		writeError(w, http.StatusBadRequest, "E_VALIDATION", "主密码长度需为 8 到 1024 个字符")
		return
	}
	path, err := users.VaultPath(s.cfg.DataDir, u.ID)
	if err != nil {
		writeError(w, http.StatusBadRequest, "E_VALIDATION", "用户标识无效")
		return
	}
	if _, err := os.Stat(path); err == nil {
		writeError(w, http.StatusConflict, "E_VAULT_EXISTS", "密码库已存在")
		return
	} else if !errors.Is(err, os.ErrNotExist) {
		writeError(w, http.StatusInternalServerError, "E_INTERNAL", "读取密码库状态失败")
		return
	}
	if err := users.EnsureUserDir(path); err != nil {
		writeError(w, http.StatusInternalServerError, "E_INTERNAL", "创建目录失败")
		return
	}
	pw := []byte(req.MasterPassword)
	defer secure.Zero(pw)
	// KDF 闸门：进程内同时进行的派生不超过 maxConcurrentKDF，超出者排队（设计 §7.2）。
	s.kdfSlots <- struct{}{}
	db, err := vault.Create(path, pw, createOptions(req))
	<-s.kdfSlots
	if err != nil {
		writeVaultError(w, err)
		return
	}
	s.sessions.Adopt(u.ID, db)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleVaultUnlock(w http.ResponseWriter, r *http.Request) {
	u, _ := userFromContext(r.Context())
	var req createRequest
	if err := decodeJSON(r, &req); err != nil {
		writeDecodeError(w, err)
		return
	}
	if wait, ok := s.limiter.Allow(u.ID); !ok {
		w.Header().Set("Retry-After", itoaSeconds(wait))
		writeError(w, http.StatusTooManyRequests, "E_RATE_LIMITED", "尝试过于频繁")
		return
	}
	path, err := users.VaultPath(s.cfg.DataDir, u.ID)
	if err != nil {
		writeError(w, http.StatusBadRequest, "E_VALIDATION", "用户标识无效")
		return
	}
	if _, err := os.Stat(path); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			writeError(w, http.StatusNotFound, "E_VAULT_NOT_FOUND", "密码库不存在")
		} else {
			writeError(w, http.StatusInternalServerError, "E_INTERNAL", "读取密码库状态失败")
		}
		return
	}
	pw := []byte(req.MasterPassword)
	defer secure.Zero(pw)
	// KDF 闸门：进程内同时进行的派生不超过 maxConcurrentKDF，超出者排队（设计 §7.2）。
	s.kdfSlots <- struct{}{}
	db, err := vault.Open(path, pw)
	<-s.kdfSlots
	if err != nil {
		// 只有口令错误计入退避；文件损坏/KDF 不支持等结构性错误不消耗尝试次数。
		if errors.Is(err, vault.ErrWrongPassword) {
			s.limiter.Fail(u.ID)
		}
		writeUnlockError(w, path, err)
		return
	}
	s.limiter.Success(u.ID)
	s.sessions.Adopt(u.ID, db)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// writeUnlockError 映射解锁错误；损坏/无效的库文件按备份是否存在给出不同提示，
// 并在备份可用时通过 details.backupAvailable 告知前端展示"从备份恢复"入口。
func writeUnlockError(w http.ResponseWriter, path string, err error) {
	st, code, msg, ok := vaultErrorOf(err)
	if !ok {
		writeVaultError(w, err)
		return
	}
	switch {
	case errors.Is(err, vault.ErrCorrupt), errors.Is(err, vault.ErrInvalidFormat):
		if _, statErr := os.Stat(path + ".bak"); statErr == nil {
			writeErrorDetails(w, st, code, msg+"，可尝试从备份恢复", map[string]bool{"backupAvailable": true})
		} else {
			writeError(w, st, code, msg+"，且没有可用的备份文件")
		}
	default:
		writeError(w, st, code, msg)
	}
}

// restoreRequest 是 restore-backup 的请求体；Confirm 必须显式为 true，
// 确保恢复动作经过用户明确同意，而不是被脚本误触发。
type restoreRequest struct {
	MasterPassword string `json:"masterPassword"`
	Confirm        bool   `json:"confirm"`
}

// handleVaultRestore 在用户同意后，先用主密码验证备份确实可解锁，再以备份替换当前库。
// 该接口同样会验证主密码，因此与解锁共用按用户的限速计数，避免绕过退避进行口令尝试。
func (s *Server) handleVaultRestore(w http.ResponseWriter, r *http.Request) {
	u, _ := userFromContext(r.Context())
	var req restoreRequest
	if err := decodeJSON(r, &req); err != nil {
		writeDecodeError(w, err)
		return
	}
	if !req.Confirm {
		writeError(w, http.StatusBadRequest, "E_VALIDATION", "需要确认后才能从备份恢复")
		return
	}
	if s.sessions.Status(u.ID).Unlocked {
		writeError(w, http.StatusConflict, "E_VAULT_UNLOCKED", "密码库处于解锁状态，请先锁定")
		return
	}
	if wait, ok := s.limiter.Allow(u.ID); !ok {
		w.Header().Set("Retry-After", itoaSeconds(wait))
		writeError(w, http.StatusTooManyRequests, "E_RATE_LIMITED", "尝试过于频繁")
		return
	}
	path, err := users.VaultPath(s.cfg.DataDir, u.ID)
	if err != nil {
		writeError(w, http.StatusBadRequest, "E_VALIDATION", "用户标识无效")
		return
	}
	pw := []byte(req.MasterPassword)
	defer secure.Zero(pw)
	s.kdfSlots <- struct{}{}
	db, err := vault.RestoreBackup(path, pw)
	<-s.kdfSlots
	if err != nil {
		if errors.Is(err, vault.ErrWrongPassword) {
			s.limiter.Fail(u.ID)
		}
		writeVaultError(w, err)
		return
	}
	s.limiter.Success(u.ID)
	s.sessions.Adopt(u.ID, db)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleVaultLock(w http.ResponseWriter, r *http.Request) {
	u, _ := userFromContext(r.Context())
	s.sessions.Lock(u.ID)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleVaultExport(w http.ResponseWriter, r *http.Request) {
	u, _ := userFromContext(r.Context())
	if !s.sessions.Status(u.ID).Unlocked {
		writeError(w, http.StatusLocked, "E_VAULT_LOCKED", "密码库已锁定")
		return
	}
	path, err := users.VaultPath(s.cfg.DataDir, u.ID)
	if err != nil {
		writeError(w, http.StatusBadRequest, "E_VALIDATION", "用户标识无效")
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", `attachment; filename="`+exportFilename(time.Now())+`"`)
	if err := vault.Export(path, w); err != nil {
		writeVaultError(w, err)
	}
}

func (s *Server) handleVaultImport(w http.ResponseWriter, r *http.Request) {
	u, _ := userFromContext(r.Context())
	path, err := users.VaultPath(s.cfg.DataDir, u.ID)
	if err != nil {
		writeError(w, http.StatusBadRequest, "E_VALIDATION", "用户标识无效")
		return
	}
	if err := users.EnsureUserDir(path); err != nil {
		writeError(w, http.StatusInternalServerError, "E_INTERNAL", "创建目录失败")
		return
	}
	replace := r.URL.Query().Get("replace") == "true"
	// 改磁盘前先废弃会话：否则进行中的 Save 可能在 import 的 rename 之后
	// 写回旧内容。导入失败时多锁一次会话可接受（用户重新解锁即可）。
	s.sessions.Lock(u.ID)
	// vault.Import 自带 64 MiB 上限；请求体上限由 bodyLimitMiddleware 放宽到同值。
	err = vault.Import(path, r.Body, replace)
	if err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			writeError(w, http.StatusRequestEntityTooLarge, "E_VALIDATION", "文件超过 64 MiB")
			return
		}
		writeVaultError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// exportFilename 生成导出文件名 vault-<UTC 时间戳>.kdbx（设计 8.5，RFC3339 紧凑格式）。
func exportFilename(now time.Time) string {
	return "vault-" + now.UTC().Format("20060102T150405Z") + ".kdbx"
}

// errBodyTooLarge 标记请求体超过通用上限，由 writeDecodeError 映射为 413（设计 7.1）。
var errBodyTooLarge = errors.New("request body too large")

// decodeJSON 解码请求体；体积上限由 bodyLimitMiddleware 的 MaxBytesReader 施加，
// 这里直接读 r.Body 才能拿到 *http.MaxBytesError（io.LimitReader 会把它吞成 EOF）。
func decodeJSON(r *http.Request, v any) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			return errBodyTooLarge
		}
		return err
	}
	return nil
}

// writeDecodeError 把 decodeJSON 的错误映射为 413（超限）或 400（其余）。
func writeDecodeError(w http.ResponseWriter, err error) {
	if errors.Is(err, errBodyTooLarge) {
		writeError(w, http.StatusRequestEntityTooLarge, "E_VALIDATION", "请求体超过 1 MiB")
		return
	}
	writeError(w, http.StatusBadRequest, "E_VALIDATION", "请求无效")
}
