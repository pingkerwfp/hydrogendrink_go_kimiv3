// Package repo 实现门店模块的数据持久化, 基于 GORM 映射 store 表。
package repo

import (
	"context"
	"errors"
	"time"

	"hydrogen-drink/water-server/internal/module/store/domain"

	"gorm.io/gorm"
)

// StoreModel 门店表 GORM 模型
type StoreModel struct {
	ID        uint64  `gorm:"primaryKey"`
	Name      string  `gorm:"size:64;not null"`
	Province  string  `gorm:"size:32"`
	City      string  `gorm:"size:32"`
	Address   string  `gorm:"size:255"`
	Lng       float64 `gorm:"type:decimal(10,6)"`
	Lat       float64 `gorm:"type:decimal(10,6)"`
	ManagerID *uint64 `gorm:"index"`
	ShareRate float64 `gorm:"type:decimal(4,3);not null;default:0.000"`
	Status    int8    `gorm:"not null;default:1;index"`
	CreatedAt time.Time
	UpdatedAt time.Time
}

// TableName 指定门店表名
func (StoreModel) TableName() string { return "store" }

// StoreRepo 门店数据访问对象
type StoreRepo struct {
	db *gorm.DB
}

// NewStoreRepo 构造门店 repo, 注入 GORM DB。
func NewStoreRepo(db *gorm.DB) *StoreRepo { return &StoreRepo{db: db} }

func (r *StoreRepo) toModel(s *domain.Store) StoreModel {
	return StoreModel{
		ID: s.ID, Name: s.Name, Province: s.Province, City: s.City, Address: s.Address,
		Lng: s.Lng, Lat: s.Lat, ManagerID: s.ManagerID, ShareRate: s.ShareRate,
		Status: s.Status, CreatedAt: s.CreatedAt, UpdatedAt: s.UpdatedAt,
	}
}

func (r *StoreRepo) fromModel(m StoreModel) domain.Store {
	return domain.Store{
		ID: m.ID, Name: m.Name, Province: m.Province, City: m.City, Address: m.Address,
		Lng: m.Lng, Lat: m.Lat, ManagerID: m.ManagerID, ShareRate: m.ShareRate,
		Status: m.Status, CreatedAt: m.CreatedAt, UpdatedAt: m.UpdatedAt,
	}
}

// Create 新建门店, 回写主键与时间戳到实体。
func (r *StoreRepo) Create(ctx context.Context, s *domain.Store) error {
	m := r.toModel(s)
	if err := r.db.WithContext(ctx).Create(&m).Error; err != nil {
		return err
	}
	s.ID = m.ID
	s.CreatedAt = m.CreatedAt
	s.UpdatedAt = m.UpdatedAt
	return nil
}

// FindByID 按主键查询门店, 未找到返回 (nil, nil)。
func (r *StoreRepo) FindByID(ctx context.Context, id uint64) (*domain.Store, error) {
	var m StoreModel
	err := r.db.WithContext(ctx).Where("id = ?", id).First(&m).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	s := r.fromModel(m)
	return &s, nil
}

// Update 更新门店基础信息(全字段覆盖式更新)。
func (r *StoreRepo) Update(ctx context.Context, s *domain.Store) error {
	return r.db.WithContext(ctx).Model(&StoreModel{}).Where("id = ?", s.ID).
		Updates(map[string]any{
			"name":       s.Name,
			"province":   s.Province,
			"city":       s.City,
			"address":    s.Address,
			"lng":        s.Lng,
			"lat":        s.Lat,
			"manager_id": s.ManagerID,
			"share_rate": s.ShareRate,
			"status":     s.Status,
			"updated_at": time.Now(),
		}).Error
}

// UpdateStatus 更新门店营业状态(营业/停用)。
func (r *StoreRepo) UpdateStatus(ctx context.Context, id uint64, status int8) error {
	return r.db.WithContext(ctx).Model(&StoreModel{}).Where("id = ?", id).
		Updates(map[string]any{"status": status, "updated_at": time.Now()}).Error
}

// List 按名称关键词与状态分页查询门店列表, 返回总数与当前页数据。
func (r *StoreRepo) List(ctx context.Context, page, size int, keyword string, status *int8) (int64, []domain.Store, error) {
	q := r.db.WithContext(ctx).Model(&StoreModel{})
	if keyword != "" {
		q = q.Where("name LIKE ?", "%"+keyword+"%")
	}
	if status != nil {
		q = q.Where("status = ?", *status)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return 0, nil, err
	}
	var ms []StoreModel
	if err := q.Order("id DESC").
		Offset((page - 1) * size).Limit(size).Find(&ms).Error; err != nil {
		return 0, nil, err
	}
	out := make([]domain.Store, 0, len(ms))
	for _, m := range ms {
		out = append(out, r.fromModel(m))
	}
	return total, out, nil
}

// Delete 删除门店(有设备/订单关联时由 DB 外键或上层约束)
func (r *StoreRepo) Delete(ctx context.Context, id uint64) error {
	return r.db.WithContext(ctx).Where("id = ?", id).Delete(&StoreModel{}).Error
}

// ListAll 营业中门店(下拉选择用, 不分页)
func (r *StoreRepo) ListAll(ctx context.Context) ([]domain.Store, error) {
	var ms []StoreModel
	err := r.db.WithContext(ctx).Where("status = ?", domain.StoreStatusOpen).
		Order("id ASC").Find(&ms).Error
	if err != nil {
		return nil, err
	}
	out := make([]domain.Store, 0, len(ms))
	for _, m := range ms {
		out = append(out, r.fromModel(m))
	}
	return out, nil
}
