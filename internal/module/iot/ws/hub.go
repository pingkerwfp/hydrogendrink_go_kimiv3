// Package ws 实现 B 端 WebSocket 连接管理与设备状态广播。
package ws

import (
	"context"
	"encoding/json"
	"net/http"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
	"go.uber.org/zap"
	"hydrogen-drink/water-server/internal/eventbus"
	"hydrogen-drink/water-server/internal/pkg/logger"
)

// upgrader 将 HTTP 连接升级为 WebSocket, CheckOrigin 放行所有来源(网关层已做控制)
var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool { return true },
}

// Hub 管理所有 B端 WebSocket 连接, 接收设备状态事件并广播
type Hub struct {
	mu      sync.RWMutex // 保护 clients map 的并发读写
	clients map[*Client]struct{}
}

// Client 单个 WebSocket 连接, send 为带缓冲的发送队列, 由 writePump 消费
type Client struct {
	conn *websocket.Conn
	send chan []byte
}

// NewHub 构造 WebSocket Hub。
func NewHub() *Hub { return &Hub{clients: make(map[*Client]struct{})} }

// HandleWS 处理 WebSocket 升级握手, 注册客户端并启动读写 goroutine。
func (h *Hub) HandleWS(c *gin.Context) {
	conn, err := upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		logger.L().Error("ws upgrade failed", zap.Error(err))
		return
	}
	cli := &Client{conn: conn, send: make(chan []byte, 64)}
	h.register(cli)
	go cli.readPump()  // 读循环: 消费客户端消息(此处仅探测断开)
	go cli.writePump() // 写循环: 从 send 队列取出消息并写入连接
}

// register 注册客户端到 Hub, 加写锁保证并发安全。
func (h *Hub) register(c *Client) {
	h.mu.Lock()
	h.clients[c] = struct{}{}
	h.mu.Unlock()
}

// unregister 移除客户端并关闭其发送队列, 触发 writePump 退出。
func (h *Hub) unregister(c *Client) {
	h.mu.Lock()
	delete(h.clients, c)
	h.mu.Unlock()
	close(c.send)
}

// Broadcast 向所有在线客户端广播消息, 单个客户端队列满则丢弃该条以避免广播阻塞。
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
		"type":   "device_status",
		"sn":     e.SN,
		"online": e.Online,
		"status": e.Status,
		"ts":     time.Now().Unix(),
	})
	return nil
}

// readPump 持续读取客户端消息以探测连接存活, 读失败即关闭连接(由 writePump 也关闭)。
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

// writePump 消费 send 队列并向连接写消息, 队列关闭或写失败时退出并关闭连接。
func (c *Client) writePump() {
	defer c.conn.Close()
	for msg := range c.send {
		if err := c.conn.WriteMessage(websocket.TextMessage, msg); err != nil {
			return
		}
	}
}
