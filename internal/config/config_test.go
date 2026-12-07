package config

import (
	"strings"
	"testing"
	"time"
)

// clearEnv 清空本包读取的全部环境变量，避免宿主环境污染用例。
func clearEnv(t *testing.T) {
	t.Helper()
	for _, key := range []string{
		"UGAPP_DATA_DIR",
		"UGAPP_LOG_DIR",
		"IDLE_TIMEOUT_SECONDS",
		"COOKIE_SECURE",
		"DEV_INSECURE_HEADERS",
	} {
		t.Setenv(key, "")
	}
}

func TestLoadDefaults(t *testing.T) {
	clearEnv(t)
	t.Setenv("UGAPP_DATA_DIR", t.TempDir())
	t.Setenv("UGAPP_LOG_DIR", t.TempDir())

	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Addr != "127.0.0.1:31573" {
		t.Fatalf("addr = %q", cfg.Addr)
	}
	if cfg.IdleTimeout != 120*time.Second {
		t.Fatalf("idle = %v", cfg.IdleTimeout)
	}
	if !cfg.CookieSecure {
		t.Fatal("cookie secure should default true")
	}
	if cfg.DevInsecureHeaders {
		t.Fatal("dev insecure headers should default false")
	}
}

func TestLoadDataDirFallback(t *testing.T) {
	clearEnv(t)

	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.DataDir != "data" {
		t.Fatalf("data dir = %q", cfg.DataDir)
	}
}

func TestLoadValidIdleTimeout(t *testing.T) {
	for _, tc := range []struct {
		value string
		want  time.Duration
	}{
		{"60", 60 * time.Second},
		{"600", 600 * time.Second},
	} {
		t.Run(tc.value, func(t *testing.T) {
			clearEnv(t)
			t.Setenv("IDLE_TIMEOUT_SECONDS", tc.value)

			cfg, err := Load()
			if err != nil {
				t.Fatal(err)
			}
			if cfg.IdleTimeout != tc.want {
				t.Fatalf("idle = %v, want %v", cfg.IdleTimeout, tc.want)
			}
		})
	}
}

func TestLoadRejectsInvalidIdleTimeout(t *testing.T) {
	for _, value := range []string{"abc", "29"} {
		t.Run(value, func(t *testing.T) {
			clearEnv(t)
			t.Setenv("IDLE_TIMEOUT_SECONDS", value)

			_, err := Load()
			if err == nil {
				t.Fatal("expected error")
			}
			if !strings.Contains(err.Error(), "IDLE_TIMEOUT_SECONDS") {
				t.Fatalf("error should mention variable: %v", err)
			}
		})
	}
}

func TestLoadCookieSecureFalse(t *testing.T) {
	clearEnv(t)
	t.Setenv("COOKIE_SECURE", "false")

	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.CookieSecure {
		t.Fatal("cookie secure should be false")
	}
}

func TestLoadRejectsInvalidCookieSecure(t *testing.T) {
	clearEnv(t)
	t.Setenv("COOKIE_SECURE", "not-bool")

	_, err := Load()
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "COOKIE_SECURE") {
		t.Fatalf("error should mention variable: %v", err)
	}
}

func TestLoadDevInsecureHeaders(t *testing.T) {
	clearEnv(t)
	t.Setenv("DEV_INSECURE_HEADERS", "true")

	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.DevInsecureHeaders {
		t.Fatal("dev insecure headers should be true")
	}
}

func TestLoadRejectsInvalidDevInsecureHeaders(t *testing.T) {
	clearEnv(t)
	t.Setenv("DEV_INSECURE_HEADERS", "not-bool")

	_, err := Load()
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "DEV_INSECURE_HEADERS") {
		t.Fatalf("error should mention variable: %v", err)
	}
}
