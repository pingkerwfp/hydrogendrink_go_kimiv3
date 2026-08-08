package repo

import (
	"context"
	"errors"
	"time"

	"hydrogen-drink/water-server/internal/module/payment/domain"
	"gorm.io/gorm"
)

type PaymentModel struct {
	ID          uint64    `gorm:"primaryKey"`
	PaymentNo   string    `gorm:"size:32;uniqueIndex"`
	OrderNo     string    `gorm:"index"`
	Channel     int8      `gorm:"not null"`
	ChannelNo   string    `gorm:"size:64"`
	Amount      int64     `gorm:"not null"`
	Status      int8      `gorm:"not null;index"`
	CallbackRaw string    `gorm:"type:text"`
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

func (PaymentModel) TableName() string { return "payment" }

type PaymentRepo struct {
	db *gorm.DB
}

func NewPaymentRepo(db *gorm.DB) *PaymentRepo { return &PaymentRepo{db: db} }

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
			"status":        int8(domain.PayStatusSuccess),
			"channel_no":    channelNo,
			"callback_raw":  raw,
			"updated_at":    time.Now(),
		})
	if res.Error != nil {
		return res.Error
	}
	return nil
}

func (r *PaymentRepo) MarkRefunded(ctx context.Context, orderNo string) error {
	return r.db.WithContext(ctx).Model(&PaymentModel{}).
		Where("order_no = ?", orderNo).
		Update("status", int8(domain.PayStatusRefund)).Error
}
