// Package api 实现 IoT 模块的 HTTP 回调入口, 作为 MQTT 不可用时设备出水回执的兜底通道。
package api

import (
	"github.com/gin-gonic/gin"
	"hydrogen-drink/water-server/internal/module/iot/service"
	"hydrogen-drink/water-server/internal/pkg/errcode"
	"hydrogen-drink/water-server/internal/pkg/response"
)

// Handler 设备 HTTP 回调入口
// 设备除了 MQTT, 也可通过 HTTP 上报出水结果(弱实时场景, 或 MQTT 不可用时兜底)
type Handler struct {
	svc *service.Service
}

// New 构造 IoT Handler, 注入 iot service。
func New(svc *service.Service) *Handler { return &Handler{svc: svc} }

// dispenseCallbackBody 设备出水回执
type dispenseCallbackBody struct {
	OrderNo string `json:"order_no" binding:"required"`
	Success bool   `json:"success"`
	Msg     string `json:"msg"`
}

// Callback 设备出水回执 HTTP 入口
func (h *Handler) Callback(c *gin.Context) {
	var b dispenseCallbackBody
	if err := c.ShouldBindJSON(&b); err != nil {
		response.Fail(c, errcode.ErrParam)
		return
	}
	// 通过 service 转发给 order 模块
	// 这里 service 持有 DispenseCallbackHandler(order service)
	// 为避免循环, order service 的 OnDispenseCallback 由 iot service 注入
	// 直接调用 service 的内部方法
	if err := h.svc.HandleDispenseCallback(c.Request.Context(), b.OrderNo, b.Success, b.Msg); err != nil {
		response.FailWithMsg(c, errcode.ErrInternal, err.Error())
		return
	}
	response.OK(c, nil)
}
