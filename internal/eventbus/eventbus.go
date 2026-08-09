// Package eventbus 提供进程内领域事件总线: 发布/订阅模式, 异步派发, 解耦模块间通信。
// 后续拆微服务时可将实现替换为 RocketMQ/Kafka, Event/Handler 接口保持不变。
package eventbus

import (
	"context"
	"sync"

	"hydrogen-drink/water-server/internal/pkg/logger"

	"go.uber.org/zap"
)

// Event 领域事件契约, 后续拆服务时序列化为 MQ 消息体
type Event interface {
	Topic() string
}

// Handler 事件处理器
type Handler func(ctx context.Context, e Event) error

// Bus 进程内事件总线, 异步派发
// 拆微服务时替换为 RocketMQ/Kafka, 接口不变
type Bus struct {
	mu       sync.RWMutex
	handlers map[string][]Handler
}

// New 构造空的事件总线实例
func New() *Bus { return &Bus{handlers: make(map[string][]Handler)} }

// Subscribe 订阅指定 topic, 同一 topic 可注册多个 handler, 按注册顺序调用
func (b *Bus) Subscribe(topic string, h Handler) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.handlers[topic] = append(b.handlers[topic], h)
}

// Publish 异步派发, 不阻塞主流程(最终一致性)
func (b *Bus) Publish(ctx context.Context, e Event) {
	b.mu.RLock()
	hs := b.handlers[e.Topic()]
	b.mu.RUnlock()
	if len(hs) == 0 {
		return
	}
	// 每个 handler 起独立 goroutine, 互不影响; panic/错误吞掉只记日志, 避免影响其它订阅者
	for _, h := range hs {
		h := h
		go func() {
			defer func() {
				if r := recover(); r != nil {
					logger.L().Error("event handler panic",
						zap.String("topic", e.Topic()),
						zap.Any("err", r),
					)
				}
			}()
			if err := h(ctx, e); err != nil {
				logger.L().Error("event handler error",
					zap.String("topic", e.Topic()),
					zap.Error(err),
				)
			}
		}()
	}
}

// === 领域事件定义 ===

// RechargePaidEvent 充值支付成功 -> wallet 加款 + 营销赠送
type RechargePaidEvent struct {
	OrderNo    string
	MemberID   uint64
	Amount     int64 // 分
	GiftAmount int64
}

// Topic 返回充值支付成功事件的 topic
func (RechargePaidEvent) Topic() string { return "wallet.recharge.paid" }

// ConsumeCompletedEvent 消费订单完成 -> 钱包扣款 + 统计
// PayType=3(次数)时按 Times 扣次数账户, 否则按 Amount 扣金额账户
type ConsumeCompletedEvent struct {
	OrderNo  string
	MemberID uint64
	DeviceID uint64
	StoreID  uint64
	Amount   int64
	PayType  int8
	Times    int64 // 次数支付消耗(pay_type=3)
}

// Topic 返回消费完成事件的 topic
func (ConsumeCompletedEvent) Topic() string { return "wallet.consume.completed" }

// OrderRefundedEvent 退款完成 -> 钱包回补(金额或次数, 与原单支付方式一致)
type OrderRefundedEvent struct {
	OrderNo  string
	MemberID uint64
	Amount   int64
	PayType  int8
	Times    int64 // 次数退回(pay_type=3)
}

// Topic 返回退款完成事件的 topic
func (OrderRefundedEvent) Topic() string { return "wallet.order.refunded" }

// DeviceStatusChangedEvent 设备状态变更 -> WebSocket 推送
type DeviceStatusChangedEvent struct {
	DeviceID uint64
	SN       string
	Online   bool
	Status   int
}

// Topic 返回设备状态变更事件的 topic
func (DeviceStatusChangedEvent) Topic() string { return "iot.device.status_changed" }
