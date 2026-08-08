-- 002: 服务端定价 + 退款金额上限
-- 注意: 本脚本不含 USE, 目标库由 mysql 命令行指定 (Makefile migrate-up 使用 dev 库)

-- ========== 商品定价域 ==========
CREATE TABLE IF NOT EXISTS `product` (
  `id`         BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `name`       VARCHAR(64)  NOT NULL COMMENT '商品名, 如: 热水500ml',
  `water_type` TINYINT      NOT NULL COMMENT '1热水2温水3冷水',
  `volume`     INT          NOT NULL COMMENT '出水量ml',
  `price`      BIGINT       NOT NULL COMMENT '标准售价(分)',
  `status`     TINYINT      NOT NULL DEFAULT 1 COMMENT '1上架0下架',
  `sort`       INT          NOT NULL DEFAULT 0 COMMENT '排序权重,小的在前',
  `created_at` DATETIME     NOT NULL,
  `updated_at` DATETIME     NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_type_volume` (`water_type`,`volume`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='出水商品定价';

CREATE TABLE IF NOT EXISTS `store_product` (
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

-- 退款单关联原消费单(卡退款上限 + 防重复退款)
ALTER TABLE `order_info`
  ADD COLUMN `origin_order_no` VARCHAR(32) DEFAULT NULL COMMENT '退款单关联的原消费单号' AFTER `order_no`,
  ADD KEY `idx_origin` (`origin_order_no`);

-- ========== 种子数据 ==========
INSERT INTO `product` (`name`,`water_type`,`volume`,`price`,`sort`,`created_at`,`updated_at`) VALUES
('热水500ml', 1, 500, 100, 1, NOW(), NOW()),
('温水500ml', 2, 500,  80, 2, NOW(), NOW()),
('冷水500ml', 3, 500,  50, 3, NOW(), NOW());

-- ========== 权限(与代码中 RequirePerm 对应) ==========
INSERT INTO `sys_permission` (`parent_id`,`code`,`name`,`type`,`path`) VALUES
(0,'product','商品管理',1,'/admin/products'),
(0,'product:list','商品列表',3,''),
(0,'product:update','商品维护',3,'');

-- 超管角色绑定新增权限
INSERT INTO `sys_role_permission` (`role_id`,`permission_id`)
SELECT 1, id FROM `sys_permission` WHERE `code` LIKE 'product%';
