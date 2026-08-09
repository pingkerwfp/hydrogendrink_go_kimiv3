package repo

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"

	"hydrogen-drink/water-server/internal/module/wallet/domain"
)

// mustDB 每个用例独立的内存 SQLite, 免 MySQL 依赖
func mustDB(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := fmt.Sprintf("file:%s?mode=memory&cache=shared", strings.ReplaceAll(t.Name(), "/", "_"))
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{TranslateError: true})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(&WalletModel{}, &WalletLogModel{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return db
}

func seedWallet(t *testing.T, db *gorm.DB, memberID uint64, balance, gift, frozen int64) {
	t.Helper()
	if err := db.Create(&WalletModel{
		MemberID: memberID, Balance: balance, GiftBalance: gift, Frozen: frozen,
	}).Error; err != nil {
		t.Fatalf("seed wallet: %v", err)
	}
}

// loadWallet 从库里读真实落库值(而不是方法返回的内存结构)
func loadWallet(t *testing.T, db *gorm.DB, memberID uint64) WalletModel {
	t.Helper()
	var m WalletModel
	if err := db.Where("member_id = ?", memberID).First(&m).Error; err != nil {
		t.Fatalf("load wallet: %v", err)
	}
	return m
}

func TestFreeze(t *testing.T) {
	ctx := context.Background()

	t.Run("冻结成功:余额不变只占额度", func(t *testing.T) {
		db := mustDB(t)
		seedWallet(t, db, 1, 100, 50, 0)
		r := NewWalletRepo(db)

		w, err := r.Freeze(ctx, 1, 120)
		if err != nil {
			t.Fatalf("Freeze err = %v", err)
		}
		if w.Frozen != 120 {
			t.Errorf("Frozen = %d, want 120", w.Frozen)
		}
		m := loadWallet(t, db, 1)
		if m.Balance != 100 || m.GiftBalance != 50 {
			t.Errorf("balance changed: got (%d,%d), want (100,50)", m.Balance, m.GiftBalance)
		}
		if m.Version != 1 {
			t.Errorf("Version = %d, want 1", m.Version)
		}
	})

	t.Run("可用余额不足拒绝冻结", func(t *testing.T) {
		db := mustDB(t)
		seedWallet(t, db, 1, 100, 50, 0) // 可用150
		r := NewWalletRepo(db)

		_, err := r.Freeze(ctx, 1, 151)
		if !errors.Is(err, ErrInsufficientBalance) {
			t.Fatalf("err = %v, want ErrInsufficientBalance", err)
		}
	})

	t.Run("连续冻结会累计占用可用额度", func(t *testing.T) {
		db := mustDB(t)
		seedWallet(t, db, 1, 100, 50, 0) // 可用150
		r := NewWalletRepo(db)

		if _, err := r.Freeze(ctx, 1, 100); err != nil {
			t.Fatalf("first Freeze err = %v", err)
		}
		// 剩余可用 50
		if _, err := r.Freeze(ctx, 1, 51); !errors.Is(err, ErrInsufficientBalance) {
			t.Fatalf("second Freeze err = %v, want ErrInsufficientBalance", err)
		}
		if _, err := r.Freeze(ctx, 1, 50); err != nil {
			t.Fatalf("third Freeze err = %v", err)
		}
	})
}

func TestUnfreeze(t *testing.T) {
	ctx := context.Background()

	t.Run("解冻释放额度", func(t *testing.T) {
		db := mustDB(t)
		seedWallet(t, db, 1, 100, 0, 100)
		r := NewWalletRepo(db)

		if err := r.Unfreeze(ctx, 1, 60); err != nil {
			t.Fatalf("Unfreeze err = %v", err)
		}
		if m := loadWallet(t, db, 1); m.Frozen != 40 {
			t.Errorf("Frozen = %d, want 40", m.Frozen)
		}
	})

	t.Run("解冻超额报错(防冻结余额变负)", func(t *testing.T) {
		db := mustDB(t)
		seedWallet(t, db, 1, 100, 0, 50)
		r := NewWalletRepo(db)

		if err := r.Unfreeze(ctx, 1, 51); err == nil {
			t.Fatal("want error, got nil")
		}
		if m := loadWallet(t, db, 1); m.Frozen != 50 {
			t.Errorf("Frozen = %d, want unchanged 50", m.Frozen)
		}
	})
}

func TestCreditRecharge(t *testing.T) {
	ctx := context.Background()

	loadLogs := func(t *testing.T, db *gorm.DB, memberID uint64) []WalletLogModel {
		t.Helper()
		var logs []WalletLogModel
		if err := db.Where("member_id = ?", memberID).Order("id").Find(&logs).Error; err != nil {
			t.Fatalf("load logs: %v", err)
		}
		return logs
	}

	t.Run("单事务:本金赠送一次入账+双流水", func(t *testing.T) {
		db := mustDB(t)
		seedWallet(t, db, 1, 100, 20, 0)
		r := NewWalletRepo(db)

		w, err := r.CreditRecharge(ctx, 1, 300, 50, "RG_1")
		if err != nil {
			t.Fatalf("CreditRecharge err = %v", err)
		}
		if w.Balance != 400 || w.GiftBalance != 70 {
			t.Errorf("got (balance=%d, gift=%d), want (400,70)", w.Balance, w.GiftBalance)
		}
		// 单次事务版本只 +1
		if m := loadWallet(t, db, 1); m.Version != 1 {
			t.Errorf("Version = %d, want 1", m.Version)
		}
		// 流水: 赠送先记账(after=20+50+100=170), 本金在后(after=470)
		logs := loadLogs(t, db, 1)
		if len(logs) != 2 {
			t.Fatalf("logs = %d, want 2", len(logs))
		}
		if logs[0].BizNo != "RG_1:gift" || logs[0].Amount != 50 || logs[0].BalanceAfter != 170 {
			t.Errorf("gift log = %+v", logs[0])
		}
		if logs[1].BizNo != "RG_1" || logs[1].Amount != 300 || logs[1].BalanceAfter != 470 {
			t.Errorf("recharge log = %+v", logs[1])
		}
	})

	t.Run("重复事件幂等:资金不翻倍流水不重复", func(t *testing.T) {
		db := mustDB(t)
		seedWallet(t, db, 1, 100, 20, 0)
		r := NewWalletRepo(db)

		if _, err := r.CreditRecharge(ctx, 1, 300, 50, "RG_1"); err != nil {
			t.Fatalf("first err = %v", err)
		}
		_, err := r.CreditRecharge(ctx, 1, 300, 50, "RG_1")
		if !errors.Is(err, ErrDuplicateCredit) {
			t.Fatalf("second err = %v, want ErrDuplicateCredit", err)
		}
		m := loadWallet(t, db, 1)
		if m.Balance != 400 || m.GiftBalance != 70 {
			t.Errorf("got (%d,%d), want (400,70) 不重复入账", m.Balance, m.GiftBalance)
		}
		if logs := loadLogs(t, db, 1); len(logs) != 2 {
			t.Errorf("logs = %d, want 2(不重复写流水)", len(logs))
		}
	})

	t.Run("无赠送只写一条流水", func(t *testing.T) {
		db := mustDB(t)
		seedWallet(t, db, 1, 100, 0, 0)
		r := NewWalletRepo(db)

		if _, err := r.CreditRecharge(ctx, 1, 200, 0, "RG_2"); err != nil {
			t.Fatalf("err = %v", err)
		}
		logs := loadLogs(t, db, 1)
		if len(logs) != 1 || logs[0].BizNo != "RG_2" || logs[0].BalanceAfter != 300 {
			t.Errorf("logs = %+v", logs)
		}
	})

	t.Run("钱包不存在直接报错(不重试)", func(t *testing.T) {
		db := mustDB(t)
		r := NewWalletRepo(db)
		if _, err := r.CreditRecharge(ctx, 999, 100, 0, "RG_X"); err == nil {
			t.Fatal("want error, got nil")
		}
	})
}

func consumeLog(bizNo string) *domain.WalletLog {
	return &domain.WalletLog{BizType: domain.BizConsume, ChangeType: domain.ChangeOut, BizNo: bizNo, Remark: "消费"}
}

func refundLog(bizNo string) *domain.WalletLog {
	return &domain.WalletLog{BizType: domain.BizRefund, ChangeType: domain.ChangeIn, BizNo: bizNo, Remark: "退款"}
}

func TestDeductFrozenWithLog(t *testing.T) {
	ctx := context.Background()

	t.Run("实扣+流水单事务:先扣赠送再扣充值,同步减冻结", func(t *testing.T) {
		db := mustDB(t)
		seedWallet(t, db, 1, 70, 50, 120)
		r := NewWalletRepo(db)

		w, err := r.DeductFrozenWithLog(ctx, 1, 100, consumeLog("CM_1"))
		if err != nil {
			t.Fatalf("err = %v", err)
		}
		// 赠送50全扣 + 充值扣50
		if w.GiftBalance != 0 || w.Balance != 20 {
			t.Errorf("got (balance=%d, gift=%d), want (20,0)", w.Balance, w.GiftBalance)
		}
		m := loadWallet(t, db, 1)
		if m.Frozen != 20 {
			t.Errorf("Frozen = %d, want 20", m.Frozen)
		}
		// 流水随事务落库, balance_after = 20+0
		var logs []WalletLogModel
		if err := db.Where("member_id = ?", 1).Find(&logs).Error; err != nil || len(logs) != 1 {
			t.Fatalf("logs = %v/%v, want 1条", len(logs), err)
		}
		if logs[0].BizNo != "CM_1" || logs[0].Amount != 100 || logs[0].BalanceAfter != 20 || logs[0].AccountType != 1 {
			t.Errorf("log = %+v", logs[0])
		}
	})

	t.Run("重复事件幂等:不重复扣款不重复写流水", func(t *testing.T) {
		db := mustDB(t)
		seedWallet(t, db, 1, 70, 50, 120)
		r := NewWalletRepo(db)

		if _, err := r.DeductFrozenWithLog(ctx, 1, 100, consumeLog("CM_1")); err != nil {
			t.Fatalf("first err = %v", err)
		}
		_, err := r.DeductFrozenWithLog(ctx, 1, 100, consumeLog("CM_1"))
		if !errors.Is(err, ErrDuplicateCredit) {
			t.Fatalf("second err = %v, want ErrDuplicateCredit", err)
		}
		m := loadWallet(t, db, 1)
		if m.Balance != 20 || m.GiftBalance != 0 || m.Frozen != 20 {
			t.Errorf("got (%d,%d,%d), want (20,0,20) 不重复扣款", m.Balance, m.GiftBalance, m.Frozen)
		}
	})

	t.Run("实扣超过已冻结额度报错", func(t *testing.T) {
		db := mustDB(t)
		seedWallet(t, db, 1, 100, 0, 50)
		r := NewWalletRepo(db)

		if _, err := r.DeductFrozenWithLog(ctx, 1, 51, consumeLog("CM_2")); err == nil {
			t.Fatal("want error, got nil")
		}
	})
}

func TestDeductFrozenTimesWithLog(t *testing.T) {
	ctx := context.Background()

	seedTimes := func(t *testing.T, db *gorm.DB, times, giftTimes, frozenTimes int64) {
		t.Helper()
		if err := db.Create(&WalletModel{
			MemberID: 1, Times: times, GiftTimes: giftTimes, FrozenTimes: frozenTimes,
		}).Error; err != nil {
			t.Fatalf("seed: %v", err)
		}
	}

	t.Run("次数实扣+流水:先扣赠送再扣充值", func(t *testing.T) {
		db := mustDB(t)
		seedTimes(t, db, 10, 5, 3)
		r := NewWalletRepo(db)

		w, err := r.DeductFrozenTimesWithLog(ctx, 1, 3, consumeLog("CM_T1"))
		if err != nil {
			t.Fatalf("err = %v", err)
		}
		// 赠送扣3: 5->2, 充值不动, 冻结清零
		if w.Times != 10 || w.GiftTimes != 2 || w.FrozenTimes != 0 {
			t.Errorf("got (%d,%d,%d), want (10,2,0)", w.Times, w.GiftTimes, w.FrozenTimes)
		}
		var lg WalletLogModel
		if err := db.Where("biz_no = ?", "CM_T1").First(&lg).Error; err != nil {
			t.Fatalf("log missing: %v", err)
		}
		if lg.AccountType != 2 || lg.Amount != 3 || lg.BalanceAfter != 12 {
			t.Errorf("log = %+v, want account=2 amount=3 after=12(10+2)", lg)
		}
	})

	t.Run("重复事件幂等:次数不重复扣", func(t *testing.T) {
		db := mustDB(t)
		seedTimes(t, db, 10, 5, 3)
		r := NewWalletRepo(db)

		if _, err := r.DeductFrozenTimesWithLog(ctx, 1, 3, consumeLog("CM_T1")); err != nil {
			t.Fatalf("first err = %v", err)
		}
		if _, err := r.DeductFrozenTimesWithLog(ctx, 1, 3, consumeLog("CM_T1")); !errors.Is(err, ErrDuplicateCredit) {
			t.Fatalf("second err want ErrDuplicateCredit")
		}
		if m := loadWallet(t, db, 1); m.Times != 10 || m.GiftTimes != 2 {
			t.Errorf("got (%d,%d), want (10,2) 不重复扣", m.Times, m.GiftTimes)
		}
	})
}

func TestAddBalanceWithLog(t *testing.T) {
	ctx := context.Background()

	t.Run("退款回补+流水单事务", func(t *testing.T) {
		db := mustDB(t)
		seedWallet(t, db, 1, 100, 20, 0)
		r := NewWalletRepo(db)

		w, err := r.AddBalanceWithLog(ctx, 1, 50, refundLog("RFD_1"))
		if err != nil {
			t.Fatalf("err = %v", err)
		}
		if w.Balance != 150 {
			t.Errorf("Balance = %d, want 150", w.Balance)
		}
		var lg WalletLogModel
		if err := db.Where("biz_no = ?", "RFD_1").First(&lg).Error; err != nil {
			t.Fatalf("log missing: %v", err)
		}
		if lg.BalanceAfter != 170 || lg.AccountType != 1 { // 150+20
			t.Errorf("log = %+v, want after=170", lg)
		}
	})

	t.Run("重复退款事件幂等", func(t *testing.T) {
		db := mustDB(t)
		seedWallet(t, db, 1, 100, 0, 0)
		r := NewWalletRepo(db)

		if _, err := r.AddBalanceWithLog(ctx, 1, 50, refundLog("RFD_1")); err != nil {
			t.Fatalf("first err = %v", err)
		}
		if _, err := r.AddBalanceWithLog(ctx, 1, 50, refundLog("RFD_1")); !errors.Is(err, ErrDuplicateCredit) {
			t.Fatalf("second err want ErrDuplicateCredit")
		}
		if m := loadWallet(t, db, 1); m.Balance != 150 {
			t.Errorf("Balance = %d, want 150 不重复回补", m.Balance)
		}
	})
}

func TestAddTimesWithLog(t *testing.T) {
	ctx := context.Background()

	t.Run("次数退款回补赠送池+流水", func(t *testing.T) {
		db := mustDB(t)
		if err := db.Create(&WalletModel{MemberID: 1, Times: 10, GiftTimes: 2}).Error; err != nil {
			t.Fatalf("seed: %v", err)
		}
		r := NewWalletRepo(db)

		w, err := r.AddTimesWithLog(ctx, 1, 3, refundLog("RFD_T1"))
		if err != nil {
			t.Fatalf("err = %v", err)
		}
		if w.GiftTimes != 5 || w.Times != 10 {
			t.Errorf("got (times=%d, gift=%d), want (10,5)", w.Times, w.GiftTimes)
		}
		var lg WalletLogModel
		if err := db.Where("biz_no = ?", "RFD_T1").First(&lg).Error; err != nil {
			t.Fatalf("log missing: %v", err)
		}
		if lg.AccountType != 2 || lg.BalanceAfter != 15 { // 10+5
			t.Errorf("log = %+v, want account=2 after=15", lg)
		}
	})

	t.Run("重复事件幂等", func(t *testing.T) {
		db := mustDB(t)
		if err := db.Create(&WalletModel{MemberID: 1, Times: 10}).Error; err != nil {
			t.Fatalf("seed: %v", err)
		}
		r := NewWalletRepo(db)

		if _, err := r.AddTimesWithLog(ctx, 1, 3, refundLog("RFD_T1")); err != nil {
			t.Fatalf("first err = %v", err)
		}
		if _, err := r.AddTimesWithLog(ctx, 1, 3, refundLog("RFD_T1")); !errors.Is(err, ErrDuplicateCredit) {
			t.Fatalf("second err want ErrDuplicateCredit")
		}
		if m := loadWallet(t, db, 1); m.GiftTimes != 3 {
			t.Errorf("GiftTimes = %d, want 3 不重复回补", m.GiftTimes)
		}
	})
}
