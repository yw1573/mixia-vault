// Package settings 持久化应用级可配置项。
package settings

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

const (
	// DefaultIdleTimeoutSeconds 是未配置文件或文件损坏时的空闲自动锁定秒数。
	DefaultIdleTimeoutSeconds = 120
	MinIdleTimeoutSeconds     = 30
	MaxIdleTimeoutSeconds     = 86400
)

// ErrInvalid 表示设置值超出允许范围。
var ErrInvalid = errors.New("settings: invalid value")

type Settings struct {
	IdleTimeoutSeconds int `json:"idleTimeoutSeconds"`
}

func settingsPath(dataDir string) string {
	return filepath.Join(dataDir, "settings.json")
}

// Load 读取设置；文件缺失、损坏或越界时回退到默认值。
func Load(dataDir string) Settings {
	def := Settings{IdleTimeoutSeconds: DefaultIdleTimeoutSeconds}
	b, err := os.ReadFile(settingsPath(dataDir))
	if err != nil {
		return def
	}
	var s Settings
	if err := json.Unmarshal(b, &s); err != nil {
		return def
	}
	if !valid(s) {
		return def
	}
	return s
}

// Save 校验并原子写入设置；越界返回 ErrInvalid 且不落盘。
func Save(dataDir string, s Settings) error {
	if !valid(s) {
		return ErrInvalid
	}
	b, err := json.Marshal(s)
	if err != nil {
		return err
	}
	b = append(b, '\n')

	f, err := os.CreateTemp(dataDir, "settings-*.json.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp) // Rename 成功后为无害的 no-op。

	if _, err := f.Write(b); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, settingsPath(dataDir))
}

func valid(s Settings) bool {
	return s.IdleTimeoutSeconds >= MinIdleTimeoutSeconds &&
		s.IdleTimeoutSeconds <= MaxIdleTimeoutSeconds
}