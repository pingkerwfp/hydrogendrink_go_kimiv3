// Package api 提供支付模块 HTTP 接口: 充值套餐、充值下单编排、微信支付/退款回调。
package api

import (
	"encoding/json"
	"io"
	"strconv"

	"hydrogen-drink/water-server/internal/middleware"
	oservice "hydrogen-drink/water-server/internal/module/order/service"
	pservice "hydrogen-drink/water-server/internal/module/payment/service"
	"hydrogen-drink/water-server/internal/pkg/errcode"
	"hydrogen-drink/water-server/internal/pkg/response"

	"github.com/gin-gonic/gin"
)

// Handler 充值编排: order 创建充值订单 + payment 创建支付记录 + 微信下单
type Handler struct {
	paySvc *pservice.Service
	ordSvc *oservice.Service
}

// New 构造支付模块 Handler, 注入支付与订单 service。
func New(paySvc *pservice.Service, ordSvc *oservice.Service) *Handler {
	return &Handler{paySvc: paySvc, ordSvc: ordSvc}
}

type rechargeReq struct {
	Amount int64 `json:"amount" binding:"required,min=1"`
}

// Packages 充值套餐列表(mp 端渲染, 服务端唯一定价来源)
func (h *Handler) Packages(c *gin.Context) {
	response.OK(c, h.paySvc.Packages())
}

// Recharge 充值下单编排: 创建充值订单 -> 创建支付记录 -> 微信统一下单, 返回拉起支付所需参数。
func (h *Handler) Recharge(c *gin.Context) {
	var req rechargeReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, errcode.ErrParam)
		return
	}
	uid := middleware.UID(c)
	// 1. 创建充值订单
	o, err := h.ordSvc.CreateRechargeOrder(c.Request.Context(), uid, req.Amount)
	if err != nil {
		response.FailWithMsg(c, errcode.ErrInternal, err.Error())
		return
	}
	// 2. 创建支付记录
	if _, err := h.paySvc.CreatePaymentRecord(c.Request.Context(), o.OrderNo, req.Amount); err != nil {
		response.FailWithMsg(c, errcode.ErrPayCreateFail, err.Error())
		return
	}
	// 3. 微信统一下单
	prepay, err := h.paySvc.UnifiedOrder(c.Request.Context(), uid, o.OrderNo, strconv.FormatInt(req.Amount, 10), req.Amount)
	if err != nil {
		response.FailWithMsg(c, errcode.ErrPayCreateFail, err.Error())
		return
	}
	response.OK(c, gin.H{
		"order_no":  o.OrderNo,
		"prepay_id": prepay.PrepayID,
		"pay_sign":  prepay.PaySign,
		"nonce_str": prepay.NonceStr,
		"timestamp": prepay.TimeStamp,
	})
}

// WxNotify 微信支付回调
// 真实 V3 实现需验签 + 解密, 这里接收 JSON 演示
type wxNotifyBody struct {
	OrderNo   string `json:"order_no"`
	ChannelNo string `json:"channel_no"`
	Amount    int64  `json:"amount"`
}

// WxNotify 微信支付回调入口, 读取原始 body 后反序列化并交由 service 验签+幂等处理。
func (h *Handler) WxNotify(c *gin.Context) {
	raw, _ := io.ReadAll(c.Request.Body)
	var b wxNotifyBody
	// body 已被 ReadAll 耗尽, 不能再 ShouldBindJSON(会 EOF), 直接反序列化 raw
	if err := json.Unmarshal(raw, &b); err != nil {
		c.JSON(200, gin.H{"code": "FAIL"})
		return
	}
	if err := h.paySvc.HandleWxNotify(c.Request.Context(), b.OrderNo, b.ChannelNo, b.Amount, string(raw)); err != nil {
		c.JSON(200, gin.H{"code": "FAIL", "msg": err.Error()})
		return
	}
	c.JSON(200, gin.H{"code": "SUCCESS"})
}

type wxRefundNotifyBody struct {
	RefundOrderNo string `json:"refund_order_no"`
	Success       bool   `json:"success"`
}

// WxRefundNotify 微信退款回调入口, 通知成功则标记退款单完成。
func (h *Handler) WxRefundNotify(c *gin.Context) {
	var b wxRefundNotifyBody
	if err := c.ShouldBindJSON(&b); err != nil {
		c.JSON(200, gin.H{"code": "FAIL"})
		return
	}
	if err := h.paySvc.HandleWxRefundNotify(c.Request.Context(), b.RefundOrderNo, b.Success); err != nil {
		c.JSON(200, gin.H{"code": "FAIL", "msg": err.Error()})
		return
	}
	c.JSON(200, gin.H{"code": "SUCCESS"})
}
