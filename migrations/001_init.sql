-- Water Platform 数据库初始化脚本
-- 数据库: water

CREATE DATABASE IF NOT EXISTS `water` DEFAULT CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
USE `water`;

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
  KEY `idx_mobile` (`mobile`),
  KEY `idx_store` (`store_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='会员表';

-- ========== 钱包域 ==========
CREATE TABLE `wallet` (
  `id`           BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `member_id`    BIGINT UNSIGNED NOT NULL,
  `balance`      BIGINT  NOT NULL DEFAULT 0 COMMENT '可用余额(分)',
  `gift_balance` BIGINT  NOT NULL DEFAULT 0 COMMENT '赠送余额(分)',
  `frozen`       BIGINT  NOT NULL DEFAULT 0 COMMENT '冻结金额(分)',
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
  `amount`        BIGINT  NOT NULL COMMENT '分',
  `balance_after` BIGINT  NOT NULL,
  `biz_no`        VARCHAR(64) NOT NULL COMMENT '业务单号,幂等键',
  `remark`        VARCHAR(255) DEFAULT NULL,
  `created_at`    DATETIME NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_biz` (`biz_no`),
  KEY `idx_member_time` (`member_id`,`created_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='钱包流水';

-- ========== 订单域 ==========
CREATE TABLE `order_info` (
  `id`            BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `order_no`      VARCHAR(32) NOT NULL,
  `type`          TINYINT NOT NULL COMMENT '1充值2消费3退款',
  `member_id`     BIGINT UNSIGNED NOT NULL,
  `device_id`     BIGINT UNSIGNED DEFAULT NULL,
  `store_id`      BIGINT UNSIGNED DEFAULT NULL,
  `product_id`    BIGINT UNSIGNED DEFAULT NULL,
  `amount`        BIGINT NOT NULL COMMENT '应付(分)',
  `pay_amount`    BIGINT NOT NULL DEFAULT 0 COMMENT '实付(分)',
  `status`        TINYINT NOT NULL COMMENT '见状态机',
  `pay_type`      TINYINT DEFAULT NULL COMMENT '1微信2余额',
  `pay_time`      DATETIME DEFAULT NULL,
  `refund_amount` BIGINT NOT NULL DEFAULT 0,
  `remark`        VARCHAR(255) DEFAULT NULL,
  `created_at`    DATETIME NOT NULL,
  `updated_at`    DATETIME NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_no` (`order_no`),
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
  `store_id`   BIGINT UNSIGNED DEFAULT NULL COMMENT 'NULL=全平台',
  `status`     TINYINT NOT NULL DEFAULT 1,
  `last_login` DATETIME DEFAULT NULL,
  `created_at` DATETIME NOT NULL,
  `updated_at` DATETIME NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_username` (`username`)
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
  `parent_id` BIGINT UNSIGNED NOT NULL DEFAULT 0,
  `code`      VARCHAR(64) NOT NULL,
  `name`      VARCHAR(32) NOT NULL,
  `type`      TINYINT NOT NULL COMMENT '1菜单2按钮3接口',
  `path`      VARCHAR(128) DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_code` (`code`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='权限';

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
VALUES ('admin','$2a$10$N9qo8uLOickgx2ZMRZoMy.Mrq8KvVEi6xVqkYjVlxp4JqkLhIvD6e','超级管理员',1,NOW(),NOW());

-- 角色
INSERT INTO `sys_role` (`code`,`name`,`data_scope`) VALUES
('super_admin','超级管理员',1),
('platform_ops','平台运营',1),
('store_admin','门店管理员',2);

-- 权限(接口级, 与代码中 RequirePerm 对应)
INSERT INTO `sys_permission` (`parent_id`,`code`,`name`,`type`,`path`) VALUES
(0,'member','会员管理',1,'/admin/members'),
(0,'member:list','会员列表',3,''),
(0,'device','设备管理',1,'/admin/devices'),
(0,'device:list','设备列表',3,''),
(0,'device:bind','设备绑店',3,''),
(0,'device:status','设备状态',3,''),
(0,'order','订单管理',1,'/admin/orders'),
(0,'order:list','订单列表',3,''),
(0,'refund','退款管理',1,'/admin/refunds'),
(0,'refund:audit','退款审核',3,''),
(0,'store','门店管理',1,'/admin/stores'),
(0,'store:list','门店列表',3,''),
(0,'store:create','门店创建',3,''),
(0,'store:update','门店编辑',3,''),
(0,'stats','统计报表',1,'/admin/stats'),
(0,'stats:view','报表查看',3,'');

-- 超管绑定超管角色
INSERT INTO `sys_admin_role` (`admin_id`,`role_id`) VALUES (1,1);

-- 超管角色绑定所有权限
INSERT INTO `sys_role_permission` (`role_id`,`permission_id`)
SELECT 1, id FROM `sys_permission`;
