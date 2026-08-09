package scheduler

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"
)

func TestScheduler(t *testing.T) {
	t.Run("启动即执行一次并按周期运行", func(t *testing.T) {
		var n int32
		s := New()
		s.Add(Job{
			Name:     "tick",
			Interval: 10 * time.Millisecond,
			Fn: func(context.Context) error {
				atomic.AddInt32(&n, 1)
				return nil
			},
		})
		ctx, cancel := context.WithCancel(context.Background())
		s.Start(ctx)
		time.Sleep(55 * time.Millisecond)
		cancel()
		s.Stop()
		// 立即1次 + 约5次tick
		if got := atomic.LoadInt32(&n); got < 2 {
			t.Errorf("ran %d times, want >= 2", got)
		}
	})

	t.Run("任务返回错误不中断调度", func(t *testing.T) {
		var n int32
		s := New()
		s.Add(Job{
			Name:     "fail",
			Interval: 10 * time.Millisecond,
			Fn: func(context.Context) error {
				atomic.AddInt32(&n, 1)
				return errors.New("boom")
			},
		})
		ctx, cancel := context.WithCancel(context.Background())
		s.Start(ctx)
		time.Sleep(35 * time.Millisecond)
		cancel()
		s.Stop()
		if got := atomic.LoadInt32(&n); got < 2 {
			t.Errorf("ran %d times after errors, want >= 2", got)
		}
	})

	t.Run("任务 panic 被隔离且调度继续", func(t *testing.T) {
		var n int32
		s := New()
		s.Add(Job{
			Name:     "panic",
			Interval: 10 * time.Millisecond,
			Fn: func(context.Context) error {
				atomic.AddInt32(&n, 1)
				panic("boom")
			},
		})
		ctx, cancel := context.WithCancel(context.Background())
		s.Start(ctx)
		time.Sleep(35 * time.Millisecond)
		cancel()
		s.Stop()
		if got := atomic.LoadInt32(&n); got < 2 {
			t.Errorf("ran %d times after panic, want >= 2", got)
		}
	})

	t.Run("ctx 取消后 Stop 能及时返回", func(t *testing.T) {
		s := New()
		s.Add(Job{
			Name:     "block",
			Interval: time.Hour,
			Fn: func(ctx context.Context) error {
				<-ctx.Done() // 模拟长任务响应取消
				return ctx.Err()
			},
		})
		ctx, cancel := context.WithCancel(context.Background())
		s.Start(ctx)
		time.Sleep(20 * time.Millisecond) // 等首次执行进入阻塞
		cancel()

		done := make(chan struct{})
		go func() { s.Stop(); close(done) }()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Fatal("Stop blocked after cancel")
		}
	})
}
