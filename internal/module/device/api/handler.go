package api

import (
	"strconv"

	"github.com/gin-gonic/gin"
	"hydrogen-drink/water-server/internal/middleware"
	"hydrogen-drink/water-server/internal/module/device/service"
	"hydrogen-drink/water-server/internal/pkg/errcode"
	"hydrogen-drink/water-server/internal/pkg/response"
)

type Handler struct {
	svc *service.Service
}

func New(svc *service.Service) *Handler { return &Handler{svc: svc} }

// MpDevice 小程序扫码查设备
func (h *Handler) MpDevice(c *gin.Context) {
	sn := c.Param("sn")
	d, err := h.svc.FindBySN(c.Request.Context(), sn)
	if err != nil {
		if ec, ok := err.(errcode.ErrCode); ok {
			response.Fail(c, ec)
			return
		}
		response.FailWithMsg(c, errcode.ErrInternal, err.Error())
		return
	}
	response.OK(c, gin.H{
		"sn":      d.SN,
		"name":    d.Name,
		"store_id": d.StoreID,
		"status":  d.Status,
	})
}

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
	total, list, err := h.svc.List(c.Request.Context(), storeID, page, size)
	if err != nil {
		response.FailWithMsg(c, errcode.ErrInternal, err.Error())
		return
	}
	response.OKList(c, list, total)
}

type bindStoreReq struct {
	StoreID uint64 `json:"store_id" binding:"required"`
}

func (h *Handler) BindStore(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.Fail(c, errcode.ErrParam)
		return
	}
	var req bindStoreReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, errcode.ErrParam)
		return
	}
	if err := h.svc.BindStore(c.Request.Context(), id, req.StoreID); err != nil {
		response.FailWithMsg(c, errcode.ErrInternal, err.Error())
		return
	}
	response.OK(c, nil)
}

type setStatusReq struct {
	Status int8 `json:"status" binding:"required"`
}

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
	if err := h.svc.SetStatus(c.Request.Context(), id, req.Status); err != nil {
		response.FailWithMsg(c, errcode.ErrInternal, err.Error())
		return
	}
	response.OK(c, nil)
}
