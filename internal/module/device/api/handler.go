// Package api 实现设备模块的 HTTP 接口, 包括小程序扫码查设备与 B 端设备管理。
package api

import (
	"errors"
	"strconv"
	"strings"

	"hydrogen-drink/water-server/internal/middleware"
	"hydrogen-drink/water-server/internal/module/device/domain"
	"hydrogen-drink/water-server/internal/module/device/repo"
	"hydrogen-drink/water-server/internal/module/device/service"
	"hydrogen-drink/water-server/internal/pkg/errcode"
	"hydrogen-drink/water-server/internal/pkg/response"

	"github.com/gin-gonic/gin"
	"github.com/xuri/excelize/v2"
)

// Handler 设备模块 HTTP 处理器, 承载小程序与 B 端管理两类接口。
type Handler struct {
	svc *service.Service
}

// New 构造设备 Handler, 注入设备 service。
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
		"id":       d.ID,
		"sn":       d.SN,
		"name":     d.Name,
		"store_id": d.StoreID,
		"status":   d.Status,
	})
}

// AdminList B端设备分页列表, 支持门店/在线/状态/关键词过滤
func (h *Handler) AdminList(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	size, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	if page < 1 {
		page = 1
	}
	if size < 1 || size > 100 {
		size = 20
	}
	f := repo.ListFilter{StoreID: middleware.StoreID(c), Keyword: c.Query("keyword")}
	// 平台管理员可按门店过滤; 门店管理员忽略该参数(数据范围已由 JWT 限定)
	if f.StoreID == nil {
		if v, err := strconv.ParseUint(c.Query("store_id"), 10, 64); err == nil && v > 0 {
			f.StoreID = &v
		}
	}
	if v := c.Query("online"); v != "" {
		online := v == "1" || v == "true"
		f.Online = &online
	}
	if v, err := strconv.Atoi(c.Query("status")); err == nil && v > 0 {
		st := int8(v)
		f.Status = &st
	}
	total, list, err := h.svc.List(c.Request.Context(), f, page, size)
	if err != nil {
		response.FailWithMsg(c, errcode.ErrInternal, err.Error())
		return
	}
	response.OKList(c, list, total)
}

// Detail B端设备详情
func (h *Handler) Detail(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.Fail(c, errcode.ErrParam)
		return
	}
	d, err := h.svc.FindByID(c.Request.Context(), id)
	if err != nil {
		if ec, ok := err.(errcode.ErrCode); ok {
			response.Fail(c, ec)
			return
		}
		response.FailWithMsg(c, errcode.ErrInternal, err.Error())
		return
	}
	response.OK(c, d)
}

// upsertDeviceReq 设备新增/更新请求体(SN 仅在新增时使用)
type upsertDeviceReq struct {
	SN          string  `json:"sn"`
	Name        string  `json:"name" binding:"required"`
	StoreID     *uint64 `json:"store_id"`
	Model       string  `json:"model"`
	FirmwareVer string  `json:"firmware_ver"`
	Status      int8    `json:"status"`
}

// Create B端录入设备
func (h *Handler) Create(c *gin.Context) {
	var req upsertDeviceReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, errcode.ErrParam)
		return
	}
	if req.SN == "" {
		response.Fail(c, errcode.ErrParam)
		return
	}
	d := &domain.Device{
		SN: req.SN, Name: req.Name, StoreID: req.StoreID,
		Model: req.Model, FirmwareVer: req.FirmwareVer, Status: req.Status,
	}
	if err := h.svc.Create(c.Request.Context(), d); err != nil {
		if ec, ok := err.(errcode.ErrCode); ok {
			response.Fail(c, ec)
			return
		}
		response.FailWithMsg(c, errcode.ErrInternal, err.Error())
		return
	}
	response.OK(c, gin.H{"id": d.ID})
}

// Update B端更新设备(SN 不可改)
func (h *Handler) Update(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.Fail(c, errcode.ErrParam)
		return
	}
	var req upsertDeviceReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, errcode.ErrParam)
		return
	}
	d := &domain.Device{
		ID: id, Name: req.Name, StoreID: req.StoreID,
		Model: req.Model, FirmwareVer: req.FirmwareVer, Status: req.Status,
	}
	if err := h.svc.Update(c.Request.Context(), d); err != nil {
		if ec, ok := err.(errcode.ErrCode); ok {
			response.Fail(c, ec)
			return
		}
		response.FailWithMsg(c, errcode.ErrInternal, err.Error())
		return
	}
	response.OK(c, nil)
}

// Delete B端删除设备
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

type bindStoreReq struct {
	StoreID uint64 `json:"store_id" binding:"required"`
}

// BindStore B端将设备绑定到指定门店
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

// SetStatus B端设置设备运行状态(正常/故障/维护)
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

type setOnlineReq struct {
	Online bool `json:"online"`
}

// SetOnline B端手动切换设备在线状态(测试/管理用, 正常环境由 MQTT 心跳自动维护)
func (h *Handler) SetOnline(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.Fail(c, errcode.ErrParam)
		return
	}
	var req setOnlineReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, errcode.ErrParam)
		return
	}
	if err := h.svc.SetOnlineStatus(c.Request.Context(), id, req.Online); err != nil {
		response.FailWithMsg(c, errcode.ErrInternal, err.Error())
		return
	}
	response.OK(c, nil)
}

// DownloadTemplate 下载设备批量导入 Excel 模板, 内置表头与示例行。
func (h *Handler) DownloadTemplate(c *gin.Context) {
	f := excelize.NewFile()
	sheet := "设备导入"
	f.SetSheetName(f.GetSheetName(0), sheet)
	// 表头
	headers := []string{"SN(必填)", "名称(必填)", "型号", "门店ID", "固件版本"}
	for i, header := range headers {
		cell, _ := excelize.CoordinatesToCellName(i+1, 1)
		f.SetCellValue(sheet, cell, header)
	}
	// 示例行
	examples := [][]string{
		{"DEV-001", "万达1号机", "WD-A1", "1", "v1.0"},
		{"DEV-002", "海岸1号机", "HC-B2", "2", "v1.0"},
	}
	for rowIdx, row := range examples {
		for colIdx, val := range row {
			cell, _ := excelize.CoordinatesToCellName(colIdx+1, rowIdx+2)
			f.SetCellValue(sheet, cell, val)
		}
	}
	// 设置列宽
	f.SetColWidth(sheet, "A", "A", 20)
	f.SetColWidth(sheet, "B", "B", 20)
	f.SetColWidth(sheet, "C", "C", 15)
	f.SetColWidth(sheet, "D", "D", 10)
	f.SetColWidth(sheet, "E", "E", 15)

	c.Header("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	c.Header("Content-Disposition", `attachment; filename="device_template.xlsx"`)
	if err := f.Write(c.Writer); err != nil {
		response.FailWithMsg(c, errcode.ErrInternal, err.Error())
		return
	}
}

// BatchImport 上传 Excel 批量导入设备; 任一 SN 冲突(空/重复/已存在)则整体拒绝, 否则逐条落库返回明细。
func (h *Handler) BatchImport(c *gin.Context) {
	file, err := c.FormFile("file")
	if err != nil {
		response.FailWithMsg(c, errcode.ErrParam, "未收到上传文件")
		return
	}
	src, err := file.Open()
	if err != nil {
		response.FailWithMsg(c, errcode.ErrInternal, err.Error())
		return
	}
	defer src.Close()

	f, err := excelize.OpenReader(src)
	if err != nil {
		response.FailWithMsg(c, errcode.ErrParam, "无法解析Excel文件")
		return
	}
	defer f.Close()

	sheet := f.GetSheetName(0)
	rows, err := f.GetRows(sheet)
	if err != nil {
		response.FailWithMsg(c, errcode.ErrInternal, err.Error())
		return
	}
	if len(rows) < 2 {
		response.FailWithMsg(c, errcode.ErrParam, "文件无数据行")
		return
	}

	// 跳过表头, 从第2行开始解析
	var devices []domain.Device
	for i := 1; i < len(rows); i++ {
		row := rows[i]
		// 跳过空行
		if len(row) == 0 || (len(row) == 1 && row[0] == "") {
			continue
		}
		d := domain.Device{Status: domain.DeviceStatusNormal}
		if len(row) > 0 {
			d.SN = strings.TrimSpace(row[0])
		}
		if len(row) > 1 {
			d.Name = strings.TrimSpace(row[1])
		}
		if len(row) > 2 {
			d.Model = strings.TrimSpace(row[2])
		}
		if len(row) > 3 {
			if v, perr := strconv.ParseUint(strings.TrimSpace(row[3]), 10, 64); perr == nil && v > 0 {
				d.StoreID = &v
			}
		}
		if len(row) > 4 {
			d.FirmwareVer = strings.TrimSpace(row[4])
		}
		devices = append(devices, d)
	}
	if len(devices) == 0 {
		response.FailWithMsg(c, errcode.ErrParam, "文件无数据行")
		return
	}

	result, err := h.svc.BatchCreate(c.Request.Context(), devices)
	if err != nil {
		var conflictErr *service.BatchSNConflictError
		if errors.As(err, &conflictErr) {
			response.FailWithMsg(c, errcode.ErrConflict, conflictErr.Msg)
			return
		}
		response.FailWithMsg(c, errcode.ErrInternal, err.Error())
		return
	}
	response.OK(c, result)
}
