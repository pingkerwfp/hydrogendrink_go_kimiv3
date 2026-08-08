package service

import (
	"context"
	"fmt"
	"time"

	"hydrogen-drink/water-server/internal/module/system/domain"
	"hydrogen-drink/water-server/internal/module/system/repo"
	"hydrogen-drink/water-server/internal/pkg/cache"
	"hydrogen-drink/water-server/internal/pkg/errcode"
	"hydrogen-drink/water-server/internal/pkg/jwt"
	"hydrogen-drink/water-server/internal/pkg/logger"
	"go.uber.org/zap"
	"golang.org/x/crypto/bcrypt"
)

type Service struct {
	repo   *repo.AdminRepo
	jwtMgr *jwt.Manager
}

func New(r *repo.AdminRepo, jwtMgr *jwt.Manager) *Service {
	return &Service{repo: r, jwtMgr: jwtMgr}
}

// Login 后台登录
func (s *Service) Login(ctx context.Context, username, password, ip, ua string) (access, refresh string, err error) {
	admin, err := s.repo.FindByUsername(ctx, username)
	if err != nil {
		return "", "", err
	}
	if admin == nil {
		s.recordLogin(ctx, 0, username, ip, ua, false, "admin not found")
		return "", "", errcode.ErrPasswordWrong
	}
	if admin.Status != domain.AdminStatusNormal {
		s.recordLogin(ctx, admin.ID, username, ip, ua, false, "admin banned")
		return "", "", errcode.ErrAdminNotFound
	}
	if err := bcrypt.CompareHashAndPassword([]byte(admin.Password), []byte(password)); err != nil {
		s.recordLogin(ctx, admin.ID, username, ip, ua, false, "password wrong")
		return "", "", errcode.ErrPasswordWrong
	}
	access, refresh, err = s.jwtMgr.Issue(admin.ID, "admin", admin.StoreID, admin.Username)
	if err != nil {
		return "", "", err
	}
	_ = s.repo.UpdateLastLogin(ctx, admin.ID)
	s.recordLogin(ctx, admin.ID, username, ip, ua, true, "")
	// 权限缓存到 redis (TTL 与 access token 同步)
	s.cachePerms(ctx, admin.ID)
	return access, refresh, nil
}

// Logout 退出: 加入黑名单
func (s *Service) Logout(ctx context.Context, token string, exp int64) error {
	ttl := time.Until(time.Unix(exp, 0))
	if ttl > 0 {
		return cache.Set(ctx, fmt.Sprintf("jwt:black:%s", token), "1", ttl)
	}
	return nil
}

// cachePerms 权限缓存到 redis set
func (s *Service) cachePerms(ctx context.Context, adminID uint64) {
	codes, err := s.repo.PermCodes(ctx, adminID)
	if err != nil {
		logger.L().Error("load perm codes failed", zap.Uint64("admin", adminID), zap.Error(err))
		return
	}
	key := fmt.Sprintf("perm:%d", adminID)
	_ = cache.Del(ctx, key)
	if len(codes) > 0 {
		members := make([]any, len(codes))
		for i, c := range codes {
			members[i] = c
		}
		_ = cache.Client().SAdd(ctx, key, members...).Err()
		_ = cache.Client().Expire(ctx, key, 2*time.Hour).Err()
	}
}

// Menus 动态菜单
func (s *Service) Menus(ctx context.Context, adminID uint64) ([]domain.Permission, error) {
	return s.repo.Menus(ctx, adminID)
}

// RecordOp 操作审计日志
func (s *Service) RecordOp(ctx context.Context, l *domain.OpLog) {
	if l.CreatedAt.IsZero() {
		l.CreatedAt = time.Now()
	}
	if err := s.repo.InsertOpLog(ctx, l); err != nil {
		logger.L().Error("insert op log failed", zap.Error(err))
	}
}

func (s *Service) recordLogin(ctx context.Context, adminID uint64, username, ip, ua string, success bool, msg string) {
	_ = s.repo.InsertLoginLog(ctx, &domain.LoginLog{
		AdminID: adminID, Username: username, IP: ip, UA: ua,
		Success: success, Msg: msg,
	})
}

// FindByID 供中间件/其他模块用
func (s *Service) FindByID(ctx context.Context, id uint64) (*domain.Admin, error) {
	return s.repo.FindByID(ctx, id)
}
