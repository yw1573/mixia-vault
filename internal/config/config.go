package config

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

type Config struct {
	Addr               string
	DataDir            string
	LogDir             string
	IdleTimeout        time.Duration
	CookieSecure       bool
	DevInsecureHeaders bool
}

func Load() (Config, error) {
	cfg := Config{
		Addr:         "127.0.0.1:31573",
		DataDir:      os.Getenv("UGAPP_DATA_DIR"),
		LogDir:       os.Getenv("UGAPP_LOG_DIR"),
		IdleTimeout:  120 * time.Second,
		CookieSecure: true,
	}
	if cfg.DataDir == "" {
		cfg.DataDir = "data"
	}
	if v := os.Getenv("IDLE_TIMEOUT_SECONDS"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 30 {
			return Config{}, fmt.Errorf("invalid IDLE_TIMEOUT_SECONDS %q", v)
		}
		cfg.IdleTimeout = time.Duration(n) * time.Second
	}
	if v := os.Getenv("COOKIE_SECURE"); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			return Config{}, fmt.Errorf("invalid COOKIE_SECURE %q", v)
		}
		cfg.CookieSecure = b
	}
	if v := os.Getenv("DEV_INSECURE_HEADERS"); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			return Config{}, fmt.Errorf("invalid DEV_INSECURE_HEADERS %q", v)
		}
		cfg.DevInsecureHeaders = b
	}
	return cfg, nil
}
