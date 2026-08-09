# 双消费模式（金额 + 次数）改动文档

> 日期：2026-08-09
> 范围：后端 `hydrogendrink_go_kimik3` / 小程序 `hydrogendrink_mp` / 管理端 `hydrogendrink_web`
> 验证：`go build` + `go test` 通过；Web `tsc --noEmit` + `eslint` 通过；MP `eslint` 通过

## 1. 需求与设计

公司向门店销售饮水机与饮水桶，用户归属门店。原系统仅支持「金额账户」（充值 → 余额消费）。
本次新增「次数账户」（次卡/水票），两种消费模式兼容并存：

- **金额模式**：充值 2000 元 → 按杯扣余额（原有链路不变）
- **次数模式**：门店/平台可直接赠送次数给用户（无需充值），扫码取水按杯扣次数
- **互不干扰**：金额与次数为两套独立账户，各有独立的冻结/解冻/实扣，流水共表按 `account_type` 区分

核心决策：

| 决策点 | 方案 |
| --- | --- |
| 账户模型 | 钱包双账户：`balance/gift_balance/frozen`（分）+ `times/gift_times/frozen_times`（次） |
| 扣减顺序 | 两类账户内部均「赠送优先」（赠送资源通常有运营时效） |
| 支付方式决策 | 下单传 `pay_mode`：0 自动（次数够优先扣次数）/ 2 余额 / 3 次数，缺省自动 |
| 次数单金额 | `amount=0 / pay_amount=0`，不经资金；消耗记录于 `order_info.times_cost` |
| 防超扣 | 下单先预冻结（`frozen_times`），出水成功转实扣，失败解冻，与金额链路对称 |
| 退款 | 原路退回：金额单退金额（可部分退），次数单整单退次数（不可部分退） |
| 幂等 | 钱包流水 `biz_no` 唯一键不变；次数入账/调账复用同一幂等门 |

## 2. 数据库变更（已合并入 migrations/init.sql）

> 项目未部署，原 001~004 增量脚本已合并为单文件 `migrations/init.sql`（全量初始化），以下为本次新增部分：

```sql
-- wallet: 次数三字段
  `times`        BIGINT NOT NULL DEFAULT 0 COMMENT '充值次数',
  `gift_times`   BIGINT NOT NULL DEFAULT 0 COMMENT '赠送次数(消费优先扣)',
  `frozen_times` BIGINT NOT NULL DEFAULT 0 COMMENT '冻结次数',

-- wallet_log: 账户维度(1金额 2次数)
  `account_type` TINYINT NOT NULL DEFAULT 1 COMMENT '1金额 2次数',

-- product: 单次取水消耗次数(默认1, 大杯可配>1)
  `times_cost` INT NOT NULL DEFAULT 1 COMMENT '次数支付单次消耗次数',

-- order_info: 次数支付单记录消耗次数
  `times_cost` INT NOT NULL DEFAULT 0 COMMENT '次数支付消耗(次数单)',
```

执行方式不变：`make migrate-up`（现执行单一 init.sql）。`pay_type` 枚举扩展 `3=次数支付`。

## 3. 后端改动

### 3.1 wallet 域

- `domain/wallet.go`
  - `Wallet` 增加 `Times / GiftTimes / FrozenTimes` 三字段
  - 新增 `AccountType`（1金额 2次数），`WalletLog.AccountType` 序列化为 `account_type`
- `repo/wallet.go`
  - `FreezeTimes / UnfreezeTimes / DeductFrozenTimes`：次数的预冻结/解冻/实扣，乐观锁重试，与金额链路同构；实扣顺序 gift_times → times
  - `AddTimes`：退款回补次数
  - `AdjustTimes(memberID, delta, bizNo, remark)`：B 端赠送/扣减次数（正入 gift_times，负按先赠送后充值扣），biz_no 幂等
- `service/service.go`
  - `FreezeTimesForOrder / UnfreezeTimesForOrder / TimesAvailable`：实现 order 域 `WalletReserver` 扩展接口
  - `OnConsumeCompleted`：按事件 `PayType` 分派金额/次数账户扣减并写流水
  - `OnRefunded`：次数单 `AddTimes` 回补，金额单 `AddBalance` 回补
  - `AdjustTimes`：B 端次数调账入口
- `api/handler.go`
  - `GET /mp/wallet` 响应增加 `times / gift_times / times_total`
  - `POST /admin/members/:id/adjust` 入参增加 `account_type`（1金额默认 2次数）

### 3.2 order 域

- `domain/order.go`
  - `PayType` 新增 `PayTimes = 3`；`Order` 增加 `TimesCost`
  - `IsTimesPay()`；`CanRefund()`：次数单整单可退（`times_cost > 0`），金额单按可退余额
- `service/service.go`
  - `CreateConsumeOrder(ctx, memberID, deviceID, productID, payMode)` 增加 `payMode` 参数：
    - 定价解析扩展为 `(amount, waterType, volume, timesCost, err)`
    - 自动模式查 `TimesAvailable` 决策走次数还是余额
    - 按决策预冻结对应账户，后续任何失败均解冻
    - 次数单：`pay_type=3, amount=0, times_cost=商品配置`
  - 出水完成/失败、退款完成时事件携带 `PayType + Times`
- `api/handler.go`
  - `POST /mp/orders/consume` 入参增加 `pay_mode`（0/2/3），响应增加 `pay_type`
  - 退款申请：次数单忽略 `amount`，整单退次数

### 3.3 product 域

- `Product` / `ProductModel` 增加 `TimesCost`（缺省 1）
- `ResolveForStore` 返回值扩展 `timesCost`（实现 order.PriceResolver 新签名）
- `ProductItem`（mp 取水页价格项）增加 `times_cost` 输出
- 管理端商品创建/更新接口接收 `times_cost`（<1 时兜底为 1）

### 3.4 基础设施

- `eventbus`：`ConsumeCompletedEvent / OrderRefundedEvent` 增加 `PayType + Times`
- `errcode`：新增 `ErrTimesInsufficient`（次数不足）
- `app/adapters.go`：适配器同步新接口签名

### 3.5 测试

- `order/service/service_test.go`：fake 扩展 `FreezeTimesForOrder / UnfreezeTimesForOrder / TimesAvailable`；新增次数支付链路用例
- `product/service/service_test.go`：适配 `ResolveForStore` 五返回值签名，断言缺省 `timesCost=1`
- `wallet/repo/wallet_test.go`：双账户冻结/实扣/幂等用例（既有）

## 4. 小程序端改动（hydrogendrink_mp）

- `utils/format.js`
  - `formatWallet` 增加 `times / giftTimes / timesTotal`
  - `canRefund` 支持次数单（`pay_type===3` 按 `times_cost>0` 判断）
  - 新增 `payTypeText`（1微信 2余额 3次数）
- `pages/consume`（取水页）
  - 顶部卡片同时展示「账户余额 + 剩余次数」
  - 商品项展示 `¥价格 / N次`；新增支付方式选择（自动/次数/余额，默认自动）
  - 前端预校验：指定次数验次数、指定余额验余额、自动两者任一；下单传 `pay_mode`
- `pages/wallet/wallet`：新增「取水次数」卡片（总量 + 充值/赠送明细）
- `pages/wallet/logs`：流水按 `account_type` 渲染（金额 `¥X.XX` / 次数 `N 次`，余额/余次后缀）
- `pages/index`：钱包卡增加「次数」格
- `pages/orders/orders`：次数单列表展示「N 次」而非 ¥0.00
- `pages/orders/detail`：次数单展示「消耗次数」，支付方式用 `payTypeText`；退款跳转携带 `pay_type/times_cost`
- `pages/orders/refund`：次数单隐藏金额输入，展示「整单退回 N 次」，提交 `amount=0`

## 5. 管理端改动（hydrogendrink_web）

> 请求/响应拦截器自动 camelCase ↔ snake_case，新增字段无需额外映射

- `api/modules/order.ts`
  - `PayTypeEnum` 新增 `TIMES = 3`（次数支付）；`Order` 增加 `timesCost`
- `api/modules/member.ts`
  - `AdjustParams` 增加 `accountType?: 1 | 2`
- `api/modules/product.ts`
  - `Product` 增加 `timesCost`；`SaveProductParams` 增加 `timesCost?`
- `pages/member/list`（会员列表）
  - 调账弹窗新增「账户类型」单选（金额/取水次数）；次数时 delta 为整数次（不乘 100），金额仍元转分
- `pages/order/list`（订单列表）
  - 「金额/次数」列：次数单展示 `N 次`，实付列显示 `-`；支付方式列自动识别新枚举
- `pages/order/detail`（订单详情）
  - 次数单「订单金额」展示 `N 次`，实付显示 `-`
- `pages/store/detail`（门店详情）
  - 价格覆盖表新增「单次消耗次数」列；近期订单表适配次数单展示

## 6. 接口契约变化汇总

| 接口 | 变化 |
| --- | --- |
| `GET /mp/wallet` | 响应 +`times/gift_times/times_total` |
| `GET /mp/wallet/logs` | 流水项 +`account_type`（1金额 2次数） |
| `GET /mp/products` | 列表项 +`times_cost` |
| `POST /mp/orders/consume` | 入参 +`pay_mode`（0自动 2余额 3次数）；响应 +`pay_type` |
| `GET /mp/orders` / `GET /mp/orders/detail/:no` | 订单 +`times_cost`；`pay_type` 扩展 3 |
| `POST /mp/orders/:no/refund` | 次数单忽略 `amount`，整单退次数 |
| `POST /admin/members/:id/adjust` | 入参 +`account_type`（1金额默认 2次数），delta 单位随账户类型 |
| `POST/PUT /admin/products` | 入参 +`times_cost`（缺省 1） |
| `GET /admin/orders*` | 订单 +`times_cost`；`pay_type` 扩展 3 |

## 7. 兼容性与注意事项

- **旧数据零迁移成本**：新列均有默认值（次数 0、times_cost 1、account_type 1），存量金额单行为不变
- **旧版小程序兼容**：不传 `pay_mode` 时服务端按自动模式处理；无次数用户自动回落余额支付
- **资金对账**：次数单 `amount=0` 不进资金流水与营收统计；次数消耗可通过 `wallet_log(account_type=2)` 与 `order_info(times_cost)` 对账
- **退款差异**：金额单支持部分退；次数单只能整单退（次数不可分割到比例金额）
- **后续建议**：
  - 充值套餐可扩展「充金额送次数」营销能力（套餐表加 gift_times 字段即可，入账走同一事务）
  - 门店分账统计如需剔除次数单，按 `pay_type != 3` 过滤
  - 次数有效期（如赠送次数 30 天过期）可在 wallet 增加过期任务，当前未建模
