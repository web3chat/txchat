package dao

import (
	"time"

	"github.com/web3chat/txchat/dtalk/service/account/model"
)

// DeleteAccountData 注销账号：清除个人资料、托管密钥、消息公钥与好友关系，
// 并清理 shardkey 的手机号/社交绑定，使手机号可以重新注册。
// 保留 user_id/chat_address 与审计日志用于安全与合规留存，不保留任何密钥/手机号明文或密文。
func (d *Dao) DeleteAccountData(userID, address, phone, phoneHashPlaceholder string) error {
	tx := d.db.Begin()
	if tx.Error != nil {
		return tx.Error
	}
	now := time.Now()
	if err := tx.Model(&model.UserAccount{}).Where("user_id = ?", userID).Updates(map[string]interface{}{
		"status":       model.AccountStatusDeleted,
		"phone_hash":   phoneHashPlaceholder,
		"phone_cipher": "",
		"nickname":     "",
		"avatar":       "",
		"updated_at":   now,
	}).Error; err != nil {
		tx.Rollback()
		return err
	}
	if err := tx.Where("user_id = ?", userID).Delete(&model.UserChainKey{}).Error; err != nil {
		tx.Rollback()
		return err
	}
	if err := tx.Where("user_id = ?", userID).Delete(&model.MessageKey{}).Error; err != nil {
		tx.Rollback()
		return err
	}
	if err := tx.Where("user_id = ? OR friend_user_id = ?", userID, userID).
		Delete(&model.Friend{}).Error; err != nil {
		tx.Rollback()
		return err
	}
	if err := tx.Where("from_user_id = ? OR to_user_id = ?", userID, userID).
		Delete(&model.FriendRequest{}).Error; err != nil {
		tx.Rollback()
		return err
	}
	// shardkey 的旧钱包分片与社交绑定（同库）
	if address != "" {
		if err := tx.Exec(`UPDATE shard_keys
			SET shard_key = '', previous_shard_key = NULL, is_deleted = 1, updated_at = NOW()
			WHERE chataddress = ?`, address).Error; err != nil {
			tx.Rollback()
			return err
		}
		if err := tx.Exec(`UPDATE user_bindings
			SET is_deleted = 1, phone = NULL, wechat_id = NULL, xiaohongshu_id = NULL,
			    douyin_id = NULL, updated_at = NOW()
			WHERE chataddress = ?`, address).Error; err != nil {
			tx.Rollback()
			return err
		}
	}
	if phone != "" {
		if err := tx.Exec(`UPDATE shard_keys
			SET shard_key = '', previous_shard_key = NULL, is_deleted = 1, updated_at = NOW()
			WHERE phone = ?`, phone).Error; err != nil {
			tx.Rollback()
			return err
		}
	}
	return tx.Commit().Error
}
