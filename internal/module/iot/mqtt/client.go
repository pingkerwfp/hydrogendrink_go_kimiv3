// Package mqtt 封装 MQTT 客户端, 负责设备消息订阅、指令下发与断线重连。
package mqtt

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	pahomqtt "github.com/eclipse/paho.mqtt.golang"
	"go.uber.org/zap"
	"hydrogen-drink/water-server/internal/pkg/config"
	"hydrogen-drink/water-server/internal/pkg/logger"
)

// DeviceEventHandler 设备消息处理回调(由 device/iot service 注入)
type DeviceEventHandler func(ctx context.Context, sn string, topic string, payload []byte)

// Client MQTT 客户端封装
type Client struct {
	client  pahomqtt.Client
	cfg     config.MQTTConfig
	mu      sync.RWMutex // 保护 handler 的并发读写
	handler DeviceEventHandler
}

// New 构造 MQTT 客户端, 配置 broker/认证/自动重连, 并在 OnConnect 回调中(重)订阅设备上报 topic。
func New(cfg config.MQTTConfig) *Client {
	opts := pahomqtt.NewClientOptions()
	opts.AddBroker(cfg.Broker)
	opts.SetClientID(cfg.ClientID)
	if cfg.User != "" {
		opts.SetUsername(cfg.User)
		opts.SetPassword(cfg.Password)
	}
	opts.SetAutoReconnect(true) // 启用底层自动重连, 避免业务层手写重试
	opts.SetConnectRetry(true)  // 连接失败后持续重试
	opts.SetConnectRetryInterval(5 * time.Second)

	c := &Client{cfg: cfg}
	// OnConnect 在首次连接及每次重连成功后触发, 必须在此重新订阅, 否则重连后订阅会丢失
	opts.OnConnect = func(cli pahomqtt.Client) {
		logger.L().Info("mqtt connected", zap.String("broker", cfg.Broker))
		// 订阅设备上报 topic: device/+/status, device/+/heartbeat
		for _, t := range []string{"device/+/status", "device/+/heartbeat", "device/+/ack"} {
			if token := cli.Subscribe(t, 1, c.onMessage); token.Wait() && token.Error() != nil {
				logger.L().Error("mqtt subscribe failed", zap.String("topic", t), zap.Error(token.Error()))
			}
		}
	}
	opts.OnConnectionLost = func(cli pahomqtt.Client, err error) {
		logger.L().Warn("mqtt connection lost", zap.Error(err))
	}
	c.client = pahomqtt.NewClient(opts)
	return c
}

// Connect 发起首次 MQTT 连接, 失败返回错误(后续断线由自动重连处理)。
func (c *Client) Connect() error {
	if token := c.client.Connect(); token.Wait() && token.Error() != nil {
		return token.Error()
	}
	return nil
}

// SetHandler 设置设备消息处理回调, 加写锁保证并发安全。
func (c *Client) SetHandler(h DeviceEventHandler) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.handler = h
}

// onMessage 解析 topic 提取 sn, 调用 handler
func (c *Client) onMessage(cli pahomqtt.Client, msg pahomqtt.Message) {
	// topic: device/{sn}/status
	sn := extractSN(msg.Topic())
	if sn == "" {
		return
	}
	// 读锁取 handler, 避免与 SetHandler 并发写冲突
	c.mu.RLock()
	h := c.handler
	c.mu.RUnlock()
	if h != nil {
		// 异步执行 handler, 防止业务逻辑阻塞 paho 内部线程导致心跳/订阅停滞
		go h(context.Background(), sn, msg.Topic(), msg.Payload())
	}
}

// extractSN device/{sn}/status -> sn
func extractSN(topic string) string {
	var sn, suffix string
	if _, err := fmt.Sscanf(topic, "device/%s/%s", &sn, &suffix); err != nil {
		return ""
	}
	return sn
}

// Publish 下发指令到 device/{sn}/cmd
func (c *Client) Publish(ctx context.Context, sn string, payload any) error {
	b, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	topic := fmt.Sprintf("device/%s/cmd", sn)
	token := c.client.Publish(topic, 1, false, b)
	token.Wait()
	return token.Error()
}

// DispenseCmd 下发出水指令的报文结构
type DispenseCmd struct {
	Cmd     string `json:"cmd"` // dispense
	OrderNo string `json:"order_no"`
	Product string `json:"product"` // hot/warm/cold
	Volume  int    `json:"volume"`  // ml
	TS      int64  `json:"ts"`
}

// PublishDispense 向指定设备下发出水指令(QoS=1, 带时间戳)。
func (c *Client) PublishDispense(ctx context.Context, sn, orderNo, product string, volume int) error {
	return c.Publish(ctx, sn, DispenseCmd{
		Cmd: "dispense", OrderNo: orderNo, Product: product,
		Volume: volume, TS: time.Now().Unix(),
	})
}
