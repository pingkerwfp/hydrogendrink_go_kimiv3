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

func PaymentNo() string { return OrderNo("PAY") }
func RefundNo() string  { return OrderNo("RFD") }

func random4() int {
	return int(time.Now().UnixNano()%10000 + 1000)
}

// TraceID 链路追踪ID
func TraceID() string {
	return fmt.Sprintf("%s%06d", time.Now().Format("0102150405"), random4())
}
