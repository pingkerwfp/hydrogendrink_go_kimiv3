# 项目文件结构（后端 Go 服务）

> 本文档描述后端 Go 服务（模块名 `hydrogen-drink/water-server`）的完整目录结构与每个文件的职责。
> 前端（小程序 `hydrogendrink_mp`、管理后台 `hydrogendrink_web`）为独立工程，不在本目录内。
> 后端采用 **DDD 风格的模块化目录**：每个业务模块按 `api`(HTTP 入口) / `domain`(领域模型) / `repo`(数据持久) / `service`(业务逻辑) 分层。

## 根目录

| 文件 | 说明 |
| --- | --- |
| `go.mod` / `go.sum` | Go 1.24 模块定义与依赖锁定（gin / gorm / paho.mqtt / go-redis / zap / lumberjack 等） |
| `Makefile` | 构建/运行/测试/lint/迁移/Docker 等常用目标入口 |
| `.gitignore` | Git 忽略规则（bin/、logs/、.idea/ 等） |
| `project-files.md` | 本文件，项目结构说明 |
| `README.md` | 项目总览与快速开始 |
| `gpt_flow.md` | 业务流程梳理笔记 |

## cmd/ — 程序入口

| 文件 | 说明 |
| --- | --- |
| `cmd/server/main.go` | HTTP 服务入口：加载配置 → 初始化日志/MySQL/Redis → 装配依赖容器 → 启动 MQTT/调度器/HTTP，支持信号优雅退出 |

## configs/ — 配置文件

| 文件 | 说明 |
| --- | --- |
| `configs/config.yaml` | 本地开发配置（MySQL 13306 / Redis 6379 / MQTT 1883 / 微信占位） |
| `configs/config.docker.yaml` | Docker 环境配置，主机名使用 compose 服务名（mysql/redis/emqx） |

配置顶层结构：`app` / `mysql` / `redis` / `jwt` / `mqtt` / `wechat` / `log`，对应 `internal/pkg/config/config.go`。

## deploy/ — 容器化部署

| 文件 | 说明 |
| --- | --- |
| `deploy/docker/Dockerfile` | 多阶段构建 Go 1.24 二进制，支持 GOPROXY 构建参数 |
| `deploy/docker/docker-compose.yml` | 一键启动 MySQL 8.4 / Redis 8 / EMQX 5.8 / 迁移 / 应用，含健康检查与启动顺序 |

## migrations/ — 数据库迁移

| 文件 | 说明 |
| --- | --- |
| `migrations/init.sql` | 全量建表 + 初始数据脚本（合并自原增量 001~004）。包含：会员/钱包(双账户)/订单/商品定价/设备/门店/支付/RBAC/审计日志等全量表，及超管、角色、**数字权限（5 级编码）**、商品种子数据 |

> 数据库名统一为 `water`。当前为单文件全量模式（`make migrate-up` 直接 source），字段变更直接改本文件；正式上线后再引入增量迁移文件。

## internal/app/ — 应用装配（依赖注入 / 路由）

| 文件 | 说明 |
| --- | --- |
| `internal/app/container.go` | 全局依赖容器 `Container`：按依赖顺序装配 10 个模块（user→wallet→order→payment→device→product→iot→system→store→statistics）与调度器 |
| `internal/app/router.go` | 装配全部 HTTP 路由：mp 小程序端 / admin 管理后台(含权限校验+审计) / open 设备与支付回调 / WebSocket / 健康检查 |
| `internal/app/adapters.go` | 跨模块适配器：把各模块 service 适配为对方所需接口（设备信息/支付退款/订单标记/出水回调/审计记录器） |
| `internal/app/resolvers.go` | 跨模块解析器适配器（会员 OpenID 解析、钱包初始化器等） |
| `internal/app/stats_adapters.go` | 统计模块的数据提供者适配器（订单/会员/设备统计） |

## internal/eventbus/ — 进程内事件总线

| 文件 | 说明 |
| --- | --- |
| `internal/eventbus/eventbus.go` | 极简发布订阅总线，解耦模块间异步事件（如设备状态变更 → WebSocket 广播） |

## internal/middleware/ — HTTP 中间件

| 文件 | 说明 |
| --- | --- |
| `internal/middleware/middleware.go` | 通用中间件：Trace(链路 ID)、Cors、AccessLog(访问日志)、Recover(panic 恢复)、JWTAuth(mp/admin 双 subject)、RequirePerm(接口级权限)、UID/Username/StoreID 上下文取值 |
| `internal/middleware/audit.go` | 管理端写操作审计中间件：自动拦截 POST/PUT/DELETE，按路由推断模块/动作，异步落 `sys_op_log` |

## internal/module/ — 业务模块

> 每个模块遵循 `api` / `domain` / `repo` / `service` 分层。下表按模块列出。

### device（设备）

| 文件 | 说明 |
| --- | --- |
| `internal/module/device/api/handler.go` | 设备 HTTP handler：B 端 CRUD/绑店/状态、小程序扫码查设备 |
| `internal/module/device/domain/device.go` | 设备聚合根与状态枚举（1正常 2故障 3维护） |
| `internal/module/device/repo/device.go` | 设备 GORM 仓储，含状态遥测日志写入 |
| `internal/module/device/service/service.go` | 设备业务逻辑：在线状态(Redis TTL)、为订单提供设备归属门店 |

### iot（物联网）

| 文件 | 说明 |
| --- | --- |
| `internal/module/iot/api/handler.go` | IoT 回调入口（设备出水结果上报） |
| `internal/module/iot/mqtt/client.go` | MQTT 客户端：连接/自动重连/重订阅、出水指令下发 |
| `internal/module/iot/service/service.go` | IoT 业务：topic 订阅分派、出水回调→订单状态推进 |
| `internal/module/iot/ws/hub.go` | WebSocket Hub：B 端实时大盘推送，客户端连接管理与广播 |

### order（订单）

| 文件 | 说明 |
| --- | --- |
| `internal/module/order/api/handler.go` | 订单 HTTP handler：扫码取水下单、退款申请、小程序列表/详情、B 端列表/详情/退款审核 |
| `internal/module/order/domain/order.go` | 订单聚合根、状态机定义（充值/消费/退款三套流转）、支付方式枚举、退款校验 |
| `internal/module/order/domain/order_test.go` | 状态机与退款校验单测 |
| `internal/module/order/repo/order.go` | 订单 GORM 仓储，含状态聚合、按日聚合统计 |
| `internal/module/order/service/service.go` | 订单业务：下单(服务端定价+预冻结)、出水回调(实扣+流水)、退款、状态机驱动、过期充值单关闭 |
| `internal/module/order/service/service_test.go` | 订单业务单测 |

### payment（支付）

| 文件 | 说明 |
| --- | --- |
| `internal/module/payment/api/handler.go` | 支付 HTTP handler：充值套餐/下单、微信支付回调、退款回调 |
| `internal/module/payment/domain/payment.go` | 支付记录聚合根与状态/渠道枚举 |
| `internal/module/payment/repo/payment.go` | 支付记录 GORM 仓储 |
| `internal/module/payment/service/service.go` | 支付业务：微信下单、回调验签标记已支付、退款发起、退款回调标记完成 |

### statistics（统计）

| 文件 | 说明 |
| --- | --- |
| `internal/module/statistics/api/handler.go` | 统计 HTTP handler：大盘、营收趋势、订单分布、设备分布 |
| `internal/module/statistics/service/service.go` | 统计聚合逻辑（通过适配器从各模块取数，含时间窗口/在线设备统计） |

### store（门店）

| 文件 | 说明 |
| --- | --- |
| `internal/module/store/api/handler.go` | 门店 HTTP handler：CRUD、状态切换、全量列表(下拉用) |
| `internal/module/store/domain/store.go` | 门店聚合根与营业状态枚举 |
| `internal/module/store/repo/store.go` | 门店 GORM 仓储 |
| `internal/module/store/service/service.go` | 门店业务逻辑 |

### system（系统 / 管理员 / RBAC）

| 文件 | 说明 |
| --- | --- |
| `internal/module/system/api/handler.go` | 管理后台 HTTP handler：登录/登出/当前用户/菜单/**管理员管理 CRUD/角色列表** |
| `internal/module/system/domain/admin.go` | 管理员、角色、权限领域模型与枚举（状态/数据范围/权限类型/**5 级数字权限编码常量与工具函数**） |
| `internal/module/system/repo/admin.go` | 管理员/角色/权限 GORM 仓储，含操作日志、登录日志写入、**管理员分页/创建/更新/重置密码/分配角色** |
| `internal/module/system/service/service.go` | 管理员业务：登录校验(bcrypt)、JWT 签发、权限缓存(Redis)、登出黑名单、操作审计记录、**管理员 CRUD/角色分配** |

### user（会员）

| 文件 | 说明 |
| --- | --- |
| `internal/module/user/api/handler.go` | 会员 HTTP handler：小程序微信登录/绑定手机/资料、B 端会员列表 |
| `internal/module/user/domain/member.go` | 会员聚合根与状态枚举（1正常 0禁用） |
| `internal/module/user/repo/member.go` | 会员 GORM 仓储 |
| `internal/module/user/service/service.go` | 会员业务：微信 code 换 openid、新用户自动注册+初始化钱包、JWT 签发 |

### wallet（钱包）

| 文件 | 说明 |
| --- | --- |
| `internal/module/wallet/api/handler.go` | 钱包 HTTP handler：余额/流水查询、B 端会员流水、B 端手工调账 |
| `internal/module/wallet/domain/wallet.go` | 钱包与流水实体、账户类型(金额/次数)、业务类型(充值/消费/退款/赠送/调账)、进出方向枚举 |
| `internal/module/wallet/repo/wallet.go` | 钱包 GORM 仓储：乐观锁重试、冻结/解冻/实扣/充值入账/调账，**资金变动与流水同事务**，靠 `biz_no` 唯一键幂等 |
| `internal/module/wallet/repo/wallet_test.go` | 钱包事务与幂等单测 |
| `internal/module/wallet/service/service.go` | 钱包业务：为订单提供预冻结/解冻/实扣、为支付提供充值入账、调账 |

### product（商品定价）

| 文件 | 说明 |
| --- | --- |
| `internal/module/product/api/handler.go` | 商品 HTTP handler：B 端 CRUD、门店价格覆盖、小程序按设备列商品 |
| `internal/module/product/domain/product.go` | 商品聚合根与水型/上下架枚举 |
| `internal/module/product/repo/product.go` | 商品与门店价格 GORM 仓储 |
| `internal/module/product/service/service.go` | 商品业务：服务端定价解析（门店覆盖价优先，回退标准价）、次数消耗配置 |
| `internal/module/product/service/service_test.go` | 定价解析单测 |

## internal/pkg/ — 基础库

| 文件 | 说明 |
| --- | --- |
| `internal/pkg/cache/cache.go` | Redis 客户端封装与全局单例 |
| `internal/pkg/config/config.go` | YAML 配置加载与全局单例，含 MySQL DSN 拼装(强制 utf8mb4 + 时区) |
| `internal/pkg/db/db.go` | GORM MySQL 初始化与连接池 |
| `internal/pkg/errcode/errcode.go` | 统一错误码体系与 ErrCode 类型 |
| `internal/pkg/idgen/idgen.go` | ID 生成（订单号/支付号/trace_id） |
| `internal/pkg/jwt/jwt.go` | JWT 签发与解析（mp/admin 双 subject） |
| `internal/pkg/logger/logger.go` | zap 结构化日志 + lumberjack 文件轮转（info/error 分文件，100MB 切割） |
| `internal/pkg/pay/pay.go` | 微信支付封装（下单/回调验签/退款），含 MockPay 用于本地测试 |
| `internal/pkg/response/response.go` | 统一 HTTP 响应封装（OK/OKList/Fail） |
| `internal/pkg/scheduler/scheduler.go` | 极简周期任务调度器（每任务独立 goroutine、超时控制、panic 隔离、优雅退出） |
| `internal/pkg/scheduler/scheduler_test.go` | 调度器单测 |
| `internal/pkg/wechat/wechat.go` | 微信小程序 code2session 对接 |

## logs/ — 运行日志（运行时生成）

| 文件 | 说明 |
| --- | --- |
| `logs/info.log` | info 级别日志（lumberjack 自动轮转） |
| `logs/error.log` | error 级别日志（lumberjack 自动轮转） |

## 测试文件汇总

| 文件 | 覆盖范围 |
| --- | --- |
| `internal/module/order/domain/order_test.go` | 订单状态机流转、退款校验 |
| `internal/module/order/service/service_test.go` | 下单/出水/退款业务流程 |
| `internal/module/wallet/repo/wallet_test.go` | 钱包事务、幂等、版本冲突重试 |
| `internal/module/product/service/service_test.go` | 服务端定价解析（门店覆盖/标准价回退） |
| `internal/pkg/scheduler/scheduler_test.go` | 调度器启动/超时/退出 |
