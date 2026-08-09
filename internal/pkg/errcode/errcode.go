// Package errcode 定义统一的 5 位业务错误码体系与错误消息映射。
package errcode

import "fmt"

// ErrCode 错误码体系(5位): 10xxx 用户域, 20xxx 钱包域, 30xxx 订单域,
// 40xxx 支付域, 50xxx 设备域, 60xxx iot域, 70xxx 系统域, 90xxx 通用
type ErrCode int

const (
	// OK 成功
	OK ErrCode = 0

	// 通用 90xxx
	ErrInternal     ErrCode = 90000
	ErrParam        ErrCode = 90001
	ErrUnauthorized ErrCode = 90002
	ErrForbidden    ErrCode = 90003
	ErrNotFound     ErrCode = 90004
	ErrConflict     ErrCode = 90005
	ErrTooMany      ErrCode = 90006
	ErrIdempotent   ErrCode = 90007

	// 用户 10xxx
	ErrUserNotFound   ErrCode = 10001
	ErrUserDisabled   ErrCode = 10002
	ErrUserMobileBind ErrCode = 10003
	ErrWxLoginFail    ErrCode = 10004

	// 钱包 20xxx
	ErrWalletNotFound     ErrCode = 20001
	ErrWalletInsufficient ErrCode = 20002
	ErrWalletVersion      ErrCode = 20003
	ErrTimesInsufficient  ErrCode = 20004

	// 订单 30xxx
	ErrOrderNotFound        ErrCode = 30001
	ErrOrderStatusInvalid   ErrCode = 30002
	ErrOrderRefundForbidden ErrCode = 30003
	ErrRefundAmountInvalid  ErrCode = 30004

	// 支付 40xxx
	ErrPayCreateFail ErrCode = 40001
	ErrPayVerifyFail ErrCode = 40002
	ErrPayRefundFail ErrCode = 40003

	// 设备 50xxx
	ErrDeviceNotFound ErrCode = 50001
	ErrDeviceOffline  ErrCode = 50002
	ErrDeviceFault    ErrCode = 50003

	// iot 60xxx
	ErrIotCmdTimeout ErrCode = 60001
	ErrIotDeviceAuth ErrCode = 60002

	// 系统 70xxx
	ErrAdminNotFound    ErrCode = 70001
	ErrPasswordWrong    ErrCode = 70002
	ErrPermissionDenied ErrCode = 70003
	ErrMobileInvalid    ErrCode = 70004 // 手机号格式错误
	ErrMobileExists     ErrCode = 70005 // 手机号已注册
	ErrMobileNotFound   ErrCode = 70006 // 手机号未注册
	ErrCodeNotFound     ErrCode = 70007 // 验证码不存在或已过期
	ErrCodeWrong        ErrCode = 70008 // 验证码错误

	// 商品 80xxx
	ErrProductNotFound ErrCode = 80001
	ErrProductOffShelf ErrCode = 80002
)

var msgMap = map[ErrCode]string{
	OK:                      "success",
	ErrInternal:             "服务器内部错误",
	ErrParam:                "参数错误",
	ErrUnauthorized:         "未登录或登录已过期",
	ErrForbidden:            "无权限访问",
	ErrNotFound:             "资源不存在",
	ErrConflict:             "资源冲突",
	ErrTooMany:              "请求过于频繁",
	ErrIdempotent:           "重复请求",
	ErrUserNotFound:         "用户不存在",
	ErrUserDisabled:         "用户已被禁用",
	ErrUserMobileBind:       "手机号已绑定",
	ErrWxLoginFail:          "微信登录失败",
	ErrWalletNotFound:       "钱包不存在",
	ErrWalletInsufficient:   "余额不足",
	ErrWalletVersion:        "钱包版本冲突,请重试",
	ErrTimesInsufficient:    "可用次数不足",
	ErrOrderNotFound:        "订单不存在",
	ErrOrderStatusInvalid:   "订单状态非法",
	ErrOrderRefundForbidden: "当前订单不可退款",
	ErrRefundAmountInvalid:  "退款金额非法或超出可退上限",
	ErrPayCreateFail:        "创建支付订单失败",
	ErrPayVerifyFail:        "支付回调验签失败",
	ErrPayRefundFail:        "退款失败",
	ErrDeviceNotFound:       "设备不存在",
	ErrDeviceOffline:        "设备离线",
	ErrDeviceFault:          "设备故障",
	ErrIotCmdTimeout:        "设备指令超时",
	ErrIotDeviceAuth:        "设备认证失败",
	ErrAdminNotFound:        "管理员不存在",
	ErrPasswordWrong:        "账号或密码错误",
	ErrPermissionDenied:     "无操作权限",
	ErrMobileInvalid:        "手机号格式错误",
	ErrMobileExists:         "手机号已注册",
	ErrMobileNotFound:       "手机号未注册",
	ErrCodeNotFound:         "验证码不存在或已过期",
	ErrCodeWrong:            "验证码错误",
	ErrProductNotFound:      "商品不存在",
	ErrProductOffShelf:      "商品已下架或停售",
}

// Msg 返回错误码对应的中文消息, 未定义时返回"未知错误"
func (e ErrCode) Msg() string {
	if m, ok := msgMap[e]; ok {
		return m
	}
	return "未知错误"
}

// Error 实现 error 接口, 输出 [code] msg 形式
func (e ErrCode) Error() string { return fmt.Sprintf("[%d] %s", e, e.Msg()) }
