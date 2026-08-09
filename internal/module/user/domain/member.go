// Package domain 定义会员领域的实体与状态常量。
package domain

import "time"

// Member 会员实体
type Member struct {
	ID        uint64    `json:"id"`
	OpenID    string    `json:"-"` // 微信凭据不下发
	UnionID   string    `json:"-"`
	Mobile    string    `json:"mobile"`
	Nickname  string    `json:"nickname"`
	Avatar    string    `json:"avatar"`
	StoreID   *uint64   `json:"store_id,omitempty"`
	Status    int8      `json:"status"` // 1正常 0禁用
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// 会员状态枚举。
const (
	MemberStatusNormal int8 = 1 // 正常
	MemberStatusBanned int8 = 0 // 禁用
)
