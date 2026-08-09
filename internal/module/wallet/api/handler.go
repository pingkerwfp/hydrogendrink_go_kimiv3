// Package api 实现钱包模块的 HTTP 接入层(小程序查余额/流水, B端调账)。
package api

import (
	"fmt"
	"strconv"
	"time"

	"hydrogen-drink/water-server/internal/middleware"
	"hydrogen-drink/water-server/internal/module/wallet/service"
	"hydrogen-drink/water-server/internal/pkg/errcode"
	"hydrogen-drink/water-server/internal/pkg/response"

	"github.com/gin-gonic/gin"
)

// Handler 钱包模块 HTTP 处理器, 持有 wallet 服务实例。
type Handler struct {
	svc *service.Service
}

// New 构造钱包模块 HTTP 处理器。
func New(svc *service.Service) *Handler { return &Handler{svc: svc} }

// Balance 小程序查询会员钱包余额(可用余额/赠送/冻结/次数)。
func (h *Handler) Balance(c *gin.Context) {
	uid := middleware.UID(c)
	w, err := h.svc.Balance(c.Request.Context(), uid)
	if err != nil {
		if ec, ok := err.(errcode.ErrCode); ok {
			response.Fail(c, ec)
			return
		}
		response.FailWithMsg(c, errcode.ErrInternal, err.Error())
		return
	}
	response.OK(c, gin.H{
		"balance":      w.Balance,
		"gift_balance": w.GiftBalance,
		"total":        w.Balance + w.GiftBalance,
		"frozen":       w.Frozen,
		"times":        w.Times,
		"gift_times":   w.GiftTimes,
		"times_total":  w.Times + w.GiftTimes,
	})
}

// Logs 小程序查询会员钱包流水分页(消费/充值/退款/调账)。
func (h *Handler) Logs(c *gin.Context) {
	uid := middleware.UID(c)
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	size, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	if page < 1 {
		page = 1
	}
	if size < 1 || size > 100 {
		size = 20
	}
	total, logs, err := h.svc.ListLogs(c.Request.Context(), uid, page, size)
	if err != nil {
		response.FailWithMsg(c, errcode.ErrInternal, err.Error())
		return
	}
	response.OKList(c, logs, total)
}

// AdminLogs B端查看指定会员的钱包流水(消费/充值/退款/调账, 落到会员维度)
func (h *Handler) AdminLogs(c *gin.Context) {
	memberID, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || memberID == 0 {
		response.Fail(c, errcode.ErrParam)
		return
	}
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	size, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	if page < 1 {
		page = 1
	}
	if size < 1 || size > 100 {
		size = 20
	}
	total, logs, err := h.svc.ListLogs(c.Request.Context(), memberID, page, size)
	if err != nil {
		response.FailWithMsg(c, errcode.ErrInternal, err.Error())
		return
	}
	response.OKList(c, logs, total)
}

type adjustReq struct {
	Delta       int64  `json:"delta" binding:"required"` // 正加负扣(分 或 次)
	Remark      string `json:"remark" binding:"required"`
	BizNo       string `json:"biz_no"`       // 可选: 前端生成的请求唯一ID, 防重复提交
	AccountType int8   `json:"account_type"` // 1金额(默认) 2次数
}

// AdminAdjust B端手工调账(金额或次数, account_type=2 时赠送/扣减次数)
func (h *Handler) AdminAdjust(c *gin.Context) {
	memberID, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.Fail(c, errcode.ErrParam)
		return
	}
	var req adjustReq
	if err := c.ShouldBindJSON(&req); err != nil || req.Delta == 0 {
		response.Fail(c, errcode.ErrParam)
		return
	}
	if req.AccountType != 0 && req.AccountType != 1 && req.AccountType != 2 {
		response.Fail(c, errcode.ErrParam)
		return
	}
	bizNo := req.BizNo
	if bizNo == "" {
		// 未传时退化为 会员+操作人+账户+日期 粒度幂等
		bizNo = fmt.Sprintf("adjust:%d:%d:%d:%s", memberID, middleware.UID(c), req.AccountType, time.Now().Format("20060102"))
	}
	var adjErr error
	if req.AccountType == 2 {
		adjErr = h.svc.AdjustTimes(c.Request.Context(), memberID, req.Delta, bizNo, req.Remark)
	} else {
		adjErr = h.svc.Adjust(c.Request.Context(), memberID, req.Delta, bizNo, req.Remark)
	}
	if adjErr != nil {
		if ec, ok := adjErr.(errcode.ErrCode); ok {
			response.Fail(c, ec)
			return
		}
		response.FailWithMsg(c, errcode.ErrInternal, adjErr.Error())
		return
	}
	// 审计明细(资金操作必须可追溯)
	c.Set("audit_detail", fmt.Sprintf("member_id=%d account_type=%d delta=%d remark=%q biz_no=%s",
		memberID, req.AccountType, req.Delta, req.Remark, bizNo))
	response.OK(c, nil)
}
