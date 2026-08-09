# Water Platform（氢饮售水机平台后端）

售水机/取水机 SaaS 后端服务，提供小程序取水、管理后台运营、IoT 设备控制、微信支付与钱包资金管理能力。

- 语言：Go 1.24
- Web 框架：Gin
- ORM：GORM（MySQL 8）
- 缓存：Redis（权限缓存 / JWT 黑名单 / 设备在线态）
- 消息：EMQX MQTT（设备出水指令与回调）+ WebSocket（B 端实时大盘）
- 日志：zap + lumberjack（结构化 + 文件轮转）
- 鉴权：JWT（mp / admin 双 subject）+ RBAC 接口级权限

> 前端为独立工程：小程序 `hydrogendrink_mp`、管理后台 `hydrogendrink_web`（React + AntD）。

---

## 功能特性

- **双消费模式**：用户可充值金额（分）取水，也可使用次数（次卡/水票）取水；钱包含金额账户与次数账户，赠送余额/次数优先扣减。
- **服务端定价**：金额与次数消耗由服务端按门店定价解析（门店覆盖价优先，回退标准价），客户端不可指定价格。
- **钱包资金管理**：下单预冻结防透支 → 出水完成实扣 → 失败/退款解冻回滚；所有资金变动与流水**同事务**写入，靠 `biz_no` 唯一键幂等。
- **订单状态机**：充值/消费/退款三套状态流转，非法迁移被拦截，每次流转落 `order_log`。
- **IoT 联动**：MQTT 下发出水指令，设备回调驱动订单状态推进（出水成功实扣，失败解冻）。
- **微信支付**：充值下单、支付回调、退款发起、退款回调全链路。
- **RBAC 权限**：管理员-角色-权限三层，**5 级数字权限编码**（域+预留+菜单+子菜单+按钮，每级 3 位共 15 位），接口级 `RequirePerm` 按菜单位校验，数据范围（全部/本店/本人）由 JWT 限定。
- **系统管理**：超管可管理管理员（增删改/启停/重置密码/分配角色）、角色（增删改/分配权限）、查看权限树，仅超管可见。
- **审计与日志**：管理端写操作自动落 `sys_op_log`；服务器日志 info/error 分文件轮转；访问日志带 trace_id。
- **定时任务**：自定义调度器（每任务独立 goroutine、超时控制、优雅退出），如过期充值单自动关闭。
- **运营统计**：大盘、营收趋势、订单分布、设备分布，B 端 WebSocket 实时推送设备状态。

---

## 系统架构

模块化 DDD 风格分层，每个业务模块按 `api` / `domain` / `repo` / `service` 组织，跨模块协作通过 `internal/app/*adapters.go` 中的适配器解耦，避免循环依赖。

```
┌─────────────────────────────────────────────────────────┐
│                     cmd/server/main.go                   │  入口 + 优雅退出
├─────────────────────────────────────────────────────────┤
│                  internal/app (装配层)                   │
│   container.go 装配 → router.go 路由 → adapters.go 解耦  │
├─────────────────────────────────────────────────────────┤
│   middleware   │  JWTAuth / RequirePerm / AuditLog / ... │
├─────────────────────────────────────────────────────────┤
│                       业务模块层                          │
│  user · wallet · order · payment · product · store       │
│  device · iot(mqtt+ws) · system(RBAC) · statistics       │
├─────────────────────────────────────────────────────────┤
│                    internal/pkg 基础库                    │
│  db · cache · config · jwt · logger · pay · scheduler …  │
├─────────────────────────────────────────────────────────┤
│   MySQL 8  │  Redis  │  EMQX(MQTT)  │  微信支付/小程序     │
└─────────────────────────────────────────────────────────┘
```

模块装配顺序（见 `container.go`）：user → wallet → order → payment → device → product → iot → system → store → statistics。

完整目录与每个文件职责见 [project-files.md](./project-files.md)。

---

## 核心业务模型

### 钱包（双账户）

| 字段 | 含义 |
| --- | --- |
| `balance` / `gift_balance` | 可用余额 / 赠送余额（分），消费**优先扣赠送** |
| `frozen` | 下单预冻结金额（防透支） |
| `times` / `gift_times` | 充值次数 / 赠送次数，消费**优先扣赠送次数** |
| `frozen_times` | 次数单预冻结次数 |
| `version` | 乐观锁版本号，并发扣减冲突自动重试 |

`wallet_log` 金额/次数共表，按 `account_type` 区分；`biz_no` 唯一键保证幂等（重复回调/重试不会重复入账）。

### 订单状态机

- **充值单**：待支付 → 已支付 / 已关闭(超时)
- **消费单**：待出水 → 出水中 → 已完成 / 出水失败 → 已退款
- **退款单**：待审核 → 审核通过 → 退款中 → 已退款 / 已驳回

支付方式：`1` 微信(充值单) / `2` 钱包余额(消费单) / `3` 次数(消费单)。

### 消费扣减流程

```
扫码下单 → 服务端定价 → 钱包预冻结(乐观锁) → 订单待出水
   → MQTT 下发出水指令 → 设备回调
        ├─ 成功: 实扣冻结(扣赠送优先) + 落流水(同事务)
        └─ 失败: 解冻回滚 + 落流水(同事务)
```

---

## 快速开始

### 1. 环境依赖

本地需启动 MySQL、Redis、EMQX（推荐用 [dev-services](../dev-services/compose.yaml) 或下方 Docker Compose 一键启动）。

### 2. 配置

编辑 `configs/config.yaml`，确认 MySQL（默认 13306）、Redis、MQTT、微信配置。数据库名统一为 `water`。

### 3. 初始化数据库

```bash
make migrate-up   # source migrations/init.sql（全量建表 + 种子数据）
```

种子账号：`admin` / `admin123`（超级管理员，已绑全部权限）。

### 4. 运行

```bash
make run          # go run cmd/server/main.go -c configs/config.yaml
```

默认监听 `:8765`（见 `configs/config.yaml` 的 `app.port`，可按需调整）。健康检查：`GET /health`。

### 5. Docker 一键启动

```bash
make docker-up    # 启动 mysql/redis/emqx/迁移/应用
```

详见 `deploy/docker/docker-compose.yml`。

---

## 常用 Make 目标

| 目标 | 说明 |
| --- | --- |
| `make build` | 构建二进制到 `bin/server` |
| `make run` | 本地运行 |
| `make test` | 运行测试（`-race -cover`） |
| `make lint` | golangci-lint 检查 |
| `make fmt` | gofmt + goimports |
| `make tidy` | go mod tidy |
| `make migrate-up` | 执行数据库迁移 |
| `make docker` | 构建 Docker 镜像 |
| `make docker-up` | docker-compose 启动全套 |
| `make docker-down` | 停止 compose |

---

## API 概览

路由前缀 `/api/v1`，统一响应格式 `{code, message, data}`，列表接口 `{code, message, data:{list, total}}`，分页参数 `page` / `page_size`。

### 小程序端（`/api/v1/mp`，JWT subject=mp）

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| POST | `/auth/login` | 微信登录（新用户自动注册+初始化钱包） |
| POST | `/auth/mobile` | 绑定手机号 |
| GET | `/member/profile` | 会员资料 |
| GET | `/wallet` | 钱包余额 |
| GET | `/wallet/logs` | 钱包流水 |
| GET | `/recharge/packages` | 充值套餐 |
| POST | `/recharge/orders` | 充值下单 |
| POST | `/orders/consume` | 扫码取水下单 |
| POST | `/orders/:order_no/refund` | 申请退款 |
| GET | `/orders` | 订单列表 |
| GET | `/orders/detail/:order_no` | 订单详情 |
| GET | `/devices/:sn` | 扫码查设备 |
| GET | `/products` | 按设备列出商品 |

### 管理后台（`/api/v1/admin`，JWT subject=admin + 权限校验 + 审计）

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| POST | `/auth/login` | 管理员登录 |
| POST | `/auth/logout` | 登出 |
| GET | `/auth/me` | 当前用户 |
| GET | `/menus` | 菜单(按权限) |
| GET | `/members` | 会员列表 |
| GET | `/members/:id/wallet-logs` | 会员钱包流水 |
| POST | `/members/:id/adjust` | 手工调账 |
| GET/POST/PUT/DELETE | `/devices...` | 设备管理 |
| GET | `/orders` / `/orders/:id` | 订单管理 |
| POST | `/refunds/:id/audit` | 退款审核 |
| GET/POST/PUT/DELETE | `/stores...` | 门店管理 |
| GET/POST/PUT | `/products...` | 商品与门店定价 |
| GET | `/stats/*` | 统计报表 |
| GET/POST/PUT/DELETE | `/roles...` | 角色管理（列表/新增/编辑/删除/分配权限，仅超管） |
| GET | `/permissions` | 权限树（仅超管） |
| GET/POST/PUT | `/admins...` | 管理员管理（列表/新增/编辑/重置密码/启停，仅超管） |

### 开放接口（无需 JWT，自带签名校验）

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| POST | `/iot/callback` | IoT 设备回调 |
| POST | `/pay/wechat/notify` | 微信支付回调 |
| POST | `/pay/wechat/refund/notify` | 微信退款回调 |
| GET | `/ws/device` | WebSocket 实时大盘（admin JWT） |

---

## 关键设计决策

| 决策 | 说明 |
| --- | --- |
| 金额存分 | 全程 `int64` 存分，避免浮点误差，展示层自行分转元 |
| 服务端定价 | 金额与次数消耗由服务端按门店解析，客户端不可指定，防篡改 |
| 预冻结防透支 | 下单即冻结额度，出水成功才实扣，失败/退款解冻 |
| 资金变动事务化 | 扣减/退款/充值/调账与流水同事务，流水先插靠 `biz_no` 幂等 |
| 乐观锁重试 | 钱包并发扣减用 `version` 乐观锁 + 自动重试 |
| 双账户模型 | 金额账户与次数账户独立，赠送优先扣 |
| 支付回调单读 body | 回调 handler 一次性读 body 后 `json.Unmarshal`，避免 EOF |
| 充值入账事务 | 充值本金 + 赠送同事务入账，靠 `biz_no` 防重复入账 |
| 数据库单文件迁移 | 开发期用全量 `init.sql`，上线后再引入增量迁移 |
| **5 级数字权限编码** | 域+预留+菜单+子菜单+按钮，每级 3 位共 15 位；服务端仅校验菜单位，按钮位仅前端显隐 |

---

## 日志与审计

- **服务器日志**：`logs/info.log`、`logs/error.log`，lumberjack 自动轮转（100MB 切割、保留 14 天 / 10 个备份、压缩）。
- **访问日志**：每个 HTTP 请求记录 method/path/status/cost/ip/trace_id。
- **操作审计**：管理端所有写操作（POST/PUT/DELETE）自动落 `sys_op_log`（操作人、模块、动作、目标、IP、trace_id、变更明细）。
- **会员资金流水**：所有消费/充值/退款/调账/赠送均落 `wallet_log`，可按会员查询，B 端会员列表提供流水抽屉。

---

## 测试

```bash
make test   # go test -race -cover ./...
```

覆盖：订单状态机、订单业务流程、钱包事务与幂等、商品定价解析、调度器。
