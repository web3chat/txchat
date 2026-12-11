package model

import "time"

const (
	AccountStatusNormal   int8 = 0
	AccountStatusDisabled int8 = 1
	AccountStatusDeleted  int8 = 2

	ChainKeyStatusActive  int8 = 0
	ChainKeyStatusRevoked int8 = 1
)

// UserAccount 对应 dtalk_user_accounts。
type UserAccount struct {
	UserID      string    `gorm:"column:user_id;primary_key;type:varchar(32)"`
	ChatAddress string    `gorm:"column:chat_address;type:varchar(128);unique_index:uk_chat_address"`
	PhoneHash   string    `gorm:"column:phone_hash;type:char(64);unique_index:uk_phone_hash"`
	PhoneCipher string    `gorm:"column:phone_cipher;type:varchar(512)"`
	Area        string    `gorm:"column:area;type:varchar(8)"`
	Status      int8      `gorm:"column:status"`
	Nickname    string    `gorm:"column:nickname;type:varchar(64)"`
	Avatar      string    `gorm:"column:avatar;type:varchar(512)"`
	CreatedAt   time.Time `gorm:"column:created_at"`
	UpdatedAt   time.Time `gorm:"column:updated_at"`
}

func (UserAccount) TableName() string { return "dtalk_user_accounts" }

// UserChainKey 对应 dtalk_user_chain_keys（只存密文）。
type UserChainKey struct {
	UserID         string    `gorm:"column:user_id;primary_key;type:varchar(32)"`
	ChatAddress    string    `gorm:"column:chat_address;type:varchar(128)"`
	MnemonicCipher string    `gorm:"column:mnemonic_cipher;type:text"`
	DEKWrapped     string    `gorm:"column:dek_wrapped;type:varchar(1024)"`
	KeyVersion     int       `gorm:"column:key_version"`
	DerivationPath string    `gorm:"column:derivation_path;type:varchar(64)"`
	Status         int8      `gorm:"column:status"`
	CreatedAt      time.Time `gorm:"column:created_at"`
	UpdatedAt      time.Time `gorm:"column:updated_at"`
}

func (UserChainKey) TableName() string { return "dtalk_user_chain_keys" }

// CustodyAudit 对应 dtalk_custody_audit（不含任何密钥/助记词）。
type CustodyAudit struct {
	ID        int64     `gorm:"column:id;primary_key;type:bigint"`
	UserID    string    `gorm:"column:user_id;type:varchar(32)"`
	Action    string    `gorm:"column:action;type:varchar(32)"`
	Actor     string    `gorm:"column:actor;type:varchar(64)"`
	RequestID string    `gorm:"column:request_id;type:varchar(64)"`
	IP        string    `gorm:"column:ip;type:varchar(64)"`
	Result    int8      `gorm:"column:result"`
	Detail    string    `gorm:"column:detail;type:varchar(512)"`
	CreatedAt time.Time `gorm:"column:created_at"`
}

func (CustodyAudit) TableName() string { return "dtalk_custody_audit" }
