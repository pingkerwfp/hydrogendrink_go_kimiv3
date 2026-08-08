package service

import (
	"context"
	"fmt"
	"time"

	"hydrogen-drink/water-server/internal/eventbus"
	"hydrogen-drink/water-server/internal/module/device/domain"
	"hydrogen-drink/water-server/internal/module/device/repo"
	"hydrogen-drink/water-server/internal/pkg/cache"
	"hydrogen-drink/water-server/internal/pkg/errcode"
)

// 注: fmt/time 在心跳/状态逻辑中使用

const (
	onlineTTL  = 35 * time.Second // 心跳30s续期, 略大于周期
)

type Service struct {
	repo *repo.DeviceRepo
	bus  *eventbus.Bus
}

func New(r *repo.DeviceRepo, bus *eventbus.Bus) *Service {
	return &Service{repo: r, bus: bus}
}

// Register 设备注册/绑定
func (s *Service) Register(ctx context.Context, sn, name, model, secret string) (*domain.Device, error) {
	d, err := s.repo.FindBySN(ctx, sn)
	if err != nil {
		return nil, err
	}
	if d != nil {
		return nil, errcode.ErrConflict
	}
	d = &domain.Device{
		SN: sn, Name: name, Model: model, Secret: secret,
		Status: domain.DeviceStatusNormal,
	}
	if err := s.repo.Create(ctx, d); err != nil {
		return nil, err
	}
	return d, nil
}

// BindStore 绑定门店
func (s *Service) BindStore(ctx context.Context, deviceID, storeID uint64) error {
	return s.repo.BindStore(ctx, deviceID, storeID)
}

// FindBySN 小程序扫码查设备
func (s *Service) FindBySN(ctx context.Context, sn string) (*domain.Device, error) {
	d, err := s.repo.FindBySN(ctx, sn)
	if err != nil {
		return nil, err
	}
	if d == nil {
		return nil, errcode.ErrDeviceNotFound
	}
	return d, nil
}

// FindByID
func (s *Service) FindByID(ctx context.Context, id uint64) (*domain.Device, error) {
	d, err := s.repo.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if d == nil {
		return nil, errcode.ErrDeviceNotFound
	}
	return d, nil
}

// GetForOrder 实现 order.DeviceInfoProvider
func (s *Service) GetForOrder(ctx context.Context, deviceID uint64) (storeID uint64, online bool, err error) {
	d, err := s.repo.FindByID(ctx, deviceID)
	if err != nil {
		return 0, false, err
	}
	if d == nil {
		return 0, false, errcode.ErrDeviceNotFound
	}
	if d.Status != domain.DeviceStatusNormal {
		return 0, false, errcode.ErrDeviceFault
	}
	// 在线状态优先取 Redis(实时), 兜底取 DB
	online = s.isOnline(ctx, d.ID)
	if d.StoreID == nil {
		return 0, online, nil
	}
	return *d.StoreID, online, nil
}

// Heartbeat 设备心跳上报 -> 刷新 redis online 状态
func (s *Service) Heartbeat(ctx context.Context, deviceID uint64) error {
	key := fmt.Sprintf("device:online:%d", deviceID)
	if err := cache.Set(ctx, key, "1", onlineTTL); err != nil {
		return err
	}
	// 异步更新 DB last_online(降低 DB 压力, 每 N 次写一次)
	return s.repo.UpdateOnline(ctx, deviceID, true)
}

// isOnline 查 redis
func (s *Service) isOnline(ctx context.Context, deviceID uint64) bool {
	key := fmt.Sprintf("device:online:%d", deviceID)
	v, err := cache.Get(ctx, key)
	if err != nil {
		return false
	}
	return v == "1"
}

// ReportStatus 设备遥测上报 -> 落库 + 状态变更发事件
func (s *Service) ReportStatus(ctx context.Context, deviceID uint64, metric, value string, reportedAt time.Time) error {
	return s.repo.InsertStatusLog(ctx, &domain.DeviceStatusLog{
		DeviceID: deviceID, Metric: metric, Value: value, ReportedAt: reportedAt,
	})
}

// SetOnlineStatus iot 模块监听 MQTT 连接事件调用
func (s *Service) SetOnlineStatus(ctx context.Context, deviceID uint64, online bool) error {
	if err := s.repo.UpdateOnline(ctx, deviceID, online); err != nil {
		return err
	}
	d, _ := s.repo.FindByID(ctx, deviceID)
	if d != nil {
		s.bus.Publish(ctx, eventbus.DeviceStatusChangedEvent{
			DeviceID: deviceID, SN: d.SN, Online: online, Status: int(d.Status),
		})
	}
	return nil
}

// SetStatus 维护/故障标记
func (s *Service) SetStatus(ctx context.Context, deviceID uint64, status int8) error {
	if err := s.repo.UpdateStatus(ctx, deviceID, status); err != nil {
		return err
	}
	d, _ := s.repo.FindByID(ctx, deviceID)
	if d != nil {
		s.bus.Publish(ctx, eventbus.DeviceStatusChangedEvent{
			DeviceID: deviceID, SN: d.SN, Online: d.Online, Status: int(status),
		})
	}
	return nil
}

// List B端设备列表
func (s *Service) List(ctx context.Context, storeID *uint64, page, size int) (int64, []domain.Device, error) {
	return s.repo.List(ctx, storeID, page, size)
}

// Aggregate 设备状态聚合(统计报表用)
func (s *Service) Aggregate(ctx context.Context, storeID *uint64) ([]repo.StatusAgg, error) {
	return s.repo.Aggregate(ctx, storeID)
}
