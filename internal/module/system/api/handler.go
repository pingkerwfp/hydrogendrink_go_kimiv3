package api

import (
	"github.com/gin-gonic/gin"
	"hydrogen-drink/water-server/internal/middleware"
	"hydrogen-drink/water-server/internal/module/system/domain"
	"hydrogen-drink/water-server/internal/module/system/service"
	"hydrogen-drink/water-server/internal/pkg/errcode"
	"hydrogen-drink/water-server/internal/pkg/response"
)

type Handler struct {
	svc *service.Service
}

func New(svc *service.Service) *Handler { return &Handler{svc: svc} }

type loginReq struct {
	Username string `json:"username" binding:"required"`
	Password string `json:"password" binding:"required"`
}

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

func (h *Handler) Logout(c *gin.Context) {
	token, _ := c.Get("access_token")
	if t, ok := token.(string); ok {
		// 简化: TTL 用固定2h, 真实应从 claims 解析 exp
		_ = h.svc.Logout(c.Request.Context(), t, 0)
	}
	response.OK(c, nil)
}

func (h *Handler) Menus(c *gin.Context) {
	uid := middleware.UID(c)
	menus, err := h.svc.Menus(c.Request.Context(), uid)
	if err != nil {
		response.FailWithMsg(c, errcode.ErrInternal, err.Error())
		return
	}
	response.OK(c, menus)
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
