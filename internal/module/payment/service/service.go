// Package service 实现支付领域逻辑: 充值套餐、支付记录、微信下单、回调验签幂等与退款。
package service

import (
	"context"
	"errors"
	"fmt"

	"hydrogen-drink/water-server/internal/module/payment/domain"
	"hydrogen-drink/water-server/internal/module/payment/repo"
	"hydrogen-drink/water-server/internal/pkg/config"
	"hydrogen-drink/water-server/internal/pkg/errcode"
	"hydrogen-drink/water-server/internal/pkg/idgen"
	"hydrogen-drink/water-server/internal/pkg/logger"
	"hydrogen-drink/water-server/internal/pkg/pay"

	"go.uber.org/zap"
)

// OrderQuerier order 模块提供的订单查询接口
type OrderQuerier interface {
	FindByNo(ctx context.Context, orderNo string) (memberID uint64, amount int64, isRecharge bool, err error)
}

// OrderPaidMarker 充值订单支付成功标记(由 order 模块实现)
type OrderPaidMarker interface {
	MarkPaid(ctx context.Context, orderNo string, payAmount int64, giftAmount int64) error
}

// OrderRefundDone 退款完成标记
type OrderRefundDone interface {
	MarkRefundDone(ctx context.Context, refundOrderNo string) error
}

// MemberOpenIDResolver 充值下单需要 open_id 拉起微信支付
type MemberOpenIDResolver interface {
	OpenID(ctx context.Context, memberID uint64) (string, error)
}

// RechargePackage 充值套餐(赠送金额)
type RechargePackage struct {
	Amount     int64 `json:"amount"`      // 充值本金(分)
	GiftAmount int64 `json:"gift_amount"` // 赠送金额(分)
}

// packages 充值套餐表(服务端唯一定价来源, 6 档)
// 自定义金额不在套餐内 -> gift=0, 由 GiftAmount 兜底
var packages = []RechargePackage{
	{Amount: 500, GiftAmount: 0},      // 5元
	{Amount: 1000, GiftAmount: 0},     // 10元
	{Amount: 2000, GiftAmount: 100},   // 20元送1元
	{Amount: 5000, GiftAmount: 500},   // 50元送5元
	{Amount: 10000, GiftAmount: 1500}, // 100元送15元
	{Amount: 20000, GiftAmount: 4000}, // 200元送40元
}

// Service 支付领域服务, 依赖支付仓储、支付渠道、微信配置及跨模块接口(装配阶段注入)。
type Service struct {
	repo       *repo.PaymentRepo
	pay        pay.Payment
	wxConfig   config.WechatConfig
	querier    OrderQuerier
	paidMarker OrderPaidMarker
	refundDone OrderRefundDone
	openidRes  MemberOpenIDResolver
}

// New 构造支付领域 Service, 跨模块依赖通过 Set* 方法注入以避免循环依赖。
func New(r *repo.PaymentRepo, p pay.Payment, cfg config.WechatConfig) *Service {
	return &Service{repo: r, pay: p, wxConfig: cfg}
}

// SetOrderQuerier 注入订单查询接口(应用装配阶段调用, 避免循环依赖)。
func (s *Service) SetOrderQuerier(q OrderQuerier) { s.querier = q }

// SetPaidMarker 注入订单支付成功标记接口(由 order 模块实现)。
func (s *Service) SetPaidMarker(m OrderPaidMarker) { s.paidMarker = m }

// SetRefundDone 注入退款完成标记接口(由 order 模块实现)。
func (s *Service) SetRefundDone(m OrderRefundDone) { s.refundDone = m }

// SetOpenIDResolver 注入会员 open_id 解析接口(微信 JSAPI 下单需 open_id)。
func (s *Service) SetOpenIDResolver(r MemberOpenIDResolver) { s.openidRes = r }

// CreateRechargePayment 充值下单 + 微信统一下单
// 流程: 创建充值订单(order) -> 创建支付记录 -> 微信下单
// 金额合法性由调用方校验(正数即可, 套餐仅决定赠送额)
func (s *Service) CreateRechargePayment(ctx context.Context, memberID uint64, amount int64) (*pay.PrepayResult, string, error) {
	if s.querier == nil || s.openidRes == nil {
		return nil, "", errcode.ErrInternal
	}
	// 这里简化: 实际应先调 order.CreateRechargeOrder 拿到 orderNo
	// 为避免循环依赖, payment 持有 order 的应用服务引用(在 app 装配时注入)
	// 本骨架把 CreateRechargeOrder 放到 api 层编排, service 这里只负责支付记录
	return nil, "", errors.New("see api handler for orchestration")
}

// CreatePaymentRecord 创建支付记录(订单已由调用方创建)
func (s *Service) CreatePaymentRecord(ctx context.Context, orderNo string, amount int64) (*domain.Payment, error) {
	p := &domain.Payment{
		PaymentNo: idgen.PaymentNo(),
		OrderNo:   orderNo,
		Channel:   domain.ChannelWx,
		Amount:    amount,
		Status:    domain.PayStatusPending,
	}
	if err := s.repo.Create(ctx, p); err != nil {
		return nil, err
	}
	return p, nil
}

// UnifiedOrder 调微信下单
func (s *Service) UnifiedOrder(ctx context.Context, memberID uint64, orderNo, amount string, amountFen int64) (*pay.PrepayResult, error) {
	openID, err := s.openidRes.OpenID(ctx, memberID)
	if err != nil {
		return nil, err
	}
	return s.pay.JSAPIUnifiedOrder(ctx, pay.UnifiedOrderParam{
		OrderNo: orderNo, Amount: amountFen, OpenID: openID,
		Body: "饮水机充值", NotifyURL: s.wxConfig.NotifyURL,
	})
}

// GiftAmount 套餐赠送金额(不在套餐档位的自定义金额 gift=0)
func (s *Service) GiftAmount(amount int64) int64 {
	for _, pkg := range packages {
		if pkg.Amount == amount {
			return pkg.GiftAmount
		}
	}
	return 0
}

// Packages 暴露充值套餐列表(供 mp 端渲染)
func (s *Service) Packages() []RechargePackage {
	out := make([]RechargePackage, len(packages))
	copy(out, packages)
	return out
}

// HandleWxNotify 微信支付回调: 验签 + 校验金额 + 幂等 + 标记订单已支付
func (s *Service) HandleWxNotify(ctx context.Context, orderNo string, channelNo string, amount int64, raw string) error {
	// 1. 验签 (V3 用证书验签, 此处骨架省略)
	// 2. 查支付记录
	p, err := s.repo.FindByOrderNo(ctx, orderNo)
	if err != nil {
		return err
	}
	if p == nil {
		return errcode.ErrPayVerifyFail
	}
	// 3. 校验金额(防篡改)
	if p.Amount != amount {
		logger.L().Error("pay amount mismatch",
			zap.String("order", orderNo),
			zap.Int64("expect", p.Amount),
			zap.Int64("got", amount),
		)
		return errcode.ErrPayVerifyFail
	}
	// 4. 幂等: 已成功直接返回
	if p.Status == domain.PayStatusSuccess {
		return nil
	}
	// 5. 标记支付成功
	if err := s.repo.MarkSuccess(ctx, p.PaymentNo, channelNo, raw); err != nil {
		return err
	}
	// 6. 标记订单已支付 + 发领域事件(由 order 模块完成)
	if s.paidMarker != nil {
		gift := s.GiftAmount(p.Amount)
		if err := s.paidMarker.MarkPaid(ctx, orderNo, amount, gift); err != nil {
			logger.L().Error("mark order paid failed", zap.Error(err), zap.String("order", orderNo))
			return err
		}
	}
	return nil
}

// Refund 申请退款 (实现 order.PaymentRefunder 接口)
// orderNo 这里是退款单的 order_no
func (s *Service) Refund(ctx context.Context, refundOrderNo string, refundAmount int64) error {
	// 查原消费订单的微信交易号 -> 调微信退款
	// 简化: 真实实现需根据退款单找到原支付单
	rn := idgen.RefundNo()
	err := s.pay.Refund(ctx, pay.RefundParam{
		OrderNo: refundOrderNo, RefundNo: rn, RefundAmount: refundAmount,
		NotifyURL: s.wxConfig.RefundNotifyURL,
	})
	if err != nil {
		return fmt.Errorf("%w: %v", errcode.ErrPayRefundFail, err)
	}
	return nil
}

// HandleWxRefundNotify 微信退款回调 -> 标记退款单完成
func (s *Service) HandleWxRefundNotify(ctx context.Context, refundOrderNo string, success bool) error {
	if !success {
		logger.L().Warn("wx refund failed", zap.String("refund", refundOrderNo))
		return nil
	}
	if s.refundDone == nil {
		return errcode.ErrInternal
	}
	// 标记原支付记录为已退款
	_ = s.repo.MarkRefunded(ctx, refundOrderNo)
	return s.refundDone.MarkRefundDone(ctx, refundOrderNo)
}
