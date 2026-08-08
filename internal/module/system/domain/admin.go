package domain

import "time"

// Admin 后台管理员
type Admin struct {
	ID        uint64
	Username  string
	Password  string // bcrypt
	RealName  string
	StoreID   *uint64 // 数据范围: nil=全平台
	Status    int8    // 1正常 0禁用
	LastLogin *time.Time
	CreatedAt time.Time
	UpdatedAt time.Time
}

const (
	AdminStatusNormal int8 = 1
	AdminStatusBanned int8 = 0
)

type Role struct {
	ID        uint64
	Code      string
	Name      string
	DataScope int8 // 1全部 2本店 3本人
}

const (
	DataScopeAll   int8 = 1
	DataScopeStore int8 = 2
	DataScopeSelf  int8 = 3
)

type Permission struct {
	ID       uint64
	ParentID uint64
	Code     string
	Name     string
	Type     int8 // 1菜单 2按钮 3接口
	Path     string
}

const (
	PermTypeMenu int8 = 1
	PermTypeBtn  int8 = 2
	PermTypeAPI  int8 = 3
)

// OpLog 操作日志(审计)
type OpLog struct {
	ID        uint64
	AdminID   uint64
	Username  string
	Module    string
	Action    string
	Target    string
	Before    string
	After     string
	IP        string
	TraceID   string
	CreatedAt time.Time
}

// LoginLog 登录日志
type LoginLog struct {
	ID        uint64
	AdminID   uint64
	Username  string
	IP        string
	UA        string
	Success   bool
	Msg       string
	CreatedAt time.Time
}
