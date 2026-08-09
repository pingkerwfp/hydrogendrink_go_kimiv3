// Package logger 提供 zap 结构化日志与 lumberjack 文件轮转。
package logger

import (
	"os"
	"path/filepath"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"gopkg.in/natefinch/lumberjack.v2"
)

// log 进程内全局 zap.Logger 单例, 由 Init 初始化
var log *zap.Logger

// Init 初始化日志器，level: debug/info/warn/error, dir: 日志目录
// 输出三路 Tee: info.log(JSON) + error.log(JSON, 仅 Error 及以上) + 控制台(Console)
func Init(level, dir string) error {
	if dir == "" {
		dir = "./logs"
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	// 解析日志级别, 非法值回退到 Info
	var lv zapcore.Level
	if err := lv.UnmarshalText([]byte(level)); err != nil {
		lv = zapcore.InfoLevel
	}
	encoderCfg := zapcore.EncoderConfig{
		TimeKey:        "ts",
		LevelKey:       "level",
		NameKey:        "logger",
		CallerKey:      "caller",
		MessageKey:     "msg",
		StacktraceKey:  "stack",
		LineEnding:     zapcore.DefaultLineEnding,
		EncodeLevel:    zapcore.CapitalLevelEncoder,
		EncodeTime:     zapcore.ISO8601TimeEncoder,
		EncodeDuration: zapcore.SecondsDurationEncoder,
		EncodeCaller:   zapcore.ShortCallerEncoder,
	}
	// 文件用 JSON 便于 ELK 采集, 控制台用 Console 便于人眼阅读
	jsonEnc := zapcore.NewJSONEncoder(encoderCfg)

	consoleEnc := zapcore.NewConsoleEncoder(encoderCfg)
	// info 文件: 仅 [lv, ErrorLevel) 区间, 避免与 error.log 重复
	info := zap.LevelEnablerFunc(func(l zapcore.Level) bool { return l >= lv && l < zapcore.ErrorLevel })
	// error 文件: Error 及以上单独成文件, 便于排障
	errEn := zap.LevelEnablerFunc(func(l zapcore.Level) bool { return l >= zapcore.ErrorLevel })

	// lumberjack 轮转: 单文件 100MB 切割, 保留 14 天/最多 10 个备份, 防磁盘撑爆
	rotate := func(name string) *lumberjack.Logger {
		return &lumberjack.Logger{
			Filename:   filepath.Join(dir, name),
			MaxSize:    100, // MB
			MaxBackups: 10,
			MaxAge:     14, // 天
			Compress:   true,
		}
	}

	// 多路输出: info.log / error.log / stdout, 各自级别过滤独立
	core := zapcore.NewTee(
		zapcore.NewCore(jsonEnc, zapcore.AddSync(rotate("info.log")), info),
		zapcore.NewCore(jsonEnc, zapcore.AddSync(rotate("error.log")), errEn),
		zapcore.NewCore(consoleEnc, zapcore.AddSync(os.Stdout), lv),
	)
	log = zap.New(core, zap.AddCaller(), zap.AddStacktrace(zapcore.ErrorLevel))
	return nil
}

// L 返回全局 zap.Logger, 未初始化时退化为生产默认配置(保证可用)
func L() *zap.Logger {
	if log == nil {
		log, _ = zap.NewProduction()
	}
	return log
}

// S 返回 SugaredLogger, 用于 printf 风格日志
func S() *zap.SugaredLogger { return L().Sugar() }
