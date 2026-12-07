package httpapi

import (
	"errors"
	"net/http"
	"time"

	"github.com/yw1573/mixia-vault/internal/settings"
)

func (s *Server) handleSettingsGet(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, settings.Load(s.cfg.DataDir))
}

func (s *Server) handleSettingsPut(w http.ResponseWriter, r *http.Request) {
	var st settings.Settings
	if err := decodeJSON(r, &st); err != nil {
		writeDecodeError(w, err)
		return
	}
	if err := settings.Save(s.cfg.DataDir, st); err != nil {
		if errors.Is(err, settings.ErrInvalid) {
			writeError(w, http.StatusBadRequest, "E_VALIDATION", "空闲自动锁定时间必须在 60 到 86400 秒之间")
			return
		}
		writeError(w, http.StatusInternalServerError, "E_INTERNAL", "保存设置失败")
		return
	}
	if s.sessions != nil {
		s.sessions.SetIdle(time.Duration(st.IdleTimeoutSeconds) * time.Second)
	}
	writeJSON(w, http.StatusOK, st)
}