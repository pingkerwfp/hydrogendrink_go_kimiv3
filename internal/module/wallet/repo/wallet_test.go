package repo

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

// mustDB 每个用例独立的内存 SQLite, 免 MySQL 依赖
func mustDB(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := fmt.Sprintf("file:%s?mode=memory&cache=shared", strings.ReplaceAll(t.Name(), "/", "_"))
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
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

func TestDeductFrozen(t *testing.T) {
	ctx := context.Background()

	t.Run("实扣:先扣赠送再扣充值,同步减冻结", func(t *testing.T) {
		db := mustDB(t)
		seedWallet(t, db, 1, 70, 50, 120)
		r := NewWalletRepo(db)

		w, err := r.DeductFrozen(ctx, 1, 100)
		if err != nil {
			t.Fatalf("DeductFrozen err = %v", err)
		}
		// 赠送50全扣 + 充值扣50
		if w.GiftBalance != 0 || w.Balance != 20 {
			t.Errorf("got (balance=%d, gift=%d), want (20,0)", w.Balance, w.GiftBalance)
		}
		m := loadWallet(t, db, 1)
		if m.Frozen != 20 {
			t.Errorf("Frozen = %d, want 20", m.Frozen)
		}
	})

	t.Run("赠送足够时不动充值余额", func(t *testing.T) {
		db := mustDB(t)
		seedWallet(t, db, 1, 70, 50, 30)
		r := NewWalletRepo(db)

		if _, err := r.DeductFrozen(ctx, 1, 30); err != nil {
			t.Fatalf("DeductFrozen err = %v", err)
		}
		m := loadWallet(t, db, 1)
		if m.Balance != 70 || m.GiftBalance != 20 || m.Frozen != 0 {
			t.Errorf("got (%d,%d,%d), want (70,20,0)", m.Balance, m.GiftBalance, m.Frozen)
		}
	})

	t.Run("实扣超过已冻结额度报错", func(t *testing.T) {
		db := mustDB(t)
		seedWallet(t, db, 1, 100, 0, 50)
		r := NewWalletRepo(db)

		if _, err := r.DeductFrozen(ctx, 1, 51); err == nil {
			t.Fatal("want error, got nil")
		}
	})
}
