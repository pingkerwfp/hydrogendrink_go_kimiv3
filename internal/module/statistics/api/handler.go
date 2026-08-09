// Package api 实现统计模块的 HTTP 接口, 提供大盘概览、收入趋势与订单/设备分布。
package api

import (
	"strconv"
	"time"

	"hydrogen-drink/water-server/internal/middleware"
	"hydrogen-drink/water-server/internal/module/statistics/service"
	"hydrogen-drink/water-server/internal/pkg/errcode"
	"hydrogen-drink/water-server/internal/pkg/response"

	"github.com/gin-gonic/gin"
)

// Handler 统计模块 HTTP 处理器, 按门店数据范围聚合各类报表。
type Handler struct {
	svc *service.Service
}

// New 构造统计 Handler, 注入统计 service。
func New(svc *service.Service) *Handler { return &Handler{svc: svc} }

// Dashboard 大盘概览
func (h *Handler) Dashboard(c *gin.Context) {
	storeID := middleware.StoreID(c)
	d, err := h.svc.Dashboard(c.Request.Context(), storeID)
	if err != nil {
		response.FailWithMsg(c, errcode.ErrInternal, err.Error())
		return
	}
	response.OK(c, d)
}

// RevenueTrend 收入趋势(默认近 7 天)
func (h *Handler) RevenueTrend(c *gin.Context) {
	storeID := middleware.StoreID(c)
	days, _ := strconv.Atoi(c.DefaultQuery("days", "7"))
	if days < 1 || days > 90 {
		days = 7
	}
	now := time.Now()
	to := time.Date(now.Year(), now.Month(), now.Day(), 23, 59, 59, 0, now.Location())
	from := to.AddDate(0, 0, -(days - 1)).Truncate(24 * time.Hour)
	t, err := h.svc.RevenueTrend(c.Request.Context(), storeID, from, to)
	if err != nil {
		response.FailWithMsg(c, errcode.ErrInternal, err.Error())
		return
	}
	response.OK(c, t)
}

// OrderDistribution 订单状态分布
func (h *Handler) OrderDistribution(c *gin.Context) {
	storeID := middleware.StoreID(c)
	typ, _ := strconv.Atoi(c.DefaultQuery("type", "2")) // 默认消费订单
	days, _ := strconv.Atoi(c.DefaultQuery("days", "30"))
	if days < 1 || days > 365 {
		days = 30
	}
	now := time.Now()
	to := time.Date(now.Year(), now.Month(), now.Day(), 23, 59, 59, 0, now.Location())
	from := to.AddDate(0, 0, -(days - 1)).Truncate(24 * time.Hour)
	list, err := h.svc.OrderDistribution(c.Request.Context(), storeID, int8(typ), from, to)
	if err != nil {
		response.FailWithMsg(c, errcode.ErrInternal, err.Error())
		return
	}
	response.OK(c, list)
}

// DeviceDistribution 设备状态分布
func (h *Handler) DeviceDistribution(c *gin.Context) {
	storeID := middleware.StoreID(c)
	list, err := h.svc.DeviceDistribution(c.Request.Context(), storeID)
	if err != nil {
		response.FailWithMsg(c, errcode.ErrInternal, err.Error())
		return
	}
	response.OK(c, list)
}

// TopStores 门店排行(默认近 7 天消费订单, 限 10 条)
func (h *Handler) TopStores(c *gin.Context) {
	storeID := middleware.StoreID(c)
	days, _ := strconv.Atoi(c.DefaultQuery("days", "7"))
	if days < 1 || days > 90 {
		days = 7
	}
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "10"))
	if limit < 1 || limit > 50 {
		limit = 10
	}
	now := time.Now()
	to := time.Date(now.Year(), now.Month(), now.Day(), 23, 59, 59, 0, now.Location())
	from := to.AddDate(0, 0, -(days - 1)).Truncate(24 * time.Hour)
	list, err := h.svc.TopStores(c.Request.Context(), storeID, from, to, limit)
	if err != nil {
		response.FailWithMsg(c, errcode.ErrInternal, err.Error())
		return
	}
	response.OK(c, list)
}

// TopDevices 设备排行(默认近 7 天消费订单, 限 10 条)
func (h *Handler) TopDevices(c *gin.Context) {
	storeID := middleware.StoreID(c)
	days, _ := strconv.Atoi(c.DefaultQuery("days", "7"))
	if days < 1 || days > 90 {
		days = 7
	}
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "10"))
	if limit < 1 || limit > 50 {
		limit = 10
	}
	now := time.Now()
	to := time.Date(now.Year(), now.Month(), now.Day(), 23, 59, 59, 0, now.Location())
	from := to.AddDate(0, 0, -(days - 1)).Truncate(24 * time.Hour)
	list, err := h.svc.TopDevices(c.Request.Context(), storeID, from, to, limit)
	if err != nil {
		response.FailWithMsg(c, errcode.ErrInternal, err.Error())
		return
	}
	response.OK(c, list)
}
