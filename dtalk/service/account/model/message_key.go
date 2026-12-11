package model

import "time"

const (
	MessageKeyStatusActive  int8 = 1
	MessageKeyStatusRevoked int8 = 2
)

// MessageKey 对应 dtalk_message_keys。
// 只存客户端消息身份公钥和地址绑定证书，私钥永远不上传。
type MessageKey struct {
	ID          int64     `gorm:"column:id;primary_key;AUTO_INCREMENT"`
	UserID      string    `gorm:"column:user_id;type:varchar(32)"`
	ChatAddress string    `gorm:"column:chat_address;type:varchar(64)"`
	DeviceID    string    `gorm:"column:device_id;type:varchar(64)"`
	PubKey      string    `gorm:"column:pub_key;type:varchar(128)"`
	Cert        string    `gorm:"column:cert;type:text"`
	KeyVersion  int32     `gorm:"column:key_version"`
	Status      int8      `gorm:"column:status"`
	CreatedAt   time.Time `gorm:"column:created_at"`
	UpdatedAt   time.Time `gorm:"column:updated_at"`
}

func (MessageKey) TableName() string { return "dtalk_message_keys" }
