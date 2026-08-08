package pay

import (
	"context"
	"fmt"

	"hydrogen-drink/water-server/internal/pkg/config"
	"hydrogen-drink/water-server/internal/pkg/logger"
	"go.uber.org/zap"
)

// Payment 微信支付抽象, 便于后续切换其他支付通道或 mock
type Payment interface {
	// JSAPIUnifiedOrder 小程序统一下单, 返回前端拉起支付所需参数
	JSAPIUnifiedOrder(ctx context.Context, p UnifiedOrderParam) (*PrepayResult, error)
	// Refund 申请退款
	Refund(ctx context.Context, p RefundParam) error
}

type UnifiedOrderParam struct {
	OrderNo    string
	Amount     int64 // 分
	OpenID     string
	Body       string
	NotifyURL  string
}

type PrepayResult struct {
	PrepayID string
	PaySign  string
	NonceStr string
	TimeStamp string
}

type RefundParam struct {
	OrderNo       string
	RefundNo      string
	TotalAmount   int64
	RefundAmount  int64
	Reason        string
	NotifyURL     string
}

// WxPay 微信支付实现 (V3简化版, 真实生产需对接 V3 SDK + 商户证书)
type WxPay struct {
	cfg config.WechatConfig
}

func NewWxPay(cfg config.WechatConfig) *WxPay { return &WxPay{cfg: cfg} }

func (w *WxPay) JSAPIUnifiedOrder(ctx context.Context, p UnifiedOrderParam) (*PrepayResult, error) {
	// 真实实现: 调 https://api.mch.weixin.qq.com/v3/pay/transactions/jsapi
	// 这里做骨架演示, 返回占位 prepay_id
	logger.L().Info("wechat unified order (mock)", zap.String("order", p.OrderNo))
	return &PrepayResult{
		PrepayID:  fmt.Sprintf("wx_prepay_%s", p.OrderNo),
		PaySign:   "mock_sign",
		NonceStr:  "mock_nonce",
		TimeStamp: "1700000000",
	}, nil
}

func (w *WxPay) Refund(ctx context.Context, p RefundParam) error {
	// 真实实现: 调 https://api.mch.weixin.qq.com/v3/refund/domestic/refunds
	logger.L().Info("wechat refund (mock)", zap.String("refund", p.RefundNo))
	return nil
}

// MockPay 用于本地开发/测试
type MockPay struct{}

func (m *MockPay) JSAPIUnifiedOrder(ctx context.Context, p UnifiedOrderParam) (*PrepayResult, error) {
	return &PrepayResult{PrepayID: "mock_prepay_" + p.OrderNo}, nil
}
func (m *MockPay) Refund(ctx context.Context, p RefundParam) error { return nil }
