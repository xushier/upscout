package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
	_ "time/tzdata"

	"github.com/xushier/upscout/internal/api"
	"github.com/xushier/upscout/internal/auth"
	"github.com/xushier/upscout/internal/collector"
	"github.com/xushier/upscout/internal/config"
	"github.com/xushier/upscout/internal/notifier"
	"github.com/xushier/upscout/internal/store"
	verpkg "github.com/xushier/upscout/internal/version"
	"github.com/xushier/upscout/internal/web"
)

var (
	version   = "dev"
	commit    = "unknown"
	buildDate = "unknown"
)

func setupLogger(level string) *slog.Logger {
	var lv slog.Level
	switch strings.ToLower(level) {
	case "debug":
		lv = slog.LevelDebug
	case "warn":
		lv = slog.LevelWarn
	case "error":
		lv = slog.LevelError
	default:
		lv = slog.LevelInfo
	}
	return slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: lv}))
}

func main() {
	cfg := config.Load()
	logger := setupLogger(cfg.LogLevel)

	if loc, err := time.LoadLocation(cfg.Timezone); err == nil {
		time.Local = loc
	} else {
		logger.Warn("时区加载失败，使用系统默认", "tz", cfg.Timezone, "error", err)
	}

	st, err := store.Open(cfg.DataDir)
	if err != nil {
		logger.Error("打开数据库失败", "error", err)
		os.Exit(1)
	}
	defer st.Close()

	authMgr := auth.New(st, logger)
	generatedPassword, err := authMgr.InitAdmin(cfg.AdminUsername, cfg.AdminPassword)
	if err != nil {
		logger.Error("初始化管理员失败", "error", err)
		os.Exit(1)
	}
	if generatedPassword != "" {
		logger.Warn("首次启动已生成管理员密码，请登录后立即修改", "username", cfg.AdminUsername, "password", generatedPassword)
	}

	nt := notifier.New(st, logger)
	rootCtx, rootCancel := context.WithCancel(context.Background())
	defer rootCancel()
	manager := collector.New(st, nt, logger)
	manager.Start(rootCtx)

	webFS, err := web.FS()
	if err != nil {
		logger.Error("加载前端资源失败", "error", err)
		os.Exit(1)
	}

	info := verpkg.Get(version, commit, buildDate)
	srv := api.New(st, authMgr, manager, nt, logger, cfg, info, webFS)
	httpServer := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           srv.Routes(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	go func() {
		logger.Info("UPScout 已启动", "version", version, "addr", httpServer.Addr, "data_dir", cfg.DataDir)
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("HTTP 服务异常退出", "error", err)
			rootCancel()
		}
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	<-sigCh
	logger.Info("正在关闭…")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = httpServer.Shutdown(shutdownCtx)
	rootCancel()
	manager.Stop()
	logger.Info("已退出")
}
