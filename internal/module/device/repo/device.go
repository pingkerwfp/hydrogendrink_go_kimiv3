package repo

import (
	"context"
	"errors"
	"time"

	"hydrogen-drink/water-server/internal/module/device/domain"
	"gorm.io/gorm"
)

type DeviceModel struct {
	ID          uint64     `gorm:"primaryKey"`
	SN          string     `gorm:"size:64;uniqueIndex"`
	Name        string     `gorm:"size:64"`
	StoreID     *uint64    `gorm:"index"`
	Model       string     `gorm:"size:32"`
	FirmwareVer string     `gorm:"size:32"`
	Online      bool       `gorm:"not null;default:false"`
	Status      int8       `gorm:"not null;default:1"`
	LastOnline  *time.Time
	Secret      string     `gorm:"size:128"`
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

func (DeviceModel) TableName() string { return "device" }

type DeviceStatusLogModel struct {
	ID         uint64    `gorm:"primaryKey"`
	DeviceID   uint64    `gorm:"index:idx_device_time,priority:1"`
	Metric     string    `gorm:"size:32;not null"`
	Value      string    `gorm:"size:32;not null"`
	ReportedAt time.Time `gorm:"index:idx_device_time,priority:2"`
}

func (DeviceStatusLogModel) TableName() string { return "device_status_log" }

type DeviceRepo struct {
	db *gorm.DB
}

func NewDeviceRepo(db *gorm.DB) *DeviceRepo { return &DeviceRepo{db: db} }

func (r *DeviceRepo) toModel(d *domain.Device) DeviceModel {
	return DeviceModel{
		ID: d.ID, SN: d.SN, Name: d.Name, StoreID: d.StoreID, Model: d.Model,
		FirmwareVer: d.FirmwareVer, Online: d.Online, Status: d.Status,
		LastOnline: d.LastOnline, Secret: d.Secret, CreatedAt: d.CreatedAt, UpdatedAt: d.UpdatedAt,
	}
}

func (r *DeviceRepo) fromModel(m DeviceModel) domain.Device {
	return domain.Device{
		ID: m.ID, SN: m.SN, Name: m.Name, StoreID: m.StoreID, Model: m.Model,
		FirmwareVer: m.FirmwareVer, Online: m.Online, Status: m.Status,
		LastOnline: m.LastOnline, Secret: m.Secret, CreatedAt: m.CreatedAt, UpdatedAt: m.UpdatedAt,
	}
}

func (r *DeviceRepo) Create(ctx context.Context, d *domain.Device) error {
	m := r.toModel(d)
	if err := r.db.WithContext(ctx).Create(&m).Error; err != nil {
		return err
	}
	d.ID = m.ID
	d.CreatedAt = m.CreatedAt
	d.UpdatedAt = m.UpdatedAt
	return nil
}

func (r *DeviceRepo) FindBySN(ctx context.Context, sn string) (*domain.Device, error) {
	var m DeviceModel
	err := r.db.WithContext(ctx).Where("sn = ?", sn).First(&m).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	d := r.fromModel(m)
	return &d, nil
}

func (r *DeviceRepo) FindByID(ctx context.Context, id uint64) (*domain.Device, error) {
	var m DeviceModel
	err := r.db.WithContext(ctx).Where("id = ?", id).First(&m).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	d := r.fromModel(m)
	return &d, nil
}

func (r *DeviceRepo) UpdateOnline(ctx context.Context, id uint64, online bool) error {
	now := time.Now()
	var last *time.Time
	if online {
		last = &now
	}
	return r.db.WithContext(ctx).Model(&DeviceModel{}).Where("id = ?", id).
		Updates(map[string]any{
			"online":      online,
			"last_online": last,
			"updated_at":  now,
		}).Error
}

func (r *DeviceRepo) UpdateStatus(ctx context.Context, id uint64, status int8) error {
	return r.db.WithContext(ctx).Model(&DeviceModel{}).Where("id = ?", id).
		Updates(map[string]any{"status": status, "updated_at": time.Now()}).Error
}

func (r *DeviceRepo) BindStore(ctx context.Context, id uint64, storeID uint64) error {
	return r.db.WithContext(ctx).Model(&DeviceModel{}).Where("id = ?", id).
		Update("store_id", storeID).Error
}

func (r *DeviceRepo) List(ctx context.Context, storeID *uint64, page, size int) (int64, []domain.Device, error) {
	q := r.db.WithContext(ctx).Model(&DeviceModel{})
	if storeID != nil {
		q = q.Where("store_id = ?", *storeID)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return 0, nil, err
	}
	var ms []DeviceModel
	if err := q.Order("id DESC").Offset((page - 1) * size).Limit(size).Find(&ms).Error; err != nil {
		return 0, nil, err
	}
	out := make([]domain.Device, 0, len(ms))
	for _, m := range ms {
		out = append(out, r.fromModel(m))
	}
	return total, out, nil
}

func (r *DeviceRepo) InsertStatusLog(ctx context.Context, l *domain.DeviceStatusLog) error {
	m := DeviceStatusLogModel{
		DeviceID: l.DeviceID, Metric: l.Metric, Value: l.Value, ReportedAt: l.ReportedAt,
	}
	if err := r.db.WithContext(ctx).Create(&m).Error; err != nil {
		return err
	}
	l.ID = m.ID
	return nil
}

// StatusAgg 设备状态聚合(统计用)
type StatusAgg struct {
	Online int8
	Status int8
	Count  int64
}

// Aggregate 按在线/状态聚合设备数(大盘用)
func (r *DeviceRepo) Aggregate(ctx context.Context, storeID *uint64) ([]StatusAgg, error) {
	q := r.db.WithContext(ctx).Model(&DeviceModel{}).
		Select("online, status, COUNT(*) as count")
	if storeID != nil {
		q = q.Where("store_id = ?", *storeID)
	}
	var agg []StatusAgg
	err := q.Group("online, status").Scan(&agg).Error
	return agg, err
}
