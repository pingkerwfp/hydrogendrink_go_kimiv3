// Package domain 定义钱包实体、流水实体及账户/业务/进出方向枚举。
package domain

import "time"

// Wallet 钱包实体, 金额用 int64 存分(最小单位), 避免浮点误差
// 双账户: 金额(分) + 次数(次卡/水票), 两套冻结互不干扰
type Wallet struct {
	ID          uint64
	MemberID    uint64
	Balance     int64 // 可用余额(充值)
	GiftBalance int64 // 赠送余额(消费优先扣)
	Frozen      int64 // 冻结金额
	Times       int64 // 充值次数
	GiftTimes   int64 // 赠送次数(消费优先扣)
	FrozenTimes int64 // 冻结次数
	Version     int   // 乐观锁版本
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// AccountType 流水账户维度(金额/次数共表)
type AccountType int8

const (
	AccountMoney AccountType = 1 // 金额(分)
	AccountTimes AccountType = 2 // 次数
)

// BizType 资金变动类型(标识流水的业务来源)。
type BizType int8

const (
	BizRecharge BizType = 1 // 充值入账
	BizConsume  BizType = 2 // 消费扣减
	BizRefund   BizType = 3 // 退款回补
	BizGift     BizType = 4 // 赠送入账
	BizAdjust   BizType = 5 // B端手工调账
)

// ChangeType 资金进出方向(入账/出账)。
type ChangeType int8

const (
	ChangeIn  ChangeType = 1 // 入账(余额/次数增加)
	ChangeOut ChangeType = 2 // 出账(余额/次数减少)
)

// WalletLog 钱包流水(资金对账核心表), 金额/次数共表按 AccountType 区分
type WalletLog struct {
	ID           uint64      `json:"id"`
	MemberID     uint64      `json:"member_id"`
	WalletID     uint64      `json:"wallet_id"`
	BizType      BizType     `json:"biz_type"`
	ChangeType   ChangeType  `json:"change_type"`
	AccountType  AccountType `json:"account_type"`  // 1金额 2次数
	Amount       int64       `json:"amount"`        // 金额=分, 次数=次
	BalanceAfter int64       `json:"balance_after"` // 变动后账户总量(金额=分, 次数=次)
	BizNo        string      `json:"biz_no"`        // 业务单号(订单号/退款号), 幂等键
	Remark       string      `json:"remark"`
	CreatedAt    time.Time   `json:"created_at"`
}
