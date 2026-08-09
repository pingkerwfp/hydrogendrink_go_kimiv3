// Package service 实现统计聚合, 通过依赖注入各模块数据提供者聚合大盘与趋势报表, 避免跨模块 import repo。
package service

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"hydrogen-drink/water-server/internal/pkg/cache"
	"hydrogen-drink/water-server/internal/pkg/logger"

	"go.uber.org/zap"
)

// === 跨模块数据提供者接口(避免 statistics 直接 import 其他模块 repo) ===

// OrderStatsProvider 订单统计提供者(order 模块实现)
type OrderStatsProvider interface {
	SumByStatus(ctx context.Context, storeID *uint64, typ int8, from, to time.Time) ([]StatusAgg, error)
	DailyAgg(ctx context.Context, storeID *uint64, typ int8, from, to time.Time) ([]DailyAgg, error)
	// TopStores 门店排行(按订单数降序, limit 控制返回条数)
	TopStores(ctx context.Context, storeID *uint64, typ int8, from, to time.Time, limit int) ([]TopItem, error)
	// TopDevices 设备排行(按订单数降序, limit 控制返回条数)
	TopDevices(ctx context.Context, storeID *uint64, typ int8, from, to time.Time, limit int) ([]TopItem, error)
}

// MemberStatsProvider 会员统计提供者(user 模块实现)
type MemberStatsProvider interface {
	CountNew(ctx context.Context, storeID *uint64, from, to time.Time) (int64, error)
}

// DeviceStatsProvider 设备统计提供者(device 模块实现)
type DeviceStatsProvider interface {
	Aggregate(ctx context.Context, storeID *uint64) ([]DeviceStatusAgg, error)
}

// 统计结果结构(与 order/device repo 的聚合结构对齐, 解耦类型)
type StatusAgg struct {
	Status int8  `json:"status"`
	Count  int64 `json:"count"`
	Amount int64 `json:"amount"`
}

// DailyAgg 按天聚合的统计项(订单数与金额)
type DailyAgg struct {
	Day    string `json:"day"`
	Count  int64  `json:"count"`
	Amount int64  `json:"amount"`
}

// DeviceStatusAgg 设备在线/状态聚合项
type DeviceStatusAgg struct {
	Online int8  `json:"online"`
	Status int8  `json:"status"`
	Count  int64 `json:"count"`
}

// TopItem 排行榜项(门店/设备通用), Name 由聚合查询 JOIN 关联表补全。
type TopItem struct {
	ID     uint64 `json:"id"`
	Name   string `json:"name"`
	Count  int64  `json:"count"`
	Amount int64  `json:"amount"`
}

// Service 统计业务服务, 通过 setter 注入各模块数据提供者。
type Service struct {
	orderProv  OrderStatsProvider
	memberProv MemberStatsProvider
	deviceProv DeviceStatsProvider
}

// New 构造统计 service, 数据提供者随后通过 setter 注入。
func New() *Service { return &Service{} }

// SetOrderProvider 注入订单统计提供者。
func (s *Service) SetOrderProvider(p OrderStatsProvider) { s.orderProv = p }

// SetMemberProvider 注入会员统计提供者。
func (s *Service) SetMemberProvider(p MemberStatsProvider) { s.memberProv = p }

// SetDeviceProvider 注入设备统计提供者。
func (s *Service) SetDeviceProvider(p DeviceStatsProvider) { s.deviceProv = p }

// 订单类型常量(与 order.domain 对齐, 避免跨模块依赖)
const (
	TypeRecharge int8 = 1 // 充值订单
	TypeConsume  int8 = 2 // 消费订单
	TypeRefund   int8 = 3 // 退款订单
)

// Dashboard 大盘概览: 今日充值/消费/新增会员/设备在线
type Dashboard struct {
	RechargeAmount int64 `json:"recharge_amount"` // 今日充值(分)
	RechargeCount  int64 `json:"recharge_count"`
	ConsumeAmount  int64 `json:"consume_amount"` // 今日消费(分)
	ConsumeCount   int64 `json:"consume_count"`
	NewMembers     int64 `json:"new_members"`
	OnlineDevices  int64 `json:"online_devices"`
	TotalDevices   int64 `json:"total_devices"`
	FaultDevices   int64 `json:"fault_devices"` // 故障设备数(status=2)
}

// Dashboard 大盘(带 60s Redis 缓存, 避免频繁聚合查询压 DB)
func (s *Service) Dashboard(ctx context.Context, storeID *uint64) (*Dashboard, error) {
	cacheKey := fmt.Sprintf("stats:dashboard:%v", storeID)
	if v, err := cache.Get(ctx, cacheKey); err == nil && v != "" {
		var d Dashboard
		if json.Unmarshal([]byte(v), &d) == nil {
			return &d, nil
		}
	}
	now := time.Now()
	// 今日零点至当日最后一秒, 作为大盘统计的时间窗口
	todayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	todayEnd := todayStart.Add(24*time.Hour - time.Second)

	d := &Dashboard{}
	// 按订单类型分别聚合今日充值/消费: SumByStatus 返回多状态行, 这里累加全部状态
	if s.orderProv != nil {
		if rc, err := s.orderProv.SumByStatus(ctx, storeID, TypeRecharge, todayStart, todayEnd); err == nil {
			for _, a := range rc {
				d.RechargeCount += a.Count
				d.RechargeAmount += a.Amount
			}
		}
		if cc, err := s.orderProv.SumByStatus(ctx, storeID, TypeConsume, todayStart, todayEnd); err == nil {
			for _, a := range cc {
				d.ConsumeCount += a.Count
				d.ConsumeAmount += a.Amount
			}
		}
	}
	if s.memberProv != nil {
		if n, err := s.memberProv.CountNew(ctx, storeID, todayStart, todayEnd); err == nil {
			d.NewMembers = n
		}
	}
	// 设备聚合: online==1 计入在线, 全部计入总数, status==2 计入故障
	if s.deviceProv != nil {
		if agg, err := s.deviceProv.Aggregate(ctx, storeID); err == nil {
			for _, a := range agg {
				d.TotalDevices += a.Count
				if a.Online == 1 {
					d.OnlineDevices += a.Count
				}
				if a.Status == 2 {
					d.FaultDevices += a.Count
				}
			}
		}
	}
	// 写缓存, 失败不影响主流程
	if b, err := json.Marshal(d); err == nil {
		if err := cache.Set(ctx, cacheKey, string(b), 60*time.Second); err != nil {
			logger.L().Warn("cache dashboard failed", zap.Error(err))
		}
	}
	return d, nil
}

// RevenueTrend 收入趋势(按天): 充值/消费金额曲线
type RevenueTrend struct {
	Recharge []DailyAgg `json:"recharge"`
	Consume  []DailyAgg `json:"consume"`
}

// RevenueTrend 收入趋势(按天): 分别聚合区间内充值与消费金额曲线。
func (s *Service) RevenueTrend(ctx context.Context, storeID *uint64, from, to time.Time) (*RevenueTrend, error) {
	t := &RevenueTrend{}
	if s.orderProv == nil {
		return t, nil
	}
	rc, err := s.orderProv.DailyAgg(ctx, storeID, TypeRecharge, from, to)
	if err != nil {
		return nil, err
	}
	t.Recharge = rc
	cc, err := s.orderProv.DailyAgg(ctx, storeID, TypeConsume, from, to)
	if err != nil {
		return nil, err
	}
	t.Consume = cc
	return t, nil
}

// OrderDistribution 订单状态分布
func (s *Service) OrderDistribution(ctx context.Context, storeID *uint64, typ int8, from, to time.Time) ([]StatusAgg, error) {
	if s.orderProv == nil {
		return nil, nil
	}
	return s.orderProv.SumByStatus(ctx, storeID, typ, from, to)
}

// DeviceDistribution 设备状态分布
func (s *Service) DeviceDistribution(ctx context.Context, storeID *uint64) ([]DeviceStatusAgg, error) {
	if s.deviceProv == nil {
		return nil, nil
	}
	return s.deviceProv.Aggregate(ctx, storeID)
}

// TopStores 门店排行(按消费订单数降序, 限 limit 条)
func (s *Service) TopStores(ctx context.Context, storeID *uint64, from, to time.Time, limit int) ([]TopItem, error) {
	if s.orderProv == nil {
		return nil, nil
	}
	return s.orderProv.TopStores(ctx, storeID, TypeConsume, from, to, limit)
}

// TopDevices 设备排行(按消费订单数降序, 限 limit 条)
func (s *Service) TopDevices(ctx context.Context, storeID *uint64, from, to time.Time, limit int) ([]TopItem, error) {
	if s.orderProv == nil {
		return nil, nil
	}
	return s.orderProv.TopDevices(ctx, storeID, TypeConsume, from, to, limit)
}
