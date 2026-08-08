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
	Amount      int64
	GiftAmount  int64
}

type Service struct {
	repo      *repo.PaymentRepo
	pay       pay.Payment
	wxConfig  config.WechatConfig
	querier   OrderQuerier
	paidMarker OrderPaidMarker
	refundDone OrderRefundDone
	openidRes  MemberOpenIDResolver
	packages   map[int64]RechargePackage
}

func New(r *repo.PaymentRepo, p pay.Payment, cfg config.WechatConfig) *Service {
	// 充值套餐: 充值金额 -> 赠送金额
	pkgs := map[int64]RechargePackage{
		1000:  {GiftAmount: 0},     // 10元
		5000:  {GiftAmount: 500},   // 50元送5元
		10000: {GiftAmount: 1500},  // 100元送15元
	}
	return &Service{repo: r, pay: p, wxConfig: cfg, packages: pkgs}
}

func (s *Service) SetOrderQuerier(q OrderQuerier)            { s.querier = q }
func (s *Service) SetPaidMarker(m OrderPaidMarker)          { s.paidMarker = m }
func (s *Service) SetRefundDone(m OrderRefundDone)          { s.refundDone = m }
func (s *Service) SetOpenIDResolver(r MemberOpenIDResolver) { s.openidRes = r }

// CreateRechargePayment 充值下单 + 微信统一下单
// 流程: 校验套餐 -> 创建充值订单(order) -> 创建支付记录 -> 微信下单
func (s *Service) CreateRechargePayment(ctx context.Context, memberID uint64, amount int64) (*pay.PrepayResult, string, error) {
	if _, ok := s.packages[amount]; !ok {
		return nil, "", errcode.ErrParam
	}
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

// GiftAmount 套餐赠送金额
func (s *Service) GiftAmount(amount int64) int64 {
	if pkg, ok := s.packages[amount]; ok {
		return pkg.GiftAmount
	}
	return 0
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


