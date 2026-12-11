// Package dao 提供 dtalk_user_accounts / dtalk_user_chain_keys / dtalk_custody_audit
// 的数据访问。使用 dtalk 现有的 jinzhu/gorm v1 + mysql 驱动。
package dao

import (
	"time"

	_ "github.com/go-sql-driver/mysql"
	"github.com/jinzhu/gorm"
	"github.com/web3chat/txchat/dtalk/service/account/model"
)

type Dao struct {
	db *gorm.DB
}

func Open(dsn string) (*Dao, error) {
	db, err := gorm.Open("mysql", dsn)
	if err != nil {
		return nil, err
	}
	sqlDB := db.DB()
	sqlDB.SetMaxOpenConns(20)
	sqlDB.SetMaxIdleConns(5)
	sqlDB.SetConnMaxLifetime(time.Hour)
	db.LogMode(false)
	return &Dao{db: db}, nil
}

func (d *Dao) Close() error { return d.db.Close() }

// CreateAccountWithChainKey 在一个事务中创建账号与链密钥，避免只写一半。
func (d *Dao) CreateAccountWithChainKey(acc *model.UserAccount, key *model.UserChainKey) error {
	tx := d.db.Begin()
	if tx.Error != nil {
		return tx.Error
	}
	if err := tx.Create(acc).Error; err != nil {
		tx.Rollback()
		return err
	}
	if err := tx.Create(key).Error; err != nil {
		tx.Rollback()
		return err
	}
	return tx.Commit().Error
}

func (d *Dao) GetAccountByPhoneHash(hash string) (*model.UserAccount, error) {
	var acc model.UserAccount
	err := d.db.Where("phone_hash = ?", hash).First(&acc).Error
	if gorm.IsRecordNotFoundError(err) {
		return nil, nil
	}
	return &acc, err
}

func (d *Dao) GetAccountByUserID(userID string) (*model.UserAccount, error) {
	var acc model.UserAccount
	err := d.db.Where("user_id = ?", userID).First(&acc).Error
	if gorm.IsRecordNotFoundError(err) {
		return nil, nil
	}
	return &acc, err
}

func (d *Dao) GetAccountByChatAddress(addr string) (*model.UserAccount, error) {
	var acc model.UserAccount
	err := d.db.Where("chat_address = ?", addr).First(&acc).Error
	if gorm.IsRecordNotFoundError(err) {
		return nil, nil
	}
	return &acc, err
}

func (d *Dao) GetChainKey(userID string) (*model.UserChainKey, error) {
	var key model.UserChainKey
	err := d.db.Where("user_id = ?", userID).First(&key).Error
	if gorm.IsRecordNotFoundError(err) {
		return nil, nil
	}
	return &key, err
}

func (d *Dao) AddAudit(a *model.CustodyAudit) error {
	if a.CreatedAt.IsZero() {
		a.CreatedAt = time.Now()
	}
	return d.db.Create(a).Error
}
