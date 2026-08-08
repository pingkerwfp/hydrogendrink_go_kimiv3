package domain

import "time"

// PaymentStatus 支付状态
type PaymentStatus int8

const (
	PayStatusPending PaymentStatus = 0
	PayStatusSuccess PaymentStatus = 1
	PayStatusFailed  PaymentStatus = 2
	PayStatusRefund  PaymentStatus = 3 // 已退款
)

const (
	ChannelWx = 1
)

// Payment 支付记录
type Payment struct {
	ID          uint64
	PaymentNo   string
	OrderNo     string // 关联订单号
	Channel     int8
	ChannelNo   string // 微信交易号
	Amount      int64
	Status      PaymentStatus
	CallbackRaw string
	CreatedAt   time.Time
	UpdatedAt   time.Time
}
