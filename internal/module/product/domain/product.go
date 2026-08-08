package domain

import "time"

// WaterType 出水类型
type WaterType int8

const (
	WaterHot  WaterType = 1
	WaterWarm WaterType = 2
	WaterCold WaterType = 3
)

// 商品上下架状态
const (
	StatusOnShelf  int8 = 1
	StatusOffShelf int8 = 0
)

// 门店售卖状态
const (
	StorePriceOn  int8 = 1
	StorePriceOff int8 = 0
)

// Product 出水商品(平台标准价)
type Product struct {
	ID        uint64
	Name      string
	WaterType WaterType
	Volume    int   // 出水量ml
	Price     int64 // 标准售价(分)
	Status    int8
	Sort      int
	CreatedAt time.Time
	UpdatedAt time.Time
}

// StorePrice 门店价格覆盖(优先级高于标准价)
type StorePrice struct {
	ID        uint64
	StoreID   uint64
	ProductID uint64
	Price     int64 // 门店售价(分)
	Status    int8
	CreatedAt time.Time
	UpdatedAt time.Time
}
