// Package repo 实现会员实体的持久化(GORM), 提供 CRUD 及统计查询。
package repo

import (
	"context"
	"errors"
	"time"

	"hydrogen-drink/water-server/internal/module/user/domain"

	"gorm.io/gorm"
)

// MemberModel 会员表 user_member 的 ORM 模型。
type MemberModel struct {
	ID        uint64  `gorm:"primaryKey"`
	OpenID    string  `gorm:"uniqueIndex;size:64;not null"`
	UnionID   string  `gorm:"size:64"`
	Mobile    string  `gorm:"size:20;index"`
	Nickname  string  `gorm:"size:64"`
	Avatar    string  `gorm:"size:255"`
	StoreID   *uint64 `gorm:"index"`
	Status    int8    `gorm:"default:1"`
	CreatedAt time.Time
	UpdatedAt time.Time
}

// TableName 指定会员表名。
func (MemberModel) TableName() string { return "user_member" }

// MemberRepo 会员持久化仓储, 封装 GORM 操作。
type MemberRepo struct {
	db *gorm.DB
}

// NewMemberRepo 构造会员仓储。
func NewMemberRepo(db *gorm.DB) *MemberRepo { return &MemberRepo{db: db} }

func (r *MemberRepo) toModel(m *domain.Member) MemberModel {
	return MemberModel{
		ID: m.ID, OpenID: m.OpenID, UnionID: m.UnionID, Mobile: m.Mobile,
		Nickname: m.Nickname, Avatar: m.Avatar, StoreID: m.StoreID, Status: m.Status,
	}
}

func (r *MemberRepo) fromModel(m MemberModel) domain.Member {
	return domain.Member{
		ID: m.ID, OpenID: m.OpenID, UnionID: m.UnionID, Mobile: m.Mobile,
		Nickname: m.Nickname, Avatar: m.Avatar, StoreID: m.StoreID, Status: m.Status,
		CreatedAt: m.CreatedAt, UpdatedAt: m.UpdatedAt,
	}
}

// FindByOpenID 按微信 OpenID 查询会员, 未找到返回 (nil, nil)。
func (r *MemberRepo) FindByOpenID(ctx context.Context, openID string) (*domain.Member, error) {
	var m MemberModel
	err := r.db.WithContext(ctx).Where("open_id = ?", openID).First(&m).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	d := r.fromModel(m)
	return &d, nil
}

// FindByID 按主键查询会员, 未找到返回 (nil, nil)。
func (r *MemberRepo) FindByID(ctx context.Context, id uint64) (*domain.Member, error) {
	var m MemberModel
	err := r.db.WithContext(ctx).Where("id = ?", id).First(&m).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	d := r.fromModel(m)
	return &d, nil
}

// Create 新建会员, 回写主键与时间戳。
func (r *MemberRepo) Create(ctx context.Context, m *domain.Member) error {
	mm := r.toModel(m)
	if err := r.db.WithContext(ctx).Create(&mm).Error; err != nil {
		return err
	}
	m.ID = mm.ID
	m.CreatedAt = mm.CreatedAt
	m.UpdatedAt = mm.UpdatedAt
	return nil
}

// UpdateMobile 更新会员手机号。
func (r *MemberRepo) UpdateMobile(ctx context.Context, id uint64, mobile string) error {
	return r.db.WithContext(ctx).Model(&MemberModel{}).
		Where("id = ?", id).Update("mobile", mobile).Error
}

// AdminUpdate 后台编辑会员资料(昵称/手机号/状态/门店ID, open_id 不可改)。
// 用 map 更新以使零值(status=0 禁用 / storeID=nil 清除门店)也能落库。
func (r *MemberRepo) AdminUpdate(ctx context.Context, id uint64, nickname, mobile string, status int8, storeID *uint64) error {
	updates := map[string]any{
		"nickname": nickname,
		"mobile":   mobile,
		"status":   status,
		"store_id": storeID,
	}
	return r.db.WithContext(ctx).Model(&MemberModel{}).Where("id = ?", id).Updates(updates).Error
}

// List B端会员列表(按门店数据范围过滤, storeID=nil 表示全平台; keyword 模糊匹配昵称/手机号)
func (r *MemberRepo) List(ctx context.Context, storeID *uint64, keyword string, page, size int) (int64, []domain.Member, error) {
	q := r.db.WithContext(ctx).Model(&MemberModel{})
	if storeID != nil {
		q = q.Where("store_id = ?", *storeID)
	}
	if keyword != "" {
		q = q.Where("nickname LIKE ? OR mobile LIKE ?", "%"+keyword+"%", "%"+keyword+"%")
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return 0, nil, err
	}
	var ms []MemberModel
	if err := q.Order("id DESC").Offset((page - 1) * size).Limit(size).Find(&ms).Error; err != nil {
		return 0, nil, err
	}
	out := make([]domain.Member, 0, len(ms))
	for _, m := range ms {
		out = append(out, r.fromModel(m))
	}
	return total, out, nil
}

// CountByRange 统计时间段内新增会员数(报表用)
func (r *MemberRepo) CountByRange(ctx context.Context, storeID *uint64, from, to time.Time) (int64, error) {
	q := r.db.WithContext(ctx).Model(&MemberModel{}).Where("created_at BETWEEN ? AND ?", from, to)
	if storeID != nil {
		q = q.Where("store_id = ?", *storeID)
	}
	var n int64
	return n, q.Count(&n).Error
}
