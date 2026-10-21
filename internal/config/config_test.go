package config

import (
	"testing"
	"time"
)

func TestLoadDefaults(t *testing.T) {
	t.Setenv("UGAPP_DATA_DIR", t.TempDir())
	t.Setenv("UGAPP_LOG_DIR", "")
	t.Setenv("IDLE_TIMEOUT_SECONDS", "")
	t.Setenv("COOKIE_SECURE", "")

	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Addr != "127.0.0.1:31573" {
		t.Fatalf("addr = %q", cfg.Addr)
	}
	if cfg.IdleTimeout != 10*time.Minute {
		t.Fatalf("idle = %v", cfg.IdleTimeout)
	}
	if !cfg.CookieSecure {
		t.Fatal("cookie secure should default true")
	}
}

func TestLoadRejectsInvalidIdleTimeout(t *testing.T) {
	t.Setenv("UGAPP_DATA_DIR", t.TempDir())
	t.Setenv("IDLE_TIMEOUT_SECONDS", "abc")
	if _, err := Load(); err == nil {
		t.Fatal("expected error")
	}
}
