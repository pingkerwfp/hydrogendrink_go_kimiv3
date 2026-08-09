// Package domain 定义门店模块的实体与状态枚举。
package domain

import "time"

// Store 门店实体
// 注: 经纬度/分账比例用 float64, GORM 自动映射 DECIMAL 列;
// 金额类字段才用 int64(分) 避免浮点误差, 这里均为非资金量
type Store struct {
	ID        uint64    `json:"id"`
	Name      string    `json:"name"`
	Province  string    `json:"province"`
	City      string    `json:"city"`
	Address   string    `json:"address"`
	Lng       float64   `json:"lng"`                  // 经度
	Lat       float64   `json:"lat"`                  // 纬度
	ManagerID *uint64   `json:"manager_id,omitempty"` // 店长 admin_id
	ShareRate float64   `json:"share_rate"`           // 分账比例 0~1
	Status    int8      `json:"status"`               // 1营业 0停用
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// 门店营业状态枚举
const (
	StoreStatusOpen   int8 = 1 // 营业中: 下拉可选/可下单
	StoreStatusClosed int8 = 0 // 停用: 不对外暴露
)
