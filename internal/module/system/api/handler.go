// Package api 提供后台管理系统的 HTTP 接口: 登录/登出、菜单、当前管理员信息、管理员管理、操作审计日志。
package api

import (
	"hydrogen-drink/water-server/internal/middleware"
	"hydrogen-drink/water-server/internal/module/system/domain"
	"hydrogen-drink/water-server/internal/module/system/service"
	"hydrogen-drink/water-server/internal/pkg/errcode"
	"hydrogen-drink/water-server/internal/pkg/response"
	"hydrogen-drink/water-server/internal/pkg/sms"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
)

// Handler 系统模块 HTTP 处理器, 持有系统 service 引用。
type Handler struct {
	svc *service.Service
}

// New 构造系统模块 Handler。
func New(svc *service.Service) *Handler { return &Handler{svc: svc} }

type loginReq struct {
	Username string `json:"username" binding:"required"`
	Password string `json:"password" binding:"required"`
}

// Login 后台账号登录, 校验账号密码后签发双 token 并返回。
func (h *Handler) Login(c *gin.Context) {
	var req loginReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, errcode.ErrParam)
		return
	}
	access, refresh, err := h.svc.Login(c.Request.Context(), req.Username, req.Password, c.ClientIP(), c.GetHeader("User-Agent"))
	if err != nil {
		if ec, ok := err.(errcode.ErrCode); ok {
			response.Fail(c, ec)
			return
		}
		response.FailWithMsg(c, errcode.ErrInternal, err.Error())
		return
	}
	response.OK(c, gin.H{
		"access_token":  access,
		"refresh_token": refresh,
		"expires_in":    7200,
	})
}

type registerReq struct {
	Username string  `json:"username" binding:"required"`
	Password string  `json:"password" binding:"required"`
	Mobile   string  `json:"mobile" binding:"required"`
	Code     string  `json:"code" binding:"required"`
	StoreID  *uint64 `json:"store_id"` // 可选: 申请加入的门店(选了由店长审核, 不选由平台分配)
}

// Register 管理员自助注册(默认禁用+不分配角色=待审核, 需手机号+验证码, 可选申请门店), 无需登录态。
func (h *Handler) Register(c *gin.Context) {
	var req registerReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, errcode.ErrParam)
		return
	}
	if err := h.svc.Register(c.Request.Context(), req.Username, req.Password, req.Mobile, req.Code, req.StoreID); err != nil {
		if ec, ok := err.(errcode.ErrCode); ok {
			response.Fail(c, ec)
			return
		}
		response.FailWithMsg(c, errcode.ErrInternal, err.Error())
		return
	}
	response.OK(c, nil)
}

// StoreOptions 注册页门店下拉(营业中门店 id+name), 无需登录态。
func (h *Handler) StoreOptions(c *gin.Context) {
	list, err := h.svc.ListOpenStores(c.Request.Context())
	if err != nil {
		response.FailWithMsg(c, errcode.ErrInternal, err.Error())
		return
	}
	response.OK(c, list)
}

type sendCodeReq struct {
	Mobile string `json:"mobile" binding:"required"`
	Scene  string `json:"scene" binding:"required"` // register | login | reset
}

// SendCode 发送短信验证码(无需登录态)。
func (h *Handler) SendCode(c *gin.Context) {
	var req sendCodeReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, errcode.ErrParam)
		return
	}
	scene := sms.Scene(req.Scene)
	if err := h.svc.SendCode(c.Request.Context(), req.Mobile, scene); err != nil {
		if ec, ok := err.(errcode.ErrCode); ok {
			response.Fail(c, ec)
			return
		}
		response.FailWithMsg(c, errcode.ErrInternal, err.Error())
		return
	}
	response.OK(c, nil)
}

type loginByMobileReq struct {
	Mobile string `json:"mobile" binding:"required"`
	Code   string `json:"code" binding:"required"`
}

// LoginByMobile 手机号+验证码登录, 校验通过后签发双 token。
func (h *Handler) LoginByMobile(c *gin.Context) {
	var req loginByMobileReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, errcode.ErrParam)
		return
	}
	access, refresh, err := h.svc.LoginByMobile(c.Request.Context(), req.Mobile, req.Code, c.ClientIP(), c.GetHeader("User-Agent"))
	if err != nil {
		if ec, ok := err.(errcode.ErrCode); ok {
			response.Fail(c, ec)
			return
		}
		response.FailWithMsg(c, errcode.ErrInternal, err.Error())
		return
	}
	response.OK(c, gin.H{
		"access_token":  access,
		"refresh_token": refresh,
		"expires_in":    7200,
	})
}

type resetPwdByMobileReq struct {
	Mobile      string `json:"mobile" binding:"required"`
	Code        string `json:"code" binding:"required"`
	NewPassword string `json:"new_password" binding:"required"`
}

// ResetPasswordByMobile 通过手机号+验证码重置密码(无需登录态)。
func (h *Handler) ResetPasswordByMobile(c *gin.Context) {
	var req resetPwdByMobileReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, errcode.ErrParam)
		return
	}
	if err := h.svc.ResetPasswordByMobile(c.Request.Context(), req.Mobile, req.Code, req.NewPassword); err != nil {
		if ec, ok := err.(errcode.ErrCode); ok {
			response.Fail(c, ec)
			return
		}
		response.FailWithMsg(c, errcode.ErrInternal, err.Error())
		return
	}
	response.OK(c, nil)
}

// Logout 退出登录, 将 access token 加入黑名单使其立即失效。
func (h *Handler) Logout(c *gin.Context) {
	token, _ := c.Get("access_token")
	if t, ok := token.(string); ok {
		// 简化: TTL 用固定2h, 真实应从 claims 解析 exp
		_ = h.svc.Logout(c.Request.Context(), t, 0)
	}
	response.OK(c, nil)
}

// Menus 返回当前登录管理员的动态菜单权限列表。
func (h *Handler) Menus(c *gin.Context) {
	uid := middleware.UID(c)
	menus, err := h.svc.Menus(c.Request.Context(), uid)
	if err != nil {
		response.FailWithMsg(c, errcode.ErrInternal, err.Error())
		return
	}
	response.OK(c, menus)
}

// Me 当前登录管理员信息(含角色/权限)
func (h *Handler) Me(c *gin.Context) {
	uid := middleware.UID(c)
	me, err := h.svc.MeInfo(c.Request.Context(), uid)
	if err != nil {
		if ec, ok := err.(errcode.ErrCode); ok {
			response.Fail(c, ec)
			return
		}
		response.FailWithMsg(c, errcode.ErrInternal, err.Error())
		return
	}
	response.OK(c, me)
}

type changePasswordReq struct {
	OldPassword string `json:"old_password" binding:"required"`
	NewPassword string `json:"new_password" binding:"required"`
}

// ChangePassword 当前登录管理员修改自己的密码(验证旧密码)
func (h *Handler) ChangePassword(c *gin.Context) {
	uid := middleware.UID(c)
	var req changePasswordReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, errcode.ErrParam)
		return
	}
	if err := h.svc.ChangePassword(c.Request.Context(), uid, req.OldPassword, req.NewPassword); err != nil {
		if ec, ok := err.(errcode.ErrCode); ok {
			response.Fail(c, ec)
			return
		}
		response.FailWithMsg(c, errcode.ErrInternal, err.Error())
		return
	}
	response.OK(c, nil)
}

// RecordOp 供其他 handler 调用记录审计日志的便捷方法
func (h *Handler) RecordOp(c *gin.Context, module, action, target, before, after string) {
	uid := middleware.UID(c)
	username, _ := c.Get("username")
	un, _ := username.(string)
	h.svc.RecordOp(c.Request.Context(), &domain.OpLog{
		AdminID: uid, Username: un, Module: module, Action: action,
		Target: target, Before: before, After: after,
		IP: c.ClientIP(), TraceID: c.GetString("trace_id"),
	})
}

// adminItem 管理员列表项(不返回密码哈希; role_codes 供前端区分店长/店员/待审核)
type adminItem struct {
	ID        uint64     `json:"id"`
	Username  string     `json:"username"`
	RealName  string     `json:"real_name"`
	Mobile    string     `json:"mobile"`
	StoreID   *uint64    `json:"store_id"`
	Status    int8       `json:"status"`
	RoleCodes []string   `json:"role_codes"`
	LastLogin *time.Time `json:"last_login"`
	CreatedAt time.Time  `json:"created_at"`
}

// AdminList 管理员分页列表(支持用户名/姓名模糊搜索; type/store_id/status 可选过滤)
func (h *Handler) AdminList(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	size, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	if page < 1 {
		page = 1
	}
	if size < 1 || size > 100 {
		size = 20
	}
	keyword := c.Query("keyword")
	adminType := c.DefaultQuery("type", "")
	// 可选过滤: store_id 按门店筛选; status 按启用状态筛选(门店员工页用于查待审核账号)
	var storeID *uint64
	if s := c.Query("store_id"); s != "" {
		if id, err := strconv.ParseUint(s, 10, 64); err == nil {
			storeID = &id
		}
	}
	var status *int8
	if s := c.Query("status"); s != "" {
		if v, err := strconv.Atoi(s); err == nil {
			st := int8(v)
			status = &st
		}
	}
	total, list, err := h.svc.ListAdmins(c.Request.Context(), middleware.UID(c), keyword, adminType, storeID, status, page, size)
	if err != nil {
		response.FailWithMsg(c, errcode.ErrInternal, err.Error())
		return
	}
	items := make([]adminItem, 0, len(list))
	for _, a := range list {
		items = append(items, adminItem{
			ID: a.ID, Username: a.Username, RealName: a.RealName, Mobile: a.Mobile,
			StoreID: a.StoreID, Status: a.Status, RoleCodes: a.RoleCodes, LastLogin: a.LastLogin,
			CreatedAt: a.CreatedAt,
		})
	}
	response.OKList(c, items, total)
}

type adminCreateReq struct {
	Username string   `json:"username" binding:"required"`
	Password string   `json:"password" binding:"required"`
	RealName string   `json:"real_name"`
	StoreID  *uint64  `json:"store_id"`
	RoleIDs  []uint64 `json:"role_ids"`
}

// AdminCreate 新增管理员(bcrypt 加密密码并分配角色)
func (h *Handler) AdminCreate(c *gin.Context) {
	var req adminCreateReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, errcode.ErrParam)
		return
	}
	err := h.svc.CreateAdmin(c.Request.Context(), middleware.UID(c), req.Username, req.Password, req.RealName, req.StoreID, req.RoleIDs)
	if err != nil {
		if ec, ok := err.(errcode.ErrCode); ok {
			response.Fail(c, ec)
			return
		}
		response.FailWithMsg(c, errcode.ErrInternal, err.Error())
		return
	}
	response.OK(c, nil)
}

type adminUpdateReq struct {
	RealName string   `json:"real_name"`
	Status   *int8    `json:"status" binding:"required"`
	StoreID  *uint64  `json:"store_id"`
	RoleIDs  []uint64 `json:"role_ids"`
}

// AdminUpdate 更新管理员(姓名/状态/门店)并重新分配角色
func (h *Handler) AdminUpdate(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.Fail(c, errcode.ErrParam)
		return
	}
	var req adminUpdateReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, errcode.ErrParam)
		return
	}
	err = h.svc.UpdateAdmin(c.Request.Context(), middleware.UID(c), id, req.RealName, *req.Status, req.StoreID, req.RoleIDs)
	if err != nil {
		if ec, ok := err.(errcode.ErrCode); ok {
			response.Fail(c, ec)
			return
		}
		response.FailWithMsg(c, errcode.ErrInternal, err.Error())
		return
	}
	response.OK(c, nil)
}

type adminResetPwdReq struct {
	Password string `json:"password" binding:"required"`
}

// AdminResetPassword 重置管理员密码
func (h *Handler) AdminResetPassword(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.Fail(c, errcode.ErrParam)
		return
	}
	var req adminResetPwdReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, errcode.ErrParam)
		return
	}
	if err := h.svc.ResetPassword(c.Request.Context(), middleware.UID(c), id, req.Password); err != nil {
		if ec, ok := err.(errcode.ErrCode); ok {
			response.Fail(c, ec)
			return
		}
		response.FailWithMsg(c, errcode.ErrInternal, err.Error())
		return
	}
	response.OK(c, nil)
}

type adminSetStatusReq struct {
	Status *int8 `json:"status" binding:"required"`
}

// AdminSetStatus 启用/禁用管理员(不能禁用自己)
func (h *Handler) AdminSetStatus(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.Fail(c, errcode.ErrParam)
		return
	}
	var req adminSetStatusReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, errcode.ErrParam)
		return
	}
	if err := h.svc.SetAdminStatus(c.Request.Context(), middleware.UID(c), id, *req.Status); err != nil {
		if ec, ok := err.(errcode.ErrCode); ok {
			response.Fail(c, ec)
			return
		}
		response.FailWithMsg(c, errcode.ErrInternal, err.Error())
		return
	}
	response.OK(c, nil)
}

// AdminDelete 删除管理员(不能删除自己, 也不能删除绑定超管角色的账号)
func (h *Handler) AdminDelete(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.Fail(c, errcode.ErrParam)
		return
	}
	if err := h.svc.DeleteAdmin(c.Request.Context(), middleware.UID(c), id); err != nil {
		if ec, ok := err.(errcode.ErrCode); ok {
			response.Fail(c, ec)
			return
		}
		response.FailWithMsg(c, errcode.ErrInternal, err.Error())
		return
	}
	response.OK(c, nil)
}

// RoleList 全部角色(新增/编辑管理员时分配角色下拉用)
func (h *Handler) RoleList(c *gin.Context) {
	roles, err := h.svc.ListRoles(c.Request.Context())
	if err != nil {
		response.FailWithMsg(c, errcode.ErrInternal, err.Error())
		return
	}
	response.OK(c, roles)
}

type roleCreateReq struct {
	Code      string `json:"code" binding:"required"`
	Name      string `json:"name" binding:"required"`
	DataScope int8   `json:"data_scope" binding:"required"`
}

// RoleCreate 新增角色(code 唯一, data_scope 1全部/2本店/3本人)
func (h *Handler) RoleCreate(c *gin.Context) {
	var req roleCreateReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, errcode.ErrParam)
		return
	}
	if err := h.svc.CreateRole(c.Request.Context(), req.Code, req.Name, req.DataScope); err != nil {
		if ec, ok := err.(errcode.ErrCode); ok {
			response.Fail(c, ec)
			return
		}
		response.FailWithMsg(c, errcode.ErrInternal, err.Error())
		return
	}
	response.OK(c, nil)
}

type roleUpdateReq struct {
	Name      string `json:"name" binding:"required"`
	DataScope int8   `json:"data_scope" binding:"required"`
}

// RoleUpdate 编辑角色(仅名称/数据范围, code 不可改, 超管角色禁止编辑)
func (h *Handler) RoleUpdate(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.Fail(c, errcode.ErrParam)
		return
	}
	var req roleUpdateReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, errcode.ErrParam)
		return
	}
	if err := h.svc.UpdateRole(c.Request.Context(), id, req.Name, req.DataScope); err != nil {
		if ec, ok := err.(errcode.ErrCode); ok {
			response.Fail(c, ec)
			return
		}
		response.FailWithMsg(c, errcode.ErrInternal, err.Error())
		return
	}
	response.OK(c, nil)
}

// RoleDelete 删除角色(有管理员绑定或超管角色时禁止删除)
func (h *Handler) RoleDelete(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.Fail(c, errcode.ErrParam)
		return
	}
	if err := h.svc.DeleteRole(c.Request.Context(), id); err != nil {
		if ec, ok := err.(errcode.ErrCode); ok {
			response.Fail(c, ec)
			return
		}
		response.FailWithMsg(c, errcode.ErrInternal, err.Error())
		return
	}
	response.OK(c, nil)
}

// RolePermissionIDs 查询角色已分配的权限 ID 列表(分配权限回显用)
func (h *Handler) RolePermissionIDs(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.Fail(c, errcode.ErrParam)
		return
	}
	ids, err := h.svc.RolePermissionIDs(c.Request.Context(), id)
	if err != nil {
		response.FailWithMsg(c, errcode.ErrInternal, err.Error())
		return
	}
	response.OK(c, gin.H{"permission_ids": ids})
}

type roleAssignPermsReq struct {
	PermissionIDs []uint64 `json:"permission_ids"`
}

// RoleAssignPermissions 全量替换角色权限, 分配后清除该角色下所有管理员的权限缓存
func (h *Handler) RoleAssignPermissions(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.Fail(c, errcode.ErrParam)
		return
	}
	var req roleAssignPermsReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, errcode.ErrParam)
		return
	}
	if err := h.svc.AssignRolePermissions(c.Request.Context(), id, req.PermissionIDs); err != nil {
		if ec, ok := err.(errcode.ErrCode); ok {
			response.Fail(c, ec)
			return
		}
		response.FailWithMsg(c, errcode.ErrInternal, err.Error())
		return
	}
	response.OK(c, nil)
}

// PermissionTree 全部权限的树形结构(按 parent_id 组装, 供前端 Tree 组件使用)
func (h *Handler) PermissionTree(c *gin.Context) {
	tree, err := h.svc.PermissionTree(c.Request.Context())
	if err != nil {
		response.FailWithMsg(c, errcode.ErrInternal, err.Error())
		return
	}
	response.OK(c, tree)
}
