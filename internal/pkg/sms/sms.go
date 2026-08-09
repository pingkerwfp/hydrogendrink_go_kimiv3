// Package sms 封装短信验证码发送能力, 提供 Sender 接口与 Mock 后门实现。
// 真实环境可新增 aliyun/tencent 等实现并注入, 开发环境使用 MockSender(固定码+日志)。
package sms

import (
	"context"

	"hydrogen-drink/water-server/internal/pkg/logger"

	"go.uber.org/zap"
)

// Scene 验证码场景, 隔离 Redis 键空间
type Scene string

const (
	SceneRegister Scene = "register" // 注册
	SceneLogin    Scene = "login"    // 手机号登录
	SceneReset    Scene = "reset"    // 找回密码
)

// Sender 短信发送接口, 预留真实平台扩展(阿里云/腾讯云)。
type Sender interface {
	// Send 发送验证码到指定手机号, scene 仅用于日志标记。
	Send(ctx context.Context, mobile string, scene Scene, code string) error
}

// MockSender 后门实现: 不发真实短信, 仅日志输出验证码, 便于开发调试。
type MockSender struct{}

// NewMock 构造 Mock 发送器。
func NewMock() *MockSender { return &MockSender{} }

// Send 记录验证码到日志, 不实际发送短信。
func (m *MockSender) Send(ctx context.Context, mobile string, scene Scene, code string) error {
	logger.L().Info("[sms-mock] verification code",
		zap.String("mobile", mobile),
		zap.String("scene", string(scene)),
		zap.String("code", code))
	return nil
}
