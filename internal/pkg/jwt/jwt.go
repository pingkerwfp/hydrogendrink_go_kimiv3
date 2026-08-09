// Package jwt 封装双端(小程序 mp / 后台 admin) JWT 的签发与解析, 基于 HS256。
package jwt

import (
	"errors"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"hydrogen-drink/water-server/internal/pkg/config"
)

// Claims 双端通用: Subject 区分 mp(小程序) / admin(后台)
type Claims struct {
	UID      uint64  `json:"uid"`
	Subject  string  `json:"subject"` // mp | admin
	StoreID  *uint64 `json:"store_id,omitempty"`
	Username string  `json:"username,omitempty"`
	jwt.RegisteredClaims
}

// Manager JWT 管理器, 持有密钥与 access/refresh 两个 TTL
type Manager struct {
	secret     []byte
	accessTTL  time.Duration
	refreshTTL time.Duration
	issuer     string
}

// New 依据配置构造 JWT 管理器
func New(cfg config.JWTConfig) *Manager {
	return &Manager{
		secret:     []byte(cfg.Secret),
		accessTTL:  time.Duration(cfg.AccessTTL) * time.Second,
		refreshTTL: time.Duration(cfg.RefreshTTL) * time.Second,
		issuer:     cfg.Issuer,
	}
}

// Issue 同时签发 access 与 refresh 两个 token, 返回 (access, refresh, err)
// access 携带 store_id/username 用于鉴权; refresh 仅含 uid+subject, 用于换发
func (m *Manager) Issue(uid uint64, subject string, storeID *uint64, username string) (access, refresh string, err error) {
	now := time.Now()
	// access token: 短 TTL, 携带完整业务声明(nbf=iat 防止时钟回拨提前生效)
	access, err = jwt.NewWithClaims(jwt.SigningMethodHS256, Claims{
		UID: uid, Subject: subject, StoreID: storeID, Username: username,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer: m.issuer, ExpiresAt: jwt.NewNumericDate(now.Add(m.accessTTL)),
			IssuedAt: jwt.NewNumericDate(now), NotBefore: jwt.NewNumericDate(now),
		},
	}).SignedString(m.secret)
	if err != nil {
		return
	}
	// refresh token: 长 TTL, 仅最小声明, 不带 store_id/username(换发时重新拉取)
	refresh, err = jwt.NewWithClaims(jwt.SigningMethodHS256, Claims{
		UID: uid, Subject: subject,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer: m.issuer, ExpiresAt: jwt.NewNumericDate(now.Add(m.refreshTTL)),
			IssuedAt: jwt.NewNumericDate(now),
		},
	}).SignedString(m.secret)
	return
}

// Parse 解析并校验 token, 强制 HMAC 算法以防 alg=none 伪造攻击
func (m *Manager) Parse(token string) (*Claims, error) {
	var c Claims
	t, err := jwt.ParseWithClaims(token, &c, func(t *jwt.Token) (any, error) {
		// 校验签名算法必须是 HMAC, 拒绝其它算法避免 alg 混淆攻击
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, errors.New("unexpected signing method")
		}
		return m.secret, nil
	})
	if err != nil {
		return nil, err
	}
	if !t.Valid {
		return nil, errors.New("invalid token")
	}
	return &c, nil
}
