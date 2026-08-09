// Package db 封装 GORM + MySQL 连接, 提供全局数据库句柄与连接池调优。
package db

import (
	"fmt"
	"time"

	"hydrogen-drink/water-server/internal/pkg/config"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// gdb 进程内全局 GORM 实例, 由 Init 初始化
var gdb *gorm.DB

// Init 根据 MySQL 配置初始化 GORM 连接池, 设置默认超时与连接生命周期
func Init(cfg config.MySQLConfig) error {
	d, err := gorm.Open(mysql.Open(cfg.DSN()), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Warn),
	})
	if err != nil {
		return fmt.Errorf("open mysql: %w", err)
	}
	sqlDB, err := d.DB()
	if err != nil {
		return err
	}
	// 连接池调优: 最大连接数/最大空闲数/单连接最长存活 1 小时(防 MySQL wait_timeout 踢连接)
	sqlDB.SetMaxOpenConns(cfg.MaxOpen)
	sqlDB.SetMaxIdleConns(cfg.MaxIdle)
	sqlDB.SetConnMaxLifetime(time.Hour)
	gdb = d
	return nil
}

// DB 返回全局 GORM 实例, 调用前需确保 Init 已执行
func DB() *gorm.DB { return gdb }
