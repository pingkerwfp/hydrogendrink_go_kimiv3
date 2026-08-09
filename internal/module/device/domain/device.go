// Package domain 定义设备模块的实体与状态枚举。
package domain

import "time"

// Device 设备实体
type Device struct {
	ID          uint64     `json:"id"`
	SN          string     `json:"sn"`
	Name        string     `json:"name"`
	StoreID     *uint64    `json:"store_id,omitempty"`
	Model       string     `json:"model"`
	FirmwareVer string     `json:"firmware_ver"`
	Online      bool       `json:"online"`
	Status      int8       `json:"status"` // 1正常 2故障 3维护
	LastOnline  *time.Time `json:"last_online,omitempty"`
	Secret      string     `json:"-"` // 设备密钥不下发
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

// 设备状态枚举
const (
	DeviceStatusNormal int8 = 1 // 正常: 可下单出水
	DeviceStatusFault  int8 = 2 // 故障: 拒绝下单
	DeviceStatusMaint  int8 = 3 // 维护: 暂停服务
)

// DeviceStatusLog 设备遥测数据(温度/压力/水位等)
type DeviceStatusLog struct {
	ID         uint64
	DeviceID   uint64
	Metric     string // temperature / pressure / water_level
	Value      string
	ReportedAt time.Time
}
