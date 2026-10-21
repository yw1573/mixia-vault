package httpapi

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/yw1573/mixia-vault/internal/vault"
)

// maxPageSize 是列表分页上限（设计 7.1「最大 500」）。
const maxPageSize = 500

func atoiDefault(s string, def int) int {
	if s == "" {
		return def
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < 0 {
		return def
	}
	return n
}

func (s *Server) handleEntriesList(w http.ResponseWriter, r *http.Request) {
	u, _ := userFromContext(r.Context())
	q := vault.Query{
		Text:      r.URL.Query().Get("query"),
		GroupUUID: r.URL.Query().Get("groupUuid"),
		Page:      atoiDefault(r.URL.Query().Get("page"), 1),
		PageSize:  min(atoiDefault(r.URL.Query().Get("pageSize"), 100), maxPageSize),
	}
	var list []vault.EntrySummary
	var total int
	err := s.sessions.WithVault(u.ID, func(db *vault.DB) error {
		list, total = db.ListEntries(q)
		return nil
	})
	if err != nil {
		writeVaultError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"entries": list, "total": total, "page": q.Page, "pageSize": q.PageSize})
}

func (s *Server) handleEntryCreate(w http.ResponseWriter, r *http.Request) {
	u, _ := userFromContext(r.Context())
	var in vault.EntryInput
	if err := decodeJSON(r, &in); err != nil {
		writeDecodeError(w, err)
		return
	}
	if strings.TrimSpace(in.Title) == "" {
		writeError(w, http.StatusBadRequest, "E_VALIDATION", "标题不能为空")
		return
	}
	if in.GroupUUID == "" {
		writeError(w, http.StatusBadRequest, "E_VALIDATION", "分组不能为空")
		return
	}
	var out vault.EntryDetail
	err := s.sessions.WithVault(u.ID, func(db *vault.DB) error {
		var err error
		out, err = db.CreateEntry(in)
		return err
	})
	if errors.Is(err, vault.ErrNotFound) {
		writeError(w, http.StatusNotFound, "E_NOT_FOUND", "分组不存在")
		return
	}
	if err != nil {
		writeSaveError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleEntryGet(w http.ResponseWriter, r *http.Request) {
	u, _ := userFromContext(r.Context())
	var out vault.EntryDetail
	err := s.sessions.WithVault(u.ID, func(db *vault.DB) error {
		var err error
		out, err = db.GetEntry(r.PathValue("uuid"))
		return err
	})
	writeEntryResult(w, out, err)
}

func (s *Server) handleEntryUpdate(w http.ResponseWriter, r *http.Request) {
	u, _ := userFromContext(r.Context())
	var patch vault.EntryPatch
	if err := decodeJSON(r, &patch); err != nil {
		writeDecodeError(w, err)
		return
	}
	if patch.Title != nil && strings.TrimSpace(*patch.Title) == "" {
		writeError(w, http.StatusBadRequest, "E_VALIDATION", "标题不能为空")
		return
	}
	if patch.GroupUUID != nil && *patch.GroupUUID == "" {
		writeError(w, http.StatusBadRequest, "E_VALIDATION", "分组不能为空")
		return
	}
	var out vault.EntryDetail
	err := s.sessions.WithVault(u.ID, func(db *vault.DB) error {
		var err error
		out, err = db.UpdateEntry(r.PathValue("uuid"), patch)
		return err
	})
	if errors.Is(err, vault.ErrNotFound) {
		writeError(w, http.StatusNotFound, "E_NOT_FOUND", "条目或分组不存在")
		return
	}
	if err != nil {
		writeSaveError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleEntryDelete(w http.ResponseWriter, r *http.Request) {
	u, _ := userFromContext(r.Context())
	err := s.sessions.WithVault(u.ID, func(db *vault.DB) error {
		return db.DeleteEntry(r.PathValue("uuid"))
	})
	if errors.Is(err, vault.ErrNotFound) {
		writeError(w, http.StatusNotFound, "E_NOT_FOUND", "条目不存在")
		return
	}
	if err != nil {
		writeSaveError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func writeEntryResult(w http.ResponseWriter, out vault.EntryDetail, err error) {
	if errors.Is(err, vault.ErrNotFound) {
		writeError(w, http.StatusNotFound, "E_NOT_FOUND", "条目不存在")
		return
	}
	if err != nil {
		writeVaultError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}
