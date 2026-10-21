package users

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
)

// HashID 返回 uid 的 SHA-256 十六进制摘要，用作数据目录名。
// uid 永不直接参与路径拼接，避免路径穿越。
func HashID(uid string) string {
	sum := sha256.Sum256([]byte(uid))
	return hex.EncodeToString(sum[:])
}

// VaultPath 返回 dataDir/users/<sha256(uid)>/vault.kdbx。
func VaultPath(dataDir, uid string) (string, error) {
	if uid == "" {
		return "", errors.New("empty user id")
	}
	return filepath.Join(dataDir, "users", HashID(uid), "vault.kdbx"), nil
}

// EnsureUserDir 创建库文件所在目录，权限 0700。
func EnsureUserDir(vaultPath string) error {
	return os.MkdirAll(filepath.Dir(vaultPath), 0o700)
}
