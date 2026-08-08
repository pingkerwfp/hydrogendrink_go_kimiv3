package service

import (
	"context"

	"hydrogen-drink/water-server/internal/module/product/domain"
	"hydrogen-drink/water-server/internal/module/product/repo"
	"hydrogen-drink/water-server/internal/pkg/errcode"
)

// DeviceStoreResolver device 模块提供的设备归属查询(避免跨模块 import repo)
type DeviceStoreResolver interface {
	GetForOrder(ctx context.Context, deviceID uint64) (storeID uint64, online bool, err error)
}

type Service struct {
	repo   *repo.ProductRepo
	devRes DeviceStoreResolver
}

func New(r *repo.ProductRepo) *Service { return &Service{repo: r} }

func (s *Service) SetDeviceResolver(d DeviceStoreResolver) { s.devRes = d }

// ResolveForStore 服务端定价解析 (实现 order.PriceResolver 接口)
// 规则: 门店覆盖价优先, 无覆盖用平台标准价; 商品须上架且门店在售
func (s *Service) ResolveForStore(ctx context.Context, storeID, productID uint64) (price int64, waterType int8, volume int, err error) {
	p, err := s.repo.FindByID(ctx, productID)
	if err != nil {
		return 0, 0, 0, err
	}
	if p == nil {
		return 0, 0, 0, errcode.ErrProductNotFound
	}
	if p.Status != domain.StatusOnShelf {
		return 0, 0, 0, errcode.ErrProductOffShelf
	}
	price = p.Price
	sp, err := s.repo.FindStorePrice(ctx, storeID, productID)
	if err != nil {
		return 0, 0, 0, err
	}
	if sp != nil {
		if sp.Status != domain.StorePriceOn {
			return 0, 0, 0, errcode.ErrProductOffShelf
		}
		price = sp.Price
	}
	return price, int8(p.WaterType), p.Volume, nil
}

// ProductItem mp 取水页价格项(已按门店解析后的最终价)
type ProductItem struct {
	ProductID uint64 `json:"product_id"`
	Name      string `json:"name"`
	WaterType int8   `json:"water_type"`
	Volume    int    `json:"volume"`
	Price     int64  `json:"price"`
}

// ListForDevice mp 取水页: 按设备归属门店解析可购商品及价格
func (s *Service) ListForDevice(ctx context.Context, deviceID uint64) ([]ProductItem, error) {
	if s.devRes == nil {
		return nil, errcode.ErrInternal
	}
	storeID, _, err := s.devRes.GetForOrder(ctx, deviceID)
	if err != nil {
		return nil, err
	}
	return s.ListForStore(ctx, storeID)
}

// ListForStore 某门店的可购商品列表(覆盖价已合并, 门店停售的除外)
func (s *Service) ListForStore(ctx context.Context, storeID uint64) ([]ProductItem, error) {
	ps, err := s.repo.ListOnShelf(ctx)
	if err != nil {
		return nil, err
	}
	sps, err := s.repo.ListStorePrices(ctx, storeID)
	if err != nil {
		return nil, err
	}
	override := make(map[uint64]domain.StorePrice, len(sps))
	for _, sp := range sps {
		override[sp.ProductID] = sp
	}
	items := make([]ProductItem, 0, len(ps))
	for _, p := range ps {
		item := ProductItem{
			ProductID: p.ID, Name: p.Name,
			WaterType: int8(p.WaterType), Volume: p.Volume, Price: p.Price,
		}
		if sp, ok := override[p.ID]; ok {
			if sp.Status != domain.StorePriceOn {
				continue // 门店停售
			}
			item.Price = sp.Price
		}
		items = append(items, item)
	}
	return items, nil
}

// === B端管理 ===

func (s *Service) List(ctx context.Context) ([]domain.Product, error) {
	return s.repo.List(ctx)
}

func (s *Service) Create(ctx context.Context, p *domain.Product) error {
	return s.repo.Create(ctx, p)
}

func (s *Service) Update(ctx context.Context, p *domain.Product) error {
	exist, err := s.repo.FindByID(ctx, p.ID)
	if err != nil {
		return err
	}
	if exist == nil {
		return errcode.ErrProductNotFound
	}
	return s.repo.Update(ctx, p)
}

// SetStorePrice 设置门店覆盖价(需商品已存在)
func (s *Service) SetStorePrice(ctx context.Context, storeID, productID uint64, price int64, status int8) error {
	exist, err := s.repo.FindByID(ctx, productID)
	if err != nil {
		return err
	}
	if exist == nil {
		return errcode.ErrProductNotFound
	}
	return s.repo.UpsertStorePrice(ctx, &domain.StorePrice{
		StoreID: storeID, ProductID: productID, Price: price, Status: status,
	})
}

func (s *Service) StorePrices(ctx context.Context, storeID uint64) ([]domain.StorePrice, error) {
	return s.repo.ListStorePrices(ctx, storeID)
}
