// Package api 实现门店模块的 HTTP 接口, 提供门店 CRUD 与状态切换。
package api

import (
	"strconv"

	"hydrogen-drink/water-server/internal/module/store/domain"
	"hydrogen-drink/water-server/internal/module/store/service"
	"hydrogen-drink/water-server/internal/pkg/errcode"
	"hydrogen-drink/water-server/internal/pkg/response"

	"github.com/gin-gonic/gin"
)

// Handler 门店模块 HTTP 处理器。
type Handler struct {
	svc *service.Service
}

// New 构造门店 Handler, 注入门店 service。
func New(svc *service.Service) *Handler { return &Handler{svc: svc} }

// createStoreReq 创建门店请求体
type createStoreReq struct {
	Name      string  `json:"name" binding:"required"`
	Province  string  `json:"province"`
	City      string  `json:"city"`
	Address   string  `json:"address"`
	Lng       float64 `json:"lng"`
	Lat       float64 `json:"lat"`
	ManagerID *uint64 `json:"manager_id"`
	ShareRate float64 `json:"share_rate"`
	Status    int8    `json:"status"`
}

// Create B端创建门店
func (h *Handler) Create(c *gin.Context) {
	var req createStoreReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, errcode.ErrParam)
		return
	}
	st := &domain.Store{
		Name: req.Name, Province: req.Province, City: req.City, Address: req.Address,
		Lng: req.Lng, Lat: req.Lat, ManagerID: req.ManagerID,
		ShareRate: req.ShareRate, Status: req.Status,
	}
	if err := h.svc.Create(c.Request.Context(), st); err != nil {
		response.FailWithMsg(c, errcode.ErrInternal, err.Error())
		return
	}
	response.OK(c, gin.H{"id": st.ID})
}

// updateStoreReq 更新门店请求体
type updateStoreReq struct {
	Name      string  `json:"name" binding:"required"`
	Province  string  `json:"province"`
	City      string  `json:"city"`
	Address   string  `json:"address"`
	Lng       float64 `json:"lng"`
	Lat       float64 `json:"lat"`
	ManagerID *uint64 `json:"manager_id"`
	ShareRate float64 `json:"share_rate"`
	Status    int8    `json:"status"`
}

// Update B端更新门店信息
func (h *Handler) Update(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.Fail(c, errcode.ErrParam)
		return
	}
	var req updateStoreReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, errcode.ErrParam)
		return
	}
	st := &domain.Store{
		ID: id, Name: req.Name, Province: req.Province, City: req.City, Address: req.Address,
		Lng: req.Lng, Lat: req.Lat, ManagerID: req.ManagerID,
		ShareRate: req.ShareRate, Status: req.Status,
	}
	if err := h.svc.Update(c.Request.Context(), st); err != nil {
		if ec, ok := err.(errcode.ErrCode); ok {
			response.Fail(c, ec)
			return
		}
		response.FailWithMsg(c, errcode.ErrInternal, err.Error())
		return
	}
	response.OK(c, nil)
}

type setStatusReq struct {
	Status int8 `json:"status" binding:"required"`
}

// SetStatus B端切换门店营业/停用状态
func (h *Handler) SetStatus(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.Fail(c, errcode.ErrParam)
		return
	}
	var req setStatusReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, errcode.ErrParam)
		return
	}
	if err := h.svc.UpdateStatus(c.Request.Context(), id, req.Status); err != nil {
		response.FailWithMsg(c, errcode.ErrInternal, err.Error())
		return
	}
	response.OK(c, nil)
}

// Detail B端查询门店详情
func (h *Handler) Detail(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.Fail(c, errcode.ErrParam)
		return
	}
	st, err := h.svc.FindByID(c.Request.Context(), id)
	if err != nil {
		if ec, ok := err.(errcode.ErrCode); ok {
			response.Fail(c, ec)
			return
		}
		response.FailWithMsg(c, errcode.ErrInternal, err.Error())
		return
	}
	response.OK(c, st)
}

// List B端门店分页列表, 支持名称模糊与状态过滤
func (h *Handler) List(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	size, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	if page < 1 {
		page = 1
	}
	if size < 1 || size > 100 {
		size = 20
	}
	keyword := c.Query("name")
	var status *int8
	if v, err := strconv.Atoi(c.Query("status")); err == nil {
		st := int8(v)
		status = &st
	}
	total, list, err := h.svc.List(c.Request.Context(), page, size, keyword, status)
	if err != nil {
		response.FailWithMsg(c, errcode.ErrInternal, err.Error())
		return
	}
	response.OKList(c, list, total)
}

// Delete B端删除门店
func (h *Handler) Delete(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.Fail(c, errcode.ErrParam)
		return
	}
	if err := h.svc.Delete(c.Request.Context(), id); err != nil {
		if ec, ok := err.(errcode.ErrCode); ok {
			response.Fail(c, ec)
			return
		}
		response.FailWithMsg(c, errcode.ErrInternal, err.Error())
		return
	}
	response.OK(c, nil)
}

// ListAll 营业中门店下拉
func (h *Handler) ListAll(c *gin.Context) {
	list, err := h.svc.ListAll(c.Request.Context())
	if err != nil {
		response.FailWithMsg(c, errcode.ErrInternal, err.Error())
		return
	}
	response.OK(c, list)
}
