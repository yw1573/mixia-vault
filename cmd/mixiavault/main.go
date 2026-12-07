package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/yw1573/mixia-vault/internal/config"
	"github.com/yw1573/mixia-vault/internal/httpapi"
	"github.com/yw1573/mixia-vault/internal/session"
	"github.com/yw1573/mixia-vault/internal/settings"
)

func main() {
	os.Exit(run(context.Background()))
}

func run(ctx context.Context) int {
	cfg, err := config.Load()
	if err != nil {
		slog.Error("load config", "error", err)
		return 1
	}
	if err := runServer(ctx, cfg); err != nil {
		slog.Error("server stopped", "error", err)
		return 1
	}
	return 0
}

func runServer(ctx context.Context, cfg config.Config) error {
	mgr := session.NewManager(cfg.IdleTimeout, time.Now)
	// 空闲超时来自应用内设置（/api/v1/settings），环境变量值仅作初值。
	st := settings.Load(cfg.DataDir)
	mgr.SetIdle(time.Duration(st.IdleTimeoutSeconds) * time.Second)
	return runServerWith(ctx, cfg, mgr)
}

// runServerWith 以注入的 Manager 启动服务，便于测试断言退出时的清理行为。
func runServerWith(ctx context.Context, cfg config.Config, mgr *session.Manager) error {
	ctx, stop := signal.NotifyContext(ctx, syscall.SIGTERM, os.Interrupt)
	defer stop()
	// 退出路径一律锁定全部会话（设计 3.1/5.1：关闭前尽力覆写敏感数据）。
	defer mgr.LockAll()

	s := httpapi.New(cfg)
	s.SetSessionManager(mgr)
	go mgr.Start(ctx)

	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           s.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() { errCh <- srv.ListenAndServe() }()

	select {
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 9*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			return err
		}
		return nil
	case err := <-errCh:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	}
}
