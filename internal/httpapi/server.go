package httpapi

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/yw1573/mixia-vault/internal/config"
	"github.com/yw1573/mixia-vault/internal/session"
)

// maxConcurrentKDF 是进程内同时进行的 KDF 派生上限（设计 §7.2：
// 超过 2 个并发解锁/create 时排队，避免 Argon2 内存叠加导致 OOM）。
const maxConcurrentKDF = 2

type Server struct {
	cfg      config.Config
	mux      *http.ServeMux
	status   vaultStatusProvider
	sessions *session.Manager
	limiter  *Limiter
	// kdfSlots 是容量为 maxConcurrentKDF 的 KDF 并发闸门；channel 即排队队列。
	kdfSlots chan struct{}
}

func New(cfg config.Config) *Server {
	s := &Server{
		cfg:      cfg,
		mux:      http.NewServeMux(),
		limiter:  NewLimiter(time.Now),
		kdfSlots: make(chan struct{}, maxConcurrentKDF),
	}
	s.mux.HandleFunc("/api/v1/health", s.handleHealth)
	s.mux.HandleFunc("GET /api/v1/context", s.handleContext)
	s.mux.HandleFunc("POST /api/v1/vault/create", s.handleVaultCreate)
	s.mux.HandleFunc("POST /api/v1/vault/unlock", s.handleVaultUnlock)
	s.mux.HandleFunc("POST /api/v1/vault/lock", s.handleVaultLock)
	s.mux.HandleFunc("POST /api/v1/vault/export", s.handleVaultExport)
	s.mux.HandleFunc("POST /api/v1/vault/import", s.handleVaultImport)
	s.mux.HandleFunc("POST /api/v1/vault/restore-backup", s.handleVaultRestore)
	s.mux.HandleFunc("GET /api/v1/export/csv", s.handleCSVExport)
	s.mux.HandleFunc("POST /api/v1/import/csv", s.handleCSVImport)
	s.mux.HandleFunc("GET /api/v1/groups", s.handleGroupsList)
	s.mux.HandleFunc("POST /api/v1/groups", s.handleGroupCreate)
	s.mux.HandleFunc("PATCH /api/v1/groups/{uuid}", s.handleGroupUpdate)
	s.mux.HandleFunc("DELETE /api/v1/groups/{uuid}", s.handleGroupDelete)
	s.mux.HandleFunc("GET /api/v1/entries", s.handleEntriesList)
	s.mux.HandleFunc("POST /api/v1/entries", s.handleEntryCreate)
	s.mux.HandleFunc("GET /api/v1/entries/{uuid}", s.handleEntryGet)
	s.mux.HandleFunc("PATCH /api/v1/entries/{uuid}", s.handleEntryUpdate)
	s.mux.HandleFunc("DELETE /api/v1/entries/{uuid}", s.handleEntryDelete)
	s.mux.HandleFunc("POST /api/v1/password/generate", s.handleGeneratePassword)
	s.mux.HandleFunc("GET /api/v1/settings", s.handleSettingsGet)
	s.mux.HandleFunc("PUT /api/v1/settings", s.handleSettingsPut)
	s.mux.HandleFunc("/", s.handleNotFound)
	return s
}

func (s *Server) SetStatusProvider(p vaultStatusProvider) { s.status = p }

// SetSessionManager 接入解锁态管理器，同时把 /context 的状态来源切换到它。
func (s *Server) SetSessionManager(m *session.Manager) {
	s.sessions = m
	s.status = managerStatus{m}
}

// managerStatus 把 session.Status 适配为 API 侧的 VaultStatus。
type managerStatus struct{ m *session.Manager }

func (s managerStatus) Status(userID string) VaultStatus {
	st := s.m.Status(userID)
	return VaultStatus{Exists: st.Exists, Unlocked: st.Unlocked}
}

func (s *Server) Handler() http.Handler {
	return chain(s.mux,
		languageMiddleware,
		recoverMiddleware,
		requestIDMiddleware,
		bodyLimitMiddleware(1<<20, maxImportBytes+1),
		securityHeadersMiddleware,
		identityMiddleware(),
		csrfMiddleware(s.cfg),
	)
}

func (s *Server) handleContext(w http.ResponseWriter, r *http.Request) {
	u, _ := userFromContext(r.Context())
	token := issueCSRF(w, r, s.cfg)
	st := VaultStatus{}
	if s.status != nil {
		st = s.status.Status(u.ID)
	}
	if vaultFileExists(s.cfg.DataDir, u.ID) {
		st.Exists = true
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"user":               u,
		"vault":              st,
		"csrfToken":          token,
		"idleTimeoutSeconds": int(s.idleTimeout().Seconds()),
	})
}

// idleTimeout 返回当前生效的空闲锁定超时：接入会话管理器后以其值为准
// （设置页修改后立即生效），否则回落到环境变量初值。
func (s *Server) idleTimeout() time.Duration {
	if s.sessions != nil {
		return s.sessions.Idle()
	}
	return s.cfg.IdleTimeout
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "E_METHOD_NOT_ALLOWED", "方法不允许")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleNotFound(w http.ResponseWriter, _ *http.Request) {
	writeError(w, http.StatusNotFound, "E_NOT_FOUND", "接口不存在")
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
