-- Water Platform 数据库初始化脚本(全量, 合并自原 001~004)
-- 数据库: water
-- 特性: 服务端定价 + 双消费模式(金额/次数) + RBAC 权限种子
CREATE DATABASE IF NOT EXISTS `water` DEFAULT CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
USE `water`;
SET NAMES utf8mb4;

-- ========== 会员域 ==========
CREATE TABLE `user_member` (
  `id`         BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `open_id`    VARCHAR(64)  NOT NULL COMMENT '微信openid',
  `union_id`   VARCHAR(64)  DEFAULT NULL,
  `mobile`     VARCHAR(20)  DEFAULT NULL,
  `nickname`   VARCHAR(64)  DEFAULT NULL,
  `avatar`     VARCHAR(255) DEFAULT NULL,
  `store_id`   BIGINT UNSIGNED DEFAULT NULL COMMENT '首绑门店',
  `status`     TINYINT      NOT NULL DEFAULT 1 COMMENT '1正常0禁用',
  `created_at` DATETIME     NOT NULL,
  `updated_at` DATETIME     NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_open_id` (`open_id`),
  UNIQUE KEY `uk_mobile` (`mobile`),
  KEY `idx_store` (`store_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='会员表';

-- ========== 钱包域(双账户: 金额(分) + 次数(次卡/水票)) ==========
CREATE TABLE `wallet` (
  `id`           BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `member_id`    BIGINT UNSIGNED NOT NULL,
  `balance`      BIGINT  NOT NULL DEFAULT 0 COMMENT '可用余额(分)',
  `gift_balance` BIGINT  NOT NULL DEFAULT 0 COMMENT '赠送余额(分,消费优先扣)',
  `frozen`       BIGINT  NOT NULL DEFAULT 0 COMMENT '冻结金额(分)',
  `times`        BIGINT  NOT NULL DEFAULT 0 COMMENT '充值次数',
  `gift_times`   BIGINT  NOT NULL DEFAULT 0 COMMENT '赠送次数(消费优先扣)',
  `frozen_times` BIGINT  NOT NULL DEFAULT 0 COMMENT '冻结次数',
  `version`      INT     NOT NULL DEFAULT 0 COMMENT '乐观锁',
  `created_at`   DATETIME NOT NULL,
  `updated_at`   DATETIME NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_member` (`member_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='钱包';

CREATE TABLE `wallet_log` (
  `id`            BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `member_id`     BIGINT UNSIGNED NOT NULL,
  `wallet_id`     BIGINT UNSIGNED NOT NULL,
  `biz_type`      TINYINT NOT NULL COMMENT '1充值2消费3退款4赠送5调账',
  `change_type`   TINYINT NOT NULL COMMENT '1收入2支出',
  `account_type`  TINYINT NOT NULL DEFAULT 1 COMMENT '1金额 2次数',
  `amount`        BIGINT  NOT NULL COMMENT '金额(分)或次数(次), 随account_type',
  `balance_after` BIGINT  NOT NULL COMMENT '对应账户变动后余量',
  `biz_no`        VARCHAR(64) NOT NULL COMMENT '业务单号,幂等键',
  `remark`        VARCHAR(255) DEFAULT NULL,
  `created_at`    DATETIME NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_biz` (`biz_no`),
  KEY `idx_member_time` (`member_id`,`created_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='钱包流水(金额/次数共表)';

-- ========== 订单域 ==========
CREATE TABLE `order_info` (
  `id`              BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `order_no`        VARCHAR(32) NOT NULL,
  `origin_order_no` VARCHAR(32) DEFAULT NULL COMMENT '退款单关联的原消费单号(仅退款单有值)',
  `type`            TINYINT NOT NULL COMMENT '1充值2消费3退款',
  `member_id`       BIGINT UNSIGNED NOT NULL,
  `device_id`       BIGINT UNSIGNED DEFAULT NULL,
  `store_id`        BIGINT UNSIGNED DEFAULT NULL,
  `product_id`      BIGINT UNSIGNED DEFAULT NULL,
  `amount`          BIGINT NOT NULL COMMENT '应付(分), 次数单为0',
  `pay_amount`      BIGINT NOT NULL DEFAULT 0 COMMENT '实付(分), 次数单为0',
  `status`          TINYINT NOT NULL COMMENT '见状态机',
  `pay_type`        TINYINT DEFAULT NULL COMMENT '1微信2余额3次数',
  `pay_time`        DATETIME DEFAULT NULL,
  `refund_amount`   BIGINT NOT NULL DEFAULT 0 COMMENT '已退累计(分)',
  `times_cost`      INT NOT NULL DEFAULT 0 COMMENT '次数支付消耗(次数单)',
  `remark`          VARCHAR(255) DEFAULT NULL,
  `created_at`      DATETIME NOT NULL,
  `updated_at`      DATETIME NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_no` (`order_no`),
  KEY `idx_origin` (`origin_order_no`),
  KEY `idx_member_time` (`member_id`,`created_at`),
  KEY `idx_store_time` (`store_id`,`created_at`),
  KEY `idx_status` (`status`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='订单';

CREATE TABLE `order_log` (
  `id`          BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `order_id`    BIGINT UNSIGNED NOT NULL,
  `from_status` TINYINT NOT NULL,
  `to_status`   TINYINT NOT NULL,
  `action`      VARCHAR(32) NOT NULL,
  `operator`    VARCHAR(64) DEFAULT NULL,
  `remark`      VARCHAR(255) DEFAULT NULL,
  `created_at`  DATETIME NOT NULL,
  PRIMARY KEY (`id`),
  KEY `idx_order` (`order_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='订单状态机日志';

-- ========== 商品定价域 ==========
CREATE TABLE `product` (
  `id`         BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `name`       VARCHAR(64)  NOT NULL COMMENT '商品名, 如: 热水500ml',
  `water_type` TINYINT      NOT NULL COMMENT '1热水2温水3冷水',
  `volume`     INT          NOT NULL COMMENT '出水量ml',
  `price`      BIGINT       NOT NULL COMMENT '标准售价(分)',
  `times_cost` INT          NOT NULL DEFAULT 1 COMMENT '次数支付单次消耗次数',
  `status`     TINYINT      NOT NULL DEFAULT 1 COMMENT '1上架0下架',
  `sort`       INT          NOT NULL DEFAULT 0 COMMENT '排序权重,小的在前',
  `created_at` DATETIME     NOT NULL,
  `updated_at` DATETIME     NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_type_volume` (`water_type`,`volume`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='出水商品定价';

CREATE TABLE `store_product` (
  `id`         BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `store_id`   BIGINT UNSIGNED NOT NULL,
  `product_id` BIGINT UNSIGNED NOT NULL,
  `price`      BIGINT  NOT NULL COMMENT '门店售价(分), 覆盖标准价',
  `status`     TINYINT NOT NULL DEFAULT 1 COMMENT '1售卖0停售',
  `created_at` DATETIME NOT NULL,
  `updated_at` DATETIME NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_store_product` (`store_id`,`product_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='门店价格覆盖';

-- ========== 设备域 ==========
CREATE TABLE `device` (
  `id`           BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `sn`           VARCHAR(64) NOT NULL,
  `name`         VARCHAR(64) DEFAULT NULL,
  `store_id`     BIGINT UNSIGNED DEFAULT NULL,
  `model`        VARCHAR(32) DEFAULT NULL,
  `firmware_ver` VARCHAR(32) DEFAULT NULL,
  `online`       TINYINT NOT NULL DEFAULT 0,
  `status`       TINYINT NOT NULL DEFAULT 1 COMMENT '1正常2故障3维护',
  `last_online`  DATETIME DEFAULT NULL,
  `secret`       VARCHAR(128) DEFAULT NULL,
  `created_at`   DATETIME NOT NULL,
  `updated_at`   DATETIME NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_sn` (`sn`),
  KEY `idx_store` (`store_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='设备';

CREATE TABLE `device_status_log` (
  `id`          BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `device_id`   BIGINT UNSIGNED NOT NULL,
  `metric`      VARCHAR(32) NOT NULL,
  `value`       VARCHAR(32) NOT NULL,
  `reported_at` DATETIME NOT NULL,
  PRIMARY KEY (`id`),
  KEY `idx_device_time` (`device_id`,`reported_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='设备遥测';

-- ========== 门店域 ==========
CREATE TABLE `store` (
  `id`         BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `name`       VARCHAR(64) NOT NULL,
  `province`   VARCHAR(32) DEFAULT NULL,
  `city`       VARCHAR(32) DEFAULT NULL,
  `address`    VARCHAR(255) DEFAULT NULL,
  `lng`        DECIMAL(10,6) DEFAULT NULL,
  `lat`        DECIMAL(10,6) DEFAULT NULL,
  `manager_id` BIGINT UNSIGNED DEFAULT NULL,
  `share_rate` DECIMAL(4,3) NOT NULL DEFAULT 0.000,
  `status`     TINYINT NOT NULL DEFAULT 1,
  `created_at` DATETIME NOT NULL,
  `updated_at` DATETIME NOT NULL,
  PRIMARY KEY (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='门店';

-- ========== 支付域 ==========
CREATE TABLE `payment` (
  `id`           BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `payment_no`   VARCHAR(32) NOT NULL,
  `order_no`     VARCHAR(32) NOT NULL,
  `channel`      TINYINT NOT NULL COMMENT '1微信',
  `channel_no`   VARCHAR(64) DEFAULT NULL,
  `amount`       BIGINT NOT NULL,
  `status`       TINYINT NOT NULL COMMENT '0待支付1成功2失败3已退款',
  `callback_raw` TEXT DEFAULT NULL,
  `created_at`   DATETIME NOT NULL,
  `updated_at`   DATETIME NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_no` (`payment_no`),
  KEY `idx_order` (`order_no`),
  KEY `idx_status` (`status`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='支付记录';

-- ========== 系统域 RBAC ==========
CREATE TABLE `sys_admin` (
  `id`         BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `username`   VARCHAR(32) NOT NULL,
  `password`   VARCHAR(128) NOT NULL COMMENT 'bcrypt',
  `real_name`  VARCHAR(32) DEFAULT NULL,
  `mobile`     VARCHAR(20) DEFAULT NULL COMMENT '手机号',
  `store_id`   BIGINT UNSIGNED DEFAULT NULL COMMENT 'NULL=全平台',
  `status`     TINYINT NOT NULL DEFAULT 1,
  `last_login` DATETIME DEFAULT NULL,
  `created_at` DATETIME NOT NULL,
  `updated_at` DATETIME NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_username` (`username`),
  UNIQUE KEY `uk_mobile` (`mobile`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='管理员';

CREATE TABLE `sys_role` (
  `id`         BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `code`       VARCHAR(32) NOT NULL,
  `name`       VARCHAR(32) NOT NULL,
  `data_scope` TINYINT NOT NULL DEFAULT 1 COMMENT '1全部2本店3本人',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_code` (`code`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='角色';

CREATE TABLE `sys_permission` (
  `id`        BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `parent_id` BIGINT UNSIGNED NOT NULL DEFAULT 0 COMMENT '父权限id, 0=顶层域',
  `code`      BIGINT UNSIGNED NOT NULL COMMENT '数字权限编码(域+预留+菜单+子菜单+按钮, 5级各3位共15位)',
  `name`      VARCHAR(32) NOT NULL,
  `type`      TINYINT NOT NULL COMMENT '1菜单 2按钮 3接口',
  `level`     TINYINT NOT NULL COMMENT '层级: 1域 2预留 3菜单 4子菜单 5按钮',
  `path`      VARCHAR(128) DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_code` (`code`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='权限(数字编码, 层级化)';

CREATE TABLE `sys_admin_role` (
  `admin_id` BIGINT UNSIGNED NOT NULL,
  `role_id`  BIGINT UNSIGNED NOT NULL,
  PRIMARY KEY (`admin_id`,`role_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='管理员-角色';

CREATE TABLE `sys_role_permission` (
  `role_id`       BIGINT UNSIGNED NOT NULL,
  `permission_id` BIGINT UNSIGNED NOT NULL,
  PRIMARY KEY (`role_id`,`permission_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='角色-权限';

CREATE TABLE `sys_op_log` (
  `id`        BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `admin_id`  BIGINT UNSIGNED NOT NULL,
  `username`  VARCHAR(32) DEFAULT NULL,
  `module`    VARCHAR(32) DEFAULT NULL,
  `action`    VARCHAR(32) DEFAULT NULL,
  `target`    VARCHAR(128) DEFAULT NULL,
  `before`    TEXT DEFAULT NULL,
  `after`     TEXT DEFAULT NULL,
  `ip`        VARCHAR(64) DEFAULT NULL,
  `trace_id`  VARCHAR(32) DEFAULT NULL,
  `created_at` DATETIME NOT NULL,
  PRIMARY KEY (`id`),
  KEY `idx_admin` (`admin_id`),
  KEY `idx_trace` (`trace_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='操作审计日志';

CREATE TABLE `sys_login_log` (
  `id`        BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `admin_id`  BIGINT UNSIGNED NOT NULL DEFAULT 0,
  `username`  VARCHAR(32) DEFAULT NULL,
  `ip`        VARCHAR(64) DEFAULT NULL,
  `ua`        VARCHAR(255) DEFAULT NULL,
  `success`   TINYINT NOT NULL DEFAULT 0,
  `msg`       VARCHAR(255) DEFAULT NULL,
  `created_at` DATETIME NOT NULL,
  PRIMARY KEY (`id`),
  KEY `idx_admin` (`admin_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='登录日志';

-- ========== 初始化数据 ==========
-- 超级管理员 (密码: admin123, bcrypt hash)
INSERT INTO `sys_admin` (`username`,`password`,`real_name`,`status`,`created_at`,`updated_at`)
VALUES ('admin','$2a$10$EpwwNwDGQE4Bx03cSiPaWu0UyFdskwP9ypy6yXCeaR.i5oVR9xoUm','超级管理员',1,NOW(),NOW());

-- 角色
INSERT INTO `sys_role` (`code`,`name`,`data_scope`) VALUES
('super_admin','超级管理员',1),
('platform_ops','平台运营',1),
('store_admin','门店管理员',2),
('store_staff','门店店员',2);

-- 权限(数字编码: 5级各3位共15位, 域+预留+菜单+子菜单+按钮; 服务端仅校验第3级菜单位, 按钮位仅前端显隐)
-- 层级: level 1域 2预留 3菜单 4子菜单 5按钮; parent_id 指向上级权限 id
-- 编码规则: code = 域位*10^12 + 预留位*10^9 + 菜单位*10^6 + 子菜单位*10^3 + 按钮位
--   例: 域=1(固定,未来子系统递增), 预留=0, 菜单=002(设备) → 1000002000000; 其下按钮 → 1000002001003
-- 注意: 第2级"预留"是编码结构中的占位(固定0), 不是独立的权限节点, 不单独插入权限行
INSERT INTO `sys_permission` (`id`,`parent_id`,`code`,`name`,`type`,`level`,`path`) VALUES
-- ===== 第1级: 域(当前固定1, 未来子系统递增) =====
( 1, 0, 1000000000000, '饮水系统', 1, 1, ''),
-- ===== 第3级: 菜单(预留位固定0, 体现在编码中) =====
( 2, 1, 1000001000000, '会员管理', 1, 3, '/admin/members'),
( 3, 1, 1000002000000, '设备管理', 1, 3, '/admin/devices'),
( 4, 1, 1000003000000, '订单管理', 1, 3, '/admin/orders'),
( 5, 1, 1000004000000, '退款管理', 1, 3, '/admin/refunds'),
( 6, 1, 1000005000000, '门店管理', 1, 3, '/admin/stores'),
( 7, 1, 1000006000000, '商品管理', 1, 3, '/admin/products'),
( 8, 1, 1000007000000, '统计报表', 1, 3, '/admin/stats'),
( 9, 1, 1000008000000, '系统管理', 1, 3, '/admin/system'),
-- ===== 第4级: 子菜单 =====
-- 会员管理
(10, 2, 1000001001000, '会员列表', 1, 4, '/admin/members'),
-- 设备管理
(11, 3, 1000002001000, '设备列表', 1, 4, '/admin/devices'),
(12, 3, 1000002002000, '设备维护', 1, 4, '/admin/devices/maintain'),
(13, 3, 1000002003000, '设备运维', 1, 4, '/admin/devices/ops'),
-- 订单管理
(14, 4, 1000003001000, '订单列表', 1, 4, '/admin/orders'),
-- 退款管理
(15, 5, 1000004001000, '退款审核', 1, 4, '/admin/refunds'),
-- 门店管理
(16, 6, 1000005001000, '门店列表', 1, 4, '/admin/stores'),
(17, 6, 1000005002000, '门店维护', 1, 4, '/admin/stores/maintain'),
(54, 6, 1000005003000, '门店员工', 1, 4, '/store/employees'),
-- 商品管理
(18, 7, 1000006001000, '商品列表', 1, 4, '/admin/products'),
(19, 7, 1000006002000, '商品维护', 1, 4, '/admin/products/maintain'),
-- 统计报表
(20, 8, 1000007001000, '报表查看', 1, 4, '/admin/stats'),
-- 系统管理
(21, 9, 1000008001000, '管理员管理', 1, 4, '/admin/admins'),
(22, 9, 1000008002000, '角色管理', 1, 4, '/admin/roles'),
(23, 9, 1000008003000, '权限管理', 1, 4, '/admin/permissions'),
-- ===== 第5级: 按钮/接口(前端显隐用, 服务端不校验) =====
-- 会员管理 → 会员列表
(25,10, 1000001001001, '会员列表', 3, 5, ''),
(26,10, 1000001001002, '会员调账', 3, 5, ''),
(24,10, 1000001001003, '会员编辑', 3, 5, ''),
-- 设备管理 → 设备列表
(27,11, 1000002001001, '设备列表', 3, 5, ''),
-- 设备管理 → 设备维护
(28,12, 1000002002001, '设备录入', 3, 5, ''),
(29,12, 1000002002002, '设备编辑', 3, 5, ''),
(30,12, 1000002002003, '设备删除', 3, 5, ''),
-- 设备管理 → 设备运维
(31,13, 1000002003001, '设备绑店', 3, 5, ''),
(32,13, 1000002003002, '设备状态', 3, 5, ''),
-- 订单管理 → 订单列表
(33,14, 1000003001001, '订单列表', 3, 5, ''),
-- 退款管理 → 退款审核
(34,15, 1000004001001, '退款审核', 3, 5, ''),
-- 门店管理 → 门店列表
(35,16, 1000005001001, '门店列表', 3, 5, ''),
-- 门店管理 → 门店维护
(36,17, 1000005002001, '门店创建', 3, 5, ''),
(37,17, 1000005002002, '门店编辑', 3, 5, ''),
(38,17, 1000005002003, '门店删除', 3, 5, ''),
-- 门店管理 → 门店员工
(55,54, 1000005003001, '门店员工列表',     3, 5, ''),
(56,54, 1000005003002, '门店员工新增',     3, 5, ''),
(57,54, 1000005003003, '门店员工编辑',     3, 5, ''),
(58,54, 1000005003004, '门店员工启停',     3, 5, ''),
(59,54, 1000005003005, '门店员工重置密码', 3, 5, ''),
(60,54, 1000005003006, '门店员工删除',     3, 5, ''),
-- 商品管理 → 商品列表
(39,18, 1000006001001, '商品列表', 3, 5, ''),
-- 商品管理 → 商品维护
(40,19, 1000006002001, '商品维护', 3, 5, ''),
-- 统计报表 → 报表查看
(41,20, 1000007001001, '报表查看', 3, 5, ''),
-- 系统管理 → 管理员管理
(42,21, 1000008001001, '管理员列表', 3, 5, ''),
(43,21, 1000008001002, '新增管理员', 3, 5, ''),
(44,21, 1000008001003, '编辑管理员', 3, 5, ''),
(45,21, 1000008001004, '重置密码',   3, 5, ''),
(46,21, 1000008001005, '启停管理员', 3, 5, ''),
(53,21, 1000008001006, '删除管理员', 3, 5, ''),
-- 系统管理 → 角色管理
(47,22, 1000008002001, '角色列表',   3, 5, ''),
(48,22, 1000008002002, '新增角色',   3, 5, ''),
(49,22, 1000008002003, '编辑角色',   3, 5, ''),
(50,22, 1000008002004, '删除角色',   3, 5, ''),
(51,22, 1000008002005, '分配权限',   3, 5, ''),
-- 系统管理 → 权限管理
(52,23, 1000008003001, '权限树查看', 3, 5, '');

-- 超管绑定超管角色
INSERT INTO `sys_admin_role` (`admin_id`,`role_id`) VALUES (1,1);

-- 超管角色绑定所有权限
INSERT INTO `sys_role_permission` (`role_id`,`permission_id`)
SELECT 1, id FROM `sys_permission`;

-- 平台运营角色绑定权限(所有业务模块, 不含系统管理; 系统管理菜单编码=1000008000000)
INSERT INTO `sys_role_permission` (`role_id`,`permission_id`)
SELECT 2, id FROM `sys_permission` WHERE `code` < 1000008000000;

-- 店长角色(store_admin, id=3)绑定权限: 本店业务全菜单 + 门店员工子菜单(管本店店员/审核申请)
-- 业务菜单: 会员/设备/订单/退款/商品/统计(<1000008000000 且排除门店管理 1000005000000~1000005999999)
-- 另加: 门店员工子菜单 1000005003000~1000005003999(含其下按钮)
INSERT INTO `sys_role_permission` (`role_id`,`permission_id`)
SELECT 3, id FROM `sys_permission`
WHERE `code` < 1000008000000
  AND ((`code` < 1000005000000 OR `code` >= 1000006000000)
       OR (`code` >= 1000005003000 AND `code` < 1000005004000));

-- 店员角色(store_staff, id=4)绑定权限: 仅本店业务菜单(无门店管理, 无系统管理, 无员工管理)
INSERT INTO `sys_role_permission` (`role_id`,`permission_id`)
SELECT 4, id FROM `sys_permission`
WHERE `code` < 1000008000000
  AND (`code` < 1000005000000 OR `code` >= 1000006000000);

-- 商品种子(标准定价, 次数消耗默认1次/杯)
INSERT INTO `product` (`name`,`water_type`,`volume`,`price`,`times_cost`,`sort`,`created_at`,`updated_at`) VALUES
('热水500ml', 1, 500, 100, 1, 1, NOW(), NOW()),
('温水500ml', 2, 500,  80, 1, 2, NOW(), NOW()),
('冷水500ml', 3, 500,  50, 1, 3, NOW(), NOW());
