// Package service 实现 IoT 业务编排, 桥接 MQTT 消息与设备/订单模块, 并处理出水回执。
package service

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"hydrogen-drink/water-server/internal/eventbus"
	devservice "hydrogen-drink/water-server/internal/module/device/service"
	"hydrogen-drink/water-server/internal/module/iot/mqtt"
	ordservice "hydrogen-drink/water-server/internal/module/order/service"
	"hydrogen-drink/water-server/internal/pkg/errcode"
	"hydrogen-drink/water-server/internal/pkg/logger"

	"go.uber.org/zap"
)

// DispenseCallbackHandler order 模块提供的出水回执处理
type DispenseCallbackHandler interface {
	OnDispenseCallback(ctx context.Context, orderNo string, success bool, msg string) error
}

// Service IoT 业务服务, 持有 MQTT 客户端与设备/订单服务引用, 通过 setter 注入避免循环依赖。
type Service struct {
	mqttCli     *mqtt.Client
	devSvc      *devservice.Service
	ordSvc      *ordservice.Service
	dispHandler DispenseCallbackHandler
}

// New 构造 iot service, 注入 MQTT 客户端与设备 service。
func New(mqttCli *mqtt.Client, devSvc *devservice.Service) *Service {
	return &Service{mqttCli: mqttCli, devSvc: devSvc}
}

// SetOrderService 注入 order service(循环依赖通过 setter 解除)。
func (s *Service) SetOrderService(o *ordservice.Service) { s.ordSvc = o }

// SetDispenseHandler 注入出水回执处理器(由 order 模块实现)。
func (s *Service) SetDispenseHandler(h DispenseCallbackHandler) { s.dispHandler = h }

// Start 启动 MQTT 消息处理
func (s *Service) Start(ctx context.Context) {
	s.mqttCli.SetHandler(s.handleDeviceMessage)
}

// handleDeviceMessage 处理设备上报的消息(心跳/状态/回执)
func (s *Service) handleDeviceMessage(ctx context.Context, sn, topic string, payload []byte) {
	d, err := s.devSvc.FindBySN(ctx, sn)
	if err != nil {
		if ec, ok := err.(errcode.ErrCode); ok && ec == errcode.ErrDeviceNotFound {
			logger.L().Warn("unknown device report", zap.String("sn", sn))
			return
		}
		logger.L().Error("find device failed", zap.String("sn", sn), zap.Error(err))
		return
	}
	// 按 topic 后缀分派: heartbeat 刷新在线, status 落遥测, ack 处理出水回执
	switch {
	case topic == fmt.Sprintf("device/%s/heartbeat", sn):
		_ = s.devSvc.Heartbeat(ctx, d.ID)
	case topic == fmt.Sprintf("device/%s/status", sn):
		s.handleStatusReport(ctx, d.ID, payload)
	case topic == fmt.Sprintf("device/%s/ack", sn):
		s.handleAck(ctx, payload)
	}
}

// handleStatusReport 温度/压力/水位等遥测
type statusReport struct {
	Metric string `json:"metric"`
	Value  string `json:"value"`
}

func (s *Service) handleStatusReport(ctx context.Context, deviceID uint64, payload []byte) {
	var r statusReport
	if err := json.Unmarshal(payload, &r); err != nil {
		return
	}
	if err := s.devSvc.ReportStatus(ctx, deviceID, r.Metric, r.Value, time.Now()); err != nil {
		logger.L().Error("report status failed", zap.Error(err))
	}
}

// handleAck 出水回执: success/order_no/msg
type ackPayload struct {
	OrderNo string `json:"order_no"`
	Success bool   `json:"success"`
	Msg     string `json:"msg"`
}

func (s *Service) handleAck(ctx context.Context, payload []byte) {
	var a ackPayload
	if err := json.Unmarshal(payload, &a); err != nil {
		return
	}
	if s.dispHandler == nil {
		return
	}
	if err := s.dispHandler.OnDispenseCallback(ctx, a.OrderNo, a.Success, a.Msg); err != nil {
		logger.L().Error("dispense callback failed", zap.String("order", a.OrderNo), zap.Error(err))
	}
}

// SendDispenseCmd 实现 order.DispenseCmdSender
func (s *Service) SendDispenseCmd(ctx context.Context, deviceID uint64, orderNo, product string, volume int) error {
	d, err := s.devSvc.FindByID(ctx, deviceID)
	if err != nil {
		return err
	}
	return s.mqttCli.PublishDispense(ctx, d.SN, orderNo, product, volume)
}

// OnDeviceStatusChanged 订阅事件 -> WebSocket 推送(由 ws hub 处理)
func (s *Service) OnDeviceStatusChanged(ctx context.Context, e eventbus.DeviceStatusChangedEvent) error {
	// 实际推送逻辑由 ws hub 完成, 这里仅日志
	logger.L().Info("device status changed",
		zap.Uint64("id", e.DeviceID), zap.String("sn", e.SN),
		zap.Bool("online", e.Online), zap.Int("status", e.Status),
	)
	return nil
}

// HandleDispenseCallback HTTP 回调入口, 转发给 order 模块
func (s *Service) HandleDispenseCallback(ctx context.Context, orderNo string, success bool, msg string) error {
	if s.dispHandler == nil {
		return errcode.ErrInternal
	}
	return s.dispHandler.OnDispenseCallback(ctx, orderNo, success, msg)
}
