// Package repo 实现钱包持久化(GORM 模型/领域互转 + 金额/次数账户的事务化操作)。
package repo

import (
	"context"
	"errors"
	"time"

	"hydrogen-drink/water-server/internal/module/wallet/domain"

	mysqldriver "github.com/go-sql-driver/mysql"
	"gorm.io/gorm"
)

// WalletModel 钱包持久化模型, 表名 wallet。
type WalletModel struct {
	ID          uint64 `gorm:"primaryKey"`
	MemberID    uint64 `gorm:"uniqueIndex"`
	Balance     int64  `gorm:"not null;default:0"`
	GiftBalance int64  `gorm:"not null;default:0"`
	Frozen      int64  `gorm:"not null;default:0"`
	Times       int64  `gorm:"not null;default:0"`
	GiftTimes   int64  `gorm:"not null;default:0"`
	FrozenTimes int64  `gorm:"not null;default:0"`
	Version     int    `gorm:"not null;default:0"`
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// TableName 指定钱包表名 wallet。
func (WalletModel) TableName() string { return "wallet" }

// WalletLogModel 钱包流水持久化模型, 表名 wallet_log。
type WalletLogModel struct {
	ID           uint64    `gorm:"primaryKey"`
	MemberID     uint64    `gorm:"index:idx_member_time,priority:1"`
	WalletID     uint64    `gorm:"index"`
	BizType      int8      `gorm:"not null"`
	ChangeType   int8      `gorm:"not null"`
	AccountType  int8      `gorm:"not null;default:1"` // 1金额 2次数
	Amount       int64     `gorm:"not null"`
	BalanceAfter int64     `gorm:"not null"`
	BizNo        string    `gorm:"size:64;uniqueIndex:uk_biz,priority:1"`
	Remark       string    `gorm:"size:255"`
	CreatedAt    time.Time `gorm:"index:idx_member_time,priority:2"`
}

// TableName 指定钱包流水表名 wallet_log。
func (WalletLogModel) TableName() string { return "wallet_log" }

// ErrInsufficientBalance 可用余额不足(可用 = 充值 + 赠送 - 已冻结)
var ErrInsufficientBalance = errors.New("balance insufficient")

// ErrDuplicateCredit 重复入账(流水 biz_no 唯一键命中), 调用方按幂等成功处理
var ErrDuplicateCredit = errors.New("duplicate wallet credit")

// errVersionConflict 乐观锁冲突(内部重试信号)
var errVersionConflict = errors.New("wallet version conflict")

// retryOnConflict 仅在乐观锁冲突时重试, 其余错误(幂等命中/记录不存在等)立即返回
func retryOnConflict(fn func() error) error {
	var err error
	for i := 0; i < 3; i++ {
		if err = fn(); !errors.Is(err, errVersionConflict) {
			return err
		}
	}
	return err
}

// isDuplicateKey 兼容 MySQL 1062 与 GORM TranslateError 统一错误(测试内存库)
func isDuplicateKey(err error) bool {
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return true
	}
	var me *mysqldriver.MySQLError
	return errors.As(err, &me) && me.Number == 1062
}

// WalletRepo 钱包仓储, 封装金额/次数账户的冻结/解冻/实扣/回补/调账及流水写入。
type WalletRepo struct {
	db *gorm.DB
}

// NewWalletRepo 构造钱包仓储。
func NewWalletRepo(db *gorm.DB) *WalletRepo { return &WalletRepo{db: db} }

// FindByMember 按会员 ID 查询钱包, 未找到返回 (nil, nil)。
func (r *WalletRepo) FindByMember(ctx context.Context, memberID uint64) (*domain.Wallet, error) {
	var m WalletModel
	err := r.db.WithContext(ctx).Where("member_id = ?", memberID).First(&m).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return walletFromModel(m), nil
}

// walletFromModel 模型转领域(所有返回路径统一, 避免漏字段)
func walletFromModel(m WalletModel) *domain.Wallet {
	return &domain.Wallet{
		ID: m.ID, MemberID: m.MemberID, Balance: m.Balance, GiftBalance: m.GiftBalance,
		Frozen: m.Frozen, Times: m.Times, GiftTimes: m.GiftTimes, FrozenTimes: m.FrozenTimes,
		Version: m.Version, CreatedAt: m.CreatedAt, UpdatedAt: m.UpdatedAt,
	}
}

// Create 新建钱包(注册会员时初始化), 写入后回填 ID 与时间戳。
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

// AddBalanceWithLog 余额回补(退款) + 流水, 单事务
// 幂等: 流水先插, biz_no 唯一键冲突 => 整体回滚返回 ErrDuplicateCredit, 资金零变更
func (r *WalletRepo) AddBalanceWithLog(ctx context.Context, memberID uint64, delta int64, log *domain.WalletLog) (*domain.Wallet, error) {
	var w WalletModel
	err := retryOnConflict(func() error {
		return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			if err := tx.Where("member_id = ?", memberID).First(&w).Error; err != nil {
				return err
			}
			if delta < 0 && w.Balance+delta < 0 {
				return ErrInsufficientBalance
			}
			after := w.Balance + delta + w.GiftBalance
			if err := tx.Create(&WalletLogModel{
				MemberID: memberID, WalletID: w.ID, BizType: int8(log.BizType),
				ChangeType: int8(log.ChangeType), AccountType: int8(domain.AccountMoney),
				Amount: abs64(delta), BalanceAfter: after,
				BizNo: log.BizNo, Remark: log.Remark, CreatedAt: time.Now(),
			}).Error; err != nil {
				if isDuplicateKey(err) {
					return ErrDuplicateCredit
				}
				return err
			}
			res := tx.Model(&WalletModel{}).
				Where("id = ? AND version = ?", w.ID, w.Version).
				Updates(map[string]any{
					"balance": w.Balance + delta,
					"version": w.Version + 1,
				})
			if res.Error != nil {
				return res.Error
			}
			if res.RowsAffected == 0 {
				return errVersionConflict
			}
			return nil
		})
	})
	if err != nil {
		return nil, err
	}
	return r.FindByMember(ctx, memberID)
}

func abs64(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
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

// DeductFrozenWithLog 出水完成实扣 + 流水, 单事务
// 先扣赠送再扣充值, 同步减冻结; 下单时已冻结, 此处资金必然充足
// 幂等: 流水先插, biz_no 唯一键冲突 => 整体回滚返回 ErrDuplicateCredit, 资金零变更
func (r *WalletRepo) DeductFrozenWithLog(ctx context.Context, memberID uint64, amount int64, log *domain.WalletLog) (*domain.Wallet, error) {
	var w WalletModel
	var newBalance, newGift int64
	err := retryOnConflict(func() error {
		return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			if err := tx.Where("member_id = ?", memberID).First(&w).Error; err != nil {
				return err
			}
			// 流水先插: 重复事件被 biz_no 唯一键拦截, 先于状态校验返回 ErrDuplicateCredit
			fromGift := w.GiftBalance
			if fromGift > amount {
				fromGift = amount
			}
			fromBalance := amount - fromGift
			newGift = w.GiftBalance - fromGift
			newBalance = w.Balance - fromBalance
			if err := tx.Create(&WalletLogModel{
				MemberID: memberID, WalletID: w.ID, BizType: int8(log.BizType),
				ChangeType: int8(log.ChangeType), AccountType: int8(domain.AccountMoney),
				Amount: amount, BalanceAfter: newBalance + newGift,
				BizNo: log.BizNo, Remark: log.Remark, CreatedAt: time.Now(),
			}).Error; err != nil {
				if isDuplicateKey(err) {
					return ErrDuplicateCredit
				}
				return err
			}
			// 状态校验失败会回滚(流水随事务撤销)
			if w.Frozen < amount {
				return errors.New("frozen insufficient")
			}
			if w.Balance < fromBalance {
				return ErrInsufficientBalance
			}
			res := tx.Model(&WalletModel{}).
				Where("id = ? AND version = ?", w.ID, w.Version).
				Updates(map[string]any{
					"balance":      newBalance,
					"gift_balance": newGift,
					"frozen":       w.Frozen - amount,
					"version":      w.Version + 1,
				})
			if res.Error != nil {
				return res.Error
			}
			if res.RowsAffected == 0 {
				return errVersionConflict
			}
			return nil
		})
	})
	if err != nil {
		return nil, err
	}
	return r.FindByMember(ctx, memberID)
}

// CreditRecharge 充值入账(单事务): 本金+赠送+流水一次提交, 杜绝"赠送到账本金没到账"
// 幂等: 先写流水, biz_no 唯一键冲突 => 整体回滚返回 ErrDuplicateCredit, 资金零变更;
// 乐观锁冲突 => 整体回滚重试(流水随事务回滚, 重试不会重复插入)
func (r *WalletRepo) CreditRecharge(ctx context.Context, memberID uint64, amount, gift int64, bizNo string) (*domain.Wallet, error) {
	var w WalletModel
	err := retryOnConflict(func() error {
		return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			if err := tx.Where("member_id = ?", memberID).First(&w).Error; err != nil {
				return err
			}
			now := time.Now()
			after := w.Balance + w.GiftBalance
			logs := make([]WalletLogModel, 0, 2)
			if gift > 0 {
				after += gift
				logs = append(logs, WalletLogModel{
					MemberID: memberID, WalletID: w.ID, BizType: int8(domain.BizGift),
					ChangeType: int8(domain.ChangeIn), Amount: gift, BalanceAfter: after,
					BizNo: bizNo + ":gift", Remark: "充值赠送", CreatedAt: now,
				})
			}
			after += amount
			logs = append(logs, WalletLogModel{
				MemberID: memberID, WalletID: w.ID, BizType: int8(domain.BizRecharge),
				ChangeType: int8(domain.ChangeIn), Amount: amount, BalanceAfter: after,
				BizNo: bizNo, Remark: "微信充值", CreatedAt: now,
			})
			if err := tx.Create(&logs).Error; err != nil {
				if isDuplicateKey(err) {
					return ErrDuplicateCredit
				}
				return err
			}
			res := tx.Model(&WalletModel{}).
				Where("id = ? AND version = ?", w.ID, w.Version).
				Updates(map[string]any{
					"balance":      w.Balance + amount,
					"gift_balance": w.GiftBalance + gift,
					"version":      w.Version + 1,
				})
			if res.Error != nil {
				return res.Error
			}
			if res.RowsAffected == 0 {
				return errVersionConflict
			}
			return nil
		})
	})
	if err != nil {
		return nil, err
	}
	return &domain.Wallet{
		ID: w.ID, MemberID: w.MemberID, Balance: w.Balance + amount,
		GiftBalance: w.GiftBalance + gift, Frozen: w.Frozen, Version: w.Version + 1,
		CreatedAt: w.CreatedAt, UpdatedAt: time.Now(),
	}, nil
}

// AdjustBalance B端手工调账(单事务): 余额变更+流水一次提交
// delta 正加负扣; 幂等: biz_no 唯一键冲突 => 整体回滚返回 ErrDuplicateCredit
func (r *WalletRepo) AdjustBalance(ctx context.Context, memberID uint64, delta int64, bizNo, remark string) (*domain.Wallet, error) {
	var w WalletModel
	err := retryOnConflict(func() error {
		return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			if err := tx.Where("member_id = ?", memberID).First(&w).Error; err != nil {
				return err
			}
			if delta < 0 && w.Balance+delta < 0 {
				return ErrInsufficientBalance
			}
			changeType := int8(domain.ChangeIn)
			if delta < 0 {
				changeType = int8(domain.ChangeOut)
			}
			abs := delta
			if abs < 0 {
				abs = -abs
			}
			after := w.Balance + delta
			log := WalletLogModel{
				MemberID: memberID, WalletID: w.ID, BizType: int8(domain.BizAdjust),
				ChangeType: changeType, Amount: abs, BalanceAfter: after,
				BizNo: bizNo, Remark: remark, CreatedAt: time.Now(),
			}
			if err := tx.Create(&log).Error; err != nil {
				if isDuplicateKey(err) {
					return ErrDuplicateCredit
				}
				return err
			}
			res := tx.Model(&WalletModel{}).
				Where("id = ? AND version = ?", w.ID, w.Version).
				Updates(map[string]any{
					"balance": after,
					"version": w.Version + 1,
				})
			if res.Error != nil {
				return res.Error
			}
			if res.RowsAffected == 0 {
				return errVersionConflict
			}
			return nil
		})
	})
	if err != nil {
		return nil, err
	}
	return &domain.Wallet{
		ID: w.ID, MemberID: w.MemberID, Balance: w.Balance + delta,
		GiftBalance: w.GiftBalance, Frozen: w.Frozen, Version: w.Version + 1,
		CreatedAt: w.CreatedAt, UpdatedAt: time.Now(),
	}, nil
}

// === 次数账户操作(与金额账户同构: 冻结/解冻/实扣/调整) ===

// FreezeTimes 次数下单预冻结: 校验可用次数后占用额度
// 可用 = times + gift_times - frozen_times
func (r *WalletRepo) FreezeTimes(ctx context.Context, memberID uint64, times int64) (*domain.Wallet, error) {
	for i := 0; i < 3; i++ {
		var w WalletModel
		if err := r.db.WithContext(ctx).Where("member_id = ?", memberID).First(&w).Error; err != nil {
			return nil, err
		}
		if w.Times+w.GiftTimes-w.FrozenTimes < times {
			return nil, ErrInsufficientBalance
		}
		res := r.db.WithContext(ctx).Model(&WalletModel{}).
			Where("id = ? AND version = ?", w.ID, w.Version).
			Updates(map[string]any{
				"frozen_times": w.FrozenTimes + times,
				"version":      w.Version + 1,
			})
		if res.Error != nil {
			return nil, res.Error
		}
		if res.RowsAffected == 1 {
			w.FrozenTimes += times
			w.Version++
			return walletFromModel(w), nil
		}
	}
	return nil, errors.New("version conflict after retry")
}

// UnfreezeTimes 出水失败解冻次数
func (r *WalletRepo) UnfreezeTimes(ctx context.Context, memberID uint64, times int64) error {
	for i := 0; i < 3; i++ {
		var w WalletModel
		if err := r.db.WithContext(ctx).Where("member_id = ?", memberID).First(&w).Error; err != nil {
			return err
		}
		if w.FrozenTimes < times {
			return errors.New("frozen_times insufficient")
		}
		res := r.db.WithContext(ctx).Model(&WalletModel{}).
			Where("id = ? AND version = ?", w.ID, w.Version).
			Updates(map[string]any{
				"frozen_times": w.FrozenTimes - times,
				"version":      w.Version + 1,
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

// DeductFrozenTimesWithLog 出水完成实扣次数 + 流水, 单事务
// 先扣赠送再扣充值, 同步减冻结; 下单时已冻结, 此处次数必然充足
// 幂等: 流水先插, biz_no 唯一键冲突 => 整体回滚返回 ErrDuplicateCredit, 次数零变更
func (r *WalletRepo) DeductFrozenTimesWithLog(ctx context.Context, memberID uint64, times int64, log *domain.WalletLog) (*domain.Wallet, error) {
	var w WalletModel
	err := retryOnConflict(func() error {
		return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			if err := tx.Where("member_id = ?", memberID).First(&w).Error; err != nil {
				return err
			}
			// 流水先插: 重复事件被 biz_no 唯一键拦截, 先于状态校验返回 ErrDuplicateCredit
			fromGift := w.GiftTimes
			if fromGift > times {
				fromGift = times
			}
			fromTimes := times - fromGift
			newGift := w.GiftTimes - fromGift
			newTimes := w.Times - fromTimes
			if err := tx.Create(&WalletLogModel{
				MemberID: memberID, WalletID: w.ID, BizType: int8(log.BizType),
				ChangeType: int8(log.ChangeType), AccountType: int8(domain.AccountTimes),
				Amount: times, BalanceAfter: newTimes + newGift,
				BizNo: log.BizNo, Remark: log.Remark, CreatedAt: time.Now(),
			}).Error; err != nil {
				if isDuplicateKey(err) {
					return ErrDuplicateCredit
				}
				return err
			}
			// 状态校验失败会回滚(流水随事务撤销)
			if w.FrozenTimes < times {
				return errors.New("frozen_times insufficient")
			}
			if w.Times < fromTimes {
				return ErrInsufficientBalance
			}
			res := tx.Model(&WalletModel{}).
				Where("id = ? AND version = ?", w.ID, w.Version).
				Updates(map[string]any{
					"times":        newTimes,
					"gift_times":   newGift,
					"frozen_times": w.FrozenTimes - times,
					"version":      w.Version + 1,
				})
			if res.Error != nil {
				return res.Error
			}
			if res.RowsAffected == 0 {
				return errVersionConflict
			}
			return nil
		})
	})
	if err != nil {
		return nil, err
	}
	return r.FindByMember(ctx, memberID)
}

// AddTimesWithLog 次数回补(退款, 退回赠送池) + 流水, 单事务
// 幂等: 流水先插, biz_no 唯一键冲突 => 整体回滚返回 ErrDuplicateCredit, 次数零变更
func (r *WalletRepo) AddTimesWithLog(ctx context.Context, memberID uint64, times int64, log *domain.WalletLog) (*domain.Wallet, error) {
	var w WalletModel
	err := retryOnConflict(func() error {
		return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			if err := tx.Where("member_id = ?", memberID).First(&w).Error; err != nil {
				return err
			}
			if err := tx.Create(&WalletLogModel{
				MemberID: memberID, WalletID: w.ID, BizType: int8(log.BizType),
				ChangeType: int8(log.ChangeType), AccountType: int8(domain.AccountTimes),
				Amount: times, BalanceAfter: w.Times + w.GiftTimes + times,
				BizNo: log.BizNo, Remark: log.Remark, CreatedAt: time.Now(),
			}).Error; err != nil {
				if isDuplicateKey(err) {
					return ErrDuplicateCredit
				}
				return err
			}
			res := tx.Model(&WalletModel{}).
				Where("id = ? AND version = ?", w.ID, w.Version).
				Updates(map[string]any{
					"gift_times": w.GiftTimes + times,
					"version":    w.Version + 1,
				})
			if res.Error != nil {
				return res.Error
			}
			if res.RowsAffected == 0 {
				return errVersionConflict
			}
			return nil
		})
	})
	if err != nil {
		return nil, err
	}
	return r.FindByMember(ctx, memberID)
}

// AdjustTimes B端赠送/扣减次数(单事务): 次数变更+流水一次提交
// delta 正加负扣(正数入赠送池 gift_times; 负数按先赠送后充值扣)
// 幂等: biz_no 唯一键冲突 => 整体回滚返回 ErrDuplicateCredit
func (r *WalletRepo) AdjustTimes(ctx context.Context, memberID uint64, delta int64, bizNo, remark string) (*domain.Wallet, error) {
	var w WalletModel
	err := retryOnConflict(func() error {
		return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			if err := tx.Where("member_id = ?", memberID).First(&w).Error; err != nil {
				return err
			}
			newGift := w.GiftTimes
			newTimes := w.Times
			if delta >= 0 {
				newGift += delta
			} else {
				// 扣减: 先扣赠送, 再扣充值
				fromGift := w.GiftTimes
				if fromGift > -delta {
					fromGift = -delta
				}
				fromTimes := -delta - fromGift
				if w.Times < fromTimes {
					return ErrInsufficientBalance
				}
				newGift -= fromGift
				newTimes -= fromTimes
			}
			changeType := int8(domain.ChangeIn)
			if delta < 0 {
				changeType = int8(domain.ChangeOut)
			}
			abs := delta
			if abs < 0 {
				abs = -abs
			}
			log := WalletLogModel{
				MemberID: memberID, WalletID: w.ID, BizType: int8(domain.BizAdjust),
				ChangeType: changeType, AccountType: int8(domain.AccountTimes),
				Amount: abs, BalanceAfter: newGift + newTimes,
				BizNo: bizNo, Remark: remark, CreatedAt: time.Now(),
			}
			if err := tx.Create(&log).Error; err != nil {
				if isDuplicateKey(err) {
					return ErrDuplicateCredit
				}
				return err
			}
			res := tx.Model(&WalletModel{}).
				Where("id = ? AND version = ?", w.ID, w.Version).
				Updates(map[string]any{
					"times":      newTimes,
					"gift_times": newGift,
					"version":    w.Version + 1,
				})
			if res.Error != nil {
				return res.Error
			}
			if res.RowsAffected == 0 {
				return errVersionConflict
			}
			return nil
		})
	})
	if err != nil {
		return nil, err
	}
	// 重新查一次保证返回值准确(事务内 w 未同步变更)
	return r.FindByMember(ctx, memberID)
}

// ListLogs 按会员分页查询钱包流水(按 id 倒序)。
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
			AccountType: domain.AccountType(m.AccountType),
			Amount:      m.Amount, BalanceAfter: m.BalanceAfter, BizNo: m.BizNo,
			Remark: m.Remark, CreatedAt: m.CreatedAt,
		})
	}
	return total, logs, nil
}
