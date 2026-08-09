// Package service 实现后台管理员登录/登出、权限缓存、菜单与个人信息等系统领域逻辑。
package service

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"time"

	"hydrogen-drink/water-server/internal/module/system/domain"
	"hydrogen-drink/water-server/internal/module/system/repo"
	"hydrogen-drink/water-server/internal/pkg/cache"
	"hydrogen-drink/water-server/internal/pkg/config"
	"hydrogen-drink/water-server/internal/pkg/errcode"
	"hydrogen-drink/water-server/internal/pkg/jwt"
	"hydrogen-drink/water-server/internal/pkg/logger"
	"hydrogen-drink/water-server/internal/pkg/sms"

	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
	"golang.org/x/crypto/bcrypt"
)

// Service 系统领域服务, 依赖管理员仓储、JWT 管理器与短信发送器。
type Service struct {
	repo      *repo.AdminRepo
	jwtMgr    *jwt.Manager
	smsSender sms.Sender
	smsCfg    config.SMSConfig
}

// New 构造系统领域 Service。
func New(r *repo.AdminRepo, jwtMgr *jwt.Manager, smsSender sms.Sender, smsCfg config.SMSConfig) *Service {
	return &Service{repo: r, jwtMgr: jwtMgr, smsSender: smsSender, smsCfg: smsCfg}
}

// mobileRegexp 国内手机号格式: 1[3-9]xxxxxxxxx
var mobileRegexp = regexp.MustCompile(`^1[3-9]\d{9}$`)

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
	// 校验通过, 签发双 token(角色标识 admin), 权限随后缓存到 redis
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

// cachePerms 权限缓存到 redis set(数字编码转字符串存储)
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
			members[i] = strconv.FormatUint(c, 10)
		}
		_ = cache.Client().SAdd(ctx, key, members...).Err()
		_ = cache.Client().Expire(ctx, key, 2*time.Hour).Err()
	}
}

// Menus 动态菜单
func (s *Service) Menus(ctx context.Context, adminID uint64) ([]domain.Permission, error) {
	return s.repo.Menus(ctx, adminID)
}

// Me 当前登录管理员信息(含角色/权限, 供 B 端登录后拉取)
type Me struct {
	ID          uint64   `json:"id"`
	Username    string   `json:"username"`
	RealName    string   `json:"real_name"`
	StoreID     *uint64  `json:"store_id"`
	Roles       []string `json:"roles"`
	Permissions []uint64 `json:"permissions"`
}

// MeInfo 查询当前管理员信息(含角色 code 与权限数字编码列表), 供 B 端登录后拉取。
func (s *Service) MeInfo(ctx context.Context, adminID uint64) (*Me, error) {
	admin, err := s.repo.FindByID(ctx, adminID)
	if err != nil {
		return nil, err
	}
	if admin == nil {
		return nil, errcode.ErrAdminNotFound
	}
	roles, err := s.repo.RoleCodes(ctx, adminID)
	if err != nil {
		return nil, err
	}
	perms, err := s.repo.PermCodes(ctx, adminID)
	if err != nil {
		return nil, err
	}
	if roles == nil {
		roles = []string{}
	}
	if perms == nil {
		perms = []uint64{}
	}
	return &Me{
		ID: admin.ID, Username: admin.Username, RealName: admin.RealName,
		StoreID: admin.StoreID, Roles: roles, Permissions: perms,
	}, nil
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

// storeScope 判定调用者是否为门店角色(店长/店员), 是则返回其 store_id。
// 平台角色(super_admin/platform_ops)返回 (false, nil), 表示数据范围不受限。
// 数据隔离的核心依据: 角色决定"能不能管员工"(路由层), store_id 决定"能管哪家店"(本层)。
func (s *Service) storeScope(ctx context.Context, callerID uint64) (bool, *uint64, error) {
	roles, err := s.repo.RoleCodes(ctx, callerID)
	if err != nil {
		return false, nil, err
	}
	isStore := slices.Contains(roles, domain.RoleStoreAdmin) || slices.Contains(roles, domain.RoleStoreStaff)
	if !isStore {
		return false, nil, nil
	}
	caller, err := s.repo.FindByID(ctx, callerID)
	if err != nil {
		return false, nil, err
	}
	if caller == nil {
		return false, nil, errcode.ErrAdminNotFound
	}
	return true, caller.StoreID, nil
}

// checkStoreEmployee 校验目标账号是否属于店长可管理的范围:
// 必须属于本店(store_id 一致)且角色仅为店员(store_staff)或无角色(待审核)。
// 店长之间、平台账号、其他门店账号均不可被店长操作。
func (s *Service) checkStoreEmployee(ctx context.Context, target *domain.Admin, myStoreID *uint64) error {
	if myStoreID == nil || target.StoreID == nil || *target.StoreID != *myStoreID {
		return errcode.ErrPermissionDenied
	}
	roles, err := s.repo.RoleCodes(ctx, target.ID)
	if err != nil {
		return err
	}
	for _, r := range roles {
		if r != domain.RoleStoreStaff {
			return errcode.ErrPermissionDenied
		}
	}
	return nil
}

// staffRoleID 查询内置店员角色 ID(店长创建/审核员工时强制分配)。
func (s *Service) staffRoleID(ctx context.Context) (uint64, error) {
	role, err := s.repo.FindRoleByCode(ctx, domain.RoleStoreStaff)
	if err != nil {
		return 0, err
	}
	if role == nil {
		return 0, errcode.ErrNotFound
	}
	return role.ID, nil
}

// ListAdmins 管理员分页列表(keyword 模糊匹配用户名/姓名; adminType 区分平台/门店员工;
// storeID/status 为可选过滤, nil 表示不过滤)。
// 数据隔离: 门店角色(店长)调用时强制只看本店员工, 忽略传入的 adminType/storeID。
func (s *Service) ListAdmins(ctx context.Context, callerID uint64, keyword, adminType string, storeID *uint64, status *int8, page, size int) (int64, []*domain.Admin, error) {
	isStore, myStoreID, err := s.storeScope(ctx, callerID)
	if err != nil {
		return 0, nil, err
	}
	if isStore {
		adminType = "store"
		storeID = myStoreID
	}
	total, list, err := s.repo.List(ctx, keyword, adminType, storeID, status, page, size)
	if err != nil {
		return 0, nil, err
	}
	// 批量填充角色编码(列表页区分店长/店员/待审核, 避免 N+1)
	ids := make([]uint64, 0, len(list))
	for _, a := range list {
		ids = append(ids, a.ID)
	}
	roleMap, err := s.repo.RoleCodesMap(ctx, ids)
	if err != nil {
		return 0, nil, err
	}
	for _, a := range list {
		a.RoleCodes = roleMap[a.ID]
	}
	return total, list, nil
}

// CreateAdmin 新增管理员: 校验密码长度与用户名唯一, bcrypt 加密落库后分配角色。
// 数据隔离: 店长创建时强制归属本店且固定分配店员角色(店长不能任命店长/平台角色)。
func (s *Service) CreateAdmin(ctx context.Context, callerID uint64, username, password, realName string, storeID *uint64, roleIDs []uint64) error {
	isStore, myStoreID, err := s.storeScope(ctx, callerID)
	if err != nil {
		return err
	}
	if isStore {
		storeID = myStoreID
		staffID, err := s.staffRoleID(ctx)
		if err != nil {
			return err
		}
		roleIDs = []uint64{staffID}
	}
	if len(password) < 6 {
		return errcode.ErrParam
	}
	exist, err := s.repo.FindByUsername(ctx, username)
	if err != nil {
		return err
	}
	if exist != nil {
		return errcode.ErrConflict
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	admin := &domain.Admin{
		Username: username, Password: string(hash), RealName: realName,
		StoreID: storeID, Status: domain.AdminStatusNormal,
	}
	if err := s.repo.Create(ctx, admin); err != nil {
		return err
	}
	return s.repo.AssignRoles(ctx, admin.ID, roleIDs)
}

// Register 管理员自助注册(需手机号+验证码, 可选申请门店)。
// 注册后默认禁用(Status=Banned)且不分配角色, 进入"待审核"状态:
//   - 选了门店(storeID != nil): 由该店店长在「门店员工」页审核(启用+分配店员角色)
//   - 未选门店: 由平台管理员在「门店员工」页分配门店并审核
//
// 注册语义永远是"申请成为店员", 店长由平台管理员任命, 不走注册申请。
func (s *Service) Register(ctx context.Context, username, password, mobile, code string, storeID *uint64) error {
	if len(password) < 6 {
		return errcode.ErrParam
	}
	if !mobileRegexp.MatchString(mobile) {
		return errcode.ErrMobileInvalid
	}
	// 用户名唯一校验
	exist, err := s.repo.FindByUsername(ctx, username)
	if err != nil {
		return err
	}
	if exist != nil {
		return errcode.ErrConflict
	}
	// 手机号唯一校验
	mobileExist, err := s.repo.FindByMobile(ctx, mobile)
	if err != nil {
		return err
	}
	if mobileExist != nil {
		return errcode.ErrMobileExists
	}
	// 申请门店校验: 门店须存在且营业中
	if storeID != nil {
		ok, err := s.repo.StoreOpenExists(ctx, *storeID)
		if err != nil {
			return err
		}
		if !ok {
			return errcode.ErrNotFound
		}
	}
	// 验证码校验
	if err := s.verifyCode(ctx, mobile, sms.SceneRegister, code); err != nil {
		return err
	}
	// bcrypt 加密落库(默认禁用, 待审核)
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	admin := &domain.Admin{
		Username: username, Password: string(hash), RealName: "",
		Mobile: mobile, StoreID: storeID, Status: domain.AdminStatusBanned,
	}
	if err := s.repo.Create(ctx, admin); err != nil {
		return err
	}
	// 待审核账号暂不分配角色, 由店长/平台审核时分配店员角色
	return nil
}

// ListOpenStores 注册页门店下拉(营业中门店 id+name, 无需登录)。
func (s *Service) ListOpenStores(ctx context.Context) ([]repo.StoreOption, error) {
	return s.repo.ListOpenStoreOptions(ctx)
}

// SendCode 发送短信验证码: 格式校验 → 场景约束 → 频率锁 → 生成码 → Redis 存储 → 发送。
func (s *Service) SendCode(ctx context.Context, mobile string, scene sms.Scene) error {
	if !mobileRegexp.MatchString(mobile) {
		return errcode.ErrMobileInvalid
	}
	// 场景约束: register 要求手机号未注册; login/reset 要求已注册
	exist, err := s.repo.FindByMobile(ctx, mobile)
	if err != nil {
		return err
	}
	switch scene {
	case sms.SceneRegister:
		if exist != nil {
			return errcode.ErrMobileExists
		}
	case sms.SceneLogin, sms.SceneReset:
		if exist == nil {
			return errcode.ErrMobileNotFound
		}
	default:
		return errcode.ErrParam
	}
	// 频率锁: 60s 内不允许重复发送
	interval := time.Duration(s.smsCfg.SendInterval) * time.Second
	if interval == 0 {
		interval = 60 * time.Second
	}
	lockKey := fmt.Sprintf("sms:lock:%s:%s", scene, mobile)
	ok, err := cache.SetNX(ctx, lockKey, "1", interval)
	if err != nil {
		return err
	}
	if !ok {
		return errcode.ErrTooMany
	}
	// 生成验证码: mock 模式使用固定后门码
	code := s.smsCfg.MockCode
	if code == "" {
		code = "888888"
	}
	// Redis 存储验证码
	ttl := time.Duration(s.smsCfg.CodeTTL) * time.Second
	if ttl == 0 {
		ttl = 5 * time.Minute
	}
	codeKey := fmt.Sprintf("sms:code:%s:%s", scene, mobile)
	if err := cache.Set(ctx, codeKey, code, ttl); err != nil {
		return err
	}
	// 调用 SMS 发送器(mock 模式仅日志输出)
	if err := s.smsSender.Send(ctx, mobile, scene, code); err != nil {
		return errcode.ErrInternal
	}
	return nil
}

// verifyCode 校验验证码: 从 Redis 取码比对, 成功则删除 key。
func (s *Service) verifyCode(ctx context.Context, mobile string, scene sms.Scene, code string) error {
	codeKey := fmt.Sprintf("sms:code:%s:%s", scene, mobile)
	saved, err := cache.Get(ctx, codeKey)
	if errors.Is(err, redis.Nil) {
		return errcode.ErrCodeNotFound
	}
	if err != nil {
		return err
	}
	if saved != code {
		return errcode.ErrCodeWrong
	}
	// 验证通过, 删除验证码防止重放
	_ = cache.Del(ctx, codeKey)
	return nil
}

// LoginByMobile 手机号+验证码登录(无需密码)。
func (s *Service) LoginByMobile(ctx context.Context, mobile, code, ip, ua string) (access, refresh string, err error) {
	// 先校验验证码, 再查管理员(防枚举)
	if err := s.verifyCode(ctx, mobile, sms.SceneLogin, code); err != nil {
		return "", "", err
	}
	admin, err := s.repo.FindByMobile(ctx, mobile)
	if err != nil {
		return "", "", err
	}
	if admin == nil {
		return "", "", errcode.ErrAdminNotFound
	}
	if admin.Status != domain.AdminStatusNormal {
		s.recordLogin(ctx, admin.ID, admin.Username, ip, ua, false, "admin banned")
		return "", "", errcode.ErrAdminNotFound
	}
	access, refresh, err = s.jwtMgr.Issue(admin.ID, "admin", admin.StoreID, admin.Username)
	if err != nil {
		return "", "", err
	}
	_ = s.repo.UpdateLastLogin(ctx, admin.ID)
	s.recordLogin(ctx, admin.ID, admin.Username, ip, ua, true, "")
	s.cachePerms(ctx, admin.ID)
	return access, refresh, nil
}

// ResetPasswordByMobile 通过手机号+验证码重置密码(无需登录态)。
func (s *Service) ResetPasswordByMobile(ctx context.Context, mobile, code, newPassword string) error {
	if len(newPassword) < 6 {
		return errcode.ErrParam
	}
	if err := s.verifyCode(ctx, mobile, sms.SceneReset, code); err != nil {
		return err
	}
	admin, err := s.repo.FindByMobile(ctx, mobile)
	if err != nil {
		return err
	}
	if admin == nil {
		return errcode.ErrAdminNotFound
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	return s.repo.ResetPassword(ctx, admin.ID, string(hash))
}

// UpdateAdmin 更新管理员(姓名/状态/门店)并重新分配角色, 不允许禁用自己。
// 数据隔离: 店长仅可编辑本店店员/待审核账号, 门店强制为本店, 角色强制为店员
// (审核待审核账号的场景正是"启用+赋店员角色"; 店长不可调整角色/门店归属)。
func (s *Service) UpdateAdmin(ctx context.Context, operatorID, id uint64, realName string, status int8, storeID *uint64, roleIDs []uint64) error {
	admin, err := s.repo.FindByID(ctx, id)
	if err != nil {
		return err
	}
	if admin == nil {
		return errcode.ErrAdminNotFound
	}
	if id == operatorID && status != domain.AdminStatusNormal {
		return errcode.ErrParam
	}
	isStore, myStoreID, err := s.storeScope(ctx, operatorID)
	if err != nil {
		return err
	}
	if isStore {
		if err := s.checkStoreEmployee(ctx, admin, myStoreID); err != nil {
			return err
		}
		storeID = myStoreID
		staffID, err := s.staffRoleID(ctx)
		if err != nil {
			return err
		}
		roleIDs = []uint64{staffID}
	}
	admin.RealName = realName
	admin.Status = status
	admin.StoreID = storeID
	if err := s.repo.Update(ctx, admin); err != nil {
		return err
	}
	if err := s.repo.AssignRoles(ctx, id, roleIDs); err != nil {
		return err
	}
	// 角色变更后刷新权限缓存, 避免旧权限残留到缓存过期
	s.cachePerms(ctx, id)
	return nil
}

// ResetPassword 重置管理员密码(最短6位, bcrypt 加密)。
// 数据隔离: 店长仅可重置本店店员的密码。
func (s *Service) ResetPassword(ctx context.Context, operatorID, id uint64, newPassword string) error {
	if len(newPassword) < 6 {
		return errcode.ErrParam
	}
	admin, err := s.repo.FindByID(ctx, id)
	if err != nil {
		return err
	}
	if admin == nil {
		return errcode.ErrAdminNotFound
	}
	isStore, myStoreID, err := s.storeScope(ctx, operatorID)
	if err != nil {
		return err
	}
	if isStore {
		if err := s.checkStoreEmployee(ctx, admin, myStoreID); err != nil {
			return err
		}
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	return s.repo.ResetPassword(ctx, id, string(hash))
}

// ChangePassword 管理员修改自己的密码(验证旧密码, 最短6位, bcrypt 加密)
func (s *Service) ChangePassword(ctx context.Context, adminID uint64, oldPassword, newPassword string) error {
	if len(newPassword) < 6 {
		return errcode.ErrParam
	}
	admin, err := s.repo.FindByID(ctx, adminID)
	if err != nil {
		return err
	}
	if admin == nil {
		return errcode.ErrAdminNotFound
	}
	if err := bcrypt.CompareHashAndPassword([]byte(admin.Password), []byte(oldPassword)); err != nil {
		return errcode.ErrPasswordWrong
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	return s.repo.ResetPassword(ctx, adminID, string(hash))
}

// SetAdminStatus 启用/禁用管理员, 不允许禁用自己。
// 数据隔离: 店长仅可启停本店店员(审核"启用"也走这里之外的 UpdateAdmin, 此处防越权)。
func (s *Service) SetAdminStatus(ctx context.Context, operatorID, id uint64, status int8) error {
	if id == operatorID && status != domain.AdminStatusNormal {
		return errcode.ErrParam
	}
	admin, err := s.repo.FindByID(ctx, id)
	if err != nil {
		return err
	}
	if admin == nil {
		return errcode.ErrAdminNotFound
	}
	isStore, myStoreID, err := s.storeScope(ctx, operatorID)
	if err != nil {
		return err
	}
	if isStore {
		if err := s.checkStoreEmployee(ctx, admin, myStoreID); err != nil {
			return err
		}
	}
	admin.Status = status
	return s.repo.Update(ctx, admin)
}

// DeleteAdmin 删除管理员: 不允许删除自己, 也不允许删除绑定超管角色的账号(避免误删导致无人可管理系统)。
// 数据隔离: 店长仅可删除本店店员。删除后清理其权限缓存, 防止已签发的 token 在缓存过期前仍持有权限。
func (s *Service) DeleteAdmin(ctx context.Context, operatorID, id uint64) error {
	if id == operatorID {
		return errcode.ErrParam
	}
	admin, err := s.repo.FindByID(ctx, id)
	if err != nil {
		return err
	}
	if admin == nil {
		return errcode.ErrAdminNotFound
	}
	isStore, myStoreID, err := s.storeScope(ctx, operatorID)
	if err != nil {
		return err
	}
	if isStore {
		if err := s.checkStoreEmployee(ctx, admin, myStoreID); err != nil {
			return err
		}
	}
	// 保护超管角色账号
	roleCodes, err := s.repo.RoleCodes(ctx, id)
	if err != nil {
		return err
	}
	if slices.Contains(roleCodes, domain.RoleSuperAdmin) {
		return errcode.ErrPermissionDenied
	}
	if err := s.repo.DeleteAdmin(ctx, id); err != nil {
		return err
	}
	_ = cache.Del(ctx, fmt.Sprintf("perm:%d", id))
	return nil
}

// ListRoles 全部角色(新增/编辑管理员时分配角色用)
func (s *Service) ListRoles(ctx context.Context) ([]domain.Role, error) {
	return s.repo.ListRoles(ctx)
}

// validDataScope 校验角色数据范围枚举值(1全部 2本店 3本人)
func validDataScope(scope int8) bool {
	return scope == domain.DataScopeAll || scope == domain.DataScopeStore || scope == domain.DataScopeSelf
}

// CreateRole 新增角色: 校验数据范围合法且 code 唯一
func (s *Service) CreateRole(ctx context.Context, code, name string, dataScope int8) error {
	if code == "" || name == "" || !validDataScope(dataScope) {
		return errcode.ErrParam
	}
	exist, err := s.repo.FindRoleByCode(ctx, code)
	if err != nil {
		return err
	}
	if exist != nil {
		return errcode.ErrConflict
	}
	return s.repo.CreateRole(ctx, &domain.Role{Code: code, Name: name, DataScope: dataScope})
}

// UpdateRole 编辑角色(仅名称/数据范围, code 不可改), 超管角色禁止编辑
func (s *Service) UpdateRole(ctx context.Context, id uint64, name string, dataScope int8) error {
	if name == "" || !validDataScope(dataScope) {
		return errcode.ErrParam
	}
	role, err := s.repo.FindRoleByID(ctx, id)
	if err != nil {
		return err
	}
	if role == nil {
		return errcode.ErrNotFound
	}
	if role.Code == domain.RoleSuperAdmin {
		return errcode.ErrPermissionDenied
	}
	role.Name = name
	role.DataScope = dataScope
	return s.repo.UpdateRole(ctx, role)
}

// DeleteRole 删除角色: 超管角色禁止删除, 有管理员绑定时禁止删除
func (s *Service) DeleteRole(ctx context.Context, id uint64) error {
	role, err := s.repo.FindRoleByID(ctx, id)
	if err != nil {
		return err
	}
	if role == nil {
		return errcode.ErrNotFound
	}
	if role.Code == domain.RoleSuperAdmin {
		return errcode.ErrPermissionDenied
	}
	cnt, err := s.repo.CountAdminsByRole(ctx, id)
	if err != nil {
		return err
	}
	if cnt > 0 {
		return errcode.ErrConflict
	}
	return s.repo.DeleteRole(ctx, id)
}

// RolePermissionIDs 查询角色已分配的权限 ID 列表(分配权限回显用)。
func (s *Service) RolePermissionIDs(ctx context.Context, roleID uint64) ([]uint64, error) {
	return s.repo.RolePermissionIDs(ctx, roleID)
}

// AssignRolePermissions 全量替换角色权限(事务内先删后插), 分配后清除该角色下所有管理员的权限缓存
func (s *Service) AssignRolePermissions(ctx context.Context, roleID uint64, permissionIDs []uint64) error {
	role, err := s.repo.FindRoleByID(ctx, roleID)
	if err != nil {
		return err
	}
	if role == nil {
		return errcode.ErrNotFound
	}
	if err := s.repo.AssignRolePermissions(ctx, roleID, permissionIDs); err != nil {
		return err
	}
	// 权限缓存按 admin 存储(perm:{adminID}), 角色权限变更后清除该角色下所有管理员的缓存
	adminIDs, err := s.repo.AdminIDsByRole(ctx, roleID)
	if err != nil {
		logger.L().Error("list admins by role failed", zap.Uint64("role", roleID), zap.Error(err))
		return nil
	}
	for _, adminID := range adminIDs {
		_ = cache.Del(ctx, fmt.Sprintf("perm:%d", adminID))
	}
	return nil
}

// PermNode 权限树节点(children 递归组装, 供前端 Tree 组件直接使用)
type PermNode struct {
	ID       uint64      `json:"id"`
	ParentID uint64      `json:"parent_id"`
	Code     uint64      `json:"code"`
	Name     string      `json:"name"`
	Type     int8        `json:"type"`
	Level    int8        `json:"level"`
	Path     string      `json:"path"`
	Children []*PermNode `json:"children"`
}

// PermissionTree 查询全部权限并按 parent_id 组装为树形结构
func (s *Service) PermissionTree(ctx context.Context) ([]*PermNode, error) {
	perms, err := s.repo.ListPermissions(ctx)
	if err != nil {
		return nil, err
	}
	nodes := make(map[uint64]*PermNode, len(perms))
	for _, p := range perms {
		nodes[p.ID] = &PermNode{
			ID: p.ID, ParentID: p.ParentID, Code: p.Code, Name: p.Name,
			Type: p.Type, Level: p.Level, Path: p.Path, Children: []*PermNode{},
		}
	}
	tree := make([]*PermNode, 0)
	for _, p := range perms {
		node := nodes[p.ID]
		if parent, ok := nodes[p.ParentID]; ok && p.ParentID != 0 {
			parent.Children = append(parent.Children, node)
		} else {
			tree = append(tree, node)
		}
	}
	return tree, nil
}
