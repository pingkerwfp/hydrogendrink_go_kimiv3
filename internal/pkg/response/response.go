// Package response 统一 HTTP 响应封装, 将业务错误码映射到 HTTP 状态码与 JSON 体。
package response

import (
	"net/http"

	"hydrogen-drink/water-server/internal/pkg/errcode"

	"github.com/gin-gonic/gin"
)

// Body 统一响应结构: code(业务码) + message + data + trace_id
type Body struct {
	Code    errcode.ErrCode `json:"code"`
	Message string          `json:"message"`
	Data    any             `json:"data,omitempty"`
	TraceID string          `json:"trace_id,omitempty"`
}

// OK 返回成功响应(200), 携带业务数据与 trace_id
func OK(c *gin.Context, data any) {
	c.JSON(http.StatusOK, Body{
		Code:    errcode.OK,
		Message: errcode.OK.Msg(),
		Data:    data,
		TraceID: c.GetString("trace_id"),
	})
}

// OKList 返回列表成功响应, data 包裹为 {list, total}
func OKList(c *gin.Context, list any, total int64) {
	OK(c, gin.H{"list": list, "total": total})
}

// Fail 返回失败响应, 根据错误码映射对应 HTTP 状态码(鉴权/参数/冲突等)
func Fail(c *gin.Context, code errcode.ErrCode) {
	httpStatus := http.StatusOK
	// 业务码 -> HTTP 状态码映射, 让前端/网关能按状态码做拦截
	switch code {
	case errcode.ErrUnauthorized:
		httpStatus = http.StatusUnauthorized
	case errcode.ErrForbidden:
		httpStatus = http.StatusForbidden
	case errcode.ErrNotFound:
		httpStatus = http.StatusNotFound
	case errcode.ErrConflict, errcode.ErrIdempotent, errcode.ErrMobileExists, errcode.ErrMobileNotFound:
		httpStatus = http.StatusConflict
	case errcode.ErrParam, errcode.ErrMobileInvalid, errcode.ErrCodeNotFound, errcode.ErrCodeWrong:
		httpStatus = http.StatusBadRequest
	case errcode.ErrTooMany:
		httpStatus = http.StatusTooManyRequests
	}
	c.JSON(httpStatus, Body{
		Code:    code,
		Message: code.Msg(),
		TraceID: c.GetString("trace_id"),
	})
}

// FailWithMsg 返回失败响应, 用自定义 msg 覆盖默认错误消息(200, 不映射 HTTP 状态码)
func FailWithMsg(c *gin.Context, code errcode.ErrCode, msg string) {
	c.JSON(http.StatusOK, Body{
		Code:    code,
		Message: msg,
		TraceID: c.GetString("trace_id"),
	})
}
