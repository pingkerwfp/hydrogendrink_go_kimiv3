package app

import (
	"hydrogen-drink/water-server/internal/middleware"

	"github.com/gin-gonic/gin"
)

// SetupRouter 装配所有路由
func (c *Container) SetupRouter() *gin.Engine {
	if c.Cfg.App.Env == "prod" {
		gin.SetMode(gin.ReleaseMode)
	}
	r := gin.New()
	r.Use(middleware.Recover(), middleware.Trace(), middleware.AccessLog(), middleware.Cors())

	// 全局中间件: 公共
	api := r.Group("/api/v1")

	// ===== 小程序端 (mp) =====
	mpAuth := middleware.JWTAuth(c.JwtMgr, "mp")
	mp := api.Group("/mp")
	mp.POST("/auth/login", c.UserH.WxLogin)
	mpAuthGroup := mp.Group("", mpAuth)
	{
		mpAuthGroup.POST("/auth/mobile", c.UserH.BindMobile)
		mpAuthGroup.GET("/member/profile", c.UserH.Profile)

		mpAuthGroup.GET("/wallet", c.WalletH.Balance)
		mpAuthGroup.GET("/wallet/logs", c.WalletH.Logs)

		mpAuthGroup.POST("/recharge/orders", c.PaymentH.Recharge)

		mpAuthGroup.POST("/orders/consume", c.OrderH.CreateConsume)
		mpAuthGroup.POST("/orders/:id/refund", c.OrderH.RequestRefund)
		mpAuthGroup.GET("/orders", c.OrderH.List)

		mpAuthGroup.GET("/devices/:sn", c.DeviceH.MpDevice)

		mpAuthGroup.GET("/products", c.ProductH.ListForDevice)
	}

	// ===== B端管理后台 (admin) =====
	adminAuth := middleware.JWTAuth(c.JwtMgr, "admin")
	admin := api.Group("/admin")
	admin.POST("/auth/login", c.SysH.Login)
	adminAuthGroup := admin.Group("", adminAuth)
	{
		adminAuthGroup.POST("/auth/logout", c.SysH.Logout)
		adminAuthGroup.GET("/menus", c.SysH.Menus)

		adminAuthGroup.GET("/members", middleware.RequirePerm("member:list"), c.UserH.AdminList)

		adminAuthGroup.GET("/devices", middleware.RequirePerm("device:list"), c.DeviceH.AdminList)
		adminAuthGroup.POST("/devices/:id/bind_store", middleware.RequirePerm("device:bind"), c.DeviceH.BindStore)
		adminAuthGroup.POST("/devices/:id/status", middleware.RequirePerm("device:status"), c.DeviceH.SetStatus)

		adminAuthGroup.GET("/orders", middleware.RequirePerm("order:list"), c.OrderH.AdminList)
		adminAuthGroup.POST("/refunds/:id/audit", middleware.RequirePerm("refund:audit"), c.OrderH.AuditRefund)

		adminAuthGroup.GET("/stores", middleware.RequirePerm("store:list"), c.StoreH.List)
		adminAuthGroup.GET("/stores/all", middleware.RequirePerm("store:list"), c.StoreH.ListAll)
		adminAuthGroup.GET("/stores/:id", middleware.RequirePerm("store:list"), c.StoreH.Detail)
		adminAuthGroup.POST("/stores", middleware.RequirePerm("store:create"), c.StoreH.Create)
		adminAuthGroup.PUT("/stores/:id", middleware.RequirePerm("store:update"), c.StoreH.Update)
		adminAuthGroup.POST("/stores/:id/status", middleware.RequirePerm("store:update"), c.StoreH.SetStatus)

		adminAuthGroup.GET("/products", middleware.RequirePerm("product:list"), c.ProductH.AdminList)
		adminAuthGroup.POST("/products", middleware.RequirePerm("product:update"), c.ProductH.Create)
		adminAuthGroup.PUT("/products/:id", middleware.RequirePerm("product:update"), c.ProductH.Update)
		adminAuthGroup.GET("/stores/:id/products", middleware.RequirePerm("store:list"), c.ProductH.StorePrices)
		adminAuthGroup.POST("/stores/:id/products", middleware.RequirePerm("store:update"), c.ProductH.SetStorePrice)

		adminAuthGroup.GET("/stats/dashboard", middleware.RequirePerm("stats:view"), c.StatsH.Dashboard)
		adminAuthGroup.GET("/stats/revenue", middleware.RequirePerm("stats:view"), c.StatsH.RevenueTrend)
		adminAuthGroup.GET("/stats/orders", middleware.RequirePerm("stats:view"), c.StatsH.OrderDistribution)
		adminAuthGroup.GET("/stats/devices", middleware.RequirePerm("stats:view"), c.StatsH.DeviceDistribution)
	}

	// ===== 设备/支付回调(无需JWT, 自带签名校验) =====
	open := api.Group("")
	{
		open.POST("/iot/callback", c.IotH.Callback)
		open.POST("/pay/wechat/notify", c.PaymentH.WxNotify)
		open.POST("/pay/wechat/refund/notify", c.PaymentH.WxRefundNotify)
	}

	// WebSocket (B端实时大盘)
	api.GET("/ws/device", adminAuth, c.WsHub.HandleWS)

	// 健康检查
	r.GET("/health", func(ctx *gin.Context) {
		ctx.JSON(200, gin.H{"status": "ok"})
	})

	return r
}
