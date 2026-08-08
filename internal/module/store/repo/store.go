package repo

import (
	"context"
	"errors"
	"time"

	"hydrogen-drink/water-server/internal/module/store/domain"
	"gorm.io/gorm"
)

type StoreModel struct {
	ID        uint64    `gorm:"primaryKey"`
	Name      string    `gorm:"size:64;not null"`
	Province  string    `gorm:"size:32"`
	City      string    `gorm:"size:32"`
	Address   string    `gorm:"size:255"`
	Lng       float64   `gorm:"type:decimal(10,6)"`
	Lat       float64   `gorm:"type:decimal(10,6)"`
	ManagerID *uint64   `gorm:"index"`
	ShareRate float64   `gorm:"type:decimal(4,3);not null;default:0.000"`
	Status    int8      `gorm:"not null;default:1;index"`
	CreatedAt time.Time
	UpdatedAt time.Time
}

func (StoreModel) TableName() string { return "store" }

type StoreRepo struct {
	db *gorm.DB
}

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

func (r *StoreRepo) UpdateStatus(ctx context.Context, id uint64, status int8) error {
	return r.db.WithContext(ctx).Model(&StoreModel{}).Where("id = ?", id).
		Updates(map[string]any{"status": status, "updated_at": time.Now()}).Error
}

func (r *StoreRepo) List(ctx context.Context, page, size int) (int64, []domain.Store, error) {
	var total int64
	if err := r.db.WithContext(ctx).Model(&StoreModel{}).Count(&total).Error; err != nil {
		return 0, nil, err
	}
	var ms []StoreModel
	if err := r.db.WithContext(ctx).Order("id DESC").
		Offset((page - 1) * size).Limit(size).Find(&ms).Error; err != nil {
		return 0, nil, err
	}
	out := make([]domain.Store, 0, len(ms))
	for _, m := range ms {
		out = append(out, r.fromModel(m))
	}
	return total, out, nil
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
