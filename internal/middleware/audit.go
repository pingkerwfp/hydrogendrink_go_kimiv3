package middleware

import (
	"context"
	"strings"

	"github.com/gin-gonic/gin"
)

// OpLogEntry 审计日志条目(中间件与 system 模块解耦, 由 app 层适配器转换落库)
type OpLogEntry struct {
	AdminID  uint64
	Username string
	Module   string // store/device/product/member/order/refund...
	Action   string // create/update/delete/adjust/audit/bind_store/set_status/set_price
	Target   string // 路径中的业务主键(id/order_no)
	Detail   string // handler 通过 c.Set("audit_detail", ...) 补充的操作明细
	IP       string
	TraceID  string
	Status   int // HTTP 响应码(成功/失败均记录)
}

// OpRecorder 审计日志记录器(由 system 模块实现, 容器装配时注入)
type OpRecorder interface {
	RecordOp(ctx context.Context, e OpLogEntry)
}

// 无法从 method 推断语义的特殊路由 action 映射
var auditSpecialAction = map[string]string{
	"POST /api/v1/admin/members/:id/adjust":     "adjust",
	"POST /api/v1/admin/refunds/:id/audit":      "audit",
	"POST /api/v1/admin/devices/:id/bind_store": "bind_store",
	"POST /api/v1/admin/devices/:id/status":     "set_status",
	"POST /api/v1/admin/stores/:id/status":      "set_status",
	"POST /api/v1/admin/stores/:id/products":    "set_price",
}

// AuditLog 管理端写操作审计: 请求结束后异步落 sys_op_log(不阻塞响应)
// 只记录写操作(POST/PUT/DELETE/PATCH); 登录走 sys_login_log 不在此重复记录
func AuditLog(rec OpRecorder) gin.HandlerFunc {
	return func(c *gin.Context) {
		if !isMutating(c.Request.Method) {
			c.Next()
			return
		}
		c.Next()
		fullPath := c.FullPath()
		if strings.HasPrefix(fullPath, "/api/v1/admin/auth") {
			return
		}
		module, action := resolveModuleAction(c.Request.Method, fullPath)
		entry := OpLogEntry{
			AdminID:  UID(c),
			Username: Username(c),
			Module:   module,
			Action:   action,
			Target:   firstParam(c, "id", "order_no"),
			Detail:   c.GetString("audit_detail"),
			IP:       c.ClientIP(),
			TraceID:  c.GetString("trace_id"),
			Status:   c.Writer.Status(),
		}
		// WithoutCancel: 响应结束后请求 ctx 会被取消, 剥离后再异步落库
		go rec.RecordOp(context.WithoutCancel(c.Request.Context()), entry)
	}
}

func isMutating(method string) bool {
	switch method {
	case "POST", "PUT", "DELETE", "PATCH":
		return true
	}
	return false
}

func firstParam(c *gin.Context, names ...string) string {
	for _, n := range names {
		if v := c.Param(n); v != "" {
			return v
		}
	}
	return ""
}

// resolveModuleAction 从路由推导模块/动作
// 例: PUT /api/v1/admin/stores/:id -> store/update; POST /api/v1/admin/stores -> store/create
func resolveModuleAction(method, fullPath string) (module, action string) {
	rest := strings.TrimPrefix(fullPath, "/api/v1/admin/")
	segs := strings.SplitN(rest, "/", 3)
	module = strings.TrimSuffix(segs[0], "s")
	if a, ok := auditSpecialAction[method+" "+fullPath]; ok {
		return module, a
	}
	hasID := len(segs) > 1 && strings.HasPrefix(segs[1], ":")
	switch method {
	case "POST":
		if hasID {
			return module, "update"
		}
		return module, "create"
	case "PUT", "PATCH":
		return module, "update"
	case "DELETE":
		return module, "delete"
	}
	return module, strings.ToLower(method)
}
