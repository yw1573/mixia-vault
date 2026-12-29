package httpapi

import (
	"net/http"
	"strings"

	"github.com/yw1573/mixia-vault/internal/secure"
)

// passwordGenErrorKey 把 secure.Generate 的英文领域错误映射为规范中文文案，
// 以便写入错误响应后可由 errorMessagesEN 统一翻译（中文界面也不再出现英文报错）。
func passwordGenErrorKey(err error) string {
	msg := err.Error()
	switch {
	case strings.Contains(msg, "length must be 8..128"):
		return "密码长度需为 8 到 128 位"
	case strings.Contains(msg, "no character set selected"), strings.Contains(msg, "empty charset"):
		return "至少选择一类字符"
	case strings.Contains(msg, "length smaller than selected character classes"):
		return "密码长度不能小于所选字符类别数"
	case strings.Contains(msg, "cannot avoid repeated characters"):
		return "无法生成满足避免重复字符条件的密码"
	default:
		return "密码生成参数无效"
	}
}

func (s *Server) handleGeneratePassword(w http.ResponseWriter, r *http.Request) {
	var opts secure.Options
	if err := decodeJSON(r, &opts); err != nil {
		writeDecodeError(w, err)
		return
	}
	pw, err := secure.Generate(opts)
	if err != nil {
		writeError(w, http.StatusBadRequest, "E_VALIDATION", passwordGenErrorKey(err))
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"password": pw})
}
