package response

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"hydrogen-drink/water-server/internal/pkg/errcode"
)

type Body struct {
	Code    errcode.ErrCode `json:"code"`
	Message string          `json:"message"`
	Data    any             `json:"data,omitempty"`
	TraceID string          `json:"trace_id,omitempty"`
}

func OK(c *gin.Context, data any) {
	c.JSON(http.StatusOK, Body{
		Code:    errcode.OK,
		Message: errcode.OK.Msg(),
		Data:    data,
		TraceID: c.GetString("trace_id"),
	})
}

func OKList(c *gin.Context, list any, total int64) {
	OK(c, gin.H{"list": list, "total": total})
}

func Fail(c *gin.Context, code errcode.ErrCode) {
	httpStatus := http.StatusOK
	switch code {
	case errcode.ErrUnauthorized:
		httpStatus = http.StatusUnauthorized
	case errcode.ErrForbidden:
		httpStatus = http.StatusForbidden
	case errcode.ErrNotFound:
		httpStatus = http.StatusNotFound
	case errcode.ErrConflict, errcode.ErrIdempotent:
		httpStatus = http.StatusConflict
	case errcode.ErrParam:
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

func FailWithMsg(c *gin.Context, code errcode.ErrCode, msg string) {
	c.JSON(http.StatusOK, Body{
		Code:    code,
		Message: msg,
		TraceID: c.GetString("trace_id"),
	})
}
