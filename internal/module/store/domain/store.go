package domain

import "time"

// Store 门店实体
// 注: 经纬度/分账比例用 float64, GORM 自动映射 DECIMAL 列;
// 金额类字段才用 int64(分) 避免浮点误差, 这里均为非资金量
type Store struct {
	ID        uint64
	Name      string
	Province  string
	City      string
	Address   string
	Lng       float64 // 经度
	Lat       float64 // 纬度
	ManagerID *uint64 // 店长 admin_id
	ShareRate float64 // 分账比例 0~1
	Status    int8    // 1营业 0停用
	CreatedAt time.Time
	UpdatedAt time.Time
}

const (
	StoreStatusOpen   int8 = 1
	StoreStatusClosed int8 = 0
)
