package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/yw1573/mixia-vault/internal/config"
	"github.com/yw1573/mixia-vault/internal/session"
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

// TestRunServerLockAllOnShutdown 断言退出路径调用了 mgr.LockAll()（设计 3.1/5.1）：
// 关停前已解锁的会话在 runServerWith 返回后必须被锁定。
func TestRunServerLockAllOnShutdown(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()

	mgr := session.NewManager(10*time.Minute, time.Now)
	cfg := config.Config{
		Addr:               addr,
		DataDir:            t.TempDir(),
		IdleTimeout:        10 * time.Minute,

	}
	ctx, cancel := context.WithCancel(context.Background())
	errCh := make(chan error, 1)
	go func() { errCh <- runServerWith(ctx, cfg, mgr) }()
	waitHealthy(t, "http://"+addr+"/api/v1/health")

	client := &http.Client{Timeout: 2 * time.Second}
	req, _ := http.NewRequest(http.MethodGet, "http://"+addr+"/api/v1/context", nil)
	req.Header.Set("Ugreen-User-ID", "u1")
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("context: %v", err)
	}
	var ctxBody struct {
		CSRF string `json:"csrfToken"`
	}
	err = json.NewDecoder(resp.Body).Decode(&ctxBody)
	ctxCookies := resp.Cookies()
	_ = resp.Body.Close()
	if err != nil || ctxBody.CSRF == "" {
		t.Fatalf("decode context: csrf=%q err=%v", ctxBody.CSRF, err)
	}
	if len(ctxCookies) == 0 {
		t.Fatal("context did not set csrf cookie")
	}

	createReq, _ := http.NewRequest(http.MethodPost, "http://"+addr+"/api/v1/vault/create",
		strings.NewReader(`{"masterPassword":"correct horse battery staple"}`))
	createReq.Header.Set("Ugreen-User-ID", "u1")
	createReq.Header.Set("Content-Type", "application/json")
	createReq.Header.Set("X-CSRF-Token", ctxBody.CSRF)
	createReq.AddCookie(ctxCookies[0])
	createResp, err := client.Do(createReq)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	_ = createResp.Body.Close()
	if createResp.StatusCode != http.StatusOK {
		t.Fatalf("create status=%d", createResp.StatusCode)
	}
	if !mgr.Status("u1").Unlocked {
		t.Fatal("create 后会话应为解锁态")
	}

	// Windows 上 srv.Shutdown 偶发与客户端 keep-alive 空闲连接竞态，
	// 导致 Shutdown 等待残留连接直至超时；cancel 前先关闭空闲连接。
	client.CloseIdleConnections()
	cancel()
	select {
	case err := <-errCh:
		if err != nil {
			t.Fatalf("runServerWith returned %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("runServerWith did not shut down in time")
	}
	if mgr.Status("u1").Unlocked {
		t.Fatal("退出路径未调用 LockAll：会话仍为解锁态")
	}
}

func TestRunExitsOnInvalidConfig(t *testing.T) {
	t.Setenv("IDLE_TIMEOUT_SECONDS", "bad")
	if code := run(context.Background()); code != 1 {
		t.Fatalf("exit code = %d, want 1", code)
	}
}

// TestRunExitsOnListenFailure 断言监听端口被占用时启动失败。
// 端口在运行时取一次性临时端口，避免与其它测试或外部进程争用固定端口。
func TestRunExitsOnListenFailure(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer ln.Close()

	cfg := config.Config{Addr: ln.Addr().String(), DataDir: t.TempDir()}
	if err := runServerWith(context.Background(), cfg, session.NewManager(10*time.Minute, time.Now)); err == nil {
		t.Fatal("expected listen failure")
	}
}
