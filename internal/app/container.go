// Package app 是应用的装配层: 初始化基础设施、按依赖顺序装配各模块 Service/Handler,
// 并暴露统一的 Container 与路由入口, 供 main 调用。
package app

import (
	"context"
	"time"

	"hydrogen-drink/water-server/internal/eventbus"
	devapi "hydrogen-drink/water-server/internal/module/device/api"
	devrepo "hydrogen-drink/water-server/internal/module/device/repo"
	devservice "hydrogen-drink/water-server/internal/module/device/service"
	iotapi "hydrogen-drink/water-server/internal/module/iot/api"
	iotmqtt "hydrogen-drink/water-server/internal/module/iot/mqtt"
	iotservice "hydrogen-drink/water-server/internal/module/iot/service"
	iotws "hydrogen-drink/water-server/internal/module/iot/ws"
	orderapi "hydrogen-drink/water-server/internal/module/order/api"
	orderrepo "hydrogen-drink/water-server/internal/module/order/repo"
	orderservice "hydrogen-drink/water-server/internal/module/order/service"
	paymentapi "hydrogen-drink/water-server/internal/module/payment/api"
	paymentrepo "hydrogen-drink/water-server/internal/module/payment/repo"
	paymentservice "hydrogen-drink/water-server/internal/module/payment/service"
	productapi "hydrogen-drink/water-server/internal/module/product/api"
	productrepo "hydrogen-drink/water-server/internal/module/product/repo"
	productservice "hydrogen-drink/water-server/internal/module/product/service"
	statsapi "hydrogen-drink/water-server/internal/module/statistics/api"
	statservice "hydrogen-drink/water-server/internal/module/statistics/service"
	storeapi "hydrogen-drink/water-server/internal/module/store/api"
	storerepo "hydrogen-drink/water-server/internal/module/store/repo"
	storeservice "hydrogen-drink/water-server/internal/module/store/service"
	sysapi "hydrogen-drink/water-server/internal/module/system/api"
	sysrepo "hydrogen-drink/water-server/internal/module/system/repo"
	sysservice "hydrogen-drink/water-server/internal/module/system/service"
	userapi "hydrogen-drink/water-server/internal/module/user/api"
	userrepo "hydrogen-drink/water-server/internal/module/user/repo"
	userservice "hydrogen-drink/water-server/internal/module/user/service"
	walletapi "hydrogen-drink/water-server/internal/module/wallet/api"
	walletrepo "hydrogen-drink/water-server/internal/module/wallet/repo"
	walletservice "hydrogen-drink/water-server/internal/module/wallet/service"
	"hydrogen-drink/water-server/internal/pkg/config"
	"hydrogen-drink/water-server/internal/pkg/db"
	"hydrogen-drink/water-server/internal/pkg/jwt"
	"hydrogen-drink/water-server/internal/pkg/logger"
	"hydrogen-drink/water-server/internal/pkg/pay"
	"hydrogen-drink/water-server/internal/pkg/scheduler"
	"hydrogen-drink/water-server/internal/pkg/sms"
	"hydrogen-drink/water-server/internal/pkg/wechat"

	"go.uber.org/zap"
)

// Container 全局依赖容器(进程内单例, 装配所有模块)
type Container struct {
	Cfg *config.Config

	JwtMgr *jwt.Manager
	WxCli  *wechat.Client
	PayCli pay.Payment

	Bus *eventbus.Bus

	// services
	UserSvc    *userservice.Service
	WalletSvc  *walletservice.Service
	OrderSvc   *orderservice.Service
	PaymentSvc *paymentservice.Service
	DeviceSvc  *devservice.Service
	IotSvc     *iotservice.Service
	SysSvc     *sysservice.Service
	StoreSvc   *storeservice.Service
	StatsSvc   *statservice.Service
	ProductSvc *productservice.Service

	// handlers
	UserH    *userapi.Handler
	WalletH  *walletapi.Handler
	OrderH   *orderapi.Handler
	PaymentH *paymentapi.Handler
	DeviceH  *devapi.Handler
	IotH     *iotapi.Handler
	SysH     *sysapi.Handler
	StoreH   *storeapi.Handler
	StatsH   *statsapi.Handler
	ProductH *productapi.Handler

	// infra
	MqttCli   *iotmqtt.Client
	WsHub     *iotws.Hub
	Scheduler *scheduler.Scheduler
}

// NewContainer 创建并装配容器: 先初始化基础设施(JWT/微信/支付/事件总线),
// 再按依赖顺序装配 user -> wallet -> order -> payment -> device -> product -> iot -> system -> store -> statistics,
// 最后注册定时任务。
func NewContainer(cfg *config.Config) (*Container, error) {
	c := &Container{Cfg: cfg}

	// 基础设施
	c.JwtMgr = jwt.New(cfg.JWT)
	c.WxCli = wechat.New(cfg.Wechat)
	// 真实环境用 pay.NewWxPay, 本地/测试可换 pay.MockPay
	c.PayCli = pay.NewWxPay(cfg.Wechat)
	c.Bus = eventbus.New()

	// === 模块装配(注意依赖顺序: user -> wallet -> order -> payment -> device -> iot -> system) ===

	// user
	userRepo := userrepo.NewMemberRepo(db.DB())
	// wallet 先建, 因为 user.WxLogin 注册时需要 wallet.InitWallet
	walletRepo := walletrepo.NewWalletRepo(db.DB())
	c.WalletSvc = walletservice.New(walletRepo, c.Bus)
	walletInit := NewWalletInitializer(c.WalletSvc)
	c.UserSvc = userservice.New(userRepo, c.WxCli, c.JwtMgr, walletInit)
	c.UserH = userapi.New(c.UserSvc)

	c.WalletH = walletapi.New(c.WalletSvc)

	// order
	orderRepo := orderrepo.NewOrderRepo(db.DB())
	c.OrderSvc = orderservice.New(orderRepo, c.Bus)
	// order 需要 wallet 提供消费预冻结(下单占用额度, 防透支)
	c.OrderSvc.SetWalletReserver(c.WalletSvc)
	c.OrderH = orderapi.New(c.OrderSvc)

	// payment
	paymentRepo := paymentrepo.NewPaymentRepo(db.DB())
	c.PaymentSvc = paymentservice.New(paymentRepo, c.PayCli, cfg.Wechat)
	// 注入跨模块依赖
	c.PaymentSvc.SetPaidMarker(NewOrderPaidMarker(c.OrderSvc))
	c.PaymentSvc.SetRefundDone(NewOrderRefundDone(c.OrderSvc))
	c.PaymentSvc.SetOpenIDResolver(NewMemberOpenIDResolver(c.UserSvc))
	c.PaymentH = paymentapi.New(c.PaymentSvc, c.OrderSvc)

	// device
	devRepo := devrepo.NewDeviceRepo(db.DB())
	c.DeviceSvc = devservice.New(devRepo, c.Bus)
	c.DeviceH = devapi.New(c.DeviceSvc)
	// order 需要 device 提供设备信息
	c.OrderSvc.SetDeviceProvider(NewDeviceProvider(c.DeviceSvc))

	// product (依赖 device 解析设备归属门店)
	productRepo := productrepo.NewProductRepo(db.DB())
	c.ProductSvc = productservice.New(productRepo)
	c.ProductSvc.SetDeviceResolver(c.DeviceSvc)
	c.ProductH = productapi.New(c.ProductSvc)
	// order 需要 product 提供服务端定价
	c.OrderSvc.SetPriceResolver(c.ProductSvc)

	// iot
	c.MqttCli = iotmqtt.New(cfg.MQTT)
	c.IotSvc = iotservice.New(c.MqttCli, c.DeviceSvc)
	c.IotSvc.SetOrderService(c.OrderSvc)
	c.IotSvc.SetDispenseHandler(NewOrderDispenseHandler(c.OrderSvc))
	c.IotH = iotapi.New(c.IotSvc)
	// order 需要 iot 提供指令下发
	c.OrderSvc.SetDispenseSender(c.IotSvc)
	// order 需要 payment 提供退款
	c.OrderSvc.SetPaymentRefunder(NewPaymentRefunder(c.PaymentSvc.Refund))

	// ws hub (订阅设备状态事件广播)
	c.WsHub = iotws.NewHub()
	c.Bus.Subscribe("iot.device.status_changed", func(ctx context.Context, e eventbus.Event) error {
		ev := e.(eventbus.DeviceStatusChangedEvent)
		return c.WsHub.OnDeviceStatusChanged(ctx, ev)
	})

	// system
	sysRepo := sysrepo.NewAdminRepo(db.DB())
	smsSender := sms.NewMock()
	c.SysSvc = sysservice.New(sysRepo, c.JwtMgr, smsSender, cfg.SMS)
	c.SysH = sysapi.New(c.SysSvc)

	// store
	storeRepo := storerepo.NewStoreRepo(db.DB())
	c.StoreSvc = storeservice.New(storeRepo)
	c.StoreH = storeapi.New(c.StoreSvc)

	// statistics (注入各模块数据提供者, 通过适配器解耦)
	c.StatsSvc = statservice.New()
	c.StatsSvc.SetOrderProvider(NewOrderStatsProvider(c.OrderSvc))
	c.StatsSvc.SetMemberProvider(NewMemberStatsProvider(c.UserSvc))
	c.StatsSvc.SetDeviceProvider(NewDeviceStatsProvider(c.DeviceSvc))
	c.StatsH = statsapi.New(c.StatsSvc)

	// 定时任务 (生命周期由 main 管理: Start/Stop)
	c.Scheduler = scheduler.New()
	c.Scheduler.Add(scheduler.Job{
		Name:     "close-expired-recharge",
		Interval: time.Minute,
		Fn: func(ctx context.Context) error {
			// 充值单 30 分钟未支付自动关闭
			return c.OrderSvc.CloseExpiredRecharge(ctx, time.Now().Add(-30*time.Minute))
		},
	})

	logger.L().Info("container initialized", zap.Int("modules", 10))
	return c, nil
}

// MiddlewareAccessTTL 给中间件用(此处未直接使用, 预留)
func (c *Container) MiddlewareAccessTTL() int { return c.Cfg.JWT.AccessTTL }
