package repo

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"
	"hydrogen-drink/water-server/internal/module/product/domain"
)

type ProductModel struct {
	ID        uint64 `gorm:"primaryKey"`
	Name      string `gorm:"size:64;not null"`
	WaterType int8   `gorm:"not null;uniqueIndex:uk_type_volume,priority:1"`
	Volume    int    `gorm:"not null;uniqueIndex:uk_type_volume,priority:2"`
	Price     int64  `gorm:"not null"`
	Status    int8   `gorm:"not null;default:1"`
	Sort      int    `gorm:"not null;default:0"`
	CreatedAt time.Time
	UpdatedAt time.Time
}

func (ProductModel) TableName() string { return "product" }

type StoreProductModel struct {
	ID        uint64 `gorm:"primaryKey"`
	StoreID   uint64 `gorm:"not null;uniqueIndex:uk_store_product,priority:1"`
	ProductID uint64 `gorm:"not null;uniqueIndex:uk_store_product,priority:2"`
	Price     int64  `gorm:"not null"`
	Status    int8   `gorm:"not null;default:1"`
	CreatedAt time.Time
	UpdatedAt time.Time
}

func (StoreProductModel) TableName() string { return "store_product" }

type ProductRepo struct {
	db *gorm.DB
}

func NewProductRepo(db *gorm.DB) *ProductRepo { return &ProductRepo{db: db} }

func (r *ProductRepo) FindByID(ctx context.Context, id uint64) (*domain.Product, error) {
	var m ProductModel
	err := r.db.WithContext(ctx).Where("id = ?", id).First(&m).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	p := productFromModel(m)
	return &p, nil
}

// List B端全量列表(含下架)
func (r *ProductRepo) List(ctx context.Context) ([]domain.Product, error) {
	var ms []ProductModel
	if err := r.db.WithContext(ctx).Order("sort ASC, id ASC").Find(&ms).Error; err != nil {
		return nil, err
	}
	out := make([]domain.Product, 0, len(ms))
	for _, m := range ms {
		out = append(out, productFromModel(m))
	}
	return out, nil
}

// ListOnShelf 上架商品(按排序)
func (r *ProductRepo) ListOnShelf(ctx context.Context) ([]domain.Product, error) {
	var ms []ProductModel
	if err := r.db.WithContext(ctx).Where("status = ?", domain.StatusOnShelf).
		Order("sort ASC, id ASC").Find(&ms).Error; err != nil {
		return nil, err
	}
	out := make([]domain.Product, 0, len(ms))
	for _, m := range ms {
		out = append(out, productFromModel(m))
	}
	return out, nil
}

func (r *ProductRepo) Create(ctx context.Context, p *domain.Product) error {
	m := productToModel(p)
	if err := r.db.WithContext(ctx).Create(&m).Error; err != nil {
		return err
	}
	p.ID = m.ID
	p.CreatedAt = m.CreatedAt
	p.UpdatedAt = m.UpdatedAt
	return nil
}

func (r *ProductRepo) Update(ctx context.Context, p *domain.Product) error {
	return r.db.WithContext(ctx).Model(&ProductModel{}).Where("id = ?", p.ID).
		Updates(map[string]any{
			"name":       p.Name,
			"water_type": int8(p.WaterType),
			"volume":     p.Volume,
			"price":      p.Price,
			"status":     p.Status,
			"sort":       p.Sort,
			"updated_at": time.Now(),
		}).Error
}

// FindStorePrice 查门店覆盖价, 无覆盖返回 nil
func (r *ProductRepo) FindStorePrice(ctx context.Context, storeID, productID uint64) (*domain.StorePrice, error) {
	var m StoreProductModel
	err := r.db.WithContext(ctx).
		Where("store_id = ? AND product_id = ?", storeID, productID).First(&m).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	sp := storePriceFromModel(m)
	return &sp, nil
}

func (r *ProductRepo) ListStorePrices(ctx context.Context, storeID uint64) ([]domain.StorePrice, error) {
	var ms []StoreProductModel
	if err := r.db.WithContext(ctx).Where("store_id = ?", storeID).Find(&ms).Error; err != nil {
		return nil, err
	}
	out := make([]domain.StorePrice, 0, len(ms))
	for _, m := range ms {
		out = append(out, storePriceFromModel(m))
	}
	return out, nil
}

// UpsertStorePrice 设置/更新门店覆盖价(靠 uk_store_product 唯一键)
func (r *ProductRepo) UpsertStorePrice(ctx context.Context, sp *domain.StorePrice) error {
	m := storePriceToModel(sp)
	return r.db.WithContext(ctx).
		Where("store_id = ? AND product_id = ?", sp.StoreID, sp.ProductID).
		Assign(map[string]any{
			"price":      sp.Price,
			"status":     sp.Status,
			"updated_at": time.Now(),
		}).
		FirstOrCreate(&m).Error
}

func productToModel(p *domain.Product) ProductModel {
	return ProductModel{
		ID: p.ID, Name: p.Name, WaterType: int8(p.WaterType), Volume: p.Volume,
		Price: p.Price, Status: p.Status, Sort: p.Sort,
		CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt,
	}
}

func productFromModel(m ProductModel) domain.Product {
	return domain.Product{
		ID: m.ID, Name: m.Name, WaterType: domain.WaterType(m.WaterType), Volume: m.Volume,
		Price: m.Price, Status: m.Status, Sort: m.Sort,
		CreatedAt: m.CreatedAt, UpdatedAt: m.UpdatedAt,
	}
}

func storePriceToModel(sp *domain.StorePrice) StoreProductModel {
	return StoreProductModel{
		ID: sp.ID, StoreID: sp.StoreID, ProductID: sp.ProductID,
		Price: sp.Price, Status: sp.Status,
		CreatedAt: sp.CreatedAt, UpdatedAt: sp.UpdatedAt,
	}
}

func storePriceFromModel(m StoreProductModel) domain.StorePrice {
	return domain.StorePrice{
		ID: m.ID, StoreID: m.StoreID, ProductID: m.ProductID,
		Price: m.Price, Status: m.Status,
		CreatedAt: m.CreatedAt, UpdatedAt: m.UpdatedAt,
	}
}
