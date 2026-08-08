package domain

import "time"

// Member 会员实体
type Member struct {
	ID        uint64
	OpenID    string
	UnionID   string
	Mobile    string
	Nickname  string
	Avatar    string
	StoreID   *uint64
	Status    int8 // 1正常 0禁用
	CreatedAt time.Time
	UpdatedAt time.Time
}

const (
	MemberStatusNormal int8 = 1
	MemberStatusBanned int8 = 0
)
