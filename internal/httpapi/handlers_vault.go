package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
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

// writeVaultError 统一把 vault/session 哨兵错误映射为 API 错误码。
func writeVaultError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, session.ErrLocked), errors.Is(err, vault.ErrLocked):
		writeError(w, http.StatusLocked, "E_VAULT_LOCKED", "密码库已锁定")
	case errors.Is(err, vault.ErrUnsupportedKDF):
		writeError(w, http.StatusUnprocessableEntity, "E_UNSUPPORTED_KDF", "该数据库使用了暂不支持的 KDF")
	case errors.Is(err, vault.ErrUnsupportedContent):
		writeError(w, http.StatusUnprocessableEntity, "E_UNSUPPORTED_CONTENT", "该数据库包含暂不支持的附件")
	case errors.Is(err, vault.ErrInvalidFormat), errors.Is(err, vault.ErrCorrupt):
		writeError(w, http.StatusUnprocessableEntity, "E_FILE_CORRUPT", "数据库文件无效")
	case errors.Is(err, vault.ErrConflict):
		writeError(w, http.StatusConflict, "E_CONFLICT", "密码库已被外部修改")
	case errors.Is(err, vault.ErrVaultExists):
		writeError(w, http.StatusConflict, "E_VAULT_EXISTS", "密码库已存在")
	case errors.Is(err, vault.ErrTooLarge):
		writeError(w, http.StatusRequestEntityTooLarge, "E_VALIDATION", "文件超过 64 MiB")
	case errors.Is(err, vault.ErrInvalidKDFParams), errors.Is(err, vault.ErrInvalidOption):
		writeError(w, http.StatusBadRequest, "E_VALIDATION", "创建参数无效")
	case errors.Is(err, vault.ErrWrongPassword):
		writeError(w, http.StatusUnauthorized, "E_INVALID_PASSWORD", "主密码不正确")
	default:
		writeError(w, http.StatusInternalServerError, "E_INTERNAL", "内部错误")
	}
}

func (s *Server) handleVaultCreate(w http.ResponseWriter, r *http.Request) {
	u, _ := userFromContext(r.Context())
	var req createRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "E_VALIDATION", "请求无效")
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
	db, err := vault.Create(path, pw, createOptions(req))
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
		writeError(w, http.StatusBadRequest, "E_VALIDATION", "请求无效")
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
	db, err := vault.Open(path, pw)
	if err != nil {
		// 只有口令错误计入退避；文件损坏/KDF 不支持等结构性错误不消耗尝试次数。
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
	w.Header().Set("Content-Disposition", `attachment; filename="vault.kdbx"`)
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

func decodeJSON(r *http.Request, v any) error {
	dec := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	dec.DisallowUnknownFields()
	return dec.Decode(v)
}
