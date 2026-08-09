package app

import (
	"context"

	"hydrogen-drink/water-server/internal/middleware"
	devservice "hydrogen-drink/water-server/internal/module/device/service"
	orderservice "hydrogen-drink/water-server/internal/module/order/service"
	sysdomain "hydrogen-drink/water-server/internal/module/system/domain"
	sysservice "hydrogen-drink/water-server/internal/module/system/service"
)

// deviceProvider 适配器: device.Service 实现 order.DeviceInfoProvider
type deviceProvider struct {
	svc *devservice.Service
}

// NewDeviceProvider 包装 device.Service 为 order.DeviceInfoProvider
func NewDeviceProvider(s *devservice.Service) *deviceProvider {
	return &deviceProvider{svc: s}
}

// GetForOrder 取设备所属门店与在线状态, 供下单时校验设备可用性
func (a *deviceProvider) GetForOrder(ctx context.Context, deviceID uint64) (storeID uint64, online bool, err error) {
	return a.svc.GetForOrder(ctx, deviceID)
}

// paymentRefunder 适配器: payment.Service 实现 order.PaymentRefunder
type paymentRefunder struct {
	refund func(ctx context.Context, orderNo string, refundAmount int64) error
}

// NewPaymentRefunder 用函数值构造退款适配器, 解耦 order 对 payment.Service 的直接依赖
func NewPaymentRefunder(f func(ctx context.Context, orderNo string, refundAmount int64) error) *paymentRefunder {
	return &paymentRefunder{refund: f}
}

// Refund 调用注入的退款函数发起退款
func (a *paymentRefunder) Refund(ctx context.Context, orderNo string, refundAmount int64) error {
	return a.refund(ctx, orderNo, refundAmount)
}

// orderPaidMarker 适配器: order.Service 实现 payment.OrderPaidMarker
type orderPaidMarker struct {
	svc *orderservice.Service
}

// NewOrderPaidMarker 包装 order.Service 为 payment.OrderPaidMarker
func NewOrderPaidMarker(s *orderservice.Service) *orderPaidMarker {
	return &orderPaidMarker{svc: s}
}

// MarkPaid 标记订单已支付, 同步实付与赠送金额, 供支付回调调用
func (a *orderPaidMarker) MarkPaid(ctx context.Context, orderNo string, payAmount int64, giftAmount int64) error {
	return a.svc.MarkPaid(ctx, orderNo, payAmount, giftAmount)
}

// orderRefundDone 适配器: order.Service 实现 payment.OrderRefundDone
type orderRefundDone struct {
	svc *orderservice.Service
}

// NewOrderRefundDone 包装 order.Service 为 payment.OrderRefundDone
func NewOrderRefundDone(s *orderservice.Service) *orderRefundDone {
	return &orderRefundDone{svc: s}
}

// MarkRefundDone 标记退款单已完成, 供退款回调调用
func (a *orderRefundDone) MarkRefundDone(ctx context.Context, refundOrderNo string) error {
	return a.svc.MarkRefundDone(ctx, refundOrderNo)
}

// orderDispenseHandler 适配器: order.Service 实现 iot.DispenseCallbackHandler
type orderDispenseHandler struct {
	svc *orderservice.Service
}

// NewOrderDispenseHandler 包装 order.Service 为 iot.DispenseCallbackHandler
func NewOrderDispenseHandler(s *orderservice.Service) *orderDispenseHandler {
	return &orderDispenseHandler{svc: s}
}

// OnDispenseCallback 处理设备出货回调, 更新订单出货结果(成功/失败 + 描述)
func (a *orderDispenseHandler) OnDispenseCallback(ctx context.Context, orderNo string, success bool, msg string) error {
	return a.svc.OnDispenseCallback(ctx, orderNo, success, msg)
}

// opRecorder 适配器: system.Service 实现 middleware.OpRecorder(审计日志落 sys_op_log)
type opRecorder struct {
	svc *sysservice.Service
}

// NewOpRecorder 包装 system.Service 为 middleware.OpRecorder, 返回接口类型
func NewOpRecorder(s *sysservice.Service) middleware.OpRecorder {
	return &opRecorder{svc: s}
}

// RecordOp 将中间件 OpLogEntry 转换为 sysdomain.OpLog 并异步落库
func (a *opRecorder) RecordOp(ctx context.Context, e middleware.OpLogEntry) {
	a.svc.RecordOp(ctx, &sysdomain.OpLog{
		AdminID: e.AdminID, Username: e.Username,
		Module: e.Module, Action: e.Action, Target: e.Target,
		After: e.Detail, IP: e.IP, TraceID: e.TraceID,
	})
}
