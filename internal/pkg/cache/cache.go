// Package cache 封装 go-redis 客户端, 提供全局 Redis 连接与基础 KV 操作。
package cache

import (
	"context"
	"time"

	"github.com/redis/go-redis/v9"
	"hydrogen-drink/water-server/internal/pkg/config"
)

// rdb 进程内全局 Redis 客户端单例, 由 Init 初始化
var rdb *redis.Client

// Init 根据 Redis 配置初始化全局客户端单例
func Init(cfg config.RedisConfig) {
	rdb = redis.NewClient(&redis.Options{
		Addr:     cfg.Addr,
		Password: cfg.Password,
		DB:       cfg.DB,
	})
}

// Client 返回全局 Redis 客户端, 调用前需确保 Init 已执行
func Client() *redis.Client { return rdb }

// Set 写入键值并设置过期时间
func Set(ctx context.Context, key string, val any, ttl time.Duration) error {
	return rdb.Set(ctx, key, val, ttl).Err()
}

// Get 读取字符串值, 键不存在时返回 redis.Nil
func Get(ctx context.Context, key string) (string, error) {
	return rdb.Get(ctx, key).Result()
}

// Del 删除一个或多个键
func Del(ctx context.Context, keys ...string) error {
	return rdb.Del(ctx, keys...).Err()
}

// SetNX 仅在键不存在时写入, 常用于分布式锁与防重
func SetNX(ctx context.Context, key string, val any, ttl time.Duration) (bool, error) {
	return rdb.SetNX(ctx, key, val, ttl).Result()
}
