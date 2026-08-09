// Package idgen 生成业务流水号(订单/支付/退款)与链路 trace_id, 基于时间戳 + 随机数。
package idgen

import (
	"fmt"
	"time"
)

// OrderNo 生成订单号: 类型(2) + yyyyMMddHHmmss + 随机4位
// 真实生产可用 snowflake / 数据库序列, 这里用时间+随机做演示
func OrderNo(prefix string) string {
	return fmt.Sprintf("%s%s%04d", prefix, time.Now().Format("20060102150405"), random4())
}

// PaymentNo 生成支付单号, 前缀 PAY
func PaymentNo() string { return OrderNo("PAY") }

// RefundNo 生成退款单号, 前缀 RFD
func RefundNo() string  { return OrderNo("RFD") }

// random4 返回 [1000, 10999) 的伪随机数, 取 nanoseconds 模 10000 保证 4 位
func random4() int {
	return int(time.Now().UnixNano()%10000 + 1000)
}

// TraceID 链路追踪ID, MMddHHmmss + 6 位随机, 用于日志关联
func TraceID() string {
	return fmt.Sprintf("%s%06d", time.Now().Format("0102150405"), random4())
}
