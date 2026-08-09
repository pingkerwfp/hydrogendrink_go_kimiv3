package app

import (
	"context"

	userservice "hydrogen-drink/water-server/internal/module/user/service"
	walletservice "hydrogen-drink/water-server/internal/module/wallet/service"
)

// memberOpenIDResolver 适配器: user.Service 提供 openid 给 payment
type memberOpenIDResolver struct {
	userSvc *userservice.Service
}

// NewMemberOpenIDResolver 包装 user.Service 为 payment.OpenIDResolver
func NewMemberOpenIDResolver(u *userservice.Service) *memberOpenIDResolver {
	return &memberOpenIDResolver{userSvc: u}
}

// OpenID 根据 memberID 查询并返回 openid, 用户不存在时返回空串
func (a *memberOpenIDResolver) OpenID(ctx context.Context, memberID uint64) (string, error) {
	m, err := a.userSvc.FindByID(ctx, memberID)
	if err != nil || m == nil {
		return "", err
	}
	return m.OpenID, nil
}

// walletInitializer 适配器: wallet.Service 实现 user.WalletInitializer
type walletInitializer struct {
	svc *walletservice.Service
}

// NewWalletInitializer 包装 wallet.Service 为 user.WalletInitializer
func NewWalletInitializer(w *walletservice.Service) *walletInitializer {
	return &walletInitializer{svc: w}
}

// InitWallet 为新注册会员初始化钱包账户
func (a *walletInitializer) InitWallet(ctx context.Context, memberID uint64) error {
	return a.svc.InitWallet(ctx, memberID)
}
