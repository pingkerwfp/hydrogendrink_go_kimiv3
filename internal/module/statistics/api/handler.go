package api

import (
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"hydrogen-drink/water-server/internal/middleware"
	"hydrogen-drink/water-server/internal/module/statistics/service"
	"hydrogen-drink/water-server/internal/pkg/errcode"
	"hydrogen-drink/water-server/internal/pkg/response"
)

type Handler struct {
	svc *service.Service
}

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
