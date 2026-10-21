package httpapi

import (
	"encoding/json"
	"net/http"

	"github.com/yw1573/mixia-vault/internal/config"
)

type Server struct {
	cfg config.Config
	mux *http.ServeMux
}

func New(cfg config.Config) *Server {
	s := &Server{cfg: cfg, mux: http.NewServeMux()}
	s.mux.HandleFunc("GET /api/v1/health", s.handleHealth)
	return s
}

func (s *Server) Handler() http.Handler {
	return chain(s.mux,
		recoverMiddleware,
		requestIDMiddleware,
		maxBodyMiddleware(1<<20),
		securityHeadersMiddleware,
	)
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
