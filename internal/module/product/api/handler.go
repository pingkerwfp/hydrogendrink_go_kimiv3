package api

import (
	"strconv"

	"github.com/gin-gonic/gin"
	"hydrogen-drink/water-server/internal/module/product/domain"
	"hydrogen-drink/water-server/internal/module/product/service"
	"hydrogen-drink/water-server/internal/pkg/errcode"
	"hydrogen-drink/water-server/internal/pkg/response"
)

type Handler struct {
	svc *service.Service
}

func New(svc *service.Service) *Handler { return &Handler{svc: svc} }

// === 小程序端 ===

// ListForDevice 取水页: 该设备(归属门店)的可购商品与最终售价
func (h *Handler) ListForDevice(c *gin.Context) {
	deviceID, err := strconv.ParseUint(c.Query("device_id"), 10, 64)
	if err != nil || deviceID == 0 {
		response.Fail(c, errcode.ErrParam)
		return
	}
	items, err := h.svc.ListForDevice(c.Request.Context(), deviceID)
	if err != nil {
		if ec, ok := err.(errcode.ErrCode); ok {
			response.Fail(c, ec)
			return
		}
		response.FailWithMsg(c, errcode.ErrInternal, err.Error())
		return
	}
	response.OK(c, items)
}

// === B端管理 ===

func (h *Handler) AdminList(c *gin.Context) {
	list, err := h.svc.List(c.Request.Context())
	if err != nil {
		response.FailWithMsg(c, errcode.ErrInternal, err.Error())
		return
	}
	response.OK(c, list)
}

type upsertProductReq struct {
	Name      string `json:"name" binding:"required"`
	WaterType int8   `json:"water_type" binding:"required,min=1,max=3"`
	Volume    int    `json:"volume" binding:"required,min=1"`
	Price     int64  `json:"price" binding:"required,min=1"` // 分
	Status    int8   `json:"status"`
	Sort      int    `json:"sort"`
}

func (h *Handler) Create(c *gin.Context) {
	var req upsertProductReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, errcode.ErrParam)
		return
	}
	p := &domain.Product{
		Name: req.Name, WaterType: domain.WaterType(req.WaterType), Volume: req.Volume,
		Price: req.Price, Status: req.Status, Sort: req.Sort,
	}
	if p.Status == 0 {
		p.Status = domain.StatusOnShelf
	}
	if err := h.svc.Create(c.Request.Context(), p); err != nil {
		response.FailWithMsg(c, errcode.ErrInternal, err.Error())
		return
	}
	response.OK(c, gin.H{"id": p.ID})
}

func (h *Handler) Update(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.Fail(c, errcode.ErrParam)
		return
	}
	var req upsertProductReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, errcode.ErrParam)
		return
	}
	p := &domain.Product{
		ID: id, Name: req.Name, WaterType: domain.WaterType(req.WaterType), Volume: req.Volume,
		Price: req.Price, Status: req.Status, Sort: req.Sort,
	}
	if err := h.svc.Update(c.Request.Context(), p); err != nil {
		if ec, ok := err.(errcode.ErrCode); ok {
			response.Fail(c, ec)
			return
		}
		response.FailWithMsg(c, errcode.ErrInternal, err.Error())
		return
	}
	response.OK(c, nil)
}

// StorePrices 某门店的价格覆盖列表
func (h *Handler) StorePrices(c *gin.Context) {
	storeID, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.Fail(c, errcode.ErrParam)
		return
	}
	list, err := h.svc.StorePrices(c.Request.Context(), storeID)
	if err != nil {
		response.FailWithMsg(c, errcode.ErrInternal, err.Error())
		return
	}
	response.OK(c, list)
}

type setStorePriceReq struct {
	ProductID uint64 `json:"product_id" binding:"required"`
	Price     int64  `json:"price" binding:"required,min=1"` // 分
	Status    int8   `json:"status"`
}

// SetStorePrice 设置/更新门店覆盖价
func (h *Handler) SetStorePrice(c *gin.Context) {
	storeID, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.Fail(c, errcode.ErrParam)
		return
	}
	var req setStorePriceReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, errcode.ErrParam)
		return
	}
	status := req.Status
	if status == 0 {
		status = domain.StorePriceOn
	}
	if err := h.svc.SetStorePrice(c.Request.Context(), storeID, req.ProductID, req.Price, status); err != nil {
		if ec, ok := err.(errcode.ErrCode); ok {
			response.Fail(c, ec)
			return
		}
		response.FailWithMsg(c, errcode.ErrInternal, err.Error())
		return
	}
	response.OK(c, nil)
}
