package logger

import (
	"os"
	"path/filepath"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

var log *zap.Logger

// Init 初始化日志器，level: debug/info/warn/error, dir: 日志目录
func Init(level, dir string) error {
	if dir == "" {
		dir = "./logs"
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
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
	jsonEnc := zapcore.NewJSONEncoder(encoderCfg)

	consoleEnc := zapcore.NewConsoleEncoder(encoderCfg)
	info := zap.LevelEnablerFunc(func(l zapcore.Level) bool { return l >= lv && l < zapcore.ErrorLevel })
	errEn := zap.LevelEnablerFunc(func(l zapcore.Level) bool { return l >= zapcore.ErrorLevel })

	infoFile, _ := os.OpenFile(filepath.Join(dir, "info.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644)
	errFile, _ := os.OpenFile(filepath.Join(dir, "error.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644)

	core := zapcore.NewTee(
		zapcore.NewCore(jsonEnc, zapcore.AddSync(infoFile), info),
		zapcore.NewCore(jsonEnc, zapcore.AddSync(errFile), errEn),
		zapcore.NewCore(consoleEnc, zapcore.AddSync(os.Stdout), lv),
	)
	log = zap.New(core, zap.AddCaller(), zap.AddStacktrace(zapcore.ErrorLevel))
	return nil
}

func L() *zap.Logger {
	if log == nil {
		log, _ = zap.NewProduction()
	}
	return log
}

func S() *zap.SugaredLogger { return L().Sugar() }
