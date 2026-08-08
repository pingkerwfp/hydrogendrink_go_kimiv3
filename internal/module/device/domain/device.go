package domain

import "time"

// Device 设备实体
type Device struct {
	ID          uint64
	SN          string
	Name        string
	StoreID     *uint64
	Model       string
	FirmwareVer string
	Online      bool
	Status      int8 // 1正常 2故障 3维护
	LastOnline  *time.Time
	Secret      string
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

const (
	DeviceStatusNormal int8 = 1
	DeviceStatusFault  int8 = 2
	DeviceStatusMaint  int8 = 3
)

// DeviceStatusLog 设备遥测数据(温度/压力/水位等)
type DeviceStatusLog struct {
	ID         uint64
	DeviceID   uint64
	Metric     string // temperature / pressure / water_level
	Value      string
	ReportedAt time.Time
}
