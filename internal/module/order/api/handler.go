// Package api 实现订单模块的 HTTP 接入层(小程序/B端), 负责参数解析与响应封装。
package api

import (
	"fmt"
	"strconv"
	"time"

	"hydrogen-drink/water-server/internal/middleware"
	"hydrogen-drink/water-server/internal/module/order/repo"
	"hydrogen-drink/water-server/internal/module/order/service"
	"hydrogen-drink/water-server/internal/pkg/errcode"
	"hydrogen-drink/water-server/internal/pkg/response"

	"github.com/gin-gonic/gin"
)

// Handler 订单模块 HTTP 处理器, 持有 order 服务实例。
type Handler struct {
	svc *service.Service
}

// New 构造订单模块 HTTP 处理器。
func New(svc *service.Service) *Handler { return &Handler{svc: svc} }

type consumeReq struct {
	DeviceID  uint64 `json:"device_id" binding:"required"`
	ProductID uint64 `json:"product_id" binding:"required"` // 金额/次数由服务端按门店定价解析, 不可指定
	PayMode   int8   `json:"pay_mode"`                      // 0自动(次数优先) 2余额 3次数
}

// CreateConsume 扫码取水下单(余额或次数支付, 异步出水)
func (h *Handler) CreateConsume(c *gin.Context) {
	uid := middleware.UID(c)
	var req consumeReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, errcode.ErrParam)
		return
	}
	if req.PayMode != 0 && req.PayMode != 2 && req.PayMode != 3 {
		response.Fail(c, errcode.ErrParam)
		return
	}
	o, err := h.svc.CreateConsumeOrder(c.Request.Context(), uid, req.DeviceID, req.ProductID, req.PayMode)
	if err != nil {
		if ec, ok := err.(errcode.ErrCode); ok {
			response.Fail(c, ec)
			return
		}
		response.FailWithMsg(c, errcode.ErrInternal, err.Error())
		return
	}
	response.OK(c, gin.H{"order_no": o.OrderNo, "status": o.Status, "pay_type": o.PayType})
}

type refundReq struct {
	Amount int64  `json:"amount"` // 金额单必填(分); 次数单忽略, 整单退次数
	Reason string `json:"reason"`
}

// RequestRefund 申请退款(订单号走 path, 与详情/列表语义一致)
func (h *Handler) RequestRefund(c *gin.Context) {
	var req refundReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, errcode.ErrParam)
		return
	}
	uid := middleware.UID(c)
	o, err := h.svc.RequestRefund(c.Request.Context(), uid, c.Param("order_no"), req.Amount, req.Reason)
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

// List 小程序订单列表(按会员 + 类型/状态过滤, 分页)。
func (h *Handler) List(c *gin.Context) {
	uid := middleware.UID(c)
	page, size := pageParams(c)
	f := repo.ListFilter{MemberID: &uid}
	if v, err := strconv.Atoi(c.Query("type")); err == nil && v > 0 {
		t := int8(v)
		f.Type = &t
	}
	if v, err := strconv.Atoi(c.Query("status")); err == nil && v > 0 {
		st := int8(v)
		f.Status = &st
	}
	total, list, err := h.svc.List(c.Request.Context(), f, page, size)
	if err != nil {
		response.FailWithMsg(c, errcode.ErrInternal, err.Error())
		return
	}
	response.OKList(c, list, total)
}

// MpDetail 小程序订单详情(按订单号, 校验归属)
func (h *Handler) MpDetail(c *gin.Context) {
	uid := middleware.UID(c)
	o, err := h.svc.DetailByNo(c.Request.Context(), c.Param("order_no"), &uid)
	if err != nil {
		if ec, ok := err.(errcode.ErrCode); ok {
			response.Fail(c, ec)
			return
		}
		response.FailWithMsg(c, errcode.ErrInternal, err.Error())
		return
	}
	response.OK(c, o)
}

// AdminList B端订单列表(按数据范围 + 过滤)
func (h *Handler) AdminList(c *gin.Context) {
	page, size := pageParams(c)
	f := repo.ListFilter{StoreID: middleware.StoreID(c), OrderNo: c.Query("order_no")}
	// 平台管理员可按门店过滤; 门店管理员忽略该参数(数据范围已由 JWT 限定)
	if f.StoreID == nil {
		if v, err := strconv.ParseUint(c.Query("store_id"), 10, 64); err == nil && v > 0 {
			f.StoreID = &v
		}
	}
	// 按会员过滤(会员详情页查看该会员全部订单)
	if v, err := strconv.ParseUint(c.Query("member_id"), 10, 64); err == nil && v > 0 {
		f.MemberID = &v
	}
	if v, err := strconv.Atoi(c.Query("type")); err == nil && v > 0 {
		t := int8(v)
		f.Type = &t
	}
	if v, err := strconv.Atoi(c.Query("status")); err == nil && v > 0 {
		st := int8(v)
		f.Status = &st
	}
	if v := c.Query("start_time"); v != "" {
		if t, err := time.ParseInLocation("2006-01-02T15:04:05", v, time.Local); err == nil {
			f.From = &t
		}
	}
	if v := c.Query("end_time"); v != "" {
		if t, err := time.ParseInLocation("2006-01-02T15:04:05", v, time.Local); err == nil {
			f.To = &t
		}
	}
	total, list, err := h.svc.List(c.Request.Context(), f, page, size)
	if err != nil {
		response.FailWithMsg(c, errcode.ErrInternal, err.Error())
		return
	}
	response.OKList(c, list, total)
}

// AdminDetail B端订单详情(按 ID)
func (h *Handler) AdminDetail(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.Fail(c, errcode.ErrParam)
		return
	}
	o, err := h.svc.DetailByID(c.Request.Context(), id)
	if err != nil {
		if ec, ok := err.(errcode.ErrCode); ok {
			response.Fail(c, ec)
			return
		}
		response.FailWithMsg(c, errcode.ErrInternal, err.Error())
		return
	}
	response.OK(c, o)
}

// pageParams 解析分页参数(1-based, size 限制 [1,100])
func pageParams(c *gin.Context) (page, size int) {
	page, _ = strconv.Atoi(c.DefaultQuery("page", "1"))
	size, _ = strconv.Atoi(c.DefaultQuery("page_size", "20"))
	if page < 1 {
		page = 1
	}
	if size < 1 || size > 100 {
		size = 20
	}
	return page, size
}

type auditReq struct {
	Approve bool   `json:"approve"`
	Reason  string `json:"reason"`
}

// AuditRefund B端审核退款申请(approve=true 通过并进入退款中, false 驳回)。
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
	// 审计明细(退款审批必须可追溯)
	c.Set("audit_detail", fmt.Sprintf("refund_id=%d approve=%v reason=%q", id, req.Approve, req.Reason))
	response.OK(c, nil)
}
