package repo

import (
	"context"
	"errors"
	"time"

	"hydrogen-drink/water-server/internal/module/wallet/domain"

	"gorm.io/gorm"
)

type WalletModel struct {
	ID          uint64 `gorm:"primaryKey"`
	MemberID    uint64 `gorm:"uniqueIndex"`
	Balance     int64  `gorm:"not null;default:0"`
	GiftBalance int64  `gorm:"not null;default:0"`
	Frozen      int64  `gorm:"not null;default:0"`
	Version     int    `gorm:"not null;default:0"`
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

func (WalletModel) TableName() string { return "wallet" }

type WalletLogModel struct {
	ID           uint64    `gorm:"primaryKey"`
	MemberID     uint64    `gorm:"index:idx_member_time,priority:1"`
	WalletID     uint64    `gorm:"index"`
	BizType      int8      `gorm:"not null"`
	ChangeType   int8      `gorm:"not null"`
	Amount       int64     `gorm:"not null"`
	BalanceAfter int64     `gorm:"not null"`
	BizNo        string    `gorm:"size:64;uniqueIndex:uk_biz,priority:1"`
	Remark       string    `gorm:"size:255"`
	CreatedAt    time.Time `gorm:"index:idx_member_time,priority:2"`
}

func (WalletLogModel) TableName() string { return "wallet_log" }

// ErrInsufficientBalance 可用余额不足(可用 = 充值 + 赠送 - 已冻结)
var ErrInsufficientBalance = errors.New("balance insufficient")

type WalletRepo struct {
	db *gorm.DB
}

func NewWalletRepo(db *gorm.DB) *WalletRepo { return &WalletRepo{db: db} }

func (r *WalletRepo) FindByMember(ctx context.Context, memberID uint64) (*domain.Wallet, error) {
	var m WalletModel
	err := r.db.WithContext(ctx).Where("member_id = ?", memberID).First(&m).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &domain.Wallet{
		ID: m.ID, MemberID: m.MemberID, Balance: m.Balance, GiftBalance: m.GiftBalance,
		Frozen: m.Frozen, Version: m.Version, CreatedAt: m.CreatedAt, UpdatedAt: m.UpdatedAt,
	}, nil
}

func (r *WalletRepo) Create(ctx context.Context, w *domain.Wallet) error {
	m := WalletModel{
		MemberID: w.MemberID, Balance: w.Balance, GiftBalance: w.GiftBalance,
		Frozen: w.Frozen, Version: w.Version,
	}
	if err := r.db.WithContext(ctx).Create(&m).Error; err != nil {
		return err
	}
	w.ID = m.ID
	w.CreatedAt = m.CreatedAt
	w.UpdatedAt = m.UpdatedAt
	return nil
}

// AddBalance 乐观锁扣减/增加充值余额
// delta 为负表示扣减, 返回更新后的钱包
func (r *WalletRepo) AddBalance(ctx context.Context, memberID uint64, delta int64) (*domain.Wallet, error) {
	for i := 0; i < 3; i++ {
		var w WalletModel
		if err := r.db.WithContext(ctx).Where("member_id = ?", memberID).First(&w).Error; err != nil {
			return nil, err
		}
		if delta < 0 && w.Balance+delta < 0 {
			return nil, ErrInsufficientBalance
		}
		res := r.db.WithContext(ctx).Model(&WalletModel{}).
			Where("id = ? AND version = ?", w.ID, w.Version).
			Updates(map[string]any{
				"balance": w.Balance + delta,
				"version": w.Version + 1,
			})
		if res.Error != nil {
			return nil, res.Error
		}
		if res.RowsAffected == 1 {
			return &domain.Wallet{
				ID: w.ID, MemberID: w.MemberID, Balance: w.Balance + delta,
				GiftBalance: w.GiftBalance, Frozen: w.Frozen, Version: w.Version + 1,
				CreatedAt: w.CreatedAt, UpdatedAt: time.Now(),
			}, nil
		}
		// 版本冲突, 重试
	}
	return nil, errors.New("version conflict after retry")
}

// Freeze 消费下单预冻结: 校验可用余额后占用额度(只增 frozen, 不动余额)
// 可用 = balance + gift_balance - frozen
func (r *WalletRepo) Freeze(ctx context.Context, memberID uint64, amount int64) (*domain.Wallet, error) {
	for i := 0; i < 3; i++ {
		var w WalletModel
		if err := r.db.WithContext(ctx).Where("member_id = ?", memberID).First(&w).Error; err != nil {
			return nil, err
		}
		if w.Balance+w.GiftBalance-w.Frozen < amount {
			return nil, ErrInsufficientBalance
		}
		res := r.db.WithContext(ctx).Model(&WalletModel{}).
			Where("id = ? AND version = ?", w.ID, w.Version).
			Updates(map[string]any{
				"frozen":  w.Frozen + amount,
				"version": w.Version + 1,
			})
		if res.Error != nil {
			return nil, res.Error
		}
		if res.RowsAffected == 1 {
			return &domain.Wallet{
				ID: w.ID, MemberID: w.MemberID, Balance: w.Balance, GiftBalance: w.GiftBalance,
				Frozen: w.Frozen + amount, Version: w.Version + 1, CreatedAt: w.CreatedAt, UpdatedAt: time.Now(),
			}, nil
		}
		// 版本冲突, 重试
	}
	return nil, errors.New("version conflict after retry")
}

// Unfreeze 出水失败解冻: 释放占用额度
func (r *WalletRepo) Unfreeze(ctx context.Context, memberID uint64, amount int64) error {
	for i := 0; i < 3; i++ {
		var w WalletModel
		if err := r.db.WithContext(ctx).Where("member_id = ?", memberID).First(&w).Error; err != nil {
			return err
		}
		if w.Frozen < amount {
			return errors.New("frozen insufficient")
		}
		res := r.db.WithContext(ctx).Model(&WalletModel{}).
			Where("id = ? AND version = ?", w.ID, w.Version).
			Updates(map[string]any{
				"frozen":  w.Frozen - amount,
				"version": w.Version + 1,
			})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 1 {
			return nil
		}
	}
	return errors.New("version conflict after retry")
}

// DeductFrozen 出水完成实扣: frozen 转出, 按先赠送后充值扣余额
// 下单时已冻结, 此处资金必然充足
func (r *WalletRepo) DeductFrozen(ctx context.Context, memberID uint64, amount int64) (*domain.Wallet, error) {
	for i := 0; i < 3; i++ {
		var w WalletModel
		if err := r.db.WithContext(ctx).Where("member_id = ?", memberID).First(&w).Error; err != nil {
			return nil, err
		}
		if w.Frozen < amount {
			return nil, errors.New("frozen insufficient")
		}
		// 先扣赠送
		fromGift := w.GiftBalance
		if fromGift > amount {
			fromGift = amount
		}
		fromBalance := amount - fromGift
		if w.Balance < fromBalance {
			return nil, ErrInsufficientBalance
		}
		newGift := w.GiftBalance - fromGift
		newBalance := w.Balance - fromBalance
		res := r.db.WithContext(ctx).Model(&WalletModel{}).
			Where("id = ? AND version = ?", w.ID, w.Version).
			Updates(map[string]any{
				"balance":      newBalance,
				"gift_balance": newGift,
				"frozen":       w.Frozen - amount,
				"version":      w.Version + 1,
			})
		if res.Error != nil {
			return nil, res.Error
		}
		if res.RowsAffected == 1 {
			return &domain.Wallet{
				ID: w.ID, MemberID: w.MemberID, Balance: newBalance, GiftBalance: newGift,
				Frozen: w.Frozen - amount, Version: w.Version + 1, CreatedAt: w.CreatedAt, UpdatedAt: time.Now(),
			}, nil
		}
	}
	return nil, errors.New("version conflict after retry")
}

// AddGift 增加赠送余额(充值套餐赠送)
func (r *WalletRepo) AddGift(ctx context.Context, memberID uint64, delta int64) (*domain.Wallet, error) {
	for i := 0; i < 3; i++ {
		var w WalletModel
		if err := r.db.WithContext(ctx).Where("member_id = ?", memberID).First(&w).Error; err != nil {
			return nil, err
		}
		res := r.db.WithContext(ctx).Model(&WalletModel{}).
			Where("id = ? AND version = ?", w.ID, w.Version).
			Updates(map[string]any{
				"gift_balance": w.GiftBalance + delta,
				"version":      w.Version + 1,
			})
		if res.Error != nil {
			return nil, res.Error
		}
		if res.RowsAffected == 1 {
			return &domain.Wallet{
				ID: w.ID, MemberID: w.MemberID, Balance: w.Balance,
				GiftBalance: w.GiftBalance + delta, Frozen: w.Frozen, Version: w.Version + 1,
				CreatedAt: w.CreatedAt, UpdatedAt: time.Now(),
			}, nil
		}
	}
	return nil, errors.New("version conflict after retry")
}

// InsertLog 写流水, 利用 biz_no 唯一索引保证幂等
func (r *WalletRepo) InsertLog(ctx context.Context, l *domain.WalletLog) error {
	m := WalletLogModel{
		MemberID: l.MemberID, WalletID: l.WalletID, BizType: int8(l.BizType),
		ChangeType: int8(l.ChangeType), Amount: l.Amount, BalanceAfter: l.BalanceAfter,
		BizNo: l.BizNo, Remark: l.Remark, CreatedAt: l.CreatedAt,
	}
	if err := r.db.WithContext(ctx).Create(&m).Error; err != nil {
		return err
	}
	l.ID = m.ID
	return nil
}

func (r *WalletRepo) ListLogs(ctx context.Context, memberID uint64, page, size int) (int64, []domain.WalletLog, error) {
	var total int64
	if err := r.db.WithContext(ctx).Model(&WalletLogModel{}).Where("member_id = ?", memberID).Count(&total).Error; err != nil {
		return 0, nil, err
	}
	var ms []WalletLogModel
	if err := r.db.WithContext(ctx).Where("member_id = ?", memberID).
		Order("id DESC").Offset((page - 1) * size).Limit(size).Find(&ms).Error; err != nil {
		return 0, nil, err
	}
	logs := make([]domain.WalletLog, 0, len(ms))
	for _, m := range ms {
		logs = append(logs, domain.WalletLog{
			ID: m.ID, MemberID: m.MemberID, WalletID: m.WalletID,
			BizType: domain.BizType(m.BizType), ChangeType: domain.ChangeType(m.ChangeType),
			Amount: m.Amount, BalanceAfter: m.BalanceAfter, BizNo: m.BizNo,
			Remark: m.Remark, CreatedAt: m.CreatedAt,
		})
	}
	return total, logs, nil
}
