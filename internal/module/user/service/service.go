// Package service 实现会员注册/登录/资料等会员领域业务逻辑。
package service

import (
	"context"
	"fmt"
	"time"

	"hydrogen-drink/water-server/internal/module/user/domain"
	"hydrogen-drink/water-server/internal/module/user/repo"
	"hydrogen-drink/water-server/internal/pkg/errcode"
	"hydrogen-drink/water-server/internal/pkg/jwt"
	"hydrogen-drink/water-server/internal/pkg/wechat"
)

// WalletInitializer 钱包模块提供的初始化接口(避免跨模块 import repo)
// 注册会员时同步创建钱包
type WalletInitializer interface {
	InitWallet(ctx context.Context, memberID uint64) error
}

// Service 会员领域服务, 依赖会员仓储、微信客户端、JWT 管理器与钱包初始化接口。
type Service struct {
	memberRepo *repo.MemberRepo
	wx         *wechat.Client
	jwtMgr     *jwt.Manager
	walletInit WalletInitializer
}

// New 构造会员领域 Service。
func New(mr *repo.MemberRepo, wx *wechat.Client, jwtMgr *jwt.Manager, w WalletInitializer) *Service {
	return &Service{memberRepo: mr, wx: wx, jwtMgr: jwtMgr, walletInit: w}
}

// WxLogin 小程序登录, 返回双 token
func (s *Service) WxLogin(ctx context.Context, code string) (access, refresh string, err error) {
	session, err := s.wx.Code2Session(ctx, code)
	if err != nil {
		return "", "", fmt.Errorf("%w: %v", errcode.ErrWxLoginFail, err)
	}
	m, err := s.memberRepo.FindByOpenID(ctx, session.Openid)
	if err != nil {
		return "", "", err
	}
	if m == nil {
		// 新用户注册
		m = &domain.Member{
			OpenID: session.Openid, UnionID: session.Unionid,
			Status: domain.MemberStatusNormal,
		}
		if err := s.memberRepo.Create(ctx, m); err != nil {
			return "", "", err
		}
		// 注册成功 -> 初始化钱包(走接口, 不直接查 wallet 表)
		if s.walletInit != nil {
			_ = s.walletInit.InitWallet(ctx, m.ID)
		}
	}
	if m.Status != domain.MemberStatusNormal {
		return "", "", errcode.ErrUserDisabled
	}
	// 签发双 token: access(短期) + refresh(长期), 角色标识 mp 表示小程序端
	access, refresh, err = s.jwtMgr.Issue(m.ID, "mp", m.StoreID, m.Nickname)
	return
}

// BindMobile 绑定手机号(真实生产应使用微信 getPhoneNumber 解密,这里演示)
func (s *Service) BindMobile(ctx context.Context, memberID uint64, mobile string) error {
	m, err := s.memberRepo.FindByID(ctx, memberID)
	if err != nil {
		return err
	}
	if m == nil {
		return errcode.ErrUserNotFound
	}
	if m.Mobile != "" {
		return errcode.ErrUserMobileBind
	}
	return s.memberRepo.UpdateMobile(ctx, memberID, mobile)
}

// Profile 个人信息
func (s *Service) Profile(ctx context.Context, memberID uint64) (*domain.Member, error) {
	m, err := s.memberRepo.FindByID(ctx, memberID)
	if err != nil {
		return nil, err
	}
	if m == nil {
		return nil, errcode.ErrUserNotFound
	}
	return m, nil
}

// FindByID 供其他模块调用(跨模块同步调用入口)
func (s *Service) FindByID(ctx context.Context, id uint64) (*domain.Member, error) {
	return s.memberRepo.FindByID(ctx, id)
}

// AdminList B端会员列表(按门店数据范围 + 关键词搜索昵称/手机号)
func (s *Service) AdminList(ctx context.Context, storeID *uint64, keyword string, page, size int) (int64, []domain.Member, error) {
	return s.memberRepo.List(ctx, storeID, keyword, page, size)
}

// CountNew 新增会员数(统计报表用)
func (s *Service) CountNew(ctx context.Context, storeID *uint64, from, to time.Time) (int64, error) {
	return s.memberRepo.CountByRange(ctx, storeID, from, to)
}

// AdminUpdate 后台编辑会员资料(昵称/手机号/状态/门店ID, open_id 不可改)。
func (s *Service) AdminUpdate(ctx context.Context, id uint64, nickname, mobile string, status int8, storeID *uint64) error {
	m, err := s.memberRepo.FindByID(ctx, id)
	if err != nil {
		return err
	}
	if m == nil {
		return errcode.ErrUserNotFound
	}
	return s.memberRepo.AdminUpdate(ctx, id, nickname, mobile, status, storeID)
}
