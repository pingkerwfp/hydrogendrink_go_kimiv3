// Package service 实现钱包领域业务逻辑(充值入账/消费扣减/退款回补/调账 + 事件订阅)。
package service

import (
	"context"
	"errors"

	"hydrogen-drink/water-server/internal/eventbus"
	"hydrogen-drink/water-server/internal/module/wallet/domain"
	"hydrogen-drink/water-server/internal/module/wallet/repo"
	"hydrogen-drink/water-server/internal/pkg/errcode"
	"hydrogen-drink/water-server/internal/pkg/logger"

	"go.uber.org/zap"
)

// Service 钱包领域服务, 编排钱包仓储与事件总线, 实现充值/消费/退款/调账。
type Service struct {
	repo *repo.WalletRepo
	bus  *eventbus.Bus
}

// New 构造钱包领域服务, 注入仓储与事件总线并订阅领域事件。
func New(r *repo.WalletRepo, bus *eventbus.Bus) *Service {
	s := &Service{repo: r, bus: bus}
	s.subscribe()
	return s
}

// InitWallet 注册会员时初始化钱包 (实现 user.WalletInitializer 接口)
func (s *Service) InitWallet(ctx context.Context, memberID uint64) error {
	w, err := s.repo.FindByMember(ctx, memberID)
	if err != nil {
		return err
	}
	if w != nil {
		return nil // 已存在
	}
	return s.repo.Create(ctx, &domain.Wallet{MemberID: memberID})
}

// Balance 查询余额
func (s *Service) Balance(ctx context.Context, memberID uint64) (*domain.Wallet, error) {
	w, err := s.repo.FindByMember(ctx, memberID)
	if err != nil {
		return nil, err
	}
	if w == nil {
		return nil, errcode.ErrWalletNotFound
	}
	return w, nil
}

// OnRechargePaid 充值支付成功 -> 单事务入账(本金+赠送+流水)
// 由 payment 回调成功后通过事件触发; 流水 biz_no 唯一键保证重复事件幂等
func (s *Service) OnRechargePaid(ctx context.Context, e eventbus.RechargePaidEvent) error {
	_, err := s.repo.CreditRecharge(ctx, e.MemberID, e.Amount, e.GiftAmount, e.OrderNo)
	if errors.Is(err, repo.ErrDuplicateCredit) {
		logger.L().Info("duplicate recharge credit, skip", zap.String("order", e.OrderNo))
		return nil // 幂等: 已入账过
	}
	return err
}

// FreezeForOrder 消费下单预冻结 (实现 order.WalletReserver 接口, 同步调用)
func (s *Service) FreezeForOrder(ctx context.Context, memberID uint64, amount int64) error {
	if _, err := s.repo.Freeze(ctx, memberID, amount); err != nil {
		if errors.Is(err, repo.ErrInsufficientBalance) {
			return errcode.ErrWalletInsufficient
		}
		return err
	}
	return nil
}

// UnfreezeForOrder 出水失败解冻 (实现 order.WalletReserver 接口)
func (s *Service) UnfreezeForOrder(ctx context.Context, memberID uint64, amount int64) error {
	return s.repo.Unfreeze(ctx, memberID, amount)
}

// FreezeTimesForOrder 次数下单预冻结 (实现 order.WalletReserver 接口)
func (s *Service) FreezeTimesForOrder(ctx context.Context, memberID uint64, times int64) error {
	if _, err := s.repo.FreezeTimes(ctx, memberID, times); err != nil {
		if errors.Is(err, repo.ErrInsufficientBalance) {
			return errcode.ErrWalletInsufficient
		}
		return err
	}
	return nil
}

// UnfreezeTimesForOrder 次数出水失败解冻 (实现 order.WalletReserver 接口)
func (s *Service) UnfreezeTimesForOrder(ctx context.Context, memberID uint64, times int64) error {
	return s.repo.UnfreezeTimes(ctx, memberID, times)
}

// TimesAvailable 可用次数(供 order 域决策是否走次数支付)
func (s *Service) TimesAvailable(ctx context.Context, memberID uint64) (int64, error) {
	w, err := s.repo.FindByMember(ctx, memberID)
	if err != nil {
		return 0, err
	}
	if w == nil {
		return 0, nil
	}
	return w.Times + w.GiftTimes - w.FrozenTimes, nil
}

// OnConsumeCompleted 消费订单完成 -> 冻结转实扣 + 写流水(单事务)
// 次数单(pay_type=3)扣次数账户, 金额单扣金额账户; biz_no=订单号 拦截重复事件
func (s *Service) OnConsumeCompleted(ctx context.Context, e eventbus.ConsumeCompletedEvent) error {
	if e.PayType == 3 { // 次数支付
		_, err := s.repo.DeductFrozenTimesWithLog(ctx, e.MemberID, e.Times, &domain.WalletLog{
			BizType: domain.BizConsume, ChangeType: domain.ChangeOut,
			BizNo: e.OrderNo, Remark: "扫码取水消费(次数)",
		})
		if errors.Is(err, repo.ErrDuplicateCredit) {
			logger.L().Info("duplicate consume deduct, skip", zap.String("order", e.OrderNo))
			return nil
		}
		if errors.Is(err, repo.ErrInsufficientBalance) {
			return errcode.ErrWalletInsufficient
		}
		return err
	}
	_, err := s.repo.DeductFrozenWithLog(ctx, e.MemberID, e.Amount, &domain.WalletLog{
		BizType: domain.BizConsume, ChangeType: domain.ChangeOut,
		BizNo: e.OrderNo, Remark: "扫码取水消费",
	})
	if errors.Is(err, repo.ErrDuplicateCredit) {
		logger.L().Info("duplicate consume deduct, skip", zap.String("order", e.OrderNo))
		return nil
	}
	if errors.Is(err, repo.ErrInsufficientBalance) {
		return errcode.ErrWalletInsufficient
	}
	return err
}

// OnRefunded 退款完成 -> 钱包原路回补 + 写流水(单事务, biz_no=退款单号 拦截重复事件)
func (s *Service) OnRefunded(ctx context.Context, e eventbus.OrderRefundedEvent) error {
	if e.PayType == 3 { // 次数退回
		_, err := s.repo.AddTimesWithLog(ctx, e.MemberID, e.Times, &domain.WalletLog{
			BizType: domain.BizRefund, ChangeType: domain.ChangeIn,
			BizNo: e.OrderNo, Remark: "订单退款回补次数",
		})
		if errors.Is(err, repo.ErrDuplicateCredit) {
			logger.L().Info("duplicate refund credit, skip", zap.String("order", e.OrderNo))
			return nil
		}
		return err
	}
	_, err := s.repo.AddBalanceWithLog(ctx, e.MemberID, e.Amount, &domain.WalletLog{
		BizType: domain.BizRefund, ChangeType: domain.ChangeIn,
		BizNo: e.OrderNo, Remark: "订单退款回补",
	})
	if errors.Is(err, repo.ErrDuplicateCredit) {
		logger.L().Info("duplicate refund credit, skip", zap.String("order", e.OrderNo))
		return nil
	}
	return err
}

// ListLogs 流水分页
func (s *Service) ListLogs(ctx context.Context, memberID uint64, page, size int) (int64, []domain.WalletLog, error) {
	return s.repo.ListLogs(ctx, memberID, page, size)
}

// Adjust B端手工调账(正加负扣), biz_no 幂等
func (s *Service) Adjust(ctx context.Context, memberID uint64, delta int64, bizNo, remark string) error {
	_, err := s.repo.AdjustBalance(ctx, memberID, delta, bizNo, remark)
	if errors.Is(err, repo.ErrDuplicateCredit) {
		return errcode.ErrConflict
	}
	if errors.Is(err, repo.ErrInsufficientBalance) {
		return errcode.ErrWalletInsufficient
	}
	return err
}

// AdjustTimes B端赠送/扣减次数(正加负扣), biz_no 幂等
// 正数入赠送池 gift_times; 负数按先赠送后充值扣
func (s *Service) AdjustTimes(ctx context.Context, memberID uint64, delta int64, bizNo, remark string) error {
	_, err := s.repo.AdjustTimes(ctx, memberID, delta, bizNo, remark)
	if errors.Is(err, repo.ErrDuplicateCredit) {
		return errcode.ErrConflict
	}
	if errors.Is(err, repo.ErrInsufficientBalance) {
		return errcode.ErrWalletInsufficient
	}
	return err
}

// subscribe 订阅领域事件, 由 eventbus 异步派发
func (s *Service) subscribe() {
	s.bus.Subscribe("wallet.recharge.paid", func(ctx context.Context, e eventbus.Event) error {
		ev := e.(eventbus.RechargePaidEvent)
		return s.OnRechargePaid(ctx, ev)
	})
	s.bus.Subscribe("wallet.consume.completed", func(ctx context.Context, e eventbus.Event) error {
		ev := e.(eventbus.ConsumeCompletedEvent)
		return s.OnConsumeCompleted(ctx, ev)
	})
	s.bus.Subscribe("wallet.order.refunded", func(ctx context.Context, e eventbus.Event) error {
		ev := e.(eventbus.OrderRefundedEvent)
		return s.OnRefunded(ctx, ev)
	})
}
