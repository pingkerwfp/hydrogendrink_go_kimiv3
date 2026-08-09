// Package scheduler 提供极简周期任务调度器: 每个任务独立 goroutine,
// 支持优雅退出、单任务超时、panic 隔离。不引入 cron 库, 满足单体项目定时需求。
package scheduler

import (
	"context"
	"sync"
	"time"

	"hydrogen-drink/water-server/internal/pkg/logger"

	"go.uber.org/zap"
)

// Job 周期任务
type Job struct {
	Name     string        // 任务名(用于日志)
	Interval time.Duration // 执行间隔
	Timeout  time.Duration // 单次执行超时, <=0 默认 1 分钟
	Fn       func(ctx context.Context) error
}

type Scheduler struct {
	jobs []Job
	wg   sync.WaitGroup
}

func New() *Scheduler { return &Scheduler{} }

// Add 注册任务(须在 Start 前调用)
func (s *Scheduler) Add(j Job) {
	if j.Timeout <= 0 {
		j.Timeout = time.Minute
	}
	s.jobs = append(s.jobs, j)
}

// Start 启动全部任务; ctx 取消后所有任务停止调度(正在执行的任务也会收到取消信号)
func (s *Scheduler) Start(ctx context.Context) {
	for _, j := range s.jobs {
		s.wg.Add(1)
		go s.loop(ctx, j)
	}
	logger.L().Info("scheduler started", zap.Int("jobs", len(s.jobs)))
}

// Stop 等待所有任务 goroutine 退出(应在 ctx 取消后调用)
func (s *Scheduler) Stop() { s.wg.Wait() }

func (s *Scheduler) loop(ctx context.Context, j Job) {
	defer s.wg.Done()
	// 启动即执行一次: 补偿服务停机期间产生的过期数据
	s.exec(ctx, j)
	ticker := time.NewTicker(j.Interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.exec(ctx, j)
		}
	}
}

func (s *Scheduler) exec(ctx context.Context, j Job) {
	defer func() {
		// 单个任务 panic 不能拖垮调度器
		if r := recover(); r != nil {
			logger.L().Error("job panic recovered",
				zap.String("job", j.Name), zap.Any("panic", r))
		}
	}()
	jctx, cancel := context.WithTimeout(ctx, j.Timeout)
	defer cancel()
	start := time.Now()
	if err := j.Fn(jctx); err != nil {
		logger.L().Error("job run failed",
			zap.String("job", j.Name),
			zap.Duration("cost", time.Since(start)),
			zap.Error(err),
		)
		return
	}
	// 成功只在 debug 记录, 避免周期任务刷日志; 业务关键动作由任务内部自行 Info
	logger.L().Debug("job run ok",
		zap.String("job", j.Name), zap.Duration("cost", time.Since(start)))
}
