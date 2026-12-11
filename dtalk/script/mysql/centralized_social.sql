-- ============================================================
-- 谈信中心化改造 - 阶段 2：好友/资料 DB 权威 + outbox 写链
-- 仅新增表，不修改现有表；CREATE TABLE IF NOT EXISTS 可重复执行。
-- ============================================================

SET NAMES utf8mb4;

CREATE TABLE IF NOT EXISTS `dtalk_friend` (
  `id`             BIGINT      NOT NULL AUTO_INCREMENT,
  `user_id`        VARCHAR(32) NOT NULL COMMENT '用户ID',
  `friend_user_id` VARCHAR(32) NOT NULL COMMENT '好友用户ID',
  `status`         TINYINT     NOT NULL DEFAULT 0 COMMENT '0待确认 1好友 2已删除',
  `source`         VARCHAR(32) NOT NULL DEFAULT '',
  `remark`         VARCHAR(64) NOT NULL DEFAULT '',
  `created_at`     DATETIME    NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at`     DATETIME    NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_pair` (`user_id`, `friend_user_id`),
  KEY `idx_friend` (`friend_user_id`, `status`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='好友关系（DB 权威）';

CREATE TABLE IF NOT EXISTS `dtalk_friend_request` (
  `id`           BIGINT       NOT NULL AUTO_INCREMENT,
  `from_user_id` VARCHAR(32)  NOT NULL,
  `to_user_id`   VARCHAR(32)  NOT NULL,
  `message`      VARCHAR(255) NOT NULL DEFAULT '',
  `status`       TINYINT      NOT NULL DEFAULT 0 COMMENT '0待处理 1已同意 2已拒绝 3过期',
  `created_at`   DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at`   DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  KEY `idx_to_status` (`to_user_id`, `status`),
  KEY `idx_from` (`from_user_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='好友申请';

CREATE TABLE IF NOT EXISTS `dtalk_chain_outbox` (
  `id`             BIGINT       NOT NULL AUTO_INCREMENT,
  `aggregate_type` VARCHAR(32)  NOT NULL COMMENT 'user/friend/profile/account',
  `aggregate_id`   VARCHAR(64)  NOT NULL,
  `event_type`     VARCHAR(64)  NOT NULL COMMENT 'fund/UpdateFriend/UpdateUser',
  `payload`        TEXT         NOT NULL COMMENT '业务事件 JSON（不含敏感信息）',
  `request_id`     VARCHAR(64)  NOT NULL COMMENT '幂等键',
  `status`         TINYINT      NOT NULL DEFAULT 0 COMMENT '0 pending 1 sending 2 confirmed 3 failed 4 dead',
  `retry_count`    INT          NOT NULL DEFAULT 0,
  `next_retry_at`  DATETIME     NULL,
  `last_error`     VARCHAR(1024) NOT NULL DEFAULT '',
  `created_at`     DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at`     DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_request_id` (`request_id`),
  KEY `idx_status_next` (`status`, `next_retry_at`),
  KEY `idx_aggregate` (`aggregate_type`, `aggregate_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='链写入 outbox';

CREATE TABLE IF NOT EXISTS `dtalk_chain_tx_log` (
  `id`         BIGINT       NOT NULL AUTO_INCREMENT,
  `user_id`    VARCHAR(32)  NOT NULL,
  `action`     VARCHAR(64)  NOT NULL,
  `tx_hash`    VARCHAR(80)  NOT NULL,
  `height`     BIGINT       NOT NULL DEFAULT 0,
  `status`     TINYINT      NOT NULL DEFAULT 0 COMMENT '0 pending 1 success 2 failed',
  `error`      VARCHAR(1024) NOT NULL DEFAULT '',
  `request_id` VARCHAR(64)  NOT NULL DEFAULT '',
  `created_at` DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at` DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_tx_hash` (`tx_hash`),
  KEY `idx_user_time` (`user_id`, `created_at`),
  KEY `idx_status` (`status`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='链交易记录';
