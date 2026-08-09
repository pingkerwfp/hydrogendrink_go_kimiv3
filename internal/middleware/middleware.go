// Package middleware 提供 gin 通用中间件: trace_id 链路、CORS、访问日志、panic 恢复、
// JWT 鉴权、权限校验、写操作审计等。
package middleware

import (
	"context"
	"fmt"
	"runtime/debug"
	"strconv"
	"strings"
	"time"

	"hydrogen-drink/water-server/internal/module/system/domain"
	"hydrogen-drink/water-server/internal/pkg/cache"
	"hydrogen-drink/water-server/internal/pkg/errcode"
	"hydrogen-drink/water-server/internal/pkg/idgen"
	"hydrogen-drink/water-server/internal/pkg/jwt"
	"hydrogen-drink/water-server/internal/pkg/logger"
	"hydrogen-drink/water-server/internal/pkg/response"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// Trace 为每个请求生成 trace_id 并注入 ctx
func Trace() gin.HandlerFunc {
	return func(c *gin.Context) {
		tid := c.GetHeader("X-Trace-Id")
		if tid == "" {
			tid = idgen.TraceID()
		}
		c.Set("trace_id", tid)
		c.Header("X-Trace-Id", tid)
		// 注入到 context.Context 供 service 层使用
		ctx := context.WithValue(c.Request.Context(), traceKey{}, tid)
		c.Request = c.Request.WithContext(ctx)
		c.Next()
	}
}

// traceKey 链路追踪 ID 的 ctx key, 用空结构体避免被其它包覆盖
type traceKey struct{}

// TraceFromCtx 从 context.Context 取 trace_id, 不存在时返回空串
func TraceFromCtx(ctx context.Context) string {
	if v, ok := ctx.Value(traceKey{}).(string); ok {
		return v
	}
	return ""
}

// Cors 跨域
func Cors() gin.HandlerFunc {
	return func(c *gin.Context) {
		origin := c.GetHeader("Origin")
		c.Header("Access-Control-Allow-Origin", origin)
		c.Header("Access-Control-Allow-Methods", "GET,POST,PUT,DELETE,OPTIONS,PATCH")
		c.Header("Access-Control-Allow-Headers", "Origin,Content-Type,Authorization,X-Trace-Id,Idempotency-Key")
		c.Header("Access-Control-Allow-Credentials", "true")
		c.Header("Access-Control-Max-Age", "86400")
		if c.Request.Method == "OPTIONS" {
			c.AbortWithStatus(204)
			return
		}
		c.Next()
	}
}

// AccessLog 访问日志
func AccessLog() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()
		cost := time.Since(start)
		logger.L().Info("http access",
			zap.String("trace_id", c.GetString("trace_id")),
			zap.String("method", c.Request.Method),
			zap.String("path", c.Request.URL.Path),
			zap.Int("status", c.Writer.Status()),
			zap.Duration("cost", cost),
			zap.String("ip", c.ClientIP()),
		)
	}
}

// Recover panic 恢复
func Recover() gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			if r := recover(); r != nil {
				logger.L().Error("panic recovered",
					zap.String("trace_id", c.GetString("trace_id")),
					zap.Any("error", r),
					zap.String("path", c.Request.URL.Path),
					zap.ByteString("stack", debug.Stack()),
				)
				response.Fail(c, errcode.ErrInternal)
				c.Abort()
			}
		}()
		c.Next()
	}
}

// JWTAuth 校验 JWT, subject 限定为 mp 或 admin
func JWTAuth(mgr *jwt.Manager, subject string) gin.HandlerFunc {
	return func(c *gin.Context) {
		auth := c.GetHeader("Authorization")
		// 必须是 Bearer scheme, 否则视为未登录
		if auth == "" || !strings.HasPrefix(auth, "Bearer ") {
			response.Fail(c, errcode.ErrUnauthorized)
			c.Abort()
			return
		}
		token := strings.TrimPrefix(auth, "Bearer ")
		claims, err := mgr.Parse(token)
		if err != nil {
			response.Fail(c, errcode.ErrUnauthorized)
			c.Abort()
			return
		}
		// subject 校验: 防止 mp token 访问 admin 接口(反之亦然)
		if claims.Subject != subject {
			response.Fail(c, errcode.ErrUnauthorized)
			c.Abort()
			return
		}
		// 校验黑名单(退出登录)
		ctx := c.Request.Context()
		if exists, _ := cache.Client().Exists(ctx, fmt.Sprintf("jwt:black:%s", token)).Result(); exists > 0 {
			response.Fail(c, errcode.ErrUnauthorized)
			c.Abort()
			return
		}
		// 注入鉴权信息供下游 handler/中间件使用
		c.Set("uid", claims.UID)
		c.Set("username", claims.Username)
		c.Set("store_id", claims.StoreID)
		c.Set("access_token", token)
		c.Next()
	}
}

// RequirePerm 接口级权限校验: 从 redis 取 admin 的权限数字编码, 按菜单位比对
// (admin 拥有该菜单下任意权限即视为拥有该菜单权限)
func RequirePerm(permCode uint64) gin.HandlerFunc {
	return func(c *gin.Context) {
		uidVal, ok := c.Get("uid")
		if !ok {
			response.Fail(c, errcode.ErrUnauthorized)
			c.Abort()
			return
		}
		uid := uidVal.(uint64)
		ctx := c.Request.Context()
		// 权限缓存在 system 模块登录时写入: perm:{admin_id} -> set(数字编码字符串)
		key := fmt.Sprintf("perm:%d", uid)
		val, err := cache.Client().SMembers(ctx, key).Result()
		if err != nil || len(val) == 0 {
			response.Fail(c, errcode.ErrPermissionDenied)
			c.Abort()
			return
		}
		for _, v := range val {
			code, err := strconv.ParseUint(v, 10, 64)
			if err != nil {
				continue
			}
			// 缓存编码归一到菜单位后与目标菜单编码比对
			if domain.MenuCode(code) == permCode {
				c.Next()
				return
			}
		}
		response.Fail(c, errcode.ErrPermissionDenied)
		c.Abort()
	}
}

// UID 从 gin.Context 取 uid (供 handler 使用)
func UID(c *gin.Context) uint64 {
	if v, ok := c.Get("uid"); ok {
		return v.(uint64)
	}
	return 0
}

// Username 从 gin.Context 取当前登录用户名(审计日志 operator 用)
func Username(c *gin.Context) string {
	if v, ok := c.Get("username"); ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return ""
}

// StoreID 取数据范围 store_id, nil 表示全平台
func StoreID(c *gin.Context) *uint64 {
	if v, ok := c.Get("store_id"); ok {
		if s, ok := v.(*uint64); ok {
			return s
		}
	}
	return nil
}
