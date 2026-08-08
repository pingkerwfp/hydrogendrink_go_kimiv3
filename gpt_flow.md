# Go 企业级后端学习总结

> 项目方向：饮水机管理系统（Go 后端 + 微信小程序 + B端管理后台）
> 技术路线：Gin + GORM + MySQL + Redis + RocketMQ + JWT + RBAC

---

# 第 10 节：DTO、VO、Model 分层设计

## 核心思想

企业项目不会让数据库模型直接暴露给接口。

三层结构：

```
Request DTO
    |
    ↓
Service
    |
    ↓
Model
    |
    ↓
Database


Database
    |
    ↓
Model
    |
    ↓
VO
    |
    ↓
Frontend
```

---

## Model

负责数据库映射。

例如：

```go
type User struct {
    ID uint
    Username string
    Password string
}
```

特点：

* 对应数据库表
* 不直接返回给前端

---

## DTO

Data Transfer Object

负责接收参数。

例如注册：

```go
type RegisterDTO struct {
    Username string
    Password string
}
```

作用：

* 控制输入
* 防止非法字段进入数据库

---

## VO

View Object

负责返回数据。

例如：

```go
type UserVO struct {
    ID uint
    Username string
}
```

避免：

* 密码泄露
* 内部字段暴露

---

# 第 11 节：数据库事务

## 什么是事务

保证：

> 一组数据库操作，要么全部成功，要么全部失败。

例如充值：

```
增加余额
+
生成订单
+
记录流水
```

必须一起成功。

---

## ACID

### Atomicity

原子性：

全部成功或者全部失败。

### Consistency

一致性：

数据符合业务规则。

### Isolation

隔离性：

并发操作互不影响。

### Durability

持久性：

提交后永久保存。

---

## GORM事务

推荐：

```go
db.Transaction(func(tx *gorm.DB) error {

    tx.Create()

    tx.Save()

    return nil
})
```

失败：

```
Rollback
```

成功：

```
Commit
```

---

# 第 12 节：数据库锁

事务解决一致性。

锁解决并发问题。

---

# 悲观锁

思想：

> 我认为一定有人同时修改，所以先锁住。

SQL：

```sql
SELECT *
FROM account
FOR UPDATE;
```

适合：

* 钱
* 库存
* 支付

---

# 乐观锁

思想：

> 不提前锁，提交时检查版本。

字段：

```sql
version INT
```

更新：

```sql
UPDATE account

SET version=2

WHERE id=1

AND version=1;
```

---

适合：

* 普通编辑
* 低冲突数据

---

# 第 13 节：Redis缓存设计

## Redis作用

Redis用于：

* 缓存
* Token
* 状态数据
* 分布式锁

---

## 常见结构

### String

保存：

```
token:user:1001
```

---

### Hash

保存对象：

```
device:1001

{
status:"online"
}
```

---

## 缓存模式

Cache Aside：

```
请求

↓

Redis

↓

没有

↓

MySQL

↓

写Redis
```

---

## 三大缓存问题

## 缓存穿透

查询不存在的数据。

解决：

* 缓存空值
* 布隆过滤器

---

## 缓存击穿

热点数据突然失效。

解决：

* 互斥锁

---

## 缓存雪崩

大量缓存同时失效。

解决：

* 随机过期时间

---

# 第 14 节：Redis分布式锁

## 为什么需要

数据库锁只能控制：

```
单数据库
```

Redis锁控制：

```
多个服务实例
```

---

## 核心命令

```redis
SET key value NX EX 10
```

含义：

* 不存在才能设置
* 10秒过期

---

应用场景：

* 防重复支付
* 防重复消费
* 设备控制
* 定时任务

---

完整流程：

```
生成唯一ID

↓

获取锁

↓

执行业务

↓

释放锁
```

---

# 第 15 节：消息队列 MQ

## MQ解决三个问题

```
异步
解耦
削峰
```

---

## 核心角色

Producer：

生产消息

Consumer：

消费消息

Topic：

消息分类

---

## 饮水机系统例子

支付成功：

```
支付服务

↓

RocketMQ

↓

订单服务

积分服务
```

---

## MQ注意问题

### 消息可靠性

保证：

消息不能丢。

---

### 消息重复

MQ通常：

至少一次投递。

所以需要：

## 幂等

同一个操作执行多次结果一样。

---

# 第 16 节：订单系统设计

## 为什么需要状态机

订单不是简单字段。

订单是业务流程。

---

## 状态示例

```
待支付

↓

已支付

↓

出水中

↓

完成
```

---

不能：

```
待支付

↓

完成
```

---

## 订单表

核心字段：

```
order_no

user_id

device_id

amount

status
```

---

## 状态控制

Service负责：

```
Handler

↓

Service

↓

状态校验

↓

数据库
```

---

## 更新订单

不要：

```sql
UPDATE orders
SET status='PAID'
```

应该：

```sql
UPDATE orders

SET status='PAID'

WHERE status='PENDING'
```

---

# 第 17 节：支付系统设计

## 核心原则

三个关键词：

```
安全

一致

幂等
```

---

## 不相信前端支付结果

错误：

```
小程序告诉服务器支付成功
```

正确：

```
微信

↓

支付回调

↓

服务器验证
```

---

## 支付表

payment_record：

记录：

* 微信流水号
* 支付金额
* 支付状态

---

## 回调处理流程

```
微信回调

↓

Redis锁

↓

查询订单

↓

判断状态

↓

事务更新

↓

记录流水
```

---

## 幂等

重复通知：

```
第一次:
支付成功

第二次:
发现已经成功

直接返回
```

---

# 第 18 节：账户钱包系统

## 错误设计

不要：

```
users.balance
```

直接存余额。

---

正确：

```
账户表

+

流水表

+

订单
```

---

## Account

保存：

```
当前余额
```

---

## AccountRecord

保存：

```
充值
消费
退款
```

---

## 金额处理

不要：

```go
float64
```

推荐：

```
int64 分
```

例如：

```
3元 = 300
```

---

## 扣款流程

```
Redis锁

↓

事务

↓

账户锁

↓

检查余额

↓

扣款

↓

生成流水
```

---

# 第 19 节：RBAC权限系统

## RBAC

Role Based Access Control

基于角色权限控制。

---

结构：

```
User

↓

Role

↓

Permission
```

---

## 核心表

```
user

role

permission

user_role

role_permission
```

---

角色：

例如：

```
管理员

运营

财务

维修人员
```

---

权限：

例如：

```
device:list

device:update

order:refund
```

---

## API权限流程

```
请求

↓

JWT

↓

获取用户

↓

查询权限

↓

判断

↓

执行
```

---

## 数据权限

例如：

门店管理员：

只能查看自己的设备。

---

# 第 20 节：日志与审计系统

## 为什么需要日志

解决：

```
谁？

什么时候？

做了什么？
```

---

## 日志类型

### 应用日志

程序错误。

---

### 操作日志

管理员行为。

例如：

```
删除设备
修改价格
```

---

### 登录日志

记录：

* IP
* 时间
* 登录结果

---

### 资金日志

记录：

* 充值
* 消费
* 退款

---

## 审计记录

保存：

修改前：

```
price=3
```

修改后：

```
price=5
```

---

# 饮水机系统整体架构总结

最终架构：

```
                用户
                 |
                 ↓
          微信小程序/Admin
                 |
                 ↓
              Gin API
                 |
     -------------------------
     |           |           |
   MySQL       Redis       MQ
     |           |           |
 数据存储    缓存/锁    异步消息
                 |
                 ↓
             设备服务
```

---

# 一次完整购买流程

```
用户扫码

↓

创建订单

↓

微信支付

↓

支付回调

↓

Redis锁

↓

事务

↓

修改订单

↓

账户扣款

↓

生成流水

↓

MQ发送设备指令

↓

设备出水

↓

更新订单完成
```

---

# 当前学习路线完成能力

已经覆盖企业后端核心：

✅ Go项目分层
✅ 数据库设计
✅ GORM
✅ 事务
✅ 悲观锁/乐观锁
✅ Redis缓存
✅ Redis分布式锁
✅ MQ消息系统
✅ 订单状态机
✅ 支付系统
✅ 钱包账户
✅ RBAC权限
✅ 日志审计

下一阶段建议进入：

# 后续章节

## 第21节：文件上传与对象存储

学习：

* COS/OSS
* 图片上传
* 文件权限
* CDN

## 第22节：设备通信系统设计

学习：

* HTTP设备通信
* WebSocket
* MQTT
* 心跳检测
* 设备状态管理

## 第23节：微服务拆分

学习：

* 单体架构
* 模块化单体
* 服务拆分
* 服务注册发现

## 第24节：部署上线

学习：

* Docker
* Nginx
* Linux
* CI/CD
* 监控
* 日志系统

---

这套路线最终目标：

能够独立设计并开发一个接近企业真实项目的：

**Go + 微信小程序 + 管理后台 + 设备物联网平台**
