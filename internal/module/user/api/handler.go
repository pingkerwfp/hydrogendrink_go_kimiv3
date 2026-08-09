// Package api 提供 C 端会员及 B 端会员管理的 HTTP 接口: 微信登录、绑定手机号、个人资料、会员列表。
package api

import (
	"fmt"
	"strconv"

	"hydrogen-drink/water-server/internal/middleware"
	"hydrogen-drink/water-server/internal/module/user/service"
	"hydrogen-drink/water-server/internal/pkg/errcode"
	"hydrogen-drink/water-server/internal/pkg/response"

	"github.com/gin-gonic/gin"
)

// Handler 会员模块 HTTP 处理器, 持有会员 service 引用。
type Handler struct {
	svc *service.Service
}

// New 构造会员模块 Handler。
func New(svc *service.Service) *Handler { return &Handler{svc: svc} }

type wxLoginReq struct {
	Code string `json:"code" binding:"required"`
}

type tokenResp struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int    `json:"expires_in"`
}

// WxLogin 小程序微信登录(code 换 openid), 新用户自动注册并初始化钱包, 返回 access/refresh 双 token。
func (h *Handler) WxLogin(c *gin.Context) {
	var req wxLoginReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, errcode.ErrParam)
		return
	}
	access, refresh, err := h.svc.WxLogin(c.Request.Context(), req.Code)
	if err != nil {
		response.FailWithMsg(c, errcode.ErrWxLoginFail, err.Error())
		return
	}
	response.OK(c, tokenResp{AccessToken: access, RefreshToken: refresh, ExpiresIn: 7200})
}

type bindMobileReq struct {
	Mobile string `json:"mobile" binding:"required,len=11"`
}

// BindMobile 绑定手机号(需登录态, 已绑定则拒绝)。
func (h *Handler) BindMobile(c *gin.Context) {
	var req bindMobileReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, errcode.ErrParam)
		return
	}
	uid := middleware.UID(c)
	if err := h.svc.BindMobile(c.Request.Context(), uid, req.Mobile); err != nil {
		response.FailWithMsg(c, errcode.ErrInternal, err.Error())
		return
	}
	response.OK(c, nil)
}

// Profile 查询当前登录会员资料, 手机号脱敏后返回。
func (h *Handler) Profile(c *gin.Context) {
	uid := middleware.UID(c)
	m, err := h.svc.Profile(c.Request.Context(), uid)
	if err != nil {
		if ec, ok := err.(errcode.ErrCode); ok {
			response.Fail(c, ec)
			return
		}
		response.FailWithMsg(c, errcode.ErrInternal, err.Error())
		return
	}
	response.OK(c, gin.H{
		"id":       m.ID,
		"nickname": m.Nickname,
		"avatar":   m.Avatar,
		"mobile":   maskMobile(m.Mobile),
		"store_id": m.StoreID,
	})
}

func maskMobile(m string) string {
	if len(m) != 11 {
		return m
	}
	return m[:3] + "****" + m[7:]
}

// AdminList B端会员列表(按门店数据范围)
func (h *Handler) AdminList(c *gin.Context) {
	storeID := middleware.StoreID(c)
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	size, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	if page < 1 {
		page = 1
	}
	if size < 1 || size > 100 {
		size = 20
	}
	keyword := c.Query("keyword")
	total, list, err := h.svc.AdminList(c.Request.Context(), storeID, keyword, page, size)
	if err != nil {
		response.FailWithMsg(c, errcode.ErrInternal, err.Error())
		return
	}
	response.OKList(c, list, total)
}

type adminUpdateMemberReq struct {
	Nickname string  `json:"nickname"`
	Mobile   string  `json:"mobile"`
	Status   int8    `json:"status"`   // 1正常 0禁用
	StoreID  *uint64 `json:"store_id"` // nil=清除门店
}

// AdminUpdate B端编辑会员资料(昵称/手机号/状态/门店ID, open_id 不可改)。
func (h *Handler) AdminUpdate(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.Fail(c, errcode.ErrParam)
		return
	}
	var req adminUpdateMemberReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, errcode.ErrParam)
		return
	}
	if req.Status != 0 && req.Status != 1 {
		response.Fail(c, errcode.ErrParam)
		return
	}
	if err := h.svc.AdminUpdate(c.Request.Context(), id, req.Nickname, req.Mobile, req.Status, req.StoreID); err != nil {
		if ec, ok := err.(errcode.ErrCode); ok {
			response.Fail(c, ec)
			return
		}
		response.FailWithMsg(c, errcode.ErrInternal, err.Error())
		return
	}
	c.Set("audit_detail", fmt.Sprintf("member_id=%d nickname=%q status=%d", id, req.Nickname, req.Status))
	response.OK(c, nil)
}
