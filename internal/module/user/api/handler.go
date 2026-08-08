package api

import (
	"strconv"

	"github.com/gin-gonic/gin"
	"hydrogen-drink/water-server/internal/middleware"
	"hydrogen-drink/water-server/internal/module/user/service"
	"hydrogen-drink/water-server/internal/pkg/errcode"
	"hydrogen-drink/water-server/internal/pkg/response"
)

type Handler struct {
	svc *service.Service
}

func New(svc *service.Service) *Handler { return &Handler{svc: svc} }

type wxLoginReq struct {
	Code string `json:"code" binding:"required"`
}

type tokenResp struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int    `json:"expires_in"`
}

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
	total, list, err := h.svc.AdminList(c.Request.Context(), storeID, page, size)
	if err != nil {
		response.FailWithMsg(c, errcode.ErrInternal, err.Error())
		return
	}
	response.OKList(c, list, total)
}
