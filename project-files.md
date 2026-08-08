# 项目文件结构(后端 Go 服务,排除 web 目录)

> 本文档列出项目中除 `web/`(小程序前端)外的所有源文件路径。
> 后端为 Go 语言,采用模块化(DDD 风格)目录组织。

## 根目录

- `.gitignore`
- `go.mod`
- `go.sum`
- `Makefile`
- `gpt_flow.md`

## cmd/ — 程序入口

- `cmd/server/main.go`

## configs/ — 配置文件

- `configs/config.yaml`(本地开发)
- `configs/config.docker.yaml`(Docker 环境)

## deploy/ — 容器化部署

- `deploy/docker/Dockerfile`
- `deploy/docker/docker-compose.yml`

## internal/app/ — 应用装配(依赖注入/路由)

- `internal/app/adapters.go`
- `internal/app/container.go`
- `internal/app/resolvers.go`
- `internal/app/router.go`
- `internal/app/stats_adapters.go`

## internal/eventbus/ — 事件总线

- `internal/eventbus/eventbus.go`

## internal/middleware/ — HTTP 中间件

- `internal/middleware/middleware.go`

## internal/module/ — 业务模块

> 每个模块遵循 `api`(HTTP handler)/ `domain`(领域模型)/ `repo`(仓储)/ `service`(业务逻辑)分层。

### device(设备)

- `internal/module/device/api/handler.go`
- `internal/module/device/domain/device.go`
- `internal/module/device/repo/device.go`
- `internal/module/device/service/service.go`

### iot(物联网)

- `internal/module/iot/api/handler.go`
- `internal/module/iot/mqtt/client.go`
- `internal/module/iot/service/service.go`
- `internal/module/iot/ws/hub.go`

### order(订单)

- `internal/module/order/api/handler.go`
- `internal/module/order/domain/order.go`
- `internal/module/order/repo/order.go`
- `internal/module/order/service/service.go`

### payment(支付)

- `internal/module/payment/api/handler.go`
- `internal/module/payment/domain/payment.go`
- `internal/module/payment/repo/payment.go`
- `internal/module/payment/service/service.go`

### statistics(统计)

- `internal/module/statistics/api/handler.go`
- `internal/module/statistics/service/service.go`

### store(门店)

- `internal/module/store/api/handler.go`
- `internal/module/store/domain/store.go`
- `internal/module/store/repo/store.go`
- `internal/module/store/service/service.go`

### system(系统/管理员)

- `internal/module/system/api/handler.go`
- `internal/module/system/domain/admin.go`
- `internal/module/system/repo/admin.go`
- `internal/module/system/service/service.go`

### user(会员)

- `internal/module/user/api/handler.go`
- `internal/module/user/domain/member.go`
- `internal/module/user/repo/member.go`
- `internal/module/user/service/service.go`

### wallet(钱包)

- `internal/module/wallet/api/handler.go`
- `internal/module/wallet/domain/wallet.go`
- `internal/module/wallet/repo/wallet.go`
- `internal/module/wallet/service/service.go`

## internal/pkg/ — 基础库

- `internal/pkg/cache/cache.go`(Redis 缓存)
- `internal/pkg/config/config.go`(配置加载)
- `internal/pkg/db/db.go`(MySQL/GORM)
- `internal/pkg/errcode/errcode.go`(错误码)
- `internal/pkg/idgen/idgen.go`(ID 生成)
- `internal/pkg/jwt/jwt.go`(JWT 鉴权)
- `internal/pkg/logger/logger.go`(日志)
- `internal/pkg/pay/pay.go`(支付)
- `internal/pkg/response/response.go`(统一响应)
- `internal/pkg/wechat/wechat.go`(微信对接)

## logs/ — 运行日志(运行时生成)

- `logs/error.log`
- `logs/info.log`

## migrations/ — 数据库迁移

- `migrations/001_init.sql`(建表 + 初始数据)
