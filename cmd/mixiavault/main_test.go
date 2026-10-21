package main

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/yw1573/mixia-vault/internal/config"
)

func TestRunServerInvalidAddr(t *testing.T) {
	err := runServer(context.Background(), config.Config{Addr: "invalid-addr"})
	if err == nil {
		t.Fatal("expected error for invalid address")
	}
}

func TestRunServerGracefulShutdown(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()

	ctx, cancel := context.WithCancel(context.Background())
	errCh := make(chan error, 1)
	go func() {
		errCh <- runServer(ctx, config.Config{Addr: addr, DataDir: t.TempDir()})
	}()

	waitHealthy(t, fmt.Sprintf("http://%s/api/v1/health", addr))

	cancel()
	select {
	case err := <-errCh:
		if err != nil {
			t.Fatalf("runServer returned %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("runServer did not shut down in time")
	}
}

func waitHealthy(t *testing.T, url string) {
	t.Helper()
	client := &http.Client{Timeout: 100 * time.Millisecond}
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		resp, err := client.Get(url)
		if err == nil {
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("server at %s did not become healthy", url)
}

func TestRunExitsOnInvalidConfig(t *testing.T) {
	t.Setenv("IDLE_TIMEOUT_SECONDS", "bad")
	if code := run(context.Background()); code != 1 {
		t.Fatalf("exit code = %d, want 1", code)
	}
}

func TestRunExitsOnListenFailure(t *testing.T) {
	t.Setenv("UGAPP_DATA_DIR", t.TempDir())
	t.Setenv("IDLE_TIMEOUT_SECONDS", "")
	t.Setenv("COOKIE_SECURE", "")

	// 占用默认监听地址；若已被其他进程占用，run 同样会因监听失败而退出。
	if ln, err := net.Listen("tcp", "127.0.0.1:31573"); err == nil {
		defer ln.Close()
	}

	if code := run(context.Background()); code != 1 {
		t.Fatalf("exit code = %d, want 1", code)
	}
}
