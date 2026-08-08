package cache

import (
	"context"
	"time"

	"github.com/redis/go-redis/v9"
	"hydrogen-drink/water-server/internal/pkg/config"
)

var rdb *redis.Client

func Init(cfg config.RedisConfig) {
	rdb = redis.NewClient(&redis.Options{
		Addr:     cfg.Addr,
		Password: cfg.Password,
		DB:       cfg.DB,
	})
}

func Client() *redis.Client { return rdb }

func Set(ctx context.Context, key string, val any, ttl time.Duration) error {
	return rdb.Set(ctx, key, val, ttl).Err()
}

func Get(ctx context.Context, key string) (string, error) {
	return rdb.Get(ctx, key).Result()
}

func Del(ctx context.Context, keys ...string) error {
	return rdb.Del(ctx, keys...).Err()
}

func SetNX(ctx context.Context, key string, val any, ttl time.Duration) (bool, error) {
	return rdb.SetNX(ctx, key, val, ttl).Result()
}
