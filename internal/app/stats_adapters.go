package app

import (
	"context"
	"time"

	devservice "hydrogen-drink/water-server/internal/module/device/service"
	"hydrogen-drink/water-server/internal/module/order/domain"
	orderservice "hydrogen-drink/water-server/internal/module/order/service"
	statservice "hydrogen-drink/water-server/internal/module/statistics/service"
	userservice "hydrogen-drink/water-server/internal/module/user/service"
)

// orderStatsAdapter 适配 order.Service -> statistics.OrderStatsProvider
// 转换 int8 -> domain.OrderType, 转换 repo 聚合类型 -> statistics 聚合类型
type orderStatsAdapter struct {
	svc *orderservice.Service
}

// NewOrderStatsProvider 包装 order.Service 为 statistics.OrderStatsProvider
func NewOrderStatsProvider(s *orderservice.Service) *orderStatsAdapter {
	return &orderStatsAdapter{svc: s}
}

// SumByStatus 按订单状态聚合订单数与金额, 适配器负责类型转换
func (a *orderStatsAdapter) SumByStatus(ctx context.Context, storeID *uint64, typ int8, from, to time.Time) ([]statservice.StatusAgg, error) {
	agg, err := a.svc.SumByStatus(ctx, storeID, domain.OrderType(typ), from, to)
	if err != nil {
		return nil, err
	}
	out := make([]statservice.StatusAgg, 0, len(agg))
	for _, a := range agg {
		out = append(out, statservice.StatusAgg{Status: a.Status, Count: a.Count, Amount: a.Amount})
	}
	return out, nil
}

// DailyAgg 按日聚合订单数与金额, 用于营收趋势图
func (a *orderStatsAdapter) DailyAgg(ctx context.Context, storeID *uint64, typ int8, from, to time.Time) ([]statservice.DailyAgg, error) {
	agg, err := a.svc.DailyAgg(ctx, storeID, domain.OrderType(typ), from, to)
	if err != nil {
		return nil, err
	}
	out := make([]statservice.DailyAgg, 0, len(agg))
	for _, a := range agg {
		out = append(out, statservice.DailyAgg{Day: a.Day, Count: a.Count, Amount: a.Amount})
	}
	return out, nil
}

// TopStores 门店排行聚合, 转换 repo 聚合类型 -> statistics.TopItem(保留 JOIN 出来的门店名)
func (a *orderStatsAdapter) TopStores(ctx context.Context, storeID *uint64, typ int8, from, to time.Time, limit int) ([]statservice.TopItem, error) {
	agg, err := a.svc.TopStores(ctx, storeID, domain.OrderType(typ), from, to, limit)
	if err != nil {
		return nil, err
	}
	out := make([]statservice.TopItem, 0, len(agg))
	for _, a := range agg {
		out = append(out, statservice.TopItem{ID: a.ID, Name: a.Name, Count: a.Count, Amount: a.Amount})
	}
	return out, nil
}

// TopDevices 设备排行聚合, 转换 repo 聚合类型 -> statistics.TopItem(保留 JOIN 出来的设备名)
func (a *orderStatsAdapter) TopDevices(ctx context.Context, storeID *uint64, typ int8, from, to time.Time, limit int) ([]statservice.TopItem, error) {
	agg, err := a.svc.TopDevices(ctx, storeID, domain.OrderType(typ), from, to, limit)
	if err != nil {
		return nil, err
	}
	out := make([]statservice.TopItem, 0, len(agg))
	for _, a := range agg {
		out = append(out, statservice.TopItem{ID: a.ID, Name: a.Name, Count: a.Count, Amount: a.Amount})
	}
	return out, nil
}

// memberStatsAdapter 适配 user.Service -> statistics.MemberStatsProvider
type memberStatsAdapter struct {
	svc *userservice.Service
}

// NewMemberStatsProvider 包装 user.Service 为 statistics.MemberStatsProvider
func NewMemberStatsProvider(s *userservice.Service) *memberStatsAdapter {
	return &memberStatsAdapter{svc: s}
}

// CountNew 统计时间区间内新增会员数
func (a *memberStatsAdapter) CountNew(ctx context.Context, storeID *uint64, from, to time.Time) (int64, error) {
	return a.svc.CountNew(ctx, storeID, from, to)
}

// deviceStatsAdapter 适配 device.Service -> statistics.DeviceStatsProvider
type deviceStatsAdapter struct {
	svc *devservice.Service
}

// NewDeviceStatsProvider 包装 device.Service 为 statistics.DeviceStatsProvider
func NewDeviceStatsProvider(s *devservice.Service) *deviceStatsAdapter {
	return &deviceStatsAdapter{svc: s}
}

// Aggregate 按在线状态与设备状态聚合设备数, 用于大盘设备分布
func (a *deviceStatsAdapter) Aggregate(ctx context.Context, storeID *uint64) ([]statservice.DeviceStatusAgg, error) {
	agg, err := a.svc.Aggregate(ctx, storeID)
	if err != nil {
		return nil, err
	}
	out := make([]statservice.DeviceStatusAgg, 0, len(agg))
	for _, a := range agg {
		out = append(out, statservice.DeviceStatusAgg{Online: a.Online, Status: a.Status, Count: a.Count})
	}
	return out, nil
}

// 编译期断言: 适配器实现接口
var (
	_ statservice.OrderStatsProvider  = (*orderStatsAdapter)(nil)
	_ statservice.MemberStatsProvider = (*memberStatsAdapter)(nil)
	_ statservice.DeviceStatsProvider = (*deviceStatsAdapter)(nil)
)
