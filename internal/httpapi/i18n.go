package httpapi

import (
	"context"
	"net/http"
	"strings"
)

// 支持的错误信息语言：默认简体中文，按请求头 Accept-Language 切换为英文。
const (
	langZhCN = "zh-CN"
	langEnUS = "en-US"
)

const langContextKey ctxKey = 200

// languageResponseWriter 携带当前请求的语言，供 writeError 在写响应时选择文案。
type languageResponseWriter struct {
	http.ResponseWriter
	langTag string
}

func (w *languageResponseWriter) language() string { return w.langTag }

func languageFromContext(ctx context.Context) string {
	if v, ok := ctx.Value(langContextKey).(string); ok && v != "" {
		return v
	}
	return langZhCN
}

// parseAcceptLanguage 从 Accept-Language 中按优先级挑选受支持的语言：
// 以 zh 开头 → zh-CN，以 en 开头 → en-US；都不匹配或缺失 → zh-CN。
func parseAcceptLanguage(header string) string {
	if strings.TrimSpace(header) == "" {
		return langZhCN
	}
	for _, part := range strings.Split(header, ",") {
		tag := strings.ToLower(strings.TrimSpace(strings.SplitN(part, ";", 2)[0]))
		switch {
		case strings.HasPrefix(tag, "zh"):
			return langZhCN
		case strings.HasPrefix(tag, "en"):
			return langEnUS
		}
	}
	return langZhCN
}

// languageMiddleware 解析 Accept-Language 并包装 ResponseWriter，放在中间件最外层，
// 使身份校验、CSRF、panic 恢复与各 handler 的错误响应都能按语言输出。
func languageMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lang := parseAcceptLanguage(r.Header.Get("Accept-Language"))
		ctx := context.WithValue(r.Context(), langContextKey, lang)
		next.ServeHTTP(&languageResponseWriter{ResponseWriter: w, langTag: lang}, r.WithContext(ctx))
	})
}

// localizeMessage 把中文原始文案按当前响应语言翻译；未知文案原样返回。
func localizeMessage(w http.ResponseWriter, message string) string {
	lw, ok := w.(interface{ language() string })
	if !ok || lw.language() != langEnUS {
		return message
	}
	if en, ok := errorMessagesEN[message]; ok {
		return en
	}
	return message
}

// errorMessagesEN 是后端错误文案的中文 → 英文映射。
// 中文文案为 writeError / writeErrorDetails 的规范键；新增错误文案时需同步补英文。
var errorMessagesEN = map[string]string{
	"CSRF 校验失败":                       "CSRF validation failed",
	"密码库已锁定":                           "Vault is locked",
	"CSV 格式或导入策略无效":                    "Invalid CSV format or import strategy",
	"CSV 文件超过 4 MiB":                   "CSV file exceeds 4 MiB",
	"分组不存在":                            "Group not found",
	"标题不能为空":                           "Title cannot be empty",
	"分组不能为空":                           "Group cannot be empty",
	"条目或分组不存在":                         "Entry or group not found",
	"条目不存在":                            "Entry not found",
	"分组名称不能为空":                         "Group name cannot be empty",
	"父分组不存在":                           "Parent group not found",
	"根分组不可删除":                          "The root group cannot be deleted",
	"空闲自动锁定时间必须在 30 到 86400 秒之间":      "Idle auto-lock time must be between 30 and 86400 seconds",
	"保存设置失败":                           "Failed to save settings",
	"备份文件不存在":                          "Backup file not found",
	"备份文件不可用，无法恢复":                     "Backup file is unusable; cannot restore",
	"该数据库使用了暂不支持的 KDF":                "This database uses an unsupported KDF",
	"该数据库包含暂不支持的附件":                    "This database contains unsupported attachments",
	"文件不是有效的 KDBX 数据库":                "File is not a valid KDBX database",
	"文件不是有效的 KDBX 数据库，可尝试从备份恢复":        "File is not a valid KDBX database. You can try restoring from backup.",
	"文件不是有效的 KDBX 数据库，且没有可用的备份文件":      "File is not a valid KDBX database and no backup file is available.",
	"数据库文件损坏":                          "The database file is damaged",
	"数据库文件损坏，可尝试从备份恢复":                "The database file is damaged. You can try restoring from backup.",
	"数据库文件损坏，且没有可用的备份文件":              "The database file is damaged and no backup file is available.",
	"密码库已被外部修改":                        "The vault was modified externally",
	"密码库已存在":                           "Vault already exists",
	"文件超过 64 MiB":                      "File exceeds 64 MiB",
	"创建参数无效":                           "Invalid creation parameters",
	"主密码不正确":                           "Incorrect master password",
	"内部错误":                             "Internal error",
	"保存失败":                             "Save failed",
	"主密码长度需为 8 到 1024 个字符":             "Master password must be 8 to 1024 characters",
	"用户标识无效":                           "Invalid user identifier",
	"读取密码库状态失败":                        "Failed to read vault status",
	"创建目录失败":                           "Failed to create directory",
	"尝试过于频繁":                           "Too many attempts",
	"密码库不存在":                           "Vault not found",
	"需要确认后才能从备份恢复":                     "Confirmation is required to restore from backup",
	"密码库处于解锁状态，请先锁定":                    "Vault is unlocked; lock it first",
	"密码库处于解锁状态，请先锁定，再执行从备份恢复":          "Vault is unlocked; lock it first before restoring from backup",
	"请求体超过 1 MiB":                      "Request body exceeds 1 MiB",
	"请求无效":                             "Invalid request",
	"仅允许本机访问":                          "Access allowed from localhost only",
	"身份不可信":                            "Untrusted identity",
	"方法不允许":                            "Method not allowed",
	"接口不存在":                            "API not found",
	"密码长度需为 8 到 128 位":                 "Password length must be 8 to 128",
	"至少选择一类字符":                         "Select at least one character set",
	"密码长度不能小于所选字符类别数":                  "Password length cannot be smaller than the number of selected character classes",
	"无法生成满足避免重复字符条件的密码":                "Cannot generate a password satisfying the avoid-repeats constraint",
	"密码生成参数无效":                         "Invalid password generator options",
}
