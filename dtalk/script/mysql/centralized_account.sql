-- ============================================================
-- 谈信中心化改造 - 阶段 1：账号与链账号密钥托管
-- 说明：
--   1. 全部 CREATE TABLE IF NOT EXISTS，可重复执行。
--   2. 仅新增表，不修改任何现有表（dtalk_addr_backup / shard_keys / user_bindings 保持不动）。
--   3. 助记词只存密文；KEK/DEK 由服务端 KeyProvider（KMS/HSM 或开发环境 env）管理，绝不入库。
-- ============================================================

SET NAMES utf8mb4;

CREATE TABLE IF NOT EXISTS `dtalk_user_accounts` (
  `user_id`      VARCHAR(32)  NOT NULL COMMENT '服务端用户ID（u_ + 16 hex）',
  `chat_address` VARCHAR(128) NOT NULL COMMENT '链地址（内部使用，不返回 App）',
  `phone_hash`   CHAR(64)     NOT NULL COMMENT '手机号 HMAC-SHA256（用于查询，不存明文）',
  `phone_cipher` VARCHAR(512) NOT NULL COMMENT '手机号 AES-256-GCM 密文（base64）',
  `area`         VARCHAR(8)   NOT NULL DEFAULT '' COMMENT '区号',
  `status`       TINYINT      NOT NULL DEFAULT 0 COMMENT '0正常 1禁用 2注销',
  `nickname`     VARCHAR(64)  NOT NULL DEFAULT '' COMMENT '昵称（展示用）',
  `avatar`       VARCHAR(512) NOT NULL DEFAULT '' COMMENT '头像 URL',
  `created_at`   DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at`   DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`user_id`),
  UNIQUE KEY `uk_chat_address` (`chat_address`),
  UNIQUE KEY `uk_phone_hash` (`phone_hash`),
  KEY `idx_status` (`status`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='用户账号（中心化）';

CREATE TABLE IF NOT EXISTS `dtalk_user_chain_keys` (
  `user_id`         VARCHAR(32)   NOT NULL COMMENT '用户ID',
  `chat_address`    VARCHAR(128)  NOT NULL COMMENT '链地址',
  `mnemonic_cipher` TEXT          NOT NULL COMMENT 'AES-256-GCM(助记词)，base64(iv||ct||tag)',
  `dek_wrapped`     VARCHAR(1024) NOT NULL COMMENT 'KMS/KEK 包裹的 DEK（base64）',
  `key_version`     INT           NOT NULL DEFAULT 1 COMMENT '密钥版本',
  `derivation_path` VARCHAR(64)   NOT NULL DEFAULT "m/44'/0x3333'/0'/0/0" COMMENT 'BIP44 派生路径（BTY coin type 0x80003333）',
  `status`          TINYINT       NOT NULL DEFAULT 0 COMMENT '0 active 1 revoked',
  `created_at`      DATETIME      NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at`      DATETIME      NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`user_id`),
  KEY `idx_chat_address` (`chat_address`),
  KEY `idx_status` (`status`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='链账号密钥托管（密文）';

CREATE TABLE IF NOT EXISTS `dtalk_custody_audit` (
  `id`         BIGINT       NOT NULL AUTO_INCREMENT,
  `user_id`    VARCHAR(32)  NOT NULL DEFAULT '',
  `action`     VARCHAR(32)  NOT NULL COMMENT 'wrap/unwrap/sign/rotate/revoke',
  `actor`      VARCHAR(64)  NOT NULL DEFAULT '' COMMENT '调用方（服务/实例）',
  `request_id` VARCHAR(64)  NOT NULL DEFAULT '',
  `ip`         VARCHAR(64)  NOT NULL DEFAULT '',
  `result`     TINYINT      NOT NULL DEFAULT 0 COMMENT '0成功 1失败',
  `detail`     VARCHAR(512) NOT NULL DEFAULT '' COMMENT '不含密钥/助记词',
  `created_at` DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  KEY `idx_user_time` (`user_id`, `created_at`),
  KEY `idx_action_time` (`action`, `created_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='托管密钥操作审计';
