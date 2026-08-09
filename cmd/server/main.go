package main

import (
	"context"
	"flag"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"hydrogen-drink/water-server/internal/app"
	"hydrogen-drink/water-server/internal/pkg/cache"
	"hydrogen-drink/water-server/internal/pkg/config"
	"hydrogen-drink/water-server/internal/pkg/db"
	"hydrogen-drink/water-server/internal/pkg/logger"

	"go.uber.org/zap"
)

func main() {
	cfgPath := flag.String("c", "", "config file path (overrides CONFIG_PATH env)")
	flag.Parse()

	// 1. 加载配置: -c 参数 > CONFIG_PATH 环境变量 > 默认值
	path := *cfgPath
	if path == "" {
		path = os.Getenv("CONFIG_PATH")
	}
	if path == "" {
		path = "configs/config.yaml"
	}
	cfg, err := config.Load(path)
	if err != nil {
		panic("load config failed: " + err.Error())
	}

	// 2. 初始化日志
	if err := logger.Init(cfg.Log.Level, cfg.Log.Dir); err != nil {
		panic("init logger failed: " + err.Error())
	}
	logger.L().Info("starting water-platform",
		zap.String("env", cfg.App.Env),
		zap.Int("port", cfg.App.Port),
	)

	// 3. 初始化 MySQL
	if err := db.Init(cfg.MySQL); err != nil {
		logger.L().Fatal("init mysql failed", zap.Error(err))
	}

	// 4. 初始化 Redis
	cache.Init(cfg.Redis)

	// 5. 装配容器
	container, err := app.NewContainer(cfg)
	if err != nil {
		logger.L().Fatal("init container failed", zap.Error(err))
	}

	// 6. 启动 MQTT
	if err := container.MqttCli.Connect(); err != nil {
		logger.L().Warn("mqtt connect failed (iot features disabled)", zap.Error(err))
	} else {
		container.IotSvc.Start(context.Background())
	}

	// 6.5 启动定时任务(超时关单等), 退出时先停调度再停 HTTP
	schedCtx, schedCancel := context.WithCancel(context.Background())
	defer schedCancel()
	container.Scheduler.Start(schedCtx)

	// 7. HTTP server
	r := container.SetupRouter()
	srv := &http.Server{
		Addr:         ":" + itoa(cfg.App.Port),
		Handler:      r,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
	}

	go func() {
		logger.L().Info("http server listening", zap.String("addr", srv.Addr))
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.L().Fatal("listen failed", zap.Error(err))
		}
	}()

	// 8. 优雅退出
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	logger.L().Info("shutting down...")

	// 先停定时任务, 避免退出过程中还在写库
	schedCancel()
	container.Scheduler.Stop()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		logger.L().Error("server shutdown error", zap.Error(err))
	}
	logger.L().Info("server exited")
}

// itoa 简单整数转字符串, 避免引入 strconv 占行
func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	buf := [10]byte{}
	pos := len(buf)
	for n > 0 {
		pos--
		buf[pos] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[pos:])
}
