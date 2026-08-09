// Package repo 实现订单持久化(GORM 模型/领域互转 + 状态机事务/列表/聚合查询)。
package repo

import (
	"context"
	"errors"
	"time"

	"hydrogen-drink/water-server/internal/module/order/domain"

	"gorm.io/gorm"
)

// OrderModel 订单持久化模型, 表名 order_info。
type OrderModel struct {
	ID            uint64  `gorm:"primaryKey"`
	OrderNo       string  `gorm:"size:32;uniqueIndex"`
	OriginOrderNo string  `gorm:"size:32;index"`
	Type          int8    `gorm:"not null"`
	MemberID      uint64  `gorm:"index:idx_member_time,priority:1"`
	DeviceID      *uint64 `gorm:"index"`
	StoreID       *uint64 `gorm:"index:idx_store_time,priority:1"`
	ProductID     *uint64
	Amount        int64 `gorm:"not null"`
	PayAmount     int64 `gorm:"not null;default:0"`
	Status        int8  `gorm:"not null;index"`
	PayType       *int8
	PayTime       *time.Time
	RefundAmount  int64     `gorm:"not null;default:0"`
	TimesCost     int64     `gorm:"not null;default:0"`
	Remark        string    `gorm:"size:255"`
	CreatedAt     time.Time `gorm:"index:idx_member_time,priority:2;index:idx_store_time,priority:2"`
	UpdatedAt     time.Time
}

// TableName 指定订单表名 order_info。
func (OrderModel) TableName() string { return "order_info" }

// OrderLogModel 订单状态机流转日志模型, 表名 order_log。
type OrderLogModel struct {
	ID         uint64 `gorm:"primaryKey"`
	OrderID    uint64 `gorm:"index"`
	FromStatus int8   `gorm:"not null"`
	ToStatus   int8   `gorm:"not null"`
	Action     string `gorm:"size:32;not null"`
	Operator   string `gorm:"size:64"`
	Remark     string `gorm:"size:255"`
	CreatedAt  time.Time
}

// TableName 指定订单日志表名 order_log。
func (OrderLogModel) TableName() string { return "order_log" }

// OrderRepo 订单仓储, 封装订单/日志的增删改查与状态机事务。
type OrderRepo struct {
	db *gorm.DB
}

// NewOrderRepo 构造订单仓储。
func NewOrderRepo(db *gorm.DB) *OrderRepo { return &OrderRepo{db: db} }

func (r *OrderRepo) toModel(o *domain.Order) OrderModel {
	var payType *int8
	if o.PayType != nil {
		v := int8(*o.PayType)
		payType = &v
	}
	return OrderModel{
		ID: o.ID, OrderNo: o.OrderNo, OriginOrderNo: o.OriginOrderNo,
		Type: int8(o.Type), MemberID: o.MemberID,
		DeviceID: o.DeviceID, StoreID: o.StoreID, ProductID: o.ProductID,
		Amount: o.Amount, PayAmount: o.PayAmount, Status: int8(o.Status),
		PayType: payType, PayTime: o.PayTime, RefundAmount: o.RefundAmount,
		TimesCost: o.TimesCost,
		Remark:    o.Remark, CreatedAt: o.CreatedAt, UpdatedAt: o.UpdatedAt,
	}
}

func (r *OrderRepo) fromModel(m OrderModel) domain.Order {
	var payType *domain.PayType
	if m.PayType != nil {
		v := domain.PayType(*m.PayType)
		payType = &v
	}
	return domain.Order{
		ID: m.ID, OrderNo: m.OrderNo, OriginOrderNo: m.OriginOrderNo,
		Type: domain.OrderType(m.Type), MemberID: m.MemberID,
		DeviceID: m.DeviceID, StoreID: m.StoreID, ProductID: m.ProductID,
		Amount: m.Amount, PayAmount: m.PayAmount, Status: domain.OrderStatus(m.Status),
		PayType: payType, PayTime: m.PayTime, RefundAmount: m.RefundAmount,
		TimesCost: m.TimesCost,
		Remark:    m.Remark, CreatedAt: m.CreatedAt, UpdatedAt: m.UpdatedAt,
	}
}

// Create 新建订单, 写入后回填 ID 与时间戳。
func (r *OrderRepo) Create(ctx context.Context, o *domain.Order) error {
	m := r.toModel(o)
	if err := r.db.WithContext(ctx).Create(&m).Error; err != nil {
		return err
	}
	o.ID = m.ID
	o.CreatedAt = m.CreatedAt
	o.UpdatedAt = m.UpdatedAt
	return nil
}

// FindByNo 按订单号查询订单, 未找到返回 (nil, nil)。
func (r *OrderRepo) FindByNo(ctx context.Context, no string) (*domain.Order, error) {
	var m OrderModel
	err := r.db.WithContext(ctx).Where("order_no = ?", no).First(&m).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	d := r.fromModel(m)
	return &d, nil
}

// FindByID 按主键查询订单, 未找到返回 (nil, nil)。
func (r *OrderRepo) FindByID(ctx context.Context, id uint64) (*domain.Order, error) {
	var m OrderModel
	err := r.db.WithContext(ctx).Where("id = ?", id).First(&m).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	d := r.fromModel(m)
	return &d, nil
}

// UpdateStatus 状态机流转更新 + 写状态日志, 单事务
func (r *OrderRepo) UpdateStatus(ctx context.Context, o *domain.Order, from domain.OrderStatus, log *domain.OrderLog) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		res := tx.Model(&OrderModel{}).
			Where("id = ? AND status = ?", o.ID, int8(from)).
			Updates(map[string]any{
				"status":        int8(o.Status),
				"pay_amount":    o.PayAmount,
				"pay_type":      o.PayType,
				"pay_time":      o.PayTime,
				"refund_amount": o.RefundAmount,
				"updated_at":    time.Now(),
			})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return errors.New("order status changed by others")
		}
		if log != nil {
			lm := OrderLogModel{
				OrderID: log.OrderID, FromStatus: int8(log.FromStatus),
				ToStatus: int8(log.ToStatus), Action: log.Action,
				Operator: log.Operator, Remark: log.Remark, CreatedAt: time.Now(),
			}
			if err := tx.Create(&lm).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

// AddRefundAmount 原子累加已退金额(避免读-改-写在并发下丢失更新)
func (r *OrderRepo) AddRefundAmount(ctx context.Context, orderNo string, delta int64) error {
	return r.db.WithContext(ctx).Model(&OrderModel{}).
		Where("order_no = ?", orderNo).
		Update("refund_amount", gorm.Expr("refund_amount + ?", delta)).Error
}

// Update 仅更新非状态字段(pay_amount等已含在UpdateStatus)
func (r *OrderRepo) Update(ctx context.Context, o *domain.Order) error {
	m := r.toModel(o)
	return r.db.WithContext(ctx).Model(&OrderModel{}).Where("id = ?", o.ID).
		Updates(map[string]any{
			"pay_amount":    m.PayAmount,
			"pay_type":      m.PayType,
			"pay_time":      m.PayTime,
			"refund_amount": m.RefundAmount,
			"remark":        m.Remark,
			"updated_at":    time.Now(),
		}).Error
}

// ListByMember 按会员分页查询订单(按 id 倒序)。
func (r *OrderRepo) ListByMember(ctx context.Context, memberID uint64, page, size int) (int64, []domain.Order, error) {
	var total int64
	if err := r.db.WithContext(ctx).Model(&OrderModel{}).Where("member_id = ?", memberID).Count(&total).Error; err != nil {
		return 0, nil, err
	}
	var ms []OrderModel
	if err := r.db.WithContext(ctx).Where("member_id = ?", memberID).
		Order("id DESC").Offset((page - 1) * size).Limit(size).Find(&ms).Error; err != nil {
		return 0, nil, err
	}
	out := make([]domain.Order, 0, len(ms))
	for _, m := range ms {
		out = append(out, r.fromModel(m))
	}
	return total, out, nil
}

// ListFilter B端/mp 订单列表过滤条件
type ListFilter struct {
	MemberID *uint64 // mp 端必传(数据范围)
	StoreID  *uint64 // B端数据范围: nil=全平台
	Type     *int8
	Status   *int8
	OrderNo  string // 精确
	From     *time.Time
	To       *time.Time
}

// List 统一过滤列表(mp/B端共用)
func (r *OrderRepo) List(ctx context.Context, f ListFilter, page, size int) (int64, []domain.Order, error) {
	q := r.db.WithContext(ctx).Model(&OrderModel{})
	if f.MemberID != nil {
		q = q.Where("member_id = ?", *f.MemberID)
	}
	if f.StoreID != nil {
		q = q.Where("store_id = ?", *f.StoreID)
	}
	if f.Type != nil {
		q = q.Where("type = ?", *f.Type)
	}
	if f.Status != nil {
		q = q.Where("status = ?", *f.Status)
	}
	if f.OrderNo != "" {
		q = q.Where("order_no = ?", f.OrderNo)
	}
	if f.From != nil {
		q = q.Where("created_at >= ?", *f.From)
	}
	if f.To != nil {
		q = q.Where("created_at <= ?", *f.To)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return 0, nil, err
	}
	var ms []OrderModel
	if err := q.Order("id DESC").Offset((page - 1) * size).Limit(size).Find(&ms).Error; err != nil {
		return 0, nil, err
	}
	out := make([]domain.Order, 0, len(ms))
	for _, m := range ms {
		out = append(out, r.fromModel(m))
	}
	return total, out, nil
}

// ListByStore B端按门店查(数据范围由 service 控制是否传 storeID)
func (r *OrderRepo) ListByStore(ctx context.Context, storeID *uint64, page, size int) (int64, []domain.Order, error) {
	q := r.db.WithContext(ctx).Model(&OrderModel{})
	if storeID != nil {
		q = q.Where("store_id = ?", *storeID)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return 0, nil, err
	}
	var ms []OrderModel
	if err := q.Order("id DESC").Offset((page - 1) * size).Limit(size).Find(&ms).Error; err != nil {
		return 0, nil, err
	}
	out := make([]domain.Order, 0, len(ms))
	for _, m := range ms {
		out = append(out, r.fromModel(m))
	}
	return total, out, nil
}

// ListExpiredPending 查询超时未支付的充值订单(定时任务关闭用)
func (r *OrderRepo) ListExpiredPending(ctx context.Context, before time.Time, limit int) ([]domain.Order, error) {
	var ms []OrderModel
	err := r.db.WithContext(ctx).
		Where("type = ? AND status = ? AND created_at < ?",
			int8(domain.TypeRecharge), int8(domain.StatusPendingPay), before).
		Order("id ASC").Limit(limit).Find(&ms).Error
	if err != nil {
		return nil, err
	}
	out := make([]domain.Order, 0, len(ms))
	for _, m := range ms {
		out = append(out, r.fromModel(m))
	}
	return out, nil
}

// BatchClose 批量关闭订单(乐观: status 必须仍是待支付), 单事务写日志
func (r *OrderRepo) BatchClose(ctx context.Context, ids []uint64, operator string) (int64, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	var affected int64
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		res := tx.Model(&OrderModel{}).
			Where("id IN ? AND status = ?", ids, int8(domain.StatusPendingPay)).
			Updates(map[string]any{
				"status":     int8(domain.StatusClosed),
				"updated_at": time.Now(),
			})
		if res.Error != nil {
			return res.Error
		}
		affected = res.RowsAffected
		// 写状态机日志
		if affected > 0 {
			logs := make([]OrderLogModel, 0, len(ids))
			now := time.Now()
			for _, id := range ids {
				logs = append(logs, OrderLogModel{
					OrderID: id, FromStatus: int8(domain.StatusPendingPay),
					ToStatus: int8(domain.StatusClosed), Action: "expire_close",
					Operator: operator, Remark: "超时未支付自动关闭", CreatedAt: now,
				})
			}
			if err := tx.Create(&logs).Error; err != nil {
				return err
			}
		}
		return nil
	})
	return affected, err
}

// StatusAgg 按状态聚合结果项(状态/笔数/金额合计), 用于统计报表。
// SumByStatus 按状态聚合金额(统计报表用): SUM(pay_amount), COUNT(*)
type StatusAgg struct {
	Status int8
	Count  int64
	Amount int64
}

// SumByStatus 按状态聚合订单金额与笔数(统计报表用), 支持按门店和时间范围过滤。
func (r *OrderRepo) SumByStatus(ctx context.Context, storeID *uint64, typ domain.OrderType, from, to time.Time) ([]StatusAgg, error) {
	q := r.db.WithContext(ctx).Model(&OrderModel{}).
		Select("status, COUNT(*) as count, COALESCE(SUM(pay_amount),0) as amount").
		Where("type = ? AND created_at BETWEEN ? AND ?", int8(typ), from, to)
	if storeID != nil {
		q = q.Where("store_id = ?", *storeID)
	}
	var agg []StatusAgg
	err := q.Group("status").Scan(&agg).Error
	return agg, err
}

// DailyAgg 按天聚合金额(趋势图用): 日期, 笔数, 金额
type DailyAgg struct {
	Day    string `gorm:"column:day"`
	Count  int64
	Amount int64
}

// DailyAgg 按天聚合订单金额与笔数(趋势图用), 支持按门店和时间范围过滤。
func (r *OrderRepo) DailyAgg(ctx context.Context, storeID *uint64, typ domain.OrderType, from, to time.Time) ([]DailyAgg, error) {
	q := r.db.WithContext(ctx).Model(&OrderModel{}).
		Select("DATE(created_at) as day, COUNT(*) as count, COALESCE(SUM(pay_amount),0) as amount").
		Where("type = ? AND created_at BETWEEN ? AND ?", int8(typ), from, to)
	if storeID != nil {
		q = q.Where("store_id = ?", *storeID)
	}
	var agg []DailyAgg
	err := q.Group("day").Order("day ASC").Scan(&agg).Error
	return agg, err
}

// TopStoreAgg 门店排行聚合项: 门店 ID/名称/订单数/金额(LEFT JOIN store 取名称)
type TopStoreAgg struct {
	ID     uint64 `gorm:"column:store_id"`
	Name   string `gorm:"column:store_name"`
	Count  int64
	Amount int64
}

// TopStores 按门店聚合订单数与金额(排行榜用), 按订单数降序, 限 limit 条。
// JOIN store 表补全门店名称, 便于统计层直接返回无需二次查询。
func (r *OrderRepo) TopStores(ctx context.Context, storeID *uint64, typ domain.OrderType, from, to time.Time, limit int) ([]TopStoreAgg, error) {
	q := r.db.WithContext(ctx).Table("order_info o").
		Select("o.store_id as id, s.name as store_name, COUNT(*) as count, COALESCE(SUM(o.pay_amount),0) as amount").
		Joins("LEFT JOIN store s ON s.id = o.store_id").
		Where("o.type = ? AND o.created_at BETWEEN ? AND ? AND o.store_id IS NOT NULL", int8(typ), from, to)
	if storeID != nil {
		q = q.Where("o.store_id = ?", *storeID)
	}
	var agg []TopStoreAgg
	err := q.Group("o.store_id").Order("count DESC").Limit(limit).Scan(&agg).Error
	return agg, err
}

// TopDeviceAgg 设备排行聚合项: 设备 ID/名称/订单数/金额(LEFT JOIN device 取名称)
type TopDeviceAgg struct {
	ID     uint64 `gorm:"column:device_id"`
	Name   string `gorm:"column:device_name"`
	Count  int64
	Amount int64
}

// TopDevices 按设备聚合订单数与金额(排行榜用), 按订单数降序, 限 limit 条。
// JOIN device 表补全设备名称, 便于统计层直接返回无需二次查询。
func (r *OrderRepo) TopDevices(ctx context.Context, storeID *uint64, typ domain.OrderType, from, to time.Time, limit int) ([]TopDeviceAgg, error) {
	q := r.db.WithContext(ctx).Table("order_info o").
		Select("o.device_id as id, d.name as device_name, COUNT(*) as count, COALESCE(SUM(o.pay_amount),0) as amount").
		Joins("LEFT JOIN device d ON d.id = o.device_id").
		Where("o.type = ? AND o.created_at BETWEEN ? AND ? AND o.device_id IS NOT NULL", int8(typ), from, to)
	if storeID != nil {
		q = q.Where("o.store_id = ?", *storeID)
	}
	var agg []TopDeviceAgg
	err := q.Group("o.device_id").Order("count DESC").Limit(limit).Scan(&agg).Error
	return agg, err
}
