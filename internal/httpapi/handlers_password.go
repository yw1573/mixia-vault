package httpapi

import (
	"net/http"

	"github.com/yw1573/mixia-vault/internal/secure"
)

func (s *Server) handleGeneratePassword(w http.ResponseWriter, r *http.Request) {
	var opts secure.Options
	if err := decodeJSON(r, &opts); err != nil {
		writeError(w, http.StatusBadRequest, "E_VALIDATION", "请求无效")
		return
	}
	pw, err := secure.Generate(opts)
	if err != nil {
		writeError(w, http.StatusBadRequest, "E_VALIDATION", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"password": pw})
}
