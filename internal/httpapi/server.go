package httpapi

import (
	"encoding/json"
	"net/http"

	"github.com/yw1573/mixia-vault/internal/config"
)

type Server struct {
	cfg    config.Config
	mux    *http.ServeMux
	status vaultStatusProvider
}

func New(cfg config.Config) *Server {
	s := &Server{cfg: cfg, mux: http.NewServeMux()}
	s.mux.HandleFunc("/api/v1/health", s.handleHealth)
	s.mux.HandleFunc("GET /api/v1/context", s.handleContext)
	s.mux.HandleFunc("/", s.handleNotFound)
	return s
}

func (s *Server) SetStatusProvider(p vaultStatusProvider) { s.status = p }

func (s *Server) Handler() http.Handler {
	return chain(s.mux,
		recoverMiddleware,
		requestIDMiddleware,
		maxBodyMiddleware(1<<20),
		securityHeadersMiddleware,
		identityMiddleware(s.cfg.DevInsecureHeaders),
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
		"idleTimeoutSeconds": int(s.cfg.IdleTimeout.Seconds()),
	})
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
