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

func NewOrderStatsProvider(s *orderservice.Service) *orderStatsAdapter {
	return &orderStatsAdapter{svc: s}
}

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

// memberStatsAdapter 适配 user.Service -> statistics.MemberStatsProvider
type memberStatsAdapter struct {
	svc *userservice.Service
}

func NewMemberStatsProvider(s *userservice.Service) *memberStatsAdapter {
	return &memberStatsAdapter{svc: s}
}

func (a *memberStatsAdapter) CountNew(ctx context.Context, storeID *uint64, from, to time.Time) (int64, error) {
	return a.svc.CountNew(ctx, storeID, from, to)
}

// deviceStatsAdapter 适配 device.Service -> statistics.DeviceStatsProvider
type deviceStatsAdapter struct {
	svc *devservice.Service
}

func NewDeviceStatsProvider(s *devservice.Service) *deviceStatsAdapter {
	return &deviceStatsAdapter{svc: s}
}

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
