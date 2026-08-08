package domain

import (
	"fmt"
	"time"

	"hydrogen-drink/water-server/internal/pkg/errcode"
)

// OrderType 订单类型
type OrderType int8

const (
	TypeRecharge OrderType = 1
	TypeConsume  OrderType = 2
	TypeRefund   OrderType = 3
)

// OrderStatus 订单状态
type OrderStatus int8

const (
	// 充值订单
	StatusPendingPay OrderStatus = 1 // 待支付
	StatusPaid       OrderStatus = 2 // 已支付
	StatusClosed     OrderStatus = 3 // 已关闭(超时)
	// 消费订单
	StatusPendingDispense OrderStatus = 11 // 待出水
	StatusDispensing      OrderStatus = 12 // 出水中
	StatusCompleted       OrderStatus = 13 // 已完成
	StatusDispenseFailed  OrderStatus = 14 // 出水失败
	StatusRefunded        OrderStatus = 15 // 已退款
	// 退款单
	StatusRefundPending  OrderStatus = 21 // 待审核
	StatusRefundApproved OrderStatus = 22 // 审核通过
	StatusRefunding      OrderStatus = 23 // 退款中
	StatusRefundDone     OrderStatus = 24 // 已退款
	StatusRefundRejected OrderStatus = 25 // 已驳回
)

// PayType 支付方式
type PayType int8

const (
	PayWx     PayType = 1
	PayWallet PayType = 2
)

// Order 订单聚合根
type Order struct {
	ID            uint64
	OrderNo       string
	OriginOrderNo string // 退款单关联的原消费单号(仅退款单有值)
	Type          OrderType
	MemberID      uint64
	DeviceID      *uint64
	StoreID       *uint64
	ProductID     *uint64
	Amount        int64 // 应付(分)
	PayAmount     int64 // 实付(分)
	Status        OrderStatus
	PayType       *PayType
	PayTime       *time.Time
	RefundAmount  int64 // 已退累计(分)
	Remark        string
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

// OrderLog 状态机流转日志
type OrderLog struct {
	ID         uint64
	OrderID    uint64
	FromStatus OrderStatus
	ToStatus   OrderStatus
	Action     string
	Operator   string
	Remark     string
	CreatedAt  time.Time
}

// === 状态机定义 ===
// transitions 定义每种 type 的合法状态流转
var transitions = map[OrderType]map[OrderStatus][]OrderStatus{
	TypeRecharge: {
		StatusPendingPay: {StatusPaid, StatusClosed},
		StatusPaid:       {}, // 终态
		StatusClosed:     {}, // 终态
	},
	TypeConsume: {
		StatusPendingDispense: {StatusDispensing, StatusDispenseFailed},
		StatusDispensing:      {StatusCompleted, StatusDispenseFailed},
		StatusCompleted:       {StatusRefunded},
		StatusDispenseFailed:  {StatusRefunded},
		StatusRefunded:        {}, // 终态
	},
	TypeRefund: {
		StatusRefundPending:  {StatusRefundApproved, StatusRefundRejected},
		StatusRefundApproved: {StatusRefunding},
		StatusRefunding:      {StatusRefundDone},
		StatusRefundDone:     {}, // 终态
		StatusRefundRejected: {}, // 终态
	},
}

// CanTransit 判断状态是否可以流转
func (o *Order) CanTransit(to OrderStatus) bool {
	allowed, ok := transitions[o.Type]
	if !ok {
		return false
	}
	targets, ok := allowed[o.Status]
	if !ok {
		return false
	}
	for _, t := range targets {
		if t == to {
			return true
		}
	}
	return false
}

// Transit 执行状态流转, 非法则返回错误
func (o *Order) Transit(to OrderStatus, action string) error {
	if !o.CanTransit(to) {
		return fmt.Errorf("%w: %d->%d", errcode.ErrOrderStatusInvalid, o.Status, to)
	}
	o.Status = to
	o.UpdatedAt = time.Now()
	return nil
}

// CanRefund 消费订单是否可退款(须仍有可退余额)
func (o *Order) CanRefund() bool {
	if o.Type != TypeConsume {
		return false
	}
	if o.Status != StatusCompleted && o.Status != StatusDispenseFailed {
		return false
	}
	return o.Refundable() > 0
}

// Refundable 剩余可退金额(分)
func (o *Order) Refundable() int64 {
	return o.PayAmount - o.RefundAmount
}
