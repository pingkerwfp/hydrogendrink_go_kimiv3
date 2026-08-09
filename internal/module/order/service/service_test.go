package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"

	"hydrogen-drink/water-server/internal/eventbus"
	"hydrogen-drink/water-server/internal/module/order/domain"
	"hydrogen-drink/water-server/internal/module/order/repo"
	"hydrogen-drink/water-server/internal/pkg/errcode"
)

// === fakes: 用接口替身隔离外部模块, 只测 order 自身的编排逻辑 ===

type fakeDevProv struct {
	storeID uint64
	online  bool
	err     error
}

func (f fakeDevProv) GetForOrder(context.Context, uint64) (uint64, bool, error) {
	return f.storeID, f.online, f.err
}

type fakePriceRes struct {
	price     int64
	wt        int8
	vol       int
	timesCost int64
	err       error
}

func (f fakePriceRes) ResolveForStore(context.Context, uint64, uint64) (int64, int8, int, int64, error) {
	tc := f.timesCost
	if tc < 1 {
		tc = 1
	}
	return f.price, f.wt, f.vol, tc, f.err
}

type fakeWallet struct {
	freezeErr     error
	frozenAmt     []int64 // 记录每次冻结金额
	unfrozenAmt   []int64
	timesAvail    int64   // 可用次数
	frozenTimes   []int64 // 记录每次冻结次数
	unfrozenTimes []int64
}

func (f *fakeWallet) FreezeForOrder(_ context.Context, _ uint64, amount int64) error {
	if f.freezeErr != nil {
		return f.freezeErr
	}
	f.frozenAmt = append(f.frozenAmt, amount)
	return nil
}

func (f *fakeWallet) UnfreezeForOrder(_ context.Context, _ uint64, amount int64) error {
	f.unfrozenAmt = append(f.unfrozenAmt, amount)
	return nil
}

func (f *fakeWallet) FreezeTimesForOrder(_ context.Context, _ uint64, times int64) error {
	if f.freezeErr != nil {
		return f.freezeErr
	}
	f.frozenTimes = append(f.frozenTimes, times)
	return nil
}

func (f *fakeWallet) UnfreezeTimesForOrder(_ context.Context, _ uint64, times int64) error {
	f.unfrozenTimes = append(f.unfrozenTimes, times)
	return nil
}

func (f *fakeWallet) TimesAvailable(context.Context, uint64) (int64, error) {
	return f.timesAvail, nil
}

type sentCmd struct {
	orderNo string
	product string
	volume  int
}

type fakeCmdSender struct {
	err  error
	sent []sentCmd
}

func (f *fakeCmdSender) SendDispenseCmd(_ context.Context, _ uint64, orderNo, product string, volume int) error {
	if f.err != nil {
		return f.err
	}
	f.sent = append(f.sent, sentCmd{orderNo, product, volume})
	return nil
}

// === 测试基建 ===

func mustRepo(t *testing.T) *repo.OrderRepo {
	t.Helper()
	dsn := fmt.Sprintf("file:%s?mode=memory&cache=shared", strings.ReplaceAll(t.Name(), "/", "_"))
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(&repo.OrderModel{}, &repo.OrderLogModel{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return repo.NewOrderRepo(db)
}

func newSvc(r *repo.OrderRepo) *Service { return New(r, eventbus.New()) }

func TestCreateConsumeOrder(t *testing.T) {
	ctx := context.Background()

	t.Run("正常下单:金额来自服务端定价而非客户端", func(t *testing.T) {
		r := mustRepo(t)
		svc := newSvc(r)
		wallet := &fakeWallet{}
		cmd := &fakeCmdSender{}
		svc.SetDeviceProvider(fakeDevProv{storeID: 7, online: true})
		svc.SetPriceResolver(fakePriceRes{price: 100, wt: 1, vol: 500})
		svc.SetWalletReserver(wallet)
		svc.SetDispenseSender(cmd)

		o, err := svc.CreateConsumeOrder(ctx, 9, 1001, 42, PayModeWallet)
		if err != nil {
			t.Fatalf("err = %v", err)
		}
		if o.Amount != 100 || o.PayAmount != 100 {
			t.Errorf("amount = %d/%d, want 100/100", o.Amount, o.PayAmount)
		}
		if o.ProductID == nil || *o.ProductID != 42 {
			t.Errorf("ProductID = %v, want 42", o.ProductID)
		}
		if o.PayType == nil || *o.PayType != domain.PayWallet {
			t.Errorf("PayType = %v, want PayWallet", o.PayType)
		}
		if o.Status != domain.StatusDispensing {
			t.Errorf("Status = %d, want Dispensing(%d)", o.Status, domain.StatusDispensing)
		}
		// 冻结金额 = 服务端解析价
		if len(wallet.frozenAmt) != 1 || wallet.frozenAmt[0] != 100 {
			t.Errorf("frozen = %v, want [100]", wallet.frozenAmt)
		}
		// 出水指令带映射后的水温与容量
		if len(cmd.sent) != 1 || cmd.sent[0].product != "hot" || cmd.sent[0].volume != 500 {
			t.Errorf("cmd = %+v, want hot/500", cmd.sent)
		}
		// 落库核验
		saved, err := r.FindByNo(ctx, o.OrderNo)
		if err != nil || saved == nil {
			t.Fatalf("order not persisted: %v", err)
		}
		if saved.Status != domain.StatusDispensing || saved.Amount != 100 {
			t.Errorf("persisted = status %d amount %d", saved.Status, saved.Amount)
		}
	})

	t.Run("设备离线:不冻结不建单", func(t *testing.T) {
		r := mustRepo(t)
		svc := newSvc(r)
		wallet := &fakeWallet{}
		svc.SetDeviceProvider(fakeDevProv{storeID: 7, online: false})
		svc.SetPriceResolver(fakePriceRes{price: 100, wt: 1, vol: 500})
		svc.SetWalletReserver(wallet)

		_, err := svc.CreateConsumeOrder(ctx, 9, 1001, 42, PayModeWallet)
		if !errors.Is(err, errcode.ErrDeviceOffline) {
			t.Fatalf("err = %v, want ErrDeviceOffline", err)
		}
		if len(wallet.frozenAmt) != 0 {
			t.Errorf("should not freeze, got %v", wallet.frozenAmt)
		}
	})

	t.Run("余额不足:不建单不下发指令", func(t *testing.T) {
		r := mustRepo(t)
		svc := newSvc(r)
		wallet := &fakeWallet{freezeErr: errcode.ErrWalletInsufficient}
		cmd := &fakeCmdSender{}
		svc.SetDeviceProvider(fakeDevProv{storeID: 7, online: true})
		svc.SetPriceResolver(fakePriceRes{price: 100, wt: 1, vol: 500})
		svc.SetWalletReserver(wallet)
		svc.SetDispenseSender(cmd)

		_, err := svc.CreateConsumeOrder(ctx, 9, 1001, 42, PayModeWallet)
		if !errors.Is(err, errcode.ErrWalletInsufficient) {
			t.Fatalf("err = %v, want ErrWalletInsufficient", err)
		}
		if len(cmd.sent) != 0 {
			t.Errorf("should not send cmd, got %+v", cmd.sent)
		}
	})

	t.Run("指令下发失败:订单转出水失败并解冻", func(t *testing.T) {
		r := mustRepo(t)
		svc := newSvc(r)
		wallet := &fakeWallet{}
		cmd := &fakeCmdSender{err: errors.New("mqtt down")}
		svc.SetDeviceProvider(fakeDevProv{storeID: 7, online: true})
		svc.SetPriceResolver(fakePriceRes{price: 100, wt: 1, vol: 500})
		svc.SetWalletReserver(wallet)
		svc.SetDispenseSender(cmd)

		_, err := svc.CreateConsumeOrder(ctx, 9, 1001, 42, PayModeWallet)
		if !errors.Is(err, errcode.ErrIotCmdTimeout) {
			t.Fatalf("err = %v, want ErrIotCmdTimeout", err)
		}
		if len(wallet.unfrozenAmt) != 1 || wallet.unfrozenAmt[0] != 100 {
			t.Errorf("unfrozen = %v, want [100]", wallet.unfrozenAmt)
		}
	})
}

func TestRequestRefund(t *testing.T) {
	ctx := context.Background()

	seedConsume := func(t *testing.T, r *repo.OrderRepo, pay, refunded int64) *domain.Order {
		t.Helper()
		o := &domain.Order{
			OrderNo: "CM_TEST_1", Type: domain.TypeConsume, MemberID: 9,
			Amount: pay, PayAmount: pay, RefundAmount: refunded, Status: domain.StatusCompleted,
		}
		if err := r.Create(ctx, o); err != nil {
			t.Fatalf("seed order: %v", err)
		}
		return o
	}

	t.Run("部分退款:关联原单并落库", func(t *testing.T) {
		r := mustRepo(t)
		svc := newSvc(r)
		seedConsume(t, r, 100, 30) // 可退 70

		ro, err := svc.RequestRefund(ctx, 9, "CM_TEST_1", 50, "出水不足")
		if err != nil {
			t.Fatalf("err = %v", err)
		}
		if ro.OriginOrderNo != "CM_TEST_1" {
			t.Errorf("OriginOrderNo = %q, want CM_TEST_1", ro.OriginOrderNo)
		}
		if ro.Status != domain.StatusRefundPending {
			t.Errorf("Status = %d, want RefundPending", ro.Status)
		}
	})

	t.Run("超过可退上限拒绝", func(t *testing.T) {
		r := mustRepo(t)
		svc := newSvc(r)
		seedConsume(t, r, 100, 30) // 可退 70

		if _, err := svc.RequestRefund(ctx, 9, "CM_TEST_1", 71, "x"); !errors.Is(err, errcode.ErrRefundAmountInvalid) {
			t.Fatalf("err = %v, want ErrRefundAmountInvalid", err)
		}
	})

	t.Run("零或负数金额拒绝", func(t *testing.T) {
		r := mustRepo(t)
		svc := newSvc(r)
		seedConsume(t, r, 100, 0)

		if _, err := svc.RequestRefund(ctx, 9, "CM_TEST_1", 0, "x"); !errors.Is(err, errcode.ErrRefundAmountInvalid) {
			t.Fatalf("err = %v, want ErrRefundAmountInvalid", err)
		}
	})

	t.Run("他人订单不可退", func(t *testing.T) {
		r := mustRepo(t)
		svc := newSvc(r)
		seedConsume(t, r, 100, 0)

		if _, err := svc.RequestRefund(ctx, 999, "CM_TEST_1", 50, "x"); !errors.Is(err, errcode.ErrOrderNotFound) {
			t.Fatalf("err = %v, want ErrOrderNotFound", err)
		}
	})
}

func TestMarkRefundDone(t *testing.T) {
	ctx := context.Background()

	setup := func(t *testing.T) (*Service, *repo.OrderRepo) {
		r := mustRepo(t)
		origin := &domain.Order{
			OrderNo: "CM_ORG", Type: domain.TypeConsume, MemberID: 9,
			Amount: 100, PayAmount: 100, Status: domain.StatusCompleted,
		}
		if err := r.Create(ctx, origin); err != nil {
			t.Fatalf("seed origin: %v", err)
		}
		return newSvc(r), r
	}
	seedRefund := func(t *testing.T, r *repo.OrderRepo, orderNo string, amount int64) {
		t.Helper()
		ro := &domain.Order{
			OrderNo: orderNo, OriginOrderNo: "CM_ORG", Type: domain.TypeRefund, MemberID: 9,
			Amount: amount, PayAmount: amount, Status: domain.StatusRefunding,
		}
		if err := r.Create(ctx, ro); err != nil {
			t.Fatalf("seed refund: %v", err)
		}
	}

	t.Run("部分退款只累加金额,原单保持已完成", func(t *testing.T) {
		svc, r := setup(t)
		seedRefund(t, r, "RFD_1", 60)

		if err := svc.MarkRefundDone(ctx, "RFD_1"); err != nil {
			t.Fatalf("err = %v", err)
		}
		origin, _ := r.FindByNo(ctx, "CM_ORG")
		if origin.RefundAmount != 60 {
			t.Errorf("RefundAmount = %d, want 60", origin.RefundAmount)
		}
		if origin.Status != domain.StatusCompleted {
			t.Errorf("origin Status = %d, want Completed", origin.Status)
		}
	})

	t.Run("全额退完原单流转已退款", func(t *testing.T) {
		svc, r := setup(t)
		seedRefund(t, r, "RFD_1", 60)
		seedRefund(t, r, "RFD_2", 40)

		_ = svc.MarkRefundDone(ctx, "RFD_1")
		if err := svc.MarkRefundDone(ctx, "RFD_2"); err != nil {
			t.Fatalf("err = %v", err)
		}
		origin, _ := r.FindByNo(ctx, "CM_ORG")
		if origin.RefundAmount != 100 {
			t.Errorf("RefundAmount = %d, want 100", origin.RefundAmount)
		}
		if origin.Status != domain.StatusRefunded {
			t.Errorf("origin Status = %d, want Refunded", origin.Status)
		}
	})

	t.Run("重复回调幂等:不重复累加", func(t *testing.T) {
		svc, r := setup(t)
		seedRefund(t, r, "RFD_1", 60)

		if err := svc.MarkRefundDone(ctx, "RFD_1"); err != nil {
			t.Fatalf("first err = %v", err)
		}
		if err := svc.MarkRefundDone(ctx, "RFD_1"); err != nil {
			t.Fatalf("second err = %v, want nil(幂等)", err)
		}
		origin, _ := r.FindByNo(ctx, "CM_ORG")
		if origin.RefundAmount != 60 {
			t.Errorf("RefundAmount = %d, want 60(不重复累加)", origin.RefundAmount)
		}
	})
}

func TestCloseExpiredRecharge(t *testing.T) {
	ctx := context.Background()
	r := mustRepo(t)
	svc := newSvc(r)

	old := time.Now().Add(-time.Hour)
	seed := func(orderNo string, status domain.OrderStatus, createdAt time.Time) {
		t.Helper()
		o := &domain.Order{
			OrderNo: orderNo, Type: domain.TypeRecharge, MemberID: 9,
			Amount: 100, PayAmount: 100, Status: status,
			CreatedAt: createdAt, UpdatedAt: createdAt,
		}
		if err := r.Create(ctx, o); err != nil {
			t.Fatalf("seed %s: %v", orderNo, err)
		}
	}
	seed("RG_OLD_1", domain.StatusPendingPay, old) // 过期未支付 -> 关闭
	seed("RG_OLD_2", domain.StatusPendingPay, old) // 过期未支付 -> 关闭
	seed("RG_NEW", domain.StatusPendingPay, time.Now())
	seed("RG_PAID", domain.StatusPaid, old) // 已支付不受影响

	if err := svc.CloseExpiredRecharge(ctx, time.Now().Add(-30*time.Minute)); err != nil {
		t.Fatalf("CloseExpiredRecharge err = %v", err)
	}

	assertStatus := func(orderNo string, want domain.OrderStatus) {
		t.Helper()
		o, err := r.FindByNo(ctx, orderNo)
		if err != nil || o == nil {
			t.Fatalf("find %s: %v", orderNo, err)
		}
		if o.Status != want {
			t.Errorf("%s status = %d, want %d", orderNo, o.Status, want)
		}
	}
	assertStatus("RG_OLD_1", domain.StatusClosed)
	assertStatus("RG_OLD_2", domain.StatusClosed)
	assertStatus("RG_NEW", domain.StatusPendingPay)
	assertStatus("RG_PAID", domain.StatusPaid)

	// 重复执行空转(幂等)
	if err := svc.CloseExpiredRecharge(ctx, time.Now().Add(-30*time.Minute)); err != nil {
		t.Fatalf("second run err = %v", err)
	}
}

func TestWaterTypeName(t *testing.T) {
	cases := map[int8]string{1: "hot", 2: "warm", 3: "cold", 0: "unknown", 9: "unknown"}
	for in, want := range cases {
		if got := waterTypeName(in); got != want {
			t.Errorf("waterTypeName(%d) = %q, want %q", in, got, want)
		}
	}
}
