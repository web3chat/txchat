-- ============================================================
-- 谈信中心化改造 - 阶段 4：客户端消息身份公钥
-- 私钥只存在设备安全存储（Android Keystore / iOS Keychain），
-- 后台只保存公钥和由链账号密钥签发的绑定证书。
-- 仅新增表，不修改现有表；CREATE TABLE IF NOT EXISTS 可重复执行。
-- ============================================================

SET NAMES utf8mb4;

CREATE TABLE IF NOT EXISTS `dtalk_message_keys` (
  `id`           BIGINT       NOT NULL AUTO_INCREMENT,
  `user_id`      VARCHAR(32)  NOT NULL,
  `chat_address` VARCHAR(64)  NOT NULL,
  `device_id`    VARCHAR(64)  NOT NULL DEFAULT '',
  `pub_key`      VARCHAR(128) NOT NULL COMMENT '消息身份公钥（33 字节压缩 secp256k1，hex）',
  `cert`         TEXT         NOT NULL COMMENT 'payload_base64.sig_hex，链账号密钥签发',
  `key_version`  INT          NOT NULL DEFAULT 1,
  `status`       TINYINT      NOT NULL DEFAULT 1 COMMENT '1 active 2 revoked',
  `created_at`   DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at`   DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_addr_device` (`chat_address`, `device_id`),
  KEY `idx_addr_status` (`chat_address`, `status`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='客户端消息身份公钥（私钥不上传）';
