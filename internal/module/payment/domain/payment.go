// Package domain 定义支付领域的实体、支付状态与渠道常量。
package domain

import "time"

// PaymentStatus 支付状态
type PaymentStatus int8

// 支付状态枚举。
const (
	PayStatusPending PaymentStatus = 0 // 待支付
	PayStatusSuccess PaymentStatus = 1 // 支付成功
	PayStatusFailed  PaymentStatus = 2 // 支付失败
	PayStatusRefund  PaymentStatus = 3 // 已退款
)

// 支付渠道枚举。
const (
	ChannelWx = 1 // 微信支付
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
