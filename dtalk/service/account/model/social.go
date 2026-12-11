package model

import "time"

const (
	FriendStatusPending int8 = 0
	FriendStatusActive  int8 = 1
	FriendStatusDeleted int8 = 2

	FriendRequestPending  int8 = 0
	FriendRequestAccepted int8 = 1
	FriendRequestRejected int8 = 2
	FriendRequestExpired  int8 = 3

	OutboxStatusPending   int8 = 0
	OutboxStatusSending   int8 = 1
	OutboxStatusConfirmed int8 = 2
	OutboxStatusFailed    int8 = 3
	OutboxStatusDead      int8 = 4

	ChainTxStatusPending int8 = 0
	ChainTxStatusSuccess int8 = 1
	ChainTxStatusFailed  int8 = 2
)

// Friend 对应 dtalk_friend（DB 权威，链上异步副本）。
type Friend struct {
	ID           int64     `gorm:"column:id;primary_key;AUTO_INCREMENT"`
	UserID       string    `gorm:"column:user_id;type:varchar(32)"`
	FriendUserID string    `gorm:"column:friend_user_id;type:varchar(32)"`
	Status       int8      `gorm:"column:status"`
	Source       string    `gorm:"column:source;type:varchar(32)"`
	Remark       string    `gorm:"column:remark;type:varchar(64)"`
	CreatedAt    time.Time `gorm:"column:created_at"`
	UpdatedAt    time.Time `gorm:"column:updated_at"`
}

func (Friend) TableName() string { return "dtalk_friend" }

// FriendRequest 对应 dtalk_friend_request。
type FriendRequest struct {
	ID         int64     `gorm:"column:id;primary_key;AUTO_INCREMENT"`
	FromUserID string    `gorm:"column:from_user_id;type:varchar(32)"`
	ToUserID   string    `gorm:"column:to_user_id;type:varchar(32)"`
	Message    string    `gorm:"column:message;type:varchar(255)"`
	Status     int8      `gorm:"column:status"`
	CreatedAt  time.Time `gorm:"column:created_at"`
	UpdatedAt  time.Time `gorm:"column:updated_at"`
}

func (FriendRequest) TableName() string { return "dtalk_friend_request" }

// ChainOutbox 对应 dtalk_chain_outbox。
type ChainOutbox struct {
	ID            int64      `gorm:"column:id;primary_key;AUTO_INCREMENT"`
	AggregateType string     `gorm:"column:aggregate_type;type:varchar(32)"`
	AggregateID   string     `gorm:"column:aggregate_id;type:varchar(64)"`
	EventType     string     `gorm:"column:event_type;type:varchar(64)"`
	Payload       string     `gorm:"column:payload;type:text"`
	RequestID     string     `gorm:"column:request_id;type:varchar(64);unique_index:uk_request_id"`
	Status        int8       `gorm:"column:status"`
	RetryCount    int        `gorm:"column:retry_count"`
	NextRetryAt   *time.Time `gorm:"column:next_retry_at"`
	LastError     string     `gorm:"column:last_error;type:varchar(1024)"`
	CreatedAt     time.Time  `gorm:"column:created_at"`
	UpdatedAt     time.Time  `gorm:"column:updated_at"`
}

func (ChainOutbox) TableName() string { return "dtalk_chain_outbox" }

// ChainTxLog 对应 dtalk_chain_tx_log。
type ChainTxLog struct {
	ID        int64     `gorm:"column:id;primary_key;AUTO_INCREMENT"`
	UserID    string    `gorm:"column:user_id;type:varchar(32)"`
	Action    string    `gorm:"column:action;type:varchar(64)"`
	TxHash    string    `gorm:"column:tx_hash;type:varchar(80);unique_index:uk_tx_hash"`
	Height    int64     `gorm:"column:height"`
	Status    int8      `gorm:"column:status"`
	Error     string    `gorm:"column:error;type:varchar(1024)"`
	RequestID string    `gorm:"column:request_id;type:varchar(64)"`
	CreatedAt time.Time `gorm:"column:created_at"`
	UpdatedAt time.Time `gorm:"column:updated_at"`
}

func (ChainTxLog) TableName() string { return "dtalk_chain_tx_log" }
