package dao

import (
	"time"

	"github.com/jinzhu/gorm"
	"github.com/web3chat/txchat/dtalk/service/account/model"
)

// UpsertMessageKey 以 (chat_address, device_id) 为唯一键写入/更新公钥与证书。
func (d *Dao) UpsertMessageKey(k *model.MessageKey) error {
	var existing model.MessageKey
	err := d.db.Where("chat_address = ? AND device_id = ?", k.ChatAddress, k.DeviceID).
		First(&existing).Error
	if gorm.IsRecordNotFoundError(err) {
		return d.db.Create(k).Error
	}
	if err != nil {
		return err
	}
	return d.db.Model(&existing).Updates(map[string]interface{}{
		"user_id":     k.UserID,
		"pub_key":     k.PubKey,
		"cert":        k.Cert,
		"key_version": k.KeyVersion,
		"status":      model.MessageKeyStatusActive,
		"updated_at":  time.Now(),
	}).Error
}

// GetActiveMessageKeys 按更新时间倒序返回某地址所有生效中的消息公钥。
func (d *Dao) GetActiveMessageKeys(address string) ([]model.MessageKey, error) {
	var list []model.MessageKey
	err := d.db.Where("chat_address = ? AND status = ?", address, model.MessageKeyStatusActive).
		Order("updated_at desc, id desc").Find(&list).Error
	return list, err
}
