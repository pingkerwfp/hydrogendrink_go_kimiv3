// Package domain 定义系统模块的领域实体: 管理员、角色、权限、操作日志、登录日志。
package domain

import "time"

// Admin 后台管理员
type Admin struct {
	ID        uint64
	Username  string
	Password  string // bcrypt
	RealName  string
	Mobile    string  // 手机号, 唯一, 允许空
	StoreID   *uint64 // 数据范围: nil=全平台
	Status    int8    // 1正常 0禁用
	LastLogin *time.Time
	CreatedAt time.Time
	UpdatedAt time.Time
}

// 管理员状态枚举。
const (
	AdminStatusNormal int8 = 1 // 正常
	AdminStatusBanned int8 = 0 // 禁用
)

// Role 角色实体, 含数据范围(决定可见数据边界)。
type Role struct {
	ID        uint64
	Code      string
	Name      string
	DataScope int8 // 1全部 2本店 3本人
}

// RoleSuperAdmin 超管角色编码(内置, 禁止编辑与删除)。
const RoleSuperAdmin = "super_admin"

// 角色数据范围枚举(权限控制中用于过滤可见数据)。
const (
	DataScopeAll   int8 = 1 // 全部数据
	DataScopeStore int8 = 2 // 仅本店数据
	DataScopeSelf  int8 = 3 // 仅本人数据
)

// Permission 权限实体, code 为数字编码(域+预留+菜单+子菜单+按钮, 每级3位共15位), level 标识层级。
type Permission struct {
	ID       uint64
	ParentID uint64
	Code     uint64
	Name     string
	Type     int8 // 1菜单 2按钮 3接口
	Level    int8 // 1域 2预留 3菜单 4子菜单 5按钮
	Path     string
}

// 权限类型枚举。
const (
	PermTypeMenu int8 = 1 // 菜单
	PermTypeBtn  int8 = 2 // 按钮
	PermTypeAPI  int8 = 3 // 接口
)

// 权限层级枚举(对应 sys_permission.level)。
const (
	PermLevelDomain   int8 = 1 // 域
	PermLevelReserved int8 = 2 // 预留
	PermLevelMenu     int8 = 3 // 菜单
	PermLevelSubMenu  int8 = 4 // 子菜单
	PermLevelButton   int8 = 5 // 按钮
)

// 菜单位权限编码(与 SQL 种子对齐, 服务端按菜单位做接口级校验)。
// 编码 = 域*10^12 + 预留*10^9 + 菜单*10^6 + 子菜单*10^3 + 按钮
const (
	PermMemberMenu  uint64 = 1000001000000 // 会员管理
	PermDeviceMenu  uint64 = 1000002000000 // 设备管理
	PermOrderMenu   uint64 = 1000003000000 // 订单管理
	PermRefundMenu  uint64 = 1000004000000 // 退款管理
	PermStoreMenu   uint64 = 1000005000000 // 门店管理
	PermProductMenu uint64 = 1000006000000 // 商品管理
	PermStatsMenu   uint64 = 1000007000000 // 统计报表
	PermAdminMenu   uint64 = 1000008000000 // 管理员管理

	// 按钮级权限编码(第5级, 与前端按钮码对齐)。
	// 注意: 服务端 RequirePerm 按菜单位校验(MenuCode 归一后比对),
	// 按钮位编码仅用于前端按钮显隐与编码对齐, 接口校验请用对应的 Perm*Menu。
	PermMemberUpdate uint64 = 1000001001003 // 会员编辑(会员管理→会员列表)
)

// MenuCode 提取权限编码的菜单位编码(保留前3级: 域+预留+菜单, 子菜单位与按钮位清零)。
func MenuCode(code uint64) uint64 { return code / 1000000 * 1000000 }

// IsMenuLevel 判断权限编码是否位于第3级菜单位(域=1预留=0菜单>0)。
func IsMenuLevel(code uint64) bool {
	return code%1000000 == 0 && code/1000000 > 0 && code/1000000000 == 1000
}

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
