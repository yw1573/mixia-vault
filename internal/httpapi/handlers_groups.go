package httpapi

import (
	"errors"
	"net/http"
	"strings"

	"github.com/yw1573/mixia-vault/internal/vault"
)

func (s *Server) handleGroupsList(w http.ResponseWriter, r *http.Request) {
	u, _ := userFromContext(r.Context())
	var groups []vault.Group
	err := s.sessions.WithVault(u.ID, func(db *vault.DB) error {
		groups = db.Groups()
		return nil
	})
	if err != nil {
		writeVaultError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"groups": groups})
}

func (s *Server) handleGroupCreate(w http.ResponseWriter, r *http.Request) {
	u, _ := userFromContext(r.Context())
	var in vault.GroupInput
	if err := decodeJSON(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "E_VALIDATION", "请求无效")
		return
	}
	if strings.TrimSpace(in.Name) == "" {
		writeError(w, http.StatusBadRequest, "E_VALIDATION", "分组名称不能为空")
		return
	}
	var out vault.Group
	err := s.sessions.WithVault(u.ID, func(db *vault.DB) error {
		var err error
		out, err = db.CreateGroup(in)
		return err
	})
	if errors.Is(err, vault.ErrNotFound) {
		writeError(w, http.StatusNotFound, "E_NOT_FOUND", "父分组不存在")
		return
	}
	if err != nil {
		writeVaultError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleGroupUpdate(w http.ResponseWriter, r *http.Request) {
	u, _ := userFromContext(r.Context())
	var patch vault.GroupPatch
	if err := decodeJSON(r, &patch); err != nil {
		writeError(w, http.StatusBadRequest, "E_VALIDATION", "请求无效")
		return
	}
	if patch.Name != nil && strings.TrimSpace(*patch.Name) == "" {
		writeError(w, http.StatusBadRequest, "E_VALIDATION", "分组名称不能为空")
		return
	}
	var out vault.Group
	err := s.sessions.WithVault(u.ID, func(db *vault.DB) error {
		var err error
		out, err = db.UpdateGroup(r.PathValue("uuid"), patch)
		return err
	})
	if errors.Is(err, vault.ErrNotFound) {
		writeError(w, http.StatusNotFound, "E_NOT_FOUND", "分组不存在")
		return
	}
	if err != nil {
		writeVaultError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleGroupDelete(w http.ResponseWriter, r *http.Request) {
	u, _ := userFromContext(r.Context())
	var groups, entries int
	err := s.sessions.WithVault(u.ID, func(db *vault.DB) error {
		var err error
		groups, entries, err = db.DeleteGroup(r.PathValue("uuid"))
		return err
	})
	if errors.Is(err, vault.ErrRootGroup) {
		writeError(w, http.StatusBadRequest, "E_VALIDATION", "根分组不可删除")
		return
	}
	if errors.Is(err, vault.ErrNotFound) {
		writeError(w, http.StatusNotFound, "E_NOT_FOUND", "分组不存在")
		return
	}
	if err != nil {
		writeVaultError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"groups": groups, "entries": entries})
}
