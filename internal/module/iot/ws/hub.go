package ws

import (
	"context"
	"encoding/json"
	"net/http"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"hydrogen-drink/water-server/internal/eventbus"
	"hydrogen-drink/water-server/internal/pkg/logger"
	"github.com/gorilla/websocket"
	"go.uber.org/zap"
)

var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool { return true },
}

// Hub 管理所有 B端 WebSocket 连接, 接收设备状态事件并广播
type Hub struct {
	mu      sync.RWMutex
	clients map[*Client]struct{}
}

type Client struct {
	conn *websocket.Conn
	send chan []byte
}

func NewHub() *Hub { return &Hub{clients: make(map[*Client]struct{})} }

func (h *Hub) HandleWS(c *gin.Context) {
	conn, err := upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		logger.L().Error("ws upgrade failed", zap.Error(err))
		return
	}
	cli := &Client{conn: conn, send: make(chan []byte, 64)}
	h.register(cli)
	go cli.readPump()
	go cli.writePump()
}

func (h *Hub) register(c *Client) {
	h.mu.Lock()
	h.clients[c] = struct{}{}
	h.mu.Unlock()
}

func (h *Hub) unregister(c *Client) {
	h.mu.Lock()
	delete(h.clients, c)
	h.mu.Unlock()
	close(c.send)
}

func (h *Hub) Broadcast(msg any) {
	b, err := json.Marshal(msg)
	if err != nil {
		return
	}
	h.mu.RLock()
	defer h.mu.RUnlock()
	for cli := range h.clients {
		select {
		case cli.send <- b:
		default:
			// 满了丢弃, 避免阻塞
		}
	}
}

// OnDeviceStatusChanged 订阅事件 -> 广播给所有 ws 客户端
func (h *Hub) OnDeviceStatusChanged(ctx context.Context, e eventbus.DeviceStatusChangedEvent) error {
	h.Broadcast(gin.H{
		"type":    "device_status",
		"sn":      e.SN,
		"online":  e.Online,
		"status":  e.Status,
		"ts":      time.Now().Unix(),
	})
	return nil
}

func (c *Client) readPump() {
	defer func() {
		c.conn.Close()
	}()
	for {
		if _, _, err := c.conn.ReadMessage(); err != nil {
			return
		}
	}
}

func (c *Client) writePump() {
	defer c.conn.Close()
	for msg := range c.send {
		if err := c.conn.WriteMessage(websocket.TextMessage, msg); err != nil {
			return
		}
	}
}
