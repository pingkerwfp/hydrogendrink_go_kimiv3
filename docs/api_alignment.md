# 三端接口对齐文档

> 范围：`hydrogendrink_go_kimik3`（后端 water-server）、`hydrogendrink_mp`（微信小程序）、`hydrogendrink_web`（B 端管理后台）
> 生成时间：2026-08-09 ｜ 状态：已对齐，三端构建验证通过（go build ✓ / go test ✓ / web tsc ✓ / mp eslint ✓）

---

## 1. 通用契约

### 1.1 基础地址

| 端 | baseURL | 说明 |
|---|---|---|
| 后端 | `/api/v1` | Gin 路由统一前缀（[router.go](file:///Users/fuping/Desktop/hydrogendrink_go_kimik3/internal/app/router.go#L18)） |
| 小程序 | `http://localhost:8080/api/v1` | `config/index.js` 按环境切换，相对路径自动拼接 |
| Web | `/api/v1`（`VITE_API_PREFIX`） | Vite proxy 转发到 `VITE_API_BASE_URL`（默认 `http://localhost:8080`），不剥离前缀 |

### 1.2 统一响应包

```json
{ "code": 0, "message": "ok", "data": {}, "trace_id": "xxx" }
```

| 字段 | 类型 | 说明 |
|---|---|---|
| code | int | 0=成功；非 0=业务错误码（见 1.4） |
| message | string | 提示文案，前端直接 toast |
| data | any | 业务数据；失败时缺省 |
| trace_id | string | 链路追踪 ID，排障用 |

- 列表响应固定为 `data: { "list": [...], "total": 100 }`（`response.OKList`）。
- HTTP 状态码语义化：401 未登录 / 403 无权限 / 404 不存在 / 409 冲突或幂等 / 400 参数错 / 429 限流；`FailWithMsg` 类业务错误仍返回 200 + 非 0 code。

### 1.3 命名与类型约定

| 约定 | 规则 |
|---|---|
| 字段命名 | 后端 JSON 一律 `snake_case`；Web 端 axios 拦截器自动 camelCase⇄snake_case 双向转换（请求 snake 化、响应 camel 化）；小程序端直接使用 snake_case 不转换 |
| 金额 | 一律 **分**（int64），前端展示层转元（`utils/format.js` 的 `yuan()` / Web 侧格式化函数） |
| ID | uint64 数字（JSON number），路径参数同样数字 |
| 分页 | 请求 `page`（默认 1）+ `page_size`（默认 20，上限 100）；响应 `{list, total}` |
| 时间 | JSON 输出 RFC3339 字符串（`created_at`/`updated_at` 等），时间戳字段为秒级 |

### 1.4 错误码（三端共用）

| code | 常量 | 前端处理 |
|---|---|---|
| 0 | OK | 正常返回 data |
| 90001 | ErrParam | toast 提示参数错误 |
| 90002 | ErrUnauthorized | 清空 token，跳转登录页 |
| 90003 | ErrForbidden | toast 无权限 |
| 90004 | ErrNotFound | toast 资源不存在 |
| 90005 | ErrConflict / 幂等冲突 | toast 提示，表单可重试 |
| 90006 | ErrTooMany | toast 稍后重试 |
| 91001+ | 业务错误（余额不足/设备离线等） | toast `message` |

Web 端在 `src/api/request.ts` 响应拦截器统一处理；小程序端在 `utils/request.js` 统一处理，401 自动 `ensureLogin` 重登。

### 1.5 鉴权

| 端 | 方式 |
|---|---|
| 小程序 | `POST /mp/auth/login` 用 wx.login code 换 `access_token`；之后请求头 `Authorization: Bearer <token>` |
| Web | `POST /admin/auth/login` 账密换 token；请求头同上；菜单/按钮权限由 `GET /admin/menus` 返回的权限码驱动 |

---

## 2. 小程序端（/mp）接口对照

小程序 API 聚合文件：[api/index.js](file:///Users/fuping/Desktop/hydrogendrink_mp/api/index.js)

### 2.1 鉴权与会员

| 方法 | 路径 | 请求 | 响应 data | MP 函数 |
|---|---|---|---|---|
| POST | /mp/auth/login | `{code}` | `{access_token, refresh_token, expires_in}` | `login` |
| POST | /mp/auth/mobile | `{mobile}` | - | `bindMobile` |
| GET | /mp/member/profile | - | 会员信息 | `profile` |

### 2.2 钱包

| 方法 | 路径 | 请求 | 响应 data | MP 函数 |
|---|---|---|---|---|
| GET | /mp/wallet | - | `{balance, gift_balance, total, frozen}`（分） | `wallet` |
| GET | /mp/wallet/logs | `page, page_size` | `{list, total}`，item 含 `biz_type/amount/created_at` | `walletLogs` |

`biz_type` 枚举：1 充值 / 2 消费 / 3 退款 / 4 赠送 / 5 调账。

### 2.3 充值

| 方法 | 路径 | 请求 | 响应 data | MP 函数 |
|---|---|---|---|---|
| GET | /mp/recharge/packages | - | 套餐数组（服务端唯一定价来源） | `rechargePackages` |
| POST | /mp/recharge/orders | `{amount}`（分） | `{order_no, prepay_id, pay_sign, nonce_str, timestamp}` | `recharge` |

支付成功后后端回调走 `/open/pay/wechat/notify`，钱包入账已事务化（单事务 AddGift+AddBalance，`biz_no` 幂等）。

### 2.4 消费与订单

| 方法 | 路径 | 请求 | 响应 data | MP 函数 |
|---|---|---|---|---|
| GET | /mp/devices/:sn | - | `{id, name, sn, ...}`（含 id，供下单用） | `deviceBySN` |
| GET | /mp/products | `device_id` | `[{product_id, name, water_type, volume, price}]`，价格已按门店定价解析 | `products` |
| POST | /mp/orders/consume | `{device_id, product_id}` | 订单对象 | `consume` |
| GET | /mp/orders | `page, page_size, type?, status?` | `{list, total}` | `orders` |
| GET | /mp/orders/detail/:order_no | - | 订单详情 | `orderDetail` |
| POST | /mp/orders/:order_no/refund | `{amount, reason?}` | 退款单 | `requestRefund` |

> 关键约束：消费下单**不传金额**，金额由服务端按门店定价解析；下单前服务端已冻结余额防透支。

### 2.5 订单状态机（前端 `utils/format.js` 已同步）

| type | 状态码 | 含义 |
|---|---|---|
| 1 充值 | 1 待支付 / 2 已支付 / 3 已关闭 | |
| 2 消费 | 11 待出水 / 12 出水中 / 13 已完成 / 14 出水失败 / 15 已退款 | |
| 3 退款 | 21 待审核 / 22 审核通过 / 23 退款中 / 24 已退款 / 25 已驳回 | |

可退款判定（与后端一致）：`type=2 && status∈{13,14} && refund_amount < pay_amount`。

---

## 3. Web 管理端（/admin）接口对照

Web API 模块目录：[src/api/modules](file:///Users/fuping/Desktop/hydrogendrink_web/src/api/modules)。以下路径均为 axios 实际路径（baseURL 已含 `/api/v1`），表中字段名为**转换后**的 camelCase（线上传输为 snake_case）。

### 3.1 认证（auth.ts）

| 方法 | 路径 | 请求 | 响应 |
|---|---|---|---|
| POST | /admin/auth/login | `{username, password}` | `{accessToken, refreshToken, expiresIn}` |
| POST | /admin/auth/logout | - | - |
| GET | /admin/auth/me | - | `{id, username, realName, ...}` |
| GET | /admin/menus | - | 菜单树（含权限码） |

### 3.2 会员（member.ts）

| 方法 | 路径 | 请求 | 响应 |
|---|---|---|---|
| GET | /admin/members | `page, pageSize, keyword?` | `{list, total}` |
| POST | /admin/members/:id/adjust | `{delta（分,正加负扣）, remark, bizNo?}` | - |

> `bizNo` 幂等键防重复调账；后端流水表 `biz_no` 唯一索引兜底。

### 3.3 设备（device.ts）

| 方法 | 路径 | 请求 | 响应 |
|---|---|---|---|
| GET | /admin/devices | `page, pageSize, storeId?, online?, status?, keyword?` | `{list, total}` |
| GET | /admin/devices/:id | - | Device |
| POST | /admin/devices | SaveDeviceParams | `{id}` |
| PUT | /admin/devices/:id | SaveDeviceParams | - |
| DELETE | /admin/devices/:id | - | - |
| POST | /admin/devices/:id/bind_store | `{storeId}` | - |
| POST | /admin/devices/:id/status | `{status}` | - |

设备状态枚举：1 正常 / 2 故障 / 3 维护（`DeviceStatusEnum`）。

### 3.4 订单与退款（order.ts / recharge.ts）

| 方法 | 路径 | 请求 | 响应 |
|---|---|---|---|
| GET | /admin/orders | `page, pageSize, type?, status?, keyword?...` | `{list, total}` |
| GET | /admin/orders/:id | - | Order |
| POST | /admin/refunds/:id/audit | `{action(通过/驳回), remark?}` | - |

订单字段（snake）：`order_no, origin_order_no?, type, member_id, device_id?, store_id?, product_id?, amount, pay_amount, status, pay_type?, pay_time?, refund_amount, remark?, created_at, updated_at`。
充值订单页复用 `/admin/orders` + `type=1` 过滤。

### 3.5 门店（store.ts）

| 方法 | 路径 | 请求 |
|---|---|---|
| GET | /admin/stores | 分页查询 |
| GET | /admin/stores/all | 全量（下拉用） |
| GET / POST / PUT / DELETE | /admin/stores[/:id] | 标准 CRUD |
| POST | /admin/stores/:id/status | `{status}` |

### 3.6 商品与门店定价（product.ts）

| 方法 | 路径 | 请求 | 说明 |
|---|---|---|---|
| GET | /admin/products | - | 全量商品（标准价） |
| POST / PUT | /admin/products[/:id] | `{name, waterType, volume, price(分), status, sort}` | |
| GET | /admin/stores/:storeId/products | - | 门店定价列表 |
| POST | /admin/stores/:storeId/products | `{productId, price, status}` | 设置/覆盖门店价 |

定价优先级：门店覆盖价 > 标准价（服务端解析，前端只展示）。

### 3.7 统计（statistics.ts）

| 方法 | 路径 | 响应 |
|---|---|---|
| GET | /admin/stats/dashboard | 总览卡片数据 |
| GET | /admin/stats/revenue?days= | 营收趋势 |
| GET | /admin/stats/orders?type=&days= | 订单状态分布 |
| GET | /admin/stats/devices | 设备状态分布 |

---

## 4. 开放接口（/open，无需 JWT）

| 方法 | 路径 | 说明 |
|---|---|---|
| POST | /open/iot/callback | 设备 IoT 出水回调 |
| POST | /open/pay/wechat/notify | 微信支付回调（body 只读一次 + json.Unmarshal，已修 EOF 问题） |
| POST | /open/pay/wechat/refund/notify | 微信退款回调 |
| GET | /api/v1/ws/device | 设备状态 WebSocket（B 端实时推送） |
| GET | /health | 健康检查 |

---

## 5. 本次对齐的关键决策（已落地）

1. **金额单位统一为分**：三端传输/存储均为 int64 分，仅展示层转元，杜绝浮点误差。
2. **服务端唯一定价**：小程序消费/充值金额全部由服务端解析（商品门店价、充值套餐），前端不可传价，防篡改。
3. **下单前冻结余额**：消费单创建流程为 冻结 → 建单 → 出水回调结算，防透支。
4. **命名转换集中在拦截器**：Web 端 axios 双向 camelCase⇄snake_case，业务代码零感知；小程序直接 snake_case。
5. **幂等设计**：钱包流水 `biz_no` 唯一键；调账支持前端生成 `bizNo`；充值入账单事务化。
6. **分页/响应包统一**：`page/page_size` + `{code,message,data:{list,total}}`，三端一套解析逻辑。
7. **退款路径语义化**：小程序退款由 body 传订单号改为 path 参数 `/mp/orders/:order_no/refund`，与详情接口一致。

## 6. 验证结果

| 端 | 命令 | 结果 |
|---|---|---|
| 后端 | `go build ./...` + `go test ./...` | ✓ 全部通过 |
| Web | `tsc --noEmit` | ✓ 无类型错误 |
| 小程序 | `npm run lint`（eslint） | ✓ 无错误 |

## 7. 后续建议（未做，非阻塞）

- Web 端页面（订单/设备/门店/会员/统计）已具备对齐后的 API 层，如有个别页面字段展示未更新，按本文档字段表自查即可。
- 微信回调当前为 JSON 演示实现，上线前需替换为 V3 验签 + 解密。
- 建议在 CI 中加三端构建校验脚本，防止契约漂移。
