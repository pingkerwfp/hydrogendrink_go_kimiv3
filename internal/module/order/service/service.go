// Package service 实现订单领域业务逻辑(下单/退款/状态机驱动)。
package service

import (
	"context"
	"time"

	"hydrogen-drink/water-server/internal/eventbus"
	"hydrogen-drink/water-server/internal/module/order/domain"
	"hydrogen-drink/water-server/internal/module/order/repo"
	"hydrogen-drink/water-server/internal/pkg/errcode"
	"hydrogen-drink/water-server/internal/pkg/idgen"
	"hydrogen-drink/water-server/internal/pkg/logger"

	"go.uber.org/zap"
)

// DeviceInfoProvider 设备模块提供的查询接口(避免跨模块 import repo)
type DeviceInfoProvider interface {
	GetForOrder(ctx context.Context, deviceID uint64) (storeID uint64, online bool, err error)
}

// DispenseCmdSender iot 模块提供的出水指令下发
type DispenseCmdSender interface {
	SendDispenseCmd(ctx context.Context, deviceID uint64, orderNo string, product string, volume int) error
}

// PaymentRefunder payment 模块提供的退款入口
type PaymentRefunder interface {
	Refund(ctx context.Context, orderNo string, refundAmount int64) error
}

// WalletReserver wallet 模块提供的消费预冻结/解冻(下单时占用额度, 防止透支)
// 金额/次数双账户同构, 按订单支付方式选用
type WalletReserver interface {
	FreezeForOrder(ctx context.Context, memberID uint64, amount int64) error
	UnfreezeForOrder(ctx context.Context, memberID uint64, amount int64) error
	FreezeTimesForOrder(ctx context.Context, memberID uint64, times int64) error
	UnfreezeTimesForOrder(ctx context.Context, memberID uint64, times int64) error
	TimesAvailable(ctx context.Context, memberID uint64) (int64, error)
}

// PriceResolver product 模块提供的服务端定价(金额不可由客户端指定)
type PriceResolver interface {
	ResolveForStore(ctx context.Context, storeID, productID uint64) (price int64, waterType int8, volume int, timesCost int64, err error)
}

// Service 订单领域服务, 编排设备/定价/钱包/支付/iot 等依赖完成下单与退款流程。
type Service struct {
	repo      *repo.OrderRepo
	bus       *eventbus.Bus
	devProv   DeviceInfoProvider
	cmdSender DispenseCmdSender
	refunder  PaymentRefunder
	wallet    WalletReserver
	priceRes  PriceResolver
}

// New 构造订单领域服务, 注入仓储与事件总线。
func New(r *repo.OrderRepo, bus *eventbus.Bus) *Service {
	return &Service{repo: r, bus: bus}
}

// SetDeviceProvider 注入设备模块查询依赖(设备在线/门店归属)。
func (s *Service) SetDeviceProvider(p DeviceInfoProvider) { s.devProv = p }

// SetDispenseSender 注入 iot 出水指令下发依赖。
func (s *Service) SetDispenseSender(d DispenseCmdSender) { s.cmdSender = d }

// SetPaymentRefunder 注入 payment 模块退款入口依赖。
func (s *Service) SetPaymentRefunder(p PaymentRefunder) { s.refunder = p }

// SetWalletReserver 注入 wallet 模块预冻结/解冻依赖。
func (s *Service) SetWalletReserver(w WalletReserver) { s.wallet = w }

// SetPriceResolver 注入 product 模块服务端定价依赖。
func (s *Service) SetPriceResolver(p PriceResolver) { s.priceRes = p }

// CreateRechargeOrder 充值下单
func (s *Service) CreateRechargeOrder(ctx context.Context, memberID uint64, amount int64) (*domain.Order, error) {
	o := &domain.Order{
		OrderNo:  idgen.OrderNo("RC"),
		Type:     domain.TypeRecharge,
		MemberID: memberID,
		Amount:   amount,
		Status:   domain.StatusPendingPay,
	}
	if err := s.repo.Create(ctx, o); err != nil {
		return nil, err
	}
	return o, nil
}

// MarkPaid 充值订单标记已支付 (由 payment 回调调用), 流转状态机并发领域事件
func (s *Service) MarkPaid(ctx context.Context, orderNo string, payAmount int64, giftAmount int64) error {
	o, err := s.repo.FindByNo(ctx, orderNo)
	if err != nil {
		return err
	}
	if o == nil {
		return errcode.ErrOrderNotFound
	}
	if o.Type != domain.TypeRecharge {
		return errcode.ErrOrderStatusInvalid
	}
	if o.Status == domain.StatusPaid {
		return nil // 幂等
	}
	from := o.Status
	now := time.Now()
	o.PayAmount = payAmount
	pt := domain.PayWx
	o.PayType = &pt
	o.PayTime = &now
	if err := o.Transit(domain.StatusPaid, "recharge_paid"); err != nil {
		return err
	}
	log := &domain.OrderLog{
		OrderID: o.ID, FromStatus: from, ToStatus: o.Status,
		Action: "recharge_paid", Operator: "wx_callback",
	}
	if err := s.repo.UpdateStatus(ctx, o, from, log); err != nil {
		return err
	}
	// 发领域事件 -> wallet 加款
	s.bus.Publish(ctx, eventbus.RechargePaidEvent{
		OrderNo: o.OrderNo, MemberID: o.MemberID,
		Amount: payAmount, GiftAmount: giftAmount,
	})
	return nil
}

// PayMode 下单支付方式偏好(客户端可指定, 缺省自动)
const (
	PayModeAuto   int8 = 0 // 自动: 次数够优先扣次数, 否则余额
	PayModeWallet int8 = 2 // 指定余额支付
	PayModeTimes  int8 = 3 // 指定次数支付
)

// CreateConsumeOrder 消费下单(扫码取水)
// 校验设备在线 -> 服务端解析定价 -> 按支付方式预冻结(防透支/防超扣) -> 创建订单(待出水) -> 下发出水指令
// 金额/次数均由服务端解析, 客户端不可指定; 后续任何一步失败都会解冻
// payMode: 0自动(次数优先) 2余额 3次数
func (s *Service) CreateConsumeOrder(ctx context.Context, memberID, deviceID, productID uint64, payMode int8) (*domain.Order, error) {
	if s.devProv == nil || s.priceRes == nil {
		return nil, errcode.ErrInternal
	}
	storeID, online, err := s.devProv.GetForOrder(ctx, deviceID)
	if err != nil {
		return nil, err
	}
	if !online {
		return nil, errcode.ErrDeviceOffline
	}
	// 服务端定价: 门店覆盖价优先, 其次平台标准价; 次数消耗取商品配置
	amount, waterType, volume, timesCost, err := s.priceRes.ResolveForStore(ctx, storeID, productID)
	if err != nil {
		return nil, err
	}
	// 决策支付方式: 自动模式下次数够则优先次数(赠送资源通常有有效期, 先消耗)
	useTimes := false
	if s.wallet != nil {
		switch payMode {
		case PayModeTimes:
			useTimes = true
		case PayModeWallet:
			useTimes = false
		default: // auto
			avail, err := s.wallet.TimesAvailable(ctx, memberID)
			if err != nil {
				return nil, err
			}
			useTimes = avail >= timesCost
		}
	}
	// 预冻结: 对应账户额度不足直接拒绝, 避免先出水后扣款失败造成资损
	if s.wallet != nil {
		if useTimes {
			if err := s.wallet.FreezeTimesForOrder(ctx, memberID, timesCost); err != nil {
				return nil, err
			}
		} else {
			if err := s.wallet.FreezeForOrder(ctx, memberID, amount); err != nil {
				return nil, err
			}
		}
	}
	o := &domain.Order{
		OrderNo:   idgen.OrderNo("CM"),
		Type:      domain.TypeConsume,
		MemberID:  memberID,
		DeviceID:  &deviceID,
		StoreID:   &storeID,
		ProductID: &productID,
		Status:    domain.StatusPendingDispense,
	}
	if useTimes {
		// 次数单: 金额为0(不经资金), 消耗记录于 times_cost
		pt := domain.PayTimes
		o.PayType = &pt
		o.Amount = 0
		o.PayAmount = 0
		o.TimesCost = timesCost
	} else {
		pt := domain.PayWallet
		o.PayType = &pt
		o.Amount = amount
		o.PayAmount = amount
	}
	if err := s.repo.Create(ctx, o); err != nil {
		s.unfreezeOrder(ctx, o)
		return nil, err
	}
	// 下发出水指令(失败则回滚订单状态, markDispenseFailed 内会解冻)
	if s.cmdSender != nil {
		if err := s.cmdSender.SendDispenseCmd(ctx, deviceID, o.OrderNo, waterTypeName(waterType), volume); err != nil {
			_ = s.markDispenseFailed(ctx, o, "cmd send failed: "+err.Error())
			return nil, errcode.ErrIotCmdTimeout
		}
	}
	// 进入出水中
	from := o.Status
	_ = o.Transit(domain.StatusDispensing, "dispense_cmd_sent")
	_ = s.repo.UpdateStatus(ctx, o, from, &domain.OrderLog{
		OrderID: o.ID, FromStatus: from, ToStatus: o.Status,
		Action: "dispense_cmd_sent", Operator: "system",
	})
	return o, nil
}

// OnDispenseCallback 设备出水回执 (由 iot HTTP 回调调用)
// success=true -> 已完成 -> 发消费完成事件 -> wallet 扣款
// success=false -> 出水失败
func (s *Service) OnDispenseCallback(ctx context.Context, orderNo string, success bool, msg string) error {
	o, err := s.repo.FindByNo(ctx, orderNo)
	if err != nil {
		return err
	}
	if o == nil || o.Type != domain.TypeConsume {
		return errcode.ErrOrderNotFound
	}
	// 幂等: 已完成/已退款直接返回
	if o.Status == domain.StatusCompleted || o.Status == domain.StatusRefunded {
		return nil
	}
	from := o.Status
	if success {
		if err := o.Transit(domain.StatusCompleted, "dispense_success"); err != nil {
			return err
		}
		if err := s.repo.UpdateStatus(ctx, o, from, &domain.OrderLog{
			OrderID: o.ID, FromStatus: from, ToStatus: o.Status,
			Action: "dispense_success", Operator: "device", Remark: msg,
		}); err != nil {
			return err
		}
		// 发消费完成事件 -> wallet 扣款(金额单扣金额, 次数单扣次数)
		s.bus.Publish(ctx, eventbus.ConsumeCompletedEvent{
			OrderNo: o.OrderNo, MemberID: o.MemberID,
			DeviceID: deref(o.DeviceID), StoreID: deref(o.StoreID),
			Amount: o.PayAmount, PayType: int8(derefPayType(o.PayType)), Times: o.TimesCost,
		})
		return nil
	}
	return s.markDispenseFailed(ctx, o, msg)
}

// markDispenseFailed 出水失败处理: 流转状态机到出水失败并解冻下单时占用的额度。
// 状态机拒绝则视为幂等命中, 不再重复解冻。
func (s *Service) markDispenseFailed(ctx context.Context, o *domain.Order, msg string) error {
	from := o.Status
	if err := o.Transit(domain.StatusDispenseFailed, "dispense_failed"); err != nil {
		return err // 状态机拒绝(幂等保护), 不会重复解冻
	}
	if err := s.repo.UpdateStatus(ctx, o, from, &domain.OrderLog{
		OrderID: o.ID, FromStatus: from, ToStatus: o.Status,
		Action: "dispense_failed", Operator: "device", Remark: msg,
	}); err != nil {
		return err
	}
	// 出水失败, 解冻下单时占用的额度(金额或次数)
	s.unfreezeOrder(ctx, o)
	return nil
}

// unfreezeOrder 按订单支付方式解冻对应账户(金额或次数), 失败只记日志(进入对账兜底)
func (s *Service) unfreezeOrder(ctx context.Context, o *domain.Order) {
	if s.wallet == nil {
		return
	}
	var err error
	if o.IsTimesPay() {
		err = s.wallet.UnfreezeTimesForOrder(ctx, o.MemberID, o.TimesCost)
	} else {
		err = s.wallet.UnfreezeForOrder(ctx, o.MemberID, o.PayAmount)
	}
	if err != nil {
		logger.L().Error("unfreeze failed",
			zap.String("order", o.OrderNo), zap.Uint64("member", o.MemberID),
			zap.Int64("amount", o.PayAmount), zap.Int64("times", o.TimesCost), zap.Error(err),
		)
	}
}

// RequestRefund 用户申请退款: 创建退款单并关联原单, 消费订单状态保持不变
// 金额单: 0 < amount <= 实付 - 已退 (防超额/重复退款)
// 次数单: 整单退次数(amount 传 0 或忽略, 取原单 times_cost 全退)
func (s *Service) RequestRefund(ctx context.Context, memberID uint64, orderNo string, amount int64, reason string) (*domain.Order, error) {
	o, err := s.repo.FindByNo(ctx, orderNo)
	if err != nil {
		return nil, err
	}
	if o == nil || o.MemberID != memberID {
		return nil, errcode.ErrOrderNotFound
	}
	if !o.CanRefund() {
		return nil, errcode.ErrOrderRefundForbidden
	}
	refundOrder := &domain.Order{
		OrderNo:       idgen.OrderNo("RFD"),
		OriginOrderNo: o.OrderNo,
		Type:          domain.TypeRefund,
		MemberID:      memberID,
		DeviceID:      o.DeviceID,
		StoreID:       o.StoreID,
		Status:        domain.StatusRefundPending,
		Remark:        reason,
	}
	if o.IsTimesPay() {
		// 次数单: 整单退次数, 资金为0
		pt := domain.PayTimes
		refundOrder.PayType = &pt
		refundOrder.Amount = 0
		refundOrder.PayAmount = 0
		refundOrder.TimesCost = o.TimesCost
	} else {
		if amount <= 0 || amount > o.Refundable() {
			return nil, errcode.ErrRefundAmountInvalid
		}
		pt := domain.PayWallet
		refundOrder.PayType = &pt
		refundOrder.Amount = amount
		refundOrder.PayAmount = amount
	}
	if err := s.repo.Create(ctx, refundOrder); err != nil {
		return nil, err
	}
	return refundOrder, nil
}

// AuditRefund B端审核退款单: approve=true 进入退款中并调微信退款; false 驳回
func (s *Service) AuditRefund(ctx context.Context, refundOrderID uint64, approve bool, operator string) error {
	o, err := s.repo.FindByID(ctx, refundOrderID)
	if err != nil {
		return err
	}
	if o == nil || o.Type != domain.TypeRefund {
		return errcode.ErrOrderNotFound
	}
	from := o.Status
	if approve {
		if err := o.Transit(domain.StatusRefundApproved, "audit_approve"); err != nil {
			return err
		}
		if err := s.repo.UpdateStatus(ctx, o, from, &domain.OrderLog{
			OrderID: o.ID, FromStatus: from, ToStatus: o.Status,
			Action: "audit_approve", Operator: operator,
		}); err != nil {
			return err
		}
		// 进入退款中
		from = o.Status
		_ = o.Transit(domain.StatusRefunding, "refund_start")
		_ = s.repo.UpdateStatus(ctx, o, from, &domain.OrderLog{
			OrderID: o.ID, FromStatus: from, ToStatus: o.Status,
			Action: "refund_start", Operator: operator,
		})
		// 次数单无资金往来, 跳过微信退款直接完成; 金额单调 payment 微信退款
		if o.IsTimesPay() {
			return s.MarkRefundDone(ctx, o.OrderNo)
		}
		if s.refunder != nil {
			if err := s.refunder.Refund(ctx, o.OrderNo, o.PayAmount); err != nil {
				return err
			}
		}
		return nil
	}
	if err := o.Transit(domain.StatusRefundRejected, "audit_reject"); err != nil {
		return err
	}
	return s.repo.UpdateStatus(ctx, o, from, &domain.OrderLog{
		OrderID: o.ID, FromStatus: from, ToStatus: o.Status,
		Action: "audit_reject", Operator: operator,
	})
}

// MarkRefundDone 退款回调成功 (由 payment 退款回调调用)
// 退款单 -> 已退款; 回写原消费单已退金额(全额退完则原单 -> 已退款); 发钱包回补事件
func (s *Service) MarkRefundDone(ctx context.Context, refundOrderNo string) error {
	o, err := s.repo.FindByNo(ctx, refundOrderNo)
	if err != nil {
		return err
	}
	if o == nil || o.Type != domain.TypeRefund {
		return errcode.ErrOrderNotFound
	}
	if o.Status == domain.StatusRefundDone {
		return nil // 幂等
	}
	from := o.Status
	if err := o.Transit(domain.StatusRefundDone, "refund_callback"); err != nil {
		return err
	}
	if err := s.repo.UpdateStatus(ctx, o, from, &domain.OrderLog{
		OrderID: o.ID, FromStatus: from, ToStatus: o.Status,
		Action: "refund_callback", Operator: "wx_callback",
	}); err != nil {
		return err
	}
	// 回写原消费单(部分退只累加, 全额退流转已退款)
	s.applyRefundToOrigin(ctx, o)
	// 发钱包回补事件(金额单退金额, 次数单退次数)
	s.bus.Publish(ctx, eventbus.OrderRefundedEvent{
		OrderNo: o.OrderNo, MemberID: o.MemberID, Amount: o.PayAmount,
		PayType: int8(derefPayType(o.PayType)), Times: o.TimesCost,
	})
	return nil
}

// applyRefundToOrigin 退款完成回写原消费单: 原子累加已退金额, 全额退完则流转已退款
func (s *Service) applyRefundToOrigin(ctx context.Context, refundOrder *domain.Order) {
	if refundOrder.OriginOrderNo == "" {
		return
	}
	if err := s.repo.AddRefundAmount(ctx, refundOrder.OriginOrderNo, refundOrder.PayAmount); err != nil {
		logger.L().Error("accumulate origin refund_amount failed",
			zap.String("origin", refundOrder.OriginOrderNo), zap.Error(err))
		return
	}
	origin, err := s.repo.FindByNo(ctx, refundOrder.OriginOrderNo)
	if err != nil || origin == nil {
		logger.L().Warn("refund origin order not found",
			zap.String("origin", refundOrder.OriginOrderNo), zap.Error(err))
		return
	}
	// 仍有可退余额(部分退)或状态机不允许, 仅累加金额
	if origin.Refundable() > 0 || !origin.CanTransit(domain.StatusRefunded) {
		return
	}
	from := origin.Status
	if err := origin.Transit(domain.StatusRefunded, "refund_full"); err != nil {
		return
	}
	if err := s.repo.UpdateStatus(ctx, origin, from, &domain.OrderLog{
		OrderID: origin.ID, FromStatus: from, ToStatus: origin.Status,
		Action: "refund_full", Operator: "wx_callback", Remark: "全额退款完成",
	}); err != nil {
		logger.L().Error("mark origin refunded failed",
			zap.String("origin", origin.OrderNo), zap.Error(err))
	}
}

// FindByNo 供 payment 模块查询订单校验金额
func (s *Service) FindByNo(ctx context.Context, no string) (*domain.Order, error) {
	return s.repo.FindByNo(ctx, no)
}

// ListByMember 小程序订单列表
func (s *Service) ListByMember(ctx context.Context, memberID uint64, page, size int) (int64, []domain.Order, error) {
	return s.repo.ListByMember(ctx, memberID, page, size)
}

// List 统一过滤列表(mp/B端共用)
func (s *Service) List(ctx context.Context, f repo.ListFilter, page, size int) (int64, []domain.Order, error) {
	return s.repo.List(ctx, f, page, size)
}

// DetailByNo 按订单号查详情(mp 端详情页, 校验归属)
func (s *Service) DetailByNo(ctx context.Context, orderNo string, memberID *uint64) (*domain.Order, error) {
	o, err := s.repo.FindByNo(ctx, orderNo)
	if err != nil {
		return nil, err
	}
	if o == nil {
		return nil, errcode.ErrOrderNotFound
	}
	if memberID != nil && o.MemberID != *memberID {
		return nil, errcode.ErrOrderNotFound // 防越权: 不暴露存在性
	}
	return o, nil
}

// DetailByID B端按 ID 查详情
func (s *Service) DetailByID(ctx context.Context, id uint64) (*domain.Order, error) {
	o, err := s.repo.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if o == nil {
		return nil, errcode.ErrOrderNotFound
	}
	return o, nil
}

// ListByStore B端订单列表
func (s *Service) ListByStore(ctx context.Context, storeID *uint64, page, size int) (int64, []domain.Order, error) {
	return s.repo.ListByStore(ctx, storeID, page, size)
}

// CloseExpiredRecharge 关闭超时未支付充值订单 (定时任务调用)
// 分批查 + 批量关闭, 单批 500 条, 利用 status 乐观条件避免误关
func (s *Service) CloseExpiredRecharge(ctx context.Context, before time.Time) error {
	const batch = 500
	for {
		list, err := s.repo.ListExpiredPending(ctx, before, batch)
		if err != nil {
			return err
		}
		if len(list) == 0 {
			return nil
		}
		ids := make([]uint64, 0, len(list))
		for _, o := range list {
			ids = append(ids, o.ID)
		}
		n, err := s.repo.BatchClose(ctx, ids, "scheduler")
		if err != nil {
			return err
		}
		logger.L().Info("close expired recharge orders",
			zap.Int("scanned", len(list)), zap.Int64("closed", n),
			zap.Time("before", before),
		)
		// 本批无关闭或不足一批, 说明已处理完
		if n == 0 || len(list) < batch {
			return nil
		}
	}
}

// SumByStatus 暴露给 statistics 模块按状态聚合(避免跨模块 import repo)
func (s *Service) SumByStatus(ctx context.Context, storeID *uint64, typ domain.OrderType, from, to time.Time) ([]repo.StatusAgg, error) {
	return s.repo.SumByStatus(ctx, storeID, typ, from, to)
}

// DailyAgg 暴露给 statistics 模块按天聚合(趋势图)
func (s *Service) DailyAgg(ctx context.Context, storeID *uint64, typ domain.OrderType, from, to time.Time) ([]repo.DailyAgg, error) {
	return s.repo.DailyAgg(ctx, storeID, typ, from, to)
}

// TopStores 暴露给 statistics 模块的门店排行聚合(按消费订单数降序)
func (s *Service) TopStores(ctx context.Context, storeID *uint64, typ domain.OrderType, from, to time.Time, limit int) ([]repo.TopStoreAgg, error) {
	return s.repo.TopStores(ctx, storeID, typ, from, to, limit)
}

// TopDevices 暴露给 statistics 模块的设备排行聚合(按消费订单数降序)
func (s *Service) TopDevices(ctx context.Context, storeID *uint64, typ domain.OrderType, from, to time.Time, limit int) ([]repo.TopDeviceAgg, error) {
	return s.repo.TopDevices(ctx, storeID, typ, from, to, limit)
}

func deref(p *uint64) uint64 {
	if p == nil {
		return 0
	}
	return *p
}

func derefPayType(p *domain.PayType) domain.PayType {
	if p == nil {
		return domain.PayWallet
	}
	return *p
}

// waterTypeName 出水类型映射为设备指令字(与设备端协议约定一致)
func waterTypeName(t int8) string {
	switch t {
	case 1:
		return "hot"
	case 2:
		return "warm"
	case 3:
		return "cold"
	}
	return "unknown"
}
