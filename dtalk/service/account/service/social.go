package service

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/web3chat/txchat/dtalk/service/account/model"
)

var (
	ErrFriendNotFound = errors.New("account: friend not found")
	ErrAddSelf        = errors.New("account: cannot add yourself")
)

// FriendView 是 App 侧好友/用户资料的最小视图。
type FriendView struct {
	UserID      string `json:"user_id"`
	ChatAddress string `json:"chat_address"`
	Nickname    string `json:"nickname"`
	Avatar      string `json:"avatar"`
	Remark      string `json:"remark"`
}

// ProfileView 是用户资料视图。
type ProfileView struct {
	UserID      string `json:"user_id"`
	ChatAddress string `json:"chat_address"`
	Nickname    string `json:"nickname"`
	Avatar      string `json:"avatar"`
}

// AddFriend 以 DB 为权威添加好友，并写 outbox 异步上链。
func (s *Service) AddFriend(userID, friendAddress, remark string) (*FriendView, bool, error) {
	friendAddress = strings.TrimSpace(friendAddress)
	acc, err := s.GetAccountByChatAddress(friendAddress)
	if err != nil {
		return nil, false, err
	}
	if acc.UserID == userID {
		return nil, false, ErrAddSelf
	}
	now := time.Now()
	f := &model.Friend{
		UserID:       userID,
		FriendUserID: acc.UserID,
		Status:       model.FriendStatusActive,
		Source:       "search",
		Remark:       remark,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	existing, err := s.dao.GetFriend(userID, acc.UserID)
	if err != nil {
		return nil, false, err
	}
	isNew := existing == nil || existing.Status != model.FriendStatusActive
	if err := s.dao.UpsertFriend(f); err != nil {
		return nil, false, err
	}
	// 给对方留一条申请记录，便于后续做“接受/拒绝”流程
	_ = s.dao.CreateFriendRequest(&model.FriendRequest{
		FromUserID: userID,
		ToUserID:   acc.UserID,
		Message:    "",
		Status:     model.FriendRequestPending,
		CreatedAt:  now,
		UpdatedAt:  now,
	})
	_ = s.enqueueOutbox("friend", userID+":"+acc.UserID, "UpdateFriend",
		map[string]interface{}{"user_id": userID, "friend_address": friendAddress, "type": 1},
		fmt.Sprintf("friend-add:%s:%s", userID, acc.UserID))
	return &FriendView{
		UserID:      acc.UserID,
		ChatAddress: acc.ChatAddress,
		Nickname:    acc.Nickname,
		Avatar:      acc.Avatar,
		Remark:      remark,
	}, isNew, nil
}

// DeleteFriend 删除好友（DB 先删，链上异步 UpdateFriend type=2）。
func (s *Service) DeleteFriend(userID, friendAddress string) error {
	friendAddress = strings.TrimSpace(friendAddress)
	acc, err := s.GetAccountByChatAddress(friendAddress)
	if err != nil {
		return err
	}
	existing, err := s.dao.GetFriend(userID, acc.UserID)
	if err != nil {
		return err
	}
	if existing == nil {
		return ErrFriendNotFound
	}
	now := time.Now()
	existing.Status = model.FriendStatusDeleted
	existing.UpdatedAt = now
	if err := s.dao.UpsertFriend(existing); err != nil {
		return err
	}
	_ = s.enqueueOutbox("friend", userID+":"+acc.UserID, "UpdateFriend",
		map[string]interface{}{"user_id": userID, "friend_address": friendAddress, "type": 2},
		fmt.Sprintf("friend-del:%s:%s", userID, acc.UserID))
	return nil
}

// ListFriends 返回当前用户的好友列表（DB 权威）。
func (s *Service) ListFriends(userID string) ([]FriendView, error) {
	friends, err := s.dao.ListFriends(userID)
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(friends))
	for _, f := range friends {
		ids = append(ids, f.FriendUserID)
	}
	accounts, err := s.dao.GetAccountsByUserIDs(ids)
	if err != nil {
		return nil, err
	}
	accMap := make(map[string]model.UserAccount, len(accounts))
	for _, a := range accounts {
		accMap[a.UserID] = a
	}
	views := make([]FriendView, 0, len(friends))
	for _, f := range friends {
		a, ok := accMap[f.FriendUserID]
		if !ok {
			continue
		}
		views = append(views, FriendView{
			UserID:      a.UserID,
			ChatAddress: a.ChatAddress,
			Nickname:    a.Nickname,
			Avatar:      a.Avatar,
			Remark:      f.Remark,
		})
	}
	return views, nil
}

// SearchUser 按链地址查用户资料（供加好友搜索）。
func (s *Service) SearchUser(address string) (*FriendView, error) {
	acc, err := s.GetAccountByChatAddress(strings.TrimSpace(address))
	if err != nil {
		return nil, err
	}
	return &FriendView{
		UserID:      acc.UserID,
		ChatAddress: acc.ChatAddress,
		Nickname:    acc.Nickname,
		Avatar:      acc.Avatar,
	}, nil
}

// GetProfile 返回自己的资料。
func (s *Service) GetProfile(userID string) (*ProfileView, error) {
	acc, err := s.dao.GetAccountByUserID(userID)
	if err != nil {
		return nil, err
	}
	if acc == nil {
		return nil, ErrAccountNotFound
	}
	return &ProfileView{
		UserID:      acc.UserID,
		ChatAddress: acc.ChatAddress,
		Nickname:    acc.Nickname,
		Avatar:      acc.Avatar,
	}, nil
}

// UpdateProfile 更新资料（DB 先更新，链上异步 UpdateUser）。
func (s *Service) UpdateProfile(userID, nickname, avatar string) error {
	if nickname == "" && avatar == "" {
		return errors.New("account: empty profile update")
	}
	if err := s.dao.UpdateAccountProfile(userID, nickname, avatar); err != nil {
		return err
	}
	fields := make([]map[string]interface{}, 0, 2)
	if nickname != "" {
		fields = append(fields, map[string]interface{}{"name": "nickname", "value": nickname, "type": 1, "level": "public"})
	}
	if avatar != "" {
		fields = append(fields, map[string]interface{}{"name": "avatar", "value": avatar, "type": 1, "level": "public"})
	}
	_ = s.enqueueOutbox("profile", userID, "UpdateUser",
		map[string]interface{}{"user_id": userID, "fields": fields},
		fmt.Sprintf("profile:%s:%d", userID, time.Now().UnixNano()))
	return nil
}

func (s *Service) enqueueOutbox(aggregateType, aggregateID, eventType string, payload interface{}, requestID string) error {
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	now := time.Now()
	return s.dao.CreateOutbox(&model.ChainOutbox{
		AggregateType: aggregateType,
		AggregateID:   aggregateID,
		EventType:     eventType,
		Payload:       string(raw),
		RequestID:     requestID,
		Status:        model.OutboxStatusPending,
		CreatedAt:     now,
		UpdatedAt:     now,
	})
}
