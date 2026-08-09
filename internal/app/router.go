package app

import (
	"hydrogen-drink/water-server/internal/middleware"
	"hydrogen-drink/water-server/internal/module/system/domain"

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

		mpAuthGroup.GET("/recharge/packages", c.PaymentH.Packages)
		mpAuthGroup.POST("/recharge/orders", c.PaymentH.Recharge)

		mpAuthGroup.POST("/orders/consume", c.OrderH.CreateConsume)
		mpAuthGroup.POST("/orders/:order_no/refund", c.OrderH.RequestRefund)
		mpAuthGroup.GET("/orders", c.OrderH.List)
		mpAuthGroup.GET("/orders/detail/:order_no", c.OrderH.MpDetail)

		mpAuthGroup.GET("/devices/:sn", c.DeviceH.MpDevice)

		mpAuthGroup.GET("/products", c.ProductH.ListForDevice)
	}

	// ===== B端管理后台 (admin) =====
	adminAuth := middleware.JWTAuth(c.JwtMgr, "admin")
	admin := api.Group("/admin")
	admin.POST("/auth/login", c.SysH.Login)
	admin.POST("/auth/register", c.SysH.Register)
	admin.POST("/auth/send-code", c.SysH.SendCode)
	admin.POST("/auth/login-by-mobile", c.SysH.LoginByMobile)
	admin.POST("/auth/reset-password-by-mobile", c.SysH.ResetPasswordByMobile)
	// 写操作审计中间件: 异步落 sys_op_log
	adminAuthGroup := admin.Group("", adminAuth, middleware.AuditLog(NewOpRecorder(c.SysSvc)))
	{
		adminAuthGroup.POST("/auth/logout", c.SysH.Logout)
		adminAuthGroup.GET("/auth/me", c.SysH.Me)
		adminAuthGroup.POST("/auth/change-password", c.SysH.ChangePassword)
		adminAuthGroup.GET("/menus", c.SysH.Menus)

		adminAuthGroup.GET("/members", middleware.RequirePerm(domain.PermMemberMenu), c.UserH.AdminList)
		adminAuthGroup.GET("/members/:id/wallet-logs", middleware.RequirePerm(domain.PermMemberMenu), c.WalletH.AdminLogs)
		adminAuthGroup.POST("/members/:id/adjust", middleware.RequirePerm(domain.PermMemberMenu), c.WalletH.AdminAdjust)
		// 会员编辑(昵称/手机号/状态/门店ID, open_id 不可改); 服务端按菜单位校验, 按钮位仅前端显隐
		adminAuthGroup.PUT("/members/:id", middleware.RequirePerm(domain.PermMemberMenu), c.UserH.AdminUpdate)

		adminAuthGroup.GET("/devices", middleware.RequirePerm(domain.PermDeviceMenu), c.DeviceH.AdminList)
		// 静态路由优先于 :id 动态路由, 避免 Gin 路由树冲突
		adminAuthGroup.GET("/devices/template", middleware.RequirePerm(domain.PermDeviceMenu), c.DeviceH.DownloadTemplate)
		adminAuthGroup.POST("/devices/import", middleware.RequirePerm(domain.PermDeviceMenu), c.DeviceH.BatchImport)
		adminAuthGroup.GET("/devices/:id", middleware.RequirePerm(domain.PermDeviceMenu), c.DeviceH.Detail)
		adminAuthGroup.POST("/devices", middleware.RequirePerm(domain.PermDeviceMenu), c.DeviceH.Create)
		adminAuthGroup.PUT("/devices/:id", middleware.RequirePerm(domain.PermDeviceMenu), c.DeviceH.Update)
		adminAuthGroup.DELETE("/devices/:id", middleware.RequirePerm(domain.PermDeviceMenu), c.DeviceH.Delete)
		adminAuthGroup.POST("/devices/:id/bind_store", middleware.RequirePerm(domain.PermDeviceMenu), c.DeviceH.BindStore)
		adminAuthGroup.POST("/devices/:id/status", middleware.RequirePerm(domain.PermDeviceMenu), c.DeviceH.SetStatus)
		adminAuthGroup.POST("/devices/:id/online", middleware.RequirePerm(domain.PermDeviceMenu), c.DeviceH.SetOnline)

		adminAuthGroup.GET("/orders", middleware.RequirePerm(domain.PermOrderMenu), c.OrderH.AdminList)
		adminAuthGroup.GET("/orders/:id", middleware.RequirePerm(domain.PermOrderMenu), c.OrderH.AdminDetail)
		adminAuthGroup.POST("/refunds/:id/audit", middleware.RequirePerm(domain.PermRefundMenu), c.OrderH.AuditRefund)

		adminAuthGroup.GET("/stores", middleware.RequirePerm(domain.PermStoreMenu), c.StoreH.List)
		adminAuthGroup.GET("/stores/all", middleware.RequirePerm(domain.PermStoreMenu), c.StoreH.ListAll)
		adminAuthGroup.GET("/stores/:id", middleware.RequirePerm(domain.PermStoreMenu), c.StoreH.Detail)
		adminAuthGroup.POST("/stores", middleware.RequirePerm(domain.PermStoreMenu), c.StoreH.Create)
		adminAuthGroup.PUT("/stores/:id", middleware.RequirePerm(domain.PermStoreMenu), c.StoreH.Update)
		adminAuthGroup.POST("/stores/:id/status", middleware.RequirePerm(domain.PermStoreMenu), c.StoreH.SetStatus)
		adminAuthGroup.DELETE("/stores/:id", middleware.RequirePerm(domain.PermStoreMenu), c.StoreH.Delete)

		adminAuthGroup.GET("/products", middleware.RequirePerm(domain.PermProductMenu), c.ProductH.AdminList)
		adminAuthGroup.POST("/products", middleware.RequirePerm(domain.PermProductMenu), c.ProductH.Create)
		adminAuthGroup.PUT("/products/:id", middleware.RequirePerm(domain.PermProductMenu), c.ProductH.Update)
		adminAuthGroup.GET("/stores/:id/products", middleware.RequirePerm(domain.PermStoreMenu), c.ProductH.StorePrices)
		adminAuthGroup.POST("/stores/:id/products", middleware.RequirePerm(domain.PermStoreMenu), c.ProductH.SetStorePrice)

		adminAuthGroup.GET("/stats/dashboard", middleware.RequirePerm(domain.PermStatsMenu), c.StatsH.Dashboard)
		adminAuthGroup.GET("/stats/revenue", middleware.RequirePerm(domain.PermStatsMenu), c.StatsH.RevenueTrend)
		adminAuthGroup.GET("/stats/orders", middleware.RequirePerm(domain.PermStatsMenu), c.StatsH.OrderDistribution)
		adminAuthGroup.GET("/stats/devices", middleware.RequirePerm(domain.PermStatsMenu), c.StatsH.DeviceDistribution)
		adminAuthGroup.GET("/stats/top-stores", middleware.RequirePerm(domain.PermStatsMenu), c.StatsH.TopStores)
		adminAuthGroup.GET("/stats/top-devices", middleware.RequirePerm(domain.PermStatsMenu), c.StatsH.TopDevices)

		// 管理员管理(仅超管可见)
		adminAuthGroup.GET("/roles", middleware.RequirePerm(domain.PermAdminMenu), c.SysH.RoleList)
		adminAuthGroup.POST("/roles", middleware.RequirePerm(domain.PermAdminMenu), c.SysH.RoleCreate)
		adminAuthGroup.PUT("/roles/:id", middleware.RequirePerm(domain.PermAdminMenu), c.SysH.RoleUpdate)
		adminAuthGroup.DELETE("/roles/:id", middleware.RequirePerm(domain.PermAdminMenu), c.SysH.RoleDelete)
		adminAuthGroup.GET("/roles/:id/permissions", middleware.RequirePerm(domain.PermAdminMenu), c.SysH.RolePermissionIDs)
		adminAuthGroup.POST("/roles/:id/permissions", middleware.RequirePerm(domain.PermAdminMenu), c.SysH.RoleAssignPermissions)
		adminAuthGroup.GET("/permissions", middleware.RequirePerm(domain.PermAdminMenu), c.SysH.PermissionTree)
		adminAuthGroup.GET("/admins", middleware.RequirePerm(domain.PermAdminMenu), c.SysH.AdminList)
		adminAuthGroup.POST("/admins", middleware.RequirePerm(domain.PermAdminMenu), c.SysH.AdminCreate)
		adminAuthGroup.PUT("/admins/:id", middleware.RequirePerm(domain.PermAdminMenu), c.SysH.AdminUpdate)
		adminAuthGroup.POST("/admins/:id/reset_password", middleware.RequirePerm(domain.PermAdminMenu), c.SysH.AdminResetPassword)
		adminAuthGroup.POST("/admins/:id/status", middleware.RequirePerm(domain.PermAdminMenu), c.SysH.AdminSetStatus)
		adminAuthGroup.DELETE("/admins/:id", middleware.RequirePerm(domain.PermAdminMenu), c.SysH.AdminDelete)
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
