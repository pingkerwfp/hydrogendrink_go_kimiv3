package domain

import "time"

// Wallet 钱包实体, 金额用 int64 存分(最小单位), 避免浮点误差
type Wallet struct {
	ID          uint64
	MemberID    uint64
	Balance     int64 // 可用余额(充值)
	GiftBalance int64 // 赠送余额(消费优先扣)
	Frozen      int64 // 冻结金额
	Version     int   // 乐观锁版本
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// 资金变动类型
type BizType int8

const (
	BizRecharge BizType = 1
	BizConsume  BizType = 2
	BizRefund   BizType = 3
	BizGift     BizType = 4
	BizAdjust   BizType = 5
)

type ChangeType int8

const (
	ChangeIn  ChangeType = 1
	ChangeOut ChangeType = 2
)

// WalletLog 钱包流水(资金对账核心表)
type WalletLog struct {
	ID           uint64
	MemberID     uint64
	WalletID     uint64
	BizType      BizType
	ChangeType   ChangeType
	Amount       int64
	BalanceAfter int64
	BizNo        string // 业务单号(订单号/退款号), 幂等键
	Remark       string
	CreatedAt    time.Time
}
