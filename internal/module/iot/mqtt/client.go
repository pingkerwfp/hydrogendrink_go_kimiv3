package mqtt

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	pahomqtt "github.com/eclipse/paho.mqtt.golang"
	"hydrogen-drink/water-server/internal/pkg/config"
	"hydrogen-drink/water-server/internal/pkg/logger"
	"go.uber.org/zap"
)

// DeviceEventHandler 设备消息处理回调(由 device/iot service 注入)
type DeviceEventHandler func(ctx context.Context, sn string, topic string, payload []byte)

// Client MQTT 客户端封装
type Client struct {
	client  pahomqtt.Client
	cfg     config.MQTTConfig
	mu      sync.RWMutex
	handler DeviceEventHandler
}

func New(cfg config.MQTTConfig) *Client {
	opts := pahomqtt.NewClientOptions()
	opts.AddBroker(cfg.Broker)
	opts.SetClientID(cfg.ClientID)
	if cfg.User != "" {
		opts.SetUsername(cfg.User)
		opts.SetPassword(cfg.Password)
	}
	opts.SetAutoReconnect(true)
	opts.SetConnectRetry(true)
	opts.SetConnectRetryInterval(5 * time.Second)

	c := &Client{cfg: cfg}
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

func (c *Client) Connect() error {
	if token := c.client.Connect(); token.Wait() && token.Error() != nil {
		return token.Error()
	}
	return nil
}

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
	c.mu.RLock()
	h := c.handler
	c.mu.RUnlock()
	if h != nil {
		// 防止 handler 阻塞 mqtt 心跳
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

// PublishCmd 下发出水指令
type DispenseCmd struct {
	Cmd     string `json:"cmd"`     // dispense
	OrderNo string `json:"order_no"`
	Product string `json:"product"` // hot/warm/cold
	Volume  int    `json:"volume"`  // ml
	TS      int64  `json:"ts"`
}

func (c *Client) PublishDispense(ctx context.Context, sn, orderNo, product string, volume int) error {
	return c.Publish(ctx, sn, DispenseCmd{
		Cmd: "dispense", OrderNo: orderNo, Product: product,
		Volume: volume, TS: time.Now().Unix(),
	})
}
