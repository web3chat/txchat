package dao

import (
	"time"

	"github.com/jinzhu/gorm"
	"github.com/web3chat/txchat/dtalk/service/account/model"
)

func (d *Dao) UpsertFriend(f *model.Friend) error {
	var existing model.Friend
	err := d.db.Where("user_id = ? AND friend_user_id = ?", f.UserID, f.FriendUserID).First(&existing).Error
	if gorm.IsRecordNotFoundError(err) {
		return d.db.Create(f).Error
	}
	if err != nil {
		return err
	}
	return d.db.Model(&existing).Updates(map[string]interface{}{
		"status":     f.Status,
		"source":     f.Source,
		"remark":     f.Remark,
		"updated_at": f.UpdatedAt,
	}).Error
}

func (d *Dao) GetFriend(userID, friendUserID string) (*model.Friend, error) {
	var f model.Friend
	err := d.db.Where("user_id = ? AND friend_user_id = ?", userID, friendUserID).First(&f).Error
	if gorm.IsRecordNotFoundError(err) {
		return nil, nil
	}
	return &f, err
}

func (d *Dao) ListFriends(userID string) ([]model.Friend, error) {
	var list []model.Friend
	err := d.db.Where("user_id = ? AND status = ?", userID, model.FriendStatusActive).
		Order("id asc").Find(&list).Error
	return list, err
}

func (d *Dao) CreateFriendRequest(r *model.FriendRequest) error {
	return d.db.Create(r).Error
}

// CreateOutbox 以 request_id 幂等写入。
func (d *Dao) CreateOutbox(o *model.ChainOutbox) error {
	var existing model.ChainOutbox
	err := d.db.Where("request_id = ?", o.RequestID).First(&existing).Error
	if gorm.IsRecordNotFoundError(err) {
		return d.db.Create(o).Error
	}
	return err
}

func (d *Dao) ResetSendingOutbox() error {
	return d.db.Model(&model.ChainOutbox{}).Where("status = ?", model.OutboxStatusSending).
		Updates(map[string]interface{}{"status": model.OutboxStatusPending}).Error
}

func (d *Dao) PendingOutbox(limit int) ([]model.ChainOutbox, error) {
	var list []model.ChainOutbox
	now := time.Now()
	err := d.db.Where("status = ? AND (next_retry_at IS NULL OR next_retry_at <= ?)",
		model.OutboxStatusPending, now).Order("id asc").Limit(limit).Find(&list).Error
	return list, err
}

func (d *Dao) UpdateOutboxStatus(id int64, status int8, lastErr string, retry int, next *time.Time) error {
	updates := map[string]interface{}{
		"status":      status,
		"last_error":  lastErr,
		"retry_count": retry,
	}
	if next != nil {
		updates["next_retry_at"] = *next
	} else {
		updates["next_retry_at"] = nil
	}
	return d.db.Model(&model.ChainOutbox{}).Where("id = ?", id).Updates(updates).Error
}

func (d *Dao) InsertChainTxLog(l *model.ChainTxLog) error {
	return d.db.Create(l).Error
}

func (d *Dao) UpdateChainTxLog(hash string, status int8, height int64, errMsg string) error {
	return d.db.Model(&model.ChainTxLog{}).Where("tx_hash = ?", hash).Updates(map[string]interface{}{
		"status": status,
		"height": height,
		"error":  errMsg,
	}).Error
}

func (d *Dao) UpdateAccountProfile(userID, nickname, avatar string) error {
	updates := map[string]interface{}{}
	if nickname != "" {
		updates["nickname"] = nickname
	}
	if avatar != "" {
		updates["avatar"] = avatar
	}
	if len(updates) == 0 {
		return nil
	}
	return d.db.Model(&model.UserAccount{}).Where("user_id = ?", userID).Updates(updates).Error
}

func (d *Dao) GetAccountsByUserIDs(ids []string) ([]model.UserAccount, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	var list []model.UserAccount
	err := d.db.Where("user_id IN (?)", ids).Find(&list).Error
	return list, err
}
