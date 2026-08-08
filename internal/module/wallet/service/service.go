package service

import (
	"context"
	"errors"
	"time"

	"hydrogen-drink/water-server/internal/eventbus"
	"hydrogen-drink/water-server/internal/module/wallet/domain"
	"hydrogen-drink/water-server/internal/module/wallet/repo"
	"hydrogen-drink/water-server/internal/pkg/errcode"
	"hydrogen-drink/water-server/internal/pkg/logger"
	"go.uber.org/zap"
)

type Service struct {
	repo *repo.WalletRepo
	bus  *eventbus.Bus
}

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

// OnRechargePaid 充值支付成功 -> 加充值余额 + 加赠送余额 + 写流水
// 由 payment 回调成功后通过事件触发, 保证幂等
func (s *Service) OnRechargePaid(ctx context.Context, e eventbus.RechargePaidEvent) error {
	if e.GiftAmount > 0 {
		if _, err := s.repo.AddGift(ctx, e.MemberID, e.GiftAmount); err != nil {
			logger.L().Error("add gift failed", zap.Error(err), zap.String("order", e.OrderNo))
			return err
		}
		// 赠送余额流水
		_ = s.repo.InsertLog(ctx, &domain.WalletLog{
			MemberID: e.MemberID, BizType: domain.BizGift, ChangeType: domain.ChangeIn,
			Amount: e.GiftAmount, BizNo: e.OrderNo + ":gift", Remark: "充值赠送",
			CreatedAt: time.Now(),
		})
	}
	w, err := s.repo.AddBalance(ctx, e.MemberID, e.Amount)
	if err != nil {
		return err
	}
	return s.repo.InsertLog(ctx, &domain.WalletLog{
		MemberID: e.MemberID, WalletID: w.ID, BizType: domain.BizRecharge,
		ChangeType: domain.ChangeIn, Amount: e.Amount, BalanceAfter: w.Balance,
		BizNo: e.OrderNo, Remark: "微信充值", CreatedAt: time.Now(),
	})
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

// OnConsumeCompleted 消费订单完成 -> 冻结转实扣 + 写流水
func (s *Service) OnConsumeCompleted(ctx context.Context, e eventbus.ConsumeCompletedEvent) error {
	w, err := s.repo.DeductFrozen(ctx, e.MemberID, e.Amount)
	if err != nil {
		if errors.Is(err, repo.ErrInsufficientBalance) {
			return errcode.ErrWalletInsufficient
		}
		return err
	}
	return s.repo.InsertLog(ctx, &domain.WalletLog{
		MemberID: e.MemberID, WalletID: w.ID, BizType: domain.BizConsume,
		ChangeType: domain.ChangeOut, Amount: e.Amount, BalanceAfter: w.Balance + w.GiftBalance,
		BizNo: e.OrderNo, Remark: "扫码取水消费", CreatedAt: time.Now(),
	})
}

// OnRefunded 退款完成 -> 钱包回补
func (s *Service) OnRefunded(ctx context.Context, e eventbus.OrderRefundedEvent) error {
	w, err := s.repo.AddBalance(ctx, e.MemberID, e.Amount)
	if err != nil {
		return err
	}
	return s.repo.InsertLog(ctx, &domain.WalletLog{
		MemberID: e.MemberID, WalletID: w.ID, BizType: domain.BizRefund,
		ChangeType: domain.ChangeIn, Amount: e.Amount, BalanceAfter: w.Balance,
		BizNo: e.OrderNo, Remark: "订单退款回补", CreatedAt: time.Now(),
	})
}

// ListLogs 流水分页
func (s *Service) ListLogs(ctx context.Context, memberID uint64, page, size int) (int64, []domain.WalletLog, error) {
	return s.repo.ListLogs(ctx, memberID, page, size)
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
