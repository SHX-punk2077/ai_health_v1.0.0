package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"ai_health/internal/bootstrap"
	"ai_health/internal/config"
	"ai_health/internal/pkg/cache"
	"ai_health/internal/pkg/logger"
)

// @title           AI 健康管理系统 API
// @version         1.0
// @description     基于 Gin + GORM 的健康档案 / 健康记录 / 运动建议 / AI 问答服务
// @BasePath        /api/v1
// @securityDefinitions.apikey Bearer
// @in header
// @name Authorization
func main() {
	cfgPath := flag.String("config", envOr("AIH_CONFIG", "configs/config.yaml"), "配置文件路径")
	flag.Parse()

	cfg, err := config.Load(*cfgPath)
	if err != nil {
		log.Fatalf("load config: %v", err)
	}

	lg, err := logger.Init(cfg.Log)
	if err != nil {
		log.Fatalf("init logger: %v", err)
	}
	defer func() { _ = lg.Sync() }()

	if legacy := cfg.AI.DeprecatedAPIKeyEnv(); legacy != "" {
		lg.Warn("检测到已弃用的密钥环境变量 " + legacy + "，请改用 " + config.DefaultAPIKeyEnv +
			"（旧变量仍可用，但后续版本将移除）")
	}
	// 配置文件里写 key 属于高风险用法（文件可能被提交）：只告警、不打印值、不阻断。
	if cfg.AI.APIKeyFromConfigFile() {
		lg.Warn("检测到 ai.api_key 在配置文件中非空（不打印内容）：真实密钥只允许通过本地环境变量 " +
			config.DefaultAPIKeyEnv + " 注入，禁止写入 config.yaml、提交到 Git 或写入报告与日志")
	}
	// 非 mock 且启用 AI 时必须能拿到密钥，否则直接拒绝启动，避免带病上线；
	// 无密钥的离线环境用 AIH_AI_ALLOW_NO_KEY=1 显式豁免。
	if err := cfg.AI.CheckStartupKey(allowNoAPIKey()); err != nil {
		lg.Fatal(err.Error())
	}
	// 生产真实 Provider 目标白名单：非 mock 且 AI 启用时必须与唯一授权三元组一致。
	if err := cfg.AI.CheckAuthorizedTarget(); err != nil {
		lg.Fatal(err.Error())
	}
	lg.Info("ai provider=" + cfg.AI.Provider + ", model=" + cfg.AI.Model + ", base_url=" + cfg.AI.BaseURL + ", api_key=" + cfg.AI.KeyState())

	db, err := bootstrap.NewDB(cfg)
	if err != nil {
		lg.Fatal("connect mysql failed: " + err.Error())
	}
	defer func() {
		if err := bootstrap.CloseDB(db); err != nil {
			lg.Warn("close mysql: " + err.Error())
		}
	}()

	rdb, err := bootstrap.NewRedis(cfg)
	if err != nil {
		lg.Warn("connect redis failed, cache will be degraded: " + err.Error())
	}

	app, err := bootstrap.New(cfg, db, cache.New(rdb))
	if err != nil {
		lg.Fatal("bootstrap failed: " + err.Error())
	}

	srv := &http.Server{
		Addr:         cfg.Server.Addr,
		Handler:      app.Router,
		ReadTimeout:  cfg.Server.ReadTimeout,
		WriteTimeout: cfg.Server.WriteTimeout,
	}

	go func() {
		lg.Info("http server listening on " + cfg.Server.Addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			lg.Fatal("listen: " + err.Error())
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	ctx, cancel := context.WithTimeout(context.Background(), cfg.Server.ShutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		lg.Error("server forced to shutdown: " + err.Error())
	}
	lg.Info("server exited")
}

// allowNoAPIKey 读取 AIH_AI_ALLOW_NO_KEY（1/true/yes/on），用于显式豁免启动期密钥校验。
func allowNoAPIKey() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("AIH_AI_ALLOW_NO_KEY"))) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
