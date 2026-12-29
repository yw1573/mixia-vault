package httpapi

import "net/http"

type apiError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Details any    `json:"details,omitempty"`
}

// writeError 按请求的 Accept-Language 输出错误文案（中文为规范文案，英文查 errorMessagesEN）。
func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]apiError{"error": {Code: code, Message: localizeMessage(w, message)}})
}

// writeErrorDetails 在错误响应中附带结构化详情，供前端决定后续操作
// （例如备份可用时展示"从备份恢复"入口）。
func writeErrorDetails(w http.ResponseWriter, status int, code, message string, details any) {
	writeJSON(w, status, map[string]apiError{
		"error": {Code: code, Message: localizeMessage(w, message), Details: details},
	})
}
