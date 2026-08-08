package repo

import (
	"context"
	"errors"
	"time"

	"hydrogen-drink/water-server/internal/module/system/domain"
	"gorm.io/gorm"
)

type AdminModel struct {
	ID        uint64     `gorm:"primaryKey"`
	Username  string     `gorm:"size:32;uniqueIndex"`
	Password  string     `gorm:"size:128;not null"`
	RealName  string     `gorm:"size:32"`
	StoreID   *uint64    `gorm:"index"`
	Status    int8       `gorm:"not null;default:1"`
	LastLogin *time.Time
	CreatedAt time.Time
	UpdatedAt time.Time
}

func (AdminModel) TableName() string { return "sys_admin" }

type RoleModel struct {
	ID        uint64 `gorm:"primaryKey"`
	Code      string `gorm:"size:32;uniqueIndex"`
	Name      string `gorm:"size:32"`
	DataScope int8   `gorm:"not null;default:1"`
}

func (RoleModel) TableName() string { return "sys_role" }

type PermissionModel struct {
	ID       uint64 `gorm:"primaryKey"`
	ParentID uint64 `gorm:"default:0"`
	Code     string `gorm:"size:64;uniqueIndex"`
	Name     string `gorm:"size:32"`
	Type     int8   `gorm:"not null"`
	Path     string `gorm:"size:128"`
}

func (PermissionModel) TableName() string { return "sys_permission" }

type AdminRoleModel struct {
	AdminID uint64 `gorm:"primaryKey"`
	RoleID  uint64 `gorm:"primaryKey"`
}

func (AdminRoleModel) TableName() string { return "sys_admin_role" }

type RolePermissionModel struct {
	RoleID       uint64 `gorm:"primaryKey"`
	PermissionID uint64 `gorm:"primaryKey"`
}

func (RolePermissionModel) TableName() string { return "sys_role_permission" }

type OpLogModel struct {
	ID        uint64    `gorm:"primaryKey"`
	AdminID   uint64    `gorm:"index"`
	Username  string    `gorm:"size:32"`
	Module    string    `gorm:"size:32"`
	Action    string    `gorm:"size:32"`
	Target    string    `gorm:"size:128"`
	Before    string    `gorm:"type:text"`
	After     string    `gorm:"type:text"`
	IP        string    `gorm:"size:64"`
	TraceID   string    `gorm:"size:32;index"`
	CreatedAt time.Time
}

func (OpLogModel) TableName() string { return "sys_op_log" }

type LoginLogModel struct {
	ID        uint64    `gorm:"primaryKey"`
	AdminID   uint64    `gorm:"index"`
	Username  string    `gorm:"size:32"`
	IP        string    `gorm:"size:64"`
	UA        string    `gorm:"size:255"`
	Success   bool      `gorm:"not null"`
	Msg       string    `gorm:"size:255"`
	CreatedAt time.Time
}

func (LoginLogModel) TableName() string { return "sys_login_log" }

type AdminRepo struct {
	db *gorm.DB
}

func NewAdminRepo(db *gorm.DB) *AdminRepo { return &AdminRepo{db: db} }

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
		StoreID: m.StoreID, Status: m.Status, LastLogin: m.LastLogin,
		CreatedAt: m.CreatedAt, UpdatedAt: m.UpdatedAt,
	}, nil
}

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
		StoreID: m.StoreID, Status: m.Status, LastLogin: m.LastLogin,
		CreatedAt: m.CreatedAt, UpdatedAt: m.UpdatedAt,
	}, nil
}

func (r *AdminRepo) UpdateLastLogin(ctx context.Context, id uint64) error {
	now := time.Now()
	return r.db.WithContext(ctx).Model(&AdminModel{}).Where("id = ?", id).
		Update("last_login", now).Error
}

// PermCodes 查询 admin 的所有权限 code (JOIN admin_role + role_permission + permission)
func (r *AdminRepo) PermCodes(ctx context.Context, adminID uint64) ([]string, error) {
	var codes []string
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

// Menus 查询 admin 的菜单权限(树形, 这里返回扁平列表由前端组装)
func (r *AdminRepo) Menus(ctx context.Context, adminID uint64) ([]domain.Permission, error) {
	var ms []PermissionModel
	err := r.db.WithContext(ctx).Table("sys_admin_role ar").
		Select("p.*").
		Joins("JOIN sys_role_permission rp ON rp.role_id = ar.role_id").
		Joins("JOIN sys_permission p ON p.id = rp.permission_id").
		Where("ar.admin_id = ? AND p.type = ?", adminID, domain.PermTypeMenu).
		Scan(&ms).Error
	if err != nil {
		return nil, err
	}
	out := make([]domain.Permission, 0, len(ms))
	for _, m := range ms {
		out = append(out, domain.Permission{
			ID: m.ID, ParentID: m.ParentID, Code: m.Code, Name: m.Name,
			Type: m.Type, Path: m.Path,
		})
	}
	return out, nil
}

func (r *AdminRepo) InsertOpLog(ctx context.Context, l *domain.OpLog) error {
	m := OpLogModel{
		AdminID: l.AdminID, Username: l.Username, Module: l.Module,
		Action: l.Action, Target: l.Target, Before: l.Before, After: l.After,
		IP: l.IP, TraceID: l.TraceID, CreatedAt: time.Now(),
	}
	return r.db.WithContext(ctx).Create(&m).Error
}

func (r *AdminRepo) InsertLoginLog(ctx context.Context, l *domain.LoginLog) error {
	m := LoginLogModel{
		AdminID: l.AdminID, Username: l.Username, IP: l.IP, UA: l.UA,
		Success: l.Success, Msg: l.Msg, CreatedAt: time.Now(),
	}
	return r.db.WithContext(ctx).Create(&m).Error
}
