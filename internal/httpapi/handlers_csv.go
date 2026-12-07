package httpapi

import (
	"errors"
	"net/http"
	"time"

	"github.com/yw1573/mixia-vault/internal/vault"
)

// maxCSVImportBytes 是 CSV 导入请求体上限，与 vault 层保持一致。
const maxCSVImportBytes = vault.MaxCSVImportBytes

// handleCSVExport 导出 CSV；导出密码需显式 includePassword=1。
func (s *Server) handleCSVExport(w http.ResponseWriter, r *http.Request) {
	u, _ := userFromContext(r.Context())
	if !s.sessions.Status(u.ID).Unlocked {
		writeError(w, http.StatusLocked, "E_VAULT_LOCKED", "密码库已锁定")
		return
	}
	includePassword := r.URL.Query().Get("includePassword") == "1"
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+csvExportFilename(time.Now())+`"`)
	err := s.sessions.WithVault(u.ID, func(db *vault.DB) error {
		return db.ExportCSV(w, includePassword)
	})
	if err != nil {
		writeVaultError(w, err)
	}
}

// handleCSVImport 导入 CSV；strategy 缺省 skip，group 为空表示根分组。
func (s *Server) handleCSVImport(w http.ResponseWriter, r *http.Request) {
	u, _ := userFromContext(r.Context())
	strategy := r.URL.Query().Get("strategy")
	if strategy == "" {
		strategy = vault.CSVStrategySkip
	}
	group := r.URL.Query().Get("group")
	var result vault.ImportResult
	err := s.sessions.WithVault(u.ID, func(db *vault.DB) error {
		var err error
		result, err = db.ImportCSV(r.Body, strategy, group)
		return err
	})
	var tooBig *http.MaxBytesError
	switch {
	case errors.Is(err, vault.ErrInvalidCSV), errors.Is(err, vault.ErrInvalidStrategy):
		writeError(w, http.StatusBadRequest, "E_VALIDATION", "CSV 格式或导入策略无效")
	case errors.Is(err, vault.ErrTooLarge), errors.As(err, &tooBig):
		writeError(w, http.StatusRequestEntityTooLarge, "E_VALIDATION", "CSV 文件超过 4 MiB")
	case errors.Is(err, vault.ErrNotFound):
		writeError(w, http.StatusNotFound, "E_NOT_FOUND", "分组不存在")
	case err != nil:
		writeSaveError(w, err)
	default:
		writeJSON(w, http.StatusOK, result)
	}
}

// csvExportFilename 生成 vault-<UTC 时间戳>.csv。
func csvExportFilename(now time.Time) string {
	return "vault-" + now.UTC().Format("20060102T150405Z") + ".csv"
}
