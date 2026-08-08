package domain

import (
	"errors"
	"testing"

	"hydrogen-drink/water-server/internal/pkg/errcode"
)

// 状态机流转表: 覆盖三类订单的合法/非法流转
func TestCanTransit(t *testing.T) {
	cases := []struct {
		name   string
		typ    OrderType
		from   OrderStatus
		to     OrderStatus
		allows bool
	}{
		// 充值订单
		{"充值:待支付->已支付", TypeRecharge, StatusPendingPay, StatusPaid, true},
		{"充值:待支付->已关闭", TypeRecharge, StatusPendingPay, StatusClosed, true},
		{"充值:待支付不能直接完成", TypeRecharge, StatusPendingPay, StatusCompleted, false},
		{"充值:已支付是终态", TypeRecharge, StatusPaid, StatusClosed, false},
		{"充值:已关闭是终态", TypeRecharge, StatusClosed, StatusPaid, false},

		// 消费订单
		{"消费:待出水->出水中", TypeConsume, StatusPendingDispense, StatusDispensing, true},
		{"消费:待出水->出水失败", TypeConsume, StatusPendingDispense, StatusDispenseFailed, true},
		{"消费:出水中->已完成", TypeConsume, StatusDispensing, StatusCompleted, true},
		{"消费:出水中->出水失败", TypeConsume, StatusDispensing, StatusDispenseFailed, true},
		{"消费:待出水不能跳到已完成", TypeConsume, StatusPendingDispense, StatusCompleted, false},
		{"消费:已完成->已退款", TypeConsume, StatusCompleted, StatusRefunded, true},
		{"消费:出水失败->已退款", TypeConsume, StatusDispenseFailed, StatusRefunded, true},
		{"消费:已退款是终态", TypeConsume, StatusRefunded, StatusCompleted, false},

		// 退款单
		{"退款:待审核->审核通过", TypeRefund, StatusRefundPending, StatusRefundApproved, true},
		{"退款:待审核->已驳回", TypeRefund, StatusRefundPending, StatusRefundRejected, true},
		{"退款:审核通过->退款中", TypeRefund, StatusRefundApproved, StatusRefunding, true},
		{"退款:退款中->已退款", TypeRefund, StatusRefunding, StatusRefundDone, true},
		{"退款:待审核不能跳到已退款", TypeRefund, StatusRefundPending, StatusRefundDone, false},
		{"退款:已退款是终态", TypeRefund, StatusRefundDone, StatusRefunding, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			o := &Order{Type: c.typ, Status: c.from}
			if got := o.CanTransit(c.to); got != c.allows {
				t.Errorf("CanTransit(%d->%d) = %v, want %v", c.from, c.to, got, c.allows)
			}
		})
	}
}

func TestTransit(t *testing.T) {
	t.Run("合法流转会更新状态", func(t *testing.T) {
		o := &Order{Type: TypeConsume, Status: StatusPendingDispense}
		if err := o.Transit(StatusDispensing, "cmd"); err != nil {
			t.Fatalf("Transit err = %v", err)
		}
		if o.Status != StatusDispensing {
			t.Errorf("Status = %d, want %d", o.Status, StatusDispensing)
		}
	})
	t.Run("非法流转返回业务错误且状态不变", func(t *testing.T) {
		o := &Order{Type: TypeRecharge, Status: StatusPaid}
		err := o.Transit(StatusClosed, "x")
		if !errors.Is(err, errcode.ErrOrderStatusInvalid) {
			t.Fatalf("err = %v, want ErrOrderStatusInvalid", err)
		}
		if o.Status != StatusPaid {
			t.Errorf("Status changed to %d, want unchanged %d", o.Status, StatusPaid)
		}
	})
}

func TestCanRefund(t *testing.T) {
	cases := []struct {
		name     string
		typ      OrderType
		status   OrderStatus
		pay      int64
		refunded int64
		want     bool
	}{
		{"已完成且有可退余额", TypeConsume, StatusCompleted, 100, 0, true},
		{"已完成但已全额退完", TypeConsume, StatusCompleted, 100, 100, false},
		{"部分退款后仍可退", TypeConsume, StatusCompleted, 100, 60, true},
		{"出水失败可退", TypeConsume, StatusDispenseFailed, 100, 0, true},
		{"出水中不可退", TypeConsume, StatusDispensing, 100, 0, false},
		{"已退款不可再退", TypeConsume, StatusRefunded, 100, 100, false},
		{"充值订单不可走消费退款", TypeRecharge, StatusPaid, 100, 0, false},
		{"退款单不可再退款", TypeRefund, StatusRefundDone, 100, 0, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			o := &Order{Type: c.typ, Status: c.status, PayAmount: c.pay, RefundAmount: c.refunded}
			if got := o.CanRefund(); got != c.want {
				t.Errorf("CanRefund() = %v, want %v", got, c.want)
			}
		})
	}
}

func TestRefundable(t *testing.T) {
	o := &Order{PayAmount: 100, RefundAmount: 30}
	if got := o.Refundable(); got != 70 {
		t.Errorf("Refundable() = %d, want 70", got)
	}
}
