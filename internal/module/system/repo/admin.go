// Package repo 实现系统模块(管理员/角色/权限/日志)的持久化(GORM)。
package repo

import (
	"context"
	"errors"
	"time"

	"hydrogen-drink/water-server/internal/module/system/domain"

	"gorm.io/gorm"
)

// AdminModel 管理员表 sys_admin 的 ORM 模型。
type AdminModel struct {
	ID       uint64  `gorm:"primaryKey"`
	Username string  `gorm:"size:32;uniqueIndex"`
	Password string  `gorm:"size:128;not null"`
	RealName string  `gorm:"size:32"`
	Mobile   string  `gorm:"size:20;uniqueIndex"`
	StoreID  *uint64 `gorm:"index"`
	// 注意: 不加 default 标签——GORM 对带 default 的零值字段会强制写 DEFAULT 占位符,
	// 导致注册待审核场景的 status=0(禁用)被 DB 默认值覆盖为 1。status 由应用层全权控制。
	Status    int8 `gorm:"not null"`
	LastLogin *time.Time
	CreatedAt time.Time
	UpdatedAt time.Time
}

// TableName 指定管理员表名。
func (AdminModel) TableName() string { return "sys_admin" }

// RoleModel 角色表 sys_role 的 ORM 模型。
type RoleModel struct {
	ID        uint64 `gorm:"primaryKey"`
	Code      string `gorm:"size:32;uniqueIndex"`
	Name      string `gorm:"size:32"`
	DataScope int8   `gorm:"not null;default:1"`
}

// TableName 指定角色表名。
func (RoleModel) TableName() string { return "sys_role" }

// PermissionModel 权限表 sys_permission 的 ORM 模型。
type PermissionModel struct {
	ID       uint64 `gorm:"primaryKey"`
	ParentID uint64 `gorm:"default:0"`
	Code     uint64 `gorm:"uniqueIndex"`
	Name     string `gorm:"size:32"`
	Type     int8   `gorm:"not null"`
	Level    int8   `gorm:"not null"`
	Path     string `gorm:"size:128"`
}

// TableName 指定权限表名。
func (PermissionModel) TableName() string { return "sys_permission" }

// AdminRoleModel 管理员-角色关联表 sys_admin_role 的 ORM 模型(多对多)。
type AdminRoleModel struct {
	AdminID uint64 `gorm:"primaryKey"`
	RoleID  uint64 `gorm:"primaryKey"`
}

// TableName 指定管理员-角色关联表名。
func (AdminRoleModel) TableName() string { return "sys_admin_role" }

// RolePermissionModel 角色-权限关联表 sys_role_permission 的 ORM 模型(多对多)。
type RolePermissionModel struct {
	RoleID       uint64 `gorm:"primaryKey"`
	PermissionID uint64 `gorm:"primaryKey"`
}

// TableName 指定角色-权限关联表名。
func (RolePermissionModel) TableName() string { return "sys_role_permission" }

// OpLogModel 操作日志表 sys_op_log 的 ORM 模型(审计)。
type OpLogModel struct {
	ID        uint64 `gorm:"primaryKey"`
	AdminID   uint64 `gorm:"index"`
	Username  string `gorm:"size:32"`
	Module    string `gorm:"size:32"`
	Action    string `gorm:"size:32"`
	Target    string `gorm:"size:128"`
	Before    string `gorm:"type:text"`
	After     string `gorm:"type:text"`
	IP        string `gorm:"size:64"`
	TraceID   string `gorm:"size:32;index"`
	CreatedAt time.Time
}

// TableName 指定操作日志表名。
func (OpLogModel) TableName() string { return "sys_op_log" }

// LoginLogModel 登录日志表 sys_login_log 的 ORM 模型。
type LoginLogModel struct {
	ID        uint64 `gorm:"primaryKey"`
	AdminID   uint64 `gorm:"index"`
	Username  string `gorm:"size:32"`
	IP        string `gorm:"size:64"`
	UA        string `gorm:"size:255"`
	Success   bool   `gorm:"not null"`
	Msg       string `gorm:"size:255"`
	CreatedAt time.Time
}

// TableName 指定登录日志表名。
func (LoginLogModel) TableName() string { return "sys_login_log" }

// AdminRepo 系统模块持久化仓储, 封装管理员/权限/日志的 GORM 操作。
type AdminRepo struct {
	db *gorm.DB
}

// NewAdminRepo 构造系统模块仓储。
func NewAdminRepo(db *gorm.DB) *AdminRepo { return &AdminRepo{db: db} }

// FindByUsername 按用户名查询管理员, 未找到返回 (nil, nil)。
func (r *AdminRepo) FindByUsername(ctx context.Context, username string) (*domain.Admin, error) {
	var m AdminModel
	err := r.db.WithContext(ctx).Where("username = ?", username).First(&m).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &domain.Admin{
		ID: m.ID, Username: m.Username, Password: m.Password, RealName: m.RealName,
		Mobile: m.Mobile, StoreID: m.StoreID, Status: m.Status, LastLogin: m.LastLogin,
		CreatedAt: m.CreatedAt, UpdatedAt: m.UpdatedAt,
	}, nil
}

// FindByID 按主键查询管理员, 未找到返回 (nil, nil)。
func (r *AdminRepo) FindByID(ctx context.Context, id uint64) (*domain.Admin, error) {
	var m AdminModel
	err := r.db.WithContext(ctx).Where("id = ?", id).First(&m).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &domain.Admin{
		ID: m.ID, Username: m.Username, Password: m.Password, RealName: m.RealName,
		Mobile: m.Mobile, StoreID: m.StoreID, Status: m.Status, LastLogin: m.LastLogin,
		CreatedAt: m.CreatedAt, UpdatedAt: m.UpdatedAt,
	}, nil
}

// FindByMobile 按手机号查询管理员, 未找到返回 (nil, nil)。
func (r *AdminRepo) FindByMobile(ctx context.Context, mobile string) (*domain.Admin, error) {
	var m AdminModel
	err := r.db.WithContext(ctx).Where("mobile = ?", mobile).First(&m).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &domain.Admin{
		ID: m.ID, Username: m.Username, Password: m.Password, RealName: m.RealName,
		Mobile: m.Mobile, StoreID: m.StoreID, Status: m.Status, LastLogin: m.LastLogin,
		CreatedAt: m.CreatedAt, UpdatedAt: m.UpdatedAt,
	}, nil
}

// UpdateLastLogin 更新管理员最后登录时间为当前时刻。
func (r *AdminRepo) UpdateLastLogin(ctx context.Context, id uint64) error {
	now := time.Now()
	return r.db.WithContext(ctx).Model(&AdminModel{}).Where("id = ?", id).
		Update("last_login", now).Error
}

// List 管理员分页列表(keyword 模糊匹配用户名/姓名; adminType 区分平台/门店员工)
//   - adminType="platform": 绑定 super_admin/platform_ops 角色的账号(平台管理员)
//   - adminType="store": 绑定 store_admin/store_staff 角色或无角色(待审核)的账号(门店员工)
//   - adminType="": 不过滤, 返回全部
//   - storeID != nil: 按所属门店过滤(待审核账号 store_id 为 NULL, 仅在不按门店过滤时出现)
//   - status != nil: 按启用状态过滤(0禁用/1正常; 门店员工页用于筛选待审核账号)
func (r *AdminRepo) List(ctx context.Context, keyword, adminType string, storeID *uint64, status *int8, page, size int) (int64, []*domain.Admin, error) {
	q := r.db.WithContext(ctx).Model(&AdminModel{})
	if keyword != "" {
		q = q.Where("username LIKE ? OR real_name LIKE ?", "%"+keyword+"%", "%"+keyword+"%")
	}
	switch adminType {
	case "platform":
		q = q.Where("id IN (SELECT ar.admin_id FROM sys_admin_role ar JOIN sys_role r ON r.id=ar.role_id WHERE r.code IN ('super_admin','platform_ops'))")
	case "store":
		q = q.Where("id IN (SELECT ar.admin_id FROM sys_admin_role ar JOIN sys_role r ON r.id=ar.role_id WHERE r.code IN ('store_admin','store_staff')) OR id NOT IN (SELECT admin_id FROM sys_admin_role)")
	}
	if storeID != nil {
		q = q.Where("store_id = ?", *storeID)
	}
	if status != nil {
		q = q.Where("status = ?", *status)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return 0, nil, err
	}
	var ms []AdminModel
	if err := q.Order("id").Offset((page - 1) * size).Limit(size).Find(&ms).Error; err != nil {
		return 0, nil, err
	}
	out := make([]*domain.Admin, 0, len(ms))
	for _, m := range ms {
		out = append(out, &domain.Admin{
			ID: m.ID, Username: m.Username, RealName: m.RealName,
			Mobile: m.Mobile, StoreID: m.StoreID, Status: m.Status, LastLogin: m.LastLogin,
			CreatedAt: m.CreatedAt, UpdatedAt: m.UpdatedAt,
		})
	}
	return total, out, nil
}

// Create 新增管理员, 成功后回写自增 ID 到 admin。
// mobile 唯一索引(uk_mobile)允许多个 NULL 但不允许重复空串, 故 mobile 为空时省略该字段,
// 让 DB 走默认值 NULL, 避免后台直接新增(不带手机号)时第二条记录触发唯一冲突。
// 注意: status 零值(0=禁用, 注册待审核场景)会被 GORM 的 default:1 标签跳过导致落库为 1,
// 故用 Select 显式列出字段强制写入零值。
func (r *AdminRepo) Create(ctx context.Context, admin *domain.Admin) error {
	m := AdminModel{
		Username: admin.Username, Password: admin.Password, RealName: admin.RealName,
		StoreID: admin.StoreID, Status: admin.Status,
	}
	db := r.db.WithContext(ctx)
	if admin.Mobile != "" {
		m.Mobile = admin.Mobile
		db = db.Select("Username", "Password", "RealName", "Mobile", "StoreID", "Status")
	} else {
		db = db.Select("Username", "Password", "RealName", "StoreID", "Status")
	}
	if err := db.Create(&m).Error; err != nil {
		return err
	}
	admin.ID = m.ID
	return nil
}

// StoreOpenExists 校验门店是否存在且营业中(注册申请门店用)。
// 跨模块轻量直查 store 表, 避免 system 模块引入 store 模块依赖。
func (r *AdminRepo) StoreOpenExists(ctx context.Context, id uint64) (bool, error) {
	var cnt int64
	err := r.db.WithContext(ctx).Table("store").Where("id = ? AND status = 1", id).Count(&cnt).Error
	return cnt > 0, err
}

// StoreOption 注册页门店下拉项(仅暴露 id 与名称, 不含分账比例等内部字段)。
type StoreOption struct {
	ID   uint64 `json:"id"`
	Name string `json:"name"`
}

// ListOpenStoreOptions 查询全部营业中门店的 id+name(注册页门店下拉用, 无需登录)。
func (r *AdminRepo) ListOpenStoreOptions(ctx context.Context) ([]StoreOption, error) {
	var out []StoreOption
	err := r.db.WithContext(ctx).Table("store").
		Select("id, name").Where("status = 1").Order("id").Scan(&out).Error
	return out, err
}

// Update 更新管理员基础字段(real_name, status, store_id), store_id 允许置空(全平台)。
func (r *AdminRepo) Update(ctx context.Context, admin *domain.Admin) error {
	return r.db.WithContext(ctx).Model(&AdminModel{}).Where("id = ?", admin.ID).
		Updates(map[string]any{
			"real_name": admin.RealName,
			"status":    admin.Status,
			"store_id":  admin.StoreID,
		}).Error
}

// ResetPassword 重置管理员密码(hash 为 bcrypt 密文)。
func (r *AdminRepo) ResetPassword(ctx context.Context, id uint64, hash string) error {
	return r.db.WithContext(ctx).Model(&AdminModel{}).Where("id = ?", id).
		Update("password", hash).Error
}

// AssignRoles 重新分配管理员角色(事务内先删后插, roleIDs 为空表示清空角色)。
func (r *AdminRepo) AssignRoles(ctx context.Context, adminID uint64, roleIDs []uint64) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("admin_id = ?", adminID).Delete(&AdminRoleModel{}).Error; err != nil {
			return err
		}
		if len(roleIDs) == 0 {
			return nil
		}
		rows := make([]AdminRoleModel, 0, len(roleIDs))
		for _, rid := range roleIDs {
			rows = append(rows, AdminRoleModel{AdminID: adminID, RoleID: rid})
		}
		return tx.Create(&rows).Error
	})
}

// DeleteAdmin 删除管理员(事务内同时清理管理员-角色关联, 调用方需先做保护校验)。
func (r *AdminRepo) DeleteAdmin(ctx context.Context, id uint64) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("admin_id = ?", id).Delete(&AdminRoleModel{}).Error; err != nil {
			return err
		}
		return tx.Where("id = ?", id).Delete(&AdminModel{}).Error
	})
}

// ListRoles 查询全部角色(分配角色下拉用)
func (r *AdminRepo) ListRoles(ctx context.Context) ([]domain.Role, error) {
	var ms []RoleModel
	if err := r.db.WithContext(ctx).Order("id").Find(&ms).Error; err != nil {
		return nil, err
	}
	out := make([]domain.Role, 0, len(ms))
	for _, m := range ms {
		out = append(out, domain.Role{ID: m.ID, Code: m.Code, Name: m.Name, DataScope: m.DataScope})
	}
	return out, nil
}

// FindRoleByID 按主键查询角色, 未找到返回 (nil, nil)。
func (r *AdminRepo) FindRoleByID(ctx context.Context, id uint64) (*domain.Role, error) {
	var m RoleModel
	err := r.db.WithContext(ctx).Where("id = ?", id).First(&m).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &domain.Role{ID: m.ID, Code: m.Code, Name: m.Name, DataScope: m.DataScope}, nil
}

// FindRoleByCode 按角色编码查询角色, 未找到返回 (nil, nil)。
func (r *AdminRepo) FindRoleByCode(ctx context.Context, code string) (*domain.Role, error) {
	var m RoleModel
	err := r.db.WithContext(ctx).Where("code = ?", code).First(&m).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &domain.Role{ID: m.ID, Code: m.Code, Name: m.Name, DataScope: m.DataScope}, nil
}

// CreateRole 新增角色, 成功后回写自增 ID 到 role。
func (r *AdminRepo) CreateRole(ctx context.Context, role *domain.Role) error {
	m := RoleModel{Code: role.Code, Name: role.Name, DataScope: role.DataScope}
	if err := r.db.WithContext(ctx).Create(&m).Error; err != nil {
		return err
	}
	role.ID = m.ID
	return nil
}

// UpdateRole 更新角色基础字段(name, data_scope), code 不可修改。
func (r *AdminRepo) UpdateRole(ctx context.Context, role *domain.Role) error {
	return r.db.WithContext(ctx).Model(&RoleModel{}).Where("id = ?", role.ID).
		Updates(map[string]any{
			"name":       role.Name,
			"data_scope": role.DataScope,
		}).Error
}

// DeleteRole 删除角色(事务内同时清理角色-权限关联, 调用方需先确认无管理员绑定)。
func (r *AdminRepo) DeleteRole(ctx context.Context, id uint64) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("role_id = ?", id).Delete(&RolePermissionModel{}).Error; err != nil {
			return err
		}
		return tx.Where("id = ?", id).Delete(&RoleModel{}).Error
	})
}

// CountAdminsByRole 统计绑定了指定角色的管理员数量(删除角色前校验用)。
func (r *AdminRepo) CountAdminsByRole(ctx context.Context, roleID uint64) (int64, error) {
	var cnt int64
	err := r.db.WithContext(ctx).Model(&AdminRoleModel{}).Where("role_id = ?", roleID).Count(&cnt).Error
	return cnt, err
}

// AdminIDsByRole 查询绑定了指定角色的全部管理员 ID(分配权限后清权限缓存用)。
func (r *AdminRepo) AdminIDsByRole(ctx context.Context, roleID uint64) ([]uint64, error) {
	var ids []uint64
	err := r.db.WithContext(ctx).Model(&AdminRoleModel{}).
		Where("role_id = ?", roleID).Pluck("admin_id", &ids).Error
	if err != nil {
		return nil, err
	}
	return ids, nil
}

// AssignRolePermissions 重新分配角色权限(事务内先删后插, permissionIDs 为空表示清空权限)。
func (r *AdminRepo) AssignRolePermissions(ctx context.Context, roleID uint64, permissionIDs []uint64) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("role_id = ?", roleID).Delete(&RolePermissionModel{}).Error; err != nil {
			return err
		}
		if len(permissionIDs) == 0 {
			return nil
		}
		rows := make([]RolePermissionModel, 0, len(permissionIDs))
		for _, pid := range permissionIDs {
			rows = append(rows, RolePermissionModel{RoleID: roleID, PermissionID: pid})
		}
		return tx.Create(&rows).Error
	})
}

// RolePermissionIDs 查询角色已分配的权限 ID 列表(分配权限回显用)。
func (r *AdminRepo) RolePermissionIDs(ctx context.Context, roleID uint64) ([]uint64, error) {
	var ids []uint64
	err := r.db.WithContext(ctx).Model(&RolePermissionModel{}).
		Where("role_id = ?", roleID).
		Pluck("permission_id", &ids).Error
	return ids, err
}

// ListPermissions 查询全部权限(按 id 排序, 供组装权限树)
func (r *AdminRepo) ListPermissions(ctx context.Context) ([]domain.Permission, error) {
	var ms []PermissionModel
	if err := r.db.WithContext(ctx).Order("id").Find(&ms).Error; err != nil {
		return nil, err
	}
	out := make([]domain.Permission, 0, len(ms))
	for _, m := range ms {
		out = append(out, domain.Permission{
			ID: m.ID, ParentID: m.ParentID, Code: m.Code, Name: m.Name,
			Type: m.Type, Level: m.Level, Path: m.Path,
		})
	}
	return out, nil
}

// PermCodes 查询 admin 的所有权限 code 数字编码 (JOIN admin_role + role_permission + permission)
func (r *AdminRepo) PermCodes(ctx context.Context, adminID uint64) ([]uint64, error) {
	var codes []uint64
	err := r.db.WithContext(ctx).Table("sys_admin_role ar").
		Select("p.code").
		Joins("JOIN sys_role_permission rp ON rp.role_id = ar.role_id").
		Joins("JOIN sys_permission p ON p.id = rp.permission_id").
		Where("ar.admin_id = ?", adminID).
		Scan(&codes).Error
	if err != nil {
		return nil, err
	}
	return codes, nil
}

// RoleCodes 查询 admin 的角色 code 列表
func (r *AdminRepo) RoleCodes(ctx context.Context, adminID uint64) ([]string, error) {
	var codes []string
	err := r.db.WithContext(ctx).Table("sys_admin_role ar").
		Select("ro.code").
		Joins("JOIN sys_role ro ON ro.id = ar.role_id").
		Where("ar.admin_id = ?", adminID).
		Scan(&codes).Error
	if err != nil {
		return nil, err
	}
	return codes, nil
}

// RoleCodesMap 批量查询多个管理员的角色 code 列表(管理员列表页展示用, 避免 N+1 查询)。
func (r *AdminRepo) RoleCodesMap(ctx context.Context, adminIDs []uint64) (map[uint64][]string, error) {
	out := make(map[uint64][]string, len(adminIDs))
	if len(adminIDs) == 0 {
		return out, nil
	}
	type row struct {
		AdminID uint64
		Code    string
	}
	var rows []row
	err := r.db.WithContext(ctx).Table("sys_admin_role ar").
		Select("ar.admin_id, ro.code").
		Joins("JOIN sys_role ro ON ro.id = ar.role_id").
		Where("ar.admin_id IN ?", adminIDs).
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	for _, rw := range rows {
		out[rw.AdminID] = append(out[rw.AdminID], rw.Code)
	}
	return out, nil
}

// Menus 查询 admin 的菜单位(level=3)权限(树形, 这里返回扁平列表由前端组装)
func (r *AdminRepo) Menus(ctx context.Context, adminID uint64) ([]domain.Permission, error) {
	var ms []PermissionModel
	err := r.db.WithContext(ctx).Table("sys_admin_role ar").
		Select("p.*").
		Joins("JOIN sys_role_permission rp ON rp.role_id = ar.role_id").
		Joins("JOIN sys_permission p ON p.id = rp.permission_id").
		Where("ar.admin_id = ? AND p.level = ?", adminID, domain.PermLevelMenu).
		Scan(&ms).Error
	if err != nil {
		return nil, err
	}
	out := make([]domain.Permission, 0, len(ms))
	for _, m := range ms {
		out = append(out, domain.Permission{
			ID: m.ID, ParentID: m.ParentID, Code: m.Code, Name: m.Name,
			Type: m.Type, Level: m.Level, Path: m.Path,
		})
	}
	return out, nil
}

// InsertOpLog 写入一条操作审计日志。
func (r *AdminRepo) InsertOpLog(ctx context.Context, l *domain.OpLog) error {
	m := OpLogModel{
		AdminID: l.AdminID, Username: l.Username, Module: l.Module,
		Action: l.Action, Target: l.Target, Before: l.Before, After: l.After,
		IP: l.IP, TraceID: l.TraceID, CreatedAt: time.Now(),
	}
	return r.db.WithContext(ctx).Create(&m).Error
}

// InsertLoginLog 写入一条登录日志(含成功/失败与原因)。
func (r *AdminRepo) InsertLoginLog(ctx context.Context, l *domain.LoginLog) error {
	m := LoginLogModel{
		AdminID: l.AdminID, Username: l.Username, IP: l.IP, UA: l.UA,
		Success: l.Success, Msg: l.Msg, CreatedAt: time.Now(),
	}
	return r.db.WithContext(ctx).Create(&m).Error
}
