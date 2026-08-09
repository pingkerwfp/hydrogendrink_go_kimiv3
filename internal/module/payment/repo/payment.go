// Package repo 实现支付记录的持久化(GORM), 提供创建、查询及状态流转。
package repo

import (
	"context"
	"errors"
	"time"

	"hydrogen-drink/water-server/internal/module/payment/domain"

	"gorm.io/gorm"
)

// PaymentModel 支付记录表 payment 的 ORM 模型。
type PaymentModel struct {
	ID          uint64 `gorm:"primaryKey"`
	PaymentNo   string `gorm:"size:32;uniqueIndex"`
	OrderNo     string `gorm:"index"`
	Channel     int8   `gorm:"not null"`
	ChannelNo   string `gorm:"size:64"`
	Amount      int64  `gorm:"not null"`
	Status      int8   `gorm:"not null;index"`
	CallbackRaw string `gorm:"type:text"`
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// TableName 指定支付记录表名。
func (PaymentModel) TableName() string { return "payment" }

// PaymentRepo 支付记录持久化仓储, 封装 GORM 操作。
type PaymentRepo struct {
	db *gorm.DB
}

// NewPaymentRepo 构造支付记录仓储。
func NewPaymentRepo(db *gorm.DB) *PaymentRepo { return &PaymentRepo{db: db} }

// Create 新建支付记录, 回写主键与时间戳。
func (r *PaymentRepo) Create(ctx context.Context, p *domain.Payment) error {
	m := PaymentModel{
		PaymentNo: p.PaymentNo, OrderNo: p.OrderNo, Channel: p.Channel,
		ChannelNo: p.ChannelNo, Amount: p.Amount, Status: int8(p.Status),
		CallbackRaw: p.CallbackRaw,
	}
	if err := r.db.WithContext(ctx).Create(&m).Error; err != nil {
		return err
	}
	p.ID = m.ID
	p.CreatedAt = m.CreatedAt
	p.UpdatedAt = m.UpdatedAt
	return nil
}

// FindByOrderNo 按订单号查询支付记录, 未找到返回 (nil, nil)。
func (r *PaymentRepo) FindByOrderNo(ctx context.Context, orderNo string) (*domain.Payment, error) {
	var m PaymentModel
	err := r.db.WithContext(ctx).Where("order_no = ?", orderNo).First(&m).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &domain.Payment{
		ID: m.ID, PaymentNo: m.PaymentNo, OrderNo: m.OrderNo, Channel: m.Channel,
		ChannelNo: m.ChannelNo, Amount: m.Amount, Status: domain.PaymentStatus(m.Status),
		CallbackRaw: m.CallbackRaw, CreatedAt: m.CreatedAt, UpdatedAt: m.UpdatedAt,
	}, nil
}

// MarkSuccess 幂等标记支付成功
func (r *PaymentRepo) MarkSuccess(ctx context.Context, paymentNo string, channelNo string, raw string) error {
	res := r.db.WithContext(ctx).Model(&PaymentModel{}).
		Where("payment_no = ? AND status = ?", paymentNo, int8(domain.PayStatusPending)).
		Updates(map[string]any{
			"status":       int8(domain.PayStatusSuccess),
			"channel_no":   channelNo,
			"callback_raw": raw,
			"updated_at":   time.Now(),
		})
	if res.Error != nil {
		return res.Error
	}
	return nil
}

// MarkRefunded 按订单号将支付记录标记为已退款。
func (r *PaymentRepo) MarkRefunded(ctx context.Context, orderNo string) error {
	return r.db.WithContext(ctx).Model(&PaymentModel{}).
		Where("order_no = ?", orderNo).
		Update("status", int8(domain.PayStatusRefund)).Error
}
