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

type Manager struct {
	secret     []byte
	accessTTL  time.Duration
	refreshTTL time.Duration
	issuer     string
}

func New(cfg config.JWTConfig) *Manager {
	return &Manager{
		secret:     []byte(cfg.Secret),
		accessTTL:  time.Duration(cfg.AccessTTL) * time.Second,
		refreshTTL: time.Duration(cfg.RefreshTTL) * time.Second,
		issuer:     cfg.Issuer,
	}
}

func (m *Manager) Issue(uid uint64, subject string, storeID *uint64, username string) (access, refresh string, err error) {
	now := time.Now()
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
	refresh, err = jwt.NewWithClaims(jwt.SigningMethodHS256, Claims{
		UID: uid, Subject: subject,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer: m.issuer, ExpiresAt: jwt.NewNumericDate(now.Add(m.refreshTTL)),
			IssuedAt: jwt.NewNumericDate(now),
		},
	}).SignedString(m.secret)
	return
}

func (m *Manager) Parse(token string) (*Claims, error) {
	var c Claims
	t, err := jwt.ParseWithClaims(token, &c, func(t *jwt.Token) (any, error) {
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
