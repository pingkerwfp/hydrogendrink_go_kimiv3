// Package service 实现设备状态管理与 IoT 指令下发相关的业务编排。
package service

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"hydrogen-drink/water-server/internal/eventbus"
	"hydrogen-drink/water-server/internal/module/device/domain"
	"hydrogen-drink/water-server/internal/module/device/repo"
	"hydrogen-drink/water-server/internal/pkg/cache"
	"hydrogen-drink/water-server/internal/pkg/errcode"
)

// 注: fmt/sort/strings/time 在心跳/状态/批量导入逻辑中使用

const (
	// onlineTTL 设备在线标记的 Redis 过期时间; 心跳 30s 续期, 略大于周期以容忍抖动
	onlineTTL = 35 * time.Second
)

// Service 设备业务服务, 承载注册/绑定/心跳/状态/查询等逻辑, 并通过事件总线广播状态变更。
type Service struct {
	repo *repo.DeviceRepo
	bus  *eventbus.Bus
}

// New 构造设备 service, 注入 repo 与事件总线。
func New(r *repo.DeviceRepo, bus *eventbus.Bus) *Service {
	return &Service{repo: r, bus: bus}
}

// Register 设备注册/绑定
func (s *Service) Register(ctx context.Context, sn, name, model, secret string) (*domain.Device, error) {
	d, err := s.repo.FindBySN(ctx, sn)
	if err != nil {
		return nil, err
	}
	if d != nil {
		return nil, errcode.ErrConflict
	}
	d = &domain.Device{
		SN: sn, Name: name, Model: model, Secret: secret,
		Status: domain.DeviceStatusNormal,
	}
	if err := s.repo.Create(ctx, d); err != nil {
		return nil, err
	}
	return d, nil
}

// BindStore 绑定门店
func (s *Service) BindStore(ctx context.Context, deviceID, storeID uint64) error {
	return s.repo.BindStore(ctx, deviceID, storeID)
}

// FindBySN 小程序扫码查设备
func (s *Service) FindBySN(ctx context.Context, sn string) (*domain.Device, error) {
	d, err := s.repo.FindBySN(ctx, sn)
	if err != nil {
		return nil, err
	}
	if d == nil {
		return nil, errcode.ErrDeviceNotFound
	}
	return d, nil
}

// FindByID 按主键查询设备详情, 不存在返回 ErrDeviceNotFound。
func (s *Service) FindByID(ctx context.Context, id uint64) (*domain.Device, error) {
	d, err := s.repo.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if d == nil {
		return nil, errcode.ErrDeviceNotFound
	}
	return d, nil
}

// GetForOrder 实现 order.DeviceInfoProvider
func (s *Service) GetForOrder(ctx context.Context, deviceID uint64) (storeID uint64, online bool, err error) {
	d, err := s.repo.FindByID(ctx, deviceID)
	if err != nil {
		return 0, false, err
	}
	if d == nil {
		return 0, false, errcode.ErrDeviceNotFound
	}
	if d.Status != domain.DeviceStatusNormal {
		return 0, false, errcode.ErrDeviceFault
	}
	// 在线状态优先取 Redis(实时), 兜底取 DB
	online = s.isOnline(ctx, d.ID)
	if d.StoreID == nil {
		return 0, online, nil
	}
	return *d.StoreID, online, nil
}

// Heartbeat 设备心跳上报 -> 刷新 redis online 状态
func (s *Service) Heartbeat(ctx context.Context, deviceID uint64) error {
	key := fmt.Sprintf("device:online:%d", deviceID)
	if err := cache.Set(ctx, key, "1", onlineTTL); err != nil {
		return err
	}
	// 异步更新 DB last_online(降低 DB 压力, 每 N 次写一次)
	return s.repo.UpdateOnline(ctx, deviceID, true)
}

// isOnline 查 redis
func (s *Service) isOnline(ctx context.Context, deviceID uint64) bool {
	key := fmt.Sprintf("device:online:%d", deviceID)
	v, err := cache.Get(ctx, key)
	if err != nil {
		return false
	}
	return v == "1"
}

// ReportStatus 设备遥测上报 -> 落库 + 状态变更发事件
func (s *Service) ReportStatus(ctx context.Context, deviceID uint64, metric, value string, reportedAt time.Time) error {
	return s.repo.InsertStatusLog(ctx, &domain.DeviceStatusLog{
		DeviceID: deviceID, Metric: metric, Value: value, ReportedAt: reportedAt,
	})
}

// SetOnlineStatus iot 模块监听 MQTT 连接事件调用
func (s *Service) SetOnlineStatus(ctx context.Context, deviceID uint64, online bool) error {
	if err := s.repo.UpdateOnline(ctx, deviceID, online); err != nil {
		return err
	}
	d, _ := s.repo.FindByID(ctx, deviceID)
	if d != nil {
		s.bus.Publish(ctx, eventbus.DeviceStatusChangedEvent{
			DeviceID: deviceID, SN: d.SN, Online: online, Status: int(d.Status),
		})
	}
	return nil
}

// SetStatus 维护/故障标记
func (s *Service) SetStatus(ctx context.Context, deviceID uint64, status int8) error {
	if err := s.repo.UpdateStatus(ctx, deviceID, status); err != nil {
		return err
	}
	d, _ := s.repo.FindByID(ctx, deviceID)
	if d != nil {
		s.bus.Publish(ctx, eventbus.DeviceStatusChangedEvent{
			DeviceID: deviceID, SN: d.SN, Online: d.Online, Status: int(status),
		})
	}
	return nil
}

// List B端设备列表
func (s *Service) List(ctx context.Context, f repo.ListFilter, page, size int) (int64, []domain.Device, error) {
	return s.repo.List(ctx, f, page, size)
}

// Create B端录入设备(SN 唯一)
func (s *Service) Create(ctx context.Context, d *domain.Device) error {
	exist, err := s.repo.FindBySN(ctx, d.SN)
	if err != nil {
		return err
	}
	if exist != nil {
		return errcode.ErrConflict
	}
	if d.Status == 0 {
		d.Status = domain.DeviceStatusNormal
	}
	return s.repo.Create(ctx, d)
}

// BatchItem 批量导入单条结果
type BatchItem struct {
	Row    int    `json:"row"` // Excel 行号(从2开始, 1是表头)
	SN     string `json:"sn"`
	Name   string `json:"name"`
	Status string `json:"status"` // "success" / "failed"
	Reason string `json:"reason"` // 失败原因
}

// BatchResult 批量导入结果
type BatchResult struct {
	Total   int         `json:"total"`
	Success int         `json:"success"`
	Failed  int         `json:"failed"`
	Items   []BatchItem `json:"items"`
}

// BatchSNConflictError 批量导入 SN 冲突错误(空/文件内重复/数据库已存在), 整体拒绝导入。
// 携带可读详情(含 Excel 行号), 供 handler 层转成 ErrConflict 返回前端。
type BatchSNConflictError struct{ Msg string }

func (e *BatchSNConflictError) Error() string { return e.Msg }

// BatchCreate 批量创建设备; 导入前预检任一 SN 为空、文件内重复或数据库已存在,
// 有冲突则整体拒绝(不导入任何记录)并返回含行号的错误; 无冲突则逐条落库。
func (s *Service) BatchCreate(ctx context.Context, devices []domain.Device) (*BatchResult, error) {
	// 1. 预检: 收集 SN 与行号(Excel 1 为表头, 数据从第 2 行起), 检测空 SN 与文件内重复
	snRows := make(map[string][]int)
	var emptyRows []int
	for i := range devices {
		d := &devices[i]
		row := i + 2
		if d.SN == "" {
			emptyRows = append(emptyRows, row)
			continue
		}
		snRows[d.SN] = append(snRows[d.SN], row)
	}
	var dupRows []int
	for _, rows := range snRows {
		if len(rows) > 1 {
			dupRows = append(dupRows, rows[1:]...) // 首次出现合法, 后续为重复
		}
	}
	if len(emptyRows) > 0 || len(dupRows) > 0 {
		sort.Ints(emptyRows)
		sort.Ints(dupRows)
		return nil, &BatchSNConflictError{Msg: buildConflictMsg(emptyRows, dupRows, nil)}
	}

	// 2. 预检: 批量查询数据库已存在的 SN(单条 IN 查询)
	sns := make([]string, 0, len(snRows))
	for sn := range snRows {
		sns = append(sns, sn)
	}
	existSNs, err := s.repo.FindBySNs(ctx, sns)
	if err != nil {
		return nil, err
	}
	var existRows []int
	if len(existSNs) > 0 {
		existSet := make(map[string]struct{}, len(existSNs))
		for _, sn := range existSNs {
			existSet[sn] = struct{}{}
		}
		for sn, rows := range snRows {
			if _, ok := existSet[sn]; ok {
				existRows = append(existRows, rows...)
			}
		}
		sort.Ints(existRows)
	}
	if len(existRows) > 0 {
		return nil, &BatchSNConflictError{Msg: buildConflictMsg(nil, nil, existRows)}
	}

	// 3. 无冲突, 逐条落库
	result := &BatchResult{Total: len(devices), Items: make([]BatchItem, 0, len(devices))}
	for i := range devices {
		d := &devices[i]
		item := BatchItem{Row: i + 2, SN: d.SN, Name: d.Name}
		if err := s.Create(ctx, d); err != nil {
			item.Status = "failed"
			item.Reason = err.Error()
			result.Failed++
			result.Items = append(result.Items, item)
			continue
		}
		item.Status = "success"
		result.Success++
		result.Items = append(result.Items, item)
	}
	return result, nil
}

// buildConflictMsg 拼接批量导入预检冲突提示(空 SN / 文件内重复 / 数据库已存在)。
func buildConflictMsg(emptyRows, dupRows, existRows []int) string {
	var parts []string
	if len(emptyRows) > 0 {
		parts = append(parts, fmt.Sprintf("第%s行SN不能为空", joinRows(emptyRows)))
	}
	if len(dupRows) > 0 {
		parts = append(parts, fmt.Sprintf("第%s行SN在文件内重复", joinRows(dupRows)))
	}
	if len(existRows) > 0 {
		parts = append(parts, fmt.Sprintf("第%s行SN已存在，请修改后重新导入", joinRows(existRows)))
	}
	return strings.Join(parts, "；")
}

// joinRows 将行号切片拼成顿号分隔字符串。
func joinRows(rows []int) string {
	out := make([]string, 0, len(rows))
	for _, r := range rows {
		out = append(out, fmt.Sprintf("%d", r))
	}
	return strings.Join(out, "、")
}

// Update B端更新设备基础信息
func (s *Service) Update(ctx context.Context, d *domain.Device) error {
	exist, err := s.repo.FindByID(ctx, d.ID)
	if err != nil {
		return err
	}
	if exist == nil {
		return errcode.ErrDeviceNotFound
	}
	return s.repo.Update(ctx, d)
}

// Delete B端删除设备
func (s *Service) Delete(ctx context.Context, id uint64) error {
	exist, err := s.repo.FindByID(ctx, id)
	if err != nil {
		return err
	}
	if exist == nil {
		return errcode.ErrDeviceNotFound
	}
	return s.repo.Delete(ctx, id)
}

// Aggregate 设备状态聚合(统计报表用)
func (s *Service) Aggregate(ctx context.Context, storeID *uint64) ([]repo.StatusAgg, error) {
	return s.repo.Aggregate(ctx, storeID)
}
