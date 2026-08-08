package api

import (
	"strconv"

	"hydrogen-drink/water-server/internal/middleware"
	"hydrogen-drink/water-server/internal/module/order/service"
	"hydrogen-drink/water-server/internal/pkg/errcode"
	"hydrogen-drink/water-server/internal/pkg/response"

	"github.com/gin-gonic/gin"
)

type Handler struct {
	svc *service.Service
}

func New(svc *service.Service) *Handler { return &Handler{svc: svc} }

type consumeReq struct {
	DeviceID  uint64 `json:"device_id" binding:"required"`
	ProductID uint64 `json:"product_id" binding:"required"` // 金额由服务端按门店定价解析, 不可指定
}

// CreateConsume 扫码取水下单(钱包余额支付, 异步出水)
func (h *Handler) CreateConsume(c *gin.Context) {
	uid := middleware.UID(c)
	var req consumeReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, errcode.ErrParam)
		return
	}
	o, err := h.svc.CreateConsumeOrder(c.Request.Context(), uid, req.DeviceID, req.ProductID)
	if err != nil {
		if ec, ok := err.(errcode.ErrCode); ok {
			response.Fail(c, ec)
			return
		}
		response.FailWithMsg(c, errcode.ErrInternal, err.Error())
		return
	}
	response.OK(c, gin.H{"order_no": o.OrderNo, "status": o.Status})
}

type refundReq struct {
	OrderNo string `json:"order_no" binding:"required"`
	Amount  int64  `json:"amount" binding:"required"`
	Reason  string `json:"reason"`
}

func (h *Handler) RequestRefund(c *gin.Context) {
	var req refundReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, errcode.ErrParam)
		return
	}
	uid := middleware.UID(c)
	o, err := h.svc.RequestRefund(c.Request.Context(), uid, req.OrderNo, req.Amount, req.Reason)
	if err != nil {
		if ec, ok := err.(errcode.ErrCode); ok {
			response.Fail(c, ec)
			return
		}
		response.FailWithMsg(c, errcode.ErrInternal, err.Error())
		return
	}
	response.OK(c, gin.H{"refund_no": o.OrderNo, "status": o.Status})
}

func (h *Handler) List(c *gin.Context) {
	uid := middleware.UID(c)
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	size, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	if page < 1 {
		page = 1
	}
	if size < 1 || size > 100 {
		size = 20
	}
	total, list, err := h.svc.ListByMember(c.Request.Context(), uid, page, size)
	if err != nil {
		response.FailWithMsg(c, errcode.ErrInternal, err.Error())
		return
	}
	response.OKList(c, list, total)
}

// AdminList B端订单列表(按数据范围)
func (h *Handler) AdminList(c *gin.Context) {
	storeID := middleware.StoreID(c)
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	size, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	if page < 1 {
		page = 1
	}
	if size < 1 || size > 100 {
		size = 20
	}
	total, list, err := h.svc.ListByStore(c.Request.Context(), storeID, page, size)
	if err != nil {
		response.FailWithMsg(c, errcode.ErrInternal, err.Error())
		return
	}
	response.OKList(c, list, total)
}

type auditReq struct {
	Approve bool   `json:"approve"`
	Reason  string `json:"reason"`
}

func (h *Handler) AuditRefund(c *gin.Context) {
	idStr := c.Param("id")
	id, err := strconv.ParseUint(idStr, 10, 64)
	if err != nil {
		response.Fail(c, errcode.ErrParam)
		return
	}
	var req auditReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, errcode.ErrParam)
		return
	}
	// 操作人从 JWT 取, 禁止客户端伪造
	operator := middleware.Username(c)
	if err := h.svc.AuditRefund(c.Request.Context(), id, req.Approve, operator); err != nil {
		if ec, ok := err.(errcode.ErrCode); ok {
			response.Fail(c, ec)
			return
		}
		response.FailWithMsg(c, errcode.ErrInternal, err.Error())
		return
	}
	response.OK(c, nil)
}
