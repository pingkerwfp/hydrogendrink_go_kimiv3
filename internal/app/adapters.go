package app

import (
	"context"

	devservice "hydrogen-drink/water-server/internal/module/device/service"
	orderservice "hydrogen-drink/water-server/internal/module/order/service"
)

// deviceProvider 适配器: device.Service 实现 order.DeviceInfoProvider
type deviceProvider struct {
	svc *devservice.Service
}

func NewDeviceProvider(s *devservice.Service) *deviceProvider {
	return &deviceProvider{svc: s}
}

func (a *deviceProvider) GetForOrder(ctx context.Context, deviceID uint64) (storeID uint64, online bool, err error) {
	return a.svc.GetForOrder(ctx, deviceID)
}

// paymentRefunder 适配器: payment.Service 实现 order.PaymentRefunder
type paymentRefunder struct {
	refund func(ctx context.Context, orderNo string, refundAmount int64) error
}

func NewPaymentRefunder(f func(ctx context.Context, orderNo string, refundAmount int64) error) *paymentRefunder {
	return &paymentRefunder{refund: f}
}

func (a *paymentRefunder) Refund(ctx context.Context, orderNo string, refundAmount int64) error {
	return a.refund(ctx, orderNo, refundAmount)
}

// orderPaidMarker 适配器: order.Service 实现 payment.OrderPaidMarker
type orderPaidMarker struct {
	svc *orderservice.Service
}

func NewOrderPaidMarker(s *orderservice.Service) *orderPaidMarker {
	return &orderPaidMarker{svc: s}
}

func (a *orderPaidMarker) MarkPaid(ctx context.Context, orderNo string, payAmount int64, giftAmount int64) error {
	return a.svc.MarkPaid(ctx, orderNo, payAmount, giftAmount)
}

// orderRefundDone 适配器: order.Service 实现 payment.OrderRefundDone
type orderRefundDone struct {
	svc *orderservice.Service
}

func NewOrderRefundDone(s *orderservice.Service) *orderRefundDone {
	return &orderRefundDone{svc: s}
}

func (a *orderRefundDone) MarkRefundDone(ctx context.Context, refundOrderNo string) error {
	return a.svc.MarkRefundDone(ctx, refundOrderNo)
}

// orderDispenseHandler 适配器: order.Service 实现 iot.DispenseCallbackHandler
type orderDispenseHandler struct {
	svc *orderservice.Service
}

func NewOrderDispenseHandler(s *orderservice.Service) *orderDispenseHandler {
	return &orderDispenseHandler{svc: s}
}

func (a *orderDispenseHandler) OnDispenseCallback(ctx context.Context, orderNo string, success bool, msg string) error {
	return a.svc.OnDispenseCallback(ctx, orderNo, success, msg)
}
