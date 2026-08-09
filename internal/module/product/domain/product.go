// Package domain 定义商品模块的实体、出水类型与上下架/门店售卖状态枚举。
package domain

import "time"

// WaterType 出水类型
type WaterType int8

// 出水类型枚举(与设备出水指令对应)
const (
	WaterHot  WaterType = 1 // 热水
	WaterWarm WaterType = 2 // 温水
	WaterCold WaterType = 3 // 冷水
)

// 商品上下架状态
const (
	StatusOnShelf  int8 = 1 // 上架: 可被下单
	StatusOffShelf int8 = 0 // 下架: 拒绝下单
)

// 门店售卖状态
const (
	StorePriceOn  int8 = 1 // 门店在售
	StorePriceOff int8 = 0 // 门店停售(覆盖价维度)
)

// Product 出水商品(平台标准价)
type Product struct {
	ID        uint64    `json:"id"`
	Name      string    `json:"name"`
	WaterType WaterType `json:"water_type"`
	Volume    int       `json:"volume"`     // 出水量ml
	Price     int64     `json:"price"`      // 标准售价(分)
	TimesCost int64     `json:"times_cost"` // 单次消耗次数(默认1)
	Status    int8      `json:"status"`
	Sort      int       `json:"sort"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// StorePrice 门店价格覆盖(优先级高于标准价)
type StorePrice struct {
	ID        uint64    `json:"id"`
	StoreID   uint64    `json:"store_id"`
	ProductID uint64    `json:"product_id"`
	Price     int64     `json:"price"` // 门店售价(分)
	Status    int8      `json:"status"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}
